package handlers

import (
	"database/sql"
	"errors"
	rbacpkg "sandbox/shared/rbac"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"

	dtopkg "sandbox/shared/dto"
	storagepkg "sandbox/shared/storage"

	errorspkg "sandbox/backend/pkg/errors"
	utilspkg "sandbox/backend/pkg/utils"
	db "sandbox/shared/db"
	repopkg "sandbox/shared/repository"
	resppkg "sandbox/shared/response"
) // PostController handles API requests for Post.
// Store is the sqlc wrapper (*repository.Store), injected at construction
// time — no context lookup, no per-request DB pull.
type PostController struct {
	Store       *repopkg.Store
	RBACService *rbacpkg.RBACService
}

// NewPostController creates a new PostController.
// Pass the *repository.Store (sqlc wrapper) — the controller calls sqlc
// methods on it directly (h.Store.CreatePost(ctx, ...), etc.).
func NewPostController(
	store *repopkg.Store,
	rbacService *rbacpkg.RBACService,
) *PostController {
	return &PostController{
		Store:       store,
		RBACService: rbacService,
	}
}

// CreatePost creates a new post.
// @Summary Create post
// @Tags Posts
// @Accept multipart/form-data
// @Produce json
// @Security Api_authAuth
// @Param featured_image formData file false "FeaturedImage file"
// @Param input formData dtopkg.CreatePostRequest true "Post data"
// @Success 201 {object} object{data=resppkg.PostCreateResponse,categories=object}
// @Failure 400 {object} resppkg.ErrorResponse
// @Failure 401 {object} resppkg.ErrorResponse
// @Failure 500 {object} resppkg.ErrorResponse
// @Router /api/posts [post]
func (h *PostController) CreatePost(c fiber.Ctx) error {

	userID := utilspkg.Locals[string](c, "user_id")
	if userID == "" {
		return errorspkg.SendError(c, fiber.StatusUnauthorized, "unauthorized")
	}
	_ = userID
	ctx := c.Context()
	_ = ctx

	role := utilspkg.Locals[string](c, "role")
	hasRole := role != ""
	if !hasRole || role != "super_admin" {
		switch {
		case rbacpkg.HasPerm(role, userID, ctx, h.RBACService, "post.create"):
			// full access, no ownership scoping
		default:
			return errorspkg.SendError(c, fiber.StatusForbidden, "access_denied")
		}
	}
	var input dtopkg.CreatePostRequest
	if err := c.Bind().Body(&input); err != nil {
		return errorspkg.SendError(c, fiber.StatusBadRequest, "invalid_input", err.Error())
	}
	if err := input.Validate(); err != nil {
		return errorspkg.SendError(c, fiber.StatusBadRequest, "validation_failed", err.Error())
	}

	var featuredimageURL *string
	if fh, ferr := c.FormFile("featured_image"); ferr == nil {
		if fh.Size > int64(5*1024*1024) {
			return errorspkg.SendError(c, fiber.StatusBadRequest, "file_too_large", "FeaturedImage max 5MB")
		}
		saved, serr := storagepkg.SaveUploadedFile(fh, "uploads/post")
		if serr != nil {
			return errorspkg.SendError(c, fiber.StatusInternalServerError, "file_upload_failed")
		}

		featuredimageURL = &saved
	}

	input.AuthorID = userID
	input.FeaturedImage = featuredimageURL

	createdRow, err := h.Store.CreatePost(ctx, input.Params())
	if err != nil {
		return errorspkg.SendError(c, fiber.StatusInternalServerError, "create_failed", err.Error())
	}

	// relations on this endpoint → RETURNING is just the PK; sqlc returns
	// int64 for single-column RETURNING, so createdRow IS the id.
	createdID := createdRow
	row, err := h.Store.GetPostForCreateWithAuthor(ctx, db.GetPostForCreateWithAuthorParams{
		ID: createdID,
	})
	if err != nil {
		return errorspkg.SendError(c, fiber.StatusInternalServerError, "fetch_after_create_failed", err.Error())
	}

	categoriesLimit := int32(10)
	categories, err := h.Store.ListCategory(ctx, db.ListCategoryParams{IncludeDeleted: false, SortBy: "name", SortDir: "asc", Lim: &categoriesLimit, Off: 0})
	if err != nil {
		return errorspkg.SendError(c, fiber.StatusInternalServerError, "custom_data_categories_failed", err.Error())
	}

	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"data":       resppkg.ToPostCreateResponse(row),
		"categories": categories,
	})

}

