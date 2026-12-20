package cli

import (
	"fmt"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/goodspb/repobento/internal/pathutil"
	"github.com/goodspb/repobento/internal/workspace"
	"github.com/goodspb/repobento/internal/worktree"
)

func (a *app) worktreeCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "worktree",
		Short: "Work on a task across several projects at once, in git worktrees",
		Long: "A task is a folder under the workspace's " + workspace.WorktreesDir + " directory with one git\n" +
			"worktree per project, all on the task's branch. Each task gets its own CLAUDE.local.md\n" +
			"and .code-workspace, so several tasks can run side by side in separate agent sessions.",
	}
	cmd.AddCommand(a.worktreeAddCmd(), a.worktreeListCmd(), a.worktreeRemoveCmd(), a.worktreePruneCmd())
	return cmd
}

func (a *app) worktreeAddCmd() *cobra.Command {
	var dir string
	var opts worktree.Options
	cmd := &cobra.Command{
		Use:   "add <task>",
		Short: "Create a task folder with a worktree of each project on a new branch",
		Long: "Creates " + workspace.WorktreesDir + "/<task> in the workspace and, for each project (or each\n" +
			"-p project), a git worktree on branch <task>. The branch is created from the main\n" +
			"checkout's HEAD (or --base), or checked out if it already exists. Projects left\n" +
			"out stay listed with their main checkout, for reading. Nothing is fetched.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.runWorktreeAdd(cmd, dir, args[0], opts)
		},
	}
	dirFlag(cmd, &dir)
	cmd.Flags().StringArrayVarP(&opts.Projects, "project", "p", nil, "project to check out, by manifest name (repeatable; default: all)")
	cmd.Flags().StringVarP(&opts.Branch, "branch", "b", "", "branch name (default: the task name)")
	cmd.Flags().StringVar(&opts.Base, "base", "", "start point for new branches, e.g. origin/main (default: HEAD of each main checkout)")
	return cmd
}

func (a *app) worktreeListCmd() *cobra.Command {
	var dir, into string
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List tasks with each worktree's branch, uncommitted changes and merge state",
		Long: "Lists each task's worktrees. MERGED says whether the branch is merged into the\n" +
			"default branch (" + intoHelp + "): yes, no,\n" +
			"\"no commits\" for a branch with nothing on it yet, or ? when git cannot tell.\n" +
			"Squash and rebase merges show as no. Nothing is fetched.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			root, _, err := openWorkspace(cmd, dir)
			if err != nil {
				return err
			}
			tasks, err := worktree.List(root)
			if err != nil {
				return err
			}
			printTasks(cmd, tasks, into)
			return nil
		},
	}
	dirFlag(cmd, &dir)
	intoFlag(cmd, &into)
	return cmd
}

func (a *app) worktreeRemoveCmd() *cobra.Command {
	var dir string
	var force bool
	cmd := &cobra.Command{
		Use:   "remove <task>",
		Short: "Remove a task's worktrees and folder (branches are kept)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			root, _, err := openWorkspace(cmd, dir)
			if err != nil {
				return err
			}
			removed, err := worktree.Remove(root, args[0], force)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			for _, c := range removed {
				fmt.Fprintf(out, "Removed worktree %s (branch %s kept)\n", c.Name, c.Branch)
			}
			fmt.Fprintf(out, "Deleted %s\n", filepath.Join(workspace.WorktreesDir, args[0]))
			return nil
		},
	}
	dirFlag(cmd, &dir)
	cmd.Flags().BoolVar(&force, "force", false, "discard uncommitted changes, detached commits and other files in the task folder (never other git repositories)")
	return cmd
}

const intoHelp = "the branch origin/HEAD names, or main or master, local or on origin"

func intoFlag(cmd *cobra.Command, into *string) {
	cmd.Flags().StringVar(into, "into", "", "branch to check merges against, e.g. origin/develop (default: "+intoHelp+")")
}

func (a *app) worktreePruneCmd() *cobra.Command {
	var dir, into string
	var dryRun bool
	cmd := &cobra.Command{
		Use:   "prune",
		Short: "Remove the tasks whose branches are all merged (branches are kept)",
		Long: "Removes every task whose worktrees are all on branches merged into the default\n" +
			"branch (" + intoHelp + ", or --into)\n" +
			"and that `rbo worktree remove` would take without --force. Other tasks are kept\n" +
			"and the reason is printed. Squash and rebase merges are not detected; remove those\n" +
			"tasks with `rbo worktree remove`. Nothing is fetched: run git fetch first to see\n" +
			"merges made on the remote.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			root, _, err := openWorkspace(cmd, dir)
			if err != nil {
				return err
			}
			results, err := worktree.Prune(root, into, dryRun)
			printPrune(cmd, results, dryRun)
			return err
		},
	}
	dirFlag(cmd, &dir)
	intoFlag(cmd, &into)
	cmd.Flags().BoolVarP(&dryRun, "dry-run", "n", false, "show what would be removed without removing anything")
	return cmd
}

