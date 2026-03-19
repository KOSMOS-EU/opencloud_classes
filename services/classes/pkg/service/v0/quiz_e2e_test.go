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

// E2E Test: Deployer → DB → Student → Submit → Progress
// This test verifies the complete quiz workflow from creation to submission to progress tracking.

// setupTestServiceWithStore creates a test service and returns the store for direct DB access.
func setupTestServiceWithStore(t *testing.T) (http.Handler, reva.Storage, db.Store, func()) {
	t.Helper()

	logger := zerolog.Nop()

	// In-memory storage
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
			Enabled:    true,
			JWTSecret:  "e2e-test-secret-key-12345",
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

	return service, storage, store, cleanup
}

// Quiz JSON for E2E test - 3 questions, each worth ~33.3%
const e2eQuizJSON = `{
	"title": "E2E Test Quiz",
	"type": "multiple-choice",
	"author": "E2E Tester",
	"subject": "Testing",
	"gradeLevel": "1",
	"createdDate": "2026-03-19",
	"passingScore": 0.6,
	"questions": [
		{
			"id": 1,
			"text": "Question 1: What is 1+1?",
			"type": "multiple-choice",
			"options": [
				{"text": "1", "correct": false},
				{"text": "2", "correct": true},
				{"text": "3", "correct": false}
			]
		},
		{
			"id": 2,
			"text": "Question 2: What is 2+2?",
			"type": "multiple-choice",
			"options": [
				{"text": "3", "correct": false},
				{"text": "4", "correct": true},
				{"text": "5", "correct": false}
			]
		},
		{
			"id": 3,
			"text": "Question 3: What is 3+3?",
			"type": "multiple-choice",
			"options": [
				{"text": "5", "correct": false},
				{"text": "6", "correct": true},
				{"text": "7", "correct": false}
			]
		}
	]
}`

const e2eRendererHTML = `<!DOCTYPE html>
<html>
<head><title>E2E Quiz</title></head>
<body>
<script>
const QUIZ_DATA = {{QUIZ_DATA}};
const QUIZ_ID = '{{QUIZ_ID}}';
const STUDENT_ID = '{{STUDENT_ID}}';
const SUBMIT_URL = '{{SUBMIT_URL}}';
const TOKEN = '{{TOKEN}}';
</script>
<div id="quiz">E2E Quiz Loaded</div>
</body>
</html>`

