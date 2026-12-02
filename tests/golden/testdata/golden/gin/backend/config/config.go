package config

import (
	"log"

	"github.com/spf13/viper"
	"sandbox/shared/storage"
)

// Config holds the application configuration
type Config struct {
	Server            ServerConfig
	Session           SessionConfig
	Redis             RedisConfig
	FCM               FCMConfig
	FacebookOAuth     FacebookOAuthConfig
	GoogleOAuth       GoogleOAuthConfig
	MiddlewareSecrets map[string]string
}

type ServerConfig struct {
	MaintenanceMode    bool
	MaintenanceEndTime string
}
type SessionConfig struct {
	SecretKey     string
	CookiesSecret string
}
type RedisConfig struct {
	Host        string
	Password    string
	DB          int
	SessionAddr string
}
type FCMConfig struct {
	FilePath   string
	ProjectID  string
	AdminTopic string
}
type FacebookOAuthConfig struct {
	ClientID     string
	ClientSecret string
	RedirectURL  string
}
type GoogleOAuthConfig struct {
	ClientID     string
	ClientSecret string
	RedirectURL  string
}

var AppConfig *Config

// Init loads configuration via viper and populates AppConfig.
func Init() {
	viper.SetConfigName("config")
	viper.AddConfigPath(".")
	if err := viper.ReadInConfig(); err != nil {
		log.Println("⚠️  No config file found, relying on real environment variables:", err)
	}
	viper.AutomaticEnv()
	setDefaults()
	AppConfig = &Config{MiddlewareSecrets: map[string]string{}}
	populateFromViper(AppConfig)
	InitDB()
	storage.Getenv = viper.GetString
	storage.Init()
	log.Println("✅ Configuration loaded successfully")
}
