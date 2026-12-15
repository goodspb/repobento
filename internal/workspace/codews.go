package workspace

import "fmt"

// Folder is one entry in a VS Code workspace file. VS Code makes the first
// folder Claude Code's working directory and the rest additional ones.
type Folder struct {
	Name string `json:"name,omitempty"`
	Path string `json:"path"`
}

const foldersKey = "folders"

// editCodeWorkspace sets "folders" in a VS Code workspace file. Only that
// value's text changes; comments, settings and formatting elsewhere stay.
func editCodeWorkspace(doc string, exists bool, folders []Folder) (string, error) {
	if folders == nil {
		folders = []Folder{}
	}
	if !exists {
		text, err := renderJSON(map[string]any{foldersKey: folders}, "")
		return text + "\n", err
	}
	root, err := parseJSONC(doc)
	if err != nil {
		return "", err
	}
	i := root.find(foldersKey)
	if i < 0 {
		return insertMember(doc, root, foldersKey, folders)
	}
	m := root.members[i]
	if m.value.kind != kindArray {
		return "", fmt.Errorf("%w: %q is not an array", errJSONC, foldersKey)
	}
	text, err := renderJSON(folders, lineIndent(doc, m.keyStart))
	if err != nil {
		return "", err
	}
	if doc[m.value.start:m.value.end] == text {
		return doc, nil
	}
	return replaceValue(doc, m.value, text), nil
}
