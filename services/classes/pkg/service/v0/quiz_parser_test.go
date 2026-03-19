package svc

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// getTestDataPath returns the absolute path to the testdata directory.
func getTestDataPath() string {
	_, filename, _, _ := runtime.Caller(0)
	dir := filepath.Dir(filename)
	// From pkg/service/v0/ go up 3 levels to services/classes/, then into testdata
	return filepath.Join(dir, "..", "..", "..", "testdata", "quizzes")
}

func readTestFile(t *testing.T, subpath string) []byte {
	t.Helper()
	path := filepath.Join(getTestDataPath(), subpath)
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed to read test file %s: %v", path, err)
	}
	return content
}

func TestParseValidQuiz(t *testing.T) {
	content := readTestFile(t, "valid/complete.quiz")

	quiz, err := ParseQuizMarkdown(content)
	if err != nil {
		t.Fatalf("failed to parse quiz: %v", err)
	}

	// Check metadata
	if quiz.Title != "Mechanik Grundlagen" {
		t.Errorf("expected title 'Mechanik Grundlagen', got '%s'", quiz.Title)
	}
	if quiz.Type != "multiple-choice" {
		t.Errorf("expected type 'multiple-choice', got '%s'", quiz.Type)
	}
	if quiz.Author != "Dr. Schmidt" {
		t.Errorf("expected author 'Dr. Schmidt', got '%s'", quiz.Author)
	}
	if quiz.Subject != "Physik" {
		t.Errorf("expected subject 'Physik', got '%s'", quiz.Subject)
	}
	if quiz.GradeLevel != "9" {
		t.Errorf("expected grade level '9', got '%s'", quiz.GradeLevel)
	}
	if quiz.CreatedDate != "2026-03-15" {
		t.Errorf("expected created date '2026-03-15', got '%s'", quiz.CreatedDate)
	}
	if quiz.PassingScore != 0.6 {
		t.Errorf("expected passing score 0.6, got %f", quiz.PassingScore)
	}

	// Check questions
	if len(quiz.Questions) != 3 {
		t.Fatalf("expected 3 questions, got %d", len(quiz.Questions))
	}

	// Question 1
	q1 := quiz.Questions[0]
	if q1.ID != 1 {
		t.Errorf("expected question ID 1, got %d", q1.ID)
	}
	if q1.Text != "Was ist die SI-Einheit der Kraft?" {
		t.Errorf("unexpected question text: %s", q1.Text)
	}
	if len(q1.Options) != 4 {
		t.Errorf("expected 4 options, got %d", len(q1.Options))
	}
	if !q1.Options[1].Correct {
		t.Error("expected option 2 (Newton) to be correct")
	}
	if q1.Options[0].Correct || q1.Options[2].Correct || q1.Options[3].Correct {
		t.Error("unexpected correct options")
	}
}

func TestParseMinimalQuiz(t *testing.T) {
	content := readTestFile(t, "valid/minimal.quiz")

	quiz, err := ParseQuizMarkdown(content)
	if err != nil {
		t.Fatalf("failed to parse quiz: %v", err)
	}

	if quiz.Title != "Kurzer Test" {
		t.Errorf("expected title 'Kurzer Test', got '%s'", quiz.Title)
	}
	if len(quiz.Questions) != 1 {
		t.Fatalf("expected 1 question, got %d", len(quiz.Questions))
	}
	if !quiz.Questions[0].Options[0].Correct {
		t.Error("expected first option to be correct")
	}

	// Check defaults
	if quiz.Author != "Unbekannt" {
		t.Errorf("expected default author 'Unbekannt', got '%s'", quiz.Author)
	}
	if quiz.PassingScore != 0.6 {
		t.Errorf("expected default passing score 0.6, got %f", quiz.PassingScore)
	}
}

func TestParseMultitypeQuiz(t *testing.T) {
	content := readTestFile(t, "valid/multitype.quiz")

	quiz, err := ParseQuizMarkdown(content)
	if err != nil {
		t.Fatalf("failed to parse quiz: %v", err)
	}

	if len(quiz.Questions) != 3 {
		t.Fatalf("expected 3 questions, got %d", len(quiz.Questions))
	}

	// Question 1: multiple-choice
	if quiz.Questions[0].Type != "multiple-choice" {
		t.Errorf("expected question 1 type 'multiple-choice', got '%s'", quiz.Questions[0].Type)
	}

	// Question 2: text-input
	if quiz.Questions[1].Type != "text-input" {
		t.Errorf("expected question 2 type 'text-input', got '%s'", quiz.Questions[1].Type)
	}
	if quiz.Questions[1].Solution != "Pflanzen wandeln Licht in Energie um" {
		t.Errorf("unexpected solution: %s", quiz.Questions[1].Solution)
	}

	// Question 3: self-rating
	if quiz.Questions[2].Type != "self-rating" {
		t.Errorf("expected question 3 type 'self-rating', got '%s'", quiz.Questions[2].Type)
	}
}

