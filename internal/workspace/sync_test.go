package workspace

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/goodspb/repobento/internal/project"
	"github.com/goodspb/repobento/internal/testutil"
)

type fixture struct {
	root     string // the workspace
	api, web string // projects outside it
	res      []Resolution
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	base := t.TempDir()
	f := fixture{
		root: filepath.Join(base, "ws"),
		api:  filepath.Join(base, "src", "api"),
		web:  filepath.Join(base, "src", "web"),
	}
	for _, d := range []string{f.root, f.api, f.web} {
		mkdir(t, d)
	}
	testutil.WriteFile(t, f.api, "CLAUDE.md", "api docs")
	f.res = []Resolution{
		{Entry: Entry{Name: "api", Remote: "github.com/acme/api"}, Status: StatusOK, Path: f.api,
			Project: project.Project{Stack: []string{"Go"}, Summary: "The API."}},
		{Entry: Entry{Name: "web"}, Status: StatusByName, Path: f.web},
		{Entry: Entry{Name: "gone", Remote: "github.com/acme/gone"}, Status: StatusMissing},
		{Entry: Entry{Name: "inside"}, Status: StatusLocal, Path: filepath.Join(f.root, "sub")},
	}
	return f
}

func (f fixture) read(t *testing.T, rel string) string {
	t.Helper()
	return readString(t, filepath.Join(f.root, filepath.FromSlash(rel)))
}

func (f fixture) exists(rel string) bool {
	_, err := os.Lstat(filepath.Join(f.root, filepath.FromSlash(rel)))
	return err == nil
}

func outcomes(changes []Change) map[string]Outcome {
	m := map[string]Outcome{}
	for _, c := range changes {
		m[c.Path] = c.Outcome
	}
	return m
}

func TestSyncFreshWorkspace(t *testing.T) {
	f := newFixture(t)
	changes, err := Sync(f.root, "team", f.res)
	if err != nil {
		t.Fatal(err)
	}
	got := outcomes(changes)
	for _, p := range []string{ClaudeLocalFile, SettingsFile, "team.code-workspace"} {
		if got[p] != Created {
			t.Errorf("%s: %s, want created", p, got[p])
		}
	}

	md := f.read(t, ClaudeLocalFile)
	for _, want := range []string{"<!-- repobento:begin -->", "- **api** — `" + f.api + "` — Go — docs: CLAUDE.md", "- **gone** — not on this machine"} {
		if !strings.Contains(md, want) {
			t.Errorf("CLAUDE.local.md lacks %q:\n%s", want, md)
		}
	}
	settings := f.read(t, SettingsFile)
	if !strings.Contains(settings, f.api) || !strings.Contains(settings, f.web) || strings.Contains(settings, "sub") {
		t.Errorf("settings:\n%s", settings)
	}
	ws := f.read(t, "team.code-workspace")
	if !strings.Contains(ws, `"name": "team"`) || !strings.Contains(ws, `"path": "."`) || !strings.Contains(ws, f.web) {
		t.Errorf("code-workspace:\n%s", ws)
	}
	if strings.Index(ws, `"path": "."`) > strings.Index(ws, f.api) {
		t.Error("the workspace itself must be the first folder")
	}
	if !f.exists(StateFile) {
		t.Error("state file not written")
	}

	again, err := Sync(f.root, "team", f.res)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range again {
		if c.Outcome != Unchanged {
			t.Errorf("second sync: %s %s", c.Path, c.Outcome)
		}
	}

	cleaned, err := Clean(f.root)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cleaned {
		if c.Outcome != Deleted {
			t.Errorf("clean: %s %s, want deleted", c.Path, c.Outcome)
		}
	}
	for _, p := range []string{ClaudeLocalFile, SettingsFile, StateFile, "team.code-workspace",
		LocalProjectsFile, GeminiSettingsFile, CodexConfigFile, ".repobento", ".gemini", ".codex"} {
		if f.exists(p) {
			t.Errorf("%s still exists after clean", p)
		}
	}
}

// Sync followed by Clean leaves the user's own files exactly as they were.
func TestSyncCleanRestoresUserFiles(t *testing.T) {
	f := newFixture(t)
	orig := map[string]string{
		ClaudeLocalFile:       "# My notes\nUse tabs.\n",
		SettingsFile:          "{\n  // mine\n  \"permissions\": {\n    \"allow\": [\"Bash(ls:*)\"]\n  }\n}\n",
		"team.code-workspace": "{\n  \"settings\": { \"a\": 1, }, // trailing\n}\n",
	}
	for rel, content := range orig {
		testutil.WriteFile(t, f.root, rel, content)
	}
	changes, err := Sync(f.root, "team", f.res)
	if err != nil {
		t.Fatal(err)
	}
	got := outcomes(changes)
	for rel := range orig {
		if got[rel] != Updated {
			t.Errorf("sync: %s %s, want updated", rel, got[rel])
		}
	}
	if s := f.read(t, SettingsFile); !strings.Contains(s, "// mine") || !strings.Contains(s, `"Bash(ls:*)"`) || !strings.Contains(s, f.api) {
		t.Errorf("settings lost user content:\n%s", s)
	}
	if _, err := Clean(f.root); err != nil {
		t.Fatal(err)
	}
	for rel, want := range orig {
		got := f.read(t, rel)
		if rel == "team.code-workspace" {
			// The folders key stays (emptied) since the file was the user's.
			want = "{\n  \"folders\": [],\n  \"settings\": { \"a\": 1, }, // trailing\n}\n"
		}
		if got != want {
			t.Errorf("%s after clean:\n got %q\nwant %q", rel, got, want)
		}
	}
}

