package workspace

import (
	"strings"
	"testing"

	"github.com/goodspb/repobento/internal/project"
	"github.com/goodspb/repobento/internal/testutil"
)

func TestRenderBlock(t *testing.T) {
	api := t.TempDir()
	testutil.WriteFile(t, api, "CLAUDE.md", "x")
	testutil.WriteFile(t, api, ".claude/CLAUDE.md", "x")
	web := t.TempDir()

	res := []Resolution{
		{Entry: Entry{Name: "api"}, Status: StatusOK, Path: api,
			Project: project.Project{Stack: []string{"Go", "Gin"}, Summary: "REST\n API  for words."}},
		{Entry: Entry{Name: "web", Description: "Frontend."}, Status: StatusLocal, Path: web},
		{Entry: Entry{Name: "gone", Remote: "git@github.com:Acme/Gone.git"}, Status: StatusMissing},
		{Entry: Entry{Name: "bare"}, Status: StatusMissing},
		{Entry: Entry{Name: "dup"}, Status: StatusAmbiguous},
	}
	got := renderBlock(res)
	want := []string{
		"## Workspace projects\n",
		"NOT loaded automatically",
		"- **api** — `" + api + "` — Go · Gin — docs: CLAUDE.md, .claude/CLAUDE.md\n  REST API for words.\n",
		"- **web** — `" + web + "`\n  Frontend.\n",
		"- **gone** — not on this machine (github.com/acme/gone)\n",
		"- **bare** — not on this machine\n",
		"- **dup** — several checkouts on this machine; not configured\n",
	}
	for _, w := range want {
		if !strings.Contains(got, w) {
			t.Errorf("missing %q in:\n%s", w, got)
		}
	}
}

func TestRenderBlockEmpty(t *testing.T) {
	if got := renderBlock(nil); !strings.Contains(got, "No projects yet") {
		t.Errorf("got:\n%s", got)
	}
}

func TestRenderTaskBlock(t *testing.T) {
	api, web := t.TempDir(), t.TempDir()
	res := []Resolution{
		{Entry: Entry{Name: "api"}, Status: StatusWorktree, Path: api, Project: project.Project{Stack: []string{"Go"}}},
		{Entry: Entry{Name: "web"}, Status: StatusOK, Path: web},
		{Entry: Entry{Name: "gone"}, Status: StatusMissing},
	}
	got := renderWith(taskIntro("feat-x", "feature/x"), res, true)
	want := []string{
		"## Task worktrees: feat-x\n",
		"`rbo worktree remove feat-x`",
		"This task works on branch `feature/x`.",
		"replace\nthe workspace project list",
		"- **api** — `" + api + "` — worktree — Go\n",
		"- **web** — `" + web + "` — main checkout\n",
		"- **gone** — not on this machine\n",
	}
	for _, w := range want {
		if !strings.Contains(got, w) {
			t.Errorf("missing %q in:\n%s", w, got)
		}
	}
	if plain := renderBlock(res[1:2]); strings.Contains(plain, "main checkout") {
		t.Errorf("workspace block marks main checkouts:\n%s", plain)
	}
}

func TestSyncTask(t *testing.T) {
	root := t.TempDir()
	inside := testutil.MakeRepo(t, root, "api")
	outside := t.TempDir()
	res := []Resolution{
		{Entry: Entry{Name: "api"}, Status: StatusWorktree, Path: inside},
		{Entry: Entry{Name: "web"}, Status: StatusOK, Path: outside},
	}
	changes, err := SyncTask(root, "feat-x", "feat-x", res)
	if err != nil {
		t.Fatal(err)
	}
	if got := outcomes(changes); got["feat-x.code-workspace"] != Created || got["AGENTS.md"] != Created || got["GEMINI.md"] != Created {
		t.Errorf("changes: %+v", changes)
	}
	if got := readString(t, root+"/"+ClaudeLocalFile); !strings.Contains(got, "## Task worktrees: feat-x") {
		t.Errorf("CLAUDE.local.md:\n%s", got)
	}
	// The worktree is inside the task folder, so only the main checkout
	// becomes an additional directory.
	settings := readString(t, root+"/"+SettingsFile)
	if !strings.Contains(settings, outside) || strings.Contains(settings, inside) {
		t.Errorf("settings:\n%s", settings)
	}
}
