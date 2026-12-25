package handlers

import (
	"database/sql"
	"errors"
	"github.com/go-chi/chi/v5"
	"net/http"
	rbacpkg "sandbox/shared/rbac"
	typespkg "sandbox/shared/types"
	"strings"

	dtopkg "sandbox/shared/dto"
	storagepkg "sandbox/shared/storage"

	errorspkg "sandbox/backend/pkg/errors"
	utilspkg "sandbox/backend/pkg/utils"
	db "sandbox/shared/db"
	repopkg "sandbox/shared/repository"
	resppkg "sandbox/shared/response"
) // UserController handles API requests for User.
// Store is the sqlc wrapper (*repository.Store), injected at construction
// time — no context lookup, no per-request DB pull.
type UserController struct {
	Store       *repopkg.Store
	RBACService *rbacpkg.RBACService
}

// NewUserController creates a new UserController.
// Pass the *repository.Store (sqlc wrapper) — the controller calls sqlc
// methods on it directly (h.Store.CreateUser(ctx, ...), etc.).
func NewUserController(
	store *repopkg.Store,
	rbacService *rbacpkg.RBACService,
) *UserController {
	return &UserController{
		Store:       store,
		RBACService: rbacService,
	}
}

// CreateUser creates a new user.
// @Summary Create user
// @Tags Users
// @Accept multipart/form-data
// @Produce json
// @Security Api_authAuth
// @Param avatar formData file false "Avatar file"
// @Param input formData dtopkg.CreateUserByAdminRequest true "User data"
// @Success 201 {object} object{data=resppkg.UserCreateResponse,categories=object}
// @Failure 400 {object} resppkg.ErrorResponse
// @Failure 401 {object} resppkg.ErrorResponse
// @Failure 500 {object} resppkg.ErrorResponse
// @Router /api/users [post]
func (h *UserController) CreateUser(w http.ResponseWriter, r *http.Request) {

	ctx := r.Context()
	_ = ctx

	var input dtopkg.CreateUserByAdminRequest
	if err := utilspkg.BindBody(r, &input); err != nil {
		errorspkg.SendError(w, http.StatusBadRequest, "invalid_input", err.Error())
		return
	}
	if err := input.Validate(); err != nil {
		errorspkg.SendError(w, http.StatusBadRequest, "validation_failed", err.Error())
		return
	}

	var avatarURL *string
	if fh, ferr := utilspkg.FormFile(r, "avatar"); ferr == nil {
		if fh.Size > int64(5*1024*1024) {
			errorspkg.SendError(w, http.StatusBadRequest, "file_too_large", "Avatar max 5MB")
			return
		}
		ct := fh.Header.Get("Content-Type")
		allowed := false
		if strings.HasPrefix(ct, "image/jpeg") {
			allowed = true
		}
		if strings.HasPrefix(ct, "image/png") {
			allowed = true
		}
		if strings.HasPrefix(ct, "image/webp") {
			allowed = true
		}
		if !allowed {
			errorspkg.SendError(w, http.StatusBadRequest, "invalid_file_type")
			return
		}
		saved, serr := storagepkg.SaveUploadedFile(fh, "uploads/posts")
		if serr != nil {
			errorspkg.SendError(w, http.StatusInternalServerError, "file_upload_failed")
			return
		}

		avatarURL = &saved
	}

	input.Avatar = avatarURL

	createdRow, err := h.Store.CreateUserByAdmin(ctx, input.Params())
	if err != nil {
		errorspkg.SendError(w, http.StatusInternalServerError, "create_failed", err.Error())
		return
	}

	// relations on this endpoint → RETURNING is just the PK; sqlc returns
	// int64 for single-column RETURNING, so createdRow IS the id.
	createdID := createdRow
	row, err := h.Store.GetUserForCreateWithPosts(ctx, db.GetUserForCreateWithPostsParams{
		ID: createdID,
	})
	if err != nil {
		errorspkg.SendError(w, http.StatusInternalServerError, "fetch_after_create_failed", err.Error())
		return
	}

	categoriesLimit := int32(10)
	categories, err := h.Store.ListCategory(ctx, db.ListCategoryParams{IncludeDeleted: false, SortBy: "name", SortDir: "asc", Lim: &categoriesLimit, Off: 0})
	if err != nil {
		errorspkg.SendError(w, http.StatusInternalServerError, "custom_data_categories_failed", err.Error())
		return
	}

	utilspkg.JSON(w, http.StatusCreated, map[string]any{
		"data":       resppkg.ToUserCreateResponse(row),
		"categories": categories,
	})
	return

}

