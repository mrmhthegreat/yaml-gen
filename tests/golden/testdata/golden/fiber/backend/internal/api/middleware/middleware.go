package middleware

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"fmt"
	"github.com/gofiber/fiber/v3"
	"log"
	repopkg "sandbox/shared/repository"
	"strconv"
	"strings"
	"time"
	// v3 extractors package — shared by csrf + session middleware (replaces
	// v2's KeyLookup "header:X" / "cookie:Y" string format).
	"github.com/gofiber/fiber/v3/extractors"
	"github.com/gofiber/fiber/v3/middleware/compress"
	"github.com/gofiber/fiber/v3/middleware/cors"
	"github.com/gofiber/fiber/v3/middleware/csrf"
	"github.com/gofiber/fiber/v3/middleware/encryptcookie"
	"github.com/gofiber/fiber/v3/middleware/limiter"
	"github.com/gofiber/fiber/v3/middleware/logger"
	"github.com/gofiber/fiber/v3/middleware/session"
	"github.com/golang-jwt/jwt/v5"
	"github.com/spf13/viper"
	"sandbox/backend/config"
	i18npkg "sandbox/backend/pkg/i18n"
	jwtpkg "sandbox/shared/jwt"
	rbac "sandbox/shared/rbac"
	"sandbox/shared/repository"

	errorspkg "sandbox/backend/pkg/errors"
	utilspkg "sandbox/backend/pkg/utils"
	resppkg "sandbox/shared/response"
)

// Store is the sqlc store; routes.SetupRoutes assigns it once (like RBACService).
var Store *repopkg.Store

// Global RBAC service instance
var RBACService *rbac.RBACService

// ============================================
// GLOBAL MIDDLEWARE SETUP
// ============================================

// SetupGlobalMiddleware configures global app-wide middleware
func SetupGlobalMiddleware(app *fiber.App) {
	app.Use(MaintenanceMiddleware())
	app.Use(compress.New(compress.Config{
		Level: compress.LevelBestSpeed,
	}))
	app.Use(logger.New(logger.Config{
		Format: "[${time}] ${status} - ${latency} ${method} ${path}\n",
	}))
	// CORS (v3) — AllowOrigins/AllowHeaders/AllowMethods are now []string
	// (was comma-separated string in v2). Slices split on commas here so
	// the YAML stays "GET, POST, PUT" (single string).
	app.Use(cors.New(cors.Config{
		AllowOrigins:     strings.Split("*", ","),
		AllowHeaders:     strings.Split("Origin, Content-Type, Accept, Authorization", ","),
		AllowMethods:     strings.Split("GET, POST, PUT, DELETE, OPTIONS, PATCH", ","),
		AllowCredentials: false,
	}))
}

func SetupWebMiddleware(web fiber.Router, cfg *config.Config, store *session.Store) {
	web.Use(session.New(session.Config{
		Extractor:      extractors.FromCookie("session_id"),
		Store:          store,
		CookieHTTPOnly: true,
		CookieSecure:   false,
		CookieSameSite: "Lax",
		IdleTimeout:    24 * time.Hour,
	}))
	web.Use(encryptcookie.New(encryptcookie.Config{
		Key: viper.GetString("SESSION_SECRET"),
	}))
	web.Use(CSRFMiddleware(store))
	// i18n — load the translation catalogues once at startup. Handlers call
	// i18npkg.Translate(msgID, c, data); the language is detected per request
	// (cookie → Accept-Language → default). The gofiber contrib fiberi18n
	// middleware targets Fiber v2 and does not compile against v3.
	i18npkg.Init("./locales")
	// observability middleware — wire your handlers here
	web.Use(MaintenanceMiddleware())
}

// ============================================
// CORE MIDDLEWARE FUNCTIONS
// ============================================

