package handlers

import (
	"fmt"
	"log"
	"strconv"
	"strings"

	"github.com/go-playground/validator/v10"
	"github.com/gofiber/fiber/v3"
	"golang.org/x/crypto/bcrypt"

	authpkg "sandbox/backend/pkg/auth"
	errorspkg "sandbox/backend/pkg/errors"
	utilspkg "sandbox/backend/pkg/utils"
	dbpkg "sandbox/shared/db"
	dtopkg "sandbox/shared/dto"
	emailpkg "sandbox/shared/email"
	jwtpkg "sandbox/shared/jwt"
	repopkg "sandbox/shared/repository"
	resppkg "sandbox/shared/response"
	storagepkg "sandbox/shared/storage"
)

type AuthController struct {
	Store *repopkg.Store
}

// NewAuthController creates a new AuthController
func NewAuthController(
	store *repopkg.Store,

) *AuthController {
	return &AuthController{
		Store: store,
	}
}

func ptr(s string) *string {
	return &s
}

// authOptString maps "" to NULL (nil) for optional sqlc params.
func authOptString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// RegisterUser handles user registration.
// @Summary Register a new user
// @Description Register a new user and send verification email
// @Tags Authentication
// @Accept multipart/form-data
// @Produce json
// @Param email formData string true "Email"
// @Param username formData string true "Username"
// @Param fullname formData string true "Fullname"
// @Param phone formData string false "Phone"
// @Param password formData string true "Password"
// @Param profile_image formData file false "Profile_image"
// @Success 201 {object} resppkg.AuthUserResponse "User registered successfully"
// @Failure 400 {object} resppkg.ErrorResponse "Invalid input or validation error"
// @Failure 409 {object} resppkg.ErrorResponse "User already exists"
// @Failure 500 {object} resppkg.ErrorResponse "Internal server error"
// @Router /api/auth/register [post]
func (h *AuthController) RegisterUser(c fiber.Ctx) error {
	// Parse multipart form
	var input dtopkg.RegisterUserInput
	emailValue := c.FormValue("email")
	if emailValue == "" {
		return errorspkg.SendError(c, fiber.StatusBadRequest, "email_required")
	}
	input.Email = emailValue
	usernameValue := c.FormValue("username")
	if usernameValue == "" {
		return errorspkg.SendError(c, fiber.StatusBadRequest, "username_required")
	}
	input.Username = usernameValue
	fullnameValue := c.FormValue("fullname")
	if fullnameValue == "" {
		return errorspkg.SendError(c, fiber.StatusBadRequest, "fullname_required")
	}
	input.Fullname = fullnameValue
	phoneValue := c.FormValue("phone")
	if phoneValue != "" {
		input.Phone = &phoneValue
	}
	input.Password = c.FormValue("password")

	vd := validator.New()
	if err := vd.Struct(&input); err != nil {
		log.Printf("Validation error: %v", err)
		return errorspkg.SendError(c, fiber.StatusBadRequest, "validation_failed", err.Error())
	}
	// Validate password strength
	if err := authpkg.ValidatePassword(input.Password); err != nil {
		log.Printf("Password validation failed: %v", err)
		return errorspkg.SendError(c, fiber.StatusBadRequest, "weak_password", err.Error())
	}
	ctx := c.Context()

	// Check if user already exists
	if _, err := h.Store.AuthGetUserByEmail(ctx, input.Email); err == nil {
		return errorspkg.SendError(c, fiber.StatusConflict, "email_already_exists")
	}
	if _, err := h.Store.AuthGetUserByUsername(ctx, input.Username); err == nil {
		return errorspkg.SendError(c, fiber.StatusConflict, "username_already_exists")
	}
	if input.Phone != nil {
		if _, err := h.Store.AuthGetUserByPhone(ctx, input.Phone); err == nil {
			return errorspkg.SendError(c, fiber.StatusConflict, "phone_already_exists")
		}
	}

	// Hash password
	hashedPassword, err := authpkg.HashPassword(input.Password)
	if err != nil {
		log.Printf("Error hashing password: %v", err)
		return errorspkg.SendError(c, fiber.StatusInternalServerError, "internal_server_error")
	}
	// Handle file uploads
	var profile_imagePath string
	_ = profile_imagePath // unused when the user model has no such column
	if file, err := c.FormFile("profile_image"); err == nil {
		// Validate file size
		if file.Size > 5*1024*1024 {
			return errorspkg.SendError(c, fiber.StatusBadRequest, "file_too_large", "Profile_image exceeds 5MB")
		}
		// Validate file type
		isAllowed := false
		contentType := file.Header.Get("Content-Type")
		if strings.HasPrefix(contentType, "image/jpeg") {
			isAllowed = true
		}
		if strings.HasPrefix(contentType, "image/png") {
			isAllowed = true
		}
		if strings.HasPrefix(contentType, "image/webp") {
			isAllowed = true
		}
		if !isAllowed {
			return errorspkg.SendError(c, fiber.StatusBadRequest, "invalid_file_type", "Invalid type for Profile_image")
		}
		// Save file
		savedPath, err := storagepkg.SaveUploadedFile(file, "uploads/profiles", "profile_{user_id}_{timestamp}")
		if err != nil {
			log.Printf("Error saving file: %v", err)
			return errorspkg.SendError(c, fiber.StatusInternalServerError, "file_upload_failed")
		}
		profile_imagePath = savedPath
	}

	// Create user
	u, err := h.Store.AuthCreateUser(ctx, dbpkg.AuthCreateUserParams{
		Email:    input.Email,
		Username: input.Username,
		Fullname: input.Fullname,
		Phone:    input.Phone,
		Avatar:   authOptString(profile_imagePath),
		Password: hashedPassword,
	})
	_ = u // only read when the response carries tokens or profile fields
	if err != nil {
		log.Printf("Error creating user: %v", err)
		return errorspkg.SendError(c, fiber.StatusInternalServerError, "internal_server_error")
	}
	// Generate and send OTP
	otp := authpkg.GenerateOTP()
	authpkg.StoreOTP(u.Email, otp)
	go func() {
		err := emailpkg.SendEmail(u.Email, "Email Verification", "templates/email_verification.html", fiber.Map{
			"code": otp,
		})
		if err != nil {
			log.Printf("Error sending email: %v", err)
		}
	}()

	// Generate tokens
	jwtPayload := jwtpkg.TokenPayload{
		UserID:    u.ID,
		Email:     u.Email,
		Role:      string(u.Role),
		Verified:  false,
		Fullname:  u.Fullname,
		Avatar:    u.Avatar,
		Bio:       u.Bio,
		PostCount: int(u.PostCount),
	}

	token, err := jwtpkg.GenerateJWT(jwtPayload)
	if err != nil {
		log.Printf("Error generating JWT: %v", err)
		return errorspkg.SendError(c, fiber.StatusInternalServerError, "token_generation_failed")
	}

	refreshToken, err := jwtpkg.GenerateRefreshJWT(jwtPayload)
	if err != nil {
		log.Printf("Error generating refresh token: %v", err)
		return errorspkg.SendError(c, fiber.StatusInternalServerError, "token_generation_failed")
	}

	return c.Status(fiber.StatusCreated).JSON(resppkg.AuthUserResponse{
		Token:        token,
		RefreshToken: refreshToken,
		Verified:     false,
	})
}

