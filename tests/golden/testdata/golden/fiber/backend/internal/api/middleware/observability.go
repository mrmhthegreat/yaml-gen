package middleware

import (
	"context" // prefixedStorage's *WithContext forwards (fiber v3 Storage)
	"fmt"
	"github.com/gofiber/contrib/v3/circuitbreaker"
	loadshed "github.com/gofiber/contrib/v3/loadshed"
	"github.com/gofiber/contrib/v3/monitor"
	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/basicauth"
	"github.com/gofiber/fiber/v3/middleware/healthcheck"
	"github.com/gofiber/fiber/v3/middleware/helmet"
	"github.com/gofiber/fiber/v3/middleware/idempotency"
	recovermw "github.com/gofiber/fiber/v3/middleware/recover"
	"github.com/gofiber/fiber/v3/middleware/requestid"
	redisstore "github.com/gofiber/storage/redis/v3"
	goredis "github.com/redis/go-redis/v9"
	"github.com/spf13/viper"
	"log"
	"runtime/debug"
	"strings"
	"sync/atomic"
	"time"

	"sandbox/backend/internal/audit"
)

// ============================================
// SHARED STATE
// ============================================

// SharedStorage backs cache / idempotency and can be reused by limiter / session
// (limiter.Config{Storage: SharedStorage}).
//   - redis.enabled = true  -> Redis (shared by every pod, keys prefixed "none:")
//   - redis.enabled = false -> nil, so each middleware keeps its own in-memory store (per pod)
var SharedStorage fiber.Storage

// ObservabilityDeps is what routes pass in. Everything is optional.
type ObservabilityDeps struct {
	// Redis is the application's go-redis client. nil falls back to in-memory state.
	Redis goredis.UniversalClient
	// ReadyChecks run on the readiness endpoint; any error makes it return 503.
	// Example: func() error { return sqlDB.Ping() }
	ReadyChecks []func() error
}

// RequestID returns the current request id ("" when request ids are disabled).
func RequestID(c fiber.Ctx) string {
	id := requestid.FromContext(c)
	return id
}

// prefixedStorage namespaces every key so several apps / features can share one Redis.
// Reset is a deliberate no-op: the Redis driver's Reset() would FLUSH THE WHOLE DATABASE.
// Close is a no-op too, because the client is owned by the application.
// Fiber v3's Storage interface also carries the *WithContext variants —
// they all forward with the prefixed key.
type prefixedStorage struct {
	prefix string
	inner  fiber.Storage
}

func (p prefixedStorage) Get(key string) ([]byte, error) { return p.inner.Get(p.prefix + key) }
func (p prefixedStorage) Set(key string, val []byte, exp time.Duration) error {
	return p.inner.Set(p.prefix+key, val, exp)
}
func (p prefixedStorage) Delete(key string) error { return p.inner.Delete(p.prefix + key) }
func (p prefixedStorage) Reset() error            { return nil }
func (p prefixedStorage) Close() error            { return nil }
func (p prefixedStorage) GetWithContext(ctx context.Context, key string) ([]byte, error) {
	return p.inner.GetWithContext(ctx, p.prefix+key)
}
func (p prefixedStorage) SetWithContext(ctx context.Context, key string, val []byte, exp time.Duration) error {
	return p.inner.SetWithContext(ctx, p.prefix+key, val, exp)
}
func (p prefixedStorage) DeleteWithContext(ctx context.Context, key string) error {
	return p.inner.DeleteWithContext(ctx, p.prefix+key)
}
func (p prefixedStorage) ResetWithContext(ctx context.Context) error { return nil }

func hasAnyPrefix(path string, prefixes []string) bool {
	for _, p := range prefixes {
		if p == "/" || path == p || strings.HasPrefix(path, p+"/") {
			return true
		}
	}
	return false
}

