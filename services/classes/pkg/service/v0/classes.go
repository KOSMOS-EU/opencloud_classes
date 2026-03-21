package svc

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/render"
	"github.com/google/uuid"

	"github.com/nuTechnologies/opencloud_classes/pkg/reva"
	"github.com/nuTechnologies/opencloud_classes/pkg/service/v0/db"
)

// PreviewRequest is the request body for previewing a class distribution.
type PreviewRequest struct {
	StorageID    string `json:"storage_id"`
	ResourcePath string `json:"resource_path"`
}

// PreviewResponse contains the preview information for a class distribution.
type PreviewResponse struct {
	ClassFile         string      `json:"classFile"`
	Students          []string    `json:"students"`
	StudentCount      int         `json:"studentCount"`
	SuggestedTaskName string      `json:"suggestedTaskName"`
	Quizzes           []QuizInput `json:"quizzes,omitempty"` // Detected quiz files
}

// ShareWithClassRequest is the request body for sharing with a class.
type ShareWithClassRequest struct {
	StorageID       string      `json:"storage_id"`
	ResourceID      string      `json:"resource_id"`
	ResourcePath    string      `json:"resource_path"` // Alternative: direct path to folder
	ExpirationHours int         `json:"expiration_hours,omitempty"`
	Title           string      `json:"title,omitempty"`
	Quizzes         []QuizInput `json:"quizzes,omitempty"` // Quiz files detected by deployer
}

// QuizInput represents a quiz file detected by the deployer.
// For legacy (v1): only File, Type, Title, PassingScore are used
// For new architecture (v2): QuizJSON, RendererHTML, SourceHash are required
type QuizInput struct {
	File         string  `json:"file"`           // e.g. "fragen.quiz"
	Type         string  `json:"type"`           // e.g. "multiple-choice"
	Title        string  `json:"title"`          // Quiz title
	PassingScore float64 `json:"passingScore"`   // Passing threshold (0.0-1.0)

	// New architecture fields (v2) - deployer parses .quiz and sends these
	QuizJSON     string `json:"quizJson,omitempty"`     // Parsed quiz definition as JSON
	RendererHTML string `json:"rendererHtml,omitempty"` // HTML renderer template
	SourceHash   string `json:"sourceHash,omitempty"`   // SHA256 of original .quiz file

	// Additional metadata from parsing
	Author      string `json:"author,omitempty"`
	Subject     string `json:"subject,omitempty"`
	GradeLevel  string `json:"gradeLevel,omitempty"`
	CreatedDate string `json:"createdDate,omitempty"` // From quiz metadata

	// Preview data (questions for display in deployer dialog)
	Questions []Question `json:"questions,omitempty"`
}

// ShareWithClassResponse is the response for sharing with a class.
type ShareWithClassResponse struct {
	ClassID      string              `json:"classId"`
	StudentCount int                 `json:"studentCount"`
	Shares       []*StudentShareInfo `json:"shares"`
}

// StudentShareInfo contains share information for a student.
type StudentShareInfo struct {
	StudentID  string `json:"student_id"`
	ShareLink  string `json:"share_link"`
	WebDAVLink string `json:"webdav_link"`
	Password   string `json:"password,omitempty"`
	FolderPath string `json:"folder_path"`
	ExpiresAt  int64  `json:"expires_at"`
}

