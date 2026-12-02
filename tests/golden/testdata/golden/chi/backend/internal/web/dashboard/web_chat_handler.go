package dashboard

import (
	"github.com/bytedance/sonic"
	"github.com/go-chi/chi/v5"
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
func (h *WebChatHandler) GetChatPage(w http.ResponseWriter, r *http.Request) {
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

	renderContext := map[string]any{
		"title":    "Chat",
		"apiBase":  "/api/v1/chat",
		"basePath": "/dashboard/chat",
	}
	ctx := r.Context()
	_ = ctx
	store := h.Store
	user, err := store.AuthGetUserByID(r.Context(), userID)
	if err != nil {
		utilspkg.WebError(w, http.StatusInternalServerError, "internal_server_error")
		return
	}
	renderContext["user"] = user

	perms := rbacpkg.GetUserPermsForTemplate(role, userID, ctx, h.RBACService)
	permsJson, _ := sonic.Marshal(perms)
	renderContext["perms"] = string(permsJson)

	if token := utilspkg.CSRFToken(r, "csrf"); token != "" {
		renderContext["csrfToken"] = token
	}

	utilspkg.Render(w, "admin/chat/index", renderContext)
	return
}
