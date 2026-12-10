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

	"github.com/KayraBulbul/Overworld-Atlas/api/internal/auth"
	"github.com/KayraBulbul/Overworld-Atlas/api/internal/config"
	database "github.com/KayraBulbul/Overworld-Atlas/api/internal/database/generated"
	"github.com/KayraBulbul/Overworld-Atlas/api/internal/database/migrations"
	"github.com/KayraBulbul/Overworld-Atlas/api/internal/handlers"
	"github.com/KayraBulbul/Overworld-Atlas/api/internal/middleware"
	"github.com/KayraBulbul/Overworld-Atlas/api/internal/minecraft"
	"github.com/KayraBulbul/Overworld-Atlas/api/internal/mojang"
	"github.com/KayraBulbul/Overworld-Atlas/api/internal/storage"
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
			http.MethodPost,
			http.MethodPatch,
			http.MethodDelete,
			http.MethodOptions,
		},
		AllowedHeaders: []string{
			"Accept",
			"Content-Type",
		},
		AllowCredentials: true,
		MaxAge:           300,
	}
}

type routerDeps struct {
	logger           *slog.Logger
	allowedOrigin    string
	webBaseURL       string
	cache            *minecraft.Cache
	address          string
	dbQueries        *database.Queries
	txStarter        handlers.TxStarter
	ping             func(context.Context) error
	discordClient    handlers.DiscordOAuthClient
	mojangClient     handlers.MojangLookup
	adminDiscordIDs  map[string]struct{}
	sessionTTL       time.Duration
	cookieSecure     bool
	oauthSecret      string
	internalAPIToken string
	store            storage.Store
}

