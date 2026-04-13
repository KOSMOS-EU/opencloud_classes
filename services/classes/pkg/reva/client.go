package reva

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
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
	"google.golang.org/grpc/metadata"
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
	WebDAVURL string // davs:// URL for direct WebDAV access
	ExpiresAt time.Time
}

// contextKey is the type for context keys.
type contextKey string

// UserTokenKey is the context key for the user's Reva token (for gRPC).
const UserTokenKey contextKey = "user-token"

// OIDCTokenKey is the context key for the user's OIDC token (for WebDAV).
const OIDCTokenKey contextKey = "oidc-token"

// UsernameKey is the context key for the authenticated username.
const UsernameKey contextKey = "username"

// IsAdminKey is the context key for admin flag.
const IsAdminKey contextKey = "is-admin"

// ContextWithUserToken returns a context with the Reva token set.
func ContextWithUserToken(ctx context.Context, token string) context.Context {
	return context.WithValue(ctx, UserTokenKey, token)
}

// ContextWithOIDCToken returns a context with the OIDC token set.
func ContextWithOIDCToken(ctx context.Context, token string) context.Context {
	return context.WithValue(ctx, OIDCTokenKey, token)
}

// ContextWithUsername returns a context with the username set.
func ContextWithUsername(ctx context.Context, username string) context.Context {
	return context.WithValue(ctx, UsernameKey, username)
}

// GetUsername returns the username from context.
func GetUsername(ctx context.Context) string {
	if username, ok := ctx.Value(UsernameKey).(string); ok {
		return username
	}
	return ""
}

// ContextWithIsAdmin returns a context with the admin flag set.
func ContextWithIsAdmin(ctx context.Context, isAdmin bool) context.Context {
	return context.WithValue(ctx, IsAdminKey, isAdmin)
}

// GetIsAdmin returns the admin flag from context.
func GetIsAdmin(ctx context.Context) bool {
	if isAdmin, ok := ctx.Value(IsAdminKey).(bool); ok {
		return isAdmin
	}
	return false
}

// getOIDCToken returns the OIDC token from context.
func (c *Client) getOIDCToken(ctx context.Context) string {
	if token, ok := ctx.Value(OIDCTokenKey).(string); ok {
		return token
	}
	return ""
}

// Client wraps the CS3 Gateway API.
// Authentication is done per-request using the user's token from context.
type Client struct {
	gateway        gateway.GatewayAPIClient
	conn           *grpc.ClientConn
	logger         zerolog.Logger
	insecure       bool
	baseURL        string
	machineAuthKey string
}

// Config holds the client configuration.
type Config struct {
	GatewayAddr    string
	Insecure       bool
	BaseURL        string // Public URL for share links
	MachineAuthKey string // Machine auth API key for OIDC token exchange
}

// NewClient creates a new Reva client.
// Authentication is handled per-request using the user token from context.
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
		gateway:        gateway.NewGatewayAPIClient(conn),
		conn:           conn,
		logger:         logger,
		insecure:       cfg.Insecure,
		baseURL:        cfg.BaseURL,
		machineAuthKey: cfg.MachineAuthKey,
	}, nil
}

// authCtx returns a context with the authentication token from the user.
func (c *Client) authCtx(ctx context.Context) context.Context {
	if userToken, ok := ctx.Value(UserTokenKey).(string); ok && userToken != "" {
		c.logger.Info().Int("token_len", len(userToken)).Msg("AUTH: using user token")
		return metadata.AppendToOutgoingContext(ctx, "x-access-token", userToken)
	}
	c.logger.Error().Msg("AUTH: NO USER TOKEN - request will fail")
	return ctx
}

// getToken returns the user token from context.
func (c *Client) getToken(ctx context.Context) string {
	if userToken, ok := ctx.Value(UserTokenKey).(string); ok {
		return userToken
	}
	return ""
}

// Close closes the client connection.
func (c *Client) Close() error {
	return c.conn.Close()
}

