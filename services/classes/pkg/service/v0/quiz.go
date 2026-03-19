package svc

import (
	"encoding/json"
	"fmt"
	"html/template"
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

// LTILaunch initiates a quiz launch via LTI-like protocol.
// It generates a launch token and redirects to the quiz renderer.
func (s *classesService) LTILaunch(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	quizID := chi.URLParam(r, "quizId")

	// Get student ID from context (set by portalAuthMiddleware)
	studentID, ok := ctx.Value(ctxKeyStudentID).(string)
	if !ok || studentID == "" {
		render.Status(r, http.StatusUnauthorized)
		render.JSON(w, r, map[string]string{"error": "not authenticated"})
		return
	}

	// Get quiz activity
	quiz, err := s.store.GetQuizActivity(ctx, quizID)
	if err != nil {
		s.logger.Error().Err(err).Str("quizId", quizID).Msg("failed to get quiz activity")
		render.Status(r, http.StatusInternalServerError)
		render.JSON(w, r, map[string]string{"error": "failed to get quiz"})
		return
	}
	if quiz == nil {
		render.Status(r, http.StatusNotFound)
		render.JSON(w, r, map[string]string{"error": "quiz not found"})
		return
	}

	// Verify student has access to this quiz (via share)
	share, err := s.store.GetShare(ctx, quiz.StudentShareID)
	if err != nil || share == nil {
		render.Status(r, http.StatusNotFound)
		render.JSON(w, r, map[string]string{"error": "share not found"})
		return
	}
	if share.StudentID != studentID {
		render.Status(r, http.StatusForbidden)
		render.JSON(w, r, map[string]string{"error": "access denied"})
		return
	}

	// Check if share is expired
	if time.Now().After(share.ExpiresAt) {
		render.Status(r, http.StatusGone)
		render.JSON(w, r, map[string]string{"error": "quiz has expired"})
		return
	}

	// Generate launch token
	launchToken, err := s.generateQuizLaunchToken(studentID, quizID, quiz.StudentShareID)
	if err != nil {
		s.logger.Error().Err(err).Msg("failed to generate launch token")
		render.Status(r, http.StatusInternalServerError)
		render.JSON(w, r, map[string]string{"error": "failed to generate token"})
		return
	}

	// Redirect to quiz renderer
	redirectURL := fmt.Sprintf("/portal/quiz/%s/%s?token=%s", quiz.QuizType, quizID, launchToken)
	http.Redirect(w, r, redirectURL, http.StatusFound)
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

// RenderQuiz renders a quiz for the student.
func (s *classesService) RenderQuiz(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	quizType := chi.URLParam(r, "quizType")
	quizID := chi.URLParam(r, "quizId")
	tokenString := r.URL.Query().Get("token")

	// Validate launch token
	claims, err := s.validateQuizLaunchToken(tokenString)
	if err != nil {
		s.logger.Warn().Err(err).Msg("invalid quiz launch token")
		render.Status(r, http.StatusUnauthorized)
		render.JSON(w, r, map[string]string{"error": "invalid or expired token"})
		return
	}

	// Verify quiz ID matches
	if claims.QuizID != quizID {
		render.Status(r, http.StatusForbidden)
		render.JSON(w, r, map[string]string{"error": "token does not match quiz"})
		return
	}

	// Get quiz activity
	quiz, err := s.store.GetQuizActivity(ctx, quizID)
	if err != nil || quiz == nil {
		render.Status(r, http.StatusNotFound)
		render.JSON(w, r, map[string]string{"error": "quiz not found"})
		return
	}

	// Get existing result for this student
	existingResult, _ := s.store.GetQuizResult(ctx, quizID, claims.StudentID)

	// Render quiz based on type
	w.Header().Set("Content-Type", "text/html; charset=utf-8")

	switch quizType {
	case "multiple-choice":
		s.renderMultipleChoiceQuiz(w, quiz, claims, existingResult)
	case "text-input":
		s.renderTextInputQuiz(w, quiz, claims, existingResult)
	case "self-rating":
		s.renderSelfRatingQuiz(w, quiz, claims, existingResult)
	default:
		s.renderMultipleChoiceQuiz(w, quiz, claims, existingResult)
	}
}

// Quiz HTML template
var quizTemplate = template.Must(template.New("quiz").Parse(`
<!DOCTYPE html>
<html lang="de">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>{{.Title}}</title>
    <style>
        :root {
            --oc-primary: #00677f;
            --oc-surface: #fbfcfe;
            --oc-error: #ba1a1a;
            --oc-success: #2e7d32;
        }
        * { box-sizing: border-box; }
        body {
            font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif;
            max-width: 800px;
            margin: 0 auto;
            padding: 24px;
            background: var(--oc-surface);
            color: #1a1c1e;
        }
        h1 {
            color: var(--oc-primary);
            border-bottom: 2px solid var(--oc-primary);
            padding-bottom: 12px;
        }
        .quiz-info {
            background: #e8f4f8;
            padding: 16px;
            border-radius: 8px;
            margin-bottom: 24px;
        }
        .question {
            background: white;
            padding: 20px;
            border-radius: 8px;
            margin-bottom: 16px;
            box-shadow: 0 1px 3px rgba(0,0,0,0.1);
        }
        .question p { font-weight: 500; margin-bottom: 12px; }
        .options label {
            display: block;
            padding: 10px 16px;
            margin: 8px 0;
            background: #f5f5f5;
            border-radius: 4px;
            cursor: pointer;
            transition: background 0.2s;
        }
        .options label:hover { background: #e0e0e0; }
        .options input { margin-right: 10px; }
        input[type="text"] {
            width: 100%;
            padding: 12px;
            border: 1px solid #ccc;
            border-radius: 4px;
            font-size: 16px;
        }
        .submit-btn {
            background: var(--oc-primary);
            color: white;
            border: none;
            padding: 14px 28px;
            font-size: 16px;
            border-radius: 8px;
            cursor: pointer;
            margin-top: 20px;
        }
        .submit-btn:hover { background: #005566; }
        .submit-btn:disabled { background: #999; cursor: not-allowed; }
        .result {
            padding: 20px;
            border-radius: 8px;
            margin-top: 20px;
        }
        .result.passed { background: #e8f5e9; border: 2px solid var(--oc-success); }
        .result.failed { background: #ffebee; border: 2px solid var(--oc-error); }
        .score { font-size: 24px; font-weight: bold; }
        .previous-result {
            background: #fff3e0;
            padding: 16px;
            border-radius: 8px;
            margin-bottom: 16px;
        }
        .rating-container {
            display: flex;
            gap: 16px;
            justify-content: center;
            padding: 20px;
        }
        .rating-btn {
            font-size: 48px;
            background: none;
            border: 2px solid transparent;
            border-radius: 12px;
            cursor: pointer;
            padding: 16px;
            transition: all 0.2s;
        }
        .rating-btn:hover { border-color: var(--oc-primary); }
        .rating-btn.selected { border-color: var(--oc-primary); background: #e8f4f8; }
    </style>
</head>
<body>
    <h1>{{.Title}}</h1>

    <div class="quiz-info">
        <p><strong>Typ:</strong> {{.Type}}</p>
        <p><strong>Bestehensgrenze:</strong> {{.PassingScorePercent}}%</p>
    </div>

    {{if .HasPreviousResult}}
    <div class="previous-result">
        <p><strong>Vorheriges Ergebnis:</strong> {{.PreviousScorePercent}}%
        {{if .PreviousPassed}}(Bestanden){{else}}(Nicht bestanden){{end}}</p>
        <p>Versuche: {{.AttemptCount}}</p>
    </div>
    {{end}}

    <form id="quiz-form" action="/portal/quiz/{{.QuizID}}/submit" method="POST">
        <input type="hidden" name="token" value="{{.Token}}">

        {{.QuestionsHTML}}

        <button type="submit" class="submit-btn" id="submit-btn">Abschicken</button>
    </form>

    <div id="result" class="result" style="display:none;"></div>

    <script>
        const startTime = Date.now();
        const form = document.getElementById('quiz-form');
        const resultDiv = document.getElementById('result');
        const submitBtn = document.getElementById('submit-btn');

        form.addEventListener('submit', async (e) => {
            e.preventDefault();
            submitBtn.disabled = true;
            submitBtn.textContent = 'Wird ausgewertet...';

            const formData = new FormData(form);
            const answers = {};
            for (const [key, value] of formData.entries()) {
                if (key.startsWith('q_')) {
                    answers[key] = value;
                }
            }

            const duration = Math.round((Date.now() - startTime) / 1000);

            try {
                const response = await fetch(form.action, {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify({
                        answers: answers,
                        duration_seconds: duration,
                        token: formData.get('token')
                    })
                });

                const result = await response.json();

                if (response.ok) {
                    resultDiv.style.display = 'block';
                    resultDiv.className = 'result ' + (result.passed ? 'passed' : 'failed');
                    resultDiv.innerHTML = '<p class="score">' + Math.round(result.score * 100) + '%</p>' +
                        '<p>' + result.message + '</p>';
                    form.style.display = 'none';
                } else {
                    alert('Fehler: ' + result.error);
                    submitBtn.disabled = false;
                    submitBtn.textContent = 'Abschicken';
                }
            } catch (err) {
                alert('Netzwerkfehler: ' + err.message);
                submitBtn.disabled = false;
                submitBtn.textContent = 'Abschicken';
            }
        });
    </script>
</body>
</html>
`))

// renderMultipleChoiceQuiz renders a multiple choice quiz.
func (s *classesService) renderMultipleChoiceQuiz(w http.ResponseWriter, quiz *db.QuizActivity, claims *QuizLaunchClaims, existingResult *db.QuizResult) {
	// TODO: Load actual questions from .quiz file
	// For now, render a demo quiz
	questionsHTML := `
        <div class="question">
            <p>1. Dies ist eine Beispielfrage. Was ist die richtige Antwort?</p>
            <div class="options">
                <label><input type="radio" name="q_1" value="a"> Antwort A</label>
                <label><input type="radio" name="q_1" value="b"> Antwort B</label>
                <label><input type="radio" name="q_1" value="c"> Antwort C (richtig)</label>
                <label><input type="radio" name="q_1" value="d"> Antwort D</label>
            </div>
        </div>
        <div class="question">
            <p>2. Noch eine Beispielfrage?</p>
            <div class="options">
                <label><input type="radio" name="q_2" value="a"> Ja (richtig)</label>
                <label><input type="radio" name="q_2" value="b"> Nein</label>
            </div>
        </div>
    `

	data := map[string]interface{}{
		"Title":                quiz.Title,
		"Type":                 "Multiple Choice",
		"QuizID":               quiz.ID,
		"Token":                claims.RegisteredClaims.ID,
		"PassingScorePercent":  int(quiz.PassingScore * 100),
		"QuestionsHTML":        template.HTML(questionsHTML),
		"HasPreviousResult":    existingResult != nil && existingResult.AttemptCount > 0,
		"PreviousScorePercent": 0,
		"PreviousPassed":       false,
		"AttemptCount":         0,
	}

	if existingResult != nil {
		data["AttemptCount"] = existingResult.AttemptCount
		if existingResult.ScoreScaled != nil {
			data["PreviousScorePercent"] = int(*existingResult.ScoreScaled * 100)
		}
		if existingResult.IsPassed != nil {
			data["PreviousPassed"] = *existingResult.IsPassed
		}
	}

	if err := quizTemplate.Execute(w, data); err != nil {
		s.logger.Error().Err(err).Msg("failed to render quiz template")
	}
}

// renderTextInputQuiz renders a text input quiz.
func (s *classesService) renderTextInputQuiz(w http.ResponseWriter, quiz *db.QuizActivity, claims *QuizLaunchClaims, existingResult *db.QuizResult) {
	questionsHTML := `
        <div class="question">
            <p>1. Geben Sie die Antwort ein:</p>
            <input type="text" name="q_1" placeholder="Ihre Antwort...">
        </div>
    `

	data := map[string]interface{}{
		"Title":                quiz.Title,
		"Type":                 "Texteingabe",
		"QuizID":               quiz.ID,
		"Token":                claims.RegisteredClaims.ID,
		"PassingScorePercent":  int(quiz.PassingScore * 100),
		"QuestionsHTML":        template.HTML(questionsHTML),
		"HasPreviousResult":    existingResult != nil && existingResult.AttemptCount > 0,
		"PreviousScorePercent": 0,
		"PreviousPassed":       false,
		"AttemptCount":         0,
	}

	if existingResult != nil {
		data["AttemptCount"] = existingResult.AttemptCount
		if existingResult.ScoreScaled != nil {
			data["PreviousScorePercent"] = int(*existingResult.ScoreScaled * 100)
		}
		if existingResult.IsPassed != nil {
			data["PreviousPassed"] = *existingResult.IsPassed
		}
	}

	if err := quizTemplate.Execute(w, data); err != nil {
		s.logger.Error().Err(err).Msg("failed to render quiz template")
	}
}

// renderSelfRatingQuiz renders a self-rating quiz.
func (s *classesService) renderSelfRatingQuiz(w http.ResponseWriter, quiz *db.QuizActivity, claims *QuizLaunchClaims, existingResult *db.QuizResult) {
	questionsHTML := `
        <div class="question">
            <p>Wie gut haben Sie das Thema verstanden?</p>
            <div class="rating-container">
                <button type="button" class="rating-btn" data-value="1" onclick="selectRating(this)">👎</button>
                <button type="button" class="rating-btn" data-value="2" onclick="selectRating(this)">😐</button>
                <button type="button" class="rating-btn" data-value="3" onclick="selectRating(this)">👍</button>
            </div>
            <input type="hidden" name="q_rating" id="rating-value" value="">
        </div>
        <script>
            function selectRating(btn) {
                document.querySelectorAll('.rating-btn').forEach(b => b.classList.remove('selected'));
                btn.classList.add('selected');
                document.getElementById('rating-value').value = btn.dataset.value;
            }
        </script>
    `

	data := map[string]interface{}{
		"Title":                quiz.Title,
		"Type":                 "Selbsteinschätzung",
		"QuizID":               quiz.ID,
		"Token":                claims.RegisteredClaims.ID,
		"PassingScorePercent":  0,
		"QuestionsHTML":        template.HTML(questionsHTML),
		"HasPreviousResult":    existingResult != nil && existingResult.AttemptCount > 0,
		"PreviousScorePercent": 0,
		"PreviousPassed":       false,
		"AttemptCount":         0,
	}

	if existingResult != nil {
		data["AttemptCount"] = existingResult.AttemptCount
	}

	if err := quizTemplate.Execute(w, data); err != nil {
		s.logger.Error().Err(err).Msg("failed to render quiz template")
	}
}

// SubmitQuiz handles quiz submission.
func (s *classesService) SubmitQuiz(w http.ResponseWriter, r *http.Request) {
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

	// For now, we'll use a simple validation approach
	// In production, the token would be validated
	// TODO: Validate token properly

	// Get quiz activity
	quiz, err := s.store.GetQuizActivity(ctx, quizID)
	if err != nil || quiz == nil {
		render.Status(r, http.StatusNotFound)
		render.JSON(w, r, map[string]string{"error": "quiz not found"})
		return
	}

	// Get the share to find the student ID
	share, err := s.store.GetShare(ctx, quiz.StudentShareID)
	if err != nil || share == nil {
		render.Status(r, http.StatusNotFound)
		render.JSON(w, r, map[string]string{"error": "share not found"})
		return
	}

	studentID := share.StudentID

	// Try to load quiz definition from new quizzes table (v2 architecture)
	// This allows proper server-side scoring with correct answers
	var score float64
	var passed bool

	quizzes, err := s.store.GetQuizzesByDistribution(ctx, quiz.ClassDistributionID)
	if err != nil {
		s.logger.Warn().Err(err).Msg("failed to get quizzes for distribution")
	}

	// Find matching quiz by filename
	var quizDef *QuizDefinition
	for _, q := range quizzes {
		if q.Filename == quiz.QuizFile {
			var def QuizDefinition
			if err := json.Unmarshal([]byte(q.QuizJSON), &def); err == nil {
				quizDef = &def
				break
			}
		}
	}

	if quizDef != nil {
		// Server-side scoring with correct answers from DB
		score, _ = CalculateScore(quizDef, req.Answers)
		passed = score >= quiz.PassingScore
		s.logger.Info().Float64("score", score).Bool("passed", passed).Msg("calculated score from quiz definition")
	} else {
		// No quiz definition found - reject submission
		s.logger.Warn().Str("quizFile", quiz.QuizFile).Msg("no quiz definition found for scoring")
		render.Status(r, http.StatusBadRequest)
		render.JSON(w, r, map[string]string{"error": "Quiz-Definition nicht gefunden. Bitte Quiz über v2-Endpoint einreichen."})
		return
	}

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
		ID:             uuid.New().String(),
		QuizActivityID: quizID,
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

// LTIResult handles LTI result submission (for external tools).
func (s *classesService) LTIResult(w http.ResponseWriter, r *http.Request) {
	// TODO: Implement LTI 1.3 Assignment and Grade Services
	render.Status(r, http.StatusNotImplemented)
	render.JSON(w, r, map[string]string{"error": "LTI result submission not yet implemented"})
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

// AdminListQuizzes returns all quiz activities.
func (s *classesService) AdminListQuizzes(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	quizzes, err := s.store.ListAllQuizActivities(ctx)
	if err != nil {
		s.logger.Error().Err(err).Msg("failed to list quizzes")
		render.Status(r, http.StatusInternalServerError)
		render.JSON(w, r, map[string]string{"error": "failed to list quizzes"})
		return
	}

	render.Status(r, http.StatusOK)
	render.JSON(w, r, quizzes)
}

// ========== New Quiz Architecture (v2) ==========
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

	html := quiz.RendererHTML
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
	// Note: Using quiz_activity_id field but storing quiz.ID (new architecture)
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

	// Save result (using QuizActivityID field for quiz ID)
	result := &db.QuizResult{
		ID:             uuid.New().String(),
		QuizActivityID: quizID, // Using existing field for new quiz ID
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

// ServeQuizAssets serves static quiz assets (quiz.js, quiz.css).
// GET /portal/static/{filename}
func (s *classesService) ServeQuizAssets(w http.ResponseWriter, r *http.Request) {
	filename := chi.URLParam(r, "filename")

	// Only allow specific files
	var contentType string
	switch filename {
	case "quiz.js":
		contentType = "application/javascript; charset=utf-8"
	case "quiz.css":
		contentType = "text/css; charset=utf-8"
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
