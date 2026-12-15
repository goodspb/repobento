package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/goodspb/repobento/internal/config"
	"github.com/goodspb/repobento/internal/fsutil"
	"github.com/goodspb/repobento/internal/pathutil"
	"github.com/goodspb/repobento/internal/scanner"
)

type setupFlags struct {
	roots []string
	yes   bool
	force bool
}

func (a *app) setupCmd() *cobra.Command {
	var f setupFlags
	cmd := &cobra.Command{
		Use:   "setup",
		Short: "Choose directories to scan and write the config file",
		Long: "Interactively pick the root directories that hold your projects and write\n" +
			"~/.repobento/config.toml. Existing exclude, output and overrides settings are kept.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return a.runSetup(cmd, f)
		},
	}
	cmd.Flags().StringArrayVar(&f.roots, "root", nil, "root directory to scan (repeatable; skips the selection prompt)")
	cmd.Flags().BoolVarP(&f.yes, "yes", "y", false, "accept defaults without prompting")
	cmd.Flags().BoolVar(&f.force, "force", false, "overwrite an existing config file")
	return cmd
}

func (a *app) runSetup(cmd *cobra.Command, f setupFlags) error {
	home, err := homeDir()
	if err != nil {
		return err
	}
	path, err := a.resolveConfigPath(home)
	if err != nil {
		return err
	}
	ui := newPrompter(cmd.InOrStdin(), cmd.OutOrStdout(), f.yes)
	base, proceed, err := existingConfig(ui, path, home, f)
	if err != nil || !proceed {
		return err
	}
	roots, err := chooseRoots(ui, home, f.roots)
	if err != nil {
		return err
	}
	cfg, err := buildInitConfig(ui, base, roots, home)
	if err != nil {
		return err
	}
	if err := writeConfig(cmd, path, cfg, home); err != nil {
		return err
	}
	scanNow, err := ui.confirm("Scan now?", true)
	if err != nil || !scanNow {
		if err == nil {
			fmt.Fprintln(cmd.OutOrStdout(), "Run `rbo scan` when you are ready.")
		}
		return err
	}
	return a.runScan(cmd, nil, scanFlags{})
}

// existingConfig decides whether to proceed and returns the settings to keep.
func existingConfig(ui *prompter, path, home string, f setupFlags) (config.Config, bool, error) {
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		return config.Default(), true, nil
	} else if err != nil {
		return config.Config{}, false, fmt.Errorf("check %s: %w", path, err)
	}
	shown := pathutil.Contract(path, home)
	if !f.force {
		if f.yes {
			return config.Config{}, false, fmt.Errorf("%s already exists; pass --force to overwrite it", shown)
		}
		ok, err := ui.confirm(fmt.Sprintf("%s already exists. Overwrite it (a .bak copy is kept)?", shown), false)
		if err != nil || !ok {
			if err == nil {
				fmt.Fprintln(ui.out, "Aborted; config left unchanged.")
			}
			return config.Config{}, false, err
		}
	}
	base, err := config.Load(path)
	if err != nil {
		fmt.Fprintf(ui.out, "Existing config is invalid (%v); starting from defaults.\n", err)
		return config.Default(), true, nil
	}
	return base, true, nil
}

func buildInitConfig(ui *prompter, base config.Config, roots []string, home string) (config.Config, error) {
	cfg := base
	cfg.Unknown = nil
	cfg.Roots = contractAll(roots, home)
	if len(roots) > 1 {
		group, err := ui.confirm("Group projects in the index by root directory?", true)
		if err != nil {
			return config.Config{}, err
		}
		if group {
			cfg.Groups = groupsFor(roots, home)
		}
	}
	return cfg, nil
}

func writeConfig(cmd *cobra.Command, path string, cfg config.Config, home string) error {
	backedUp, err := fsutil.Backup(path)
	if err != nil {
		return err
	}
	if err := config.Save(path, cfg); err != nil {
		return err
	}
	out := cmd.OutOrStdout()
	fmt.Fprintf(out, "Wrote %s", pathutil.Contract(path, home))
	if backedUp {
		fmt.Fprintf(out, " (previous version saved as %s.bak)", filepath.Base(path))
	}
	fmt.Fprintln(out)
	return nil
}

