package config

import (
	"os"
	"strconv"
	"time"
)

// Config holds runtime settings loaded from environment variables.
type Config struct {
	Env             string
	Port            string
	ShutdownTimeout time.Duration
	MongoURI        string
	RedisAddr       string
}

// Load reads configuration from the environment with local development defaults.
func Load() Config {
	shutdownSeconds := getEnvInt("SHUTDOWN_TIMEOUT_SECONDS", 10)
	if shutdownSeconds <= 0 {
		shutdownSeconds = 10
	}

	return Config{
		Env:             getEnv("APP_ENV", "development"),
		Port:            getEnv("PORT", "8080"),
		ShutdownTimeout: time.Duration(shutdownSeconds) * time.Second,
		MongoURI:        getEnv("MONGODB_URI", "mongodb://localhost:27017/unalone"),
		RedisAddr:       getEnv("REDIS_ADDR", "localhost:6379"),
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}
