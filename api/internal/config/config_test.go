package config

import (
	"strings"
	"testing"
	"time"
)

func TestLoadDefaultsAndValidation(t *testing.T) {
	clearAuthEnv := func(t *testing.T) {
		t.Helper()
		t.Setenv("WEB_BASE_URL", "")
		t.Setenv("DISCORD_CLIENT_ID", "")
		t.Setenv("DISCORD_CLIENT_SECRET", "")
		t.Setenv("DISCORD_REDIRECT_URI", "")
		t.Setenv("DISCORD_API_BASE_URL", "")
		t.Setenv("MOJANG_API_BASE_URL", "")
		t.Setenv("ADMIN_DISCORD_IDS", "")
		t.Setenv("SESSION_TTL", "")
		t.Setenv("COOKIE_SECURE", "")
		t.Setenv("INTERNAL_API_TOKEN", "")
		t.Setenv("R2_ENDPOINT", "")
		t.Setenv("R2_BUCKET", "")
		t.Setenv("R2_ACCESS_KEY_ID", "")
		t.Setenv("R2_SECRET_ACCESS_KEY", "")
		t.Setenv("R2_PUBLIC_BASE_URL", "")
	}

	t.Run("applies defaults for optional variables", func(t *testing.T) {
		clearAuthEnv(t)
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
		if cfg.WebBaseURL != "http://localhost:5173" {
			t.Fatalf("WebBaseURL = %q, want http://localhost:5173", cfg.WebBaseURL)
		}
		if cfg.MinecraftQueryTimeout != 3*time.Second || cfg.MinecraftQueryTTL != 15*time.Second {
			t.Fatalf("unexpected durations: timeout=%v ttl=%v", cfg.MinecraftQueryTimeout, cfg.MinecraftQueryTTL)
		}
		if cfg.SessionTTL != 30*24*time.Hour {
			t.Fatalf("SessionTTL = %v, want 30 days", cfg.SessionTTL)
		}
		if cfg.CookieSecure {
			t.Fatalf("CookieSecure = true for http localhost, want false")
		}
		if cfg.DiscordOAuthEnabled() {
			t.Fatalf("DiscordOAuthEnabled = true when unset, want false")
		}
	})

	t.Run("loads Discord OAuth, admin IDs, and HTTPS cookie defaults", func(t *testing.T) {
		clearAuthEnv(t)
		t.Setenv("DATABASE_URL", "postgres://user:pass@localhost:5432/db")
		t.Setenv("CORS_ALLOWED_ORIGIN", "https://wemissher.com/")
		t.Setenv("MINECRAFT_SERVER_HOST", "mc.example.com")
		t.Setenv("MINECRAFT_SERVER_PORT", "25565")
		t.Setenv("DISCORD_CLIENT_ID", "123456789012345678")
		t.Setenv("DISCORD_CLIENT_SECRET", "super-secret")
		t.Setenv("DISCORD_REDIRECT_URI", "https://api.wemissher.com/api/v1/auth/discord/callback")
		t.Setenv("ADMIN_DISCORD_IDS", "123456789012345678, 987654321098765432")

		cfg, err := Load()
		if err != nil {
			t.Fatalf("Load() error = %v", err)
		}
		if !cfg.DiscordOAuthEnabled() {
			t.Fatalf("DiscordOAuthEnabled = false, want true")
		}
		if !cfg.CookieSecure {
			t.Fatalf("CookieSecure = false for https, want true")
		}
		if cfg.CORSAllowedOrigin != "https://wemissher.com" || cfg.WebBaseURL != "https://wemissher.com" {
			t.Fatalf("unexpected origins: cors=%q web=%q", cfg.CORSAllowedOrigin, cfg.WebBaseURL)
		}
		if len(cfg.AdminDiscordIDs) != 2 {
			t.Fatalf("AdminDiscordIDs len = %d, want 2", len(cfg.AdminDiscordIDs))
		}
	})

	t.Run("validates INTERNAL_API_TOKEN minimum length", func(t *testing.T) {
		clearAuthEnv(t)
		t.Setenv("DATABASE_URL", "postgres://user:pass@localhost:5432/db")
		t.Setenv("MINECRAFT_SERVER_HOST", "mc.example.com")
		t.Setenv("MINECRAFT_SERVER_PORT", "25565")
		t.Setenv("INTERNAL_API_TOKEN", "too-short")

		if _, err := Load(); err == nil || !strings.Contains(err.Error(), "INTERNAL_API_TOKEN") {
			t.Fatalf("Load() error = %v, want INTERNAL_API_TOKEN validation error", err)
		}

		t.Setenv("INTERNAL_API_TOKEN", "0123456789abcdef0123456789abcdef")
		cfg, err := Load()
		if err != nil {
			t.Fatalf("Load() error = %v", err)
		}
		if cfg.InternalAPIToken != "0123456789abcdef0123456789abcdef" {
			t.Fatalf("InternalAPIToken = %q", cfg.InternalAPIToken)
		}
	})

	t.Run("rejects partial Discord OAuth configuration", func(t *testing.T) {
		clearAuthEnv(t)
		t.Setenv("DATABASE_URL", "postgres://user:pass@localhost:5432/db")
		t.Setenv("MINECRAFT_SERVER_HOST", "mc.example.com")
		t.Setenv("MINECRAFT_SERVER_PORT", "25565")
		t.Setenv("DISCORD_CLIENT_ID", "123456789012345678")

		_, err := Load()
		if err == nil || !strings.Contains(err.Error(), "DISCORD_CLIENT_ID") {
			t.Fatalf("Load() error = %v, want partial Discord config error", err)
		}
	})

	t.Run("rejects invalid ADMIN_DISCORD_IDS", func(t *testing.T) {
		clearAuthEnv(t)
		t.Setenv("DATABASE_URL", "postgres://user:pass@localhost:5432/db")
		t.Setenv("MINECRAFT_SERVER_HOST", "mc.example.com")
		t.Setenv("MINECRAFT_SERVER_PORT", "25565")
		t.Setenv("ADMIN_DISCORD_IDS", "not-a-snowflake")

		_, err := Load()
		if err == nil || !strings.Contains(err.Error(), "ADMIN_DISCORD_IDS") {
			t.Fatalf("Load() error = %v, want invalid ADMIN_DISCORD_IDS error", err)
		}
	})

	t.Run("rejects missing required variables", func(t *testing.T) {
		clearAuthEnv(t)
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
		clearAuthEnv(t)
		t.Setenv("DATABASE_URL", "postgres://user:pass@localhost:5432/db")
		t.Setenv("MINECRAFT_SERVER_HOST", "mc.example.com")
		t.Setenv("MINECRAFT_SERVER_PORT", "25565")
		t.Setenv("MINECRAFT_QUERY_TIMEOUT", "0s")

		_, err := Load()
		if err == nil || !strings.Contains(err.Error(), "MINECRAFT_QUERY_TIMEOUT") {
			t.Fatalf("Load() error = %v, want duration validation error", err)
		}
	})

	t.Run("rejects partial R2 configuration and loads complete R2 config", func(t *testing.T) {
		clearAuthEnv(t)
		t.Setenv("DATABASE_URL", "postgres://user:pass@localhost:5432/db")
		t.Setenv("MINECRAFT_SERVER_HOST", "mc.example.com")
		t.Setenv("MINECRAFT_SERVER_PORT", "25565")
		t.Setenv("R2_ENDPOINT", "https://abc.r2.cloudflarestorage.com")

		if _, err := Load(); err == nil || !strings.Contains(err.Error(), "R2_ENDPOINT") {
			t.Fatalf("Load() error = %v, want partial R2 error", err)
		}

		t.Setenv("R2_BUCKET", "atlas-media")
		t.Setenv("R2_ACCESS_KEY_ID", "ak")
		t.Setenv("R2_SECRET_ACCESS_KEY", "sk")
		t.Setenv("R2_PUBLIC_BASE_URL", "https://media.wemissher.com/")

		cfg, err := Load()
		if err != nil {
			t.Fatalf("Load() error = %v", err)
		}
		if !cfg.R2Enabled() {
			t.Fatalf("R2Enabled = false, want true")
		}
		if cfg.R2PublicBaseURL != "https://media.wemissher.com" {
			t.Fatalf("R2PublicBaseURL = %q", cfg.R2PublicBaseURL)
		}

		// Rejects non-HTTPS R2_PUBLIC_BASE_URL when COOKIE_SECURE is true.
		t.Setenv("COOKIE_SECURE", "true")
		t.Setenv("R2_PUBLIC_BASE_URL", "http://media.wemissher.com")
		if _, err := Load(); err == nil || !strings.Contains(err.Error(), "https://") {
			t.Fatalf("Load() error = %v, want https R2_PUBLIC_BASE_URL error", err)
		}
	})

	t.Run("rejects invalid minecraft port", func(t *testing.T) {
		clearAuthEnv(t)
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
