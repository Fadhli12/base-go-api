package handler

import (
	"net/http"
	"strconv"

	"github.com/example/go-api-base/internal/domain"
	"github.com/example/go-api-base/internal/http/middleware"
	"github.com/example/go-api-base/internal/http/response"
	"github.com/example/go-api-base/internal/permission"
	"github.com/example/go-api-base/internal/service"
	apperrors "github.com/example/go-api-base/pkg/errors"
	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
)

// SessionHandler handles session management endpoints.
type SessionHandler struct {
	sessionService *service.SessionService
	auditService   *service.AuditService
	enforcer       *permission.Enforcer
}

// NewSessionHandler creates a new SessionHandler instance.
func NewSessionHandler(sessionService *service.SessionService, auditService *service.AuditService, enforcer *permission.Enforcer) *SessionHandler {
	return &SessionHandler{
		sessionService: sessionService,
		auditService:   auditService,
		enforcer:       enforcer,
	}
}

// RegisterRoutes registers session routes on the Echo group.
func (h *SessionHandler) RegisterRoutes(v1 *echo.Group, jwtSecret string) {
	sessions := v1.Group("/sessions")
	sessions.Use(middleware.JWT(middleware.JWTConfig{Secret: jwtSecret, ContextKey: "user"}))
	sessions.Use(middleware.RequirePermission(h.enforcer, "session", "view"))

	sessions.GET("", h.ListSessions)
	sessions.GET("/count-unread", h.CountSessions) // Alias for session count
	sessions.DELETE("/:id", h.RevokeSession)
	sessions.DELETE("", h.RevokeAllOtherSessions)
}

// ListSessions returns all active sessions for the authenticated user.
func (h *SessionHandler) ListSessions(c echo.Context) error {
	userID, err := middleware.GetUserID(c)
	if err != nil {
		return c.JSON(http.StatusUnauthorized, response.ErrorWithContext(c, "UNAUTHORIZED", "User not authenticated"))
	}

	// Get current session's JTI for IsCurrent comparison
	currentJTI, _ := middleware.GetTokenID(c)

	// Parse and validate pagination
	page, err := strconv.Atoi(c.QueryParam("page"))
	if err != nil && c.QueryParam("page") != "" {
		return c.JSON(http.StatusBadRequest, response.ErrorWithContext(c, "BAD_REQUEST", "Invalid page parameter"))
	}
	pageSize, err := strconv.Atoi(c.QueryParam("page_size"))
	if err != nil && c.QueryParam("page_size") != "" {
		return c.JSON(http.StatusBadRequest, response.ErrorWithContext(c, "BAD_REQUEST", "Invalid page_size parameter"))
	}

	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 0 // non-paginated request
	}
	if pageSize > 100 {
		pageSize = 100 // cap to max page size
	}

	if pageSize > 0 {
		// Paginated request
		tokens, count, err := h.sessionService.ListSessionsPaginated(c.Request().Context(), userID, page, pageSize)
		if err != nil {
			return c.JSON(http.StatusInternalServerError, response.ErrorWithContext(c, "INTERNAL_ERROR", "Failed to retrieve sessions"))
		}

		responses := make([]domain.SessionResponse, len(tokens))
		for i, token := range tokens {
			responses[i] = token.ToSessionResponse(token.AccessTokenJTI == currentJTI.String())
		}

		return c.JSON(http.StatusOK, response.SuccessWithContext(c, map[string]interface{}{
			"sessions": responses,
			"total":    count,
			"page":     page,
			"per_page": pageSize,
		}))
	}

	// Non-paginated request — return all sessions
	tokens, err := h.sessionService.ListSessions(c.Request().Context(), userID)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, response.ErrorWithContext(c, "INTERNAL_ERROR", "Failed to retrieve sessions"))
	}

	responses := make([]domain.SessionResponse, len(tokens))
	for i, token := range tokens {
		responses[i] = token.ToSessionResponse(token.AccessTokenJTI == currentJTI.String())
	}

	return c.JSON(http.StatusOK, response.SuccessWithContext(c, responses))
}

// CountSessions returns the count of active sessions for the authenticated user.
func (h *SessionHandler) CountSessions(c echo.Context) error {
	userID, err := middleware.GetUserID(c)
	if err != nil {
		return c.JSON(http.StatusUnauthorized, response.ErrorWithContext(c, "UNAUTHORIZED", "User not authenticated"))
	}

	_, count, err := h.sessionService.ListSessionsPaginated(c.Request().Context(), userID, 1, 1)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, response.ErrorWithContext(c, "INTERNAL_ERROR", "Failed to count sessions"))
	}

	return c.JSON(http.StatusOK, response.SuccessWithContext(c, map[string]interface{}{
		"count": count,
	}))
}

