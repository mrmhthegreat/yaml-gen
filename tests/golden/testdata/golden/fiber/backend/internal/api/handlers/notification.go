package handlers

import (
	"github.com/gofiber/fiber/v3"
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
func (h *NotificationController) ListNotifications(c fiber.Ctx) error {
	userID := utilspkg.Locals[string](c, "user_id")
	if userID == "" {
		return errorspkg.SendError(c, fiber.StatusUnauthorized, "unauthorized")
	}
	limit := utilspkg.Query[int](c, "limit", 20)
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	offset := utilspkg.Query[int](c, "offset", 0)
	rows, err := h.Store.ListNotifications(c.Context(), db.ListNotificationsParams{
		UserID: userID, Lim: int32(limit + 1), Off: int32(offset),
	})
	if err != nil {
		return errorspkg.SendError(c, fiber.StatusInternalServerError, "server_error")
	}
	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}
	return c.Status(fiber.StatusOK).JSON(resppkg.NotificationListResponse{
		Notifications: resppkg.ConvertToNotificationResponses(rows),
		HasMore:       hasMore,
	})
}

// MarkAsRead marks a single notification as read.
// @Summary Mark notification as read
// @Tags Notifications
// @Param id path int true "Notification ID"
// @Success 200 {object} resppkg.NotificationResponse
// @Router /api/v1/notifications/{id}/read [post]
func (h *NotificationController) MarkAsRead(c fiber.Ctx) error {
	userID := utilspkg.Locals[string](c, "user_id")
	if userID == "" {
		return errorspkg.SendError(c, fiber.StatusUnauthorized, "unauthorized")
	}
	// a missing / malformed id yields the zero value
	notifID := utilspkg.Param[int64](c, "id")
	if notifID <= 0 {
		return errorspkg.SendError(c, fiber.StatusBadRequest, "invalid_notification_id")
	}
	row, err := h.Store.MarkNotificationRead(c.Context(), db.MarkNotificationReadParams{
		ID: notifID, UserID: userID,
	})
	if err != nil {
		return errorspkg.SendError(c, fiber.StatusNotFound, "notification_not_found")
	}
	return c.Status(fiber.StatusOK).JSON(resppkg.ToNotificationResponse(row))
}

// MarkAllAsRead marks all unread notifications as read.
// @Summary Mark all notifications as read
// @Tags Notifications
// @Success 200 {object} resppkg.SuccessResponse
// @Router /api/v1/notifications/read-all [post]
func (h *NotificationController) MarkAllAsRead(c fiber.Ctx) error {
	userID := utilspkg.Locals[string](c, "user_id")
	if userID == "" {
		return errorspkg.SendError(c, fiber.StatusUnauthorized, "unauthorized")
	}
	if err := h.Store.MarkAllNotificationsRead(c.Context(), userID); err != nil {
		return errorspkg.SendError(c, fiber.StatusInternalServerError, "server_error")
	}
	return c.JSON(fiber.Map{"status": "success"})
}

// BulkMarkRead marks multiple notifications as read.
// @Summary Bulk mark notifications as read
// @Tags Notifications
// @Accept json
// @Success 200 {object} resppkg.SuccessResponse
// @Router /api/v1/notifications/bulk-read [post]
func (h *NotificationController) BulkMarkRead(c fiber.Ctx) error {
	userID := utilspkg.Locals[string](c, "user_id")
	if userID == "" {
		return errorspkg.SendError(c, fiber.StatusUnauthorized, "unauthorized")
	}
	var req dtopkg.BulkMarkReadRequest
	if err := c.Bind().Body(&req); err != nil {
		return errorspkg.SendError(c, fiber.StatusBadRequest, "invalid_input")
	}
	if len(req.IDs) == 0 {
		return errorspkg.SendError(c, fiber.StatusBadRequest, "ids_required")
	}
	if err := h.Store.BulkMarkNotificationsRead(c.Context(), db.BulkMarkNotificationsReadParams{
		UserID: userID, Ids: req.IDs,
	}); err != nil {
		return errorspkg.SendError(c, fiber.StatusInternalServerError, "server_error")
	}
	return c.JSON(fiber.Map{"status": "success"})
}

// UnreadCount returns the count of unread notifications.
// @Summary Get unread notification count
// @Tags Notifications
// @Produce json
// @Success 200 {object} map[string]int64
// @Router /api/v1/notifications/unread-count [get]
func (h *NotificationController) UnreadCount(c fiber.Ctx) error {
	userID := utilspkg.Locals[string](c, "user_id")
	if userID == "" {
		return errorspkg.SendError(c, fiber.StatusUnauthorized, "unauthorized")
	}
	count, err := h.Store.CountUnreadNotifications(c.Context(), userID)
	if err != nil {
		return errorspkg.SendError(c, fiber.StatusInternalServerError, "server_error")
	}
	return c.JSON(fiber.Map{"count": count})
}

// DeleteNotification deletes a notification.
// @Summary Delete a notification
// @Tags Notifications
// @Param id path int true "Notification ID"
// @Success 200 {object} resppkg.SuccessResponse
// @Router /api/v1/notifications/{id} [delete]
func (h *NotificationController) DeleteNotification(c fiber.Ctx) error {
	userID := utilspkg.Locals[string](c, "user_id")
	if userID == "" {
		return errorspkg.SendError(c, fiber.StatusUnauthorized, "unauthorized")
	}
	// a missing / malformed id yields the zero value
	notifID := utilspkg.Param[int64](c, "id")
	if notifID <= 0 {
		return errorspkg.SendError(c, fiber.StatusBadRequest, "invalid_notification_id")
	}
	if err := h.Store.DeleteNotification(c.Context(), db.DeleteNotificationParams{
		ID: notifID, UserID: userID,
	}); err != nil {
		return errorspkg.SendError(c, fiber.StatusInternalServerError, "server_error")
	}
	return c.JSON(fiber.Map{"status": "success"})
}

// DeleteAllNotifications bulk-deletes notifications.
// @Summary Bulk delete notifications
// @Tags Notifications
// @Accept json
// @Success 200 {object} resppkg.SuccessResponse
// @Router /api/v1/notifications/bulk-delete [delete]
func (h *NotificationController) DeleteAllNotifications(c fiber.Ctx) error {
	userID := utilspkg.Locals[string](c, "user_id")
	if userID == "" {
		return errorspkg.SendError(c, fiber.StatusUnauthorized, "unauthorized")
	}
	var req dtopkg.DeleteNotificationsRequest
	if err := c.Bind().Body(&req); err != nil {
		return errorspkg.SendError(c, fiber.StatusBadRequest, "invalid_input")
	}
	if len(req.IDs) == 0 {
		return errorspkg.SendError(c, fiber.StatusBadRequest, "ids_required")
	}
	if err := h.Store.DeleteAllNotifications(c.Context(), db.DeleteAllNotificationsParams{
		UserID: userID, Ids: req.IDs,
	}); err != nil {
		return errorspkg.SendError(c, fiber.StatusInternalServerError, "server_error")
	}
	return c.JSON(fiber.Map{"status": "success"})
}
