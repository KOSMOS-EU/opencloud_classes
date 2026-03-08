package command

import (
	"fmt"
	"net/http"

	"github.com/urfave/cli/v2"

	"github.com/nuTechnologies/opencloud_classes/pkg/config"
	"github.com/nuTechnologies/opencloud_classes/pkg/config/parser"
)

// Health is the entrypoint for the health command.
func Health(cfg *config.Config) *cli.Command {
	return &cli.Command{
		Name:     "health",
		Usage:    "check health status",
		Category: "info",
		Before: func(c *cli.Context) error {
			return parser.ParseConfig(cfg)
		},
		Action: func(c *cli.Context) error {
			resp, err := http.Get(fmt.Sprintf("http://%s/healthz", cfg.Debug.Addr))
			if err != nil {
				return err
			}
			defer resp.Body.Close()

			if resp.StatusCode != http.StatusOK {
				return fmt.Errorf("health check failed with status %d", resp.StatusCode)
			}

			fmt.Println("OK")
			return nil
		},
	}
}