// Preview returns class file information and student list for the dialog.
func (s *classesService) Preview(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	var req PreviewRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.logger.Error().Err(err).Msg("failed to decode preview request")
		render.Status(r, http.StatusBadRequest)
		render.JSON(w, r, map[string]string{"error": "invalid request body"})
		return
	}

	if req.ResourcePath == "" {
		render.Status(r, http.StatusBadRequest)
		render.JSON(w, r, map[string]string{"error": "resource_path is required"})
		return
	}

	// Create storage reference
	ref := reva.StorageRef{StorageID: req.StorageID, Path: req.ResourcePath}

	// Scan folder ONCE - find class file, quiz files, and renderer files
	scanResult, err := reva.ScanFolder(ctx, s.storage, ref)
	if err != nil {
		s.logger.Error().Err(err).Str("path", req.ResourcePath).Str("storageId", req.StorageID).Msg("failed to scan folder")
		render.Status(r, http.StatusBadRequest)
		render.JSON(w, r, map[string]string{"error": err.Error()})
		return
	}

	s.logger.Info().
		Str("classFile", scanResult.ClassFile).
		Int("quizCount", len(scanResult.QuizFiles)).
		Int("rendererCount", len(scanResult.RendererFiles)).
		Msg("folder scan complete")

	// Read and parse class file
	classFileRef := reva.StorageRef{StorageID: req.StorageID, Path: filepath.Join(req.ResourcePath, scanResult.ClassFile)}
	content, err := s.storage.ReadFile(ctx, classFileRef)
	if err != nil {
		s.logger.Error().Err(err).Str("path", classFileRef.Path).Msg("failed to read class file")
		render.Status(r, http.StatusBadRequest)
		render.JSON(w, r, map[string]string{"error": fmt.Sprintf("failed to read %s: %v", scanResult.ClassFile, err)})
		return
	}

	students, err := reva.ParseClassFile(content)
	if err != nil {
		s.logger.Error().Err(err).Str("path", classFileRef.Path).Msg("failed to parse class file")
		render.Status(r, http.StatusBadRequest)
		render.JSON(w, r, map[string]string{"error": fmt.Sprintf("failed to parse %s: %v", scanResult.ClassFile, err)})
		return
	}

	// Suggest task name from folder name
	suggestedTaskName := filepath.Base(req.ResourcePath)

	// Parse quiz files (already found in scanResult)
	quizzes := s.parseQuizFiles(ctx, ref, scanResult.QuizFiles)

	response := PreviewResponse{
		ClassFile:         scanResult.ClassFile,
		Students:          students,
		StudentCount:      len(students),
		SuggestedTaskName: suggestedTaskName,
		Quizzes:           quizzes,
	}

	render.Status(r, http.StatusOK)
	render.JSON(w, r, response)
}

// parseQuizFiles parses the given quiz files (already found by ScanFolder).
func (s *classesService) parseQuizFiles(ctx context.Context, ref reva.StorageRef, quizFileNames []string) []QuizInput {
	var quizzes []QuizInput

	for _, fileName := range quizFileNames {
		s.logger.Info().Str("file", fileName).Msg("parsing quiz file")

		quiz := QuizInput{
			File:  fileName,
			Type:  "multiple-choice", // Default type
			Title: strings.TrimSuffix(fileName, ".quiz"),
		}

		// Read and parse .quiz file
		quizFileRef := reva.StorageRef{StorageID: ref.StorageID, Path: filepath.Join(ref.Path, fileName)}
		content, err := s.storage.ReadFile(ctx, quizFileRef)
		if err != nil {
			s.logger.Warn().Err(err).Str("file", fileName).Msg("failed to read quiz file")
			quizzes = append(quizzes, quiz)
			continue
		}

		// Parse quiz markdown
		parsed, err := ParseQuizMarkdown(content)
		if err != nil {
			s.logger.Warn().Err(err).Str("file", fileName).Msg("failed to parse quiz file")
			quizzes = append(quizzes, quiz)
			continue
		}

		// Fill in parsed data
		quiz.Title = parsed.Title
		quiz.Type = parsed.Type
		quiz.PassingScore = parsed.PassingScore
		quiz.Author = parsed.Author
		quiz.Subject = parsed.Subject
		quiz.GradeLevel = parsed.GradeLevel
		quiz.CreatedDate = parsed.CreatedDate
		quiz.Questions = parsed.Questions

		// Serialize quiz definition to JSON for storage (v2 architecture)
		quizJSON, err := json.Marshal(parsed)
		if err != nil {
			s.logger.Warn().Err(err).Str("file", fileName).Msg("failed to serialize quiz to JSON")
		} else {
			quiz.QuizJSON = string(quizJSON)
		}

		// Compute source hash for integrity verification
		hash := sha256.Sum256(content)
		quiz.SourceHash = hex.EncodeToString(hash[:])

		// Use default renderer HTML (TODO: load from .quizx file in folder)
		quiz.RendererHTML = getDefaultQuizRenderer()

		s.logger.Info().
			Str("file", fileName).
			Str("title", quiz.Title).
			Str("type", quiz.Type).
			Int("questions", len(quiz.Questions)).
			Bool("hasQuizJSON", quiz.QuizJSON != "").
			Msg("quiz parsed successfully")

		quizzes = append(quizzes, quiz)
	}

	return quizzes
}

