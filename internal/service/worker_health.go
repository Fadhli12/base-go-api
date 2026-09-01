package service

import (
	"errors"
	"time"
)

// WorkerHealth exposes liveness signals for a background worker.
// Each background worker in the system implements this interface so the
// DetailedHealthService can report per-worker status without coupling to
// worker internals.
//
// Implementations MUST be safe for concurrent use.
type WorkerHealth interface {
	// Name returns a stable, lowercase identifier for the worker
	// (e.g., "webhook_worker", "email_worker").
	Name() string

	// IsAlive reports whether the worker's main loop is currently running.
	// Returns true between Start() and Stop(); false after Stop() or before
	// Start(). Use atomic operations to avoid race conditions.
	IsAlive() bool

	// LastProcessedAt returns the timestamp of the most recently processed
	// unit of work. A worker that is alive but has not processed anything
	// recently is considered "degraded" (stuck). Returns the zero value
	// if the worker has never processed anything.
	LastProcessedAt() time.Time

	// QueueDepth returns the current number of pending units in the worker's
	// queue, or ErrNotSupported if the worker does not have a queue
	// (e.g., ticker-driven workers like AggregationWorker).
	QueueDepth() (int64, error)
}

// ErrNotSupported indicates that a WorkerHealth implementation does not
// support queue depth metrics (e.g., ticker-driven workers with no queue).
var ErrNotSupported = errors.New("worker does not support queue depth metrics")
