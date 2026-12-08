package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRateLimitEnforcesBurstAndExemptsOnlyLoopbackProbes(t *testing.T) {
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

	// Third immediate request from same IP hits 429, including external /ready calls.
	for _, path := range []string{"/api/v1/stories", "/api/v1/ready"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.RemoteAddr = "198.51.100.10:12345"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" {
			t.Fatalf("%s status=%d retry-after=%q body=%s", path, rec.Code, rec.Header().Get("Retry-After"), rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), `"rate_limited"`) {
			t.Fatalf("expected structured rate_limited error, got %s", rec.Body.String())
		}
	}

	// Loopback health and ready probes remain exempt (Docker HEALTHCHECK).
	for _, path := range []string{"/api/v1/health", "/api/v1/ready"} {
		for i := 0; i < 5; i++ {
			probeReq := httptest.NewRequest(http.MethodGet, path, nil)
			probeReq.RemoteAddr = "127.0.0.1:54321"
			probeRec := httptest.NewRecorder()
			h.ServeHTTP(probeRec, probeReq)
			if probeRec.Code != http.StatusOK {
				t.Fatalf("loopback %s #%d status = %d, want 200", path, i+1, probeRec.Code)
			}
		}
	}
}

func TestClientIPKeyProxyTrustAndIPv6Masking(t *testing.T) {
	t.Run("uses CF-Connecting-IP behind private Docker/Caddy proxy", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/players", nil)
		req.RemoteAddr = "172.18.0.3:54321"
		req.Header.Set("CF-Connecting-IP", "203.0.113.42")
		if got := clientIPKey(req); got != "203.0.113.42" {
			t.Fatalf("clientIPKey = %q, want 203.0.113.42", got)
		}
	})

	t.Run("ignores spoofed CF-Connecting-IP from public peer", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/players", nil)
		req.RemoteAddr = "198.51.100.77:54321"
		req.Header.Set("CF-Connecting-IP", "203.0.113.99")
		if got := clientIPKey(req); got != "198.51.100.77" {
			t.Fatalf("clientIPKey = %q, want 198.51.100.77", got)
		}
	})

	t.Run("buckets IPv6 addresses in the same /64 prefix together", func(t *testing.T) {
		reqA := httptest.NewRequest(http.MethodGet, "/api/v1/players", nil)
		reqA.RemoteAddr = "172.18.0.3:54321"
		reqA.Header.Set("CF-Connecting-IP", "2001:db8:abcd:1234::1")

		reqB := httptest.NewRequest(http.MethodGet, "/api/v1/players", nil)
		reqB.RemoteAddr = "172.18.0.3:54321"
		reqB.Header.Set("CF-Connecting-IP", "2001:db8:abcd:1234:ffff::99")

		keyA, keyB := clientIPKey(reqA), clientIPKey(reqB)
		if keyA != "2001:db8:abcd:1234::/64" || keyA != keyB {
			t.Fatalf("keys = %q and %q, want both 2001:db8:abcd:1234::/64", keyA, keyB)
		}
	})
}
