package svc

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/go-chi/render"

	"github.com/nuTechnologies/opencloud_classes/pkg/reva"
)

// QuizTemplate represents a quiz template in the catalog.
type QuizTemplate struct {
	ID          string `json:"id"`           // Unique identifier (folder name)
	Name        string `json:"name"`         // Display name
	Type        string `json:"type"`         // Quiz type (multiple-choice, text-input, etc.)
	Description string `json:"description"`  // From README.md if present
	QuizFile    string `json:"quiz_file"`    // Name of .quiz file
	RendererFile string `json:"renderer_file"` // Name of .quizx file
}

// ListTemplatesResponse is the response for listing templates.
type ListTemplatesResponse struct {
	Templates []QuizTemplate `json:"templates"`
	BasePath  string         `json:"base_path"`
}

// CopyTemplateRequest is the request for copying a template.
type CopyTemplateRequest struct {
	TemplateID  string `json:"template_id"`
	Destination string `json:"destination"` // Destination folder path
}

// CopyTemplateResponse is the response after copying a template.
type CopyTemplateResponse struct {
	QuizFile     string `json:"quiz_file"`
	RendererFile string `json:"renderer_file"`
	Message      string `json:"message"`
}

// ListQuizTemplates lists available quiz templates from the configured share.
// GET /api/v1/classes/templates
func (s *classesService) ListQuizTemplates(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Check if templates are configured
	templatesPath := s.config.QuizTemplates.SharePath
	if templatesPath == "" {
		render.Status(r, http.StatusNotFound)
		render.JSON(w, r, map[string]string{"error": "quiz templates not configured"})
		return
	}

	// List directories in templates share
	ref := reva.StorageRef{Path: templatesPath}
	entries, err := s.storage.ListDir(ctx, ref)
	if err != nil {
		s.logger.Error().Err(err).Str("path", templatesPath).Msg("failed to list templates directory")
		render.Status(r, http.StatusInternalServerError)
		render.JSON(w, r, map[string]string{"error": "failed to list templates"})
		return
	}

	var templates []QuizTemplate

	for _, entry := range entries {
		if !entry.IsDir {
			continue
		}

		// Each subdirectory is a template category
		templatePath := filepath.Join(templatesPath, entry.Name)
		templateRef := reva.StorageRef{Path: templatePath}

		files, err := s.storage.ListDir(ctx, templateRef)
		if err != nil {
			continue
		}

		// Find .quiz and .quizx files
		var quizFile, rendererFile, description string
		for _, f := range files {
			if f.IsDir {
				continue
			}
			name := f.Name
			if strings.HasSuffix(name, ".quiz") {
				quizFile = name
			} else if strings.HasSuffix(name, ".quizx") {
				rendererFile = name
			} else if strings.ToLower(name) == "readme.md" {
				// Try to read description from README
				readmePath := filepath.Join(templatePath, name)
				content, err := s.storage.ReadFile(ctx, reva.StorageRef{Path: readmePath})
				if err == nil {
					// Extract first paragraph as description
					description = extractFirstParagraph(string(content))
				}
			}
		}

		// Only include if both .quiz and .quizx exist
		if quizFile != "" && rendererFile != "" {
			template := QuizTemplate{
				ID:           entry.Name,
				Name:         formatTemplateName(entry.Name),
				Type:         strings.TrimSuffix(rendererFile, ".quizx"),
				Description:  description,
				QuizFile:     quizFile,
				RendererFile: rendererFile,
			}
			templates = append(templates, template)
		}
	}

	render.Status(r, http.StatusOK)
	render.JSON(w, r, ListTemplatesResponse{
		Templates: templates,
		BasePath:  templatesPath,
	})
}

// CopyQuizTemplate copies a template to the user's folder.
// POST /api/v1/classes/templates/copy
func (s *classesService) CopyQuizTemplate(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	var req CopyTemplateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		render.Status(r, http.StatusBadRequest)
		render.JSON(w, r, map[string]string{"error": "invalid request body"})
		return
	}

	if req.TemplateID == "" || req.Destination == "" {
		render.Status(r, http.StatusBadRequest)
		render.JSON(w, r, map[string]string{"error": "template_id and destination are required"})
		return
	}

	// Check if templates are configured
	templatesPath := s.config.QuizTemplates.SharePath
	if templatesPath == "" {
		render.Status(r, http.StatusNotFound)
		render.JSON(w, r, map[string]string{"error": "quiz templates not configured"})
		return
	}

	// Build template path
	templatePath := filepath.Join(templatesPath, req.TemplateID)
	templateRef := reva.StorageRef{Path: templatePath}

	// List files in template
	files, err := s.storage.ListDir(ctx, templateRef)
	if err != nil {
		s.logger.Error().Err(err).Str("path", templatePath).Msg("failed to list template directory")
		render.Status(r, http.StatusNotFound)
		render.JSON(w, r, map[string]string{"error": "template not found"})
		return
	}

	// Find and copy .quiz and .quizx files
	var quizFile, rendererFile string
	for _, f := range files {
		if f.IsDir {
			continue
		}

		name := f.Name
		if strings.HasSuffix(name, ".quiz") || strings.HasSuffix(name, ".quizx") {
			// Read source file
			srcPath := filepath.Join(templatePath, name)
			content, err := s.storage.ReadFile(ctx, reva.StorageRef{Path: srcPath})
			if err != nil {
				s.logger.Error().Err(err).Str("file", srcPath).Msg("failed to read template file")
				continue
			}

			// Write to destination
			dstPath := filepath.Join(req.Destination, name)
			if err := s.storage.WriteFile(ctx, reva.StorageRef{Path: dstPath}, content); err != nil {
				s.logger.Error().Err(err).Str("file", dstPath).Msg("failed to write template file")
				render.Status(r, http.StatusInternalServerError)
				render.JSON(w, r, map[string]string{"error": "failed to copy template: " + name})
				return
			}

			if strings.HasSuffix(name, ".quiz") {
				quizFile = name
			} else {
				rendererFile = name
			}
		}
	}

	if quizFile == "" || rendererFile == "" {
		render.Status(r, http.StatusInternalServerError)
		render.JSON(w, r, map[string]string{"error": "template incomplete (missing .quiz or .quizx)"})
		return
	}

	render.Status(r, http.StatusOK)
	render.JSON(w, r, CopyTemplateResponse{
		QuizFile:     quizFile,
		RendererFile: rendererFile,
		Message:      "Template copied successfully",
	})
}

// Helper: Format template folder name to display name
func formatTemplateName(folderName string) string {
	// Replace hyphens/underscores with spaces and title case
	name := strings.ReplaceAll(folderName, "-", " ")
	name = strings.ReplaceAll(name, "_", " ")
	return strings.Title(name)
}

// Helper: Extract first paragraph from markdown
func extractFirstParagraph(content string) string {
	lines := strings.Split(content, "\n")
	var paragraph []string

	inParagraph := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)

		// Skip title and empty lines at start
		if !inParagraph {
			if trimmed == "" || strings.HasPrefix(trimmed, "#") {
				continue
			}
			inParagraph = true
		}

		// End at empty line or heading
		if inParagraph {
			if trimmed == "" || strings.HasPrefix(trimmed, "#") {
				break
			}
			paragraph = append(paragraph, trimmed)
		}
	}

	result := strings.Join(paragraph, " ")
	// Limit length
	if len(result) > 200 {
		result = result[:197] + "..."
	}
	return result
}
