package dashboard

import (
	"database/sql"
	"errors"

	"github.com/bytedance/sonic"
	"github.com/gofiber/fiber/v3"
	utilspkg "sandbox/backend/pkg/utils"
	db "sandbox/shared/db"
	rbacpkg "sandbox/shared/rbac"

	repopkg "sandbox/shared/repository"
)

// PostHandler renders the dashboard pages for Post.
// Writes (create / update / delete) are done by the page's JS against /_data/dashboard/posts.
type PostHandler struct {
	Store       *repopkg.Store
	RBACService *rbacpkg.RBACService
}

// NewPostHandler creates a new PostHandler.
// Pass the *repository.Store (sqlc wrapper) and, when RBAC is on, the
// shared *rbacpkg.RBACService.
func NewPostHandler(
	store *repopkg.Store,
	rbacService *rbacpkg.RBACService,
) *PostHandler {
	return &PostHandler{
		Store:       store,
		RBACService: rbacService,
	}
}

// ============================================================================
// Pages
// ============================================================================

// CreatePostPage renders the create post page.
func (h *PostHandler) CreatePostPage(c fiber.Ctx) error {

	userID := utilspkg.Locals[string](c, "user_id")
	if userID == "" {
		return c.Redirect().To("/login")
	}
	_ = userID
	ctx := c.Context()
	_ = ctx

	role := utilspkg.Locals[string](c, "role")
	hasRole := role != ""
	_, _ = role, hasRole
	if !hasRole || role != "super_admin" {
		switch {
		case rbacpkg.HasPerm(role, userID, ctx, h.RBACService, "post.create"):
			// full access, no ownership scoping
		default:
			return c.Status(fiber.StatusForbidden).SendString("Access denied")
		}
	}

	if h.Store == nil {
		return utilspkg.WebError(c, fiber.StatusInternalServerError, "db_connection_failed")
	}

	renderContext := fiber.Map{}

	loginUser, err := h.Store.GetUser(ctx, db.GetUserParams{ID: userID})
	if err != nil {
		return utilspkg.WebError(c, fiber.StatusInternalServerError, "internal_server_error")
	}
	renderContext["loginUser"] = loginUser

	if token, ok := utilspkg.LocalsAny(c, "csrf").(string); ok {
		renderContext["csrfToken"] = token
	}
	perms := rbacpkg.GetUserPermsForTemplate(role, userID, ctx, h.RBACService)
	permsJSON, _ := sonic.Marshal(perms)
	renderContext["perms"] = string(permsJSON)
	renderContext["apiBase"] = "/_data/dashboard/posts"
	renderContext["basePath"] = "/dashboard/posts"

	return utilspkg.Render(c, "dashboard/post/create", renderContext)
}

// EditPostPage renders the edit post page.
func (h *PostHandler) EditPostPage(c fiber.Ctx) error {

	userID := utilspkg.Locals[string](c, "user_id")
	if userID == "" {
		return c.Redirect().To("/login")
	}
	_ = userID

	id := utilspkg.Param[int64](c, "id")
	if id <= 0 {
		return c.Status(fiber.StatusBadRequest).SendString("Invalid id")
	}
	ctx := c.Context()
	_ = ctx

	role := utilspkg.Locals[string](c, "role")
	hasRole := role != ""
	_, _ = role, hasRole
	var ownerIDPtr *string
	_ = ownerIDPtr
	if !hasRole || role != "super_admin" {
		switch {
		case rbacpkg.HasPerm(role, userID, ctx, h.RBACService, "post.edit"):
			// full access, no ownership scoping
		case rbacpkg.HasPerm(role, userID, ctx, h.RBACService, "post.edit.own"):
			ownerIDPtr = &userID
		default:
			return c.Status(fiber.StatusForbidden).SendString("Access denied")
		}
	}

	if h.Store == nil {
		return utilspkg.WebError(c, fiber.StatusInternalServerError, "db_connection_failed")
	}

	renderContext := fiber.Map{}

	post, err := h.Store.GetPost(ctx, db.GetPostParams{
		ID:      id,
		OwnerID: ownerIDPtr,
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return c.Status(fiber.StatusNotFound).SendString("Not found")
		}
		return utilspkg.WebError(c, fiber.StatusInternalServerError, "fetch_failed")
	}

	loginUser, err := h.Store.GetUser(ctx, db.GetUserParams{ID: userID})
	if err != nil {
		return utilspkg.WebError(c, fiber.StatusInternalServerError, "internal_server_error")
	}
	renderContext["loginUser"] = loginUser
	renderContext["post"] = post

	if token, ok := utilspkg.LocalsAny(c, "csrf").(string); ok {
		renderContext["csrfToken"] = token
	}
	perms := rbacpkg.GetUserPermsForTemplate(role, userID, ctx, h.RBACService)
	permsJSON, _ := sonic.Marshal(perms)
	renderContext["perms"] = string(permsJSON)
	renderContext["apiBase"] = "/_data/dashboard/posts"
	renderContext["basePath"] = "/dashboard/posts"

	return utilspkg.Render(c, "dashboard/post/edit", renderContext)
}

