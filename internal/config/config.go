package config

import (
	"fmt"
	"os"

	"github.com/joho/godotenv"
)

type Config struct {
	Env          string
	DatabaseURL  string
	RedisURL     string
	JWTSecret    string
	CronSecret   string
	Port         string
	MetricsToken string
}

func Load() (*Config, error) {
	// 本地开发加载 .env；线上 Render 无 .env，忽略错误即可。
	// godotenv.Load 不覆盖已存在的环境变量，线上注入的优先级更高。
	_ = godotenv.Load()

	return &Config{
		Env:          getEnv("ENV", "development"),
		DatabaseURL:  requiredEnv("DATABASE_URL"),
		RedisURL:     requiredEnv("REDIS_URL"),
		JWTSecret:    requiredEnv("JWT_SECRET"),
		CronSecret:   requiredEnv("CRON_SECRET"),
		Port:         getEnv("PORT", "8080"),
		MetricsToken: getEnv("METRICS_TOKEN", ""),
	}, nil
}

func getEnv(key, defaultKey string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return defaultKey
}

func requiredEnv(key string) string {
	v := os.Getenv(key)
	if v == "" {
		panic(fmt.Sprintf("required environment variable %s is not set", key))
	}
	return v
}
