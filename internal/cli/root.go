// Package cli wires the rbo commands.
package cli

import (
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"

	"github.com/goodspb/repobento/internal/config"
	"github.com/goodspb/repobento/internal/pathutil"
)

type app struct {
	version    string
	configPath string
}

// NewRootCmd builds the rbo command tree.
func NewRootCmd(version string) *cobra.Command {
	a := &app{version: version}
	root := &cobra.Command{
		Use:           "rbo",
		Short:         "repobento groups local repositories into shareable workspaces for coding agents",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.PersistentFlags().StringVar(&a.configPath, "config", config.DefaultPath(), "config file path")
	root.AddGroup(
		&cobra.Group{ID: groupWorkspace, Title: "Workspace commands:"},
		&cobra.Group{ID: groupIndex, Title: "Project index commands:"},
	)
	addToGroup(root, groupWorkspace, append(a.workspaceCmds(), a.worktreeCmd())...)
	addToGroup(root, groupIndex, a.setupCmd(), a.scanCmd(), a.refreshCmd(), a.listCmd(), a.showCmd(),
		a.installCmd(), a.uninstallCmd())
	root.AddCommand(a.versionCmd())
	return root
}

const (
	groupWorkspace = "workspace"
	groupIndex     = "index"
)

func addToGroup(root *cobra.Command, group string, cmds ...*cobra.Command) {
	for _, c := range cmds {
		c.GroupID = group
	}
	root.AddCommand(cmds...)
}

// Execute runs the CLI and returns the process exit code.
func Execute(version string) int {
	if err := NewRootCmd(version).Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "rbo:", err)
		return 1
	}
	return 0
}

func homeDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("locate home directory: %w", err)
	}
	return home, nil
}

// resolveConfigPath expands the --config flag.
func (a *app) resolveConfigPath(home string) (string, error) {
	path, err := pathutil.Expand(a.configPath, home)
	if err != nil {
		return "", fmt.Errorf("resolve config path: %w", err)
	}
	return path, nil
}

// loadConfig reads the config and warns about unrecognised keys on stderr.
func (a *app) loadConfig(home string, stderr io.Writer) (config.Config, error) {
	path, err := a.resolveConfigPath(home)
	if err != nil {
		return config.Config{}, err
	}
	cfg, err := config.Load(path)
	if err != nil {
		return config.Config{}, err
	}
	for _, key := range cfg.Unknown {
		fmt.Fprintf(stderr, "warning: %s: unknown key %q ignored\n", pathutil.Contract(path, home), key)
	}
	return cfg, nil
}

func (a *app) versionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the rbo version",
		Args:  cobra.NoArgs,
		Run: func(cmd *cobra.Command, _ []string) {
			fmt.Fprintf(cmd.OutOrStdout(), "rbo %s\n", a.version)
		},
	}
}
