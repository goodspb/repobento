package extract

import (
	"encoding/json"
	"encoding/xml"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"
)

const (
	// MaxSummaryRunes caps the summary length.
	MaxSummaryRunes = 200
	maxReadBytes    = 64 << 10
)

var agentDocs = []string{"AGENTS.md", "CLAUDE.md"}

// boilerplate marks paragraphs that agent tools generate verbatim and that
// say nothing about the project itself.
var boilerplate = []string{
	"this file provides guidance to",
	"when working with code in this repository",
}

// Summary returns a short plain-text description of the project in dir,
// trying agent docs, then README files, then package manifests.
func Summary(dir string) string {
	docs := make([]string, 0, 4)
	for _, name := range agentDocs {
		docs = append(docs, filepath.Join(dir, name))
	}
	docs = append(docs, readmeFiles(dir)...)
	for _, path := range docs {
		if s := docSummary(path); s != "" {
			return truncate(s, MaxSummaryRunes)
		}
	}
	for _, describe := range manifestDescribers {
		if s := cleanInline(describe(dir)); s != "" {
			return truncate(s, MaxSummaryRunes)
		}
	}
	return ""
}

func docSummary(path string) string {
	doc, ok := readSmallFile(path)
	if !ok {
		return ""
	}
	for _, p := range paragraphs(doc) {
		if !isBoilerplate(p) {
			return p
		}
	}
	return ""
}

func isBoilerplate(p string) bool {
	lower := strings.ToLower(p)
	for _, b := range boilerplate {
		if strings.Contains(lower, b) {
			return true
		}
	}
	return false
}

// readmeFiles lists README* files in dir, Markdown first.
func readmeFiles(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var names []string
	for _, e := range entries {
		if e.Type().IsRegular() && strings.HasPrefix(strings.ToLower(e.Name()), "readme") {
			names = append(names, e.Name())
		}
	}
	rank := func(n string) int {
		if strings.EqualFold(filepath.Ext(n), ".md") {
			return 0
		}
		return 1
	}
	sort.SliceStable(names, func(i, j int) bool {
		if ri, rj := rank(names[i]), rank(names[j]); ri != rj {
			return ri < rj
		}
		return names[i] < names[j]
	})
	paths := make([]string, len(names))
	for i, n := range names {
		paths[i] = filepath.Join(dir, n)
	}
	return paths
}

// readSmallFile reads up to maxReadBytes of a regular file.
func readSmallFile(path string) (string, bool) {
	f, err := os.Open(path)
	if err != nil {
		return "", false
	}
	defer f.Close()
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() {
		return "", false
	}
	data, err := io.ReadAll(io.LimitReader(f, maxReadBytes))
	if err != nil {
		return "", false
	}
	return string(data), true
}

var manifestDescribers = []func(dir string) string{
	packageJSONDescription,
	pyprojectDescription,
	cargoDescription,
	pubspecDescription,
	pomDescription,
}

func packageJSONDescription(dir string) string {
	data, ok := readSmallFile(filepath.Join(dir, "package.json"))
	if !ok {
		return ""
	}
	var pkg struct {
		Description string `json:"description"`
	}
	if json.Unmarshal([]byte(data), &pkg) != nil {
		return ""
	}
	return pkg.Description
}

func pyprojectDescription(dir string) string {
	data, ok := readSmallFile(filepath.Join(dir, "pyproject.toml"))
	if !ok {
		return ""
	}
	var py struct {
		Project struct {
			Description string `toml:"description"`
		} `toml:"project"`
		Tool struct {
			Poetry struct {
				Description string `toml:"description"`
			} `toml:"poetry"`
		} `toml:"tool"`
	}
	if _, err := toml.Decode(data, &py); err != nil {
		return ""
	}
	if py.Project.Description != "" {
		return py.Project.Description
	}
	return py.Tool.Poetry.Description
}

func cargoDescription(dir string) string {
	data, ok := readSmallFile(filepath.Join(dir, "Cargo.toml"))
	if !ok {
		return ""
	}
	var cargo struct {
		Package struct {
			Description string `toml:"description"`
		} `toml:"package"`
	}
	if _, err := toml.Decode(data, &cargo); err != nil {
		return ""
	}
	return cargo.Package.Description
}

// pubspecDescription reads a single-line top-level "description:" key.
func pubspecDescription(dir string) string {
	data, ok := readSmallFile(filepath.Join(dir, "pubspec.yaml"))
	if !ok {
		return ""
	}
	for _, line := range strings.Split(data, "\n") {
		if rest, found := strings.CutPrefix(line, "description:"); found {
			v := strings.TrimSpace(rest)
			if v == ">" || v == "|" || strings.HasPrefix(v, ">-") || strings.HasPrefix(v, "|-") {
				return ""
			}
			return strings.Trim(v, `"'`)
		}
	}
	return ""
}

func pomDescription(dir string) string {
	data, ok := readSmallFile(filepath.Join(dir, "pom.xml"))
	if !ok {
		return ""
	}
	var pom struct {
		Description string `xml:"description"`
	}
	if xml.Unmarshal([]byte(data), &pom) != nil {
		return ""
	}
	return pom.Description
}
