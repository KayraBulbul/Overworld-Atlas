package middleware

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/KayraBulbul/Overworld-Atlas/api/internal/respond"
	"golang.org/x/time/rate"
)

const (
	rateLimiterEntryTTL   = 3 * time.Minute
	rateLimiterMaxEntries = 10_000
	rateLimiterSweepEvery = time.Minute
)

type visitorLimiter struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

type rateLimiterStore struct {
	mu        sync.Mutex
	visitors  map[string]*visitorLimiter
	lastSweep time.Time
	limit     rate.Limit
	burst     int
	now       func() time.Time
}

func newRateLimiterStore(reqPerSec float64, burst int) *rateLimiterStore {
	return &rateLimiterStore{
		visitors:  make(map[string]*visitorLimiter),
		lastSweep: time.Now(),
		limit:     rate.Limit(reqPerSec),
		burst:     burst,
		now:       time.Now,
	}
}

func (s *rateLimiterStore) allow(key string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.now()
	if now.Sub(s.lastSweep) >= rateLimiterSweepEvery || len(s.visitors) >= rateLimiterMaxEntries {
		for k, v := range s.visitors {
			if now.Sub(v.lastSeen) > rateLimiterEntryTTL {
				delete(s.visitors, k)
			}
		}
		// If still at cap under extreme IP flood, drop oldest batch by clearing.
		if len(s.visitors) >= rateLimiterMaxEntries {
			clear(s.visitors)
		}
		s.lastSweep = now
	}

	entry, ok := s.visitors[key]
	if !ok {
		entry = &visitorLimiter{limiter: rate.NewLimiter(s.limit, s.burst)}
		s.visitors[key] = entry
	}
	entry.lastSeen = now
	return entry.limiter.Allow()
}

func isTrustedProxyAddr(remoteAddr string) bool {
	host := remoteAddr
	if h, _, err := net.SplitHostPort(remoteAddr); err == nil {
		host = h
	}
	addr, err := netip.ParseAddr(strings.TrimSpace(host))
	if err != nil {
		return false
	}
	addr = addr.Unmap()
	return addr.IsLoopback() || addr.IsPrivate()
}

// clientIP resolves the visitor IP, trusting CF-Connecting-IP (then X-Forwarded-For)
// only when the TCP peer is a loopback or private proxy address (Caddy / cloudflared).
func clientIP(r *http.Request) string {
	remoteHost := r.RemoteAddr
	if h, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		remoteHost = h
	}

	if isTrustedProxyAddr(r.RemoteAddr) {
		if cfIP := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); cfIP != "" {
			if addr, err := netip.ParseAddr(cfIP); err == nil {
				return addr.Unmap().String()
			}
		}
		if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
			first, _, _ := strings.Cut(xff, ",")
			if addr, err := netip.ParseAddr(strings.TrimSpace(first)); err == nil {
				return addr.Unmap().String()
			}
		}
	}

	if addr, err := netip.ParseAddr(strings.TrimSpace(remoteHost)); err == nil {
		return addr.Unmap().String()
	}
	return remoteHost
}

// RateLimit enforces a per-IP token bucket rate limit while exempting health probes.
func RateLimit(reqPerSec float64, burst int) func(http.Handler) http.Handler {
	store := newRateLimiterStore(reqPerSec, burst)

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/api/v1/health" || r.URL.Path == "/api/v1/ready" {
				next.ServeHTTP(w, r)
				return
			}

			if !store.allow(clientIP(r)) {
				w.Header().Set("Retry-After", "1")
				respond.WithError(w, http.StatusTooManyRequests, "rate_limited", "too many requests, please try again shortly")
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}
