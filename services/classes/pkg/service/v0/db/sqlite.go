package db

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"time"

	_ "github.com/mattn/go-sqlite3"
	"golang.org/x/crypto/bcrypt"
)

// SQLiteStore implements the Store interface using SQLite.
type SQLiteStore struct {
	db *sql.DB
}

// NewSQLiteStore creates a new SQLite store.
func NewSQLiteStore(dsn string) (*SQLiteStore, error) {
	db, err := sql.Open("sqlite3", dsn)
	if err != nil {
		return nil, err
	}

	store := &SQLiteStore{db: db}
	if err := store.migrate(); err != nil {
		db.Close()
		return nil, err
	}

	return store, nil
}

// migrate creates the database schema.
func (s *SQLiteStore) migrate() error {
	schema := `
	CREATE TABLE IF NOT EXISTS students (
		id TEXT PRIMARY KEY,
		password_hash TEXT NOT NULL,
		created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
	);

	CREATE TABLE IF NOT EXISTS class_distributions (
		id TEXT PRIMARY KEY,
		source_resource_id TEXT NOT NULL,
		instructor_id TEXT NOT NULL,
		title TEXT,
		created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
	);

	CREATE TABLE IF NOT EXISTS student_shares (
		id TEXT PRIMARY KEY,
		class_distribution_id TEXT NOT NULL,
		student_id TEXT NOT NULL,
		share_token TEXT NOT NULL,
		share_link TEXT NOT NULL,
		webdav_link TEXT DEFAULT '',
		password TEXT,
		folder_path TEXT NOT NULL,
		expires_at TIMESTAMP NOT NULL,
		created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		FOREIGN KEY (class_distribution_id) REFERENCES class_distributions(id) ON DELETE CASCADE,
		FOREIGN KEY (student_id) REFERENCES students(id)
	);

	CREATE INDEX IF NOT EXISTS idx_shares_student ON student_shares(student_id);
	CREATE INDEX IF NOT EXISTS idx_shares_distribution ON student_shares(class_distribution_id);
	CREATE INDEX IF NOT EXISTS idx_distributions_instructor ON class_distributions(instructor_id);

	-- Quiz results per student
	CREATE TABLE IF NOT EXISTS quiz_results (
		id TEXT PRIMARY KEY,
		quiz_id TEXT NOT NULL,
		student_id TEXT NOT NULL,
		score_scaled REAL,
		is_passed BOOLEAN,
		is_completed BOOLEAN DEFAULT FALSE,
		attempt_count INTEGER DEFAULT 0,
		response_data TEXT,
		first_attempt_at TIMESTAMP,
		last_attempt_at TIMESTAMP,
		UNIQUE(quiz_id, student_id),
		FOREIGN KEY (quiz_id) REFERENCES quizzes(id) ON DELETE CASCADE,
		FOREIGN KEY (student_id) REFERENCES students(id) ON DELETE CASCADE
	);

	CREATE INDEX IF NOT EXISTS idx_quiz_results_quiz ON quiz_results(quiz_id);
	CREATE INDEX IF NOT EXISTS idx_quiz_results_student ON quiz_results(student_id);

	-- Quizzes table: One quiz per distribution (not per student)
	-- Stores parsed quiz data and renderer HTML from deployer
	CREATE TABLE IF NOT EXISTS quizzes (
		id TEXT PRIMARY KEY,
		distribution_id TEXT NOT NULL,
		filename TEXT NOT NULL,
		title TEXT NOT NULL,
		type TEXT NOT NULL,
		author TEXT,
		subject TEXT,
		grade_level TEXT,
		quiz_created_date TEXT,
		passing_score REAL DEFAULT 0.6,
		quiz_json TEXT NOT NULL,
		renderer_html TEXT NOT NULL,
		source_hash TEXT NOT NULL,
		created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		FOREIGN KEY (distribution_id) REFERENCES class_distributions(id) ON DELETE CASCADE
	);

	CREATE INDEX IF NOT EXISTS idx_quizzes_distribution ON quizzes(distribution_id);

	-- Screencast rooms for live screen sharing
	CREATE TABLE IF NOT EXISTS screencast_rooms (
		id TEXT PRIMARY KEY,
		distribution_id TEXT NOT NULL,
		room_code TEXT NOT NULL UNIQUE,
		instructor_id TEXT NOT NULL,
		is_active BOOLEAN DEFAULT FALSE,
		created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		started_at TIMESTAMP,
		ended_at TIMESTAMP,
		FOREIGN KEY (distribution_id) REFERENCES class_distributions(id) ON DELETE CASCADE
	);

	CREATE INDEX IF NOT EXISTS idx_screencast_rooms_distribution ON screencast_rooms(distribution_id);
	CREATE INDEX IF NOT EXISTS idx_screencast_rooms_code ON screencast_rooms(room_code);
	`

	_, err := s.db.Exec(schema)
	if err != nil {
		return err
	}

	// Migration: Add webdav_link column if it doesn't exist (for existing databases)
	_, _ = s.db.Exec("ALTER TABLE student_shares ADD COLUMN webdav_link TEXT DEFAULT ''")

	// Migration: Add type column to class_distributions (default "assignment")
	_, _ = s.db.Exec("ALTER TABLE class_distributions ADD COLUMN type TEXT DEFAULT 'assignment'")

	// Thema task results
	_, err = s.db.Exec(`
	CREATE TABLE IF NOT EXISTS thema_task_results (
		id TEXT PRIMARY KEY,
		distribution_id TEXT NOT NULL,
		student_id TEXT NOT NULL,
		task_filename TEXT NOT NULL,
		is_completed BOOLEAN DEFAULT FALSE,
		completed_at TIMESTAMP,
		confirmed_by TEXT DEFAULT '',
		confirmed_at TIMESTAMP,
		UNIQUE(distribution_id, student_id, task_filename),
		FOREIGN KEY (distribution_id) REFERENCES class_distributions(id) ON DELETE CASCADE,
		FOREIGN KEY (student_id) REFERENCES students(id) ON DELETE CASCADE
	);
	CREATE INDEX IF NOT EXISTS idx_thema_task_results_dist ON thema_task_results(distribution_id);
	CREATE INDEX IF NOT EXISTS idx_thema_task_results_student ON thema_task_results(student_id);
	`)
	if err != nil {
		return err
	}

	// Thema ratings (thumbs up/down)
	_, err = s.db.Exec(`
	CREATE TABLE IF NOT EXISTS thema_ratings (
		id TEXT PRIMARY KEY,
		distribution_id TEXT NOT NULL,
		student_id TEXT NOT NULL,
		rating INTEGER NOT NULL,
		created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		UNIQUE(distribution_id, student_id),
		FOREIGN KEY (distribution_id) REFERENCES class_distributions(id) ON DELETE CASCADE,
		FOREIGN KEY (student_id) REFERENCES students(id) ON DELETE CASCADE
	);
	CREATE INDEX IF NOT EXISTS idx_thema_ratings_dist ON thema_ratings(distribution_id);
	`)
	if err != nil {
		return err
	}

	return nil
}

