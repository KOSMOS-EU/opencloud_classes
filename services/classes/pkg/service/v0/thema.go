package svc

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/render"
	"github.com/golang-jwt/jwt/v5"

	"github.com/nuTechnologies/opencloud_classes/pkg/reva"
	"github.com/nuTechnologies/opencloud_classes/pkg/service/v0/db"
)

// ThemaLaunchClaims represents the JWT claims for thema launch tokens.
type ThemaLaunchClaims struct {
	StudentID      string `json:"student_id"`
	DistributionID string `json:"distribution_id"`
	jwt.RegisteredClaims
}

// ThemaContent represents the rendered content of a learning topic.
type ThemaContent struct {
	Title       string      `json:"title"`
	Description string      `json:"description"` // seite.md content (markdown)
	Tasks       []ThemaTask `json:"tasks"`        // .task files parsed
}

// ThemaTask represents a single task within a learning topic.
type ThemaTask struct {
	Filename             string   `json:"filename"`
	Title                string   `json:"title"`
	Type                 string   `json:"type"`
	Description          string   `json:"description"`
	Duration             string   `json:"duration,omitempty"`
	SocialForm           string   `json:"socialForm,omitempty"`
	Submission           string   `json:"submission,omitempty"`
	RequiresConfirmation bool     `json:"requiresConfirmation,omitempty"`
	Attachments          []string `json:"attachments,omitempty"`
}

// TaskFileData represents the JSON structure of a .task file.
type TaskFileData struct {
	Title                string `json:"title"`
	Type                 string `json:"type"`
	Description          string `json:"description"`
	Duration             string `json:"duration,omitempty"`
	SocialForm           string `json:"socialForm,omitempty"`
	Submission           string `json:"submission,omitempty"`
	RequiresConfirmation bool   `json:"requiresConfirmation,omitempty"` // teacher must confirm completion
	Attachments          []struct {
		Name string `json:"name"`
		Path string `json:"path"`
	} `json:"attachments,omitempty"`
}

// generateThemaLaunchToken generates a JWT token for thema launch.
func (s *classesService) generateThemaLaunchToken(studentID, distributionID string) (string, error) {
	claims := ThemaLaunchClaims{
		StudentID:      studentID,
		DistributionID: distributionID,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(4 * time.Hour)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(s.config.Portal.JWTSecret))
}

// validateThemaLaunchToken validates a thema launch token.
func (s *classesService) validateThemaLaunchToken(tokenString string) (*ThemaLaunchClaims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &ThemaLaunchClaims{}, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return []byte(s.config.Portal.JWTSecret), nil
	})
	if err != nil {
		return nil, err
	}
	if claims, ok := token.Claims.(*ThemaLaunchClaims); ok && token.Valid {
		return claims, nil
	}
	return nil, fmt.Errorf("invalid token")
}

