package service

import (
	"context"
	"fmt"
	"sync"
)

// BulkHandler defines the interface for handling bulk resource operations
type BulkHandler interface {
	ProcessItem(ctx context.Context, action string, itemPayload interface{}) (targetID string, err error)
	ValidatePayload(action string, payload interface{}) error
}

// BulkRegistry holds the mapping of resource types to their BulkHandlers
type BulkRegistry struct {
	mu       sync.RWMutex
	handlers map[string]BulkHandler
}

// NewBulkRegistry creates a new instance of BulkRegistry
func NewBulkRegistry() *BulkRegistry {
	return &BulkRegistry{
		handlers: make(map[string]BulkHandler),
	}
}

// Register adds a handler for a specific resource type
func (r *BulkRegistry) Register(resourceType string, handler BulkHandler) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.handlers[resourceType] = handler
}

// Get retrieves a handler by resource type
func (r *BulkRegistry) Get(resourceType string) (BulkHandler, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	
	handler, exists := r.handlers[resourceType]
	if !exists {
		return nil, fmt.Errorf("unsupported resource type: %s", resourceType)
	}
	return handler, nil
}
