package middleware

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/spf13/viper"
	limiter "github.com/ulule/limiter/v3"
	mgin "github.com/ulule/limiter/v3/drivers/middleware/gin"
	"github.com/ulule/limiter/v3/drivers/store/memory"
	jwtpkg "sandbox/shared/jwt"
	rbac "sandbox/shared/rbac"
	repopkg "sandbox/shared/repository"

	errorspkg "sandbox/backend/pkg/errors"
	utilspkg "sandbox/backend/pkg/utils"
	resppkg "sandbox/shared/response"
)

// Store is the sqlc store; routes.SetupRoutes assigns it once (like RBACService).
var Store *repopkg.Store

// GENERATED from templates/fiber/internal/api/middleware/middleware.go.tmpl by
// tools/port_middleware.py — edit the Fiber template and re-run the script.

// ============================================
// DASHBOARD ACCESS CONTROL
// ============================================

// SmartDashboardRedirect redirects user to their correct dashboard home
func SmartDashboardRedirectMiddleware(c *gin.Context) {
	userID := utilspkg.Locals[string](c, "user_id")
	if userID == "" {
		c.Redirect(http.StatusFound, "/login")
		c.Abort()
		return
	}
	role := utilspkg.Locals[string](c, "role")
	ok := role != ""
	if !ok {
		c.Redirect(http.StatusFound, "/login")
		c.Abort()
		return
	}
	dashBase := rbac.GetDashboardBasePath(role)
	c.Redirect(http.StatusFound, dashBase+"/")
	c.Abort()
	return
}

// EnsureCorrectDashboardAccess prevents role-crossing between dashboards
func EnsureCorrectDashboardAccessMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		userID := utilspkg.Locals[string](c, "user_id")
		if userID == "" {
			c.Redirect(http.StatusFound, "/login")
			c.Abort()
			return
		}
		role := utilspkg.Locals[string](c, "role")
		ok := role != ""
		if !ok {
			c.Redirect(http.StatusFound, "/login")
			c.Abort()
			return
		}
		correctDashBase := rbac.GetDashboardBasePath(role)
		currentPath := utilspkg.Path(c)
		if strings.HasPrefix(currentPath, "/super-admin") && role != "super_admin" {
			c.Redirect(http.StatusFound, correctDashBase+"/")
			c.Abort()
			return
		}
		if strings.HasPrefix(currentPath, "/admin") && role != "admin" {
			c.Redirect(http.StatusFound, correctDashBase+"/")
			c.Abort()
			return
		}
		if strings.HasPrefix(currentPath, "/moderator") && role != "moderator" {
			c.Redirect(http.StatusFound, correctDashBase+"/")
			c.Abort()
			return
		}
		if strings.HasPrefix(currentPath, "/dashboard") && role != "user" {
			c.Redirect(http.StatusFound, correctDashBase+"/")
			c.Abort()
			return
		}
		c.Next()
		return
	}
}

// ============================================
// RBAC PERMISSION CHECKS
// ============================================

