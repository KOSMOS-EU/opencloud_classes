package defaults

import (
	"github.com/nuTechnologies/opencloud_classes/pkg/config"
)

// FullDefaultConfig returns a fully initialized default configuration.
func FullDefaultConfig() *config.Config {
	cfg := DefaultConfig()
	EnsureDefaults(cfg)
	Sanitize(cfg)
	return cfg
}

// DefaultConfig returns a basic default configuration.
func DefaultConfig() *config.Config {
	return &config.Config{
		Service: config.Service{
			Name: "classes",
		},
		Debug: config.Debug{
			Addr:   "127.0.0.1:9180",
			Token:  "",
			Pprof:  false,
			Zpages: false,
		},
		HTTP: config.HTTP{
			Addr:      "127.0.0.1:9181",
			Root:      "/",
			Namespace: "eu.opencloud.api",
		},
		Gateway: config.Gateway{
			Addr:     "127.0.0.1:9142",
			Insecure: true,
		},
		Database: config.Database{
			Driver: "sqlite",
			DSN:    "./classes.db",
		},
		DefaultShareExpiration: 24, // 24 hours
		PasswordLength:         12,
		PublicURL:              "https://localhost:9200",
		Portal: config.Portal{
			Enabled:    true,
			AssetPath:  "./portal/dist",
			JWTSecret:  "", // Must be set via environment
			SessionTTL: 60, // 60 minutes
		},
		Admin: config.Admin{
			Token: "", // Must be set via environment for admin access
		},
		OIDC: config.OIDC{
			// Must be set via environment for admin OIDC login
			Issuer:        "",
			ClientID:      "",
			ClientSecret:  "",
			RedirectURL:   "",
			SessionSecret: "",
		},
		API: config.API{
			AllowedOrigins: "", // Empty = allow all (for development)
		},
	}
}

// EnsureDefaults adds default values to the configuration if they are not set yet.
func EnsureDefaults(cfg *config.Config) {
	if cfg.Log == nil {
		cfg.Log = &config.Log{}
	}

	if cfg.DefaultShareExpiration <= 0 {
		cfg.DefaultShareExpiration = 24
	}

	if cfg.PasswordLength <= 0 {
		cfg.PasswordLength = 12
	}

	if cfg.Portal.SessionTTL <= 0 {
		cfg.Portal.SessionTTL = 60
	}
}

// Sanitize sanitizes the configuration.
func Sanitize(cfg *config.Config) {
	// nothing to sanitize here atm
}
