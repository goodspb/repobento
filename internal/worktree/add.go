package worktree

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/goodspb/repobento/internal/workspace"
)

// Options controls Add.
type Options struct {
	Branch   string   // default: the task name
	Base     string   // start point of new branches; default: HEAD of each main checkout
	Projects []string // manifest names; default: every project in the workspace
}

// BranchFor is the branch a task uses.
func BranchFor(task string, opts Options) string {
	if opts.Branch != "" {
		return opts.Branch
	}
	return task
}

// Created describes one worktree made by Add.
type Created struct {
	Name      string // manifest name
	Path      string // the worktree
	Repo      string // the main checkout it belongs to
	Branch    string
	NewBranch bool   // false when the branch already existed
	Base      string // start point of a new branch
}

// Add creates the task folder and a worktree for each chosen project on the
// task's branch. If any project fails, the worktrees and branches made so
// far are removed again.
func Add(root, task string, res []workspace.Resolution, opts Options) ([]Created, error) {
	if err := ValidateName(task); err != nil {
		return nil, err
	}
	dir := Dir(root, task)
	if _, err := os.Lstat(dir); err == nil {
		return nil, fmt.Errorf("task %q already exists in %s; remove it first with `rbo worktree remove %s`", task, dir, task)
	}
	branch := BranchFor(task, opts)
	if err := checkRefArg("branch name", branch); err != nil {
		return nil, err
	}
	if _, err := git(root, "check-ref-format", "--branch", branch); err != nil {
		return nil, fmt.Errorf("branch name %q: %w", branch, err)
	}
	if err := checkRefArg("--base", opts.Base); err != nil {
		return nil, err
	}
	chosen, err := pick(res, opts.Projects)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create task folder: %w", err)
	}
	var made []Created
	for _, r := range chosen {
		c, err := addOne(dir, r, branch, opts.Base)
		if err != nil {
			rollback(dir, made)
			return nil, fmt.Errorf("%s: %w", r.Entry.Name, err)
		}
		made = append(made, c)
	}
	return made, nil
}

// checkRefArg rejects values git would read as an option.
func checkRefArg(what, v string) error {
	if strings.HasPrefix(v, "-") {
		return fmt.Errorf("%s %q must not start with '-'", what, v)
	}
	return nil
}

// pick returns the resolutions named (all when names is empty); each must
// be found on this machine.
func pick(res []workspace.Resolution, names []string) ([]workspace.Resolution, error) {
	if len(res) == 0 {
		return nil, errors.New("the workspace has no projects; add some with `rbo add`")
	}
	if len(names) == 0 {
		for _, r := range res {
			names = append(names, r.Entry.Name)
		}
	}
	var out []workspace.Resolution
	seen := map[string]bool{}
	for _, n := range names {
		if seen[n] {
			continue
		}
		seen[n] = true
		i := indexOf(res, n)
		if i < 0 {
			return nil, fmt.Errorf("no project %q in the workspace; see `rbo status`", n)
		}
		if !res[i].Found() {
			return nil, fmt.Errorf("project %q is %s on this machine; see `rbo status`, or leave it out with -p", n, res[i].Status)
		}
		out = append(out, res[i])
	}
	return out, nil
}

func indexOf(res []workspace.Resolution, name string) int {
	for i, r := range res {
		if r.Entry.Name == name {
			return i
		}
	}
	return -1
}

func addOne(dir string, r workspace.Resolution, branch, base string) (Created, error) {
	c := Created{Name: r.Entry.Name, Path: filepath.Join(dir, r.Entry.Name), Repo: r.Path, Branch: branch}
	if branchExists(c.Repo, branch) {
		_, err := git(c.Repo, "worktree", "add", c.Path, branch)
		return c, err
	}
	c.NewBranch, c.Base = true, base
	if c.Base == "" {
		c.Base = "HEAD"
	}
	if _, err := git(c.Repo, "rev-parse", "--verify", "--quiet", "--end-of-options", c.Base+"^{commit}"); err != nil {
		return c, fmt.Errorf("--base %q is not a commit in %s", c.Base, c.Repo)
	}
	if _, err := git(c.Repo, "worktree", "add", "-b", branch, c.Path, c.Base); err != nil {
		// git may have created the branch before failing to check it out.
		undo(c)
		return c, err
	}
	return c, nil
}

// rollback undoes Add. The worktrees are brand new, so nothing is lost.
func rollback(dir string, made []Created) {
	for _, c := range made {
		_, _ = git(c.Repo, "worktree", "remove", "--force", c.Path)
		undo(c)
	}
	_ = os.RemoveAll(dir)
}

// undo deletes a branch Add created and prunes stale worktree records.
func undo(c Created) {
	if c.NewBranch && branchExists(c.Repo, c.Branch) {
		_, _ = git(c.Repo, "branch", "-D", c.Branch)
	}
	_, _ = git(c.Repo, "worktree", "prune")
}
