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
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/render"
	"github.com/google/uuid"

	"github.com/nuTechnologies/opencloud_classes/pkg/reva"
	"github.com/nuTechnologies/opencloud_classes/pkg/screencast"
	"github.com/nuTechnologies/opencloud_classes/pkg/service/v0/db"
)

// PreviewRequest is the request body for previewing a class distribution.
type PreviewRequest struct {
	StorageID    string `json:"storage_id"`
	ResourcePath string `json:"resource_path"`
	ClassFile    string `json:"class_file,omitempty"` // Selected class from .classes/ (optional, triggers student list load)
}

// PreviewResponse contains the preview information for a class distribution.
type PreviewResponse struct {
	ClassFile         string      `json:"classFile"`
	ClassFromSpace    bool        `json:"classFromSpace"`    // true if class file comes from .classes/ in space root
	AvailableClasses  []string    `json:"availableClasses"`  // All .md files in .classes/ for selectbox
	Students          []string    `json:"students"`
	StudentCount      int         `json:"studentCount"`
	SuggestedTaskName string      `json:"suggestedTaskName"`
	Quizzes           []QuizInput `json:"quizzes,omitempty"` // Detected quiz files
}

// ShareWithClassRequest is the request body for sharing with a class.
type ShareWithClassRequest struct {
	StorageID        string      `json:"storage_id"`
	ResourceID       string      `json:"resource_id"`
	ResourcePath     string      `json:"resource_path"`                // Alternative: direct path to folder
	ClassFile        string      `json:"class_file,omitempty"`         // Selected class file from .classes/
	ReadOnly         *bool       `json:"readonly,omitempty"`           // true = read-only share on original (default), false = duplicate
	ExpirationHours  int         `json:"expiration_hours,omitempty"`
	Title            string      `json:"title,omitempty"`
	Quizzes          []QuizInput `json:"quizzes,omitempty"`            // Quiz files detected by deployer
	EnableScreencast bool        `json:"enable_screencast,omitempty"`  // Enable screen sharing for this distribution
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
	RoomCode     string              `json:"roomCode,omitempty"` // Screencast room code if enabled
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
// If no class_file is specified, returns available classes from .classes/ for selectbox.
// If class_file is specified, loads students from that class.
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

	ref := reva.StorageRef{StorageID: req.StorageID, Path: req.ResourcePath}

	// Always list available classes from .classes/ in space root
	availableClasses, _ := reva.FindSpaceClassFiles(ctx, s.storage, req.StorageID)

	// Determine which class file to use
	var classFile, classFilePath string
	var classFromSpace bool

	if req.ClassFile != "" {
		// User selected a class from .classes/
		classFile = req.ClassFile
		classFilePath = filepath.Join("/.classes", req.ClassFile)
		classFromSpace = true
	} else if len(availableClasses) > 0 {
		// .classes/ exists with entries — return list for user to select (no auto-pick)
		render.Status(r, http.StatusOK)
		render.JSON(w, r, PreviewResponse{
			AvailableClasses:  availableClasses,
			SuggestedTaskName: filepath.Base(req.ResourcePath),
		})
		return
	} else {
		// No .classes/ — legacy: scan folder for local .class file
		scanResult, err := reva.ScanFolder(ctx, s.storage, ref)
		if err != nil {
			s.logger.Error().Err(err).Str("path", req.ResourcePath).Msg("no class files found")
			render.Status(r, http.StatusBadRequest)
			render.JSON(w, r, map[string]string{"error": err.Error()})
			return
		}
		classFile = scanResult.ClassFile
		classFilePath = scanResult.ClassFilePath
		classFromSpace = scanResult.ClassFromSpace
	}

	s.logger.Info().
		Str("classFile", classFile).
		Bool("fromSpace", classFromSpace).
		Int("availableClasses", len(availableClasses)).
		Msg("preview: class file resolved")

	// Read and parse selected class file
	classFileRef := reva.StorageRef{StorageID: req.StorageID, Path: classFilePath}
	content, err := s.storage.ReadFile(ctx, classFileRef)
	if err != nil {
		s.logger.Error().Err(err).Str("path", classFilePath).Msg("failed to read class file")
		render.Status(r, http.StatusBadRequest)
		render.JSON(w, r, map[string]string{"error": fmt.Sprintf("failed to read %s: %v", classFile, err)})
		return
	}

	students, err := reva.ParseClassFile(content)
	if err != nil {
		render.Status(r, http.StatusBadRequest)
		render.JSON(w, r, map[string]string{"error": fmt.Sprintf("failed to parse %s: %v", classFile, err)})
		return
	}

	// Scan for quiz files in the resource folder
	scanResult, _ := reva.ScanFolder(ctx, s.storage, ref)
	var quizFiles []string
	if scanResult != nil {
		quizFiles = scanResult.QuizFiles
	}
	quizzes := s.parseQuizFiles(ctx, ref, quizFiles)

	response := PreviewResponse{
		ClassFile:         classFile,
		ClassFromSpace:    classFromSpace,
		AvailableClasses:  availableClasses,
		Students:          students,
		StudentCount:      len(students),
		SuggestedTaskName: filepath.Base(req.ResourcePath),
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

// getDefaultQuizRenderer reads the default quiz renderer from static file.
// Falls back to a minimal embedded template if the file is not found.
func getDefaultQuizRenderer() string {
	// Try to read from static file
	content, err := os.ReadFile(filepath.Join("static", "portal", "multiple-choice.quizx"))
	if err == nil {
		return string(content)
	}

	// Fallback: minimal embedded template
	return `<!DOCTYPE html>
<html lang="de">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>Quiz</title>
    <link rel="stylesheet" href="/portal/static/quiz.css">
</head>
<body>
    <div id="quiz-container"></div>
    <script>
        const QUIZ_DATA = {{QUIZ_DATA}};
        const QUIZ_ID = '{{QUIZ_ID}}';
        const STUDENT_ID = '{{STUDENT_ID}}';
        const SUBMIT_URL = '{{SUBMIT_URL}}';
        const TOKEN = '{{TOKEN}}';
    </script>
    <script src="/portal/static/quiz.js"></script>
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

	// Determine readonly mode (default: true)
	readOnly := true
	if req.ReadOnly != nil {
		readOnly = *req.ReadOnly
	}

	// Create storage reference
	ref := reva.StorageRef{StorageID: req.StorageID, Path: resourcePath}

	// Resolve class file
	var classFile, classFilePath string
	if req.ClassFile != "" {
		// User selected a class from .classes/
		classFile = req.ClassFile
		classFilePath = filepath.Join("/.classes", req.ClassFile)
	} else {
		// Legacy: scan folder for .class file
		scanResult, err := reva.ScanFolder(ctx, s.storage, ref)
		if err != nil {
			s.logger.Error().Err(err).Str("path", resourcePath).Msg("failed to find class file")
			render.Status(r, http.StatusBadRequest)
			render.JSON(w, r, map[string]string{"error": err.Error()})
			return
		}
		classFile = scanResult.ClassFile
		classFilePath = scanResult.ClassFilePath
	}

	s.logger.Info().
		Str("classFile", classFile).
		Bool("readonly", readOnly).
		Msg("sharing with class")

	// Read and parse class file
	classFileRef := reva.StorageRef{StorageID: req.StorageID, Path: classFilePath}
	content, err := s.storage.ReadFile(ctx, classFileRef)
	if err != nil {
		s.logger.Error().Err(err).Str("path", classFileRef.Path).Msg("failed to read class file")
		render.Status(r, http.StatusBadRequest)
		render.JSON(w, r, map[string]string{"error": fmt.Sprintf("failed to read %s: %v", classFile, err)})
		return
	}

	students, err := reva.ParseClassFile(content)
	if err != nil {
		s.logger.Error().Err(err).Str("path", classFileRef.Path).Msg("failed to parse class file")
		render.Status(r, http.StatusBadRequest)
		render.JSON(w, r, map[string]string{"error": fmt.Sprintf("failed to parse %s: %v", classFile, err)})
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

	// Create screencast room if enabled
	var roomCode string
	if req.EnableScreencast {
		roomCode = screencast.GenerateRoomCode()
		room := &db.ScreencastRoom{
			ID:             uuid.New().String(),
			DistributionID: classID,
			RoomCode:       roomCode,
			InstructorID:   instructor,
			IsActive:       false,
		}
		if err := s.store.CreateScreencastRoom(ctx, room); err != nil {
			s.logger.Warn().Err(err).Msg("failed to create screencast room")
			roomCode = "" // Don't fail the whole request
		} else {
			s.logger.Info().Str("roomCode", roomCode).Str("classId", classID).Msg("screencast room created")
		}
	}

	// Process each student
	var shares []*StudentShareInfo
	var sharesFileContent strings.Builder
	sharesFileContent.WriteString(fmt.Sprintf("# Shares für: %s\n", title))
	sharesFileContent.WriteString(fmt.Sprintf("# Modus: %s\n", map[bool]string{true: "Nur bereitstellen (read-only)", false: "Duplizieren (schreibbar)"}[readOnly]))
	sharesFileContent.WriteString(fmt.Sprintf("# Erstellt: %s\n", time.Now().Format("2006-01-02 15:04:05")))
	sharesFileContent.WriteString(fmt.Sprintf("# Gültig bis: %s\n\n", expiresAt.Format("2006-01-02 15:04:05")))

	if readOnly {
		// Read-only mode: create a single public share on the original folder
		// and give each student the same read-only link
		password := generatePassword(12)
		shareInfo, err := s.storage.CreatePublicShare(ctx, ref, expiresAt, password)
		if err != nil {
			s.logger.Error().Err(err).Str("path", resourcePath).Msg("failed to create read-only share")
			render.Status(r, http.StatusInternalServerError)
			render.JSON(w, r, map[string]string{"error": "failed to create share"})
			return
		}

		for _, studentID := range students {
			// Create student if not exists
			student, _ := s.store.GetStudent(ctx, studentID)
			if student == nil {
				s.store.CreateStudent(ctx, studentID, "")
			}

			share := &StudentShareInfo{
				StudentID:  studentID,
				ShareLink:  shareInfo.URL,
				WebDAVLink: shareInfo.WebDAVURL,
				Password:   password,
				FolderPath: resourcePath,
				ExpiresAt:  expiresAt.Unix(),
			}
			shares = append(shares, share)

			// Save to DB
			dbShare := &db.StudentShare{
				ID:                  uuid.New().String(),
				ClassDistributionID: classID,
				StudentID:           studentID,
				ShareToken:          shareInfo.Token,
				ShareLink:           shareInfo.URL,
				WebDAVLink:          shareInfo.WebDAVURL,
				Password:            password,
				FolderPath:          resourcePath,
				ExpiresAt:           expiresAt,
				CreatedAt:           time.Now(),
			}
			if err := s.store.SaveShare(ctx, dbShare); err != nil {
				s.logger.Error().Err(err).Str("student", studentID).Msg("failed to save share")
			}

			sharesFileContent.WriteString(fmt.Sprintf("%s:\n  Web: %s\n  Passwort: %s\n\n", studentID, shareInfo.URL, password))
		}
	} else {
		// Duplicate mode: create individual writable copies for each student
		classRef := reva.StorageRef{
			StorageID: req.StorageID,
			Path:      filepath.Join(resourcePath, "class"),
		}
		if err := s.storage.CreateDir(ctx, classRef); err != nil {
			s.logger.Warn().Err(err).Str("path", classRef.Path).Msg("failed to create class folder (may already exist)")
		}

		for _, studentID := range students {
			share, err := s.createStudentShare(ctx, ref, classRef, studentID, classID, expiresAt)
			if err != nil {
				s.logger.Error().Err(err).Str("student", studentID).Msg("failed to create share for student")
				continue
			}
			shares = append(shares, share)
			sharesFileContent.WriteString(fmt.Sprintf("%s:\n  Web: %s\n  WebDAV: %s\n  Passwort: %s\n\n", studentID, share.ShareLink, share.WebDAVLink, share.Password))
		}
	}

	// Add progress URL to SHARES.md
	progressURL := fmt.Sprintf("%s/portal/admin/progress/%s", s.config.PublicURL, classID)
	sharesFileContent.WriteString("---\n\n")
	sharesFileContent.WriteString(fmt.Sprintf("**Fortschritt einsehen:** %s\n", progressURL))

	// Add screencast room code if enabled
	if roomCode != "" {
		screencastURL := fmt.Sprintf("%s/portal/screencast/%s", s.config.PublicURL, roomCode)
		sharesFileContent.WriteString(fmt.Sprintf("**Bildschirmübertragung:** %s (Code: %s)\n", screencastURL, roomCode))
	}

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
		RoomCode:     roomCode,
	}

	render.Status(r, http.StatusOK)
	render.JSON(w, r, response)
}

// ShareThemaRequest is the request body for sharing a learning topic.
type ShareThemaRequest struct {
	StorageID       string `json:"storage_id"`
	ResourcePath    string `json:"resource_path"`
	ClassFile       string `json:"class_file,omitempty"` // Selected class file from .classes/
	Title           string `json:"title,omitempty"`
	ExpirationHours int    `json:"expiration_hours,omitempty"`
}

// ShareThemaResponse is the response for sharing a learning topic.
type ShareThemaResponse struct {
	ClassID      string `json:"classId"`
	StudentCount int    `json:"studentCount"`
}

// ShareThema handles the "share learning topic" operation.
// No public link — classes renders the thema content itself from the space.
// Students see a "Thema" button in their assignment that opens the classes thema renderer.
func (s *classesService) ShareThema(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	var req ShareThemaRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.logger.Error().Err(err).Msg("failed to decode share thema request")
		render.Status(r, http.StatusBadRequest)
		render.JSON(w, r, map[string]string{"error": "invalid request body"})
		return
	}

	if req.ResourcePath == "" {
		render.Status(r, http.StatusBadRequest)
		render.JSON(w, r, map[string]string{"error": "resource_path is required"})
		return
	}

	ref := reva.StorageRef{StorageID: req.StorageID, Path: req.ResourcePath}

	// Resolve class file
	var classFile, classFilePath string
	if req.ClassFile != "" {
		classFile = req.ClassFile
		classFilePath = filepath.Join("/.classes", req.ClassFile)
	} else {
		scanResult, err := reva.ScanFolder(ctx, s.storage, ref)
		if err != nil {
			s.logger.Error().Err(err).Str("path", req.ResourcePath).Msg("failed to find class file for thema")
			render.Status(r, http.StatusBadRequest)
			render.JSON(w, r, map[string]string{"error": err.Error()})
			return
		}
		classFile = scanResult.ClassFile
		classFilePath = scanResult.ClassFilePath
	}

	// Read and parse class file
	classFileRef := reva.StorageRef{StorageID: req.StorageID, Path: classFilePath}
	content, err := s.storage.ReadFile(ctx, classFileRef)
	if err != nil {
		s.logger.Error().Err(err).Str("path", classFilePath).Msg("failed to read class file")
		render.Status(r, http.StatusBadRequest)
		render.JSON(w, r, map[string]string{"error": fmt.Sprintf("failed to read %s: %v", classFile, err)})
		return
	}

	students, err := reva.ParseClassFile(content)
	if err != nil {
		render.Status(r, http.StatusBadRequest)
		render.JSON(w, r, map[string]string{"error": fmt.Sprintf("failed to parse %s: %v", classFile, err)})
		return
	}

	if len(students) == 0 {
		render.Status(r, http.StatusBadRequest)
		render.JSON(w, r, map[string]string{"error": "Klassenliste ist leer"})
		return
	}

	// Set expiration
	expHours := req.ExpirationHours
	if expHours <= 0 {
		expHours = s.config.DefaultShareExpiration
	}
	expiresAt := time.Now().Add(time.Duration(expHours) * time.Hour)

	// Title from request or folder name
	title := req.Title
	if title == "" {
		title = filepath.Base(req.ResourcePath)
	}

	// Get instructor
	instructor := reva.GetUsername(ctx)
	if instructor == "" {
		instructor = "unknown"
	}

	// Create distribution record with type "learn"
	// SourceResourceID stores storageID:path so the thema renderer can fetch content later
	classID := uuid.New().String()
	dist := &db.ClassDistribution{
		ID:               classID,
		SourceResourceID: req.StorageID + ":" + req.ResourcePath,
		InstructorID:     instructor,
		Title:            title,
		Type:             "learn",
		CreatedAt:        time.Now(),
	}
	if err := s.store.CreateDistribution(ctx, dist); err != nil {
		s.logger.Error().Err(err).Msg("failed to create distribution")
		render.Status(r, http.StatusInternalServerError)
		render.JSON(w, r, map[string]string{"error": "failed to create distribution"})
		return
	}

	// Create share record for each student (no public link — classes renders content itself)
	for _, studentID := range students {
		student, _ := s.store.GetStudent(ctx, studentID)
		if student == nil {
			s.store.CreateStudent(ctx, studentID, "")
		}

		share := &db.StudentShare{
			ID:                  uuid.New().String(),
			ClassDistributionID: classID,
			StudentID:           studentID,
			ShareToken:          classID, // use distribution ID as reference token
			ShareLink:           fmt.Sprintf("%s/portal/thema/%s", s.config.PublicURL, classID),
			WebDAVLink:          "",
			Password:            "",
			FolderPath:          req.ResourcePath,
			ExpiresAt:           expiresAt,
			CreatedAt:           time.Now(),
		}
		if err := s.store.SaveShare(ctx, share); err != nil {
			s.logger.Error().Err(err).Str("student", studentID).Msg("failed to save learn share")
		}
	}

	s.logger.Info().
		Str("classId", classID).
		Str("title", title).
		Int("students", len(students)).
		Str("source", req.StorageID+":"+req.ResourcePath).
		Msg("thema shared with class (classes renders content)")

	render.Status(r, http.StatusOK)
	render.JSON(w, r, ShareThemaResponse{
		ClassID:      classID,
		StudentCount: len(students),
	})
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
