package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func writeConfig(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadMissingReturnsDefault(t *testing.T) {
	cfg, err := Load(filepath.Join(t.TempDir(), "nope.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(cfg, Default()) {
		t.Errorf("got %+v, want default", cfg)
	}
}

func TestLoadFullFile(t *testing.T) {
	path := writeConfig(t, `roots = ["~/code", "~/work"]
max_depth = 2
exclude = ["~/code/archive"]

[groups]
"工作" = ["~/work"]
"个人" = ["~/code"]
"Alpha" = ["~/a", "~/b"]

[overrides."vocab-api"]
summary = "词汇学习 App 的后端 API"
tags = ["active"]

[overrides."~/code/dup"]
tags = ["pinned", "wip"]
`)
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	want := Config{
		Roots:    []string{"~/code", "~/work"},
		MaxDepth: 2,
		Exclude:  []string{"~/code/archive"},
		Output:   DefaultOutput,
		Groups: []Group{
			{Name: "工作", Paths: []string{"~/work"}},
			{Name: "个人", Paths: []string{"~/code"}},
			{Name: "Alpha", Paths: []string{"~/a", "~/b"}},
		},
		Overrides: map[string]Override{
			"vocab-api":  {Summary: "词汇学习 App 的后端 API", Tags: []string{"active"}},
			"~/code/dup": {Tags: []string{"pinned", "wip"}},
		},
	}
	if !reflect.DeepEqual(cfg, want) {
		t.Errorf("got  %+v\nwant %+v", cfg, want)
	}
}

func TestLoadReportsUnknownKeys(t *testing.T) {
	path := writeConfig(t, "max-depth = 3\n[overrides.x]\nsumary = \"typo\"\n")
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"max-depth", "overrides.x.sumary"}
	if !reflect.DeepEqual(cfg.Unknown, want) {
		t.Errorf("unknown = %v, want %v", cfg.Unknown, want)
	}
}

func TestLoadErrors(t *testing.T) {
	cases := map[string]string{
		"parse":       "roots = [",
		"depth":       "max_depth = -1",
		"empty group": "[groups]\n\"g\" = []",
		"blank name":  "[groups]\n\" \" = [\"~/x\"]",
		"blank path":  "[groups]\n\"g\" = [\"\"]",
		"tag space":   "[overrides.x]\ntags = [\"two words\"]",
		"tag empty":   "[overrides.x]\ntags = [\"\"]",
		"wrong type":  "roots = \"~/code\"",
		"bad agent":   "[targets]\ncursor = \"~/x\"",
		"blank tgt":   "[targets]\nclaude = \" \"",
	}
	for name, body := range cases {
		if _, err := Load(writeConfig(t, body)); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
}

func TestEncodeRoundTrip(t *testing.T) {
	cfg := Config{
		Roots:    []string{"~/code", `/odd "quoted" \path`},
		MaxDepth: 3,
		Exclude:  []string{"~/code/archive"},
		Output:   "~/.repobento/projects.md",
		Groups: []Group{
			{Name: "工作", Paths: []string{"~/work"}},
			{Name: "Personal", Paths: []string{"~/code", "~/side"}},
		},
		Overrides: map[string]Override{
			"b": {Tags: []string{"x"}},
			"a": {Summary: "line1\nline2\ttab"},
		},
		Targets: map[string]string{"codex": "~/alt/AGENTS.md", "claude": "~/c.md"},
	}
	data := Encode(cfg)
	if !strings.Contains(string(data), "# [overrides.\"my-project\"]") {
		t.Errorf("missing commented example:\n%s", data)
	}
	path := writeConfig(t, string(data))
	got, err := Load(path)
	if err != nil {
		t.Fatalf("%v\n%s", err, data)
	}
	if !reflect.DeepEqual(got, cfg) {
		t.Errorf("round trip:\n got %+v\nwant %+v\n%s", got, cfg, data)
	}
}

func TestEncodeEmpty(t *testing.T) {
	got, err := Load(writeConfig(t, string(Encode(Default()))))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, Default()) {
		t.Errorf("got %+v", got)
	}
}

func TestSave(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "config.toml")
	if err := Save(path, Default()); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err != nil {
		t.Fatal(err)
	}
}
