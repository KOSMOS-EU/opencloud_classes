package http

import (
	"net/http"

	"github.com/rs/zerolog"

	"github.com/nuTechnologies/opencloud_classes/pkg/config"
	svc "github.com/nuTechnologies/opencloud_classes/pkg/service/v0"
)

// Server creates a new HTTP server.
func Server(cfg *config.Config, service svc.Service, logger zerolog.Logger) *http.Server {
	return &http.Server{
		Addr:    cfg.HTTP.Addr,
		Handler: service,
	}
}
