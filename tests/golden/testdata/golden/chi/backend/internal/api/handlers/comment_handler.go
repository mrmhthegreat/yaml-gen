package handlers

import (
	"database/sql"
	"errors"
	"github.com/go-chi/chi/v5"
	"net/http"
	rbacpkg "sandbox/shared/rbac"
	"strconv"
	"time"

	errorspkg "sandbox/backend/pkg/errors"
	utilspkg "sandbox/backend/pkg/utils"
	db "sandbox/shared/db"
	repopkg "sandbox/shared/repository"
	resppkg "sandbox/shared/response"
) // CommentController handles API requests for Comment.
// Store is the sqlc wrapper (*repository.Store), injected at construction
// time — no context lookup, no per-request DB pull.
type CommentController struct {
	Store       *repopkg.Store
	RBACService *rbacpkg.RBACService
}

// NewCommentController creates a new CommentController.
// Pass the *repository.Store (sqlc wrapper) — the controller calls sqlc
// methods on it directly (h.Store.CreateComment(ctx, ...), etc.).
func NewCommentController(
	store *repopkg.Store,
	rbacService *rbacpkg.RBACService,
) *CommentController {
	return &CommentController{
		Store:       store,
		RBACService: rbacService,
	}
}

// GetCommentByID retrieves a comment.
// @Summary Get comment
// @Tags Comment
// @Produce json
// @Security Api_authAuth
// @Param id path integer true "id"
// @Success 200 {object} resppkg.CommentGetResponse
// @Failure 400 {object} resppkg.ErrorResponse
// @Failure 404 {object} resppkg.ErrorResponse
// @Router /api/comments/{id} [get]
func (h *CommentController) GetCommentByID(w http.ResponseWriter, r *http.Request) {

	id := utilspkg.Param[int64](r, "id")
	if id <= 0 {
		errorspkg.SendError(w, http.StatusBadRequest, "invalid_id")
		return
	}
	ctx := r.Context()
	_ = ctx

	userID := utilspkg.Locals[string](r, "user_id")
	if userID == "" {
		errorspkg.SendError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	_ = userID

	role := utilspkg.Locals[string](r, "role")
	hasRole := role != ""
	var ownerIDPtr *string
	if !hasRole || role != "super_admin" {
		switch {
		case rbacpkg.HasPerm(role, userID, ctx, h.RBACService, "comment.view"):
			// full access, no ownership scoping
		case rbacpkg.HasPerm(role, userID, ctx, h.RBACService, "comment.view.own"):
			ownerIDPtr = &userID
		default:
			errorspkg.SendError(w, http.StatusForbidden, "access_denied")
			return
		}
	}

	// ownership is in the SQL WHERE clause → a non-owner's request comes
	// back as sql.ErrNoRows (404), not 403 — invisible at the query level.
	row, err := h.Store.GetCommentDetail(ctx, db.GetCommentDetailParams{
		ID:      id,
		OwnerID: ownerIDPtr,
	})

	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			errorspkg.SendError(w, http.StatusNotFound, "comment_not_found")
			return
		}
		errorspkg.SendError(w, http.StatusInternalServerError, "fetch_failed", err.Error())
		return
	}

	utilspkg.JSON(w, http.StatusOK, resppkg.ToCommentGetResponse(row))
	return

}

