package scanner

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/goodspb/repobento/internal/testutil"
)

func rels(t *testing.T, root string, paths []string) []string {
	t.Helper()
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		r, err := filepath.Rel(root, p)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, filepath.ToSlash(r))
	}
	return out
}

func buildTree(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for _, r := range []string{
		"alpha",
		"group/beta",
		"outer", // contains a nested repo that must not be listed
		"outer/inner",
		"deep/a/b/at-limit", // depth 4
		"deep/a/b/c/beyond", // depth 5: too deep
		"node_modules/pkg",
		"vendor/lib",
		".venv/x",
		"target/x",
		"build/x",
		"dist/x",
		".hidden/repo",
		"archive/old",
	} {
		testutil.MakeRepo(t, root, r)
	}
	// A worktree/submodule-style .git file also marks a repo.
	testutil.WriteFile(t, root, "worktree/.git", "gitdir: /elsewhere\n")
	testutil.WriteFile(t, root, "plain/readme.txt", "not a project")
	return root
}

func TestFindRepos(t *testing.T) {
	root := buildTree(t)
	got, err := FindRepos([]string{root}, Options{
		MaxDepth: 4,
		Exclude:  []string{filepath.Join(root, "archive")},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"alpha", "deep/a/b/at-limit", "group/beta", "outer", "worktree"}
	if r := rels(t, root, got); !reflect.DeepEqual(r, want) {
		t.Errorf("got %v\nwant %v", r, want)
	}
}

func TestFindReposDepthAndDedup(t *testing.T) {
	root := buildTree(t)
	// Overlapping roots must not produce duplicates.
	got, err := FindRepos([]string{root, filepath.Join(root, "group")}, Options{MaxDepth: 1})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"alpha", "group/beta", "outer", "worktree"}
	if r := rels(t, root, got); !reflect.DeepEqual(r, want) {
		t.Errorf("got %v\nwant %v", r, want)
	}
}

func TestFindReposRootIsRepo(t *testing.T) {
	root := testutil.MakeRepo(t, t.TempDir(), "solo")
	got, err := FindRepos([]string{root}, Options{MaxDepth: 4})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, []string{root}) {
		t.Errorf("got %v", got)
	}
}

func TestFindReposBadRoot(t *testing.T) {
	dir := t.TempDir()
	if _, err := FindRepos([]string{filepath.Join(dir, "missing")}, Options{MaxDepth: 4}); err == nil {
		t.Error("expected error for missing root")
	}
	file := testutil.WriteFile(t, dir, "f.txt", "x")
	if _, err := FindRepos([]string{file}, Options{MaxDepth: 4}); err == nil {
		t.Error("expected error for file root")
	}
}

func TestFindReposReportsUnreadable(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can read everything")
	}
	root := t.TempDir()
	locked := filepath.Join(root, "locked")
	if err := os.Mkdir(locked, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(locked, 0o755) })

	var reported []string
	_, err := FindRepos([]string{root}, Options{
		MaxDepth: 4,
		OnError:  func(p string, _ error) { reported = append(reported, p) },
	})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(reported, []string{locked}) {
		t.Errorf("reported %v", reported)
	}
}

func TestFindReposSkipsSymlinks(t *testing.T) {
	root := t.TempDir()
	testutil.MakeRepo(t, root, "real/repo")
	if err := os.Symlink(filepath.Join(root, "real"), filepath.Join(root, "link")); err != nil {
		t.Skip("symlinks unsupported:", err)
	}
	// Self-referencing loop must not hang.
	os.Symlink(root, filepath.Join(root, "real", "loop"))
	got, err := FindRepos([]string{root}, Options{MaxDepth: 10})
	if err != nil {
		t.Fatal(err)
	}
	if r := rels(t, root, got); !reflect.DeepEqual(r, []string{"real/repo"}) {
		t.Errorf("got %v", r)
	}
}
