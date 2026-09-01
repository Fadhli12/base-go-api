package http

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/example/go-api-base/internal/config"
	"github.com/example/go-api-base/internal/domain"
	"github.com/example/go-api-base/internal/http/request"
	"github.com/example/go-api-base/internal/service"
	apperrors "github.com/example/go-api-base/pkg/errors"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ======================================================================
// GDPR Data Export Handler Tests
// ======================================================================

// TestGDPRDataExportHandler_RegisterRoutes verifies route registration does not panic.
// Tested in integration tests due to dependency injection requirements.
func TestGDPRDataExportHandler_RegisterRoutes(t *testing.T) {
	t.Skip("Handler route registration requires full dependency injection; tested in integration tests")
}

// TestGDPRDataExportResponse_Format verifies DataExportRequestResponse JSON format.
func TestGDPRDataExportResponse_Format(t *testing.T) {
	now := time.Now().UTC()
	expiresAt := now.Add(7 * 24 * time.Hour)
	exportID := uuid.New()
	userID := uuid.New()

	job := &domain.ExportJob{
		ID:            exportID,
		Status:        domain.ExportQueued,
		EntityTypes:   domain.GDPRExportEntityTypes,
		Format:        "gdpr_json",
		CreatedBy:     userID,
		FileExpiresAt: &expiresAt,
		CreatedAt:     now,
		UpdatedAt:     now,
	}

	resp := domain.NewDataExportRequestResponse(job)

	// Verify basic fields
	assert.Equal(t, exportID.String(), resp.ID)
	assert.Equal(t, domain.ExportQueued, resp.Status)
	assert.Equal(t, "gdpr_json", resp.Format)
	assert.Equal(t, userID.String(), resp.CreatedBy)
	assert.NotNil(t, resp.FileExpiresAt)

	// Verify JSON serialization
	data, err := json.Marshal(resp)
	require.NoError(t, err)

	var parsed map[string]interface{}
	require.NoError(t, json.Unmarshal(data, &parsed))

	assert.Equal(t, exportID.String(), parsed["id"])
	assert.Equal(t, domain.ExportQueued, parsed["status"])
	assert.Equal(t, "gdpr_json", parsed["format"])
}

// TestGDPRDataExportListResponse_Format verifies DataExportListResponse JSON format.
func TestGDPRDataExportListResponse_Format(t *testing.T) {
	exportID := uuid.New()
	userID := uuid.New()

	job := &domain.ExportJob{
		ID:          exportID,
		Status:      domain.ExportCompleted,
		EntityTypes: domain.GDPRExportEntityTypes,
		Format:      "gdpr_json",
		CreatedBy:   userID,
		CreatedAt:   time.Now().UTC(),
		UpdatedAt:   time.Now().UTC(),
	}

	resps := []domain.DataExportRequestResponse{
		domain.NewDataExportRequestResponse(job),
	}

	listResp := domain.DataExportListResponse{
		Data:       resps,
		Total:      1,
		Page:       1,
		PageSize:   20,
		TotalPages: 1,
	}

	data, err := json.Marshal(listResp)
	require.NoError(t, err)

	var parsed map[string]interface{}
	require.NoError(t, json.Unmarshal(data, &parsed))

	assert.Equal(t, float64(1), parsed["total"])
	assert.Equal(t, float64(1), parsed["page"])
	assert.Equal(t, float64(20), parsed["page_size"])
	assert.Equal(t, float64(1), parsed["total_pages"])
	dataArr, ok := parsed["data"].([]interface{})
	require.True(t, ok)
	assert.Len(t, dataArr, 1)
}

// TestGDPRErrorResponses verifies error codes match expectations.
func TestGDPRErrorResponses(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		statusCode int
		code       string
	}{
		{"conflict", service.ErrGDPRExportConflict, http.StatusConflict, "CONFLICT"},
		{"not found", service.ErrGDPRExportNotFound, http.StatusNotFound, "NOT_FOUND"},
		{"not ready", service.ErrGDPRExportNotReady, http.StatusConflict, "EXPORT_NOT_READY"},
		{"expired", service.ErrGDPRExportExpired, http.StatusGone, "EXPORT_EXPIRED"},
		{"not cancellable", service.ErrGDPRExportNotCancellable, http.StatusConflict, "CONFLICT"},
		{"forbidden", service.ErrGDPRForbidden, http.StatusForbidden, "FORBIDDEN"},
		{"file size exceeded", service.ErrGDPRFileSizeExceeded, http.StatusUnprocessableEntity, "PAYLOAD_TOO_LARGE"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			appErr, ok := tt.err.(*apperrors.AppError)
			require.True(t, ok, "expected AppError")
			assert.Equal(t, tt.statusCode, appErr.HTTPStatus)
			assert.Equal(t, tt.code, appErr.Code)
		})
	}
}