// GetUserByID retrieves a user.
// @Summary Get user
// @Tags Users
// @Produce json
// @Security Api_authAuth
// @Param id path string true "id"
// @Success 200 {object} resppkg.UserGetResponse
// @Failure 400 {object} resppkg.ErrorResponse
// @Failure 404 {object} resppkg.ErrorResponse
// @Router /api/users/{id} [get]
func (h *UserController) GetUserByID(w http.ResponseWriter, r *http.Request) {

	id := utilspkg.Param[string](r, "id")
	if id == "" {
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
		case rbacpkg.HasPerm(role, userID, ctx, h.RBACService, "user.view"):
			// full access, no ownership scoping
		case rbacpkg.HasPerm(role, userID, ctx, h.RBACService, "user.view.own"):
			ownerIDPtr = &userID
		default:
			errorspkg.SendError(w, http.StatusForbidden, "access_denied")
			return
		}
	}

	// ownership is in the SQL WHERE clause → a non-owner's request comes
	// back as sql.ErrNoRows (404), not 403 — invisible at the query level.
	row, err := h.Store.GetUserDetailWithPosts(ctx, db.GetUserDetailWithPostsParams{
		ID:      id,
		OwnerID: ownerIDPtr,
	})

	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			errorspkg.SendError(w, http.StatusNotFound, "user_not_found")
			return
		}
		errorspkg.SendError(w, http.StatusInternalServerError, "fetch_failed", err.Error())
		return
	}

	utilspkg.JSON(w, http.StatusOK, resppkg.ToUserGetResponse(row))
	return

}

