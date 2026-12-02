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

	"github.com/go-chi/httprate"
	"github.com/golang-jwt/jwt/v5"
	"github.com/spf13/viper"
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
func SmartDashboardRedirectMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		userID := utilspkg.Locals[string](r, "user_id")
		if userID == "" {
			http.Redirect(w, r, "/login", http.StatusFound)
			return
		}
		role := utilspkg.Locals[string](r, "role")
		ok := role != ""
		if !ok {
			http.Redirect(w, r, "/login", http.StatusFound)
			return
		}
		dashBase := rbac.GetDashboardBasePath(role)
		http.Redirect(w, r, dashBase+"/", http.StatusFound)
		return
	})
}

// EnsureCorrectDashboardAccess prevents role-crossing between dashboards
func EnsureCorrectDashboardAccessMiddleware() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			userID := utilspkg.Locals[string](r, "user_id")
			if userID == "" {
				http.Redirect(w, r, "/login", http.StatusFound)
				return
			}
			role := utilspkg.Locals[string](r, "role")
			ok := role != ""
			if !ok {
				http.Redirect(w, r, "/login", http.StatusFound)
				return
			}
			correctDashBase := rbac.GetDashboardBasePath(role)
			currentPath := utilspkg.Path(r)
			if strings.HasPrefix(currentPath, "/super-admin") && role != "super_admin" {
				http.Redirect(w, r, correctDashBase+"/", http.StatusFound)
				return
			}
			if strings.HasPrefix(currentPath, "/admin") && role != "admin" {
				http.Redirect(w, r, correctDashBase+"/", http.StatusFound)
				return
			}
			if strings.HasPrefix(currentPath, "/moderator") && role != "moderator" {
				http.Redirect(w, r, correctDashBase+"/", http.StatusFound)
				return
			}
			if strings.HasPrefix(currentPath, "/dashboard") && role != "user" {
				http.Redirect(w, r, correctDashBase+"/", http.StatusFound)
				return
			}
			next.ServeHTTP(w, r)
			return
		})
	}
}

// ============================================
// RBAC PERMISSION CHECKS
// ============================================

// RequirePerm ensures user has specific permission using RBAC service
func RequirePerm(key string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			userID := utilspkg.Locals[string](r, "user_id")
			if userID == "" {
				if strings.HasPrefix(utilspkg.Path(r), "/api/") {
					errorspkg.SendError(w, http.StatusUnauthorized, "unauthorized")
					return
				}
				http.Redirect(w, r, "/login", http.StatusFound)
				return
			}
			// Prefer role from JWT claims (already in locals), fallback to RBAC service
			role := utilspkg.Locals[string](r, "role")
			hasRole := role != ""
			if !hasRole && RBACService != nil {
				// Only hit DB if claim is missing; this preserves zero-DB-call fast path
				store := Store
				if store == nil {
					errorspkg.SendError(w, http.StatusInternalServerError, "db_connection_failed")
					return
				}
				user, err := store.AuthGetUserByID(r.Context(), userID)
				if err != nil {
					if strings.HasPrefix(utilspkg.Path(r), "/api/") {
						errorspkg.SendError(w, http.StatusUnauthorized, "unauthorized")
						return
					}
					http.Redirect(w, r, "/login", http.StatusFound)
					return
				}
				role = string(user.Role)
			}
			if role == "" {
				errorspkg.SendError(w, http.StatusForbidden, "role_not_found")
				return
			}
			// If RBAC service exists, use it; otherwise do basic role comparison
			if RBACService != nil {
				has, _ := RBACService.HasPermission(context.Background(), userID, key)
				if !has {
					if strings.HasPrefix(utilspkg.Path(r), "/api/") {
						errorspkg.SendError(w, http.StatusForbidden, "forbidden")
						return
					}
					utilspkg.SetHeader(w, "HX-Redirect", "/403")
					http.Redirect(w, r, "/403", http.StatusFound)
					return
				}
			} else {
				// Fallback: super_admin bypass, others denied unless explicitly allowed
				if role != "super_admin" {
					if strings.HasPrefix(utilspkg.Path(r), "/api/") {
						errorspkg.SendError(w, http.StatusForbidden, "forbidden")
						return
					}
					utilspkg.SetHeader(w, "HX-Redirect", "/403")
					http.Redirect(w, r, "/403", http.StatusFound)
					return
				}
			}
			next.ServeHTTP(w, r)
			return
		})
	}
}

