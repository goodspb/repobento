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
