package dashboard

import (
	"github.com/bytedance/sonic"
	"github.com/go-chi/chi/v5"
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
func (h *FCMHandler) GetNotificationPage(w http.ResponseWriter, r *http.Request) {
	userID := utilspkg.Locals[string](r, "user_id")
	if userID == "" {
		http.Redirect(w, r, "/login", http.StatusFound)
		return
	}
	role := utilspkg.Locals[string](r, "role")
	hasRole := role != ""
	if !hasRole {
		http.Redirect(w, r, "/login", http.StatusFound)
		return
	}
	ctx := r.Context()
	_ = ctx
	renderContext := map[string]any{
		"title":    "Notifications",
		"apiBase":  "/api",
		"basePath": "/dashboard/notifications",
	}
	store := h.Store
	user, err := store.AuthGetUserByID(r.Context(), userID)
	if err != nil {
		errorspkg.SendError(w, http.StatusInternalServerError, "server_error")
		return
	}
	renderContext["user"] = user
	perms := rbacpkg.GetUserPermsForTemplate(role, userID, ctx, h.RBACService)
	permsJson, _ := sonic.Marshal(perms)
	renderContext["perms"] = string(permsJson)
	if token := utilspkg.CSRFToken(r, "csrf"); token != "" {
		renderContext["csrfToken"] = token
	}
	utilspkg.Render(w, "admin/notifications", renderContext)
	return
}