// RequireAnyPerm ensures user has at least one of the given permissions
func RequireAnyPerm(keys ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			userID := utilspkg.Locals[string](r, "user_id")
			if userID == "" {
				if strings.HasPrefix(utilspkg.Path(r), "/api/") {
					errorspkg.SendError(w, http.StatusUnauthorized, "unauthorized")
					return
				}
				http.Redirect(w, r, "/login", http.StatusFound)
				return
			}
			role := utilspkg.Locals[string](r, "role")
			hasRole := role != ""
			if !hasRole && RBACService != nil {
				store := Store
				if store == nil {
					errorspkg.SendError(w, http.StatusInternalServerError, "db_connection_failed")
					return
				}
				user, err := store.AuthGetUserByID(r.Context(), userID)
				if err != nil {
					if strings.HasPrefix(utilspkg.Path(r), "/api/") {
						errorspkg.SendError(w, http.StatusUnauthorized, "unauthorized")
						return
					}
					http.Redirect(w, r, "/login", http.StatusFound)
					return
				}
				role = string(user.Role)
			}
			if role == "" {
				errorspkg.SendError(w, http.StatusForbidden, "role_not_found")
				return
			}
			if RBACService != nil {
				var has bool
				for _, key := range keys {
					if has, _ = RBACService.HasPermission(context.Background(), userID, key); has {
						next.ServeHTTP(w, r)
						return
					}
				}
				if !has {
					if strings.HasPrefix(utilspkg.Path(r), "/api/") {
						errorspkg.SendError(w, http.StatusForbidden, "forbidden")
						return
					}
					utilspkg.SetHeader(w, "HX-Redirect", "/403")
					http.Redirect(w, r, "/403", http.StatusFound)
					return
				}
			} else {
				if role != "super_admin" {
					if strings.HasPrefix(utilspkg.Path(r), "/api/") {
						errorspkg.SendError(w, http.StatusForbidden, "forbidden")
						return
					}
					utilspkg.SetHeader(w, "HX-Redirect", "/403")
					http.Redirect(w, r, "/403", http.StatusFound)
					return
				}
			}
			next.ServeHTTP(w, r)
			return
		})
	}
}

// RequireAllPerms ensures user has all of the given permissions
func RequireAllPerms(keys ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			userID := utilspkg.Locals[string](r, "user_id")
			if userID == "" {
				if strings.HasPrefix(utilspkg.Path(r), "/api/") {
					errorspkg.SendError(w, http.StatusUnauthorized, "unauthorized")
					return
				}
				http.Redirect(w, r, "/login", http.StatusFound)
				return
			}
			role := utilspkg.Locals[string](r, "role")
			hasRole := role != ""
			if !hasRole && RBACService != nil {
				store := Store
				if store == nil {
					errorspkg.SendError(w, http.StatusInternalServerError, "db_connection_failed")
					return
				}
				user, err := store.AuthGetUserByID(r.Context(), userID)
				if err != nil {
					if strings.HasPrefix(utilspkg.Path(r), "/api/") {
						errorspkg.SendError(w, http.StatusUnauthorized, "unauthorized")
						return
					}
					http.Redirect(w, r, "/login", http.StatusFound)
					return
				}
				role = string(user.Role)
			}
			if role == "" {
				errorspkg.SendError(w, http.StatusForbidden, "role_not_found")
				return
			}
			if RBACService != nil {
				for _, key := range keys {
					has, _ := RBACService.HasPermission(context.Background(), userID, key)
					if !has {
						if strings.HasPrefix(utilspkg.Path(r), "/api/") {
							errorspkg.SendError(w, http.StatusForbidden, "forbidden")
							return
						}
						utilspkg.SetHeader(w, "HX-Redirect", "/403")
						http.Redirect(w, r, "/403", http.StatusFound)
						return
					}
				}
			} else {
				if role != "super_admin" {
					if strings.HasPrefix(utilspkg.Path(r), "/api/") {
						errorspkg.SendError(w, http.StatusForbidden, "forbidden")
						return
					}
					utilspkg.SetHeader(w, "HX-Redirect", "/403")
					http.Redirect(w, r, "/403", http.StatusFound)
					return
				}
			}
			next.ServeHTTP(w, r)
			return
		})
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
	KeyFn func(r *http.Request) string
}

