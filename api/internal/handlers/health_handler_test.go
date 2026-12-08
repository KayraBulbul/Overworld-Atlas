package handlers

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestReadyHandler(t *testing.T) {
	t.Run("returns 200 when ping succeeds", func(t *testing.T) {
		h := ReadyHandler(func(ctx context.Context) error {
			if _, ok := ctx.Deadline(); !ok {
				t.Error("expected bounded deadline on ping context")
			}
			return nil
		})

		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/ready", nil))

		if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"status":"ready"}` {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("returns 503 when ping fails or is nil", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			ping func(context.Context) error
		}{
			{"nil ping", nil},
			{"ping error", func(context.Context) error { return errors.New("db down") }},
		} {
			t.Run(tc.name, func(t *testing.T) {
				rec := httptest.NewRecorder()
				ReadyHandler(tc.ping).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/ready", nil))

				if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), `"database_unavailable"`) {
					t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
				}
			})
		}
	})
}
