package db

import (
	"context"
)

// Store defines the interface for data persistence.
type Store interface {
	// Student operations
	CreateStudent(ctx context.Context, id, passwordHash string) error
	GetStudent(ctx context.Context, id string) (*Student, error)
	ValidateStudent(ctx context.Context, id, password string) (*Student, error)
	UpdateStudentPassword(ctx context.Context, id, passwordHash string) error
	DeleteStudent(ctx context.Context, id string) error
	ListAllStudents(ctx context.Context) ([]*Student, error)

	// Distribution operations
	CreateDistribution(ctx context.Context, dist *ClassDistribution) error
	GetDistribution(ctx context.Context, id string) (*ClassDistribution, error)
	ListDistributions(ctx context.Context, instructorID string) ([]*ClassDistribution, error)
	ListAllDistributions(ctx context.Context) ([]*ClassDistribution, error)
	DeleteDistribution(ctx context.Context, id string) error

	// Share operations
	SaveShare(ctx context.Context, share *StudentShare) error
	GetShare(ctx context.Context, id string) (*StudentShare, error)
	GetStudentAssignments(ctx context.Context, studentID string) ([]*Assignment, error)
	GetDistributionShares(ctx context.Context, distributionID string) ([]*StudentShare, error)
	RevokeDistributionShares(ctx context.Context, distributionID string) error

	// Quiz operations (per distribution)
	CreateQuiz(ctx context.Context, quiz *Quiz) error
	GetQuiz(ctx context.Context, id string) (*Quiz, error)
	GetQuizzesByDistribution(ctx context.Context, distributionID string) ([]*Quiz, error)
	ListAllQuizzes(ctx context.Context) ([]*Quiz, error)
	DeleteQuiz(ctx context.Context, id string) error
	DeleteQuizzesByDistribution(ctx context.Context, distributionID string) error

	// Quiz Result operations
	CreateOrUpdateQuizResult(ctx context.Context, result *QuizResult) error
	GetQuizResult(ctx context.Context, quizID, studentID string) (*QuizResult, error)
	GetQuizResultsByQuiz(ctx context.Context, quizID string) ([]*QuizResult, error)
	GetQuizResultsByStudent(ctx context.Context, studentID string) ([]*QuizResult, error)

	// Progress operations
	GetProgressMatrix(ctx context.Context, distributionID string) (*ProgressMatrix, error)

	// Screencast room operations
	CreateScreencastRoom(ctx context.Context, room *ScreencastRoom) error
	GetScreencastRoom(ctx context.Context, id string) (*ScreencastRoom, error)
	GetScreencastRoomByCode(ctx context.Context, roomCode string) (*ScreencastRoom, error)
	GetScreencastRoomByDistribution(ctx context.Context, distributionID string) (*ScreencastRoom, error)
	UpdateScreencastRoomActive(ctx context.Context, roomCode string, isActive bool) error
	DeleteScreencastRoom(ctx context.Context, id string) error

	// Lifecycle
	Close() error
}
