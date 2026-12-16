package workspace

import (
	"errors"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"
	"github.com/goodspb/repobento/internal/testutil"
)

func TestEditCodexConfigRoundTrip(t *testing.T) {
	dirs := []string{"/src/api", `C:\src\web "x"`}
	tests := []struct{ name, orig string }{
		{"empty", ""},
		{"user keys", "model = \"o3\"\n\n[profiles.fast]\nmodel = \"mini\"\n"},
		{"no trailing newline", "# mine\nmodel = \"o3\""},
		{"leading blank line", "\n\nmodel = \"o3\"\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc, keep, err := editCodexConfig(tt.orig, true, false, dirs)
			if err != nil || !keep {
				t.Fatalf("add: keep=%v err=%v", keep, err)
			}
			var cfg struct {
				Sandbox struct {
					Roots []string `toml:"writable_roots"`
				} `toml:"sandbox_workspace_write"`
				Model string `toml:"model"`
			}
			if _, err := toml.Decode(doc, &cfg); err != nil {
				t.Fatalf("result is not TOML: %v\n%s", err, doc)
			}
			if strings.Join(cfg.Sandbox.Roots, "|") != strings.Join(dirs, "|") {
				t.Errorf("roots = %q", cfg.Sandbox.Roots)
			}
			if strings.Contains(tt.orig, "model") && cfg.Model != "o3" {
				t.Errorf("user key lost or captured by a table:\n%s", doc)
			}
			again, _, err := editCodexConfig(doc, true, false, dirs)
			if err != nil || again != doc {
				t.Errorf("not idempotent: %v\n%s", err, again)
			}
			back, keep, err := editCodexConfig(doc, true, false, nil)
			if err != nil || !keep || back != tt.orig {
				t.Errorf("remove: keep=%v err=%v\n got %q\nwant %q", keep, err, back, tt.orig)
			}
		})
	}
}

func TestEditCodexConfigCreatedFile(t *testing.T) {
	doc, keep, err := editCodexConfig("", false, false, []string{"/a"})
	if err != nil || !keep {
		t.Fatalf("keep=%v err=%v", keep, err)
	}
	if _, keep, err := editCodexConfig(doc, true, true, nil); err != nil || keep {
		t.Errorf("a file repobento created should go: keep=%v err=%v", keep, err)
	}
	if _, keep, err := editCodexConfig("", false, false, nil); err != nil || keep {
		t.Errorf("nothing to write: keep=%v err=%v", keep, err)
	}
}

func TestEditCodexConfigRefuses(t *testing.T) {
	block := tomlBegin + "\n" + codexTable + ".writable_roots = []\n" + tomlEnd + "\n"
	tests := []struct{ name, doc string }{
		{"invalid TOML", "model = \n"},
		{"user sets the table", "[sandbox_workspace_write]\nnetwork_access = true\n"},
		{"user sets a dotted key", "sandbox_workspace_write.network_access = true\n"},
		{"missing end", tomlBegin + "\nx = 1\n"},
		{"stray end", "x = 1\n" + tomlEnd + "\n"},
		{"block moved", "x = 1\n" + block},
		{"repeated block", block + block},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, _, err := editCodexConfig(tt.doc, true, false, []string{"/a"}); !errors.Is(err, errCodexConfig) {
				t.Errorf("err = %v, want errCodexConfig", err)
			}
		})
	}
}

func TestSyncCodexAndGemini(t *testing.T) {
	f := newFixture(t)
	userCodex := "model = \"o3\"\n"
	userGemini := "{\n  // mine\n  \"context\": { \"fileName\": [\"AGENTS.md\"] }\n}\n"
	testutil.WriteFile(t, f.root, CodexConfigFile, userCodex)
	testutil.WriteFile(t, f.root, GeminiSettingsFile, userGemini)

	if _, err := Sync(f.root, "team", f.res); err != nil {
		t.Fatal(err)
	}
	codex := f.read(t, CodexConfigFile)
	if !strings.HasPrefix(codex, tomlBegin) || !strings.Contains(codex, tomlQuote(f.api)) || !strings.HasSuffix(codex, userCodex) {
		t.Errorf("codex config:\n%s", codex)
	}
	gemini := f.read(t, GeminiSettingsFile)
	for _, want := range []string{"// mine", `"includeDirectories"`, f.api, f.web, `"AGENTS.md"`} {
		if !strings.Contains(gemini, want) {
			t.Errorf("gemini settings lack %q:\n%s", want, gemini)
		}
	}
	local := f.read(t, LocalProjectsFile)
	if !strings.HasPrefix(local, ownedHeader) || !strings.Contains(local, f.api) {
		t.Errorf("%s:\n%s", LocalProjectsFile, local)
	}

	if _, err := Clean(f.root); err != nil {
		t.Fatal(err)
	}
	if got := f.read(t, CodexConfigFile); got != userCodex {
		t.Errorf("codex config after clean: %q", got)
	}
	if got := f.read(t, GeminiSettingsFile); got != userGemini {
		t.Errorf("gemini settings after clean: %q", got)
	}
	if f.exists(LocalProjectsDir) {
		t.Errorf("%s still exists after clean", LocalProjectsDir)
	}
}

// A Codex config repobento cannot edit stops the sync with an error and is
// left as it was.
func TestSyncCodexConflict(t *testing.T) {
	f := newFixture(t)
	orig := "[sandbox_workspace_write]\nwritable_roots = [\"/mine\"]\n"
	testutil.WriteFile(t, f.root, CodexConfigFile, orig)
	_, err := Sync(f.root, "team", f.res)
	if err == nil || !strings.Contains(err.Error(), CodexConfigFile) {
		t.Fatalf("err = %v", err)
	}
	if got := f.read(t, CodexConfigFile); got != orig {
		t.Errorf("config modified: %q", got)
	}
	// What was written before the failure is still cleaned up.
	if _, err := Clean(f.root); err != nil {
		t.Fatal(err)
	}
	if f.exists(ClaudeLocalFile) || f.exists(GeminiSettingsFile) {
		t.Error("clean left generated files")
	}
}