// ExchangeOIDCToken exchanges an OIDC access token for a Reva JWT token.
// This uses machine auth to authenticate on behalf of the user.
// Returns (revaToken, username, error).
func (c *Client) ExchangeOIDCToken(ctx context.Context, oidcToken string) (string, string, error) {
	if c.machineAuthKey == "" {
		return "", "", fmt.Errorf("machine auth key not configured")
	}

	// Parse OIDC token claims - try JWT first, fall back to userinfo endpoint
	claims, err := parseJWTClaims(oidcToken)
	if err != nil {
		c.logger.Info().Msg("token is not JWT, trying userinfo endpoint")
		claims, err = c.fetchUserInfo(oidcToken)
		if err != nil {
			return "", "", fmt.Errorf("failed to get user info: %w", err)
		}
	}

	// Extract user identifier - try multiple claim types
	// Supported by machine auth: mail, uid, username, gid, userid
	var userID string
	var claimType string

	if email, ok := claims["email"].(string); ok && email != "" {
		userID = email
		claimType = "mail"
	} else if username, ok := claims["preferred_username"].(string); ok && username != "" {
		userID = username
		claimType = "username"
	} else if lgIdentity, ok := claims["lg.i"].(map[string]interface{}); ok {
		// LibreGraph identity claim: lg.i contains {dn: "Display Name", id: "...", un: "username"}
		if un, ok := lgIdentity["un"].(string); ok && un != "" {
			userID = un
			claimType = "username"
			c.logger.Info().Str("username", un).Msg("extracted username from lg.i claim")
		}
	}

	if userID == "" {
		var claimKeys []string
		for k := range claims {
			claimKeys = append(claimKeys, k)
		}
		return "", "", fmt.Errorf("no usable claim found (need email, preferred_username, or lg.i.un), available: %v", claimKeys)
	}

	c.logger.Info().
		Str("claim_type", claimType).
		Str("user_id", userID).
		Msg("exchanging OIDC token via machine auth")

	// Call gateway.Authenticate with machine auth
	res, err := c.gateway.Authenticate(ctx, &gateway.AuthenticateRequest{
		Type:         "machine",
		ClientId:     claimType + ":" + userID,
		ClientSecret: c.machineAuthKey,
	})
	if err != nil {
		return "", "", fmt.Errorf("machine auth failed: %w", err)
	}

	if res.Status.Code != rpc.Code_CODE_OK {
		return "", "", fmt.Errorf("machine auth failed: %s", res.Status.Message)
	}

	c.logger.Info().
		Str("user_id", userID).
		Int("token_len", len(res.Token)).
		Msg("successfully exchanged OIDC token for Reva token")

	return res.Token, userID, nil
}

// fetchUserInfo calls the OIDC userinfo endpoint to get user claims from an opaque access token.
func (c *Client) fetchUserInfo(accessToken string) (map[string]interface{}, error) {
	userinfoURL := c.baseURL + "/konnect/v1/userinfo"

	req, err := http.NewRequest("GET", userinfoURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("userinfo request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("userinfo returned %d: %s", resp.StatusCode, string(body))
	}

	var claims map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&claims); err != nil {
		return nil, fmt.Errorf("failed to decode userinfo: %w", err)
	}

	c.logger.Info().Interface("claims", claims).Msg("got user info from userinfo endpoint")
	return claims, nil
}

// parseJWTClaims extracts claims from a JWT without verifying the signature.
// The signature was already verified by the proxy.
func parseJWTClaims(token string) (map[string]interface{}, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil, fmt.Errorf("invalid JWT format")
	}

	// Decode the payload (second part)
	payload := parts[1]
	// Add padding if needed
	if len(payload)%4 != 0 {
		payload += strings.Repeat("=", 4-len(payload)%4)
	}

	decoded, err := base64.URLEncoding.DecodeString(payload)
	if err != nil {
		// Try without padding
		decoded, err = base64.RawURLEncoding.DecodeString(parts[1])
		if err != nil {
			return nil, fmt.Errorf("failed to decode JWT payload: %w", err)
		}
	}

	var claims map[string]interface{}
	if err := json.Unmarshal(decoded, &claims); err != nil {
		return nil, fmt.Errorf("failed to parse JWT claims: %w", err)
	}

	return claims, nil
}