// RequirePerm ensures user has specific permission using RBAC service
func RequirePerm(key string) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID := utilspkg.Locals[string](c, "user_id")
		if userID == "" {
			if strings.HasPrefix(utilspkg.Path(c), "/api/") {
				errorspkg.SendError(c, http.StatusUnauthorized, "unauthorized")
				c.Abort()
				return
			}
			c.Redirect(http.StatusFound, "/login")
			c.Abort()
			return
		}
		// Prefer role from JWT claims (already in locals), fallback to RBAC service
		role := utilspkg.Locals[string](c, "role")
		hasRole := role != ""
		if !hasRole && RBACService != nil {
			// Only hit DB if claim is missing; this preserves zero-DB-call fast path
			store := Store
			if store == nil {
				errorspkg.SendError(c, http.StatusInternalServerError, "db_connection_failed")
				c.Abort()
				return
			}
			user, err := store.AuthGetUserByID(c.Request.Context(), userID)
			if err != nil {
				if strings.HasPrefix(utilspkg.Path(c), "/api/") {
					errorspkg.SendError(c, http.StatusUnauthorized, "unauthorized")
					c.Abort()
					return
				}
				c.Redirect(http.StatusFound, "/login")
				c.Abort()
				return
			}
			role = string(user.Role)
		}
		if role == "" {
			errorspkg.SendError(c, http.StatusForbidden, "role_not_found")
			c.Abort()
			return
		}
		// If RBAC service exists, use it; otherwise do basic role comparison
		if RBACService != nil {
			has, _ := RBACService.HasPermission(context.Background(), userID, key)
			if !has {
				if strings.HasPrefix(utilspkg.Path(c), "/api/") {
					errorspkg.SendError(c, http.StatusForbidden, "forbidden")
					c.Abort()
					return
				}
				utilspkg.SetHeader(c, "HX-Redirect", "/403")
				c.Redirect(http.StatusFound, "/403")
				c.Abort()
				return
			}
		} else {
			// Fallback: super_admin bypass, others denied unless explicitly allowed
			if role != "super_admin" {
				if strings.HasPrefix(utilspkg.Path(c), "/api/") {
					errorspkg.SendError(c, http.StatusForbidden, "forbidden")
					c.Abort()
					return
				}
				utilspkg.SetHeader(c, "HX-Redirect", "/403")
				c.Redirect(http.StatusFound, "/403")
				c.Abort()
				return
			}
		}
		c.Next()
		return
	}
}

// RequireAnyPerm ensures user has at least one of the given permissions
func RequireAnyPerm(keys ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID := utilspkg.Locals[string](c, "user_id")
		if userID == "" {
			if strings.HasPrefix(utilspkg.Path(c), "/api/") {
				errorspkg.SendError(c, http.StatusUnauthorized, "unauthorized")
				c.Abort()
				return
			}
			c.Redirect(http.StatusFound, "/login")
			c.Abort()
			return
		}
		role := utilspkg.Locals[string](c, "role")
		hasRole := role != ""
		if !hasRole && RBACService != nil {
			store := Store
			if store == nil {
				errorspkg.SendError(c, http.StatusInternalServerError, "db_connection_failed")
				c.Abort()
				return
			}
			user, err := store.AuthGetUserByID(c.Request.Context(), userID)
			if err != nil {
				if strings.HasPrefix(utilspkg.Path(c), "/api/") {
					errorspkg.SendError(c, http.StatusUnauthorized, "unauthorized")
					c.Abort()
					return
				}
				c.Redirect(http.StatusFound, "/login")
				c.Abort()
				return
			}
			role = string(user.Role)
		}
		if role == "" {
			errorspkg.SendError(c, http.StatusForbidden, "role_not_found")
			c.Abort()
			return
		}
		if RBACService != nil {
			var has bool
			for _, key := range keys {
				if has, _ = RBACService.HasPermission(context.Background(), userID, key); has {
					c.Next()
					return
				}
			}
			if !has {
				if strings.HasPrefix(utilspkg.Path(c), "/api/") {
					errorspkg.SendError(c, http.StatusForbidden, "forbidden")
					c.Abort()
					return
				}
				utilspkg.SetHeader(c, "HX-Redirect", "/403")
				c.Redirect(http.StatusFound, "/403")
				c.Abort()
				return
			}
		} else {
			if role != "super_admin" {
				if strings.HasPrefix(utilspkg.Path(c), "/api/") {
					errorspkg.SendError(c, http.StatusForbidden, "forbidden")
					c.Abort()
					return
				}
				utilspkg.SetHeader(c, "HX-Redirect", "/403")
				c.Redirect(http.StatusFound, "/403")
				c.Abort()
				return
			}
		}
		c.Next()
		return
	}
}

