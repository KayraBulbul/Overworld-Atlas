// Package config loads and validates application configuration.
package config

import (
	"errors"
	"fmt"
	"net/url"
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
	defaultSessionTTL            = 30 * 24 * time.Hour
	defaultDiscordAPIBaseURL     = "https://discord.com"
	defaultMojangAPIBaseURL      = "https://api.mojang.com"
)

type Config struct {
	APIAddress            string
	DatabaseURL           string
	CORSAllowedOrigin     string
	WebBaseURL            string
	MinecraftServerHost   string
	MinecraftServerPort   string
	MinecraftQueryTimeout time.Duration
	MinecraftQueryTTL     time.Duration
	DiscordClientID       string
	DiscordClientSecret   string
	DiscordRedirectURI    string
	DiscordAPIBaseURL     string
	MojangAPIBaseURL      string
	AdminDiscordIDs       map[string]struct{}
	SessionTTL            time.Duration
	CookieSecure          bool
	InternalAPIToken      string
	R2Endpoint            string
	R2Bucket              string
	R2AccessKeyID         string
	R2SecretAccessKey     string
	R2PublicBaseURL       string
}

func (c Config) DiscordOAuthEnabled() bool {
	return c.DiscordClientID != "" && c.DiscordClientSecret != "" && c.DiscordRedirectURI != ""
}

func (c Config) R2Enabled() bool {
	return c.R2Endpoint != "" &&
		c.R2Bucket != "" &&
		c.R2AccessKeyID != "" &&
		c.R2SecretAccessKey != "" &&
		c.R2PublicBaseURL != ""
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

func parseHTTPURL(key, raw string) (string, error) {
	parsed, err := url.Parse(raw)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return "", fmt.Errorf("%s must be a valid http(s) URL, got %q", key, raw)
	}
	return strings.TrimRight(raw, "/"), nil
}