// Close closes the database connection.
func (s *SQLiteStore) Close() error {
	return s.db.Close()
}

// CreateStudent creates a new student.
func (s *SQLiteStore) CreateStudent(ctx context.Context, id, passwordHash string) error {
	_, err := s.db.ExecContext(ctx,
		"INSERT INTO students (id, password_hash) VALUES (?, ?)",
		id, passwordHash)
	return err
}

// GetStudent retrieves a student by ID.
func (s *SQLiteStore) GetStudent(ctx context.Context, id string) (*Student, error) {
	var student Student
	err := s.db.QueryRowContext(ctx,
		"SELECT id, password_hash, created_at FROM students WHERE id = ?",
		id).Scan(&student.ID, &student.PasswordHash, &student.CreatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &student, nil
}

// ValidateStudent validates student credentials.
func (s *SQLiteStore) ValidateStudent(ctx context.Context, id, password string) (*Student, error) {
	student, err := s.GetStudent(ctx, id)
	if err != nil {
		return nil, err
	}
	if student == nil {
		return nil, errors.New("student not found")
	}

	if err := bcrypt.CompareHashAndPassword([]byte(student.PasswordHash), []byte(password)); err != nil {
		return nil, errors.New("invalid password")
	}

	return student, nil
}

// UpdateStudentPassword updates the student's password.
func (s *SQLiteStore) UpdateStudentPassword(ctx context.Context, id, passwordHash string) error {
	_, err := s.db.ExecContext(ctx,
		"UPDATE students SET password_hash = ? WHERE id = ?",
		passwordHash, id)
	return err
}

// DeleteStudent deletes a student and all their shares.
func (s *SQLiteStore) DeleteStudent(ctx context.Context, id string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Delete shares first (no FK constraint but good practice)
	_, err = tx.ExecContext(ctx, "DELETE FROM student_shares WHERE student_id = ?", id)
	if err != nil {
		return err
	}

	// Delete student
	result, err := tx.ExecContext(ctx, "DELETE FROM students WHERE id = ?", id)
	if err != nil {
		return err
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return errors.New("student not found")
	}

	return tx.Commit()
}

// CreateDistribution creates a new class distribution.
func (s *SQLiteStore) CreateDistribution(ctx context.Context, dist *ClassDistribution) error {
	distType := dist.Type
	if distType == "" {
		distType = "assignment"
	}
	_, err := s.db.ExecContext(ctx,
		"INSERT INTO class_distributions (id, source_resource_id, instructor_id, title, type) VALUES (?, ?, ?, ?, ?)",
		dist.ID, dist.SourceResourceID, dist.InstructorID, dist.Title, distType)
	return err
}

// GetDistribution retrieves a distribution by ID.
func (s *SQLiteStore) GetDistribution(ctx context.Context, id string) (*ClassDistribution, error) {
	var dist ClassDistribution
	err := s.db.QueryRowContext(ctx,
		"SELECT id, source_resource_id, instructor_id, title, COALESCE(type, 'assignment'), created_at FROM class_distributions WHERE id = ?",
		id).Scan(&dist.ID, &dist.SourceResourceID, &dist.InstructorID, &dist.Title, &dist.Type, &dist.CreatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &dist, nil
}

// ListDistributions lists all distributions for an instructor.
func (s *SQLiteStore) ListDistributions(ctx context.Context, instructorID string) ([]*ClassDistribution, error) {
	rows, err := s.db.QueryContext(ctx,
		"SELECT id, source_resource_id, instructor_id, title, COALESCE(type, 'assignment'), created_at FROM class_distributions WHERE instructor_id = ? ORDER BY created_at DESC",
		instructorID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var distributions []*ClassDistribution
	for rows.Next() {
		var dist ClassDistribution
		if err := rows.Scan(&dist.ID, &dist.SourceResourceID, &dist.InstructorID, &dist.Title, &dist.Type, &dist.CreatedAt); err != nil {
			return nil, err
		}
		distributions = append(distributions, &dist)
	}
	return distributions, rows.Err()
}

// DeleteDistribution deletes a distribution.
func (s *SQLiteStore) DeleteDistribution(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM class_distributions WHERE id = ?", id)
	return err
}

// SaveShare saves a student share.
func (s *SQLiteStore) SaveShare(ctx context.Context, share *StudentShare) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO student_shares
		(id, class_distribution_id, student_id, share_token, share_link, webdav_link, password, folder_path, expires_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		share.ID, share.ClassDistributionID, share.StudentID, share.ShareToken,
		share.ShareLink, share.WebDAVLink, share.Password, share.FolderPath, share.ExpiresAt)
	return err
}

// GetShare retrieves a share by ID.
func (s *SQLiteStore) GetShare(ctx context.Context, id string) (*StudentShare, error) {
	var share StudentShare
	err := s.db.QueryRowContext(ctx,
		`SELECT id, class_distribution_id, student_id, share_token, share_link, password, folder_path, expires_at, created_at
		FROM student_shares WHERE id = ?`,
		id).Scan(&share.ID, &share.ClassDistributionID, &share.StudentID, &share.ShareToken,
		&share.ShareLink, &share.Password, &share.FolderPath, &share.ExpiresAt, &share.CreatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &share, nil
}

// GetStudentAssignments retrieves all active assignments for a student.
// Assignments expired more than 24 hours ago are hidden.
func (s *SQLiteStore) GetStudentAssignments(ctx context.Context, studentID string) ([]*Assignment, error) {
	// Show assignments that haven't expired or expired within the last 24 hours
	cutoffTime := time.Now().Add(-24 * time.Hour)
	rows, err := s.db.QueryContext(ctx,
		`SELECT ss.id, cd.id, cd.title, COALESCE(cd.type, 'assignment'), ss.share_link, COALESCE(ss.webdav_link, ''), ss.created_at, ss.expires_at, cd.instructor_id
		FROM student_shares ss
		JOIN class_distributions cd ON ss.class_distribution_id = cd.id
		WHERE ss.student_id = ? AND ss.expires_at > ?
		ORDER BY ss.created_at DESC`,
		studentID, cutoffTime)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var assignments []*Assignment
	for rows.Next() {
		var a Assignment
		var instructorID string
		if err := rows.Scan(&a.ID, &a.DistributionID, &a.Title, &a.Type, &a.ShareLink, &a.WebDAVLink, &a.CreatedAt, &a.ExpiresAt, &instructorID); err != nil {
			return nil, err
		}
		a.InstructorName = instructorID // Could be resolved to actual name
		assignments = append(assignments, &a)
	}
	return assignments, rows.Err()
}

// GetDistributionShares retrieves all shares for a distribution.
func (s *SQLiteStore) GetDistributionShares(ctx context.Context, distributionID string) ([]*StudentShare, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, class_distribution_id, student_id, share_token, share_link, password, folder_path, expires_at, created_at
		FROM student_shares WHERE class_distribution_id = ?`,
		distributionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var shares []*StudentShare
	for rows.Next() {
		var share StudentShare
		if err := rows.Scan(&share.ID, &share.ClassDistributionID, &share.StudentID, &share.ShareToken,
			&share.ShareLink, &share.Password, &share.FolderPath, &share.ExpiresAt, &share.CreatedAt); err != nil {
			return nil, err
		}
		shares = append(shares, &share)
	}
	return shares, rows.Err()
}

// RevokeDistributionShares deletes all shares for a distribution.
func (s *SQLiteStore) RevokeDistributionShares(ctx context.Context, distributionID string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM student_shares WHERE class_distribution_id = ?", distributionID)
	return err
}

// ListAllStudents returns all students (for admin).
func (s *SQLiteStore) ListAllStudents(ctx context.Context) ([]*Student, error) {
	rows, err := s.db.QueryContext(ctx,
		"SELECT id, password_hash, created_at FROM students ORDER BY created_at DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var students []*Student
	for rows.Next() {
		var student Student
		if err := rows.Scan(&student.ID, &student.PasswordHash, &student.CreatedAt); err != nil {
			return nil, err
		}
		students = append(students, &student)
	}
	return students, rows.Err()
}

// ListAllDistributions returns all distributions (for admin).
func (s *SQLiteStore) ListAllDistributions(ctx context.Context) ([]*ClassDistribution, error) {
	rows, err := s.db.QueryContext(ctx,
		"SELECT id, source_resource_id, instructor_id, title, COALESCE(type, 'assignment'), created_at FROM class_distributions ORDER BY created_at DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var distributions []*ClassDistribution
	for rows.Next() {
		var dist ClassDistribution
		if err := rows.Scan(&dist.ID, &dist.SourceResourceID, &dist.InstructorID, &dist.Title, &dist.Type, &dist.CreatedAt); err != nil {
			return nil, err
		}
		distributions = append(distributions, &dist)
	}
	return distributions, rows.Err()
}

// === Quiz Result Methods ===

// CreateOrUpdateQuizResult creates or updates a quiz result.
func (s *SQLiteStore) CreateOrUpdateQuizResult(ctx context.Context, result *QuizResult) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO quiz_results (id, quiz_id, student_id, score_scaled, is_passed, is_completed, attempt_count, response_data, first_attempt_at, last_attempt_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(quiz_id, student_id) DO UPDATE SET
			score_scaled = excluded.score_scaled,
			is_passed = excluded.is_passed,
			is_completed = excluded.is_completed,
			attempt_count = excluded.attempt_count,
			response_data = excluded.response_data,
			last_attempt_at = excluded.last_attempt_at`,
		result.ID, result.QuizID, result.StudentID, result.ScoreScaled,
		result.IsPassed, result.IsCompleted, result.AttemptCount, result.ResponseData,
		result.FirstAttemptAt, result.LastAttemptAt)
	return err
}

// GetQuizResult retrieves a quiz result for a student.
func (s *SQLiteStore) GetQuizResult(ctx context.Context, quizID, studentID string) (*QuizResult, error) {
	var result QuizResult
	var scoreScaled sql.NullFloat64
	var isPassed sql.NullBool
	var firstAttemptTime, lastAttemptTime sql.NullTime

	err := s.db.QueryRowContext(ctx,
		`SELECT id, quiz_id, student_id, score_scaled, is_passed, is_completed, attempt_count, response_data, first_attempt_at, last_attempt_at
		FROM quiz_results WHERE quiz_id = ? AND student_id = ?`,
		quizID, studentID).Scan(
		&result.ID, &result.QuizID, &result.StudentID, &scoreScaled,
		&isPassed, &result.IsCompleted, &result.AttemptCount, &result.ResponseData,
		&firstAttemptTime, &lastAttemptTime)

	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	if scoreScaled.Valid {
		result.ScoreScaled = &scoreScaled.Float64
	}
	if isPassed.Valid {
		result.IsPassed = &isPassed.Bool
	}
	if firstAttemptTime.Valid {
		result.FirstAttemptAt = &firstAttemptTime.Time
	}
	if lastAttemptTime.Valid {
		result.LastAttemptAt = &lastAttemptTime.Time
	}

	return &result, nil
}

// GetQuizResultsByQuiz retrieves all results for a quiz.
func (s *SQLiteStore) GetQuizResultsByQuiz(ctx context.Context, quizID string) ([]*QuizResult, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, quiz_id, student_id, score_scaled, is_passed, is_completed, attempt_count, response_data, first_attempt_at, last_attempt_at
		FROM quiz_results WHERE quiz_id = ?`,
		quizID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []*QuizResult
	for rows.Next() {
		var result QuizResult
		var scoreScaled sql.NullFloat64
		var isPassed sql.NullBool
		var firstAttemptTime, lastAttemptTime sql.NullTime

		if err := rows.Scan(&result.ID, &result.QuizID, &result.StudentID, &scoreScaled,
			&isPassed, &result.IsCompleted, &result.AttemptCount, &result.ResponseData,
			&firstAttemptTime, &lastAttemptTime); err != nil {
			return nil, err
		}

		if scoreScaled.Valid {
			result.ScoreScaled = &scoreScaled.Float64
		}
		if isPassed.Valid {
			result.IsPassed = &isPassed.Bool
		}
		if firstAttemptTime.Valid {
			result.FirstAttemptAt = &firstAttemptTime.Time
		}
		if lastAttemptTime.Valid {
			result.LastAttemptAt = &lastAttemptTime.Time
		}

		results = append(results, &result)
	}
	return results, rows.Err()
}

// GetQuizResultsByStudent retrieves all results for a student.
func (s *SQLiteStore) GetQuizResultsByStudent(ctx context.Context, studentID string) ([]*QuizResult, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, quiz_id, student_id, score_scaled, is_passed, is_completed, attempt_count, response_data, first_attempt_at, last_attempt_at
		FROM quiz_results WHERE student_id = ?`,
		studentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []*QuizResult
	for rows.Next() {
		var result QuizResult
		var scoreScaled sql.NullFloat64
		var isPassed sql.NullBool
		var firstAttemptTime, lastAttemptTime sql.NullTime

		if err := rows.Scan(&result.ID, &result.QuizID, &result.StudentID, &scoreScaled,
			&isPassed, &result.IsCompleted, &result.AttemptCount, &result.ResponseData,
			&firstAttemptTime, &lastAttemptTime); err != nil {
			return nil, err
		}

		if scoreScaled.Valid {
			result.ScoreScaled = &scoreScaled.Float64
		}
		if isPassed.Valid {
			result.IsPassed = &isPassed.Bool
		}
		if firstAttemptTime.Valid {
			result.FirstAttemptAt = &firstAttemptTime.Time
		}
		if lastAttemptTime.Valid {
			result.LastAttemptAt = &lastAttemptTime.Time
		}

		results = append(results, &result)
	}
	return results, rows.Err()
}

// === Quiz Methods (New Architecture) ===

// CreateQuiz creates a new quiz definition.
func (s *SQLiteStore) CreateQuiz(ctx context.Context, quiz *Quiz) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO quizzes (id, distribution_id, filename, title, type, author, subject, grade_level, quiz_created_date, passing_score, quiz_json, renderer_html, source_hash)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		quiz.ID, quiz.DistributionID, quiz.Filename, quiz.Title, quiz.Type,
		quiz.Author, quiz.Subject, quiz.GradeLevel, quiz.QuizCreatedDate,
		quiz.PassingScore, quiz.QuizJSON, quiz.RendererHTML, quiz.SourceHash)
	return err
}

