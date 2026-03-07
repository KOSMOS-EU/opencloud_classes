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
	ID             string    `json:"id"`
	Title          string    `json:"title"`
	ShareLink      string    `json:"share_link"`
	WebDAVLink     string    `json:"webdav_link"`
	CreatedAt      time.Time `json:"created_at"`
	ExpiresAt      time.Time `json:"expires_at"`
	InstructorName string    `json:"instructor_name,omitempty"`
}
