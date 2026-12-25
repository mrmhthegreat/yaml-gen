package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/bytedance/sonic"
	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
	"github.com/spf13/viper"
	"go.uber.org/zap"

	"html/template"
	"path/filepath"
	"sandbox/backend/config"
	obsMW "sandbox/backend/internal/api/middleware"
	routes "sandbox/backend/internal/routes"
	cronpkg "sandbox/backend/pkg/corn"
	errorspkg "sandbox/backend/pkg/errors"
	paypkg "sandbox/shared/payment"
	rbacpkg "sandbox/shared/rbac"
	"sandbox/shared/storage"
)

func isAPIRequest(r *http.Request) bool {
	return len(r.URL.Path) >= 5 && r.URL.Path[:5] == "/api/"
}

func ErrorHandler(w http.ResponseWriter, r *http.Request, err error) {
	code := http.StatusInternalServerError
	errorKey := "internal_server_error"
	if _, exists := errorspkg.ErrorCodes[err.Error()]; exists {
		errorKey = err.Error()
	}
	if isAPIRequest(r) {
		errorspkg.SendError(w, code, errorKey)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": errorKey})
}

// writeJSON uses sonic.Marshal for high-performance JSON encoding.
// When server.json_encoder=sonic, this replaces the standard
// json.NewEncoder path.
func writeJSON(w http.ResponseWriter, code int, body interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	bodyBytes, _ := sonic.Marshal(body)
	_, _ = w.Write(bodyBytes)
}

var zapLogger *zap.Logger

func initZapLogger() {
	var err error
	zapLogger, err = zap.NewProduction()
	if err != nil {
		log.Fatalf("failed to init zap logger: %v", err)
	}
}

func zapLoggerMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		ww := chimw.NewWrapResponseWriter(w, r.ProtoMajor)
		next.ServeHTTP(ww, r)
		zapLogger.Info("request",
			zap.String("method", r.Method),
			zap.String("path", r.URL.Path),
			zap.Int("status", ww.Status()),
			zap.Duration("latency", time.Since(start)),
			zap.String("remote_addr", r.RemoteAddr),
		)
	})
}

func init() {
	// cronpkg.Register("workers.CleanupSessions", workers.CleanupSessions)  // job: cleanup_expired_sessions
	// cronpkg.Register("workers.DailySummaryEmail", workers.DailySummaryEmail)  // job: daily_summary_email
	// cronpkg.Register("imap.FetchInbox", imap.FetchInbox)  // builtin job: imap_email_fetch
	// cronpkg.Register("imap.SyncInbox", imap.SyncInbox)  // builtin job: imap_inbox_sync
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
	app := chi.NewRouter()

	app.Use(chimw.RequestID)
	app.Use(chimw.RealIP)
	// server.logger_type=zap → use zap structured logging.
	initZapLogger()
	defer zapLogger.Sync()
	app.Use(zapLoggerMiddleware)
	app.Use(chimw.Recoverer)

	config.Init()
	config.InitRedisCache()
	storage.Init()
	obsMW.SetupObservability(app, obsMW.ObservabilityDeps{
		ReadyChecks: []func() error{
			func() error { return nil },
		},
	})
	staticRoute := "/static"
	fs := http.FileServer(http.Dir("./static"))
	app.Mount(staticRoute, http.StripPrefix(staticRoute+"/", fs))
	// Template engine: Go's standard html/template.
	// chi doesn't ship a renderer; the user picks templates by name
	// from this parsed map.
	tmplPattern := filepath.Join("./html/templates", "*.html")
	_ = tmplPattern
	rbacSvc, err := rbacpkg.NewRBACService(config.Store.Queries)
	if err != nil {
		log.Fatalf("rbac: %v", err)
	}
	routes.SetupRoutes(app, config.Store, config.AppConfig, rbacSvc)
	cronMgr, err := cronpkg.NewManager(config.Store, "UTC")
	if err != nil {
		log.Printf("⚠️  cron manager init failed: %v (continuing without cron)", err)
	} else {
		cronpkg.SetDefault(cronMgr)
		cronMgr.Start()
		defer cronMgr.Stop()
	}
	payMgr := paypkg.PaymentManagerFromStore(config.Store)
	paypkg.SetDefault(payMgr)

	srv := &http.Server{
		Addr:    ":" + viper.GetString("PORT"),
		Handler: app,
	}
	port := viper.GetString("PORT")
	if port == "" {
		port = "3000"
		srv.Addr = ":" + port
	}
	log.Printf("🚀 Server starting on port %s", port)
	go func() {
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("listen: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("Shutdown signal received — draining...")
	shutdownDur := 30 * time.Second
	if d, perr := time.ParseDuration("30s"); perr == nil {
		shutdownDur = d
	}
	ctx, cancel := context.WithTimeout(context.Background(), shutdownDur)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Printf("shutdown: %v", err)
	}
	log.Println("Shutdown complete")
}