// GetQuiz retrieves a quiz by ID.
func (s *SQLiteStore) GetQuiz(ctx context.Context, id string) (*Quiz, error) {
	var quiz Quiz
	var author, subject, gradeLevel, quizCreatedDate sql.NullString

	err := s.db.QueryRowContext(ctx,
		`SELECT id, distribution_id, filename, title, type, author, subject, grade_level, quiz_created_date, passing_score, quiz_json, renderer_html, source_hash, created_at
		FROM quizzes WHERE id = ?`, id).Scan(
		&quiz.ID, &quiz.DistributionID, &quiz.Filename, &quiz.Title, &quiz.Type,
		&author, &subject, &gradeLevel, &quizCreatedDate,
		&quiz.PassingScore, &quiz.QuizJSON, &quiz.RendererHTML, &quiz.SourceHash, &quiz.CreatedAt)

	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	if author.Valid {
		quiz.Author = author.String
	}
	if subject.Valid {
		quiz.Subject = subject.String
	}
	if gradeLevel.Valid {
		quiz.GradeLevel = gradeLevel.String
	}
	if quizCreatedDate.Valid {
		quiz.QuizCreatedDate = quizCreatedDate.String
	}

	return &quiz, nil
}

// GetQuizzesByDistribution retrieves all quizzes for a distribution.
func (s *SQLiteStore) GetQuizzesByDistribution(ctx context.Context, distributionID string) ([]*Quiz, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, distribution_id, filename, title, type, author, subject, grade_level, quiz_created_date, passing_score, quiz_json, renderer_html, source_hash, created_at
		FROM quizzes WHERE distribution_id = ? ORDER BY created_at`,
		distributionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var quizzes []*Quiz
	for rows.Next() {
		var quiz Quiz
		var author, subject, gradeLevel, quizCreatedDate sql.NullString

		if err := rows.Scan(&quiz.ID, &quiz.DistributionID, &quiz.Filename, &quiz.Title, &quiz.Type,
			&author, &subject, &gradeLevel, &quizCreatedDate,
			&quiz.PassingScore, &quiz.QuizJSON, &quiz.RendererHTML, &quiz.SourceHash, &quiz.CreatedAt); err != nil {
			return nil, err
		}

		if author.Valid {
			quiz.Author = author.String
		}
		if subject.Valid {
			quiz.Subject = subject.String
		}
		if gradeLevel.Valid {
			quiz.GradeLevel = gradeLevel.String
		}
		if quizCreatedDate.Valid {
			quiz.QuizCreatedDate = quizCreatedDate.String
		}

		quizzes = append(quizzes, &quiz)
	}
	return quizzes, rows.Err()
}

// ListAllQuizzes returns all quizzes (for admin).
func (s *SQLiteStore) ListAllQuizzes(ctx context.Context) ([]*Quiz, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, distribution_id, filename, title, type, author, subject, grade_level, quiz_created_date, passing_score, quiz_json, renderer_html, source_hash, created_at
		FROM quizzes ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var quizzes []*Quiz
	for rows.Next() {
		var quiz Quiz
		var author, subject, gradeLevel, quizCreatedDate sql.NullString

		if err := rows.Scan(&quiz.ID, &quiz.DistributionID, &quiz.Filename, &quiz.Title, &quiz.Type,
			&author, &subject, &gradeLevel, &quizCreatedDate,
			&quiz.PassingScore, &quiz.QuizJSON, &quiz.RendererHTML, &quiz.SourceHash, &quiz.CreatedAt); err != nil {
			return nil, err
		}

		if author.Valid {
			quiz.Author = author.String
		}
		if subject.Valid {
			quiz.Subject = subject.String
		}
		if gradeLevel.Valid {
			quiz.GradeLevel = gradeLevel.String
		}
		if quizCreatedDate.Valid {
			quiz.QuizCreatedDate = quizCreatedDate.String
		}

		quizzes = append(quizzes, &quiz)
	}
	return quizzes, rows.Err()
}

// DeleteQuiz deletes a quiz.
func (s *SQLiteStore) DeleteQuiz(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM quizzes WHERE id = ?", id)
	return err
}

// DeleteQuizzesByDistribution deletes all quizzes for a distribution.
func (s *SQLiteStore) DeleteQuizzesByDistribution(ctx context.Context, distributionID string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM quizzes WHERE distribution_id = ?", distributionID)
	return err
}

// GetProgressMatrix returns the progress matrix for the admin heatmap.
func (s *SQLiteStore) GetProgressMatrix(ctx context.Context, distributionID string) (*ProgressMatrix, error) {
	var quizQuery string
	var quizArgs []interface{}

	if distributionID != "" {
		quizQuery = `
			SELECT q.id, q.title, q.type as quiz_type, q.distribution_id, cd.title as dist_title, q.created_at
			FROM quizzes q
			JOIN class_distributions cd ON q.distribution_id = cd.id
			WHERE q.distribution_id = ?
			ORDER BY q.created_at`
		quizArgs = []interface{}{distributionID}
	} else {
		quizQuery = `
			SELECT q.id, q.title, q.type as quiz_type, q.distribution_id, cd.title as dist_title, q.created_at
			FROM quizzes q
			JOIN class_distributions cd ON q.distribution_id = cd.id
			ORDER BY q.created_at`
	}

	// Get quizzes from both tables
	quizRows, err := s.db.QueryContext(ctx, quizQuery, quizArgs...)
	if err != nil {
		return nil, err
	}
	defer quizRows.Close()

	var quizzes []QuizSummary
	quizIDToIndex := make(map[string]int)
	seenIDs := make(map[string]bool) // Deduplicate if same ID exists in both tables
	for quizRows.Next() {
		var q QuizSummary
		var createdAt interface{} // Ignore, just for ORDER BY
		if err := quizRows.Scan(&q.ID, &q.Title, &q.Type, &q.DistributionID, &q.DistributionTitle, &createdAt); err != nil {
			return nil, err
		}
		// Skip duplicates (shouldn't happen, but safety check)
		if seenIDs[q.ID] {
			continue
		}
		seenIDs[q.ID] = true
		quizIDToIndex[q.ID] = len(quizzes)
		quizzes = append(quizzes, q)
	}

	if len(quizzes) == 0 {
		return &ProgressMatrix{
			Students: []StudentProgress{},
			Quizzes:  []QuizSummary{},
			Matrix:   [][]ProgressCell{},
		}, nil
	}

	// Get students who have shares in the relevant distributions
	var studentQuery string
	var studentArgs []interface{}

	if distributionID != "" {
		studentQuery = `SELECT DISTINCT s.id FROM students s
			JOIN student_shares ss ON s.id = ss.student_id
			WHERE ss.class_distribution_id = ?
			ORDER BY s.id`
		studentArgs = []interface{}{distributionID}
	} else {
		studentQuery = `SELECT DISTINCT s.id FROM students s
			JOIN student_shares ss ON s.id = ss.student_id
			ORDER BY s.id`
	}

	studentRows, err := s.db.QueryContext(ctx, studentQuery, studentArgs...)
	if err != nil {
		return nil, err
	}
	defer studentRows.Close()

	var students []StudentProgress
	studentIDToIndex := make(map[string]int)
	for studentRows.Next() {
		var sp StudentProgress
		if err := studentRows.Scan(&sp.ID); err != nil {
			return nil, err
		}
		sp.TotalQuizzes = len(quizzes)
		studentIDToIndex[sp.ID] = len(students)
		students = append(students, sp)
	}

	if len(students) == 0 {
		return &ProgressMatrix{
			Students: []StudentProgress{},
			Quizzes:  quizzes,
			Matrix:   [][]ProgressCell{},
		}, nil
	}

	// Initialize matrix with "not_started"
	matrix := make([][]ProgressCell, len(students))
	for i := range matrix {
		matrix[i] = make([]ProgressCell, len(quizzes))
		for j := range matrix[i] {
			matrix[i][j] = ProgressCell{Status: "not_started"}
		}
	}

	// Get all results
	resultRows, err := s.db.QueryContext(ctx,
		`SELECT qr.quiz_id, qr.student_id, qr.score_scaled, qr.is_passed, qr.is_completed, qr.attempt_count
		FROM quiz_results qr
		WHERE qr.quiz_id IN (SELECT id FROM quizzes)`)
	if err != nil {
		return nil, err
	}
	defer resultRows.Close()

	for resultRows.Next() {
		var quizID, studentID string
		var scoreScaled sql.NullFloat64
		var isPassed sql.NullBool
		var isCompleted bool
		var attemptCount int

		if err := resultRows.Scan(&quizID, &studentID, &scoreScaled, &isPassed, &isCompleted, &attemptCount); err != nil {
			return nil, err
		}

		quizIdx, qOk := quizIDToIndex[quizID]
		studentIdx, sOk := studentIDToIndex[studentID]
		if !qOk || !sOk {
			continue
		}

		cell := &matrix[studentIdx][quizIdx]
		cell.AttemptCount = attemptCount

		if scoreScaled.Valid {
			cell.Score = &scoreScaled.Float64
		}

		if isCompleted {
			if isPassed.Valid && isPassed.Bool {
				cell.Status = "passed"
				students[studentIdx].PassedCount++
			} else if isPassed.Valid && !isPassed.Bool {
				cell.Status = "failed"
			} else {
				cell.Status = "completed"
			}
			students[studentIdx].CompletedCount++
		} else if attemptCount > 0 {
			cell.Status = "in_progress"
		}
	}

	// Calculate average scores
	for i := range students {
		var totalScore float64
		var scoreCount int
		for j := range matrix[i] {
			if matrix[i][j].Score != nil {
				totalScore += *matrix[i][j].Score
				scoreCount++
			}
		}
		if scoreCount > 0 {
			avg := totalScore / float64(scoreCount)
			students[i].AverageScore = &avg
		}
	}

	return &ProgressMatrix{
		Students: students,
		Quizzes:  quizzes,
		Matrix:   matrix,
	}, nil
}

// === Screencast Room Methods ===

// CreateScreencastRoom creates a new screencast room.
func (s *SQLiteStore) CreateScreencastRoom(ctx context.Context, room *ScreencastRoom) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO screencast_rooms (id, distribution_id, room_code, instructor_id, is_active)
		VALUES (?, ?, ?, ?, ?)`,
		room.ID, room.DistributionID, room.RoomCode, room.InstructorID, room.IsActive)
	return err
}

