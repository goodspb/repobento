package pathutil

import (
	"path/filepath"
	"testing"
)

func TestExpand(t *testing.T) {
	home := filepath.FromSlash("/home/u")
	cases := map[string]string{
		"~":           home,
		"~/code":      filepath.Join(home, "code"),
		"~/code/../x": filepath.Join(home, "x"),
		"/abs/path/":  filepath.FromSlash("/abs/path"),
	}
	for in, want := range cases {
		got, err := Expand(in, home)
		if err != nil {
			t.Fatalf("Expand(%q): %v", in, err)
		}
		if got != want {
			t.Errorf("Expand(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestContract(t *testing.T) {
	home := "/home/u"
	cases := map[string]string{
		"/home/u":        "~",
		"/home/u/code/x": "~/code/x",
		"/home/user2/x":  "/home/user2/x",
		"/other":         "/other",
	}
	for in, want := range cases {
		if got := Contract(in, home); got != want {
			t.Errorf("Contract(%q) = %q, want %q", in, got, want)
		}
	}
	if got := Contract("/x", ""); got != "/x" {
		t.Errorf("Contract with empty home = %q", got)
	}
}

func TestIsWithin(t *testing.T) {
	if !IsWithin("/a/b", "/a") || !IsWithin("/a", "/a") {
		t.Error("expected within")
	}
	if IsWithin("/ab", "/a") {
		t.Error("/ab must not be within /a")
	}
}
