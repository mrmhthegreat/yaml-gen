package config

import (
	"context"
	"log"
	"os"
	"time"

	firebase "firebase.google.com/go/v4"
	"github.com/spf13/viper"
	"go.uber.org/zap"
	"google.golang.org/api/option"
	repopkg "sandbox/shared/repository"
)

func InitializeFirebaseApp() (*firebase.App, error) {
	ctx := context.Background()
	opt := option.WithCredentialsFile(viper.GetString("FCM_CREDENTIALS_PATH"))
	c := &firebase.Config{ProjectID: viper.GetString("FCM_PROJECT_ID")}
	app, err := firebase.NewApp(ctx, c, opt)
	if err != nil {
		return nil, err
	}
	return app, nil
}

// Global service instances — NO GORM.
var (
	FCM    *firebase.App
	LOGGER *zap.Logger
	// Store is the sqlc repository Store (wraps a *pgxpool.Pool).
	// Replaces the old `DB *gorm.DB` global.
	Store *repopkg.Store
)

func setDefaults() {
	viper.SetDefault("DATABASE_URL", "")
	viper.SetDefault("REDIS_ADDR", "localhost:6379")
	viper.SetDefault("SMTP_EMAIL", "")
	viper.SetDefault("SMTP_EMAIL_PASSWORD", "")
	viper.SetDefault("SMTP_HOST", "")
	viper.SetDefault("SMTP_PORT", 587)
	viper.SetDefault("SESSION_SECRET", "")
	viper.SetDefault("STORAGE_PROVIDER", "local")
	viper.SetDefault("RUN_MIGRATIONS", true)
}

func populateFromViper(cfg *Config) {
	cfg.Session.SecretKey = viper.GetString("SESSION_SECRET")
	cfg.Session.CookiesSecret = viper.GetString("SESSION_SECRET")
	cfg.Redis.Host = viper.GetString("REDIS_ADDR")
	cfg.Redis.Password = viper.GetString("REDIS_PASSWORD")
	cfg.Redis.DB = viper.GetInt("REDIS_DB")
	cfg.Redis.SessionAddr = viper.GetString("REDIS_ADDR")
	cfg.FCM.FilePath = viper.GetString("FCM_CREDENTIALS_PATH")
	cfg.FCM.ProjectID = viper.GetString("FCM_PROJECT_ID")
	cfg.FCM.AdminTopic = viper.GetString("admin_default_topic")
	cfg.FacebookOAuth.ClientID = viper.GetString("FACEBOOK_CLIENT_ID")
	cfg.FacebookOAuth.ClientSecret = viper.GetString("FACEBOOK_CLIENT_SECRET")
	cfg.FacebookOAuth.RedirectURL = viper.GetString("FACEBOOK_REDIRECT_URL")
	cfg.GoogleOAuth.ClientID = viper.GetString("GOOGLE_CLIENT_ID")
	cfg.GoogleOAuth.ClientSecret = viper.GetString("GOOGLE_CLIENT_SECRET")
	cfg.GoogleOAuth.RedirectURL = viper.GetString("GOOGLE_REDIRECT_URL")

	// MiddlewareSecrets — resolves every distinct secret_key_env.
	cfg.MiddlewareSecrets["JWT_SECRET"] = viper.GetString("JWT_SECRET")
	cfg.MiddlewareSecrets["ADMIN_TOKEN_SECRET"] = viper.GetString("ADMIN_TOKEN_SECRET")
	cfg.MiddlewareSecrets["JWT_SECRET_SECURE"] = viper.GetString("JWT_SECRET_SECURE")
	cfg.MiddlewareSecrets["JWT_SECRET"] = viper.GetString("JWT_SECRET")
	cfg.MiddlewareSecrets["API_KEY"] = viper.GetString("API_KEY")
	cfg.MiddlewareSecrets["PARTNER_API_KEY"] = viper.GetString("PARTNER_API_KEY")
	cfg.MiddlewareSecrets["API_KEY"] = viper.GetString("API_KEY")
	cfg.MiddlewareSecrets["DEVICE_SECRET"] = viper.GetString("DEVICE_SECRET")
	cfg.MiddlewareSecrets["API_KEY"] = viper.GetString("API_KEY")
	cfg.MiddlewareSecrets["SIGN_SECRET"] = viper.GetString("SIGN_SECRET")
	cfg.MiddlewareSecrets["JWT_SECRET"] = viper.GetString("JWT_SECRET")
	var err error
	FCM, err = InitializeFirebaseApp()
	if err != nil {
		LOGGER.Fatal("Failed to initialize Firebase")
	}
}

// InitDB opens a pgx connection pool and creates the sqlc Store.
// NO GORM — uses pgxpool + repopkg.NewStore.
func InitDB() {
	var err error
	LOGGER, err = zap.NewProduction()
	if err != nil {
		log.Fatal("Failed to initialize logger")
	}
	defer LOGGER.Sync()

	dsn := viper.GetString("DATABASE_URL")
	if dsn == "" {
		log.Fatal("DATABASE_URL not set")
	}

	ctx := context.Background()
	Store, err = repopkg.NewStore(ctx, dsn)
	if err != nil {
		LOGGER.Fatal("Failed to connect to database", zap.Error(err))
		os.Exit(2)
	}

	// Configure pool limits.
	Store.Pool.Config().MaxConns = 25
	Store.Pool.Config().MinConns = 5
	Store.Pool.Config().MaxConnLifetime = 5 * time.Minute

	// NO AutoMigrate — sqlc uses schema files (schema_*.sql).
	// Apply schema files manually: psql -f internal/db/schema/schema.sql
	LOGGER.Info("✅ Database connected (sqlc + pgx, no GORM)")
	_ = time.Now
}
