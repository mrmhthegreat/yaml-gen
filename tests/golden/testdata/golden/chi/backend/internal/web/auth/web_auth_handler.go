package auth

import (
	"github.com/go-chi/chi/v5"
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
func (h *WebAuthHandler) SignupPage(w http.ResponseWriter, r *http.Request) {
	if utilspkg.SessionGet(r, "authenticated") == true {
		http.Redirect(w, r, "/dashboard", http.StatusFound)
		return
	}
	renderContext := map[string]any{}
	// translation := i18npkg.MergeMaps(
	//   i18npkg.TranslateMap(r, config.BasicEveryTranslations),
	//   i18npkg.TranslateMap(r, config.BasicAuthTranslations),
	// )
	// transJSON, _ := sonic.Marshal(translation)
	// renderContext["trans"] = string(transJSON)
	renderContext["csrfToken"] = utilspkg.CSRFToken(r, "csrf")

	utilspkg.Render(w, "basic/signup", renderContext)
	return
}

// HandleSignup processes the signup form
func (h *WebAuthHandler) HandleSignup(w http.ResponseWriter, r *http.Request) {
	store := h.Store

	var input dtopkg.RegisterUserInput
	if err := utilspkg.BindBody(r, &input); err != nil {
		utilspkg.JSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_input"})
		return
	}

	// Check uniqueness for fields that require it
	if _, err := store.AuthGetUserByEmail(r.Context(), input.Email); err == nil {
		utilspkg.JSON(w, http.StatusConflict, map[string]any{"email": true})
		return
	}
	if _, err := store.AuthGetUserByUsername(r.Context(), input.Username); err == nil {
		utilspkg.JSON(w, http.StatusConflict, map[string]any{"username": true})
		return
	}
	if input.Phone != nil {
		if _, err := store.AuthGetUserByPhone(r.Context(), input.Phone); err == nil {
			utilspkg.JSON(w, http.StatusConflict, map[string]any{"phone": true})
			return
		}
	}

	hashedPassword, err := authpkg.HashPassword(input.Password)
	if err != nil {
		utilspkg.SetHeader(w, "HX-Redirect", "/server-error")
		utilspkg.JSON(w, http.StatusInternalServerError, map[string]any{})
		return
	}
	var profile_imagePath string // the web form has no upload: the column default is used
	_ = profile_imagePath
	u, err := store.AuthCreateUser(r.Context(), dbpkg.AuthCreateUserParams{
		Email:    input.Email,
		Username: input.Username,
		Fullname: input.Fullname,
		Phone:    input.Phone,
		Avatar:   authOptString(profile_imagePath),
		Password: hashedPassword,
	})
	if err != nil {
		log.Printf("Error creating user: %v", err)
		utilspkg.SetHeader(w, "HX-Redirect", "/server-error")
		utilspkg.JSON(w, http.StatusInternalServerError, map[string]any{})
		return
	}
	// Send verification OTP
	otp := authpkg.GenerateOTP()
	authpkg.StoreOTP(u.Email, otp)
	go func() {
		if err := emailpkg.SendEmail(u.Email, "Email Verification", "templates/email_verification.html", map[string]any{
			"code": otp,
		}); err != nil {
			log.Printf("Error sending verification email: %v", err)
		}
	}()
	utilspkg.SessionSet(r, "authenticated", true)
	utilspkg.SessionSet(r, "user_id", u.ID)
	utilspkg.SessionSet(r, "is_verified", false)
	utilspkg.SessionSet(r, "role", string(u.Role))
	utilspkg.SessionSet(r, "email", u.Email)
	utilspkg.SessionSet(r, "fullname", u.Fullname)
	utilspkg.SessionSet(r, "avatar", u.Avatar)
	utilspkg.SessionSet(r, "bio", u.Bio)
	utilspkg.SessionSet(r, "post_count", u.PostCount)

	utilspkg.SetHeader(w, "HX-Redirect", "/dashboard")
	utilspkg.JSON(w, http.StatusOK, map[string]any{})
	return
}

// LoginPage renders the login page
func (h *WebAuthHandler) LoginPage(w http.ResponseWriter, r *http.Request) {

	// Redirect already-authenticated users
	if utilspkg.SessionGet(r, "authenticated") == true {
		userID, _ := utilspkg.SessionGet(r, "user_id").(string)
		if userID != "" {
			store := h.Store
			user, uerr := store.AuthGetUserByID(r.Context(), userID)
			if uerr == nil {
				http.Redirect(w, r, rbacpkg.GetDashboardBasePath(string(user.Role)), http.StatusFound)
				return
			}
			utilspkg.SessionDestroy(r)
		}
	}
	renderContext := map[string]any{}
	// translation := i18npkg.MergeMaps(
	//   i18npkg.TranslateMap(r, config.BasicEveryTranslations),
	//   i18npkg.TranslateMap(r, config.BasicAuthTranslations),
	// )
	// transJSON, _ := sonic.Marshal(translation)
	// renderContext["trans"] = string(transJSON)
	renderContext["csrfToken"] = utilspkg.CSRFToken(r, "csrf")

	utilspkg.Render(w, "basic/signin", renderContext)
	return
}

// HandleLogin processes the login form
func (h *WebAuthHandler) HandleLogin(w http.ResponseWriter, r *http.Request) {
	var input dtopkg.LoginUserInput
	if err := utilspkg.BindBody(r, &input); err != nil {
		utilspkg.JSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_input"})
		return
	}
	store := h.Store
	user, err := store.AuthGetUserByEmailOrUsername(r.Context(), input.Identifier)
	if err != nil {
		utilspkg.JSON(w, http.StatusForbidden, map[string]any{"identifier": true})
		return
	}

	if user.AuthProvider != "local" {
		utilspkg.JSON(w, http.StatusBadRequest, map[string]any{"error": "use_" + user.AuthProvider + "_login"})
		return
	}

	if user.Password == "" || !authpkg.CheckPasswordHash(input.Password, user.Password) {
		utilspkg.JSON(w, http.StatusForbidden, map[string]any{"password": true})
		return
	}
	if !user.Verified {
		utilspkg.JSON(w, http.StatusForbidden, map[string]any{"error": "email_not_verified"})
		return
	}
	utilspkg.SessionDestroy(r) // Regenerate session ID to prevent fixation attacks
	utilspkg.SessionSet(r, "authenticated", true)
	utilspkg.SessionSet(r, "user_id", user.ID)
	utilspkg.SessionSet(r, "is_verified", user.Verified)
	utilspkg.SessionSet(r, "role", string(user.Role))
	utilspkg.SessionSet(r, "email", user.Email)
	utilspkg.SessionSet(r, "fullname", user.Fullname)
	utilspkg.SessionSet(r, "avatar", user.Avatar)
	utilspkg.SessionSet(r, "bio", user.Bio)
	utilspkg.SessionSet(r, "post_count", user.PostCount)
	utilspkg.SetHeader(w, "HX-Redirect", rbacpkg.GetDashboardBasePath(string(user.Role)))
	utilspkg.JSON(w, http.StatusOK, map[string]any{})
	return
}

// HandleLogout destroys the session and redirects to login
func (h *WebAuthHandler) HandleLogout(w http.ResponseWriter, r *http.Request) {
	utilspkg.SessionDestroy(r)
	http.Redirect(w, r, "/login", http.StatusFound)
	return
}

// VerifyEmailPage renders the email verification page
func (h *WebAuthHandler) VerifyEmailPage(w http.ResponseWriter, r *http.Request) {
	if utilspkg.SessionGet(r, "authenticated") != true {
		http.Redirect(w, r, "/login", http.StatusFound)
		return
	}
	email := utilspkg.Query[string](r, "email")
	renderContext := map[string]any{}
	renderContext["email"] = email
	// translation := i18npkg.MergeMaps(
	//   i18npkg.TranslateMap(r, config.BasicEveryTranslations),
	//   i18npkg.TranslateMap(r, config.BasicAuthTranslations),
	// )
	// transJSON, _ := sonic.Marshal(translation)
	// renderContext["trans"] = string(transJSON)
	renderContext["csrfToken"] = utilspkg.CSRFToken(r, "csrf")

	utilspkg.Render(w, "basic/verify_email", renderContext)
	return
}

// HandleVerifyEmail processes the OTP submitted on the verification page
func (h *WebAuthHandler) HandleVerifyEmail(w http.ResponseWriter, r *http.Request) {
	var input dtopkg.VerifyEmailInput
	if err := utilspkg.BindBody(r, &input); err != nil {
		utilspkg.JSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_input"})
		return
	}
	userID, ok := utilspkg.SessionGet(r, "user_id").(string)
	if !ok || userID == "" {
		http.Redirect(w, r, "/login", http.StatusFound)
		return
	}
	store := h.Store
	user, err := store.AuthGetUserByID(r.Context(), userID)
	if err != nil {
		http.Redirect(w, r, "/login", http.StatusFound)
		return
	}
	if user.Verified {
		utilspkg.JSON(w, http.StatusBadRequest, map[string]any{"error": "already_verified"})
		return
	}

	if !authpkg.VerifyOTP(user.Email, input.OTP) {
		utilspkg.JSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_otp"})
		return
	}

	if err := store.AuthSetVerified(r.Context(), dbpkg.AuthSetVerifiedParams{Email: user.Email, Verified: true}); err != nil {
		utilspkg.SetHeader(w, "HX-Redirect", "/server-error")
		utilspkg.JSON(w, http.StatusInternalServerError, map[string]any{})
		return
	}
	authpkg.DeleteOTP(user.Email)
	utilspkg.SessionSet(r, "is_verified", true)

	utilspkg.SetHeader(w, "HX-Redirect", "/dashboard")
	utilspkg.JSON(w, http.StatusOK, map[string]any{})
	return
}

// ForgotPasswordPage renders the forgot password page
func (h *WebAuthHandler) ForgotPasswordPage(w http.ResponseWriter, r *http.Request) {
	renderContext := map[string]any{}
	// translation := i18npkg.MergeMaps(
	//   i18npkg.TranslateMap(r, config.BasicEveryTranslations),
	//   i18npkg.TranslateMap(r, config.BasicAuthTranslations),
	// )
	// transJSON, _ := sonic.Marshal(translation)
	// renderContext["trans"] = string(transJSON)
	renderContext["csrfToken"] = utilspkg.CSRFToken(r, "csrf")

	utilspkg.Render(w, "basic/reset_password_confirm", renderContext)
	return
}

// HandleForgotPassword sends a password-reset OTP to the user
func (h *WebAuthHandler) HandleForgotPassword(w http.ResponseWriter, r *http.Request) {
	var input dtopkg.ForgotPasswordInput
	if err := utilspkg.BindBody(r, &input); err != nil {
		utilspkg.JSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_input"})
		return
	}
	store := h.Store
	user, err := store.AuthGetUserByEmailOrUsernameForgot(r.Context(), input.Identifier)

	if err != nil {
		// Don't reveal whether the account exists
		utilspkg.JSON(w, http.StatusOK, map[string]any{})
		return
	}

	if user.AuthProvider != "local" {
		utilspkg.JSON(w, http.StatusBadRequest, map[string]any{"error": "use_" + user.AuthProvider + "_login"})
		return
	}

	otp := authpkg.GenerateOTP()
	authpkg.StoreOTP(user.Email, otp)
	go func() {
		if err := emailpkg.SendEmail(user.Email, "Password Reset", "templates/password_reset.html", map[string]any{
			"code": otp,
		}); err != nil {
			log.Printf("Error sending reset email: %v", err)
		}
	}()
	utilspkg.SessionSet(r, "otpemail", user.Email)

	utilspkg.SetHeader(w, "HX-Redirect", "/auth/reset-password")
	utilspkg.JSON(w, http.StatusOK, map[string]any{})
	return
}

// ResetPasswordView renders the password reset confirmation page
func (h *WebAuthHandler) ResetPasswordView(w http.ResponseWriter, r *http.Request) {
	email := utilspkg.SessionGet(r, "otpemail")
	if email == nil {
		http.Redirect(w, r, "/login", http.StatusFound)
		return
	}
	store := h.Store
	user, err := store.AuthGetUserByEmail(r.Context(), email.(string))
	if err != nil {
		utilspkg.SessionSet(r, "otpemail", nil)
		http.Redirect(w, r, "/login", http.StatusFound)
		return
	}

	renderContext := map[string]any{}
	// translation := i18npkg.MergeMaps(
	//   i18npkg.TranslateMap(r, config.BasicEveryTranslations),
	//   i18npkg.TranslateMap(r, config.BasicAuthTranslations),
	// )
	// transJSON, _ := sonic.Marshal(translation)
	// renderContext["trans"] = string(transJSON)
	renderContext["csrfToken"] = utilspkg.CSRFToken(r, "csrf")
	renderContext["email"] = user.Email

	utilspkg.Render(w, "basic/reset_password_confirm", renderContext)
	return
}

// HandleResetPassword applies the new password after OTP verification
func (h *WebAuthHandler) HandleResetPassword(w http.ResponseWriter, r *http.Request) {
	var input dtopkg.ResetPasswordInput
	if err := utilspkg.BindBody(r, &input); err != nil {
		utilspkg.JSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_input"})
		return
	}

	store := h.Store
	user, err := store.AuthGetUserByEmailOrUsernameForgot(r.Context(), input.Identifier)

	if err != nil {
		utilspkg.JSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_credentials"})
		return
	}

	if !authpkg.VerifyOTP(user.Email, input.OTP) {
		utilspkg.JSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_otp"})
		return
	}

	hashedPassword, err := authpkg.HashPassword(input.NewPassword)
	if err != nil {
		utilspkg.SetHeader(w, "HX-Redirect", "/server-error")
		utilspkg.JSON(w, http.StatusInternalServerError, map[string]any{})
		return
	}

	if err := store.AuthSetPassword(r.Context(), dbpkg.AuthSetPasswordParams{ID: user.ID, Password: hashedPassword}); err != nil {
		utilspkg.SetHeader(w, "HX-Redirect", "/server-error")
		utilspkg.JSON(w, http.StatusInternalServerError, map[string]any{})
		return
	}

	authpkg.DeleteOTP(user.Email)
	utilspkg.SessionSet(r, "otpemail", nil)

	utilspkg.SetHeader(w, "HX-Redirect", "/login")
	utilspkg.JSON(w, http.StatusOK, map[string]any{})
	return
}
