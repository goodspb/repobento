// Package scanner walks root directories and finds git repositories.
package scanner

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/goodspb/repobento/internal/pathutil"
)

// skipDirs are never descended into.
var skipDirs = map[string]bool{
	"node_modules": true,
	"vendor":       true,
	".venv":        true,
	"target":       true,
	"build":        true,
	"dist":         true,
}

// Options controls the walk. Exclude entries must be clean absolute paths.
type Options struct {
	MaxDepth int
	Exclude  []string
	// OnError receives non-fatal errors (e.g. unreadable directories). May be nil.
	OnError func(path string, err error)
}

// FindRepos returns the sorted, de-duplicated absolute paths of every
// repository under roots. A directory containing ".git" (dir or file) is a
// repository and is not descended into further. Roots must exist.
func FindRepos(roots []string, opts Options) ([]string, error) {
	w := walker{opts: opts, found: map[string]bool{}}
	for _, root := range roots {
		abs, err := filepath.Abs(root)
		if err != nil {
			return nil, fmt.Errorf("resolve root %q: %w", root, err)
		}
		info, err := os.Stat(abs)
		if err != nil {
			return nil, fmt.Errorf("scan root %q: %w", root, err)
		}
		if !info.IsDir() {
			return nil, fmt.Errorf("scan root %q: not a directory", root)
		}
		w.walk(abs, 0)
	}
	out := make([]string, 0, len(w.found))
	for p := range w.found {
		out = append(out, p)
	}
	sort.Strings(out)
	return out, nil
}

type walker struct {
	opts  Options
	found map[string]bool
}

func (w *walker) walk(dir string, depth int) {
	if w.excluded(dir) {
		return
	}
	if isRepo(dir) {
		w.found[dir] = true
		return
	}
	if depth >= w.opts.MaxDepth {
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		w.report(dir, err)
		return
	}
	for _, e := range entries {
		// Symlinks report as non-dirs here, which also prevents cycles.
		if !e.IsDir() || shouldSkip(e.Name()) {
			continue
		}
		w.walk(filepath.Join(dir, e.Name()), depth+1)
	}
}

func (w *walker) excluded(dir string) bool {
	for _, ex := range w.opts.Exclude {
		if pathutil.IsWithin(dir, ex) {
			return true
		}
	}
	return false
}

func (w *walker) report(path string, err error) {
	if w.opts.OnError != nil {
		w.opts.OnError(path, err)
	}
}

func shouldSkip(name string) bool {
	return skipDirs[name] || strings.HasPrefix(name, ".")
}

func isRepo(dir string) bool {
	_, err := os.Lstat(filepath.Join(dir, ".git"))
	return err == nil
}
