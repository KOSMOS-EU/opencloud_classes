package svc_test

import (
	"context"
	"testing"
	"time"

	"github.com/nuTechnologies/opencloud_classes/pkg/service/v0/db"
)

// setupTestStore creates an in-memory store for testing.
func setupTestStore(t *testing.T) (db.Store, func()) {
	t.Helper()

	store, err := db.NewSQLiteStore(":memory:")
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}

	cleanup := func() {
		store.Close()
	}

	return store, cleanup
}

// createTestDistribution creates a distribution with students for testing.
func createTestDistribution(t *testing.T, ctx context.Context, store db.Store, id string, students []string) *db.ClassDistribution {
	t.Helper()

	dist := &db.ClassDistribution{
		ID:               id,
		Title:            "Test Distribution " + id,
		SourceResourceID: "/test/source/" + id,
		InstructorID:     "instructor-1",
		CreatedAt:        time.Now(),
	}
	if err := store.CreateDistribution(ctx, dist); err != nil {
		t.Fatalf("failed to create distribution: %v", err)
	}

	for _, studentID := range students {
		// Create student (ignore error if already exists)
		_ = store.CreateStudent(ctx, studentID, "hash-"+studentID)

		share := &db.StudentShare{
			ID:                  "share-" + id + "-" + studentID,
			StudentID:           studentID,
			ClassDistributionID: id,
			ShareToken:          "token-" + studentID,
			Password:            "password",
			ShareLink:           "http://test/" + studentID,
			FolderPath:          "/students/" + studentID + "/" + id,
			ExpiresAt:           time.Now().Add(24 * time.Hour),
			CreatedAt:           time.Now(),
		}
		if err := store.SaveShare(ctx, share); err != nil {
			t.Fatalf("failed to create share for %s: %v", studentID, err)
		}
	}

	return dist
}

// createTestQuizActivity creates a quiz activity for testing.
func createTestQuizActivity(t *testing.T, ctx context.Context, store db.Store, id, distID, title, quizType string) *db.QuizActivity {
	t.Helper()

	quiz := &db.QuizActivity{
		ID:                  id,
		ClassDistributionID: distID,
		Title:               title,
		QuizType:            quizType,
		QuizFile:            title + ".quiz",
		PassingScore:        0.6,
		CreatedAt:           time.Now(),
	}
	if err := store.CreateQuizActivity(ctx, quiz); err != nil {
		t.Fatalf("failed to create quiz activity: %v", err)
	}
	return quiz
}

// createTestQuizResult creates a quiz result for testing.
func createTestQuizResult(t *testing.T, ctx context.Context, store db.Store, quizID, studentID string, score float64, passed, completed bool) {
	t.Helper()

	now := time.Now()
	result := &db.QuizResult{
		ID:             "result-" + quizID + "-" + studentID,
		QuizActivityID: quizID,
		StudentID:      studentID,
		ScoreScaled:    &score,
		IsPassed:       &passed,
		IsCompleted:    completed,
		AttemptCount:   1,
		FirstAttemptAt: &now,
		LastAttemptAt:  &now,
	}
	if err := store.CreateOrUpdateQuizResult(ctx, result); err != nil {
		t.Fatalf("failed to create quiz result: %v", err)
	}
}