// getDefaultQuizRenderer returns the default HTML renderer for quizzes.
// This renderer uses embedded quiz.js for rendering multiple-choice and other quiz types.
func getDefaultQuizRenderer() string {
	return `<!DOCTYPE html>
<html lang="de">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <title>Quiz</title>
  <style>
    * { box-sizing: border-box; margin: 0; padding: 0; }
    body { font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif; background: #f5f5f5; min-height: 100vh; padding: 20px; }
    .quiz-container { max-width: 800px; margin: 0 auto; background: white; border-radius: 12px; box-shadow: 0 2px 8px rgba(0,0,0,0.1); padding: 24px; }
    h1 { color: #333; margin-bottom: 8px; font-size: 1.5rem; }
    .quiz-meta { color: #666; margin-bottom: 24px; font-size: 0.9rem; }
    .quiz-meta span { margin-right: 16px; }
    .question { background: #fafafa; border-radius: 8px; padding: 16px; margin-bottom: 16px; border: 1px solid #eee; }
    .question-text { font-weight: 500; margin-bottom: 12px; color: #333; }
    .options { display: flex; flex-direction: column; gap: 8px; }
    .option { display: flex; align-items: center; padding: 12px; border-radius: 6px; border: 2px solid #e0e0e0; cursor: pointer; transition: all 0.2s; }
    .option:hover { border-color: #2196F3; background: #f0f7ff; }
    .option.selected { border-color: #2196F3; background: #e3f2fd; }
    .option input { margin-right: 12px; }
    .text-input { width: 100%; padding: 12px; border: 2px solid #e0e0e0; border-radius: 6px; font-size: 1rem; }
    .text-input:focus { outline: none; border-color: #2196F3; }
    .submit-btn { display: block; width: 100%; padding: 16px; background: #2196F3; color: white; border: none; border-radius: 8px; font-size: 1.1rem; font-weight: 500; cursor: pointer; margin-top: 24px; transition: background 0.2s; }
    .submit-btn:hover { background: #1976D2; }
    .submit-btn:disabled { background: #ccc; cursor: not-allowed; }
    .result { text-align: center; padding: 32px; }
    .result.passed { background: #e8f5e9; border-radius: 12px; }
    .result.failed { background: #ffebee; border-radius: 12px; }
    .result .score { font-size: 3rem; font-weight: bold; margin-bottom: 16px; }
    .result.passed .score { color: #4CAF50; }
    .result.failed .score { color: #f44336; }
    .result .message { font-size: 1.2rem; color: #333; }
    .loading { text-align: center; padding: 40px; color: #666; }
  </style>
</head>
<body>
  <div class="quiz-container">
    <div id="quiz-content"><div class="loading">Quiz wird geladen...</div></div>
  </div>
  <script>
    const QUIZ_DATA = {{QUIZ_DATA}};
    const QUIZ_ID = '{{QUIZ_ID}}';
    const STUDENT_ID = '{{STUDENT_ID}}';
    const SUBMIT_URL = '{{SUBMIT_URL}}';
    const TOKEN = '{{TOKEN}}';

    class QuizRunner {
      constructor(data) {
        this.quiz = data;
        this.container = document.getElementById('quiz-content');
        this.answers = {};
        this.startTime = Date.now();
      }

      render() {
        const q = this.quiz;
        let html = '<h1>' + this.escapeHtml(q.title) + '</h1>';
        html += '<div class="quiz-meta">';
        if (q.subject) html += '<span>Fach: ' + this.escapeHtml(q.subject) + '</span>';
        if (q.gradeLevel) html += '<span>Klasse: ' + this.escapeHtml(q.gradeLevel) + '</span>';
        html += '</div>';
        html += '<form id="quiz-form">';

        (q.questions || []).forEach((question, idx) => {
          html += '<div class="question">';
          html += '<div class="question-text">' + (idx + 1) + '. ' + this.escapeHtml(question.text) + '</div>';

          if (question.options && question.options.length > 0) {
            html += '<div class="options">';
            question.options.forEach((opt, optIdx) => {
              const optId = 'q_' + question.id + '_' + optIdx;
              html += '<label class="option" for="' + optId + '">';
              html += '<input type="radio" id="' + optId + '" name="q_' + question.id + '" value="' + optIdx + '">';
              html += this.escapeHtml(opt.text);
              html += '</label>';
            });
            html += '</div>';
          } else {
            html += '<input type="text" class="text-input" name="q_' + question.id + '" placeholder="Deine Antwort...">';
          }
          html += '</div>';
        });

        html += '<button type="submit" class="submit-btn">Abschicken</button>';
        html += '</form>';
        html += '<div id="result" style="display:none"></div>';

        this.container.innerHTML = html;

        document.querySelectorAll('.option').forEach(opt => {
          opt.addEventListener('click', () => {
            const radio = opt.querySelector('input[type="radio"]');
            if (radio) {
              radio.checked = true;
              opt.closest('.options').querySelectorAll('.option').forEach(o => o.classList.remove('selected'));
              opt.classList.add('selected');
            }
          });
        });

        document.getElementById('quiz-form').addEventListener('submit', (e) => this.submit(e));
      }

      escapeHtml(text) {
        const div = document.createElement('div');
        div.textContent = text || '';
        return div.innerHTML;
      }

      async submit(e) {
        e.preventDefault();
        const form = e.target;
        const formData = new FormData(form);

        for (const [key, value] of formData.entries()) {
          if (key.startsWith('q_')) {
            this.answers[key] = value;
          }
        }

        const duration = Math.round((Date.now() - this.startTime) / 1000);
        const submitBtn = form.querySelector('.submit-btn');
        submitBtn.disabled = true;
        submitBtn.textContent = 'Wird ausgewertet...';

        try {
          const response = await fetch(SUBMIT_URL, {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({
              answers: this.answers,
              duration_seconds: duration,
              token: TOKEN
            })
          });

          const result = await response.json();
          this.showResult(result);
        } catch (err) {
          alert('Fehler beim Absenden: ' + err.message);
          submitBtn.disabled = false;
          submitBtn.textContent = 'Abschicken';
        }
      }

      showResult(result) {
        document.getElementById('quiz-form').style.display = 'none';
        const resultDiv = document.getElementById('result');
        resultDiv.style.display = 'block';
        resultDiv.className = 'result ' + (result.passed ? 'passed' : 'failed');
        resultDiv.innerHTML = '<div class="score">' + Math.round(result.score * 100) + '%</div><div class="message">' + this.escapeHtml(result.message) + '</div>';
      }
    }

    new QuizRunner(QUIZ_DATA).render();
  </script>
</body>
</html>`
}

