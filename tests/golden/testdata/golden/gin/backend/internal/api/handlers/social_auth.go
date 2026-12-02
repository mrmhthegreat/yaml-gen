package handlers

import (
	"encoding/json"
	"fmt"
	"github.com/gin-gonic/gin"
	"log"
	"net/http"
	"os"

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
func (h *SocialAuthHandler) GoogleLogin(c *gin.Context) {
	var input dtopkg.GoogleLoginInput
	if err := c.ShouldBindJSON(&input); err != nil {
		errorspkg.SendError(c, http.StatusBadRequest, "invalid_json")
		return
	}

	// Verify Google ID token
	googleUser, err := utilspkg.VerifyGoogleIDToken(input.Token)
	if err != nil {
		log.Printf("Error verifying Google token: %v", err)
		errorspkg.SendError(c, http.StatusBadRequest, "invalid_google_token")
		return
	}
	ctx := c.Request.Context()

	// Try to find existing user by Google ID
	user, err := h.Store.AuthGetUserByGoogleID(ctx, &googleUser.ID)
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
			errorspkg.SendError(c, http.StatusInternalServerError, "user_creation_failed")
			return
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
		errorspkg.SendError(c, http.StatusInternalServerError, "token_generation_failed")
		return
	}
	refreshToken, err := jwtpkg.GenerateRefreshJWT(jwtPayload)
	if err != nil {
		errorspkg.SendError(c, http.StatusInternalServerError, "token_generation_failed")
		return
	}

	c.JSON(http.StatusOK, resppkg.AuthUserResponse{
		Token:        token,
		RefreshToken: refreshToken,
		Verified:     true,
	})
	return
}

// GoogleLoginWeb initiates Google OAuth flow (for web)
// @Summary Initiate Google OAuth (Web)
// @Description Redirects to Google OAuth consent screen
// @Tags Social Authentication
// @Router /user/google/login [get]
func (h *SocialAuthHandler) GoogleLoginWeb(c *gin.Context) {
	// Generate a random state and store it in session to prevent CSRF
	state := utilspkg.GenerateRandomState()
	utilspkg.SessionSet(c, "oauth_state", state)
	url := googleOauthConfig.AuthCodeURL(state, oauth2.AccessTypeOffline)
	c.Redirect(http.StatusFound, url)
	return
}

