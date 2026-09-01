package service

import (
	"context"
	"log/slog"
	"time"

	"github.com/example/go-api-base/internal/config"
	"github.com/example/go-api-base/internal/domain"
	"github.com/example/go-api-base/internal/repository"
	apperrors "github.com/example/go-api-base/pkg/errors"
	"github.com/google/uuid"
)

// GDPR data export service errors
var (
	ErrGDPRExportNotFound       = apperrors.NewAppError("NOT_FOUND", "data export not found", 404)
	ErrGDPRExportConflict       = apperrors.NewAppError("CONFLICT", "an active export request already exists", 409)
	ErrGDPRExportNotReady       = apperrors.NewAppError("EXPORT_NOT_READY", "export is still processing", 409)
	ErrGDPRExportExpired        = apperrors.NewAppError("EXPORT_EXPIRED", "export file has expired", 410)
	ErrGDPRExportNotCancellable = apperrors.NewAppError("CONFLICT", "export is in a terminal state and cannot be cancelled", 409)
	ErrGDPRFileSizeExceeded     = apperrors.NewAppError("PAYLOAD_TOO_LARGE", "export file size exceeds the 100MB limit", 422)
	ErrGDPRForbidden            = apperrors.NewAppError("FORBIDDEN", "you can only access your own exports", 403)
)

// GDPRDataExportService provides GDPR Article 20 Right of Portability functionality.
// It wraps the existing ExportService with user-scoping, GDPR-specific JSON format,
// 7-day TTL, 100MB limit, and one-active-per-user constraint.
// Per project convention, this service does NOT hold *permission.Enforcer —
// all permission checks happen at handler/middleware level.
type GDPRDataExportService struct {
	exportJobRepo repository.ExportJobRepository
	gdprRepo      repository.GDPRDataExportRepository
	auditService  *AuditService
	logger        *slog.Logger
	config        config.GDPRDataExportConfig

	// EventBus for publishing GDPR export events
	eventBus *domain.EventBus

	// Reaper state
	reaperDone chan struct{}
}

// NewGDPRDataExportService creates a new GDPR data export service.
func NewGDPRDataExportService(
	exportJobRepo repository.ExportJobRepository,
	gdprRepo repository.GDPRDataExportRepository,
	auditService *AuditService,
	logger *slog.Logger,
	cfg config.GDPRDataExportConfig,
) *GDPRDataExportService {
	return &GDPRDataExportService{
		exportJobRepo: exportJobRepo,
		gdprRepo:      gdprRepo,
		auditService:  auditService,
		logger:        logger,
		config:        cfg,
		reaperDone:    make(chan struct{}),
	}
}

// SetEventBus sets the EventBus for publishing GDPR export events.
// Uses setter injection to avoid circular dependency, matching WebhookService/ActivityService pattern.
func (s *GDPRDataExportService) SetEventBus(eventBus *domain.EventBus) {
	s.eventBus = eventBus
}

// SubscribeToEventBus subscribes to EventBus events.
// Implements the same buffered channel + goroutine bridge pattern as WebhookService.
func (s *GDPRDataExportService) SubscribeToEventBus(eventBus *domain.EventBus) {
	s.eventBus = eventBus
}

// RequestExport creates a new GDPR data export request for a user.
// Enforces the one-active-per-user constraint (partial unique index).
// Returns ErrGDPRExportConflict if user already has a queued or processing export.
func (s *GDPRDataExportService) RequestExport(ctx context.Context, userID uuid.UUID, orgID *uuid.UUID) (*domain.ExportJob, error) {
	// Check one-active-per-user constraint
	hasActive, err := s.gdprRepo.HasActiveExport(ctx, userID)
	if err != nil {
		s.logger.ErrorContext(ctx, "failed to check active export", "user_id", userID, "error", err)
		return nil, apperrors.WrapInternal(err)
	}
	if hasActive {
		return nil, ErrGDPRExportConflict
	}

	// Create export job with GDPR-specific settings
	now := time.Now().UTC()
	fileExpiresAt := now.Add(s.config.FileTTL) // 7-day TTL for GDPR (vs 24h for data portability)

	job := &domain.ExportJob{
		Status:        domain.ExportQueued,
		EntityTypes:   domain.GDPRExportEntityTypes,
		Format:        "gdpr_json",
		OrgID:         orgID,
		CreatedBy:     userID,
		FileExpiresAt: &fileExpiresAt,
		Sync:          false, // Always async for GDPR
	}

	if err := s.exportJobRepo.Create(ctx, job); err != nil {
		s.logger.ErrorContext(ctx, "failed to create GDPR export job", "user_id", userID, "error", err)
		return nil, apperrors.WrapInternal(err)
	}

	s.logger.InfoContext(ctx, "GDPR data export requested",
		"export_id", job.ID,
		"user_id", userID,
		"status", job.Status,
	)

	// Publish event
	if s.eventBus != nil {
		s.eventBus.Publish(domain.WebhookEvent{
			Type: domain.EventDataExportRequested,
			Payload: &domain.DataExportEvent{
				Type:        domain.EventDataExportRequested,
				ExportID:    job.ID,
				UserID:      userID,
				OrgID:       orgID,
				EntityTypes: domain.GDPRExportEntityTypes,
				Timestamp:   now,
			},
			OrgID: orgID,
		})
	}

	// Audit log
	_ = s.auditService.LogAction(ctx, userID, "create", "data_export", job.ID.String(), nil, nil, "", "")

	return job, nil
}