// ServeThema serves the thema content by reading seite.md + .task files from the space.
// GET /portal/thema/{distributionId}?token=<launch_token>
func (s *classesService) ServeThema(w http.ResponseWriter, r *http.Request) {
	distributionID := chi.URLParam(r, "distributionId")

	// Validate launch token
	tokenStr := r.URL.Query().Get("token")
	if tokenStr == "" {
		render.Status(r, http.StatusUnauthorized)
		render.JSON(w, r, map[string]string{"error": "token required"})
		return
	}

	claims, err := s.validateThemaLaunchToken(tokenStr)
	if err != nil {
		s.logger.Debug().Err(err).Msg("invalid thema launch token")
		render.Status(r, http.StatusUnauthorized)
		render.JSON(w, r, map[string]string{"error": "invalid token"})
		return
	}

	if claims.DistributionID != distributionID {
		render.Status(r, http.StatusForbidden)
		render.JSON(w, r, map[string]string{"error": "token does not match distribution"})
		return
	}

	// Get distribution to find source path
	dist, err := s.store.GetDistribution(r.Context(), distributionID)
	if err != nil || dist == nil {
		render.Status(r, http.StatusNotFound)
		render.JSON(w, r, map[string]string{"error": "thema not found"})
		return
	}

	if dist.Type != "learn" {
		render.Status(r, http.StatusBadRequest)
		render.JSON(w, r, map[string]string{"error": "not a learn distribution"})
		return
	}

	// Parse storageID:path from SourceResourceID
	storageID, resourcePath, ok := parseSourceRef(dist.SourceResourceID)
	if !ok {
		s.logger.Error().Str("source", dist.SourceResourceID).Msg("invalid source reference")
		render.Status(r, http.StatusInternalServerError)
		render.JSON(w, r, map[string]string{"error": "invalid source reference"})
		return
	}

	ctx := r.Context()
	ref := reva.StorageRef{StorageID: storageID, Path: resourcePath}

	// Read seite.md
	var description string
	seiteRef := reva.StorageRef{StorageID: storageID, Path: resourcePath + "/seite.md"}
	seiteContent, err := s.storage.ReadFile(ctx, seiteRef)
	if err != nil {
		s.logger.Debug().Err(err).Msg("no seite.md found (optional)")
	} else {
		description = string(seiteContent)
	}

	// List folder to find .task files
	files, err := s.storage.ListDir(ctx, ref)
	if err != nil {
		s.logger.Error().Err(err).Str("path", resourcePath).Msg("failed to list thema folder")
		render.Status(r, http.StatusInternalServerError)
		render.JSON(w, r, map[string]string{"error": "failed to read thema"})
		return
	}

	// Parse .task files
	var tasks []ThemaTask
	for _, f := range files {
		if f.IsDir || !strings.HasSuffix(strings.ToLower(f.Name), ".task") {
			continue
		}

		taskRef := reva.StorageRef{StorageID: storageID, Path: resourcePath + "/" + f.Name}
		taskContent, err := s.storage.ReadFile(ctx, taskRef)
		if err != nil {
			s.logger.Warn().Err(err).Str("file", f.Name).Msg("failed to read .task file")
			continue
		}

		var taskData TaskFileData
		if err := json.Unmarshal(taskContent, &taskData); err != nil {
			s.logger.Warn().Err(err).Str("file", f.Name).Msg("failed to parse .task file")
			continue
		}

		task := ThemaTask{
			Filename:             f.Name,
			Title:                taskData.Title,
			Type:                 taskData.Type,
			Description:          taskData.Description,
			Duration:             taskData.Duration,
			SocialForm:           taskData.SocialForm,
			Submission:           taskData.Submission,
			RequiresConfirmation: taskData.RequiresConfirmation,
		}
		for _, att := range taskData.Attachments {
			task.Attachments = append(task.Attachments, att.Name)
		}
		tasks = append(tasks, task)
	}

	content := ThemaContent{
		Title:       dist.Title,
		Description: description,
		Tasks:       tasks,
	}

	// Return JSON (the portal frontend renders it)
	render.Status(r, http.StatusOK)
	render.JSON(w, r, content)
}