// GetScreencastRoom retrieves a screencast room by ID.
func (s *SQLiteStore) GetScreencastRoom(ctx context.Context, id string) (*ScreencastRoom, error) {
	var room ScreencastRoom
	var startedAt, endedAt sql.NullTime

	err := s.db.QueryRowContext(ctx,
		`SELECT id, distribution_id, room_code, instructor_id, is_active, created_at, started_at, ended_at
		FROM screencast_rooms WHERE id = ?`, id).Scan(
		&room.ID, &room.DistributionID, &room.RoomCode, &room.InstructorID,
		&room.IsActive, &room.CreatedAt, &startedAt, &endedAt)

	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	if startedAt.Valid {
		room.StartedAt = &startedAt.Time
	}
	if endedAt.Valid {
		room.EndedAt = &endedAt.Time
	}

	return &room, nil
}

// GetScreencastRoomByCode retrieves a screencast room by room code.
func (s *SQLiteStore) GetScreencastRoomByCode(ctx context.Context, roomCode string) (*ScreencastRoom, error) {
	var room ScreencastRoom
	var startedAt, endedAt sql.NullTime

	err := s.db.QueryRowContext(ctx,
		`SELECT id, distribution_id, room_code, instructor_id, is_active, created_at, started_at, ended_at
		FROM screencast_rooms WHERE room_code = ?`, roomCode).Scan(
		&room.ID, &room.DistributionID, &room.RoomCode, &room.InstructorID,
		&room.IsActive, &room.CreatedAt, &startedAt, &endedAt)

	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	if startedAt.Valid {
		room.StartedAt = &startedAt.Time
	}
	if endedAt.Valid {
		room.EndedAt = &endedAt.Time
	}

	return &room, nil
}