// LoginUser handles user login.
// @Summary Login user
// @Description Login with credentials
// @Tags Authentication
// @Accept json
// @Produce json
// @Param input body dtopkg.LoginUserInput true "Login credentials"
// @Success 200 {object} resppkg.AuthUserResponse "Login successful"
// @Failure 400 {object} resppkg.ErrorResponse "Invalid input"
// @Failure 401 {object} resppkg.ErrorResponse "Invalid credentials"
// @Failure 403 {object} resppkg.ErrorResponse "Email not verified"
// @Failure 500 {object} resppkg.ErrorResponse "Internal server error"
// @Router /api/auth/login [post]
func (h *AuthController) LoginUser(c fiber.Ctx) error {
	var input dtopkg.LoginUserInput
	if err := c.Bind().Body(&input); err != nil {
		return errorspkg.SendError(c, fiber.StatusBadRequest, "invalid_json")
	}

	vd := validator.New()
	if err := vd.Struct(&input); err != nil {
		return errorspkg.SendError(c, fiber.StatusBadRequest, "validation_failed", err.Error())
	}
	ctx := c.Context()

	// Find user
	user, err := h.Store.AuthGetUserByEmailOrUsername(ctx, input.Identifier)
	if err != nil {
		return errorspkg.SendError(c, fiber.StatusUnauthorized, "invalid_credentials")
	}

	// Check password
	if user.Password == "" || !authpkg.CheckPasswordHash(input.Password, user.Password) {
		return errorspkg.SendError(c, fiber.StatusUnauthorized, "invalid_credentials")
	}

	// Generate tokens
	jwtPayload := jwtpkg.TokenPayload{
		UserID:    user.ID,
		Email:     user.Email,
		Role:      string(user.Role),
		Verified:  user.Verified,
		Fullname:  user.Fullname,
		Avatar:    user.Avatar,
		Bio:       user.Bio,
		PostCount: int(user.PostCount),
	}

	token, err := jwtpkg.GenerateJWT(jwtPayload)
	if err != nil {
		return errorspkg.SendError(c, fiber.StatusInternalServerError, "token_generation_failed")
	}
	refreshToken, err := jwtpkg.GenerateRefreshJWT(jwtPayload)
	if err != nil {
		return errorspkg.SendError(c, fiber.StatusInternalServerError, "token_generation_failed")
	}
	// Check if email is verified
	if !user.Verified {
		return c.Status(fiber.StatusForbidden).JSON(resppkg.AuthUserResponse{
			Token:        token,
			RefreshToken: refreshToken,
			Verified:     false,
		})
	}

	return c.JSON(resppkg.AuthUserResponse{
		Token:        token,
		RefreshToken: refreshToken,
		Verified:     true,
	})
}