// GetThemaContent returns thema content as JSON API for the portal SPA.
// GET /portal/api/thema/{distributionId}
// Auth: portal JWT (student session)
func (s *classesService) GetThemaContent(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	distributionID := chi.URLParam(r, "distributionId")

	studentID, ok := ctx.Value(ctxKeyStudentID).(string)
	if !ok || studentID == "" {
		render.Status(r, http.StatusUnauthorized)
		render.JSON(w, r, map[string]string{"error": "unauthorized"})
		return
	}

	// Verify student has access to this distribution
	dist, err := s.store.GetDistribution(ctx, distributionID)
	if err != nil || dist == nil {
		render.Status(r, http.StatusNotFound)
		render.JSON(w, r, map[string]string{"error": "thema not found"})
		return
	}

	if dist.Type != "learn" {
		render.Status(r, http.StatusBadRequest)
		render.JSON(w, r, map[string]string{"error": "not a learn distribution"})
		return
	}

	// Parse source reference
	storageID, resourcePath, ok := parseSourceRef(dist.SourceResourceID)
	if !ok {
		render.Status(r, http.StatusInternalServerError)
		render.JSON(w, r, map[string]string{"error": "invalid source"})
		return
	}

	ref := reva.StorageRef{StorageID: storageID, Path: resourcePath}

	// Read seite.md
	var description string
	seiteRef := reva.StorageRef{StorageID: storageID, Path: resourcePath + "/seite.md"}
	seiteContent, err := s.storage.ReadFile(ctx, seiteRef)
	if err == nil {
		description = string(seiteContent)
	}

	// List and parse .task files
	files, err := s.storage.ListDir(ctx, ref)
	if err != nil {
		render.Status(r, http.StatusInternalServerError)
		render.JSON(w, r, map[string]string{"error": "failed to read thema"})
		return
	}

	var tasks []ThemaTask
	for _, f := range files {
		if f.IsDir || !strings.HasSuffix(strings.ToLower(f.Name), ".task") {
			continue
		}

		taskRef := reva.StorageRef{StorageID: storageID, Path: resourcePath + "/" + f.Name}
		taskContent, err := s.storage.ReadFile(ctx, taskRef)
		if err != nil {
			continue
		}

		var taskData TaskFileData
		if err := json.Unmarshal(taskContent, &taskData); err != nil {
			continue
		}

		task := ThemaTask{
			Filename:             f.Name,
			Title:                taskData.Title,
			Type:                 taskData.Type,
			Description:          taskData.Description,
			Duration:             taskData.Duration,
			SocialForm:           taskData.SocialForm,
			Submission:           taskData.Submission,
			RequiresConfirmation: taskData.RequiresConfirmation,
		}
		for _, att := range taskData.Attachments {
			task.Attachments = append(task.Attachments, att.Name)
		}
		tasks = append(tasks, task)
	}

	render.Status(r, http.StatusOK)
	render.JSON(w, r, ThemaContent{
		Title:       dist.Title,
		Description: description,
		Tasks:       tasks,
	})
}

// CompleteTaskRequest is the request body for completing a task.
type CompleteTaskRequest struct {
	Completed bool `json:"completed"`
}

// RateThemaRequest is the request body for rating a thema.
type RateThemaRequest struct {
	Rating int `json:"rating"` // 1 = thumbs up, -1 = thumbs down
}

// TaskStatus represents the completion/confirmation state of a single task.
type TaskStatus struct {
	Completed   bool   `json:"completed"`
	ConfirmedBy string `json:"confirmedBy,omitempty"`
}

// StudentThemaStatus is returned alongside ThemaContent for the student view.
type StudentThemaStatus struct {
	Tasks  map[string]TaskStatus `json:"tasks"`  // taskFilename -> status
	Rating *int                  `json:"rating"` // nil, 1, or -1
}

// CompleteTask marks a task as completed or uncompleted.
// POST /portal/api/thema/{distributionId}/task/{filename}/complete
func (s *classesService) CompleteTask(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	distributionID := chi.URLParam(r, "distributionId")
	taskFilename := chi.URLParam(r, "filename")

	studentID, ok := ctx.Value(ctxKeyStudentID).(string)
	if !ok || studentID == "" {
		render.Status(r, http.StatusUnauthorized)
		render.JSON(w, r, map[string]string{"error": "unauthorized"})
		return
	}

	var req CompleteTaskRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		render.Status(r, http.StatusBadRequest)
		render.JSON(w, r, map[string]string{"error": "invalid request"})
		return
	}

	if req.Completed {
		if err := s.store.SetTaskCompleted(ctx, distributionID, studentID, taskFilename); err != nil {
			s.logger.Error().Err(err).Msg("failed to mark task completed")
			render.Status(r, http.StatusInternalServerError)
			render.JSON(w, r, map[string]string{"error": "failed to save"})
			return
		}
	} else {
		if err := s.store.SetTaskUncompleted(ctx, distributionID, studentID, taskFilename); err != nil {
			s.logger.Error().Err(err).Msg("failed to mark task uncompleted")
			render.Status(r, http.StatusInternalServerError)
			render.JSON(w, r, map[string]string{"error": "failed to save"})
			return
		}
	}

	render.Status(r, http.StatusOK)
	render.JSON(w, r, map[string]string{"status": "ok"})
}

