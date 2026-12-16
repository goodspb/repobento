package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/goodspb/repobento/internal/testutil"
	"github.com/goodspb/repobento/internal/workspace"
)

// setupWorkspaceHome indexes the fixture projects and creates an empty
// workspace directory ~/team.
func setupWorkspaceHome(t *testing.T) (home, team string) {
	t.Helper()
	home = setupHome(t)
	testutil.WriteFile(t, home, ".repobento/config.toml", "roots = [\"~/code\"]\n")
	mustRun(t, "scan")
	team = filepath.Join(home, "team")
	if err := os.Mkdir(team, 0o755); err != nil {
		t.Fatal(err)
	}
	return home, team
}

// hasRow reports whether out has a line made of exactly these fields.
func hasRow(out string, fields ...string) bool {
	for _, line := range strings.Split(out, "\n") {
		if strings.Join(strings.Fields(line), " ") == strings.Join(fields, " ") {
			return true
		}
	}
	return false
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func TestWorkspaceLifecycle(t *testing.T) {
	home, team := setupWorkspaceHome(t)
	alpha := filepath.Join(home, "code", "alpha-go")

	out, stderr := mustRun(t, "init", "~/team", "-p", "alpha-go", "-p", "~/code/delta-rust")
	for _, want := range []string{"Added alpha-go", "Added delta-rust", "Wrote repobento.toml with 2 projects",
		"Created AGENTS.md, CLAUDE.md, GEMINI.md", "Created CLAUDE.local.md", "Created team.code-workspace",
		"Created .repobento/local.md", "Created .gemini/settings.json", "Created .codex/config.toml"} {
		if !strings.Contains(out, want) {
			t.Errorf("init output lacks %q:\n%s", want, out)
		}
	}
	if !hasRow(out, "alpha-go", "ok", "~/code/alpha-go") || !hasRow(out, "delta-rust", "by-name", "~/code/delta-rust") {
		t.Errorf("init table:\n%s", out)
	}
	if !strings.Contains(stderr, "delta-rust has no shareable git remote") {
		t.Errorf("stderr:\n%s", stderr)
	}

	manifest := readFile(t, filepath.Join(team, workspace.FileName))
	if !strings.Contains(manifest, `remote = "github.com/goodspb/alpha-go"`) || strings.Contains(manifest, "secret") {
		t.Errorf("manifest:\n%s", manifest)
	}
	if !strings.Contains(readFile(t, filepath.Join(team, ".claude", "settings.local.json")), alpha) {
		t.Error("settings.local.json lacks alpha-go")
	}
	if !strings.Contains(readFile(t, filepath.Join(team, ".gitignore")), "/CLAUDE.local.md") {
		t.Error(".gitignore not written")
	}

	// From a subdirectory, the workspace is found by walking up.
	sub := filepath.Join(team, "docs")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	out, _ = mustRun(t, "sync", "-C", sub)
	if !strings.Contains(out, "Workspace files are up to date.") {
		t.Errorf("second sync:\n%s", out)
	}

	out, _ = mustRun(t, "status", "-C", team, "--json")
	var st []statusJSON
	if err := json.Unmarshal([]byte(out), &st); err != nil {
		t.Fatalf("status JSON: %v\n%s", err, out)
	}
	if len(st) != 2 || st[0].Status != "ok" || st[0].Path != alpha || st[1].Status != "by-name" {
		t.Errorf("status = %+v", st)
	}

	out, _ = mustRun(t, "clean", "-C", team)
	if !strings.Contains(out, "Deleted CLAUDE.local.md") {
		t.Errorf("clean output:\n%s", out)
	}
	for _, rel := range []string{"CLAUDE.local.md", ".claude/settings.local.json", ".claude/repobento-sync.json", "team.code-workspace"} {
		if exists(filepath.Join(team, rel)) {
			t.Errorf("%s survived clean", rel)
		}
	}
	if !exists(filepath.Join(team, workspace.FileName)) || !exists(filepath.Join(team, "CLAUDE.md")) {
		t.Error("clean removed shared files")
	}
	out, _ = mustRun(t, "clean", "-C", team)
	if !strings.Contains(out, "Nothing to clean.") {
		t.Errorf("second clean:\n%s", out)
	}
}

func TestWorkspaceInitInteractive(t *testing.T) {
	_, team := setupWorkspaceHome(t)
	out, _, err := runWithInput(t, "1, gamma-py\n", "init", team, "--name", "my-ws")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.Contains(out, "Projects in the index:") || !strings.Contains(out, "Added gamma-py") {
		t.Errorf("output:\n%s", out)
	}
	if !exists(filepath.Join(team, "my-ws.code-workspace")) {
		t.Error("workspace name not used for the .code-workspace file")
	}
	m, err := workspace.Load(filepath.Join(team, workspace.FileName))
	if err != nil || m.Name != "my-ws" || len(m.Projects) != 2 {
		t.Errorf("manifest = %+v, %v", m, err)
	}
}

func TestWorkspaceInitErrors(t *testing.T) {
	_, team := setupWorkspaceHome(t)
	tests := []struct {
		name  string
		input string
		args  []string
		want  string
	}{
		{"no selection", "\n", []string{"init", team}, "no projects selected"},
		{"bad number", "99\n", []string{"init", team}, "no project number 99"},
		{"unknown project", "", []string{"init", team, "-p", "nope"}, `no project named "nope"`},
		{"missing dir", "", []string{"init", filepath.Join(team, "missing"), "-p", "alpha-go"}, "workspace directory"},
		{"bad name", "", []string{"init", team, "-p", "alpha-go", "--name", "Bad Name"}, "workspace name"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := runWithInput(t, tt.input, tt.args...)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %v, want containing %q", err, tt.want)
			}
		})
	}
	mustRun(t, "init", team, "-p", "alpha-go")
	if _, _, err := run(t, "init", team, "-p", "alpha-go"); err == nil || !strings.Contains(err.Error(), "--force") {
		t.Errorf("existing manifest: err = %v", err)
	}
	mustRun(t, "init", team, "-p", "gamma-py", "--force")
}

