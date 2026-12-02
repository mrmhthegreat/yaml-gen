package dashboard

import (
	"github.com/bytedance/sonic"
	"github.com/go-chi/chi/v5"
	"net/http"
	utilspkg "sandbox/backend/pkg/utils"
	rbacpkg "sandbox/shared/rbac"
	repopkg "sandbox/shared/repository"
)

// Direction / Status constants
const (
	DirectionInbound  = "inbound"
	DirectionOutbound = "outbound"
	StatusUnread      = "unread"
	StatusRead        = "read"
)

// EmailHandler renders the email dashboard pages.
type EmailHandler struct {
	Store       *repopkg.Store // sqlc store, passed in by routes (like the API controllers)
	RBACService *rbacpkg.RBACService
}

// NewEmailHandler creates a new EmailHandler.
func NewEmailHandler(store *repopkg.Store, rbacService *rbacpkg.RBACService) *EmailHandler {
	return &EmailHandler{
		Store:       store,
		RBACService: rbacService,
	}
}

// GetInboxPage renders the inbox page.
func (h *EmailHandler) GetInboxPage(w http.ResponseWriter, r *http.Request) {
	h.renderEmailsPage(w, r, "inbound")
	return
}

// GetSentPage renders the sent emails page.
func (h *EmailHandler) GetSentPage(w http.ResponseWriter, r *http.Request) {
	h.renderEmailsPage(w, r, "outbound")
	return
}

func (h *EmailHandler) renderEmailsPage(w http.ResponseWriter, r *http.Request, inboxType string) {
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
		"title":     "Emails",
		"inboxType": inboxType,
		"apiBase":   "/api/emails",
		"basePath":  "/dashboard/emails",
	}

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

	utilspkg.Render(w, "admin/emails/inbox", renderContext)
	return
}
