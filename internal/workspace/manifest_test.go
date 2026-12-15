package workspace

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/goodspb/repobento/internal/testutil"
)

func TestManifestRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, FileName)
	m := Manifest{Name: "vocab", Projects: []Entry{
		{Name: "web", Remote: "github.com/acme/vocab-web", Description: "Next.js \"frontend\""},
		{Name: "api", Remote: "github.com/acme/vocab-api"},
		{Name: "notes"},
	}}
	if err := Save(path, m); err != nil {
		t.Fatal(err)
	}
	data := readString(t, path)
	if !strings.HasPrefix(data, "# repobento workspace") || !strings.Contains(data, "[[project]]") {
		t.Errorf("encoded manifest:\n%s", data)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, m) {
		t.Errorf("round trip:\n got %+v\nwant %+v", got, m)
	}
}

func TestLoadUnknownKeys(t *testing.T) {
	dir := t.TempDir()
	path := testutil.WriteFile(t, dir, FileName, "name = \"x\"\ncolor = 1\n[[project]]\nname = \"a\"\nbranch = \"main\"\n")
	m, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(m.Unknown, ",") != "color,project.branch" {
		t.Errorf("Unknown = %v", m.Unknown)
	}
}

func TestLoadErrors(t *testing.T) {
	dir := t.TempDir()
	if _, err := Load(filepath.Join(dir, "missing.toml")); err == nil {
		t.Error("missing file: want error")
	}
	bad := testutil.WriteFile(t, dir, "bad.toml", "name = [")
	if _, err := Load(bad); err == nil {
		t.Error("bad TOML: want error")
	}
	invalid := testutil.WriteFile(t, dir, "invalid.toml", "[[project]]\nname = \"Bad Name\"\n")
	if _, err := Load(invalid); err == nil || !strings.Contains(err.Error(), "Bad Name") {
		t.Errorf("invalid name: err = %v", err)
	}
}

func TestValidate(t *testing.T) {
	tests := []struct {
		name string
		m    Manifest
		want string // substring of the error; "" means valid
	}{
		{"valid", Manifest{Name: "w", Projects: []Entry{{Name: "a.b_c-1", Remote: "git@github.com:x/y.git"}}}, ""},
		{"empty", Manifest{}, ""},
		{"bad workspace name", Manifest{Name: "My WS"}, "workspace name"},
		{"bad project name", Manifest{Projects: []Entry{{Name: "-a"}}}, "name"},
		{"empty project name", Manifest{Projects: []Entry{{Name: ""}}}, "name"},
		{"duplicate", Manifest{Projects: []Entry{{Name: "a"}, {Name: "a"}}}, "twice"},
		{"local remote", Manifest{Projects: []Entry{{Name: "a", Remote: "/srv/a.git"}}}, "local path"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.m.Validate()
			if tt.want == "" && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tt.want != "" && (err == nil || !strings.Contains(err.Error(), tt.want)) {
				t.Fatalf("error = %v, want containing %q", err, tt.want)
			}
		})
	}
}

func TestLoadLocal(t *testing.T) {
	dir := t.TempDir()
	l, err := LoadLocal(filepath.Join(dir, LocalFileName))
	if err != nil || l.Paths != nil {
		t.Fatalf("missing: %+v, %v", l, err)
	}
	path := testutil.WriteFile(t, dir, LocalFileName, "[paths]\napi = \"~/forks/api\"\n")
	l, err = LoadLocal(path)
	if err != nil || l.Paths["api"] != "~/forks/api" {
		t.Fatalf("got %+v, %v", l, err)
	}
	bad := testutil.WriteFile(t, dir, "bad.toml", "[paths\n")
	if _, err := LoadLocal(bad); err == nil {
		t.Error("bad TOML: want error")
	}
}

func TestSlug(t *testing.T) {
	tests := map[string]string{
		"vocab-api":      "vocab-api",
		"My Project":     "my-project",
		"Foo__Bar.v2":    "foo__bar.v2",
		"  spaced  out ": "spaced-out",
		"中文项目":           "project",
		"-lead":          "lead",
		"a/b":            "a-b",
	}
	for in, want := range tests {
		if got := Slug(in); got != want {
			t.Errorf("Slug(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestWorkspaceName(t *testing.T) {
	if got := (Manifest{Name: "x"}).WorkspaceName("/a/Team WS"); got != "x" {
		t.Errorf("named = %q", got)
	}
	if got := (Manifest{}).WorkspaceName("/a/Team WS"); got != "team-ws" {
		t.Errorf("derived = %q", got)
	}
}

func TestFind(t *testing.T) {
	m := Manifest{Projects: []Entry{{Name: "a"}, {Name: "b"}}}
	if m.Find("b") != 1 || m.Find("c") != -1 {
		t.Error("Find")
	}
}

func TestFindRoot(t *testing.T) {
	root := t.TempDir()
	testutil.WriteFile(t, root, FileName, "")
	deep := filepath.Join(root, "a", "b")
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := FindRoot(deep)
	if err != nil || got != root {
		t.Errorf("FindRoot = %q, %v", got, err)
	}
	if _, err := FindRoot(t.TempDir()); err == nil || !strings.Contains(err.Error(), "rbo init") {
		t.Errorf("no manifest: err = %v", err)
	}
}
