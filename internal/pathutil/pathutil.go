// Package pathutil converts between "~"-prefixed and absolute paths.
package pathutil

import (
	"path/filepath"
	"strings"
)

// Expand turns "~" or "~/x" into an absolute path under home and cleans the result.
// Relative paths are made absolute against the current working directory.
func Expand(p, home string) (string, error) {
	switch {
	case p == "~":
		p = home
	case strings.HasPrefix(p, "~/"):
		p = filepath.Join(home, p[2:])
	}
	return filepath.Abs(p)
}

// Contract replaces a leading home directory with "~" for display.
func Contract(p, home string) string {
	if home == "" {
		return p
	}
	home = filepath.Clean(home)
	if p == home {
		return "~"
	}
	if rest, ok := strings.CutPrefix(p, home+string(filepath.Separator)); ok {
		return "~/" + filepath.ToSlash(rest)
	}
	return p
}

// IsWithin reports whether p equals dir or lies below it. Both must be clean absolute paths.
func IsWithin(p, dir string) bool {
	return p == dir || strings.HasPrefix(p, dir+string(filepath.Separator))
}
