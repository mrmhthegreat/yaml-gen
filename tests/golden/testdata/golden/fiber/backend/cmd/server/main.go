package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/bytedance/sonic"
	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/session"
	"github.com/gofiber/fiber/v3/middleware/static"
	"github.com/spf13/viper"

	"html/template"
	"sandbox/backend/config"
	"sandbox/backend/internal/api/middleware"
	"sandbox/backend/internal/routes"
	errorspkg "sandbox/backend/pkg/errors"
	rbacpkg "sandbox/shared/rbac"
	"sandbox/shared/storage"

	"github.com/gofiber/template/html/v2"
	obsMW "sandbox/backend/internal/api/middleware"
	cronpkg "sandbox/backend/pkg/corn"
	paypkg "sandbox/shared/payment"
)

func isAPIRequest(ctx fiber.Ctx) bool {
	return strings.HasPrefix(ctx.Path(), "/api/")
}

func ErrorHandler(ctx fiber.Ctx, err error) error {
	code := fiber.StatusInternalServerError
	errorKey := "internal_server_error"
	if e, ok := err.(*fiber.Error); ok {
		code = e.Code
		if _, exists := errorspkg.ErrorCodes[e.Message]; exists {
			errorKey = e.Message
		}
	}
	if isAPIRequest(ctx) {
		return errorspkg.SendError(ctx, code, errorKey)
	}
	return ctx.Status(code).JSON(fiber.Map{"error": errorKey, "code": code})
}

// ── CRON FUNCTION REGISTRY ──────────────────────────────────────────────
// init() runs BEFORE main() — the cron.Manager loads jobs from the
// cron_jobs DB table (or YAML when dynamic=false) and resolves their
// `function:` references via cron.Register. Register YOUR worker
// functions here. The lines below are AUTO-GENERATED from your YAML's
// `cron.jobs[].function` field — uncomment them once you've imported
// the workers package.
//
// NOTE: the function name in YAML is a STRING ("workers.CleanupSessions");
// the registry resolves it to the Go function pointer at runtime. The
// package path (e.g. "github.com/mrmhthegreat/backend/workers") is NOT in the
// YAML — add the import yourself once you've created the package.
//
// The builtin imap_email_fetch / imap_inbox_sync placeholders are
// already registered by pkg/cron/builtin_imap.go's init().
func init() {
	// Lines pre-rendered from cron.jobs YAML — uncomment + add the
	// import path (e.g. "github.com/mrmhthegreat/backend/workers") once
	// you've created the package + the actual function.
	// cronpkg.Register("workers.CleanupSessions", workers.CleanupSessions)  // job: cleanup_expired_sessions
	// cronpkg.Register("workers.DailySummaryEmail", workers.DailySummaryEmail)  // job: daily_summary_email
	// cronpkg.Register("imap.FetchInbox", imap.FetchInbox)  // builtin job: imap_email_fetch
	// cronpkg.Register("imap.SyncInbox", imap.SyncInbox)  // builtin job: imap_inbox_sync
	// keep the import live when no jobs are uncommented yet
	_ = cronpkg.Register
}

