package config

import (
	"fmt"
	"sort"
	"strings"

	"github.com/goodspb/repobento/internal/fsutil"
)

const header = `# repobento configuration — https://github.com/goodspb/repobento
# Paths may start with "~". Re-run ` + "`rbo refresh`" + ` after editing.

`

const targetsHelp = `
# Global instruction files used by ` + "`rbo install`" + `. Leave unset to auto-detect
# (honours CLAUDE_CONFIG_DIR, CODEX_HOME and Gemini's context.fileName).
# claude = "~/.claude/CLAUDE.md"
# codex = "~/.codex/AGENTS.md"
# gemini = "~/.gemini/GEMINI.md"
`

const overridesHelp = `
# Per-project overrides survive re-scans. Key by project name, or by path
# ("~/code/x") when two projects share a name.
# [overrides."my-project"]
# summary = "What this project is, in one line."
# tags = ["active"]
`

// Encode renders c as a commented TOML document. Unknown is not written.
func Encode(c Config) []byte {
	var b strings.Builder
	b.WriteString(header)
	b.WriteString("# Directories to scan for git repositories.\n")
	fmt.Fprintf(&b, "roots = %s\n", quoteList(c.Roots))
	fmt.Fprintf(&b, "max_depth = %d\n", c.MaxDepth)
	fmt.Fprintf(&b, "exclude = %s\n", quoteList(c.Exclude))
	fmt.Fprintf(&b, "output = %s\n", quote(c.Output))

	b.WriteString("\n# Projects under these directories are listed under the group's heading,\n")
	b.WriteString("# in this order. Anything else goes under \"Other\".\n")
	b.WriteString("[groups]\n")
	for _, g := range c.Groups {
		fmt.Fprintf(&b, "%s = %s\n", quote(g.Name), quoteList(g.Paths))
	}

	b.WriteString(targetsHelp)
	b.WriteString("[targets]\n")
	for _, agent := range sortedKeys(c.Targets) {
		fmt.Fprintf(&b, "%s = %s\n", agent, quote(c.Targets[agent]))
	}

	b.WriteString(overridesHelp)
	for _, k := range sortedKeys(c.Overrides) {
		ov := c.Overrides[k]
		fmt.Fprintf(&b, "\n[overrides.%s]\n", quote(k))
		if ov.Summary != "" {
			fmt.Fprintf(&b, "summary = %s\n", quote(ov.Summary))
		}
		if len(ov.Tags) > 0 {
			fmt.Fprintf(&b, "tags = %s\n", quoteList(ov.Tags))
		}
	}
	return []byte(b.String())
}

// Save writes c to path atomically.
func Save(path string, c Config) error {
	return fsutil.WriteAtomic(path, Encode(c), 0o644)
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func quoteList(items []string) string {
	q := make([]string, len(items))
	for i, s := range items {
		q[i] = quote(s)
	}
	return "[" + strings.Join(q, ", ") + "]"
}

// quote produces a TOML basic string.
func quote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if r < 0x20 || r == 0x7f {
				fmt.Fprintf(&b, `\u%04X`, r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}
