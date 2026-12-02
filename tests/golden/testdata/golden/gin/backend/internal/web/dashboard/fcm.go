package dashboard

import (
	"github.com/bytedance/sonic"
	"github.com/gin-gonic/gin"
	"net/http"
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
func (h *FCMHandler) GetNotificationPage(c *gin.Context) {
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
	ctx := c.Request.Context()
	_ = ctx
	renderContext := gin.H{
		"title":    "Notifications",
		"apiBase":  "/api",
		"basePath": "/dashboard/notifications",
	}
	store := h.Store
	user, err := store.AuthGetUserByID(c.Request.Context(), userID)
	if err != nil {
		errorspkg.SendError(c, http.StatusInternalServerError, "server_error")
		return
	}
	renderContext["user"] = user
	perms := rbacpkg.GetUserPermsForTemplate(role, userID, ctx, h.RBACService)
	permsJson, _ := sonic.Marshal(perms)
	renderContext["perms"] = string(permsJson)
	if token := utilspkg.CSRFToken(c, "csrf"); token != "" {
		renderContext["csrfToken"] = token
	}
	utilspkg.Render(c, "admin/notifications", renderContext)
	return
}