// @title My API
// @version 1.0.0
// @description Professional Go Fiber API
// @contact.name API Support
// @contact.email support@example.com
// @license.name MIT
// @license.url https://opensource.org/licenses/MIT
// @host localhost:3000
// @BasePath /
// @schemes http https
// @securityDefinitions.apikey Admin_tokenAuth
// @in header
// @name Authorization
// @securityDefinitions.apikey Api_authAuth
// @in header
// @name Authorization
// @securityDefinitions.apikey Api_keyAuth
// @in header
// @name Authorization
// @securityDefinitions.apikey Api_key_rate_limitAuth
// @in header
// @name Authorization
// @securityDefinitions.apikey Api_versionAuth
// @in header
// @name Authorization
// @securityDefinitions.apikey AuthAuth
// @in header
// @name Authorization
// @securityDefinitions.apikey Flexible_jwtAuth
// @in header
// @name Authorization
// @securityDefinitions.apikey FullAuth
// @in header
// @name Authorization
// @securityDefinitions.apikey Ip_rate_limitAuth
// @in header
// @name Authorization
// @securityDefinitions.apikey Mobile_headersAuth
// @in header
// @name Authorization
// @securityDefinitions.apikey Multi_factorAuth
// @in header
// @name Authorization
// @securityDefinitions.apikey Partner_keyAuth
// @in header
// @name Authorization
// @securityDefinitions.apikey Post_ownerAuth
// @in header
// @name Authorization
// @securityDefinitions.apikey Secure_apiAuth
// @in header
// @name Authorization
// @securityDefinitions.apikey Secure_endpointAuth
// @in header
// @name Authorization
// @securityDefinitions.apikey User_authAuth
// @in header
// @name Authorization
// @securityDefinitions.apikey User_rate_limitAuth
// @in header
// @name Authorization
// @securityDefinitions.apikey Web_authAuth
// @in header
// @name Authorization
// @securityDefinitions.apikey Web_sessionAuth
// @in header
// @name Authorization
func main() {
	// template_engine.enabled = true → use html/template for server-rendered views.
	engine := html.New("./html/templates", ".html")
	// Helpers used by the shared UI components (templates "ui/...").
	engine.AddFunc("dict", func(kv ...any) (map[string]any, error) {
		if len(kv)%2 != 0 {
			return nil, fmt.Errorf("dict: odd number of arguments")
		}
		m := make(map[string]any, len(kv)/2)
		for i := 0; i < len(kv); i += 2 {
			k, ok := kv[i].(string)
			if !ok {
				return nil, fmt.Errorf("dict: key %v is not a string", kv[i])
			}
			m[k] = kv[i+1]
		}
		return m, nil
	})
	engine.AddFunc("safe", func(s string) template.HTML { return template.HTML(s) })
	engine.Reload(true)
	app := fiber.New(fiber.Config{
		JSONEncoder:       sonic.Marshal,
		JSONDecoder:       sonic.Unmarshal,
		ErrorHandler:      ErrorHandler,
		Views:             engine,
		PassLocalsToViews: false,
	})

	config.Init()
	config.InitRedisCache()
	storage.Init()
	// Observability early stack (request-id / recover / health / helmet /
	// audit context). Wired BEFORE routes so request ids exist for logs.
	obsMW.SetupObservability(app, obsMW.ObservabilityDeps{
		ReadyChecks: []func() error{
			func() error { return nil }, // TODO: wire sqlDB.Ping / redis.Ping / etc.
		},
	})
	// Static files — v3 moved app.Static to the static middleware package.
	// Mounted BEFORE the API routes so /static/* never collides with /api/*.
	staticRoute := "/static"
	app.Use(staticRoute, static.New("", static.Config{
		FS:         os.DirFS("./static"),
		Browse:     false,
		IndexNames: []string{"index.html"},
		MaxAge:     3600,
	}))

	// config.Store is the *repopkg.Store (sqlc + pgx). NO GORM.
	sessionStore := session.NewStore()
	rbacSvc, err := rbacpkg.NewRBACService(config.Store.Queries)
	if err != nil {
		log.Fatalf("rbac: %v", err)
	}
	routes.SetupRoutes(app, sessionStore, config.Store, config.AppConfig, rbacSvc)
	// Cron manager — wires robfig/cron v3 + (when dynamic=true) the DB
	// store. SetDefault() exposes the manager via cronpkg.Default() so
	// handlers can Pause/Resume/Stop jobs.
	cronMgr, err := cronpkg.NewManager(config.Store, "UTC")
	if err != nil {
		log.Printf("⚠️  cron manager init failed: %v (continuing without cron)", err)
	} else {
		cronpkg.SetDefault(cronMgr)
		cronMgr.Start()
		defer cronMgr.Stop()
	}
	// Payment manager — wires stripe-go + paypal-sdk providers (their init()
	// blocks in pkg/payment/stripe.go + paypal.go auto-queued the providers
	// when their env vars were set). PaymentManagerFromStore drains the queues
	// + registers every queued provider. SetDefault exposes the manager via
	// paypkg.Default() so the REST handlers can reach it.
	payMgr := paypkg.PaymentManagerFromStore(config.Store)
	paypkg.SetDefault(payMgr)

	// Graceful shutdown (v3 Hooks API). OnPostShutdown receives the
	// shutdown error (nil on a clean stop).
	app.Hooks().OnPostShutdown(func(err error) error {
		if err != nil {
			log.Printf("Shutdown error: %v", err)
		} else {
			log.Println("Shutdown successful")
		}
		return nil
	})

	port := viper.GetString("PORT")
	if port == "" {
		port = "3000"
	}
	log.Printf("🚀 Server starting on port %s", port)

	// Run app.Listen in a goroutine so the main goroutine can wait on
	// SIGINT/SIGTERM and trigger app.Shutdown() for graceful exit.
	go func() {
		if err := app.Listen(":" + port); err != nil {
			log.Fatalf("listen: %v", err)
		}
	}()

	// Block on signal; on receipt, give in-flight requests up to
	// Server.GraciousShutdown to finish.
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("Shutdown signal received — draining...")
	// Parse server.graceful_shutdown (e.g. "30s", "1m") into a Go duration.
	// Default 30s when unset or unparseable.
	shutdownDur := 30 * time.Second
	if d, perr := time.ParseDuration("30s"); perr == nil {
		shutdownDur = d
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownDur)
	defer cancel()
	_ = shutdownCtx
	if err := app.Shutdown(); err != nil {
		log.Printf("shutdown: %v", err)
	}
}
