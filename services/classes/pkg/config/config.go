package config

import (
	"context"
)

// Config combines all configuration for the classes service.
type Config struct {
	Service Service `yaml:"-"`
	Log     *Log    `yaml:"log"`
	Debug   Debug   `yaml:"debug"`
	HTTP    HTTP    `yaml:"http"`

	// Gateway configuration for connecting to OpenCloud storage
	Gateway Gateway `yaml:"gateway"`

	// ServiceAccount for gateway authentication
	ServiceAccount ServiceAccount `yaml:"service_account"`

	// Database configuration
	Database Database `yaml:"database"`

	// Share defaults
	DefaultShareExpiration int `yaml:"default_share_expiration" env:"CLASSES_DEFAULT_SHARE_EXPIRATION" desc:"Default share expiration in hours"`
	PasswordLength         int `yaml:"password_length" env:"CLASSES_PASSWORD_LENGTH" desc:"Length of auto-generated passwords"`

	// Portal configuration
	Portal Portal `yaml:"portal"`

	// Admin configuration
	Admin Admin `yaml:"admin"`

	// OIDC configuration for admin authentication
	OIDC OIDC `yaml:"oidc"`

	// API configuration
	API API `yaml:"api"`

	// Quiz templates catalog
	QuizTemplates QuizTemplates `yaml:"quiz_templates"`

	// Screencast configuration
	Screencast Screencast `yaml:"screencast"`

	// Public URL for generating share links
	PublicURL string `yaml:"public_url" env:"CLASSES_PUBLIC_URL" desc:"Public URL for OpenCloud (used in share links)"`

	Context context.Context `yaml:"-"`
}

// Service defines the service name.
type Service struct {
	Name string `yaml:"-"`
}

// Log defines the logging configuration.
type Log struct {
	Level  string `yaml:"level" env:"OC_LOG_LEVEL;CLASSES_LOG_LEVEL" desc:"The log level. Valid values are: 'panic', 'fatal', 'error', 'warn', 'info', 'debug', 'trace'."`
	Pretty bool   `yaml:"pretty" env:"OC_LOG_PRETTY;CLASSES_LOG_PRETTY" desc:"Activates pretty log output."`
	Color  bool   `yaml:"color" env:"OC_LOG_COLOR;CLASSES_LOG_COLOR" desc:"Activates colorized log output."`
	File   string `yaml:"file" env:"OC_LOG_FILE;CLASSES_LOG_FILE" desc:"The path to the log file. Activates logging to this file if set."`
}

// Debug defines the debug server configuration.
type Debug struct {
	Addr   string `yaml:"addr" env:"CLASSES_DEBUG_ADDR" desc:"Bind address of the debug server, where metrics, health, config and debug endpoints will be exposed."`
	Token  string `yaml:"token" env:"CLASSES_DEBUG_TOKEN" desc:"Token to secure the metrics endpoint."`
	Pprof  bool   `yaml:"pprof" env:"CLASSES_DEBUG_PPROF" desc:"Enables pprof, which can be used for profiling."`
	Zpages bool   `yaml:"zpages" env:"CLASSES_DEBUG_ZPAGES" desc:"Enables zpages, which can be used for collecting and viewing in-memory traces."`
}

// HTTP defines the HTTP server configuration.
type HTTP struct {
	Addr      string `yaml:"addr" env:"CLASSES_HTTP_ADDR" desc:"The bind address of the HTTP service."`
	Root      string `yaml:"root" env:"CLASSES_HTTP_ROOT" desc:"Subdirectory that serves as the root for this HTTP service."`
	Namespace string `yaml:"-"`
}

// Gateway defines the gateway client configuration.
type Gateway struct {
	Addr           string `yaml:"addr" env:"CLASSES_GATEWAY_ADDR" desc:"GRPC address of the OpenCloud gateway service."`
	Insecure       bool   `yaml:"insecure" env:"CLASSES_GATEWAY_INSECURE" desc:"Skip TLS verification for gateway connection."`
	MachineAuthKey string `yaml:"machine_auth_key" env:"CLASSES_MACHINE_AUTH_KEY;OC_MACHINE_AUTH_API_KEY" desc:"Machine auth API key for OIDC to Reva token exchange."`
}

// ServiceAccount defines the service account credentials for gateway authentication.
type ServiceAccount struct {
	ID     string `yaml:"id" env:"CLASSES_SERVICE_ACCOUNT_ID" desc:"Service account ID for gateway authentication."`
	Secret string `yaml:"secret" env:"CLASSES_SERVICE_ACCOUNT_SECRET" desc:"Service account secret for gateway authentication."`
}