// ListUsers lists users.
// @Summary List users
// @Tags Users
// @Produce json
// @Security Api_authAuth
// @Param page query integer false "Page" default(1)
// @Param page_size query integer false "Page size" default(10)
// @Param email query string false "email"
// @Param username query string false "username"
// @Param role query string false "role"
// @Param verified query boolean false "verified"
// @Param is_active query boolean false "is_active"
// @Param search query string false "search"
// @Success 200 {object} object{data=[]resppkg.UserListItem,has_more=bool,page=int,page_size=int}
// @Failure 400 {object} resppkg.ErrorResponse
// @Router /api/users [get]
func (h *UserController) ListUsers(w http.ResponseWriter, r *http.Request) {

	ctx := r.Context()
	_ = ctx

	var userID string // unreachable: middleware provides no user_id
	role := utilspkg.Locals[string](r, "role")
	hasRole := role != ""
	if !hasRole || role != "super_admin" {
		switch {
		case rbacpkg.HasPerm(role, userID, ctx, h.RBACService, "user.list"):
			// full access, no ownership scoping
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
	params := db.ListUserSummaryParams{
		IncludeDeleted: false,
		Lim:            &pageSize32,
		Off:            int32((page - 1) * pageSize),
		SortBy:         utilspkg.Query[string](r, "sort_by", "created_at"),
		SortDir:        utilspkg.Query[string](r, "sort_order", "desc"),
	}
	{
		s := utilspkg.Query[string](r, "email", "")
		if s != "" {
			params.Email = &s
		}
	}
	{
		s := utilspkg.Query[string](r, "username", "")
		if s != "" {
			params.Username = &s
		}
	}
	{
		s := utilspkg.Query[string](r, "role", "")
		if s != "" {
			params.Role = &s
		}
	}
	{
		s := utilspkg.Query[string](r, "verified", "")
		if s != "" {
			b := s == "true"
			params.Verified = &b
		}
	}
	{
		s := utilspkg.Query[string](r, "is_active", "")
		if s != "" {
			b := s == "true"
			params.IsActive = &b
		}
	}
	{
		s := utilspkg.Query[string](r, "search", "")
		if s != "" {
			params.Search = &s
		}
	}
	results, err := h.Store.ListUserSummary(ctx, params)
	if err != nil {
		errorspkg.SendError(w, http.StatusInternalServerError, "fetch_failed", err.Error())
		return
	}

	categoriesLimit := int32(10)
	categories, err := h.Store.ListCategory(ctx, db.ListCategoryParams{IncludeDeleted: false, SortBy: "name", SortDir: "asc", Lim: &categoriesLimit, Off: 0})
	if err != nil {
		errorspkg.SendError(w, http.StatusInternalServerError, "custom_data_categories_failed", err.Error())
		return
	}

	items := resppkg.ToUserListItemListItems(results)

	// has_more heuristic: a full page MIGHT mean more rows follow. This
	// avoids an extra Count<User> DB call per list request; add
	// one here if you need the exact total.
	hasMore := len(results) == pageSize

	utilspkg.JSON(w, http.StatusOK, map[string]any{
		"data":       items,
		"has_more":   hasMore,
		"page":       page,
		"page_size":  pageSize,
		"categories": categories,
	})
	return
}

// UpdateUser updates a user.
// @Summary Update user
// @Tags Users
// @Accept json
// @Produce json
// @Security Api_authAuth
// @Param id path string true "id"
// @Param input body dtopkg.AdminUpdateUserRequest false "Update data"
// @Success 200 {object} resppkg.UserUpdateResponse
// @Failure 400 {object} resppkg.ErrorResponse
// @Failure 403 {object} resppkg.ErrorResponse
// @Failure 404 {object} resppkg.ErrorResponse
// @Router /api/users/{id} [patch]
func (h *UserController) UpdateUser(w http.ResponseWriter, r *http.Request) {

	id := utilspkg.Param[string](r, "id")
	if id == "" {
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
		case rbacpkg.HasPerm(role, userID, ctx, h.RBACService, "user.edit"):
			// full access, no ownership scoping
		case rbacpkg.HasPerm(role, userID, ctx, h.RBACService, "user.edit.own"):
			ownerIDPtr = &userID
		default:
			errorspkg.SendError(w, http.StatusForbidden, "access_denied")
			return
		}
	}

	var input dtopkg.AdminUpdateUserRequest
	if err := utilspkg.BindBody(r, &input); err != nil {
		errorspkg.SendError(w, http.StatusBadRequest, "invalid_input", err.Error())
		return
	}
	if err := input.Validate(); err != nil {
		errorspkg.SendError(w, http.StatusBadRequest, "validation_failed", err.Error())
		return
	}

	// the DTO IS the params struct: set the id (+ owner narg) and hand it
	// to the UPDATE query. COALESCE keeps nil fields at their old values.
	input.ID = id
	input.OwnerID = ownerIDPtr

	updatedRow, err := h.Store.AdminUpdateUser(ctx, input.Params())
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			errorspkg.SendError(w, http.StatusNotFound, "user_not_found")
			return
		}
		errorspkg.SendError(w, http.StatusInternalServerError, "update_failed", err.Error())
		return
	}

	row := updatedRow

	utilspkg.JSON(w, http.StatusOK, resppkg.ToUserUpdateResponse(row))
	return

}

// DeleteUser deletes a user.
// @Summary Delete user
// @Tags Users
// @Security Api_authAuth
// @Param id path string true "id"
// @Success 200 {object} resppkg.SuccessResponse
// @Failure 400 {object} resppkg.ErrorResponse
// @Failure 403 {object} resppkg.ErrorResponse
// @Failure 404 {object} resppkg.ErrorResponse
// @Router /api/users/{id} [delete]
func (h *UserController) DeleteUser(w http.ResponseWriter, r *http.Request) {

	id := utilspkg.Param[string](r, "id")
	if id == "" {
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
		case rbacpkg.HasPerm(role, userID, ctx, h.RBACService, "user.delete"):
			// full access, no ownership scoping
		case rbacpkg.HasPerm(role, userID, ctx, h.RBACService, "user.delete.own"):
			ownerIDPtr = &userID
		default:
			errorspkg.SendError(w, http.StatusForbidden, "access_denied")
			return
		}
	}

	rowsAffected, err := h.Store.DeleteUser(ctx, db.DeleteUserParams{
		ID:      id,
		OwnerID: ownerIDPtr,
	})

	if err != nil {
		errorspkg.SendError(w, http.StatusInternalServerError, "delete_failed", err.Error())
		return
	}
	if rowsAffected == 0 {
		errorspkg.SendError(w, http.StatusNotFound, "user_not_found")
		return
	}

	utilspkg.JSON(w, http.StatusOK, resppkg.SuccessResponse{Message: "User deleted"})
	return
}

