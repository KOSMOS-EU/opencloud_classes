package debug

import (
	"net/http"

	"github.com/rs/zerolog"

	"github.com/nuTechnologies/opencloud_classes/pkg/config"
)

// Server creates a new debug server.
func Server(cfg *config.Config, logger zerolog.Logger) *http.Server {
	mux := http.NewServeMux()

	// Health endpoint
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK"))
	})

	// Ready endpoint
	mux.HandleFunc("/readyz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK"))
	})

	return &http.Server{
		Addr:    cfg.Debug.Addr,
		Handler: mux,
	}
}
