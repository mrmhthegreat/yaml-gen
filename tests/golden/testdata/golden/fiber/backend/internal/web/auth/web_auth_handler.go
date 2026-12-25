package auth

import (
	"log"

	"github.com/gofiber/fiber/v3"

	authpkg "sandbox/backend/pkg/auth"
	i18npkg "sandbox/backend/pkg/i18n"
	utilspkg "sandbox/backend/pkg/utils"
	dbpkg "sandbox/shared/db"
	dtopkg "sandbox/shared/dto"
	emailpkg "sandbox/shared/email"
	rbacpkg "sandbox/shared/rbac"
	repopkg "sandbox/shared/repository"
)

// authOptString maps "" to NULL (nil) for optional sqlc params.
func authOptString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

type WebAuthHandler struct {
	Store *repopkg.Store // sqlc store, passed in by routes (like the API controllers)
}

// NewWebAuthHandler creates a new WebAuthHandler
func NewWebAuthHandler(store *repopkg.Store) *WebAuthHandler {
	return &WebAuthHandler{Store: store}
}

// SignupPage renders the signup / registration page
func (h *WebAuthHandler) SignupPage(c fiber.Ctx) error {
	if utilspkg.SessionGet(c, "authenticated") == true {
		return c.Redirect().To("/dashboard")
	}
	renderContext := fiber.Map{}
	// translation := i18npkg.MergeMaps(
	//   i18npkg.TranslateMap(c, config.BasicEveryTranslations),
	//   i18npkg.TranslateMap(c, config.BasicAuthTranslations),
	// )
	// transJSON, _ := sonic.Marshal(translation)
	// renderContext["trans"] = string(transJSON)
	renderContext["csrfToken"] = utilspkg.CSRFToken(c, "csrf")

	return utilspkg.Render(c, "basic/signup", renderContext)
}

// HandleSignup processes the signup form
func (h *WebAuthHandler) HandleSignup(c fiber.Ctx) error {
	store := h.Store

	var input dtopkg.RegisterUserInput
	if err := utilspkg.BindBody(c, &input); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid_input"})
	}

	// Check uniqueness for fields that require it
	if _, err := store.AuthGetUserByEmail(c.Context(), input.Email); err == nil {
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{"email": true})
	}
	if _, err := store.AuthGetUserByUsername(c.Context(), input.Username); err == nil {
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{"username": true})
	}
	if input.Phone != nil {
		if _, err := store.AuthGetUserByPhone(c.Context(), input.Phone); err == nil {
			return c.Status(fiber.StatusConflict).JSON(fiber.Map{"phone": true})
		}
	}

	hashedPassword, err := authpkg.HashPassword(input.Password)
	if err != nil {
		utilspkg.SetHeader(c, "HX-Redirect", "/server-error")
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{})
	}
	var profile_imagePath string // the web form has no upload: the column default is used
	_ = profile_imagePath
	u, err := store.AuthCreateUser(c.Context(), dbpkg.AuthCreateUserParams{
		Email:    input.Email,
		Username: input.Username,
		Fullname: input.Fullname,
		Phone:    input.Phone,
		Avatar:   authOptString(profile_imagePath),
		Password: hashedPassword,
	})
	if err != nil {
		log.Printf("Error creating user: %v", err)
		utilspkg.SetHeader(c, "HX-Redirect", "/server-error")
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{})
	}
	// Send verification OTP
	otp := authpkg.GenerateOTP()
	authpkg.StoreOTP(u.Email, otp)
	go func() {
		if err := emailpkg.SendEmail(u.Email, "Email Verification", "templates/email_verification.html", fiber.Map{
			"code": otp,
		}); err != nil {
			log.Printf("Error sending verification email: %v", err)
		}
	}()
	utilspkg.SessionSet(c, "authenticated", true)
	utilspkg.SessionSet(c, "user_id", u.ID)
	utilspkg.SessionSet(c, "is_verified", false)
	utilspkg.SessionSet(c, "role", string(u.Role))
	utilspkg.SessionSet(c, "email", u.Email)
	utilspkg.SessionSet(c, "fullname", u.Fullname)
	utilspkg.SessionSet(c, "avatar", u.Avatar)
	utilspkg.SessionSet(c, "bio", u.Bio)
	utilspkg.SessionSet(c, "post_count", u.PostCount)

	utilspkg.SetHeader(c, "HX-Redirect", "/dashboard")
	return c.Status(fiber.StatusOK).JSON(fiber.Map{})
}

