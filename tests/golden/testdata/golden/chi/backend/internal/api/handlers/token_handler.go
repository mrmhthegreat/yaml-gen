package handlers

import (
	"github.com/go-chi/chi/v5"
	"log"
	"net/http"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/spf13/viper"

	errorspkg "sandbox/backend/pkg/errors"
	utilspkg "sandbox/backend/pkg/utils"
	dtopkg "sandbox/shared/dto"
	jwtpkg "sandbox/shared/jwt"
	resppkg "sandbox/shared/response"
)

type TokenHandler struct{}

func NewTokenHandler() *TokenHandler {
	return &TokenHandler{}
}

// GenerateUser_auth generates a user_auth JWT token
// @Summary Generate user_auth token
// @Description Generate a JWT token for user_auth
// @Tags Tokens
// @Accept json
// @Produce json
// @Security AuthAuth
// @Param input body dtopkg.UserAuthInput true "Token generation input"
// @Success 200 {object} resppkg.TokenResponse "Token generated successfully"
// @Failure 400 {object} resppkg.ErrorResponse "Invalid input"
// @Failure 500 {object} resppkg.ErrorResponse "Internal server error"
// @Router /api/auth/generate_user_token [post]
func (h *TokenHandler) GenerateUser_auth(w http.ResponseWriter, r *http.Request) {
	var input dtopkg.UserAuthInput
	if err := utilspkg.BindBody(r, &input); err != nil {
		errorspkg.SendError(w, http.StatusBadRequest, "invalid_json")
		return
	}

	claims := jwt.MapClaims{
		"exp":        time.Now().Add(time.Hour * 24).Unix(),
		"iat":        time.Now().Unix(),
		"token_type": "user_auth",
	}

	// Build claims from sources
	// user_id from input body
	claims["user_id"] = input.UserID
	// email from input body
	claims["email"] = input.Email
	// role from input body
	claims["role"] = input.Role
	// balance from input body
	claims["balance"] = input.Balance
	// permissions from input body
	claims["permissions"] = input.Permissions
	// app_id from config
	if val := viper.GetString("APP_ID"); val != "" {
		claims["app_id"] = val
	}
	// request_ip from context locals
	if val := utilspkg.LocalsAny(r, "client_ip"); val != nil {
		claims["request_ip"] = val
	}

	tokenString, err := jwtpkg.GenerateUser_authToken(claims)
	if err != nil {
		log.Printf("Error generating user_auth: %v", err)
		errorspkg.SendError(w, http.StatusInternalServerError, "token_generation_failed")
		return
	}

	utilspkg.JSON(w, http.StatusOK, resppkg.TokenResponse{
		Token:     tokenString,
		Algorithm: "HS256",
		ExpiresIn: 24 * 3600,
		TokenType: "user_auth",
	})
	return
}

// GenerateAdmin_token generates a admin_token JWT token
// @Summary Generate admin_token token
// @Description Generate a JWT token for admin_token
// @Tags Tokens
// @Accept json
// @Produce json
// @Security AuthAuth
// @Param input body dtopkg.AdminTokenInput true "Token generation input"
// @Success 200 {object} resppkg.TokenResponse "Token generated successfully"
// @Failure 400 {object} resppkg.ErrorResponse "Invalid input"
// @Failure 500 {object} resppkg.ErrorResponse "Internal server error"
// @Router /api/auth/generate_admin_token [post]
func (h *TokenHandler) GenerateAdmin_token(w http.ResponseWriter, r *http.Request) {
	var input dtopkg.AdminTokenInput
	if err := utilspkg.BindBody(r, &input); err != nil {
		errorspkg.SendError(w, http.StatusBadRequest, "invalid_json")
		return
	}

	claims := jwt.MapClaims{
		"exp":        time.Now().Add(time.Hour * 720).Unix(),
		"iat":        time.Now().Unix(),
		"token_type": "admin_token",
	}

	// Build claims from sources
	// user_id from input body
	claims["user_id"] = input.UserID
	// role from input body
	claims["role"] = input.Role
	// permissions from input body
	claims["permissions"] = input.Permissions

	tokenString, err := jwtpkg.GenerateAdmin_tokenToken(claims)
	if err != nil {
		log.Printf("Error generating admin_token: %v", err)
		errorspkg.SendError(w, http.StatusInternalServerError, "token_generation_failed")
		return
	}

	utilspkg.JSON(w, http.StatusOK, resppkg.TokenResponse{
		Token:     tokenString,
		Algorithm: "HS512",
		ExpiresIn: 720 * 3600,
		TokenType: "admin_token",
	})
	return
}

// GenerateMfa_token generates a mfa_token JWT token
// @Summary Generate mfa_token token
// @Description Generate a JWT token for mfa_token
// @Tags Tokens
// @Accept json
// @Produce json
// @Param input body dtopkg.MfaTokenInput true "Token generation input"
// @Success 200 {object} resppkg.TokenResponse "Token generated successfully"
// @Failure 400 {object} resppkg.ErrorResponse "Invalid input"
// @Failure 500 {object} resppkg.ErrorResponse "Internal server error"
// @Router /api/auth/generate_mfa_token [post]
func (h *TokenHandler) GenerateMfa_token(w http.ResponseWriter, r *http.Request) {
	var input dtopkg.MfaTokenInput
	if err := utilspkg.BindBody(r, &input); err != nil {
		errorspkg.SendError(w, http.StatusBadRequest, "invalid_json")
		return
	}

	claims := jwt.MapClaims{
		"exp":        time.Now().Add(time.Hour * 1).Unix(),
		"iat":        time.Now().Unix(),
		"token_type": "mfa_token",
	}

	// Build claims from sources
	// user_id from input body
	claims["user_id"] = input.UserID
	// email from input body
	claims["email"] = input.Email

	tokenString, err := jwtpkg.GenerateMfa_tokenToken(claims)
	if err != nil {
		log.Printf("Error generating mfa_token: %v", err)
		errorspkg.SendError(w, http.StatusInternalServerError, "token_generation_failed")
		return
	}

	utilspkg.JSON(w, http.StatusOK, resppkg.TokenResponse{
		Token:     tokenString,
		Algorithm: "HS512",
		ExpiresIn: 1 * 3600,
		TokenType: "mfa_token",
	})
	return
}