// TestProgressMatrix_SingleStudent tests progress for a single student.
func TestProgressMatrix_SingleStudent(t *testing.T) {
	store, cleanup := setupTestStore(t)
	defer cleanup()

	ctx := context.Background()

	// Setup: 1 distribution, 1 student, 1 quiz
	createTestDistribution(t, ctx, store, "dist-1", []string{"alice"})
	createTestQuizActivity(t, ctx, store, "quiz-1", "dist-1", "Mathe Quiz", "multiple-choice")

	// Alice completes the quiz with 80%
	createTestQuizResult(t, ctx, store, "quiz-1", "alice", 0.8, true, true)

	// Get progress matrix
	matrix, err := store.GetProgressMatrix(ctx, "dist-1")
	if err != nil {
		t.Fatalf("GetProgressMatrix failed: %v", err)
	}

	// Verify structure
	if len(matrix.Students) != 1 {
		t.Errorf("expected 1 student, got %d", len(matrix.Students))
	}
	if len(matrix.Quizzes) != 1 {
		t.Errorf("expected 1 quiz, got %d", len(matrix.Quizzes))
	}
	if len(matrix.Matrix) != 1 || len(matrix.Matrix[0]) != 1 {
		t.Errorf("expected 1x1 matrix, got %dx%d", len(matrix.Matrix), len(matrix.Matrix[0]))
	}

	// Verify student progress
	student := matrix.Students[0]
	if student.ID != "alice" {
		t.Errorf("expected student 'alice', got '%s'", student.ID)
	}
	if student.TotalQuizzes != 1 {
		t.Errorf("expected TotalQuizzes=1, got %d", student.TotalQuizzes)
	}
	if student.CompletedCount != 1 {
		t.Errorf("expected CompletedCount=1, got %d", student.CompletedCount)
	}
	if student.PassedCount != 1 {
		t.Errorf("expected PassedCount=1, got %d", student.PassedCount)
	}
	if student.AverageScore == nil || *student.AverageScore != 0.8 {
		t.Errorf("expected AverageScore=0.8, got %v", student.AverageScore)
	}

	// Verify cell
	cell := matrix.Matrix[0][0]
	if cell.Status != "passed" {
		t.Errorf("expected status 'passed', got '%s'", cell.Status)
	}
	if cell.Score == nil || *cell.Score != 0.8 {
		t.Errorf("expected score=0.8, got %v", cell.Score)
	}
	if cell.AttemptCount != 1 {
		t.Errorf("expected AttemptCount=1, got %d", cell.AttemptCount)
	}
}

// TestProgressMatrix_ClassProgress tests progress for multiple students.
func TestProgressMatrix_ClassProgress(t *testing.T) {
	store, cleanup := setupTestStore(t)
	defer cleanup()

	ctx := context.Background()

	// Setup: 1 distribution, 3 students, 2 quizzes
	createTestDistribution(t, ctx, store, "dist-1", []string{"alice", "bob", "charlie"})
	createTestQuizActivity(t, ctx, store, "quiz-1", "dist-1", "Quiz 1", "multiple-choice")
	createTestQuizActivity(t, ctx, store, "quiz-2", "dist-1", "Quiz 2", "multiple-choice")

	// Alice: passed both
	createTestQuizResult(t, ctx, store, "quiz-1", "alice", 0.9, true, true)
	createTestQuizResult(t, ctx, store, "quiz-2", "alice", 0.8, true, true)

	// Bob: passed one, failed one
	createTestQuizResult(t, ctx, store, "quiz-1", "bob", 0.7, true, true)
	createTestQuizResult(t, ctx, store, "quiz-2", "bob", 0.4, false, true)

	// Charlie: not started (no results)

	// Get progress matrix
	matrix, err := store.GetProgressMatrix(ctx, "dist-1")
	if err != nil {
		t.Fatalf("GetProgressMatrix failed: %v", err)
	}

	// Verify structure
	if len(matrix.Students) != 3 {
		t.Errorf("expected 3 students, got %d", len(matrix.Students))
	}
	if len(matrix.Quizzes) != 2 {
		t.Errorf("expected 2 quizzes, got %d", len(matrix.Quizzes))
	}
	if len(matrix.Matrix) != 3 || len(matrix.Matrix[0]) != 2 {
		t.Fatalf("expected 3x2 matrix, got %dx%d", len(matrix.Matrix), len(matrix.Matrix[0]))
	}

	// Find students by ID
	studentIndex := make(map[string]int)
	for i, s := range matrix.Students {
		studentIndex[s.ID] = i
	}

	// Verify Alice's progress
	aliceIdx := studentIndex["alice"]
	alice := matrix.Students[aliceIdx]
	if alice.CompletedCount != 2 {
		t.Errorf("alice: expected CompletedCount=2, got %d", alice.CompletedCount)
	}
	if alice.PassedCount != 2 {
		t.Errorf("alice: expected PassedCount=2, got %d", alice.PassedCount)
	}
	// Average: (0.9 + 0.8) / 2 = 0.85
	if alice.AverageScore == nil || (*alice.AverageScore < 0.849 || *alice.AverageScore > 0.851) {
		t.Errorf("alice: expected AverageScore~0.85, got %v", alice.AverageScore)
	}

	// Verify Bob's progress
	bobIdx := studentIndex["bob"]
	bob := matrix.Students[bobIdx]
	if bob.CompletedCount != 2 {
		t.Errorf("bob: expected CompletedCount=2, got %d", bob.CompletedCount)
	}
	if bob.PassedCount != 1 {
		t.Errorf("bob: expected PassedCount=1, got %d", bob.PassedCount)
	}
	// Average: (0.7 + 0.4) / 2 = 0.55
	if bob.AverageScore == nil || (*bob.AverageScore < 0.549 || *bob.AverageScore > 0.551) {
		t.Errorf("bob: expected AverageScore~0.55, got %v", bob.AverageScore)
	}

	// Verify Charlie's progress (not started)
	charlieIdx := studentIndex["charlie"]
	charlie := matrix.Students[charlieIdx]
	if charlie.CompletedCount != 0 {
		t.Errorf("charlie: expected CompletedCount=0, got %d", charlie.CompletedCount)
	}
	if charlie.PassedCount != 0 {
		t.Errorf("charlie: expected PassedCount=0, got %d", charlie.PassedCount)
	}
	if charlie.AverageScore != nil {
		t.Errorf("charlie: expected AverageScore=nil, got %v", charlie.AverageScore)
	}

	// Verify Charlie's cells are "not_started"
	for j := range matrix.Matrix[charlieIdx] {
		if matrix.Matrix[charlieIdx][j].Status != "not_started" {
			t.Errorf("charlie: cell %d expected 'not_started', got '%s'", j, matrix.Matrix[charlieIdx][j].Status)
		}
	}
}

