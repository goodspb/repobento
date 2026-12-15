package workspace

import (
	"fmt"
	"slices"
)

// Claude Code reads extra working directories from
// permissions.additionalDirectories in .claude/settings.local.json. That
// file also holds permission rules Claude Code writes itself, so repobento
// edits only the directories it added and leaves everything else alone.

const (
	permissionsKey = "permissions"
	dirsKey        = "additionalDirectories"
)

// settingsEdit is the result of editing settings.local.json.
type settingsEdit struct {
	doc      string
	keep     bool   // false: the file should be deleted (repobento created it and it is now empty)
	inserted string // the key repobento added, if any, so a later clean can remove it
}

// editSettings replaces the directories repobento owns (prev) with want.
// created says repobento created the file; inserted is the key it added
// earlier. With want empty this undoes what earlier syncs did.
func editSettings(doc string, exists bool, prev, want []string, inserted string, created bool) (settingsEdit, error) {
	if !exists {
		if len(want) == 0 {
			return settingsEdit{}, nil
		}
		text, err := renderJSON(map[string]any{permissionsKey: map[string]any{dirsKey: want}}, "")
		return settingsEdit{doc: text + "\n", keep: true}, err
	}
	root, err := parseJSONC(doc)
	if err != nil {
		return settingsEdit{}, err
	}
	pi := root.find(permissionsKey)
	if pi < 0 {
		if len(want) == 0 {
			return settingsEdit{doc: doc, keep: true}, nil
		}
		out, err := insertMember(doc, root, permissionsKey, map[string]any{dirsKey: want})
		return settingsEdit{doc: out, keep: true, inserted: permissionsKey}, err
	}
	perm := root.members[pi].value
	if perm.kind != kindObject {
		return settingsEdit{}, fmt.Errorf("%w: %q is not an object", errJSONC, permissionsKey)
	}
	di := perm.find(dirsKey)
	if di < 0 {
		if len(want) == 0 {
			return settingsEdit{doc: doc, keep: true, inserted: keepIf(inserted, permissionsKey)}, nil
		}
		out, err := insertMember(doc, perm, dirsKey, want)
		return settingsEdit{doc: out, keep: true, inserted: firstNonEmpty(inserted, dirsKey)}, err
	}
	arr := perm.members[di].value
	existing, err := arr.stringElems(doc)
	if err != nil {
		return settingsEdit{}, fmt.Errorf("%s.%s: %w", permissionsKey, dirsKey, err)
	}
	next := mergeDirs(existing, prev, want)
	if len(next) == 0 {
		if created && len(root.members) == 1 && len(perm.members) == 1 {
			return settingsEdit{}, nil // only what repobento wrote is left
		}
		switch {
		case inserted == permissionsKey && len(perm.members) == 1:
			return settingsEdit{doc: removeMember(doc, root, pi), keep: true}, nil
		case inserted != "":
			return settingsEdit{doc: removeMember(doc, perm, di), keep: true}, nil
		}
	}
	if slices.Equal(next, existing) {
		return settingsEdit{doc: doc, keep: true, inserted: inserted}, nil
	}
	text, err := renderJSON(nonNil(next), lineIndent(doc, perm.members[di].keyStart))
	if err != nil {
		return settingsEdit{}, err
	}
	return settingsEdit{doc: replaceValue(doc, arr, text), keep: true, inserted: inserted}, nil
}

// mergeDirs keeps the user's entries in place, drops the ones repobento
// added before, and appends want.
func mergeDirs(existing, prev, want []string) []string {
	out := make([]string, 0, len(existing)+len(want))
	for _, d := range existing {
		if !slices.Contains(prev, d) {
			out = append(out, d)
		}
	}
	for _, d := range want {
		if !slices.Contains(out, d) {
			out = append(out, d)
		}
	}
	return out
}

func keepIf(s, want string) string {
	if s == want {
		return s
	}
	return ""
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
