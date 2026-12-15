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

// WriteClaudeTemplate creates a starter CLAUDE.md unless one exists.
func WriteClaudeTemplate(root, name string) (Outcome, error) {
	path := filepath.Join(root, "CLAUDE.md")
	old, exists, err := readFile(path)
	if err != nil || exists {
		return Unchanged, err
	}
	doc := fmt.Sprintf(`# %s workspace

This repository groups several projects into one workspace; they are listed in
%s. %s, written by `+"`rbo sync`"+`, maps each
project name to its path on this machine and summarizes it. Refer to projects
by these names.

Add instructions that apply across the workspace below.
`, name, FileName, ClaudeLocalFile)
	return writeIfChanged(path, old, doc, false, true)
}
