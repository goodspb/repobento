package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/goodspb/repobento/internal/install"
	"github.com/goodspb/repobento/internal/pathutil"
	"github.com/goodspb/repobento/internal/render"
)

type agentFlags struct {
	claude, codex, gemini, all bool
}

func addAgentFlags(cmd *cobra.Command, f *agentFlags) {
	cmd.Flags().BoolVar(&f.claude, "claude", false, "Claude Code (~/.claude/CLAUDE.md)")
	cmd.Flags().BoolVar(&f.codex, "codex", false, "Codex (~/.codex/AGENTS.md)")
	cmd.Flags().BoolVar(&f.gemini, "gemini", false, "Gemini CLI (~/.gemini/GEMINI.md)")
	cmd.Flags().BoolVar(&f.all, "all", false, "every supported agent that is installed")
}

// selection lists chosen agents and whether each was named explicitly
// (as opposed to implied by --all).
func (f agentFlags) selection() ([]string, map[string]bool, error) {
	explicit := map[string]bool{install.Claude: f.claude, install.Codex: f.codex, install.Gemini: f.gemini}
	var agents []string
	for _, a := range install.Agents {
		if f.all || explicit[a] {
			agents = append(agents, a)
		}
	}
	if len(agents) == 0 {
		return nil, nil, errors.New("choose at least one of --claude, --codex, --gemini or --all")
	}
	return agents, explicit, nil
}

func (a *app) installCmd() *cobra.Command {
	var f agentFlags
	var inline bool
	cmd := &cobra.Command{
		Use:   "install --claude|--codex|--gemini|--all [--inline]",
		Short: "Point agent CLIs at the project index via their global instruction files",
		Long: "Add a marked repobento block to each agent's global instruction file. Running it\n" +
			"again only updates the block; files are backed up to .bak before any change.\n" +
			"With --inline the whole project list goes into the block (kept current by scan).",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return a.runInstall(cmd, f, inline)
		},
	}
	addAgentFlags(cmd, &f)
	cmd.Flags().BoolVar(&inline, "inline", false, "embed the full project list instead of a reference")
	return cmd
}

func (a *app) uninstallCmd() *cobra.Command {
	var f agentFlags
	cmd := &cobra.Command{
		Use:   "uninstall --claude|--codex|--gemini|--all",
		Short: "Remove the repobento block from agent CLIs' global instruction files",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return a.runUninstall(cmd, f)
		},
	}
	addAgentFlags(cmd, &f)
	return cmd
}

func (a *app) runInstall(cmd *cobra.Command, f agentFlags, inline bool) error {
	agents, explicit, err := f.selection()
	if err != nil {
		return err
	}
	e, err := a.loadEnv(cmd)
	if err != nil {
		return err
	}
	body, err := blockBody(e, inline, cmd.ErrOrStderr())
	if err != nil {
		return err
	}
	out := cmd.OutOrStdout()
	var errs []error
	for _, agent := range agents {
		t, err := install.Resolve(agent, e.cfg.Targets[agent], e.home, os.Getenv)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if !explicit[agent] && !dirExists(t.AgentDir) {
			fmt.Fprintf(out, "%s: skipped, %s not found (pass --%s to install anyway)\n",
				agent, pathutil.Contract(t.AgentDir, e.home), agent)
			continue
		}
		outcome, err := install.InstallFile(t.Path, body)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", agent, err))
			continue
		}
		fmt.Fprintf(out, "%s: %s\n", agent, describe(outcome, t.Path, e.home))
		if t.Note != "" {
			fmt.Fprintf(out, "  note: %s\n", t.Note)
		}
	}
	return errors.Join(errs...)
}

func (a *app) runUninstall(cmd *cobra.Command, f agentFlags) error {
	agents, _, err := f.selection()
	if err != nil {
		return err
	}
	e, err := a.loadEnv(cmd)
	if err != nil {
		return err
	}
	out := cmd.OutOrStdout()
	var errs []error
	for _, agent := range agents {
		t, err := install.Resolve(agent, e.cfg.Targets[agent], e.home, os.Getenv)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		removedAny := false
		for _, p := range t.Paths {
			outcome, err := install.UninstallFile(p)
			if err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", agent, err))
				continue
			}
			if outcome != install.Absent {
				removedAny = true
				fmt.Fprintf(out, "%s: %s\n", agent, describe(outcome, p, e.home))
			}
		}
		if !removedAny {
			fmt.Fprintf(out, "%s: nothing to remove\n", agent)
		}
	}
	return errors.Join(errs...)
}

// blockBody builds the text placed between the repobento markers.
func blockBody(e env, inline bool, stderr io.Writer) (string, error) {
	if inline {
		idx, err := e.readIndex()
		if err != nil {
			return "", err
		}
		groups, err := resolveGroups(e.cfg.Groups, e.home)
		if err != nil {
			return "", err
		}
		return inlineBody(idx, groups, e.home), nil
	}
	if !fileExists(e.mdPath) {
		fmt.Fprintln(stderr, "warning: the project index does not exist yet; run `rbo scan`")
	}
	return referenceBody(pathutil.Contract(e.mdPath, e.home)), nil
}

func referenceBody(indexPath string) string {
	return "Locations and summaries of all local projects are listed in " + indexPath + ".\n" +
		"When the user mentions a project, or you need to find code across projects, read that file first."
}

func inlineBody(idx render.Index, groups []render.Group, home string) string {
	var b strings.Builder
	b.WriteString(install.InlineTag + "\n")
	b.WriteString("## Local projects\n")
	fmt.Fprintf(&b, "Generated by repobento on %s; refreshed by `rbo refresh`.\n", idx.GeneratedAt.Format("2006-01-02"))
	b.WriteString(render.Entries(idx.Projects, groups, home, 3))
	return b.String()
}

// refreshInlineBlocks rewrites inline blocks after a scan. Failures are
// warnings: the index itself was written successfully.
func refreshInlineBlocks(stdout, stderr io.Writer, home string, targets map[string]string, idx render.Index, groups []render.Group) {
	body := inlineBody(idx, groups, home)
	for _, agent := range install.Agents {
		t, err := install.Resolve(agent, targets[agent], home, os.Getenv)
		if err != nil {
			fmt.Fprintf(stderr, "warning: %v\n", err)
			continue
		}
		for _, p := range t.Paths {
			if !install.HasInlineBlock(p) {
				continue
			}
			outcome, err := install.InstallFile(p, body)
			if err != nil {
				fmt.Fprintf(stderr, "warning: refresh inline list in %s: %v\n", pathutil.Contract(p, home), err)
			} else if outcome == install.Updated {
				fmt.Fprintf(stdout, "Refreshed inline project list in %s\n", pathutil.Contract(p, home))
			}
		}
	}
}

func describe(o install.Outcome, path, home string) string {
	shown := pathutil.Contract(path, home)
	bak := filepath.Base(path) + ".bak"
	switch o {
	case install.Created:
		return "created " + shown
	case install.Updated:
		return fmt.Sprintf("updated %s (backup: %s)", shown, bak)
	case install.Unchanged:
		return shown + " already up to date"
	case install.Removed:
		return fmt.Sprintf("removed repobento block from %s (backup: %s)", shown, bak)
	case install.Deleted:
		return fmt.Sprintf("deleted %s, which held only the repobento block", shown)
	default:
		return "no change to " + shown
	}
}

func dirExists(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.IsDir()
}

func fileExists(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.Mode().IsRegular()
}
