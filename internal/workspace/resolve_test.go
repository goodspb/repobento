package workspace

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/goodspb/repobento/internal/project"
)

func TestResolve(t *testing.T) {
	home := t.TempDir()
	fork := filepath.Join(home, "forks", "api")
	mkdir(t, fork)
	projects := []project.Project{
		{Name: "vocab-api", Path: "/w/vocab-api", Remote: "git@github.com:acme/vocab-api.git", Summary: "API"},
		{Name: "web", Path: "/w/web", Remote: "https://github.com/acme/web"},
		{Name: "web", Path: "/w2/web", Remote: "https://github.com/acme/web.git"},
		{Name: "notes", Path: "/w/notes"},
		{Name: "dup", Path: "/a/dup"},
		{Name: "dup", Path: "/b/dup"},
		{Name: "tool", Path: "/w/tool", Remote: "https://github.com/someone/tool"},
		{Name: "forked", Path: fork, Summary: "fork"},
	}
	m := Manifest{Projects: []Entry{
		{Name: "api", Remote: "github.com/acme/vocab-api"},
		{Name: "web", Remote: "github.com/acme/web"},
		{Name: "notes"},
		{Name: "dup"},
		{Name: "gone"},
		{Name: "tool", Remote: "github.com/acme/tool"},
		{Name: "pinned", Remote: "github.com/acme/web"},
		{Name: "broken", Remote: "github.com/acme/broken"},
	}}
	local := Local{Paths: map[string]string{
		"pinned": "~/forks/api",
		"broken": "~/nowhere",
	}}

	got := Resolve(m, local, projects, home)
	want := []struct {
		status Status
		path   string
		cands  []string
		note   string
	}{
		{StatusOK, "/w/vocab-api", nil, ""},
		{StatusAmbiguous, "", []string{"/w/web", "/w2/web"}, "several checkouts"},
		{StatusByName, "/w/notes", nil, ""},
		{StatusAmbiguous, "", []string{"/a/dup", "/b/dup"}, "share this name"},
		{StatusMissing, "", nil, "no remote"},
		{StatusMissing, "", nil, "/w/tool has the same name"},
		{StatusLocal, fork, nil, ""},
		{StatusMissing, "", nil, "not a directory"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d resolutions", len(got))
	}
	for i, w := range want {
		g := got[i]
		if g.Status != w.status || g.Path != w.path || !reflect.DeepEqual(g.Candidates, w.cands) || !strings.Contains(g.Note, w.note) {
			t.Errorf("%s: got {%s %q %v %q}, want {%s %q %v ~%q}", g.Entry.Name, g.Status, g.Path, g.Candidates, g.Note, w.status, w.path, w.cands, w.note)
		}
		if g.Found() != (w.path != "") {
			t.Errorf("%s: Found() = %v", g.Entry.Name, g.Found())
		}
	}
	if got[0].Project.Summary != "API" || got[6].Project.Summary != "fork" {
		t.Errorf("index data not attached: %+v / %+v", got[0].Project, got[6].Project)
	}
}

func TestResolveDoesNotMutateInputs(t *testing.T) {
	projects := []project.Project{{Name: "a", Path: "/a", Stack: []string{"Go"}}}
	m := Manifest{Projects: []Entry{{Name: "a"}}}
	before := projects[0].Stack[0]
	_ = Resolve(m, Local{}, projects, "/home")
	if projects[0].Stack[0] != before || len(m.Projects) != 1 {
		t.Error("inputs changed")
	}
}

func TestSummary(t *testing.T) {
	r := Resolution{Entry: Entry{Description: "mine"}, Project: project.Project{Summary: "indexed"}}
	if r.Summary() != "mine" {
		t.Error("description should win")
	}
	r.Entry.Description = ""
	if r.Summary() != "indexed" {
		t.Error("fallback to index summary")
	}
}
