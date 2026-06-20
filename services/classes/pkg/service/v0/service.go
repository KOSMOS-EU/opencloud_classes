package svc

import (
	"io/fs"
	"net"
	"net/http"
	"os"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/go-chi/render"
	"github.com/pion/webrtc/v3"
	"github.com/rs/zerolog"

	"github.com/nuTechnologies/opencloud_classes/pkg/auth"
	"github.com/nuTechnologies/opencloud_classes/pkg/config"
	"github.com/nuTechnologies/opencloud_classes/pkg/reva"
	"github.com/nuTechnologies/opencloud_classes/pkg/screencast"
	"github.com/nuTechnologies/opencloud_classes/pkg/service/v0/db"
)

// Service defines the service handlers.
type Service interface {
	http.Handler
}

// classesService implements the Service interface.
type classesService struct {
	logger            zerolog.Logger
	config            *config.Config
	mux               *chi.Mux
	store             db.Store
	storage           reva.Storage
	screencastManager *screencast.Manager
}

// NewService returns a new service implementation.
func NewService(opts ...Option) (Service, error) {
	options := newOptions(opts...)

	m := chi.NewRouter()

	// Middleware
	m.Use(middleware.RequestID)
	m.Use(middleware.RealIP)
	m.Use(middleware.Logger)
	m.Use(middleware.Recoverer)
	m.Use(render.SetContentType(render.ContentTypeJSON))

	// Initialize screencast manager with config
	screencastConfig := buildScreencastConfig(options.Config)
	screencastMgr := screencast.NewManager(screencastConfig, options.Logger)

	svc := &classesService{
		logger:            options.Logger,
		config:            options.Config,
		mux:               m,
		store:             options.Store,
		storage:           options.Storage,
		screencastManager: screencastMgr,
	}

	// Mount routes
	m.Route(options.Config.HTTP.Root, func(r chi.Router) {
		// Teacher/Admin API (internal, protected by IP allowlist)
		r.Route("/api/v1/classes", func(r chi.Router) {
			// CORS for browser requests from OpenCloud Web
			r.Use(cors.Handler(cors.Options{
				AllowedOrigins:   svc.getCORSOrigins(),
				AllowedMethods:   []string{"GET", "POST", "DELETE", "OPTIONS"},
				AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type"},
				AllowCredentials: true,
				MaxAge:           300,
			}))
			r.Use(svc.apiAllowlistMiddleware)
			r.Use(svc.userTokenMiddleware) // Extract user token from Authorization header
			r.Post("/preview", svc.Preview)
			r.Post("/share", svc.ShareWithClass)
			r.Post("/share-thema", svc.ShareThema)
			r.Get("/{classId}/shares", svc.GetClassShares)
			r.Delete("/{classId}/shares", svc.RevokeClassShares)

			// Quiz template catalog
			r.Get("/templates", svc.ListQuizTemplates)
			r.Post("/templates/copy", svc.CopyQuizTemplate)
		})

		// Admin API
		r.Route("/admin", func(r chi.Router) {
			r.Use(svc.adminAuthMiddleware)
			r.Get("/students", svc.AdminListStudents)
			r.Delete("/students/{studentId}", svc.AdminDeleteStudent)
			r.Get("/distributions", svc.AdminListDistributions)
			r.Post("/set-password", svc.AdminSetPassword)
		})

		// Student Portal API
		r.Route("/portal", func(r chi.Router) {
			r.Post("/login", svc.PortalLogin)
			r.Post("/logout", svc.PortalLogout)
			r.Route("/api", func(r chi.Router) {
				r.Use(svc.portalAuthMiddleware)
				r.Get("/assignments", svc.GetAssignments)
				r.Get("/thema/{distributionId}", svc.GetThemaContent)
				r.Get("/thema/{distributionId}/status", svc.GetThemaStatus)
				r.Post("/thema/{distributionId}/task/{filename}/complete", svc.CompleteTask)
				r.Post("/thema/{distributionId}/rate", svc.RateThema)
			})

			// Thema endpoint - content from space, auth via launch token in query
			r.Get("/thema/{distributionId}", svc.ServeThema)

			// Quiz endpoints - quiz data from DB
			// No auth needed - student ID comes from launch token in URL
			r.Route("/quiz/v2", func(r chi.Router) {
				r.Get("/{quizId}", svc.ServeQuizV2)
				r.Post("/{quizId}/submit", svc.SubmitQuizV2)
			})

			// Static assets for quiz rendering
			r.Get("/static/{filename}", svc.ServeQuizAssets)

			// Screencast API - no auth needed, room code is the secret
			r.Get("/api/screencast/{roomCode}", svc.GetScreencastStatus)

			// Admin OIDC authentication
			r.Route("/admin", func(r chi.Router) {
				r.Get("/login", svc.AdminLogin)
				r.Get("/callback", svc.AdminCallback)
				r.Get("/logout", svc.AdminLogout)
				r.Get("/userinfo", svc.AdminUserInfo)
				r.Get("/token-login", svc.AdminTokenLogin)
				r.Post("/token-login", svc.AdminTokenLogin)

				// Protected admin pages and API (requires OIDC session)
				r.Group(func(r chi.Router) {
					r.Use(svc.adminSessionMiddleware)

					// Admin dashboard
					r.Get("/", svc.AdminDashboard)

					// Progress page (standalone, linked from SHARES.md)
					r.Get("/progress/{distributionId}", svc.AdminProgressPage)

					// Admin API
					r.Get("/api/students", svc.AdminListStudents)
					r.Delete("/api/students/{studentId}", svc.AdminDeleteStudent)
					r.Get("/api/distributions", svc.AdminListDistributions)
					r.Post("/api/set-password", svc.AdminSetPassword)

					// Progress/Heatmap API
					r.Get("/api/progress", svc.AdminGetProgress)
					r.Get("/api/progress/export", svc.AdminExportProgress)
					r.Get("/api/quizzes", svc.AdminListQuizzesV2)
					r.Get("/api/quiz/{quizId}/detail", svc.AdminGetQuizDetail)

					// Thema progress (learn distributions)
					r.Get("/api/thema/{distributionId}/progress", svc.AdminGetThemaProgress)
					r.Post("/api/thema/{distributionId}/confirm/{studentId}/{filename}", svc.AdminConfirmTask)
				})
			})

			// Serve Vue.js static assets
			if options.Config.Portal.Enabled && options.Config.Portal.AssetPath != "" {
				if _, err := os.Stat(options.Config.Portal.AssetPath); err == nil {
					fileServer := http.FileServer(http.Dir(options.Config.Portal.AssetPath))
					r.Get("/*", func(w http.ResponseWriter, r *http.Request) {
						// Try to serve the file, fall back to index.html for SPA routing
						path := r.URL.Path
						if path == "/portal" || path == "/portal/" {
							path = "/index.html"
						}

						fsPath := options.Config.Portal.AssetPath + path[len("/portal"):]
						if _, err := os.Stat(fsPath); os.IsNotExist(err) {
							// Serve index.html for SPA routing
							http.ServeFile(w, r, options.Config.Portal.AssetPath+"/index.html")
							return
						}

						http.StripPrefix("/portal", fileServer).ServeHTTP(w, r)
					})
				}
			}
		})

		// WebSocket endpoints for screencast
		r.Route("/ws/screencast/{roomCode}", func(r chi.Router) {
			// Caster (teacher) - auth via admin session cookie (WebSockets can't use headers)
			r.Get("/cast", svc.HandleScreencastCast)
			// Viewer (student) - no strict auth, student ID from query param
			r.Get("/view", svc.HandleScreencastView)
		})

		// Redirect root to portal
		r.Get("/", func(w http.ResponseWriter, req *http.Request) {
			http.Redirect(w, req, "/portal", http.StatusTemporaryRedirect)
		})
	})

	return svc, nil
}