// RequireAllPerms ensures user has all of the given permissions
func RequireAllPerms(keys ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID := utilspkg.Locals[string](c, "user_id")
		if userID == "" {
			if strings.HasPrefix(utilspkg.Path(c), "/api/") {
				errorspkg.SendError(c, http.StatusUnauthorized, "unauthorized")
				c.Abort()
				return
			}
			c.Redirect(http.StatusFound, "/login")
			c.Abort()
			return
		}
		role := utilspkg.Locals[string](c, "role")
		hasRole := role != ""
		if !hasRole && RBACService != nil {
			store := Store
			if store == nil {
				errorspkg.SendError(c, http.StatusInternalServerError, "db_connection_failed")
				c.Abort()
				return
			}
			user, err := store.AuthGetUserByID(c.Request.Context(), userID)
			if err != nil {
				if strings.HasPrefix(utilspkg.Path(c), "/api/") {
					errorspkg.SendError(c, http.StatusUnauthorized, "unauthorized")
					c.Abort()
					return
				}
				c.Redirect(http.StatusFound, "/login")
				c.Abort()
				return
			}
			role = string(user.Role)
		}
		if role == "" {
			errorspkg.SendError(c, http.StatusForbidden, "role_not_found")
			c.Abort()
			return
		}
		if RBACService != nil {
			for _, key := range keys {
				has, _ := RBACService.HasPermission(context.Background(), userID, key)
				if !has {
					if strings.HasPrefix(utilspkg.Path(c), "/api/") {
						errorspkg.SendError(c, http.StatusForbidden, "forbidden")
						c.Abort()
						return
					}
					utilspkg.SetHeader(c, "HX-Redirect", "/403")
					c.Redirect(http.StatusFound, "/403")
					c.Abort()
					return
				}
			}
		} else {
			if role != "super_admin" {
				if strings.HasPrefix(utilspkg.Path(c), "/api/") {
					errorspkg.SendError(c, http.StatusForbidden, "forbidden")
					c.Abort()
					return
				}
				utilspkg.SetHeader(c, "HX-Redirect", "/403")
				c.Redirect(http.StatusFound, "/403")
				c.Abort()
				return
			}
		}
		c.Next()
		return
	}
}

// ============================================
// RATE LIMITING
// ============================================

// RateLimitConfig defines rate limiting parameters
type RateLimitConfig struct {
	Max        int
	Expiration time.Duration
	Key        string
	// KeyFn builds the bucket key per request (default: the client IP).
	KeyFn func(c *gin.Context) string
}

// NewRateLimiter creates a rate limiter middleware (github.com/ulule/limiter, in-memory
// store: counts are per pod — use its Redis store to share limits between pods).
func NewRateLimiter(cfg RateLimitConfig) gin.HandlerFunc {
	window := cfg.Expiration
	if window <= 0 {
		window = time.Minute
	}
	instance := limiter.New(memory.NewStore(), limiter.Rate{Period: window, Limit: int64(cfg.Max)})
	return mgin.NewMiddleware(instance,
		mgin.WithKeyGetter(func(c *gin.Context) string {
			key := utilspkg.Header(c, "X-Forwarded-For", utilspkg.ClientIP(c))
			if cfg.KeyFn != nil {
				key = cfg.KeyFn(c)
			}
			return key + ":" + cfg.Key
		}),
		mgin.WithLimitReachedHandler(func(c *gin.Context) {
			errorspkg.SendError(c, http.StatusTooManyRequests, "too_many_requests")
			c.Abort()
		}),
	)
}

// Pre-defined rate limiters
var (
	DefaultLimiter = RateLimitConfig{Max: 60, Expiration: time.Minute, Key: "gen"}
	AuthLimiter    = RateLimitConfig{Max: 5, Expiration: time.Minute, Key: "auth"}
	APIBaseLimiter = RateLimitConfig{Max: 100, Expiration: time.Minute, Key: "api"}
)

// ============================================
// DYNAMICALLY GENERATED MIDDLEWARE
// Generated from config.middleware.definitions
// ============================================

// ApiAuthMiddleware validates the standard user-auth JWT (from middleware.api_auth).
func ApiAuthMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		// ── Validate User Auth JWT (from authentication config) ──
		authHeader := utilspkg.Header(c, "Authorization")
		if authHeader == "" {
			errorspkg.SendError(c, http.StatusUnauthorized, "authorization_missing")
			c.Abort()
			return
		}
		tokenString := strings.TrimPrefix(authHeader, "Bearer ")

		userPayload, err := jwtpkg.ValidateToken(tokenString)
		if err != nil {
			errorspkg.SendError(c, http.StatusUnauthorized, "invalid_token")
			c.Abort()
			return
		}

		// Push standard auth claims conditionally
		utilspkg.SetLocals(c, "user_id", userPayload.UserID)
		utilspkg.SetLocals(c, "email", userPayload.Email)
		utilspkg.SetLocals(c, "role", userPayload.Role)
		utilspkg.SetLocals(c, "verified", userPayload.Verified)

		// Push extra auth jwt claims (skip standard ones to avoid duplicates)
		c.Next()
		return
	}
}

