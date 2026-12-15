package install

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/goodspb/repobento/internal/testutil"
)

func envOf(m map[string]string) Env { return func(k string) string { return m[k] } }

func TestResolveDefaults(t *testing.T) {
	home := t.TempDir()
	want := map[string]string{
		Claude: filepath.Join(home, ".claude", "CLAUDE.md"),
		Codex:  filepath.Join(home, ".codex", "AGENTS.md"),
		Gemini: filepath.Join(home, ".gemini", "GEMINI.md"),
	}
	for _, a := range Agents {
		got, err := Resolve(a, "", home, envOf(nil))
		if err != nil || got.Path != want[a] || got.Paths[0] != want[a] || got.Note != "" {
			t.Errorf("%s: %+v %v", a, got, err)
		}
	}
	if _, err := Resolve("cursor", "", home, envOf(nil)); err == nil {
		t.Error("unknown agent: expected error")
	}
}

func TestResolveEnvAndConfig(t *testing.T) {
	home := t.TempDir()
	env := envOf(map[string]string{"CLAUDE_CONFIG_DIR": "/cfg/claude", "CODEX_HOME": " /cfg/codex "})
	c, _ := Resolve(Claude, "", home, env)
	x, _ := Resolve(Codex, "", home, env)
	if c.Path != filepath.FromSlash("/cfg/claude/CLAUDE.md") || x.Path != filepath.FromSlash("/cfg/codex/AGENTS.md") {
		t.Errorf("env not honoured: %s, %s", c.Path, x.Path)
	}
	g, _ := Resolve(Gemini, "~/custom/G.md", home, env)
	want := filepath.Join(home, "custom", "G.md")
	if g.Path != want || !reflect.DeepEqual(g.Paths, []string{want}) || g.AgentDir != filepath.Dir(want) {
		t.Errorf("configured path: %+v", g)
	}
}

func TestResolveCodexOverride(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, ".codex")
	testutil.WriteFile(t, dir, "AGENTS.override.md", "  \n") // blank: ignored by Codex
	got, _ := Resolve(Codex, "", home, envOf(nil))
	if got.Path != filepath.Join(dir, "AGENTS.md") {
		t.Errorf("blank override should not win: %s", got.Path)
	}
	testutil.WriteFile(t, dir, "AGENTS.override.md", "temp rules\n")
	got, _ = Resolve(Codex, "", home, envOf(nil))
	want := []string{filepath.Join(dir, "AGENTS.override.md"), filepath.Join(dir, "AGENTS.md")}
	if got.Path != want[0] || !reflect.DeepEqual(got.Paths, want) || got.Note == "" {
		t.Errorf("override: %+v", got)
	}
}

func TestResolveGeminiFileName(t *testing.T) {
	cases := map[string]string{
		`{"context": {"fileName": "AGENTS.md"}}`:                 "AGENTS.md",
		`{"context": {"fileName": ["CONTEXT.md", "GEMINI.md"]}}`: "GEMINI.md",
		`{"context": {"fileName": ["", "../evil.md", "X.md"]}}`:  "X.md",
		`{"context": {"fileName": ["../evil.md"]}}`:              "GEMINI.md",
		`{"context": {"fileName": 42}}`:                          "GEMINI.md",
		`{"context": {}}`:                                        "GEMINI.md",
		`{ broken`:                                               "GEMINI.md",
	}
	for settings, want := range cases {
		home := t.TempDir()
		testutil.WriteFile(t, home, ".gemini/settings.json", settings)
		got, _ := Resolve(Gemini, "", home, envOf(nil))
		if filepath.Base(got.Path) != want {
			t.Errorf("%s: got %s, want %s", settings, filepath.Base(got.Path), want)
		}
		if (want != "GEMINI.md") != (got.Note != "") {
			t.Errorf("%s: note %q", settings, got.Note)
		}
	}
}