// VerifyEmail handles email verification with OTP.
// @Summary Verify email
// @Description Verify user email with OTP code
// @Tags Authentication
// @Accept json
// @Produce json
// @Security FullAuth
// @Param input body dtopkg.VerifyEmailInput true "OTP code"
// @Success 200 {object} resppkg.SuccessResponse "Email verified successfully"
// @Failure 400 {object} resppkg.ErrorResponse "Invalid or expired OTP"
// @Failure 500 {object} resppkg.ErrorResponse "Internal server error"
// @Router /api/user/verify-email [post]
func (h *AuthController) VerifyEmail(c fiber.Ctx) error {
	var input dtopkg.VerifyEmailInput
	if err := c.Bind().Body(&input); err != nil {
		return errorspkg.SendError(c, fiber.StatusBadRequest, "invalid_json")
	}

	userID := utilspkg.Locals[string](c, "user_id")
	if userID == "" {
		return errorspkg.SendError(c, fiber.StatusUnauthorized, "unauthorized")
	}
	ctx := c.Context()

	user, err := h.Store.AuthGetUserByID(ctx, userID)
	if err != nil {
		return errorspkg.SendError(c, fiber.StatusNotFound, "user_not_found")
	}

	if user.Verified {
		return errorspkg.SendError(c, fiber.StatusBadRequest, "email_already_verified")
	}

	if !authpkg.VerifyOTP(user.Email, input.OTP) {
		return errorspkg.SendError(c, fiber.StatusBadRequest, "invalid_or_expired_otp")
	}

	if err := h.Store.AuthSetVerified(ctx, dbpkg.AuthSetVerifiedParams{Email: user.Email, Verified: true}); err != nil {
		return errorspkg.SendError(c, fiber.StatusInternalServerError, "verification_failed")
	}

	return c.JSON(resppkg.SuccessResponse{
		Message: "email_verified_successfully",
	})
}

// ResendVerification resends verification email.
// @Summary Resend verification email
// @Description Send a new OTP to user's email
// @Tags Authentication
// @Accept json
// @Produce json
// @Param input body dtopkg.ResendVerificationInput true "Email"
// @Success 200 {object} resppkg.SuccessResponse "Verification email sent"
// @Failure 400 {object} resppkg.ErrorResponse "Invalid input"
// @Failure 404 {object} resppkg.ErrorResponse "User not found"
// @Failure 500 {object} resppkg.ErrorResponse "Internal server error"
// @Router /api/user/resend-verification [post]
func (h *AuthController) ResendVerification(c fiber.Ctx) error {
	var input dtopkg.ResendVerificationInput
	if err := c.Bind().Body(&input); err != nil {
		return errorspkg.SendError(c, fiber.StatusBadRequest, "invalid_json")
	}

	userID := utilspkg.Locals[string](c, "user_id")
	if userID == "" {
		return errorspkg.SendError(c, fiber.StatusUnauthorized, "unauthorized")
	}

	ctx := c.Context()

	user, err := h.Store.AuthGetUserByID(ctx, userID)
	if err != nil {
		return errorspkg.SendError(c, fiber.StatusNotFound, "user_not_found")
	}

	if user.Verified {
		return errorspkg.SendError(c, fiber.StatusBadRequest, "email_already_verified")
	}

	// Generate and send new OTP
	otp := authpkg.GenerateOTP()
	authpkg.StoreOTP(user.Email, otp)
	go func() {
		err := emailpkg.SendEmail(user.Email, "Email Verification", "templates/email_verification.html", fiber.Map{
			"code": otp,
		})
		if err != nil {
			log.Printf("Error sending email: %v", err)
		}
	}()

	return c.JSON(resppkg.SuccessResponse{
		Message: "verification_email_sent",
	})
}

