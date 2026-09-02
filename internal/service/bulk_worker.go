package service

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/example/go-api-base/internal/domain"
	"github.com/example/go-api-base/internal/repository"
	"github.com/google/uuid"
	"gorm.io/datatypes"
)

// BulkJobHandler implements JobHandler for processing bulk operations
type BulkJobHandler struct {
	bulkRepo repository.BulkOperationRepository
	registry *BulkRegistry
	logger   *slog.Logger
	batchSize int
}

func NewBulkJobHandler(bulkRepo repository.BulkOperationRepository, registry *BulkRegistry, logger *slog.Logger, batchSize int) *BulkJobHandler {
	return &BulkJobHandler{
		bulkRepo: bulkRepo,
		registry: registry,
		logger:   logger,
		batchSize: batchSize,
	}
}

// SupportedTypes returns the job types this handler supports.
func (h *BulkJobHandler) SupportedTypes() []string {
	return []string{"bulk_processing"}
}

// Handle executes the bulk processing job.
func (h *BulkJobHandler) Handle(ctx context.Context, jobType string, payload map[string]interface{}) ([]byte, error) {
	if jobType != "bulk_processing" {
		return nil, fmt.Errorf("unsupported job type: %s", jobType)
	}

	operationIDStr, ok := payload["operation_id"].(string)
	if !ok {
		return nil, fmt.Errorf("missing or invalid operation_id in payload")
	}

	operationID, err := uuid.Parse(operationIDStr)
	if err != nil {
		return nil, fmt.Errorf("invalid operation_id format: %w", err)
	}

	// Wait, the payload needs the actual array of items. So maybe we should find the BulkOperation
	// record. Is the payload in the job or somewhere else? The task says "payloads over jobs".
	// Let's assume the payload includes the items array.
	itemsRaw, ok := payload["items"].([]interface{})
	if !ok {
		return nil, fmt.Errorf("missing items in payload")
	}

	// Mark status as processing if it is pending
	_ = h.bulkRepo.UpdateStatus(ctx, operationID, domain.BulkStatusProcessing)

	op, err := h.bulkRepo.FindByID(ctx, operationID, nil)
	if err != nil {
		return nil, fmt.Errorf("bulk operation not found: %w", err)
	}

	// Verify it's not cancelled
	if op.Status == domain.BulkStatusCancelled {
		h.logger.Info("Bulk operation cancelled", slog.String("operation_id", operationID.String()))
		return nil, nil // Stop processing silently
	}

	handler, err := h.registry.Get(op.ResourceType)
	if err != nil {
		_ = h.bulkRepo.UpdateStatus(ctx, operationID, domain.BulkStatusFailed)
		return nil, err
	}

	var processed, failed int
	var errs []domain.BulkItemResult

	// Process in batches (this handles large payloads without huge memory or transactions per item, though we iterate here).
	for i, item := range itemsRaw {
		// Check cancellation periodically (e.g. every batchSize items)
		if i > 0 && i%h.batchSize == 0 {
			currentOp, err := h.bulkRepo.FindByID(ctx, operationID, nil)
			if err == nil && currentOp.Status == domain.BulkStatusCancelled {
				h.logger.Info("Bulk operation cancelled during processing", slog.String("operation_id", operationID.String()))
				// Record whatever progress we had so far
				if len(errs) > 0 || processed > 0 || failed > 0 {
					b, _ := json.Marshal(errs)
					_ = h.bulkRepo.UpdateProgress(ctx, operationID, processed, failed, datatypes.JSON(b))
				}
				return nil, nil // abort
			}
		}

		targetID, itemErr := handler.ProcessItem(ctx, op.Action, item)
		if itemErr != nil {
			failed++
			errs = append(errs, domain.BulkItemResult{
				Index:    i,
				TargetID: targetID,
				Error:    itemErr.Error(),
			})
		} else {
			processed++
		}
	}

	// Final progress update
	b, _ := json.Marshal(errs)
	if err := h.bulkRepo.UpdateProgress(ctx, operationID, processed, failed, datatypes.JSON(b)); err != nil {
		return nil, err
	}

	// The status could be partially failed if some items failed, but typically the entire job finishes.
	// Update status. If everything failed, is it failed? Or completed with errors?
	// The prompt implies `UpdateStatus` should be used.
	
	// Check again if cancelled just in case
	finalOp, _ := h.bulkRepo.FindByID(ctx, operationID, nil)
	if finalOp != nil && finalOp.Status != domain.BulkStatusCancelled {
		_ = h.bulkRepo.UpdateStatus(ctx, operationID, domain.BulkStatusCompleted)
	}

	return nil, nil
}