// ShareWithClass handles the "share with class" operation.
func (s *classesService) ShareWithClass(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	var req ShareWithClassRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.logger.Error().Err(err).Msg("failed to decode request")
		render.Status(r, http.StatusBadRequest)
		render.JSON(w, r, map[string]string{"error": "invalid request body"})
		return
	}

	// Validate request
	if req.ResourcePath == "" && req.ResourceID == "" {
		render.Status(r, http.StatusBadRequest)
		render.JSON(w, r, map[string]string{"error": "resource_path or resource_id is required"})
		return
	}

	resourcePath := req.ResourcePath
	if resourcePath == "" {
		// TODO: Resolve resource_id to path using gateway
		render.Status(r, http.StatusBadRequest)
		render.JSON(w, r, map[string]string{"error": "resource_path is required (resource_id resolution not yet implemented)"})
		return
	}

	// Create storage reference
	ref := reva.StorageRef{StorageID: req.StorageID, Path: resourcePath}

	// Find class file using storage abstraction
	classFileName, err := reva.FindClassFile(ctx, s.storage, ref)
	if err != nil {
		s.logger.Error().Err(err).Str("path", resourcePath).Str("storageId", req.StorageID).Msg("failed to find class file")
		render.Status(r, http.StatusBadRequest)
		render.JSON(w, r, map[string]string{"error": err.Error()})
		return
	}

	// Read and parse class file
	classFileRef := reva.StorageRef{StorageID: req.StorageID, Path: filepath.Join(resourcePath, classFileName)}
	content, err := s.storage.ReadFile(ctx, classFileRef)
	if err != nil {
		s.logger.Error().Err(err).Str("path", classFileRef.Path).Msg("failed to read class file")
		render.Status(r, http.StatusBadRequest)
		render.JSON(w, r, map[string]string{"error": fmt.Sprintf("failed to read %s: %v", classFileName, err)})
		return
	}

	students, err := reva.ParseClassFile(content)
	if err != nil {
		s.logger.Error().Err(err).Str("path", classFileRef.Path).Msg("failed to parse class file")
		render.Status(r, http.StatusBadRequest)
		render.JSON(w, r, map[string]string{"error": fmt.Sprintf("failed to parse %s: %v", classFileName, err)})
		return
	}

	if len(students) == 0 {
		render.Status(r, http.StatusBadRequest)
		render.JSON(w, r, map[string]string{"error": "Klassenliste ist leer oder enthält keine gültigen Kennungen"})
		return
	}

	// Set expiration
	expHours := req.ExpirationHours
	if expHours <= 0 {
		expHours = s.config.DefaultShareExpiration
	}
	expiresAt := time.Now().Add(time.Duration(expHours) * time.Hour)

	// Generate class distribution ID
	classID := uuid.New().String()

	// Get title from request or use folder name
	title := req.Title
	if title == "" {
		title = filepath.Base(resourcePath)
	}

	// Get instructor from context
	instructor := reva.GetUsername(ctx)
	if instructor == "" {
		instructor = "unknown"
	}

	// Create distribution record
	dist := &db.ClassDistribution{
		ID:               classID,
		SourceResourceID: req.ResourceID,
		InstructorID:     instructor,
		Title:            title,
		CreatedAt:        time.Now(),
	}
	if err := s.store.CreateDistribution(ctx, dist); err != nil {
		s.logger.Error().Err(err).Msg("failed to create distribution")
		render.Status(r, http.StatusInternalServerError)
		render.JSON(w, r, map[string]string{"error": "failed to create distribution"})
		return
	}

	// Create "class" subfolder for student folders
	classRef := reva.StorageRef{
		StorageID: req.StorageID,
		Path:      filepath.Join(resourcePath, "class"),
	}
	if err := s.storage.CreateDir(ctx, classRef); err != nil {
		s.logger.Warn().Err(err).Str("path", classRef.Path).Msg("failed to create class folder (may already exist)")
	}

	// Process each student
	var shares []*StudentShareInfo
	var sharesFileContent strings.Builder
	sharesFileContent.WriteString(fmt.Sprintf("# Shares für: %s\n", title))
	sharesFileContent.WriteString(fmt.Sprintf("# Erstellt: %s\n", time.Now().Format("2006-01-02 15:04:05")))
	sharesFileContent.WriteString(fmt.Sprintf("# Gültig bis: %s\n\n", expiresAt.Format("2006-01-02 15:04:05")))

	for _, studentID := range students {
		share, err := s.createStudentShare(ctx, ref, classRef, studentID, classID, expiresAt)
		if err != nil {
			s.logger.Error().Err(err).Str("student", studentID).Msg("failed to create share for student")
			continue
		}

		shares = append(shares, share)

		// Add to SHARES.md content (include password and WebDAV link)
		sharesFileContent.WriteString(fmt.Sprintf("%s:\n  Web: %s\n  WebDAV: %s\n  Passwort: %s\n\n", studentID, share.ShareLink, share.WebDAVLink, share.Password))
	}

	// Add progress URL to SHARES.md
	progressURL := fmt.Sprintf("%s/portal/admin/progress/%s", s.config.PublicURL, classID)
	sharesFileContent.WriteString("---\n\n")
	sharesFileContent.WriteString(fmt.Sprintf("**Fortschritt einsehen:** %s\n", progressURL))

	// Write SHARES.md using storage
	sharesFileRef := reva.StorageRef{StorageID: req.StorageID, Path: filepath.Join(resourcePath, "SHARES.md")}
	if err := s.storage.WriteFile(ctx, sharesFileRef, []byte(sharesFileContent.String())); err != nil {
		s.logger.Warn().Err(err).Str("path", sharesFileRef.Path).Msg("failed to write SHARES.md")
	}

	// Create quiz records for each quiz
	if len(req.Quizzes) > 0 {
		s.createQuizzes(ctx, classID, req.Quizzes)
	}

	response := ShareWithClassResponse{
		ClassID:      classID,
		StudentCount: len(shares),
		Shares:       shares,
	}

	render.Status(r, http.StatusOK)
	render.JSON(w, r, response)
}

