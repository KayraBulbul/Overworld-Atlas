package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	database "github.com/KayraBulbul/Overworld-Atlas/api/internal/database/generated"
	"github.com/KayraBulbul/Overworld-Atlas/api/internal/respond"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

const (
	RoleApplicant = "applicant"
	RoleMember    = "member"
	RoleAdmin     = "admin"

	sessionCookieNameInsecure = "oa_session"
	sessionCookieNameSecure   = "__Host-oa_session"
	oauthCookieNameInsecure   = "oa_oauth"
	oauthCookieNameSecure     = "__Host-oa_oauth"

	sessionTouchInterval = time.Hour
)

type contextKey struct{}

// SessionUser represents the authenticated user loaded from a verified PostgreSQL session.
type SessionUser struct {
	SessionID         pgtype.UUID
	UserID            pgtype.UUID
	DiscordID         string
	DiscordUsername   string
	DiscordGlobalName *string
	DiscordAvatar     *string
	Role              string
	PlayerID          pgtype.UUID
	MinecraftID       pgtype.UUID
	MinecraftUsername string
	ThemePreference   *string
}

func (u *SessionUser) HasLinkedPlayer() bool {
	return u != nil && u.PlayerID.Valid && u.MinecraftID.Valid && u.MinecraftUsername != ""
}

func (u *SessionUser) CanAuthor() bool {
	if u == nil {
		return false
	}
	return (u.Role == RoleMember || u.Role == RoleAdmin) && u.HasLinkedPlayer()
}

func (u *SessionUser) CanManageOwner(ownerPlayerID pgtype.UUID) bool {
	if u == nil {
		return false
	}
	if u.Role == RoleAdmin {
		return true
	}
	return u.Role == RoleMember && u.PlayerID.Valid && ownerPlayerID.Valid && u.PlayerID.Bytes == ownerPlayerID.Bytes
}

func WithUser(ctx context.Context, user *SessionUser) context.Context {
	return context.WithValue(ctx, contextKey{}, user)
}

func UserFromContext(ctx context.Context) (*SessionUser, bool) {
	user, ok := ctx.Value(contextKey{}).(*SessionUser)
	return user, ok && user != nil
}

// SessionStore abstracts database operations needed by session middleware.
type SessionStore interface {
	GetSessionWithUserByTokenHash(ctx context.Context, arg database.GetSessionWithUserByTokenHashParams) (database.GetSessionWithUserByTokenHashRow, error)
	TouchSession(ctx context.Context, arg database.TouchSessionParams) error
}

// SessionManager handles cookie naming, token generation/hashing, and auth middleware.
type SessionManager struct {
	store           SessionStore
	logger          *slog.Logger
	ttl             time.Duration
	secure          bool
	oauthSigningKey []byte
	now             func() time.Time
}

func NewSessionManager(store SessionStore, logger *slog.Logger, ttl time.Duration, secure bool) *SessionManager {
	if logger == nil {
		logger = slog.Default()
	}
	fallbackKey := make([]byte, 32)
	_, _ = rand.Read(fallbackKey)
	return &SessionManager{
		store:           store,
		logger:          logger,
		ttl:             ttl,
		secure:          secure,
		oauthSigningKey: fallbackKey,
		now:             func() time.Time { return time.Now().UTC() },
	}
}

// SetOAuthSigningSecret derives a stable HMAC-SHA256 signing key for OAuth state cookies
// from a server-only secret (such as DISCORD_CLIENT_SECRET).
func (m *SessionManager) SetOAuthSigningSecret(secret string) {
	trimmed := strings.TrimSpace(secret)
	if trimmed == "" {
		return
	}
	sum := sha256.Sum256([]byte("oa-oauth-cookie-v1:" + trimmed))
	key := make([]byte, len(sum))
	copy(key, sum[:])
	m.oauthSigningKey = key
}