// MaintenanceMiddleware handles maintenance mode and basic route filtering
func MaintenanceMiddleware() fiber.Handler {
	return func(c fiber.Ctx) error {
		if viper.GetBool("MAINTENANCE_MODE") {
			path := c.Path()
			// Check if path is excluded from maintenance mode
			if strings.HasPrefix(path, "/under-maintenance") {
				return c.Next()
			}
			if strings.HasPrefix(path, "/static/") {
				return c.Next()
			}
			if strings.HasPrefix(path, "/health") {
				return c.Next()
			}
			// API routes return JSON error
			if strings.HasPrefix(path, "/api/") {
				return errorspkg.SendError(c, fiber.StatusServiceUnavailable, "service_unavailable_maintenance")
			}
			// Web routes redirect to maintenance page
			c.Set("HX-Redirect", "/under-maintenance")
			return c.Redirect().To("/under-maintenance")
		}
		return c.Next()
	}
}

// ============================================
// SESSION-BASED AUTHENTICATION
// ============================================

// Web_authMiddleware ensures user is authenticated via session
func Web_authMiddleware() fiber.Handler {
	return func(c fiber.Ctx) error {
		sess := session.FromContext(c)
		if sess == nil {
			c.Set("HX-Redirect", "/user/auth/login")
			return c.Redirect().To("/user/auth/login")
		}
		// NOTE: fiber v3's session.Middleware has no Release() (that
		// was v2's *session.Session) — the middleware auto-saves.

		auth := sess.Get("authenticated")
		userIDVal := sess.Get("user_id")
		var userID string
		var ok bool
		if userIDUint, okUint := userIDVal.(string); okUint {
			userID = userIDUint
			ok = true
		}
		role, _ := sess.Get("role").(string)

		if auth != true || !ok || userID == "" {
			c.Set("HX-Redirect", "/user/auth/login")
			return c.Redirect().To("/user/auth/login")
		}

		c.Locals("user_id", userID)
		c.Locals("role", role)
		return c.Next()
	}
}

// ============================================
// CSRF PROTECTION
// ============================================

func CSRFMiddleware(store *session.Store) fiber.Handler {
	header := "X-CSRFToken"
	formField := "csrf_token"
	// Chain header + form extractors so the token can be sent via
	// either channel (header on AJAX, form field on plain HTML POST).
	extractor := extractors.Chain(
		extractors.FromHeader(header),
		extractors.FromForm(formField),
	)
	return csrf.New(csrf.Config{
		Extractor:      extractor,
		CookieName:     "csrf_",
		CookieSameSite: "Lax",
		IdleTimeout:    1 * time.Hour, // v3 default is 30m (was 1h in v2)
		Session:        store,
		ErrorHandler: func(c fiber.Ctx, err error) error {
			return errorspkg.SendError(c, fiber.StatusForbidden, "invalid_csrf_token")
		},
	})
}

// ============================================
// DASHBOARD ACCESS CONTROL
// ============================================

// SmartDashboardRedirect redirects user to their correct dashboard home
func SmartDashboardRedirectMiddleware(c fiber.Ctx) error {
	userID := utilspkg.Locals[string](c, "user_id")
	if userID == "" {
		return c.Redirect().To("/login")
	}
	role := utilspkg.Locals[string](c, "role")
	ok := role != ""
	if !ok {
		return c.Redirect().To("/login")
	}
	dashBase := rbac.GetDashboardBasePath(role)
	return c.Redirect().To(dashBase + "/")
}

// EnsureCorrectDashboardAccess prevents role-crossing between dashboards
func EnsureCorrectDashboardAccessMiddleware() fiber.Handler {
	return func(c fiber.Ctx) error {
		userID := utilspkg.Locals[string](c, "user_id")
		if userID == "" {
			return c.Redirect().To("/login")
		}
		role := utilspkg.Locals[string](c, "role")
		ok := role != ""
		if !ok {
			return c.Redirect().To("/login")
		}
		correctDashBase := rbac.GetDashboardBasePath(role)
		currentPath := utilspkg.Path(c)
		if strings.HasPrefix(currentPath, "/super-admin") && role != "super_admin" {
			return c.Redirect().To(correctDashBase + "/")
		}
		if strings.HasPrefix(currentPath, "/admin") && role != "admin" {
			return c.Redirect().To(correctDashBase + "/")
		}
		if strings.HasPrefix(currentPath, "/moderator") && role != "moderator" {
			return c.Redirect().To(correctDashBase + "/")
		}
		if strings.HasPrefix(currentPath, "/dashboard") && role != "user" {
			return c.Redirect().To(correctDashBase + "/")
		}
		return c.Next()
	}
}