func TestWorkspaceInitWithoutIndex(t *testing.T) {
	home := setupHome(t)
	if _, _, err := run(t, "init", home, "-p", "x"); err == nil || !strings.Contains(err.Error(), "rbo scan") {
		t.Errorf("err = %v", err)
	}
}

func TestWorkspaceAddRemove(t *testing.T) {
	_, team := setupWorkspaceHome(t)
	mustRun(t, "init", team, "-p", "alpha-go")

	out, _ := mustRun(t, "add", "-C", team, "gamma-py")
	if !strings.Contains(out, "Added gamma-py") || !hasRow(out, "gamma-py", "by-name", "~/code/group/gamma-py") {
		t.Errorf("add:\n%s", out)
	}
	out, _ = mustRun(t, "add", "-C", team, "alpha-go")
	if !strings.Contains(out, `already in the workspace as "alpha-go"`) {
		t.Errorf("duplicate add:\n%s", out)
	}
	if _, _, err := run(t, "add", "-C", team, "nope"); err == nil {
		t.Error("add unknown: want error")
	}

	out, _ = mustRun(t, "remove", "-C", team, "gamma-py")
	if !strings.Contains(out, "Removed 1 project(s)") {
		t.Errorf("remove:\n%s", out)
	}
	if strings.Contains(readFile(t, filepath.Join(team, "CLAUDE.local.md")), "gamma-py") {
		t.Error("removed project still in CLAUDE.local.md")
	}
	if _, _, err := run(t, "remove", "-C", team, "gamma-py"); err == nil {
		t.Error("remove unknown: want error")
	}
}

