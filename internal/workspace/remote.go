package workspace

import (
	"net/url"
	"regexp"
	"strings"
)

// scpLike matches "user@host:path" and "host:path" remotes.
var scpLike = regexp.MustCompile(`^(?:[^@/\s]+@)?([^:/\s]+):(.*)$`)

// Normalize turns a git remote into the "host/path" form used to match
// projects across machines: lower case, without scheme, user, port or a
// trailing ".git". It returns "" for remotes that are local paths, since
// those cannot identify a project on another machine.
func Normalize(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" || strings.HasPrefix(s, "/") || strings.HasPrefix(s, ".") || strings.HasPrefix(s, "~") {
		return ""
	}
	var host, path string
	switch {
	case strings.Contains(s, "://"):
		u, err := url.Parse(s)
		if err != nil || u.Scheme == "file" {
			return ""
		}
		host, path = u.Hostname(), u.Path
	case scpLike.MatchString(s):
		m := scpLike.FindStringSubmatch(s)
		host, path = m[1], m[2]
		if len(host) == 1 { // a Windows drive letter such as C:\repos
			return ""
		}
	default:
		host, path, _ = strings.Cut(s, "/")
	}
	path = strings.Trim(path, "/")
	path = strings.Trim(strings.TrimSuffix(path, ".git"), "/")
	if host == "" || path == "" {
		return ""
	}
	return strings.ToLower(host + "/" + path)
}

// CloneURL suggests an https URL for cloning a normalized remote.
func CloneURL(normalized string) string {
	if normalized == "" {
		return ""
	}
	return "https://" + normalized + ".git"
}
