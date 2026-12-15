// Command rbo indexes local projects for coding agent CLIs.
package main

import (
	"os"

	"github.com/goodspb/repobento/internal/cli"
)

// version is set at build time via -ldflags "-X main.version=...".
var version = "dev"

func main() {
	os.Exit(cli.Execute(version))
}
