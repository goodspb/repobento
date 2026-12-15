package render

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/goodspb/repobento/internal/project"
)

// Index is the on-disk JSON document.
type Index struct {
	GeneratedAt time.Time         `json:"generated_at"`
	Projects    []project.Project `json:"projects"`
}

// ErrNoIndex means no projects.json exists yet.
var ErrNoIndex = errors.New("no project index found")

// JSON encodes the index with stable indentation.
func JSON(projects []project.Project, now time.Time) ([]byte, error) {
	if projects == nil {
		projects = []project.Project{}
	}
	data, err := json.MarshalIndent(Index{GeneratedAt: now, Projects: projects}, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode index: %w", err)
	}
	return append(data, '\n'), nil
}

// JSONPath derives the projects.json path that sits next to the Markdown output.
func JSONPath(mdPath string) string {
	return strings.TrimSuffix(mdPath, filepath.Ext(mdPath)) + ".json"
}

// ReadIndex loads a projects.json file.
func ReadIndex(path string) (Index, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Index{}, fmt.Errorf("%w at %s", ErrNoIndex, path)
	}
	if err != nil {
		return Index{}, fmt.Errorf("read index: %w", err)
	}
	var idx Index
	if err := json.Unmarshal(data, &idx); err != nil {
		return Index{}, fmt.Errorf("parse index %s: %w", path, err)
	}
	return idx, nil
}