// ServeHTTP implements http.Handler.
func (s *classesService) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

// Static serves static files from the given filesystem.
func Static(fsys fs.FS, prefix string) http.Handler {
	return http.StripPrefix(prefix, http.FileServer(http.FS(fsys)))
}

// apiAllowlistMiddleware checks if the request IP is in the allowed list.
func (s *classesService) apiAllowlistMiddleware(next http.Handler) http.Handler {
	// Parse allowed origins once
	var allowedNets []*net.IPNet
	var allowedIPs []net.IP

	if s.config.API.AllowedOrigins != "" {
		for _, origin := range strings.Split(s.config.API.AllowedOrigins, ",") {
			origin = strings.TrimSpace(origin)
			if origin == "" {
				continue
			}

			// Check if it's a CIDR
			if strings.Contains(origin, "/") {
				_, ipNet, err := net.ParseCIDR(origin)
				if err == nil {
					allowedNets = append(allowedNets, ipNet)
				}
			} else {
				// Single IP
				ip := net.ParseIP(origin)
				if ip != nil {
					allowedIPs = append(allowedIPs, ip)
				}
			}
		}
	}

	// Parse CORS origins for browser request validation
	corsOrigins := s.getCORSOrigins()
	allowBrowserRequests := len(corsOrigins) > 0 && (corsOrigins[0] == "*" || len(corsOrigins) > 0)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Check if this is a browser request with Origin header
		origin := r.Header.Get("Origin")
		if origin != "" && allowBrowserRequests {
			// Validate origin against CORS whitelist
			for _, allowed := range corsOrigins {
				if allowed == "*" || allowed == origin {
					// Valid CORS origin, allow the request
					next.ServeHTTP(w, r)
					return
				}
			}
			// Origin not in whitelist
			s.logger.Warn().Str("origin", origin).Msg("request from non-allowed origin")
			render.Status(r, http.StatusForbidden)
			render.JSON(w, r, map[string]string{"error": "origin not allowed"})
			return
		}

		// If no allowlist configured, allow all
		if len(allowedNets) == 0 && len(allowedIPs) == 0 {
			next.ServeHTTP(w, r)
			return
		}

		// Get client IP
		clientIP := getClientIP(r)
		ip := net.ParseIP(clientIP)
		if ip == nil {
			s.logger.Warn().Str("ip", clientIP).Msg("could not parse client IP")
			render.Status(r, http.StatusForbidden)
			render.JSON(w, r, map[string]string{"error": "access denied"})
			return
		}

		// Check against allowed IPs
		for _, allowedIP := range allowedIPs {
			if allowedIP.Equal(ip) {
				next.ServeHTTP(w, r)
				return
			}
		}

		// Check against allowed networks
		for _, ipNet := range allowedNets {
			if ipNet.Contains(ip) {
				next.ServeHTTP(w, r)
				return
			}
		}

		s.logger.Warn().Str("ip", clientIP).Msg("request from non-allowed IP")
		render.Status(r, http.StatusForbidden)
		render.JSON(w, r, map[string]string{"error": "access denied"})
	})
}