// ============================================
// RBAC PERMISSION CHECKS
// ============================================

// RequirePerm ensures user has specific permission using RBAC service
func RequirePerm(key string) fiber.Handler {
	return func(c fiber.Ctx) error {
		userID := utilspkg.Locals[string](c, "user_id")
		if userID == "" {
			if strings.HasPrefix(utilspkg.Path(c), "/api/") {
				return errorspkg.SendError(c, fiber.StatusUnauthorized, "unauthorized")
			}
			return c.Redirect().To("/login")
		}
		// Prefer role from JWT claims (already in locals), fallback to RBAC service
		role := utilspkg.Locals[string](c, "role")
		hasRole := role != ""
		if !hasRole && RBACService != nil {
			// Only hit DB if claim is missing; this preserves zero-DB-call fast path
			store := Store
			if store == nil {
				return errorspkg.SendError(c, fiber.StatusInternalServerError, "db_connection_failed")
			}
			user, err := store.AuthGetUserByID(c.Context(), userID)
			if err != nil {
				if strings.HasPrefix(utilspkg.Path(c), "/api/") {
					return errorspkg.SendError(c, fiber.StatusUnauthorized, "unauthorized")
				}
				return c.Redirect().To("/login")
			}
			role = string(user.Role)
		}
		if role == "" {
			return errorspkg.SendError(c, fiber.StatusForbidden, "role_not_found")
		}
		// If RBAC service exists, use it; otherwise do basic role comparison
		if RBACService != nil {
			has, _ := RBACService.HasPermission(context.Background(), userID, key)
			if !has {
				if strings.HasPrefix(utilspkg.Path(c), "/api/") {
					return errorspkg.SendError(c, fiber.StatusForbidden, "forbidden")
				}
				utilspkg.SetHeader(c, "HX-Redirect", "/403")
				return c.Redirect().To("/403")
			}
		} else {
			// Fallback: super_admin bypass, others denied unless explicitly allowed
			if role != "super_admin" {
				if strings.HasPrefix(utilspkg.Path(c), "/api/") {
					return errorspkg.SendError(c, fiber.StatusForbidden, "forbidden")
				}
				utilspkg.SetHeader(c, "HX-Redirect", "/403")
				return c.Redirect().To("/403")
			}
		}
		return c.Next()
	}
}

// RequireAnyPerm ensures user has at least one of the given permissions
func RequireAnyPerm(keys ...string) fiber.Handler {
	return func(c fiber.Ctx) error {
		userID := utilspkg.Locals[string](c, "user_id")
		if userID == "" {
			if strings.HasPrefix(utilspkg.Path(c), "/api/") {
				return errorspkg.SendError(c, fiber.StatusUnauthorized, "unauthorized")
			}
			return c.Redirect().To("/login")
		}
		role := utilspkg.Locals[string](c, "role")
		hasRole := role != ""
		if !hasRole && RBACService != nil {
			store := Store
			if store == nil {
				return errorspkg.SendError(c, fiber.StatusInternalServerError, "db_connection_failed")
			}
			user, err := store.AuthGetUserByID(c.Context(), userID)
			if err != nil {
				if strings.HasPrefix(utilspkg.Path(c), "/api/") {
					return errorspkg.SendError(c, fiber.StatusUnauthorized, "unauthorized")
				}
				return c.Redirect().To("/login")
			}
			role = string(user.Role)
		}
		if role == "" {
			return errorspkg.SendError(c, fiber.StatusForbidden, "role_not_found")
		}
		if RBACService != nil {
			var has bool
			for _, key := range keys {
				if has, _ = RBACService.HasPermission(context.Background(), userID, key); has {
					return c.Next()
				}
			}
			if !has {
				if strings.HasPrefix(utilspkg.Path(c), "/api/") {
					return errorspkg.SendError(c, fiber.StatusForbidden, "forbidden")
				}
				utilspkg.SetHeader(c, "HX-Redirect", "/403")
				return c.Redirect().To("/403")
			}
		} else {
			if role != "super_admin" {
				if strings.HasPrefix(utilspkg.Path(c), "/api/") {
					return errorspkg.SendError(c, fiber.StatusForbidden, "forbidden")
				}
				utilspkg.SetHeader(c, "HX-Redirect", "/403")
				return c.Redirect().To("/403")
			}
		}
		return c.Next()
	}
}