// NewRateLimiter creates a rate limiter middleware (github.com/go-chi/httprate, sliding
// window, in-memory: counts are per pod — see httprate-redis to share limits).
func NewRateLimiter(cfg RateLimitConfig) func(http.Handler) http.Handler {
	window := cfg.Expiration
	if window <= 0 {
		window = time.Minute
	}
	return httprate.Limit(cfg.Max, window,
		httprate.WithKeyFuncs(func(r *http.Request) (string, error) {
			key := utilspkg.Header(r, "X-Forwarded-For", utilspkg.ClientIP(r))
			if cfg.KeyFn != nil {
				key = cfg.KeyFn(r)
			}
			return key + ":" + cfg.Key, nil
		}),
		httprate.WithLimitHandler(func(w http.ResponseWriter, r *http.Request) {
			errorspkg.SendError(w, http.StatusTooManyRequests, "too_many_requests")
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
func ApiAuthMiddleware() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// ── Validate User Auth JWT (from authentication config) ──
			authHeader := utilspkg.Header(r, "Authorization")
			if authHeader == "" {
				errorspkg.SendError(w, http.StatusUnauthorized, "authorization_missing")
				return
			}
			tokenString := strings.TrimPrefix(authHeader, "Bearer ")

			userPayload, err := jwtpkg.ValidateToken(tokenString)
			if err != nil {
				errorspkg.SendError(w, http.StatusUnauthorized, "invalid_token")
				return
			}

			// Push standard auth claims conditionally
			r = utilspkg.SetLocals(r, "user_id", userPayload.UserID)
			r = utilspkg.SetLocals(r, "email", userPayload.Email)
			r = utilspkg.SetLocals(r, "role", userPayload.Role)
			r = utilspkg.SetLocals(r, "verified", userPayload.Verified)

			// Push extra auth jwt claims (skip standard ones to avoid duplicates)
			next.ServeHTTP(w, r)
			return
		})
	}
}

// User_authMiddleware - Standard user JWT — used by auth system
func User_authMiddleware() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authHeader := utilspkg.Header(r, "Authorization")
			if authHeader == "" {
				errorspkg.SendError(w, http.StatusUnauthorized, "user_auth_token_missing")
				return
			}
			scheme := "Bearer "
			if !strings.HasPrefix(authHeader, scheme) {
				errorspkg.SendError(w, http.StatusUnauthorized, "invalid_auth_scheme")
				return
			}
			user_authString := strings.TrimPrefix(authHeader, scheme)

			user_authPayload, err := jwtpkg.ValidateUser_authToken(user_authString)
			if err != nil {
				errorspkg.SendError(w, http.StatusUnauthorized, "user_auth_token_invalid")
				return
			}

			// Push claims to locals only if push_to_locals is true
			r = utilspkg.SetLocals(r, "user_id", user_authPayload.UserID)
			r = utilspkg.SetLocals(r, "email", user_authPayload.Email)
			r = utilspkg.SetLocals(r, "role", user_authPayload.Role)
			r = utilspkg.SetLocals(r, "permissions", user_authPayload.Permissions)
			r = utilspkg.SetLocals(r, "user", user_authPayload)
			next.ServeHTTP(w, r)
			return
		})
	}
}

// Admin_tokenMiddleware -
// PREREQUISITE: Client must first call POST /api/auth/generate_user_token
// to obtain the token, then send it in header X-Admin-Token.
func Admin_tokenMiddleware() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authHeader := utilspkg.Header(r, "X-Admin-Token")
			if authHeader == "" {
				errorspkg.SendError(w, http.StatusUnauthorized, "admin_token_token_missing")
				return
			}
			scheme := "Bearer "
			if !strings.HasPrefix(authHeader, scheme) {
				errorspkg.SendError(w, http.StatusUnauthorized, "invalid_auth_scheme")
				return
			}
			admin_tokenString := strings.TrimPrefix(authHeader, scheme)

			admin_tokenPayload, err := jwtpkg.ValidateAdmin_tokenToken(admin_tokenString)
			if err != nil {
				errorspkg.SendError(w, http.StatusUnauthorized, "admin_token_token_invalid")
				return
			}

			// Push claims to locals only if push_to_locals is true
			r = utilspkg.SetLocals(r, "user_id", admin_tokenPayload.UserID)
			r = utilspkg.SetLocals(r, "role", admin_tokenPayload.Role)
			r = utilspkg.SetLocals(r, "permissions", admin_tokenPayload.Permissions)
			r = utilspkg.SetLocals(r, "admin_token", admin_tokenPayload)
			next.ServeHTTP(w, r)
			return
		})
	}
}

