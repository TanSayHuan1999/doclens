// Package config loads doclens runtime configuration from the environment.
package config

import (
	"fmt"
	"os"
	"strings"
)

// Config is the full runtime configuration for the doclens server.
type Config struct {
	Port         string // listen port, default 8083 (next free slot on vps-1)
	DatabaseURL  string // Postgres DSN (required when StoreBackend is "postgres")
	StoreBackend string // "postgres" (default) or "memory" (dev/tests/smoke)
	Embedder     string // "gemini" or "fake"; default: gemini when a key is set, else fake
	GeminiAPIKey string
}

// Load reads configuration from environment variables.
func Load() (Config, error) {
	c := Config{
		Port:         envOr("PORT", "8083"),
		DatabaseURL:  os.Getenv("DATABASE_URL"),
		StoreBackend: strings.ToLower(envOr("STORE_BACKEND", "postgres")),
		Embedder:     strings.ToLower(os.Getenv("EMBEDDER")),
		GeminiAPIKey: os.Getenv("GEMINI_API_KEY"),
	}
	if c.Embedder == "" {
		if c.GeminiAPIKey != "" {
			c.Embedder = "gemini"
		} else {
			c.Embedder = "fake"
		}
	}
	switch c.StoreBackend {
	case "postgres":
		if c.DatabaseURL == "" {
			return Config{}, fmt.Errorf("DATABASE_URL is required when STORE_BACKEND=postgres")
		}
	case "memory":
	default:
		return Config{}, fmt.Errorf("unknown STORE_BACKEND %q (want postgres or memory)", c.StoreBackend)
	}
	switch c.Embedder {
	case "gemini":
		if c.GeminiAPIKey == "" {
			return Config{}, fmt.Errorf("GEMINI_API_KEY is required when EMBEDDER=gemini")
		}
	case "fake":
	default:
		return Config{}, fmt.Errorf("unknown EMBEDDER %q (want gemini or fake)", c.Embedder)
	}
	return c, nil
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
