package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/goodspb/repobento/internal/pathutil"
	"github.com/goodspb/repobento/internal/project"
	"github.com/goodspb/repobento/internal/render"
)

const maxSuggestions = 5

func (a *app) showCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "show <name|path>",
		Short: "Show details of an indexed project",
		Long: "Show details of an indexed project, looked up by name (case-insensitive if no\n" +
			"exact match) or by path. All projects sharing the name are shown.\n" +
			"With --json the matches are printed as a JSON array.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.runShow(cmd, args[0], asJSON)
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print matches as a JSON array")
	return cmd
}

func (a *app) runShow(cmd *cobra.Command, query string, asJSON bool) error {
	e, err := a.loadEnv(cmd)
	if err != nil {
		return err
	}
	idx, err := e.readIndex()
	if err != nil {
		return err
	}
	matches, err := findProjects(idx.Projects, query, e.home)
	if err != nil {
		return err
	}
	out := cmd.OutOrStdout()
	if asJSON {
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		return enc.Encode(matches)
	}
	groups, err := resolveGroups(e.cfg.Groups, e.home)
	if err != nil {
		return err
	}
	for i, p := range matches {
		if i > 0 {
			fmt.Fprintln(out)
		}
		writeDetails(out, p, render.GroupFor(p.Path, groups), e.home)
	}
	return nil
}

// findProjects matches by path, then exact name, then case-insensitive
// name. With no match it suggests names containing the query.
func findProjects(projects []project.Project, query, home string) ([]project.Project, error) {
	if strings.HasPrefix(query, "~") || strings.HasPrefix(query, "/") || strings.HasPrefix(query, ".") {
		if abs, err := pathutil.Expand(query, home); err == nil {
			if m := filter(projects, func(p project.Project) bool { return p.Path == abs }); len(m) > 0 {
				return m, nil
			}
		}
	}
	if m := filter(projects, func(p project.Project) bool { return p.Name == query }); len(m) > 0 {
		return m, nil
	}
	if m := filter(projects, func(p project.Project) bool { return strings.EqualFold(p.Name, query) }); len(m) > 0 {
		return m, nil
	}
	return nil, notFound(projects, query)
}

func notFound(projects []project.Project, query string) error {
	q := strings.ToLower(query)
	seen := map[string]bool{}
	var similar []string
	for _, p := range projects {
		if strings.Contains(strings.ToLower(p.Name), q) && !seen[p.Name] {
			seen[p.Name] = true
			similar = append(similar, p.Name)
		}
	}
	sort.Strings(similar)
	if len(similar) == 0 {
		return fmt.Errorf("no project named %q; see `rbo list`", query)
	}
	if len(similar) > maxSuggestions {
		similar = append(similar[:maxSuggestions], "…")
	}
	return fmt.Errorf("no project named %q; did you mean: %s", query, strings.Join(similar, ", "))
}

func filter(projects []project.Project, keep func(project.Project) bool) []project.Project {
	var out []project.Project
	for _, p := range projects {
		if keep(p) {
			out = append(out, p)
		}
	}
	return out
}

func writeDetails(w io.Writer, p project.Project, group, home string) {
	agentDocs := "no"
	if p.HasAgentDocs {
		agentDocs = "yes"
	}
	fmt.Fprintln(w, p.Name)
	rows := [][2]string{
		{"Path", pathutil.Contract(p.Path, home)},
		{"Group", group},
		{"Stack", orDash(strings.Join(p.Stack, ", "))},
		{"Tags", orDash(strings.Join(p.Tags, ", "))},
		{"Last commit", orDash(p.LastCommit)},
		{"Remote", orDash(p.Remote)},
		{"Agent docs", agentDocs},
		{"Summary", orDash(p.Summary)},
	}
	for _, r := range rows {
		fmt.Fprintf(w, "  %-12s %s\n", r[0]+":", r[1])
	}
}
