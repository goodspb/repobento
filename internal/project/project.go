// Package project defines the data model shared by the scanner, extractor and renderers.
package project

// Project describes one repository found on the local machine.
type Project struct {
	Name         string   `json:"name"`
	Path         string   `json:"path"`
	Summary      string   `json:"summary"`
	Stack        []string `json:"stack"`
	Tags         []string `json:"tags,omitempty"`
	Remote       string   `json:"remote,omitempty"`
	LastCommit   string   `json:"last_commit,omitempty"` // YYYY-MM-DD in the commit's own timezone
	HasAgentDocs bool     `json:"has_agent_docs"`
}
