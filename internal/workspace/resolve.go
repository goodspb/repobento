package workspace

import (
	"fmt"
	"os"

	"github.com/goodspb/repobento/internal/pathutil"
	"github.com/goodspb/repobento/internal/project"
)

// Status says how a manifest entry was matched on this machine.
type Status string

const (
	StatusOK        Status = "ok"        // exactly one indexed project has the remote
	StatusLocal     Status = "local"     // path set in repobento.local.toml
	StatusByName    Status = "by-name"   // entry has no remote; matched by project name
	StatusMissing   Status = "missing"   // nothing on this machine
	StatusAmbiguous Status = "ambiguous" // several local checkouts share the remote
	StatusWorktree  Status = "worktree"  // a task worktree made by `rbo worktree add`
)

// Resolution is the outcome for one manifest entry.
type Resolution struct {
	Entry      Entry
	Status     Status
	Path       string          // absolute; empty unless the project was found
	Project    project.Project // index data; zero when the path is not indexed
	Candidates []string        // for StatusAmbiguous
	Note       string          // extra detail for the user
}

// Found reports whether the entry resolved to a directory.
func (r Resolution) Found() bool { return r.Path != "" }

// Summary is the entry's description, falling back to the indexed summary.
func (r Resolution) Summary() string {
	if r.Entry.Description != "" {
		return r.Entry.Description
	}
	return r.Project.Summary
}

// Resolve matches every manifest entry against the local index. Local
// overrides win, then the normalized remote, then (for entries without a
// remote) the project name.
func Resolve(m Manifest, local Local, projects []project.Project, home string) []Resolution {
	byRemote := make(map[string][]project.Project)
	for _, p := range projects {
		if key := Normalize(p.Remote); key != "" {
			byRemote[key] = append(byRemote[key], p)
		}
	}
	out := make([]Resolution, 0, len(m.Projects))
	for _, e := range m.Projects {
		out = append(out, resolveEntry(e, local, projects, byRemote, home))
	}
	return out
}

func resolveEntry(e Entry, local Local, projects []project.Project, byRemote map[string][]project.Project, home string) Resolution {
	r := Resolution{Entry: e}
	if p, ok := local.Paths[e.Name]; ok {
		return resolveLocal(r, p, projects, home)
	}
	if e.Remote == "" {
		return resolveByName(r, projects)
	}
	matches := byRemote[Normalize(e.Remote)]
	switch len(matches) {
	case 1:
		r.Status, r.Path, r.Project = StatusOK, matches[0].Path, matches[0]
	case 0:
		r.Status = StatusMissing
		for _, p := range projects {
			if p.Name == e.Name {
				r.Note = fmt.Sprintf("%s has the same name but a different remote (%s)", p.Path, p.Remote)
				break
			}
		}
	default:
		r.Status = StatusAmbiguous
		for _, p := range matches {
			r.Candidates = append(r.Candidates, p.Path)
		}
		r.Note = fmt.Sprintf("several checkouts; choose one under [paths] in %s", LocalFileName)
	}
	return r
}

func resolveLocal(r Resolution, path string, projects []project.Project, home string) Resolution {
	abs, err := pathutil.Expand(path, home)
	if err != nil {
		r.Status, r.Note = StatusMissing, fmt.Sprintf("%s: %v", LocalFileName, err)
		return r
	}
	if info, err := os.Stat(abs); err != nil || !info.IsDir() {
		r.Status, r.Note = StatusMissing, fmt.Sprintf("%s points at %s, which is not a directory", LocalFileName, abs)
		return r
	}
	r.Status, r.Path = StatusLocal, abs
	for _, p := range projects {
		if p.Path == abs {
			r.Project = p
			break
		}
	}
	return r
}

func resolveByName(r Resolution, projects []project.Project) Resolution {
	var matches []project.Project
	for _, p := range projects {
		if p.Name == r.Entry.Name {
			matches = append(matches, p)
		}
	}
	switch len(matches) {
	case 1:
		r.Status, r.Path, r.Project = StatusByName, matches[0].Path, matches[0]
	case 0:
		r.Status, r.Note = StatusMissing, "no remote in the manifest and no indexed project with this name"
	default:
		r.Status = StatusAmbiguous
		for _, p := range matches {
			r.Candidates = append(r.Candidates, p.Path)
		}
		r.Note = fmt.Sprintf("several projects share this name; choose one under [paths] in %s", LocalFileName)
	}
	return r
}