// RateThema sets a thumbs up/down rating for a thema.
// POST /portal/api/thema/{distributionId}/rate
func (s *classesService) RateThema(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	distributionID := chi.URLParam(r, "distributionId")

	studentID, ok := ctx.Value(ctxKeyStudentID).(string)
	if !ok || studentID == "" {
		render.Status(r, http.StatusUnauthorized)
		render.JSON(w, r, map[string]string{"error": "unauthorized"})
		return
	}

	var req RateThemaRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		render.Status(r, http.StatusBadRequest)
		render.JSON(w, r, map[string]string{"error": "invalid request"})
		return
	}

	if req.Rating != 1 && req.Rating != -1 {
		render.Status(r, http.StatusBadRequest)
		render.JSON(w, r, map[string]string{"error": "rating must be 1 or -1"})
		return
	}

	if err := s.store.SetThemaRating(ctx, distributionID, studentID, req.Rating); err != nil {
		s.logger.Error().Err(err).Msg("failed to save thema rating")
		render.Status(r, http.StatusInternalServerError)
		render.JSON(w, r, map[string]string{"error": "failed to save"})
		return
	}

	render.Status(r, http.StatusOK)
	render.JSON(w, r, map[string]string{"status": "ok"})
}

// GetThemaStatus returns the student's progress and rating for a thema.
// GET /portal/api/thema/{distributionId}/status
func (s *classesService) GetThemaStatus(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	distributionID := chi.URLParam(r, "distributionId")

	studentID, ok := ctx.Value(ctxKeyStudentID).(string)
	if !ok || studentID == "" {
		render.Status(r, http.StatusUnauthorized)
		render.JSON(w, r, map[string]string{"error": "unauthorized"})
		return
	}

	// Get task completions + confirmations
	results, err := s.store.GetTaskResults(ctx, distributionID, studentID)
	tasks := make(map[string]TaskStatus)
	if err == nil {
		for _, tr := range results {
			tasks[tr.TaskFilename] = TaskStatus{
				Completed:   tr.IsCompleted,
				ConfirmedBy: tr.ConfirmedBy,
			}
		}
	}

	// Get rating
	var rating *int
	themaRating, err := s.store.GetThemaRating(ctx, distributionID, studentID)
	if err == nil && themaRating != nil {
		rating = &themaRating.Rating
	}

	render.Status(r, http.StatusOK)
	render.JSON(w, r, StudentThemaStatus{
		Tasks:  tasks,
		Rating: rating,
	})
}

// ConfirmTaskRequest is the request body for teacher confirmation.
type ConfirmTaskRequest struct {
	Confirmed bool `json:"confirmed"`
}

// AdminConfirmTask allows a teacher to confirm (or unconfirm) a student's task completion.
// POST /portal/admin/api/thema/{distributionId}/confirm/{studentId}/{filename}
func (s *classesService) AdminConfirmTask(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	distributionID := chi.URLParam(r, "distributionId")
	studentID := chi.URLParam(r, "studentId")
	taskFilename := chi.URLParam(r, "filename")

	// Get teacher identity from admin session
	teacherID := "admin"
	if session := s.getAdminSession(r); session != nil {
		teacherID = session.Username
	}

	var req ConfirmTaskRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		render.Status(r, http.StatusBadRequest)
		render.JSON(w, r, map[string]string{"error": "invalid request"})
		return
	}

	if req.Confirmed {
		if err := s.store.ConfirmTask(ctx, distributionID, studentID, taskFilename, teacherID); err != nil {
			s.logger.Error().Err(err).Msg("failed to confirm task")
			render.Status(r, http.StatusInternalServerError)
			render.JSON(w, r, map[string]string{"error": "failed to confirm"})
			return
		}
		s.logger.Info().
			Str("teacher", teacherID).
			Str("student", studentID).
			Str("task", taskFilename).
			Msg("task confirmed by teacher")
	} else {
		if err := s.store.UnconfirmTask(ctx, distributionID, studentID, taskFilename); err != nil {
			s.logger.Error().Err(err).Msg("failed to unconfirm task")
			render.Status(r, http.StatusInternalServerError)
			render.JSON(w, r, map[string]string{"error": "failed to unconfirm"})
			return
		}
	}

	render.Status(r, http.StatusOK)
	render.JSON(w, r, map[string]string{"status": "ok"})
}

