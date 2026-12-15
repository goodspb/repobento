package extract

import (
	"path/filepath"
	"testing"

	"github.com/goodspb/repobento/internal/testutil"
)

func TestSummaryFixtures(t *testing.T) {
	ws := testutil.CopyFixture(t, "workspace")
	cases := map[string]string{
		"alpha-go":       "A fast CLI for indexing local git repositories. It runs entirely offline.",
		"group/beta-web": "词汇学习 App 的 Web 前端，基于 Next.js。",
		"group/gamma-py": "Data pipeline for nightly reports",
		"delta-rust":     "Delta is a Rust port of the legacy billing engine.",
		"flutter-app":    "Mobile client for the vocab service",
		"empty-repo":     "",
	}
	for rel, want := range cases {
		if got := Summary(filepath.Join(ws, rel)); got != want {
			t.Errorf("%s: got %q, want %q", rel, got, want)
		}
	}
}

func TestSummaryReadmeOrderAndManifests(t *testing.T) {
	root := t.TempDir()
	testutil.WriteFile(t, root, "r/README.txt", "Plain text readme")
	testutil.WriteFile(t, root, "r/README.md", "# T\n\nMarkdown readme wins")
	if got := Summary(filepath.Join(root, "r")); got != "Markdown readme wins" {
		t.Errorf("readme order: %q", got)
	}

	testutil.WriteFile(t, root, "boiler/CLAUDE.md", "This file provides guidance to Claude Code.\n")
	testutil.WriteFile(t, root, "boiler/package.json", `{"description": "From **package.json**"}`)
	if got := Summary(filepath.Join(root, "boiler")); got != "From package.json" {
		t.Errorf("boilerplate fallback: %q", got)
	}

	manifests := map[string][2]string{
		"poetry": {"pyproject.toml", "[tool.poetry]\ndescription = \"Poetry desc\"\n"},
		"cargo":  {"Cargo.toml", "[package]\ndescription = \"Crate desc\"\n"},
		"pom":    {"pom.xml", "<project><dependencies><dependency><description>no</description></dependency></dependencies><description>Pom desc</description></project>"},
		"pub":    {"pubspec.yaml", "name: x\ndescription: 'Dart desc'\n"},
		"folded": {"pubspec.yaml", "description: >\n  folded\n"},
		"badjs":  {"package.json", "{not json"},
		"badtom": {"Cargo.toml", "[package"},
	}
	want := map[string]string{
		"poetry": "Poetry desc", "cargo": "Crate desc", "pom": "Pom desc",
		"pub": "Dart desc", "folded": "", "badjs": "", "badtom": "",
	}
	for dir, m := range manifests {
		testutil.WriteFile(t, root, dir+"/"+m[0], m[1])
		if got := Summary(filepath.Join(root, dir)); got != want[dir] {
			t.Errorf("%s: got %q, want %q", dir, got, want[dir])
		}
	}
}

func TestSummaryIgnoresDirectoryNamedReadme(t *testing.T) {
	root := t.TempDir()
	testutil.WriteFile(t, root, "p/README.md/inner.txt", "x")
	if got := Summary(filepath.Join(root, "p")); got != "" {
		t.Errorf("got %q", got)
	}
}
