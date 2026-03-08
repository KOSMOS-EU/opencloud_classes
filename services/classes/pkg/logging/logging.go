package logging

import (
	"os"

	"github.com/rs/zerolog"

	"github.com/nuTechnologies/opencloud_classes/pkg/config"
)

// Configure configures the logger based on the configuration.
func Configure(service string, cfg *config.Log) zerolog.Logger {
	var level zerolog.Level

	switch cfg.Level {
	case "panic":
		level = zerolog.PanicLevel
	case "fatal":
		level = zerolog.FatalLevel
	case "error":
		level = zerolog.ErrorLevel
	case "warn":
		level = zerolog.WarnLevel
	case "info":
		level = zerolog.InfoLevel
	case "debug":
		level = zerolog.DebugLevel
	case "trace":
		level = zerolog.TraceLevel
	default:
		level = zerolog.InfoLevel
	}

	zerolog.SetGlobalLevel(level)

	var logger zerolog.Logger

	if cfg.Pretty {
		logger = zerolog.New(zerolog.ConsoleWriter{Out: os.Stderr, NoColor: !cfg.Color})
	} else {
		logger = zerolog.New(os.Stderr)
	}

	logger = logger.With().
		Timestamp().
		Str("service", service).
		Logger()

	return logger
}
