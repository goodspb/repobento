package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/goodspb/repobento/internal/pathutil"
	"github.com/goodspb/repobento/internal/project"
	"github.com/goodspb/repobento/internal/workspace"
)

// selectProjects resolves each query (name or path) to exactly one project.
func selectProjects(projects []project.Project, queries []string, home string) ([]project.Project, error) {
	var out []project.Project
	for _, q := range queries {
		m, err := findProjects(projects, q, home)
		if err != nil {
			return nil, err
		}
		if len(m) > 1 {
			return nil, fmt.Errorf("%q matches %d projects; pass its path instead", q, len(m))
		}
		out = append(out, m[0])
	}
	return out, nil
}

// promptProjects lists the index and reads a selection of numbers or names.
func promptProjects(ui *prompter, projects []project.Project, home string) ([]project.Project, error) {
	if len(projects) == 0 {
		return nil, fmt.Errorf("the index has no projects; run `rbo scan` first")
	}
	fmt.Fprintln(ui.out, "Projects in the index:")
	tw := tabwriter.NewWriter(ui.out, 0, 0, 2, ' ', 0)
	for i, p := range projects {
		remote := workspace.Normalize(p.Remote)
		if remote == "" {
			remote = "(no remote)"
		}
		fmt.Fprintf(tw, "  %d)\t%s\t%s\t%s\n", i+1, p.Name, remote, pathutil.Contract(p.Path, home))
	}
	tw.Flush()
	reply, _, err := ui.ask("Select projects (numbers or names, comma-separated): ")
	if err != nil {
		return nil, err
	}
	var queries []string
	var out []project.Project
	for _, tok := range strings.Split(reply, ",") {
		tok = strings.TrimSpace(tok)
		if tok == "" {
			continue
		}
		if n, err := strconv.Atoi(tok); err == nil {
			if n < 1 || n > len(projects) {
				return nil, fmt.Errorf("no project number %d", n)
			}
			out = append(out, projects[n-1])
			continue
		}
		queries = append(queries, tok)
	}
	named, err := selectProjects(projects, queries, home)
	if err != nil {
		return nil, err
	}
	out = append(out, named...)
	if len(out) == 0 {
		return nil, errNoSelection
	}
	return out, nil
}

// addEntries returns m with the chosen projects appended. Projects already
// present (same remote) are skipped; a clashing name is an error.
func addEntries(cmd *cobra.Command, m workspace.Manifest, chosen []project.Project) (workspace.Manifest, error) {
	next := m
	next.Projects = append([]workspace.Entry(nil), m.Projects...)
	out, errw := cmd.OutOrStdout(), cmd.ErrOrStderr()
	for _, p := range chosen {
		remote := workspace.Normalize(p.Remote)
		if dup := findRemote(next, remote); dup != "" {
			fmt.Fprintf(out, "%s is already in the workspace as %q\n", p.Name, dup)
			continue
		}
		name := workspace.Slug(p.Name)
		if next.Find(name) >= 0 {
			return workspace.Manifest{}, fmt.Errorf("the workspace already has a project named %q; rename it in %s first", name, workspace.FileName)
		}
		if remote == "" {
			fmt.Fprintf(errw, "warning: %s has no shareable git remote; teammates will be matched by name only\n", p.Name)
		}
		next.Projects = append(next.Projects, workspace.Entry{Name: name, Remote: remote})
		fmt.Fprintf(out, "Added %s\n", name)
	}
	return next, nil
}

func findRemote(m workspace.Manifest, remote string) string {
	if remote == "" {
		return ""
	}
	for _, e := range m.Projects {
		if workspace.Normalize(e.Remote) == remote {
			return e.Name
		}
	}
	return ""
}

func printResolutions(w io.Writer, res []workspace.Resolution, home string) {
	if len(res) == 0 {
		fmt.Fprintln(w, "The workspace has no projects; add some with `rbo add`.")
		return
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "NAME\tSTATUS\tPATH")
	for _, r := range res {
		where := pathutil.Contract(r.Path, home)
		switch {
		case r.Status == workspace.StatusAmbiguous:
			where = fmt.Sprintf("%d candidates", len(r.Candidates))
		case !r.Found() && r.Entry.Remote != "":
			where = workspace.Normalize(r.Entry.Remote)
		case !r.Found():
			where = "-"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\n", r.Entry.Name, r.Status, where)
	}
	tw.Flush()
	for _, r := range res {
		if hint := hintFor(r, home); hint != "" {
			fmt.Fprintf(w, "  %s: %s\n", r.Entry.Name, hint)
		}
	}
}

func hintFor(r workspace.Resolution, home string) string {
	switch r.Status {
	case workspace.StatusAmbiguous:
		return fmt.Sprintf("%s: %s", r.Note, strings.Join(contractAll(r.Candidates, home), ", "))
	case workspace.StatusMissing:
		hint := r.Note
		if url := workspace.CloneURL(workspace.Normalize(r.Entry.Remote)); url != "" {
			if hint != "" {
				hint += "; "
			}
			hint += fmt.Sprintf("clone it (git clone %s), then run `rbo sync --scan`", url)
		}
		return hint
	}
	return ""
}

func printChanges(w io.Writer, changes []workspace.Change, none string) {
	changed := false
	for _, c := range changes {
		if c.Outcome == workspace.Unchanged {
			continue
		}
		changed = true
		label := strings.ToUpper(string(c.Outcome[:1])) + string(c.Outcome[1:])
		fmt.Fprintf(w, "%s %s\n", label, c.Path)
	}
	if !changed {
		fmt.Fprintln(w, none)
	}
}

type statusJSON struct {
	Name       string   `json:"name"`
	Remote     string   `json:"remote,omitempty"`
	Status     string   `json:"status"`
	Path       string   `json:"path,omitempty"`
	Candidates []string `json:"candidates,omitempty"`
	Note       string   `json:"note,omitempty"`
}

func writeStatusJSON(w io.Writer, res []workspace.Resolution) error {
	out := make([]statusJSON, 0, len(res))
	for _, r := range res {
		out = append(out, statusJSON{
			Name: r.Entry.Name, Remote: workspace.Normalize(r.Entry.Remote), Status: string(r.Status),
			Path: r.Path, Candidates: r.Candidates, Note: r.Note,
		})
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}
