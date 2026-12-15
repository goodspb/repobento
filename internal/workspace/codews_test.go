package workspace

import (
	"strings"
	"testing"
)

func TestEditCodeWorkspaceNew(t *testing.T) {
	got, err := editCodeWorkspace("", false, []Folder{{Name: "ws", Path: "."}, {Name: "api", Path: "/w/api"}})
	if err != nil {
		t.Fatal(err)
	}
	want := `{
  "folders": [
    {
      "name": "ws",
      "path": "."
    },
    {
      "name": "api",
      "path": "/w/api"
    }
  ]
}
`
	if got != want {
		t.Errorf("got:\n%s", got)
	}
}

func TestEditCodeWorkspaceKeepsCommentsAndSettings(t *testing.T) {
	orig := `{
  // team workspace
  "folders": [
    { "path": "." }, // old
  ],
  "settings": {
    /* keep */ "editor.formatOnSave": true,
  },
}
`
	got, err := editCodeWorkspace(orig, true, []Folder{{Path: "."}, {Name: "api", Path: "/w/api"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, keep := range []string{"// team workspace", `/* keep */ "editor.formatOnSave": true,`, "  },\n}\n"} {
		if !strings.Contains(got, keep) {
			t.Errorf("lost %q:\n%s", keep, got)
		}
	}
	if strings.Contains(got, "// old") || !strings.Contains(got, "\"path\": \"/w/api\"") {
		t.Errorf("folders not replaced:\n%s", got)
	}
	again, err := editCodeWorkspace(got, true, []Folder{{Path: "."}, {Name: "api", Path: "/w/api"}})
	if err != nil || again != got {
		t.Errorf("second edit changed the file: %v\n%s", err, again)
	}
}

func TestEditCodeWorkspaceInsertsFolders(t *testing.T) {
	orig := "{\n  \"settings\": {}\n}\n"
	got, err := editCodeWorkspace(orig, true, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got != "{\n  \"folders\": [],\n  \"settings\": {}\n}\n" {
		t.Errorf("got %q", got)
	}
}

func TestEditCodeWorkspaceErrors(t *testing.T) {
	for _, doc := range []string{`{"folders": `, `{"folders": {}}`, `[]`} {
		if _, err := editCodeWorkspace(doc, true, nil); err == nil {
			t.Errorf("%s: want error", doc)
		}
	}
}