// GetScreencastRoomByDistribution retrieves a screencast room by distribution ID.
func (s *SQLiteStore) GetScreencastRoomByDistribution(ctx context.Context, distributionID string) (*ScreencastRoom, error) {
	var room ScreencastRoom
	var startedAt, endedAt sql.NullTime

	err := s.db.QueryRowContext(ctx,
		`SELECT id, distribution_id, room_code, instructor_id, is_active, created_at, started_at, ended_at
		FROM screencast_rooms WHERE distribution_id = ?`, distributionID).Scan(
		&room.ID, &room.DistributionID, &room.RoomCode, &room.InstructorID,
		&room.IsActive, &room.CreatedAt, &startedAt, &endedAt)

	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	if startedAt.Valid {
		room.StartedAt = &startedAt.Time
	}
	if endedAt.Valid {
		room.EndedAt = &endedAt.Time
	}

	return &room, nil
}

// UpdateScreencastRoomActive updates the active status of a screencast room.
func (s *SQLiteStore) UpdateScreencastRoomActive(ctx context.Context, roomCode string, isActive bool) error {
	var query string
	if isActive {
		query = `UPDATE screencast_rooms SET is_active = TRUE, started_at = CURRENT_TIMESTAMP WHERE room_code = ?`
	} else {
		query = `UPDATE screencast_rooms SET is_active = FALSE, ended_at = CURRENT_TIMESTAMP WHERE room_code = ?`
	}
	_, err := s.db.ExecContext(ctx, query, roomCode)
	return err
}

