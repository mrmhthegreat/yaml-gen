package auth

import (
	"github.com/gin-gonic/gin"
	"log"
	"net/http"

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
func (h *WebAuthHandler) SignupPage(c *gin.Context) {
	if utilspkg.SessionGet(c, "authenticated") == true {
		c.Redirect(http.StatusFound, "/dashboard")
		return
	}
	renderContext := gin.H{}
	// translation := i18npkg.MergeMaps(
	//   i18npkg.TranslateMap(c, config.BasicEveryTranslations),
	//   i18npkg.TranslateMap(c, config.BasicAuthTranslations),
	// )
	// transJSON, _ := sonic.Marshal(translation)
	// renderContext["trans"] = string(transJSON)
	renderContext["csrfToken"] = utilspkg.CSRFToken(c, "csrf")

	utilspkg.Render(c, "basic/signup", renderContext)
	return
}

// HandleSignup processes the signup form
func (h *WebAuthHandler) HandleSignup(c *gin.Context) {
	store := h.Store

	var input dtopkg.RegisterUserInput
	if err := utilspkg.BindBody(c, &input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_input"})
		return
	}

	// Check uniqueness for fields that require it
	if _, err := store.AuthGetUserByEmail(c.Request.Context(), input.Email); err == nil {
		c.JSON(http.StatusConflict, gin.H{"email": true})
		return
	}
	if _, err := store.AuthGetUserByUsername(c.Request.Context(), input.Username); err == nil {
		c.JSON(http.StatusConflict, gin.H{"username": true})
		return
	}
	if input.Phone != nil {
		if _, err := store.AuthGetUserByPhone(c.Request.Context(), input.Phone); err == nil {
			c.JSON(http.StatusConflict, gin.H{"phone": true})
			return
		}
	}

	hashedPassword, err := authpkg.HashPassword(input.Password)
	if err != nil {
		utilspkg.SetHeader(c, "HX-Redirect", "/server-error")
		c.JSON(http.StatusInternalServerError, gin.H{})
		return
	}
	var profile_imagePath string // the web form has no upload: the column default is used
	_ = profile_imagePath
	u, err := store.AuthCreateUser(c.Request.Context(), dbpkg.AuthCreateUserParams{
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
		c.JSON(http.StatusInternalServerError, gin.H{})
		return
	}
	// Send verification OTP
	otp := authpkg.GenerateOTP()
	authpkg.StoreOTP(u.Email, otp)
	go func() {
		if err := emailpkg.SendEmail(u.Email, "Email Verification", "templates/email_verification.html", gin.H{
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
	c.JSON(http.StatusOK, gin.H{})
	return
}

// LoginPage renders the login page
func (h *WebAuthHandler) LoginPage(c *gin.Context) {

	// Redirect already-authenticated users
	if utilspkg.SessionGet(c, "authenticated") == true {
		userID, _ := utilspkg.SessionGet(c, "user_id").(string)
		if userID != "" {
			store := h.Store
			user, uerr := store.AuthGetUserByID(c.Request.Context(), userID)
			if uerr == nil {
				c.Redirect(http.StatusFound, rbacpkg.GetDashboardBasePath(string(user.Role)))
				return
			}
			utilspkg.SessionDestroy(c)
		}
	}
	renderContext := gin.H{}
	// translation := i18npkg.MergeMaps(
	//   i18npkg.TranslateMap(c, config.BasicEveryTranslations),
	//   i18npkg.TranslateMap(c, config.BasicAuthTranslations),
	// )
	// transJSON, _ := sonic.Marshal(translation)
	// renderContext["trans"] = string(transJSON)
	renderContext["csrfToken"] = utilspkg.CSRFToken(c, "csrf")

	utilspkg.Render(c, "basic/signin", renderContext)
	return
}

// HandleLogin processes the login form
func (h *WebAuthHandler) HandleLogin(c *gin.Context) {
	var input dtopkg.LoginUserInput
	if err := utilspkg.BindBody(c, &input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_input"})
		return
	}
	store := h.Store
	user, err := store.AuthGetUserByEmailOrUsername(c.Request.Context(), input.Identifier)
	if err != nil {
		c.JSON(http.StatusForbidden, gin.H{"identifier": true})
		return
	}

	if user.AuthProvider != "local" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "use_" + user.AuthProvider + "_login"})
		return
	}

	if user.Password == "" || !authpkg.CheckPasswordHash(input.Password, user.Password) {
		c.JSON(http.StatusForbidden, gin.H{"password": true})
		return
	}
	if !user.Verified {
		c.JSON(http.StatusForbidden, gin.H{"error": "email_not_verified"})
		return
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
	c.JSON(http.StatusOK, gin.H{})
	return
}

// HandleLogout destroys the session and redirects to login
func (h *WebAuthHandler) HandleLogout(c *gin.Context) {
	utilspkg.SessionDestroy(c)
	c.Redirect(http.StatusFound, "/login")
	return
}

// VerifyEmailPage renders the email verification page
func (h *WebAuthHandler) VerifyEmailPage(c *gin.Context) {
	if utilspkg.SessionGet(c, "authenticated") != true {
		c.Redirect(http.StatusFound, "/login")
		return
	}
	email := utilspkg.Query[string](c, "email")
	renderContext := gin.H{}
	renderContext["email"] = email
	// translation := i18npkg.MergeMaps(
	//   i18npkg.TranslateMap(c, config.BasicEveryTranslations),
	//   i18npkg.TranslateMap(c, config.BasicAuthTranslations),
	// )
	// transJSON, _ := sonic.Marshal(translation)
	// renderContext["trans"] = string(transJSON)
	renderContext["csrfToken"] = utilspkg.CSRFToken(c, "csrf")

	utilspkg.Render(c, "basic/verify_email", renderContext)
	return
}

// HandleVerifyEmail processes the OTP submitted on the verification page
func (h *WebAuthHandler) HandleVerifyEmail(c *gin.Context) {
	var input dtopkg.VerifyEmailInput
	if err := utilspkg.BindBody(c, &input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_input"})
		return
	}
	userID, ok := utilspkg.SessionGet(c, "user_id").(string)
	if !ok || userID == "" {
		c.Redirect(http.StatusFound, "/login")
		return
	}
	store := h.Store
	user, err := store.AuthGetUserByID(c.Request.Context(), userID)
	if err != nil {
		c.Redirect(http.StatusFound, "/login")
		return
	}
	if user.Verified {
		c.JSON(http.StatusBadRequest, gin.H{"error": "already_verified"})
		return
	}

	if !authpkg.VerifyOTP(user.Email, input.OTP) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_otp"})
		return
	}

	if err := store.AuthSetVerified(c.Request.Context(), dbpkg.AuthSetVerifiedParams{Email: user.Email, Verified: true}); err != nil {
		utilspkg.SetHeader(c, "HX-Redirect", "/server-error")
		c.JSON(http.StatusInternalServerError, gin.H{})
		return
	}
	authpkg.DeleteOTP(user.Email)
	utilspkg.SessionSet(c, "is_verified", true)

	utilspkg.SetHeader(c, "HX-Redirect", "/dashboard")
	c.JSON(http.StatusOK, gin.H{})
	return
}

// ForgotPasswordPage renders the forgot password page
func (h *WebAuthHandler) ForgotPasswordPage(c *gin.Context) {
	renderContext := gin.H{}
	// translation := i18npkg.MergeMaps(
	//   i18npkg.TranslateMap(c, config.BasicEveryTranslations),
	//   i18npkg.TranslateMap(c, config.BasicAuthTranslations),
	// )
	// transJSON, _ := sonic.Marshal(translation)
	// renderContext["trans"] = string(transJSON)
	renderContext["csrfToken"] = utilspkg.CSRFToken(c, "csrf")

	utilspkg.Render(c, "basic/reset_password_confirm", renderContext)
	return
}

// HandleForgotPassword sends a password-reset OTP to the user
func (h *WebAuthHandler) HandleForgotPassword(c *gin.Context) {
	var input dtopkg.ForgotPasswordInput
	if err := utilspkg.BindBody(c, &input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_input"})
		return
	}
	store := h.Store
	user, err := store.AuthGetUserByEmailOrUsernameForgot(c.Request.Context(), input.Identifier)

	if err != nil {
		// Don't reveal whether the account exists
		c.JSON(http.StatusOK, gin.H{})
		return
	}

	if user.AuthProvider != "local" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "use_" + user.AuthProvider + "_login"})
		return
	}

	otp := authpkg.GenerateOTP()
	authpkg.StoreOTP(user.Email, otp)
	go func() {
		if err := emailpkg.SendEmail(user.Email, "Password Reset", "templates/password_reset.html", gin.H{
			"code": otp,
		}); err != nil {
			log.Printf("Error sending reset email: %v", err)
		}
	}()
	utilspkg.SessionSet(c, "otpemail", user.Email)

	utilspkg.SetHeader(c, "HX-Redirect", "/auth/reset-password")
	c.JSON(http.StatusOK, gin.H{})
	return
}