// AdminConfirmTask uses s.getAdminSession for teacher identity (defined in admin_oidc.go).

// AdminGetThemaProgress returns the progress matrix for a learn distribution (admin).
// GET /portal/admin/api/thema/{distributionId}/progress
func (s *classesService) AdminGetThemaProgress(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	distributionID := chi.URLParam(r, "distributionId")

	dist, err := s.store.GetDistribution(ctx, distributionID)
	if err != nil || dist == nil {
		render.Status(r, http.StatusNotFound)
		render.JSON(w, r, map[string]string{"error": "distribution not found"})
		return
	}

	// Get all task results
	taskResults, err := s.store.GetAllTaskResults(ctx, distributionID)
	if err != nil {
		render.Status(r, http.StatusInternalServerError)
		render.JSON(w, r, map[string]string{"error": "failed to load results"})
		return
	}

	// Get all ratings
	ratings, err := s.store.GetThemaRatings(ctx, distributionID)
	if err != nil {
		render.Status(r, http.StatusInternalServerError)
		render.JSON(w, r, map[string]string{"error": "failed to load ratings"})
		return
	}

	// Get students in this distribution
	shares, err := s.store.GetDistributionShares(ctx, distributionID)
	if err != nil {
		render.Status(r, http.StatusInternalServerError)
		render.JSON(w, r, map[string]string{"error": "failed to load shares"})
		return
	}

	// Build task list from results (unique filenames)
	taskSet := make(map[string]bool)
	for _, r := range taskResults {
		taskSet[r.TaskFilename] = true
	}
	var taskFilenames []string
	for fn := range taskSet {
		taskFilenames = append(taskFilenames, fn)
	}

	// Build completions map: studentID -> taskFilename -> done
	completions := make(map[string]map[string]bool)
	for _, r := range taskResults {
		if _, ok := completions[r.StudentID]; !ok {
			completions[r.StudentID] = make(map[string]bool)
		}
		completions[r.StudentID][r.TaskFilename] = r.IsCompleted
	}

	// Build rating map
	ratingMap := make(map[string]int)
	ratingUp, ratingDown := 0, 0
	for _, r := range ratings {
		ratingMap[r.StudentID] = r.Rating
		if r.Rating == 1 {
			ratingUp++
		} else {
			ratingDown++
		}
	}

	// Build student progress
	var students []db.ThemaProgress
	for _, share := range shares {
		completedCount := 0
		if cm, ok := completions[share.StudentID]; ok {
			for _, done := range cm {
				if done {
					completedCount++
				}
			}
		}
		sp := db.ThemaProgress{
			StudentID:      share.StudentID,
			TotalTasks:     len(taskFilenames),
			CompletedTasks: completedCount,
		}
		if rating, ok := ratingMap[share.StudentID]; ok {
			sp.Rating = &rating
		}
		students = append(students, sp)
	}

	render.Status(r, http.StatusOK)
	render.JSON(w, r, db.ThemaProgressMatrix{
		DistributionID: distributionID,
		Title:          dist.Title,
		TaskFilenames:  taskFilenames,
		Students:       students,
		Completions:    completions,
		RatingUp:       ratingUp,
		RatingDown:     ratingDown,
	})
}

// parseSourceRef parses "storageID:path" format.
func parseSourceRef(ref string) (storageID, path string, ok bool) {
	idx := strings.Index(ref, ":")
	if idx < 0 {
		return "", "", false
	}
	return ref[:idx], ref[idx+1:], true
}
