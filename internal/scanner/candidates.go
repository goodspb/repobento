package scanner

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
)

// homeSkip lists top-level home directories that never hold user projects
// (macOS system folders; Library also hosts cloud-storage mounts).
var homeSkip = map[string]bool{
	"Library":      true,
	"Applications": true,
	"Movies":       true,
	"Music":        true,
	"Pictures":     true,
	"Public":       true,
}

// Candidate is a top-level directory of home that contains repositories.
type Candidate struct {
	Path  string
	Repos int
}

// Candidates counts repositories (within maxDepth) under each visible
// top-level directory of home and returns those with at least one, most
// repositories first.
func Candidates(home string, maxDepth int) ([]Candidate, error) {
	entries, err := os.ReadDir(home)
	if err != nil {
		return nil, fmt.Errorf("read home directory: %w", err)
	}
	var dirs []string
	for _, e := range entries {
		if e.IsDir() && !shouldSkip(e.Name()) && !homeSkip[e.Name()] {
			dirs = append(dirs, filepath.Join(home, e.Name()))
		}
	}

	counts := make([]int, len(dirs))
	var wg sync.WaitGroup
	for i, dir := range dirs {
		wg.Go(func() {
			repos, err := FindRepos([]string{dir}, Options{MaxDepth: maxDepth})
			if err == nil {
				counts[i] = len(repos)
			}
		})
	}
	wg.Wait()

	var out []Candidate
	for i, dir := range dirs {
		if counts[i] > 0 {
			out = append(out, Candidate{Path: dir, Repos: counts[i]})
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Repos != out[j].Repos {
			return out[i].Repos > out[j].Repos
		}
		return out[i].Path < out[j].Path
	})
	return out, nil
}
