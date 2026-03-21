package svc

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/render"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/nuTechnologies/opencloud_classes/pkg/service/v0/db"
)

// QuizLaunchClaims represents the JWT claims for quiz launch tokens.
type QuizLaunchClaims struct {
	StudentID string `json:"student_id"`
	QuizID    string `json:"quiz_id"`
	ShareID   string `json:"share_id"`
	jwt.RegisteredClaims
}

// QuizSubmitRequest represents a quiz submission.
type QuizSubmitRequest struct {
	Answers  map[string]interface{} `json:"answers"`
	Score    float64                `json:"score"`
	Duration int                    `json:"duration_seconds"`
}

// QuizSubmitResponse represents the response after submitting a quiz.
type QuizSubmitResponse struct {
	ResultID    string   `json:"result_id"`
	Score       float64  `json:"score"`
	Passed      bool     `json:"passed"`
	Message     string   `json:"message"`
}


// generateQuizLaunchToken generates a JWT token for quiz launch.
func (s *classesService) generateQuizLaunchToken(studentID, quizID, shareID string) (string, error) {
	claims := QuizLaunchClaims{
		StudentID: studentID,
		QuizID:    quizID,
		ShareID:   shareID,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(2 * time.Hour)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			ID:        uuid.New().String(),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(s.config.Portal.JWTSecret))
}

// validateQuizLaunchToken validates a quiz launch token.
func (s *classesService) validateQuizLaunchToken(tokenString string) (*QuizLaunchClaims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &QuizLaunchClaims{}, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return []byte(s.config.Portal.JWTSecret), nil
	})
	if err != nil {
		return nil, err
	}

	if claims, ok := token.Claims.(*QuizLaunchClaims); ok && token.Valid {
		return claims, nil
	}
	return nil, fmt.Errorf("invalid token")
}


// AdminGetProgress returns the progress matrix for the heatmap.
func (s *classesService) AdminGetProgress(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	distributionID := r.URL.Query().Get("distribution_id")

	matrix, err := s.store.GetProgressMatrix(ctx, distributionID)
	if err != nil {
		s.logger.Error().Err(err).Msg("failed to get progress matrix")
		render.Status(r, http.StatusInternalServerError)
		render.JSON(w, r, map[string]string{"error": "failed to get progress data"})
		return
	}

	render.Status(r, http.StatusOK)
	render.JSON(w, r, matrix)
}

// AdminExportProgress exports progress data as CSV.
func (s *classesService) AdminExportProgress(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	distributionID := r.URL.Query().Get("distribution_id")

	matrix, err := s.store.GetProgressMatrix(ctx, distributionID)
	if err != nil {
		s.logger.Error().Err(err).Msg("failed to get progress matrix")
		render.Status(r, http.StatusInternalServerError)
		render.JSON(w, r, map[string]string{"error": "failed to get progress data"})
		return
	}

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", "attachment; filename=progress.csv")

	// Write CSV header
	fmt.Fprint(w, "Schüler")
	for _, quiz := range matrix.Quizzes {
		fmt.Fprintf(w, ",%s", quiz.Title)
	}
	fmt.Fprintln(w)

	// Write data rows
	for i, student := range matrix.Students {
		fmt.Fprint(w, student.ID)
		for j := range matrix.Quizzes {
			cell := matrix.Matrix[i][j]
			if cell.Score != nil {
				fmt.Fprintf(w, ",%.0f%%", *cell.Score*100)
			} else {
				fmt.Fprint(w, ",-")
			}
		}
		fmt.Fprintln(w)
	}
}

// ========== Quiz Architecture ==========
// Uses quizzes table with quiz_json and renderer_html stored in DB

