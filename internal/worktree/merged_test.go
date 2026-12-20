package worktree

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/goodspb/repobento/internal/testutil"
)

// commit makes a commit in the worktree or repository at dir.
func commit(t *testing.T, dir, file string) {
	t.Helper()
	testutil.WriteFile(t, dir, file, file)
	testutil.Git(t, dir, "add", "-A")
	testutil.Git(t, dir, "commit", "-q", "-m", "add "+file)
}

func checkoutOf(t *testing.T, root, task, name string) Checkout {
	t.Helper()
	tasks, err := List(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, tk := range tasks {
		for _, c := range tk.Checkouts {
			if tk.Name == task && c.Name == name {
				return c
			}
		}
	}
	t.Fatalf("no checkout %s/%s", task, name)
	return Checkout{}
}

func TestMergeStatus(t *testing.T) {
	tests := []struct {
		name     string
		prepare  func(t *testing.T, api, wt string)
		into     string
		want     MergeState
		wantInto string
		wantNote string
	}{
		{"fresh branch", func(*testing.T, string, string) {}, "", NoCommits, "main", ""},
		{"unmerged commit", func(t *testing.T, _, wt string) { commit(t, wt, "a.txt") }, "", NotMerged, "main", ""},
		{"merge commit", func(t *testing.T, api, wt string) {
			commit(t, wt, "a.txt")
			commit(t, api, "b.txt")
			testutil.Git(t, api, "merge", "-q", "--no-ff", "-m", "merge", "feat-x")
		}, "", Merged, "main", ""},
		{"fast-forward", func(t *testing.T, api, wt string) {
			commit(t, wt, "a.txt")
			testutil.Git(t, api, "merge", "-q", "--ff-only", "feat-x")
		}, "", Merged, "main", ""},
		{"squash merge shows as not merged", func(t *testing.T, api, wt string) {
			commit(t, wt, "a.txt")
			testutil.Git(t, api, "merge", "-q", "--squash", "feat-x")
			testutil.Git(t, api, "commit", "-q", "-m", "squash")
		}, "", NotMerged, "main", ""},
		{"merged on origin only", func(t *testing.T, api, wt string) {
			commit(t, wt, "a.txt")
			testutil.Git(t, api, "update-ref", "refs/remotes/origin/main", "feat-x")
		}, "", Merged, "origin/main", ""},
		{"origin/HEAD names the default branch", func(t *testing.T, api, wt string) {
			commit(t, wt, "a.txt")
			testutil.Git(t, api, "update-ref", "refs/remotes/origin/develop", "feat-x")
			testutil.Git(t, api, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/develop")
		}, "", Merged, "origin/develop", ""},
		{"explicit target", func(t *testing.T, api, wt string) {
			commit(t, wt, "a.txt")
			testutil.Git(t, api, "branch", "release", "feat-x")
		}, "release", Merged, "release", ""},
		{"missing target", func(t *testing.T, _, wt string) { commit(t, wt, "a.txt") }, "nope", MergeUnknown, "", "no nope"},
		{"no default branch", func(t *testing.T, api, wt string) {
			commit(t, wt, "a.txt")
			testutil.Git(t, api, "branch", "-m", "main", "trunk")
		}, "", MergeUnknown, "", "pass --into"},
		{"detached", func(t *testing.T, _, wt string) {
			testutil.Git(t, wt, "checkout", "-q", "--detach")
		}, "", MergeUnknown, "", "detached"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root, api, _, res := setup(t)
			dir := addTask(t, root, "feat-x", res)
			tt.prepare(t, api, filepath.Join(dir, "api"))
			got := MergeStatus(checkoutOf(t, root, "feat-x", "api"), tt.into)
			if got.State != tt.want || got.Into != tt.wantInto || !strings.Contains(got.Note, tt.wantNote) {
				t.Errorf("got %+v (%s), want %s into %q note %q", got, got.State, tt.want, tt.wantInto, tt.wantNote)
			}
		})
	}
}

func TestMergeStatusBroken(t *testing.T) {
	if m := MergeStatus(Checkout{Err: os.ErrNotExist}, ""); m.State != MergeUnknown || m.Note != "cannot inspect" {
		t.Errorf("broken: %+v", m)
	}
	root, _, _, res := setup(t)
	dir := addTask(t, root, "feat-x", res)
	c := checkoutOf(t, root, "feat-x", "api")
	c.Branch = "gone"
	if m := MergeStatus(c, ""); m.Note != "branch not found" {
		t.Errorf("missing branch: %+v", m)
	}
	testutil.Git(t, filepath.Join(dir, "api"), "reflog", "expire", "--expire=all", "--all")
	if m := MergeStatus(checkoutOf(t, root, "feat-x", "api"), ""); m.State != MergeUnknown || !strings.Contains(m.Note, "no reflog") {
		t.Errorf("no reflog: %+v", m)
	}
}

func TestMergeStateString(t *testing.T) {
	for s, want := range map[MergeState]string{MergeUnknown: "?", NotMerged: "no", Merged: "yes", NoCommits: "no commits"} {
		if s.String() != want {
			t.Errorf("%d: %q, want %q", s, s.String(), want)
		}
	}
}

// mergeTask commits in every worktree of task and merges it into main.
func mergeTask(t *testing.T, root, task string, repos ...string) {
	t.Helper()
	for _, repo := range repos {
		commit(t, filepath.Join(Dir(root, task), filepath.Base(repo)), task+".txt")
		testutil.Git(t, repo, "merge", "-q", "--no-ff", "-m", "merge "+task, task)
	}
}

func TestPrune(t *testing.T) {
	root, api, web, res := setup(t)
	addTask(t, root, "done", res)
	mergeTask(t, root, "done", api, web)
	addTask(t, root, "dirty", res)
	mergeTask(t, root, "dirty", api, web)
	testutil.WriteFile(t, Dir(root, "dirty"), "web/wip.txt", "wip")
	addTask(t, root, "half", res)
	mergeTask(t, root, "half", api)
	commit(t, filepath.Join(Dir(root, "half"), "web"), "w.txt")
	addTask(t, root, "fresh", res)
	if err := os.MkdirAll(Dir(root, "empty"), 0o755); err != nil {
		t.Fatal(err)
	}

	want := map[string]string{
		"done":  "",
		"dirty": "web: 1 uncommitted changes",
		"half":  "web: half not merged into main",
		"fresh": "api: no commits on fresh yet",
		"empty": "no worktrees",
	}
	check := func(results []PruneResult) {
		t.Helper()
		if len(results) != len(want) {
			t.Fatalf("results: %+v", results)
		}
		for _, r := range results {
			reasons := strings.Join(r.Reasons, "; ")
			if r.Removed != (want[r.Task] == "") || !strings.Contains(reasons, want[r.Task]) {
				t.Errorf("%s: removed=%v reasons %q, want %q", r.Task, r.Removed, reasons, want[r.Task])
			}
		}
	}

	results, err := Prune(root, "", true)
	if err != nil {
		t.Fatal(err)
	}
	check(results)
	if _, err := os.Stat(Dir(root, "done")); err != nil {
		t.Fatalf("dry run removed the task: %v", err)
	}

	results, err = Prune(root, "", false)
	if err != nil {
		t.Fatal(err)
	}
	check(results)
	if _, err := os.Stat(Dir(root, "done")); !os.IsNotExist(err) {
		t.Errorf("merged task still exists: %v", err)
	}
	for _, task := range []string{"dirty", "half", "fresh"} {
		if !isWorktree(filepath.Join(Dir(root, task), "api")) {
			t.Errorf("%s was removed", task)
		}
	}
	if !strings.Contains(branches(t, api), "done") {
		t.Error("branch of the pruned task was deleted")
	}
}

func TestPruneKeepsNestedRepos(t *testing.T) {
	root, api, web, res := setup(t)
	dir := addTask(t, root, "done", res)
	mergeTask(t, root, "done", api, web)
	testutil.MakeRepo(t, dir, "scratch/repo")
	results, err := Prune(root, "", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Removed || !strings.Contains(strings.Join(results[0].Reasons, ";"), "holds other git repositories: scratch/repo") {
		t.Fatalf("results: %+v", results)
	}
}

func TestPruneNoTasks(t *testing.T) {
	root, _, _, _ := setup(t)
	results, err := Prune(root, "", false)
	if err != nil || len(results) != 0 {
		t.Fatalf("results %+v, err %v", results, err)
	}
}