// getCORSOrigins returns the list of allowed CORS origins from config.
func (s *classesService) getCORSOrigins() []string {
	if s.config.API.CORSOrigins == "" {
		// Allow all origins if not configured
		return []string{"*"}
	}
	origins := strings.Split(s.config.API.CORSOrigins, ",")
	for i, o := range origins {
		origins[i] = strings.TrimSpace(o)
	}
	return origins
}

// userTokenMiddleware extracts the user token from Authorization header,
// exchanges it for a Reva token, checks group membership for admin access,
// and adds all info to the request context.
// - OIDC token: used for WebDAV requests through proxy
// - Reva token: used for gRPC requests to gateway
// - isAdmin: true if user is member of configured admin group
func (s *classesService) userTokenMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authHeader := r.Header.Get("Authorization")
		if strings.HasPrefix(authHeader, "Bearer ") {
			oidcToken := strings.TrimPrefix(authHeader, "Bearer ")

			// Exchange OIDC token for Reva token
			revaToken, username, err := s.storage.ExchangeOIDCToken(r.Context(), oidcToken)
			if err != nil {
				s.logger.Error().Err(err).Msg("failed to exchange OIDC token for Reva token")
				render.Status(r, http.StatusUnauthorized)
				render.JSON(w, r, map[string]string{"error": "token exchange failed: " + err.Error()})
				return
			}

			s.logger.Info().Int("oidc_len", len(oidcToken)).Int("reva_len", len(revaToken)).Str("username", username).Msg("exchanged OIDC token for Reva token")

			// Store tokens and username in context
			ctx := reva.ContextWithUserToken(r.Context(), revaToken)
			ctx = reva.ContextWithOIDCToken(ctx, oidcToken)
			ctx = reva.ContextWithUsername(ctx, username)

			// Check group membership for admin access
			if s.config.API.AdminGroup != "" {
				isAdmin, err := auth.CheckGroupMembership(ctx, oidcToken, s.config.PublicURL, s.config.API.AdminGroup)
				if err != nil {
					s.logger.Warn().Err(err).Str("group", s.config.API.AdminGroup).Msg("failed to check group membership")
				}
				ctx = reva.ContextWithIsAdmin(ctx, isAdmin)
				if isAdmin {
					s.logger.Info().Str("username", username).Str("group", s.config.API.AdminGroup).Msg("user is admin via group membership")
				}
			}

			r = r.WithContext(ctx)
		}
		next.ServeHTTP(w, r)
	})
}