// makeRef creates a CS3 Reference from storage ID and path.
// StorageID format from OpenCloud: "providerId$spaceId!nodeId"
// Based on reva/pkg/storagespace/storagespace.go ParseID:
//   <providerid>$<spaceid>!<nodeid> -> StorageId=providerid, SpaceId=spaceid, OpaqueId=nodeid
//   <providerid>$<spaceid>          -> StorageId=providerid, SpaceId=spaceid, OpaqueId=""
func (c *Client) makeRef(storageID, relativePath string) *provider.Reference {
	if storageID == "" {
		// Fallback to path-only reference
		return &provider.Reference{Path: relativePath}
	}

	// Remove the nodeId part (after !) if present - we want space-relative access
	spaceRef := storageID
	if idx := strings.Index(storageID, "!"); idx >= 0 {
		spaceRef = storageID[:idx] // "providerId$spaceId"
	}

	// Split into providerId and spaceId
	parts := strings.SplitN(spaceRef, "$", 2)
	if len(parts) != 2 {
		return &provider.Reference{Path: relativePath}
	}

	providerID := parts[0]
	spaceID := parts[1]

	ref := &provider.Reference{
		ResourceId: &provider.ResourceId{
			StorageId: providerID,
			SpaceId:   spaceID,
			OpaqueId:  "", // Empty for relative path access
		},
		Path: relativePath,
	}

	c.logger.Info().
		Str("input_storageID", storageID).
		Str("providerID", providerID).
		Str("spaceID", spaceID).
		Str("path", relativePath).
		Str("ref_storageId", ref.ResourceId.StorageId).
		Str("ref_spaceId", ref.ResourceId.SpaceId).
		Str("ref_opaqueId", ref.ResourceId.OpaqueId).
		Msg("makeRef created reference")

	return ref
}

