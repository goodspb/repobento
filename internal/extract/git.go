package extract

import (
	"bufio"
	"bytes"
	"compress/zlib"
	"context"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const gitCmdTimeout = 5 * time.Second

var reObjectID = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`)

// GitInfo is what repobento reads from a repository's metadata.
type GitInfo struct {
	Remote     string
	LastCommit time.Time // zero if unknown
}

// ReadGit reads origin URL and HEAD commit time directly from the .git
// directory. If the HEAD commit lives in a packfile, it falls back to the
// git binary when available. Missing data yields zero values.
func ReadGit(repo string) GitInfo {
	gitDir, ok := resolveGitDir(repo)
	if !ok {
		return GitInfo{}
	}
	common := commonDir(gitDir)
	info := GitInfo{Remote: sanitizeRemote(originURL(common))}

	id := headCommit(gitDir, common)
	if id == "" {
		return info // unborn branch or unreadable HEAD
	}
	if t, ok := looseCommitTime(common, id); ok {
		info.LastCommit = t
	} else {
		info.LastCommit = gitLogTime(repo)
	}
	return info
}

// resolveGitDir handles both ".git" directories and "gitdir:" files
// (worktrees, submodules).
func resolveGitDir(repo string) (string, bool) {
	p := filepath.Join(repo, ".git")
	fi, err := os.Stat(p)
	if err != nil {
		return "", false
	}
	if fi.IsDir() {
		return p, true
	}
	data, ok := readSmallFile(p)
	if !ok {
		return "", false
	}
	target, found := strings.CutPrefix(strings.TrimSpace(data), "gitdir:")
	if !found {
		return "", false
	}
	target = strings.TrimSpace(target)
	if !filepath.IsAbs(target) {
		target = filepath.Join(repo, target)
	}
	return filepath.Clean(target), true
}

func commonDir(gitDir string) string {
	data, ok := readSmallFile(filepath.Join(gitDir, "commondir"))
	if !ok {
		return gitDir
	}
	c := strings.TrimSpace(data)
	if !filepath.IsAbs(c) {
		c = filepath.Join(gitDir, c)
	}
	return filepath.Clean(c)
}

// originURL parses [remote "origin"] url from the git config.
func originURL(common string) string {
	data, ok := readSmallFile(filepath.Join(common, "config"))
	if !ok {
		return ""
	}
	inOrigin := false
	for _, line := range strings.Split(data, "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "[") {
			inOrigin = strings.ReplaceAll(t, " ", "") == `[remote"origin"]`
			continue
		}
		if !inOrigin {
			continue
		}
		key, val, found := strings.Cut(t, "=")
		if found && strings.EqualFold(strings.TrimSpace(key), "url") {
			return strings.Trim(strings.TrimSpace(val), `"`)
		}
	}
	return ""
}

// sanitizeRemote drops credentials embedded in remote URLs.
func sanitizeRemote(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" || u.User == nil {
		return raw
	}
	_, hasPassword := u.User.Password()
	switch {
	case u.Scheme == "http" || u.Scheme == "https":
		u.User = nil // a bare username here is usually a token
	case hasPassword:
		u.User = url.User(u.User.Username())
	}
	return u.String()
}

// headCommit resolves HEAD to an object id.
func headCommit(gitDir, common string) string {
	data, ok := readSmallFile(filepath.Join(gitDir, "HEAD"))
	if !ok {
		return ""
	}
	head := strings.TrimSpace(data)
	ref, isRef := strings.CutPrefix(head, "ref:")
	if !isRef {
		return validID(head)
	}
	ref = strings.TrimSpace(ref)
	if strings.Contains(ref, "..") {
		return ""
	}
	for _, dir := range []string{gitDir, common} {
		if data, ok := readSmallFile(filepath.Join(dir, filepath.FromSlash(ref))); ok {
			return validID(strings.TrimSpace(data))
		}
	}
	return packedRef(common, ref)
}

func packedRef(common, ref string) string {
	data, ok := readSmallFile(filepath.Join(common, "packed-refs"))
	if !ok {
		return ""
	}
	for _, line := range strings.Split(data, "\n") {
		id, name, found := strings.Cut(strings.TrimSpace(line), " ")
		if found && name == ref {
			return validID(id)
		}
	}
	return ""
}

func validID(s string) string {
	if reObjectID.MatchString(s) {
		return s
	}
	return ""
}

// looseCommitTime reads the committer timestamp of a loose commit object.
func looseCommitTime(common, id string) (time.Time, bool) {
	f, err := os.Open(filepath.Join(common, "objects", id[:2], id[2:]))
	if err != nil {
		return time.Time{}, false
	}
	defer f.Close()
	zr, err := zlib.NewReader(f)
	if err != nil {
		return time.Time{}, false
	}
	defer zr.Close()
	data, err := io.ReadAll(io.LimitReader(zr, maxReadBytes))
	if err != nil && len(data) == 0 {
		return time.Time{}, false
	}
	header, body, found := bytes.Cut(data, []byte{0})
	if !found || !bytes.HasPrefix(header, []byte("commit ")) {
		return time.Time{}, false
	}
	return parseCommitter(body)
}

// parseCommitter extracts the time from "committer Name <mail> 1700000000 +0800".
func parseCommitter(body []byte) (time.Time, bool) {
	sc := bufio.NewScanner(bytes.NewReader(body))
	for sc.Scan() {
		line := sc.Text()
		if line == "" {
			break // end of headers
		}
		rest, found := strings.CutPrefix(line, "committer ")
		if !found {
			continue
		}
		idx := strings.LastIndex(rest, ">")
		if idx < 0 {
			return time.Time{}, false
		}
		fields := strings.Fields(rest[idx+1:])
		if len(fields) != 2 {
			return time.Time{}, false
		}
		return parseGitTime(fields[0], fields[1])
	}
	return time.Time{}, false
}

func parseGitTime(ts, tz string) (time.Time, bool) {
	sec, err := strconv.ParseInt(ts, 10, 64)
	if err != nil || len(tz) != 5 || (tz[0] != '+' && tz[0] != '-') {
		return time.Time{}, false
	}
	hh, err1 := strconv.Atoi(tz[1:3])
	mm, err2 := strconv.Atoi(tz[3:5])
	if err1 != nil || err2 != nil {
		return time.Time{}, false
	}
	offset := hh*3600 + mm*60
	if tz[0] == '-' {
		offset = -offset
	}
	return time.Unix(sec, 0).In(time.FixedZone(tz, offset)), true
}

// gitLogTime asks the git binary for the HEAD commit time.
func gitLogTime(repo string) time.Time {
	bin, err := exec.LookPath("git")
	if err != nil {
		return time.Time{}
	}
	ctx, cancel := context.WithTimeout(context.Background(), gitCmdTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "-C", repo, "log", "-1", "--format=%cI")
	cmd.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.Output()
	if err != nil {
		return time.Time{}
	}
	t, err := time.Parse(time.RFC3339, strings.TrimSpace(string(out)))
	if err != nil {
		return time.Time{}
	}
	return t
}
