package reva

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	gateway "github.com/cs3org/go-cs3apis/cs3/gateway/v1beta1"
	link "github.com/cs3org/go-cs3apis/cs3/sharing/link/v1beta1"
	provider "github.com/cs3org/go-cs3apis/cs3/storage/provider/v1beta1"
	rpc "github.com/cs3org/go-cs3apis/cs3/rpc/v1beta1"
	types "github.com/cs3org/go-cs3apis/cs3/types/v1beta1"
	"github.com/rs/zerolog"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// FileInfo represents a file or directory.
type FileInfo struct {
	Path     string
	Name     string
	IsDir    bool
	Size     uint64
	MimeType string
	ModTime  time.Time
}

// ShareInfo represents a public share.
type ShareInfo struct {
	ID        string
	Token     string
	Path      string
	URL       string
	ExpiresAt time.Time
}

// Client wraps the CS3 Gateway API.
type Client struct {
	gateway  gateway.GatewayAPIClient
	conn     *grpc.ClientConn
	logger   zerolog.Logger
	token    string
	insecure bool
	baseURL  string
}

// Config holds the client configuration.
type Config struct {
	GatewayAddr string
	Insecure    bool
	BaseURL     string // Public URL for share links
}

// NewClient creates a new Reva client.
func NewClient(cfg Config, logger zerolog.Logger) (*Client, error) {
	opts := []grpc.DialOption{}

	if cfg.Insecure {
		opts = append(opts, grpc.WithTransportCredentials(insecure.NewCredentials()))
	}

	conn, err := grpc.NewClient(cfg.GatewayAddr, opts...)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to gateway: %w", err)
	}

	return &Client{
		gateway:  gateway.NewGatewayAPIClient(conn),
		conn:     conn,
		logger:   logger,
		insecure: cfg.Insecure,
		baseURL:  cfg.BaseURL,
	}, nil
}

// Close closes the client connection.
func (c *Client) Close() error {
	return c.conn.Close()
}

// Authenticate authenticates with the gateway.
func (c *Client) Authenticate(ctx context.Context, clientID, clientSecret string) error {
	res, err := c.gateway.Authenticate(ctx, &gateway.AuthenticateRequest{
		Type:         "basic",
		ClientId:     clientID,
		ClientSecret: clientSecret,
	})
	if err != nil {
		return fmt.Errorf("authentication failed: %w", err)
	}

	if res.Status.Code != rpc.Code_CODE_OK {
		return fmt.Errorf("authentication failed: %s", res.Status.Message)
	}

	c.token = res.Token
	return nil
}

// makeRef creates a CS3 Reference from storage ID and path.
// StorageID format: "providerId$spaceId" or "providerId$spaceId!nodeId"
func (c *Client) makeRef(storageID, path string) *provider.Reference {
	if storageID == "" {
		// Fallback to path-only reference
		return &provider.Reference{Path: path}
	}

	// Parse storageID: "providerId$spaceId" or "providerId$spaceId!nodeId"
	// For space-relative paths, we use ResourceId with the space
	parts := strings.SplitN(storageID, "$", 2)
	if len(parts) != 2 {
		return &provider.Reference{Path: path}
	}

	providerID := parts[0]
	spaceAndNode := parts[1]

	// Remove node ID if present (after !)
	spaceID := spaceAndNode
	if idx := strings.Index(spaceAndNode, "!"); idx >= 0 {
		spaceID = spaceAndNode[:idx]
	}

	return &provider.Reference{
		ResourceId: &provider.ResourceId{
			StorageId: providerID,
			SpaceId:   spaceID,
		},
		Path: path,
	}
}

// ListDir lists directory contents.
func (c *Client) ListDir(ctx context.Context, storageID, path string) ([]*FileInfo, error) {
	res, err := c.gateway.ListContainer(ctx, &provider.ListContainerRequest{
		Ref: c.makeRef(storageID, path),
	})
	if err != nil {
		return nil, fmt.Errorf("list container failed: %w", err)
	}

	if res.Status.Code != rpc.Code_CODE_OK {
		return nil, fmt.Errorf("list container failed: %s", res.Status.Message)
	}

	var files []*FileInfo
	for _, info := range res.Infos {
		files = append(files, &FileInfo{
			Path:     info.Path,
			Name:     info.Name,
			IsDir:    info.Type == provider.ResourceType_RESOURCE_TYPE_CONTAINER,
			Size:     info.Size,
			MimeType: info.MimeType,
			ModTime:  time.Unix(int64(info.Mtime.Seconds), 0),
		})
	}

	return files, nil
}

