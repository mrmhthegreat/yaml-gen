package handlers

import (
	"github.com/gin-gonic/gin"
	"net/http"
	utilspkg "sandbox/backend/pkg/utils"

	errorspkg "sandbox/backend/pkg/errors"
	"sandbox/shared/db"
	dtopkg "sandbox/shared/dto"
	rbacpkg "sandbox/shared/rbac"
	repopkg "sandbox/shared/repository"
	resppkg "sandbox/shared/response"
)

type NotificationController struct {
	Store       *repopkg.Store
	RBACService *rbacpkg.RBACService
}

func NewNotificationController(
	store *repopkg.Store,
	rbacService *rbacpkg.RBACService,
) *NotificationController {
	return &NotificationController{
		Store:       store,
		RBACService: rbacService,
	}
}

// ListNotifications returns paginated notifications.
// @Summary List notifications
// @Tags Notifications
// @Produce json
// @Param offset query int false "Pagination offset" default(0)
// @Param limit query int false "Pagination limit" default(20)
// @Success 200 {object} resppkg.NotificationListResponse
// @Router /api/v1/notifications/list [get]
func (h *NotificationController) ListNotifications(c *gin.Context) {
	userID := utilspkg.Locals[string](c, "user_id")
	if userID == "" {
		errorspkg.SendError(c, http.StatusUnauthorized, "unauthorized")
		return
	}
	limit := utilspkg.Query[int](c, "limit", 20)
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	offset := utilspkg.Query[int](c, "offset", 0)
	rows, err := h.Store.ListNotifications(c.Request.Context(), db.ListNotificationsParams{
		UserID: userID, Lim: int32(limit + 1), Off: int32(offset),
	})
	if err != nil {
		errorspkg.SendError(c, http.StatusInternalServerError, "server_error")
		return
	}
	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}
	c.JSON(http.StatusOK, resppkg.NotificationListResponse{
		Notifications: resppkg.ConvertToNotificationResponses(rows),
		HasMore:       hasMore,
	})
	return
}

// MarkAsRead marks a single notification as read.
// @Summary Mark notification as read
// @Tags Notifications
// @Param id path int true "Notification ID"
// @Success 200 {object} resppkg.NotificationResponse
// @Router /api/v1/notifications/{id}/read [post]
func (h *NotificationController) MarkAsRead(c *gin.Context) {
	userID := utilspkg.Locals[string](c, "user_id")
	if userID == "" {
		errorspkg.SendError(c, http.StatusUnauthorized, "unauthorized")
		return
	}
	// a missing / malformed id yields the zero value
	notifID := utilspkg.Param[int64](c, "id")
	if notifID <= 0 {
		errorspkg.SendError(c, http.StatusBadRequest, "invalid_notification_id")
		return
	}
	row, err := h.Store.MarkNotificationRead(c.Request.Context(), db.MarkNotificationReadParams{
		ID: notifID, UserID: userID,
	})
	if err != nil {
		errorspkg.SendError(c, http.StatusNotFound, "notification_not_found")
		return
	}
	c.JSON(http.StatusOK, resppkg.ToNotificationResponse(row))
	return
}

