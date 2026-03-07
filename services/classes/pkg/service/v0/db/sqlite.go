package db

import (
	"context"
	"database/sql"
	"errors"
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
	`

	_, err := s.db.Exec(schema)
	if err != nil {
		return err
	}

	// Migration: Add webdav_link column if it doesn't exist (for existing databases)
	_, _ = s.db.Exec("ALTER TABLE student_shares ADD COLUMN webdav_link TEXT DEFAULT ''")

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
	_, err := s.db.ExecContext(ctx,
		"INSERT INTO class_distributions (id, source_resource_id, instructor_id, title) VALUES (?, ?, ?, ?)",
		dist.ID, dist.SourceResourceID, dist.InstructorID, dist.Title)
	return err
}

// GetDistribution retrieves a distribution by ID.
func (s *SQLiteStore) GetDistribution(ctx context.Context, id string) (*ClassDistribution, error) {
	var dist ClassDistribution
	err := s.db.QueryRowContext(ctx,
		"SELECT id, source_resource_id, instructor_id, title, created_at FROM class_distributions WHERE id = ?",
		id).Scan(&dist.ID, &dist.SourceResourceID, &dist.InstructorID, &dist.Title, &dist.CreatedAt)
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
		"SELECT id, source_resource_id, instructor_id, title, created_at FROM class_distributions WHERE instructor_id = ? ORDER BY created_at DESC",
		instructorID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var distributions []*ClassDistribution
	for rows.Next() {
		var dist ClassDistribution
		if err := rows.Scan(&dist.ID, &dist.SourceResourceID, &dist.InstructorID, &dist.Title, &dist.CreatedAt); err != nil {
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
		`SELECT ss.id, cd.title, ss.share_link, COALESCE(ss.webdav_link, ''), ss.created_at, ss.expires_at, cd.instructor_id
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
		if err := rows.Scan(&a.ID, &a.Title, &a.ShareLink, &a.WebDAVLink, &a.CreatedAt, &a.ExpiresAt, &instructorID); err != nil {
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
		"SELECT id, source_resource_id, instructor_id, title, created_at FROM class_distributions ORDER BY created_at DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var distributions []*ClassDistribution
	for rows.Next() {
		var dist ClassDistribution
		if err := rows.Scan(&dist.ID, &dist.SourceResourceID, &dist.InstructorID, &dist.Title, &dist.CreatedAt); err != nil {
			return nil, err
		}
		distributions = append(distributions, &dist)
	}
	return distributions, rows.Err()
}