// GetPostByID retrieves a post.
// @Summary Get post
// @Tags Posts
// @Produce json
// @Security Api_authAuth
// @Param id path integer true "id"
// @Success 200 {object} resppkg.PostGetResponse
// @Failure 400 {object} resppkg.ErrorResponse
// @Failure 404 {object} resppkg.ErrorResponse
// @Router /api/posts/{id} [get]
func (h *PostController) GetPostByID(c fiber.Ctx) error {

	id := utilspkg.Param[int64](c, "id")
	if id <= 0 {
		return errorspkg.SendError(c, fiber.StatusBadRequest, "invalid_id")
	}
	ctx := c.Context()
	_ = ctx

	userID := utilspkg.Locals[string](c, "user_id")
	if userID == "" {
		return errorspkg.SendError(c, fiber.StatusUnauthorized, "unauthorized")
	}
	_ = userID

	role := utilspkg.Locals[string](c, "role")
	hasRole := role != ""
	var ownerIDPtr *string
	if !hasRole || role != "super_admin" {
		switch {
		case rbacpkg.HasPerm(role, userID, ctx, h.RBACService, "post.view"):
			// full access, no ownership scoping
		case rbacpkg.HasPerm(role, userID, ctx, h.RBACService, "post.view.own"):
			ownerIDPtr = &userID
		default:
			return errorspkg.SendError(c, fiber.StatusForbidden, "access_denied")
		}
	}

	// ownership is in the SQL WHERE clause → a non-owner's request comes
	// back as sql.ErrNoRows (404), not 403 — invisible at the query level.
	row, err := h.Store.GetPostDetailWithAuthorWithCategory(ctx, db.GetPostDetailWithAuthorWithCategoryParams{
		ID:      id,
		OwnerID: ownerIDPtr,
	})

	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return errorspkg.SendError(c, fiber.StatusNotFound, "post_not_found")
		}
		return errorspkg.SendError(c, fiber.StatusInternalServerError, "fetch_failed", err.Error())
	}

	return c.Status(fiber.StatusOK).JSON(resppkg.ToPostGetResponse(row))

}