// SignOAuthPayload encodes raw payload bytes and appends an HMAC-SHA256 signature.
func (m *SessionManager) SignOAuthPayload(payload []byte) string {
	encoded := base64.RawURLEncoding.EncodeToString(payload)
	mac := hmac.New(sha256.New, m.oauthSigningKey)
	_, _ = mac.Write([]byte(encoded))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return encoded + "." + sig
}

// VerifyOAuthPayload verifies the HMAC-SHA256 signature and decodes the payload bytes.
func (m *SessionManager) VerifyOAuthPayload(cookieValue string) ([]byte, bool) {
	encoded, sigB64, ok := strings.Cut(strings.TrimSpace(cookieValue), ".")
	if !ok || encoded == "" || sigB64 == "" {
		return nil, false
	}
	providedSig, err := base64.RawURLEncoding.DecodeString(sigB64)
	if err != nil {
		return nil, false
	}
	mac := hmac.New(sha256.New, m.oauthSigningKey)
	_, _ = mac.Write([]byte(encoded))
	expectedSig := mac.Sum(nil)
	if !hmac.Equal(providedSig, expectedSig) {
		return nil, false
	}
	payload, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return nil, false
	}
	return payload, true
}

func (m *SessionManager) SessionCookieName() string {
	if m.secure {
		return sessionCookieNameSecure
	}
	return sessionCookieNameInsecure
}

func (m *SessionManager) OAuthCookieName() string {
	if m.secure {
		return oauthCookieNameSecure
	}
	return oauthCookieNameInsecure
}

func (m *SessionManager) TTL() time.Duration {
	return m.ttl
}

// GenerateToken returns a cryptographically random URL-safe opaque token and its SHA-256 hex digest.
func GenerateToken() (raw string, hash string, err error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", "", err
	}
	raw = base64.RawURLEncoding.EncodeToString(buf)
	return raw, HashToken(raw), nil
}

// HashToken returns the lowercase SHA-256 hex digest of a raw session token.
func HashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// SetSessionCookie writes a host-only (no Domain attribute), HttpOnly, SameSite=Lax cookie.
func (m *SessionManager) SetSessionCookie(w http.ResponseWriter, rawToken string, expiresAt time.Time) {
	maxAge := int(expiresAt.Sub(m.now()).Seconds())
	if maxAge < 0 {
		maxAge = 0
	}
	http.SetCookie(w, &http.Cookie{
		Name:     m.SessionCookieName(),
		Value:    rawToken,
		Path:     "/",
		Expires:  expiresAt.UTC(),
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   m.secure,
		SameSite: http.SameSiteLaxMode,
	})
}

// ClearSessionCookie removes the host-only session cookie.
func (m *SessionManager) ClearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     m.SessionCookieName(),
		Value:    "",
		Path:     "/",
		Expires:  time.Unix(0, 0).UTC(),
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   m.secure,
		SameSite: http.SameSiteLaxMode,
	})
}

// SetOAuthCookie stores a short-lived host-only OAuth state/PKCE payload cookie.
func (m *SessionManager) SetOAuthCookie(w http.ResponseWriter, value string, maxAge time.Duration) {
	expiresAt := m.now().Add(maxAge)
	http.SetCookie(w, &http.Cookie{
		Name:     m.OAuthCookieName(),
		Value:    value,
		Path:     "/",
		Expires:  expiresAt.UTC(),
		MaxAge:   int(maxAge.Seconds()),
		HttpOnly: true,
		Secure:   m.secure,
		SameSite: http.SameSiteLaxMode,
	})
}

// ClearOAuthCookie removes the short-lived OAuth state cookie.
func (m *SessionManager) ClearOAuthCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     m.OAuthCookieName(),
		Value:    "",
		Path:     "/",
		Expires:  time.Unix(0, 0).UTC(),
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   m.secure,
		SameSite: http.SameSiteLaxMode,
	})
}

// ReadSessionToken reads the opaque session token from the request cookie if present.
func (m *SessionManager) ReadSessionToken(r *http.Request) (string, bool) {
	cookie, err := r.Cookie(m.SessionCookieName())
	if err != nil || strings.TrimSpace(cookie.Value) == "" {
		return "", false
	}
	return cookie.Value, true
}

