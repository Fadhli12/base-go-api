package handler

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/example/go-api-base/internal/domain"
	"github.com/example/go-api-base/internal/http/middleware"
	"github.com/example/go-api-base/internal/http/request"
	"github.com/example/go-api-base/internal/http/response"
	"github.com/example/go-api-base/internal/permission"
	"github.com/example/go-api-base/internal/service"
	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
)

// GDPRDataExportHandler handles GDPR data export HTTP endpoints.
type GDPRDataExportHandler struct {
	service      *service.GDPRDataExportService
	auditService *service.AuditService
	enforcer     *permission.Enforcer
}

// NewGDPRDataExportHandler creates a new GDPRDataExportHandler instance.
func NewGDPRDataExportHandler(service *service.GDPRDataExportService, auditService *service.AuditService, enforcer *permission.Enforcer) *GDPRDataExportHandler {
	return &GDPRDataExportHandler{
		service:      service,
		auditService: auditService,
		enforcer:     enforcer,
	}
}

// RegisterRoutes registers all GDPR data export routes on the given Echo group.
func (h *GDPRDataExportHandler) RegisterRoutes(api *echo.Group, jwtSecret string) {
	// User-scoped routes: /me/data-export
	meExport := api.Group("/me/data-export")
	meExport.Use(middleware.JWT(middleware.JWTConfig{Secret: jwtSecret, ContextKey: "user"}))

	// Request and download require data_export:request permission
	meExportRequest := meExport.Group("")
	meExportRequest.Use(middleware.RequirePermission(h.enforcer, "data_export", "request"))

	meExportRequest.POST("", h.RequestExport)                            // Request a new export
	meExportRequest.DELETE("/:id", h.CancelExport)                       // Cancel own export

	// View and download require data_export:download permission
	meExportDownload := meExport.Group("")
	meExportDownload.Use(middleware.RequirePermission(h.enforcer, "data_export", "download"))

	meExportDownload.GET("", h.ListExports)                              // List own exports
	meExportDownload.GET("/:id", h.GetExport)                            // Get export status
	meExportDownload.GET("/:id/download", h.DownloadExport)              // Download completed export

	// Admin routes: /data-export/admin
	adminExport := api.Group("/data-export/admin")
	adminExport.Use(middleware.JWT(middleware.JWTConfig{Secret: jwtSecret, ContextKey: "user"}))
	adminExport.Use(middleware.RequirePermission(h.enforcer, "data_export", "manage"))

	adminExport.GET("/requests", h.ListAllExports)                      // List all exports (admin)
	adminExport.POST("/cleanup", h.TriggerCleanup)                       // Trigger cleanup (admin)
}

// RequestExport handles POST /me/data-export — create a GDPR data export request.
func (h *GDPRDataExportHandler) RequestExport(c echo.Context) error {
	userID, err := middleware.GetUserID(c)
	if err != nil {
		return c.JSON(http.StatusUnauthorized, response.ErrorWithContext(c, "UNAUTHORIZED", "User not authenticated"))
	}

	orgID, hasOrgID := middleware.GetOrganizationID(c)
	var orgIDPtr *uuid.UUID
	if hasOrgID && orgID != uuid.Nil {
		orgIDPtr = &orgID
	}

	job, err := h.service.RequestExport(c.Request().Context(), userID, orgIDPtr)
	if err != nil {
		if errors.Is(err, service.ErrGDPRExportConflict) {
			return c.JSON(http.StatusConflict, response.ErrorWithContext(c, "CONFLICT", "An active export request already exists"))
		}
		return c.JSON(http.StatusInternalServerError, response.ErrorWithContext(c, "INTERNAL_ERROR", "Failed to create export request"))
	}

	resp := domain.NewDataExportRequestResponse(job)
	return c.JSON(http.StatusAccepted, response.SuccessWithContext(c, resp))
}