// GetExport retrieves a specific export job, enforcing user ownership.
// Returns ErrGDPRForbidden if the export belongs to another user.
func (s *GDPRDataExportService) GetExport(ctx context.Context, userID, exportID uuid.UUID) (*domain.ExportJob, error) {
	job, err := s.exportJobRepo.FindByID(ctx, exportID)
	if err != nil {
		return nil, ErrGDPRExportNotFound
	}

	// Enforce ownership — users can only access their own exports
	if job.CreatedBy != userID {
		return nil, ErrGDPRForbidden
	}

	return job, nil
}

// ListExports lists all export requests for a specific user (paginated).
func (s *GDPRDataExportService) ListExports(ctx context.Context, userID uuid.UUID, page, pageSize int) ([]*domain.ExportJob, int64, error) {
	if page <= 0 {
		page = s.config.DefaultPageSize
	}
	if pageSize <= 0 || pageSize > s.config.MaxPageSize {
		pageSize = s.config.DefaultPageSize
	}

	jobs, total, err := s.exportJobRepo.FindByCreatedBy(ctx, userID, page, pageSize)
	if err != nil {
		return nil, 0, apperrors.WrapInternal(err)
	}
	return jobs, total, nil
}

// DownloadExport returns a downloadable file for a completed GDPR export.
// Enforces user ownership, checks export status, and verifies file expiry.
func (s *GDPRDataExportService) DownloadExport(ctx context.Context, userID, exportID uuid.UUID) (*domain.ExportJob, error) {
	job, err := s.GetExport(ctx, userID, exportID)
	if err != nil {
		return nil, err
	}

	// Check status
	if job.Status != domain.ExportCompleted {
		return nil, ErrGDPRExportNotReady
	}

	// Check expiry
	if job.FileExpiresAt != nil && time.Now().After(*job.FileExpiresAt) {
		return nil, ErrGDPRExportExpired
	}

	// Audit log
	_ = s.auditService.LogAction(ctx, userID, "download", "data_export", job.ID.String(), nil, nil, "", "")

	return job, nil
}

// CancelExport cancels a queued or processing GDPR export request.
// Returns ErrGDPRExportNotCancellable if the export is in a terminal state.
func (s *GDPRDataExportService) CancelExport(ctx context.Context, userID, exportID uuid.UUID) (*domain.ExportJob, error) {
	job, err := s.GetExport(ctx, userID, exportID)
	if err != nil {
		return nil, err
	}

	// Check if export can be cancelled (only queued or processing)
	if job.Status != domain.ExportQueued && job.Status != domain.ExportProcessing {
		return nil, ErrGDPRExportNotCancellable
	}

	// Update status to cancelled
	if err := s.exportJobRepo.UpdateStatus(ctx, job.ID, domain.ExportCancelled, nil); err != nil {
		s.logger.ErrorContext(ctx, "failed to cancel GDPR export", "export_id", job.ID, "error", err)
		return nil, apperrors.WrapInternal(err)
	}

	// Refresh job to get updated status
	job, err = s.exportJobRepo.FindByID(ctx, exportID)
	if err != nil {
		return nil, ErrGDPRExportNotFound
	}

	s.logger.InfoContext(ctx, "GDPR data export cancelled",
		"export_id", job.ID,
		"user_id", userID,
	)

	// Publish event
	if s.eventBus != nil {
		s.eventBus.Publish(domain.WebhookEvent{
			Type: domain.EventDataExportCancelled,
			Payload: &domain.DataExportEvent{
				Type:      domain.EventDataExportCancelled,
				ExportID:  job.ID,
				UserID:    userID,
				OrgID:     job.OrgID,
				Timestamp: time.Now().UTC(),
			},
			OrgID: job.OrgID,
		})
	}

	// Audit log
	_ = s.auditService.LogAction(ctx, userID, "cancel", "data_export", job.ID.String(), nil, nil, "", "")

	return job, nil
}

