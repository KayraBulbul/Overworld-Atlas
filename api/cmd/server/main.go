package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/KayraBulbul/Overworld-Atlas/api/internal/config"
	database "github.com/KayraBulbul/Overworld-Atlas/api/internal/database/generated"
	"github.com/KayraBulbul/Overworld-Atlas/api/internal/database/migrations"
	"github.com/KayraBulbul/Overworld-Atlas/api/internal/handlers"
	"github.com/KayraBulbul/Overworld-Atlas/api/internal/middleware"
	"github.com/KayraBulbul/Overworld-Atlas/api/internal/minecraft"
	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/jackc/pgx/v5/pgxpool"
)

func corsOptions(allowedOrigin string) cors.Options {
	return cors.Options{
		AllowedOrigins: []string{allowedOrigin},
		AllowedMethods: []string{
			http.MethodGet,
			http.MethodOptions,
		},
		AllowedHeaders: []string{
			"Accept",
			"Content-Type",
		},
		MaxAge: 300,
	}
}

func newRouter(
	logger *slog.Logger,
	options cors.Options,
	cache *minecraft.Cache,
	address string,
	dbQueries *database.Queries,
	ping func(context.Context) error,
) http.Handler {
	r := chi.NewRouter()

	storyHandler := handlers.NewStoryHandler(dbQueries, logger)
	eventsHandler := handlers.NewEventsHandler(dbQueries, logger)
	playerHandler := handlers.NewPlayerHandler(dbQueries, logger)

	r.Use(middleware.RequestLogger(logger))
	r.Use(chimw.Timeout(5 * time.Second))
	r.Use(cors.Handler(options))
	r.Use(middleware.RateLimit(10, 30))

	r.Route("/api/v1", func(r chi.Router) {
		r.Get("/health", handlers.HealthHandler)
		r.Get("/ready", handlers.ReadyHandler(ping))
		r.Get("/server/status", handlers.ServerStatusHandler(cache, address))
		r.Get("/players", playerHandler.GetPlayersPageHandler)
		r.Get("/players/{username}", playerHandler.GetPlayerByUsernameHandler)
		r.Get("/stories", storyHandler.GetStoriesPageHandler)
		r.Get("/stories/{slug}", storyHandler.GetStoryBySlugHandler)
		r.Get("/events", eventsHandler.GetEventsPageHandler)
		r.Get("/events/{slug}", eventsHandler.GetEventBySlugHandler)
	})

	return r
}

func runHealthcheck(addr string) error {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("parse API_ADDR %q: %w", addr, err)
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}

	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get("http://" + net.JoinHostPort(host, port) + "/api/v1/ready")
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("readiness probe returned status %d", resp.StatusCode)
	}
	return nil
}

func main() {
	healthcheck := flag.Bool("healthcheck", false, "probe local /api/v1/ready and exit")
	flag.Parse()

	if *healthcheck {
		addr := strings.TrimSpace(os.Getenv("API_ADDR"))
		if addr == "" {
			addr = ":8080"
		}
		if err := runHealthcheck(addr); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	cfg, err := config.Load()
	if err != nil {
		logger.Error("invalid configuration", "error", err)
		os.Exit(1)
	}

	startupCtx, cancelStartup := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancelStartup()

	pool, err := pgxpool.New(startupCtx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("error connecting to database", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	if err := pool.Ping(startupCtx); err != nil {
		logger.Error("error pinging database", "error", err)
		os.Exit(1)
	}

	if !strings.EqualFold(strings.TrimSpace(os.Getenv("SKIP_MIGRATIONS")), "true") {
		if err := migrations.Up(startupCtx, pool); err != nil {
			logger.Error("error applying database migrations", "error", err)
			os.Exit(1)
		}
		logger.Info("database migrations verified")
	}

	dbQueries := database.New(pool)

	query := func(ctx context.Context, address string) minecraft.Status {
		probeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cfg.MinecraftQueryTimeout)
		defer cancel()

		return minecraft.QueryStatus(probeCtx, address)
	}

	cache := minecraft.NewCache(cfg.MinecraftQueryTTL, query)
	address := net.JoinHostPort(cfg.MinecraftServerHost, cfg.MinecraftServerPort)
	router := newRouter(logger, corsOptions(cfg.CORSAllowedOrigin), cache, address, dbQueries, pool.Ping)

	server := &http.Server{
		Addr:              cfg.APIAddress,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	signalCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	shutdownDone := make(chan struct{})
	go func() {
		defer close(shutdownDone)
		<-signalCtx.Done()
		stop()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			logger.Error("graceful shutdown error", "error", err)
		}
	}()

	logger.Info("starting server", "address", cfg.APIAddress)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Error("server stopped", "error", err)
		os.Exit(1)
	}
	<-shutdownDone
}
