package workspace

import (
	"fmt"
	"path/filepath"
	"strings"
)

const gitignoreHeader = "# repobento workspace: machine-local files written by `rbo sync`"

// IgnoredPaths are the machine-local files a workspace must not commit.
func IgnoredPaths(name string) []string {
	return []string{
		"/" + LocalFileName,
		"/" + ClaudeLocalFile,
		"/" + SettingsFile,
		"/" + StateFile,
		"/" + CodeWorkspaceFile(name),
		"/" + WorktreesDir + "/",
		"/" + LocalProjectsDir + "/",
		"/" + GeminiSettingsFile,
		"/" + CodexConfigFile,
	}
}

// EnsureGitignore appends the machine-local paths missing from .gitignore.
func EnsureGitignore(root, name string) (Outcome, error) {
	path := filepath.Join(root, ".gitignore")
	old, exists, err := readFile(path)
	if err != nil {
		return Unchanged, err
	}
	present := map[string]bool{}
	for _, line := range strings.Split(old, "\n") {
		line = strings.TrimSpace(line)
		present[line] = true
		present["/"+strings.TrimPrefix(line, "/")] = true
	}
	var missing []string
	for _, p := range IgnoredPaths(name) {
		if !present[p] {
			missing = append(missing, p)
		}
	}
	if len(missing) == 0 {
		return Unchanged, nil
	}
	doc := old
	if doc != "" && !strings.HasSuffix(doc, "\n") {
		doc += "\n"
	}
	if doc != "" {
		doc += "\n"
	}
	if !present[gitignoreHeader] {
		doc += gitignoreHeader + "\n"
	}
	doc += strings.Join(missing, "\n") + "\n"
	return writeIfChanged(path, old, doc, exists, true)
}

// WriteAgentTemplates creates the workspace's shared instruction files,
// leaving any that exist alone: AGENTS.md holds the instructions (Codex reads
// it), and CLAUDE.md and GEMINI.md import it for Claude Code and Gemini CLI.
// It returns the files it created.
func WriteAgentTemplates(root, name string) ([]string, error) {
	agents := fmt.Sprintf(`# %s workspace

This repository groups several projects into one workspace; they are listed in
%s. %s, written by `+"`rbo sync`"+` and not committed,
maps each project name to its path on this machine and summarizes it. Read it
first, and refer to projects by these names.

Add instructions that apply across the workspace below.
`, name, FileName, LocalProjectsFile)
	files := []struct{ name, body string }{
		{"AGENTS.md", agents},
		{"CLAUDE.md", importAgents},
		{"GEMINI.md", importAgents},
	}
	var created []string
	for _, f := range files {
		path := filepath.Join(root, f.name)
		old, exists, err := readFile(path)
		if err != nil {
			return created, err
		}
		if exists {
			continue
		}
		if _, err := writeIfChanged(path, old, f.body, false, true); err != nil {
			return created, err
		}
		created = append(created, f.name)
	}
	return created, nil
}

// importAgents makes an agent's instruction file load AGENTS.md.
const importAgents = "@AGENTS.md\n"
