package worktree

import (
	"fmt"
	"strings"
)

// MergeState says whether a worktree's branch has been merged.
type MergeState int

const (
	// MergeUnknown: git could not tell, e.g. the worktree is detached, the
	// branch has no reflog or no target branch exists.
	MergeUnknown MergeState = iota
	// NotMerged: the branch has commits that the target does not.
	NotMerged
	// Merged: the branch got commits after it was created, and the target
	// holds all of them.
	Merged
	// NoCommits: the branch still points where it was created, so there is
	// nothing to merge yet; a fresh task is never taken for a merged one.
	NoCommits
)

func (s MergeState) String() string {
	switch s {
	case NotMerged:
		return "no"
	case Merged:
		return "yes"
	case NoCommits:
		return "no commits"
	default:
		return "?"
	}
}

// Merge is the merge state of one worktree's branch.
type Merge struct {
	State MergeState
	Into  string // the target the branch was compared with, e.g. origin/main
	Note  string // why the state is unknown
}

// defaultTargets are the branch names tried when no target is given, after
// the one origin/HEAD points at.
var defaultTargets = []string{"main", "master"}

// MergeStatus reports whether the branch of c is merged into into, or, when
// into is empty, into the repository's default branch: the local branch or
// origin's remote-tracking branch that origin/HEAD names, or else main or
// master. Squash and rebase merges rewrite the commits, so they show as not
// merged. Nothing is fetched: remote-tracking branches are as fresh as the
// last fetch.
func MergeStatus(c Checkout, into string) Merge {
	switch {
	case c.Err != nil:
		return Merge{Note: "cannot inspect"}
	case c.Detached:
		return Merge{Note: "detached"}
	}
	branch := "refs/heads/" + c.Branch
	tip, err := git(c.Path, "rev-parse", "--verify", "--quiet", branch)
	if err != nil {
		return Merge{Note: "branch not found"}
	}
	created, err := creationPoint(c.Path, branch)
	if err != nil {
		return Merge{Note: "no reflog for " + c.Branch}
	}
	targets, err := mergeTargets(c.Path, branch, into)
	if err != nil {
		return Merge{Note: err.Error()}
	}
	if tip == created {
		return Merge{State: NoCommits, Into: short(targets[0])}
	}
	for _, t := range targets {
		n, err := git(c.Path, "rev-list", "--count", t+".."+tip)
		if err == nil && n == "0" {
			return Merge{State: Merged, Into: short(t)}
		}
	}
	return Merge{State: NotMerged, Into: short(targets[0])}
}

// creationPoint is the commit the oldest entry of branch's reflog records,
// which for a task branch is where it was created.
func creationPoint(dir, branch string) (string, error) {
	out, err := git(dir, "log", "--walk-reflogs", "--format=%H", branch, "--")
	if err != nil {
		return "", err
	}
	lines := strings.Fields(out)
	if len(lines) == 0 {
		return "", fmt.Errorf("empty reflog")
	}
	return lines[len(lines)-1], nil
}

// mergeTargets lists the existing refs to compare branch with, most
// relevant first. It never returns branch itself.
func mergeTargets(dir, branch, into string) ([]string, error) {
	if into != "" {
		if _, err := git(dir, "rev-parse", "--verify", "--quiet", into+"^{commit}"); err != nil {
			return nil, fmt.Errorf("no %s", into)
		}
		return []string{into}, nil
	}
	names := defaultTargets
	if head, err := git(dir, "symbolic-ref", "--quiet", "refs/remotes/origin/HEAD"); err == nil {
		names = append([]string{strings.TrimPrefix(head, "refs/remotes/origin/")}, names...)
	}
	var out []string
	seen := map[string]bool{branch: true}
	for _, n := range names {
		for _, ref := range []string{"refs/heads/" + n, "refs/remotes/origin/" + n} {
			if seen[ref] {
				continue
			}
			seen[ref] = true
			if _, err := git(dir, "rev-parse", "--verify", "--quiet", ref); err == nil {
				out = append(out, ref)
			}
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no main or master branch; pass --into")
	}
	return out, nil
}

// short drops the refs/heads/ or refs/remotes/ prefix for display.
func short(ref string) string {
	for _, p := range []string{"refs/heads/", "refs/remotes/"} {
		if s, ok := strings.CutPrefix(ref, p); ok {
			return s
		}
	}
	return ref
}
