package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/KayraBulbul/Overworld-Atlas/api/internal/config"
	database "github.com/KayraBulbul/Overworld-Atlas/api/internal/database/generated"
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

func newRouter(logger *slog.Logger, options cors.Options, cache *minecraft.Cache, address string, dbQueries *database.Queries) http.Handler {
	r := chi.NewRouter()

	storyHandler := handlers.NewStoryHandler(dbQueries, logger)
	eventsHandler := handlers.NewEventsHandler(dbQueries, logger)
	playerHandler := handlers.NewPlayerHandler(dbQueries, logger)

	r.Use(middleware.RequestLogger(logger))
	r.Use(chimw.Timeout(5 * time.Second))
	r.Use(cors.Handler(options))

	r.Route("/api/v1", func(r chi.Router) {
		r.Get("/health", handlers.HealthHandler)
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

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	cfg, err := config.Load()
	if err != nil {
		logger.Error("invalid configuration", "error", err)
		os.Exit(1)
	}

	startupCtx, cancelStartup := context.WithTimeout(context.Background(), 5*time.Second)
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
	dbQueries := database.New(pool)

	query := func(ctx context.Context, address string) minecraft.Status {
		probeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cfg.MinecraftQueryTimeout)
		defer cancel()

		return minecraft.QueryStatus(probeCtx, address)
	}

	cache := minecraft.NewCache(cfg.MinecraftQueryTTL, query)
	address := net.JoinHostPort(cfg.MinecraftServerHost, cfg.MinecraftServerPort)
	router := newRouter(logger, corsOptions(cfg.CORSAllowedOrigin), cache, address, dbQueries)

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