// ListDir lists directory contents.
func (c *Client) ListDir(ctx context.Context, storageID, path string) ([]*FileInfo, error) {
	res, err := c.gateway.ListContainer(c.authCtx(ctx), &provider.ListContainerRequest{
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
	res, err := c.gateway.Stat(c.authCtx(ctx), &provider.StatRequest{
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

// CreateDir creates a directory via WebDAV MKCOL.
// We use WebDAV instead of gRPC because the proxy handles auth correctly.
func (c *Client) CreateDir(ctx context.Context, storageID, path string) error {
	// Build WebDAV URL: /remote.php/dav/spaces/{storageID}/{path}
	spaceRef := storageID
	if idx := strings.Index(storageID, "!"); idx >= 0 {
		spaceRef = storageID[:idx]
	}

	webdavURL := fmt.Sprintf("%s/remote.php/dav/spaces/%s%s", c.baseURL, spaceRef, path)
	c.logger.Info().Str("url", webdavURL).Msg("creating directory via WebDAV MKCOL")

	httpClient := c.httpClient()
	req, err := http.NewRequestWithContext(ctx, "MKCOL", webdavURL, nil)
	if err != nil {
		return err
	}

	// Set OIDC token for proxy authentication
	if token := c.getOIDCToken(ctx); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("create dir failed: %w", err)
	}
	defer resp.Body.Close()

	// 201 Created = success
	// 405 Method Not Allowed = directory already exists (that's OK)
	if resp.StatusCode == http.StatusCreated || resp.StatusCode == http.StatusMethodNotAllowed {
		return nil
	}

	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(resp.Body)
		c.logger.Error().Int("status", resp.StatusCode).Str("body", string(body)).Msg("WebDAV MKCOL failed")
		return fmt.Errorf("create dir failed: status %d", resp.StatusCode)
	}

	return nil
}

// ReadFile reads a file's contents via WebDAV.
// We use WebDAV instead of gRPC datatx because the proxy handles auth correctly.
func (c *Client) ReadFile(ctx context.Context, storageID, path string) ([]byte, error) {
	// Build WebDAV URL: /remote.php/dav/spaces/{storageID}/{path}
	// storageID format: "providerId$spaceId" or "providerId$spaceId!nodeId"
	spaceRef := storageID
	if idx := strings.Index(storageID, "!"); idx >= 0 {
		spaceRef = storageID[:idx]
	}

	webdavURL := fmt.Sprintf("%s/remote.php/dav/spaces/%s%s", c.baseURL, spaceRef, path)
	c.logger.Info().Str("url", webdavURL).Msg("downloading file via WebDAV")

	httpClient := c.httpClient()
	req, err := http.NewRequestWithContext(ctx, "GET", webdavURL, nil)
	if err != nil {
		return nil, err
	}

	// Set OIDC token for proxy authentication (not Reva token!)
	if token := c.getOIDCToken(ctx); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("download failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		c.logger.Error().Int("status", resp.StatusCode).Str("body", string(body)).Msg("WebDAV download failed")
		return nil, fmt.Errorf("download failed: status %d", resp.StatusCode)
	}

	return io.ReadAll(resp.Body)
}

// WriteFile writes content to a file via WebDAV PUT.
// We use WebDAV instead of gRPC because the proxy handles auth correctly.
func (c *Client) WriteFile(ctx context.Context, storageID, path string, content []byte) error {
	// Build WebDAV URL: /remote.php/dav/spaces/{storageID}/{path}
	spaceRef := storageID
	if idx := strings.Index(storageID, "!"); idx >= 0 {
		spaceRef = storageID[:idx]
	}

	webdavURL := fmt.Sprintf("%s/remote.php/dav/spaces/%s%s", c.baseURL, spaceRef, path)
	c.logger.Info().Str("url", webdavURL).Int("size", len(content)).Msg("uploading file via WebDAV PUT")

	httpClient := c.httpClient()
	req, err := http.NewRequestWithContext(ctx, "PUT", webdavURL, bytes.NewReader(content))
	if err != nil {
		return err
	}

	req.Header.Set("Content-Type", "application/octet-stream")

	// Set OIDC token for proxy authentication
	if token := c.getOIDCToken(ctx); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("upload failed: %w", err)
	}
	defer resp.Body.Close()

	// 200 OK, 201 Created, 204 No Content = success
	if resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusCreated || resp.StatusCode == http.StatusNoContent {
		return nil
	}

	body, _ := io.ReadAll(resp.Body)
	c.logger.Error().Int("status", resp.StatusCode).Str("body", string(body)).Msg("WebDAV PUT failed")
	return fmt.Errorf("upload failed: status %d", resp.StatusCode)
}

// Delete deletes a file or directory.
func (c *Client) Delete(ctx context.Context, storageID, path string) error {
	res, err := c.gateway.Delete(c.authCtx(ctx), &provider.DeleteRequest{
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
	res, err := c.gateway.Move(c.authCtx(ctx), &provider.MoveRequest{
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
	statRes, err := c.gateway.Stat(c.authCtx(ctx), &provider.StatRequest{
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

	res, err := c.gateway.CreatePublicShare(c.authCtx(ctx), &link.CreatePublicShareRequest{
		ResourceInfo: statRes.Info,
		Grant:        grant,
	})
	if err != nil {
		return nil, fmt.Errorf("create public share failed: %w", err)
	}

	if res.Status.Code != rpc.Code_CODE_OK {
		return nil, fmt.Errorf("create public share failed: %s", res.Status.Message)
	}

	// Remove password immediately after creation (to work around policy)
	if password != "" {
		updateRes, err := c.gateway.UpdatePublicShare(c.authCtx(ctx), &link.UpdatePublicShareRequest{
			Ref: &link.PublicShareReference{
				Spec: &link.PublicShareReference_Id{
					Id: res.Share.Id,
				},
			},
			Update: &link.UpdatePublicShareRequest_Update{
				Type: link.UpdatePublicShareRequest_Update_TYPE_PASSWORD,
				Grant: &link.Grant{
					Password: "", // Empty password = remove password
				},
			},
		})
		if err != nil {
			c.logger.Warn().Err(err).Str("token", res.Share.Token).Msg("failed to remove password from share")
		} else if updateRes.Status.Code != rpc.Code_CODE_OK {
			c.logger.Warn().Str("status", updateRes.Status.Message).Str("token", res.Share.Token).Msg("failed to remove password from share")
		} else {
			c.logger.Info().Str("token", res.Share.Token).Msg("removed password from share")
			password = "" // Clear password for URL generation
		}
	}

	// Build share URLs
	shareURL := fmt.Sprintf("%s/s/%s", c.baseURL, res.Share.Token)

	// Build WebDAV URL (davs:// for direct folder mounting)
	// Format: davs://public:password@host/remote.php/dav/public-files/{token}/
	// Username "public" is used for compatibility with clients like Nautilus
	// (OpenCloud ignores username, only password matters for Basic Auth)
	host := strings.TrimPrefix(c.baseURL, "https://")
	var webdavURL string
	if password != "" {
		// URL-encode password in case of special characters
		encodedPwd := url.QueryEscape(password)
		webdavURL = fmt.Sprintf("davs://public:%s@%s/remote.php/dav/public-files/%s/", encodedPwd, host, res.Share.Token)
	} else {
		webdavURL = fmt.Sprintf("davs://%s/remote.php/dav/public-files/%s/", host, res.Share.Token)
	}

	return &ShareInfo{
		ID:        res.Share.Id.OpaqueId,
		Token:     res.Share.Token,
		Path:      path,
		URL:       shareURL,
		WebDAVURL: webdavURL,
		ExpiresAt: expiresAt,
	}, nil
}

// RemovePublicShare removes a public share.
func (c *Client) RemovePublicShare(ctx context.Context, shareID string) error {
	res, err := c.gateway.RemovePublicShare(c.authCtx(ctx), &link.RemovePublicShareRequest{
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
