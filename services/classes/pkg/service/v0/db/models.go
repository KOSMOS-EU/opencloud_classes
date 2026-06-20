package db

import (
	"time"
)

// Student represents a student in the system.
type Student struct {
	ID           string    `json:"id"`
	PasswordHash string    `json:"-"`
	CreatedAt    time.Time `json:"created_at"`
}

// ClassDistribution represents a distribution of assignments to a class.
type ClassDistribution struct {
	ID               string    `json:"id"`
	SourceResourceID string    `json:"source_resource_id"`
	InstructorID     string    `json:"instructor_id"`
	Title            string    `json:"title"`
	Type             string    `json:"type"` // "assignment" or "learn"
	CreatedAt        time.Time `json:"created_at"`
}

// StudentShare represents a share created for a student.
type StudentShare struct {
	ID                  string    `json:"id"`
	ClassDistributionID string    `json:"class_distribution_id"`
	StudentID           string    `json:"student_id"`
	ShareToken          string    `json:"share_token"`
	ShareLink           string    `json:"share_link"`
	WebDAVLink          string    `json:"webdav_link"`
	Password            string    `json:"password,omitempty"`
	FolderPath          string    `json:"folder_path"`
	ExpiresAt           time.Time `json:"expires_at"`
	CreatedAt           time.Time `json:"created_at"`
}

// Assignment represents an assignment as seen by a student.
type Assignment struct {
	ID                 string     `json:"id"`
	DistributionID     string     `json:"distribution_id"`
	Title              string     `json:"title"`
	Type               string     `json:"type"` // "assignment" or "learn"
	ShareLink          string     `json:"share_link"`
	WebDAVLink         string     `json:"webdav_link"`
	CreatedAt          time.Time  `json:"created_at"`
	ExpiresAt          time.Time  `json:"expires_at"`
	InstructorName     string     `json:"instructor_name,omitempty"`
	Quizzes            []QuizInfo `json:"quizzes,omitempty"`
	ScreencastRoomCode string     `json:"screencast_room_code,omitempty"`
	ScreencastActive   bool       `json:"screencast_active,omitempty"`
}

// QuizInfo represents basic quiz information for display.
type QuizInfo struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Type        string `json:"type"`
	LaunchToken string `json:"launch_token,omitempty"`
}

// QuizResult represents a student's result on a quiz.
type QuizResult struct {
	ID     string `json:"id"`
	QuizID string `json:"quiz_id"`
	StudentID      string     `json:"student_id"`
	ScoreScaled    *float64   `json:"score_scaled,omitempty"`
	IsPassed       *bool      `json:"is_passed,omitempty"`
	IsCompleted    bool       `json:"is_completed"`
	AttemptCount   int        `json:"attempt_count"`
	ResponseData   string     `json:"response_data,omitempty"`
	FirstAttemptAt *time.Time `json:"first_attempt_at,omitempty"`
	LastAttemptAt  *time.Time `json:"last_attempt_at,omitempty"`
}

// ProgressMatrix represents heatmap data for the admin dashboard.
type ProgressMatrix struct {
	Students   []StudentProgress   `json:"students"`
	Quizzes    []QuizSummary       `json:"quizzes"`
	Matrix     [][]ProgressCell    `json:"matrix"`
}

// StudentProgress represents a student's overall progress summary.
type StudentProgress struct {
	ID             string   `json:"id"`
	TotalQuizzes   int      `json:"total_quizzes"`
	CompletedCount int      `json:"completed_count"`
	PassedCount    int      `json:"passed_count"`
	AverageScore   *float64 `json:"average_score,omitempty"`
}

// QuizSummary represents a quiz in the progress matrix.
type QuizSummary struct {
	ID                string `json:"id"`
	Title             string `json:"title"`
	Type              string `json:"type"`
	DistributionID    string `json:"distribution_id"`
	DistributionTitle string `json:"distribution_title"`
}

// ProgressCell represents a single cell in the progress heatmap.
type ProgressCell struct {
	Status       string   `json:"status"` // "not_started", "in_progress", "completed", "passed", "failed"
	Score        *float64 `json:"score,omitempty"`
	AttemptCount int      `json:"attempt_count"`
}

