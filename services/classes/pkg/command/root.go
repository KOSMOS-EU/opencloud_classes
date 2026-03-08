package command

import (
	"os"

	"github.com/urfave/cli/v2"

	"github.com/nuTechnologies/opencloud_classes/pkg/config"
)

// Build info - set from main
var (
	BuildVersion = "dev"
	BuildTime    = "unknown"
)

// GetCommands provides all commands for this service.
func GetCommands(cfg *config.Config) cli.Commands {
	return []*cli.Command{
		// start this service
		Server(cfg),

		// infos about this service
		Health(cfg),
		Version(cfg),
	}
}

// Execute is the entry point for the classes command.
func Execute(cfg *config.Config) error {
	app := &cli.App{
		Name:     "classes",
		Usage:    "OpenCloud Classes - Assignment distribution service",
		Commands: GetCommands(cfg),
	}

	return app.RunContext(cfg.Context, os.Args)
}