// TestProgressMatrix_Aggregation tests aggregation of progress data.
func TestProgressMatrix_Aggregation(t *testing.T) {
	store, cleanup := setupTestStore(t)
	defer cleanup()

	ctx := context.Background()

	// Setup: 1 distribution, 4 students, 1 quiz (for clear aggregation)
	createTestDistribution(t, ctx, store, "dist-1", []string{"alice", "bob", "charlie", "diana"})
	createTestQuizActivity(t, ctx, store, "quiz-1", "dist-1", "Test Quiz", "multiple-choice")

	// Scores: 90%, 70%, 50%, 80%
	// Average: 72.5%, Min: 50%, Max: 90%
	createTestQuizResult(t, ctx, store, "quiz-1", "alice", 0.9, true, true)
	createTestQuizResult(t, ctx, store, "quiz-1", "bob", 0.7, true, true)
	createTestQuizResult(t, ctx, store, "quiz-1", "charlie", 0.5, false, true)
	createTestQuizResult(t, ctx, store, "quiz-1", "diana", 0.8, true, true)

	// Get progress matrix
	matrix, err := store.GetProgressMatrix(ctx, "dist-1")
	if err != nil {
		t.Fatalf("GetProgressMatrix failed: %v", err)
	}

	// Verify aggregation metrics
	var totalScore float64
	var minScore, maxScore float64 = 1.0, 0.0
	passedCount := 0
	completedCount := 0

	for _, student := range matrix.Students {
		completedCount += student.CompletedCount
		passedCount += student.PassedCount
		if student.AverageScore != nil {
			score := *student.AverageScore
			totalScore += score
			if score < minScore {
				minScore = score
			}
			if score > maxScore {
				maxScore = score
			}
		}
	}

	// Verify counts
	if completedCount != 4 {
		t.Errorf("expected total completed=4, got %d", completedCount)
	}
	if passedCount != 3 {
		t.Errorf("expected total passed=3 (alice, bob, diana), got %d", passedCount)
	}

	// Verify score range
	if minScore != 0.5 {
		t.Errorf("expected min score=0.5, got %f", minScore)
	}
	if maxScore != 0.9 {
		t.Errorf("expected max score=0.9, got %f", maxScore)
	}

	// Verify average: (0.9 + 0.7 + 0.5 + 0.8) / 4 = 0.725
	avgScore := totalScore / 4.0
	if avgScore < 0.724 || avgScore > 0.726 {
		t.Errorf("expected average score~0.725, got %f", avgScore)
	}
}

