package dto

import (
	"mime/multipart"
	"sandbox/shared/db"
)

// RegisterUserRequest is db.RegisterUserParams: sqlc's own struct, so there is no second copy.
// JSON tags come from sqlc. The handler overwrites server-set fields (ID, OwnerID) after BodyParser.
type RegisterUserRequest db.RegisterUserParams

// Validate is generated from the `validate:` rules in the YAML (no reflection, no tags).
func (r *RegisterUserRequest) Validate() error {
	errs := FieldErrors{}
	{
		v := r.Username
		if v == "" {
			errs["username"] = "is required"
		} else if Len(v) < 3 {
			errs["username"] = "must be at least 3"
		} else if Len(v) > 50 {
			errs["username"] = "must be at most 50"
		} else if !IsAlnum(v) {
			errs["username"] = "must be letters and digits only"
		}
	}
	{
		v := r.Email
		if v == "" {
			errs["email"] = "is required"
		} else if !IsEmail(v) {
			errs["email"] = "must be a valid email"
		}
	}
	{
		v := r.Fullname
		if v == "" {
			errs["fullname"] = "is required"
		} else if Len(v) < 2 {
			errs["fullname"] = "must be at least 2"
		} else if Len(v) > 100 {
			errs["fullname"] = "must be at most 100"
		}
	}
	return errs.OrNil()
}

func (r RegisterUserRequest) Params() db.RegisterUserParams { return db.RegisterUserParams(r) }

// CreateUserByAdminRequest is db.CreateUserByAdminParams: sqlc's own struct, so there is no second copy.
// JSON tags come from sqlc. The handler overwrites server-set fields (ID, OwnerID) after BodyParser.
type CreateUserByAdminRequest db.CreateUserByAdminParams

// Validate is generated from the `validate:` rules in the YAML (no reflection, no tags).
func (r *CreateUserByAdminRequest) Validate() error {
	errs := FieldErrors{}
	{
		v := r.Username
		if v == "" {
			errs["username"] = "is required"
		} else if Len(v) < 3 {
			errs["username"] = "must be at least 3"
		} else if Len(v) > 50 {
			errs["username"] = "must be at most 50"
		} else if !IsAlnum(v) {
			errs["username"] = "must be letters and digits only"
		}
	}
	{
		v := r.Email
		if v == "" {
			errs["email"] = "is required"
		} else if !IsEmail(v) {
			errs["email"] = "must be a valid email"
		}
	}
	{
		v := r.Fullname
		if v == "" {
			errs["fullname"] = "is required"
		} else if Len(v) < 2 {
			errs["fullname"] = "must be at least 2"
		} else if Len(v) > 100 {
			errs["fullname"] = "must be at most 100"
		}
	}
	return errs.OrNil()
}

func (r CreateUserByAdminRequest) Params() db.CreateUserByAdminParams {
	return db.CreateUserByAdminParams(r)
}

// UpdateProfileRequest is db.UpdateProfileParams: sqlc's own struct, so there is no second copy.
// JSON tags come from sqlc. The handler overwrites server-set fields (ID, OwnerID) after BodyParser.
type UpdateProfileRequest db.UpdateProfileParams

// Validate is generated from the `validate:` rules in the YAML (no reflection, no tags).
func (r *UpdateProfileRequest) Validate() error {
	errs := FieldErrors{}
	if r.Fullname != nil {
		v := *r.Fullname
		if Len(v) < 2 {
			errs["fullname"] = "must be at least 2"
		} else if Len(v) > 100 {
			errs["fullname"] = "must be at most 100"
		}
	}
	return errs.OrNil()
}

func (r UpdateProfileRequest) Params() db.UpdateProfileParams { return db.UpdateProfileParams(r) }

// UpdateAvatarRequest is db.UpdateAvatarParams: sqlc's own struct, so there is no second copy.
// JSON tags come from sqlc. The handler overwrites server-set fields (ID, OwnerID) after BodyParser.
type UpdateAvatarRequest db.UpdateAvatarParams

// Validate accepts every value: no field of this request has a `validate:` rule.
func (r *UpdateAvatarRequest) Validate() error { return nil }

func (r UpdateAvatarRequest) Params() db.UpdateAvatarParams { return db.UpdateAvatarParams(r) }

// AdminUpdateUserRequest is db.AdminUpdateUserParams: sqlc's own struct, so there is no second copy.
// JSON tags come from sqlc. The handler overwrites server-set fields (ID, OwnerID) after BodyParser.
type AdminUpdateUserRequest db.AdminUpdateUserParams

// Validate is generated from the `validate:` rules in the YAML (no reflection, no tags).
func (r *AdminUpdateUserRequest) Validate() error {
	errs := FieldErrors{}
	if r.Username != nil {
		v := *r.Username
		if Len(v) < 3 {
			errs["username"] = "must be at least 3"
		} else if Len(v) > 50 {
			errs["username"] = "must be at most 50"
		} else if !IsAlnum(v) {
			errs["username"] = "must be letters and digits only"
		}
	}
	if r.Email != nil {
		v := *r.Email
		if !IsEmail(v) {
			errs["email"] = "must be a valid email"
		}
	}
	if r.Fullname != nil {
		v := *r.Fullname
		if Len(v) < 2 {
			errs["fullname"] = "must be at least 2"
		} else if Len(v) > 100 {
			errs["fullname"] = "must be at most 100"
		}
	}
	return errs.OrNil()
}

func (r AdminUpdateUserRequest) Params() db.AdminUpdateUserParams { return db.AdminUpdateUserParams(r) }

// CreateUserByAdminRequestForm is the multipart/form-data envelope for CreateUserByAdminRequest.
// It carries form tags (the sqlc alias can't) plus *multipart.FileHeader
// fields, so a single c.Bind().Body(&form) fills everything from a
// multipart request. Use the bare CreateUserByAdminRequest for pure-JSON clients.
type CreateUserByAdminRequestForm struct {
	Username string                `json:"username" form:"username" validate:"required,min=3,max=50,alphanum"`
	Email    string                `json:"email" form:"email" validate:"required,email"`
	Password string                `json:"-" form:"-"`
	Fullname string                `json:"fullname" form:"fullname" validate:"required,min=2,max=100"`
	Bio      *string               `json:"bio" form:"bio"`
	Avatar   *multipart.FileHeader `json:"-" form:"avatar"`
}

// DTO converts the form envelope into the plain CreateUserByAdminRequest alias.
// File fields are NOT copied — the handler reads them via c.FormFile /
// the struct fields above, uploads them, and stores the resulting URL.
func (f CreateUserByAdminRequestForm) DTO() CreateUserByAdminRequest {
	return CreateUserByAdminRequest{
		Username: f.Username,
		Email:    f.Email,
		Password: f.Password,
		Fullname: f.Fullname,
		Bio:      f.Bio,
	}
}

// UpdateAvatarRequestForm is the multipart/form-data envelope for UpdateAvatarRequest.
// It carries form tags (the sqlc alias can't) plus *multipart.FileHeader
// fields, so a single c.Bind().Body(&form) fills everything from a
// multipart request. Use the bare UpdateAvatarRequest for pure-JSON clients.
type UpdateAvatarRequestForm struct {
	Avatar *multipart.FileHeader `json:"-" form:"avatar"`
}

// DTO converts the form envelope into the plain UpdateAvatarRequest alias.
// File fields are NOT copied — the handler reads them via c.FormFile /
// the struct fields above, uploads them, and stores the resulting URL.
func (f UpdateAvatarRequestForm) DTO() UpdateAvatarRequest {
	return UpdateAvatarRequest{}
}
