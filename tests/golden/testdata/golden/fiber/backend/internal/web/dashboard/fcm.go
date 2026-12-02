package dashboard

import (
	"github.com/bytedance/sonic"
	"github.com/gofiber/fiber/v3"
	repopkg "sandbox/shared/repository"

	errorspkg "sandbox/backend/pkg/errors"
	utilspkg "sandbox/backend/pkg/utils"
	rbacpkg "sandbox/shared/rbac"
)

type FCMHandler struct {
	Store       *repopkg.Store // sqlc store, passed in by routes (like the API controllers)
	RBACService *rbacpkg.RBACService
}

func NewFCMHandler(store *repopkg.Store, rbacService *rbacpkg.RBACService) *FCMHandler {
	return &FCMHandler{Store: store, RBACService: rbacService}
}
func (h *FCMHandler) GetNotificationPage(c fiber.Ctx) error {
	userID := utilspkg.Locals[string](c, "user_id")
	if userID == "" {
		return c.Redirect().To("/login")
	}
	role := utilspkg.Locals[string](c, "role")
	hasRole := role != ""
	if !hasRole {
		return c.Redirect().To("/login")
	}
	ctx := c.Context()
	_ = ctx
	renderContext := fiber.Map{
		"title":    "Notifications",
		"apiBase":  "/api",
		"basePath": "/dashboard/notifications",
	}
	store := h.Store
	user, err := store.AuthGetUserByID(c.Context(), userID)
	if err != nil {
		return errorspkg.SendError(c, fiber.StatusInternalServerError, "server_error")
	}
	renderContext["user"] = user
	perms := rbacpkg.GetUserPermsForTemplate(role, userID, ctx, h.RBACService)
	permsJson, _ := sonic.Marshal(perms)
	renderContext["perms"] = string(permsJson)
	if token := utilspkg.CSRFToken(c, "csrf"); token != "" {
		renderContext["csrfToken"] = token
	}
	return utilspkg.Render(c, "admin/notifications", renderContext)
}
