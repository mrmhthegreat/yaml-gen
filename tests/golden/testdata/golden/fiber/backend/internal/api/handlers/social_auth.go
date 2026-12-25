package handlers

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/session"
	"github.com/spf13/viper"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/facebook"
	"golang.org/x/oauth2/google"

	errorspkg "sandbox/backend/pkg/errors"
	utilspkg "sandbox/backend/pkg/utils"
	dbpkg "sandbox/shared/db"
	jwtpkg "sandbox/shared/jwt"
	repopkg "sandbox/shared/repository"
	resppkg "sandbox/shared/response"

	authpkg "sandbox/backend/pkg/auth"
	dtopkg "sandbox/shared/dto"
)

type SocialAuthHandler struct {
	Store *repopkg.Store
}

// NewSocialAuthHandler creates a new SocialAuthHandler
func NewSocialAuthHandler(store *repopkg.Store) *SocialAuthHandler {
	return &SocialAuthHandler{
		Store: store,
	}
}

// Google OAuth Configuration
var googleOauthConfig = &oauth2.Config{
	ClientID:     viper.GetString("GOOGLE_CLIENT_ID"),
	ClientSecret: viper.GetString("GOOGLE_CLIENT_SECRET"),
	RedirectURL:  viper.GetString("GOOGLE_REDIRECT_URL"),
	Scopes:       []string{"https://www.googleapis.com/auth/userinfo.email", "https://www.googleapis.com/auth/userinfo.profile"},
	Endpoint:     google.Endpoint,
}

