package dashboard

import (
	"database/sql"
	"errors"
	"github.com/gin-gonic/gin"
	"net/http"

	"github.com/bytedance/sonic"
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
func (h *PostHandler) CreatePostPage(c *gin.Context) {

	userID := utilspkg.Locals[string](c, "user_id")
	if userID == "" {
		c.Redirect(http.StatusFound, "/login")
		return
	}
	_ = userID
	ctx := c.Request.Context()
	_ = ctx

	role := utilspkg.Locals[string](c, "role")
	hasRole := role != ""
	_, _ = role, hasRole
	if !hasRole || role != "super_admin" {
		switch {
		case rbacpkg.HasPerm(role, userID, ctx, h.RBACService, "post.create"):
			// full access, no ownership scoping
		default:
			c.String(http.StatusForbidden, "Access denied")
			return
		}
	}

	if h.Store == nil {
		utilspkg.WebError(c, http.StatusInternalServerError, "db_connection_failed")
		return
	}

	renderContext := gin.H{}

	loginUser, err := h.Store.GetUser(ctx, db.GetUserParams{ID: userID})
	if err != nil {
		utilspkg.WebError(c, http.StatusInternalServerError, "internal_server_error")
		return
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

	utilspkg.Render(c, "dashboard/post/create", renderContext)
	return
}

// EditPostPage renders the edit post page.
func (h *PostHandler) EditPostPage(c *gin.Context) {

	userID := utilspkg.Locals[string](c, "user_id")
	if userID == "" {
		c.Redirect(http.StatusFound, "/login")
		return
	}
	_ = userID

	id := utilspkg.Param[int64](c, "id")
	if id <= 0 {
		c.String(http.StatusBadRequest, "Invalid id")
		return
	}
	ctx := c.Request.Context()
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
			c.String(http.StatusForbidden, "Access denied")
			return
		}
	}

	if h.Store == nil {
		utilspkg.WebError(c, http.StatusInternalServerError, "db_connection_failed")
		return
	}

	renderContext := gin.H{}

	post, err := h.Store.GetPost(ctx, db.GetPostParams{
		ID:      id,
		OwnerID: ownerIDPtr,
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			c.String(http.StatusNotFound, "Not found")
			return
		}
		utilspkg.WebError(c, http.StatusInternalServerError, "fetch_failed")
		return
	}

	loginUser, err := h.Store.GetUser(ctx, db.GetUserParams{ID: userID})
	if err != nil {
		utilspkg.WebError(c, http.StatusInternalServerError, "internal_server_error")
		return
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

	utilspkg.Render(c, "dashboard/post/edit", renderContext)
	return
}

// ShowPostPage renders the post detail page.
func (h *PostHandler) ShowPostPage(c *gin.Context) {

	userID := utilspkg.Locals[string](c, "user_id")
	if userID == "" {
		c.Redirect(http.StatusFound, "/login")
		return
	}
	_ = userID

	id := utilspkg.Param[int64](c, "id")
	if id <= 0 {
		c.String(http.StatusBadRequest, "Invalid id")
		return
	}
	ctx := c.Request.Context()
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
			c.String(http.StatusForbidden, "Access denied")
			return
		}
	}

	if h.Store == nil {
		utilspkg.WebError(c, http.StatusInternalServerError, "db_connection_failed")
		return
	}

	renderContext := gin.H{}

	post, err := h.Store.GetPost(ctx, db.GetPostParams{
		ID:      id,
		OwnerID: ownerIDPtr,
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			c.String(http.StatusNotFound, "Not found")
			return
		}
		utilspkg.WebError(c, http.StatusInternalServerError, "fetch_failed")
		return
	}

	loginUser, err := h.Store.GetUser(ctx, db.GetUserParams{ID: userID})
	if err != nil {
		utilspkg.WebError(c, http.StatusInternalServerError, "internal_server_error")
		return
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

	utilspkg.Render(c, "dashboard/post/show", renderContext)
	return
}

// ListPostsPage renders the post list page (rows are loaded from the API).
func (h *PostHandler) ListPostsPage(c *gin.Context) {

	userID := utilspkg.Locals[string](c, "user_id")
	if userID == "" {
		c.Redirect(http.StatusFound, "/login")
		return
	}
	_ = userID
	ctx := c.Request.Context()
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
			c.String(http.StatusForbidden, "Access denied")
			return
		}
	}

	if h.Store == nil {
		utilspkg.WebError(c, http.StatusInternalServerError, "db_connection_failed")
		return
	}

	renderContext := gin.H{}

	loginUser, err := h.Store.GetUser(ctx, db.GetUserParams{ID: userID})
	if err != nil {
		utilspkg.WebError(c, http.StatusInternalServerError, "internal_server_error")
		return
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

	utilspkg.Render(c, "dashboard/post/list", renderContext)
	return
}

// ============================================================================
// Custom Getter Pages
// ============================================================================
