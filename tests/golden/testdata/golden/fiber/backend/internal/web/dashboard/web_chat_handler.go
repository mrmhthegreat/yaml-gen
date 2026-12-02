package dashboard

import (
	"github.com/bytedance/sonic"
	"github.com/gofiber/fiber/v3"
	utilspkg "sandbox/backend/pkg/utils"
	rbacpkg "sandbox/shared/rbac"
	repopkg "sandbox/shared/repository"
)

// WebChatHandler renders the chat dashboard page.
type WebChatHandler struct {
	Store       *repopkg.Store // sqlc store, passed in by routes (like the API controllers)
	RBACService *rbacpkg.RBACService
}

// NewWebChatHandler creates a new WebChatHandler.
func NewWebChatHandler(store *repopkg.Store, rbacService *rbacpkg.RBACService) *WebChatHandler {
	return &WebChatHandler{
		Store:       store,
		RBACService: rbacService,
	}
}

// GetChatPage renders the chat interface.
func (h *WebChatHandler) GetChatPage(c fiber.Ctx) error {
	userID := utilspkg.Locals[string](c, "user_id")
	if userID == "" {
		return c.Redirect().To("/login")
	}
	role := utilspkg.Locals[string](c, "role")
	hasRole := role != ""
	if !hasRole {
		return c.Redirect().To("/login")
	}

	renderContext := fiber.Map{
		"title":    "Chat",
		"apiBase":  "/api/v1/chat",
		"basePath": "/dashboard/chat",
	}
	ctx := c.Context()
	_ = ctx
	store := h.Store
	user, err := store.AuthGetUserByID(c.Context(), userID)
	if err != nil {
		return utilspkg.WebError(c, fiber.StatusInternalServerError, "internal_server_error")
	}
	renderContext["user"] = user

	perms := rbacpkg.GetUserPermsForTemplate(role, userID, ctx, h.RBACService)
	permsJson, _ := sonic.Marshal(perms)
	renderContext["perms"] = string(permsJson)

	if token := utilspkg.CSRFToken(c, "csrf"); token != "" {
		renderContext["csrfToken"] = token
	}

	return utilspkg.Render(c, "admin/chat/index", renderContext)
}