// User_authMiddleware - Standard user JWT — used by auth system
func User_authMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		authHeader := utilspkg.Header(c, "Authorization")
		if authHeader == "" {
			errorspkg.SendError(c, http.StatusUnauthorized, "user_auth_token_missing")
			c.Abort()
			return
		}
		scheme := "Bearer "
		if !strings.HasPrefix(authHeader, scheme) {
			errorspkg.SendError(c, http.StatusUnauthorized, "invalid_auth_scheme")
			c.Abort()
			return
		}
		user_authString := strings.TrimPrefix(authHeader, scheme)

		user_authPayload, err := jwtpkg.ValidateUser_authToken(user_authString)
		if err != nil {
			errorspkg.SendError(c, http.StatusUnauthorized, "user_auth_token_invalid")
			c.Abort()
			return
		}

		// Push claims to locals only if push_to_locals is true
		utilspkg.SetLocals(c, "user_id", user_authPayload.UserID)
		utilspkg.SetLocals(c, "email", user_authPayload.Email)
		utilspkg.SetLocals(c, "role", user_authPayload.Role)
		utilspkg.SetLocals(c, "permissions", user_authPayload.Permissions)
		utilspkg.SetLocals(c, "user", user_authPayload)
		c.Next()
		return
	}
}

// Admin_tokenMiddleware -
// PREREQUISITE: Client must first call POST /api/auth/generate_user_token
// to obtain the token, then send it in header X-Admin-Token.
func Admin_tokenMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		authHeader := utilspkg.Header(c, "X-Admin-Token")
		if authHeader == "" {
			errorspkg.SendError(c, http.StatusUnauthorized, "admin_token_token_missing")
			c.Abort()
			return
		}
		scheme := "Bearer "
		if !strings.HasPrefix(authHeader, scheme) {
			errorspkg.SendError(c, http.StatusUnauthorized, "invalid_auth_scheme")
			c.Abort()
			return
		}
		admin_tokenString := strings.TrimPrefix(authHeader, scheme)

		admin_tokenPayload, err := jwtpkg.ValidateAdmin_tokenToken(admin_tokenString)
		if err != nil {
			errorspkg.SendError(c, http.StatusUnauthorized, "admin_token_token_invalid")
			c.Abort()
			return
		}

		// Push claims to locals only if push_to_locals is true
		utilspkg.SetLocals(c, "user_id", admin_tokenPayload.UserID)
		utilspkg.SetLocals(c, "role", admin_tokenPayload.Role)
		utilspkg.SetLocals(c, "permissions", admin_tokenPayload.Permissions)
		utilspkg.SetLocals(c, "admin_token", admin_tokenPayload)
		c.Next()
		return
	}
}

// Secure_apiMiddleware -
func Secure_apiMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		authHeader := utilspkg.Header(c, "X-Auth-Token")
		if authHeader == "" {
			errorspkg.SendError(c, http.StatusUnauthorized, "secure_api_token_missing")
			c.Abort()
			return
		}
		scheme := "Token "
		if !strings.HasPrefix(authHeader, scheme) {
			errorspkg.SendError(c, http.StatusUnauthorized, "invalid_auth_scheme")
			c.Abort()
			return
		}
		secure_apiString := strings.TrimPrefix(authHeader, scheme)

		secure_apiPayload, err := jwtpkg.ValidateSecure_apiToken(secure_apiString)
		if err != nil {
			errorspkg.SendError(c, http.StatusUnauthorized, "secure_api_token_invalid")
			c.Abort()
			return
		}

		// Push claims to locals only if push_to_locals is true
		utilspkg.SetLocals(c, "user_id", secure_apiPayload.UserID)
		utilspkg.SetLocals(c, "tier", secure_apiPayload.Tier)
		utilspkg.SetLocals(c, "is_premium", secure_apiPayload.IsPremium)
		utilspkg.SetLocals(c, "secure_api", secure_apiPayload)
		c.Next()
		return
	}
}

