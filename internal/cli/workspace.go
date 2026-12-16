package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/goodspb/repobento/internal/pathutil"
	"github.com/goodspb/repobento/internal/project"
	"github.com/goodspb/repobento/internal/workspace"
)

type wsInitFlags struct {
	projects []string
	name     string
	force    bool
	scan     bool
}

// workspaceCmds returns the top-level workspace commands. Each one takes
// -C/--dir to name the workspace instead of searching upward from ".".
func (a *app) workspaceCmds() []*cobra.Command {
	return []*cobra.Command{a.workspaceInitCmd(), a.workspaceAddCmd(), a.workspaceRemoveCmd(),
		a.workspaceSyncCmd(), a.workspaceStatusCmd(), a.workspaceCleanCmd()}
}

func dirFlag(cmd *cobra.Command, dir *string) {
	cmd.Flags().StringVarP(dir, "dir", "C", "", "workspace directory (default: search upward from the current directory)")
}

func (a *app) workspaceInitCmd() *cobra.Command {
	var f wsInitFlags
	var dir string
	cmd := &cobra.Command{
		Use:   "init [dir]",
		Short: "Create a workspace: pick projects and write " + workspace.FileName,
		Long: "A workspace is a git repository with its own CLAUDE.md and .claude/ settings that\n" +
			"lists projects by git remote in " + workspace.FileName + ". `rbo sync` matches them\n" +
			"against the local index and writes machine-local files: CLAUDE.local.md,\n" +
			".claude/settings.local.json (additionalDirectories) and a VS Code .code-workspace.",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			target := dir
			if len(args) == 1 {
				target = args[0]
			}
			return a.runWorkspaceInit(cmd, target, f)
		},
	}
	dirFlag(cmd, &dir)
	cmd.Flags().StringArrayVarP(&f.projects, "project", "p", nil, "project to include, by name or path (repeatable; skips the prompt)")
	cmd.Flags().StringVar(&f.name, "name", "", "workspace name (default: directory name)")
	cmd.Flags().BoolVar(&f.force, "force", false, "overwrite an existing manifest")
	cmd.Flags().BoolVar(&f.scan, "scan", false, "re-scan the configured roots first")
	return cmd
}

func (a *app) workspaceAddCmd() *cobra.Command {
	var dir string
	var scan bool
	cmd := &cobra.Command{
		Use:   "add <name|path>...",
		Short: "Add indexed projects to the workspace",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.runWorkspaceAdd(cmd, dir, args, scan)
		},
	}
	dirFlag(cmd, &dir)
	cmd.Flags().BoolVar(&scan, "scan", false, "re-scan the configured roots first")
	return cmd
}

func (a *app) workspaceRemoveCmd() *cobra.Command {
	var dir string
	cmd := &cobra.Command{
		Use:   "remove <name>...",
		Short: "Remove projects from the workspace",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.runWorkspaceRemove(cmd, dir, args)
		},
	}
	dirFlag(cmd, &dir)
	return cmd
}

func (a *app) workspaceSyncCmd() *cobra.Command {
	var dir string
	var scan bool
	cmd := &cobra.Command{
		Use:   "sync",
		Short: "Match the workspace projects on this machine and write the local files",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return a.runWorkspaceSync(cmd, dir, scan)
		},
	}
	dirFlag(cmd, &dir)
	cmd.Flags().BoolVar(&scan, "scan", false, "re-scan the configured roots first")
	return cmd
}

func (a *app) workspaceStatusCmd() *cobra.Command {
	var dir string
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "status",
		Short: "Show how each workspace project matches on this machine",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return a.runWorkspaceStatus(cmd, dir, asJSON)
		},
	}
	dirFlag(cmd, &dir)
	cmd.Flags().BoolVar(&asJSON, "json", false, "print JSON")
	return cmd
}