// GoogleCallbackWeb handles Google OAuth callback (for web)
// @Summary Google OAuth callback (Web)
// @Description Handles Google OAuth redirect and creates session
// @Tags Social Authentication
// @Router /auth/google/callback [get]
func (h *SocialAuthHandler) GoogleCallbackWeb(c *gin.Context) {
	code := utilspkg.Query[string](c, "code")
	// Verify state to prevent CSRF
	state := utilspkg.Query[string](c, "state")
	storedState, _ := utilspkg.SessionGet(c, "oauth_state").(string)
	if state == "" || state != storedState {
		c.Redirect(http.StatusFound, "/login?error=invalid_state")
		return
	}
	utilspkg.SessionSet(c, "oauth_state", nil)

	// Exchange code for token
	token, err := googleOauthConfig.Exchange(c.Request.Context(), code)
	if err != nil {
		log.Printf("Error exchanging code: %v", err)
		c.Redirect(http.StatusFound, "/login?error=oauth_failed")
		return
	}

	// Get user info from Google
	client := googleOauthConfig.Client(c.Request.Context(), token)
	resp, err := client.Get("https://www.googleapis.com/oauth2/v2/userinfo")
	if err != nil {
		log.Printf("Error getting user info: %v", err)
		c.Redirect(http.StatusFound, "/login?error=oauth_failed")
		return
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
		c.Redirect(http.StatusFound, "/login?error=oauth_failed")
		return
	}
	ctx := c.Request.Context()

	// Find or create user
	user, err := h.Store.AuthGetUserByGoogleID(ctx, &googleUser.ID)
	if err != nil {
		user, err = h.Store.AuthCreateGoogleUser(ctx, dbpkg.AuthCreateGoogleUserParams{
			GoogleID: &googleUser.ID,
			Email:    googleUser.Email,
			Fullname: googleUser.Name,
			Avatar:   googleUser.Picture,
		})
		if err != nil {
			log.Printf("Error creating user: %v", err)
			c.Redirect(http.StatusFound, "/login?error=user_creation_failed")
			return
		}
	}

	// Set session for web flow
	utilspkg.SessionDestroy(c)
	utilspkg.SessionSet(c, "authenticated", true)
	utilspkg.SessionSet(c, "user_id", user.ID)
	utilspkg.SessionSet(c, "is_verified", true) // Google accounts are pre-verified
	utilspkg.SessionSet(c, "role", string(user.Role))
	utilspkg.SessionSet(c, "email", user.Email)
	utilspkg.SessionSet(c, "fullname", user.Fullname)
	utilspkg.SessionSet(c, "avatar", user.Avatar)
	utilspkg.SessionSet(c, "bio", user.Bio)
	utilspkg.SessionSet(c, "post_count", user.PostCount)
	c.Redirect(http.StatusFound, "/dashboard")
	return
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
func (h *SocialAuthHandler) FacebookLogin(c *gin.Context) {
	var input dtopkg.FacebookLoginInput
	if err := c.ShouldBindJSON(&input); err != nil {
		errorspkg.SendError(c, http.StatusBadRequest, "invalid_json")
		return
	}

	// Verify Facebook access token and get user info
	resp, err := http.Get(fmt.Sprintf("https://graph.facebook.com/me?fields=id,email,name&access_token=%s", input.AccessToken))
	if err != nil {
		log.Printf("Error verifying Facebook token: %v", err)
		errorspkg.SendError(c, http.StatusBadRequest, "invalid_facebook_token")
		return
	}
	defer resp.Body.Close()

	var facebookUser struct {
		ID    string `json:"id"`
		Email string `json:"email"`
		Name  string `json:"name"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&facebookUser); err != nil {
		errorspkg.SendError(c, http.StatusBadRequest, "invalid_facebook_response")
		return
	}
	ctx := c.Request.Context()

	// Try to find existing user
	user, err := h.Store.AuthGetUserByFacebookID(ctx, &facebookUser.ID)
	if err != nil {
		// Create new user
		user, err = h.Store.AuthCreateFacebookUser(ctx, dbpkg.AuthCreateFacebookUserParams{
			FacebookID: &facebookUser.ID,
			Email:      facebookUser.Email,
			Fullname:   facebookUser.Name,
		})
		if err != nil {
			log.Printf("Error creating Facebook user: %v", err)
			errorspkg.SendError(c, http.StatusInternalServerError, "user_creation_failed")
			return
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
		errorspkg.SendError(c, http.StatusInternalServerError, "token_generation_failed")
		return
	}
	refreshToken, err := jwtpkg.GenerateRefreshJWT(jwtPayload)
	if err != nil {
		errorspkg.SendError(c, http.StatusInternalServerError, "token_generation_failed")
		return
	}

	c.JSON(http.StatusOK, resppkg.AuthUserResponse{
		Token:        token,
		RefreshToken: refreshToken,
		Verified:     true,
	})
	return
}

// FacebookLoginWeb initiates Facebook OAuth flow (for web)
// @Summary Initiate Facebook OAuth (Web)
// @Description Redirects to Facebook OAuth consent screen
// @Tags Social Authentication
// @Router /user/facebook/login [get]
func (h *SocialAuthHandler) FacebookLoginWeb(c *gin.Context) {
	state := utilspkg.GenerateRandomState()
	utilspkg.SessionSet(c, "oauth_state", state)
	url := facebookOauthConfig.AuthCodeURL(state)
	c.Redirect(http.StatusFound, url)
	return
}

// FacebookCallbackWeb handles Facebook OAuth callback (for web)
// @Summary Facebook OAuth callback (Web)
// @Description Handles Facebook OAuth redirect
// @Tags Social Authentication
// @Router /auth/facebook/callback [get]
func (h *SocialAuthHandler) FacebookCallbackWeb(c *gin.Context) {
	code := utilspkg.Query[string](c, "code")

	// Exchange code for token
	token, err := facebookOauthConfig.Exchange(c.Request.Context(), code)
	if err != nil {
		c.Redirect(http.StatusFound, "/login?error=oauth_failed")
		return
	}

	// Get user info
	client := facebookOauthConfig.Client(c.Request.Context(), token)
	resp, err := client.Get("https://graph.facebook.com/me?fields=id,email,name")
	if err != nil {
		c.Redirect(http.StatusFound, "/login?error=oauth_failed")
		return
	}
	defer resp.Body.Close()

	var facebookUser struct {
		ID    string `json:"id"`
		Email string `json:"email"`
		Name  string `json:"name"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&facebookUser); err != nil {
		c.Redirect(http.StatusFound, "/login?error=oauth_failed")
		return
	}
	ctx := c.Request.Context()

	// Find or create user
	user, err := h.Store.AuthGetUserByFacebookID(ctx, &facebookUser.ID)
	if err != nil {
		user, err = h.Store.AuthCreateFacebookUser(ctx, dbpkg.AuthCreateFacebookUserParams{
			FacebookID: &facebookUser.ID,
			Email:      facebookUser.Email,
			Fullname:   facebookUser.Name,
		})
		if err != nil {
			c.Redirect(http.StatusFound, "/login?error=user_creation_failed")
			return
		}
	}

	// Set session for web flow
	utilspkg.SessionDestroy(c)
	utilspkg.SessionSet(c, "authenticated", true)
	utilspkg.SessionSet(c, "user_id", user.ID)
	utilspkg.SessionSet(c, "is_verified", true) // Facebook accounts are pre-verified
	utilspkg.SessionSet(c, "role", string(user.Role))
	utilspkg.SessionSet(c, "email", user.Email)
	utilspkg.SessionSet(c, "fullname", user.Fullname)
	utilspkg.SessionSet(c, "avatar", user.Avatar)
	utilspkg.SessionSet(c, "bio", user.Bio)
	utilspkg.SessionSet(c, "post_count", user.PostCount)

	c.Redirect(http.StatusFound, "/dashboard")
	return
}