// GoogleLogin handles Google OAuth login (for mobile/SPA - accepts ID token)
// @Summary Google OAuth login
// @Description Login with Google ID token
// @Tags Social Authentication
// @Accept json
// @Produce json
// @Param input body dtopkg.GoogleLoginInput true "Google ID token"
// @Success 200 {object} resppkg.AuthUserResponse "Login successful"
// @Failure 400 {object} resppkg.ErrorResponse "Invalid token"
// @Failure 500 {object} resppkg.ErrorResponse "Internal server error"
// @Router /api/auth/google [post]
func (h *SocialAuthHandler) GoogleLogin(c fiber.Ctx) error {
	var input dtopkg.GoogleLoginInput
	if err := c.Bind().Body(&input); err != nil {
		return errorspkg.SendError(c, fiber.StatusBadRequest, "invalid_json")
	}

	// Verify Google ID token
	googleUser, err := utilspkg.VerifyGoogleIDToken(input.Token)
	if err != nil {
		log.Printf("Error verifying Google token: %v", err)
		return errorspkg.SendError(c, fiber.StatusBadRequest, "invalid_google_token")
	}
	ctx := c.Context()

	// Try to find existing user by Google ID
	user, err := h.Store.AuthGetUserByGoogleID(ctx, &googleUser.ID)
	_ = user // only read when tokens are issued
	if err != nil {
		// User doesn't exist - create new user
		user, err = h.Store.AuthCreateGoogleUser(ctx, dbpkg.AuthCreateGoogleUserParams{
			GoogleID: &googleUser.ID,
			Email:    googleUser.Email,
			Fullname: googleUser.Name,
			Avatar:   googleUser.Picture,
		})
		if err != nil {
			log.Printf("Error creating Google user: %v", err)
			return errorspkg.SendError(c, fiber.StatusInternalServerError, "user_creation_failed")
		}
	}

	// Generate JWT tokens
	jwtPayload := jwtpkg.TokenPayload{
		UserID:    user.ID,
		Email:     user.Email,
		Role:      string(user.Role),
		Verified:  true, // Social auth emails are typically verified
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

	return c.JSON(resppkg.AuthUserResponse{
		Token:        token,
		RefreshToken: refreshToken,
		Verified:     true,
	})
}

// GoogleLoginWeb initiates Google OAuth flow (for web)
// @Summary Initiate Google OAuth (Web)
// @Description Redirects to Google OAuth consent screen
// @Tags Social Authentication
// @Router /user/google/login [get]
func (h *SocialAuthHandler) GoogleLoginWeb(c fiber.Ctx) error {
	// Generate a random state and store it in session to prevent CSRF
	state := utilspkg.GenerateRandomState()
	sess := session.FromContext(c)
	sess.Set("oauth_state", state)
	url := googleOauthConfig.AuthCodeURL(state, oauth2.AccessTypeOffline)
	return c.Redirect().To(url)
}

// GoogleCallbackWeb handles Google OAuth callback (for web)
// @Summary Google OAuth callback (Web)
// @Description Handles Google OAuth redirect and creates session
// @Tags Social Authentication
// @Router /auth/google/callback [get]
func (h *SocialAuthHandler) GoogleCallbackWeb(c fiber.Ctx) error {
	code := utilspkg.Query[string](c, "code")
	// Verify state to prevent CSRF
	state := utilspkg.Query[string](c, "state")
	sess := session.FromContext(c)
	storedState, _ := sess.Get("oauth_state").(string)
	if state == "" || state != storedState {
		return c.Redirect().To("/login?error=invalid_state")
	}
	sess.Set("oauth_state", nil)

	// Exchange code for token
	token, err := googleOauthConfig.Exchange(c.Context(), code)
	if err != nil {
		log.Printf("Error exchanging code: %v", err)
		return c.Redirect().To("/login?error=oauth_failed")
	}

	// Get user info from Google
	client := googleOauthConfig.Client(c.Context(), token)
	resp, err := client.Get("https://www.googleapis.com/oauth2/v2/userinfo")
	if err != nil {
		log.Printf("Error getting user info: %v", err)
		return c.Redirect().To("/login?error=oauth_failed")
	}
	defer resp.Body.Close()

	var googleUser struct {
		ID      string `json:"id"`
		Email   string `json:"email"`
		Name    string `json:"name"`
		Picture string `json:"picture"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&googleUser); err != nil {
		log.Printf("Error decoding user info: %v", err)
		return c.Redirect().To("/login?error=oauth_failed")
	}
	ctx := c.Context()

	// Find or create user
	user, err := h.Store.AuthGetUserByGoogleID(ctx, &googleUser.ID)
	_ = user // only read when tokens are issued
	if err != nil {
		user, err = h.Store.AuthCreateGoogleUser(ctx, dbpkg.AuthCreateGoogleUserParams{
			GoogleID: &googleUser.ID,
			Email:    googleUser.Email,
			Fullname: googleUser.Name,
			Avatar:   googleUser.Picture,
		})
		if err != nil {
			log.Printf("Error creating user: %v", err)
			return c.Redirect().To("/login?error=user_creation_failed")
		}
	}

	// Set session for web flow
	sess.Destroy()
	sess.Set("authenticated", true)
	sess.Set("user_id", user.ID)
	sess.Set("is_verified", true) // Google accounts are pre-verified
	sess.Set("role", string(user.Role))
	sess.Set("email", user.Email)
	sess.Set("fullname", user.Fullname)
	sess.Set("avatar", user.Avatar)
	sess.Set("bio", user.Bio)
	sess.Set("post_count", user.PostCount)
	return c.Redirect().To("/dashboard")
}

// Facebook OAuth Configuration
var facebookOauthConfig = &oauth2.Config{
	ClientID:     viper.GetString("FACEBOOK_CLIENT_ID"),
	ClientSecret: viper.GetString("FACEBOOK_CLIENT_SECRET"),
	RedirectURL:  viper.GetString("FACEBOOK_REDIRECT_URL"),
	Scopes:       []string{"email", "public_profile"},
	Endpoint:     facebook.Endpoint,
}

// FacebookLogin handles Facebook OAuth login (for mobile/SPA)
// @Summary Facebook OAuth login
// @Description Login with Facebook access token
// @Tags Social Authentication
// @Accept json
// @Produce json
// @Param input body dtopkg.FacebookLoginInput true "Facebook access token"
// @Success 200 {object} resppkg.AuthUserResponse "Login successful"
// @Failure 400 {object} resppkg.ErrorResponse "Invalid token"
// @Failure 500 {object} resppkg.ErrorResponse "Internal server error"
// @Router /api/auth/facebook [post]
func (h *SocialAuthHandler) FacebookLogin(c fiber.Ctx) error {
	var input dtopkg.FacebookLoginInput
	if err := c.Bind().Body(&input); err != nil {
		return errorspkg.SendError(c, fiber.StatusBadRequest, "invalid_json")
	}

	// Verify Facebook access token and get user info
	resp, err := http.Get(fmt.Sprintf("https://graph.facebook.com/me?fields=id,email,name&access_token=%s", input.AccessToken))
	if err != nil {
		log.Printf("Error verifying Facebook token: %v", err)
		return errorspkg.SendError(c, fiber.StatusBadRequest, "invalid_facebook_token")
	}
	defer resp.Body.Close()

	var facebookUser struct {
		ID    string `json:"id"`
		Email string `json:"email"`
		Name  string `json:"name"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&facebookUser); err != nil {
		return errorspkg.SendError(c, fiber.StatusBadRequest, "invalid_facebook_response")
	}
	ctx := c.Context()

	// Try to find existing user
	user, err := h.Store.AuthGetUserByFacebookID(ctx, &facebookUser.ID)
	_ = user // only read when tokens are issued
	if err != nil {
		// Create new user
		user, err = h.Store.AuthCreateFacebookUser(ctx, dbpkg.AuthCreateFacebookUserParams{
			FacebookID: &facebookUser.ID,
			Email:      facebookUser.Email,
			Fullname:   facebookUser.Name,
		})
		if err != nil {
			log.Printf("Error creating Facebook user: %v", err)
			return errorspkg.SendError(c, fiber.StatusInternalServerError, "user_creation_failed")
		}
	}

	// Generate tokens
	jwtPayload := jwtpkg.TokenPayload{
		UserID:    user.ID,
		Email:     user.Email,
		Role:      string(user.Role),
		Verified:  true, // Social auth emails are typically verified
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

	return c.JSON(resppkg.AuthUserResponse{
		Token:        token,
		RefreshToken: refreshToken,
		Verified:     true,
	})
}

// FacebookLoginWeb initiates Facebook OAuth flow (for web)
// @Summary Initiate Facebook OAuth (Web)
// @Description Redirects to Facebook OAuth consent screen
// @Tags Social Authentication
// @Router /user/facebook/login [get]
func (h *SocialAuthHandler) FacebookLoginWeb(c fiber.Ctx) error {
	state := utilspkg.GenerateRandomState()
	sess := session.FromContext(c)
	sess.Set("oauth_state", state)
	url := facebookOauthConfig.AuthCodeURL(state)
	return c.Redirect().To(url)
}

// FacebookCallbackWeb handles Facebook OAuth callback (for web)
// @Summary Facebook OAuth callback (Web)
// @Description Handles Facebook OAuth redirect
// @Tags Social Authentication
// @Router /auth/facebook/callback [get]
func (h *SocialAuthHandler) FacebookCallbackWeb(c fiber.Ctx) error {
	code := utilspkg.Query[string](c, "code")

	// Exchange code for token
	token, err := facebookOauthConfig.Exchange(c.Context(), code)
	if err != nil {
		return c.Redirect().To("/login?error=oauth_failed")
	}

	// Get user info
	client := facebookOauthConfig.Client(c.Context(), token)
	resp, err := client.Get("https://graph.facebook.com/me?fields=id,email,name")
	if err != nil {
		return c.Redirect().To("/login?error=oauth_failed")
	}
	defer resp.Body.Close()

	var facebookUser struct {
		ID    string `json:"id"`
		Email string `json:"email"`
		Name  string `json:"name"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&facebookUser); err != nil {
		return c.Redirect().To("/login?error=oauth_failed")
	}
	ctx := c.Context()

	// Find or create user
	user, err := h.Store.AuthGetUserByFacebookID(ctx, &facebookUser.ID)
	_ = user // only read when tokens are issued
	if err != nil {
		user, err = h.Store.AuthCreateFacebookUser(ctx, dbpkg.AuthCreateFacebookUserParams{
			FacebookID: &facebookUser.ID,
			Email:      facebookUser.Email,
			Fullname:   facebookUser.Name,
		})
		if err != nil {
			return c.Redirect().To("/login?error=user_creation_failed")
		}
	}

	// Set session for web flow
	sess := session.FromContext(c)
	if sess != nil {
		return c.Redirect().To("/login?error=session_error")
	}
	sess.Destroy()
	sess.Set("authenticated", true)
	sess.Set("user_id", user.ID)
	sess.Set("is_verified", true) // Facebook accounts are pre-verified
	sess.Set("role", string(user.Role))
	sess.Set("email", user.Email)
	sess.Set("fullname", user.Fullname)
	sess.Set("avatar", user.Avatar)
	sess.Set("bio", user.Bio)
	sess.Set("post_count", user.PostCount)

	return c.Redirect().To("/dashboard")
}
