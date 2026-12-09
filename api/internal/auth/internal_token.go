package auth

import (
	"crypto/sha256"
	"crypto/subtle"
	"net/http"
	"strings"

	"github.com/KayraBulbul/Overworld-Atlas/api/internal/respond"
)

// RequireInternalToken guards /internal/v1 routes with a constant-time Bearer token check.
// When expectedToken is empty, the middleware returns 503 Service Unavailable.
func RequireInternalToken(expectedToken string) func(http.Handler) http.Handler {
	trimmedExpected := strings.TrimSpace(expectedToken)
	var expectedHash [sha256.Size]byte
	if trimmedExpected != "" {
		expectedHash = sha256.Sum256([]byte(trimmedExpected))
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if trimmedExpected == "" {
				respond.WithError(
					w,
					http.StatusServiceUnavailable,
					"internal_api_disabled",
					"Internal API is not configured on this server.",
				)
				return
			}

			authHeader := strings.TrimSpace(r.Header.Get("Authorization"))
			scheme, provided, found := strings.Cut(authHeader, " ")
			provided = strings.TrimSpace(provided)
			if !found || !strings.EqualFold(scheme, "Bearer") || provided == "" {
				w.Header().Set("WWW-Authenticate", "Bearer")
				respond.WithError(w, http.StatusUnauthorized, "unauthorized", "Valid bearer token is required.")
				return
			}

			providedHash := sha256.Sum256([]byte(provided))
			if subtle.ConstantTimeCompare(expectedHash[:], providedHash[:]) != 1 {
				w.Header().Set("WWW-Authenticate", "Bearer")
				respond.WithError(w, http.StatusUnauthorized, "unauthorized", "Valid bearer token is required.")
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}
