package dashboard

import (
	"github.com/bytedance/sonic"
	"github.com/gin-gonic/gin"
	"net/http"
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
func (h *WebChatHandler) GetChatPage(c *gin.Context) {
	userID := utilspkg.Locals[string](c, "user_id")
	if userID == "" {
		c.Redirect(http.StatusFound, "/login")
		return
	}
	role := utilspkg.Locals[string](c, "role")
	hasRole := role != ""
	if !hasRole {
		c.Redirect(http.StatusFound, "/login")
		return
	}

	renderContext := gin.H{
		"title":    "Chat",
		"apiBase":  "/api/v1/chat",
		"basePath": "/dashboard/chat",
	}
	ctx := c.Request.Context()
	_ = ctx
	store := h.Store
	user, err := store.AuthGetUserByID(c.Request.Context(), userID)
	if err != nil {
		utilspkg.WebError(c, http.StatusInternalServerError, "internal_server_error")
		return
	}
	renderContext["user"] = user

	perms := rbacpkg.GetUserPermsForTemplate(role, userID, ctx, h.RBACService)
	permsJson, _ := sonic.Marshal(perms)
	renderContext["perms"] = string(permsJson)

	if token := utilspkg.CSRFToken(c, "csrf"); token != "" {
		renderContext["csrfToken"] = token
	}

	utilspkg.Render(c, "admin/chat/index", renderContext)
	return
}