// OptionalAuth loads the session user into the request context when a valid cookie is present.
// Invalid or expired cookies are cleared and the request proceeds unauthenticated.
func (m *SessionManager) OptionalAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rawToken, ok := m.ReadSessionToken(r)
		if !ok {
			next.ServeHTTP(w, r)
			return
		}

		now := m.now().UTC()
		row, err := m.store.GetSessionWithUserByTokenHash(r.Context(), database.GetSessionWithUserByTokenHashParams{
			TokenHash: HashToken(rawToken),
			ExpiresAt: pgtype.Timestamptz{Time: now, Valid: true},
		})
		if errors.Is(err, pgx.ErrNoRows) {
			m.ClearSessionCookie(w)
			next.ServeHTTP(w, r)
			return
		}
		if err != nil {
			m.logger.Error("error loading session", "error", err)
			respond.WithError(w, http.StatusInternalServerError, "session_error", "Unable to verify session.")
			return
		}

		if !row.LastSeenAt.Valid || now.Sub(row.LastSeenAt.Time) >= sessionTouchInterval {
			nextExpiry := now.Add(m.ttl)
			if err := m.store.TouchSession(r.Context(), database.TouchSessionParams{
				SessionID:  row.SessionID,
				ExpiresAt:  pgtype.Timestamptz{Time: nextExpiry, Valid: true},
				LastSeenAt: pgtype.Timestamptz{Time: now, Valid: true},
			}); err != nil {
				m.logger.Warn("failed to extend session expiry", "error", err)
			} else {
				m.SetSessionCookie(w, rawToken, nextExpiry)
			}
		}

		user := &SessionUser{
			SessionID:       row.SessionID,
			UserID:          row.UserID,
			DiscordID:       row.DiscordID,
			DiscordUsername: row.DiscordUsername,
			Role:            row.Role,
			PlayerID:        row.PlayerID,
			MinecraftID:     row.MinecraftID,
		}
		if row.DiscordGlobalName.Valid {
			v := row.DiscordGlobalName.String
			user.DiscordGlobalName = &v
		}
		if row.DiscordAvatar.Valid {
			v := row.DiscordAvatar.String
			user.DiscordAvatar = &v
		}
		if row.PlayerUsername.Valid {
			user.MinecraftUsername = row.PlayerUsername.String
		}
		if row.ThemePreference.Valid {
			v := row.ThemePreference.String
			user.ThemePreference = &v
		}

		next.ServeHTTP(w, r.WithContext(WithUser(r.Context(), user)))
	})
}

// RequireAuth rejects unauthenticated requests with 401.
func RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := UserFromContext(r.Context()); !ok {
			respond.WithError(w, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// RequireRole rejects requests whose authenticated user does not hold one of the allowed roles.
func RequireRole(roles ...string) func(http.Handler) http.Handler {
	allowed := make(map[string]struct{}, len(roles))
	for _, role := range roles {
		allowed[role] = struct{}{}
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			user, ok := UserFromContext(r.Context())
			if !ok {
				respond.WithError(w, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
				return
			}
			if _, permitted := allowed[user.Role]; !permitted {
				respond.WithError(w, http.StatusForbidden, "forbidden", "You do not have permission to perform this action.")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RequireOrigin enforces that all state-changing requests carry an Origin header matching allowedOrigin.
func RequireOrigin(allowedOrigin string) func(http.Handler) http.Handler {
	expected := strings.TrimRight(strings.TrimSpace(allowedOrigin), "/")
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.Method {
			case http.MethodGet, http.MethodHead, http.MethodOptions:
				next.ServeHTTP(w, r)
				return
			}
			origin := strings.TrimRight(strings.TrimSpace(r.Header.Get("Origin")), "/")
			if origin == "" || origin != expected {
				respond.WithError(w, http.StatusForbidden, "csrf_origin_mismatch", "Request origin is not allowed.")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// NoStore adds Cache-Control: no-store to sensitive auth/account/admin endpoints.
func NoStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}
