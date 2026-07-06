package service

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/example/go-api-base/internal/config"
	"github.com/example/go-api-base/internal/domain"
	"github.com/example/go-api-base/internal/repository"
)

// InboundWebhookWorker processes inbound webhook deliveries asynchronously.
type InboundWebhookWorker struct {
	config       *config.InboundWebhookConfig
	service      *InboundWebhookService
	deliveryRepo repository.InboundWebhookDeliveryRepository

	// Lifecycle management
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup

	// Metrics (thread-safe using atomic)
	processedCount atomic.Int64
	failedCount    atomic.Int64

	// WorkerHealth: liveness tracking (race-free atomic access)
	running             atomic.Bool
	lastProcessedAtUnix atomic.Int64
}

// NewInboundWebhookWorker creates a new InboundWebhookWorker instance.
func NewInboundWebhookWorker(
	config *config.InboundWebhookConfig,
	service *InboundWebhookService,
	deliveryRepo repository.InboundWebhookDeliveryRepository,
) *InboundWebhookWorker {
	return &InboundWebhookWorker{
		config:       config,
		service:      service,
		deliveryRepo: deliveryRepo,
	}
}

// Start begins the worker goroutine pool and background maintenance tasks.
func (w *InboundWebhookWorker) Start() {
	w.ctx, w.cancel = context.WithCancel(context.Background())
	w.running.Store(true)

	// Start worker goroutines
	for i := 0; i < w.config.WorkerConcurrency; i++ {
		w.wg.Add(1)
		go w.processLoop()
	}

	// Start background maintenance goroutines
	w.wg.Add(2)
	go w.stuckDeliveryReaper()
	go w.retentionCleanup()

	slog.Info("Inbound webhook worker started",
		"workers", w.config.WorkerConcurrency,
		"retry_max", w.config.RetryMax,
	)
}

// Stop gracefully shuts down the worker.
func (w *InboundWebhookWorker) Stop() {
	slog.Info("Stopping inbound webhook worker...")
	w.running.Store(false)
	w.cancel()

	done := make(chan struct{})
	go func() {
		w.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		slog.Info("Inbound webhook worker stopped gracefully",
			"processed", w.processedCount.Load(),
			"failed", w.failedCount.Load(),
		)
	case <-time.After(30 * time.Second):
		slog.Error("Inbound webhook worker shutdown timeout")
	}
}

// Name returns the stable lowercase identifier for this worker.
func (w *InboundWebhookWorker) Name() string { return "inbound_webhook_worker" }

// IsAlive reports whether the worker's main loop is currently running.
func (w *InboundWebhookWorker) IsAlive() bool { return w.running.Load() }

// LastProcessedAt returns the timestamp of the most recently processed delivery.
func (w *InboundWebhookWorker) LastProcessedAt() time.Time {
	return time.Unix(0, w.lastProcessedAtUnix.Load())
}

// QueueDepth returns the current number of pending deliveries.
func (w *InboundWebhookWorker) QueueDepth() (int64, error) {
	var count int64
	deliveries, total, err := w.deliveryRepo.FindAllPending(w.ctx, 1, 0)
	if err != nil {
		return 0, err
	}
	_ = deliveries
	count = total
	return count, nil
}

// processLoop is the main worker loop that processes pending deliveries.
func (w *InboundWebhookWorker) processLoop() {
	defer w.wg.Done()

	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-w.ctx.Done():
			slog.Info("Inbound webhook worker process loop stopping")
			return
		case <-ticker.C:
			deliveries, err := w.findPendingDeliveries()
			if err != nil {
				slog.Error("Failed to find pending deliveries", "error", err)
				continue
			}
			if len(deliveries) == 0 {
				continue
			}

			for _, delivery := range deliveries {
				if err := w.processDelivery(delivery); err != nil {
					slog.Error("Failed to process inbound webhook delivery",
						"delivery_id", delivery.ID,
						"error", err,
					)
				}
				w.lastProcessedAtUnix.Store(time.Now().UnixNano())
			}
		}
	}
}

// findPendingDeliveries finds deliveries that are ready to be processed.
func (w *InboundWebhookWorker) findPendingDeliveries() ([]*domain.InboundWebhookDelivery, error) {
	deliveries, _, err := w.deliveryRepo.FindAllPending(w.ctx, w.config.WorkerConcurrency*2, 0)
	return deliveries, err
}

func strPtr(s string) *string { return &s }

