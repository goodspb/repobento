package worktree

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/goodspb/repobento/internal/testutil"
	"github.com/goodspb/repobento/internal/workspace"
)

// addTask creates task with every project and returns the task folder.
func addTask(t *testing.T, root, task string, res []workspace.Resolution) string {
	t.Helper()
	if _, err := Add(root, task, res, Options{}); err != nil {
		t.Fatal(err)
	}
	return Dir(root, task)
}

// mustRefuse checks that Remove fails with want and leaves the task alone.
func mustRefuse(t *testing.T, root, task string, force bool, want string) {
	t.Helper()
	_, err := Remove(root, task, force)
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("Remove(force=%v) err = %v, want %q", force, err, want)
	}
	for _, name := range []string{"api", "web"} {
		if !isWorktree(filepath.Join(Dir(root, task), name)) {
			t.Fatalf("%s was removed although remove refused", name)
		}
	}
}

func mustRemove(t *testing.T, root, task string, force bool) {
	t.Helper()
	if _, err := Remove(root, task, force); err != nil {
		t.Fatalf("Remove(force=%v): %v", force, err)
	}
	if _, err := os.Stat(Dir(root, task)); !os.IsNotExist(err) {
		t.Fatalf("task folder still exists: %v", err)
	}
}

func TestRemoveNeverDeletesNestedRepos(t *testing.T) {
	root, api, _, res := setup(t)
	testutil.WriteFile(t, api, ".gitignore", "vendor/\n")
	testutil.Git(t, api, "add", "-A")
	testutil.Git(t, api, "commit", "-q", "-m", "ignore vendor")
	dir := addTask(t, root, "t", res)
	// An ignored clone: git status hides it and `git worktree remove` would
	// delete it without --force.
	testutil.GitRepo(t, dir, "api/vendor/lib", "")

	mustRefuse(t, root, "t", false, "not its worktrees: "+filepath.Join("api", "vendor", "lib"))
	mustRefuse(t, root, "t", true, "not its worktrees")
}

func TestRemoveIgnoredFilesGoWithTheWorktree(t *testing.T) {
	root, api, _, res := setup(t)
	testutil.WriteFile(t, api, ".gitignore", "node_modules/\n")
	testutil.Git(t, api, "add", "-A")
	testutil.Git(t, api, "commit", "-q", "-m", "ignore node_modules")
	dir := addTask(t, root, "t", res)
	testutil.WriteFile(t, dir, "api/node_modules/x/index.js", "x")

	tasks, err := List(root)
	if err != nil {
		t.Fatal(err)
	}
	if c := tasks[0].Checkouts[0]; c.Changes != 0 || c.Ignored != 1 {
		t.Errorf("api: %+v", c)
	}
	mustRemove(t, root, "t", false)
}

func TestRemoveDetachedCommits(t *testing.T) {
	root, _, web, res := setup(t)
	dir := addTask(t, root, "t", res)
	wt := filepath.Join(dir, "web")
	testutil.Git(t, wt, "switch", "-q", "--detach")
	testutil.Git(t, wt, "commit", "-q", "--allow-empty", "-m", "lost")

	mustRefuse(t, root, "t", false, "web: 1 commits on a detached HEAD")
	mustRemove(t, root, "t", true)
	if !strings.Contains(branches(t, web), "t") {
		t.Error("branch deleted")
	}
}

func TestRemoveDetachedWithoutNewCommits(t *testing.T) {
	root, _, _, res := setup(t)
	dir := addTask(t, root, "t", res)
	testutil.Git(t, filepath.Join(dir, "web"), "switch", "-q", "--detach")
	mustRemove(t, root, "t", false)
}

func TestRemoveLocked(t *testing.T) {
	root, api, _, res := setup(t)
	dir := addTask(t, root, "t", res)
	testutil.Git(t, api, "worktree", "lock", filepath.Join(dir, "api"))

	mustRefuse(t, root, "t", false, "api: locked in progress")
	mustRemove(t, root, "t", true)
}

func TestRemoveForeignFiles(t *testing.T) {
	root, _, _, res := setup(t)
	dir := addTask(t, root, "t", res)
	testutil.WriteFile(t, dir, "CLAUDE.local.md", "generated")
	testutil.WriteFile(t, dir, ".claude/settings.local.json", "{}")
	testutil.WriteFile(t, dir, "t.code-workspace", "{}")
	testutil.WriteFile(t, dir, "plan.md", "my notes")

	mustRefuse(t, root, "t", false, "files not written by repobento: plan.md")
	mustRemove(t, root, "t", true)
}

func TestRemoveBrokenWorktree(t *testing.T) {
	root, api, _, res := setup(t)
	addTask(t, root, "t", res)
	if err := os.RemoveAll(api); err != nil { // the main checkout is gone
		t.Fatal(err)
	}

	_, err := Remove(root, "t", false)
	if err == nil || !strings.Contains(err.Error(), "api: cannot be inspected") {
		t.Fatalf("err = %v", err)
	}
	tasks, err := List(root)
	if err != nil || tasks[0].Checkouts[0].Err == nil {
		t.Fatalf("list should report the broken worktree: %+v, %v", tasks, err)
	}
	mustRemove(t, root, "t", true)
}

func TestOperations(t *testing.T) {
	gitDir := t.TempDir()
	if ops, locked := operations(gitDir); len(ops) != 0 || locked {
		t.Errorf("clean: %v %v", ops, locked)
	}
	for _, f := range []string{"rebase-merge/x", "rebase-apply/x", "MERGE_HEAD", "BISECT_LOG", "locked"} {
		testutil.WriteFile(t, gitDir, f, "x")
	}
	ops, locked := operations(gitDir)
	if strings.Join(ops, ",") != "rebase,merge,bisect,locked" || !locked {
		t.Errorf("got %v %v", ops, locked)
	}
}

func TestAddOneDropsBranchWhenCheckoutFails(t *testing.T) {
	root, api, _, res := setup(t)
	dir := Dir(root, "t")
	testutil.WriteFile(t, dir, "api/occupied.txt", "x") // git refuses a non-empty target

	if _, err := addOne(dir, res[0], "t", ""); err == nil {
		t.Fatal("addOne succeeded into a non-empty folder")
	}
	if strings.Contains(branches(t, api), "t") {
		t.Errorf("branch left behind:\n%s", branches(t, api))
	}
}

func TestAddBase(t *testing.T) {
	root, _, web, res := setup(t)
	tests := []struct{ name, base, want string }{
		{"option-like", "-x", "must not start with '-'"},
		{"not a commit", "nope", `--base "nope" is not a commit`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Add(root, "b", res, Options{Base: tt.base})
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want %q", err, tt.want)
			}
			if strings.Contains(branches(t, web), "b") {
				t.Error("branch left behind")
			}
		})
	}
	if _, err := Add(root, "b", res, Options{Branch: "-b"}); err == nil || !strings.Contains(err.Error(), "must not start with '-'") {
		t.Errorf("option-like branch: %v", err)
	}
}
