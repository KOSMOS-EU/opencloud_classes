package server

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"path/filepath"
	"time"

	gateway "github.com/cs3org/go-cs3apis/cs3/gateway/v1beta1"
	link "github.com/cs3org/go-cs3apis/cs3/sharing/link/v1beta1"
	provider "github.com/cs3org/go-cs3apis/cs3/storage/provider/v1beta1"
	rpc "github.com/cs3org/go-cs3apis/cs3/rpc/v1beta1"
	types "github.com/cs3org/go-cs3apis/cs3/types/v1beta1"
	"github.com/rs/zerolog"

	"github.com/opencloud-eu/opencloud-classes/mock-reva/pkg/storage"
)

// GatewayServer implements the CS3 Gateway API.
type GatewayServer struct {
	gateway.UnimplementedGatewayAPIServer
	storage *storage.MemoryStorage
	logger  zerolog.Logger
	baseURL string
}

// NewGatewayServer creates a new gateway server.
func NewGatewayServer(store *storage.MemoryStorage, logger zerolog.Logger, baseURL string) *GatewayServer {
	return &GatewayServer{
		storage: store,
		logger:  logger,
		baseURL: baseURL,
	}
}

// Authenticate mocks authentication.
func (s *GatewayServer) Authenticate(ctx context.Context, req *gateway.AuthenticateRequest) (*gateway.AuthenticateResponse, error) {
	s.logger.Debug().Str("user", req.ClientId).Msg("Authenticate")

	return &gateway.AuthenticateResponse{
		Status: &rpc.Status{Code: rpc.Code_CODE_OK},
		Token:  "mock-token-" + req.ClientId,
	}, nil
}

// CreateContainer creates a directory.
func (s *GatewayServer) CreateContainer(ctx context.Context, req *provider.CreateContainerRequest) (*provider.CreateContainerResponse, error) {
	path := req.Ref.Path
	s.logger.Debug().Str("path", path).Msg("CreateContainer")

	if err := s.storage.CreateDir(path); err != nil {
		return &provider.CreateContainerResponse{
			Status: &rpc.Status{
				Code:    rpc.Code_CODE_INTERNAL,
				Message: err.Error(),
			},
		}, nil
	}

	return &provider.CreateContainerResponse{
		Status: &rpc.Status{Code: rpc.Code_CODE_OK},
	}, nil
}

// ListContainer lists directory contents.
func (s *GatewayServer) ListContainer(ctx context.Context, req *provider.ListContainerRequest) (*provider.ListContainerResponse, error) {
	path := req.Ref.Path
	s.logger.Debug().Str("path", path).Msg("ListContainer")

	files, err := s.storage.ListDir(path)
	if err != nil {
		return &provider.ListContainerResponse{
			Status: &rpc.Status{
				Code:    rpc.Code_CODE_NOT_FOUND,
				Message: err.Error(),
			},
		}, nil
	}

	var infos []*provider.ResourceInfo
	for _, f := range files {
		rtype := provider.ResourceType_RESOURCE_TYPE_FILE
		if f.IsDir {
			rtype = provider.ResourceType_RESOURCE_TYPE_CONTAINER
		}

		infos = append(infos, &provider.ResourceInfo{
			Type: rtype,
			Path: f.Path,
			Id: &provider.ResourceId{
				StorageId: "mock",
				OpaqueId:  f.Path,
			},
			Size:     f.Size,
			MimeType: f.MimeType,
			Mtime: &types.Timestamp{
				Seconds: uint64(f.ModTime.Unix()),
			},
		})
	}

	return &provider.ListContainerResponse{
		Status: &rpc.Status{Code: rpc.Code_CODE_OK},
		Infos:  infos,
	}, nil
}