// DeleteScreencastRoom deletes a screencast room.
func (s *SQLiteStore) DeleteScreencastRoom(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM screencast_rooms WHERE id = ?", id)
	return err
}

// === Thema Task Result Methods ===

// SetTaskCompleted marks a task as completed for a student.
func (s *SQLiteStore) SetTaskCompleted(ctx context.Context, distributionID, studentID, taskFilename string) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO thema_task_results (id, distribution_id, student_id, task_filename, is_completed, completed_at)
		VALUES (?, ?, ?, ?, TRUE, CURRENT_TIMESTAMP)
		ON CONFLICT(distribution_id, student_id, task_filename) DO UPDATE SET
			is_completed = TRUE, completed_at = CURRENT_TIMESTAMP`,
		newID(), distributionID, studentID, taskFilename)
	return err
}

// ConfirmTask marks a task as confirmed by a teacher.
func (s *SQLiteStore) ConfirmTask(ctx context.Context, distributionID, studentID, taskFilename, teacherID string) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE thema_task_results SET confirmed_by = ?, confirmed_at = CURRENT_TIMESTAMP
		WHERE distribution_id = ? AND student_id = ? AND task_filename = ?`,
		teacherID, distributionID, studentID, taskFilename)
	return err
}

// UnconfirmTask removes teacher confirmation from a task.
func (s *SQLiteStore) UnconfirmTask(ctx context.Context, distributionID, studentID, taskFilename string) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE thema_task_results SET confirmed_by = '', confirmed_at = NULL
		WHERE distribution_id = ? AND student_id = ? AND task_filename = ?`,
		distributionID, studentID, taskFilename)
	return err
}

// SetTaskUncompleted marks a task as not completed for a student.
func (s *SQLiteStore) SetTaskUncompleted(ctx context.Context, distributionID, studentID, taskFilename string) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE thema_task_results SET is_completed = FALSE, completed_at = NULL
		WHERE distribution_id = ? AND student_id = ? AND task_filename = ?`,
		distributionID, studentID, taskFilename)
	return err
}

