// Package extract derives project metadata (summary, stack, git info) from a repository directory.
package extract

import (
	"os"
	"path/filepath"
	"runtime"
	"sync"

	"github.com/goodspb/repobento/internal/project"
)

const dateLayout = "2006-01-02"

// Project builds the metadata record for the repository at dir.
// All fields are best-effort: unreadable files simply leave fields empty.
func Project(dir string) project.Project {
	g := ReadGit(dir)
	p := project.Project{
		Name:         filepath.Base(dir),
		Path:         dir,
		Summary:      Summary(dir),
		Stack:        Stack(dir),
		Remote:       g.Remote,
		HasAgentDocs: hasAgentDocs(dir),
	}
	if !g.LastCommit.IsZero() {
		p.LastCommit = g.LastCommit.Format(dateLayout)
	}
	if p.Stack == nil {
		p.Stack = []string{}
	}
	return p
}

// All extracts every directory concurrently, preserving input order.
// workers <= 0 means runtime.NumCPU().
func All(dirs []string, workers int) []project.Project {
	if workers <= 0 {
		workers = runtime.NumCPU()
	}
	out := make([]project.Project, len(dirs))
	jobs := make(chan int)
	var wg sync.WaitGroup
	for range min(workers, len(dirs)) {
		wg.Go(func() {
			for i := range jobs {
				out[i] = Project(dirs[i])
			}
		})
	}
	for i := range dirs {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	return out
}

func hasAgentDocs(dir string) bool {
	for _, name := range agentDocs {
		if fi, err := os.Stat(filepath.Join(dir, name)); err == nil && fi.Mode().IsRegular() {
			return true
		}
	}
	return false
}
