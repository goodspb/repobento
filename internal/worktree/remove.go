package worktree

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Remove deletes the worktrees of task and then its folder. Branches are
// always kept. Everything is checked before anything is deleted:
//
//   - git repositories inside the task (other than its worktrees), including
//     ones in ignored folders, are never deleted, even with force;
//   - without force, it refuses on uncommitted changes, commits that only a
//     detached HEAD holds, in-progress operations, locked or broken
//     worktrees, and files in the task folder that repobento did not write.
//
// Ignored files are deleted with their worktree, as `git worktree remove`
// does.
func Remove(root, task string, force bool) ([]Checkout, error) {
	if err := ValidateName(task); err != nil {
		return nil, err
	}
	dir := Dir(root, task)
	if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
		return nil, fmt.Errorf("no task %q; see `rbo worktree list`", task)
	}
	c, err := readTask(dir, task)
	if err != nil {
		return nil, err
	}
	if err := checkRemovable(c, force); err != nil {
		return nil, err
	}
	for i, wt := range c.worktrees {
		if err := removeWorktree(wt, force); err != nil {
			return nil, fmt.Errorf("%s: %w (removed %d of %d worktrees; fix this and run remove again)", wt.Name, err, i, len(c.worktrees))
		}
	}
	if err := os.RemoveAll(dir); err != nil {
		return nil, fmt.Errorf("delete %s: %w", dir, err)
	}
	_ = os.Remove(filepath.Dir(dir)) // drop .worktrees once it is empty
	return c.worktrees, nil
}

// checkRemovable returns an error listing every reason not to remove.
func checkRemovable(c taskContents, force bool) error {
	repos, blockers := removeBlockers(c)
	if len(repos) > 0 {
		return fmt.Errorf("the task holds git repositories that are not its worktrees: %s; move them out of the task folder, then run remove again",
			strings.Join(repos, ", "))
	}
	if force || len(blockers) == 0 {
		return nil
	}
	return errors.New("not removed:\n  " + strings.Join(blockers, "\n  ") +
		"\ncommit or move your work, or pass --force to discard it (branches are kept either way)")
}

// removeBlockers lists the git repositories in the task that are not its
// worktrees, which nothing removes, and what removing without force would
// lose.
func removeBlockers(c taskContents) (repos, blockers []string) {
	repos = append(repos, c.repos...)
	for _, wt := range c.worktrees {
		for _, n := range wt.Nested {
			repos = append(repos, filepath.Join(wt.Name, n))
		}
		blockers = append(blockers, reasons(wt)...)
	}
	if len(c.foreign) > 0 {
		blockers = append(blockers, "files not written by repobento: "+strings.Join(c.foreign, ", "))
	}
	return repos, blockers
}

// reasons lists what would be lost by removing wt.
func reasons(wt Checkout) []string {
	var out []string
	if wt.Err != nil {
		out = append(out, fmt.Sprintf("%s: cannot be inspected (%v)", wt.Name, wt.Err))
	}
	if wt.Changes > 0 {
		out = append(out, fmt.Sprintf("%s: %d uncommitted changes", wt.Name, wt.Changes))
	}
	if wt.Orphans > 0 {
		out = append(out, fmt.Sprintf("%s: %d commits on a detached HEAD that no branch holds", wt.Name, wt.Orphans))
	}
	if len(wt.Ops) > 0 {
		out = append(out, fmt.Sprintf("%s: %s in progress", wt.Name, strings.Join(wt.Ops, ", ")))
	}
	return out
}

// removeWorktree removes one worktree. A worktree git cannot inspect (its
// repository was moved or deleted) is deleted as a folder; checkRemovable
// has made sure it holds no repository.
func removeWorktree(wt Checkout, force bool) error {
	if wt.Err != nil {
		return os.RemoveAll(wt.Path)
	}
	args := []string{"worktree", "remove"}
	if force {
		args = append(args, "--force")
		if wt.Locked {
			args = append(args, "--force")
		}
	}
	_, err := git(wt.Path, append(args, wt.Path)...)
	return err
}
