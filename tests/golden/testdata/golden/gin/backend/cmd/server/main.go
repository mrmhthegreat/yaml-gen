package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/bytedance/sonic"
	"github.com/gin-gonic/gin"
	"github.com/spf13/viper"
	"go.uber.org/zap"

	"github.com/gin-contrib/multitemplate"
	"html/template"
	"path/filepath"
	"sandbox/backend/config"
	"sandbox/backend/internal/api/middleware"
	obsMW "sandbox/backend/internal/api/middleware"
	"sandbox/backend/internal/routes"
	cronpkg "sandbox/backend/pkg/corn"
	errorspkg "sandbox/backend/pkg/errors"
	paypkg "sandbox/shared/payment"
	rbacpkg "sandbox/shared/rbac"
	"sandbox/shared/storage"
)

func isAPIRequest(c *gin.Context) bool {
	return len(c.Request.URL.Path) >= 5 && c.Request.URL.Path[:5] == "/api/"
}

func ErrorHandler(c *gin.Context) {
	c.Next()
	if len(c.Errors) == 0 {
		return
	}
	err := c.Errors.Last().Err
	code := http.StatusInternalServerError
	errorKey := "internal_server_error"
	if _, exists := errorspkg.ErrorCodes[err.Error()]; exists {
		errorKey = err.Error()
	}
	if isAPIRequest(c) {
		errorspkg.SendError(c, code, errorKey)
		return
	}
	c.JSON(code, gin.H{"error": errorKey, "code": code})
}

// sonicJSONRender replaces gin's default JSON renderer with sonic.
// gin doesn't expose a direct JSONMarshalFunc setter; we register a
// custom render that calls sonic.Marshal instead of json.Marshal.
type sonicJSONRender struct {
	data interface{}
}

func (r sonicJSONRender) Render(w http.ResponseWriter) error {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	body, err := sonic.Marshal(r.data)
	if err != nil {
		return err
	}
	_, err = w.Write(body)
	return err
}

// JSONSonic is the sonic-backed equivalent of c.JSON().
func JSONSonic(c *gin.Context, code int, data interface{}) {
	c.Status(code)
	_ = sonicJSONRender{data: data}.Render(c.Writer)
}

// zapLogger replaces gin's built-in Logger() with a zap-based
// structured logger. Logs every request as a zap field-encoded entry.
var zapLogger *zap.Logger

func initZapLogger() {
	var err error
	zapLogger, err = zap.NewProduction()
	if err != nil {
		log.Fatalf("failed to init zap logger: %v", err)
	}
}

func zapLoggerMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		zapLogger.Info("request",
			zap.String("method", c.Request.Method),
			zap.String("path", c.Request.URL.Path),
			zap.Int("status", c.Writer.Status()),
			zap.Duration("latency", time.Since(start)),
			zap.String("client_ip", c.ClientIP()),
		)
	}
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
	// Template engine: gin.LoadHTMLGlob (uses Go's html/template under the hood).
	// When template_engine.reload=true, use multitemplate (re-parse on each request).
	// NOTE: the gin engine is created FIRST — HTMLRender can only be assigned
	// to an existing *gin.Engine.
	tmplPattern := filepath.Join("./html/templates", "*.html")
	app := gin.New()
	app.Use(gin.Recovery())
	renderer := multitemplate.New()
	templates, _ := template.ParseGlob(tmplPattern)
	for _, t := range templates.Templates() {
		renderer.Add(t.Name(), t)
	}
	app.HTMLRender = renderer
	// server.logger_type=zap → use zap structured logging.
	initZapLogger()
	defer zapLogger.Sync()
	app.Use(zapLoggerMiddleware())

	config.Init()
	config.InitRedisCache()
	storage.Init()
	obsMW.SetupObservability(app, obsMW.ObservabilityDeps{
		ReadyChecks: []func() error{
			func() error { return nil },
		},
	})
	staticRoute := "/static"
	app.Static(staticRoute, "./static")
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