// ListComments lists comments.
// @Summary List comments
// @Tags Comment
// @Produce json
// @Security Api_authAuth
// @Param page query integer false "Page" default(1)
// @Param page_size query integer false "Page size" default(10)
// @Param post_id query integer false "post_id"
// @Param user_id query integer false "user_id"
// @Param status query string false "status"
// @Param parent_id query integer false "parent_id"
// @Success 200 {object} object{data=[]resppkg.CommentListItem,has_more=bool,page=int,page_size=int}
// @Failure 400 {object} resppkg.ErrorResponse
// @Router /api/comments [get]
func (h *CommentController) ListComments(w http.ResponseWriter, r *http.Request) {

	userID := utilspkg.Locals[string](r, "user_id")
	if userID == "" {
		errorspkg.SendError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	_ = userID
	ctx := r.Context()
	_ = ctx

	role := utilspkg.Locals[string](r, "role")
	hasRole := role != ""
	var ownerIDPtr *string
	if !hasRole || role != "super_admin" {
		switch {
		case rbacpkg.HasPerm(role, userID, ctx, h.RBACService, "comment.list"):
			// full access, no ownership scoping
		case rbacpkg.HasPerm(role, userID, ctx, h.RBACService, "comment.list.own"):
			ownerIDPtr = &userID
		default:
			errorspkg.SendError(w, http.StatusForbidden, "access_denied")
			return
		}
	}

	page := utilspkg.Query[int](r, "page", 1)
	pageSize := utilspkg.Query[int](r, "page_size", 10)
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 10
	}

	pageSize32 := int32(pageSize)
	params := db.ListCommentSummaryParams{
		IncludeDeleted: false,
		OwnerID:        ownerIDPtr,
		Lim:            &pageSize32,
		Off:            int32((page - 1) * pageSize),
		SortBy:         utilspkg.Query[string](r, "sort_by", "created_at"),
		SortDir:        utilspkg.Query[string](r, "sort_order", "desc"),
	}
	{
		s := utilspkg.Query[string](r, "post_id", "")
		if s != "" {
			if v, err := strconv.ParseInt(s, 10, 64); err == nil {
				params.PostID = &v
			}
		}
	}
	{
		s := utilspkg.Query[string](r, "user_id", "")
		if s != "" {
			params.UserID = &s
		}
	}
	{
		s := utilspkg.Query[string](r, "status", "")
		if s != "" {
			params.Status = &s
		}
	}
	{
		s := utilspkg.Query[string](r, "parent_id", "")
		if s != "" {
			if v, err := strconv.ParseInt(s, 10, 64); err == nil {
				params.ParentID = &v
			}
		}
	}
	{
		s := utilspkg.Query[string](r, "created_from", "")
		if s != "" {
			if t, err := time.Parse(time.RFC3339, s); err == nil {
				params.CreatedFrom = &t
			}
		}
	}
	{
		s := utilspkg.Query[string](r, "created_to", "")
		if s != "" {
			if t, err := time.Parse(time.RFC3339, s); err == nil {
				params.CreatedTo = &t
			}
		}
	}
	results, err := h.Store.ListCommentSummary(ctx, params)
	if err != nil {
		errorspkg.SendError(w, http.StatusInternalServerError, "fetch_failed", err.Error())
		return
	}

	items := resppkg.ToCommentListItemListItems(results)

	// has_more heuristic: a full page MIGHT mean more rows follow. This
	// avoids an extra Count<Comment> DB call per list request; add
	// one here if you need the exact total.
	hasMore := len(results) == pageSize

	utilspkg.JSON(w, http.StatusOK, map[string]any{
		"data":      items,
		"has_more":  hasMore,
		"page":      page,
		"page_size": pageSize,
	})
	return
}

// DeleteComment deletes a comment.
// @Summary Delete comment
// @Tags Comment
// @Security Api_authAuth
// @Param id path integer true "id"
// @Success 200 {object} resppkg.SuccessResponse
// @Failure 400 {object} resppkg.ErrorResponse
// @Failure 403 {object} resppkg.ErrorResponse
// @Failure 404 {object} resppkg.ErrorResponse
// @Router /api/comments/{id} [delete]
func (h *CommentController) DeleteComment(w http.ResponseWriter, r *http.Request) {

	id := utilspkg.Param[int64](r, "id")
	if id <= 0 {
		errorspkg.SendError(w, http.StatusBadRequest, "invalid_id")
		return
	}
	ctx := r.Context()
	_ = ctx

	userID := utilspkg.Locals[string](r, "user_id")
	if userID == "" {
		errorspkg.SendError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	_ = userID

	role := utilspkg.Locals[string](r, "role")
	hasRole := role != ""
	var ownerIDPtr *string
	if !hasRole || role != "super_admin" {
		switch {
		case rbacpkg.HasPerm(role, userID, ctx, h.RBACService, "comment.delete"):
			// full access, no ownership scoping
		case rbacpkg.HasPerm(role, userID, ctx, h.RBACService, "comment.delete.own"):
			ownerIDPtr = &userID
		default:
			errorspkg.SendError(w, http.StatusForbidden, "access_denied")
			return
		}
	}

	rowsAffected, err := h.Store.DeleteComment(ctx, db.DeleteCommentParams{
		ID:      id,
		OwnerID: ownerIDPtr,
	})

	if err != nil {
		errorspkg.SendError(w, http.StatusInternalServerError, "delete_failed", err.Error())
		return
	}
	if rowsAffected == 0 {
		errorspkg.SendError(w, http.StatusNotFound, "comment_not_found")
		return
	}

	utilspkg.JSON(w, http.StatusOK, resppkg.SuccessResponse{Message: "Comment deleted"})
	return
}
