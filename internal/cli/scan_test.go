package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/goodspb/repobento/internal/project"
	"github.com/goodspb/repobento/internal/testutil"
)

func TestScanAndList(t *testing.T) {
	home := setupHome(t)
	testutil.WriteFile(t, home, ".repobento/config.toml",
		"roots = [\"~/code\"]\nexclude = [\"~/code/flutter-app\"]\n")

	out, _, err := run(t, "scan")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "Indexed 5 projects") || !strings.Contains(out, "~/.repobento/projects.md") {
		t.Errorf("scan output: %q", out)
	}

	md, err := os.ReadFile(filepath.Join(home, ".repobento", "projects.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"# Local Projects",
		"## Other",
		"- **beta-web** — `~/code/group/beta-web` — TypeScript · Next.js\n  词汇学习 App 的 Web 前端，基于 Next.js。",
		"- **alpha-go** — `~/code/alpha-go` — Go\n",
	} {
		if !strings.Contains(string(md), want) {
			t.Errorf("projects.md missing %q:\n%s", want, md)
		}
	}
	if strings.Contains(string(md), "flutter-app") {
		t.Error("excluded project was indexed")
	}

	out, _, err = run(t, "list")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out, "NAME") || !strings.Contains(out, "~/code/delta-rust") {
		t.Errorf("list output:\n%s", out)
	}

	out, _, err = run(t, "list", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var ps []project.Project
	if err := json.Unmarshal([]byte(out), &ps); err != nil {
		t.Fatalf("list --json not JSON: %v\n%s", err, out)
	}
	if len(ps) != 5 || !filepath.IsAbs(ps[0].Path) {
		t.Errorf("list --json: %+v", ps)
	}
}

func TestScanArgsOverrideConfig(t *testing.T) {
	home := setupHome(t)
	out, _, err := run(t, "scan", "--max-depth", "1", "-o", "~/idx/out.md", filepath.Join(home, "code"))
	if err != nil {
		t.Fatal(err)
	}
	// Depth 1 excludes group/* projects.
	if !strings.Contains(out, "Indexed 4 projects") {
		t.Errorf("scan output: %q", out)
	}
	for _, f := range []string{"idx/out.md", "idx/out.json"} {
		if _, err := os.Stat(filepath.Join(home, f)); err != nil {
			t.Errorf("missing %s: %v", f, err)
		}
	}
}

func TestScanErrors(t *testing.T) {
	home := setupHome(t)
	if _, _, err := run(t, "scan"); err == nil || !strings.Contains(err.Error(), "nothing to scan") {
		t.Errorf("no roots: %v", err)
	}
	if _, _, err := run(t, "scan", filepath.Join(home, "missing")); err == nil {
		t.Error("missing root: expected error")
	}
	if _, _, err := run(t, "scan", "--max-depth", "-2", home); err == nil {
		t.Error("negative depth: expected error")
	}
	testutil.WriteFile(t, home, "bad.toml", "roots = [")
	if _, _, err := run(t, "--config", "~/bad.toml", "scan"); err == nil {
		t.Error("bad config: expected error")
	}
	if _, _, err := run(t, "--config", "~/bad.toml", "list"); err == nil {
		t.Error("bad config list: expected error")
	}
}

func TestScanWithGroupsAndOverrides(t *testing.T) {
	home := setupHome(t)
	testutil.WriteFile(t, home, ".repobento/config.toml", `roots = ["~/code"]
max_depht = 3

[groups]
"Web" = ["~/code/group"]
"Rust" = ["~/code/delta-rust"]

[overrides."alpha-go"]
summary = "Manual summary for alpha."
tags = ["active", "cli"]

[overrides."ghost"]
summary = "nobody"
`)
	out, stderr, err := run(t, "refresh")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "Indexed 6 projects") {
		t.Errorf("stdout: %q", out)
	}
	for _, w := range []string{`unknown key "max_depht"`, `override "ghost" matches no scanned project`} {
		if !strings.Contains(stderr, w) {
			t.Errorf("stderr missing %q:\n%s", w, stderr)
		}
	}

	md := readFile(t, filepath.Join(home, ".repobento", "projects.md"))
	web := strings.Index(md, "## Web\n- **beta-web**")
	rust := strings.Index(md, "## Rust\n- **delta-rust**")
	other := strings.Index(md, "## Other\n- **alpha-go** — `~/code/alpha-go` — Go #active #cli\n  Manual summary for alpha.")
	if web < 0 || rust < web || other < rust {
		t.Errorf("unexpected layout (web=%d rust=%d other=%d):\n%s", web, rust, other, md)
	}

	out, _, err = run(t, "list")
	if err != nil || !strings.Contains(out, "TAGS") || !strings.Contains(out, "active, cli") {
		t.Errorf("list: %v\n%s", err, out)
	}
}