// Flexible_jwtMiddleware -
func Flexible_jwtMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		authHeader := utilspkg.Header(c, "Authorization")
		if authHeader == "" {
			errorspkg.SendError(c, http.StatusUnauthorized, "flexible_jwt_token_missing")
			c.Abort()
			return
		}
		scheme := "Bearer "
		if !strings.HasPrefix(authHeader, scheme) {
			errorspkg.SendError(c, http.StatusUnauthorized, "invalid_auth_scheme")
			c.Abort()
			return
		}
		flexible_jwtString := strings.TrimPrefix(authHeader, scheme)

		flexible_jwtPayload, err := jwtpkg.ValidateFlexible_jwtToken(flexible_jwtString)
		if err != nil {
			errorspkg.SendError(c, http.StatusUnauthorized, "flexible_jwt_token_invalid")
			c.Abort()
			return
		}

		// Push claims to locals only if push_to_locals is true
		utilspkg.SetLocals(c, "jwt_claims", flexible_jwtPayload)
		c.Next()
		return
	}
}

// Api_keyMiddleware - Standard API key validation
func Api_keyMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		apiKey := utilspkg.Header(c, "X-API-Key")
		if apiKey == "" {
			errorspkg.SendError(c, http.StatusUnauthorized, "missing_api_key")
			c.Abort()
			return
		}
		expectedKey := viper.GetString("API_KEY")
		if apiKey != expectedKey {
			errorspkg.SendError(c, http.StatusUnauthorized, "invalid_api_key")
			c.Abort()
			return
		}
		c.Next()
		return
	}
}

// Partner_keyMiddleware - Partner-specific API key
func Partner_keyMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		apiKey := utilspkg.Header(c, "X-Partner-Key")
		if apiKey == "" {
			errorspkg.SendError(c, http.StatusUnauthorized, "missing_api_key")
			c.Abort()
			return
		}
		expectedKey := viper.GetString("PARTNER_API_KEY")
		if apiKey != expectedKey {
			errorspkg.SendError(c, http.StatusUnauthorized, "invalid_api_key")
			c.Abort()
			return
		}
		c.Next()
		return
	}
}

// Web_sessionMiddleware - Session-based auth for web routes
func Web_sessionMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !utilspkg.SessionAuthenticated(c) {
			utilspkg.SetHeader(c, "HX-Redirect", "/login")
			c.Redirect(http.StatusFound, "/login")
			c.Abort()
			return
		}
		c.Next()
		return
	}
}

// Ip_rate_limitMiddleware - IP-based rate limiting
func Ip_rate_limitMiddleware() gin.HandlerFunc {
	window, _ := time.ParseDuration("1m")
	return NewRateLimiter(RateLimitConfig{
		Max:        100,
		Expiration: window,
		Key:        "Ip_rate_limit",
		KeyFn: func(c *gin.Context) string {
			return utilspkg.ClientIP(c)
		},
	})
}

// User_rate_limitMiddleware - User-based rate limiting
func User_rate_limitMiddleware() gin.HandlerFunc {
	window, _ := time.ParseDuration("1m")
	return NewRateLimiter(RateLimitConfig{
		Max:        60,
		Expiration: window,
		Key:        "User_rate_limit",
		KeyFn: func(c *gin.Context) string {
			if userID := utilspkg.Locals[string](c, "user_id"); userID != "" {
				return fmt.Sprintf("user_%v", userID)
			}
			return utilspkg.ClientIP(c)
		},
	})
}

// Api_key_rate_limitMiddleware - High limit for API keys
func Api_key_rate_limitMiddleware() gin.HandlerFunc {
	window, _ := time.ParseDuration("1h")
	return NewRateLimiter(RateLimitConfig{
		Max:        1000,
		Expiration: window,
		Key:        "Api_key_rate_limit",
		KeyFn: func(c *gin.Context) string {
			return utilspkg.Header(c, "X-API-Key")
		},
	})
}

