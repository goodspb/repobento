package worktree

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/goodspb/repobento/internal/workspace"
)

// taskContents sorts what a task folder holds.
type taskContents struct {
	worktrees []Checkout
	owned     []string // files and folders repobento writes there
	foreign   []string // anything else the user or a tool put there
	repos     []string // git repositories that are not task worktrees
}

func readTask(dir, task string) (taskContents, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return taskContents{}, fmt.Errorf("read %s: %w", dir, err)
	}
	owned := map[string]bool{
		workspace.ClaudeLocalFile:         true,
		".claude":                         true,
		workspace.CodeWorkspaceFile(task): true,
		workspace.LocalProjectsDir:        true,
		".gemini":                         true,
		".codex":                          true,
		"AGENTS.md":                       true,
		"GEMINI.md":                       true,
	}
	var c taskContents
	for _, e := range entries {
		name, path := e.Name(), filepath.Join(dir, e.Name())
		switch {
		case e.IsDir() && isWorktree(path):
			c.worktrees = append(c.worktrees, inspect(name, path))
		case owned[name]:
			c.owned = append(c.owned, name)
		default:
			c.foreign = append(c.foreign, name)
			if e.IsDir() {
				for _, r := range findRepos(path, false) {
					c.repos = append(c.repos, filepath.Join(name, r))
				}
			}
		}
	}
	return c, nil
}

// inspect gathers everything remove needs to know about one worktree.
// It only reads.
func inspect(name, path string) Checkout {
	c := Checkout{Name: name, Path: path}
	branch, err := git(path, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		c.Err = err
		c.Nested = findRepos(path, true)
		return c
	}
	c.Branch, c.Detached = branch, branch == "HEAD"
	if c.Detached {
		n, err := git(path, "rev-list", "--count", "HEAD", "--not", "--branches", "--remotes", "--tags")
		if err != nil {
			c.Err = err
			return c
		}
		c.Orphans, _ = strconv.Atoi(n)
	}
	gitDir, err := git(path, "rev-parse", "--absolute-git-dir")
	if err != nil {
		c.Err = err
		return c
	}
	c.Ops, c.Locked = operations(gitDir)
	if err := readStatus(&c); err != nil {
		c.Err = err
	}
	return c
}

// readStatus counts changes and ignored entries, and looks for git
// repositories inside untracked or ignored folders, which `git worktree
// remove` would delete along with the worktree.
func readStatus(c *Checkout) error {
	out, err := gitRaw(c.Path, "status", "--porcelain=v1", "-z", "--ignored=matching", "--untracked-files=normal")
	if err != nil {
		return err
	}
	recs := strings.Split(out, "\x00")
	for i := 0; i < len(recs); i++ {
		rec := recs[i]
		if len(rec) < 4 {
			continue
		}
		code, rel := rec[:2], rec[3:]
		switch {
		case code == "!!":
			c.Ignored++
		default:
			c.Changes++
			if code[0] == 'R' || code[0] == 'C' {
				i++ // the next record is the rename's source path
			}
		}
		if (code == "!!" || code == "??") && strings.HasSuffix(rel, "/") {
			for _, r := range findRepos(filepath.Join(c.Path, filepath.FromSlash(rel)), false) {
				c.Nested = append(c.Nested, filepath.Join(filepath.FromSlash(strings.TrimSuffix(rel, "/")), r))
			}
		}
	}
	return nil
}

// operations reports in-progress git operations and the lock of the
// worktree whose git directory is gitDir.
func operations(gitDir string) ([]string, bool) {
	markers := []struct{ file, op string }{
		{"rebase-merge", "rebase"}, {"rebase-apply", "rebase"}, {"MERGE_HEAD", "merge"},
		{"CHERRY_PICK_HEAD", "cherry-pick"}, {"REVERT_HEAD", "revert"}, {"BISECT_LOG", "bisect"},
	}
	var ops []string
	for _, m := range markers {
		if _, err := os.Lstat(filepath.Join(gitDir, m.file)); err == nil && !slices.Contains(ops, m.op) {
			ops = append(ops, m.op)
		}
	}
	_, err := os.Lstat(filepath.Join(gitDir, "locked"))
	locked := err == nil
	if locked {
		ops = append(ops, "locked")
	}
	return ops, locked
}

// findRepos lists the git repositories under dir, as paths relative to it
// ("." for dir itself). With skipRoot, dir's own .git file is not counted,
// for walking a worktree. Unreadable folders are skipped.
func findRepos(dir string, skipRoot bool) []string {
	var out []string
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.Name() != ".git" {
			return nil
		}
		parent := filepath.Dir(p)
		if !(skipRoot && parent == dir) {
			rel, _ := filepath.Rel(dir, parent)
			out = append(out, rel)
		}
		if d.IsDir() {
			return fs.SkipDir
		}
		return nil
	})
	return out
}
