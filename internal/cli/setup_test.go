package cli

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/goodspb/repobento/internal/config"
	"github.com/goodspb/repobento/internal/scanner"
	"github.com/goodspb/repobento/internal/testutil"
)

func TestSetupInteractive(t *testing.T) {
	home := setupHome(t)
	testutil.MakeRepo(t, home, "work/svc")
	// Candidates: 1) ~/code (6 repos), 2) ~/work (1 repo).
	// Reply: bad option, then missing path, then a valid choice; group yes; no scan.
	input := "7\n~/missing\n2, 1\n\nn\n"
	out, _, err := runWithInput(t, input, "setup")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for _, w := range []string{"1) ~/code (6 repos)", "2) ~/work (1 repo)", "no option 7", "~/missing is not a directory",
		"Wrote ~/.repobento/config.toml", "Run `rbo scan`"} {
		if !strings.Contains(out, w) {
			t.Errorf("output missing %q:\n%s", w, out)
		}
	}
	cfg := loadCfg(t, home)
	if !reflect.DeepEqual(cfg.Roots, []string{"~/work", "~/code"}) {
		t.Errorf("roots = %v", cfg.Roots)
	}
	wantGroups := []config.Group{{Name: "work", Paths: []string{"~/work"}}, {Name: "code", Paths: []string{"~/code"}}}
	if !reflect.DeepEqual(cfg.Groups, wantGroups) {
		t.Errorf("groups = %+v", cfg.Groups)
	}
	if _, err := os.Stat(filepath.Join(home, ".repobento", "projects.md")); err == nil {
		t.Error("scan ran although declined")
	}
}

func TestSetupYesScans(t *testing.T) {
	home := setupHome(t)
	out, _, err := run(t, "setup", "--yes")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.Contains(out, "Indexed 6 projects") {
		t.Errorf("init --yes did not scan:\n%s", out)
	}
	cfg := loadCfg(t, home)
	if !reflect.DeepEqual(cfg.Roots, []string{"~/code"}) || cfg.Groups != nil {
		t.Errorf("single root should not create groups: %+v", cfg)
	}
}

func TestSetupKeepsSettingsOnOverwrite(t *testing.T) {
	home := setupHome(t)
	original := "roots = [\"~/old\"]\nexclude = [\"~/code/notes\"]\n[overrides.alpha-go]\ntags = [\"keep\"]\n"
	cfgPath := testutil.WriteFile(t, home, ".repobento/config.toml", original)

	// Declining the overwrite leaves the file alone.
	out, _, err := runWithInput(t, "\n", "setup")
	if err != nil || !strings.Contains(out, "Aborted") || readFile(t, cfgPath) != original {
		t.Fatalf("decline: err=%v\n%s", err, out)
	}
	// --yes without --force refuses.
	if _, _, err := run(t, "setup", "--yes"); err == nil || !strings.Contains(err.Error(), "--force") {
		t.Errorf("want --force error, got %v", err)
	}
	// Accepting keeps exclude/overrides and writes a backup.
	out, _, err = runWithInput(t, "y\nn\n", "setup", "--root", "~/code", "--root", "~/code/")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	cfg := loadCfg(t, home)
	if !reflect.DeepEqual(cfg.Roots, []string{"~/code"}) ||
		!reflect.DeepEqual(cfg.Exclude, []string{"~/code/notes"}) ||
		!reflect.DeepEqual(cfg.Overrides["alpha-go"].Tags, []string{"keep"}) {
		t.Errorf("settings not preserved: %+v", cfg)
	}
	if readFile(t, cfgPath+".bak") != original || !strings.Contains(out, "config.toml.bak") {
		t.Errorf("backup missing or wrong; output:\n%s", out)
	}
	// --force skips the question; a broken existing file falls back to defaults.
	testutil.WriteFile(t, home, ".repobento/config.toml", "roots = [")
	out, _, err = run(t, "setup", "--force", "--yes", "--root", "~/code")
	if err != nil || !strings.Contains(out, "starting from defaults") {
		t.Errorf("force over broken config: %v\n%s", err, out)
	}
}

func TestSetupErrors(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if _, _, err := run(t, "setup", "--yes"); err == nil || !strings.Contains(err.Error(), "--root") {
		t.Errorf("no candidates: %v", err)
	}
	if _, _, err := run(t, "setup", "--root", "~/missing"); err == nil {
		t.Error("missing --root dir: expected error")
	}
	// Input ends while the answer is still invalid.
	out, _, err := runWithInput(t, "", "setup")
	if err == nil || !strings.Contains(out, "No git repositories found") {
		t.Errorf("empty input: %v\n%s", err, out)
	}
	testutil.MakeRepo(t, home, "code/x")
	if _, _, err := runWithInput(t, "1\nmaybe", "setup"); err == nil {
		t.Error("unanswerable confirm: expected error")
	}
}

func TestParseSelection(t *testing.T) {
	home := t.TempDir()
	a := filepath.Join(home, "a")
	b := filepath.Join(home, "b")
	os.Mkdir(a, 0o755)
	os.Mkdir(b, 0o755)
	extra := filepath.Join(home, "with space")
	os.Mkdir(extra, 0o755)
	cands := []scanner.Candidate{{Path: a, Repos: 2}, {Path: b, Repos: 1}}

	cases := map[string][]string{
		"":                {a, b},
		"2":               {b},
		"2 1":             {b, a},
		"1, 1, ~/a":       {a},
		"~/with space, 2": {extra, b},
		" , 1 ,":          {a},
	}
	for in, want := range cases {
		got, err := parseSelection(in, cands, home)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("parseSelection(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	for _, bad := range []string{"0", "3", ",", "~/nope"} {
		if _, err := parseSelection(bad, cands, home); err == nil {
			t.Errorf("parseSelection(%q): expected error", bad)
		}
	}
	if _, err := parseSelection("", nil, home); err == nil {
		t.Error("empty reply without candidates: expected error")
	}
}

func TestGroupsForNameClash(t *testing.T) {
	got := groupsFor([]string{"/h/work/src", "/h/play/src", "/h/code"}, "/h")
	want := []config.Group{
		{Name: "~/work/src", Paths: []string{"~/work/src"}},
		{Name: "~/play/src", Paths: []string{"~/play/src"}},
		{Name: "code", Paths: []string{"~/code"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v", got)
	}
}