// ForgotPassword handles forgot password request.
// @Summary Forgot password
// @Description Send OTP for password reset
// @Tags Authentication
// @Accept json
// @Produce json
// @Param input body dtopkg.ForgotPasswordInput true "User identifier"
// @Success 200 {object} resppkg.SuccessResponse "Reset code sent"
// @Failure 400 {object} resppkg.ErrorResponse "Invalid input"
// @Failure 500 {object} resppkg.ErrorResponse "Internal server error"
// @Router /api/auth/forgot-password [post]
func (h *AuthController) ForgotPassword(c fiber.Ctx) error {
	var input dtopkg.ForgotPasswordInput
	if err := c.Bind().Body(&input); err != nil {
		return errorspkg.SendError(c, fiber.StatusBadRequest, "invalid_json")
	}
	ctx := c.Context()
	user, err := h.Store.AuthGetUserByEmailOrUsernameForgot(ctx, input.Identifier)

	if err != nil {
		// Don't reveal if user exists
		return c.JSON(resppkg.SuccessResponse{
			Message: "if_exists_reset_code_sent",
		})
	}

	otp := authpkg.GenerateOTP()
	authpkg.StoreOTP(user.Email, otp)

	go func() {
		err := emailpkg.SendEmail(user.Email, "Password Reset", "templates/password_reset.html", fiber.Map{
			"code": otp,
		})
		if err != nil {
			log.Printf("Error sending password reset email: %v", err)
		}
	}()

	return c.JSON(resppkg.SuccessResponse{
		Message: "if_exists_reset_code_sent",
	})
}

// ResetPassword handles password reset with OTP.
// @Summary Reset password
// @Description Reset user password with OTP and new password
// @Tags Authentication
// @Accept json
// @Produce json
// @Param input body dtopkg.ResetPasswordInput true "OTP and new password"
// @Success 200 {object} resppkg.SuccessResponse "Password reset successfully"
// @Failure 400 {object} resppkg.ErrorResponse "Invalid OTP or weak password"
// @Failure 500 {object} resppkg.ErrorResponse "Internal server error"
// @Router /api/auth/reset-password [post]
func (h *AuthController) ResetPassword(c fiber.Ctx) error {
	var input dtopkg.ResetPasswordInput
	if err := c.Bind().Body(&input); err != nil {
		return errorspkg.SendError(c, fiber.StatusBadRequest, "invalid_json")
	}
	ctx := c.Context()

	// Get user
	user, err := h.Store.AuthGetUserByEmailOrUsernameForgot(ctx, input.Identifier)
	if err != nil {
		return errorspkg.SendError(c, fiber.StatusBadRequest, "invalid_credentials")
	}

	if !authpkg.VerifyOTP(user.Email, input.OTP) {
		return errorspkg.SendError(c, fiber.StatusBadRequest, "invalid_or_expired_otp")
	}
	if err := authpkg.ValidatePassword(input.NewPassword); err != nil {
		return errorspkg.SendError(c, fiber.StatusBadRequest, "weak_password", err.Error())
	}

	hashedPassword, err := authpkg.HashPassword(input.NewPassword)
	if err != nil {
		return errorspkg.SendError(c, fiber.StatusInternalServerError, "password_hash_failed")
	}
	if err := h.Store.AuthSetPassword(ctx, dbpkg.AuthSetPasswordParams{ID: user.ID, Password: hashedPassword}); err != nil {
		return errorspkg.SendError(c, fiber.StatusInternalServerError, "password_update_failed")
	}
	return c.JSON(resppkg.SuccessResponse{
		Message: "password_reset_successfully",
	})
}