func TestParseTextInputQuiz(t *testing.T) {
	content := readTestFile(t, "valid/text-input.quiz")

	quiz, err := ParseQuizMarkdown(content)
	if err != nil {
		t.Fatalf("failed to parse quiz: %v", err)
	}

	if quiz.Type != "text-input" {
		t.Errorf("expected type 'text-input', got '%s'", quiz.Type)
	}
	if len(quiz.Questions) != 2 {
		t.Fatalf("expected 2 questions, got %d", len(quiz.Questions))
	}
	if quiz.Questions[0].Solution != "house" {
		t.Errorf("expected solution 'house', got '%s'", quiz.Questions[0].Solution)
	}
	if quiz.Questions[1].Solution != "school" {
		t.Errorf("expected solution 'school', got '%s'", quiz.Questions[1].Solution)
	}
}

func TestParseWithExtraWhitespace(t *testing.T) {
	content := readTestFile(t, "edge-cases/whitespace.quiz")

	quiz, err := ParseQuizMarkdown(content)
	if err != nil {
		t.Fatalf("failed to parse quiz: %v", err)
	}

	if quiz.Title != "Test mit Leerzeilen" {
		t.Errorf("unexpected title: '%s'", quiz.Title)
	}
	if quiz.Author != "Max Mustermann" {
		t.Errorf("expected author 'Max Mustermann', got '%s'", quiz.Author)
	}
	if len(quiz.Questions) != 1 {
		t.Fatalf("expected 1 question, got %d", len(quiz.Questions))
	}
	if len(quiz.Questions[0].Options) != 3 {
		t.Errorf("expected 3 options, got %d", len(quiz.Questions[0].Options))
	}
	if !quiz.Questions[0].Options[1].Correct {
		t.Error("expected option B to be correct")
	}
}

func TestParseMetadataVariations(t *testing.T) {
	content := readTestFile(t, "edge-cases/case-variations.quiz")

	quiz, err := ParseQuizMarkdown(content)
	if err != nil {
		t.Fatalf("failed to parse quiz: %v", err)
	}

	// Case-insensitive metadata
	if quiz.Type != "multiple-choice" {
		t.Errorf("expected type 'multiple-choice', got '%s'", quiz.Type)
	}
	if quiz.Author != "Test" {
		t.Errorf("expected author 'Test', got '%s'", quiz.Author)
	}
	if quiz.Subject != "Informatik" {
		t.Errorf("expected subject 'Informatik', got '%s'", quiz.Subject)
	}
	if quiz.PassingScore != 0.7 {
		t.Errorf("expected passing score 0.7, got %f", quiz.PassingScore)
	}
}

func TestParseQuestionVariations(t *testing.T) {
	content := readTestFile(t, "edge-cases/alt-syntax.quiz")

	quiz, err := ParseQuizMarkdown(content)
	if err != nil {
		t.Fatalf("failed to parse quiz: %v", err)
	}

	if len(quiz.Questions) != 2 {
		t.Fatalf("expected 2 questions, got %d", len(quiz.Questions))
	}

	// ## 1. syntax
	if quiz.Questions[0].ID != 1 {
		t.Errorf("expected question ID 1, got %d", quiz.Questions[0].ID)
	}

	// Option without space before *
	if !quiz.Questions[0].Options[1].Correct {
		t.Error("expected option B to be correct (B*)")
	}

	// Passing score as decimal
	if quiz.PassingScore != 0.6 {
		t.Errorf("expected passing score 0.6, got %f", quiz.PassingScore)
	}
}

func TestParseErrorHandling(t *testing.T) {
	content := readTestFile(t, "invalid/no-questions.quiz")

	quiz, err := ParseQuizMarkdown(content)
	if err != nil {
		t.Fatalf("parse should not fail, but validation should: %v", err)
	}

	errors := ValidateQuiz(quiz)
	if len(errors) == 0 {
		t.Error("expected validation errors for quiz with no questions")
	}

	found := false
	for _, e := range errors {
		if e == "Quiz enthält keine Fragen" {
			found = true
			break
		}
	}
	if !found {
		t.Error("expected 'Quiz enthält keine Fragen' error")
	}
}