// RevokeSession revokes a specific session by ID.
func (h *SessionHandler) RevokeSession(c echo.Context) error {
	userID, err := middleware.GetUserID(c)
	if err != nil {
		return c.JSON(http.StatusUnauthorized, response.ErrorWithContext(c, "UNAUTHORIZED", "User not authenticated"))
	}

	sessionIDStr := c.Param("id")
	sessionID, err := uuid.Parse(sessionIDStr)
	if err != nil {
		return c.JSON(http.StatusBadRequest, response.ErrorWithContext(c, "BAD_REQUEST", "Invalid session ID"))
	}

	// Get current session's JTI for ownership/current check
	currentJTI, _ := middleware.GetTokenID(c)

	if err := h.sessionService.RevokeSession(c.Request().Context(), userID, sessionID, currentJTI.String()); err != nil {
		if appErr := apperrors.GetAppError(err); appErr != nil {
			return c.JSON(appErr.HTTPStatus, response.ErrorWithContext(c, appErr.Code, appErr.Message))
		}
		return c.JSON(http.StatusInternalServerError, response.ErrorWithContext(c, "INTERNAL_ERROR", "Failed to revoke session"))
	}

	// Audit logging
	_ = h.auditService.LogAction(c.Request().Context(), userID, "session.revoke", "session", sessionID.String(), nil, nil, c.RealIP(), c.Request().UserAgent())

	return c.JSON(http.StatusOK, response.SuccessWithContext(c, map[string]string{
		"message": "Session revoked successfully",
	}))
}

// RevokeAllOtherSessions revokes all sessions except the current one.
// If a user_id query parameter is provided and the caller has session:revoke_all permission,
// revokes all sessions for that target user (admin operation).
func (h *SessionHandler) RevokeAllOtherSessions(c echo.Context) error {
	// Check for admin revoke_all with user_id parameter
	targetUserIDStr := c.QueryParam("user_id")
	if targetUserIDStr != "" {
		// Admin operation — extract org context for permission check
		orgID, hasOrgID := middleware.GetOrganizationID(c)
		orgDomain := "default"
		if hasOrgID && orgID != uuid.Nil {
			orgDomain = orgID.String()
		}

		// Permission check with org-scoped domain
		userID, err := middleware.GetUserID(c)
		if err != nil {
			return c.JSON(http.StatusUnauthorized, response.ErrorWithContext(c, "UNAUTHORIZED", "User not authenticated"))
		}

		allowed, err := h.enforcer.Enforce(userID.String(), orgDomain, "session", "revoke_all")
		if err != nil || !allowed {
			return c.JSON(http.StatusForbidden, response.ErrorWithContext(c, "FORBIDDEN", "Insufficient permissions"))
		}

		targetUserID, err := uuid.Parse(targetUserIDStr)
		if err != nil {
			return c.JSON(http.StatusBadRequest, response.ErrorWithContext(c, "BAD_REQUEST", "Invalid user_id parameter"))
		}

		count, err := h.sessionService.AdminRevokeAllSessions(c.Request().Context(), userID, targetUserID)
		if err != nil {
			return c.JSON(http.StatusInternalServerError, response.ErrorWithContext(c, "INTERNAL_ERROR", "Failed to revoke sessions"))
		}

		// Audit logging for admin action
		_ = h.auditService.LogAction(c.Request().Context(), userID, "session.admin_revoke_all", "session", targetUserID.String(), nil, nil, c.RealIP(), c.Request().UserAgent())

		return c.JSON(http.StatusOK, response.SuccessWithContext(c, map[string]interface{}{
			"message":       "All sessions revoked successfully",
			"revoked_count": count,
		}))
	}

	// Regular user operation — revoke all sessions except current
	userID, err := middleware.GetUserID(c)
	if err != nil {
		return c.JSON(http.StatusUnauthorized, response.ErrorWithContext(c, "UNAUTHORIZED", "User not authenticated"))
	}

	currentJTI, ok := middleware.GetTokenID(c)
	if !ok {
		// If we can't determine current session, revoke all (uuid.Nil won't match any JTI)
		currentJTI = uuid.Nil
	}

	count, err := h.sessionService.RevokeAllOtherSessions(c.Request().Context(), userID, currentJTI.String())
	if err != nil {
		return c.JSON(http.StatusInternalServerError, response.ErrorWithContext(c, "INTERNAL_ERROR", "Failed to revoke sessions"))
	}

	// Audit logging
	_ = h.auditService.LogAction(c.Request().Context(), userID, "session.revoke_all", "session", userID.String(), nil, nil, c.RealIP(), c.Request().UserAgent())

	return c.JSON(http.StatusOK, response.SuccessWithContext(c, map[string]interface{}{
		"message":       "All other sessions revoked successfully",
		"revoked_count": count,
	}))
}
