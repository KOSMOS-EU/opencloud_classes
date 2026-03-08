package command

import (
	"context"
	"fmt"
	"net/http"
	"os/signal"

	"github.com/urfave/cli/v2"

	"github.com/nuTechnologies/opencloud_classes/pkg/config"
	"github.com/nuTechnologies/opencloud_classes/pkg/config/parser"
	"github.com/nuTechnologies/opencloud_classes/pkg/logging"
	"github.com/nuTechnologies/opencloud_classes/pkg/reva"
	"github.com/nuTechnologies/opencloud_classes/pkg/server/debug"
	httpserver "github.com/nuTechnologies/opencloud_classes/pkg/server/http"
	"github.com/nuTechnologies/opencloud_classes/pkg/service/v0"
	"github.com/nuTechnologies/opencloud_classes/pkg/service/v0/db"
)

// Server is the entry point for the server command.
func Server(cfg *config.Config) *cli.Command {
	return &cli.Command{
		Name:     "server",
		Usage:    fmt.Sprintf("start the %s service", cfg.Service.Name),
		Category: "server",
		Before: func(c *cli.Context) error {
			return parser.ParseConfig(cfg)
		},
		Action: func(c *cli.Context) error {
			logger := logging.Configure(cfg.Service.Name, cfg.Log)
			logger.Info().Str("version", BuildVersion).Str("build_time", BuildTime).Msg("starting classes service")

			var cancel context.CancelFunc
			if cfg.Context == nil {
				cfg.Context, cancel = signal.NotifyContext(context.Background())
				defer cancel()
			}
			ctx := cfg.Context

			// Initialize database
			store, err := db.NewSQLiteStore(cfg.Database.DSN)
			if err != nil {
				logger.Fatal().Err(err).Msg("failed to initialize database")
				return err
			}
			defer store.Close()

			// Initialize storage (Reva or local)
			// User authentication is handled per-request via OIDC->Reva token exchange
			storage, err := reva.NewStorage(reva.Config{
				GatewayAddr:    cfg.Gateway.Addr,
				Insecure:       cfg.Gateway.Insecure,
				BaseURL:        cfg.PublicURL,
				MachineAuthKey: cfg.Gateway.MachineAuthKey,
			}, logger)
			if err != nil {
				logger.Fatal().Err(err).Msg("failed to initialize storage")
				return err
			}
			defer storage.Close()

			// Create service
			svc, err := svc.NewService(
				svc.Logger(logger),
				svc.Config(cfg),
				svc.Store(store),
				svc.Storage(storage),
			)
			if err != nil {
				logger.Fatal().Err(err).Msg("failed to create service")
				return err
			}

			// Create error channel
			errChan := make(chan error, 2)

			// Start debug server
			debugServer := debug.Server(cfg, logger)
			go func() {
				logger.Info().Str("addr", cfg.Debug.Addr).Msg("starting debug server")
				if err := debugServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
					errChan <- err
				}
			}()

			// Start HTTP server
			httpSrv := httpserver.Server(cfg, svc, logger)
			go func() {
				logger.Info().Str("addr", cfg.HTTP.Addr).Msg("starting HTTP server")
				if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
					errChan <- err
				}
			}()

			// Wait for shutdown signal or error
			select {
			case <-ctx.Done():
				logger.Info().Msg("received shutdown signal")
			case err := <-errChan:
				logger.Error().Err(err).Msg("server error")
				return err
			}

			// Graceful shutdown
			shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5)
			defer shutdownCancel()

			if err := httpSrv.Shutdown(shutdownCtx); err != nil {
				logger.Error().Err(err).Msg("HTTP server shutdown error")
			}
			if err := debugServer.Shutdown(shutdownCtx); err != nil {
				logger.Error().Err(err).Msg("debug server shutdown error")
			}

			return nil
		},
	}
}
