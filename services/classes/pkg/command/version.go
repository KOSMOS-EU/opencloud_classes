package command

import (
	"fmt"

	"github.com/urfave/cli/v2"

	"github.com/opencloud-eu/opencloud-classes/pkg/config"
)

// VersionString is the version string.
var VersionString = "0.1.0"

// Version is the entrypoint for the version command.
func Version(cfg *config.Config) *cli.Command {
	return &cli.Command{
		Name:     "version",
		Usage:    "print the version",
		Category: "info",
		Action: func(c *cli.Context) error {
			fmt.Printf("classes version %s\n", VersionString)
			return nil
		},
	}
}
