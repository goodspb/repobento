package worktree

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/goodspb/repobento/internal/workspace"
)

// Checkout is one worktree in a task folder, as inspected before listing
// or removing it.
type Checkout struct {
	Name     string // folder name, which is the manifest name
	Path     string
	Branch   string   // "HEAD" when detached
	Changes  int      // uncommitted changes, untracked files included
	Orphans  int      // commits on a detached HEAD that no branch, tag or remote has
	Ops      []string // in-progress operations and locks, e.g. "rebase", "locked"
	Nested   []string // git repositories inside the worktree, relative paths
	Ignored  int      // ignored files and folders, deleted with the worktree
	Err      error    // git could not inspect the worktree (e.g. its repository is gone)
	Locked   bool
	Detached bool
}

// Task is one folder under the workspace's .worktrees directory.
type Task struct {
	Name      string
	Dir       string
	Checkouts []Checkout
}

// Dir is the folder of task in the workspace at root.
func Dir(root, task string) string {
	return filepath.Join(root, workspace.WorktreesDir, task)
}

// ValidateName checks a task name, which becomes a folder name.
func ValidateName(task string) error {
	if !workspace.ValidName(task) {
		return fmt.Errorf("task name %q: use lower-case letters, digits, '.', '_' or '-' (pass --branch for another branch name)", task)
	}
	return nil
}

// List returns the tasks in the workspace at root. A worktree git cannot
// inspect is listed with Err set rather than failing the listing.
func List(root string) ([]Task, error) {
	base := filepath.Join(root, workspace.WorktreesDir)
	entries, err := os.ReadDir(base)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", base, err)
	}
	var tasks []Task
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(base, e.Name())
		c, err := readTask(dir, e.Name())
		if err != nil {
			return nil, err
		}
		tasks = append(tasks, Task{Name: e.Name(), Dir: dir, Checkouts: c.worktrees})
	}
	return tasks, nil
}

// TaskResolutions points every project with a worktree in dir at that
// worktree. The other projects keep their main checkouts.
func TaskResolutions(dir string, res []workspace.Resolution) []workspace.Resolution {
	out := make([]workspace.Resolution, len(res))
	for i, r := range res {
		path := filepath.Join(dir, r.Entry.Name)
		if isWorktree(path) {
			r.Status, r.Path, r.Candidates, r.Note = workspace.StatusWorktree, path, nil, ""
		}
		out[i] = r
	}
	return out
}

// isWorktree reports whether path is a linked worktree, whose .git is a file.
func isWorktree(path string) bool {
	info, err := os.Lstat(filepath.Join(path, ".git"))
	return err == nil && info.Mode().IsRegular()
}