// QuizDetailProgress represents per-question results for a single quiz.
type QuizDetailProgress struct {
	QuizID    string                 `json:"quiz_id"`
	QuizTitle string                 `json:"quiz_title"`
	Questions []QuestionInfo         `json:"questions"`
	Students  []StudentQuizDetail    `json:"students"`
}

// QuestionInfo represents a question in the quiz detail view.
type QuestionInfo struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

// StudentQuizDetail represents one student's per-question results.
type StudentQuizDetail struct {
	StudentID   string            `json:"student_id"`
	Completed   bool              `json:"completed"`
	TotalScore  *float64          `json:"total_score,omitempty"`
	Passed      *bool             `json:"passed,omitempty"`
	Answers     map[string]bool   `json:"answers"` // question_id -> correct
}

// ThemaTaskResult represents a student's completion status for a single task in a thema.
// Two-stage: student marks as completed, teacher optionally confirms.
type ThemaTaskResult struct {
	ID             string     `json:"id"`
	DistributionID string     `json:"distribution_id"`
	StudentID      string     `json:"student_id"`
	TaskFilename   string     `json:"task_filename"`
	IsCompleted    bool       `json:"is_completed"`
	CompletedAt    *time.Time `json:"completed_at,omitempty"`
	ConfirmedBy    string     `json:"confirmed_by,omitempty"` // teacher username who confirmed
	ConfirmedAt    *time.Time `json:"confirmed_at,omitempty"`
}

// ThemaRating represents a student's thumbs up/down rating for a thema.
type ThemaRating struct {
	ID             string    `json:"id"`
	DistributionID string    `json:"distribution_id"`
	StudentID      string    `json:"student_id"`
	Rating         int       `json:"rating"` // 1 = thumbs up, -1 = thumbs down
	CreatedAt      time.Time `json:"created_at"`
}

// ThemaProgress represents a student's overall progress on a thema (for admin view).
type ThemaProgress struct {
	StudentID      string `json:"student_id"`
	TotalTasks     int    `json:"total_tasks"`
	CompletedTasks int    `json:"completed_tasks"`
	Rating         *int   `json:"rating,omitempty"` // nil = not rated
}

// ThemaProgressMatrix is the admin overview for a thema distribution.
type ThemaProgressMatrix struct {
	DistributionID string          `json:"distribution_id"`
	Title          string          `json:"title"`
	TaskFilenames  []string        `json:"task_filenames"`
	Students       []ThemaProgress `json:"students"`
	// Per-student per-task completion: students[i].completions[taskFilenames[j]] = true/false
	Completions    map[string]map[string]bool `json:"completions"` // studentID -> taskFilename -> done
	RatingUp       int             `json:"rating_up"`
	RatingDown     int             `json:"rating_down"`
}

// ScreencastRoom represents a screencast session for a distribution.
type ScreencastRoom struct {
	ID             string     `json:"id"`
	DistributionID string     `json:"distributionId"`
	RoomCode       string     `json:"roomCode"`
	InstructorID   string     `json:"instructorId"`
	IsActive       bool       `json:"isActive"`
	CreatedAt      time.Time  `json:"createdAt"`
	StartedAt      *time.Time `json:"startedAt,omitempty"`
	EndedAt        *time.Time `json:"endedAt,omitempty"`
}

// Quiz represents a quiz definition stored in the database.
// One quiz per distribution (not per student).
type Quiz struct {
	ID              string    `json:"id"`
	DistributionID  string    `json:"distribution_id"`
	Filename        string    `json:"filename"`         // Original .quiz filename
	Title           string    `json:"title"`
	Type            string    `json:"type"`             // multiple-choice, text-input, etc.
	Author          string    `json:"author,omitempty"`
	Subject         string    `json:"subject,omitempty"`
	GradeLevel      string    `json:"grade_level,omitempty"`
	QuizCreatedDate string    `json:"quiz_created_date,omitempty"` // From markdown metadata
	PassingScore    float64   `json:"passing_score"`
	QuizJSON        string    `json:"quiz_json"`        // Parsed questions as JSON
	RendererHTML    string    `json:"renderer_html"`    // HTML renderer template
	SourceHash      string    `json:"source_hash"`      // SHA256 of original .quiz file
	CreatedAt       time.Time `json:"created_at"`       // Deployment timestamp
}