// RequireAllPerms ensures user has all of the given permissions
func RequireAllPerms(keys ...string) fiber.Handler {
	return func(c fiber.Ctx) error {
		userID := utilspkg.Locals[string](c, "user_id")
		if userID == "" {
			if strings.HasPrefix(utilspkg.Path(c), "/api/") {
				return errorspkg.SendError(c, fiber.StatusUnauthorized, "unauthorized")
			}
			return c.Redirect().To("/login")
		}
		role := utilspkg.Locals[string](c, "role")
		hasRole := role != ""
		if !hasRole && RBACService != nil {
			store := Store
			if store == nil {
				return errorspkg.SendError(c, fiber.StatusInternalServerError, "db_connection_failed")
			}
			user, err := store.AuthGetUserByID(c.Context(), userID)
			if err != nil {
				if strings.HasPrefix(utilspkg.Path(c), "/api/") {
					return errorspkg.SendError(c, fiber.StatusUnauthorized, "unauthorized")
				}
				return c.Redirect().To("/login")
			}
			role = string(user.Role)
		}
		if role == "" {
			return errorspkg.SendError(c, fiber.StatusForbidden, "role_not_found")
		}
		if RBACService != nil {
			for _, key := range keys {
				has, _ := RBACService.HasPermission(context.Background(), userID, key)
				if !has {
					if strings.HasPrefix(utilspkg.Path(c), "/api/") {
						return errorspkg.SendError(c, fiber.StatusForbidden, "forbidden")
					}
					utilspkg.SetHeader(c, "HX-Redirect", "/403")
					return c.Redirect().To("/403")
				}
			}
		} else {
			if role != "super_admin" {
				if strings.HasPrefix(utilspkg.Path(c), "/api/") {
					return errorspkg.SendError(c, fiber.StatusForbidden, "forbidden")
				}
				utilspkg.SetHeader(c, "HX-Redirect", "/403")
				return c.Redirect().To("/403")
			}
		}
		return c.Next()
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
	KeyFn func(c fiber.Ctx) string
}

// NewRateLimiter creates a new rate limiter middleware
func NewRateLimiter(cfg RateLimitConfig) fiber.Handler {
	return limiter.New(limiter.Config{
		Max:        cfg.Max,
		Expiration: cfg.Expiration,
		KeyGenerator: func(c fiber.Ctx) string {
			if cfg.KeyFn != nil {
				return cfg.KeyFn(c) + ":" + cfg.Key
			}
			return utilspkg.Header(c, "X-Forwarded-For", utilspkg.ClientIP(c)) + ":" + cfg.Key
		},
		LimitReached: func(c fiber.Ctx) error {
			return errorspkg.SendError(c, fiber.StatusTooManyRequests, "too_many_requests")
		},
	})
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
func ApiAuthMiddleware() fiber.Handler {
	return func(c fiber.Ctx) error {
		// ── Validate User Auth JWT (from authentication config) ──
		authHeader := utilspkg.Header(c, "Authorization")
		if authHeader == "" {
			return errorspkg.SendError(c, fiber.StatusUnauthorized, "authorization_missing")
		}
		tokenString := strings.TrimPrefix(authHeader, "Bearer ")

		userPayload, err := jwtpkg.ValidateToken(tokenString)
		if err != nil {
			return errorspkg.SendError(c, fiber.StatusUnauthorized, "invalid_token")
		}

		// Push standard auth claims conditionally
		utilspkg.SetLocals(c, "user_id", userPayload.UserID)
		utilspkg.SetLocals(c, "email", userPayload.Email)
		utilspkg.SetLocals(c, "role", userPayload.Role)
		utilspkg.SetLocals(c, "verified", userPayload.Verified)

		// Push extra auth jwt claims (skip standard ones to avoid duplicates)
		return c.Next()
	}
}

// User_authMiddleware - Standard user JWT — used by auth system
func User_authMiddleware() fiber.Handler {
	return func(c fiber.Ctx) error {
		authHeader := utilspkg.Header(c, "Authorization")
		if authHeader == "" {
			return errorspkg.SendError(c, fiber.StatusUnauthorized, "user_auth_token_missing")
		}
		scheme := "Bearer "
		if !strings.HasPrefix(authHeader, scheme) {
			return errorspkg.SendError(c, fiber.StatusUnauthorized, "invalid_auth_scheme")
		}
		user_authString := strings.TrimPrefix(authHeader, scheme)

		user_authPayload, err := jwtpkg.ValidateUser_authToken(user_authString)
		if err != nil {
			return errorspkg.SendError(c, fiber.StatusUnauthorized, "user_auth_token_invalid")
		}

		// Push claims to locals only if push_to_locals is true
		utilspkg.SetLocals(c, "user_id", user_authPayload.UserID)
		utilspkg.SetLocals(c, "email", user_authPayload.Email)
		utilspkg.SetLocals(c, "role", user_authPayload.Role)
		utilspkg.SetLocals(c, "permissions", user_authPayload.Permissions)
		utilspkg.SetLocals(c, "user", user_authPayload)
		return c.Next()
	}
}

// Admin_tokenMiddleware -
// PREREQUISITE: Client must first call POST /api/auth/generate_user_token
// to obtain the token, then send it in header X-Admin-Token.
func Admin_tokenMiddleware() fiber.Handler {
	return func(c fiber.Ctx) error {
		authHeader := utilspkg.Header(c, "X-Admin-Token")
		if authHeader == "" {
			return errorspkg.SendError(c, fiber.StatusUnauthorized, "admin_token_token_missing")
		}
		scheme := "Bearer "
		if !strings.HasPrefix(authHeader, scheme) {
			return errorspkg.SendError(c, fiber.StatusUnauthorized, "invalid_auth_scheme")
		}
		admin_tokenString := strings.TrimPrefix(authHeader, scheme)

		admin_tokenPayload, err := jwtpkg.ValidateAdmin_tokenToken(admin_tokenString)
		if err != nil {
			return errorspkg.SendError(c, fiber.StatusUnauthorized, "admin_token_token_invalid")
		}

		// Push claims to locals only if push_to_locals is true
		utilspkg.SetLocals(c, "user_id", admin_tokenPayload.UserID)
		utilspkg.SetLocals(c, "role", admin_tokenPayload.Role)
		utilspkg.SetLocals(c, "permissions", admin_tokenPayload.Permissions)
		utilspkg.SetLocals(c, "admin_token", admin_tokenPayload)
		return c.Next()
	}
}

// Secure_apiMiddleware -
func Secure_apiMiddleware() fiber.Handler {
	return func(c fiber.Ctx) error {
		authHeader := utilspkg.Header(c, "X-Auth-Token")
		if authHeader == "" {
			return errorspkg.SendError(c, fiber.StatusUnauthorized, "secure_api_token_missing")
		}
		scheme := "Token "
		if !strings.HasPrefix(authHeader, scheme) {
			return errorspkg.SendError(c, fiber.StatusUnauthorized, "invalid_auth_scheme")
		}
		secure_apiString := strings.TrimPrefix(authHeader, scheme)

		secure_apiPayload, err := jwtpkg.ValidateSecure_apiToken(secure_apiString)
		if err != nil {
			return errorspkg.SendError(c, fiber.StatusUnauthorized, "secure_api_token_invalid")
		}

		// Push claims to locals only if push_to_locals is true
		utilspkg.SetLocals(c, "user_id", secure_apiPayload.UserID)
		utilspkg.SetLocals(c, "tier", secure_apiPayload.Tier)
		utilspkg.SetLocals(c, "is_premium", secure_apiPayload.IsPremium)
		utilspkg.SetLocals(c, "secure_api", secure_apiPayload)
		return c.Next()
	}
}

// Flexible_jwtMiddleware -
func Flexible_jwtMiddleware() fiber.Handler {
	return func(c fiber.Ctx) error {
		authHeader := utilspkg.Header(c, "Authorization")
		if authHeader == "" {
			return errorspkg.SendError(c, fiber.StatusUnauthorized, "flexible_jwt_token_missing")
		}
		scheme := "Bearer "
		if !strings.HasPrefix(authHeader, scheme) {
			return errorspkg.SendError(c, fiber.StatusUnauthorized, "invalid_auth_scheme")
		}
		flexible_jwtString := strings.TrimPrefix(authHeader, scheme)

		flexible_jwtPayload, err := jwtpkg.ValidateFlexible_jwtToken(flexible_jwtString)
		if err != nil {
			return errorspkg.SendError(c, fiber.StatusUnauthorized, "flexible_jwt_token_invalid")
		}

		// Push claims to locals only if push_to_locals is true
		utilspkg.SetLocals(c, "jwt_claims", flexible_jwtPayload)
		return c.Next()
	}
}

// Api_keyMiddleware - Standard API key validation
func Api_keyMiddleware() fiber.Handler {
	return func(c fiber.Ctx) error {
		apiKey := utilspkg.Header(c, "X-API-Key")
		if apiKey == "" {
			return errorspkg.SendError(c, fiber.StatusUnauthorized, "missing_api_key")
		}
		expectedKey := viper.GetString("API_KEY")
		if apiKey != expectedKey {
			return errorspkg.SendError(c, fiber.StatusUnauthorized, "invalid_api_key")
		}
		return c.Next()
	}
}

// Partner_keyMiddleware - Partner-specific API key
func Partner_keyMiddleware() fiber.Handler {
	return func(c fiber.Ctx) error {
		apiKey := utilspkg.Header(c, "X-Partner-Key")
		if apiKey == "" {
			return errorspkg.SendError(c, fiber.StatusUnauthorized, "missing_api_key")
		}
		expectedKey := viper.GetString("PARTNER_API_KEY")
		if apiKey != expectedKey {
			return errorspkg.SendError(c, fiber.StatusUnauthorized, "invalid_api_key")
		}
		return c.Next()
	}
}

// Web_sessionMiddleware - Session-based auth for web routes
func Web_sessionMiddleware() fiber.Handler {
	return func(c fiber.Ctx) error {
		if !utilspkg.SessionAuthenticated(c) {
			utilspkg.SetHeader(c, "HX-Redirect", "/login")
			return c.Redirect().To("/login")
		}
		return c.Next()
	}
}

// Ip_rate_limitMiddleware - IP-based rate limiting
func Ip_rate_limitMiddleware() fiber.Handler {
	window, _ := time.ParseDuration("1m")
	return NewRateLimiter(RateLimitConfig{
		Max:        100,
		Expiration: window,
		Key:        "Ip_rate_limit",
		KeyFn: func(c fiber.Ctx) string {
			return utilspkg.ClientIP(c)
		},
	})
}

// User_rate_limitMiddleware - User-based rate limiting
func User_rate_limitMiddleware() fiber.Handler {
	window, _ := time.ParseDuration("1m")
	return NewRateLimiter(RateLimitConfig{
		Max:        60,
		Expiration: window,
		Key:        "User_rate_limit",
		KeyFn: func(c fiber.Ctx) string {
			if userID := utilspkg.Locals[string](c, "user_id"); userID != "" {
				return fmt.Sprintf("user_%v", userID)
			}
			return utilspkg.ClientIP(c)
		},
	})
}

// Api_key_rate_limitMiddleware - High limit for API keys
func Api_key_rate_limitMiddleware() fiber.Handler {
	window, _ := time.ParseDuration("1h")
	return NewRateLimiter(RateLimitConfig{
		Max:        1000,
		Expiration: window,
		Key:        "Api_key_rate_limit",
		KeyFn: func(c fiber.Ctx) string {
			return utilspkg.Header(c, "X-API-Key")
		},
	})
}

// Mobile_headersMiddleware - Validate mobile app headers
func Mobile_headersMiddleware() fiber.Handler {
	return func(c fiber.Ctx) error {
		if utilspkg.Header(c, "X-App-Version") == "" {
			return errorspkg.SendError(c, fiber.StatusBadRequest, "missing_header_-")
		}
		if utilspkg.Header(c, "X-Platform") == "" {
			return errorspkg.SendError(c, fiber.StatusBadRequest, "missing_header_-")
		}
		if utilspkg.Header(c, "X-Device-ID") == "" {
			return errorspkg.SendError(c, fiber.StatusBadRequest, "missing_header_-")
		}
		return c.Next()
	}
}

// Api_versionMiddleware - Validate API version
func Api_versionMiddleware() fiber.Handler {
	return func(c fiber.Ctx) error {
		if utilspkg.Header(c, "X-API-Version") == "" {
			return errorspkg.SendError(c, fiber.StatusBadRequest, "missing_header_-")
		}
		if utilspkg.Header(c, "X-API-Version") != "v2" {
			return errorspkg.SendError(c, fiber.StatusBadRequest, "invalid_header_-")
		}
		return c.Next()
	}
}

// Secure_endpointMiddleware - API key + Admin JWT + inline device JWT
func Secure_endpointMiddleware() fiber.Handler {
	return func(c fiber.Ctx) error {
		// ── Validate User Auth JWT (from authentication config) ──
		authHeader := utilspkg.Header(c, "Authorization")
		if authHeader == "" {
			return errorspkg.SendError(c, fiber.StatusUnauthorized, "authorization_missing")
		}
		tokenString := strings.TrimPrefix(authHeader, "Bearer ")
		userPayload, err := jwtpkg.ValidateToken(tokenString)
		if err != nil {
			return errorspkg.SendError(c, fiber.StatusUnauthorized, "invalid_token")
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
			return errorspkg.SendError(c, fiber.StatusUnauthorized, "api_key_missing")
		}
		expectedAPIKey := viper.GetString("API_KEY")
		if apiKey != expectedAPIKey {
			return errorspkg.SendError(c, fiber.StatusUnauthorized, "api_key_invalid")
		}
		// Validate Admin_token JWT
		admin_tokenHeader := utilspkg.Header(c, "X-Admin-Token")
		if admin_tokenHeader == "" {
			return errorspkg.SendError(c, fiber.StatusUnauthorized, "admin_token_token_missing")
		}
		admin_tokenString := strings.TrimPrefix(admin_tokenHeader, "Bearer ")
		admin_tokenPayload, err := jwtpkg.ValidateAdmin_tokenToken(admin_tokenString)
		if err != nil {
			return errorspkg.SendError(c, fiber.StatusUnauthorized, "admin_token_token_invalid")
		}
		utilspkg.SetLocals(c, "user_id", admin_tokenPayload.UserID)
		utilspkg.SetLocals(c, "role", admin_tokenPayload.Role)
		utilspkg.SetLocals(c, "permissions", admin_tokenPayload.Permissions)
		// Validate Device_token JWT
		device_tokenHeader := utilspkg.Header(c, "Authorization")
		if device_tokenHeader == "" {
			return errorspkg.SendError(c, fiber.StatusUnauthorized, "device_token_token_missing")
		}
		device_tokenString := strings.TrimPrefix(device_tokenHeader, "Bearer ")
		device_tokenPayload, err := jwtpkg.ValidateDevice_tokenToken(device_tokenString)
		if err != nil {
			return errorspkg.SendError(c, fiber.StatusUnauthorized, "device_token_token_invalid")
		}
		utilspkg.SetLocals(c, "device_id", device_tokenPayload.DeviceID)
		utilspkg.SetLocals(c, "fingerprint", device_tokenPayload.Fingerprint)
		return c.Next()
	}
}

// Multi_factorMiddleware - Multi-factor authentication
func Multi_factorMiddleware() fiber.Handler {
	return func(c fiber.Ctx) error {
		// Validate API Key
		apiKey := utilspkg.Header(c, "X-API-Key")
		if apiKey == "" {
			return errorspkg.SendError(c, fiber.StatusUnauthorized, "api_key_missing")
		}
		expectedAPIKey := viper.GetString("API_KEY")
		if apiKey != expectedAPIKey {
			return errorspkg.SendError(c, fiber.StatusUnauthorized, "api_key_invalid")
		}
		// Validate HMAC Signature
		signature := utilspkg.Header(c, "X-Request-Signature")
		timestamp := utilspkg.Header(c, "X-Timestamp")
		if signature == "" || timestamp == "" {
			return errorspkg.SendError(c, fiber.StatusUnauthorized, "signature_headers_missing")
		}
		// Parse timestamp
		requestTime, err := time.Parse(time.RFC3339, timestamp)
		if err != nil {
			return errorspkg.SendError(c, fiber.StatusUnauthorized, "timestamp_invalid_format")
		}
		// Check timestamp window
		maxAge, _ := time.ParseDuration("5m")
		if time.Since(requestTime) > maxAge {
			return errorspkg.SendError(c, fiber.StatusUnauthorized, "timestamp_stale")
		}
		// Compute HMAC signature
		data := ""
		data += utilspkg.Header(c, "X-Timestamp")
		data += utilspkg.Header(c, "X-API-Key")
		mac := hmac.New(sha256.New, []byte(viper.GetString("SIGN_SECRET")))
		mac.Write([]byte(data))
		expectedSignature := base64.StdEncoding.EncodeToString(mac.Sum(nil))
		if !hmac.Equal([]byte(signature), []byte(expectedSignature)) {
			return errorspkg.SendError(c, fiber.StatusUnauthorized, "signature_invalid")
		}
		// Validate Mfa_token JWT
		mfa_tokenHeader := utilspkg.Header(c, "Authorization")
		if mfa_tokenHeader == "" {
			return errorspkg.SendError(c, fiber.StatusUnauthorized, "mfa_token_token_missing")
		}
		mfa_tokenString := strings.TrimPrefix(mfa_tokenHeader, "Bearer ")
		mfa_tokenPayload, err := jwtpkg.ValidateMfa_tokenToken(mfa_tokenString)
		if err != nil {
			return errorspkg.SendError(c, fiber.StatusUnauthorized, "mfa_token_token_invalid")
		}
		_ = mfa_tokenPayload
		return c.Next()
	}
}

// Post_ownerMiddleware - Ensure user owns the post
// NOTE: If allow_admin is true, assumes User model has .IsAdmin field
func Post_ownerMiddleware() fiber.Handler {
	return func(c fiber.Ctx) error {
		userID := utilspkg.Locals[string](c, "user_id")
		_ = utilspkg.Param[string](c, "id")
		// Check if user is admin first
		store := Store
		if store == nil {
			return errorspkg.SendError(c, fiber.StatusInternalServerError, "db_connection_failed")
		}
		_, err := store.AuthGetUserByID(c.Context(), userID)
		if err != nil {
			return errorspkg.SendError(c, fiber.StatusNotFound, "user_not_found")
		}
		// TODO: Implement resource ownership check
		// This would typically query the resource and check if UserID matches userID
		return c.Next()
	}
}

// ============================================
// CUSTOM USER-DEFINED MIDDLEWARE
// ============================================

// Request_idMiddleware - Custom middleware
// Handler implementation: middleware.RequestIDMiddleware