// Secure_apiMiddleware -
func Secure_apiMiddleware() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authHeader := utilspkg.Header(r, "X-Auth-Token")
			if authHeader == "" {
				errorspkg.SendError(w, http.StatusUnauthorized, "secure_api_token_missing")
				return
			}
			scheme := "Token "
			if !strings.HasPrefix(authHeader, scheme) {
				errorspkg.SendError(w, http.StatusUnauthorized, "invalid_auth_scheme")
				return
			}
			secure_apiString := strings.TrimPrefix(authHeader, scheme)

			secure_apiPayload, err := jwtpkg.ValidateSecure_apiToken(secure_apiString)
			if err != nil {
				errorspkg.SendError(w, http.StatusUnauthorized, "secure_api_token_invalid")
				return
			}

			// Push claims to locals only if push_to_locals is true
			r = utilspkg.SetLocals(r, "user_id", secure_apiPayload.UserID)
			r = utilspkg.SetLocals(r, "tier", secure_apiPayload.Tier)
			r = utilspkg.SetLocals(r, "is_premium", secure_apiPayload.IsPremium)
			r = utilspkg.SetLocals(r, "secure_api", secure_apiPayload)
			next.ServeHTTP(w, r)
			return
		})
	}
}

// Flexible_jwtMiddleware -
func Flexible_jwtMiddleware() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authHeader := utilspkg.Header(r, "Authorization")
			if authHeader == "" {
				errorspkg.SendError(w, http.StatusUnauthorized, "flexible_jwt_token_missing")
				return
			}
			scheme := "Bearer "
			if !strings.HasPrefix(authHeader, scheme) {
				errorspkg.SendError(w, http.StatusUnauthorized, "invalid_auth_scheme")
				return
			}
			flexible_jwtString := strings.TrimPrefix(authHeader, scheme)

			flexible_jwtPayload, err := jwtpkg.ValidateFlexible_jwtToken(flexible_jwtString)
			if err != nil {
				errorspkg.SendError(w, http.StatusUnauthorized, "flexible_jwt_token_invalid")
				return
			}

			// Push claims to locals only if push_to_locals is true
			r = utilspkg.SetLocals(r, "jwt_claims", flexible_jwtPayload)
			next.ServeHTTP(w, r)
			return
		})
	}
}

// Api_keyMiddleware - Standard API key validation
func Api_keyMiddleware() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			apiKey := utilspkg.Header(r, "X-API-Key")
			if apiKey == "" {
				errorspkg.SendError(w, http.StatusUnauthorized, "missing_api_key")
				return
			}
			expectedKey := viper.GetString("API_KEY")
			if apiKey != expectedKey {
				errorspkg.SendError(w, http.StatusUnauthorized, "invalid_api_key")
				return
			}
			next.ServeHTTP(w, r)
			return
		})
	}
}

// Partner_keyMiddleware - Partner-specific API key
func Partner_keyMiddleware() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			apiKey := utilspkg.Header(r, "X-Partner-Key")
			if apiKey == "" {
				errorspkg.SendError(w, http.StatusUnauthorized, "missing_api_key")
				return
			}
			expectedKey := viper.GetString("PARTNER_API_KEY")
			if apiKey != expectedKey {
				errorspkg.SendError(w, http.StatusUnauthorized, "invalid_api_key")
				return
			}
			next.ServeHTTP(w, r)
			return
		})
	}
}

// Web_sessionMiddleware - Session-based auth for web routes
func Web_sessionMiddleware() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !utilspkg.SessionAuthenticated(r) {
				utilspkg.SetHeader(w, "HX-Redirect", "/login")
				http.Redirect(w, r, "/login", http.StatusFound)
				return
			}
			next.ServeHTTP(w, r)
			return
		})
	}
}

// Ip_rate_limitMiddleware - IP-based rate limiting
func Ip_rate_limitMiddleware() func(http.Handler) http.Handler {
	window, _ := time.ParseDuration("1m")
	return NewRateLimiter(RateLimitConfig{
		Max:        100,
		Expiration: window,
		Key:        "Ip_rate_limit",
		KeyFn: func(r *http.Request) string {
			return utilspkg.ClientIP(r)
		},
	})
}