// GetExport handles GET /me/data-export/:id — get a specific export's status.
func (h *GDPRDataExportHandler) GetExport(c echo.Context) error {
	userID, err := middleware.GetUserID(c)
	if err != nil {
		return c.JSON(http.StatusUnauthorized, response.ErrorWithContext(c, "UNAUTHORIZED", "User not authenticated"))
	}

	exportID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		return c.JSON(http.StatusBadRequest, response.ErrorWithContext(c, "BAD_REQUEST", "Invalid export ID"))
	}

	job, err := h.service.GetExport(c.Request().Context(), userID, exportID)
	if err != nil {
		if errors.Is(err, service.ErrGDPRExportNotFound) {
			return c.JSON(http.StatusNotFound, response.ErrorWithContext(c, "NOT_FOUND", "Export not found"))
		}
		if errors.Is(err, service.ErrGDPRForbidden) {
			return c.JSON(http.StatusForbidden, response.ErrorWithContext(c, "FORBIDDEN", "You can only access your own exports"))
		}
		return c.JSON(http.StatusInternalServerError, response.ErrorWithContext(c, "INTERNAL_ERROR", "Failed to retrieve export"))
	}

	resp := domain.NewDataExportRequestResponse(job)
	return c.JSON(http.StatusOK, response.SuccessWithContext(c, resp))
}

// ListExports handles GET /me/data-export — list user's export requests.
func (h *GDPRDataExportHandler) ListExports(c echo.Context) error {
	userID, err := middleware.GetUserID(c)
	if err != nil {
		return c.JSON(http.StatusUnauthorized, response.ErrorWithContext(c, "UNAUTHORIZED", "User not authenticated"))
	}

	var q request.ListDataExportsQuery
	if err := (&q).Validate(); err != nil {
		// Use defaults on validation error
		q.Page = 1
		q.PageSize = 20
	}

	// Override with query params if provided
	if pageStr := c.QueryParam("page"); pageStr != "" {
		if p, err := strconv.Atoi(pageStr); err == nil && p > 0 {
			q.Page = p
		}
	}
	if pageSizeStr := c.QueryParam("page_size"); pageSizeStr != "" {
		if ps, err := strconv.Atoi(pageSizeStr); err == nil && ps > 0 && ps <= 100 {
			q.PageSize = ps
		}
	}

	jobs, total, err := h.service.ListExports(c.Request().Context(), userID, q.Page, q.PageSize)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, response.ErrorWithContext(c, "INTERNAL_ERROR", "Failed to list exports"))
	}

	resps := make([]domain.DataExportRequestResponse, 0, len(jobs))
	for _, job := range jobs {
		resps = append(resps, domain.NewDataExportRequestResponse(job))
	}

	totalPages := int(total) / q.PageSize
	if int(total)%q.PageSize > 0 {
		totalPages++
	}

	listResp := domain.DataExportListResponse{
		Data:       resps,
		Total:      total,
		Page:       q.Page,
		PageSize:   q.PageSize,
		TotalPages: totalPages,
	}

	return c.JSON(http.StatusOK, response.SuccessWithContext(c, listResp))
}

// DownloadExport handles GET /me/data-export/:id/download — download a completed export.
func (h *GDPRDataExportHandler) DownloadExport(c echo.Context) error {
	userID, err := middleware.GetUserID(c)
	if err != nil {
		return c.JSON(http.StatusUnauthorized, response.ErrorWithContext(c, "UNAUTHORIZED", "User not authenticated"))
	}

	exportID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		return c.JSON(http.StatusBadRequest, response.ErrorWithContext(c, "BAD_REQUEST", "Invalid export ID"))
	}

	job, err := h.service.DownloadExport(c.Request().Context(), userID, exportID)
	if err != nil {
		if errors.Is(err, service.ErrGDPRExportNotFound) {
			return c.JSON(http.StatusNotFound, response.ErrorWithContext(c, "NOT_FOUND", "Export not found"))
		}
		if errors.Is(err, service.ErrGDPRForbidden) {
			return c.JSON(http.StatusForbidden, response.ErrorWithContext(c, "FORBIDDEN", "You can only download your own exports"))
		}
		if errors.Is(err, service.ErrGDPRExportNotReady) {
			return c.JSON(http.StatusConflict, response.ErrorWithContext(c, "EXPORT_NOT_READY", "Export is still processing"))
		}
		if errors.Is(err, service.ErrGDPRExportExpired) {
			return c.JSON(http.StatusGone, response.ErrorWithContext(c, "EXPORT_EXPIRED", "Export file has expired"))
		}
		return c.JSON(http.StatusInternalServerError, response.ErrorWithContext(c, "INTERNAL_ERROR", "Failed to download export"))
	}

	// If the export file is available, set appropriate headers
	if job.FilePath != nil && *job.FilePath != "" {
		c.Response().Header().Set("Content-Type", "application/json")
		c.Response().Header().Set("Content-Disposition", "attachment; filename=gdpr-export-"+job.ID.String()+".json")
	}

	resp := domain.NewDataExportRequestResponse(job)
	return c.JSON(http.StatusOK, response.SuccessWithContext(c, resp))
}

