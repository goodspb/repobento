package workspace

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/goodspb/repobento/internal/fsutil"
	"github.com/goodspb/repobento/internal/install"
	"github.com/goodspb/repobento/internal/pathutil"
)

// Machine-local files, relative to the workspace root.
const (
	ClaudeLocalFile = "CLAUDE.local.md"
	SettingsFile    = ".claude/settings.local.json"
	StateFile       = ".claude/repobento-sync.json"
	// LocalProjectsFile lists the projects with their paths on this machine,
	// for agents without a machine-local instructions file (Codex, Gemini
	// CLI); the shared AGENTS.md tells them to read it.
	LocalProjectsFile  = LocalProjectsDir + "/local.md"
	LocalProjectsDir   = ".repobento"
	GeminiSettingsFile = ".gemini/settings.json"
	CodexConfigFile    = ".codex/config.toml"
	codeWSSuffix       = ".code-workspace"
)

// CodeWorkspaceFile is the VS Code workspace file name for a workspace.
func CodeWorkspaceFile(name string) string { return name + codeWSSuffix }

// Outcome is what happened to one file.
type Outcome string

const (
	Unchanged Outcome = "unchanged"
	Created   Outcome = "created"
	Updated   Outcome = "updated"
	Deleted   Outcome = "deleted"
)

// Change reports the outcome for one file (path relative to the root).
type Change struct {
	Path    string
	Outcome Outcome
}

// state records what earlier syncs wrote, so the next sync or clean
// touches only repobento's own entries.
type state struct {
	Dirs                 []string `json:"additional_directories,omitempty"`
	SettingsCreated      bool     `json:"settings_created,omitempty"`
	SettingsInserted     string   `json:"settings_inserted,omitempty"`
	CodeWorkspace        string   `json:"code_workspace,omitempty"`
	CodeWorkspaceCreated bool     `json:"code_workspace_created,omitempty"`
	CodeWorkspaceSum     string   `json:"code_workspace_sha256,omitempty"`
	Gemini               dirState `json:"gemini,omitzero"`
	CodexCreated         bool     `json:"codex_created,omitempty"`
}

// dirState records repobento's entries in one agent's directory list.
type dirState struct {
	Dirs     []string `json:"dirs,omitempty"`
	Created  bool     `json:"created,omitempty"`
	Inserted string   `json:"inserted,omitempty"`
}

func (d dirState) empty() bool { return len(d.Dirs) == 0 && !d.Created && d.Inserted == "" }

// Sync writes the machine-local files for the resolved projects.
func Sync(root, name string, res []Resolution) ([]Change, error) {
	return syncWith(root, name, renderBlock(res), res)
}

// SyncTask writes the machine-local files of a task folder made by
// `rbo worktree add`: entries with StatusWorktree are the task's worktrees,
// and the others point at their main checkouts.
func SyncTask(root, task, branch string, res []Resolution) ([]Change, error) {
	block := renderWith(taskIntro(task, branch), res, true)
	changes, err := syncWith(root, task, block, res)
	if err != nil {
		return changes, err
	}
	// The task folder is not committed, so it can carry Codex's and Gemini
	// CLI's own instruction files; they load them from there and, above it,
	// the workspace's AGENTS.md and GEMINI.md.
	for _, file := range []string{"AGENTS.md", "GEMINI.md"} {
		o, err := writeOwned(filepath.Join(root, file), block)
		if err != nil {
			return changes, err
		}
		changes = append(changes, Change{file, o})
	}
	return changes, nil
}

func syncWith(root, name, block string, res []Resolution) (changes []Change, err error) {
	st, err := loadState(root)
	if err != nil {
		return nil, err
	}
	// Record what was written even when a later file fails, so the next
	// sync or clean still knows which entries are repobento's.
	defer func() {
		if serr := saveState(root, st); err == nil {
			err = serr
		}
	}()
	add := func(path string, o Outcome) { changes = append(changes, Change{path, o}) }

	o, err := syncClaudeLocal(root, block)
	if err != nil {
		return changes, err
	}
	add(ClaudeLocalFile, o)

	dirs, folders := targets(root, name, res)
	if o, st, err = syncSettings(root, st, dirs); err != nil {
		return changes, err
	}
	add(SettingsFile, o)

	file := CodeWorkspaceFile(name)
	if st.CodeWorkspace != "" && st.CodeWorkspace != file {
		// The workspace was renamed: retire the old file.
		var old Outcome
		if old, err = cleanCodeWorkspace(root, st); err != nil {
			return changes, err
		}
		add(st.CodeWorkspace, old)
		st.CodeWorkspace, st.CodeWorkspaceCreated, st.CodeWorkspaceSum = "", false, ""
	}
	if o, st, err = syncCodeWorkspace(root, file, st, folders); err != nil {
		return changes, err
	}
	add(file, o)

	if o, err = writeOwned(filepath.Join(root, filepath.FromSlash(LocalProjectsFile)), block); err != nil {
		return changes, err
	}
	add(LocalProjectsFile, o)
	if o, st.Gemini, err = syncDirFile(root, GeminiSettingsFile, geminiDirKeys, st.Gemini, dirs); err != nil {
		return changes, err
	}
	add(GeminiSettingsFile, o)
	if o, st, err = syncCodex(root, st, dirs); err != nil {
		return changes, err
	}
	add(CodexConfigFile, o)
	return changes, nil
}

