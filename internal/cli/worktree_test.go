package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/goodspb/repobento/internal/testutil"
	"github.com/goodspb/repobento/internal/workspace"
)

// setupWorktreeHome makes two real git repositories, indexes them and
// creates the workspace ~/team listing both.
func setupWorktreeHome(t *testing.T) (home, team string) {
	t.Helper()
	home = setupHome(t)
	testutil.GitRepo(t, home, "code/acme-api", "git@github.com:acme/api.git")
	testutil.GitRepo(t, home, "code/acme-web", "https://github.com/acme/web")
	testutil.WriteFile(t, home, ".repobento/config.toml", "roots = [\"~/code\"]\n")
	mustRun(t, "scan")
	team = filepath.Join(home, "team")
	if err := os.Mkdir(team, 0o755); err != nil {
		t.Fatal(err)
	}
	mustRun(t, "init", "-C", "~/team", "-p", "acme-api", "-p", "acme-web")
	return home, team
}

func TestWorktreeLifecycle(t *testing.T) {
	home, team := setupWorktreeHome(t)
	task := filepath.Join(team, workspace.WorktreesDir, "feat-x")

	out, _ := mustRun(t, "worktree", "add", "feat-x", "-C", "~/team")
	for _, want := range []string{
		"Created worktree acme-api on new branch feat-x (from HEAD)",
		"Created worktree acme-web on new branch feat-x (from HEAD)",
		"Created CLAUDE.local.md",
		"Created feat-x.code-workspace",
		"Next: cd ~/team/.worktrees/feat-x\n      then run claude, codex or gemini, or open feat-x.code-workspace in VS Code",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("add output lacks %q:\n%s", want, out)
		}
	}
	if !hasRow(out, "acme-api", "worktree", "~/team/.worktrees/feat-x/acme-api") {
		t.Errorf("add table:\n%s", out)
	}
	if got := readFile(t, filepath.Join(task, workspace.ClaudeLocalFile)); !strings.Contains(got, "## Task worktrees: feat-x") {
		t.Errorf("CLAUDE.local.md:\n%s", got)
	}
	if got := readFile(t, filepath.Join(team, ".gitignore")); !strings.Contains(got, "/.worktrees/") {
		t.Errorf(".gitignore:\n%s", got)
	}

	// A second task with only one project, run from inside the first task.
	t.Chdir(task)
	out, _ = mustRun(t, "worktree", "add", "fix", "-p", "acme-web", "--branch", "fix/login")
	if !hasRow(out, "acme-api", "ok", "~/code/acme-api") || !hasRow(out, "acme-web", "worktree", "~/team/.worktrees/fix/acme-web") {
		t.Errorf("partial add table:\n%s", out)
	}

	testutil.WriteFile(t, task, "acme-api/notes.txt", "wip")
	out, _ = mustRun(t, "worktree", "list")
	for _, row := range [][]string{
		{"TASK", "PROJECT", "BRANCH", "CHANGES", "MERGED", "NOTE"},
		{"feat-x", "acme-api", "feat-x", "1", "no", "commits"},
		{"feat-x", "acme-web", "feat-x", "0", "no", "commits"},
		{"fix", "acme-web", "fix/login", "0", "no", "commits"},
	} {
		if !hasRow(out, row...) {
			t.Errorf("list lacks %v:\n%s", row, out)
		}
	}

	t.Chdir(home)
	if _, _, err := run(t, "worktree", "remove", "feat-x", "-C", "~/team"); err == nil ||
		!strings.Contains(err.Error(), "acme-api: 1 uncommitted changes") {
		t.Errorf("remove with changes: %v", err)
	}
	out, _ = mustRun(t, "worktree", "remove", "feat-x", "-C", "~/team", "--force")
	if !strings.Contains(out, "Removed worktree acme-api (branch feat-x kept)") || !strings.Contains(out, "Deleted .worktrees/feat-x") {
		t.Errorf("remove output:\n%s", out)
	}
	if exists(task) {
		t.Error("task folder still exists")
	}
	if branches := testutil.Git(t, filepath.Join(home, "code", "acme-api"), "branch"); !strings.Contains(branches, "feat-x") {
		t.Errorf("branch deleted:\n%s", branches)
	}

	mustRun(t, "worktree", "remove", "fix", "-C", "~/team")
	if out, _ = mustRun(t, "worktree", "list", "-C", "~/team"); !strings.Contains(out, "No tasks") {
		t.Errorf("list after remove:\n%s", out)
	}
}

func TestWorktreePrune(t *testing.T) {
	home, team := setupWorktreeHome(t)
	t.Chdir(team)
	if out, _ := mustRun(t, "worktree", "prune"); !strings.Contains(out, "No tasks") {
		t.Errorf("prune without tasks:\n%s", out)
	}
	mustRun(t, "worktree", "add", "done")
	mustRun(t, "worktree", "add", "fresh", "-p", "acme-web")
	for _, name := range []string{"acme-api", "acme-web"} {
		wt := filepath.Join(team, workspace.WorktreesDir, "done", name)
		testutil.WriteFile(t, wt, "done.txt", "x")
		testutil.Git(t, wt, "add", "-A")
		testutil.Git(t, wt, "commit", "-q", "-m", "done")
		testutil.Git(t, filepath.Join(home, "code", name), "merge", "-q", "--no-ff", "-m", "merge", "done")
	}

	out, _ := mustRun(t, "worktree", "list")
	if !hasRow(out, "done", "acme-api", "done", "0", "yes", "(main)") || !hasRow(out, "fresh", "acme-web", "fresh", "0", "no", "commits") {
		t.Errorf("list:\n%s", out)
	}
	if out, _ := mustRun(t, "worktree", "list", "--into", "nope"); !hasRow(out, "done", "acme-api", "done", "0", "?", "(no", "nope)") {
		t.Errorf("list --into nope:\n%s", out)
	}

	out, _ = mustRun(t, "worktree", "prune", "--dry-run")
	for _, want := range []string{"Would remove done\n", "Kept fresh: acme-web: no commits on fresh yet\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("dry run lacks %q:\n%s", want, out)
		}
	}
	if !exists(filepath.Join(team, workspace.WorktreesDir, "done")) {
		t.Fatal("dry run removed the task")
	}

	out, _ = mustRun(t, "worktree", "prune")
	if !strings.Contains(out, "Removed done (branches kept)") || exists(filepath.Join(team, workspace.WorktreesDir, "done")) {
		t.Errorf("prune:\n%s", out)
	}
	if out, _ = mustRun(t, "worktree", "prune"); !strings.Contains(out, "No merged tasks to remove.") {
		t.Errorf("second prune:\n%s", out)
	}
}

func TestWorktreeAddErrors(t *testing.T) {
	setupWorktreeHome(t)
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"no task", []string{"worktree", "add", "-C", "~/team"}, "accepts 1 arg"},
		{"bad name", []string{"worktree", "add", "Feat", "-C", "~/team"}, "task name"},
		{"unknown project", []string{"worktree", "add", "x", "-p", "nope", "-C", "~/team"}, `no project "nope"`},
		{"outside a workspace", []string{"worktree", "add", "x", "-C", "~/code"}, "no repobento.toml"},
		{"remove unknown", []string{"worktree", "remove", "x", "-C", "~/team"}, `no task "x"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := run(t, tt.args...)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want %q", err, tt.want)
			}
		})
	}
}
