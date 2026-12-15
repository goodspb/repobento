package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/goodspb/repobento/internal/project"
	"github.com/goodspb/repobento/internal/testutil"
)

func TestShow(t *testing.T) {
	home := setupHome(t)
	testutil.WriteFile(t, home, ".repobento/config.toml",
		"roots = [\"~/code\"]\n[groups]\n\"Web\" = [\"~/code/group\"]\n[overrides.alpha-go]\ntags = [\"active\"]\n")
	testutil.MakeRepo(t, home, "code/group/alpha-go") // a second project with the same name
	mustRun(t, "scan")

	out, _ := mustRun(t, "show", "Beta-Web") // case-insensitive fallback
	for _, w := range []string{"beta-web\n", "Path:        ~/code/group/beta-web", "Group:       Web",
		"Stack:       TypeScript, Next.js", "Agent docs:  yes", "Summary:     词汇学习"} {
		if !strings.Contains(out, w) {
			t.Errorf("show output missing %q:\n%s", w, out)
		}
	}

	out, _ = mustRun(t, "show", "alpha-go")
	if strings.Count(out, "Path:") != 2 || !strings.Contains(out, "Remote:      https://github.com/goodspb/alpha-go.git") {
		t.Errorf("duplicate names should both show:\n%s", out)
	}

	out, _ = mustRun(t, "show", "~/code/alpha-go", "--json")
	var ps []project.Project
	if err := json.Unmarshal([]byte(out), &ps); err != nil || len(ps) != 1 || ps[0].Tags[0] != "active" {
		t.Errorf("show by path --json: %v\n%s", err, out)
	}

	if _, _, err := run(t, "show", "alpha"); err == nil || !strings.Contains(err.Error(), "did you mean: alpha-go") {
		t.Errorf("suggestion: %v", err)
	}
	if _, _, err := run(t, "show", "zzz"); err == nil || !strings.Contains(err.Error(), "rbo list") {
		t.Errorf("not found: %v", err)
	}
	if _, _, err := run(t, "show"); err == nil {
		t.Error("missing argument: expected error")
	}
}

func TestShowSuggestionsAreCapped(t *testing.T) {
	var ps []project.Project
	for _, n := range []string{"app-a", "app-b", "app-c", "app-d", "app-e", "app-f", "app-a"} {
		ps = append(ps, project.Project{Name: n, Path: "/x/" + n})
	}
	_, err := findProjects(ps, "app", "/h")
	if err == nil || !strings.HasSuffix(err.Error(), "app-a, app-b, app-c, app-d, app-e, …") {
		t.Errorf("got %v", err)
	}
}