// BatchDeleteUser batch-deletes users.
// @Summary Batch delete users
// @Tags Users
// @Security Api_authAuth
// @Param input body object true "IDs to delete"
// @Success 200 {object} resppkg.SuccessResponse
// @Failure 400 {object} resppkg.ErrorResponse
// @Router /api/users/batch [delete]
func (h *UserController) BatchDeleteUser(w http.ResponseWriter, r *http.Request) {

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
		case rbacpkg.HasPerm(role, userID, ctx, h.RBACService, "user.delete"):
			// full access, no ownership scoping
		case rbacpkg.HasPerm(role, userID, ctx, h.RBACService, "user.delete.own"):
			ownerIDPtr = &userID
		default:
			errorspkg.SendError(w, http.StatusForbidden, "access_denied")
			return
		}
	}

	var req struct {
		IDs []string `json:"ids"`
	}
	if err := utilspkg.BindBody(r, &req); err != nil || len(req.IDs) == 0 {
		errorspkg.SendError(w, http.StatusBadRequest, "invalid_input", "ids required")
		return
	}
	if len(req.IDs) > 500 {
		errorspkg.SendError(w, http.StatusBadRequest, "too_many_ids", "at most 500 ids per request")
		return
	}

	ids := make([]string, 0, len(req.IDs))
	for _, s := range req.IDs {
		if s != "" {
			ids = append(ids, s)
		}
	}

	if len(ids) == 0 {
		errorspkg.SendError(w, http.StatusBadRequest, "invalid_ids")
		return
	}

	owner := ownerIDPtr

	rowsAffected, err := h.Store.DeleteMultipleUser(ctx, db.DeleteMultipleUserParams{
		Ids:     ids,
		OwnerID: owner,
	})
	if err != nil {
		errorspkg.SendError(w, http.StatusInternalServerError, "batch_delete_failed", err.Error())
		return
	}
	_ = rowsAffected

	utilspkg.JSON(w, http.StatusOK, resppkg.SuccessResponse{Message: "Batch delete successful"})
	return
}

// GetByEmail — custom getter GetByEmail: Get user by email with posts.
// @Summary GetByEmail
// @Tags Users
// @Produce json
// @Security Api_authAuth
// @Param email path string true "email"
// @Success 200 {object} resppkg.GetByEmailResponse
// @Failure 400 {object} resppkg.ErrorResponse
// @Router /api/users/by-email/{email} [get]
func (h *UserController) GetByEmail(w http.ResponseWriter, r *http.Request) {

	email := utilspkg.Param[string](r, "email")
	if email == "" {
		errorspkg.SendError(w, http.StatusBadRequest, "invalid_email")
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
		case rbacpkg.HasPerm(role, userID, ctx, h.RBACService, "user.view"):
			// full access, no ownership scoping
		case rbacpkg.HasPerm(role, userID, ctx, h.RBACService, "user.view.own"):
			ownerIDPtr = &userID
		default:
			errorspkg.SendError(w, http.StatusForbidden, "access_denied")
			return
		}
	}
	// ownership is in the SQL WHERE clause → a non-owner gets 404.
	row, err := h.Store.GetUserGetByEmailWithPosts(ctx, db.GetUserGetByEmailWithPostsParams{
		Email:   email,
		OwnerID: ownerIDPtr,
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			errorspkg.SendError(w, http.StatusNotFound, "user_not_found")
			return
		}
		errorspkg.SendError(w, http.StatusInternalServerError, "fetch_failed", err.Error())
		return
	}

	utilspkg.JSON(w, http.StatusOK, resppkg.ToGetByEmailResponse(row))
	return
}