// User_rate_limitMiddleware - User-based rate limiting
func User_rate_limitMiddleware() func(http.Handler) http.Handler {
	window, _ := time.ParseDuration("1m")
	return NewRateLimiter(RateLimitConfig{
		Max:        60,
		Expiration: window,
		Key:        "User_rate_limit",
		KeyFn: func(r *http.Request) string {
			if userID := utilspkg.Locals[string](r, "user_id"); userID != "" {
				return fmt.Sprintf("user_%v", userID)
			}
			return utilspkg.ClientIP(r)
		},
	})
}

// Api_key_rate_limitMiddleware - High limit for API keys
func Api_key_rate_limitMiddleware() func(http.Handler) http.Handler {
	window, _ := time.ParseDuration("1h")
	return NewRateLimiter(RateLimitConfig{
		Max:        1000,
		Expiration: window,
		Key:        "Api_key_rate_limit",
		KeyFn: func(r *http.Request) string {
			return utilspkg.Header(r, "X-API-Key")
		},
	})
}

// Mobile_headersMiddleware - Validate mobile app headers
func Mobile_headersMiddleware() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if utilspkg.Header(r, "X-App-Version") == "" {
				errorspkg.SendError(w, http.StatusBadRequest, "missing_header_-")
				return
			}
			if utilspkg.Header(r, "X-Platform") == "" {
				errorspkg.SendError(w, http.StatusBadRequest, "missing_header_-")
				return
			}
			if utilspkg.Header(r, "X-Device-ID") == "" {
				errorspkg.SendError(w, http.StatusBadRequest, "missing_header_-")
				return
			}
			next.ServeHTTP(w, r)
			return
		})
	}
}

// Api_versionMiddleware - Validate API version
func Api_versionMiddleware() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if utilspkg.Header(r, "X-API-Version") == "" {
				errorspkg.SendError(w, http.StatusBadRequest, "missing_header_-")
				return
			}
			if utilspkg.Header(r, "X-API-Version") != "v2" {
				errorspkg.SendError(w, http.StatusBadRequest, "invalid_header_-")
				return
			}
			next.ServeHTTP(w, r)
			return
		})
	}
}

// Secure_endpointMiddleware - API key + Admin JWT + inline device JWT
func Secure_endpointMiddleware() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// ── Validate User Auth JWT (from authentication config) ──
			authHeader := utilspkg.Header(r, "Authorization")
			if authHeader == "" {
				errorspkg.SendError(w, http.StatusUnauthorized, "authorization_missing")
				return
			}
			tokenString := strings.TrimPrefix(authHeader, "Bearer ")
			userPayload, err := jwtpkg.ValidateToken(tokenString)
			if err != nil {
				errorspkg.SendError(w, http.StatusUnauthorized, "invalid_token")
				return
			}
			// Push standard auth claims conditionally
			r = utilspkg.SetLocals(r, "user_id", userPayload.UserID)
			r = utilspkg.SetLocals(r, "email", userPayload.Email)
			r = utilspkg.SetLocals(r, "role", userPayload.Role)
			r = utilspkg.SetLocals(r, "verified", userPayload.Verified)
			// Push extra auth jwt claims (skip standard ones to avoid duplicates)
			// Validate API Key
			apiKey := utilspkg.Header(r, "X-API-Key")
			if apiKey == "" {
				errorspkg.SendError(w, http.StatusUnauthorized, "api_key_missing")
				return
			}
			expectedAPIKey := viper.GetString("API_KEY")
			if apiKey != expectedAPIKey {
				errorspkg.SendError(w, http.StatusUnauthorized, "api_key_invalid")
				return
			}
			// Validate Admin_token JWT
			admin_tokenHeader := utilspkg.Header(r, "X-Admin-Token")
			if admin_tokenHeader == "" {
				errorspkg.SendError(w, http.StatusUnauthorized, "admin_token_token_missing")
				return
			}
			admin_tokenString := strings.TrimPrefix(admin_tokenHeader, "Bearer ")
			admin_tokenPayload, err := jwtpkg.ValidateAdmin_tokenToken(admin_tokenString)
			if err != nil {
				errorspkg.SendError(w, http.StatusUnauthorized, "admin_token_token_invalid")
				return
			}
			r = utilspkg.SetLocals(r, "user_id", admin_tokenPayload.UserID)
			r = utilspkg.SetLocals(r, "role", admin_tokenPayload.Role)
			r = utilspkg.SetLocals(r, "permissions", admin_tokenPayload.Permissions)
			// Validate Device_token JWT
			device_tokenHeader := utilspkg.Header(r, "Authorization")
			if device_tokenHeader == "" {
				errorspkg.SendError(w, http.StatusUnauthorized, "device_token_token_missing")
				return
			}
			device_tokenString := strings.TrimPrefix(device_tokenHeader, "Bearer ")
			device_tokenPayload, err := jwtpkg.ValidateDevice_tokenToken(device_tokenString)
			if err != nil {
				errorspkg.SendError(w, http.StatusUnauthorized, "device_token_token_invalid")
				return
			}
			r = utilspkg.SetLocals(r, "device_id", device_tokenPayload.DeviceID)
			r = utilspkg.SetLocals(r, "fingerprint", device_tokenPayload.Fingerprint)
			next.ServeHTTP(w, r)
			return
		})
	}
}

