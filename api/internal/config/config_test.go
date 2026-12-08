package config

import (
	"strings"
	"testing"
	"time"
)

func TestLoadDefaultsAndValidation(t *testing.T) {
	t.Run("applies defaults for optional variables", func(t *testing.T) {
		t.Setenv("API_ADDR", "")
		t.Setenv("CORS_ALLOWED_ORIGIN", "")
		t.Setenv("DATABASE_URL", "postgres://user:pass@localhost:5432/db")
		t.Setenv("MINECRAFT_SERVER_HOST", "mc.example.com")
		t.Setenv("MINECRAFT_SERVER_PORT", "25565")
		t.Setenv("MINECRAFT_QUERY_TIMEOUT", "")
		t.Setenv("MINECRAFT_QUERY_TTL", "")

		cfg, err := Load()
		if err != nil {
			t.Fatalf("Load() error = %v", err)
		}
		if cfg.APIAddress != ":8080" || cfg.CORSAllowedOrigin != "http://localhost:5173" {
			t.Fatalf("unexpected defaults: %+v", cfg)
		}
		if cfg.MinecraftQueryTimeout != 3*time.Second || cfg.MinecraftQueryTTL != 15*time.Second {
			t.Fatalf("unexpected durations: timeout=%v ttl=%v", cfg.MinecraftQueryTimeout, cfg.MinecraftQueryTTL)
		}
	})

	t.Run("rejects missing required variables", func(t *testing.T) {
		t.Setenv("DATABASE_URL", "")
		t.Setenv("MINECRAFT_SERVER_HOST", "")
		t.Setenv("MINECRAFT_SERVER_PORT", "")
		t.Setenv("MINECRAFT_QUERY_TIMEOUT", "3s")
		t.Setenv("MINECRAFT_QUERY_TTL", "15s")

		_, err := Load()
		if err == nil || !strings.Contains(err.Error(), "DATABASE_URL") {
			t.Fatalf("Load() error = %v, want missing required vars error", err)
		}
	})

	t.Run("rejects invalid or non-positive durations", func(t *testing.T) {
		t.Setenv("DATABASE_URL", "postgres://user:pass@localhost:5432/db")
		t.Setenv("MINECRAFT_SERVER_HOST", "mc.example.com")
		t.Setenv("MINECRAFT_SERVER_PORT", "25565")
		t.Setenv("MINECRAFT_QUERY_TIMEOUT", "0s")

		_, err := Load()
		if err == nil || !strings.Contains(err.Error(), "MINECRAFT_QUERY_TIMEOUT") {
			t.Fatalf("Load() error = %v, want duration validation error", err)
		}
	})

	t.Run("rejects invalid minecraft port", func(t *testing.T) {
		t.Setenv("DATABASE_URL", "postgres://user:pass@localhost:5432/db")
		t.Setenv("MINECRAFT_SERVER_HOST", "mc.example.com")
		t.Setenv("MINECRAFT_SERVER_PORT", "not-a-port")
		t.Setenv("MINECRAFT_QUERY_TIMEOUT", "3s")
		t.Setenv("MINECRAFT_QUERY_TTL", "15s")

		_, err := Load()
		if err == nil || !strings.Contains(err.Error(), "MINECRAFT_SERVER_PORT") {
			t.Fatalf("Load() error = %v, want port validation error", err)
		}
	})
}
