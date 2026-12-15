package cli

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/goodspb/repobento/internal/config"
	"github.com/goodspb/repobento/internal/pathutil"
	"github.com/goodspb/repobento/internal/render"
)

// env is what most commands need: home, config and the index location.
type env struct {
	home   string
	cfg    config.Config
	mdPath string
}

func (a *app) loadEnv(cmd *cobra.Command) (env, error) {
	home, err := homeDir()
	if err != nil {
		return env{}, err
	}
	cfg, err := a.loadConfig(home, cmd.ErrOrStderr())
	if err != nil {
		return env{}, err
	}
	mdPath, err := pathutil.Expand(cfg.Output, home)
	if err != nil {
		return env{}, fmt.Errorf("resolve output %q: %w", cfg.Output, err)
	}
	return env{home: home, cfg: cfg, mdPath: mdPath}, nil
}

// readIndex loads projects.json, pointing at `rbo scan` if it is missing.
func (e env) readIndex() (render.Index, error) {
	idx, err := render.ReadIndex(render.JSONPath(e.mdPath))
	if errors.Is(err, render.ErrNoIndex) {
		return render.Index{}, fmt.Errorf("%w; run `rbo scan` first", err)
	}
	return idx, err
}

// resolveGroups expands config groups into absolute render groups.
func resolveGroups(groups []config.Group, home string) ([]render.Group, error) {
	out := make([]render.Group, 0, len(groups))
	for _, g := range groups {
		paths, err := expandAll(g.Paths, home)
		if err != nil {
			return nil, fmt.Errorf("group %q: %w", g.Name, err)
		}
		out = append(out, render.Group{Name: g.Name, Paths: paths})
	}
	return out, nil
}
