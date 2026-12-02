package handlers

import (
	"github.com/go-chi/chi/v5"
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
func (h *NotificationController) ListNotifications(w http.ResponseWriter, r *http.Request) {
	userID := utilspkg.Locals[string](r, "user_id")
	if userID == "" {
		errorspkg.SendError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	limit := utilspkg.Query[int](r, "limit", 20)
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	offset := utilspkg.Query[int](r, "offset", 0)
	rows, err := h.Store.ListNotifications(r.Context(), db.ListNotificationsParams{
		UserID: userID, Lim: int32(limit + 1), Off: int32(offset),
	})
	if err != nil {
		errorspkg.SendError(w, http.StatusInternalServerError, "server_error")
		return
	}
	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}
	utilspkg.JSON(w, http.StatusOK, resppkg.NotificationListResponse{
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
func (h *NotificationController) MarkAsRead(w http.ResponseWriter, r *http.Request) {
	userID := utilspkg.Locals[string](r, "user_id")
	if userID == "" {
		errorspkg.SendError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	// a missing / malformed id yields the zero value
	notifID := utilspkg.Param[int64](r, "id")
	if notifID <= 0 {
		errorspkg.SendError(w, http.StatusBadRequest, "invalid_notification_id")
		return
	}
	row, err := h.Store.MarkNotificationRead(r.Context(), db.MarkNotificationReadParams{
		ID: notifID, UserID: userID,
	})
	if err != nil {
		errorspkg.SendError(w, http.StatusNotFound, "notification_not_found")
		return
	}
	utilspkg.JSON(w, http.StatusOK, resppkg.ToNotificationResponse(row))
	return
}

// MarkAllAsRead marks all unread notifications as read.
// @Summary Mark all notifications as read
// @Tags Notifications
// @Success 200 {object} resppkg.SuccessResponse
// @Router /api/v1/notifications/read-all [post]
func (h *NotificationController) MarkAllAsRead(w http.ResponseWriter, r *http.Request) {
	userID := utilspkg.Locals[string](r, "user_id")
	if userID == "" {
		errorspkg.SendError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if err := h.Store.MarkAllNotificationsRead(r.Context(), userID); err != nil {
		errorspkg.SendError(w, http.StatusInternalServerError, "server_error")
		return
	}
	utilspkg.JSON(w, http.StatusOK, map[string]any{"status": "success"})
	return
}

// BulkMarkRead marks multiple notifications as read.
// @Summary Bulk mark notifications as read
// @Tags Notifications
// @Accept json
// @Success 200 {object} resppkg.SuccessResponse
// @Router /api/v1/notifications/bulk-read [post]
func (h *NotificationController) BulkMarkRead(w http.ResponseWriter, r *http.Request) {
	userID := utilspkg.Locals[string](r, "user_id")
	if userID == "" {
		errorspkg.SendError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var req dtopkg.BulkMarkReadRequest
	if err := utilspkg.BindBody(r, &req); err != nil {
		errorspkg.SendError(w, http.StatusBadRequest, "invalid_input")
		return
	}
	if len(req.IDs) == 0 {
		errorspkg.SendError(w, http.StatusBadRequest, "ids_required")
		return
	}
	if err := h.Store.BulkMarkNotificationsRead(r.Context(), db.BulkMarkNotificationsReadParams{
		UserID: userID, Ids: req.IDs,
	}); err != nil {
		errorspkg.SendError(w, http.StatusInternalServerError, "server_error")
		return
	}
	utilspkg.JSON(w, http.StatusOK, map[string]any{"status": "success"})
	return
}

// UnreadCount returns the count of unread notifications.
// @Summary Get unread notification count
// @Tags Notifications
// @Produce json
// @Success 200 {object} map[string]int64
// @Router /api/v1/notifications/unread-count [get]
func (h *NotificationController) UnreadCount(w http.ResponseWriter, r *http.Request) {
	userID := utilspkg.Locals[string](r, "user_id")
	if userID == "" {
		errorspkg.SendError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	count, err := h.Store.CountUnreadNotifications(r.Context(), userID)
	if err != nil {
		errorspkg.SendError(w, http.StatusInternalServerError, "server_error")
		return
	}
	utilspkg.JSON(w, http.StatusOK, map[string]any{"count": count})
	return
}

// DeleteNotification deletes a notification.
// @Summary Delete a notification
// @Tags Notifications
// @Param id path int true "Notification ID"
// @Success 200 {object} resppkg.SuccessResponse
// @Router /api/v1/notifications/{id} [delete]
func (h *NotificationController) DeleteNotification(w http.ResponseWriter, r *http.Request) {
	userID := utilspkg.Locals[string](r, "user_id")
	if userID == "" {
		errorspkg.SendError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	// a missing / malformed id yields the zero value
	notifID := utilspkg.Param[int64](r, "id")
	if notifID <= 0 {
		errorspkg.SendError(w, http.StatusBadRequest, "invalid_notification_id")
		return
	}
	if err := h.Store.DeleteNotification(r.Context(), db.DeleteNotificationParams{
		ID: notifID, UserID: userID,
	}); err != nil {
		errorspkg.SendError(w, http.StatusInternalServerError, "server_error")
		return
	}
	utilspkg.JSON(w, http.StatusOK, map[string]any{"status": "success"})
	return
}

// DeleteAllNotifications bulk-deletes notifications.
// @Summary Bulk delete notifications
// @Tags Notifications
// @Accept json
// @Success 200 {object} resppkg.SuccessResponse
// @Router /api/v1/notifications/bulk-delete [delete]
func (h *NotificationController) DeleteAllNotifications(w http.ResponseWriter, r *http.Request) {
	userID := utilspkg.Locals[string](r, "user_id")
	if userID == "" {
		errorspkg.SendError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var req dtopkg.DeleteNotificationsRequest
	if err := utilspkg.BindBody(r, &req); err != nil {
		errorspkg.SendError(w, http.StatusBadRequest, "invalid_input")
		return
	}
	if len(req.IDs) == 0 {
		errorspkg.SendError(w, http.StatusBadRequest, "ids_required")
		return
	}
	if err := h.Store.DeleteAllNotifications(r.Context(), db.DeleteAllNotificationsParams{
		UserID: userID, Ids: req.IDs,
	}); err != nil {
		errorspkg.SendError(w, http.StatusInternalServerError, "server_error")
		return
	}
	utilspkg.JSON(w, http.StatusOK, map[string]any{"status": "success"})
	return
}
