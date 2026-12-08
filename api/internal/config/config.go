// Package config loads and validates application configuration.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

const (
	defaultAPIAddress            = ":8080"
	defaultCORSAllowedOrigin     = "http://localhost:5173"
	defaultMinecraftQueryTimeout = 3 * time.Second
	defaultMinecraftQueryTTL     = 15 * time.Second
)

type Config struct {
	APIAddress            string
	DatabaseURL           string
	CORSAllowedOrigin     string
	MinecraftServerHost   string
	MinecraftServerPort   string
	MinecraftQueryTimeout time.Duration
	MinecraftQueryTTL     time.Duration
}

func envOrDefault(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func durationOrDefault(key string, fallback time.Duration) (time.Duration, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback, nil
	}
	parsed, err := time.ParseDuration(raw)
	if err != nil || parsed <= 0 {
		return 0, fmt.Errorf("%s must be a positive duration, got %q", key, raw)
	}
	return parsed, nil
}

func Load() (Config, error) {
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return Config{}, fmt.Errorf("load .env: %w", err)
	}

	timeout, err := durationOrDefault("MINECRAFT_QUERY_TIMEOUT", defaultMinecraftQueryTimeout)
	if err != nil {
		return Config{}, err
	}

	ttl, err := durationOrDefault("MINECRAFT_QUERY_TTL", defaultMinecraftQueryTTL)
	if err != nil {
		return Config{}, err
	}

	cfg := Config{
		APIAddress:            envOrDefault("API_ADDR", defaultAPIAddress),
		DatabaseURL:           strings.TrimSpace(os.Getenv("DATABASE_URL")),
		CORSAllowedOrigin:     envOrDefault("CORS_ALLOWED_ORIGIN", defaultCORSAllowedOrigin),
		MinecraftServerHost:   strings.TrimSpace(os.Getenv("MINECRAFT_SERVER_HOST")),
		MinecraftServerPort:   strings.TrimSpace(os.Getenv("MINECRAFT_SERVER_PORT")),
		MinecraftQueryTimeout: timeout,
		MinecraftQueryTTL:     ttl,
	}

	var missing []string
	if cfg.DatabaseURL == "" {
		missing = append(missing, "DATABASE_URL")
	}
	if cfg.MinecraftServerHost == "" {
		missing = append(missing, "MINECRAFT_SERVER_HOST")
	}
	if cfg.MinecraftServerPort == "" {
		missing = append(missing, "MINECRAFT_SERVER_PORT")
	}
	if len(missing) > 0 {
		return Config{}, fmt.Errorf("missing required environment variables: %s", strings.Join(missing, ", "))
	}

	if port, err := strconv.ParseUint(cfg.MinecraftServerPort, 10, 16); err != nil || port == 0 {
		return Config{}, fmt.Errorf("MINECRAFT_SERVER_PORT must be a valid TCP port (1-65535), got %q", cfg.MinecraftServerPort)
	}

	return cfg, nil
}