// TestProgressMatrix_EmptyDistribution tests progress for empty distribution.
func TestProgressMatrix_EmptyDistribution(t *testing.T) {
	store, cleanup := setupTestStore(t)
	defer cleanup()

	ctx := context.Background()

	// Distribution with no students or quizzes
	dist := &db.ClassDistribution{
		ID:               "empty-dist",
		Title:            "Empty Distribution",
		SourceResourceID: "/empty/source",
		InstructorID:     "instructor-1",
		CreatedAt:        time.Now(),
	}
	if err := store.CreateDistribution(ctx, dist); err != nil {
		t.Fatalf("failed to create distribution: %v", err)
	}

	// Get progress matrix
	matrix, err := store.GetProgressMatrix(ctx, "empty-dist")
	if err != nil {
		t.Fatalf("GetProgressMatrix failed: %v", err)
	}

	// Verify empty but valid structure
	if len(matrix.Students) != 0 {
		t.Errorf("expected 0 students, got %d", len(matrix.Students))
	}
	if len(matrix.Quizzes) != 0 {
		t.Errorf("expected 0 quizzes, got %d", len(matrix.Quizzes))
	}
	if len(matrix.Matrix) != 0 {
		t.Errorf("expected empty matrix, got %d rows", len(matrix.Matrix))
	}
}

// TestProgressMatrix_MultipleDistributions tests filtering by distribution.
func TestProgressMatrix_MultipleDistributions(t *testing.T) {
	store, cleanup := setupTestStore(t)
	defer cleanup()

	ctx := context.Background()

	// Setup: 2 distributions with different students and quizzes
	createTestDistribution(t, ctx, store, "dist-1", []string{"alice", "bob"})
	createTestDistribution(t, ctx, store, "dist-2", []string{"charlie", "diana"})

	createTestQuizActivity(t, ctx, store, "quiz-1", "dist-1", "Dist1 Quiz", "multiple-choice")
	createTestQuizActivity(t, ctx, store, "quiz-2", "dist-2", "Dist2 Quiz", "multiple-choice")

	createTestQuizResult(t, ctx, store, "quiz-1", "alice", 0.9, true, true)
	createTestQuizResult(t, ctx, store, "quiz-2", "charlie", 0.8, true, true)

	// Get progress for dist-1 only
	matrix, err := store.GetProgressMatrix(ctx, "dist-1")
	if err != nil {
		t.Fatalf("GetProgressMatrix failed: %v", err)
	}

	// Verify only dist-1 data
	if len(matrix.Students) != 2 {
		t.Errorf("expected 2 students (dist-1), got %d", len(matrix.Students))
	}
	if len(matrix.Quizzes) != 1 {
		t.Errorf("expected 1 quiz (dist-1), got %d", len(matrix.Quizzes))
	}

	// Verify quiz is from dist-1
	if matrix.Quizzes[0].Title != "Dist1 Quiz" {
		t.Errorf("expected 'Dist1 Quiz', got '%s'", matrix.Quizzes[0].Title)
	}

	// Verify students are from dist-1
	studentIDs := make(map[string]bool)
	for _, s := range matrix.Students {
		studentIDs[s.ID] = true
	}
	if !studentIDs["alice"] || !studentIDs["bob"] {
		t.Error("expected alice and bob in dist-1")
	}
	if studentIDs["charlie"] || studentIDs["diana"] {
		t.Error("charlie and diana should not be in dist-1")
	}
}