// probePaths are never shed: a shed probe makes Kubernetes restart or unroute healthy pods.
var probePaths = map[string]bool{
	"/live":     true,
	"/ready":    true,
	"/_monitor": true,
}

func readinessProbe(deps ObservabilityDeps) func(fiber.Ctx) bool {
	return func(c fiber.Ctx) bool {
		for _, check := range deps.ReadyChecks {
			if err := check(); err != nil {
				log.Printf("[observability] not ready: %v", err)
				return false
			}
		}
		return true
	}
}

// ============================================
// AUDIT CONTEXT
// ============================================

// Key your auth middleware stores the authenticated user id under (c.Locals).
const auditActorLocalsKey = "user_id"

// AuditContext puts the acting user, IP and request id into the request's context.
// Database writes made with db.WithContext(c.Context()) are then attributed automatically.
// Auth runs later than this global middleware, so call SetAuditActor from your auth middleware.
func AuditContext() fiber.Handler {
	return func(c fiber.Ctx) error {
		actor := &audit.Actor{IP: c.IP(), RequestID: RequestID(c)}
		if v := c.Locals(auditActorLocalsKey); v != nil {
			actor.ID = fmt.Sprint(v)
		}
		c.SetContext(audit.WithActor(c.Context(), actor))
		return c.Next()
	}
}

// SetAuditActor records who is acting. Call it once authentication succeeds.
func SetAuditActor(c fiber.Ctx, actorID string) {
	if a := audit.ActorFrom(c.Context()); a != nil {
		a.ID = actorID
	}
}

var idempotencyPaths = []string{"/api"}

// Breakers holds the named circuit breakers (one per apply_to entry). Use them on your own
// routes too: app.Get("/pay", circuitbreaker.Middleware(middleware.Breakers["payment"]), h)
var Breakers = map[string]*circuitbreaker.CircuitBreaker{}

func newBreaker(name string) *circuitbreaker.CircuitBreaker {
	var b *circuitbreaker.CircuitBreaker
	var sinceSuccess int64 // failures since the last success (atomic)
	b = circuitbreaker.New(circuitbreaker.Config{
		FailureThreshold:      5,
		SuccessThreshold:      2,
		Timeout:               30 * time.Second,
		HalfOpenMaxConcurrent: 2,
		// The package never clears its failure counter on success while the circuit is closed, so
		// failures would pile up over hours and trip it spuriously. Resetting after a success that
		// follows failures gives the intended "N CONSECUTIVE failures" behaviour.
		IsFailure: func(c fiber.Ctx, err error) bool {
			failed := err != nil || c.Response().StatusCode() >= fiber.StatusInternalServerError
			if failed {
				atomic.AddInt64(&sinceSuccess, 1)
			} else if atomic.SwapInt64(&sinceSuccess, 0) > 0 && b.GetState() == circuitbreaker.StateClosed {
				b.Reset()
			}
			return failed
		},
		OnOpen: func(c fiber.Ctx) error {
			c.Set(fiber.HeaderRetryAfter, "30")
			return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{"error": "circuit_open", "breaker": name})
		},
		OnHalfOpen: func(c fiber.Ctx) error {
			c.Set(fiber.HeaderRetryAfter, "1")
			return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{"error": "circuit_recovering", "breaker": name})
		},
	})
	Breakers[name] = b
	return b
}

// ============================================
// SETUP
// ============================================