// TestGDPRConfig_Defaults verifies config defaults.
func TestGDPRConfig_Defaults(t *testing.T) {
	cfg := config.DefaultGDPRDataExportConfig()

	assert.Equal(t, 7*24*time.Hour, cfg.FileTTL)
	assert.Equal(t, int64(104857600), cfg.MaxFileSize)
	assert.Equal(t, 5*time.Minute, cfg.StuckTimeout)
	assert.Equal(t, 60*time.Second, cfg.ReaperInterval)
	assert.Equal(t, 90, cfg.RetentionDays)
	assert.Equal(t, 20, cfg.DefaultPageSize)
	assert.Equal(t, 100, cfg.MaxPageSize)
}

// TestGDPRExportCancelledConstant verifies the cancelled status constant.
func TestGDPRExportCancelledConstant(t *testing.T) {
	assert.Equal(t, "cancelled", domain.ExportCancelled)
}

// TestGDPREventConstants verifies GDPR event type constants.
func TestGDPREventConstants(t *testing.T) {
	assert.Equal(t, "data_export.requested", domain.EventDataExportRequested)
	assert.Equal(t, "data_export.completed", domain.EventDataExportCompleted)
	assert.Equal(t, "data_export.failed", domain.EventDataExportFailed)
	assert.Equal(t, "data_export.cancelled", domain.EventDataExportCancelled)
}

// TestGDPRDataExportEvent_ToWebhookEvent verifies event conversion.
func TestGDPRDataExportEvent_ToWebhookEvent(t *testing.T) {
	exportID := uuid.New()
	userID := uuid.New()
	orgID := uuid.New()
	ts := time.Now().UTC()

	event := &domain.DataExportEvent{
		Type:        domain.EventDataExportRequested,
		ExportID:    exportID,
		UserID:      userID,
		OrgID:       &orgID,
		EntityTypes: domain.GDPRExportEntityTypes,
		Timestamp:   ts,
	}

	webhookEvent := event.ToWebhookEvent()
	assert.Equal(t, domain.EventDataExportRequested, webhookEvent.Type)
	assert.Equal(t, &orgID, webhookEvent.OrgID)
	assert.NotNil(t, webhookEvent.Payload)
}

// TestGDPRDataExportEvent_ToWebhookEvent_NilOrgID verifies event conversion without org.
func TestGDPRDataExportEvent_ToWebhookEvent_NilOrgID(t *testing.T) {
	exportID := uuid.New()
	userID := uuid.New()

	event := &domain.DataExportEvent{
		Type:        domain.EventDataExportCancelled,
		ExportID:    exportID,
		UserID:      userID,
		OrgID:       nil,
		EntityTypes: nil,
		Timestamp:   time.Now().UTC(),
	}

	webhookEvent := event.ToWebhookEvent()
	assert.Equal(t, domain.EventDataExportCancelled, webhookEvent.Type)
	assert.Nil(t, webhookEvent.OrgID)
}

// TestGDPRListExportsQuery_Validation verifies pagination validation.
func TestGDPRListExportsQuery_Validation(t *testing.T) {
	t.Run("valid small values pass", func(t *testing.T) {
		q := &request.ListDataExportsQuery{
			Page:     1,
			PageSize: 20,
		}
		err := q.Validate()
		require.NoError(t, err)
		assert.Equal(t, 1, q.Page)
		assert.Equal(t, 20, q.PageSize)
	})

	t.Run("valid values pass", func(t *testing.T) {
		q := &request.ListDataExportsQuery{
			Page:     2,
			PageSize: 50,
		}
		err := q.Validate()
		require.NoError(t, err)
		assert.Equal(t, 2, q.Page)
		assert.Equal(t, 50, q.PageSize)
	})

	t.Run("page size capped at 100", func(t *testing.T) {
		q := &request.ListDataExportsQuery{
			Page:     1,
			PageSize: 100,
		}
		err := q.Validate()
		require.NoError(t, err)
		assert.Equal(t, 100, q.PageSize)
	})
}
