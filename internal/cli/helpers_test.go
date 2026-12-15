package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/goodspb/repobento/internal/config"
	"github.com/goodspb/repobento/internal/testutil"
)

func setupHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	// Keep the developer's real agent settings out of the tests.
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("CODEX_HOME", "")
	ws := testutil.CopyFixture(t, "workspace")
	if err := os.Rename(ws, filepath.Join(home, "code")); err != nil {
		t.Fatal(err)
	}
	return home
}

func run(t *testing.T, args ...string) (string, string, error) {
	t.Helper()
	return runWithInput(t, "", args...)
}

func runWithInput(t *testing.T, input string, args ...string) (string, string, error) {
	t.Helper()
	var out, errb bytes.Buffer
	cmd := NewRootCmd("1.2.3")
	cmd.SetIn(strings.NewReader(input))
	cmd.SetOut(&out)
	cmd.SetErr(&errb)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return out.String(), errb.String(), err
}

func mustRun(t *testing.T, args ...string) (string, string) {
	t.Helper()
	out, stderr, err := run(t, args...)
	if err != nil {
		t.Fatalf("rbo %v: %v\nstdout:\n%s\nstderr:\n%s", args, err, out, stderr)
	}
	return out, stderr
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func loadCfg(t *testing.T, home string) config.Config {
	t.Helper()
	cfg, err := config.Load(filepath.Join(home, ".repobento", "config.toml"))
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}