// Stat returns file/directory info.
func (s *GatewayServer) Stat(ctx context.Context, req *provider.StatRequest) (*provider.StatResponse, error) {
	path := req.Ref.Path
	s.logger.Debug().Str("path", path).Msg("Stat")

	f, err := s.storage.Stat(path)
	if err != nil {
		return &provider.StatResponse{
			Status: &rpc.Status{
				Code:    rpc.Code_CODE_NOT_FOUND,
				Message: err.Error(),
			},
		}, nil
	}

	rtype := provider.ResourceType_RESOURCE_TYPE_FILE
	if f.IsDir {
		rtype = provider.ResourceType_RESOURCE_TYPE_CONTAINER
	}

	return &provider.StatResponse{
		Status: &rpc.Status{Code: rpc.Code_CODE_OK},
		Info: &provider.ResourceInfo{
			Type: rtype,
			Path: f.Path,
			Id: &provider.ResourceId{
				StorageId: "mock",
				OpaqueId:  f.Path,
			},
			Size:     f.Size,
			MimeType: f.MimeType,
			Mtime: &types.Timestamp{
				Seconds: uint64(f.ModTime.Unix()),
			},
		},
	}, nil
}

// InitiateFileDownload prepares a file download.
func (s *GatewayServer) InitiateFileDownload(ctx context.Context, req *provider.InitiateFileDownloadRequest) (*gateway.InitiateFileDownloadResponse, error) {
	path := req.Ref.Path
	s.logger.Debug().Str("path", path).Msg("InitiateFileDownload")

	_, err := s.storage.ReadFile(path)
	if err != nil {
		return &gateway.InitiateFileDownloadResponse{
			Status: &rpc.Status{
				Code:    rpc.Code_CODE_NOT_FOUND,
				Message: err.Error(),
			},
		}, nil
	}

	// Return a mock download URL
	downloadURL := fmt.Sprintf("%s/data/download?path=%s", s.baseURL, path)

	return &gateway.InitiateFileDownloadResponse{
		Status: &rpc.Status{Code: rpc.Code_CODE_OK},
		Protocols: []*gateway.FileDownloadProtocol{
			{
				Protocol:         "simple",
				DownloadEndpoint: downloadURL,
			},
		},
	}, nil
}

// InitiateFileUpload prepares a file upload.
func (s *GatewayServer) InitiateFileUpload(ctx context.Context, req *provider.InitiateFileUploadRequest) (*gateway.InitiateFileUploadResponse, error) {
	path := req.Ref.Path
	s.logger.Debug().Str("path", path).Msg("InitiateFileUpload")

	// Return a mock upload URL
	uploadURL := fmt.Sprintf("%s/data/upload?path=%s", s.baseURL, path)

	return &gateway.InitiateFileUploadResponse{
		Status: &rpc.Status{Code: rpc.Code_CODE_OK},
		Protocols: []*gateway.FileUploadProtocol{
			{
				Protocol:       "simple",
				UploadEndpoint: uploadURL,
			},
		},
	}, nil
}

// Move moves a file or directory.
func (s *GatewayServer) Move(ctx context.Context, req *provider.MoveRequest) (*provider.MoveResponse, error) {
	src := req.Source.Path
	dst := req.Destination.Path
	s.logger.Debug().Str("src", src).Str("dst", dst).Msg("Move")

	// For mock, we implement Move as Copy + Delete
	if err := s.storage.Copy(src, dst); err != nil {
		return &provider.MoveResponse{
			Status: &rpc.Status{
				Code:    rpc.Code_CODE_INTERNAL,
				Message: err.Error(),
			},
		}, nil
	}

	if err := s.storage.Delete(src); err != nil {
		return &provider.MoveResponse{
			Status: &rpc.Status{
				Code:    rpc.Code_CODE_INTERNAL,
				Message: err.Error(),
			},
		}, nil
	}

	return &provider.MoveResponse{
		Status: &rpc.Status{Code: rpc.Code_CODE_OK},
	}, nil
}

