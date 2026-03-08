package parser

import (
	"errors"
	"os"

	"github.com/nuTechnologies/opencloud_classes/pkg/config"
	"github.com/nuTechnologies/opencloud_classes/pkg/config/defaults"
)

// ParseConfig loads configuration from environment variables.
func ParseConfig(cfg *config.Config) error {
	defaults.EnsureDefaults(cfg)

	// Parse environment variables manually for simplicity
	// In a full OpenCloud integration, this would use the shared config parsing
	if v := os.Getenv("CLASSES_LOG_LEVEL"); v != "" {
		cfg.Log.Level = v
	}
	if v := os.Getenv("CLASSES_LOG_PRETTY"); v == "true" {
		cfg.Log.Pretty = true
	}
	if v := os.Getenv("CLASSES_DEBUG_ADDR"); v != "" {
		cfg.Debug.Addr = v
	}
	if v := os.Getenv("CLASSES_HTTP_ADDR"); v != "" {
		cfg.HTTP.Addr = v
	}
	if v := os.Getenv("CLASSES_GATEWAY_ADDR"); v != "" {
		cfg.Gateway.Addr = v
	}
	if v := os.Getenv("CLASSES_GATEWAY_INSECURE"); v == "true" {
		cfg.Gateway.Insecure = true
	}
	if v := os.Getenv("CLASSES_MACHINE_AUTH_KEY"); v != "" {
		cfg.Gateway.MachineAuthKey = v
	}
	if v := os.Getenv("CLASSES_DB_DSN"); v != "" {
		cfg.Database.DSN = v
	}
	if v := os.Getenv("CLASSES_PUBLIC_URL"); v != "" {
		cfg.PublicURL = v
	}
	if v := os.Getenv("CLASSES_PORTAL_JWT_SECRET"); v != "" {
		cfg.Portal.JWTSecret = v
	}
	if v := os.Getenv("CLASSES_PORTAL_ASSET_PATH"); v != "" {
		cfg.Portal.AssetPath = v
	}
	if v := os.Getenv("CLASSES_ADMIN_TOKEN"); v != "" {
		cfg.Admin.Token = v
	}
	if v := os.Getenv("CLASSES_ALLOWED_ORIGINS"); v != "" {
		cfg.API.AllowedOrigins = v
	}
	if v := os.Getenv("CLASSES_CORS_ORIGINS"); v != "" {
		cfg.API.CORSOrigins = v
	}
	if v := os.Getenv("CLASSES_SERVICE_ACCOUNT_ID"); v != "" {
		cfg.ServiceAccount.ID = v
	}
	if v := os.Getenv("CLASSES_SERVICE_ACCOUNT_SECRET"); v != "" {
		cfg.ServiceAccount.Secret = v
	}
	if v := os.Getenv("CLASSES_ADMIN_GROUP"); v != "" {
		cfg.API.AdminGroup = v
	}

	// OIDC configuration for admin authentication
	if v := os.Getenv("CLASSES_OIDC_ISSUER"); v != "" {
		cfg.OIDC.Issuer = v
	}
	if v := os.Getenv("CLASSES_OIDC_CLIENT_ID"); v != "" {
		cfg.OIDC.ClientID = v
	}
	if v := os.Getenv("CLASSES_OIDC_CLIENT_SECRET"); v != "" {
		cfg.OIDC.ClientSecret = v
	}
	if v := os.Getenv("CLASSES_OIDC_REDIRECT_URL"); v != "" {
		cfg.OIDC.RedirectURL = v
	}
	if v := os.Getenv("CLASSES_SESSION_SECRET"); v != "" {
		cfg.OIDC.SessionSecret = v
	}

	defaults.Sanitize(cfg)
	return Validate(cfg)
}

// Validate validates the configuration.
func Validate(cfg *config.Config) error {
	if cfg.Portal.Enabled && cfg.Portal.JWTSecret == "" {
		return errors.New("CLASSES_PORTAL_JWT_SECRET is required when portal is enabled")
	}
	return nil
}