// TestProgressMatrix_StatusTransitions tests all possible cell statuses.
func TestProgressMatrix_StatusTransitions(t *testing.T) {
	store, cleanup := setupTestStore(t)
	defer cleanup()

	ctx := context.Background()

	// Setup: 1 distribution, 4 students, 1 quiz
	createTestDistribution(t, ctx, store, "dist-1", []string{"alice", "bob", "charlie", "diana"})
	createTestQuizActivity(t, ctx, store, "quiz-1", "dist-1", "Status Quiz", "multiple-choice")

	// Alice: passed
	createTestQuizResult(t, ctx, store, "quiz-1", "alice", 0.8, true, true)

	// Bob: failed
	createTestQuizResult(t, ctx, store, "quiz-1", "bob", 0.4, false, true)

	// Charlie: in progress (started but not completed)
	now := time.Now()
	inProgressResult := &db.QuizResult{
		ID:             "result-quiz-1-charlie",
		QuizActivityID: "quiz-1",
		StudentID:      "charlie",
		IsCompleted:    false,
		AttemptCount:   1,
		FirstAttemptAt: &now,
		LastAttemptAt:  &now,
	}
	if err := store.CreateOrUpdateQuizResult(ctx, inProgressResult); err != nil {
		t.Fatalf("failed to create in-progress result: %v", err)
	}

	// Diana: not started (no result)

	// Get progress matrix
	matrix, err := store.GetProgressMatrix(ctx, "dist-1")
	if err != nil {
		t.Fatalf("GetProgressMatrix failed: %v", err)
	}

	// Find students by ID
	studentIndex := make(map[string]int)
	for i, s := range matrix.Students {
		studentIndex[s.ID] = i
	}

	// Verify statuses
	tests := []struct {
		studentID      string
		expectedStatus string
	}{
		{"alice", "passed"},
		{"bob", "failed"},
		{"charlie", "in_progress"},
		{"diana", "not_started"},
	}

	for _, tc := range tests {
		idx := studentIndex[tc.studentID]
		cell := matrix.Matrix[idx][0]
		if cell.Status != tc.expectedStatus {
			t.Errorf("%s: expected status '%s', got '%s'", tc.studentID, tc.expectedStatus, cell.Status)
		}
	}
}

// TestProgressMatrix_V2Quizzes tests that v2 quizzes (from quizzes table) are included.
func TestProgressMatrix_V2Quizzes(t *testing.T) {
	store, cleanup := setupTestStore(t)
	defer cleanup()

	ctx := context.Background()

	// Create distribution with students
	createTestDistribution(t, ctx, store, "dist-v2", []string{"alice", "bob"})

	// Create a v2 quiz (using quizzes table, not quiz_activities)
	v2Quiz := &db.Quiz{
		ID:             "v2-quiz-1",
		DistributionID: "dist-v2",
		Filename:       "test.quiz",
		Title:          "V2 Quiz Test",
		Type:           "multiple-choice",
		PassingScore:   0.6,
		QuizJSON:       `{"title":"V2 Quiz","questions":[]}`,
		RendererHTML:   "<html></html>",
		SourceHash:     "testhash",
	}
	if err := store.CreateQuiz(ctx, v2Quiz); err != nil {
		t.Fatalf("failed to create v2 quiz: %v", err)
	}

	// Create results for v2 quiz (quiz_activity_id stores the v2 quiz ID)
	aliceScore := 0.9
	alicePassed := true
	store.CreateOrUpdateQuizResult(ctx, &db.QuizResult{
		ID:             "result-v2-alice",
		QuizActivityID: "v2-quiz-1", // References v2 quiz ID
		StudentID:      "alice",
		ScoreScaled:    &aliceScore,
		IsPassed:       &alicePassed,
		IsCompleted:    true,
		AttemptCount:   1,
	})

	// Bob: not submitted yet

	// Get progress matrix
	matrix, err := store.GetProgressMatrix(ctx, "dist-v2")
	if err != nil {
		t.Fatalf("GetProgressMatrix failed: %v", err)
	}

	// Verify v2 quiz is included
	if len(matrix.Quizzes) != 1 {
		t.Fatalf("expected 1 quiz (v2), got %d", len(matrix.Quizzes))
	}
	if matrix.Quizzes[0].Title != "V2 Quiz Test" {
		t.Errorf("expected quiz title 'V2 Quiz Test', got '%s'", matrix.Quizzes[0].Title)
	}
	if matrix.Quizzes[0].ID != "v2-quiz-1" {
		t.Errorf("expected quiz ID 'v2-quiz-1', got '%s'", matrix.Quizzes[0].ID)
	}

	// Verify students
	if len(matrix.Students) != 2 {
		t.Fatalf("expected 2 students, got %d", len(matrix.Students))
	}

	// Find students and verify statuses
	studentIndex := make(map[string]int)
	for i, s := range matrix.Students {
		studentIndex[s.ID] = i
	}

	// Alice: passed
	aliceIdx := studentIndex["alice"]
	if matrix.Matrix[aliceIdx][0].Status != "passed" {
		t.Errorf("alice: expected 'passed', got '%s'", matrix.Matrix[aliceIdx][0].Status)
	}
	if matrix.Matrix[aliceIdx][0].Score == nil || *matrix.Matrix[aliceIdx][0].Score != 0.9 {
		t.Errorf("alice: expected score 0.9, got %v", matrix.Matrix[aliceIdx][0].Score)
	}

	// Bob: not_started
	bobIdx := studentIndex["bob"]
	if matrix.Matrix[bobIdx][0].Status != "not_started" {
		t.Errorf("bob: expected 'not_started', got '%s'", matrix.Matrix[bobIdx][0].Status)
	}
}

