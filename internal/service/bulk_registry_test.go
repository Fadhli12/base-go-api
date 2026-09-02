package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
)

type MockBulkHandler struct{}

func (m *MockBulkHandler) ProcessItem(ctx context.Context, action string, itemPayload interface{}) (string, error) {
	return "", nil
}

func (m *MockBulkHandler) ValidatePayload(action string, payload interface{}) error {
	return nil
}

func TestBulkRegistry(t *testing.T) {
	r := NewBulkRegistry()
	h := &MockBulkHandler{}

	r.Register("mock_resource", h)

	retrieved, err := r.Get("mock_resource")
	assert.NoError(t, err)
	assert.NotNil(t, retrieved)
	assert.Equal(t, h, retrieved)

	_, err = r.Get("unknown")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "unsupported resource type")
}