// A teammate's manifest names projects this machine has elsewhere, or not at all.
func TestWorkspaceTeammateMachine(t *testing.T) {
	home, team := setupWorkspaceHome(t)
	testutil.WriteFile(t, team, workspace.FileName, `name = "team"
color = "blue"

[[project]]
name = "alpha"
remote = "git@github.com:GoodSPB/alpha-go.git"

[[project]]
name = "api"
remote = "https://github.com/acme/api"

[[project]]
name = "forked"
remote = "github.com/acme/forked"
`)
	fork := filepath.Join(home, "elsewhere", "forked")
	if err := os.MkdirAll(fork, 0o755); err != nil {
		t.Fatal(err)
	}
	testutil.WriteFile(t, team, workspace.LocalFileName, "[paths]\nforked = \"~/elsewhere/forked\"\n")

	out, stderr := mustRun(t, "sync", "-C", team)
	for _, row := range [][]string{
		{"alpha", "ok", "~/code/alpha-go"},
		{"api", "missing", "github.com/acme/api"},
		{"forked", "local", "~/elsewhere/forked"},
	} {
		if !hasRow(out, row...) {
			t.Errorf("sync output lacks row %v:\n%s", row, out)
		}
	}
	if !strings.Contains(out, "git clone https://github.com/acme/api.git") {
		t.Errorf("no clone hint:\n%s", out)
	}
	if !strings.Contains(stderr, `unknown key "color"`) {
		t.Errorf("stderr:\n%s", stderr)
	}
	md := readFile(t, filepath.Join(team, "CLAUDE.local.md"))
	if !strings.Contains(md, "- **api** — not on this machine (github.com/acme/api)") || !strings.Contains(md, fork) {
		t.Errorf("CLAUDE.local.md:\n%s", md)
	}

	out, _ = mustRun(t, "status", "-C", team)
	if !hasRow(out, "NAME", "STATUS", "PATH") || !hasRow(out, "api", "missing", "github.com/acme/api") {
		t.Errorf("status:\n%s", out)
	}
}

func TestWorkspaceSyncScan(t *testing.T) {
	home, team := setupWorkspaceHome(t)
	mustRun(t, "init", team, "-p", "alpha-go")
	testutil.WriteFile(t, team, workspace.FileName, "[[project]]\nname = \"late\"\n")
	testutil.MakeRepo(t, filepath.Join(home, "code"), "late")

	out, _ := mustRun(t, "sync", "-C", team)
	if !hasRow(out, "late", "missing", "-") {
		t.Errorf("before scan:\n%s", out)
	}
	out, _ = mustRun(t, "sync", "-C", team, "--scan")
	if !strings.Contains(out, "Indexed") || !hasRow(out, "late", "by-name", "~/code/late") {
		t.Errorf("after --scan:\n%s", out)
	}
}

func TestWorkspaceErrors(t *testing.T) {
	home, team := setupWorkspaceHome(t)
	if _, _, err := run(t, "sync", "-C", team); err == nil || !strings.Contains(err.Error(), "rbo init") {
		t.Errorf("no manifest: err = %v", err)
	}
	testutil.WriteFile(t, team, workspace.FileName, "[[project]]\nname = \"Bad\"\n")
	for _, sub := range []string{"sync", "status", "clean"} {
		if _, _, err := run(t, sub, "-C", team); err == nil {
			t.Errorf("%s with invalid manifest: want error", sub)
		}
	}
	file := testutil.WriteFile(t, home, "file.txt", "")
	if _, _, err := run(t, "sync", "-C", file); err == nil || !strings.Contains(err.Error(), "not a directory") {
		t.Errorf("file as dir: err = %v", err)
	}
	testutil.WriteFile(t, team, workspace.FileName, "")
	testutil.WriteFile(t, team, workspace.LocalFileName, "[paths")
	if _, _, err := run(t, "status", "-C", team); err == nil {
		t.Error("bad local file: want error")
	}
}

func TestWorkspaceEmpty(t *testing.T) {
	_, team := setupWorkspaceHome(t)
	testutil.WriteFile(t, team, workspace.FileName, "")
	out, _ := mustRun(t, "status", "-C", team)
	if !strings.Contains(out, "has no projects") {
		t.Errorf("status:\n%s", out)
	}
}