// ChangePassword handles the change password request for a logged-in user.
// @Summary Change password
// @Description Change password for authenticated user
// @Tags Authentication
// @Accept json
// @Produce json
// @Security FullAuth
// @Param input body dtopkg.ChangePasswordInput true "Password change details"
// @Success 200 {object} resppkg.SuccessResponse "Password changed successfully"
// @Failure 400 {object} resppkg.ErrorResponse "Invalid input or weak password"
// @Failure 401 {object} resppkg.ErrorResponse "Unauthorized or incorrect old password"
// @Failure 500 {object} resppkg.ErrorResponse "Internal server error"
// @Router /api/user/change-password [post]
func (h *AuthController) ChangePassword(c fiber.Ctx) error {
	var input dtopkg.ChangePasswordInput
	if err := c.Bind().Body(&input); err != nil {
		return errorspkg.SendError(c, fiber.StatusBadRequest, "invalid_input")
	}

	vd := validator.New()
	if err := vd.Struct(&input); err != nil {
		return errorspkg.SendError(c, fiber.StatusBadRequest, "validation_failed", err.Error())
	}
	if err := authpkg.ValidatePassword(input.NewPassword); err != nil {
		return errorspkg.SendError(c, fiber.StatusBadRequest, "weak_password", err.Error())
	}

	userID := utilspkg.Locals[string](c, "user_id")
	if userID == "" {
		return errorspkg.SendError(c, fiber.StatusUnauthorized, "unauthorized")
	}
	ctx := c.Context()

	userData, err := h.Store.AuthGetUserByID(ctx, userID)
	if err != nil {
		return errorspkg.SendError(c, fiber.StatusNotFound, "user_not_found")
	}
	if userData.Password == "" || !authpkg.CheckPasswordHash(input.OldPassword, userData.Password) {
		return errorspkg.SendError(c, fiber.StatusUnauthorized, "incorrect_old_password")
	}

	hashedPassword, err := authpkg.HashPassword(input.NewPassword)
	if err != nil {
		return errorspkg.SendError(c, fiber.StatusInternalServerError, "password_hash_failed")
	}

	if err := h.Store.AuthSetPassword(ctx, dbpkg.AuthSetPasswordParams{ID: userData.ID, Password: hashedPassword}); err != nil {
		return errorspkg.SendError(c, fiber.StatusInternalServerError, "password_update_failed")
	}

	return c.JSON(resppkg.SuccessResponse{
		Message: "password_changed_successfully",
	})
}

// RefreshToken handles token refresh.
// @Summary Refresh access token
// @Description Get new access token using refresh token
// @Tags Authentication
// @Accept json
// @Produce json
// @Param input body dtopkg.RefreshTokenInput true "Refresh token"
// @Success 200 {object} resppkg.AuthUserResponse "Token refreshed"
// @Failure 400 {object} resppkg.ErrorResponse "Invalid token"
// @Failure 500 {object} resppkg.ErrorResponse "Internal server error"
// @Router /api/auth/refresh-token [post]
func (h *AuthController) RefreshToken(c fiber.Ctx) error {
	var input dtopkg.RefreshTokenInput
	if err := c.Bind().Body(&input); err != nil {
		return errorspkg.SendError(c, fiber.StatusBadRequest, "invalid_json")
	}

	claims, err := jwtpkg.ValidateRefreshToken(input.RefreshToken)
	if err != nil {
		return errorspkg.SendError(c, fiber.StatusUnauthorized, "invalid_refresh_token")
	}

	var userIDFromClaims string
	if val, ok := claims["user_id"]; ok {
		if num, ok := val.(string); ok {
			userIDFromClaims = string(num)
		}
	}
	jwtPayload := jwtpkg.TokenPayload{
		UserID: userIDFromClaims,
	}
	if val, ok := claims["email"]; ok {
		if str, ok := val.(string); ok {
			jwtPayload.Email = str
		}
	}
	if val, ok := claims["role"]; ok {
		if str, ok := val.(string); ok {
			jwtPayload.Role = str
		}
	}
	if val, ok := claims["verified"]; ok {
		if b, ok := val.(bool); ok {
			jwtPayload.Verified = b
		}
	}
	if val, ok := claims["fullname"]; ok {
		if str, ok := val.(string); ok {
			jwtPayload.Fullname = str
		}
	}
	if val, ok := claims["avatar"]; ok {
		if str, ok := val.(string); ok {
			jwtPayload.Avatar = str
		}
	}
	if val, ok := claims["bio"]; ok {
		if str, ok := val.(string); ok {
			jwtPayload.Bio = &str
		}
	}
	if val, ok := claims["post_count"]; ok {
		if num, ok := val.(float64); ok {
			jwtPayload.PostCount = int(num)
		}
	}

	// Generate new tokens
	token, err := jwtpkg.GenerateJWT(jwtPayload)
	if err != nil {
		return errorspkg.SendError(c, fiber.StatusInternalServerError, "token_generation_failed")
	}
	newRefreshToken, err := jwtpkg.GenerateRefreshJWT(jwtPayload)
	if err != nil {
		return errorspkg.SendError(c, fiber.StatusInternalServerError, "token_generation_failed")
	}

	return c.JSON(resppkg.AuthUserResponse{
		Token:        token,
		RefreshToken: newRefreshToken,
	})
}

