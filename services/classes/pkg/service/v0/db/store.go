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

	// Quiz Activity operations (legacy - per student)
	CreateQuizActivity(ctx context.Context, quiz *QuizActivity) error
	GetQuizActivity(ctx context.Context, id string) (*QuizActivity, error)
	GetQuizzesByShareID(ctx context.Context, shareID string) ([]*QuizActivity, error)
	GetQuizzesByDistributionID(ctx context.Context, distributionID string) ([]*QuizActivity, error)
	ListAllQuizActivities(ctx context.Context) ([]*QuizActivity, error)

	// Quiz operations (new architecture - per distribution)
	CreateQuiz(ctx context.Context, quiz *Quiz) error
	GetQuiz(ctx context.Context, id string) (*Quiz, error)
	GetQuizzesByDistribution(ctx context.Context, distributionID string) ([]*Quiz, error)
	ListAllQuizzes(ctx context.Context) ([]*Quiz, error)
	DeleteQuiz(ctx context.Context, id string) error
	DeleteQuizzesByDistribution(ctx context.Context, distributionID string) error

	// Quiz Result operations
	CreateOrUpdateQuizResult(ctx context.Context, result *QuizResult) error
	GetQuizResult(ctx context.Context, quizActivityID, studentID string) (*QuizResult, error)
	GetQuizResultsByActivity(ctx context.Context, quizActivityID string) ([]*QuizResult, error)
	GetQuizResultsByStudent(ctx context.Context, studentID string) ([]*QuizResult, error)

	// Progress operations
	GetProgressMatrix(ctx context.Context, distributionID string) (*ProgressMatrix, error)

	// Lifecycle
	Close() error
}