// GetTaskResults retrieves all task results for a student in a distribution.
func (s *SQLiteStore) GetTaskResults(ctx context.Context, distributionID, studentID string) ([]*ThemaTaskResult, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, distribution_id, student_id, task_filename, is_completed, completed_at, COALESCE(confirmed_by, ''), confirmed_at
		FROM thema_task_results WHERE distribution_id = ? AND student_id = ?`,
		distributionID, studentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []*ThemaTaskResult
	for rows.Next() {
		var r ThemaTaskResult
		var completedAt, confirmedAt sql.NullTime
		if err := rows.Scan(&r.ID, &r.DistributionID, &r.StudentID, &r.TaskFilename, &r.IsCompleted, &completedAt, &r.ConfirmedBy, &confirmedAt); err != nil {
			return nil, err
		}
		if completedAt.Valid {
			r.CompletedAt = &completedAt.Time
		}
		if confirmedAt.Valid {
			r.ConfirmedAt = &confirmedAt.Time
		}
		results = append(results, &r)
	}
	return results, rows.Err()
}

// GetAllTaskResults retrieves all task results for a distribution (admin).
func (s *SQLiteStore) GetAllTaskResults(ctx context.Context, distributionID string) ([]*ThemaTaskResult, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, distribution_id, student_id, task_filename, is_completed, completed_at, COALESCE(confirmed_by, ''), confirmed_at
		FROM thema_task_results WHERE distribution_id = ?`,
		distributionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []*ThemaTaskResult
	for rows.Next() {
		var r ThemaTaskResult
		var completedAt, confirmedAt sql.NullTime
		if err := rows.Scan(&r.ID, &r.DistributionID, &r.StudentID, &r.TaskFilename, &r.IsCompleted, &completedAt, &r.ConfirmedBy, &confirmedAt); err != nil {
			return nil, err
		}
		if completedAt.Valid {
			r.CompletedAt = &completedAt.Time
		}
		if confirmedAt.Valid {
			r.ConfirmedAt = &confirmedAt.Time
		}
		results = append(results, &r)
	}
	return results, rows.Err()
}

