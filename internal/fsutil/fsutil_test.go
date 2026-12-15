package fsutil

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWriteAtomic(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sub", "f.txt")
	if err := WriteAtomic(path, []byte("one"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := WriteAtomic(path, []byte("two"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(path)
	info, _ := os.Stat(path)
	if string(got) != "two" || info.Mode().Perm() != 0o600 {
		t.Errorf("content %q perm %v", got, info.Mode().Perm())
	}
	if entries, _ := os.ReadDir(filepath.Dir(path)); len(entries) != 1 {
		t.Errorf("temp files left: %v", entries)
	}
}

func TestWriteAtomicError(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	os.WriteFile(file, nil, 0o644)
	if err := WriteAtomic(filepath.Join(file, "child"), []byte("x"), 0o644); err == nil {
		t.Error("expected error writing under a file")
	}
}

func TestBackup(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "c.toml")
	made, err := Backup(path)
	if err != nil || made {
		t.Fatalf("missing file: made=%v err=%v", made, err)
	}
	os.WriteFile(path, []byte("orig"), 0o640)
	made, err = Backup(path)
	if err != nil || !made {
		t.Fatalf("made=%v err=%v", made, err)
	}
	got, _ := os.ReadFile(path + ".bak")
	info, _ := os.Stat(path + ".bak")
	if string(got) != "orig" || info.Mode().Perm() != 0o640 {
		t.Errorf("backup %q perm %v", got, info.Mode().Perm())
	}
	if _, err := Backup(dir); err == nil {
		t.Error("expected error backing up a directory")
	}
}

func TestWriteAtomicReadOnlyDir(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores permissions")
	}
	dir := filepath.Join(t.TempDir(), "ro")
	os.Mkdir(dir, 0o555)
	t.Cleanup(func() { os.Chmod(dir, 0o755) })
	if err := WriteAtomic(filepath.Join(dir, "f"), []byte("x"), 0o644); err == nil {
		t.Error("expected error in read-only dir")
	}
	unreadable := filepath.Join(t.TempDir(), "secret")
	os.WriteFile(unreadable, []byte("x"), 0o000)
	if _, err := Backup(unreadable); err == nil {
		t.Error("expected error backing up unreadable file")
	}
}
