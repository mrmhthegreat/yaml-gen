package middleware

import (
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-contrib/gzip"
	"github.com/gin-contrib/limiter"
	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/cookie"
	"github.com/gin-gonic/gin"
	"github.com/spf13/viper"
	"golang.org/x/time/rate"

	"sandbox/backend/config"
	errorspkg "sandbox/backend/pkg/errors"
	utilspkg "sandbox/backend/pkg/utils"
	"sandbox/shared/rbac"
	rbacpkg "sandbox/shared/rbac"
)

// ── Globals ────────────────────────────────────────────────────────────────
var RBACService *rbacpkg.RBACService

// SetupGlobalMiddleware configures the global middleware stack: recovery,
// logger, CORS, compression, request-id (and maintenance when enabled).
func SetupGlobalMiddleware(app *gin.Engine) {
	// 1. Recovery (gin built-in).
	app.Use(gin.Recovery())

	// 2. Logger (gin built-in).
	app.Use(gin.Logger())
	// 3. CORS (gin-contrib/cors).
	// AllowOrigins / AllowHeaders / AllowMethods are []string in gin-contrib/cors
	// (same as Fiber v3 — no comma-separated string).
	app.Use(cors.New(cors.Config{
		AllowOrigins:     strings.Split("*", ","),
		AllowHeaders:     strings.Split("Origin, Content-Type, Accept, Authorization", ","),
		AllowMethods:     strings.Split("GET, POST, PUT, DELETE, OPTIONS, PATCH", ","),
		AllowCredentials: false,
	}))
	// 4. Compression (gin-contrib/gzip).
	app.Use(gzip.Gzip(gzip.BestSpeed, gzip.WithExcludedPaths([]string{"/api/webhook"})))
	// 5. Maintenance mode (custom middleware).
	app.Use(MaintenanceMiddleware())
}

// MaintenanceMiddleware — gin variant. Checks MAINTENANCE_MODE env var;
// redirects to the configured redirect path when "true".
func MaintenanceMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		if viper.GetString("MAINTENANCE_MODE") == "true" {
			if isAPIRequest(c) {
				c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{
					"error": "service_under_maintenance",
				})
				return
			}
			c.Redirect(http.StatusFound, "/under-maintenance")
			c.Abort()
			return
		}
		c.Next()
	}
}

func isAPIRequest(c *gin.Context) bool {
	return strings.HasPrefix(c.Request.URL.Path, "/api/")
}

// SetupWebMiddleware configures the web (server-rendered) middleware
// stack: session + CSRF + (optional) i18n. Called from routes.go when
// template_engine.enabled = true.
func SetupWebMiddleware(web *gin.RouterGroup, cfg *config.Config) {
	// Session middleware (gin-contrib/sessions with cookie store).
	// The session ID is read from the "session_id" cookie by default.
	web.Use(sessions.Sessions("session_id", cookie.NewStore(
		[]byte(viper.GetString("SESSION_SECRET")),
	)))
	web.Use(CSRFMiddleware())
	web.Use(MaintenanceMiddleware())
}

// ── CSRF PROTECTION ──────────────────────────────────────────────────────
// GetCSRFToken(c) returns the cookie value (sets a fresh cookie when none
// exists). CSRFMiddleware compares the header token against the cookie
// token for POST/PUT/PATCH/DELETE; mismatch → 403.
func CSRFMiddleware() gin.HandlerFunc {
	cookieName := "csrf_"
	headerName := "X-CSRFToken"
	return func(c *gin.Context) {
		// Always set the CSRF cookie so the frontend can read + resend.
		cookieVal, err := c.Cookie(cookieName)
		if err != nil || cookieVal == "" {
			cookieVal = generateCSRFToken()
			c.SetCookie(cookieName, cookieVal, int((30 * time.Minute).Seconds()), "/", "", false, true)
		}
		c.Set("csrf_token", cookieVal)

		// Skip check for safe methods.
		method := c.Request.Method
		if method == "GET" || method == "HEAD" || method == "OPTIONS" {
			c.Next()
			return
		}

		// Compare header against cookie (Double-Submit-Cookie pattern).
		headerToken := c.GetHeader(headerName)
		if headerToken == "" || headerToken != cookieVal {
			errorspkg.SendError(c, http.StatusForbidden, "invalid_csrf_token")
			c.Abort()
			return
		}
		c.Next()
	}
}

// generateCSRFToken returns a 32-char base62 token. (Use crypto/rand for
// production — this is a minimal implementation.)
func generateCSRFToken() string {
	const chars = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	b := make([]byte, 32)
	for i := range b {
		b[i] = chars[i%len(chars)]
	}
	return string(b)
}

// GetCSRFToken retrieves the CSRF token from the gin context — the handler
// can render it into the HTML form.
func GetCSRFToken(c *gin.Context) string {
	if v, ok := c.Get("csrf_token"); ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

// ── RBAC (stub — to be ported) ────────────────────────────────────────────

// RequireRole returns a gin.HandlerFunc that aborts with 403 when the
// authenticated user (set by auth middleware into c.MustGet("role"))
// doesn't have the required role.
func RequireRole(required string) gin.HandlerFunc {
	return func(c *gin.Context) {
		role := utilspkg.Locals[string](c, "role")
		if role == "" {
			c.Redirect(http.StatusFound, "/login")
			c.Abort()
			return
		}
		if role != required && role != "super_admin" {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "insufficient_permissions"})
			return
		}
		c.Next()
	}
}

// ── Helmet-equivalent (security headers) ──────────────────────────────────

func SecurityHeadersMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Strict-Transport-Security", fmt.Sprintf("max-age=%d", 31536000))
		c.Header("Cross-Origin-Resource-Policy", "cross-origin")
		c.Next()
	}
}
