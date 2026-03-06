package storage

import (
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// FileInfo represents a file or directory.
type FileInfo struct {
	Path     string
	IsDir    bool
	Size     uint64
	Content  []byte
	MimeType string
	ModTime  time.Time
}

// ShareInfo represents a public share.
type ShareInfo struct {
	ID        string
	Token     string
	Path      string
	Password  string
	ExpiresAt time.Time
	CreatedAt time.Time
}

// MemoryStorage is an in-memory file storage for testing.
type MemoryStorage struct {
	mu     sync.RWMutex
	files  map[string]*FileInfo
	shares map[string]*ShareInfo
}

// New creates a new in-memory storage.
func New() *MemoryStorage {
	s := &MemoryStorage{
		files:  make(map[string]*FileInfo),
		shares: make(map[string]*ShareInfo),
	}
	// Create root directory
	s.files["/"] = &FileInfo{
		Path:    "/",
		IsDir:   true,
		ModTime: time.Now(),
	}
	return s
}

// CreateDir creates a directory.
func (s *MemoryStorage) CreateDir(path string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	path = normalizePath(path)

	// Check if parent exists
	parent := filepath.Dir(path)
	if parent != "/" {
		if _, ok := s.files[parent]; !ok {
			return fmt.Errorf("parent directory does not exist: %s", parent)
		}
	}

	s.files[path] = &FileInfo{
		Path:    path,
		IsDir:   true,
		ModTime: time.Now(),
	}
	return nil
}

// WriteFile writes a file.
func (s *MemoryStorage) WriteFile(path string, content []byte, mimeType string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	path = normalizePath(path)

	s.files[path] = &FileInfo{
		Path:     path,
		IsDir:    false,
		Size:     uint64(len(content)),
		Content:  content,
		MimeType: mimeType,
		ModTime:  time.Now(),
	}
	return nil
}

// ReadFile reads a file.
func (s *MemoryStorage) ReadFile(path string) ([]byte, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	path = normalizePath(path)

	f, ok := s.files[path]
	if !ok {
		return nil, fmt.Errorf("file not found: %s", path)
	}
	if f.IsDir {
		return nil, fmt.Errorf("is a directory: %s", path)
	}
	return f.Content, nil
}

// ListDir lists directory contents.
func (s *MemoryStorage) ListDir(path string) ([]*FileInfo, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	path = normalizePath(path)

	dir, ok := s.files[path]
	if !ok {
		return nil, fmt.Errorf("directory not found: %s", path)
	}
	if !dir.IsDir {
		return nil, fmt.Errorf("not a directory: %s", path)
	}

	var result []*FileInfo
	prefix := path
	if !strings.HasSuffix(prefix, "/") {
		prefix += "/"
	}

	for p, f := range s.files {
		if p == path {
			continue
		}
		if strings.HasPrefix(p, prefix) {
			// Only direct children
			rel := strings.TrimPrefix(p, prefix)
			if !strings.Contains(rel, "/") {
				result = append(result, f)
			}
		}
	}
	return result, nil
}

// Stat returns file info.
func (s *MemoryStorage) Stat(path string) (*FileInfo, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	path = normalizePath(path)

	f, ok := s.files[path]
	if !ok {
		return nil, fmt.Errorf("not found: %s", path)
	}
	return f, nil
}

// Copy copies a file or directory.
func (s *MemoryStorage) Copy(src, dst string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	src = normalizePath(src)
	dst = normalizePath(dst)

	srcFile, ok := s.files[src]
	if !ok {
		return fmt.Errorf("source not found: %s", src)
	}

	if srcFile.IsDir {
		// Copy directory recursively
		s.files[dst] = &FileInfo{
			Path:    dst,
			IsDir:   true,
			ModTime: time.Now(),
		}

		srcPrefix := src
		if !strings.HasSuffix(srcPrefix, "/") {
			srcPrefix += "/"
		}

		for p, f := range s.files {
			if strings.HasPrefix(p, srcPrefix) {
				newPath := dst + strings.TrimPrefix(p, src)
				s.files[newPath] = &FileInfo{
					Path:     newPath,
					IsDir:    f.IsDir,
					Size:     f.Size,
					Content:  append([]byte{}, f.Content...),
					MimeType: f.MimeType,
					ModTime:  time.Now(),
				}
			}
		}
	} else {
		// Copy file
		s.files[dst] = &FileInfo{
			Path:     dst,
			IsDir:    false,
			Size:     srcFile.Size,
			Content:  append([]byte{}, srcFile.Content...),
			MimeType: srcFile.MimeType,
			ModTime:  time.Now(),
		}
	}
	return nil
}

// Delete deletes a file or directory.
func (s *MemoryStorage) Delete(path string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	path = normalizePath(path)

	if _, ok := s.files[path]; !ok {
		return fmt.Errorf("not found: %s", path)
	}

	// Delete the path and all children
	prefix := path
	if !strings.HasSuffix(prefix, "/") {
		prefix += "/"
	}

	for p := range s.files {
		if p == path || strings.HasPrefix(p, prefix) {
			delete(s.files, p)
		}
	}
	return nil
}

// CreateShare creates a public share.
func (s *MemoryStorage) CreateShare(id, token, path, password string, expiresAt time.Time) *ShareInfo {
	s.mu.Lock()
	defer s.mu.Unlock()

	share := &ShareInfo{
		ID:        id,
		Token:     token,
		Path:      normalizePath(path),
		Password:  password,
		ExpiresAt: expiresAt,
		CreatedAt: time.Now(),
	}
	s.shares[id] = share
	return share
}

// GetShare returns a share by ID.
func (s *MemoryStorage) GetShare(id string) (*ShareInfo, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	share, ok := s.shares[id]
	if !ok {
		return nil, fmt.Errorf("share not found: %s", id)
	}
	return share, nil
}

// GetShareByToken returns a share by token.
func (s *MemoryStorage) GetShareByToken(token string) (*ShareInfo, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	for _, share := range s.shares {
		if share.Token == token {
			return share, nil
		}
	}
	return nil, fmt.Errorf("share not found for token: %s", token)
}

// DeleteShare deletes a share.
func (s *MemoryStorage) DeleteShare(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.shares[id]; !ok {
		return fmt.Errorf("share not found: %s", id)
	}
	delete(s.shares, id)
	return nil
}

func normalizePath(path string) string {
	path = filepath.Clean(path)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return path
}
