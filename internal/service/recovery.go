package service

import (
	"context"

	"github.com/example/go-api-base/internal/repository"
	apperrors "github.com/example/go-api-base/pkg/errors"
	"github.com/google/uuid"
)

// RecoveryService handles listing and restoring soft-deleted resources.
type RecoveryService struct {
	registry     *repository.RecoveryRegistry
	auditService *AuditService
}

// NewRecoveryService creates a new RecoveryService.
func NewRecoveryService(registry *repository.RecoveryRegistry, auditService *AuditService) *RecoveryService {
	return &RecoveryService{
		registry:     registry,
		auditService: auditService,
	}
}

// ListDeleted returns a paginated list of soft-deleted resources of the given type.
func (s *RecoveryService) ListDeleted(ctx context.Context, resourceType string, limit, offset int) (interface{}, int64, error) {
	repo, ok := s.registry.Get(resourceType)
	if !ok {
		return nil, 0, apperrors.NewAppError("NOT_FOUND", "resource type not supported for recovery", 404)
	}

	return repo.ListDeleted(ctx, limit, offset)
}

// RestoreDeleted restores a soft-deleted resource and logs the action.
func (s *RecoveryService) RestoreDeleted(ctx context.Context, resourceType string, id uuid.UUID, actorID uuid.UUID) error {
	repo, ok := s.registry.Get(resourceType)
	if !ok {
		return apperrors.NewAppError("NOT_FOUND", "resource type not supported for recovery", 404)
	}

	err := repo.RestoreDeleted(ctx, id)
	if err != nil {
		return err
	}

	// Audit logging on successful restore
	_ = s.auditService.LogAction(
		ctx,
		actorID,
		"restore",
		resourceType,
		id.String(),
		nil,
		nil,
		"", // IP address
		"", // User agent
	)

	return nil
}
