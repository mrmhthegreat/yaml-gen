package dto

import (
	"mime/multipart"
)

// =============================================================================
// AUTHENTICATION DTOs - AUTO-GENERATED
// =============================================================================

// RegisterUserInput defines the input for user registration
// Note: This uses multipart/form-data due to file uploads
type RegisterUserInput struct {
	Email         string                `json:"email" validate:"required,email"`
	Username      string                `json:"username" validate:"required,min=3,max=50"`
	Fullname      string                `json:"fullname" validate:"required,min=2"`
	Phone         *string               `json:"phone" validate:"omitempty,e164"`
	Profile_image *multipart.FileHeader `form:"profile_image"` // File upload
	Password      string                `json:"password" form:"password" validate:"required,min=8"`
}

// LoginUserInput defines the input for user login
type LoginUserInput struct {
	Identifier string `json:"identifier" validate:"required"` // Identifier
	Password   string `json:"password" validate:"required"`
}

// VerifyEmailInput defines the input for email verification
type VerifyEmailInput struct {
	OTP string `json:"otp" validate:"required,len=6"`
}

// ResendVerificationInput defines the input for resending verification email
type ResendVerificationInput struct {
	Identifier string `json:"identifier" validate:"required"` // Email or username
}

// ForgotPasswordInput defines the input for forgot password request
type ForgotPasswordInput struct {
	Identifier string `json:"identifier" validate:"required"` // Email or username
}

// ResetPasswordInput defines the input for password reset
type ResetPasswordInput struct {
	Identifier  string `json:"identifier" validate:"required"` // Email or username
	OTP         string `json:"otp" validate:"required,len=6"`
	NewPassword string `json:"new_password" validate:"required,min=8"`
}

// ChangePasswordInput defines the input for changing password
type ChangePasswordInput struct {
	OldPassword string `json:"old_password" validate:"required"`
	NewPassword string `json:"new_password" validate:"required,min=8"`
}

// GoogleLoginInput defines the input for Google OAuth login
type GoogleLoginInput struct {
	Token string `json:"token" validate:"required"` // Google ID token
}

// FacebookLoginInput defines the input for Facebook OAuth login
type FacebookLoginInput struct {
	AccessToken string `json:"access_token" validate:"required"`
}

// RefreshTokenInput defines the input for token refresh
type RefreshTokenInput struct {
	RefreshToken string `json:"refresh_token" validate:"required"`
}
