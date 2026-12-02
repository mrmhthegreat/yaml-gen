package handlers

import (
	"encoding/json"
	"fmt"
	"github.com/go-chi/chi/v5"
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
func (h *SocialAuthHandler) GoogleLogin(w http.ResponseWriter, r *http.Request) {
	var input dtopkg.GoogleLoginInput
	if err := utilspkg.BindBody(r, &input); err != nil {
		errorspkg.SendError(w, http.StatusBadRequest, "invalid_json")
		return
	}

	// Verify Google ID token
	googleUser, err := utilspkg.VerifyGoogleIDToken(input.Token)
	if err != nil {
		log.Printf("Error verifying Google token: %v", err)
		errorspkg.SendError(w, http.StatusBadRequest, "invalid_google_token")
		return
	}
	ctx := r.Context()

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
			errorspkg.SendError(w, http.StatusInternalServerError, "user_creation_failed")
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
		errorspkg.SendError(w, http.StatusInternalServerError, "token_generation_failed")
		return
	}
	refreshToken, err := jwtpkg.GenerateRefreshJWT(jwtPayload)
	if err != nil {
		errorspkg.SendError(w, http.StatusInternalServerError, "token_generation_failed")
		return
	}

	utilspkg.JSON(w, http.StatusOK, resppkg.AuthUserResponse{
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
func (h *SocialAuthHandler) GoogleLoginWeb(w http.ResponseWriter, r *http.Request) {
	// Generate a random state and store it in session to prevent CSRF
	state := utilspkg.GenerateRandomState()
	utilspkg.SessionSet(r, "oauth_state", state)
	url := googleOauthConfig.AuthCodeURL(state, oauth2.AccessTypeOffline)
	http.Redirect(w, r, url, http.StatusFound)
	return
}

// GoogleCallbackWeb handles Google OAuth callback (for web)
// @Summary Google OAuth callback (Web)
// @Description Handles Google OAuth redirect and creates session
// @Tags Social Authentication
// @Router /auth/google/callback [get]
func (h *SocialAuthHandler) GoogleCallbackWeb(w http.ResponseWriter, r *http.Request) {
	code := utilspkg.Query[string](r, "code")
	// Verify state to prevent CSRF
	state := utilspkg.Query[string](r, "state")
	storedState, _ := utilspkg.SessionGet(r, "oauth_state").(string)
	if state == "" || state != storedState {
		http.Redirect(w, r, "/login?error=invalid_state", http.StatusFound)
		return
	}
	utilspkg.SessionSet(r, "oauth_state", nil)

	// Exchange code for token
	token, err := googleOauthConfig.Exchange(r.Context(), code)
	if err != nil {
		log.Printf("Error exchanging code: %v", err)
		http.Redirect(w, r, "/login?error=oauth_failed", http.StatusFound)
		return
	}

	// Get user info from Google
	client := googleOauthConfig.Client(r.Context(), token)
	resp, err := client.Get("https://www.googleapis.com/oauth2/v2/userinfo")
	if err != nil {
		log.Printf("Error getting user info: %v", err)
		http.Redirect(w, r, "/login?error=oauth_failed", http.StatusFound)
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
		http.Redirect(w, r, "/login?error=oauth_failed", http.StatusFound)
		return
	}
	ctx := r.Context()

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
			http.Redirect(w, r, "/login?error=user_creation_failed", http.StatusFound)
			return
		}
	}

	// Set session for web flow
	utilspkg.SessionDestroy(r)
	utilspkg.SessionSet(r, "authenticated", true)
	utilspkg.SessionSet(r, "user_id", user.ID)
	utilspkg.SessionSet(r, "is_verified", true) // Google accounts are pre-verified
	utilspkg.SessionSet(r, "role", string(user.Role))
	utilspkg.SessionSet(r, "email", user.Email)
	utilspkg.SessionSet(r, "fullname", user.Fullname)
	utilspkg.SessionSet(r, "avatar", user.Avatar)
	utilspkg.SessionSet(r, "bio", user.Bio)
	utilspkg.SessionSet(r, "post_count", user.PostCount)
	http.Redirect(w, r, "/dashboard", http.StatusFound)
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
func (h *SocialAuthHandler) FacebookLogin(w http.ResponseWriter, r *http.Request) {
	var input dtopkg.FacebookLoginInput
	if err := utilspkg.BindBody(r, &input); err != nil {
		errorspkg.SendError(w, http.StatusBadRequest, "invalid_json")
		return
	}

	// Verify Facebook access token and get user info
	resp, err := http.Get(fmt.Sprintf("https://graph.facebook.com/me?fields=id,email,name&access_token=%s", input.AccessToken))
	if err != nil {
		log.Printf("Error verifying Facebook token: %v", err)
		errorspkg.SendError(w, http.StatusBadRequest, "invalid_facebook_token")
		return
	}
	defer resp.Body.Close()

	var facebookUser struct {
		ID    string `json:"id"`
		Email string `json:"email"`
		Name  string `json:"name"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&facebookUser); err != nil {
		errorspkg.SendError(w, http.StatusBadRequest, "invalid_facebook_response")
		return
	}
	ctx := r.Context()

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
			errorspkg.SendError(w, http.StatusInternalServerError, "user_creation_failed")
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
		errorspkg.SendError(w, http.StatusInternalServerError, "token_generation_failed")
		return
	}
	refreshToken, err := jwtpkg.GenerateRefreshJWT(jwtPayload)
	if err != nil {
		errorspkg.SendError(w, http.StatusInternalServerError, "token_generation_failed")
		return
	}

	utilspkg.JSON(w, http.StatusOK, resppkg.AuthUserResponse{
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
func (h *SocialAuthHandler) FacebookLoginWeb(w http.ResponseWriter, r *http.Request) {
	state := utilspkg.GenerateRandomState()
	utilspkg.SessionSet(r, "oauth_state", state)
	url := facebookOauthConfig.AuthCodeURL(state)
	http.Redirect(w, r, url, http.StatusFound)
	return
}

// FacebookCallbackWeb handles Facebook OAuth callback (for web)
// @Summary Facebook OAuth callback (Web)
// @Description Handles Facebook OAuth redirect
// @Tags Social Authentication
// @Router /auth/facebook/callback [get]
func (h *SocialAuthHandler) FacebookCallbackWeb(w http.ResponseWriter, r *http.Request) {
	code := utilspkg.Query[string](r, "code")

	// Exchange code for token
	token, err := facebookOauthConfig.Exchange(r.Context(), code)
	if err != nil {
		http.Redirect(w, r, "/login?error=oauth_failed", http.StatusFound)
		return
	}

	// Get user info
	client := facebookOauthConfig.Client(r.Context(), token)
	resp, err := client.Get("https://graph.facebook.com/me?fields=id,email,name")
	if err != nil {
		http.Redirect(w, r, "/login?error=oauth_failed", http.StatusFound)
		return
	}
	defer resp.Body.Close()

	var facebookUser struct {
		ID    string `json:"id"`
		Email string `json:"email"`
		Name  string `json:"name"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&facebookUser); err != nil {
		http.Redirect(w, r, "/login?error=oauth_failed", http.StatusFound)
		return
	}
	ctx := r.Context()

	// Find or create user
	user, err := h.Store.AuthGetUserByFacebookID(ctx, &facebookUser.ID)
	if err != nil {
		user, err = h.Store.AuthCreateFacebookUser(ctx, dbpkg.AuthCreateFacebookUserParams{
			FacebookID: &facebookUser.ID,
			Email:      facebookUser.Email,
			Fullname:   facebookUser.Name,
		})
		if err != nil {
			http.Redirect(w, r, "/login?error=user_creation_failed", http.StatusFound)
			return
		}
	}

	// Set session for web flow
	utilspkg.SessionDestroy(r)
	utilspkg.SessionSet(r, "authenticated", true)
	utilspkg.SessionSet(r, "user_id", user.ID)
	utilspkg.SessionSet(r, "is_verified", true) // Facebook accounts are pre-verified
	utilspkg.SessionSet(r, "role", string(user.Role))
	utilspkg.SessionSet(r, "email", user.Email)
	utilspkg.SessionSet(r, "fullname", user.Fullname)
	utilspkg.SessionSet(r, "avatar", user.Avatar)
	utilspkg.SessionSet(r, "bio", user.Bio)
	utilspkg.SessionSet(r, "post_count", user.PostCount)

	http.Redirect(w, r, "/dashboard", http.StatusFound)
	return
}
