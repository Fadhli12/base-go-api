package service

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/example/go-api-base/internal/config"
	"github.com/example/go-api-base/internal/domain"
	"github.com/example/go-api-base/internal/repository"
	apperrors "github.com/example/go-api-base/pkg/errors"
	"github.com/google/uuid"
)

type BulkOperationService struct {
	repo     repository.BulkOperationRepository
	jobSvc   *JobService
	registry *BulkRegistry
	eventBus *domain.EventBus
	cfg      *config.BulkConfig
	logger   *slog.Logger
}

func NewBulkOperationService(
	repo repository.BulkOperationRepository,
	jobSvc *JobService,
	registry *BulkRegistry,
	cfg *config.BulkConfig,
	logger *slog.Logger,
) *BulkOperationService {
	return &BulkOperationService{
		repo:     repo,
		jobSvc:   jobSvc,
		registry: registry,
		cfg:      cfg,
		logger:   logger,
	}
}

func (s *BulkOperationService) SetEventBus(eb *domain.EventBus) {
	s.eventBus = eb
}

func (s *BulkOperationService) Submit(ctx context.Context, userID uuid.UUID, orgID *uuid.UUID, req *domain.BulkOperationCreateRequest) (*domain.BulkOperationResponse, error) {
	items, ok := req.Payload.([]interface{})
	if !ok {
		return nil, apperrors.NewAppError("BAD_REQUEST", "Payload must be an array of items", 400)
	}

	totalItems := len(items)
	if totalItems == 0 {
		return nil, apperrors.NewAppError("BAD_REQUEST", "Payload array cannot be empty", 400)
	}

	if totalItems > s.cfg.MaxBatchSize {
		return nil, apperrors.NewAppError("BAD_REQUEST", fmt.Sprintf("Exceeded maximum batch size of %d", s.cfg.MaxBatchSize), 400)
	}

	handler, err := s.registry.Get(req.ResourceType)
	if err != nil {
		return nil, apperrors.NewAppError("BAD_REQUEST", err.Error(), 400)
	}

	if err := handler.ValidatePayload(req.Action, req.Payload); err != nil {
		return nil, apperrors.NewAppError("BAD_REQUEST", err.Error(), 400)
	}

	op := &domain.BulkOperation{
		OrganizationID: orgID,
		StartedBy:      userID,
		ResourceType:   req.ResourceType,
		Action:         req.Action,
		Status:         domain.BulkStatusPending,
		TotalItems:     totalItems,
	}

	if err := s.repo.Create(ctx, op); err != nil {
		s.logger.Error("Failed to create bulk operation", slog.String("error", err.Error()))
		return nil, apperrors.WrapInternal(err)
	}

	jobPayload := map[string]interface{}{
		"operation_id": op.ID.String(),
		"items":        items,
	}
	jobPayloadBytes, err := json.Marshal(jobPayload)
	if err != nil {
		s.logger.Error("Failed to marshal job payload", slog.String("error", err.Error()))
		return nil, apperrors.WrapInternal(err)
	}

	jobReq := &SubmitRequest{
		Type:       "bulk_processing",
		Payload:    jobPayloadBytes,
		MaxRetries: 3,
	}

	_, err = s.jobSvc.Submit(ctx, userID, jobReq)
	if err != nil {
		_ = s.repo.UpdateStatus(ctx, op.ID, domain.BulkStatusFailed)
		s.logger.Error("Failed to submit bulk processing job", slog.String("error", err.Error()))
		return nil, err
	}

	if s.eventBus != nil {
		s.eventBus.Publish(domain.WebhookEvent{
			Type:    "bulk_operation.submitted",
			Payload: op,
			OrgID:   orgID,
		})
	}

	resp := mapToResponse(op)
	return &resp, nil
}

func (s *BulkOperationService) Get(ctx context.Context, id uuid.UUID, orgID *uuid.UUID) (*domain.BulkOperationResponse, error) {
	op, err := s.repo.FindByID(ctx, id, orgID)
	if err != nil {
		return nil, err
	}
	resp := mapToResponse(op)
	return &resp, nil
}

func (s *BulkOperationService) List(ctx context.Context, params repository.ListBulkOperationsParams) ([]domain.BulkOperationResponse, int64, error) {
	ops, total, err := s.repo.List(ctx, params)
	if err != nil {
		return nil, 0, err
	}
	
	res := make([]domain.BulkOperationResponse, len(ops))
	for i, op := range ops {
		res[i] = mapToResponse(op)
	}
	return res, total, nil
}

func (s *BulkOperationService) Cancel(ctx context.Context, id uuid.UUID, orgID *uuid.UUID, userID uuid.UUID) error {
	op, err := s.repo.FindByID(ctx, id, orgID)
	if err != nil {
		return err
	}
	
	if op.Status == domain.BulkStatusCompleted || op.Status == domain.BulkStatusFailed || op.Status == domain.BulkStatusCancelled {
		return apperrors.NewAppError("BAD_REQUEST", "Cannot cancel an operation in terminal state", 400)
	}

	if err := s.repo.UpdateStatus(ctx, id, domain.BulkStatusCancelled); err != nil {
		return err
	}

	if s.eventBus != nil {
		s.eventBus.Publish(domain.WebhookEvent{
			Type:    "bulk_operation.cancelled",
			Payload: op,
			OrgID:   orgID,
		})
	}

	return nil
}

func mapToResponse(op *domain.BulkOperation) domain.BulkOperationResponse {
	var errors []domain.BulkItemResult
	if len(op.Errors) > 0 {
		_ = json.Unmarshal(op.Errors, &errors)
	}
	return domain.BulkOperationResponse{
		ID:             op.ID,
		OrganizationID: op.OrganizationID,
		StartedBy:      op.StartedBy,
		ResourceType:   op.ResourceType,
		Action:         op.Action,
		Status:         op.Status,
		TotalItems:     op.TotalItems,
		ProcessedItems: op.ProcessedItems,
		FailedItems:    op.FailedItems,
		Errors:         errors,
		CreatedAt:      op.CreatedAt,
		UpdatedAt:      op.UpdatedAt,
	}
}
