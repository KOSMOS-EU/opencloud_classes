package reva

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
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

// StorageRef combines storage ID and path for resource references.
type StorageRef struct {
	StorageID string // OpenCloud storage ID (includes space)
	Path      string // Path within the space
}

// Storage provides an abstraction for file operations.
// It can use either the local filesystem or the Reva/CS3 API.
type Storage interface {
	// ListDir lists directory contents
	ListDir(ctx context.Context, ref StorageRef) ([]*FileInfo, error)
	// Stat returns file/directory info
	Stat(ctx context.Context, ref StorageRef) (*FileInfo, error)
	// CreateDir creates a directory
	CreateDir(ctx context.Context, ref StorageRef) error
	// ReadFile reads a file's contents
	ReadFile(ctx context.Context, ref StorageRef) ([]byte, error)
	// WriteFile writes content to a file
	WriteFile(ctx context.Context, ref StorageRef, content []byte) error
	// CopyFile copies a file
	CopyFile(ctx context.Context, src, dst StorageRef) error
	// Delete deletes a file or directory
	Delete(ctx context.Context, ref StorageRef) error
	// CreatePublicShare creates a public share link
	CreatePublicShare(ctx context.Context, ref StorageRef, expiresAt time.Time, password string) (*ShareInfo, error)
	// ExchangeOIDCToken exchanges an OIDC token for a Reva token, returns (token, username, error)
	ExchangeOIDCToken(ctx context.Context, oidcToken string) (string, string, error)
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

func (s *LocalStorage) ListDir(ctx context.Context, ref StorageRef) ([]*FileInfo, error) {
	entries, err := os.ReadDir(ref.Path)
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
			Path:    filepath.Join(ref.Path, entry.Name()),
			Name:    entry.Name(),
			IsDir:   entry.IsDir(),
			Size:    uint64(info.Size()),
			ModTime: info.ModTime(),
		})
	}
	return files, nil
}