// getClientIP extracts the client IP from the request.
func getClientIP(r *http.Request) string {
	// Check X-Forwarded-For header (set by proxies/load balancers)
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		// Take the first IP in the chain
		if idx := strings.Index(xff, ","); idx != -1 {
			return strings.TrimSpace(xff[:idx])
		}
		return strings.TrimSpace(xff)
	}

	// Check X-Real-IP header
	if xri := r.Header.Get("X-Real-IP"); xri != "" {
		return strings.TrimSpace(xri)
	}

	// Fall back to RemoteAddr
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return ip
}

// buildScreencastConfig creates a screencast.Config from the main config.
func buildScreencastConfig(cfg *config.Config) *screencast.Config {
	// Read from ENV directly since config parsing doesn't handle nested env tags
	publicIP := getEnvOrConfig(cfg.Screencast.PublicIP, "CLASSES_SCREENCAST_PUBLIC_IP")
	stunServers := getEnvOrConfig(cfg.Screencast.STUNServers, "CLASSES_SCREENCAST_STUN_SERVERS")
	turnServer := getEnvOrConfig(cfg.Screencast.TURNServer, "CLASSES_SCREENCAST_TURN_SERVER")
	turnUser := getEnvOrConfig(cfg.Screencast.TURNUser, "CLASSES_SCREENCAST_TURN_USER")
	turnSecret := getEnvOrConfig(cfg.Screencast.TURNSecret, "CLASSES_SCREENCAST_TURN_SECRET")

	scConfig := &screencast.Config{
		UDPPortMin: cfg.Screencast.UDPPortMin,
		UDPPortMax: cfg.Screencast.UDPPortMax,
		PublicIP:   publicIP,
	}

	// Parse STUN servers
	if stunServers != "" {
		for _, server := range strings.Split(stunServers, ",") {
			server = strings.TrimSpace(server)
			if server != "" {
				scConfig.ICEServers = append(scConfig.ICEServers, webrtc.ICEServer{
					URLs: []string{server},
				})
			}
		}
	}

	// Add TURN server if configured
	if turnServer != "" {
		scConfig.ICEServers = append(scConfig.ICEServers, webrtc.ICEServer{
			URLs:       []string{turnServer},
			Username:   turnUser,
			Credential: turnSecret,
		})
	}

	return scConfig
}

// getEnvOrConfig returns the env value if set, otherwise the config value.
func getEnvOrConfig(configVal, envKey string) string {
	if configVal != "" {
		return configVal
	}
	return os.Getenv(envKey)
}
