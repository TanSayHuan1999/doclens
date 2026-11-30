// Package config loads doclens runtime configuration from the environment.
package config

import (
	"fmt"
	"os"
	"strings"
)

// Config is the full runtime configuration for the doclens server.
type Config struct {
	Port           string // listen port, default 8083 (next free slot on vps-1)
	DatabaseURL    string // Postgres DSN (required when StoreBackend is "postgres")
	StoreBackend   string // "postgres" (default) or "memory" (dev/tests/smoke)
	Embedder       string // "gemini" or "fake"; default: gemini when a key is set, else fake
	Generator      string // "gemini" or "fake"; default follows Embedder
	GeneratorModel string // empty means the gen package default
	GeminiAPIKey   string
	AskTopK        int     // chunks retrieved per ask; 0 means the httpapi default
	AskMinScore    float64 // similarity floor; 0 means the httpapi default
}

// Load reads configuration from environment variables.
func Load() (Config, error) {
	c := Config{
		Port:           envOr("PORT", "8083"),
		DatabaseURL:    os.Getenv("DATABASE_URL"),
		StoreBackend:   strings.ToLower(envOr("STORE_BACKEND", "postgres")),
		Embedder:       strings.ToLower(os.Getenv("EMBEDDER")),
		Generator:      strings.ToLower(os.Getenv("GENERATOR")),
		GeneratorModel: os.Getenv("GENERATOR_MODEL"),
		GeminiAPIKey:   os.Getenv("GEMINI_API_KEY"),
	}
	if c.Embedder == "" {
		if c.GeminiAPIKey != "" {
			c.Embedder = "gemini"
		} else {
			c.Embedder = "fake"
		}
	}
	if c.Generator == "" {
		c.Generator = c.Embedder
	}
	if v := os.Getenv("ASK_TOP_K"); v != "" {
		if _, err := fmt.Sscanf(v, "%d", &c.AskTopK); err != nil {
			return Config{}, fmt.Errorf("ASK_TOP_K: %v", err)
		}
	}
	if v := os.Getenv("ASK_MIN_SCORE"); v != "" {
		if _, err := fmt.Sscanf(v, "%g", &c.AskMinScore); err != nil {
			return Config{}, fmt.Errorf("ASK_MIN_SCORE: %v", err)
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
	switch c.Generator {
	case "gemini":
		if c.GeminiAPIKey == "" {
			return Config{}, fmt.Errorf("GEMINI_API_KEY is required when GENERATOR=gemini")
		}
	case "fake":
	default:
		return Config{}, fmt.Errorf("unknown GENERATOR %q (want gemini or fake)", c.Generator)
	}
	return c, nil
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