func TestValidateNoCorrectAnswer(t *testing.T) {
	content := readTestFile(t, "invalid/no-correct-answer.quiz")

	quiz, err := ParseQuizMarkdown(content)
	if err != nil {
		t.Fatalf("parse should not fail: %v", err)
	}

	errors := ValidateQuiz(quiz)
	if len(errors) == 0 {
		t.Error("expected validation errors for quiz with no correct answer")
	}

	found := false
	for _, e := range errors {
		if e == "Frage 1 hat keine richtige Antwort markiert" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("expected correct answer validation error, got: %v", errors)
	}
}

func TestQuizToClientJSON(t *testing.T) {
	quiz := &QuizDefinition{
		Title:        "Test",
		Type:         "multiple-choice",
		PassingScore: 0.6,
		Questions: []Question{
			{
				ID:   1,
				Text: "Question?",
				Type: "multiple-choice",
				Options: []QuizOption{
					{Text: "A", Correct: false},
					{Text: "B", Correct: true},
				},
				Solution: "secret",
			},
		},
	}

	clientQuiz := QuizToClientJSON(quiz)

	// Should not expose correct answers
	for _, q := range clientQuiz.Questions {
		for _, opt := range q.Options {
			if opt.Correct {
				t.Error("client JSON should not expose correct answers")
			}
		}
		if q.Solution != "" {
			t.Error("client JSON should not expose solution")
		}
	}
}

func TestCalculateScore(t *testing.T) {
	quiz := &QuizDefinition{
		Questions: []Question{
			{
				ID:   1,
				Type: "multiple-choice",
				Options: []QuizOption{
					{Text: "A", Correct: false},
					{Text: "B", Correct: true},
					{Text: "C", Correct: false},
				},
			},
			{
				ID:       2,
				Type:     "text-input",
				Solution: "answer",
			},
		},
	}

	// All correct
	answers1 := map[string]interface{}{
		"q_1": "1", // B is index 1
		"q_2": "answer",
	}
	score1, _ := CalculateScore(quiz, answers1)
	if score1 != 1.0 {
		t.Errorf("expected score 1.0, got %f", score1)
	}

	// Half correct
	answers2 := map[string]interface{}{
		"q_1": "0", // A is wrong
		"q_2": "answer",
	}
	score2, _ := CalculateScore(quiz, answers2)
	if score2 != 0.5 {
		t.Errorf("expected score 0.5, got %f", score2)
	}

	// None correct
	answers3 := map[string]interface{}{
		"q_1": "2",     // C is wrong
		"q_2": "wrong", // wrong text
	}
	score3, _ := CalculateScore(quiz, answers3)
	if score3 != 0.0 {
		t.Errorf("expected score 0.0, got %f", score3)
	}
}

func TestCalculateScoreCaseInsensitive(t *testing.T) {
	quiz := &QuizDefinition{
		Questions: []Question{
			{
				ID:       1,
				Type:     "text-input",
				Solution: "House",
			},
		},
	}

	answers := map[string]interface{}{
		"q_1": "house", // lowercase
	}
	score, _ := CalculateScore(quiz, answers)
	if score != 1.0 {
		t.Errorf("expected score 1.0 (case-insensitive), got %f", score)
	}
}

func TestParseAllValidFiles(t *testing.T) {
	pattern := filepath.Join(getTestDataPath(), "valid", "*.quiz")
	files, err := filepath.Glob(pattern)
	if err != nil {
		t.Fatalf("failed to glob test files: %v", err)
	}

	if len(files) == 0 {
		t.Fatalf("no test files found at %s", pattern)
	}

	for _, file := range files {
		t.Run(filepath.Base(file), func(t *testing.T) {
			content, err := os.ReadFile(file)
			if err != nil {
				t.Fatalf("failed to read file: %v", err)
			}

			quiz, err := ParseQuizMarkdown(content)
			if err != nil {
				t.Fatalf("failed to parse: %v", err)
			}

			if quiz.Title == "" {
				t.Error("quiz should have a title")
			}
		})
	}
}

func TestParseAllEdgeCaseFiles(t *testing.T) {
	pattern := filepath.Join(getTestDataPath(), "edge-cases", "*.quiz")
	files, err := filepath.Glob(pattern)
	if err != nil {
		t.Fatalf("failed to glob test files: %v", err)
	}

	if len(files) == 0 {
		t.Fatalf("no test files found at %s", pattern)
	}

	for _, file := range files {
		t.Run(filepath.Base(file), func(t *testing.T) {
			content, err := os.ReadFile(file)
			if err != nil {
				t.Fatalf("failed to read file: %v", err)
			}

			quiz, err := ParseQuizMarkdown(content)
			if err != nil {
				t.Fatalf("failed to parse: %v", err)
			}

			if quiz.Title == "" {
				t.Error("quiz should have a title")
			}
		})
	}
}
