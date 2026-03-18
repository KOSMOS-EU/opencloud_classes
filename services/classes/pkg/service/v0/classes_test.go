package svc_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/rs/zerolog"

	"github.com/nuTechnologies/opencloud_classes/pkg/config"
	"github.com/nuTechnologies/opencloud_classes/pkg/reva"
	svc "github.com/nuTechnologies/opencloud_classes/pkg/service/v0"
	"github.com/nuTechnologies/opencloud_classes/pkg/service/v0/db"
)

// ref creates a StorageRef from a path (helper for tests).
func ref(path string) reva.StorageRef {
	return reva.StorageRef{Path: path}
}

// setupTestService creates a test service with in-memory storage and database.
func setupTestService(t *testing.T) (http.Handler, reva.Storage, func()) {
	t.Helper()

	logger := zerolog.Nop()

	// In-memory storage (not LocalStorage which uses real filesystem)
	storage := reva.NewMemoryStorage(logger, "http://test.local")

	// In-memory SQLite
	store, err := db.NewSQLiteStore(":memory:")
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}

	cfg := &config.Config{
		HTTP: config.HTTP{
			Root: "/",
		},
		DefaultShareExpiration: 24,
		PasswordLength:         12,
		PublicURL:              "http://test.local",
		Portal: config.Portal{
			Enabled:    false,
			JWTSecret:  "test-secret",
			SessionTTL: 60,
		},
	}

	service, err := svc.NewService(
		svc.Logger(logger),
		svc.Config(cfg),
		svc.Store(store),
		svc.Storage(storage),
	)
	if err != nil {
		t.Fatalf("failed to create service: %v", err)
	}

	cleanup := func() {
		store.Close()
		storage.Close()
	}

	return service, storage, cleanup
}

// TestPreview_NoClassFile tests preview when no class file exists.
func TestPreview_NoClassFile(t *testing.T) {
	handler, storage, cleanup := setupTestService(t)
	defer cleanup()

	ctx := context.Background()

	// Create empty folder
	storage.CreateDir(ctx, ref("/test-folder"))

	// Call preview
	body := `{"resource_path": "/test-folder"}`
	req := httptest.NewRequest("POST", "/api/v1/classes/preview", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", rec.Code)
	}

	var resp map[string]string
	json.Unmarshal(rec.Body.Bytes(), &resp)

	if resp["error"] == "" {
		t.Error("expected error message")
	}
}

// TestPreview_MultipleClassFiles tests preview when multiple class files exist.
func TestPreview_MultipleClassFiles(t *testing.T) {
	handler, storage, cleanup := setupTestService(t)
	defer cleanup()

	ctx := context.Background()

	// Create folder with multiple class files
	storage.CreateDir(ctx, ref("/test-folder"))
	storage.WriteFile(ctx, ref("/test-folder/CLASS_4a.md"), []byte("student1"))
	storage.WriteFile(ctx, ref("/test-folder/CLASS_4b.md"), []byte("student2"))

	// Call preview
	body := `{"resource_path": "/test-folder"}`
	req := httptest.NewRequest("POST", "/api/v1/classes/preview", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", rec.Code)
	}

	var resp map[string]string
	json.Unmarshal(rec.Body.Bytes(), &resp)

	if resp["error"] == "" || resp["error"] == "keine Klassenliste gefunden" {
		t.Errorf("expected 'multiple class files' error, got: %s", resp["error"])
	}
}

// TestPreview_Success tests successful preview.
func TestPreview_Success(t *testing.T) {
	handler, storage, cleanup := setupTestService(t)
	defer cleanup()

	ctx := context.Background()

	// Create folder with class file
	storage.CreateDir(ctx, ref("/Aufgabe_01_Mathe"))
	classContent := `# Klasse 4b
max.mustermann
anna.schmidt    # Kommentar
tom.klein
# auskommentiert
`
	storage.WriteFile(ctx, ref("/Aufgabe_01_Mathe/CLASS_4b.md"), []byte(classContent))

	// Call preview
	body := `{"resource_path": "/Aufgabe_01_Mathe"}`
	req := httptest.NewRequest("POST", "/api/v1/classes/preview", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp svc.PreviewResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to parse response: %v", err)
	}

	// Verify response
	if resp.ClassFile != "CLASS_4b.md" {
		t.Errorf("expected class_file 'CLASS_4b.md', got '%s'", resp.ClassFile)
	}
	if resp.StudentCount != 3 {
		t.Errorf("expected 3 students, got %d", resp.StudentCount)
	}
	if resp.SuggestedTaskName != "Aufgabe_01_Mathe" {
		t.Errorf("expected task name 'Aufgabe_01_Mathe', got '%s'", resp.SuggestedTaskName)
	}

	// Verify students (comments should be stripped)
	expectedStudents := []string{"max.mustermann", "anna.schmidt", "tom.klein"}
	if len(resp.Students) != len(expectedStudents) {
		t.Fatalf("expected %d students, got %d", len(expectedStudents), len(resp.Students))
	}
	for i, s := range expectedStudents {
		if resp.Students[i] != s {
			t.Errorf("student %d: expected '%s', got '%s'", i, s, resp.Students[i])
		}
	}
}