// LoginPage renders the login page
func (h *WebAuthHandler) LoginPage(c fiber.Ctx) error {

	// Redirect already-authenticated users
	if utilspkg.SessionGet(c, "authenticated") == true {
		userID, _ := utilspkg.SessionGet(c, "user_id").(string)
		if userID != "" {
			store := h.Store
			user, uerr := store.AuthGetUserByID(c.Context(), userID)
			if uerr == nil {
				return c.Redirect().To(rbacpkg.GetDashboardBasePath(string(user.Role)))
			}
			utilspkg.SessionDestroy(c)
		}
	}
	renderContext := fiber.Map{}
	// translation := i18npkg.MergeMaps(
	//   i18npkg.TranslateMap(c, config.BasicEveryTranslations),
	//   i18npkg.TranslateMap(c, config.BasicAuthTranslations),
	// )
	// transJSON, _ := sonic.Marshal(translation)
	// renderContext["trans"] = string(transJSON)
	renderContext["csrfToken"] = utilspkg.CSRFToken(c, "csrf")

	return utilspkg.Render(c, "basic/signin", renderContext)
}

// HandleLogin processes the login form
func (h *WebAuthHandler) HandleLogin(c fiber.Ctx) error {
	var input dtopkg.LoginUserInput
	if err := utilspkg.BindBody(c, &input); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid_input"})
	}
	store := h.Store
	user, err := store.AuthGetUserByEmailOrUsername(c.Context(), input.Identifier)
	if err != nil {
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"identifier": true})
	}

	if user.AuthProvider != "local" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "use_" + user.AuthProvider + "_login"})
	}

	if user.Password == "" || !authpkg.CheckPasswordHash(input.Password, user.Password) {
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"password": true})
	}
	if !user.Verified {
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "email_not_verified"})
	}
	utilspkg.SessionDestroy(c) // Regenerate session ID to prevent fixation attacks
	utilspkg.SessionSet(c, "authenticated", true)
	utilspkg.SessionSet(c, "user_id", user.ID)
	utilspkg.SessionSet(c, "is_verified", user.Verified)
	utilspkg.SessionSet(c, "role", string(user.Role))
	utilspkg.SessionSet(c, "email", user.Email)
	utilspkg.SessionSet(c, "fullname", user.Fullname)
	utilspkg.SessionSet(c, "avatar", user.Avatar)
	utilspkg.SessionSet(c, "bio", user.Bio)
	utilspkg.SessionSet(c, "post_count", user.PostCount)
	utilspkg.SetHeader(c, "HX-Redirect", rbacpkg.GetDashboardBasePath(string(user.Role)))
	return c.Status(fiber.StatusOK).JSON(fiber.Map{})
}

// HandleLogout destroys the session and redirects to login
func (h *WebAuthHandler) HandleLogout(c fiber.Ctx) error {
	utilspkg.SessionDestroy(c)
	return c.Redirect().To("/login")
}

// VerifyEmailPage renders the email verification page
func (h *WebAuthHandler) VerifyEmailPage(c fiber.Ctx) error {
	if utilspkg.SessionGet(c, "authenticated") != true {
		return c.Redirect().To("/login")
	}
	email := utilspkg.Query[string](c, "email")
	renderContext := fiber.Map{}
	renderContext["email"] = email
	// translation := i18npkg.MergeMaps(
	//   i18npkg.TranslateMap(c, config.BasicEveryTranslations),
	//   i18npkg.TranslateMap(c, config.BasicAuthTranslations),
	// )
	// transJSON, _ := sonic.Marshal(translation)
	// renderContext["trans"] = string(transJSON)
	renderContext["csrfToken"] = utilspkg.CSRFToken(c, "csrf")

	return utilspkg.Render(c, "basic/verify_email", renderContext)
}

// HandleVerifyEmail processes the OTP submitted on the verification page
func (h *WebAuthHandler) HandleVerifyEmail(c fiber.Ctx) error {
	var input dtopkg.VerifyEmailInput
	if err := utilspkg.BindBody(c, &input); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid_input"})
	}
	userID, ok := utilspkg.SessionGet(c, "user_id").(string)
	if !ok || userID == "" {
		return c.Redirect().To("/login")
	}
	store := h.Store
	user, err := store.AuthGetUserByID(c.Context(), userID)
	if err != nil {
		return c.Redirect().To("/login")
	}
	if user.Verified {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "already_verified"})
	}

	if !authpkg.VerifyOTP(user.Email, input.OTP) {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid_otp"})
	}

	if err := store.AuthSetVerified(c.Context(), dbpkg.AuthSetVerifiedParams{Email: user.Email, Verified: true}); err != nil {
		utilspkg.SetHeader(c, "HX-Redirect", "/server-error")
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{})
	}
	authpkg.DeleteOTP(user.Email)
	utilspkg.SessionSet(c, "is_verified", true)

	utilspkg.SetHeader(c, "HX-Redirect", "/dashboard")
	return c.Status(fiber.StatusOK).JSON(fiber.Map{})
}