// Logout handles user logout.
// @Summary Logout
// @Description Logout user (client should clear tokens)
// @Tags Authentication
// @Accept json
// @Produce json
// @Security FullAuth
// @Success 200 {object} resppkg.SuccessResponse "Logged out successfully"
// @Router /api/auth/logout [post]
func (h *AuthController) Logout(c fiber.Ctx) error {
	// In stateless JWT, logout is handled on client side
	// If using token blacklist/database storage, invalidate token here
	return c.JSON(resppkg.SuccessResponse{
		Message: "logged_out_successfully",
	})
}

// ============================================================================
// Auth Availability Check Endpoints (auto-generated from register_fields)
// ============================================================================
// CheckEmailAvailability checks if a email is already taken.
// @Summary Check email availability
// @Tags Auth
// @Produce json
// @Param email query string true "email to check"
// @Success 200 {object} resppkg.SuccessResponse
// @Failure 409 {object} resppkg.ErrorResponse
// @Router /api/auth/check-email [get]
func (h *AuthController) CheckEmailAvailability(c fiber.Ctx) error {
	email := utilspkg.Query[string](c, "email")
	if email == "" {
		return errorspkg.SendError(c, fiber.StatusBadRequest, "email_required")
	}

	ctx := c.Context()

	if _, err := h.Store.AuthGetUserByEmail(ctx, email); err == nil {
		return errorspkg.SendError(c, fiber.StatusConflict, "email_already_exists")
	}

	return c.Status(fiber.StatusOK).JSON(resppkg.SuccessResponse{Message: "email_available"})
}

// CheckUsernameAvailability checks if a username is already taken.
// @Summary Check username availability
// @Tags Auth
// @Produce json
// @Param username query string true "username to check"
// @Success 200 {object} resppkg.SuccessResponse
// @Failure 409 {object} resppkg.ErrorResponse
// @Router /api/auth/check-username [get]
func (h *AuthController) CheckUsernameAvailability(c fiber.Ctx) error {
	username := utilspkg.Query[string](c, "username")
	if username == "" {
		return errorspkg.SendError(c, fiber.StatusBadRequest, "username_required")
	}

	ctx := c.Context()

	if _, err := h.Store.AuthGetUserByUsername(ctx, username); err == nil {
		return errorspkg.SendError(c, fiber.StatusConflict, "username_already_exists")
	}

	return c.Status(fiber.StatusOK).JSON(resppkg.SuccessResponse{Message: "username_available"})
}

// CheckPhoneAvailability checks if a phone is already taken.
// @Summary Check phone availability
// @Tags Auth
// @Produce json
// @Param phone query string true "phone to check"
// @Success 200 {object} resppkg.SuccessResponse
// @Failure 409 {object} resppkg.ErrorResponse
// @Router /api/auth/check-phone [get]
func (h *AuthController) CheckPhoneAvailability(c fiber.Ctx) error {
	phone := utilspkg.Query[string](c, "phone")
	if phone == "" {
		return errorspkg.SendError(c, fiber.StatusBadRequest, "phone_required")
	}

	ctx := c.Context()

	if _, err := h.Store.AuthGetUserByPhone(ctx, &phone); err == nil {
		return errorspkg.SendError(c, fiber.StatusConflict, "phone_already_exists")
	}

	return c.Status(fiber.StatusOK).JSON(resppkg.SuccessResponse{Message: "phone_available"})
}
