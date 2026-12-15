package config

import (
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/goodspb/repobento/internal/pathutil"
	"github.com/goodspb/repobento/internal/project"
)

// ApplyOverrides returns a copy of projects with overrides applied, plus the
// sorted override keys that matched no project. A path key ("~/x" or "/x")
// takes precedence over a name key for the same project.
func ApplyOverrides(projects []project.Project, overrides map[string]Override, home string) ([]project.Project, []string) {
	byPath := map[string]string{} // abs path -> key
	for key := range overrides {
		if isPathKey(key) {
			if abs, err := pathutil.Expand(key, home); err == nil {
				byPath[abs] = key
			}
		}
	}

	used := map[string]bool{}
	out := make([]project.Project, len(projects))
	for i, p := range projects {
		key, ok := byPath[p.Path]
		if !ok {
			if _, named := overrides[p.Name]; named && !isPathKey(p.Name) {
				key, ok = p.Name, true
			}
		}
		if ok {
			used[key] = true
			p = apply(p, overrides[key])
		}
		out[i] = p
	}

	var unmatched []string
	for key := range overrides {
		if !used[key] {
			unmatched = append(unmatched, key)
		}
	}
	sort.Strings(unmatched)
	return out, unmatched
}

func isPathKey(key string) bool {
	return strings.HasPrefix(key, "~") || filepath.IsAbs(key)
}

func apply(p project.Project, ov Override) project.Project {
	if s := strings.Join(strings.Fields(ov.Summary), " "); s != "" {
		p.Summary = s
	}
	if len(ov.Tags) > 0 {
		p.Tags = slices.Clone(ov.Tags)
	}
	return p
}