// MarkAllAsRead marks all unread notifications as read.
// @Summary Mark all notifications as read
// @Tags Notifications
// @Success 200 {object} resppkg.SuccessResponse
// @Router /api/v1/notifications/read-all [post]
func (h *NotificationController) MarkAllAsRead(c *gin.Context) {
	userID := utilspkg.Locals[string](c, "user_id")
	if userID == "" {
		errorspkg.SendError(c, http.StatusUnauthorized, "unauthorized")
		return
	}
	if err := h.Store.MarkAllNotificationsRead(c.Request.Context(), userID); err != nil {
		errorspkg.SendError(c, http.StatusInternalServerError, "server_error")
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success"})
	return
}

// BulkMarkRead marks multiple notifications as read.
// @Summary Bulk mark notifications as read
// @Tags Notifications
// @Accept json
// @Success 200 {object} resppkg.SuccessResponse
// @Router /api/v1/notifications/bulk-read [post]
func (h *NotificationController) BulkMarkRead(c *gin.Context) {
	userID := utilspkg.Locals[string](c, "user_id")
	if userID == "" {
		errorspkg.SendError(c, http.StatusUnauthorized, "unauthorized")
		return
	}
	var req dtopkg.BulkMarkReadRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		errorspkg.SendError(c, http.StatusBadRequest, "invalid_input")
		return
	}
	if len(req.IDs) == 0 {
		errorspkg.SendError(c, http.StatusBadRequest, "ids_required")
		return
	}
	if err := h.Store.BulkMarkNotificationsRead(c.Request.Context(), db.BulkMarkNotificationsReadParams{
		UserID: userID, Ids: req.IDs,
	}); err != nil {
		errorspkg.SendError(c, http.StatusInternalServerError, "server_error")
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success"})
	return
}

// UnreadCount returns the count of unread notifications.
// @Summary Get unread notification count
// @Tags Notifications
// @Produce json
// @Success 200 {object} map[string]int64
// @Router /api/v1/notifications/unread-count [get]
func (h *NotificationController) UnreadCount(c *gin.Context) {
	userID := utilspkg.Locals[string](c, "user_id")
	if userID == "" {
		errorspkg.SendError(c, http.StatusUnauthorized, "unauthorized")
		return
	}
	count, err := h.Store.CountUnreadNotifications(c.Request.Context(), userID)
	if err != nil {
		errorspkg.SendError(c, http.StatusInternalServerError, "server_error")
		return
	}
	c.JSON(http.StatusOK, gin.H{"count": count})
	return
}

// DeleteNotification deletes a notification.
// @Summary Delete a notification
// @Tags Notifications
// @Param id path int true "Notification ID"
// @Success 200 {object} resppkg.SuccessResponse
// @Router /api/v1/notifications/{id} [delete]
func (h *NotificationController) DeleteNotification(c *gin.Context) {
	userID := utilspkg.Locals[string](c, "user_id")
	if userID == "" {
		errorspkg.SendError(c, http.StatusUnauthorized, "unauthorized")
		return
	}
	// a missing / malformed id yields the zero value
	notifID := utilspkg.Param[int64](c, "id")
	if notifID <= 0 {
		errorspkg.SendError(c, http.StatusBadRequest, "invalid_notification_id")
		return
	}
	if err := h.Store.DeleteNotification(c.Request.Context(), db.DeleteNotificationParams{
		ID: notifID, UserID: userID,
	}); err != nil {
		errorspkg.SendError(c, http.StatusInternalServerError, "server_error")
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success"})
	return
}

// DeleteAllNotifications bulk-deletes notifications.
// @Summary Bulk delete notifications
// @Tags Notifications
// @Accept json
// @Success 200 {object} resppkg.SuccessResponse
// @Router /api/v1/notifications/bulk-delete [delete]
func (h *NotificationController) DeleteAllNotifications(c *gin.Context) {
	userID := utilspkg.Locals[string](c, "user_id")
	if userID == "" {
		errorspkg.SendError(c, http.StatusUnauthorized, "unauthorized")
		return
	}
	var req dtopkg.DeleteNotificationsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		errorspkg.SendError(c, http.StatusBadRequest, "invalid_input")
		return
	}
	if len(req.IDs) == 0 {
		errorspkg.SendError(c, http.StatusBadRequest, "ids_required")
		return
	}
	if err := h.Store.DeleteAllNotifications(c.Request.Context(), db.DeleteAllNotificationsParams{
		UserID: userID, Ids: req.IDs,
	}); err != nil {
		errorspkg.SendError(c, http.StatusInternalServerError, "server_error")
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success"})
	return
}
