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

// setupTestServiceWithTemplates creates a test service with quiz templates configured.
func setupTestServiceWithTemplates(t *testing.T, templatesPath string) (http.Handler, reva.Storage, func()) {
	t.Helper()

	logger := zerolog.Nop()
	storage := reva.NewMemoryStorage(logger, "http://test.local")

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
		QuizTemplates: config.QuizTemplates{
			SharePath: templatesPath,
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

// TestListTemplates_NotConfigured tests listing when templates are not configured.
func TestListTemplates_NotConfigured(t *testing.T) {
	handler, _, cleanup := setupTestServiceWithTemplates(t, "")
	defer cleanup()

	req := httptest.NewRequest("GET", "/api/v1/classes/templates", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d: %s", rec.Code, rec.Body.String())
	}
}

// TestListTemplates_EmptyDirectory tests listing when templates directory is empty.
func TestListTemplates_EmptyDirectory(t *testing.T) {
	handler, storage, cleanup := setupTestServiceWithTemplates(t, "/Quiz-Templates")
	defer cleanup()

	ctx := context.Background()
	storage.CreateDir(ctx, ref("/Quiz-Templates"))

	req := httptest.NewRequest("GET", "/api/v1/classes/templates", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp svc.ListTemplatesResponse
	json.Unmarshal(rec.Body.Bytes(), &resp)

	if len(resp.Templates) != 0 {
		t.Errorf("expected 0 templates, got %d", len(resp.Templates))
	}
}

// TestListTemplates_WithTemplates tests listing available templates.
func TestListTemplates_WithTemplates(t *testing.T) {
	handler, storage, cleanup := setupTestServiceWithTemplates(t, "/Quiz-Templates")
	defer cleanup()

	ctx := context.Background()

	// Create template directory structure
	storage.CreateDir(ctx, ref("/Quiz-Templates"))
	storage.CreateDir(ctx, ref("/Quiz-Templates/multiple-choice"))
	storage.WriteFile(ctx, ref("/Quiz-Templates/multiple-choice/vorlage.quiz"), []byte("# Test Quiz"))
	storage.WriteFile(ctx, ref("/Quiz-Templates/multiple-choice/multiple-choice.quizx"), []byte("<html></html>"))
	storage.WriteFile(ctx, ref("/Quiz-Templates/multiple-choice/README.md"), []byte("# Multiple Choice\n\nStandard quiz template."))

	req := httptest.NewRequest("GET", "/api/v1/classes/templates", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp svc.ListTemplatesResponse
	json.Unmarshal(rec.Body.Bytes(), &resp)

	if len(resp.Templates) != 1 {
		t.Fatalf("expected 1 template, got %d", len(resp.Templates))
	}

	template := resp.Templates[0]
	if template.ID != "multiple-choice" {
		t.Errorf("expected ID 'multiple-choice', got '%s'", template.ID)
	}
	if template.QuizFile != "vorlage.quiz" {
		t.Errorf("expected QuizFile 'vorlage.quiz', got '%s'", template.QuizFile)
	}
	if template.RendererFile != "multiple-choice.quizx" {
		t.Errorf("expected RendererFile 'multiple-choice.quizx', got '%s'", template.RendererFile)
	}
	if template.Description != "Standard quiz template." {
		t.Errorf("expected description 'Standard quiz template.', got '%s'", template.Description)
	}
}

// TestListTemplates_IncompleteTemplate tests that incomplete templates are skipped.
func TestListTemplates_IncompleteTemplate(t *testing.T) {
	handler, storage, cleanup := setupTestServiceWithTemplates(t, "/Quiz-Templates")
	defer cleanup()

	ctx := context.Background()

	// Create incomplete template (missing .quizx)
	storage.CreateDir(ctx, ref("/Quiz-Templates"))
	storage.CreateDir(ctx, ref("/Quiz-Templates/incomplete"))
	storage.WriteFile(ctx, ref("/Quiz-Templates/incomplete/test.quiz"), []byte("# Test"))
	// No .quizx file

	// Create complete template
	storage.CreateDir(ctx, ref("/Quiz-Templates/complete"))
	storage.WriteFile(ctx, ref("/Quiz-Templates/complete/quiz.quiz"), []byte("# Complete"))
	storage.WriteFile(ctx, ref("/Quiz-Templates/complete/renderer.quizx"), []byte("<html>"))

	req := httptest.NewRequest("GET", "/api/v1/classes/templates", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	var resp svc.ListTemplatesResponse
	json.Unmarshal(rec.Body.Bytes(), &resp)

	// Only complete template should be listed
	if len(resp.Templates) != 1 {
		t.Errorf("expected 1 template (complete only), got %d", len(resp.Templates))
	}
	if len(resp.Templates) > 0 && resp.Templates[0].ID != "complete" {
		t.Errorf("expected 'complete' template, got '%s'", resp.Templates[0].ID)
	}
}

// TestCopyTemplate_Success tests copying a template successfully.
func TestCopyTemplate_Success(t *testing.T) {
	handler, storage, cleanup := setupTestServiceWithTemplates(t, "/Quiz-Templates")
	defer cleanup()

	ctx := context.Background()

	// Create template
	storage.CreateDir(ctx, ref("/Quiz-Templates"))
	storage.CreateDir(ctx, ref("/Quiz-Templates/test-template"))
	quizContent := []byte("# Test Quiz\n\n## Frage 1\nTest?")
	rendererContent := []byte("<html><body>Quiz</body></html>")
	storage.WriteFile(ctx, ref("/Quiz-Templates/test-template/test.quiz"), quizContent)
	storage.WriteFile(ctx, ref("/Quiz-Templates/test-template/test.quizx"), rendererContent)

	// Create destination folder
	storage.CreateDir(ctx, ref("/my-folder"))

	// Copy template
	copyReq := svc.CopyTemplateRequest{
		TemplateID:  "test-template",
		Destination: "/my-folder",
	}
	body, _ := json.Marshal(copyReq)

	req := httptest.NewRequest("POST", "/api/v1/classes/templates/copy", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp svc.CopyTemplateResponse
	json.Unmarshal(rec.Body.Bytes(), &resp)

	if resp.QuizFile != "test.quiz" {
		t.Errorf("expected QuizFile 'test.quiz', got '%s'", resp.QuizFile)
	}
	if resp.RendererFile != "test.quizx" {
		t.Errorf("expected RendererFile 'test.quizx', got '%s'", resp.RendererFile)
	}

	// Verify files were copied
	copiedQuiz, err := storage.ReadFile(ctx, ref("/my-folder/test.quiz"))
	if err != nil {
		t.Errorf("quiz file not copied: %v", err)
	}
	if string(copiedQuiz) != string(quizContent) {
		t.Error("quiz content mismatch")
	}

	copiedRenderer, err := storage.ReadFile(ctx, ref("/my-folder/test.quizx"))
	if err != nil {
		t.Errorf("renderer file not copied: %v", err)
	}
	if string(copiedRenderer) != string(rendererContent) {
		t.Error("renderer content mismatch")
	}
}

// TestCopyTemplate_NotFound tests copying a non-existent template.
func TestCopyTemplate_NotFound(t *testing.T) {
	handler, storage, cleanup := setupTestServiceWithTemplates(t, "/Quiz-Templates")
	defer cleanup()

	ctx := context.Background()
	storage.CreateDir(ctx, ref("/Quiz-Templates"))

	copyReq := svc.CopyTemplateRequest{
		TemplateID:  "nonexistent",
		Destination: "/my-folder",
	}
	body, _ := json.Marshal(copyReq)

	req := httptest.NewRequest("POST", "/api/v1/classes/templates/copy", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d", rec.Code)
	}
}

// TestCopyTemplate_MissingParams tests copying with missing parameters.
func TestCopyTemplate_MissingParams(t *testing.T) {
	handler, _, cleanup := setupTestServiceWithTemplates(t, "/Quiz-Templates")
	defer cleanup()

	copyReq := svc.CopyTemplateRequest{
		TemplateID:  "",
		Destination: "",
	}
	body, _ := json.Marshal(copyReq)

	req := httptest.NewRequest("POST", "/api/v1/classes/templates/copy", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", rec.Code)
	}
}