// ServeQuizV2 serves a quiz using the renderer_html from the database.
// GET /portal/quiz/v2/{quizId}
func (s *classesService) ServeQuizV2(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	quizID := chi.URLParam(r, "quizId")
	tokenString := r.URL.Query().Get("token")

	// Get quiz from database
	quiz, err := s.store.GetQuiz(ctx, quizID)
	if err != nil {
		s.logger.Error().Err(err).Str("quizId", quizID).Msg("failed to get quiz")
		render.Status(r, http.StatusInternalServerError)
		render.JSON(w, r, map[string]string{"error": "failed to get quiz"})
		return
	}
	if quiz == nil {
		render.Status(r, http.StatusNotFound)
		render.JSON(w, r, map[string]string{"error": "quiz not found"})
		return
	}

	// Validate token and get student info
	var studentID string
	if tokenString != "" {
		claims, err := s.validateQuizLaunchToken(tokenString)
		if err == nil && claims.QuizID == quizID {
			studentID = claims.StudentID
		}
	}
	// If no valid token, try to get student from session
	if studentID == "" {
		if id, ok := ctx.Value(ctxKeyStudentID).(string); ok {
			studentID = id
		}
	}
	if studentID == "" {
		studentID = "anonymous"
	}

	// Check if student already completed this quiz
	existingResult, _ := s.store.GetQuizResult(ctx, quizID, studentID)
	if existingResult != nil && existingResult.IsCompleted {
		s.renderQuizCompleted(w, quiz.Title, existingResult)
		return
	}

	// Generate submit token
	submitToken, err := s.generateQuizLaunchToken(studentID, quizID, "")
	if err != nil {
		s.logger.Error().Err(err).Msg("failed to generate submit token")
		render.Status(r, http.StatusInternalServerError)
		render.JSON(w, r, map[string]string{"error": "failed to generate token"})
		return
	}

	// Parse quiz JSON and prepare for client (without correct answers)
	var quizDef QuizDefinition
	if err := json.Unmarshal([]byte(quiz.QuizJSON), &quizDef); err != nil {
		s.logger.Error().Err(err).Msg("failed to parse quiz JSON")
		render.Status(r, http.StatusInternalServerError)
		render.JSON(w, r, map[string]string{"error": "quiz data corrupt"})
		return
	}
	clientQuiz := QuizToClientJSON(&quizDef)
	clientQuizBytes, _ := json.Marshal(clientQuiz)

	// Build the HTML with injected variables
	submitURL := fmt.Sprintf("/portal/quiz/v2/%s/submit", quizID)

	// Use stored renderer or fallback to default
	html := quiz.RendererHTML
	if html == "" {
		html = getDefaultQuizRenderer()
	}
	html = strings.Replace(html, "{{QUIZ_DATA}}", string(clientQuizBytes), 1)
	html = strings.Replace(html, "{{QUIZ_ID}}", quizID, 1)
	html = strings.Replace(html, "{{STUDENT_ID}}", studentID, 1)
	html = strings.Replace(html, "{{SUBMIT_URL}}", submitURL, 1)
	html = strings.Replace(html, "{{TOKEN}}", submitToken, 1)

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte(html))
}

