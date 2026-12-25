package dto

import (
	"mime/multipart"
	"sandbox/shared/db"
)

// CreateDraftRequest is db.CreateDraftParams: sqlc's own struct, so there is no second copy.
// JSON tags come from sqlc. The handler overwrites server-set fields (ID, OwnerID) after BodyParser.
type CreateDraftRequest db.CreateDraftParams

// Validate is generated from the `validate:` rules in the YAML (no reflection, no tags).
func (r *CreateDraftRequest) Validate() error {
	errs := FieldErrors{}
	{
		v := r.Title
		if v == "" {
			errs["title"] = "is required"
		} else if Len(v) < 5 {
			errs["title"] = "must be at least 5"
		} else if Len(v) > 200 {
			errs["title"] = "must be at most 200"
		}
	}
	{
		v := r.Content
		if v == "" {
			errs["content"] = "is required"
		}
	}
	return errs.OrNil()
}

func (r CreateDraftRequest) Params() db.CreateDraftParams { return db.CreateDraftParams(r) }

// CreatePostRequest is db.CreatePostParams: sqlc's own struct, so there is no second copy.
// JSON tags come from sqlc. The handler overwrites server-set fields (ID, OwnerID) after BodyParser.
type CreatePostRequest db.CreatePostParams

// Validate is generated from the `validate:` rules in the YAML (no reflection, no tags).
func (r *CreatePostRequest) Validate() error {
	errs := FieldErrors{}
	{
		v := r.Title
		if v == "" {
			errs["title"] = "is required"
		} else if Len(v) < 5 {
			errs["title"] = "must be at least 5"
		} else if Len(v) > 200 {
			errs["title"] = "must be at most 200"
		}
	}
	{
		v := r.Content
		if v == "" {
			errs["content"] = "is required"
		}
	}
	{
		v := r.Status
		if v != "draft" && v != "published" && v != "archived" {
			errs["status"] = "must be one of: \"draft\", \"published\", \"archived\""
		}
	}
	return errs.OrNil()
}

func (r CreatePostRequest) Params() db.CreatePostParams { return db.CreatePostParams(r) }

// CreatePostWithURLRequest is db.CreatePostWithURLParams: sqlc's own struct, so there is no second copy.
// JSON tags come from sqlc. The handler overwrites server-set fields (ID, OwnerID) after BodyParser.
type CreatePostWithURLRequest db.CreatePostWithURLParams

// Validate is generated from the `validate:` rules in the YAML (no reflection, no tags).
func (r *CreatePostWithURLRequest) Validate() error {
	errs := FieldErrors{}
	{
		v := r.Title
		if v == "" {
			errs["title"] = "is required"
		} else if Len(v) < 5 {
			errs["title"] = "must be at least 5"
		} else if Len(v) > 200 {
			errs["title"] = "must be at most 200"
		}
	}
	{
		v := r.Content
		if v == "" {
			errs["content"] = "is required"
		}
	}
	{
		v := r.Status
		if v != "draft" && v != "published" && v != "archived" {
			errs["status"] = "must be one of: \"draft\", \"published\", \"archived\""
		}
	}
	return errs.OrNil()
}

func (r CreatePostWithURLRequest) Params() db.CreatePostWithURLParams {
	return db.CreatePostWithURLParams(r)
}

// UpdateContentRequest is db.UpdateContentParams: sqlc's own struct, so there is no second copy.
// JSON tags come from sqlc. The handler overwrites server-set fields (ID, OwnerID) after BodyParser.
type UpdateContentRequest db.UpdateContentParams

// Validate is generated from the `validate:` rules in the YAML (no reflection, no tags).
func (r *UpdateContentRequest) Validate() error {
	errs := FieldErrors{}
	if r.Title != nil {
		v := *r.Title
		if Len(v) < 5 {
			errs["title"] = "must be at least 5"
		} else if Len(v) > 200 {
			errs["title"] = "must be at most 200"
		}
	}
	return errs.OrNil()
}

func (r UpdateContentRequest) Params() db.UpdateContentParams { return db.UpdateContentParams(r) }

// UpdateFeaturedImageRequest is db.UpdateFeaturedImageParams: sqlc's own struct, so there is no second copy.
// JSON tags come from sqlc. The handler overwrites server-set fields (ID, OwnerID) after BodyParser.
type UpdateFeaturedImageRequest db.UpdateFeaturedImageParams

// Validate accepts every value: no field of this request has a `validate:` rule.
func (r *UpdateFeaturedImageRequest) Validate() error { return nil }

func (r UpdateFeaturedImageRequest) Params() db.UpdateFeaturedImageParams {
	return db.UpdateFeaturedImageParams(r)
}

// PublishPostRequest is db.PublishPostParams: sqlc's own struct, so there is no second copy.
// JSON tags come from sqlc. The handler overwrites server-set fields (ID, OwnerID) after BodyParser.
type PublishPostRequest db.PublishPostParams

// Validate is generated from the `validate:` rules in the YAML (no reflection, no tags).
func (r *PublishPostRequest) Validate() error {
	errs := FieldErrors{}
	if r.Status != nil {
		v := *r.Status
		if v != "draft" && v != "published" && v != "archived" {
			errs["status"] = "must be one of: \"draft\", \"published\", \"archived\""
		}
	}
	return errs.OrNil()
}

func (r PublishPostRequest) Params() db.PublishPostParams { return db.PublishPostParams(r) }

// CreatePostRequestForm is the multipart/form-data envelope for CreatePostRequest.
// It carries form tags (the sqlc alias can't) plus *multipart.FileHeader
// fields, so a single c.Bind().Body(&form) fills everything from a
// multipart request. Use the bare CreatePostRequest for pure-JSON clients.
type CreatePostRequestForm struct {
	Title         string                `json:"title" form:"title" validate:"required,min=5,max=200"`
	Content       string                `json:"content" form:"content" validate:"required"`
	Status        string                `json:"status" form:"status" validate:"oneof=draft published archived"`
	FeaturedImage *multipart.FileHeader `json:"-" form:"featured_image"`
}

// DTO converts the form envelope into the plain CreatePostRequest alias.
// File fields are NOT copied — the handler reads them via c.FormFile /
// the struct fields above, uploads them, and stores the resulting URL.
func (f CreatePostRequestForm) DTO() CreatePostRequest {
	return CreatePostRequest{
		Title:   f.Title,
		Content: f.Content,
		Status:  f.Status,
	}
}

// UpdateFeaturedImageRequestForm is the multipart/form-data envelope for UpdateFeaturedImageRequest.
// It carries form tags (the sqlc alias can't) plus *multipart.FileHeader
// fields, so a single c.Bind().Body(&form) fills everything from a
// multipart request. Use the bare UpdateFeaturedImageRequest for pure-JSON clients.
type UpdateFeaturedImageRequestForm struct {
	FeaturedImage *multipart.FileHeader `json:"-" form:"featured_image"`
}

// DTO converts the form envelope into the plain UpdateFeaturedImageRequest alias.
// File fields are NOT copied — the handler reads them via c.FormFile /
// the struct fields above, uploads them, and stores the resulting URL.
func (f UpdateFeaturedImageRequestForm) DTO() UpdateFeaturedImageRequest {
	return UpdateFeaturedImageRequest{}
}