// TestE2E_FullQuizLifecycle tests the complete workflow:
// 1. Deployer creates distribution with quiz
// 2. Quiz is stored in DB (not in student share)
// 3. Student retrieves quiz via v2 endpoint
// 4. Student submits answers
// 5. Server calculates score
// 6. Progress is updated
func TestE2E_FullQuizLifecycle(t *testing.T) {
	handler, storage, store, cleanup := setupTestServiceWithStore(t)
	defer cleanup()

	ctx := context.Background()

	// ========== STEP 1: Deployer creates distribution with quiz ==========
	t.Log("Step 1: Creating distribution with quiz...")

	storage.CreateDir(ctx, ref("/E2E_Test"))
	storage.WriteFile(ctx, ref("/E2E_Test/CLASS.md"), []byte("alice\nbob\ncharlie"))
	storage.WriteFile(ctx, ref("/E2E_Test/Aufgabe.md"), []byte("# E2E Test\nComplete the quiz"))

	shareReq := svc.ShareWithClassRequest{
		ResourcePath:    "/E2E_Test",
		Title:           "E2E Test Distribution",
		ExpirationHours: 72,
		Quizzes: []svc.QuizInput{
			{
				File:         "e2e.quiz",
				Type:         "multiple-choice",
				Title:        "E2E Test Quiz",
				PassingScore: 0.6, // 60% to pass (2 of 3 questions)
				QuizJSON:     e2eQuizJSON,
				RendererHTML: e2eRendererHTML,
				SourceHash:   "e2ehash123",
				Author:       "E2E Tester",
				Subject:      "Testing",
				GradeLevel:   "1",
			},
		},
	}
	body, _ := json.Marshal(shareReq)

	req := httptest.NewRequest("POST", "/api/v1/classes/share", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("Step 1 failed: expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var shareResp svc.ShareWithClassResponse
	json.Unmarshal(rec.Body.Bytes(), &shareResp)

	distributionID := shareResp.ClassID
	t.Logf("Step 1 complete: Distribution %s created with %d students", distributionID, shareResp.StudentCount)

	// ========== STEP 2: Verify quiz in DB, not in student share ==========
	t.Log("Step 2: Verifying quiz storage...")

	// Get quiz from database
	quizzes, err := store.GetQuizzesByDistribution(ctx, distributionID)
	if err != nil {
		t.Fatalf("Step 2 failed: GetQuizzesByDistribution error: %v", err)
	}
	if len(quizzes) != 1 {
		t.Fatalf("Step 2 failed: expected 1 quiz, got %d", len(quizzes))
	}

	quiz := quizzes[0]
	if quiz.Title != "E2E Test Quiz" {
		t.Errorf("Step 2: expected title 'E2E Test Quiz', got '%s'", quiz.Title)
	}
	if quiz.SourceHash != "e2ehash123" {
		t.Errorf("Step 2: expected source_hash 'e2ehash123', got '%s'", quiz.SourceHash)
	}
	if quiz.PassingScore != 0.6 {
		t.Errorf("Step 2: expected passing_score 0.6, got %f", quiz.PassingScore)
	}

	// Verify quiz NOT in student folders
	for _, share := range shareResp.Shares {
		_, err := storage.ReadFile(ctx, ref(share.FolderPath+"/e2e.quiz"))
		if err == nil {
			t.Errorf("Step 2 failed: .quiz file should NOT be in student folder %s", share.FolderPath)
		}

		// But assignment should be there
		_, err = storage.ReadFile(ctx, ref(share.FolderPath+"/Aufgabe.md"))
		if err != nil {
			t.Errorf("Step 2: Aufgabe.md should be in student folder: %v", err)
		}
	}

	t.Logf("Step 2 complete: Quiz %s stored in DB, excluded from shares", quiz.ID)

	// ========== STEP 3: Student retrieves quiz ==========
	t.Log("Step 3: Student retrieving quiz...")

	// Serve quiz (without token, gets anonymous access)
	serveReq := httptest.NewRequest("GET", "/portal/quiz/v2/"+quiz.ID, nil)
	serveRec := httptest.NewRecorder()
	handler.ServeHTTP(serveRec, serveReq)

	if serveRec.Code != http.StatusOK {
		t.Fatalf("Step 3 failed: expected 200, got %d: %s", serveRec.Code, serveRec.Body.String())
	}

	quizHTML := serveRec.Body.String()

	// Verify HTML contains injected data
	if !contains(quizHTML, "E2E Quiz Loaded") {
		t.Error("Step 3: HTML should contain quiz container")
	}
	if !contains(quizHTML, quiz.ID) {
		t.Error("Step 3: HTML should contain quiz ID")
	}
	if !contains(quizHTML, "/portal/quiz/v2/"+quiz.ID+"/submit") {
		t.Error("Step 3: HTML should contain submit URL")
	}

	// Extract token from HTML for submission
	token := extractToken(quizHTML)
	if token == "" {
		t.Fatal("Step 3 failed: could not extract token from HTML")
	}

	t.Logf("Step 3 complete: Quiz served with token")

	// ========== STEP 4: Student submits quiz (all correct = 100%) ==========
	t.Log("Step 4: Student submitting quiz (all correct)...")

	// Answers: index 1 = "2", index 1 = "4", index 1 = "6" (all correct)
	submitReq := struct {
		Answers         map[string]interface{} `json:"answers"`
		DurationSeconds int                    `json:"duration_seconds"`
		Token           string                 `json:"token"`
	}{
		Answers: map[string]interface{}{
			"q_1": "1", // Option index 1 = "2" (correct)
			"q_2": "1", // Option index 1 = "4" (correct)
			"q_3": "1", // Option index 1 = "6" (correct)
		},
		DurationSeconds: 120,
		Token:           token,
	}
	submitBody, _ := json.Marshal(submitReq)

	submitHttpReq := httptest.NewRequest("POST", "/portal/quiz/v2/"+quiz.ID+"/submit", bytes.NewBuffer(submitBody))
	submitHttpReq.Header.Set("Content-Type", "application/json")
	submitRec := httptest.NewRecorder()
	handler.ServeHTTP(submitRec, submitHttpReq)

	if submitRec.Code != http.StatusOK {
		t.Fatalf("Step 4 failed: expected 200, got %d: %s", submitRec.Code, submitRec.Body.String())
	}

	var submitResp svc.QuizSubmitResponse
	json.Unmarshal(submitRec.Body.Bytes(), &submitResp)

	// All 3 correct = 100% score
	if submitResp.Score < 0.99 {
		t.Errorf("Step 4: expected score ~1.0, got %f", submitResp.Score)
	}
	if !submitResp.Passed {
		t.Error("Step 4: expected passed=true")
	}

	t.Logf("Step 4 complete: Score=%.0f%%, Passed=%v", submitResp.Score*100, submitResp.Passed)

	// ========== STEP 5: Verify result in database ==========
	t.Log("Step 5: Verifying result in database...")

	// Get result from DB (student is "anonymous" since we didn't provide auth)
	result, err := store.GetQuizResult(ctx, quiz.ID, "anonymous")
	if err != nil {
		t.Fatalf("Step 5 failed: GetQuizResult error: %v", err)
	}
	if result == nil {
		t.Fatal("Step 5 failed: result not found in database")
	}

	if result.ScoreScaled == nil || *result.ScoreScaled < 0.99 {
		t.Errorf("Step 5: expected score ~1.0, got %v", result.ScoreScaled)
	}
	if result.IsPassed == nil || !*result.IsPassed {
		t.Error("Step 5: expected is_passed=true")
	}
	if !result.IsCompleted {
		t.Error("Step 5: expected is_completed=true")
	}
	if result.AttemptCount != 1 {
		t.Errorf("Step 5: expected attempt_count=1, got %d", result.AttemptCount)
	}

	t.Logf("Step 5 complete: Result %s stored with attempt_count=%d", result.ID, result.AttemptCount)

	// ========== STEP 6: Test multiple attempts (re-submit) ==========
	t.Log("Step 6: Testing multiple attempts...")

	// Get fresh token by serving quiz again
	serveReq2 := httptest.NewRequest("GET", "/portal/quiz/v2/"+quiz.ID, nil)
	serveRec2 := httptest.NewRecorder()
	handler.ServeHTTP(serveRec2, serveReq2)
	token2 := extractToken(serveRec2.Body.String())

	// Submit again with partial correct answers (1 of 3 = 33%)
	submitReq2 := struct {
		Answers         map[string]interface{} `json:"answers"`
		DurationSeconds int                    `json:"duration_seconds"`
		Token           string                 `json:"token"`
	}{
		Answers: map[string]interface{}{
			"q_1": "1", // correct
			"q_2": "0", // wrong
			"q_3": "0", // wrong
		},
		DurationSeconds: 60,
		Token:           token2,
	}
	submitBody2, _ := json.Marshal(submitReq2)

	submitHttpReq2 := httptest.NewRequest("POST", "/portal/quiz/v2/"+quiz.ID+"/submit", bytes.NewBuffer(submitBody2))
	submitHttpReq2.Header.Set("Content-Type", "application/json")
	submitRec2 := httptest.NewRecorder()
	handler.ServeHTTP(submitRec2, submitHttpReq2)

	if submitRec2.Code != http.StatusOK {
		t.Fatalf("Step 6 failed: expected 200, got %d: %s", submitRec2.Code, submitRec2.Body.String())
	}

	var submitResp2 svc.QuizSubmitResponse
	json.Unmarshal(submitRec2.Body.Bytes(), &submitResp2)

	// 1 of 3 correct = ~33% (below 60% threshold)
	if submitResp2.Score > 0.34 {
		t.Errorf("Step 6: expected score ~0.33, got %f", submitResp2.Score)
	}
	if submitResp2.Passed {
		t.Error("Step 6: expected passed=false")
	}

	// Verify attempt count incremented
	result2, _ := store.GetQuizResult(ctx, quiz.ID, "anonymous")
	if result2.AttemptCount != 2 {
		t.Errorf("Step 6: expected attempt_count=2, got %d", result2.AttemptCount)
	}

	t.Logf("Step 6 complete: Second attempt score=%.0f%%, attempt_count=%d", submitResp2.Score*100, result2.AttemptCount)

	t.Log("========== E2E TEST PASSED ==========")
}

// TestE2E_MultipleStudentsProgress tests progress tracking for multiple students.
// This test uses the legacy quiz_activities architecture for progress tracking,
// since the progress matrix queries quiz_activities, not the new quizzes table.
func TestE2E_MultipleStudentsProgress(t *testing.T) {
	_, storage, store, cleanup := setupTestServiceWithStore(t)
	defer cleanup()

	ctx := context.Background()

	// Create distribution directly (not via HTTP to avoid quiz auto-creation)
	dist := &db.ClassDistribution{
		ID:               "progress-dist",
		Title:            "Progress Test Distribution",
		SourceResourceID: "/Progress_Test",
		InstructorID:     "instructor",
	}
	if err := store.CreateDistribution(ctx, dist); err != nil {
		t.Fatalf("failed to create distribution: %v", err)
	}

	// Create students
	store.CreateStudent(ctx, "alice", "hash1")
	store.CreateStudent(ctx, "bob", "hash2")
	store.CreateStudent(ctx, "charlie", "hash3")

	// Create shares for students
	students := []string{"alice", "bob", "charlie"}
	for _, studentID := range students {
		storage.CreateDir(ctx, ref("/students/"+studentID+"/progress-dist"))
		share := &db.StudentShare{
			ID:                  "share-" + studentID,
			StudentID:           studentID,
			ClassDistributionID: "progress-dist",
			ShareToken:          "token-" + studentID,
			ShareLink:           "http://test/" + studentID,
			FolderPath:          "/students/" + studentID + "/progress-dist",
		}
		store.SaveShare(ctx, share)
	}

	// Create quiz activity (legacy architecture for progress tracking)
	activity := &db.QuizActivity{
		ID:                  "quiz-activity-1",
		ClassDistributionID: "progress-dist",
		StudentShareID:      "share-alice", // Linked to first student's share
		QuizFile:            "test.quiz",
		QuizType:            "multiple-choice",
		Title:               "Progress Quiz",
		PassingScore:        0.5,
	}
	store.CreateQuizActivity(ctx, activity)

	// Alice: 100% (passed)
	aliceScore := 1.0
	alicePassed := true
	store.CreateOrUpdateQuizResult(ctx, &db.QuizResult{
		ID:             "result-alice",
		QuizActivityID: "quiz-activity-1",
		StudentID:      "alice",
		ScoreScaled:    &aliceScore,
		IsPassed:       &alicePassed,
		IsCompleted:    true,
		AttemptCount:   1,
	})

	// Bob: 33% (failed)
	bobScore := 0.33
	bobPassed := false
	store.CreateOrUpdateQuizResult(ctx, &db.QuizResult{
		ID:             "result-bob",
		QuizActivityID: "quiz-activity-1",
		StudentID:      "bob",
		ScoreScaled:    &bobScore,
		IsPassed:       &bobPassed,
		IsCompleted:    true,
		AttemptCount:   2,
	})

	// Charlie: not started (no result)

	// Get progress matrix
	matrix, err := store.GetProgressMatrix(ctx, "progress-dist")
	if err != nil {
		t.Fatalf("GetProgressMatrix failed: %v", err)
	}

	// Verify matrix structure
	if len(matrix.Students) != 3 {
		t.Errorf("expected 3 students, got %d", len(matrix.Students))
	}
	if len(matrix.Quizzes) != 1 {
		t.Errorf("expected 1 quiz, got %d", len(matrix.Quizzes))
	}

	// Find students by ID and verify statuses
	studentStatus := make(map[string]string)
	for i, s := range matrix.Students {
		if len(matrix.Matrix) > i && len(matrix.Matrix[i]) > 0 {
			studentStatus[s.ID] = matrix.Matrix[i][0].Status
		}
	}

	// Verify Alice: passed
	if studentStatus["alice"] != "passed" {
		t.Errorf("alice: expected 'passed', got '%s'", studentStatus["alice"])
	}

	// Verify Bob: failed
	if studentStatus["bob"] != "failed" {
		t.Errorf("bob: expected 'failed', got '%s'", studentStatus["bob"])
	}

	// Verify Charlie: not_started
	if studentStatus["charlie"] != "not_started" {
		t.Errorf("charlie: expected 'not_started', got '%s'", studentStatus["charlie"])
	}

	t.Log("E2E Progress tracking test passed: alice=passed, bob=failed, charlie=not_started")
}

// Helper: Check if string contains substring
func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > 0 && containsAt(s, substr, 0))
}

func containsAt(s, substr string, start int) bool {
	for i := start; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

// Helper: Extract token from rendered HTML
func extractToken(html string) string {
	// Look for: const TOKEN = 'xxx';
	marker := "const TOKEN = '"
	start := 0
	for i := 0; i <= len(html)-len(marker); i++ {
		if html[i:i+len(marker)] == marker {
			start = i + len(marker)
			break
		}
	}
	if start == 0 {
		return ""
	}

	// Find closing quote
	end := start
	for end < len(html) && html[end] != '\'' {
		end++
	}

	if end > start {
		return html[start:end]
	}
	return ""
}
