package reva

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/rs/zerolog"
)

// MemoryStorage implements Storage using an in-memory map.
// Used for testing without touching the real filesystem.
type MemoryStorage struct {
	mu        sync.RWMutex
	files     map[string][]byte // path -> content
	dirs      map[string]bool   // path -> exists
	shares    map[string]*ShareInfo
	logger    zerolog.Logger
	publicURL string
}

// NewMemoryStorage creates a new in-memory storage backend.
func NewMemoryStorage(logger zerolog.Logger, publicURL string) *MemoryStorage {
	return &MemoryStorage{
		files:     make(map[string][]byte),
		dirs:      make(map[string]bool),
		shares:    make(map[string]*ShareInfo),
		logger:    logger,
		publicURL: publicURL,
	}
}

func (s *MemoryStorage) normalizePath(path string) string {
	path = filepath.Clean(path)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return path
}

func (s *MemoryStorage) ListDir(ctx context.Context, ref StorageRef) ([]*FileInfo, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	path := s.normalizePath(ref.Path)

	// Check if directory exists
	if !s.dirs[path] && path != "/" {
		return nil, fmt.Errorf("open %s: no such file or directory", path)
	}

	var files []*FileInfo
	seen := make(map[string]bool)

	prefix := path
	if prefix != "/" {
		prefix = prefix + "/"
	}

	// Find all files in this directory
	for p, content := range s.files {
		if !strings.HasPrefix(p, prefix) {
			continue
		}
		// Get the relative part after prefix
		rel := strings.TrimPrefix(p, prefix)
		// Only direct children (no further slashes)
		if strings.Contains(rel, "/") {
			continue
		}
		if seen[rel] {
			continue
		}
		seen[rel] = true
		files = append(files, &FileInfo{
			Path:    p,
			Name:    rel,
			IsDir:   false,
			Size:    uint64(len(content)),
			ModTime: time.Now(),
		})
	}

	// Find all subdirectories
	for p := range s.dirs {
		if !strings.HasPrefix(p, prefix) {
			continue
		}
		rel := strings.TrimPrefix(p, prefix)
		// Only direct children (no further slashes)
		if rel == "" || strings.Contains(rel, "/") {
			continue
		}
		if seen[rel] {
			continue
		}
		seen[rel] = true
		files = append(files, &FileInfo{
			Path:    p,
			Name:    rel,
			IsDir:   true,
			Size:    0,
			ModTime: time.Now(),
		})
	}

	return files, nil
}

func (s *MemoryStorage) Stat(ctx context.Context, ref StorageRef) (*FileInfo, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	path := s.normalizePath(ref.Path)

	// Check if it's a file
	if content, ok := s.files[path]; ok {
		return &FileInfo{
			Path:    path,
			Name:    filepath.Base(path),
			IsDir:   false,
			Size:    uint64(len(content)),
			ModTime: time.Now(),
		}, nil
	}

	// Check if it's a directory
	if s.dirs[path] {
		return &FileInfo{
			Path:    path,
			Name:    filepath.Base(path),
			IsDir:   true,
			Size:    0,
			ModTime: time.Now(),
		}, nil
	}

	// Root always exists
	if path == "/" {
		return &FileInfo{
			Path:    path,
			Name:    "/",
			IsDir:   true,
			Size:    0,
			ModTime: time.Now(),
		}, nil
	}

	return nil, nil
}

func (s *MemoryStorage) CreateDir(ctx context.Context, ref StorageRef) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	path := s.normalizePath(ref.Path)

	// Create parent directories as well
	parts := strings.Split(strings.Trim(path, "/"), "/")
	current := ""
	for _, part := range parts {
		current = current + "/" + part
		s.dirs[current] = true
	}

	return nil
}

func (s *MemoryStorage) ReadFile(ctx context.Context, ref StorageRef) ([]byte, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	path := s.normalizePath(ref.Path)

	content, ok := s.files[path]
	if !ok {
		return nil, fmt.Errorf("open %s: no such file or directory", path)
	}
	return content, nil
}

func (s *MemoryStorage) WriteFile(ctx context.Context, ref StorageRef, content []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	path := s.normalizePath(ref.Path)

	// Ensure parent directory exists
	dir := filepath.Dir(path)
	if dir != "/" && !s.dirs[dir] {
		// Create parent dirs
		parts := strings.Split(strings.Trim(dir, "/"), "/")
		current := ""
		for _, part := range parts {
			current = current + "/" + part
			s.dirs[current] = true
		}
	}

	s.files[path] = content
	return nil
}

func (s *MemoryStorage) CopyFile(ctx context.Context, src, dst StorageRef) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	srcPath := s.normalizePath(src.Path)
	dstPath := s.normalizePath(dst.Path)

	content, ok := s.files[srcPath]
	if !ok {
		return fmt.Errorf("open %s: no such file or directory", srcPath)
	}

	// Ensure parent directory of dst exists
	dir := filepath.Dir(dstPath)
	if dir != "/" && !s.dirs[dir] {
		parts := strings.Split(strings.Trim(dir, "/"), "/")
		current := ""
		for _, part := range parts {
			current = current + "/" + part
			s.dirs[current] = true
		}
	}

	s.files[dstPath] = content
	return nil
}

func (s *MemoryStorage) Delete(ctx context.Context, ref StorageRef) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	path := s.normalizePath(ref.Path)

	// Delete file if exists
	delete(s.files, path)

	// Delete directory if exists
	delete(s.dirs, path)

	// Delete all children
	prefix := path + "/"
	for p := range s.files {
		if strings.HasPrefix(p, prefix) {
			delete(s.files, p)
		}
	}
	for p := range s.dirs {
		if strings.HasPrefix(p, prefix) {
			delete(s.dirs, p)
		}
	}

	return nil
}

func (s *MemoryStorage) CreatePublicShare(ctx context.Context, ref StorageRef, expiresAt time.Time, password string) (*ShareInfo, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	token := generateToken(16)
	share := &ShareInfo{
		ID:        generateID(),
		Token:     token,
		Path:      ref.Path,
		URL:       fmt.Sprintf("%s/s/%s", s.publicURL, token),
		ExpiresAt: expiresAt,
	}
	s.shares[share.ID] = share
	return share, nil
}

func (s *MemoryStorage) ExchangeOIDCToken(ctx context.Context, oidcToken string) (string, string, error) {
	// Memory storage doesn't need token exchange, return original token
	return oidcToken, "test-user", nil
}

func (s *MemoryStorage) Close() error {
	return nil
}
