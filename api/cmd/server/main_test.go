package main

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	database "github.com/KayraBulbul/Overworld-Atlas/api/internal/database/generated"
	"github.com/KayraBulbul/Overworld-Atlas/api/internal/minecraft"
	"github.com/jackc/pgx/v5"
	"github.com/pashagolub/pgxmock/v4"
)

const testAllowedOrigin = "http://localhost:5173"

func newTestRouter(
	t *testing.T,
	query func(context.Context, string) minecraft.Status,
	dbQueries *database.Queries,
) http.Handler {
	t.Helper()
	if query == nil {
		query = func(context.Context, string) minecraft.Status { return minecraft.Status{} }
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	cache := minecraft.NewCache(time.Minute, query)
	return newRouter(routerDeps{
		logger:        logger,
		allowedOrigin: testAllowedOrigin,
		webBaseURL:    testAllowedOrigin,
		cache:         cache,
		address:       "localhost:25565",
		dbQueries:     dbQueries,
		ping:          func(context.Context) error { return nil },
	})
}

func TestHealthRouteAndCORS(t *testing.T) {
	router := newTestRouter(t, nil, nil)

	t.Run("health response", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
		}
		if strings.TrimSpace(rec.Body.String()) != `{"status":"ok"}` {
			t.Fatalf("body = %q, want ok JSON", rec.Body.String())
		}
		if got := rec.Header().Get("Content-Type"); got != "application/json" {
			t.Fatalf("Content-Type = %q, want application/json", got)
		}
	})

	t.Run("ready response", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/ready", nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"status":"ready"}` {
			t.Fatalf("status=%d body=%q", rec.Code, rec.Body.String())
		}
	})

	t.Run("allows configured origin with credentials", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
		req.Header.Set("Origin", testAllowedOrigin)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if got := rec.Header().Get("Access-Control-Allow-Origin"); got != testAllowedOrigin {
			t.Fatalf("Access-Control-Allow-Origin = %q, want %q", got, testAllowedOrigin)
		}
		if got := rec.Header().Get("Access-Control-Allow-Credentials"); got != "true" {
			t.Fatalf("Access-Control-Allow-Credentials = %q, want true", got)
		}
	})

	t.Run("allows preflight request for mutations", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodOptions, "/api/v1/stories", nil)
		req.Header.Set("Origin", testAllowedOrigin)
		req.Header.Set("Access-Control-Request-Method", http.MethodPost)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
		}
		if !strings.Contains(rec.Header().Get("Access-Control-Allow-Methods"), http.MethodPost) {
			t.Fatalf("Access-Control-Allow-Methods = %q, want POST", rec.Header().Get("Access-Control-Allow-Methods"))
		}
	})

	t.Run("blocks unconfigured origin", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
		req.Header.Set("Origin", "http://not-allowed.example")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
			t.Fatalf("Access-Control-Allow-Origin = %q, want empty", got)
		}
	})

	t.Run("blocks cross-origin mutation across all mutation groups and enforces no-store", func(t *testing.T) {
		mutations := []struct {
			method string
			path   string
		}{
			{http.MethodPost, "/api/v1/auth/logout"},
			{http.MethodPost, "/api/v1/applications/start"},
			{http.MethodPost, "/api/v1/applications"},
			{http.MethodPost, "/api/v1/account/applications/00000000-0000-0000-0000-000000000001/withdraw"},
			{http.MethodPatch, "/api/v1/account/preferences"},
			{http.MethodPost, "/api/v1/account/minecraft"},
			{http.MethodDelete, "/api/v1/account/minecraft"},
			{http.MethodPost, "/api/v1/stories"},
			{http.MethodPatch, "/api/v1/stories/test"},
			{http.MethodDelete, "/api/v1/stories/test"},
			{http.MethodPost, "/api/v1/events"},
			{http.MethodPost, "/api/v1/admin/members"},
			{http.MethodPatch, "/api/v1/admin/members/00000000-0000-0000-0000-000000000001"},
			{http.MethodPost, "/api/v1/admin/applications/00000000-0000-0000-0000-000000000001/approve"},
			{http.MethodPost, "/api/v1/admin/applications/00000000-0000-0000-0000-000000000001/deny"},
		}
		for _, tc := range mutations {
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(`{}`))
			req.Header.Set("Origin", "https://bios.wemissher.com")
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != http.StatusForbidden {
				t.Fatalf("%s %s mismatched origin status = %d, want 403", tc.method, tc.path, rec.Code)
			}
		}

		req := httptest.NewRequest(http.MethodPost, "/api/v1/stories", strings.NewReader(`{}`))
		req.Header.Set("Origin", testAllowedOrigin)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("unauthenticated POST status = %d, want 401", rec.Code)
		}

		req = httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
		rec = httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"user":null}` {
			t.Fatalf("auth/me guest status=%d body=%s", rec.Code, rec.Body.String())
		}
		if rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("auth/me Cache-Control = %q, want no-store", rec.Header().Get("Cache-Control"))
		}
	})
}

func TestServerStatusRoute(t *testing.T) {
	online := 0
	maxPlayers := 20
	sampleAvail := false
	version := "1.21"
	protocol := 767

	router := newTestRouter(t, func(context.Context, string) minecraft.Status {
		return minecraft.Status{
			State:                 minecraft.StateOnline,
			OnlinePlayers:         &online,
			MaxPlayers:            &maxPlayers,
			PlayerSampleAvailable: &sampleAvail,
			Players:               []minecraft.Player{},
			Version:               &version,
			ProtocolVersion:       &protocol,
			CheckedAt:             time.Now().UTC(),
		}
	}, nil)

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/server/status", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
}

func TestPublicRoutesWirePathParamsAndCORS(t *testing.T) {
	db, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("create pgx mock: %v", err)
	}
	defer func() {
		if err := db.ExpectationsWereMet(); err != nil {
			t.Errorf("unmet database expectations: %v", err)
		}
	}()

	router := newTestRouter(t, nil, database.New(db))

	routes := []struct {
		name     string
		path     string
		sqlMatch string
		arg      string
	}{
		{"player by username", "/api/v1/players/MagicGN", "GetPlayerByUsername", "MagicGN"},
		{"story by slug", "/api/v1/stories/missing-story", "GetStoryBySlugAnyStatus", "missing-story"},
		{"event by slug", "/api/v1/events/missing-event", "GetEventBySlugAnyStatus", "missing-event"},
	}

	for _, tc := range routes {
		t.Run(tc.name, func(t *testing.T) {
			db.ExpectQuery(tc.sqlMatch).WithArgs(tc.arg).WillReturnError(pgx.ErrNoRows)

			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			req.Header.Set("Origin", testAllowedOrigin)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			if rec.Code != http.StatusNotFound {
				t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
			}
			if got := rec.Header().Get("Access-Control-Allow-Origin"); got != testAllowedOrigin {
				t.Errorf("Access-Control-Allow-Origin = %q, want %q", got, testAllowedOrigin)
			}
		})
	}
}