// createStudentShare creates a share for a single student.
func (s *classesService) createStudentShare(
	ctx context.Context,
	sourceRef reva.StorageRef,
	classRef reva.StorageRef,
	studentID string,
	classID string,
	expiresAt time.Time,
) (*StudentShareInfo, error) {
	// Create student subfolder inside "class" folder
	studentFolderRef := reva.StorageRef{
		StorageID: classRef.StorageID,
		Path:      filepath.Join(classRef.Path, studentID),
	}

	if err := s.storage.CreateDir(ctx, studentFolderRef); err != nil {
		return nil, fmt.Errorf("failed to create student folder: %w", err)
	}

	// Copy contents from source folder (excluding CLASS.md and SHARES.md)
	if err := reva.CopyFolderContents(ctx, s.storage, sourceRef, studentFolderRef); err != nil {
		return nil, fmt.Errorf("failed to copy contents: %w", err)
	}

	// Generate password for the share (required by OpenCloud policy)
	password := generatePassword(12)

	// Create public share via storage (Reva or local mock)
	shareInfo, err := s.storage.CreatePublicShare(ctx, studentFolderRef, expiresAt, password)
	if err != nil {
		return nil, fmt.Errorf("failed to create share: %w", err)
	}

	// Create student if not exists (with NULL password - admin must set it)
	student, _ := s.store.GetStudent(ctx, studentID)
	if student == nil {
		// Create new student without password (admin must set it)
		s.store.CreateStudent(ctx, studentID, "")
	}

	// Save share to database
	share := &db.StudentShare{
		ID:                  uuid.New().String(),
		ClassDistributionID: classID,
		StudentID:           studentID,
		ShareToken:          shareInfo.Token,
		ShareLink:           shareInfo.URL,
		WebDAVLink:          shareInfo.WebDAVURL,
		Password:            password,
		FolderPath:          studentFolderRef.Path,
		ExpiresAt:           expiresAt,
		CreatedAt:           time.Now(),
	}

	if err := s.store.SaveShare(ctx, share); err != nil {
		return nil, fmt.Errorf("failed to save share: %w", err)
	}

	return &StudentShareInfo{
		StudentID:  studentID,
		ShareLink:  shareInfo.URL,
		WebDAVLink: shareInfo.WebDAVURL,
		Password:   password,
		FolderPath: studentFolderRef.Path,
		ExpiresAt:  expiresAt.Unix(),
	}, nil
}