// processDelivery handles a single inbound webhook delivery end-to-end.
func (w *InboundWebhookWorker) processDelivery(delivery *domain.InboundWebhookDelivery) error {
	ctx := w.ctx

	now := time.Now()
	if err := w.deliveryRepo.UpdateStatus(ctx, delivery.ID, domain.DeliveryStatusProcessing, nil, &now); err != nil {
		return err
	}

	slog.Info("Processing inbound webhook delivery",
		"delivery_id", delivery.ID,
		"provider", delivery.Provider,
		"event_type", delivery.EventType,
		"attempt", delivery.Attempts,
	)

	if err := w.service.Process(ctx, delivery); err != nil {
		w.failedCount.Add(1)
		return w.handleProcessingError(ctx, delivery, err)
	}

	w.processedCount.Add(1)
	return nil
}

// handleProcessingError implements exponential backoff retry logic.
func (w *InboundWebhookWorker) handleProcessingError(ctx context.Context, delivery *domain.InboundWebhookDelivery, processErr error) error {
	attempts := delivery.Attempts + 1

	if attempts >= w.config.RetryMax {
		if err := w.deliveryRepo.UpdateStatus(ctx, delivery.ID, domain.DeliveryStatusFailed, nil, nil); err != nil {
			return err
		}

		slog.Error("Inbound webhook delivery failed permanently",
			"delivery_id", delivery.ID,
			"attempts", attempts,
			"error", processErr,
		)
		return nil
	}

	backoff := time.Minute
	if attempts == 2 {
		backoff = 5 * time.Minute
	} else if attempts >= 3 {
		backoff = 30 * time.Minute
	}

	nextRetry := time.Now().Add(backoff)
	if err := w.deliveryRepo.UpdateForRetry(ctx, delivery.ID, attempts, nextRetry); err != nil {
		return err
	}

	slog.Warn("Inbound webhook delivery scheduled for retry",
		"delivery_id", delivery.ID,
		"attempt", attempts,
		"next_retry_at", nextRetry,
	)
	return nil
}

// stuckDeliveryReaper recovers deliveries stuck in processing status.
func (w *InboundWebhookWorker) stuckDeliveryReaper() {
	defer w.wg.Done()

	ticker := time.NewTicker(60 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-w.ctx.Done():
			return
		case <-ticker.C:
			stuckDeliveries, err := w.deliveryRepo.FindStuck(w.ctx, 5*time.Minute)
			if err != nil {
				slog.Error("Failed to find stuck deliveries", "error", err)
				continue
			}

			for _, delivery := range stuckDeliveries {
				slog.Info("Recovering stuck inbound webhook delivery",
					"delivery_id", delivery.ID,
				)

				errMsg := "Recovered from stuck processing state"
				if err := w.deliveryRepo.UpdateStatus(w.ctx, delivery.ID, domain.DeliveryStatusPending, &errMsg, nil); err != nil {
					slog.Error("Failed to reset stuck delivery",
						"delivery_id", delivery.ID,
						"error", err,
					)
				}
			}
		}
	}
}

// retentionCleanup removes old delivery records based on retention policy.
func (w *InboundWebhookWorker) retentionCleanup() {
	defer w.wg.Done()

	ticker := time.NewTicker(24 * time.Hour)
	defer ticker.Stop()

	for {
		select {
		case <-w.ctx.Done():
			return
		case <-ticker.C:
			// FR-016: RetentionDays=0 disables cleanup
			if w.config.RetentionDays <= 0 {
				continue
			}

			oldDeliveries, err := w.deliveryRepo.FindOlderThan(w.ctx, time.Duration(w.config.RetentionDays)*24*time.Hour)
			if err != nil {
				slog.Error("Failed to find old deliveries", "error", err)
				continue
			}

			deletedCount := 0
			for _, delivery := range oldDeliveries {
				if err := w.deliveryRepo.DeleteHard(w.ctx, delivery.ID); err != nil {
					slog.Error("Failed to delete old delivery",
						"delivery_id", delivery.ID,
						"error", err,
					)
					continue
				}
				deletedCount++
			}

			// HIGH-4: Clean up deliveries orphaned by soft-deleted configs
			orphanedDeliveries, err := w.deliveryRepo.FindOrphanedBySoftDeletedConfig(w.ctx)
			if err != nil {
				slog.Error("Failed to find orphaned deliveries", "error", err)
			} else {
				for _, delivery := range orphanedDeliveries {
					if err := w.deliveryRepo.DeleteHard(w.ctx, delivery.ID); err != nil {
						slog.Error("Failed to delete orphaned delivery",
							"delivery_id", delivery.ID,
							"error", err,
						)
						continue
					}
					deletedCount++
				}
			}

			if deletedCount > 0 {
				slog.Info("Cleaned up inbound webhook deliveries",
					"deleted_count", deletedCount,
					"retention_days", w.config.RetentionDays,
				)
			}
		}
	}
}