func newRouter(deps routerDeps) http.Handler {
	r := chi.NewRouter()

	sessionTTL := deps.sessionTTL
	if sessionTTL <= 0 {
		sessionTTL = 30 * 24 * time.Hour
	}

	sessionManager := auth.NewSessionManager(deps.dbQueries, deps.logger, sessionTTL, deps.cookieSecure)
	sessionManager.SetOAuthSigningSecret(deps.oauthSecret)
	botNotifier := handlers.NewBotNotifier(deps.dbQueries, deps.logger)
	authHandler := handlers.NewAuthHandler(
		deps.dbQueries,
		sessionManager,
		deps.discordClient,
		deps.webBaseURL,
		deps.adminDiscordIDs,
		deps.logger,
	)
	authHandler.SetTxStarter(deps.txStarter)
	authHandler.SetNotifier(botNotifier)
	accountHandler := handlers.NewAccountHandler(deps.dbQueries, deps.txStarter, deps.mojangClient, deps.logger)
	accountHandler.SetStore(deps.store)
	adminHandler := handlers.NewAdminHandler(deps.dbQueries, deps.txStarter, deps.mojangClient, deps.logger)
	applicationsHandler := handlers.NewApplicationsHandler(
		deps.dbQueries,
		deps.txStarter,
		sessionManager,
		deps.discordClient,
		deps.mojangClient,
		botNotifier,
		deps.logger,
	)
	internalHandler := handlers.NewInternalHandler(deps.dbQueries, botNotifier, deps.logger)
	storyHandler := handlers.NewStoryHandler(deps.dbQueries, deps.logger)
	storyHandler.SetTxStarter(deps.txStarter)
	storyHandler.SetNotifier(botNotifier)
	storyHandler.SetStore(deps.store)
	eventsHandler := handlers.NewEventsHandler(deps.dbQueries, deps.logger)
	eventsHandler.SetTxStarter(deps.txStarter)
	eventsHandler.SetNotifier(botNotifier)
	playerHandler := handlers.NewPlayerHandler(deps.dbQueries, deps.logger)
	uploadsHandler := handlers.NewUploadsHandler(deps.dbQueries, deps.txStarter, deps.store, deps.logger)
	screenshotsHandler := handlers.NewScreenshotsHandler(deps.dbQueries, deps.txStarter, deps.store, deps.logger)

	r.Use(middleware.RequestLogger(deps.logger))
	r.Use(chimw.Timeout(12 * time.Second))
	r.Use(cors.Handler(corsOptions(deps.allowedOrigin)))
	r.Use(middleware.RateLimit(10, 30))

	r.Route("/api/v1", func(r chi.Router) {
		r.Use(auth.RequireOrigin(deps.allowedOrigin))

		// Public health, status, and directory endpoints
		r.Get("/health", handlers.HealthHandler)
		r.Get("/ready", handlers.ReadyHandler(deps.ping))
		r.Get("/server/status", handlers.ServerStatusHandler(deps.cache, deps.address))
		r.Get("/players", playerHandler.GetPlayersPageHandler)
		r.Get("/players/{username}", playerHandler.GetPlayerByUsernameHandler)
		r.Get("/stories", storyHandler.GetStoriesPageHandler)
		r.Get("/events", eventsHandler.GetEventsPageHandler)

		// Auth & application start endpoints
		r.Group(func(r chi.Router) {
			r.Use(auth.NoStore)
			r.Get("/auth/discord/login", authHandler.DiscordLoginHandler)
			r.Get("/auth/discord/callback", authHandler.DiscordCallbackHandler)
			r.Post("/auth/logout", authHandler.LogoutHandler)
			r.With(sessionManager.OptionalAuth).Get("/auth/me", authHandler.GetMeHandler)
			r.With(sessionManager.OptionalAuth).Post("/applications/start", applicationsHandler.StartApplicationHandler)
		})

		// Detail and gallery endpoints that optionally expose drafts or editability to their owner/admin
		r.Group(func(r chi.Router) {
			r.Use(sessionManager.OptionalAuth)
			r.Get("/stories/{slug}", storyHandler.GetStoryBySlugHandler)
			r.Get("/events/{slug}", eventsHandler.GetEventBySlugHandler)
			r.Get("/screenshots", screenshotsHandler.GetScreenshotsPageHandler)
			r.Get("/screenshots/{id}", screenshotsHandler.GetScreenshotByIDHandler)
		})

		// Authenticated account routes (any signed-in role)
		r.Group(func(r chi.Router) {
			r.Use(auth.NoStore)
			r.Use(sessionManager.OptionalAuth)
			r.Use(auth.RequireAuth)

			r.Patch("/account/preferences", accountHandler.UpdatePreferencesHandler)
			r.Get("/account/stories", accountHandler.ListMyStoriesHandler)
			r.Get("/account/events", accountHandler.ListMyEventsHandler)
			r.Get("/account/screenshots", accountHandler.ListMyScreenshotsHandler)
			r.Get("/account/applications", applicationsHandler.ListMyApplicationsHandler)
			r.Post("/account/applications/{applicationId}/withdraw", applicationsHandler.WithdrawApplicationHandler)
		})

		// Applicant-only direct application submit (re-apply while already signed in)
		r.Group(func(r chi.Router) {
			r.Use(auth.NoStore)
			r.Use(sessionManager.OptionalAuth)
			r.Use(auth.RequireRole(auth.RoleApplicant))

			r.Post("/applications", applicationsHandler.SubmitApplicationHandler)
		})

		// Member/Admin content mutation & self-service Minecraft linking routes
		r.Group(func(r chi.Router) {
			r.Use(auth.NoStore)
			r.Use(sessionManager.OptionalAuth)
			r.Use(auth.RequireRole(auth.RoleMember, auth.RoleAdmin))

			r.Post("/account/minecraft", accountHandler.LinkMinecraftHandler)
			r.Delete("/account/minecraft", accountHandler.UnlinkMinecraftHandler)

			r.Post("/stories", storyHandler.CreateStoryHandler)
			r.Patch("/stories/{slug}", storyHandler.UpdateStoryHandler)
			r.Delete("/stories/{slug}", storyHandler.DeleteStoryHandler)

			r.Post("/events", eventsHandler.CreateEventHandler)
			r.Patch("/events/{slug}", eventsHandler.UpdateEventHandler)
			r.Delete("/events/{slug}", eventsHandler.DeleteEventHandler)

			r.Post("/uploads/presign", uploadsHandler.PresignUploadHandler)
			r.Post("/screenshots", screenshotsHandler.CreateScreenshotHandler)
			r.Patch("/screenshots/{id}", screenshotsHandler.UpdateScreenshotHandler)
			r.Delete("/screenshots/{id}", screenshotsHandler.DeleteScreenshotHandler)
		})

		// Admin member, player-link, and application queue routes
		r.Group(func(r chi.Router) {
			r.Use(auth.NoStore)
			r.Use(sessionManager.OptionalAuth)
			r.Use(auth.RequireRole(auth.RoleAdmin))

			r.Get("/admin/members", adminHandler.ListMembersHandler)
			r.Post("/admin/members", adminHandler.CreateMemberHandler)
			r.Patch("/admin/members/{userId}", adminHandler.UpdateMemberHandler)
			r.Get("/admin/applications", applicationsHandler.ListAdminApplicationsHandler)
			r.Post("/admin/applications/{applicationId}/approve", applicationsHandler.ApproveApplicationHandler)
			r.Post("/admin/applications/{applicationId}/deny", applicationsHandler.DenyApplicationHandler)
		})
	})

	// Bearer-authenticated internal endpoints for the Discord bot (served over HTTPS,
	// mounted outside /api/v1 so browser Origin/cookie CSRF middleware does not apply).
	r.Route("/internal/v1", func(r chi.Router) {
		r.Use(auth.NoStore)
		r.Use(auth.RequireInternalToken(deps.internalAPIToken))

		r.Get("/notifications/pending", internalHandler.ListPendingNotificationsHandler)
		r.Post("/notifications/{id}/delivered", internalHandler.MarkNotificationDeliveredHandler)
		r.Get("/users/by-discord/{discordId}", internalHandler.GetUserByDiscordIDHandler)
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

	if !cfg.DiscordOAuthEnabled() {
		logger.Warn("Discord OAuth is not configured; login endpoints will return 503 until DISCORD_CLIENT_ID, DISCORD_CLIENT_SECRET, and DISCORD_REDIRECT_URI are set")
	}
	if !cfg.R2Enabled() {
		logger.Warn("Cloudflare R2 storage is not configured; image upload endpoints will return 503 until R2_ENDPOINT, R2_BUCKET, R2_ACCESS_KEY_ID, R2_SECRET_ACCESS_KEY, and R2_PUBLIC_BASE_URL are set")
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
	discordClient := auth.NewDiscordClient(cfg.DiscordClientID, cfg.DiscordClientSecret, cfg.DiscordRedirectURI, cfg.DiscordAPIBaseURL)
	mojangClient := mojang.NewClient(cfg.MojangAPIBaseURL)
	r2Store := storage.NewR2Client(storage.R2Config{
		Endpoint:        cfg.R2Endpoint,
		Bucket:          cfg.R2Bucket,
		AccessKeyID:     cfg.R2AccessKeyID,
		SecretAccessKey: cfg.R2SecretAccessKey,
		PublicBaseURL:   cfg.R2PublicBaseURL,
	})

	router := newRouter(routerDeps{
		logger:           logger,
		allowedOrigin:    cfg.CORSAllowedOrigin,
		webBaseURL:       cfg.WebBaseURL,
		cache:            cache,
		address:          address,
		dbQueries:        dbQueries,
		txStarter:        pool,
		ping:             pool.Ping,
		discordClient:    discordClient,
		mojangClient:     mojangClient,
		adminDiscordIDs:  cfg.AdminDiscordIDs,
		sessionTTL:       cfg.SessionTTL,
		cookieSecure:     cfg.CookieSecure,
		oauthSecret:      cfg.DiscordClientSecret,
		internalAPIToken: cfg.InternalAPIToken,
		store:            r2Store,
	})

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

	handlers.StartPendingUploadSweeper(signalCtx, dbQueries, r2Store, logger, 15*time.Minute)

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