func printPrune(cmd *cobra.Command, results []worktree.PruneResult, dryRun bool) {
	out := cmd.OutOrStdout()
	if len(results) == 0 {
		fmt.Fprintln(out, "No tasks; create one with `rbo worktree add <task>`.")
		return
	}
	removed := 0
	for _, r := range results {
		switch {
		case r.Removed && dryRun:
			fmt.Fprintf(out, "Would remove %s\n", r.Task)
		case r.Removed:
			fmt.Fprintf(out, "Removed %s (branches kept)\n", r.Task)
		default:
			fmt.Fprintf(out, "Kept %s: %s\n", r.Task, strings.Join(r.Reasons, "; "))
			continue
		}
		removed++
	}
	if removed == 0 {
		fmt.Fprintln(out, "No merged tasks to remove.")
	}
}

func (a *app) runWorktreeAdd(cmd *cobra.Command, dir, task string, opts worktree.Options) error {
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
	made, err := worktree.Add(root, task, res, opts)
	if err != nil {
		return err
	}
	out := cmd.OutOrStdout()
	for _, c := range made {
		if c.NewBranch {
			fmt.Fprintf(out, "Created worktree %s on new branch %s (from %s)\n", c.Name, c.Branch, c.Base)
		} else {
			note := ""
			if opts.Base != "" {
				note = " (--base does not apply)"
			}
			fmt.Fprintf(out, "Created worktree %s on existing branch %s%s\n", c.Name, c.Branch, note)
		}
	}
	// The worktrees exist from here on; say how to undo them if a later step fails.
	undo := func(err error) error {
		return fmt.Errorf("%w\nThe worktrees were created; remove them with `rbo worktree remove %s`", err, task)
	}
	if o, err := workspace.EnsureGitignore(root, m.WorkspaceName(root)); err != nil {
		return undo(err)
	} else if o != workspace.Unchanged {
		fmt.Fprintf(out, "Added %s/ to .gitignore\n", workspace.WorktreesDir)
	}
	taskDir := worktree.Dir(root, task)
	tres := worktree.TaskResolutions(taskDir, res)
	printResolutions(out, tres, e.home)
	changes, err := workspace.SyncTask(taskDir, task, worktree.BranchFor(task, opts), tres)
	if err != nil {
		return undo(err)
	}
	printChanges(out, changes, "Task files are up to date.")
	fmt.Fprintf(out, "Next: cd %s\n      then run claude, codex or gemini, or open %s in VS Code\n",
		pathutil.Contract(taskDir, e.home), workspace.CodeWorkspaceFile(task))
	return nil
}

func printTasks(cmd *cobra.Command, tasks []worktree.Task, into string) {
	out := cmd.OutOrStdout()
	if len(tasks) == 0 {
		fmt.Fprintln(out, "No tasks; create one with `rbo worktree add <task>`.")
		return
	}
	tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "TASK\tPROJECT\tBRANCH\tCHANGES\tMERGED\tNOTE")
	for _, t := range tasks {
		if len(t.Checkouts) == 0 {
			fmt.Fprintf(tw, "%s\t-\t-\t-\t-\t\n", t.Name)
			continue
		}
		for _, c := range t.Checkouts {
			branch := c.Branch
			if c.Detached {
				branch = "(detached)"
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\t%d\t%s\t%s\n", t.Name, c.Name, branch, c.Changes, mergedCell(c, into), checkoutNote(c))
		}
	}
	tw.Flush()
}

// mergedCell shows the merge state, with the target when merged and the
// reason when unknown.
func mergedCell(c worktree.Checkout, into string) string {
	m := worktree.MergeStatus(c, into)
	switch m.State {
	case worktree.Merged:
		return "yes (" + m.Into + ")"
	case worktree.MergeUnknown:
		return "? (" + m.Note + ")"
	}
	return m.State.String()
}

func checkoutNote(c worktree.Checkout) string {
	if c.Err != nil {
		return "cannot inspect: " + c.Err.Error()
	}
	var notes []string
	if c.Orphans > 0 {
		notes = append(notes, fmt.Sprintf("%d commits on no branch", c.Orphans))
	}
	notes = append(notes, c.Ops...)
	if len(c.Nested) > 0 {
		notes = append(notes, "holds other repositories: "+strings.Join(c.Nested, ", "))
	}
	return strings.Join(notes, "; ")
}
