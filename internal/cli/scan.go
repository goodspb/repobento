package cli

import (
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/spf13/cobra"

	"github.com/goodspb/repobento/internal/config"
	"github.com/goodspb/repobento/internal/extract"
	"github.com/goodspb/repobento/internal/fsutil"
	"github.com/goodspb/repobento/internal/pathutil"
	"github.com/goodspb/repobento/internal/render"
	"github.com/goodspb/repobento/internal/scanner"
)

type scanFlags struct {
	maxDepth int
	output   string
}

// scanPlan is a fully resolved scan: absolute paths, effective settings.
type scanPlan struct {
	roots     []string
	exclude   []string
	maxDepth  int
	mdPath    string
	groups    []render.Group
	overrides map[string]config.Override
	targets   map[string]string
}

func (a *app) scanCmd() *cobra.Command {
	var f scanFlags
	cmd := &cobra.Command{
		Use:   "scan [dir...]",
		Short: "Scan directories for projects and write the index",
		Long: "Scan directories for git repositories and write projects.md and projects.json.\n" +
			"Without arguments, the roots from the config file are scanned.",
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.runScan(cmd, args, f)
		},
	}
	cmd.Flags().IntVar(&f.maxDepth, "max-depth", 0, "maximum directory depth (default from config, 4)")
	cmd.Flags().StringVarP(&f.output, "output", "o", "", "Markdown output path (default from config)")
	return cmd
}

func (a *app) refreshCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "refresh",
		Short: "Re-scan the configured roots (same as scan with no arguments)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return a.runScan(cmd, nil, scanFlags{})
		},
	}
}

func (a *app) runScan(cmd *cobra.Command, args []string, f scanFlags) error {
	home, err := homeDir()
	if err != nil {
		return err
	}
	cfg, err := a.loadConfig(home, cmd.ErrOrStderr())
	if err != nil {
		return err
	}
	plan, err := buildPlan(cfg, args, f, home)
	if err != nil {
		return err
	}
	return executeScan(cmd.OutOrStdout(), cmd.ErrOrStderr(), plan, home)
}

func buildPlan(cfg config.Config, args []string, f scanFlags, home string) (scanPlan, error) {
	if f.maxDepth < 0 {
		return scanPlan{}, errors.New("--max-depth must be >= 0")
	}
	plan := scanPlan{maxDepth: cfg.MaxDepth, overrides: cfg.Overrides, targets: cfg.Targets}
	if f.maxDepth > 0 {
		plan.maxDepth = f.maxDepth
	}
	output := cfg.Output
	if f.output != "" {
		output = f.output
	}
	roots := args
	if len(roots) == 0 {
		roots = cfg.Roots
	}
	if len(roots) == 0 {
		return scanPlan{}, errors.New("nothing to scan: pass directories, or run `rbo setup` to configure roots")
	}

	var err error
	if plan.roots, err = expandAll(roots, home); err != nil {
		return scanPlan{}, err
	}
	if plan.exclude, err = expandAll(cfg.Exclude, home); err != nil {
		return scanPlan{}, err
	}
	if plan.mdPath, err = pathutil.Expand(output, home); err != nil {
		return scanPlan{}, fmt.Errorf("resolve output %q: %w", output, err)
	}
	if plan.groups, err = resolveGroups(cfg.Groups, home); err != nil {
		return scanPlan{}, err
	}
	return plan, nil
}

func executeScan(stdout, stderr io.Writer, plan scanPlan, home string) error {
	start := time.Now()
	dirs, err := scanner.FindRepos(plan.roots, scanner.Options{
		MaxDepth: plan.maxDepth,
		Exclude:  plan.exclude,
		OnError: func(path string, err error) {
			fmt.Fprintf(stderr, "warning: skip %s: %v\n", pathutil.Contract(path, home), err)
		},
	})
	if err != nil {
		return err
	}
	projects, unmatched := config.ApplyOverrides(extract.All(dirs, 0), plan.overrides, home)
	for _, key := range unmatched {
		fmt.Fprintf(stderr, "warning: override %q matches no scanned project\n", key)
	}

	now := time.Now()
	jsonData, err := render.JSON(projects, now)
	if err != nil {
		return err
	}
	md := render.Markdown(projects, plan.groups, home, now)
	if err := fsutil.WriteAtomic(plan.mdPath, []byte(md), 0o644); err != nil {
		return err
	}
	if err := fsutil.WriteAtomic(render.JSONPath(plan.mdPath), jsonData, 0o644); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "Indexed %d projects in %s → %s\n",
		len(projects), time.Since(start).Round(time.Millisecond), pathutil.Contract(plan.mdPath, home))
	refreshInlineBlocks(stdout, stderr, home, plan.targets, render.Index{GeneratedAt: now, Projects: projects}, plan.groups)
	return nil
}

func expandAll(paths []string, home string) ([]string, error) {
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		abs, err := pathutil.Expand(p, home)
		if err != nil {
			return nil, fmt.Errorf("resolve %q: %w", p, err)
		}
		out = append(out, abs)
	}
	return out, nil
}
