package config

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/spf13/viper"
	"go.uber.org/zap"
)

var Ctx = context.Background()
var RedisCache *redis.Client

func InitRedisCache() {
	redisHost := viper.GetString("REDIS_ADDR")
	redisPassword := viper.GetString("REDIS_PASSWORD")
	redisDB := viper.GetInt("REDIS_DB")
	RedisCache = redis.NewClient(&redis.Options{
		Addr:     redisHost,
		Password: redisPassword,
		DB:       redisDB,
	})
	maxRetries := 3
	for i := 0; i < maxRetries; i++ {
		_, err := RedisCache.Ping(Ctx).Result()
		if err == nil {
			LOGGER.Info("Redis Cache", zap.String("status", "✅ Connected"))
			return
		}
		LOGGER.Warn("Redis Cache", zap.String("status", "⏳ retrying"), zap.Int("attempt", i+1))
		time.Sleep(2 * time.Second)
	}
	LOGGER.Fatal("Redis Cache", zap.String("error", "❌ Failed after retries"))
}

func CloseRedisCache() {
	if RedisCache != nil {
		_ = RedisCache.Close()
	}
}
