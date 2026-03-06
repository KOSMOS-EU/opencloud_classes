package main

import (
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	gateway "github.com/cs3org/go-cs3apis/cs3/gateway/v1beta1"
	"github.com/rs/zerolog"
	"google.golang.org/grpc"

	"github.com/opencloud-eu/opencloud-classes/mock-reva/pkg/server"
	"github.com/opencloud-eu/opencloud-classes/mock-reva/pkg/storage"
)

func main() {
	// Setup logger
	logger := zerolog.New(os.Stdout).With().Timestamp().Str("service", "mock-reva").Logger()

	// Get config from env
	grpcAddr := getEnv("MOCK_REVA_GRPC_ADDR", "0.0.0.0:9142")
	httpAddr := getEnv("MOCK_REVA_HTTP_ADDR", "0.0.0.0:9143")
	baseURL := getEnv("MOCK_REVA_BASE_URL", "http://localhost:9143")

	// Create storage
	store := storage.New()

	// Setup test data
	setupTestData(store, logger)

	// Create gRPC server
	grpcServer := grpc.NewServer()
	gatewayServer := server.NewGatewayServer(store, logger, baseURL)
	gateway.RegisterGatewayAPIServer(grpcServer, gatewayServer)

	// Start gRPC server
	grpcLis, err := net.Listen("tcp", grpcAddr)
	if err != nil {
		logger.Fatal().Err(err).Msg("failed to listen on gRPC address")
	}

	go func() {
		logger.Info().Str("addr", grpcAddr).Msg("starting gRPC server")
		if err := grpcServer.Serve(grpcLis); err != nil {
			logger.Fatal().Err(err).Msg("gRPC server failed")
		}
	}()

	// Create HTTP server
	httpServer := server.NewHTTPServer(store, logger)

	go func() {
		logger.Info().Str("addr", httpAddr).Msg("starting HTTP server")
		if err := http.ListenAndServe(httpAddr, httpServer.Handler()); err != nil {
			logger.Fatal().Err(err).Msg("HTTP server failed")
		}
	}()

	// Wait for shutdown
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh

	logger.Info().Msg("shutting down")
	grpcServer.GracefulStop()
}

func setupTestData(store *storage.MemoryStorage, logger zerolog.Logger) {
	logger.Info().Msg("setting up test data")

	// Create test directory structure
	store.CreateDir("/dozent")
	store.CreateDir("/dozent/mathe")
	store.CreateDir("/dozent/mathe/Aufgabe_01_Bruchrechnung")

	// Create CLASS file
	classContent := `# Klasse 4b - Schuljahr 2025/26

max.mustermann    # Klassensprecher
anna.schmidt
tom.klein         # Wiederholer
# lisa.weber      # ausgeschieden
`
	store.WriteFile("/dozent/mathe/Aufgabe_01_Bruchrechnung/CLASS_4b.md", []byte(classContent), "text/markdown")

	// Create assignment file
	aufgabeContent := `# Bruchrechnung - Aufgabe 1

## Aufgaben

1. Berechne: 1/2 + 1/4 = ?
2. Berechne: 3/4 - 1/2 = ?
3. Kürze: 6/12 = ?

Abgabe bis: Freitag
`
	store.WriteFile("/dozent/mathe/Aufgabe_01_Bruchrechnung/Aufgabe.md", []byte(aufgabeContent), "text/markdown")

	logger.Info().Msg("test data created")
}

func getEnv(key, defaultValue string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return defaultValue
}
