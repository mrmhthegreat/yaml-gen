package dashboard

import (
	"github.com/bytedance/sonic"
	"github.com/gin-gonic/gin"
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
func (h *EmailHandler) GetInboxPage(c *gin.Context) {
	h.renderEmailsPage(c, "inbound")
	return
}

// GetSentPage renders the sent emails page.
func (h *EmailHandler) GetSentPage(c *gin.Context) {
	h.renderEmailsPage(c, "outbound")
	return
}

func (h *EmailHandler) renderEmailsPage(c *gin.Context, inboxType string) {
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
		"title":     "Emails",
		"inboxType": inboxType,
		"apiBase":   "/api/emails",
		"basePath":  "/dashboard/emails",
	}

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

	utilspkg.Render(c, "admin/emails/inbox", renderContext)
	return
}
