package install

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/goodspb/repobento/internal/pathutil"
)

// Agent names accepted on the command line and in config [targets].
const (
	Claude = "claude"
	Codex  = "codex"
	Gemini = "gemini"
)

// Agents lists every supported agent in display order.
var Agents = []string{Claude, Codex, Gemini}

// Target is one agent's global instruction file.
type Target struct {
	Agent string
	// Path is the file install writes to.
	Path string
	// Paths lists every file uninstall should clean (Path first).
	Paths []string
	// AgentDir is the agent's home directory; its absence suggests the
	// agent is not installed.
	AgentDir string
	// Note explains a non-obvious choice of Path, if any.
	Note string
}

// Env looks up environment variables (os.Getenv in production).
type Env func(string) string

// Resolve finds the global instruction file for agent. A non-empty
// configured path (from config [targets]) wins over detection.
func Resolve(agent, configured, home string, env Env) (Target, error) {
	var t Target
	switch agent {
	case Claude:
		t = claudeTarget(home, env)
	case Codex:
		t = codexTarget(home, env)
	case Gemini:
		t = geminiTarget(home)
	default:
		return Target{}, fmt.Errorf("unknown agent %q (want one of %s)", agent, strings.Join(Agents, ", "))
	}
	if configured != "" {
		p, err := pathutil.Expand(configured, home)
		if err != nil {
			return Target{}, fmt.Errorf("resolve %s target %q: %w", agent, configured, err)
		}
		t.Path, t.Paths, t.Note = p, []string{p}, ""
		t.AgentDir = filepath.Dir(p)
	}
	return t, nil
}

func dirFromEnv(env Env, key, fallback string) string {
	if v := strings.TrimSpace(env(key)); v != "" {
		return filepath.Clean(v)
	}
	return fallback
}

// claudeTarget: $CLAUDE_CONFIG_DIR relocates ~/.claude.
func claudeTarget(home string, env Env) Target {
	dir := dirFromEnv(env, "CLAUDE_CONFIG_DIR", filepath.Join(home, ".claude"))
	p := filepath.Join(dir, "CLAUDE.md")
	return Target{Agent: Claude, Path: p, Paths: []string{p}, AgentDir: dir}
}

// codexTarget: $CODEX_HOME (default ~/.codex). Codex reads only the first
// non-empty of AGENTS.override.md and AGENTS.md, so a block in AGENTS.md
// would be ignored while a non-empty override exists.
func codexTarget(home string, env Env) Target {
	dir := dirFromEnv(env, "CODEX_HOME", filepath.Join(home, ".codex"))
	base := filepath.Join(dir, "AGENTS.md")
	override := filepath.Join(dir, "AGENTS.override.md")
	t := Target{Agent: Codex, Path: base, Paths: []string{base, override}, AgentDir: dir}
	if nonEmptyFile(override) {
		t.Path, t.Paths = override, []string{override, base}
		t.Note = "AGENTS.override.md exists, and Codex reads it instead of AGENTS.md"
	}
	return t
}

// geminiTarget: ~/.gemini/GEMINI.md, unless settings.json renames the
// context file via context.fileName (a string or a list).
func geminiTarget(home string) Target {
	dir := filepath.Join(home, ".gemini")
	name, note := geminiFileName(filepath.Join(dir, "settings.json"))
	p := filepath.Join(dir, name)
	return Target{Agent: Gemini, Path: p, Paths: []string{p}, AgentDir: dir, Note: note}
}

func geminiFileName(settingsPath string) (string, string) {
	const def = "GEMINI.md"
	data, err := os.ReadFile(settingsPath)
	if err != nil {
		return def, ""
	}
	var s struct {
		Context struct {
			FileName json.RawMessage `json:"fileName"`
		} `json:"context"`
	}
	if json.Unmarshal(data, &s) != nil || len(s.Context.FileName) == 0 {
		return def, ""
	}
	var names []string
	var one string
	if json.Unmarshal(s.Context.FileName, &one) == nil {
		names = []string{one}
	} else if json.Unmarshal(s.Context.FileName, &names) != nil {
		return def, ""
	}
	names = slices.DeleteFunc(names, func(n string) bool {
		return n == "" || n != filepath.Base(n) || n == "." || n == ".."
	})
	if len(names) == 0 || slices.Contains(names, def) {
		return def, ""
	}
	return names[0], fmt.Sprintf("settings.json sets context.fileName to %q", names[0])
}

func nonEmptyFile(p string) bool {
	data, err := os.ReadFile(p)
	return err == nil && strings.TrimSpace(string(data)) != ""
}
