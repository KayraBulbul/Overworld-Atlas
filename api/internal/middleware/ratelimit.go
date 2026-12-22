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
	rateLimiterEntryTTL   = 30 * time.Second
	rateLimiterMaxEntries = 10_000
	rateLimiterSweepEvery = 30 * time.Second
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

// sweep drops visitors idle for longer than rateLimiterEntryTTL. Callers hold s.mu.
func (s *rateLimiterStore) sweep(now time.Time) {
	for k, v := range s.visitors {
		if now.Sub(v.lastSeen) > rateLimiterEntryTTL {
			delete(s.visitors, k)
		}
	}
	s.lastSweep = now
}

func (s *rateLimiterStore) allow(key string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.now()
	if now.Sub(s.lastSweep) >= rateLimiterSweepEvery {
		s.sweep(now)
	}

	entry, ok := s.visitors[key]
	if !ok {
		if len(s.visitors) >= rateLimiterMaxEntries {
			// Rate-limit overflow rescans to once per second so a flood doesn't rescan under lock on every packet.
			if now.Sub(s.lastSweep) >= time.Second {
				s.sweep(now)
			}
			if len(s.visitors) >= rateLimiterMaxEntries {
				return false
			}
		}
		entry = &visitorLimiter{limiter: rate.NewLimiter(s.limit, s.burst)}
		s.visitors[key] = entry
	}
	entry.lastSeen = now
	return entry.limiter.Allow()
}

func parseRemoteAddr(remoteAddr string) (netip.Addr, bool) {
	host := remoteAddr
	if h, _, err := net.SplitHostPort(remoteAddr); err == nil {
		host = h
	}
	addr, err := netip.ParseAddr(strings.TrimSpace(host))
	if err != nil {
		return netip.Addr{}, false
	}
	return addr.Unmap(), true
}

func isLoopbackPeer(remoteAddr string) bool {
	addr, ok := parseRemoteAddr(remoteAddr)
	return ok && addr.IsLoopback()
}

func normalizeBucketKey(addr netip.Addr) string {
	addr = addr.Unmap()
	if addr.Is6() {
		return netip.PrefixFrom(addr, 64).Masked().String()
	}
	return addr.String()
}

// clientIPKey resolves a rate-limit key, trusting CF-Connecting-IP only when
// the TCP peer is a loopback or private proxy address (Caddy / cloudflared)
// and bucketing IPv6 addresses by /64 prefix.
func clientIPKey(r *http.Request) string {
	peer, ok := parseRemoteAddr(r.RemoteAddr)
	if ok && (peer.IsLoopback() || peer.IsPrivate()) {
		if cfIP := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); cfIP != "" {
			if addr, err := netip.ParseAddr(cfIP); err == nil {
				return normalizeBucketKey(addr)
			}
		}
	}

	if ok {
		return normalizeBucketKey(peer)
	}
	return r.RemoteAddr
}

// RateLimit enforces a per-IP (/64 for IPv6) token bucket rate limit while
// exempting local loopback health/readiness probes.
func RateLimit(reqPerSec float64, burst int) func(http.Handler) http.Handler {
	store := newRateLimiterStore(reqPerSec, burst)

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			isProbe := r.URL.Path == "/api/v1/health" || r.URL.Path == "/api/v1/ready"
			if isProbe && isLoopbackPeer(r.RemoteAddr) {
				next.ServeHTTP(w, r)
				return
			}

			if !store.allow(clientIPKey(r)) {
				w.Header().Set("Retry-After", "1")
				respond.WithError(w, http.StatusTooManyRequests, "rate_limited", "too many requests, please try again shortly")
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}
