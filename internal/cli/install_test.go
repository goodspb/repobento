package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/goodspb/repobento/internal/install"
	"github.com/goodspb/repobento/internal/testutil"
)

func TestInstallReferenceRoundTrip(t *testing.T) {
	home := setupHome(t)
	original := "@RTK.md\n"
	claudeMD := testutil.WriteFile(t, home, ".claude/CLAUDE.md", original)

	out, stderr := mustRun(t, "install", "--all")
	for _, w := range []string{
		"claude: updated ~/.claude/CLAUDE.md (backup: CLAUDE.md.bak)",
		"codex: skipped, ~/.codex not found (pass --codex to install anyway)",
		"gemini: skipped, ~/.gemini not found",
	} {
		if !strings.Contains(out, w) {
			t.Errorf("install output missing %q:\n%s", w, out)
		}
	}
	if !strings.Contains(stderr, "run `rbo scan`") {
		t.Errorf("expected missing-index warning, got %q", stderr)
	}
	installed := readFile(t, claudeMD)
	body, ok := install.BlockBody(installed)
	if !ok || !strings.HasPrefix(installed, original) || !strings.Contains(body, "~/.repobento/projects.md") {
		t.Fatalf("unexpected CLAUDE.md:\n%s", installed)
	}

	out, _ = mustRun(t, "install", "--claude")
	if !strings.Contains(out, "already up to date") || readFile(t, claudeMD) != installed {
		t.Errorf("second install not idempotent:\n%s", out)
	}

	out, _ = mustRun(t, "uninstall", "--all")
	if !strings.Contains(out, "claude: removed repobento block") || !strings.Contains(out, "codex: nothing to remove") {
		t.Errorf("uninstall output:\n%s", out)
	}
	if got := readFile(t, claudeMD); got != original {
		t.Errorf("uninstall did not restore original: %q", got)
	}
}

func TestInstallExplicitCreatesFiles(t *testing.T) {
	home := setupHome(t)
	out, _ := mustRun(t, "install", "--codex", "--gemini")
	for _, f := range []string{".codex/AGENTS.md", ".gemini/GEMINI.md"} {
		if _, err := os.Stat(filepath.Join(home, f)); err != nil {
			t.Errorf("%s not created: %v\n%s", f, err, out)
		}
	}
	out, _ = mustRun(t, "uninstall", "--codex", "--gemini")
	if !strings.Contains(out, "deleted ~/.codex/AGENTS.md") {
		t.Errorf("uninstall output:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(home, ".codex/AGENTS.md")); err == nil {
		t.Error("created file should be removed again")
	}
}

func TestInstallCodexOverrideAndConfiguredTarget(t *testing.T) {
	home := setupHome(t)
	override := testutil.WriteFile(t, home, ".codex/AGENTS.override.md", "temporary rules\n")
	testutil.WriteFile(t, home, ".repobento/config.toml", "[targets]\nclaude = \"~/dotfiles/claude.md\"\n")

	out, _ := mustRun(t, "install", "--codex", "--claude")
	if !strings.Contains(out, "codex: updated ~/.codex/AGENTS.override.md") || !strings.Contains(out, "note: AGENTS.override.md exists") {
		t.Errorf("codex override not used:\n%s", out)
	}
	if !strings.Contains(out, "claude: created ~/dotfiles/claude.md") {
		t.Errorf("configured target not used:\n%s", out)
	}
	mustRun(t, "uninstall", "--codex")
	if readFile(t, override) != "temporary rules\n" {
		t.Errorf("override not restored: %q", readFile(t, override))
	}
}

func TestInstallInlineIsRefreshedByScan(t *testing.T) {
	home := setupHome(t)
	testutil.WriteFile(t, home, ".repobento/config.toml", "roots = [\"~/code\"]\n[groups]\n\"Web\" = [\"~/code/group\"]\n")
	if _, _, err := run(t, "install", "--claude", "--inline"); err == nil || !strings.Contains(err.Error(), "rbo scan") {
		t.Fatalf("inline before scan should fail, got %v", err)
	}
	mustRun(t, "scan")
	mustRun(t, "install", "--claude", "--inline")
	claudeMD := filepath.Join(home, ".claude", "CLAUDE.md")
	body, _ := install.BlockBody(readFile(t, claudeMD))
	for _, w := range []string{install.InlineTag, "## Local projects", "### Web\n- **beta-web**", "### Other\n- **alpha-go**"} {
		if !strings.Contains(body, w) {
			t.Errorf("inline block missing %q:\n%s", w, body)
		}
	}

	testutil.WriteFile(t, home, ".repobento/config.toml",
		"roots = [\"~/code\"]\n[overrides.alpha-go]\nsummary = \"Now with a manual summary.\"\n")
	out, _ := mustRun(t, "refresh")
	if !strings.Contains(out, "Refreshed inline project list in ~/.claude/CLAUDE.md") {
		t.Errorf("refresh output:\n%s", out)
	}
	if body, _ := install.BlockBody(readFile(t, claudeMD)); !strings.Contains(body, "Now with a manual summary.") {
		t.Errorf("inline block not refreshed:\n%s", body)
	}
}

func TestInstallErrors(t *testing.T) {
	home := setupHome(t)
	if _, _, err := run(t, "install"); err == nil || !strings.Contains(err.Error(), "--all") {
		t.Errorf("no agent flag: %v", err)
	}
	if _, _, err := run(t, "uninstall"); err == nil {
		t.Error("uninstall without flags: expected error")
	}
	// A malformed file fails, but the other agents are still processed.
	testutil.WriteFile(t, home, ".claude/CLAUDE.md", install.BeginMarker+"\nbroken\n")
	out, _, err := run(t, "install", "--claude", "--codex")
	if err == nil || !strings.Contains(err.Error(), "malformed") || !strings.Contains(out, "codex: created") {
		t.Errorf("err=%v out=%s", err, out)
	}
	if _, _, err := run(t, "uninstall", "--claude"); err == nil {
		t.Error("uninstall of malformed file: expected error")
	}
}
