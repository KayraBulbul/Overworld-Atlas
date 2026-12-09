package main

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	database "github.com/KayraBulbul/Overworld-Atlas/api/internal/database/generated"
	"github.com/KayraBulbul/Overworld-Atlas/api/internal/minecraft"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/pashagolub/pgxmock/v4"
)

func TestInternalRoutesAuthAndOriginBypass(t *testing.T) {
	pool, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("create pgxmock pool: %v", err)
	}
	defer pool.Close()

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	cache := minecraft.NewCache(time.Minute, func(context.Context, string) minecraft.Status { return minecraft.Status{} })
	queries := database.New(pool)

	t.Run("returns 503 when INTERNAL_API_TOKEN is empty", func(t *testing.T) {
		router := newRouter(routerDeps{
			logger:        logger,
			allowedOrigin: testAllowedOrigin,
			webBaseURL:    testAllowedOrigin,
			cache:         cache,
			address:       "localhost:25565",
			dbQueries:     queries,
			ping:          func(context.Context) error { return nil },
		})

		req := httptest.NewRequest(http.MethodGet, "/internal/v1/notifications/pending", nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("status = %d, want 503", rec.Code)
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-store" {
			t.Fatalf("Cache-Control = %q, want no-store", got)
		}
	})

	t.Run("accepts bearer-authenticated POST without Origin header", func(t *testing.T) {
		token := "0123456789abcdef0123456789abcdef"
		router := newRouter(routerDeps{
			logger:           logger,
			allowedOrigin:    testAllowedOrigin,
			webBaseURL:       testAllowedOrigin,
			cache:            cache,
			address:          "localhost:25565",
			dbQueries:        queries,
			ping:             func(context.Context) error { return nil },
			internalAPIToken: token,
		})

		// Unauthenticated POST returns 401 (not 403 csrf_origin_mismatch)
		unauthReq := httptest.NewRequest(http.MethodPost, "/internal/v1/notifications/33333333-3333-4333-8333-333333333333/delivered", nil)
		unauthRec := httptest.NewRecorder()
		router.ServeHTTP(unauthRec, unauthReq)
		if unauthRec.Code != http.StatusUnauthorized {
			t.Fatalf("unauth status = %d, want 401", unauthRec.Code)
		}

		var id pgtype.UUID
		if err := id.Scan("33333333-3333-4333-8333-333333333333"); err != nil {
			t.Fatalf("scan uuid: %v", err)
		}
		pool.ExpectQuery("UPDATE bot_notifications").
			WithArgs(id, pgxmock.AnyArg()).
			WillReturnRows(pgxmock.NewRows([]string{"notification_id"}).AddRow(id))

		// Authenticated POST without Origin succeeds
		req := httptest.NewRequest(http.MethodPost, "/internal/v1/notifications/33333333-3333-4333-8333-333333333333/delivered", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-store" {
			t.Fatalf("Cache-Control = %q, want no-store", got)
		}
		if err := pool.ExpectationsWereMet(); err != nil {
			t.Fatalf("unmet expectations: %v", err)
		}
	})
}
