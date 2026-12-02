package middleware

import (
	"context"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	// chi's middleware.Gzip is built-in (no separate import).
	"github.com/alexedwards/scs/pgxstore"
	"github.com/alexedwards/scs/v2"
	"github.com/spf13/viper"

	"sandbox/backend/config"
	errorspkg "sandbox/backend/pkg/errors"
	utilspkg "sandbox/backend/pkg/utils"
	rbacpkg "sandbox/shared/rbac"
)

// Store is the sqlc store; routes.SetupRoutes assigns it once (like RBACService).
// (declared in api_middleware.go)
var RBACService *rbacpkg.RBACService

// SetupGlobalMiddleware configures the chi middleware stack: RequestID,
// RealIP, Logger, Recoverer, CORS, Compress.
func SetupGlobalMiddleware(app chi.Router) {
	// chi's middleware package provides the basics — equivalent to Fiber's
	// requestid + recover + logger.
	app.Use(chimw.RequestID)
	app.Use(chimw.RealIP)
	app.Use(chimw.Logger)
	app.Use(chimw.Recoverer)
	// CORS (go-chi/cors).
	// AllowOrigins is a []string in go-chi/cors (same as Fiber v3).
	// We split the YAML comma-separated string at runtime (same pattern
	// as the Fiber + Gin variants).
	app.Use(cors.Handler(cors.Options{
		AllowedOrigins:   strings.Split("*", ","),
		AllowedMethods:   strings.Split("GET, POST, PUT, DELETE, OPTIONS, PATCH", ","),
		AllowedHeaders:   strings.Split("Origin, Content-Type, Accept, Authorization", ","),
		AllowCredentials: false,
	}))
	// Compression — chi's built-in middleware.Gzip.
	app.Use(chimw.Compress(flate.BestSpeed))
	app.Use(MaintenanceMiddleware())

	// Server-side sessions (alexedwards/scs): the cookie only carries a random token,
	// the data lives in Postgres. utilspkg.SessionAuthenticated / utilspkg.Sessions
	// read the same manager.
	setupSessions(app)

	// CSRF: Go's stdlib cross-origin protection (Sec-Fetch-Site / Origin checks, no
	// tokens). Browsers' cross-origin unsafe requests are rejected unless the origin is
	// trusted; non-browser clients (no Origin header) pass. Trusted origins come from cors.
	cop := http.NewCrossOriginProtection()
	for _, origin := range strings.Split("*", ",") {
		if origin = strings.TrimSpace(origin); origin != "" && origin != "*" {
			_ = cop.AddTrustedOrigin(origin)
		}
	}
	app.Use(cop.Handler)
}

// setupSessions installs the SCS session manager backed by Postgres (pgxstore). When
// the store is not available it falls back to SCS's in-memory store (per pod).
func setupSessions(app chi.Router) {
	sm := scs.New()
	sm.Lifetime = 24 * time.Hour
	sm.Cookie.Name = "session_id"
	sm.Cookie.HttpOnly = true
	sm.Cookie.Secure = false
	sm.Cookie.SameSite = http.SameSiteLaxMode
	if Store != nil && Store.Pool != nil {
		ctx := context.Background()
		_, err1 := Store.Pool.Exec(ctx, `CREATE TABLE IF NOT EXISTS sessions (token TEXT PRIMARY KEY, data BYTEA NOT NULL, expiry TIMESTAMPTZ NOT NULL)`)
		_, err2 := Store.Pool.Exec(ctx, `CREATE INDEX IF NOT EXISTS sessions_expiry_idx ON sessions (expiry)`)
		if err1 != nil || err2 != nil {
			log.Printf("[sessions] could not prepare the sessions table (%v %v): using in-memory sessions", err1, err2)
		} else {
			sm.Store = pgxstore.New(Store.Pool)
		}
	} else {
		log.Println("[sessions] no database store: using in-memory sessions (per pod)")
	}
	utilspkg.Sessions = sm
	app.Use(sm.LoadAndSave)
}
func MaintenanceMiddleware() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if viper.GetString("MAINTENANCE_MODE") == "true" {
				if isAPIRequest(r) {
					errorspkg.SendError(w, http.StatusServiceUnavailable, "service_under_maintenance")
					return
				}
				http.Redirect(w, r, "/under-maintenance", http.StatusFound)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func isAPIRequest(r *http.Request) bool {
	return len(r.URL.Path) >= 5 && r.URL.Path[:5] == "/api/"
}

// ── RBAC (stub — to be ported) ────────────────────────────────────────────

type contextKey string

const roleContextKey contextKey = "role"

func RequireRole(required string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			role := utilspkg.Locals[string](r, "role")
			if role == "" {
				http.Redirect(w, r, "/login", http.StatusFound)
				return
			}
			if role != required && role != "super_admin" {
				errorspkg.SendError(w, http.StatusForbidden, "insufficient_permissions")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
