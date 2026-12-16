package workspace

import (
	"strings"
	"testing"

	"github.com/goodspb/repobento/internal/testutil"
)

func TestEnsureGitignore(t *testing.T) {
	tests := []struct{ name, orig, want string }{
		{"new", "", gitignoreHeader + "\n" + strings.Join(IgnoredPaths("team"), "\n") + "\n"},
		{
			"appends to existing without newline",
			"node_modules",
			"node_modules\n\n" + gitignoreHeader + "\n" + strings.Join(IgnoredPaths("team"), "\n") + "\n",
		},
		{
			"only missing lines; unslashed counts",
			"CLAUDE.local.md\n/repobento.local.toml\n",
			"CLAUDE.local.md\n/repobento.local.toml\n\n" + gitignoreHeader + "\n" +
				"/.claude/settings.local.json\n/.claude/repobento-sync.json\n/team.code-workspace\n/.worktrees/\n" +
				"/.repobento/\n/.gemini/settings.json\n/.codex/config.toml\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			if tt.orig != "" {
				testutil.WriteFile(t, root, ".gitignore", tt.orig)
			}
			if _, err := EnsureGitignore(root, "team"); err != nil {
				t.Fatal(err)
			}
			if got := readString(t, root+"/.gitignore"); got != tt.want {
				t.Fatalf("got %q\nwant %q", got, tt.want)
			}
			o, err := EnsureGitignore(root, "team")
			if err != nil || o != Unchanged {
				t.Errorf("second run: %s, %v", o, err)
			}
		})
	}
}

func TestEnsureGitignoreRename(t *testing.T) {
	root := t.TempDir()
	if _, err := EnsureGitignore(root, "a"); err != nil {
		t.Fatal(err)
	}
	if _, err := EnsureGitignore(root, "b"); err != nil {
		t.Fatal(err)
	}
	got := readString(t, root+"/.gitignore")
	if strings.Count(got, gitignoreHeader) != 1 || !strings.HasSuffix(got, "/b.code-workspace\n") {
		t.Errorf("got:\n%s", got)
	}
}

func TestWriteAgentTemplates(t *testing.T) {
	root := t.TempDir()
	testutil.WriteFile(t, root, "CLAUDE.md", "mine")
	created, err := WriteAgentTemplates(root, "team")
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(created, ","); got != "AGENTS.md,GEMINI.md" {
		t.Errorf("created = %s", got)
	}
	if got := readString(t, root+"/AGENTS.md"); !strings.HasPrefix(got, "# team workspace\n") || !strings.Contains(got, LocalProjectsFile) {
		t.Errorf("AGENTS.md:\n%s", got)
	}
	if got := readString(t, root+"/GEMINI.md"); got != "@AGENTS.md\n" {
		t.Errorf("GEMINI.md = %q", got)
	}
	if got := readString(t, root+"/CLAUDE.md"); got != "mine" {
		t.Errorf("existing CLAUDE.md touched: %q", got)
	}
	if created, err := WriteAgentTemplates(root, "team"); err != nil || len(created) != 0 {
		t.Errorf("second run: %v, %v", created, err)
	}
}
