package dashboard

import (
	"github.com/bytedance/sonic"
	"github.com/gofiber/fiber/v3"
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
func (h *EmailHandler) GetInboxPage(c fiber.Ctx) error {
	return h.renderEmailsPage(c, "inbound")
}

// GetSentPage renders the sent emails page.
func (h *EmailHandler) GetSentPage(c fiber.Ctx) error {
	return h.renderEmailsPage(c, "outbound")
}

func (h *EmailHandler) renderEmailsPage(c fiber.Ctx, inboxType string) error {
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
		"title":     "Emails",
		"inboxType": inboxType,
		"apiBase":   "/api/emails",
		"basePath":  "/dashboard/emails",
	}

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

	return utilspkg.Render(c, "admin/emails/inbox", renderContext)
}