// Database defines the database configuration.
type Database struct {
	Driver string `yaml:"driver" env:"CLASSES_DB_DRIVER" desc:"Database driver (sqlite)."`
	DSN    string `yaml:"dsn" env:"CLASSES_DB_DSN" desc:"Database connection string."`
}

// Portal defines the student portal configuration.
type Portal struct {
	Enabled    bool   `yaml:"enabled" env:"CLASSES_PORTAL_ENABLED" desc:"Enable student portal."`
	AssetPath  string `yaml:"asset_path" env:"CLASSES_PORTAL_ASSET_PATH" desc:"Path to portal static assets."`
	JWTSecret  string `yaml:"jwt_secret" env:"CLASSES_PORTAL_JWT_SECRET" desc:"JWT signing secret for portal auth."`
	SessionTTL int    `yaml:"session_ttl" env:"CLASSES_PORTAL_SESSION_TTL" desc:"Session TTL in minutes."`
}

// Admin defines the admin configuration.
type Admin struct {
	Token string `yaml:"token" env:"CLASSES_ADMIN_TOKEN" desc:"Bearer token for admin API authentication."`
}

// OIDC defines the OIDC configuration for admin authentication.
type OIDC struct {
	Issuer        string `yaml:"issuer" env:"CLASSES_OIDC_ISSUER" desc:"OIDC issuer URL (OpenCloud base URL)."`
	ClientID      string `yaml:"client_id" env:"CLASSES_OIDC_CLIENT_ID" desc:"OIDC client ID."`
	ClientSecret  string `yaml:"client_secret" env:"CLASSES_OIDC_CLIENT_SECRET" desc:"OIDC client secret."`
	RedirectURL   string `yaml:"redirect_url" env:"CLASSES_OIDC_REDIRECT_URL" desc:"OIDC redirect URL (e.g., https://classes.example.com/portal/admin/callback)."`
	SessionSecret string `yaml:"session_secret" env:"CLASSES_SESSION_SECRET" desc:"Secret for encrypting admin sessions (32+ chars)."`
}

// API defines the internal API configuration.
type API struct {
	AllowedOrigins string `yaml:"allowed_origins" env:"CLASSES_ALLOWED_ORIGINS" desc:"Comma-separated list of allowed IPs/CIDRs for internal API (e.g., 127.0.0.1,10.0.0.0/8). Empty = allow all."`
	CORSOrigins    string `yaml:"cors_origins" env:"CLASSES_CORS_ORIGINS" desc:"Comma-separated list of allowed CORS origins for browser requests (e.g., https://cloud.brandis.eu). Empty = allow all."`
	AdminGroup     string `yaml:"admin_group" env:"CLASSES_ADMIN_GROUP" desc:"OpenCloud group name whose members have admin access (e.g., 'classes'). Empty = use admin token only."`
}

// QuizTemplates defines the quiz template catalog configuration.
type QuizTemplates struct {
	SharePath string `yaml:"share_path" env:"CLASSES_QUIZ_TEMPLATES_SHARE" desc:"Path to the quiz templates share in OpenCloud (e.g., /Quiz-Templates). Empty = templates disabled."`
}

// Screencast defines the WebRTC screencast configuration.
type Screencast struct {
	Enabled     bool   `yaml:"enabled" env:"CLASSES_SCREENCAST_ENABLED" desc:"Enable screencast/screen sharing feature."`
	UDPPortMin  uint16 `yaml:"udp_port_min" env:"CLASSES_SCREENCAST_UDP_PORT_MIN" desc:"Minimum UDP port for WebRTC media (default: 10000)."`
	UDPPortMax  uint16 `yaml:"udp_port_max" env:"CLASSES_SCREENCAST_UDP_PORT_MAX" desc:"Maximum UDP port for WebRTC media (default: 20000)."`
	PublicIP    string `yaml:"public_ip" env:"CLASSES_SCREENCAST_PUBLIC_IP" desc:"Public IP for WebRTC ICE candidates (auto-detected if empty)."`
	STUNServers string `yaml:"stun_servers" env:"CLASSES_SCREENCAST_STUN_SERVERS" desc:"Comma-separated STUN server URLs (default: stun:stun.l.google.com:19302)."`
	TURNServer  string `yaml:"turn_server" env:"CLASSES_SCREENCAST_TURN_SERVER" desc:"TURN server URL (e.g., turn:turn.example.com:3478)."`
	TURNUser    string `yaml:"turn_user" env:"CLASSES_SCREENCAST_TURN_USER" desc:"TURN server username."`
	TURNSecret  string `yaml:"turn_secret" env:"CLASSES_SCREENCAST_TURN_SECRET" desc:"TURN server password/secret."`
}