func parseDiscordIDs(raw string) (map[string]struct{}, error) {
	ids := make(map[string]struct{})
	if strings.TrimSpace(raw) == "" {
		return ids, nil
	}
	for _, part := range strings.Split(raw, ",") {
		id := strings.TrimSpace(part)
		if id == "" {
			continue
		}
		if len(id) < 15 || len(id) > 22 {
			return nil, fmt.Errorf("ADMIN_DISCORD_IDS contains invalid Discord ID %q", id)
		}
		for i := 0; i < len(id); i++ {
			if id[i] < '0' || id[i] > '9' {
				return nil, fmt.Errorf("ADMIN_DISCORD_IDS contains non-numeric Discord ID %q", id)
			}
		}
		ids[id] = struct{}{}
	}
	return ids, nil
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

	sessionTTL, err := durationOrDefault("SESSION_TTL", defaultSessionTTL)
	if err != nil {
		return Config{}, err
	}

	corsOrigin := strings.TrimRight(envOrDefault("CORS_ALLOWED_ORIGIN", defaultCORSAllowedOrigin), "/")
	webBaseRaw := envOrDefault("WEB_BASE_URL", corsOrigin)
	webBaseURL, err := parseHTTPURL("WEB_BASE_URL", webBaseRaw)
	if err != nil {
		return Config{}, err
	}

	discordAPIBaseURL, err := parseHTTPURL("DISCORD_API_BASE_URL", envOrDefault("DISCORD_API_BASE_URL", defaultDiscordAPIBaseURL))
	if err != nil {
		return Config{}, err
	}

	mojangAPIBaseURL, err := parseHTTPURL("MOJANG_API_BASE_URL", envOrDefault("MOJANG_API_BASE_URL", defaultMojangAPIBaseURL))
	if err != nil {
		return Config{}, err
	}

	adminDiscordIDs, err := parseDiscordIDs(os.Getenv("ADMIN_DISCORD_IDS"))
	if err != nil {
		return Config{}, err
	}

	discordClientID := strings.TrimSpace(os.Getenv("DISCORD_CLIENT_ID"))
	discordClientSecret := strings.TrimSpace(os.Getenv("DISCORD_CLIENT_SECRET"))
	discordRedirectURI := strings.TrimSpace(os.Getenv("DISCORD_REDIRECT_URI"))

	discordSetCount := 0
	if discordClientID != "" {
		discordSetCount++
	}
	if discordClientSecret != "" {
		discordSetCount++
	}
	if discordRedirectURI != "" {
		discordSetCount++
	}
	if discordSetCount > 0 && discordSetCount < 3 {
		return Config{}, errors.New("DISCORD_CLIENT_ID, DISCORD_CLIENT_SECRET, and DISCORD_REDIRECT_URI must all be set together")
	}
	if discordRedirectURI != "" {
		if _, err := parseHTTPURL("DISCORD_REDIRECT_URI", discordRedirectURI); err != nil {
			return Config{}, err
		}
	}

	cookieSecure := strings.HasPrefix(webBaseURL, "https://") || strings.HasPrefix(discordRedirectURI, "https://")
	if rawSecure := strings.TrimSpace(os.Getenv("COOKIE_SECURE")); rawSecure != "" {
		parsedBool, err := strconv.ParseBool(rawSecure)
		if err != nil {
			return Config{}, fmt.Errorf("COOKIE_SECURE must be a boolean, got %q", rawSecure)
		}
		cookieSecure = parsedBool
	}

	internalAPIToken := strings.TrimSpace(os.Getenv("INTERNAL_API_TOKEN"))
	if internalAPIToken != "" && len(internalAPIToken) < 16 {
		return Config{}, errors.New("INTERNAL_API_TOKEN must be at least 16 characters when set")
	}

	r2Endpoint := strings.TrimSpace(os.Getenv("R2_ENDPOINT"))
	r2Bucket := strings.TrimSpace(os.Getenv("R2_BUCKET"))
	r2AccessKeyID := strings.TrimSpace(os.Getenv("R2_ACCESS_KEY_ID"))
	r2SecretAccessKey := strings.TrimSpace(os.Getenv("R2_SECRET_ACCESS_KEY"))
	r2PublicBaseURL := strings.TrimSpace(os.Getenv("R2_PUBLIC_BASE_URL"))

	r2SetCount := 0
	for _, val := range []string{r2Endpoint, r2Bucket, r2AccessKeyID, r2SecretAccessKey, r2PublicBaseURL} {
		if val != "" {
			r2SetCount++
		}
	}
	if r2SetCount > 0 && r2SetCount < 5 {
		return Config{}, errors.New("R2_ENDPOINT, R2_BUCKET, R2_ACCESS_KEY_ID, R2_SECRET_ACCESS_KEY, and R2_PUBLIC_BASE_URL must all be set together")
	}
	if r2SetCount == 5 {
		r2Endpoint, err = parseHTTPURL("R2_ENDPOINT", r2Endpoint)
		if err != nil {
			return Config{}, err
		}
		r2PublicBaseURL, err = parseHTTPURL("R2_PUBLIC_BASE_URL", r2PublicBaseURL)
		if err != nil {
			return Config{}, err
		}
		if cookieSecure && !strings.HasPrefix(r2PublicBaseURL, "https://") {
			return Config{}, errors.New("R2_PUBLIC_BASE_URL must use https:// when COOKIE_SECURE is enabled")
		}
	}

	cfg := Config{
		APIAddress:            envOrDefault("API_ADDR", defaultAPIAddress),
		DatabaseURL:           strings.TrimSpace(os.Getenv("DATABASE_URL")),
		CORSAllowedOrigin:     corsOrigin,
		WebBaseURL:            webBaseURL,
		MinecraftServerHost:   strings.TrimSpace(os.Getenv("MINECRAFT_SERVER_HOST")),
		MinecraftServerPort:   strings.TrimSpace(os.Getenv("MINECRAFT_SERVER_PORT")),
		MinecraftQueryTimeout: timeout,
		MinecraftQueryTTL:     ttl,
		DiscordClientID:       discordClientID,
		DiscordClientSecret:   discordClientSecret,
		DiscordRedirectURI:    discordRedirectURI,
		DiscordAPIBaseURL:     discordAPIBaseURL,
		MojangAPIBaseURL:      mojangAPIBaseURL,
		AdminDiscordIDs:       adminDiscordIDs,
		SessionTTL:            sessionTTL,
		CookieSecure:          cookieSecure,
		InternalAPIToken:      internalAPIToken,
		R2Endpoint:            r2Endpoint,
		R2Bucket:              r2Bucket,
		R2AccessKeyID:         r2AccessKeyID,
		R2SecretAccessKey:     r2SecretAccessKey,
		R2PublicBaseURL:       r2PublicBaseURL,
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