// Clean removes everything Sync wrote.
func Clean(root string) ([]Change, error) {
	st, err := loadState(root)
	if err != nil {
		return nil, err
	}
	var changes []Change
	o, err := cleanClaudeLocal(root)
	if err != nil {
		return nil, err
	}
	changes = append(changes, Change{ClaudeLocalFile, o})
	if o, _, err = syncSettings(root, st, nil); err != nil {
		return nil, err
	}
	changes = append(changes, Change{SettingsFile, o})
	if st.CodeWorkspace != "" {
		if o, err = cleanCodeWorkspace(root, st); err != nil {
			return nil, err
		}
		changes = append(changes, Change{st.CodeWorkspace, o})
	}
	if o, err = removeOwned(root, LocalProjectsFile); err != nil {
		return nil, err
	}
	changes = append(changes, Change{LocalProjectsFile, o})
	if o, _, err = syncDirFile(root, GeminiSettingsFile, geminiDirKeys, st.Gemini, nil); err != nil {
		return nil, err
	}
	changes = append(changes, Change{GeminiSettingsFile, o})
	if o, _, err = syncCodex(root, st, nil); err != nil {
		return nil, err
	}
	changes = append(changes, Change{CodexConfigFile, o})
	for _, f := range []string{LocalProjectsFile, GeminiSettingsFile, CodexConfigFile} {
		_ = os.Remove(filepath.Join(root, filepath.Dir(filepath.FromSlash(f)))) // only if empty
	}
	return changes, saveState(root, state{})
}

// targets lists the directories to add and the VS Code folders. Projects
// inside the workspace are reachable already and are skipped.
func targets(root, name string, res []Resolution) ([]string, []Folder) {
	var dirs []string
	folders := []Folder{{Name: name, Path: "."}}
	for _, r := range res {
		if !r.Found() || pathutil.IsWithin(r.Path, root) || slices.Contains(dirs, r.Path) {
			continue
		}
		dirs = append(dirs, r.Path)
		folders = append(folders, Folder{Name: r.Entry.Name, Path: r.Path})
	}
	return dirs, folders
}

func syncClaudeLocal(root, body string) (Outcome, error) {
	path := filepath.Join(root, ClaudeLocalFile)
	old, exists, err := readFile(path)
	if err != nil {
		return Unchanged, err
	}
	doc, err := install.Upsert(old, body)
	if err != nil {
		return Unchanged, fmt.Errorf("%s: %w", ClaudeLocalFile, err)
	}
	return writeIfChanged(path, old, doc, exists, true)
}

func cleanClaudeLocal(root string) (Outcome, error) {
	path := filepath.Join(root, ClaudeLocalFile)
	old, exists, err := readFile(path)
	if err != nil || !exists {
		return Unchanged, err
	}
	doc, found, err := install.Remove(old)
	if err != nil {
		return Unchanged, fmt.Errorf("%s: %w", ClaudeLocalFile, err)
	}
	if !found {
		return Unchanged, nil
	}
	return writeIfChanged(path, old, doc, true, doc != "")
}

func syncSettings(root string, st state, dirs []string) (Outcome, state, error) {
	prev := dirState{Dirs: st.Dirs, Created: st.SettingsCreated, Inserted: st.SettingsInserted}
	o, ds, err := syncDirFile(root, SettingsFile, claudeDirKeys, prev, dirs)
	if err != nil {
		return Unchanged, st, err
	}
	next := st
	next.Dirs, next.SettingsCreated, next.SettingsInserted = ds.Dirs, ds.Created, ds.Inserted
	return o, next, nil
}

// syncDirFile sets repobento's directories in one agent's JSON settings file.
func syncDirFile(root, file string, keys dirKeys, ds dirState, dirs []string) (Outcome, dirState, error) {
	path := filepath.Join(root, filepath.FromSlash(file))
	old, exists, err := readFile(path)
	if err != nil {
		return Unchanged, ds, err
	}
	created := ds.Created && exists
	ed, err := editDirList(old, exists, keys, ds.Dirs, dirs, ds.Inserted, created)
	if err != nil {
		return Unchanged, ds, fmt.Errorf("%s: %w; fix or delete it, then run sync again", file, err)
	}
	o, err := writeIfChanged(path, old, ed.doc, exists, ed.keep)
	if err != nil {
		return Unchanged, ds, err
	}
	return o, dirState{Dirs: dirs, Created: ed.keep && (created || !exists), Inserted: ed.inserted}, nil
}

