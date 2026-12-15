package extract

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/goodspb/repobento/internal/testutil"
)

const (
	commitA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	commitB = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

// writeLooseCommit stores a zlib-compressed commit object with the given committer line.
func writeLooseCommit(t *testing.T, gitDir, id, committer string) {
	t.Helper()
	body := fmt.Sprintf("tree %s\nauthor A <a@x> 1 +0000\ncommitter %s\n\nmsg\n", commitB, committer)
	var buf bytes.Buffer
	zw := zlib.NewWriter(&buf)
	fmt.Fprintf(zw, "commit %d\x00%s", len(body), body)
	zw.Close()
	testutil.WriteFile(t, gitDir, "objects/"+id[:2]+"/"+id[2:], buf.String())
}

func TestReadGitLooseObject(t *testing.T) {
	repo := t.TempDir()
	gitDir := filepath.Join(repo, ".git")
	testutil.WriteFile(t, gitDir, "HEAD", "ref: refs/heads/main\n")
	testutil.WriteFile(t, gitDir, "refs/heads/main", commitA+"\n")
	testutil.WriteFile(t, gitDir, "config", "[remote \"origin\"]\n\turl = git@github.com:me/r.git\n")
	// 2026-12-12T23:30:00Z is 2026-12-13 in +0800.
	writeLooseCommit(t, gitDir, commitA, "Me <me@x> 1797118200 +0800")

	g := ReadGit(repo)
	if g.Remote != "git@github.com:me/r.git" {
		t.Errorf("remote = %q", g.Remote)
	}
	if got := g.LastCommit.Format("2006-01-02 15:04 -0700"); got != "2026-12-13 07:30 +0800" {
		t.Errorf("last commit = %s", got)
	}
}

func TestReadGitPackedRefsAndDetached(t *testing.T) {
	repo := t.TempDir()
	gitDir := filepath.Join(repo, ".git")
	testutil.WriteFile(t, gitDir, "HEAD", "ref: refs/heads/dev\n")
	testutil.WriteFile(t, gitDir, "packed-refs", "# pack-refs with: peeled\n"+commitB+" refs/heads/main\n"+commitA+" refs/heads/dev\n")
	writeLooseCommit(t, gitDir, commitA, "Me <me@x> 0 -0130")
	if got := headCommit(gitDir, gitDir); got != commitA {
		t.Errorf("packed ref = %q", got)
	}
	g := ReadGit(repo)
	if _, off := g.LastCommit.Zone(); off != -(90 * 60) {
		t.Errorf("tz offset = %d", off)
	}

	testutil.WriteFile(t, gitDir, "HEAD", commitB+"\n")
	if got := headCommit(gitDir, gitDir); got != commitB {
		t.Errorf("detached = %q", got)
	}
	testutil.WriteFile(t, gitDir, "HEAD", "ref: refs/heads/../../escape\n")
	if got := headCommit(gitDir, gitDir); got != "" {
		t.Errorf("traversal ref resolved to %q", got)
	}
}

func TestReadGitWorktreeFile(t *testing.T) {
	root := t.TempDir()
	main := filepath.Join(root, "main", ".git")
	wtGit := filepath.Join(main, "worktrees", "wt")
	testutil.WriteFile(t, main, "config", "[remote \"origin\"]\nurl=https://example.com/r.git\n")
	testutil.WriteFile(t, wtGit, "HEAD", "ref: refs/heads/feature\n")
	testutil.WriteFile(t, wtGit, "commondir", "../..\n")
	testutil.WriteFile(t, main, "refs/heads/feature", commitA+"\n")
	writeLooseCommit(t, main, commitA, "Me <me@x> 1700000000 +0000")
	testutil.WriteFile(t, root, "wt/.git", "gitdir: ../main/.git/worktrees/wt\n")

	g := ReadGit(filepath.Join(root, "wt"))
	if g.Remote != "https://example.com/r.git" || g.LastCommit.IsZero() {
		t.Errorf("worktree git info = %+v", g)
	}
}

func TestReadGitDegradesGracefully(t *testing.T) {
	root := t.TempDir()
	// No .git at all.
	if g := ReadGit(root); g != (GitInfo{}) {
		t.Errorf("no repo: %+v", g)
	}
	// Bad .git file.
	testutil.WriteFile(t, root, "badfile/.git", "nonsense")
	if g := ReadGit(filepath.Join(root, "badfile")); g != (GitInfo{}) {
		t.Errorf("bad .git file: %+v", g)
	}
	// Unborn branch: HEAD points at a missing ref.
	repo := testutil.MakeRepo(t, root, "unborn")
	if g := ReadGit(repo); !g.LastCommit.IsZero() {
		t.Errorf("unborn: %+v", g)
	}
	// Corrupt object file is not a crash.
	gitDir := filepath.Join(repo, ".git")
	testutil.WriteFile(t, gitDir, "refs/heads/main", commitA)
	testutil.WriteFile(t, gitDir, "objects/aa/"+commitA[2:], "not zlib")
	if _, ok := looseCommitTime(gitDir, commitA); ok {
		t.Error("corrupt object parsed")
	}
}

func TestParseCommitter(t *testing.T) {
	bad := []string{
		"committer broken-no-bracket 1 +0000",
		"committer A <a> notanumber +0000",
		"committer A <a> 1 0800",
		"committer A <a> 1",
		"author only <a> 1 +0000",
	}
	for _, b := range bad {
		if _, ok := parseCommitter([]byte(b + "\n")); ok {
			t.Errorf("parsed bad line %q", b)
		}
	}
}

func TestSanitizeRemote(t *testing.T) {
	cases := map[string]string{
		"https://ghp_tok@github.com/a/b.git": "https://github.com/a/b.git",
		"https://user:pass@gitlab.com/a/b":   "https://gitlab.com/a/b",
		"ssh://git:secret@host.com/a/b.git":  "ssh://git@host.com/a/b.git",
		"ssh://git@host.com/a/b.git":         "ssh://git@host.com/a/b.git",
		"git@github.com:a/b.git":             "git@github.com:a/b.git",
		"https://github.com/a/b":             "https://github.com/a/b",
		"":                                   "",
	}
	for in, want := range cases {
		if got := sanitizeRemote(in); got != want {
			t.Errorf("sanitizeRemote(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestReadGitRealRepo exercises the git-binary fallback on a repository
// whose HEAD commit lives in a packfile.
func TestReadGitRealRepo(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	repo := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
		cmd.Env = append(os.Environ(),
			"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
			"GIT_COMMITTER_DATE=2025-03-04T05:06:07+09:00", "GIT_AUTHOR_DATE=2025-03-04T05:06:07+09:00",
			"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@x", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@x")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	run("init", "-q", "-b", "main")
	testutil.WriteFile(t, repo, "f.txt", "x")
	run("add", ".")
	run("commit", "-q", "-m", "init")
	run("gc", "-q", "--aggressive", "--prune=now") // moves objects into a pack

	g := ReadGit(repo)
	want := time.Date(2025, 3, 4, 5, 6, 7, 0, time.FixedZone("", 9*3600))
	if !g.LastCommit.Equal(want) || g.LastCommit.Format("2006-01-02") != "2025-03-04" {
		t.Errorf("last commit = %v, want %v", g.LastCommit, want)
	}
}
