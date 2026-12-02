package dashboard

import (
	"github.com/go-chi/chi/v5"
	"net/http"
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
func (h *RBACHandler) ShowRBACManagement(w http.ResponseWriter, r *http.Request) {
	renderContext := map[string]any{
		"title":           "RBAC Management",
		"apiBase":         "/api/rbac",
		"basePath":        "/dashboard/rbac",
		"manageRoles":     true,
		"manageOverrides": true,
	}

	if token := utilspkg.CSRFToken(r, "csrf"); token != "" {
		renderContext["csrfToken"] = token
	}

	utilspkg.Render(w, "admin_rbac", renderContext)
	return
}