// GetClassShares returns all shares for a class distribution.
func (s *classesService) GetClassShares(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	classID := chi.URLParam(r, "classId")

	shares, err := s.store.GetDistributionShares(ctx, classID)
	if err != nil {
		s.logger.Error().Err(err).Str("classId", classID).Msg("failed to get shares")
		render.Status(r, http.StatusInternalServerError)
		render.JSON(w, r, map[string]string{"error": "failed to get shares"})
		return
	}

	render.Status(r, http.StatusOK)
	render.JSON(w, r, shares)
}

// RevokeClassShares revokes all shares for a class distribution.
func (s *classesService) RevokeClassShares(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	classID := chi.URLParam(r, "classId")

	if err := s.store.RevokeDistributionShares(ctx, classID); err != nil {
		s.logger.Error().Err(err).Str("classId", classID).Msg("failed to revoke shares")
		render.Status(r, http.StatusInternalServerError)
		render.JSON(w, r, map[string]string{"error": "failed to revoke shares"})
		return
	}

	render.Status(r, http.StatusOK)
	render.JSON(w, r, map[string]string{"status": "revoked"})
}

// createQuizzes creates Quiz records (new architecture) for the distribution.
// One quiz per distribution, not per student. Only created if QuizJSON is provided.
func (s *classesService) createQuizzes(ctx context.Context, classID string, quizzes []QuizInput) {
	for _, quiz := range quizzes {
		// Skip if no quiz data (deployer didn't parse the .quiz file)
		if quiz.QuizJSON == "" {
			s.logger.Debug().Str("file", quiz.File).Msg("skipping quiz without quiz_json (legacy mode)")
			continue
		}

		// Set defaults
		quizType := quiz.Type
		if quizType == "" {
			quizType = "multiple-choice"
		}

		title := quiz.Title
		if title == "" {
			title = strings.TrimSuffix(quiz.File, ".quiz")
		}

		passingScore := quiz.PassingScore
		if passingScore <= 0 {
			passingScore = 0.6
		}

		// Create quiz record
		quizRecord := &db.Quiz{
			ID:              uuid.New().String(),
			DistributionID:  classID,
			Filename:        quiz.File,
			Title:           title,
			Type:            quizType,
			Author:          quiz.Author,
			Subject:         quiz.Subject,
			GradeLevel:      quiz.GradeLevel,
			QuizCreatedDate: quiz.CreatedDate,
			PassingScore:    passingScore,
			QuizJSON:        quiz.QuizJSON,
			RendererHTML:    quiz.RendererHTML,
			SourceHash:      quiz.SourceHash,
		}

		if err := s.store.CreateQuiz(ctx, quizRecord); err != nil {
			s.logger.Error().Err(err).
				Str("file", quiz.File).
				Str("distributionId", classID).
				Msg("failed to create quiz")
		} else {
			s.logger.Info().
				Str("quizId", quizRecord.ID).
				Str("file", quiz.File).
				Str("type", quizType).
				Msg("created quiz (v2 architecture)")
		}
	}
}

