package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

const devFallbackSecret = "unalone-dev-secret-change-in-production"

// Config holds runtime settings loaded from environment variables.
type Config struct {
	Env             string
	Port            string
	ShutdownTimeout time.Duration
	MongoURI        string
	RedisAddr       string
	TokenSecret     string
	AllowedOrigins  string
}

// Validate fails fast in non-development environments when critical secrets are weak or unset.
func (c Config) Validate() error {
	if c.Env != "development" && c.Env != "test" {
		if c.TokenSecret == "" || c.TokenSecret == devFallbackSecret || len(c.TokenSecret) < 32 {
			return fmt.Errorf("TOKEN_SECRET must be set to a random value of at least 32 bytes in %s", c.Env)
		}
	}
	return nil
}

// Load reads configuration from the environment with local development defaults.
func Load() Config {
	shutdownSeconds := getEnvInt("SHUTDOWN_TIMEOUT_SECONDS", 10)
	if shutdownSeconds <= 0 {
		shutdownSeconds = 10
	}

	env := getEnv("APP_ENV", "development")
	secret := os.Getenv("TOKEN_SECRET")
	if secret == "" && (env == "development" || env == "test") {
		secret = devFallbackSecret
	}

	return Config{
		Env:             env,
		Port:            getEnv("PORT", "8080"),
		ShutdownTimeout: time.Duration(shutdownSeconds) * time.Second,
		MongoURI:        getEnv("MONGODB_URI", "mongodb://localhost:27017/unalone"),
		RedisAddr:       getEnv("REDIS_ADDR", "localhost:6379"),
		TokenSecret:     secret,
		AllowedOrigins:  getEnv("ALLOWED_ORIGINS", ""),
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
