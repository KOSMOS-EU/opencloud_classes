package svc

import (
	"bufio"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// QuizDefinition represents a parsed .quiz Markdown file.
type QuizDefinition struct {
	Title        string     `json:"title"`
	Type         string     `json:"type"`
	Author       string     `json:"author"`
	Subject      string     `json:"subject"`
	GradeLevel   string     `json:"grade_level"`
	CreatedDate  string     `json:"created_date"`
	PassingScore float64    `json:"passing_score"`
	Questions    []Question `json:"questions"`
}

// Question represents a single question in a quiz.
type Question struct {
	ID       int      `json:"id"`
	Text     string   `json:"text"`
	Type     string   `json:"type"` // multiple-choice, text, rating
	Options  []QuizOption `json:"options,omitempty"`
	Solution string   `json:"solution,omitempty"`
}

// QuizOption represents a single answer option.
type QuizOption struct {
	Text    string `json:"text"`
	Correct bool   `json:"correct"`
}

// ParseQuizMarkdown parses a .quiz Markdown file into a QuizDefinition.
func ParseQuizMarkdown(content []byte) (*QuizDefinition, error) {
	quiz := &QuizDefinition{
		PassingScore: 0.6, // Default 60%
	}

	lines := strings.Split(string(content), "\n")

	// Find separator index (---)
	separatorIdx := -1
	for i, line := range lines {
		if strings.TrimSpace(line) == "---" {
			separatorIdx = i
			break
		}
	}

	// Parse header (before ---)
	headerEnd := len(lines)
	if separatorIdx > 0 {
		headerEnd = separatorIdx
	}
	parseHeader(lines[:headerEnd], quiz)

	// Parse questions (after ---)
	if separatorIdx > 0 && separatorIdx < len(lines)-1 {
		parseQuestions(lines[separatorIdx+1:], quiz)
	} else {
		// No separator, try to parse questions from full content
		parseQuestions(lines, quiz)
	}

	// Auto-detect quiz type if not set
	if quiz.Type == "" {
		quiz.Type = detectQuizType(quiz)
	}

	// Fill defaults
	fillDefaults(quiz)

	return quiz, nil
}

// parseHeader parses the header section of a quiz file.
func parseHeader(lines []string, quiz *QuizDefinition) {
	metadataPattern := regexp.MustCompile(`^\*\*([^:]+):\*\*\s*(.*)$`)

	for _, line := range lines {
		line = strings.TrimSpace(line)

		// Title: # Name
		if strings.HasPrefix(line, "# ") {
			quiz.Title = strings.TrimPrefix(line, "# ")
			continue
		}

		// Metadata: **Key:** Value
		if matches := metadataPattern.FindStringSubmatch(line); matches != nil {
			key := strings.ToLower(strings.TrimSpace(matches[1]))
			value := strings.TrimSpace(matches[2])

			switch key {
			case "typ", "type":
				quiz.Type = normalizeQuizType(value)
			case "autor", "author":
				quiz.Author = value
			case "fach", "subject":
				quiz.Subject = value
			case "klassenstufe", "grade", "grade_level", "klasse":
				quiz.GradeLevel = value
			case "erstellt", "created", "datum", "date":
				quiz.CreatedDate = value
			case "bestehensgrenze", "passing_score", "passing":
				quiz.PassingScore = parsePassingScore(value)
			}
		}
	}
}

// parseQuestions parses the questions section of a quiz file.
func parseQuestions(lines []string, quiz *QuizDefinition) {
	questionPattern := regexp.MustCompile(`^##\s+(?:Frage\s+)?(\d+)\.?`)
	optionPattern := regexp.MustCompile(`^-\s+(.+)$`)
	solutionPattern := regexp.MustCompile(`^>\s+(.+)$`)

	var currentQuestion *Question
	var collectingText bool
	var textBuilder strings.Builder

	for _, line := range lines {
		trimmedLine := strings.TrimSpace(line)

		// New question: ## Frage N or ## N.
		if matches := questionPattern.FindStringSubmatch(trimmedLine); matches != nil {
			// Save previous question
			if currentQuestion != nil {
				currentQuestion.Text = strings.TrimSpace(textBuilder.String())
				quiz.Questions = append(quiz.Questions, *currentQuestion)
			}

			id, _ := strconv.Atoi(matches[1])
			currentQuestion = &Question{
				ID:      id,
				Options: []QuizOption{},
			}
			textBuilder.Reset()
			collectingText = true
			continue
		}

		if currentQuestion == nil {
			continue
		}

		// Option: - Text or - Text *
		if matches := optionPattern.FindStringSubmatch(trimmedLine); matches != nil {
			collectingText = false
			optionText := matches[1]
			correct := false

			// Check for correct marker (* at end)
			if strings.HasSuffix(optionText, " *") || strings.HasSuffix(optionText, "*") {
				correct = true
				optionText = strings.TrimSuffix(optionText, " *")
				optionText = strings.TrimSuffix(optionText, "*")
				optionText = strings.TrimSpace(optionText)
			}

			currentQuestion.Options = append(currentQuestion.Options, QuizOption{
				Text:    optionText,
				Correct: correct,
			})
			continue
		}

		// Solution: > Text
		if matches := solutionPattern.FindStringSubmatch(trimmedLine); matches != nil {
			collectingText = false
			currentQuestion.Solution = matches[1]
			continue
		}

		// Collecting question text
		if collectingText && trimmedLine != "" {
			if textBuilder.Len() > 0 {
				textBuilder.WriteString(" ")
			}
			textBuilder.WriteString(trimmedLine)
		}
	}

	// Save last question
	if currentQuestion != nil {
		currentQuestion.Text = strings.TrimSpace(textBuilder.String())
		quiz.Questions = append(quiz.Questions, *currentQuestion)
	}

	// Detect question types
	for i := range quiz.Questions {
		quiz.Questions[i].Type = detectQuestionType(&quiz.Questions[i])
	}
}

// detectQuizType auto-detects the quiz type based on questions.
func detectQuizType(quiz *QuizDefinition) string {
	if len(quiz.Questions) == 0 {
		return "multiple-choice"
	}

	// Check first question's type
	firstType := quiz.Questions[0].Type

	// If all questions are the same type, use that
	allSame := true
	for _, q := range quiz.Questions {
		if q.Type != firstType {
			allSame = false
			break
		}
	}

	if allSame {
		return firstType
	}

	return "mixed"
}

// detectQuestionType detects the type of a single question.
func detectQuestionType(q *Question) string {
	// Has solution (blockquote) -> text-input
	if q.Solution != "" {
		return "text-input"
	}

	// Has options
	if len(q.Options) > 0 {
		// Check for star rating (options contain only stars)
		isRating := true
		for _, opt := range q.Options {
			if !isStarOption(opt.Text) {
				isRating = false
				break
			}
		}
		if isRating {
			return "self-rating"
		}

		// Check if multiple correct answers
		correctCount := 0
		for _, opt := range q.Options {
			if opt.Correct {
				correctCount++
			}
		}
		if correctCount > 1 {
			return "multiple-select"
		}

		return "multiple-choice"
	}

	return "text-input"
}

// isStarOption checks if an option text contains only stars.
func isStarOption(text string) bool {
	text = strings.TrimSpace(text)
	if text == "" {
		return false
	}
	for _, r := range text {
		if r != '⭐' && r != '*' && r != ' ' {
			return false
		}
	}
	return true
}

// normalizeQuizType normalizes quiz type strings.
func normalizeQuizType(t string) string {
	t = strings.ToLower(strings.TrimSpace(t))
	switch t {
	case "multiple-choice", "multiplechoice", "mc":
		return "multiple-choice"
	case "multiple-select", "multipleselect", "ms":
		return "multiple-select"
	case "text-input", "textinput", "text", "freitext":
		return "text-input"
	case "self-rating", "selfrating", "rating", "selbsteinschätzung":
		return "self-rating"
	default:
		return t
	}
}

// parsePassingScore parses a passing score string to float64.
func parsePassingScore(s string) float64 {
	s = strings.TrimSpace(s)
	s = strings.TrimSuffix(s, "%")
	s = strings.TrimSpace(s)

	if f, err := strconv.ParseFloat(s, 64); err == nil {
		if f > 1 {
			return f / 100.0
		}
		return f
	}

	return 0.6 // Default
}

// fillDefaults fills in default values for missing fields.
func fillDefaults(quiz *QuizDefinition) {
	if quiz.Title == "" {
		quiz.Title = "Quiz"
	}
	if quiz.Author == "" {
		quiz.Author = "Unbekannt"
	}
	if quiz.CreatedDate == "" {
		quiz.CreatedDate = time.Now().Format("2006-01-02")
	}
	if quiz.Type == "" {
		quiz.Type = "multiple-choice"
	}
}

// ValidateQuiz validates a quiz definition.
func ValidateQuiz(quiz *QuizDefinition) []string {
	var errors []string

	if len(quiz.Questions) == 0 {
		errors = append(errors, "Quiz enthält keine Fragen")
	}

	for i, q := range quiz.Questions {
		if q.Text == "" {
			errors = append(errors, "Frage "+strconv.Itoa(i+1)+" hat keinen Text")
		}

		// Multiple choice must have at least one correct answer
		if q.Type == "multiple-choice" || q.Type == "multiple-select" {
			hasCorrect := false
			for _, opt := range q.Options {
				if opt.Correct {
					hasCorrect = true
					break
				}
			}
			if !hasCorrect && len(q.Options) > 0 {
				errors = append(errors, "Frage "+strconv.Itoa(i+1)+" hat keine richtige Antwort markiert")
			}
		}
	}

	return errors
}

// QuizToJSON returns the quiz questions without correct answers (for client).
func QuizToClientJSON(quiz *QuizDefinition) *QuizDefinition {
	clientQuiz := &QuizDefinition{
		Title:        quiz.Title,
		Type:         quiz.Type,
		Author:       quiz.Author,
		Subject:      quiz.Subject,
		GradeLevel:   quiz.GradeLevel,
		CreatedDate:  quiz.CreatedDate,
		PassingScore: quiz.PassingScore,
		Questions:    make([]Question, len(quiz.Questions)),
	}

	for i, q := range quiz.Questions {
		clientQuiz.Questions[i] = Question{
			ID:      q.ID,
			Text:    q.Text,
			Type:    q.Type,
			Options: make([]QuizOption, len(q.Options)),
		}
		for j, opt := range q.Options {
			clientQuiz.Questions[i].Options[j] = QuizOption{
				Text:    opt.Text,
				Correct: false, // Never expose correct answers to client
			}
		}
		// Don't include Solution for client
	}

	return clientQuiz
}

// CalculateScore calculates the score for given answers.
func CalculateScore(quiz *QuizDefinition, answers map[string]interface{}) (float64, map[int]bool) {
	if len(quiz.Questions) == 0 {
		return 0, nil
	}

	correctMap := make(map[int]bool)
	correctCount := 0

	for _, q := range quiz.Questions {
		answerKey := "q_" + strconv.Itoa(q.ID)
		answer, exists := answers[answerKey]
		if !exists {
			correctMap[q.ID] = false
			continue
		}

		isCorrect := false

		switch q.Type {
		case "multiple-choice":
			// Answer is option index (string or number)
			answerIdx := -1
			switch v := answer.(type) {
			case string:
				answerIdx, _ = strconv.Atoi(v)
			case float64:
				answerIdx = int(v)
			case int:
				answerIdx = v
			}

			if answerIdx >= 0 && answerIdx < len(q.Options) {
				isCorrect = q.Options[answerIdx].Correct
			}

		case "multiple-select":
			// Answer is array of indices
			// TODO: Implement multiple-select scoring

		case "text-input":
			// Simple string comparison (case-insensitive)
			answerStr, ok := answer.(string)
			if ok && q.Solution != "" {
				isCorrect = strings.EqualFold(strings.TrimSpace(answerStr), strings.TrimSpace(q.Solution))
			}

		case "self-rating":
			// Self-rating is always "correct" (it's self-assessment)
			isCorrect = true
		}

		correctMap[q.ID] = isCorrect
		if isCorrect {
			correctCount++
		}
	}

	score := float64(correctCount) / float64(len(quiz.Questions))
	return score, correctMap
}

// QuizMarkdownScanner provides a line-by-line scanner for quiz files.
type QuizMarkdownScanner struct {
	scanner *bufio.Scanner
	line    string
	lineNum int
}

// NewQuizMarkdownScanner creates a new scanner for quiz content.
func NewQuizMarkdownScanner(content string) *QuizMarkdownScanner {
	return &QuizMarkdownScanner{
		scanner: bufio.NewScanner(strings.NewReader(content)),
	}
}

// Scan advances to the next line.
func (s *QuizMarkdownScanner) Scan() bool {
	if s.scanner.Scan() {
		s.line = s.scanner.Text()
		s.lineNum++
		return true
	}
	return false
}

// Line returns the current line.
func (s *QuizMarkdownScanner) Line() string {
	return s.line
}

// LineNum returns the current line number.
func (s *QuizMarkdownScanner) LineNum() int {
	return s.lineNum
}