func TestSyncProjectMoves(t *testing.T) {
	f := newFixture(t)
	if _, err := Sync(f.root, "team", f.res); err != nil {
		t.Fatal(err)
	}
	moved := filepath.Join(filepath.Dir(f.api), "api2")
	res := slices.Clone(f.res)
	res[0].Path = moved
	changes, err := Sync(f.root, "team", res)
	if err != nil {
		t.Fatal(err)
	}
	if got := outcomes(changes); got[SettingsFile] != Updated || got["team.code-workspace"] != Updated {
		t.Errorf("outcomes = %v", got)
	}
	if s := f.read(t, SettingsFile); strings.Contains(s, "\""+f.api+"\"") || !strings.Contains(s, moved) {
		t.Errorf("settings not updated:\n%s", s)
	}
}

func TestSyncRenamedWorkspace(t *testing.T) {
	f := newFixture(t)
	if _, err := Sync(f.root, "old", f.res); err != nil {
		t.Fatal(err)
	}
	changes, err := Sync(f.root, "new", f.res)
	if err != nil {
		t.Fatal(err)
	}
	got := outcomes(changes)
	if got["old.code-workspace"] != Deleted || got["new.code-workspace"] != Created {
		t.Errorf("outcomes = %v", got)
	}
}

func TestCleanKeepsEditedCodeWorkspace(t *testing.T) {
	f := newFixture(t)
	if _, err := Sync(f.root, "team", f.res); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(f.root, "team.code-workspace")
	edited := strings.Replace(readString(t, path), "{", "{\n  \"settings\": {},", 1)
	testutil.WriteFile(t, f.root, "team.code-workspace", edited)
	if _, err := Clean(f.root); err != nil {
		t.Fatal(err)
	}
	got := f.read(t, "team.code-workspace")
	if !strings.Contains(got, `"settings": {}`) || !strings.Contains(got, `"folders": []`) {
		t.Errorf("edited file after clean:\n%s", got)
	}
}

func TestSyncRefusesBrokenFiles(t *testing.T) {
	for _, rel := range []string{SettingsFile, "team.code-workspace"} {
		t.Run(rel, func(t *testing.T) {
			f := newFixture(t)
			testutil.WriteFile(t, f.root, rel, "{ broken")
			_, err := Sync(f.root, "team", f.res)
			if err == nil || !strings.Contains(err.Error(), "fix or delete it") {
				t.Fatalf("err = %v", err)
			}
			if got := f.read(t, rel); got != "{ broken" {
				t.Errorf("broken file was modified: %q", got)
			}
		})
	}
}

func TestSyncMalformedMarkers(t *testing.T) {
	f := newFixture(t)
	testutil.WriteFile(t, f.root, ClaudeLocalFile, "<!-- repobento:begin -->\n")
	if _, err := Sync(f.root, "team", f.res); err == nil {
		t.Error("want error for malformed markers")
	}
	if _, err := Clean(f.root); err == nil {
		t.Error("clean: want error for malformed markers")
	}
}

func TestBadStateFile(t *testing.T) {
	f := newFixture(t)
	testutil.WriteFile(t, f.root, StateFile, "not json")
	if _, err := Sync(f.root, "team", f.res); err == nil || !strings.Contains(err.Error(), "delete it") {
		t.Errorf("Sync err = %v", err)
	}
	if _, err := Clean(f.root); err == nil {
		t.Error("Clean: want error")
	}
}

func TestSyncWritesThroughSymlink(t *testing.T) {
	f := newFixture(t)
	target := testutil.WriteFile(t, t.TempDir(), "real.md", "# mine\n")
	if err := os.Symlink(target, filepath.Join(f.root, ClaudeLocalFile)); err != nil {
		t.Fatal(err)
	}
	if _, err := Sync(f.root, "team", f.res); err != nil {
		t.Fatal(err)
	}
	info, err := os.Lstat(filepath.Join(f.root, ClaudeLocalFile))
	if err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("symlink replaced: %v", err)
	}
	if !strings.Contains(readString(t, target), "repobento:begin") {
		t.Error("target not updated")
	}
}

func TestCleanWithoutSync(t *testing.T) {
	f := newFixture(t)
	changes, err := Clean(f.root)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range changes {
		if c.Outcome != Unchanged {
			t.Errorf("%s %s", c.Path, c.Outcome)
		}
	}
}
