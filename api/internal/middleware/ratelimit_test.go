package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRateLimitEnforcesBurstAndExemptsHealthProbes(t *testing.T) {
	okHandler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	h := RateLimit(1, 2)(okHandler)

	for i := 0; i < 2; i++ {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/stories", nil)
		req.RemoteAddr = "198.51.100.10:12345"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("request %d status = %d, want 200", i+1, rec.Code)
		}
	}

	// Third immediate request from same IP hits 429.
	req := httptest.NewRequest(http.MethodGet, "/api/v1/stories", nil)
	req.RemoteAddr = "198.51.100.10:12345"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" {
		t.Fatalf("status=%d retry-after=%q body=%s", rec.Code, rec.Header().Get("Retry-After"), rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"rate_limited"`) {
		t.Fatalf("expected structured rate_limited error, got %s", rec.Body.String())
	}

	// Health and ready probes remain exempt.
	for _, path := range []string{"/api/v1/health", "/api/v1/ready"} {
		probeReq := httptest.NewRequest(http.MethodGet, path, nil)
		probeReq.RemoteAddr = "198.51.100.10:12345"
		probeRec := httptest.NewRecorder()
		h.ServeHTTP(probeRec, probeReq)
		if probeRec.Code != http.StatusOK {
			t.Fatalf("%s status = %d, want 200", path, probeRec.Code)
		}
	}
}

func TestClientIPTrustsProxyHeadersOnlyFromPrivatePeers(t *testing.T) {
	t.Run("uses CF-Connecting-IP behind private Docker/Caddy proxy", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/players", nil)
		req.RemoteAddr = "172.18.0.3:54321"
		req.Header.Set("CF-Connecting-IP", "203.0.113.42")
		if got := clientIP(req); got != "203.0.113.42" {
			t.Fatalf("clientIP = %q, want 203.0.113.42", got)
		}
	})

	t.Run("ignores spoofed CF-Connecting-IP from public peer", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/players", nil)
		req.RemoteAddr = "198.51.100.77:54321"
		req.Header.Set("CF-Connecting-IP", "203.0.113.99")
		if got := clientIP(req); got != "198.51.100.77" {
			t.Fatalf("clientIP = %q, want 198.51.100.77", got)
		}
	})
}
