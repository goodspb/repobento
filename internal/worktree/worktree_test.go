package worktree

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/goodspb/repobento/internal/testutil"
	"github.com/goodspb/repobento/internal/workspace"
)

// setup makes two real repositories and a workspace root that lists them.
func setup(t *testing.T) (root, api, web string, res []workspace.Resolution) {
	t.Helper()
	base := t.TempDir()
	api = testutil.GitRepo(t, base, "code/api", "git@github.com:acme/api.git")
	web = testutil.GitRepo(t, base, "code/web", "git@github.com:acme/web.git")
	root = filepath.Join(base, "team")
	if err := os.Mkdir(root, 0o755); err != nil {
		t.Fatal(err)
	}
	res = []workspace.Resolution{
		{Entry: workspace.Entry{Name: "api"}, Status: workspace.StatusOK, Path: api},
		{Entry: workspace.Entry{Name: "web"}, Status: workspace.StatusOK, Path: web},
	}
	return root, api, web, res
}

func branches(t *testing.T, repo string) string {
	t.Helper()
	return testutil.Git(t, repo, "branch", "--format=%(refname:short)")
}

func TestAddListRemove(t *testing.T) {
	root, api, web, res := setup(t)

	made, err := Add(root, "feat-x", res, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(made) != 2 || !made[0].NewBranch || made[0].Base != "HEAD" || made[1].Branch != "feat-x" {
		t.Fatalf("created: %+v", made)
	}
	dir := Dir(root, "feat-x")
	for _, name := range []string{"api", "web"} {
		got := testutil.Git(t, filepath.Join(dir, name), "rev-parse", "--abbrev-ref", "HEAD")
		if got != "feat-x" {
			t.Errorf("%s is on %q", name, got)
		}
	}

	testutil.WriteFile(t, dir, "api/new.txt", "x")
	tasks, err := List(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) != 1 || tasks[0].Name != "feat-x" || len(tasks[0].Checkouts) != 2 {
		t.Fatalf("tasks: %+v", tasks)
	}
	if c := tasks[0].Checkouts[0]; c.Name != "api" || c.Branch != "feat-x" || c.Changes != 1 {
		t.Errorf("api checkout: %+v", c)
	}
	if err := os.Remove(filepath.Join(dir, "api", "new.txt")); err != nil {
		t.Fatal(err)
	}

	testutil.WriteFile(t, dir, "CLAUDE.local.md", "generated")
	removed, err := Remove(root, "feat-x", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(removed) != 2 {
		t.Errorf("removed: %+v", removed)
	}
	if _, err := os.Stat(filepath.Join(root, workspace.WorktreesDir)); !os.IsNotExist(err) {
		t.Errorf(".worktrees still exists: %v", err)
	}
	for _, repo := range []string{api, web} {
		if !strings.Contains(branches(t, repo), "feat-x") {
			t.Errorf("branch feat-x was deleted from %s", repo)
		}
		if list := testutil.Git(t, repo, "worktree", "list"); strings.Count(list, "\n") != 0 {
			t.Errorf("worktrees left in %s:\n%s", repo, list)
		}
	}
	if tasks, err := List(root); err != nil || len(tasks) != 0 {
		t.Errorf("after remove: %+v, %v", tasks, err)
	}
}

func TestAddSubsetExistingBranchAndBase(t *testing.T) {
	root, api, web, res := setup(t)
	testutil.Git(t, web, "branch", "fix")
	testutil.WriteFile(t, api, "second.txt", "x")
	testutil.Git(t, api, "add", "-A")
	testutil.Git(t, api, "commit", "-q", "-m", "second")

	made, err := Add(root, "fix", res, Options{Projects: []string{"web", "web"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(made) != 1 || made[0].Name != "web" || made[0].NewBranch {
		t.Fatalf("created: %+v", made)
	}

	made, err = Add(root, "old", res, Options{Projects: []string{"api"}, Branch: "feature/old", Base: "HEAD~1"})
	if err != nil {
		t.Fatal(err)
	}
	if made[0].Branch != "feature/old" || made[0].Base != "HEAD~1" {
		t.Fatalf("created: %+v", made)
	}
	if _, err := os.Stat(filepath.Join(Dir(root, "old"), "api", "second.txt")); !os.IsNotExist(err) {
		t.Errorf("worktree did not start from --base: %v", err)
	}

	got := TaskResolutions(Dir(root, "fix"), res)
	if got[0].Status != workspace.StatusOK || got[0].Path != api {
		t.Errorf("api should keep its main checkout: %+v", got[0])
	}
	if got[1].Status != workspace.StatusWorktree || got[1].Path != filepath.Join(Dir(root, "fix"), "web") {
		t.Errorf("web should point at the worktree: %+v", got[1])
	}
	if res[1].Status != workspace.StatusOK {
		t.Error("TaskResolutions changed its input")
	}
}

func TestAddRollsBack(t *testing.T) {
	root, api, web, res := setup(t)
	// web has the branch checked out already, so git refuses the second worktree.
	testutil.Git(t, web, "checkout", "-q", "-b", "busy")

	_, err := Add(root, "busy", res, Options{})
	if err == nil || !strings.Contains(err.Error(), "web:") {
		t.Fatalf("err = %v", err)
	}
	if _, err := os.Stat(Dir(root, "busy")); !os.IsNotExist(err) {
		t.Errorf("task folder left behind: %v", err)
	}
	if strings.Contains(branches(t, api), "busy") {
		t.Error("new branch left behind in api")
	}
	if list := testutil.Git(t, api, "worktree", "list"); strings.Count(list, "\n") != 0 {
		t.Errorf("worktree left behind in api:\n%s", list)
	}
}

func TestAddErrors(t *testing.T) {
	root, _, _, res := setup(t)
	missing := append(append([]workspace.Resolution{}, res...),
		workspace.Resolution{Entry: workspace.Entry{Name: "gone"}, Status: workspace.StatusMissing})
	if err := os.MkdirAll(Dir(root, "taken"), 0o755); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name, task string
		res        []workspace.Resolution
		opts       Options
		want       string
	}{
		{"bad task name", "Feat X", res, Options{}, "task name"},
		{"path in task name", "../x", res, Options{}, "task name"},
		{"task exists", "taken", res, Options{}, "already exists"},
		{"bad branch", "ok", res, Options{Branch: "a..b"}, "branch name"},
		{"unknown project", "ok", res, Options{Projects: []string{"nope"}}, `no project "nope"`},
		{"missing project", "ok", missing, Options{}, `"gone" is missing`},
		{"empty workspace", "ok", nil, Options{}, "no projects"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Add(root, tt.task, tt.res, tt.opts)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want %q", err, tt.want)
			}
			if tt.task == "ok" {
				if _, err := os.Stat(Dir(root, "ok")); !os.IsNotExist(err) {
					t.Errorf("task folder created: %v", err)
				}
			}
		})
	}
}

func TestRemoveDirty(t *testing.T) {
	root, _, web, res := setup(t)
	if _, err := Add(root, "wip", res, Options{}); err != nil {
		t.Fatal(err)
	}
	dir := Dir(root, "wip")
	testutil.WriteFile(t, dir, "web/README.md", "changed")

	_, err := Remove(root, "wip", false)
	if err == nil || !strings.Contains(err.Error(), "web: 1 uncommitted changes") {
		t.Fatalf("err = %v", err)
	}
	for _, name := range []string{"api", "web"} {
		if !isWorktree(filepath.Join(dir, name)) {
			t.Errorf("%s was removed although remove refused", name)
		}
	}

	if _, err := Remove(root, "wip", true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("task folder still exists: %v", err)
	}
	if !strings.Contains(branches(t, web), "wip") {
		t.Error("forced remove deleted the branch")
	}
}

func TestRemoveRefusals(t *testing.T) {
	root, _, _, res := setup(t)
	if _, err := Remove(root, "nope", false); err == nil || !strings.Contains(err.Error(), `no task "nope"`) {
		t.Errorf("unknown task: %v", err)
	}
	if _, err := Remove(root, "../team", false); err == nil || !strings.Contains(err.Error(), "task name") {
		t.Errorf("path as task: %v", err)
	}

	if _, err := Add(root, "nested", res, Options{Projects: []string{"api"}}); err != nil {
		t.Fatal(err)
	}
	clone := testutil.GitRepo(t, Dir(root, "nested"), "scratch", "")
	_, err := Remove(root, "nested", false)
	if err == nil || !strings.Contains(err.Error(), "not its worktrees: scratch") {
		t.Fatalf("err = %v", err)
	}
	if _, err := os.Stat(filepath.Join(clone, "README.md")); err != nil {
		t.Errorf("the nested repository was touched: %v", err)
	}
	if !isWorktree(filepath.Join(Dir(root, "nested"), "api")) {
		t.Error("the worktree was removed although remove refused")
	}
}

func TestListEmpty(t *testing.T) {
	tasks, err := List(t.TempDir())
	if err != nil || tasks != nil {
		t.Errorf("got %+v, %v", tasks, err)
	}
}