// ListPosts lists posts.
// @Summary List posts
// @Tags Posts
// @Produce json
// @Security Api_authAuth
// @Param page query integer false "Page" default(1)
// @Param page_size query integer false "Page size" default(10)
// @Param status query string false "status" default(published)
// @Success 200 {object} object{data=[]resppkg.PostListItem,has_more=bool,page=int,page_size=int}
// @Failure 400 {object} resppkg.ErrorResponse
// @Router /api/posts [get]
func (h *PostController) ListPosts(c fiber.Ctx) error {

	userID := utilspkg.Locals[string](c, "user_id")
	if userID == "" {
		return errorspkg.SendError(c, fiber.StatusUnauthorized, "unauthorized")
	}
	_ = userID
	ctx := c.Context()
	_ = ctx

	role := utilspkg.Locals[string](c, "role")
	hasRole := role != ""
	var ownerIDPtr *string
	if !hasRole || role != "super_admin" {
		switch {
		case rbacpkg.HasPerm(role, userID, ctx, h.RBACService, "post.list"):
			// full access, no ownership scoping
		case rbacpkg.HasPerm(role, userID, ctx, h.RBACService, "post.view.own"):
			ownerIDPtr = &userID
		default:
			return errorspkg.SendError(c, fiber.StatusForbidden, "access_denied")
		}
	}

	page := utilspkg.Query[int](c, "page", 1)
	pageSize := utilspkg.Query[int](c, "page_size", 10)
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 10
	}

	pageSize32 := int32(pageSize)
	params := db.ListPostSummaryWithAuthorParams{
		IncludeDeleted: false,
		OwnerID:        ownerIDPtr,
		Lim:            &pageSize32,
		Off:            int32((page - 1) * pageSize),
		SortBy:         utilspkg.Query[string](c, "sort_by", "created_at"),
		SortDir:        utilspkg.Query[string](c, "sort_order", "desc"),
	}
	{
		s := utilspkg.Query[string](c, "category_id", "")
		if s != "" {
			if v, err := strconv.ParseInt(s, 10, 64); err == nil {
				params.CategoryID = &v
			}
		}
	}
	{
		s := utilspkg.Query[string](c, "visibility", "")
		if s != "" {
			params.Visibility = &s
		}
	}
	{
		s := utilspkg.Query[string](c, "priority", "")
		if s != "" {
			params.Priority = &s
		}
	}
	{
		s := utilspkg.Query[string](c, "featured", "")
		if s != "" {
			b := s == "true"
			params.Featured = &b
		}
	}
	{
		s := utilspkg.Query[string](c, "published_at_from", "")
		if s != "" {
			if t, err := time.Parse(time.RFC3339, s); err == nil {
				params.PublishedAtFrom = &t
			}
		}
	}
	{
		s := utilspkg.Query[string](c, "published_at_to", "")
		if s != "" {
			if t, err := time.Parse(time.RFC3339, s); err == nil {
				params.PublishedAtTo = &t
			}
		}
	}
	{
		s := utilspkg.Query[string](c, "search", "")
		if s != "" {
			params.Search = &s
		}
	}
	results, err := h.Store.ListPostSummaryWithAuthor(ctx, params)
	if err != nil {
		return errorspkg.SendError(c, fiber.StatusInternalServerError, "fetch_failed", err.Error())
	}

	categoriesLimit := int32(10)
	categories, err := h.Store.ListCategory(ctx, db.ListCategoryParams{IncludeDeleted: false, SortBy: "name", SortDir: "asc", Lim: &categoriesLimit, Off: 0})
	if err != nil {
		return errorspkg.SendError(c, fiber.StatusInternalServerError, "custom_data_categories_failed", err.Error())
	}

	items := resppkg.ToPostListItemListItems(results)

	// has_more heuristic: a full page MIGHT mean more rows follow. This
	// avoids an extra Count<Post> DB call per list request; add
	// one here if you need the exact total.
	hasMore := len(results) == pageSize

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"data":       items,
		"has_more":   hasMore,
		"page":       page,
		"page_size":  pageSize,
		"categories": categories,
	})
}

