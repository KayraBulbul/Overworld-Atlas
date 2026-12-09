package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRequireInternalToken(t *testing.T) {
	okHandler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	t.Run("returns 503 when disabled", func(t *testing.T) {
		h := RequireInternalToken("")(okHandler)
		req := httptest.NewRequest(http.MethodGet, "/internal/v1/notifications/pending", nil)
		req.Header.Set("Authorization", "Bearer some-secret-token-1234")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusServiceUnavailable)
		}
	})

	t.Run("rejects missing or invalid bearer tokens", func(t *testing.T) {
		h := RequireInternalToken("super-secret-internal-token")(okHandler)
		cases := []string{
			"",
			"Basic dXNlcjpwYXNz",
			"Bearer ",
			"Bearer wrong-token",
			"super-secret-internal-token",
		}
		for _, header := range cases {
			req := httptest.NewRequest(http.MethodGet, "/internal/v1/notifications/pending", nil)
			if header != "" {
				req.Header.Set("Authorization", header)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("header=%q status = %d, want %d", header, rec.Code, http.StatusUnauthorized)
			}
			if got := rec.Header().Get("WWW-Authenticate"); got != "Bearer" {
				t.Fatalf("header=%q WWW-Authenticate = %q, want Bearer", header, got)
			}
		}
	})

	t.Run("accepts matching bearer token", func(t *testing.T) {
		h := RequireInternalToken("super-secret-internal-token")(okHandler)
		for _, header := range []string{
			"Bearer super-secret-internal-token",
			"bearer super-secret-internal-token",
		} {
			req := httptest.NewRequest(http.MethodGet, "/internal/v1/notifications/pending", nil)
			req.Header.Set("Authorization", header)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("header=%q status = %d, want %d", header, rec.Code, http.StatusOK)
			}
		}
	})
}