func (s *LocalStorage) Stat(ctx context.Context, ref StorageRef) (*FileInfo, error) {
	info, err := os.Stat(ref.Path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &FileInfo{
		Path:    ref.Path,
		Name:    info.Name(),
		IsDir:   info.IsDir(),
		Size:    uint64(info.Size()),
		ModTime: info.ModTime(),
	}, nil
}

func (s *LocalStorage) CreateDir(ctx context.Context, ref StorageRef) error {
	return os.MkdirAll(ref.Path, 0755)
}

func (s *LocalStorage) ReadFile(ctx context.Context, ref StorageRef) ([]byte, error) {
	return os.ReadFile(ref.Path)
}

func (s *LocalStorage) WriteFile(ctx context.Context, ref StorageRef, content []byte) error {
	return os.WriteFile(ref.Path, content, 0644)
}

func (s *LocalStorage) CopyFile(ctx context.Context, src, dst StorageRef) error {
	content, err := os.ReadFile(src.Path)
	if err != nil {
		return err
	}
	return os.WriteFile(dst.Path, content, 0644)
}

func (s *LocalStorage) Delete(ctx context.Context, ref StorageRef) error {
	return os.RemoveAll(ref.Path)
}

func (s *LocalStorage) CreatePublicShare(ctx context.Context, ref StorageRef, expiresAt time.Time, password string) (*ShareInfo, error) {
	// Generate mock share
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

func (s *LocalStorage) ExchangeOIDCToken(ctx context.Context, oidcToken string) (string, string, error) {
	// Local storage doesn't need token exchange, return original token
	return oidcToken, "local-user", nil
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

func (s *RevaStorage) ListDir(ctx context.Context, ref StorageRef) ([]*FileInfo, error) {
	return s.client.ListDir(ctx, ref.StorageID, ref.Path)
}

func (s *RevaStorage) Stat(ctx context.Context, ref StorageRef) (*FileInfo, error) {
	return s.client.Stat(ctx, ref.StorageID, ref.Path)
}

func (s *RevaStorage) CreateDir(ctx context.Context, ref StorageRef) error {
	return s.client.CreateDir(ctx, ref.StorageID, ref.Path)
}

func (s *RevaStorage) ReadFile(ctx context.Context, ref StorageRef) ([]byte, error) {
	return s.client.ReadFile(ctx, ref.StorageID, ref.Path)
}

func (s *RevaStorage) WriteFile(ctx context.Context, ref StorageRef, content []byte) error {
	return s.client.WriteFile(ctx, ref.StorageID, ref.Path, content)
}

func (s *RevaStorage) CopyFile(ctx context.Context, src, dst StorageRef) error {
	return s.client.CopyFile(ctx, src.StorageID, src.Path, dst.StorageID, dst.Path)
}

func (s *RevaStorage) Delete(ctx context.Context, ref StorageRef) error {
	return s.client.Delete(ctx, ref.StorageID, ref.Path)
}

func (s *RevaStorage) CreatePublicShare(ctx context.Context, ref StorageRef, expiresAt time.Time, password string) (*ShareInfo, error) {
	return s.client.CreatePublicShare(ctx, ref.StorageID, ref.Path, expiresAt, password)
}

func (s *RevaStorage) ExchangeOIDCToken(ctx context.Context, oidcToken string) (string, string, error) {
	return s.client.ExchangeOIDCToken(ctx, oidcToken)
}

func (s *RevaStorage) Close() error {
	return s.client.Close()
}

// NewStorage creates the appropriate storage backend based on configuration.
func NewStorage(cfg Config, logger zerolog.Logger) (Storage, error) {
	if cfg.GatewayAddr == "" || cfg.GatewayAddr == "local" || cfg.GatewayAddr == "disabled" {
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

// IsClassFile checks if a filename is a class list file (.class extension).
func IsClassFile(name string) bool {
	return strings.HasSuffix(strings.ToLower(name), ".class")
}

// IsSpaceClassFile checks if a filename in .classes/ is a valid class list (.md).
func IsSpaceClassFile(name string) bool {
	return strings.HasSuffix(strings.ToLower(name), ".md")
}

// FindClassFile searches for a valid class file in the given directory.
func FindClassFile(ctx context.Context, storage Storage, ref StorageRef) (string, error) {
	files, err := storage.ListDir(ctx, ref)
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
		return "", fmt.Errorf("keine Klassenliste gefunden (erwartet: *.class Datei)")
	case 1:
		return classFiles[0], nil
	default:
		return "", fmt.Errorf("mehrere Klassenlisten gefunden: %s", strings.Join(classFiles, ", "))
	}
}

// FindSpaceClassFiles searches .classes/ in the space root for .md class list files.
// Returns the list of found filenames (relative to .classes/).
func FindSpaceClassFiles(ctx context.Context, storage Storage, storageID string) ([]string, error) {
	ref := StorageRef{StorageID: storageID, Path: "/.classes"}
	files, err := storage.ListDir(ctx, ref)
	if err != nil {
		return nil, fmt.Errorf("no .classes/ directory in space root: %w", err)
	}

	var classFiles []string
	for _, f := range files {
		if f.IsDir {
			continue
		}
		if IsSpaceClassFile(f.Name) {
			classFiles = append(classFiles, f.Name)
		}
	}
	return classFiles, nil
}

// FolderScanResult contains all relevant files found in a single folder scan.
type FolderScanResult struct {
	ClassFile      string   // The class list filename
	ClassFilePath  string   // Full path to the class file (for reading)
	ClassFromSpace bool     // true if class file comes from .classes/ in space root
	QuizFiles      []string // All .quiz files
	RendererFiles  []string // All .quizx files
}

// ScanFolder scans a folder once and returns CLASS file, quiz files, and renderer files.
// If no .class file is found in the folder, it falls back to .classes/*.md in the space root.
func ScanFolder(ctx context.Context, storage Storage, ref StorageRef) (*FolderScanResult, error) {
	files, err := storage.ListDir(ctx, ref)
	if err != nil {
		return nil, fmt.Errorf("failed to read directory: %w", err)
	}

	result := &FolderScanResult{}
	var classFiles []string

	for _, f := range files {
		if f.IsDir {
			continue
		}
		name := f.Name
		nameLower := strings.ToLower(name)

		// Check for class file
		if IsClassFile(name) {
			classFiles = append(classFiles, name)
		}

		// Check for quiz files
		if strings.HasSuffix(nameLower, ".quiz") {
			result.QuizFiles = append(result.QuizFiles, name)
		}

		// Check for renderer files
		if strings.HasSuffix(nameLower, ".quizx") {
			result.RendererFiles = append(result.RendererFiles, name)
		}
	}

	// Validate class file — local folder first
	switch len(classFiles) {
	case 0:
		// Fallback: search .classes/ in space root
		spaceClassFiles, err := FindSpaceClassFiles(ctx, storage, ref.StorageID)
		if err != nil || len(spaceClassFiles) == 0 {
			return nil, fmt.Errorf("keine Klassenliste gefunden (weder *.class im Ordner noch .classes/*.md im Space)")
		}
		if len(spaceClassFiles) == 1 {
			result.ClassFile = spaceClassFiles[0]
			result.ClassFilePath = filepath.Join("/.classes", spaceClassFiles[0])
			result.ClassFromSpace = true
		} else {
			// Multiple space class files — use the first one for now
			// TODO: let the user choose in the dialog
			result.ClassFile = spaceClassFiles[0]
			result.ClassFilePath = filepath.Join("/.classes", spaceClassFiles[0])
			result.ClassFromSpace = true
		}
	case 1:
		result.ClassFile = classFiles[0]
		result.ClassFilePath = filepath.Join(ref.Path, classFiles[0])
		result.ClassFromSpace = false
	default:
		return nil, fmt.Errorf("mehrere Klassenlisten gefunden: %s", strings.Join(classFiles, ", "))
	}

	return result, nil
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

// IsQuizFile checks if a filename is a quiz definition file (.quiz).
func IsQuizFile(name string) bool {
	return strings.HasSuffix(strings.ToLower(name), ".quiz")
}

// IsQuizRendererFile checks if a filename is a quiz renderer file (.quizx).
func IsQuizRendererFile(name string) bool {
	return strings.HasSuffix(strings.ToLower(name), ".quizx")
}

// ShouldExcludeFromShare checks if a file should be excluded from student shares.
func ShouldExcludeFromShare(name string) bool {
	return IsClassFile(name) ||
		name == "SHARES.md" ||
		IsQuizFile(name) ||
		IsQuizRendererFile(name)
}

// CopyFolderContents copies folder contents, excluding class files, SHARES.md, and quiz files.
func CopyFolderContents(ctx context.Context, storage Storage, src, dst StorageRef) error {
	files, err := storage.ListDir(ctx, src)
	if err != nil {
		return err
	}

	for _, f := range files {
		// Skip excluded files and directories
		if ShouldExcludeFromShare(f.Name) || f.IsDir {
			continue
		}

		srcFile := StorageRef{StorageID: src.StorageID, Path: filepath.Join(src.Path, f.Name)}
		dstFile := StorageRef{StorageID: dst.StorageID, Path: filepath.Join(dst.Path, f.Name)}

		if err := storage.CopyFile(ctx, srcFile, dstFile); err != nil {
			return err
		}
	}

	return nil
}