// generatePassword generates a random password that meets OpenCloud policy.
// Policy requires: lowercase, uppercase, digit, special character.
// Avoids @:?/ which break URI parsing for davs:// URLs.
func generatePassword(length int) string {
	const lower = "abcdefghijklmnopqrstuvwxyz"
	const upper = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	const digits = "0123456789"
	const special = "!#&*+-.=_~"  // URI-safe special chars (no @:?/% and $)
	const all = lower + upper + digits + special

	if length < 4 {
		length = 12
	}

	bytes := make([]byte, length)
	rand.Read(bytes)

	// Ensure at least one of each required type
	bytes[0] = lower[bytes[0]%byte(len(lower))]
	bytes[1] = upper[bytes[1]%byte(len(upper))]
	bytes[2] = digits[bytes[2]%byte(len(digits))]
	bytes[3] = special[bytes[3]%byte(len(special))]

	// Fill rest with random from all characters
	for i := 4; i < length; i++ {
		bytes[i] = all[bytes[i]%byte(len(all))]
	}

	// Shuffle to avoid predictable pattern
	for i := length - 1; i > 0; i-- {
		j := int(bytes[i]) % (i + 1)
		bytes[i], bytes[j] = bytes[j], bytes[i]
	}

	return string(bytes)
}

// generateToken generates a random token.
func generateToken(length int) string {
	bytes := make([]byte, length)
	rand.Read(bytes)
	return base64.URLEncoding.EncodeToString(bytes)[:length]
}