// GetByUsername — custom getter GetByUsername.
// @Summary GetByUsername
// @Tags Users
// @Produce json
// @Security Api_authAuth
// @Param username path string true "username"
// @Success 200 {object} resppkg.GetByUsernameResponse
// @Failure 400 {object} resppkg.ErrorResponse
// @Router /api/users/by-username/{username} [get]
func (h *UserController) GetByUsername(w http.ResponseWriter, r *http.Request) {

	username := utilspkg.Param[string](r, "username")
	if username == "" {
		errorspkg.SendError(w, http.StatusBadRequest, "invalid_username")
		return
	}
	ctx := r.Context()
	_ = ctx

	// ownership is in the SQL WHERE clause → a non-owner gets 404.
	row, err := h.Store.GetUserGetByUsername(ctx, db.GetUserGetByUsernameParams{
		Username: username,
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			errorspkg.SendError(w, http.StatusNotFound, "user_not_found")
			return
		}
		errorspkg.SendError(w, http.StatusInternalServerError, "fetch_failed", err.Error())
		return
	}

	utilspkg.JSON(w, http.StatusOK, resppkg.ToGetByUsernameResponse(row))
	return
}

// GetActiveAuthors — custom getter GetActiveAuthors: Get active authors with pagination.
// @Summary GetActiveAuthors
// @Tags Users
// @Produce json
// @Security Api_authAuth
// @Param page query integer false "Page" default(1)
// @Param page_size query integer false "Page size" default(10)
// @Param role query string false "role"
// @Param verified query boolean false "verified"
// @Param search query string false "search"
// @Success 200 {object} object{data=[]resppkg.GetActiveAuthorsResponse,has_more=bool,page=int,page_size=int}
// @Failure 400 {object} resppkg.ErrorResponse
// @Router /api/users/authors [get]
func (h *UserController) GetActiveAuthors(w http.ResponseWriter, r *http.Request) {

	ctx := r.Context()
	_ = ctx

	var userID string // unreachable: middleware provides no user_id
	role := utilspkg.Locals[string](r, "role")
	hasRole := role != ""
	if !hasRole || role != "super_admin" {
		switch {
		case rbacpkg.HasPerm(role, userID, ctx, h.RBACService, "user.view.all"):
			// full access, no ownership scoping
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

	var roleVal *string
	if s := utilspkg.Query[string](r, "role", "author"); s != "" {
		if !typespkg.UserRole(s).IsValid() {
			errorspkg.SendError(w, http.StatusBadRequest, "invalid_role")
			return
		}
		roleVal = &s
	}
	var verifiedVal *bool
	if s := utilspkg.Query[string](r, "verified", ""); s != "" {
		b := s == "true"
		verifiedVal = &b
	}
	var searchVal *string
	if s := utilspkg.Query[string](r, "search", ""); s != "" {
		searchVal = &s
	}

	pageSize32 := int32(pageSize)
	params := db.ListUserGetActiveAuthorsParams{
		IncludeDeleted: false,
		Lim:            &pageSize32,
		Off:            int32((page - 1) * pageSize),
		Role:           roleVal,
		Verified:       verifiedVal,
		Search:         searchVal,
		SortBy:         utilspkg.Query[string](r, "sort_by", "post_count"),
		SortDir:        utilspkg.Query[string](r, "sort_order", "desc"),
	}
	results, err := h.Store.ListUserGetActiveAuthors(ctx, params)
	if err != nil {
		errorspkg.SendError(w, http.StatusInternalServerError, "fetch_failed", err.Error())
		return
	}

	items := resppkg.ToGetActiveAuthorsResponseList(results)
	// has_more heuristic: a full page MIGHT mean more rows follow.
	hasMore := len(results) == pageSize

	utilspkg.JSON(w, http.StatusOK, map[string]any{
		"data":      items,
		"has_more":  hasMore,
		"page":      page,
		"page_size": pageSize,
	})
	return
}
