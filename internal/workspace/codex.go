package workspace

import (
	"errors"
	"fmt"
	"strings"

	"github.com/BurntSushi/toml"
)

// Codex reads extra writable directories from
// sandbox_workspace_write.writable_roots in the project's .codex/config.toml.
// The file may hold the user's own settings, and TOML text cannot be edited
// through a parser without losing comments, so repobento owns a marked block
// at the top of the file. It uses a dotted key there, because a table header
// would capture the user's top-level keys that follow it.

const (
	tomlBegin    = "# repobento:begin (written by `rbo sync`; do not edit)"
	tomlBeginTag = "# repobento:begin"
	tomlEnd      = "# repobento:end"
	codexTable   = "sandbox_workspace_write"
)

var errCodexConfig = errors.New("cannot edit")

// editCodexConfig sets repobento's writable_roots block in doc. With dirs
// empty it removes the block, restoring the original bytes. keep is false
// when the file should be deleted: repobento created it and nothing else is
// left.
func editCodexConfig(doc string, exists, created bool, dirs []string) (string, bool, error) {
	user, had, err := splitTOMLBlock(doc)
	if err != nil {
		return "", false, err
	}
	if len(dirs) == 0 {
		// Removing the block needs nothing from the user's part of the file.
		if !had {
			return doc, exists, nil
		}
		return user, !(created && user == ""), nil
	}
	if err := checkUserTOML(user); err != nil {
		return "", false, err
	}
	block := tomlBegin + "\n" + codexTable + ".writable_roots = " + tomlStrings(dirs) + "\n" + tomlEnd + "\n"
	out := block
	if user != "" {
		out += "\n" + user
	}
	if _, err := toml.Decode(out, new(map[string]any)); err != nil {
		return "", false, fmt.Errorf("%w: the result would not be valid TOML: %v", errCodexConfig, err)
	}
	return out, true, nil
}

// splitTOMLBlock returns doc without repobento's block, and whether there
// was one. Damaged or repeated markers are an error, so the file is left
// alone.
func splitTOMLBlock(doc string) (string, bool, error) {
	begins, ends := strings.Count(doc, tomlBeginTag), strings.Count(doc, tomlEnd)
	if begins == 0 && ends == 0 {
		return doc, false, nil
	}
	if begins != 1 || ends != 1 || !strings.HasPrefix(doc, tomlBeginTag) {
		return "", false, fmt.Errorf("%w: its repobento markers are damaged or moved; remove them by hand", errCodexConfig)
	}
	i := strings.Index(doc, tomlEnd) + len(tomlEnd)
	if i < len(doc) && doc[i] == '\n' {
		i++
	}
	rest := doc[i:]
	// Inverse of the blank line editCodexConfig puts between block and user text.
	return strings.TrimPrefix(rest, "\n"), true, nil
}

// checkUserTOML refuses files repobento cannot add its key to safely.
func checkUserTOML(user string) error {
	var m map[string]any
	if _, err := toml.Decode(user, &m); err != nil {
		return fmt.Errorf("%w: %v", errCodexConfig, err)
	}
	if _, ok := m[codexTable]; ok {
		return fmt.Errorf("%w: it already sets %s; add the project directories to its writable_roots yourself", errCodexConfig, codexTable)
	}
	return nil
}

// tomlStrings renders an inline array of TOML basic strings.
func tomlStrings(ss []string) string {
	parts := make([]string, len(ss))
	for i, s := range ss {
		parts[i] = tomlQuote(s)
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

func tomlQuote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"' || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&b, "\\u%04X", r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}