// SetupObservability registers the EARLY stack. Call it first in SetupRoutes, before any other
// app.Use, so request ids exist for logs, panics are caught everywhere, and health probes
// bypass everything registered after them.
func SetupObservability(app *fiber.App, deps ObservabilityDeps) {
	if deps.Redis != nil {
		SharedStorage = prefixedStorage{prefix: "none:", inner: redisstore.NewFromConnection(deps.Redis)}
	} else {
		log.Println("[observability] redis is enabled in config but no client was passed: using in-memory state (per pod)")
	}

	// Reuses an incoming X-Request-ID (nginx sets it) or generates one.
	app.Use(requestid.New(requestid.Config{Header: "X-Request-ID"}))

	app.Use(recovermw.New(recovermw.Config{
		EnableStackTrace: true,
		// Stack traces go to the log only, never to the client.
		StackTraceHandler: func(c fiber.Ctx, e interface{}) {
			log.Printf("[panic] request_id=%s %s %s: %v\n%s", RequestID(c), c.Method(), c.Path(), e, debug.Stack())
		},
	}))

	// Liveness: process is up. Readiness: dependencies answer (ReadyChecks).
	// Fiber v3: healthcheck.New is a plain handler — mount one route per
	// probe (the v2 LivenessEndpoint/ReadinessEndpoint config fields are gone).
	app.Get("/live", healthcheck.New(healthcheck.Config{
		Probe: func(c fiber.Ctx) bool { return true },
	}))
	app.Get("/ready", healthcheck.New(healthcheck.Config{
		Probe: readinessProbe(deps),
	}))

	// Live CPU/memory dashboard. Behind HTTP basic auth, and NOT mounted unless both
	// credentials are set (empty credentials would otherwise let anyone in).
	{
		user, pass := viper.GetString("MONITOR_USER"), viper.GetString("MONITOR_PASSWORD")
		if user == "" || pass == "" {
			log.Println("[observability] monitor NOT mounted: set MONITOR_USER and MONITOR_PASSWORD")
		} else {
			app.Get("/_monitor",
				basicauth.New(basicauth.Config{Users: map[string]string{user: pass}}),
				monitor.New(monitor.Config{Title: "backend monitor"}))
		}
	}

	// Sheds requests when CPU is high. Thresholds must stay above the HPA target so
	// the autoscaler gets to add pods first. Note: the default CPU getter may read
	// node-level CPU inside a container; verify under load in a pod with CPU limits.
	app.Use(loadshed.New(loadshed.Config{
		Criteria: &loadshed.CPULoadCriteria{
			LowerThreshold: 0.8,
			UpperThreshold: 0.95,
			Interval:       10 * time.Second,
			Getter:         &loadshed.DefaultCPUPercentGetter{},
		},
		Next: func(c fiber.Ctx) bool { return probePaths[c.Path()] },
		OnShed: func(c fiber.Ctx) error {
			c.Set(fiber.HeaderRetryAfter, "5")
			return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{"error": "service_overloaded"})
		},
	}))

	// HSTS is only sent when the request is HTTPS (or X-Forwarded-Proto: https).
	app.Use(helmet.New(helmet.Config{
		HSTSMaxAge:                31536000,
		CrossOriginResourcePolicy: "cross-origin",
	}))

	app.Use(AuditContext())

	log.Println("[observability] enabled: request_id, recover, helmet, health, loadshed, monitor, idempotency, circuit_breaker, audit (shared state: redis if client provided)")
}

// SetupObservabilityLate registers the stack that must sit AFTER your global middleware
// (compression, CORS, logger): cache must store the uncompressed body, so compress has
// to wrap it. Call it right after SetupGlobalMiddleware.
func SetupObservabilityLate(app *fiber.App) {
	// Replays the stored response when a client retries with the same key.
	// Fiber's default validator requires keys of 36 chars (a UUID).
	app.Use(idempotency.New(idempotency.Config{
		Lifetime:  30 * time.Minute,
		KeyHeader: "Idempotency-Key",
		Storage:   SharedStorage,
		Next: func(c fiber.Ctx) bool {
			return fiber.IsMethodSafe(c.Method()) || !hasAnyPrefix(c.Path(), idempotencyPaths)
		},
	}))
	app.Use("/api/payments", circuitbreaker.Middleware(newBreaker("payment")))
}

// ShutdownObservability stops background goroutines. Call it during graceful shutdown.
func ShutdownObservability() {
	for _, b := range Breakers {
		b.Stop()
	}
}
