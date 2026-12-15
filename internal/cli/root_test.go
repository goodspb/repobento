package cli

import "testing"

func TestVersion(t *testing.T) {
	out, _, err := run(t, "version")
	if err != nil || out != "rbo 1.2.3\n" {
		t.Errorf("version: %q %v", out, err)
	}
}

func TestCommandLayout(t *testing.T) {
	want := []string{"add", "clean", "init", "install", "list", "refresh", "remove",
		"scan", "setup", "show", "status", "sync", "uninstall", "version"}
	have := map[string]bool{}
	for _, c := range NewRootCmd("test").Commands() {
		have[c.Name()] = true
	}
	for _, name := range want {
		if !have[name] {
			t.Errorf("missing top-level command %q", name)
		}
	}
	if have["workspace"] {
		t.Error("workspace commands should be top-level, not grouped")
	}
}
