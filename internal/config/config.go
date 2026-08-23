package config

import (
	"fmt"
	"os"
)

// Config holds environment-driven runtime settings.
type Config struct {
	Port       string
	SQLitePath string
	WebhookURL string
}

// Load reads configuration from the environment with sensible defaults.
func Load() Config {
	return Config{
		Port:       getEnv("PORT", "8080"),
		SQLitePath: getEnv("SQLITE_PATH", "resolver.db"),
		WebhookURL: getEnv("WEBHOOK_URL", ""),
	}
}

// Addr returns the host:port bind address for the HTTP server.
func (c Config) Addr() string {
	return fmt.Sprintf(":%s", c.Port)
}

func getEnv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