// ResetPasswordView renders the password reset confirmation page
func (h *WebAuthHandler) ResetPasswordView(c *gin.Context) {
	email := utilspkg.SessionGet(c, "otpemail")
	if email == nil {
		c.Redirect(http.StatusFound, "/login")
		return
	}
	store := h.Store
	user, err := store.AuthGetUserByEmail(c.Request.Context(), email.(string))
	if err != nil {
		utilspkg.SessionSet(c, "otpemail", nil)
		c.Redirect(http.StatusFound, "/login")
		return
	}

	renderContext := gin.H{}
	// translation := i18npkg.MergeMaps(
	//   i18npkg.TranslateMap(c, config.BasicEveryTranslations),
	//   i18npkg.TranslateMap(c, config.BasicAuthTranslations),
	// )
	// transJSON, _ := sonic.Marshal(translation)
	// renderContext["trans"] = string(transJSON)
	renderContext["csrfToken"] = utilspkg.CSRFToken(c, "csrf")
	renderContext["email"] = user.Email

	utilspkg.Render(c, "basic/reset_password_confirm", renderContext)
	return
}

// HandleResetPassword applies the new password after OTP verification
func (h *WebAuthHandler) HandleResetPassword(c *gin.Context) {
	var input dtopkg.ResetPasswordInput
	if err := utilspkg.BindBody(c, &input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_input"})
		return
	}

	store := h.Store
	user, err := store.AuthGetUserByEmailOrUsernameForgot(c.Request.Context(), input.Identifier)

	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_credentials"})
		return
	}

	if !authpkg.VerifyOTP(user.Email, input.OTP) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_otp"})
		return
	}

	hashedPassword, err := authpkg.HashPassword(input.NewPassword)
	if err != nil {
		utilspkg.SetHeader(c, "HX-Redirect", "/server-error")
		c.JSON(http.StatusInternalServerError, gin.H{})
		return
	}

	if err := store.AuthSetPassword(c.Request.Context(), dbpkg.AuthSetPasswordParams{ID: user.ID, Password: hashedPassword}); err != nil {
		utilspkg.SetHeader(c, "HX-Redirect", "/server-error")
		c.JSON(http.StatusInternalServerError, gin.H{})
		return
	}

	authpkg.DeleteOTP(user.Email)
	utilspkg.SessionSet(c, "otpemail", nil)

	utilspkg.SetHeader(c, "HX-Redirect", "/login")
	c.JSON(http.StatusOK, gin.H{})
	return
}
