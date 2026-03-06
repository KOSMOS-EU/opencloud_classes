package reva

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/rs/zerolog"
)

func generateID() string {
	b := make([]byte, 16)
	rand.Read(b)
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

func generateToken(length int) string {
	b := make([]byte, length)
	rand.Read(b)
	return base64.URLEncoding.EncodeToString(b)[:length]
}

// Storage provides an abstraction for file operations.
// It can use either the local filesystem or the Reva/CS3 API.
type Storage interface {
	// ListDir lists directory contents
	ListDir(ctx context.Context, path string) ([]*FileInfo, error)
	// Stat returns file/directory info
	Stat(ctx context.Context, path string) (*FileInfo, error)
	// CreateDir creates a directory
	CreateDir(ctx context.Context, path string) error
	// ReadFile reads a file's contents
	ReadFile(ctx context.Context, path string) ([]byte, error)
	// WriteFile writes content to a file
	WriteFile(ctx context.Context, path string, content []byte) error
	// CopyFile copies a file
	CopyFile(ctx context.Context, src, dst string) error
	// Delete deletes a file or directory
	Delete(ctx context.Context, path string) error
	// CreatePublicShare creates a public share link
	CreatePublicShare(ctx context.Context, path string, expiresAt time.Time, password string) (*ShareInfo, error)
	// Close closes any connections
	Close() error
}

// LocalStorage implements Storage using the local filesystem.
// Used for standalone testing without Reva.
type LocalStorage struct {
	logger    zerolog.Logger
	publicURL string
	shares    map[string]*ShareInfo
}

// NewLocalStorage creates a new local storage backend.
func NewLocalStorage(logger zerolog.Logger, publicURL string) *LocalStorage {
	return &LocalStorage{
		logger:    logger,
		publicURL: publicURL,
		shares:    make(map[string]*ShareInfo),
	}
}

func (s *LocalStorage) ListDir(ctx context.Context, path string) ([]*FileInfo, error) {
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, err
	}

	var files []*FileInfo
	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil {
			continue
		}
		files = append(files, &FileInfo{
			Path:    filepath.Join(path, entry.Name()),
			Name:    entry.Name(),
			IsDir:   entry.IsDir(),
			Size:    uint64(info.Size()),
			ModTime: info.ModTime(),
		})
	}
	return files, nil
}

func (s *LocalStorage) Stat(ctx context.Context, path string) (*FileInfo, error) {
	info, err := os.Stat(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &FileInfo{
		Path:    path,
		Name:    info.Name(),
		IsDir:   info.IsDir(),
		Size:    uint64(info.Size()),
		ModTime: info.ModTime(),
	}, nil
}

func (s *LocalStorage) CreateDir(ctx context.Context, path string) error {
	return os.MkdirAll(path, 0755)
}

func (s *LocalStorage) ReadFile(ctx context.Context, path string) ([]byte, error) {
	return os.ReadFile(path)
}

func (s *LocalStorage) WriteFile(ctx context.Context, path string, content []byte) error {
	return os.WriteFile(path, content, 0644)
}

func (s *LocalStorage) CopyFile(ctx context.Context, src, dst string) error {
	content, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, content, 0644)
}

func (s *LocalStorage) Delete(ctx context.Context, path string) error {
	return os.RemoveAll(path)
}

func (s *LocalStorage) CreatePublicShare(ctx context.Context, path string, expiresAt time.Time, password string) (*ShareInfo, error) {
	// Generate mock share
	token := generateToken(16)
	share := &ShareInfo{
		ID:        generateID(),
		Token:     token,
		Path:      path,
		URL:       fmt.Sprintf("%s/s/%s", s.publicURL, token),
		ExpiresAt: expiresAt,
	}
	s.shares[share.ID] = share
	return share, nil
}

func (s *LocalStorage) Close() error {
	return nil
}

// RevaStorage implements Storage using the Reva/CS3 API.
type RevaStorage struct {
	client *Client
	logger zerolog.Logger
}

// NewRevaStorage creates a new Reva storage backend.
func NewRevaStorage(client *Client, logger zerolog.Logger) *RevaStorage {
	return &RevaStorage{
		client: client,
		logger: logger,
	}
}