func (a *app) workspaceCleanCmd() *cobra.Command {
	var dir string
	cmd := &cobra.Command{
		Use:   "clean",
		Short: "Remove everything sync wrote (the manifest stays)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			root, _, err := openWorkspace(cmd, dir)
			if err != nil {
				return err
			}
			changes, err := workspace.Clean(root)
			if err != nil {
				return err
			}
			printChanges(cmd.OutOrStdout(), changes, "Nothing to clean.")
			return nil
		},
	}
	dirFlag(cmd, &dir)
	return cmd
}

func (a *app) runWorkspaceInit(cmd *cobra.Command, dir string, f wsInitFlags) error {
	root, err := workspaceDir(dir)
	if err != nil {
		return err
	}
	if workspace.Exists(root) && !f.force {
		return fmt.Errorf("%s already exists in %s; use --force to replace it", workspace.FileName, root)
	}
	e, projects, err := a.workspaceIndex(cmd, f.scan)
	if err != nil {
		return err
	}
	candidates := filter(projects, func(p project.Project) bool { return !pathutil.IsWithin(p.Path, root) })
	var chosen []project.Project
	if len(f.projects) > 0 {
		chosen, err = selectProjects(candidates, f.projects, e.home)
	} else {
		chosen, err = promptProjects(newPrompter(cmd.InOrStdin(), cmd.OutOrStdout(), false), candidates, e.home)
	}
	if err != nil {
		return err
	}
	m := workspace.Manifest{Name: f.name}
	if m.Name == "" {
		m.Name = workspace.Slug(filepath.Base(root))
	}
	if m, err = addEntries(cmd, m, chosen); err != nil {
		return err
	}
	if err := workspace.Save(filepath.Join(root, workspace.FileName), m); err != nil {
		return err
	}
	out := cmd.OutOrStdout()
	fmt.Fprintf(out, "Wrote %s with %d projects\n", workspace.FileName, len(m.Projects))
	name := m.WorkspaceName(root)
	if o, err := workspace.EnsureGitignore(root, name); err != nil {
		return err
	} else if o != workspace.Unchanged {
		fmt.Fprintln(out, "Added the machine-local files to .gitignore")
	}
	created, err := workspace.WriteAgentTemplates(root, name)
	if err != nil {
		return err
	}
	if len(created) > 0 {
		fmt.Fprintf(out, "Created %s for workspace-wide instructions\n", strings.Join(created, ", "))
	}
	return syncWorkspace(cmd, e, root, m, projects)
}

func (a *app) runWorkspaceAdd(cmd *cobra.Command, dir string, queries []string, scan bool) error {
	root, m, err := openWorkspace(cmd, dir)
	if err != nil {
		return err
	}
	e, projects, err := a.workspaceIndex(cmd, scan)
	if err != nil {
		return err
	}
	chosen, err := selectProjects(projects, queries, e.home)
	if err != nil {
		return err
	}
	next, err := addEntries(cmd, m, chosen)
	if err != nil {
		return err
	}
	if len(next.Projects) == len(m.Projects) {
		return nil
	}
	if err := workspace.Save(filepath.Join(root, workspace.FileName), next); err != nil {
		return err
	}
	return syncWorkspace(cmd, e, root, next, projects)
}

func (a *app) runWorkspaceRemove(cmd *cobra.Command, dir string, names []string) error {
	root, m, err := openWorkspace(cmd, dir)
	if err != nil {
		return err
	}
	drop := map[string]bool{}
	for _, n := range names {
		if m.Find(n) < 0 {
			return fmt.Errorf("no project %q in the workspace; see `rbo status`", n)
		}
		drop[n] = true
	}
	next := m
	next.Projects = nil
	for _, en := range m.Projects {
		if !drop[en.Name] {
			next.Projects = append(next.Projects, en)
		}
	}
	if err := workspace.Save(filepath.Join(root, workspace.FileName), next); err != nil {
		return err
	}
	fmt.Fprintf(cmd.OutOrStdout(), "Removed %d project(s) from %s\n", len(drop), workspace.FileName)
	e, projects, err := a.workspaceIndex(cmd, false)
	if err != nil {
		return err
	}
	return syncWorkspace(cmd, e, root, next, projects)
}