// Multi_factorMiddleware - Multi-factor authentication
func Multi_factorMiddleware() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Validate API Key
			apiKey := utilspkg.Header(r, "X-API-Key")
			if apiKey == "" {
				errorspkg.SendError(w, http.StatusUnauthorized, "api_key_missing")
				return
			}
			expectedAPIKey := viper.GetString("API_KEY")
			if apiKey != expectedAPIKey {
				errorspkg.SendError(w, http.StatusUnauthorized, "api_key_invalid")
				return
			}
			// Validate HMAC Signature
			signature := utilspkg.Header(r, "X-Request-Signature")
			timestamp := utilspkg.Header(r, "X-Timestamp")
			if signature == "" || timestamp == "" {
				errorspkg.SendError(w, http.StatusUnauthorized, "signature_headers_missing")
				return
			}
			// Parse timestamp
			requestTime, err := time.Parse(time.RFC3339, timestamp)
			if err != nil {
				errorspkg.SendError(w, http.StatusUnauthorized, "timestamp_invalid_format")
				return
			}
			// Check timestamp window
			maxAge, _ := time.ParseDuration("5m")
			if time.Since(requestTime) > maxAge {
				errorspkg.SendError(w, http.StatusUnauthorized, "timestamp_stale")
				return
			}
			// Compute HMAC signature
			data := ""
			data += utilspkg.Header(r, "X-Timestamp")
			data += utilspkg.Header(r, "X-API-Key")
			mac := hmac.New(sha256.New, []byte(viper.GetString("SIGN_SECRET")))
			mac.Write([]byte(data))
			expectedSignature := base64.StdEncoding.EncodeToString(mac.Sum(nil))
			if !hmac.Equal([]byte(signature), []byte(expectedSignature)) {
				errorspkg.SendError(w, http.StatusUnauthorized, "signature_invalid")
				return
			}
			// Validate Mfa_token JWT
			mfa_tokenHeader := utilspkg.Header(r, "Authorization")
			if mfa_tokenHeader == "" {
				errorspkg.SendError(w, http.StatusUnauthorized, "mfa_token_token_missing")
				return
			}
			mfa_tokenString := strings.TrimPrefix(mfa_tokenHeader, "Bearer ")
			mfa_tokenPayload, err := jwtpkg.ValidateMfa_tokenToken(mfa_tokenString)
			if err != nil {
				errorspkg.SendError(w, http.StatusUnauthorized, "mfa_token_token_invalid")
				return
			}
			_ = mfa_tokenPayload
			next.ServeHTTP(w, r)
			return
		})
	}
}

// Post_ownerMiddleware - Ensure user owns the post
// NOTE: If allow_admin is true, assumes User model has .IsAdmin field
func Post_ownerMiddleware() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			userID := utilspkg.Locals[string](r, "user_id")
			_ = utilspkg.Param[string](r, "id")
			// Check if user is admin first
			store := Store
			if store == nil {
				errorspkg.SendError(w, http.StatusInternalServerError, "db_connection_failed")
				return
			}
			_, err := store.AuthGetUserByID(r.Context(), userID)
			if err != nil {
				errorspkg.SendError(w, http.StatusNotFound, "user_not_found")
				return
			}
			// TODO: Implement resource ownership check
			// This would typically query the resource and check if UserID matches userID
			next.ServeHTTP(w, r)
			return
		})
	}
}

// ============================================
// CUSTOM USER-DEFINED MIDDLEWARE
// ============================================

// Request_idMiddleware - Custom middleware
// Handler implementation: middleware.RequestIDMiddleware
