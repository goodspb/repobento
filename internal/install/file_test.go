package install

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/goodspb/repobento/internal/testutil"
)

func read(t *testing.T, p string) string {
	t.Helper()
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// TestInstallIdempotentAndUninstallRestores checks the core guarantees:
// installing twice equals installing once, and uninstall restores the
// original bytes and permissions.
func TestInstallIdempotentAndUninstallRestores(t *testing.T) {
	for name, orig := range map[string]string{
		"with newline": "# My rules\n\n- be terse\n",
		"no newline":   "@RTK.md",
		"empty":        "",
	} {
		t.Run(name, func(t *testing.T) {
			path := testutil.WriteFile(t, t.TempDir(), "CLAUDE.md", orig)
			os.Chmod(path, 0o600)

			if o, err := InstallFile(path, body); err != nil || o != Updated {
				t.Fatalf("first install: %v %v", o, err)
			}
			first := read(t, path)
			if read(t, path+".bak") != orig {
				t.Error("backup does not hold the original")
			}
			if o, err := InstallFile(path, body); err != nil || o != Unchanged {
				t.Fatalf("second install: %v %v", o, err)
			}
			if read(t, path) != first {
				t.Error("second install changed the file")
			}

			o, err := UninstallFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if orig == "" {
				if o != Deleted || exists(path) {
					t.Errorf("empty original: outcome %v, exists %v", o, exists(path))
				}
				return
			}
			if o != Removed || read(t, path) != orig {
				t.Errorf("uninstall: %v, content %q", o, read(t, path))
			}
			if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
				t.Errorf("permissions changed to %v", info.Mode().Perm())
			}
		})
	}
}

func TestInstallCreatesAndUninstallDeletes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "new", "AGENTS.md")
	if o, err := InstallFile(path, body); err != nil || o != Created {
		t.Fatalf("create: %v %v", o, err)
	}
	if exists(path + ".bak") {
		t.Error("no backup expected for a new file")
	}
	if o, err := UninstallFile(path); err != nil || o != Deleted || exists(path) || exists(path+".bak") {
		t.Errorf("uninstall: %v %v (file or backup left behind)", o, err)
	}
	if o, err := UninstallFile(path); err != nil || o != Absent {
		t.Errorf("uninstall missing file: %v %v", o, err)
	}
}

func TestInstallUpdatesBody(t *testing.T) {
	path := filepath.Join(t.TempDir(), "f.md")
	InstallFile(path, "v1")
	if o, err := InstallFile(path, "v2"); err != nil || o != Updated {
		t.Fatalf("%v %v", o, err)
	}
	if got, _ := BlockBody(read(t, path)); got != "v2" {
		t.Errorf("body = %q", got)
	}
}

func TestInstallFollowsSymlink(t *testing.T) {
	dir := t.TempDir()
	realFile := testutil.WriteFile(t, dir, "dotfiles/CLAUDE.md", "mine\n")
	link := filepath.Join(dir, "CLAUDE.md")
	if err := os.Symlink(realFile, link); err != nil {
		t.Skip(err)
	}
	if _, err := InstallFile(link, body); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Lstat(link); fi.Mode()&os.ModeSymlink == 0 {
		t.Error("symlink was replaced by a regular file")
	}
	if got, _ := BlockBody(read(t, realFile)); got != body {
		t.Errorf("real file not updated: %q", read(t, realFile))
	}
	if _, err := UninstallFile(link); err != nil || read(t, realFile) != "mine\n" {
		t.Errorf("uninstall via link: %v %q", err, read(t, realFile))
	}
}

func TestMalformedFileIsLeftAlone(t *testing.T) {
	bad := BeginMarker + "\nhalf a block\n"
	path := testutil.WriteFile(t, t.TempDir(), "f.md", bad)
	if _, err := InstallFile(path, body); err == nil {
		t.Error("install: expected error")
	}
	if _, err := UninstallFile(path); err == nil {
		t.Error("uninstall: expected error")
	}
	if read(t, path) != bad || exists(path+".bak") {
		t.Error("malformed file was modified")
	}
}

func TestUninstallWithoutBlock(t *testing.T) {
	path := testutil.WriteFile(t, t.TempDir(), "f.md", "mine\n")
	if o, err := UninstallFile(path); err != nil || o != Absent || exists(path+".bak") {
		t.Errorf("%v %v", o, err)
	}
}

func TestReadErrors(t *testing.T) {
	dir := t.TempDir() // a directory where a file is expected
	if _, err := InstallFile(dir, body); err == nil {
		t.Error("install into directory: expected error")
	}
	if _, err := UninstallFile(dir); err == nil {
		t.Error("uninstall directory: expected error")
	}
}

func TestHasInlineBlock(t *testing.T) {
	dir := t.TempDir()
	inline := filepath.Join(dir, "a.md")
	InstallFile(inline, InlineTag+"\n## Local projects")
	ref := filepath.Join(dir, "b.md")
	InstallFile(ref, body)
	if !HasInlineBlock(inline) || HasInlineBlock(ref) || HasInlineBlock(filepath.Join(dir, "none")) {
		t.Error("HasInlineBlock misreported")
	}
}