// Mobile_headersMiddleware - Validate mobile app headers
func Mobile_headersMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		if utilspkg.Header(c, "X-App-Version") == "" {
			errorspkg.SendError(c, http.StatusBadRequest, "missing_header_-")
			c.Abort()
			return
		}
		if utilspkg.Header(c, "X-Platform") == "" {
			errorspkg.SendError(c, http.StatusBadRequest, "missing_header_-")
			c.Abort()
			return
		}
		if utilspkg.Header(c, "X-Device-ID") == "" {
			errorspkg.SendError(c, http.StatusBadRequest, "missing_header_-")
			c.Abort()
			return
		}
		c.Next()
		return
	}
}

// Api_versionMiddleware - Validate API version
func Api_versionMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		if utilspkg.Header(c, "X-API-Version") == "" {
			errorspkg.SendError(c, http.StatusBadRequest, "missing_header_-")
			c.Abort()
			return
		}
		if utilspkg.Header(c, "X-API-Version") != "v2" {
			errorspkg.SendError(c, http.StatusBadRequest, "invalid_header_-")
			c.Abort()
			return
		}
		c.Next()
		return
	}
}

// Secure_endpointMiddleware - API key + Admin JWT + inline device JWT
func Secure_endpointMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		// ── Validate User Auth JWT (from authentication config) ──
		authHeader := utilspkg.Header(c, "Authorization")
		if authHeader == "" {
			errorspkg.SendError(c, http.StatusUnauthorized, "authorization_missing")
			c.Abort()
			return
		}
		tokenString := strings.TrimPrefix(authHeader, "Bearer ")
		userPayload, err := jwtpkg.ValidateToken(tokenString)
		if err != nil {
			errorspkg.SendError(c, http.StatusUnauthorized, "invalid_token")
			c.Abort()
			return
		}
		// Push standard auth claims conditionally
		utilspkg.SetLocals(c, "user_id", userPayload.UserID)
		utilspkg.SetLocals(c, "email", userPayload.Email)
		utilspkg.SetLocals(c, "role", userPayload.Role)
		utilspkg.SetLocals(c, "verified", userPayload.Verified)
		// Push extra auth jwt claims (skip standard ones to avoid duplicates)
		// Validate API Key
		apiKey := utilspkg.Header(c, "X-API-Key")
		if apiKey == "" {
			errorspkg.SendError(c, http.StatusUnauthorized, "api_key_missing")
			c.Abort()
			return
		}
		expectedAPIKey := viper.GetString("API_KEY")
		if apiKey != expectedAPIKey {
			errorspkg.SendError(c, http.StatusUnauthorized, "api_key_invalid")
			c.Abort()
			return
		}
		// Validate Admin_token JWT
		admin_tokenHeader := utilspkg.Header(c, "X-Admin-Token")
		if admin_tokenHeader == "" {
			errorspkg.SendError(c, http.StatusUnauthorized, "admin_token_token_missing")
			c.Abort()
			return
		}
		admin_tokenString := strings.TrimPrefix(admin_tokenHeader, "Bearer ")
		admin_tokenPayload, err := jwtpkg.ValidateAdmin_tokenToken(admin_tokenString)
		if err != nil {
			errorspkg.SendError(c, http.StatusUnauthorized, "admin_token_token_invalid")
			c.Abort()
			return
		}
		utilspkg.SetLocals(c, "user_id", admin_tokenPayload.UserID)
		utilspkg.SetLocals(c, "role", admin_tokenPayload.Role)
		utilspkg.SetLocals(c, "permissions", admin_tokenPayload.Permissions)
		// Validate Device_token JWT
		device_tokenHeader := utilspkg.Header(c, "Authorization")
		if device_tokenHeader == "" {
			errorspkg.SendError(c, http.StatusUnauthorized, "device_token_token_missing")
			c.Abort()
			return
		}
		device_tokenString := strings.TrimPrefix(device_tokenHeader, "Bearer ")
		device_tokenPayload, err := jwtpkg.ValidateDevice_tokenToken(device_tokenString)
		if err != nil {
			errorspkg.SendError(c, http.StatusUnauthorized, "device_token_token_invalid")
			c.Abort()
			return
		}
		utilspkg.SetLocals(c, "device_id", device_tokenPayload.DeviceID)
		utilspkg.SetLocals(c, "fingerprint", device_tokenPayload.Fingerprint)
		c.Next()
		return
	}
}

