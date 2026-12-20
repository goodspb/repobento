package worktree

import (
	"fmt"
	"strings"
)

// PruneResult is what Prune did, or would do, with one task.
type PruneResult struct {
	Task      string
	Removed   bool     // removed, or with dryRun removable
	Reasons   []string // why the task was kept
	Checkouts []Checkout
}

// Prune removes every task whose worktrees are all on branches merged into
// into (see MergeStatus) and that Remove would take without force. Other
// tasks are kept, each with its reasons. Branches are always kept. With
// dryRun nothing is removed.
func Prune(root, into string, dryRun bool) ([]PruneResult, error) {
	tasks, err := List(root)
	if err != nil {
		return nil, err
	}
	var out []PruneResult
	for _, t := range tasks {
		r := PruneResult{Task: t.Name, Checkouts: t.Checkouts}
		r.Reasons = pruneBlockers(t, into)
		if len(r.Reasons) == 0 && !dryRun {
			if _, err := Remove(root, t.Name, false); err != nil {
				return out, fmt.Errorf("%s: %w", t.Name, err)
			}
		}
		r.Removed = len(r.Reasons) == 0
		out = append(out, r)
	}
	return out, nil
}

// pruneBlockers lists why task t is not removed by Prune.
func pruneBlockers(t Task, into string) []string {
	if len(t.Checkouts) == 0 {
		return []string{"no worktrees"}
	}
	var out []string
	for _, c := range t.Checkouts {
		switch m := MergeStatus(c, into); m.State {
		case Merged:
		case NotMerged:
			out = append(out, fmt.Sprintf("%s: %s not merged into %s", c.Name, c.Branch, m.Into))
		case NoCommits:
			out = append(out, fmt.Sprintf("%s: no commits on %s yet", c.Name, c.Branch))
		default:
			out = append(out, fmt.Sprintf("%s: merge state unknown (%s)", c.Name, m.Note))
		}
	}
	if len(out) > 0 {
		return out
	}
	contents, err := readTask(t.Dir, t.Name)
	if err != nil {
		return []string{err.Error()}
	}
	repos, blockers := removeBlockers(contents)
	if len(repos) > 0 {
		return []string{"holds other git repositories: " + strings.Join(repos, ", ")}
	}
	return blockers
}