// TestProgressMatrix_MixedArchitectures tests progress with both legacy and v2 quizzes.
func TestProgressMatrix_MixedArchitectures(t *testing.T) {
	store, cleanup := setupTestStore(t)
	defer cleanup()

	ctx := context.Background()

	// Create distribution with students
	createTestDistribution(t, ctx, store, "dist-mixed", []string{"alice"})

	// Create legacy quiz (quiz_activities)
	createTestQuizActivity(t, ctx, store, "legacy-quiz", "dist-mixed", "Legacy Quiz", "multiple-choice")

	// Create v2 quiz (quizzes table)
	v2Quiz := &db.Quiz{
		ID:             "v2-quiz",
		DistributionID: "dist-mixed",
		Filename:       "v2.quiz",
		Title:          "V2 Quiz",
		Type:           "multiple-choice",
		PassingScore:   0.6,
		QuizJSON:       `{}`,
		RendererHTML:   "<html></html>",
		SourceHash:     "hash",
	}
	store.CreateQuiz(ctx, v2Quiz)

	// Create results for both
	legacyScore := 0.7
	legacyPassed := true
	store.CreateOrUpdateQuizResult(ctx, &db.QuizResult{
		ID:             "result-legacy",
		QuizActivityID: "legacy-quiz",
		StudentID:      "alice",
		ScoreScaled:    &legacyScore,
		IsPassed:       &legacyPassed,
		IsCompleted:    true,
		AttemptCount:   1,
	})

	v2Score := 0.8
	v2Passed := true
	store.CreateOrUpdateQuizResult(ctx, &db.QuizResult{
		ID:             "result-v2",
		QuizActivityID: "v2-quiz",
		StudentID:      "alice",
		ScoreScaled:    &v2Score,
		IsPassed:       &v2Passed,
		IsCompleted:    true,
		AttemptCount:   1,
	})

	// Get progress matrix
	matrix, err := store.GetProgressMatrix(ctx, "dist-mixed")
	if err != nil {
		t.Fatalf("GetProgressMatrix failed: %v", err)
	}

	// Verify both quizzes are included
	if len(matrix.Quizzes) != 2 {
		t.Fatalf("expected 2 quizzes (legacy + v2), got %d", len(matrix.Quizzes))
	}

	// Verify alice has results for both
	if len(matrix.Students) != 1 {
		t.Fatalf("expected 1 student, got %d", len(matrix.Students))
	}

	alice := matrix.Students[0]
	if alice.CompletedCount != 2 {
		t.Errorf("alice: expected CompletedCount=2, got %d", alice.CompletedCount)
	}
	if alice.PassedCount != 2 {
		t.Errorf("alice: expected PassedCount=2, got %d", alice.PassedCount)
	}

	// Verify average score: (0.7 + 0.8) / 2 = 0.75
	if alice.AverageScore == nil || (*alice.AverageScore < 0.74 || *alice.AverageScore > 0.76) {
		t.Errorf("alice: expected AverageScore~0.75, got %v", alice.AverageScore)
	}

	// Verify both cells are "passed"
	for j, quiz := range matrix.Quizzes {
		cell := matrix.Matrix[0][j]
		if cell.Status != "passed" {
			t.Errorf("quiz '%s': expected 'passed', got '%s'", quiz.Title, cell.Status)
		}
	}
}