// TestShareWithClass_Success tests the full share workflow.
func TestShareWithClass_Success(t *testing.T) {
	handler, storage, cleanup := setupTestService(t)
	defer cleanup()

	ctx := context.Background()

	// Create folder with class file and assignment
	storage.CreateDir(ctx, ref("/Aufgabe_01_Mathe"))
	classContent := `max.mustermann
anna.schmidt
`
	storage.WriteFile(ctx, ref("/Aufgabe_01_Mathe/CLASS_4b.md"), []byte(classContent))
	storage.WriteFile(ctx, ref("/Aufgabe_01_Mathe/Aufgabe.md"), []byte("# Aufgabe 1\nBerechne 2+2"))

	// Call share
	body := `{
		"resource_path": "/Aufgabe_01_Mathe",
		"title": "Mathe Hausaufgabe 1",
		"expiration_hours": 72
	}`
	req := httptest.NewRequest("POST", "/api/v1/classes/share", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp svc.ShareWithClassResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to parse response: %v", err)
	}

	// Verify response
	if resp.ClassID == "" {
		t.Error("expected class_id to be set")
	}
	if resp.StudentCount != 2 {
		t.Errorf("expected 2 students, got %d", resp.StudentCount)
	}
	if len(resp.Shares) != 2 {
		t.Fatalf("expected 2 shares, got %d", len(resp.Shares))
	}

	// Verify shares
	for _, share := range resp.Shares {
		if share.StudentID == "" {
			t.Error("expected student_id to be set")
		}
		if share.ShareLink == "" {
			t.Error("expected share_link to be set")
		}
		if share.FolderPath == "" {
			t.Error("expected folder_path to be set")
		}
		if share.ExpiresAt == 0 {
			t.Error("expected expires_at to be set")
		}
	}

	// Verify student folders were created
	for _, share := range resp.Shares {
		info, err := storage.Stat(ctx, ref(share.FolderPath))
		if err != nil || info == nil {
			t.Errorf("student folder not created: %s", share.FolderPath)
		}

		// Verify assignment was copied
		content, err := storage.ReadFile(ctx, ref(share.FolderPath+"/Aufgabe.md"))
		if err != nil {
			t.Errorf("assignment not copied to %s: %v", share.FolderPath, err)
		}
		if string(content) != "# Aufgabe 1\nBerechne 2+2" {
			t.Errorf("assignment content mismatch in %s", share.FolderPath)
		}
	}

	// Verify SHARES.md was created
	sharesContent, err := storage.ReadFile(ctx, ref("/Aufgabe_01_Mathe/SHARES.md"))
	if err != nil {
		t.Errorf("SHARES.md not created: %v", err)
	}
	if len(sharesContent) == 0 {
		t.Error("SHARES.md is empty")
	}
}

// TestShareWithClass_EmptyClassFile tests error when class file is empty.
func TestShareWithClass_EmptyClassFile(t *testing.T) {
	handler, storage, cleanup := setupTestService(t)
	defer cleanup()

	ctx := context.Background()

	// Create folder with empty class file
	storage.CreateDir(ctx, ref("/test-folder"))
	storage.WriteFile(ctx, ref("/test-folder/CLASS.md"), []byte("# Only comments\n# No students"))

	// Call share
	body := `{"resource_path": "/test-folder"}`
	req := httptest.NewRequest("POST", "/api/v1/classes/share", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", rec.Code)
	}
}

// TestKlasseDateiPattern tests German filename pattern.
func TestKlasseDateiPattern(t *testing.T) {
	handler, storage, cleanup := setupTestService(t)
	defer cleanup()

	ctx := context.Background()

	// Create folder with German class file name
	storage.CreateDir(ctx, ref("/test-folder"))
	storage.WriteFile(ctx, ref("/test-folder/Klasse_9a.md"), []byte("student1"))

	// Call preview
	body := `{"resource_path": "/test-folder"}`
	req := httptest.NewRequest("POST", "/api/v1/classes/preview", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp svc.PreviewResponse
	json.Unmarshal(rec.Body.Bytes(), &resp)

	if resp.ClassFile != "Klasse_9a.md" {
		t.Errorf("expected 'Klasse_9a.md', got '%s'", resp.ClassFile)
	}
}