// Multi_factorMiddleware - Multi-factor authentication
func Multi_factorMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		// Validate API Key
		apiKey := utilspkg.Header(c, "X-API-Key")
		if apiKey == "" {
			errorspkg.SendError(c, http.StatusUnauthorized, "api_key_missing")
			c.Abort()
			return
		}
		expectedAPIKey := viper.GetString("API_KEY")
		if apiKey != expectedAPIKey {
			errorspkg.SendError(c, http.StatusUnauthorized, "api_key_invalid")
			c.Abort()
			return
		}
		// Validate HMAC Signature
		signature := utilspkg.Header(c, "X-Request-Signature")
		timestamp := utilspkg.Header(c, "X-Timestamp")
		if signature == "" || timestamp == "" {
			errorspkg.SendError(c, http.StatusUnauthorized, "signature_headers_missing")
			c.Abort()
			return
		}
		// Parse timestamp
		requestTime, err := time.Parse(time.RFC3339, timestamp)
		if err != nil {
			errorspkg.SendError(c, http.StatusUnauthorized, "timestamp_invalid_format")
			c.Abort()
			return
		}
		// Check timestamp window
		maxAge, _ := time.ParseDuration("5m")
		if time.Since(requestTime) > maxAge {
			errorspkg.SendError(c, http.StatusUnauthorized, "timestamp_stale")
			c.Abort()
			return
		}
		// Compute HMAC signature
		data := ""
		data += utilspkg.Header(c, "X-Timestamp")
		data += utilspkg.Header(c, "X-API-Key")
		mac := hmac.New(sha256.New, []byte(viper.GetString("SIGN_SECRET")))
		mac.Write([]byte(data))
		expectedSignature := base64.StdEncoding.EncodeToString(mac.Sum(nil))
		if !hmac.Equal([]byte(signature), []byte(expectedSignature)) {
			errorspkg.SendError(c, http.StatusUnauthorized, "signature_invalid")
			c.Abort()
			return
		}
		// Validate Mfa_token JWT
		mfa_tokenHeader := utilspkg.Header(c, "Authorization")
		if mfa_tokenHeader == "" {
			errorspkg.SendError(c, http.StatusUnauthorized, "mfa_token_token_missing")
			c.Abort()
			return
		}
		mfa_tokenString := strings.TrimPrefix(mfa_tokenHeader, "Bearer ")
		mfa_tokenPayload, err := jwtpkg.ValidateMfa_tokenToken(mfa_tokenString)
		if err != nil {
			errorspkg.SendError(c, http.StatusUnauthorized, "mfa_token_token_invalid")
			c.Abort()
			return
		}
		_ = mfa_tokenPayload
		c.Next()
		return
	}
}

// Post_ownerMiddleware - Ensure user owns the post
// NOTE: If allow_admin is true, assumes User model has .IsAdmin field
func Post_ownerMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		userID := utilspkg.Locals[string](c, "user_id")
		_ = utilspkg.Param[string](c, "id")
		// Check if user is admin first
		store := Store
		if store == nil {
			errorspkg.SendError(c, http.StatusInternalServerError, "db_connection_failed")
			c.Abort()
			return
		}
		_, err := store.AuthGetUserByID(c.Request.Context(), userID)
		if err != nil {
			errorspkg.SendError(c, http.StatusNotFound, "user_not_found")
			c.Abort()
			return
		}
		// TODO: Implement resource ownership check
		// This would typically query the resource and check if UserID matches userID
		c.Next()
		return
	}
}

// ============================================
// CUSTOM USER-DEFINED MIDDLEWARE
// ============================================

// Request_idMiddleware - Custom middleware
// Handler implementation: middleware.RequestIDMiddleware
