// Package config loads and writes ~/.repobento/config.toml.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"unicode"

	"github.com/BurntSushi/toml"

	"github.com/goodspb/repobento/internal/install"
)

const (
	DefaultMaxDepth = 4
	DefaultOutput   = "~/.repobento/projects.md"
	DefaultDir      = "~/.repobento"
	FileName        = "config.toml"
)

// Group is a named heading for projects under any of Paths. Order matters:
// groups render in the order they appear in the config file.
type Group struct {
	Name  string
	Paths []string
}

// Override replaces extracted metadata for one project. It is keyed in the
// config by project name, or by path ("~/..." or absolute) to disambiguate.
type Override struct {
	Summary string   `toml:"summary"`
	Tags    []string `toml:"tags"`
}

// Config is the parsed configuration. Paths may contain a leading "~".
type Config struct {
	Roots     []string
	MaxDepth  int
	Exclude   []string
	Output    string
	Groups    []Group
	Overrides map[string]Override
	// Targets overrides an agent's global instruction file, keyed by agent
	// name ("claude", "codex", "gemini").
	Targets map[string]string
	// Unknown lists keys present in the file that repobento does not recognise
	// (usually typos). It is informational and never written back.
	Unknown []string
}

// fileConfig mirrors the TOML layout.
type fileConfig struct {
	Roots     []string            `toml:"roots"`
	MaxDepth  int                 `toml:"max_depth"`
	Exclude   []string            `toml:"exclude"`
	Output    string              `toml:"output"`
	Groups    map[string][]string `toml:"groups"`
	Overrides map[string]Override `toml:"overrides"`
	Targets   map[string]string   `toml:"targets"`
}

// Default returns the configuration used when no file exists.
func Default() Config {
	return Config{MaxDepth: DefaultMaxDepth, Output: DefaultOutput}
}

// DefaultPath is the config file location, "~"-prefixed.
func DefaultPath() string {
	return filepath.ToSlash(filepath.Join(DefaultDir, FileName))
}

// Load reads the file at path. A missing file yields Default() without error.
func Load(path string) (Config, error) {
	var raw fileConfig
	md, err := toml.DecodeFile(path, &raw)
	if errors.Is(err, fs.ErrNotExist) {
		return Default(), nil
	}
	if err != nil {
		return Config{}, fmt.Errorf("read config %s: %w", path, err)
	}
	cfg := Config{
		Roots:     nilIfEmpty(raw.Roots),
		MaxDepth:  raw.MaxDepth,
		Exclude:   nilIfEmpty(raw.Exclude),
		Output:    raw.Output,
		Groups:    orderedGroups(raw.Groups, md),
		Overrides: nilIfEmptyMap(raw.Overrides),
		Targets:   nilIfEmptyMap(raw.Targets),
		Unknown:   unknownKeys(md),
	}
	if !md.IsDefined("max_depth") {
		cfg.MaxDepth = DefaultMaxDepth
	}
	if cfg.Output == "" {
		cfg.Output = DefaultOutput
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, fmt.Errorf("config %s: %w", path, err)
	}
	return cfg, nil
}

// orderedGroups restores the file order of [groups] keys, which a Go map loses.
func orderedGroups(groups map[string][]string, md toml.MetaData) []Group {
	if len(groups) == 0 {
		return nil
	}
	out := make([]Group, 0, len(groups))
	for _, k := range md.Keys() {
		if len(k) == 2 && k[0] == "groups" {
			out = append(out, Group{Name: k[1], Paths: groups[k[1]]})
		}
	}
	return out
}

func unknownKeys(md toml.MetaData) []string {
	keys := md.Undecoded()
	if len(keys) == 0 {
		return nil
	}
	out := make([]string, len(keys))
	for i, k := range keys {
		out[i] = k.String()
	}
	sort.Strings(out)
	return out
}

func nilIfEmpty(s []string) []string {
	if len(s) == 0 {
		return nil
	}
	return s
}

func nilIfEmptyMap[V any](m map[string]V) map[string]V {
	if len(m) == 0 {
		return nil
	}
	return m
}

// Validate checks value ranges and shapes.
func (c Config) Validate() error {
	if c.MaxDepth < 0 {
		return fmt.Errorf("max_depth must be >= 0, got %d", c.MaxDepth)
	}
	for _, g := range c.Groups {
		if strings.TrimSpace(g.Name) == "" {
			return errors.New("groups: group name must not be blank")
		}
		if len(g.Paths) == 0 {
			return fmt.Errorf("groups.%q: needs at least one path", g.Name)
		}
		for _, p := range g.Paths {
			if strings.TrimSpace(p) == "" {
				return fmt.Errorf("groups.%q: path must not be blank", g.Name)
			}
		}
	}
	for key, ov := range c.Overrides {
		for _, tag := range ov.Tags {
			if tag == "" || strings.IndexFunc(tag, unicode.IsSpace) >= 0 {
				return fmt.Errorf("overrides.%q: tag %q must be non-empty and contain no spaces", key, tag)
			}
		}
	}
	for agent, path := range c.Targets {
		if !slices.Contains(install.Agents, agent) {
			return fmt.Errorf("targets: unknown agent %q (want one of %s)", agent, strings.Join(install.Agents, ", "))
		}
		if strings.TrimSpace(path) == "" {
			return fmt.Errorf("targets.%s: path must not be blank", agent)
		}
	}
	return nil
}