// Stat returns file/directory info.
func (c *Client) Stat(ctx context.Context, storageID, path string) (*FileInfo, error) {
	res, err := c.gateway.Stat(ctx, &provider.StatRequest{
		Ref: c.makeRef(storageID, path),
	})
	if err != nil {
		return nil, fmt.Errorf("stat failed: %w", err)
	}

	if res.Status.Code == rpc.Code_CODE_NOT_FOUND {
		return nil, nil
	}

	if res.Status.Code != rpc.Code_CODE_OK {
		return nil, fmt.Errorf("stat failed: %s", res.Status.Message)
	}

	return &FileInfo{
		Path:     res.Info.Path,
		Name:     res.Info.Name,
		IsDir:    res.Info.Type == provider.ResourceType_RESOURCE_TYPE_CONTAINER,
		Size:     res.Info.Size,
		MimeType: res.Info.MimeType,
		ModTime:  time.Unix(int64(res.Info.Mtime.Seconds), 0),
	}, nil
}

// CreateDir creates a directory.
func (c *Client) CreateDir(ctx context.Context, storageID, path string) error {
	res, err := c.gateway.CreateContainer(ctx, &provider.CreateContainerRequest{
		Ref: c.makeRef(storageID, path),
	})
	if err != nil {
		return fmt.Errorf("create container failed: %w", err)
	}

	if res.Status.Code != rpc.Code_CODE_OK {
		return fmt.Errorf("create container failed: %s", res.Status.Message)
	}

	return nil
}

// ReadFile reads a file's contents.
func (c *Client) ReadFile(ctx context.Context, storageID, path string) ([]byte, error) {
	// Initiate download
	res, err := c.gateway.InitiateFileDownload(ctx, &provider.InitiateFileDownloadRequest{
		Ref: c.makeRef(storageID, path),
	})
	if err != nil {
		return nil, fmt.Errorf("initiate download failed: %w", err)
	}

	if res.Status.Code != rpc.Code_CODE_OK {
		return nil, fmt.Errorf("initiate download failed: %s", res.Status.Message)
	}

	// Find simple protocol
	var downloadURL string
	for _, proto := range res.Protocols {
		if proto.Protocol == "simple" {
			downloadURL = proto.DownloadEndpoint
			break
		}
	}

	if downloadURL == "" {
		return nil, fmt.Errorf("no simple download protocol available")
	}

	// Download the file
	httpClient := c.httpClient()
	req, err := http.NewRequestWithContext(ctx, "GET", downloadURL, nil)
	if err != nil {
		return nil, err
	}

	if c.token != "" {
		req.Header.Set("X-Access-Token", c.token)
	}

	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("download failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download failed: status %d", resp.StatusCode)
	}

	return io.ReadAll(resp.Body)
}

// WriteFile writes content to a file.
func (c *Client) WriteFile(ctx context.Context, storageID, path string, content []byte) error {
	// Initiate upload
	res, err := c.gateway.InitiateFileUpload(ctx, &provider.InitiateFileUploadRequest{
		Ref: c.makeRef(storageID, path),
	})
	if err != nil {
		return fmt.Errorf("initiate upload failed: %w", err)
	}

	if res.Status.Code != rpc.Code_CODE_OK {
		return fmt.Errorf("initiate upload failed: %s", res.Status.Message)
	}

	// Find simple protocol
	var uploadURL string
	for _, proto := range res.Protocols {
		if proto.Protocol == "simple" {
			uploadURL = proto.UploadEndpoint
			break
		}
	}

	if uploadURL == "" {
		return fmt.Errorf("no simple upload protocol available")
	}

	// Upload the file
	httpClient := c.httpClient()
	req, err := http.NewRequestWithContext(ctx, "PUT", uploadURL, strings.NewReader(string(content)))
	if err != nil {
		return err
	}

	req.Header.Set("Content-Type", "application/octet-stream")
	if c.token != "" {
		req.Header.Set("X-Access-Token", c.token)
	}

	resp, err := httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("upload failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return fmt.Errorf("upload failed: status %d", resp.StatusCode)
	}

	return nil
}