// === Thema Rating Methods ===

// SetThemaRating sets or updates a student's rating for a thema.
func (s *SQLiteStore) SetThemaRating(ctx context.Context, distributionID, studentID string, rating int) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO thema_ratings (id, distribution_id, student_id, rating)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(distribution_id, student_id) DO UPDATE SET rating = excluded.rating`,
		newID(), distributionID, studentID, rating)
	return err
}

// GetThemaRating retrieves a student's rating for a thema.
func (s *SQLiteStore) GetThemaRating(ctx context.Context, distributionID, studentID string) (*ThemaRating, error) {
	var r ThemaRating
	err := s.db.QueryRowContext(ctx,
		`SELECT id, distribution_id, student_id, rating, created_at
		FROM thema_ratings WHERE distribution_id = ? AND student_id = ?`,
		distributionID, studentID).Scan(&r.ID, &r.DistributionID, &r.StudentID, &r.Rating, &r.CreatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &r, nil
}

// GetThemaRatings retrieves all ratings for a thema (admin).
func (s *SQLiteStore) GetThemaRatings(ctx context.Context, distributionID string) ([]*ThemaRating, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, distribution_id, student_id, rating, created_at
		FROM thema_ratings WHERE distribution_id = ?`,
		distributionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var ratings []*ThemaRating
	for rows.Next() {
		var r ThemaRating
		if err := rows.Scan(&r.ID, &r.DistributionID, &r.StudentID, &r.Rating, &r.CreatedAt); err != nil {
			return nil, err
		}
		ratings = append(ratings, &r)
	}
	return ratings, rows.Err()
}

// newID generates a new UUID string.
func newID() string {
	b := make([]byte, 16)
	_, _ = cryptoRandRead(b)
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// cryptoRandRead is a var for testing.
var cryptoRandRead = cryptoRandReadImpl

func cryptoRandReadImpl(b []byte) (int, error) {
	return rand.Read(b)
}