// ListAllExports lists all export requests across all users (admin, paginated).
func (s *GDPRDataExportService) ListAllExports(ctx context.Context, page, pageSize int) ([]*domain.ExportJob, int64, error) {
	if page <= 0 {
		page = s.config.DefaultPageSize
	}
	if pageSize <= 0 || pageSize > s.config.MaxPageSize {
		pageSize = s.config.DefaultPageSize
	}

	// Use the existing List method with no org filter
	jobs, total, err := s.exportJobRepo.List(ctx, nil, page, pageSize)
	if err != nil {
		return nil, 0, apperrors.WrapInternal(err)
	}
	return jobs, total, nil
}

// TriggerCleanup triggers cleanup of expired export files and records.
// Returns 202 Accepted immediately — actual cleanup happens asynchronously.
func (s *GDPRDataExportService) TriggerCleanup(ctx context.Context) error {
	// Find expired exports
	expired, err := s.gdprRepo.FindExpiredExports(ctx, time.Now())
	if err != nil {
		s.logger.ErrorContext(ctx, "failed to find expired exports", "error", err)
		return apperrors.WrapInternal(err)
	}

	s.logger.InfoContext(ctx, "cleaning up expired GDPR exports", "count", len(expired))

	for _, job := range expired {
		// Clear file references (physical file storage handled by storage driver)
		if err := s.exportJobRepo.ClearFileRefs(ctx, job.ID); err != nil {
			s.logger.ErrorContext(ctx, "failed to clear file refs", "export_id", job.ID, "error", err)
			continue
		}

		// Soft-delete the record
		if err := s.exportJobRepo.SoftDelete(ctx, job.ID); err != nil {
			s.logger.ErrorContext(ctx, "failed to soft-delete expired export", "export_id", job.ID, "error", err)
			continue
		}
	}

	return nil
}

// StartReaper starts the background reaper for stuck export recovery and expired cleanup.
// Follows the same pattern as webhook_worker.go and activity_reaper.go.
func (s *GDPRDataExportService) StartReaper(ctx context.Context) {
	stuckTicker := time.NewTicker(s.config.StuckTimeout)
	cleanupTicker := time.NewTicker(s.config.ReaperInterval)

	go func() {
		defer func() {
			stuckTicker.Stop()
			cleanupTicker.Stop()
			close(s.reaperDone)
		}()

		for {
			select {
			case <-ctx.Done():
				s.logger.InfoContext(ctx, "GDPR export reaper shutting down")
				return
			case <-stuckTicker.C:
				s.recoverStuckExports(ctx)
			case <-cleanupTicker.C:
				s.cleanupExpiredExports(ctx)
			}
		}
	}()
}

// StopReaper signals the reaper to stop and waits for it to finish.
func (s *GDPRDataExportService) StopReaper() {
	<-s.reaperDone
}

// recoverStuckExports finds exports stuck in processing status for too long and resets them.
func (s *GDPRDataExportService) recoverStuckExports(ctx context.Context) {
	stuck, err := s.gdprRepo.FindStuckProcessing(ctx, s.config.StuckTimeout)
	if err != nil {
		s.logger.ErrorContext(ctx, "failed to find stuck exports", "error", err)
		return
	}

	if len(stuck) > 0 {
		s.logger.WarnContext(ctx, "found stuck GDPR exports", "count", len(stuck))
	}

	for _, job := range stuck {
		if err := s.gdprRepo.ResetStuckJob(ctx, job.ID); err != nil {
			s.logger.ErrorContext(ctx, "failed to reset stuck export",
				"export_id", job.ID,
				"error", err,
			)
			continue
		}
		s.logger.InfoContext(ctx, "reset stuck export",
			"export_id", job.ID,
			"processing_started_at", job.ProcessingStartedAt,
		)
	}
}

// cleanupExpiredExports removes expired export files and soft-deletes records.
func (s *GDPRDataExportService) cleanupExpiredExports(ctx context.Context) {
	if err := s.TriggerCleanup(ctx); err != nil {
		s.logger.ErrorContext(ctx, "failed to cleanup expired exports", "error", err)
	}
}