// ForgotPasswordPage renders the forgot password page
func (h *WebAuthHandler) ForgotPasswordPage(c fiber.Ctx) error {
	renderContext := fiber.Map{}
	// translation := i18npkg.MergeMaps(
	//   i18npkg.TranslateMap(c, config.BasicEveryTranslations),
	//   i18npkg.TranslateMap(c, config.BasicAuthTranslations),
	// )
	// transJSON, _ := sonic.Marshal(translation)
	// renderContext["trans"] = string(transJSON)
	renderContext["csrfToken"] = utilspkg.CSRFToken(c, "csrf")

	return utilspkg.Render(c, "basic/reset_password_confirm", renderContext)
}

// HandleForgotPassword sends a password-reset OTP to the user
func (h *WebAuthHandler) HandleForgotPassword(c fiber.Ctx) error {
	var input dtopkg.ForgotPasswordInput
	if err := utilspkg.BindBody(c, &input); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid_input"})
	}
	store := h.Store
	user, err := store.AuthGetUserByEmailOrUsernameForgot(c.Context(), input.Identifier)

	if err != nil {
		// Don't reveal whether the account exists
		return c.Status(fiber.StatusOK).JSON(fiber.Map{})
	}

	if user.AuthProvider != "local" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "use_" + user.AuthProvider + "_login"})
	}

	otp := authpkg.GenerateOTP()
	authpkg.StoreOTP(user.Email, otp)
	go func() {
		if err := emailpkg.SendEmail(user.Email, "Password Reset", "templates/password_reset.html", fiber.Map{
			"code": otp,
		}); err != nil {
			log.Printf("Error sending reset email: %v", err)
		}
	}()
	utilspkg.SessionSet(c, "otpemail", user.Email)

	utilspkg.SetHeader(c, "HX-Redirect", "/auth/reset-password")
	return c.Status(fiber.StatusOK).JSON(fiber.Map{})
}

// ResetPasswordView renders the password reset confirmation page
func (h *WebAuthHandler) ResetPasswordView(c fiber.Ctx) error {
	email := utilspkg.SessionGet(c, "otpemail")
	if email == nil {
		return c.Redirect().To("/login")
	}
	store := h.Store
	user, err := store.AuthGetUserByEmail(c.Context(), email.(string))
	if err != nil {
		utilspkg.SessionSet(c, "otpemail", nil)
		return c.Redirect().To("/login")
	}

	renderContext := fiber.Map{}
	// translation := i18npkg.MergeMaps(
	//   i18npkg.TranslateMap(c, config.BasicEveryTranslations),
	//   i18npkg.TranslateMap(c, config.BasicAuthTranslations),
	// )
	// transJSON, _ := sonic.Marshal(translation)
	// renderContext["trans"] = string(transJSON)
	renderContext["csrfToken"] = utilspkg.CSRFToken(c, "csrf")
	renderContext["email"] = user.Email

	return utilspkg.Render(c, "basic/reset_password_confirm", renderContext)
}

// HandleResetPassword applies the new password after OTP verification
func (h *WebAuthHandler) HandleResetPassword(c fiber.Ctx) error {
	var input dtopkg.ResetPasswordInput
	if err := utilspkg.BindBody(c, &input); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid_input"})
	}

	store := h.Store
	user, err := store.AuthGetUserByEmailOrUsernameForgot(c.Context(), input.Identifier)

	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid_credentials"})
	}

	if !authpkg.VerifyOTP(user.Email, input.OTP) {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid_otp"})
	}

	hashedPassword, err := authpkg.HashPassword(input.NewPassword)
	if err != nil {
		utilspkg.SetHeader(c, "HX-Redirect", "/server-error")
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{})
	}

	if err := store.AuthSetPassword(c.Context(), dbpkg.AuthSetPasswordParams{ID: user.ID, Password: hashedPassword}); err != nil {
		utilspkg.SetHeader(c, "HX-Redirect", "/server-error")
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{})
	}

	authpkg.DeleteOTP(user.Email)
	utilspkg.SessionSet(c, "otpemail", nil)

	utilspkg.SetHeader(c, "HX-Redirect", "/login")
	return c.Status(fiber.StatusOK).JSON(fiber.Map{})
}
