// Package testutil provides helpers for building fake project trees in tests.
package testutil

import (
	"io/fs"
	"os"
	"os/exec"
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

// GitRepo creates a real git repository at root/rel with one commit on
// main and, unless remote is empty, an origin remote. It isolates git from
// the developer's global and system config for the rest of the test, and
// skips the test when git is not installed.
func GitRepo(t *testing.T, root, rel, remote string) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_AUTHOR_NAME", "test")
	t.Setenv("GIT_AUTHOR_EMAIL", "test@example.com")
	t.Setenv("GIT_COMMITTER_NAME", "test")
	t.Setenv("GIT_COMMITTER_EMAIL", "test@example.com")
	dir := filepath.Join(root, filepath.FromSlash(rel))
	WriteFile(t, dir, "README.md", "# "+filepath.Base(dir)+"\n\nA test project.\n")
	Git(t, dir, "init", "-q", "-b", "main")
	if remote != "" {
		Git(t, dir, "remote", "add", "origin", remote)
	}
	Git(t, dir, "add", "-A")
	Git(t, dir, "commit", "-q", "-m", "init")
	return dir
}

// Git runs git in dir and returns its output, failing the test on error.
func Git(t testing.TB, dir string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}