// Delete deletes a file or directory.
func (c *Client) Delete(ctx context.Context, storageID, path string) error {
	res, err := c.gateway.Delete(ctx, &provider.DeleteRequest{
		Ref: c.makeRef(storageID, path),
	})
	if err != nil {
		return fmt.Errorf("delete failed: %w", err)
	}

	if res.Status.Code != rpc.Code_CODE_OK {
		return fmt.Errorf("delete failed: %s", res.Status.Message)
	}

	return nil
}

// Move moves a file or directory.
func (c *Client) Move(ctx context.Context, srcStorageID, srcPath, dstStorageID, dstPath string) error {
	res, err := c.gateway.Move(ctx, &provider.MoveRequest{
		Source:      c.makeRef(srcStorageID, srcPath),
		Destination: c.makeRef(dstStorageID, dstPath),
	})
	if err != nil {
		return fmt.Errorf("move failed: %w", err)
	}

	if res.Status.Code != rpc.Code_CODE_OK {
		return fmt.Errorf("move failed: %s", res.Status.Message)
	}

	return nil
}

// CopyFile copies a single file (read + write).
func (c *Client) CopyFile(ctx context.Context, srcStorageID, srcPath, dstStorageID, dstPath string) error {
	content, err := c.ReadFile(ctx, srcStorageID, srcPath)
	if err != nil {
		return fmt.Errorf("failed to read source: %w", err)
	}

	return c.WriteFile(ctx, dstStorageID, dstPath, content)
}

// CreatePublicShare creates a public share link.
func (c *Client) CreatePublicShare(ctx context.Context, storageID, path string, expiresAt time.Time, password string) (*ShareInfo, error) {
	// First, get resource info
	statRes, err := c.gateway.Stat(ctx, &provider.StatRequest{
		Ref: c.makeRef(storageID, path),
	})
	if err != nil {
		return nil, fmt.Errorf("stat failed: %w", err)
	}

	if statRes.Status.Code != rpc.Code_CODE_OK {
		return nil, fmt.Errorf("stat failed: %s", statRes.Status.Message)
	}

	// Create the share
	grant := &link.Grant{
		Expiration: &types.Timestamp{
			Seconds: uint64(expiresAt.Unix()),
		},
		Permissions: &link.PublicSharePermissions{
			Permissions: &provider.ResourcePermissions{
				GetPath:              true,
				GetQuota:             true,
				InitiateFileDownload: true,
				InitiateFileUpload:   true,
				ListContainer:        true,
				ListGrants:           true,
				Stat:                 true,
			},
		},
	}

	if password != "" {
		grant.Password = password
	}

	res, err := c.gateway.CreatePublicShare(ctx, &link.CreatePublicShareRequest{
		ResourceInfo: statRes.Info,
		Grant:        grant,
	})
	if err != nil {
		return nil, fmt.Errorf("create public share failed: %w", err)
	}

	if res.Status.Code != rpc.Code_CODE_OK {
		return nil, fmt.Errorf("create public share failed: %s", res.Status.Message)
	}

	// Build share URL
	shareURL := fmt.Sprintf("%s/s/%s", c.baseURL, res.Share.Token)

	return &ShareInfo{
		ID:        res.Share.Id.OpaqueId,
		Token:     res.Share.Token,
		Path:      path,
		URL:       shareURL,
		ExpiresAt: expiresAt,
	}, nil
}

// RemovePublicShare removes a public share.
func (c *Client) RemovePublicShare(ctx context.Context, shareID string) error {
	res, err := c.gateway.RemovePublicShare(ctx, &link.RemovePublicShareRequest{
		Ref: &link.PublicShareReference{
			Spec: &link.PublicShareReference_Id{
				Id: &link.PublicShareId{
					OpaqueId: shareID,
				},
			},
		},
	})
	if err != nil {
		return fmt.Errorf("remove public share failed: %w", err)
	}

	if res.Status.Code != rpc.Code_CODE_OK {
		return fmt.Errorf("remove public share failed: %s", res.Status.Message)
	}

	return nil
}

func (c *Client) httpClient() *http.Client {
	transport := &http.Transport{}
	if c.insecure {
		transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true}
	}
	return &http.Client{
		Transport: transport,
		Timeout:   30 * time.Second,
	}
}
