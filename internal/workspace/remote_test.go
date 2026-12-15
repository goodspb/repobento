package workspace

import "testing"

func TestNormalize(t *testing.T) {
	tests := []struct {
		name, in, want string
	}{
		{"scp style", "git@github.com:Acme/Vocab-API.git", "github.com/acme/vocab-api"},
		{"https", "https://github.com/acme/vocab-api", "github.com/acme/vocab-api"},
		{"https with .git and slash", "https://github.com/acme/vocab-api.git/", "github.com/acme/vocab-api"},
		{"ssh with port", "ssh://git@github.com:22/acme/vocab-api.git", "github.com/acme/vocab-api"},
		{"credentials", "https://user:token@gitlab.example.com/team/sub/repo.git", "gitlab.example.com/team/sub/repo"},
		{"git protocol", "git://example.org/x/y", "example.org/x/y"},
		{"canonical stays", "github.com/acme/vocab-api", "github.com/acme/vocab-api"},
		{"canonical with .git", "GitHub.com/Acme/Repo.git", "github.com/acme/repo"},
		{"surrounding space", "  git@github.com:a/b.git \n", "github.com/a/b"},
		{"empty", "", ""},
		{"absolute path", "/srv/git/x.git", ""},
		{"relative path", "../x.git", ""},
		{"home path", "~/repos/x", ""},
		{"file url", "file:///srv/git/x.git", ""},
		{"windows drive", `C:\repos\x`, ""},
		{"host only", "https://github.com/", ""},
		{"no path", "github.com", ""},
		{"scp without path", "git@github.com:", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Normalize(tt.in); got != tt.want {
				t.Errorf("Normalize(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestCloneURL(t *testing.T) {
	if got := CloneURL("github.com/acme/api"); got != "https://github.com/acme/api.git" {
		t.Errorf("CloneURL = %q", got)
	}
	if got := CloneURL(""); got != "" {
		t.Errorf("CloneURL(empty) = %q", got)
	}
}