func (a *app) runWorkspaceSync(cmd *cobra.Command, dir string, scan bool) error {
	root, m, err := openWorkspace(cmd, dir)
	if err != nil {
		return err
	}
	e, projects, err := a.workspaceIndex(cmd, scan)
	if err != nil {
		return err
	}
	return syncWorkspace(cmd, e, root, m, projects)
}

func (a *app) runWorkspaceStatus(cmd *cobra.Command, dir string, asJSON bool) error {
	root, m, err := openWorkspace(cmd, dir)
	if err != nil {
		return err
	}
	e, projects, err := a.workspaceIndex(cmd, false)
	if err != nil {
		return err
	}
	res, err := resolveWorkspace(root, m, projects, e.home)
	if err != nil {
		return err
	}
	if asJSON {
		return writeStatusJSON(cmd.OutOrStdout(), res)
	}
	printResolutions(cmd.OutOrStdout(), res, e.home)
	return nil
}

// workspaceIndex loads the index, scanning the configured roots first when asked.
func (a *app) workspaceIndex(cmd *cobra.Command, scan bool) (env, []project.Project, error) {
	if scan {
		if err := a.runScan(cmd, nil, scanFlags{}); err != nil {
			return env{}, nil, err
		}
	}
	e, err := a.loadEnv(cmd)
	if err != nil {
		return env{}, nil, err
	}
	idx, err := e.readIndex()
	if err != nil {
		return env{}, nil, err
	}
	return e, idx.Projects, nil
}

// openWorkspace finds and loads the manifest, warning about unknown keys.
func openWorkspace(cmd *cobra.Command, dir string) (string, workspace.Manifest, error) {
	start, err := workspaceDir(dir)
	if err != nil {
		return "", workspace.Manifest{}, err
	}
	root, err := workspace.FindRoot(start)
	if err != nil {
		return "", workspace.Manifest{}, err
	}
	m, err := workspace.Load(filepath.Join(root, workspace.FileName))
	if err != nil {
		return "", workspace.Manifest{}, err
	}
	for _, k := range m.Unknown {
		fmt.Fprintf(cmd.ErrOrStderr(), "warning: %s: unknown key %q ignored\n", workspace.FileName, k)
	}
	return root, m, nil
}

// workspaceDir resolves dir (default: the current directory) to an existing directory.
func workspaceDir(dir string) (string, error) {
	if dir == "" {
		dir = "."
	}
	home, err := homeDir()
	if err != nil {
		return "", err
	}
	abs, err := pathutil.Expand(dir, home)
	if err != nil {
		return "", fmt.Errorf("resolve %q: %w", dir, err)
	}
	info, err := os.Stat(abs)
	if err != nil {
		return "", fmt.Errorf("workspace directory: %w", err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("workspace directory %s is not a directory", abs)
	}
	return abs, nil
}

func resolveWorkspace(root string, m workspace.Manifest, projects []project.Project, home string) ([]workspace.Resolution, error) {
	local, err := workspace.LoadLocal(filepath.Join(root, workspace.LocalFileName))
	if err != nil {
		return nil, err
	}
	return workspace.Resolve(m, local, projects, home), nil
}

func syncWorkspace(cmd *cobra.Command, e env, root string, m workspace.Manifest, projects []project.Project) error {
	res, err := resolveWorkspace(root, m, projects, e.home)
	if err != nil {
		return err
	}
	out := cmd.OutOrStdout()
	printResolutions(out, res, e.home)
	name := m.WorkspaceName(root)
	// Workspaces made by older versions lack the newer machine-local paths.
	if o, err := workspace.EnsureGitignore(root, name); err != nil {
		return err
	} else if o != workspace.Unchanged {
		fmt.Fprintln(out, "Added the machine-local files to .gitignore")
	}
	changes, err := workspace.Sync(root, name, res)
	if err != nil {
		return err
	}
	printChanges(out, changes, "Workspace files are up to date.")
	return nil
}

var errNoSelection = errors.New("no projects selected")
