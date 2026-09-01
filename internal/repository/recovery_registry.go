package repository

import (
	"context"

	"github.com/google/uuid"
)

// RecoverableRepository defines the interface for repositories that support soft delete recovery
type RecoverableRepository interface {
	ListDeleted(ctx context.Context, limit int, offset int) (interface{}, int64, error)
	RestoreDeleted(ctx context.Context, id uuid.UUID) error
}

// RecoveryRegistry acts as a central registry for recoverable repositories
type RecoveryRegistry struct {
	repos map[string]RecoverableRepository
}

// NewRecoveryRegistry creates a new RecoveryRegistry instance
func NewRecoveryRegistry() *RecoveryRegistry {
	return &RecoveryRegistry{
		repos: make(map[string]RecoverableRepository),
	}
}

// Register adds a repository to the registry under the given resource type
func (r *RecoveryRegistry) Register(resourceType string, repo RecoverableRepository) {
	r.repos[resourceType] = repo
}

// Get finds a repository by its resource type
func (r *RecoveryRegistry) Get(resourceType string) (RecoverableRepository, bool) {
	repo, ok := r.repos[resourceType]
	return repo, ok
}