// chooseRoots returns absolute root directories from flags or from the user.
func chooseRoots(ui *prompter, home string, flagRoots []string) ([]string, error) {
	if len(flagRoots) > 0 {
		return resolveDirs(flagRoots, home)
	}
	cands, err := scanner.Candidates(home, config.DefaultMaxDepth)
	if err != nil {
		return nil, err
	}
	if ui.assumeYes {
		if len(cands) == 0 {
			return nil, errors.New("no git repositories found under your home directory; pass --root")
		}
		return candidatePaths(cands), nil
	}
	printCandidates(ui, cands, home)
	q := "Directories to scan (comma-separated paths): "
	if len(cands) > 0 {
		q = "Select roots (numbers and/or paths, comma-separated; Enter = all): "
	}
	for {
		reply, eof, err := ui.ask(q)
		if err != nil {
			return nil, err
		}
		roots, perr := parseSelection(reply, cands, home)
		if perr == nil {
			return roots, nil
		}
		if eof {
			return nil, fmt.Errorf("choose roots: %w", perr)
		}
		fmt.Fprintf(ui.out, "  %v\n", perr)
	}
}

func printCandidates(ui *prompter, cands []scanner.Candidate, home string) {
	if len(cands) == 0 {
		fmt.Fprintln(ui.out, "No git repositories found directly under your home directory.")
		return
	}
	fmt.Fprintln(ui.out, "Found git repositories in:")
	for i, c := range cands {
		noun := "repos"
		if c.Repos == 1 {
			noun = "repo"
		}
		fmt.Fprintf(ui.out, "  %d) %s (%d %s)\n", i+1, pathutil.Contract(c.Path, home), c.Repos, noun)
	}
}

// parseSelection turns "1, 3, ~/src/extra" into absolute directories.
// An empty reply selects every candidate.
func parseSelection(reply string, cands []scanner.Candidate, home string) ([]string, error) {
	if reply == "" {
		if len(cands) == 0 {
			return nil, errors.New("enter at least one directory")
		}
		return candidatePaths(cands), nil
	}
	var picked []string
	for _, part := range strings.Split(reply, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if nums, ok := parseNumbers(part); ok {
			for _, n := range nums {
				if n < 1 || n > len(cands) {
					return nil, fmt.Errorf("no option %d; pick 1-%d or type a path", n, len(cands))
				}
				picked = append(picked, cands[n-1].Path)
			}
			continue
		}
		picked = append(picked, part)
	}
	if len(picked) == 0 {
		return nil, errors.New("enter at least one directory")
	}
	return resolveDirs(picked, home)
}

// parseNumbers accepts "2" or "1 3".
func parseNumbers(s string) ([]int, bool) {
	fields := strings.Fields(s)
	nums := make([]int, 0, len(fields))
	for _, f := range fields {
		n, err := strconv.Atoi(f)
		if err != nil {
			return nil, false
		}
		nums = append(nums, n)
	}
	return nums, true
}

// resolveDirs expands, validates and de-duplicates directories, keeping order.
func resolveDirs(paths []string, home string) ([]string, error) {
	seen := map[string]bool{}
	var out []string
	for _, p := range paths {
		abs, err := pathutil.Expand(p, home)
		if err != nil {
			return nil, fmt.Errorf("resolve %q: %w", p, err)
		}
		info, err := os.Stat(abs)
		if err != nil || !info.IsDir() {
			return nil, fmt.Errorf("%s is not a directory", p)
		}
		if !seen[abs] {
			seen[abs] = true
			out = append(out, abs)
		}
	}
	return out, nil
}

// groupsFor makes one group per root, named after its directory; clashing
// names fall back to the "~" path.
func groupsFor(roots []string, home string) []config.Group {
	count := map[string]int{}
	for _, r := range roots {
		count[filepath.Base(r)]++
	}
	groups := make([]config.Group, len(roots))
	for i, r := range roots {
		short := pathutil.Contract(r, home)
		name := filepath.Base(r)
		if count[name] > 1 {
			name = short
		}
		groups[i] = config.Group{Name: name, Paths: []string{short}}
	}
	return groups
}

func candidatePaths(cands []scanner.Candidate) []string {
	out := make([]string, len(cands))
	for i, c := range cands {
		out[i] = c.Path
	}
	return out
}

func contractAll(paths []string, home string) []string {
	out := make([]string, len(paths))
	for i, p := range paths {
		out[i] = pathutil.Contract(p, home)
	}
	return out
}