// syncCodex sets repobento's block in .codex/config.toml.
func syncCodex(root string, st state, dirs []string) (Outcome, state, error) {
	path := filepath.Join(root, filepath.FromSlash(CodexConfigFile))
	old, exists, err := readFile(path)
	if err != nil {
		return Unchanged, st, err
	}
	created := st.CodexCreated && exists
	doc, keep, err := editCodexConfig(old, exists, created, dirs)
	if err != nil {
		return Unchanged, st, fmt.Errorf("%s: %w", CodexConfigFile, err)
	}
	o, err := writeIfChanged(path, old, doc, exists, keep)
	if err != nil {
		return Unchanged, st, err
	}
	next := st
	next.CodexCreated = keep && (created || !exists)
	return o, next, nil
}

// writeOwned writes a file that repobento generates whole.
func writeOwned(path, body string) (Outcome, error) {
	old, exists, err := readFile(path)
	if err != nil {
		return Unchanged, err
	}
	return writeIfChanged(path, old, ownedHeader+body, exists, true)
}

func removeOwned(root, file string) (Outcome, error) {
	path := filepath.Join(root, filepath.FromSlash(file))
	old, exists, err := readFile(path)
	if err != nil {
		return Unchanged, err
	}
	return writeIfChanged(path, old, "", exists, false)
}

const ownedHeader = "<!-- Written by repobento (`rbo sync`); not committed, do not edit. -->\n"

func syncCodeWorkspace(root, file string, st state, folders []Folder) (Outcome, state, error) {
	path := filepath.Join(root, file)
	old, exists, err := readFile(path)
	if err != nil {
		return Unchanged, st, err
	}
	doc, err := editCodeWorkspace(old, exists, folders)
	if err != nil {
		return Unchanged, st, fmt.Errorf("%s: %w; fix or delete it, then run sync again", file, err)
	}
	o, err := writeIfChanged(path, old, doc, exists, true)
	if err != nil {
		return Unchanged, st, err
	}
	next := st
	next.CodeWorkspace = file
	next.CodeWorkspaceCreated = !exists || (st.CodeWorkspace == file && st.CodeWorkspaceCreated)
	next.CodeWorkspaceSum = checksum(doc)
	return o, next, nil
}

// cleanCodeWorkspace deletes the file repobento created if nobody edited it
// since; otherwise it empties "folders" and leaves the rest.
func cleanCodeWorkspace(root string, st state) (Outcome, error) {
	path := filepath.Join(root, st.CodeWorkspace)
	old, exists, err := readFile(path)
	if err != nil || !exists {
		return Unchanged, err
	}
	if st.CodeWorkspaceCreated && checksum(old) == st.CodeWorkspaceSum {
		return writeIfChanged(path, old, "", true, false)
	}
	doc, err := editCodeWorkspace(old, true, nil)
	if err != nil {
		return Unchanged, fmt.Errorf("%s: %w", st.CodeWorkspace, err)
	}
	return writeIfChanged(path, old, doc, true, true)
}

// writeIfChanged writes doc (keep) or deletes the file (!keep), reporting
// what happened. Unchanged content is never rewritten.
func writeIfChanged(path, old, doc string, exists, keep bool) (Outcome, error) {
	if !keep {
		if !exists {
			return Unchanged, nil
		}
		if err := os.Remove(path); err != nil {
			return Unchanged, fmt.Errorf("delete %s: %w", path, err)
		}
		return Deleted, nil
	}
	if exists && doc == old {
		return Unchanged, nil
	}
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real // write through symlinks instead of replacing them
	}
	if err := fsutil.WriteAtomic(path, []byte(doc), fileMode(path)); err != nil {
		return Unchanged, err
	}
	if exists {
		return Updated, nil
	}
	return Created, nil
}

// readFile reads path (through symlinks); a missing file is not an error.
func readFile(path string) (string, bool, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("read %s: %w", path, err)
	}
	return string(data), true, nil
}

func fileMode(path string) os.FileMode {
	if info, err := os.Stat(path); err == nil {
		return info.Mode().Perm()
	}
	return 0o644
}

func checksum(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func loadState(root string) (state, error) {
	path := filepath.Join(root, filepath.FromSlash(StateFile))
	data, exists, err := readFile(path)
	if err != nil || !exists {
		return state{}, err
	}
	var st state
	if err := json.Unmarshal([]byte(data), &st); err != nil {
		return state{}, fmt.Errorf("%s: %w; delete it and run sync again", StateFile, err)
	}
	return st, nil
}

func saveState(root string, st state) error {
	path := filepath.Join(root, filepath.FromSlash(StateFile))
	old, exists, err := readFile(path)
	if err != nil {
		return err
	}
	if st.CodeWorkspace == "" && len(st.Dirs) == 0 && !st.SettingsCreated && st.SettingsInserted == "" &&
		st.Gemini.empty() && !st.CodexCreated {
		_, err := writeIfChanged(path, old, "", exists, false)
		return err
	}
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return fmt.Errorf("encode %s: %w", StateFile, err)
	}
	_, err = writeIfChanged(path, old, string(data)+"\n", exists, true)
	return err
}