// UpdatePost updates a post.
// @Summary Update post
// @Tags Posts
// @Accept json
// @Produce json
// @Security Api_authAuth
// @Param id path integer true "id"
// @Param input body dtopkg.UpdateContentRequest false "Update data"
// @Success 200 {object} resppkg.PostUpdateResponse
// @Failure 400 {object} resppkg.ErrorResponse
// @Failure 403 {object} resppkg.ErrorResponse
// @Failure 404 {object} resppkg.ErrorResponse
// @Router /api/posts/{id} [patch]
func (h *PostController) UpdatePost(c fiber.Ctx) error {

	id := utilspkg.Param[int64](c, "id")
	if id <= 0 {
		return errorspkg.SendError(c, fiber.StatusBadRequest, "invalid_id")
	}
	ctx := c.Context()
	_ = ctx

	userID := utilspkg.Locals[string](c, "user_id")
	if userID == "" {
		return errorspkg.SendError(c, fiber.StatusUnauthorized, "unauthorized")
	}
	_ = userID

	role := utilspkg.Locals[string](c, "role")
	hasRole := role != ""
	var ownerIDPtr *string
	if !hasRole || role != "super_admin" {
		switch {
		case rbacpkg.HasPerm(role, userID, ctx, h.RBACService, "post.edit"):
			// full access, no ownership scoping
		case rbacpkg.HasPerm(role, userID, ctx, h.RBACService, "post.edit.own"):
			ownerIDPtr = &userID
		default:
			return errorspkg.SendError(c, fiber.StatusForbidden, "access_denied")
		}
	}

	var input dtopkg.UpdateContentRequest
	if err := c.Bind().Body(&input); err != nil {
		return errorspkg.SendError(c, fiber.StatusBadRequest, "invalid_input", err.Error())
	}
	if err := input.Validate(); err != nil {
		return errorspkg.SendError(c, fiber.StatusBadRequest, "validation_failed", err.Error())
	}

	// the DTO IS the params struct: set the id (+ owner narg) and hand it
	// to the UPDATE query. COALESCE keeps nil fields at their old values.
	input.ID = id
	input.OwnerID = ownerIDPtr

	updatedRow, err := h.Store.UpdateContent(ctx, input.Params())
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return errorspkg.SendError(c, fiber.StatusNotFound, "post_not_found")
		}
		return errorspkg.SendError(c, fiber.StatusInternalServerError, "update_failed", err.Error())
	}

	row := updatedRow

	return c.Status(fiber.StatusOK).JSON(resppkg.ToPostUpdateResponse(row))

}

// DeletePost deletes a post.
// @Summary Delete post
// @Tags Posts
// @Security Api_authAuth
// @Param id path integer true "id"
// @Success 200 {object} resppkg.SuccessResponse
// @Failure 400 {object} resppkg.ErrorResponse
// @Failure 403 {object} resppkg.ErrorResponse
// @Failure 404 {object} resppkg.ErrorResponse
// @Router /api/posts/{id} [delete]
func (h *PostController) DeletePost(c fiber.Ctx) error {

	id := utilspkg.Param[int64](c, "id")
	if id <= 0 {
		return errorspkg.SendError(c, fiber.StatusBadRequest, "invalid_id")
	}
	ctx := c.Context()
	_ = ctx

	userID := utilspkg.Locals[string](c, "user_id")
	if userID == "" {
		return errorspkg.SendError(c, fiber.StatusUnauthorized, "unauthorized")
	}
	_ = userID

	role := utilspkg.Locals[string](c, "role")
	hasRole := role != ""
	var ownerIDPtr *string
	if !hasRole || role != "super_admin" {
		switch {
		case rbacpkg.HasPerm(role, userID, ctx, h.RBACService, "post.delete"):
			// full access, no ownership scoping
		case rbacpkg.HasPerm(role, userID, ctx, h.RBACService, "post.delete.own"):
			ownerIDPtr = &userID
		default:
			return errorspkg.SendError(c, fiber.StatusForbidden, "access_denied")
		}
	}

	rowsAffected, err := h.Store.DeletePost(ctx, db.DeletePostParams{
		ID:      id,
		OwnerID: ownerIDPtr,
	})

	if err != nil {
		return errorspkg.SendError(c, fiber.StatusInternalServerError, "delete_failed", err.Error())
	}
	if rowsAffected == 0 {
		return errorspkg.SendError(c, fiber.StatusNotFound, "post_not_found")
	}

	return c.Status(fiber.StatusOK).JSON(resppkg.SuccessResponse{Message: "Post deleted"})
}

