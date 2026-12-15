// Package testutil provides helpers for building fake project trees in tests.
package testutil

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// DotGit is the on-disk name used in testdata for ".git" directories,
// because git refuses to track paths named ".git".
const DotGit = "dotgit"

// TestdataDir returns the absolute path of the repository's testdata directory.
func TestdataDir(t testing.TB) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate testutil source")
	}
	return filepath.Join(filepath.Dir(file), "..", "..", "testdata")
}

// CopyFixture copies testdata/<name> into a fresh temp dir, renaming every
// "dotgit" directory to ".git", and returns the copy's root.
func CopyFixture(t testing.TB, name string) string {
	t.Helper()
	src := filepath.Join(TestdataDir(t), name)
	dst := t.TempDir()
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, renameDotGit(rel))
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
	if err != nil {
		t.Fatalf("copy fixture %s: %v", name, err)
	}
	return dst
}

func renameDotGit(rel string) string {
	parts := strings.Split(rel, string(filepath.Separator))
	for i, p := range parts {
		if p == DotGit {
			parts[i] = ".git"
		}
	}
	return filepath.Join(parts...)
}

// WriteFile creates path (and parents) under root with the given content.
func WriteFile(t testing.TB, root, rel, content string) string {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// MakeRepo creates dir/rel with a minimal .git directory and returns its path.
func MakeRepo(t testing.TB, root, rel string) string {
	t.Helper()
	WriteFile(t, root, rel+"/.git/HEAD", "ref: refs/heads/main\n")
	return filepath.Join(root, filepath.FromSlash(rel))
}
