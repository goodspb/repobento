package workspace

import (
	"strings"
	"testing"
)

func TestEditSettingsCreateAndUndo(t *testing.T) {
	ed, err := editSettings("", false, nil, []string{"/w/api"}, "", false)
	if err != nil || !ed.keep {
		t.Fatalf("create: %+v, %v", ed, err)
	}
	want := "{\n  \"permissions\": {\n    \"additionalDirectories\": [\n      \"/w/api\"\n    ]\n  }\n}\n"
	if ed.doc != want {
		t.Fatalf("created:\n%s", ed.doc)
	}
	undo, err := editSettings(ed.doc, true, []string{"/w/api"}, nil, "", true)
	if err != nil || undo.keep {
		t.Fatalf("undo of a created file should delete it: %+v, %v", undo, err)
	}
	none, err := editSettings("", false, nil, nil, "", false)
	if err != nil || none.keep {
		t.Fatalf("nothing to write: %+v, %v", none, err)
	}
}

// Sync then clean must give back the user's file byte for byte when
// repobento had to add the keys itself.
func TestEditSettingsRoundTrip(t *testing.T) {
	docs := map[string]string{
		"no permissions":           "{\n  // my rules\n  \"model\": \"opus\"\n}\n",
		"permissions without dirs": "{\n  \"permissions\": {\n    \"allow\": [\"Bash(go test:*)\"]\n  },\n  \"env\": {}\n}\n",
		"empty object":             "{}",
	}
	for name, orig := range docs {
		t.Run(name, func(t *testing.T) {
			ed, err := editSettings(orig, true, nil, []string{"/w/api", "/w/web"}, "", false)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(ed.doc, `"/w/web"`) || ed.inserted == "" {
				t.Fatalf("sync: %+v", ed)
			}
			if _, err := parseJSONC(ed.doc); err != nil {
				t.Fatalf("synced file does not parse: %v\n%s", err, ed.doc)
			}
			again, err := editSettings(ed.doc, true, []string{"/w/api", "/w/web"}, []string{"/w/api", "/w/web"}, ed.inserted, false)
			if err != nil || again.doc != ed.doc || again.inserted != ed.inserted {
				t.Fatalf("second sync changed the file: %+v, %v", again, err)
			}
			undo, err := editSettings(ed.doc, true, []string{"/w/api", "/w/web"}, nil, ed.inserted, false)
			if err != nil || !undo.keep {
				t.Fatalf("undo: %+v, %v", undo, err)
			}
			if undo.doc != orig {
				t.Errorf("undo:\n got %q\nwant %q", undo.doc, orig)
			}
		})
	}
}

func TestEditSettingsKeepsUserDirectories(t *testing.T) {
	orig := "{\n  \"permissions\": {\n    \"additionalDirectories\": [\"/mine\"],\n    \"allow\": []\n  }\n}\n"
	ed, err := editSettings(orig, true, nil, []string{"/w/api"}, "", false)
	if err != nil {
		t.Fatal(err)
	}
	if ed.inserted != "" {
		t.Errorf("inserted = %q; the key was the user's", ed.inserted)
	}
	if !strings.Contains(ed.doc, "\"/mine\",\n      \"/w/api\"") || !strings.Contains(ed.doc, `"allow": []`) {
		t.Fatalf("sync:\n%s", ed.doc)
	}
	// Moving the project replaces only repobento's entry.
	moved, err := editSettings(ed.doc, true, []string{"/w/api"}, []string{"/new/api"}, "", false)
	if err != nil || strings.Contains(moved.doc, "/w/api") || !strings.Contains(moved.doc, "/mine") {
		t.Fatalf("move:\n%s %v", moved.doc, err)
	}
	undo, err := editSettings(moved.doc, true, []string{"/new/api"}, nil, "", false)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(undo.doc, `"additionalDirectories": [`) || !strings.Contains(undo.doc, `"/mine"`) || strings.Contains(undo.doc, "/new/api") {
		t.Errorf("undo:\n%s", undo.doc)
	}
}

func TestEditSettingsUserAlsoListsOurDir(t *testing.T) {
	// A directory the user listed and repobento also wants is not duplicated.
	orig := `{"permissions": {"additionalDirectories": ["/w/api"]}}`
	ed, err := editSettings(orig, true, nil, []string{"/w/api"}, "", false)
	if err != nil || ed.doc != orig {
		t.Errorf("got %q, %v", ed.doc, err)
	}
}

func TestEditSettingsErrors(t *testing.T) {
	bad := map[string]string{
		"not JSON":             `{"permissions": `,
		"permissions not obj":  `{"permissions": []}`,
		"dirs not array":       `{"permissions": {"additionalDirectories": "x"}}`,
		"dirs not all strings": `{"permissions": {"additionalDirectories": ["x", 1]}}`,
	}
	for name, doc := range bad {
		t.Run(name, func(t *testing.T) {
			if _, err := editSettings(doc, true, nil, []string{"/a"}, "", false); err == nil {
				t.Error("want error")
			}
		})
	}
}

func TestEditSettingsNoopWithoutKeys(t *testing.T) {
	for _, doc := range []string{`{"a": 1}`, `{"permissions": {"allow": []}}`} {
		ed, err := editSettings(doc, true, nil, nil, "", false)
		if err != nil || ed.doc != doc || !ed.keep {
			t.Errorf("%s: %+v, %v", doc, ed, err)
		}
	}
}

func TestMergeDirs(t *testing.T) {
	got := mergeDirs([]string{"/u1", "/old", "/u2"}, []string{"/old"}, []string{"/new", "/u1"})
	if strings.Join(got, ",") != "/u1,/u2,/new" {
		t.Errorf("mergeDirs = %v", got)
	}
}
