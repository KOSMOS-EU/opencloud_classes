package server

import (
	"io"
	"net/http"

	"github.com/rs/zerolog"

	"github.com/opencloud-eu/opencloud-classes/mock-reva/pkg/storage"
)

// HTTPServer handles file upload/download requests.
type HTTPServer struct {
	storage *storage.MemoryStorage
	logger  zerolog.Logger
}

// NewHTTPServer creates a new HTTP server.
func NewHTTPServer(store *storage.MemoryStorage, logger zerolog.Logger) *HTTPServer {
	return &HTTPServer{
		storage: store,
		logger:  logger,
	}
}

// Handler returns the HTTP handler.
func (s *HTTPServer) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/data/download", s.handleDownload)
	mux.HandleFunc("/data/upload", s.handleUpload)
	mux.HandleFunc("/s/", s.handlePublicShare)
	mux.HandleFunc("/health", s.handleHealth)
	return mux
}

func (s *HTTPServer) handleDownload(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Query().Get("path")
	s.logger.Debug().Str("path", path).Msg("HTTP Download")

	content, err := s.storage.ReadFile(path)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/octet-stream")
	w.Write(content)
}

func (s *HTTPServer) handleUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut && r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	path := r.URL.Query().Get("path")
	s.logger.Debug().Str("path", path).Msg("HTTP Upload")

	content, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	mimeType := r.Header.Get("Content-Type")
	if mimeType == "" {
		mimeType = "application/octet-stream"
	}

	if err := s.storage.WriteFile(path, content, mimeType); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusOK)
}

func (s *HTTPServer) handlePublicShare(w http.ResponseWriter, r *http.Request) {
	// Extract token from /s/{token}
	token := r.URL.Path[3:] // Remove "/s/"
	s.logger.Debug().Str("token", token).Msg("Public Share Access")

	share, err := s.storage.GetShareByToken(token)
	if err != nil {
		http.Error(w, "share not found", http.StatusNotFound)
		return
	}

	// For now, just return share info as JSON
	w.Header().Set("Content-Type", "application/json")
	w.Write([]byte(`{"path":"` + share.Path + `","expires":"` + share.ExpiresAt.Format("2006-01-02T15:04:05Z") + `"}`))
}

func (s *HTTPServer) handleHealth(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
	w.Write([]byte("OK"))
}