// CancelExport handles DELETE /me/data-export/:id — cancel a queued or processing export.
func (h *GDPRDataExportHandler) CancelExport(c echo.Context) error {
	userID, err := middleware.GetUserID(c)
	if err != nil {
		return c.JSON(http.StatusUnauthorized, response.ErrorWithContext(c, "UNAUTHORIZED", "User not authenticated"))
	}

	exportID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		return c.JSON(http.StatusBadRequest, response.ErrorWithContext(c, "BAD_REQUEST", "Invalid export ID"))
	}

	job, err := h.service.CancelExport(c.Request().Context(), userID, exportID)
	if err != nil {
		if errors.Is(err, service.ErrGDPRExportNotFound) {
			return c.JSON(http.StatusNotFound, response.ErrorWithContext(c, "NOT_FOUND", "Export not found"))
		}
		if errors.Is(err, service.ErrGDPRForbidden) {
			return c.JSON(http.StatusForbidden, response.ErrorWithContext(c, "FORBIDDEN", "You can only cancel your own exports"))
		}
		if errors.Is(err, service.ErrGDPRExportNotCancellable) {
			return c.JSON(http.StatusConflict, response.ErrorWithContext(c, "CONFLICT", "Export is in a terminal state and cannot be cancelled"))
		}
		return c.JSON(http.StatusInternalServerError, response.ErrorWithContext(c, "INTERNAL_ERROR", "Failed to cancel export"))
	}

	resp := domain.NewDataExportRequestResponse(job)
	return c.JSON(http.StatusOK, response.SuccessWithContext(c, resp))
}

// ListAllExports handles GET /data-export/admin/requests — list all exports (admin).
func (h *GDPRDataExportHandler) ListAllExports(c echo.Context) error {
	var q request.ListDataExportsQuery
	if err := (&q).Validate(); err != nil {
		q.Page = 1
		q.PageSize = 20
	}

	if pageStr := c.QueryParam("page"); pageStr != "" {
		if p, err := strconv.Atoi(pageStr); err == nil && p > 0 {
			q.Page = p
		}
	}
	if pageSizeStr := c.QueryParam("page_size"); pageSizeStr != "" {
		if ps, err := strconv.Atoi(pageSizeStr); err == nil && ps > 0 && ps <= 100 {
			q.PageSize = ps
		}
	}

	jobs, total, err := h.service.ListAllExports(c.Request().Context(), q.Page, q.PageSize)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, response.ErrorWithContext(c, "INTERNAL_ERROR", "Failed to list exports"))
	}

	resps := make([]domain.DataExportRequestResponse, 0, len(jobs))
	for _, job := range jobs {
		resps = append(resps, domain.NewDataExportRequestResponse(job))
	}

	totalPages := int(total) / q.PageSize
	if int(total)%q.PageSize > 0 {
		totalPages++
	}

	listResp := domain.DataExportListResponse{
		Data:       resps,
		Total:      total,
		Page:       q.Page,
		PageSize:   q.PageSize,
		TotalPages: totalPages,
	}

	return c.JSON(http.StatusOK, response.SuccessWithContext(c, listResp))
}

// TriggerCleanup handles POST /data-export/admin/cleanup — trigger expired export cleanup (admin).
func (h *GDPRDataExportHandler) TriggerCleanup(c echo.Context) error {
	if err := h.service.TriggerCleanup(c.Request().Context()); err != nil {
		return c.JSON(http.StatusInternalServerError, response.ErrorWithContext(c, "INTERNAL_ERROR", "Failed to trigger cleanup"))
	}

	return c.JSON(http.StatusAccepted, response.SuccessWithContext(c, map[string]string{
		"message": "Cleanup triggered successfully",
	}))
}