// SubmitQuizV2 handles quiz submission with server-side scoring.
// POST /portal/quiz/v2/{quizId}/submit
func (s *classesService) SubmitQuizV2(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	quizID := chi.URLParam(r, "quizId")

	var req struct {
		Answers         map[string]interface{} `json:"answers"`
		DurationSeconds int                    `json:"duration_seconds"`
		Token           string                 `json:"token"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		render.Status(r, http.StatusBadRequest)
		render.JSON(w, r, map[string]string{"error": "invalid request body"})
		return
	}

	// Validate token
	claims, err := s.validateQuizLaunchToken(req.Token)
	if err != nil {
		render.Status(r, http.StatusUnauthorized)
		render.JSON(w, r, map[string]string{"error": "invalid or expired token"})
		return
	}
	if claims.QuizID != quizID {
		render.Status(r, http.StatusForbidden)
		render.JSON(w, r, map[string]string{"error": "token does not match quiz"})
		return
	}

	studentID := claims.StudentID

	// Get quiz from database
	quiz, err := s.store.GetQuiz(ctx, quizID)
	if err != nil || quiz == nil {
		render.Status(r, http.StatusNotFound)
		render.JSON(w, r, map[string]string{"error": "quiz not found"})
		return
	}

	// Parse quiz JSON to get correct answers
	var quizDef QuizDefinition
	if err := json.Unmarshal([]byte(quiz.QuizJSON), &quizDef); err != nil {
		s.logger.Error().Err(err).Msg("failed to parse quiz JSON")
		render.Status(r, http.StatusInternalServerError)
		render.JSON(w, r, map[string]string{"error": "quiz data corrupt"})
		return
	}

	// Calculate score server-side
	score, _ := CalculateScore(&quizDef, req.Answers)
	passed := score >= quiz.PassingScore

	// Get existing result to update attempt count
	existingResult, _ := s.store.GetQuizResult(ctx, quizID, studentID)
	attemptCount := 1
	var firstAttemptAt *time.Time
	now := time.Now()

	if existingResult != nil {
		attemptCount = existingResult.AttemptCount + 1
		firstAttemptAt = existingResult.FirstAttemptAt
	} else {
		firstAttemptAt = &now
	}

	// Store response data as JSON
	responseData, _ := json.Marshal(req.Answers)

	// Save result
	result := &db.QuizResult{
		ID:     uuid.New().String(),
		QuizID: quizID,
		StudentID:      studentID,
		ScoreScaled:    &score,
		IsPassed:       &passed,
		IsCompleted:    true,
		AttemptCount:   attemptCount,
		ResponseData:   string(responseData),
		FirstAttemptAt: firstAttemptAt,
		LastAttemptAt:  &now,
	}

	if err := s.store.CreateOrUpdateQuizResult(ctx, result); err != nil {
		s.logger.Error().Err(err).Msg("failed to save quiz result")
		render.Status(r, http.StatusInternalServerError)
		render.JSON(w, r, map[string]string{"error": "failed to save result"})
		return
	}

	message := "Nicht bestanden"
	if passed {
		message = "Bestanden! Herzlichen Glückwunsch!"
	}

	render.Status(r, http.StatusOK)
	render.JSON(w, r, QuizSubmitResponse{
		ResultID: result.ID,
		Score:    score,
		Passed:   passed,
		Message:  message,
	})
}

// renderQuizCompleted shows a page indicating the quiz was already completed.
func (s *classesService) renderQuizCompleted(w http.ResponseWriter, quizTitle string, result *db.QuizResult) {
	scorePercent := 0.0
	if result.ScoreScaled != nil {
		scorePercent = *result.ScoreScaled * 100
	}
	passed := result.IsPassed != nil && *result.IsPassed

	statusText := "Nicht bestanden"
	statusClass := "failed"
	if passed {
		statusText = "Bestanden"
		statusClass = "passed"
	}

	html := fmt.Sprintf(`<!DOCTYPE html>
<html lang="de">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>Quiz bereits abgeschlossen</title>
    <style>
        * { box-sizing: border-box; margin: 0; padding: 0; }
        body { font-family: system-ui, sans-serif; background: #f5f5f5; min-height: 100vh; display: flex; align-items: center; justify-content: center; }
        .container { background: white; padding: 40px; border-radius: 12px; box-shadow: 0 4px 20px rgba(0,0,0,0.1); text-align: center; max-width: 400px; }
        h1 { color: #333; margin-bottom: 8px; font-size: 24px; }
        .subtitle { color: #666; margin-bottom: 24px; }
        .result { padding: 20px; border-radius: 8px; margin-bottom: 24px; }
        .result.passed { background: #d4edda; color: #155724; }
        .result.failed { background: #f8d7da; color: #721c24; }
        .score { font-size: 48px; font-weight: bold; }
        .status { font-size: 18px; margin-top: 8px; }
        .back-link { color: #007bff; text-decoration: none; }
        .back-link:hover { text-decoration: underline; }
    </style>
</head>
<body>
    <div class="container">
        <h1>%s</h1>
        <p class="subtitle">Du hast dieses Quiz bereits abgeschlossen.</p>
        <div class="result %s">
            <div class="score">%.0f%%</div>
            <div class="status">%s</div>
        </div>
        <a href="/portal" class="back-link">Zurück zum Portal</a>
    </div>
</body>
</html>`, quizTitle, statusClass, scorePercent, statusText)

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte(html))
}

// ServeQuizAssets serves static quiz assets (quiz.js, quiz.css, *.quizx).
// GET /portal/static/{filename}
func (s *classesService) ServeQuizAssets(w http.ResponseWriter, r *http.Request) {
	filename := chi.URLParam(r, "filename")

	// Determine content type based on file extension
	var contentType string
	switch {
	case filename == "quiz.js":
		contentType = "application/javascript; charset=utf-8"
	case filename == "quiz.css":
		contentType = "text/css; charset=utf-8"
	case strings.HasSuffix(filename, ".quizx"):
		contentType = "text/html; charset=utf-8"
	default:
		http.NotFound(w, r)
		return
	}

	// Try to find the static file
	// First check portal asset path, then fallback to relative path from working directory
	var filePath string
	if s.config.Portal.AssetPath != "" {
		filePath = filepath.Join(s.config.Portal.AssetPath, filename)
	}

	// If not found in asset path, try static/portal/ relative to working directory
	if filePath == "" || !fileExists(filePath) {
		filePath = filepath.Join("static", "portal", filename)
	}

	// Read the file
	content, err := os.ReadFile(filePath)
	if err != nil {
		s.logger.Warn().Err(err).Str("file", filename).Msg("quiz asset not found")
		http.NotFound(w, r)
		return
	}

	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "public, max-age=3600")
	w.Write(content)
}

// fileExists checks if a file exists.
func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// AdminListQuizzesV2 returns all quizzes (new architecture).
func (s *classesService) AdminListQuizzesV2(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	quizzes, err := s.store.ListAllQuizzes(ctx)
	if err != nil {
		s.logger.Error().Err(err).Msg("failed to list quizzes")
		render.Status(r, http.StatusInternalServerError)
		render.JSON(w, r, map[string]string{"error": "failed to list quizzes"})
		return
	}

	// Return without quiz_json and renderer_html (too large)
	type QuizSummary struct {
		ID              string `json:"id"`
		DistributionID  string `json:"distribution_id"`
		Filename        string `json:"filename"`
		Title           string `json:"title"`
		Type            string `json:"type"`
		Author          string `json:"author,omitempty"`
		Subject         string `json:"subject,omitempty"`
		GradeLevel      string `json:"grade_level,omitempty"`
		PassingScore    float64 `json:"passing_score"`
		CreatedAt       string `json:"created_at"`
	}

	var summaries []QuizSummary
	for _, q := range quizzes {
		summaries = append(summaries, QuizSummary{
			ID:             q.ID,
			DistributionID: q.DistributionID,
			Filename:       q.Filename,
			Title:          q.Title,
			Type:           q.Type,
			Author:         q.Author,
			Subject:        q.Subject,
			GradeLevel:     q.GradeLevel,
			PassingScore:   q.PassingScore,
			CreatedAt:      q.CreatedAt.Format(time.RFC3339),
		})
	}

	render.Status(r, http.StatusOK)
	render.JSON(w, r, summaries)
}

// AdminGetQuizDetail returns per-question results for a specific quiz.
// Shows ALL students of the distribution, enriched with their results.
func (s *classesService) AdminGetQuizDetail(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	quizID := chi.URLParam(r, "quizId")

	// Get quiz
	quiz, err := s.store.GetQuiz(ctx, quizID)
	if err != nil || quiz == nil {
		render.Status(r, http.StatusNotFound)
		render.JSON(w, r, map[string]string{"error": "quiz not found"})
		return
	}

	// Parse quiz JSON to get questions
	var quizDef QuizDefinition
	if err := json.Unmarshal([]byte(quiz.QuizJSON), &quizDef); err != nil {
		s.logger.Error().Err(err).Msg("failed to parse quiz JSON")
		render.Status(r, http.StatusInternalServerError)
		render.JSON(w, r, map[string]string{"error": "quiz data corrupt"})
		return
	}

	// Build question info list
	var questions []db.QuestionInfo
	for _, q := range quizDef.Questions {
		questions = append(questions, db.QuestionInfo{
			ID:   fmt.Sprintf("q_%d", q.ID),
			Text: q.Text,
		})
	}

	// Get ALL students of this distribution (from shares)
	shares, err := s.store.GetDistributionShares(ctx, quiz.DistributionID)
	if err != nil {
		s.logger.Error().Err(err).Msg("failed to get distribution shares")
		render.Status(r, http.StatusInternalServerError)
		render.JSON(w, r, map[string]string{"error": "failed to get students"})
		return
	}

	// Get all results for this quiz (to enrich)
	results, err := s.store.GetQuizResultsByQuiz(ctx, quizID)
	if err != nil {
		s.logger.Error().Err(err).Msg("failed to get quiz results")
		render.Status(r, http.StatusInternalServerError)
		render.JSON(w, r, map[string]string{"error": "failed to get results"})
		return
	}

	// Build result lookup map
	resultMap := make(map[string]*db.QuizResult)
	for _, result := range results {
		resultMap[result.StudentID] = result
	}

	// Build per-student detail - start with ALL students from shares
	var students []db.StudentQuizDetail
	for _, share := range shares {
		detail := db.StudentQuizDetail{
			StudentID: share.StudentID,
			Completed: false,
			Answers:   make(map[string]bool),
		}

		// Enrich with result if exists
		if result, ok := resultMap[share.StudentID]; ok {
			detail.Completed = result.IsCompleted
			detail.TotalScore = result.ScoreScaled
			detail.Passed = result.IsPassed

			// Parse response data and check each answer
			if result.ResponseData != "" {
				var responses map[string]interface{}
				if err := json.Unmarshal([]byte(result.ResponseData), &responses); err == nil {
					// Check each question
					for _, q := range quizDef.Questions {
						qKey := fmt.Sprintf("q_%d", q.ID)
						if answer, ok := responses[qKey]; ok {
							// Check if answer is correct
							correct := checkAnswerCorrect(&q, answer)
							detail.Answers[qKey] = correct
						}
					}
				}
			}
		}

		students = append(students, detail)
	}

	render.Status(r, http.StatusOK)
	render.JSON(w, r, db.QuizDetailProgress{
		QuizID:    quizID,
		QuizTitle: quiz.Title,
		Questions: questions,
		Students:  students,
	})
}

// checkAnswerCorrect checks if a single answer is correct.
func checkAnswerCorrect(q *Question, answer interface{}) bool {
	answerStr := fmt.Sprintf("%v", answer)

	switch q.Type {
	case "multiple-choice":
		// Answer is index of selected option
		idx := 0
		fmt.Sscanf(answerStr, "%d", &idx)
		if idx >= 0 && idx < len(q.Options) {
			return q.Options[idx].Correct
		}
	case "text-input":
		// Compare with solution (case-insensitive)
		return strings.EqualFold(strings.TrimSpace(answerStr), strings.TrimSpace(q.Solution))
	}
	return false
}
