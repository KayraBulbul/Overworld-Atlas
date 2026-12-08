package main

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/KayraBulbul/Overworld-Atlas/api/internal/config"
	database "github.com/KayraBulbul/Overworld-Atlas/api/internal/database/generated"
	"github.com/KayraBulbul/Overworld-Atlas/api/internal/handlers"
	"github.com/KayraBulbul/Overworld-Atlas/api/internal/middleware"
	"github.com/KayraBulbul/Overworld-Atlas/api/internal/minecraft"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/cors"
)

func newRouter(logger *slog.Logger, options cors.Options, cache *minecraft.Cache, address string, dbQueries *database.Queries) http.Handler {
	r := chi.NewRouter()

	storyHandler := handlers.NewStoryHandler(dbQueries, logger)
	eventsHandler := handlers.NewEventsHandler(dbQueries, logger)
	playerHandler := handlers.NewPlayerHandler(dbQueries, logger)

	r.Use(middleware.RequestLogger(logger))

	r.Use(cors.Handler(options))

	r.Route("/api/v1", func(r chi.Router) {
		r.Get("/health", handlers.HealthHandler)
		r.Get("/server/status", handlers.ServerStatusHandler(cache, address, logger))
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

	cfg := config.GetConfig()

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

	query := func(ctx context.Context, address string) (minecraft.Status, error) {
		ctx, cancel := context.WithTimeout(ctx, cfg.MinecraftQueryTimeout)
		defer cancel()

		return minecraft.QueryStatus(ctx, address)
	}

	cache := minecraft.NewCache(cfg.MinecraftQueryTTL, query)
	address := net.JoinHostPort(cfg.MinecraftServerHost, cfg.MinecraftServerPort)

	router := newRouter(logger, cors.Options{
		AllowedOrigins: []string{cfg.CORSAllowedOrigin},
		AllowedMethods: []string{
			http.MethodGet,
			http.MethodOptions,
		},
		AllowedHeaders: []string{
			"Accept",
			"Authorization",
			"Content-Type",
		},
		AllowCredentials: true,
		MaxAge:           300,
	}, cache, address, dbQueries)

	server := &http.Server{
		Addr:              cfg.APIAddress,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	logger.Info("starting server", "address", cfg.APIAddress)

	if err := server.ListenAndServe(); err != nil {
		logger.Error("server stopped", "error", err)
		os.Exit(1)
	}
}