// GetBySlug — custom getter GetBySlug: Get post by slug with author, category and tags.
// @Summary GetBySlug
// @Tags Posts
// @Produce json
// @Security Api_authAuth
// @Param slug path string true "slug"
// @Success 200 {object} resppkg.GetBySlugResponse
// @Failure 400 {object} resppkg.ErrorResponse
// @Router /api/posts/{slug} [get]
func (h *PostController) GetBySlug(c fiber.Ctx) error {

	slug := utilspkg.Param[string](c, "slug")
	if slug == "" {
		return errorspkg.SendError(c, fiber.StatusBadRequest, "invalid_slug")
	}
	ctx := c.Context()
	_ = ctx

	userID := utilspkg.Locals[string](c, "user_id")
	if userID == "" {
		return errorspkg.SendError(c, fiber.StatusUnauthorized, "unauthorized")
	}
	_ = userID

	role := utilspkg.Locals[string](c, "role")
	hasRole := role != ""
	var ownerIDPtr *string
	if !hasRole || role != "super_admin" {
		switch {
		case rbacpkg.HasPerm(role, userID, ctx, h.RBACService, "post.view"):
			// full access, no ownership scoping
		case rbacpkg.HasPerm(role, userID, ctx, h.RBACService, "post.view.own"):
			ownerIDPtr = &userID
		default:
			return errorspkg.SendError(c, fiber.StatusForbidden, "access_denied")
		}
	}
	// ownership is in the SQL WHERE clause → a non-owner gets 404.
	row, err := h.Store.GetPostGetBySlugWithAuthorWithCategoryWithTags(ctx, db.GetPostGetBySlugWithAuthorWithCategoryWithTagsParams{
		Slug:    slug,
		OwnerID: ownerIDPtr,
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return errorspkg.SendError(c, fiber.StatusNotFound, "post_not_found")
		}
		return errorspkg.SendError(c, fiber.StatusInternalServerError, "fetch_failed", err.Error())
	}

	return c.Status(fiber.StatusOK).JSON(resppkg.ToGetBySlugResponse(row))
}

// GetPublishedPosts — custom getter GetPublishedPosts: Get published posts with pagination and filters.
// @Summary GetPublishedPosts
// @Tags Posts
// @Produce json
// @Security Api_authAuth
// @Param page query integer false "Page" default(1)
// @Param page_size query integer false "Page size" default(10)
// @Param featured query boolean false "featured"
// @Param category_id query integer false "category_id"
// @Param search query string false "search"
// @Success 200 {object} object{data=[]resppkg.GetPublishedPostsResponse,has_more=bool,page=int,page_size=int}
// @Failure 400 {object} resppkg.ErrorResponse
// @Router /api/posts/published [get]
func (h *PostController) GetPublishedPosts(c fiber.Ctx) error {

	ctx := c.Context()
	_ = ctx

	page := utilspkg.Query[int](c, "page", 1)
	pageSize := utilspkg.Query[int](c, "page_size", 10)
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 10
	}

	var featuredVal *bool
	if s := utilspkg.Query[string](c, "featured", ""); s != "" {
		b := s == "true"
		featuredVal = &b
	}
	var category_idVal *int64
	if s := utilspkg.Query[string](c, "category_id"); s != "" {
		iv1 := utilspkg.Query[int64](c, "category_id", 0)
		category_idVal = &iv1
	}
	var searchVal *string
	if s := utilspkg.Query[string](c, "search", ""); s != "" {
		searchVal = &s
	}

	pageSize32 := int32(pageSize)
	params := db.ListPostGetPublishedPostsWithAuthorWithCategoryParams{
		IncludeDeleted: false,
		Lim:            &pageSize32,
		Off:            int32((page - 1) * pageSize),
		Featured:       featuredVal,
		CategoryID:     category_idVal,
		Search:         searchVal,
		SortBy:         utilspkg.Query[string](c, "sort_by", "published_at"),
		SortDir:        utilspkg.Query[string](c, "sort_order", "desc"),
	}
	results, err := h.Store.ListPostGetPublishedPostsWithAuthorWithCategory(ctx, params)
	if err != nil {
		return errorspkg.SendError(c, fiber.StatusInternalServerError, "fetch_failed", err.Error())
	}

	items := resppkg.ToGetPublishedPostsResponseList(results)
	// has_more heuristic: a full page MIGHT mean more rows follow.
	hasMore := len(results) == pageSize

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"data":      items,
		"has_more":  hasMore,
		"page":      page,
		"page_size": pageSize,
	})
}

