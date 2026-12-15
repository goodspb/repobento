package install

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/goodspb/repobento/internal/fsutil"
)

// InlineTag marks a block that holds the full project list, so scans know
// to refresh it.
const InlineTag = "<!-- repobento:inline -->"

// Outcome describes what a file operation did.
type Outcome int

const (
	Unchanged Outcome = iota // file already in the desired state
	Created                  // new file written
	Updated                  // existing file changed (backup made)
	Removed                  // block removed (backup made)
	Deleted                  // block removed and the now-empty file deleted (no backup)
	Absent                   // nothing to remove
)

// InstallFile writes body into the repobento block of path, creating the file
// if needed. Symlinks are followed so dotfile-managed files stay links.
func InstallFile(path, body string) (Outcome, error) {
	real, old, exists, err := readTarget(path)
	if err != nil {
		return Unchanged, err
	}
	doc, err := Upsert(old, body)
	if err != nil {
		return Unchanged, fmt.Errorf("%s: %w", path, err)
	}
	if exists && doc == old {
		return Unchanged, nil
	}
	if err := writeWithBackup(real, doc, exists); err != nil {
		return Unchanged, err
	}
	if exists {
		return Updated, nil
	}
	return Created, nil
}

// UninstallFile removes the repobento block from path. A file left empty is
// deleted, since install created it.
func UninstallFile(path string) (Outcome, error) {
	real, old, exists, err := readTarget(path)
	if err != nil || !exists {
		return Absent, err
	}
	doc, found, err := Remove(old)
	if err != nil {
		return Absent, fmt.Errorf("%s: %w", path, err)
	}
	if !found {
		return Absent, nil
	}
	if doc == "" {
		// The file held only our block, so there is nothing worth backing up.
		if err := os.Remove(real); err != nil {
			return Absent, fmt.Errorf("delete empty %s: %w", path, err)
		}
		return Deleted, nil
	}
	if _, err := fsutil.Backup(real); err != nil {
		return Absent, err
	}
	if err := fsutil.WriteAtomic(real, []byte(doc), fileMode(real)); err != nil {
		return Absent, err
	}
	return Removed, nil
}

// HasInlineBlock reports whether path holds an inline repobento block.
func HasInlineBlock(path string) bool {
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	body, ok := BlockBody(string(data))
	return ok && strings.HasPrefix(body, InlineTag)
}

// readTarget resolves symlinks and reads the file; a missing file is not an error.
func readTarget(path string) (real, content string, exists bool, err error) {
	real = path
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		real = resolved
	}
	data, err := os.ReadFile(real)
	if errors.Is(err, fs.ErrNotExist) {
		return real, "", false, nil
	}
	if err != nil {
		return "", "", false, fmt.Errorf("read %s: %w", path, err)
	}
	return real, string(data), true, nil
}

func writeWithBackup(path, doc string, exists bool) error {
	if exists {
		if _, err := fsutil.Backup(path); err != nil {
			return err
		}
	}
	return fsutil.WriteAtomic(path, []byte(doc), fileMode(path))
}

func fileMode(path string) os.FileMode {
	if info, err := os.Stat(path); err == nil {
		return info.Mode().Perm()
	}
	return 0o644
}