// ShowPostPage renders the post detail page.
func (h *PostHandler) ShowPostPage(c fiber.Ctx) error {

	userID := utilspkg.Locals[string](c, "user_id")
	if userID == "" {
		return c.Redirect().To("/login")
	}
	_ = userID

	id := utilspkg.Param[int64](c, "id")
	if id <= 0 {
		return c.Status(fiber.StatusBadRequest).SendString("Invalid id")
	}
	ctx := c.Context()
	_ = ctx

	role := utilspkg.Locals[string](c, "role")
	hasRole := role != ""
	_, _ = role, hasRole
	var ownerIDPtr *string
	_ = ownerIDPtr
	if !hasRole || role != "super_admin" {
		switch {
		case rbacpkg.HasPerm(role, userID, ctx, h.RBACService, "post.view"):
			// full access, no ownership scoping
		case rbacpkg.HasPerm(role, userID, ctx, h.RBACService, "post.view.own"):
			ownerIDPtr = &userID
		default:
			return c.Status(fiber.StatusForbidden).SendString("Access denied")
		}
	}

	if h.Store == nil {
		return utilspkg.WebError(c, fiber.StatusInternalServerError, "db_connection_failed")
	}

	renderContext := fiber.Map{}

	post, err := h.Store.GetPost(ctx, db.GetPostParams{
		ID:      id,
		OwnerID: ownerIDPtr,
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return c.Status(fiber.StatusNotFound).SendString("Not found")
		}
		return utilspkg.WebError(c, fiber.StatusInternalServerError, "fetch_failed")
	}

	loginUser, err := h.Store.GetUser(ctx, db.GetUserParams{ID: userID})
	if err != nil {
		return utilspkg.WebError(c, fiber.StatusInternalServerError, "internal_server_error")
	}
	renderContext["loginUser"] = loginUser
	renderContext["post"] = post

	if token, ok := utilspkg.LocalsAny(c, "csrf").(string); ok {
		renderContext["csrfToken"] = token
	}
	perms := rbacpkg.GetUserPermsForTemplate(role, userID, ctx, h.RBACService)
	permsJSON, _ := sonic.Marshal(perms)
	renderContext["perms"] = string(permsJSON)
	renderContext["apiBase"] = "/_data/dashboard/posts"
	renderContext["basePath"] = "/dashboard/posts"

	return utilspkg.Render(c, "dashboard/post/show", renderContext)
}

// ListPostsPage renders the post list page (rows are loaded from the API).
func (h *PostHandler) ListPostsPage(c fiber.Ctx) error {

	userID := utilspkg.Locals[string](c, "user_id")
	if userID == "" {
		return c.Redirect().To("/login")
	}
	_ = userID
	ctx := c.Context()
	_ = ctx

	role := utilspkg.Locals[string](c, "role")
	hasRole := role != ""
	_, _ = role, hasRole
	var ownerIDPtr *string
	_ = ownerIDPtr
	if !hasRole || role != "super_admin" {
		switch {
		case rbacpkg.HasPerm(role, userID, ctx, h.RBACService, "post.list"):
			// full access, no ownership scoping
		case rbacpkg.HasPerm(role, userID, ctx, h.RBACService, "post.view.own"):
			ownerIDPtr = &userID
		default:
			return c.Status(fiber.StatusForbidden).SendString("Access denied")
		}
	}

	if h.Store == nil {
		return utilspkg.WebError(c, fiber.StatusInternalServerError, "db_connection_failed")
	}

	renderContext := fiber.Map{}

	loginUser, err := h.Store.GetUser(ctx, db.GetUserParams{ID: userID})
	if err != nil {
		return utilspkg.WebError(c, fiber.StatusInternalServerError, "internal_server_error")
	}
	renderContext["loginUser"] = loginUser

	if token, ok := utilspkg.LocalsAny(c, "csrf").(string); ok {
		renderContext["csrfToken"] = token
	}
	perms := rbacpkg.GetUserPermsForTemplate(role, userID, ctx, h.RBACService)
	permsJSON, _ := sonic.Marshal(perms)
	renderContext["perms"] = string(permsJSON)
	renderContext["apiBase"] = "/_data/dashboard/posts"
	renderContext["basePath"] = "/dashboard/posts"

	return utilspkg.Render(c, "dashboard/post/list", renderContext)
}

// ============================================================================
// Custom Getter Pages
// ============================================================================