func (s *RevaStorage) ListDir(ctx context.Context, path string) ([]*FileInfo, error) {
	return s.client.ListDir(ctx, path)
}

func (s *RevaStorage) Stat(ctx context.Context, path string) (*FileInfo, error) {
	return s.client.Stat(ctx, path)
}

func (s *RevaStorage) CreateDir(ctx context.Context, path string) error {
	return s.client.CreateDir(ctx, path)
}

func (s *RevaStorage) ReadFile(ctx context.Context, path string) ([]byte, error) {
	return s.client.ReadFile(ctx, path)
}

func (s *RevaStorage) WriteFile(ctx context.Context, path string, content []byte) error {
	return s.client.WriteFile(ctx, path, content)
}

func (s *RevaStorage) CopyFile(ctx context.Context, src, dst string) error {
	return s.client.CopyFile(ctx, src, dst)
}

func (s *RevaStorage) Delete(ctx context.Context, path string) error {
	return s.client.Delete(ctx, path)
}

func (s *RevaStorage) CreatePublicShare(ctx context.Context, path string, expiresAt time.Time, password string) (*ShareInfo, error) {
	return s.client.CreatePublicShare(ctx, path, expiresAt, password)
}

func (s *RevaStorage) Close() error {
	return s.client.Close()
}

// NewStorage creates the appropriate storage backend based on configuration.
func NewStorage(cfg Config, logger zerolog.Logger) (Storage, error) {
	if cfg.GatewayAddr == "" {
		logger.Info().Msg("no gateway configured, using local filesystem")
		return NewLocalStorage(logger, cfg.BaseURL), nil
	}

	logger.Info().Str("gateway", cfg.GatewayAddr).Msg("connecting to Reva gateway")
	client, err := NewClient(cfg, logger)
	if err != nil {
		return nil, err
	}

	return NewRevaStorage(client, logger), nil
}

// Helper functions for class file handling

var classFilePattern = regexp.MustCompile(`(?i)^(CLASS|CLASS_.+|Klasse_.+)\.md$`)

// IsClassFile checks if a filename matches the class file pattern.
func IsClassFile(name string) bool {
	return classFilePattern.MatchString(name)
}

// FindClassFile searches for a valid class file in the given directory.
func FindClassFile(ctx context.Context, storage Storage, dirPath string) (string, error) {
	files, err := storage.ListDir(ctx, dirPath)
	if err != nil {
		return "", fmt.Errorf("failed to read directory: %w", err)
	}

	var classFiles []string
	for _, f := range files {
		if f.IsDir {
			continue
		}
		if IsClassFile(f.Name) {
			classFiles = append(classFiles, f.Name)
		}
	}

	switch len(classFiles) {
	case 0:
		return "", fmt.Errorf("keine Klassenliste gefunden (erwartet: CLASS.md, CLASS_*.md oder Klasse_*.md)")
	case 1:
		return classFiles[0], nil
	default:
		return "", fmt.Errorf("mehrere Klassenlisten gefunden: %s", strings.Join(classFiles, ", "))
	}
}

// ParseClassFile parses student IDs from a class file.
func ParseClassFile(content []byte) ([]string, error) {
	var students []string
	scanner := bufio.NewScanner(strings.NewReader(string(content)))
	for scanner.Scan() {
		line := scanner.Text()

		// Strip inline comments
		if idx := strings.Index(line, "#"); idx >= 0 {
			line = line[:idx]
		}

		line = strings.TrimSpace(line)
		if line != "" {
			students = append(students, line)
		}
	}

	return students, scanner.Err()
}

// CopyFolderContents copies folder contents, excluding class files and SHARES.md.
func CopyFolderContents(ctx context.Context, storage Storage, src, dst string) error {
	files, err := storage.ListDir(ctx, src)
	if err != nil {
		return err
	}

	for _, f := range files {
		// Skip class files, SHARES.md, and directories
		if IsClassFile(f.Name) || f.Name == "SHARES.md" || f.IsDir {
			continue
		}

		srcPath := filepath.Join(src, f.Name)
		dstPath := filepath.Join(dst, f.Name)

		if err := storage.CopyFile(ctx, srcPath, dstPath); err != nil {
			return err
		}
	}

	return nil
}
