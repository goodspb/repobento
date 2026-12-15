// Package workspace groups projects from different directories into one
// shareable workspace. The shared manifest names projects by git remote;
// Sync resolves them against the local index and writes machine-local
// files (CLAUDE.local.md, Claude Code settings, a VS Code workspace).
package workspace

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/goodspb/repobento/internal/fsutil"
)

const (
	// FileName is the shared manifest, committed with the workspace.
	FileName = "repobento.toml"
	// LocalFileName holds this machine's path overrides; never committed.
	LocalFileName = "repobento.local.toml"
	// WorktreesDir holds the task folders made by `rbo worktree add`. It is
	// hidden, so `rbo scan` never indexes the worktrees inside it.
	WorktreesDir = ".worktrees"
)

var validName = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)

// Entry is one project in the manifest.
type Entry struct {
	Name        string `toml:"name"`
	Remote      string `toml:"remote,omitempty"`
	Description string `toml:"description,omitempty"`
}

// Manifest is repobento.toml.
type Manifest struct {
	Name     string   `toml:"name,omitempty"`
	Projects []Entry  `toml:"project"`
	Unknown  []string `toml:"-"` // keys present in the file but not understood
}

// Local is repobento.local.toml.
type Local struct {
	Paths map[string]string `toml:"paths"`
}

// Load reads and validates a manifest.
func Load(path string) (Manifest, error) {
	var m Manifest
	md, err := toml.DecodeFile(path, &m)
	if err != nil {
		return Manifest{}, fmt.Errorf("read %s: %w", path, err)
	}
	for _, k := range md.Undecoded() {
		m.Unknown = append(m.Unknown, k.String())
	}
	if err := m.Validate(); err != nil {
		return Manifest{}, fmt.Errorf("%s: %w", path, err)
	}
	return m, nil
}

// Validate checks names and remotes.
func (m Manifest) Validate() error {
	if m.Name != "" && !validName.MatchString(m.Name) {
		return fmt.Errorf("workspace name %q: use lower-case letters, digits, '.', '_' or '-'", m.Name)
	}
	seen := make(map[string]bool, len(m.Projects))
	for i, e := range m.Projects {
		if !validName.MatchString(e.Name) {
			return fmt.Errorf("project %d: name %q: use lower-case letters, digits, '.', '_' or '-'", i+1, e.Name)
		}
		if seen[e.Name] {
			return fmt.Errorf("project %q is listed twice", e.Name)
		}
		seen[e.Name] = true
		if e.Remote != "" && Normalize(e.Remote) == "" {
			return fmt.Errorf("project %q: remote %q is a local path, not a shareable git URL", e.Name, e.Remote)
		}
	}
	return nil
}

// ValidName reports whether s can name a workspace, project or task.
func ValidName(s string) bool { return validName.MatchString(s) }

// Find returns the index of the entry called name, or -1.
func (m Manifest) Find(name string) int {
	for i, e := range m.Projects {
		if e.Name == name {
			return i
		}
	}
	return -1
}

// WorkspaceName is the manifest name, or one derived from the directory.
func (m Manifest) WorkspaceName(dir string) string {
	if m.Name != "" {
		return m.Name
	}
	return Slug(filepath.Base(dir))
}

const manifestHeader = `# repobento workspace: the projects in this workspace, matched by git remote.
# Commit this file. After cloning the workspace or editing this file, run
# ` + "`rbo sync`" + ` to point it at your local checkouts.

`

// Encode renders the manifest with an explanatory header.
func Encode(m Manifest) ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteString(manifestHeader)
	if err := toml.NewEncoder(&buf).Encode(m); err != nil {
		return nil, fmt.Errorf("encode workspace manifest: %w", err)
	}
	return buf.Bytes(), nil
}

// Save validates and writes the manifest.
func Save(path string, m Manifest) error {
	if err := m.Validate(); err != nil {
		return err
	}
	data, err := Encode(m)
	if err != nil {
		return err
	}
	return fsutil.WriteAtomic(path, data, 0o644)
}

// LoadLocal reads the local overrides; a missing file means none.
func LoadLocal(path string) (Local, error) {
	var l Local
	if _, err := toml.DecodeFile(path, &l); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return Local{}, nil
		}
		return Local{}, fmt.Errorf("read %s: %w", path, err)
	}
	return l, nil
}

// Slug turns a project or directory name into a valid entry name.
func Slug(s string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(s) {
		ok := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '.' || r == '_' || r == '-'
		if !ok {
			if !dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			dash = true
			continue
		}
		b.WriteRune(r)
		dash = false
	}
	out := strings.TrimLeft(strings.TrimRight(b.String(), "-"), "._-")
	if out == "" {
		return "project"
	}
	return out
}

// Exists reports whether dir holds a manifest.
func Exists(dir string) bool {
	info, err := os.Stat(filepath.Join(dir, FileName))
	return err == nil && info.Mode().IsRegular()
}

// FindRoot walks up from start to the directory holding a manifest.
func FindRoot(start string) (string, error) {
	dir := filepath.Clean(start)
	for {
		if Exists(dir) {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("no %s in %s or any parent; run `rbo init` first", FileName, start)
		}
		dir = parent
	}
}