// GetPostsByAuthor — custom getter GetPostsByAuthor: Get posts by a specific author.
// @Summary GetPostsByAuthor
// @Tags Posts
// @Produce json
// @Security Api_authAuth
// @Param author_id path string true "author_id"
// @Param page query integer false "Page" default(1)
// @Param page_size query integer false "Page size" default(10)
// @Param category_id query integer false "category_id"
// @Success 200 {object} object{data=[]resppkg.GetPostsByAuthorResponse,has_more=bool,page=int,page_size=int}
// @Failure 400 {object} resppkg.ErrorResponse
// @Router /api/users/{author_id}/posts [get]
func (h *PostController) GetPostsByAuthor(c fiber.Ctx) error {

	author_id := utilspkg.Param[string](c, "author_id")
	if author_id == "" {
		return errorspkg.SendError(c, fiber.StatusBadRequest, "invalid_author_id")
	}
	ctx := c.Context()
	_ = ctx

	page := utilspkg.Query[int](c, "page", 1)
	pageSize := utilspkg.Query[int](c, "page_size", 10)
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 10
	}

	var category_idVal *int64
	if s := utilspkg.Query[string](c, "category_id"); s != "" {
		iv0 := utilspkg.Query[int64](c, "category_id", 0)
		category_idVal = &iv0
	}

	pageSize32 := int32(pageSize)
	params := db.ListPostGetPostsByAuthorParams{
		IncludeDeleted: false,
		Lim:            &pageSize32,
		Off:            int32((page - 1) * pageSize),
		CategoryID:     category_idVal,
		SortBy:         utilspkg.Query[string](c, "sort_by", "published_at"),
		SortDir:        utilspkg.Query[string](c, "sort_order", "desc"),
		AuthorID:       author_id,
	}
	results, err := h.Store.ListPostGetPostsByAuthor(ctx, params)
	if err != nil {
		return errorspkg.SendError(c, fiber.StatusInternalServerError, "fetch_failed", err.Error())
	}

	items := resppkg.ToGetPostsByAuthorResponseList(results)
	// has_more heuristic: a full page MIGHT mean more rows follow.
	hasMore := len(results) == pageSize

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"data":      items,
		"has_more":  hasMore,
		"page":      page,
		"page_size": pageSize,
	})
}

// GetUserPosts — custom getter GetUserPosts.
// @Summary GetUserPosts
// @Tags Posts
// @Produce json
// @Security Api_authAuth
// @Param authorid path string true "authorid"
// @Param page query integer false "Page" default(1)
// @Param page_size query integer false "Page size" default(10)
// @Success 200 {object} object{data=[]resppkg.GetUserPostsResponse,has_more=bool,page=int,page_size=int}
// @Failure 400 {object} resppkg.ErrorResponse
// @Router /api/users/{user_id}/posts/{authorid} [get]
func (h *PostController) GetUserPosts(c fiber.Ctx) error {

	authorid := utilspkg.Param[string](c, "authorid")
	if authorid == "" {
		return errorspkg.SendError(c, fiber.StatusBadRequest, "invalid_authorid")
	}
	ctx := c.Context()
	_ = ctx

	page := utilspkg.Query[int](c, "page", 1)
	pageSize := utilspkg.Query[int](c, "page_size", 10)
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 10
	}

	pageSize32 := int32(pageSize)
	params := db.ListPostGetUserPostsWithAuthorWithCategoryParams{
		IncludeDeleted: false,
		Lim:            &pageSize32,
		Off:            int32((page - 1) * pageSize),
		AuthorID:       authorid,
	}
	results, err := h.Store.ListPostGetUserPostsWithAuthorWithCategory(ctx, params)
	if err != nil {
		return errorspkg.SendError(c, fiber.StatusInternalServerError, "fetch_failed", err.Error())
	}

	items := resppkg.ToGetUserPostsResponseList(results)
	// has_more heuristic: a full page MIGHT mean more rows follow.
	hasMore := len(results) == pageSize

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"data":      items,
		"has_more":  hasMore,
		"page":      page,
		"page_size": pageSize,
	})
}
