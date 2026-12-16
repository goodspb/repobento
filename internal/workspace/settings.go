package workspace

import (
	"fmt"
	"slices"
)

// Agents read extra directories from a string array nested one level deep
// in a JSON settings file: Claude Code from permissions.additionalDirectories
// in .claude/settings.local.json, Gemini CLI from context.includeDirectories
// in .gemini/settings.json. Those files also hold the user's own settings,
// so repobento edits only the directories it added and leaves the rest alone.

// dirKeys names the object and the array inside it.
type dirKeys struct{ outer, inner string }

var (
	claudeDirKeys = dirKeys{"permissions", "additionalDirectories"}
	geminiDirKeys = dirKeys{"context", "includeDirectories"}
)

// settingsEdit is the result of editing settings.local.json.
type settingsEdit struct {
	doc      string
	keep     bool   // false: the file should be deleted (repobento created it and it is now empty)
	inserted string // the key repobento added, if any, so a later clean can remove it
}

// editSettings edits Claude Code's additionalDirectories; see editDirList.
func editSettings(doc string, exists bool, prev, want []string, inserted string, created bool) (settingsEdit, error) {
	return editDirList(doc, exists, claudeDirKeys, prev, want, inserted, created)
}

// editDirList replaces the directories repobento owns (prev) with want.
// created says repobento created the file; inserted is the key it added
// earlier. With want empty this undoes what earlier syncs did.
func editDirList(doc string, exists bool, keys dirKeys, prev, want []string, inserted string, created bool) (settingsEdit, error) {
	outerKey, innerKey := keys.outer, keys.inner
	if !exists {
		if len(want) == 0 {
			return settingsEdit{}, nil
		}
		text, err := renderJSON(map[string]any{outerKey: map[string]any{innerKey: want}}, "")
		return settingsEdit{doc: text + "\n", keep: true}, err
	}
	root, err := parseJSONC(doc)
	if err != nil {
		return settingsEdit{}, err
	}
	pi := root.find(outerKey)
	if pi < 0 {
		if len(want) == 0 {
			return settingsEdit{doc: doc, keep: true}, nil
		}
		out, err := insertMember(doc, root, outerKey, map[string]any{innerKey: want})
		return settingsEdit{doc: out, keep: true, inserted: outerKey}, err
	}
	perm := root.members[pi].value
	if perm.kind != kindObject {
		return settingsEdit{}, fmt.Errorf("%w: %q is not an object", errJSONC, outerKey)
	}
	di := perm.find(innerKey)
	if di < 0 {
		if len(want) == 0 {
			return settingsEdit{doc: doc, keep: true, inserted: keepIf(inserted, outerKey)}, nil
		}
		out, err := insertMember(doc, perm, innerKey, want)
		return settingsEdit{doc: out, keep: true, inserted: firstNonEmpty(inserted, innerKey)}, err
	}
	arr := perm.members[di].value
	existing, err := arr.stringElems(doc)
	if err != nil {
		return settingsEdit{}, fmt.Errorf("%s.%s: %w", outerKey, innerKey, err)
	}
	next := mergeDirs(existing, prev, want)
	if len(next) == 0 {
		if created && len(root.members) == 1 && len(perm.members) == 1 {
			return settingsEdit{}, nil // only what repobento wrote is left
		}
		switch {
		case inserted == outerKey && len(perm.members) == 1:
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