// Delete deletes a file or directory.
func (s *GatewayServer) Delete(ctx context.Context, req *provider.DeleteRequest) (*provider.DeleteResponse, error) {
	path := req.Ref.Path
	s.logger.Debug().Str("path", path).Msg("Delete")

	if err := s.storage.Delete(path); err != nil {
		return &provider.DeleteResponse{
			Status: &rpc.Status{
				Code:    rpc.Code_CODE_NOT_FOUND,
				Message: err.Error(),
			},
		}, nil
	}

	return &provider.DeleteResponse{
		Status: &rpc.Status{Code: rpc.Code_CODE_OK},
	}, nil
}

// CreatePublicShare creates a public share.
func (s *GatewayServer) CreatePublicShare(ctx context.Context, req *link.CreatePublicShareRequest) (*link.CreatePublicShareResponse, error) {
	path := req.ResourceInfo.Path
	s.logger.Debug().Str("path", path).Msg("CreatePublicShare")

	// Generate share ID and token
	shareID := generateID()
	token := generateToken(16)

	// Get expiration
	var expiresAt time.Time
	if req.Grant != nil && req.Grant.Expiration != nil {
		expiresAt = time.Unix(int64(req.Grant.Expiration.Seconds), 0)
	} else {
		expiresAt = time.Now().Add(24 * time.Hour)
	}

	// Get password
	var password string
	if req.Grant != nil && req.Grant.Password != "" {
		password = req.Grant.Password
	}

	share := s.storage.CreateShare(shareID, token, path, password, expiresAt)

	return &link.CreatePublicShareResponse{
		Status: &rpc.Status{Code: rpc.Code_CODE_OK},
		Share: &link.PublicShare{
			Id: &link.PublicShareId{
				OpaqueId: share.ID,
			},
			Token: share.Token,
			ResourceId: &provider.ResourceId{
				StorageId: "mock",
				OpaqueId:  path,
			},
			Expiration: &types.Timestamp{
				Seconds: uint64(share.ExpiresAt.Unix()),
			},
			DisplayName: filepath.Base(path),
		},
	}, nil
}

// GetPublicShare gets a public share.
func (s *GatewayServer) GetPublicShare(ctx context.Context, req *link.GetPublicShareRequest) (*link.GetPublicShareResponse, error) {
	var share *storage.ShareInfo
	var err error

	if req.Ref.GetId() != nil {
		share, err = s.storage.GetShare(req.Ref.GetId().OpaqueId)
	} else if req.Ref.GetToken() != "" {
		share, err = s.storage.GetShareByToken(req.Ref.GetToken())
	}

	if err != nil {
		return &link.GetPublicShareResponse{
			Status: &rpc.Status{
				Code:    rpc.Code_CODE_NOT_FOUND,
				Message: err.Error(),
			},
		}, nil
	}

	return &link.GetPublicShareResponse{
		Status: &rpc.Status{Code: rpc.Code_CODE_OK},
		Share: &link.PublicShare{
			Id: &link.PublicShareId{
				OpaqueId: share.ID,
			},
			Token: share.Token,
			ResourceId: &provider.ResourceId{
				StorageId: "mock",
				OpaqueId:  share.Path,
			},
			Expiration: &types.Timestamp{
				Seconds: uint64(share.ExpiresAt.Unix()),
			},
		},
	}, nil
}

// RemovePublicShare removes a public share.
func (s *GatewayServer) RemovePublicShare(ctx context.Context, req *link.RemovePublicShareRequest) (*link.RemovePublicShareResponse, error) {
	shareID := req.Ref.GetId().OpaqueId
	s.logger.Debug().Str("id", shareID).Msg("RemovePublicShare")

	if err := s.storage.DeleteShare(shareID); err != nil {
		return &link.RemovePublicShareResponse{
			Status: &rpc.Status{
				Code:    rpc.Code_CODE_NOT_FOUND,
				Message: err.Error(),
			},
		}, nil
	}

	return &link.RemovePublicShareResponse{
		Status: &rpc.Status{Code: rpc.Code_CODE_OK},
	}, nil
}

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
