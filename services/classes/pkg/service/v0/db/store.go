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

	// Lifecycle
	Close() error
}
