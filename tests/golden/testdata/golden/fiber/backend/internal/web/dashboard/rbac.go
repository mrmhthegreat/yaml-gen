package dashboard

import (
	"github.com/gofiber/fiber/v3"
	repopkg "sandbox/shared/repository"

	utilspkg "sandbox/backend/pkg/utils"
	rbacpkg "sandbox/shared/rbac"
)

// RBACHandler renders the RBAC management page.
type RBACHandler struct {
	Store *repopkg.Store // sqlc store, passed in by routes (like the API controllers)
	// kept so route registration can keep passing the service; this handler does not use it
	rbacService *rbacpkg.RBACService
}

// NewRBACHandler creates a new RBAC dashboard handler.
func NewRBACHandler(store *repopkg.Store, rbacService *rbacpkg.RBACService) *RBACHandler {
	return &RBACHandler{
		Store:       store,
		rbacService: rbacService,
	}
}

// ShowRBACManagement renders the RBAC management page.
// The page talks to the API controller at apiBase for everything it reads or changes.
func (h *RBACHandler) ShowRBACManagement(c fiber.Ctx) error {
	renderContext := fiber.Map{
		"title":           "RBAC Management",
		"apiBase":         "/api/rbac",
		"basePath":        "/dashboard/rbac",
		"manageRoles":     true,
		"manageOverrides": true,
	}

	if token := utilspkg.CSRFToken(c, "csrf"); token != "" {
		renderContext["csrfToken"] = token
	}

	return utilspkg.Render(c, "admin_rbac", renderContext)
}
