package auth

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	database "github.com/KayraBulbul/Overworld-Atlas/api/internal/database/generated"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func TestUUIDHelpers(t *testing.T) {
	id, err := NewUUID()
	if err != nil {
		t.Fatalf("NewUUID() error = %v", err)
	}
	formatted := FormatUUID(id)
	if len(formatted) != 36 {
		t.Fatalf("FormatUUID() = %q, want 36 chars", formatted)
	}
	parsed, err := ParseUUID(formatted)
	if err != nil || parsed.Bytes != id.Bytes {
		t.Fatalf("ParseUUID(formatted) = %v, %v", parsed, err)
	}
	compact, err := ParseUUID(strings.ReplaceAll(formatted, "-", ""))
	if err != nil || compact.Bytes != id.Bytes {
		t.Fatalf("ParseUUID(compact) = %v, %v", compact, err)
	}
	if _, err := ParseUUID("not-a-uuid"); err == nil {
		t.Fatalf("ParseUUID(invalid) = nil, want error")
	}
}

type stubSessionStore struct {
	row        database.GetSessionWithUserByTokenHashRow
	err        error
	touchCalls int
}

func (s *stubSessionStore) GetSessionWithUserByTokenHash(_ context.Context, _ database.GetSessionWithUserByTokenHashParams) (database.GetSessionWithUserByTokenHashRow, error) {
	return s.row, s.err
}

func (s *stubSessionStore) TouchSession(_ context.Context, _ database.TouchSessionParams) error {
	s.touchCalls++
	return nil
}

func TestSessionCookieHostOnlyAndMiddleware(t *testing.T) {
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	userID, _ := NewUUID()
	sessionID, _ := NewUUID()
	playerID, _ := NewUUID()
	mcID, _ := NewUUID()

	store := &stubSessionStore{
		row: database.GetSessionWithUserByTokenHashRow{
			SessionID:       sessionID,
			ExpiresAt:       pgtype.Timestamptz{Time: now.Add(24 * time.Hour), Valid: true},
			LastSeenAt:      pgtype.Timestamptz{Time: now.Add(-2 * time.Hour), Valid: true},
			UserID:          userID,
			DiscordID:       "123456789012345678",
			DiscordUsername: "spizl",
			Role:            RoleAdmin,
			PlayerID:        playerID,
			MinecraftID:     mcID,
			PlayerUsername:  pgtype.Text{String: "Spizl", Valid: true},
		},
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	mgr := NewSessionManager(store, logger, 30*24*time.Hour, true)
	mgr.now = func() time.Time { return now }

	if mgr.SessionCookieName() != "__Host-oa_session" {
		t.Fatalf("SessionCookieName = %q, want __Host-oa_session", mgr.SessionCookieName())
	}

	var gotUser *SessionUser
	handler := mgr.OptionalAuth(RequireRole(RoleAdmin)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUser, _ = UserFromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	})))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/members", nil)
	req.AddCookie(&http.Cookie{Name: mgr.SessionCookieName(), Value: "raw-session-token"})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if gotUser == nil || gotUser.DiscordID != "123456789012345678" || !gotUser.CanAuthor() {
		t.Fatalf("unexpected user: %+v", gotUser)
	}
	if store.touchCalls != 1 {
		t.Fatalf("touchCalls = %d, want 1", store.touchCalls)
	}

	cookies := rec.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("expected sliding cookie refresh, got %d cookies", len(cookies))
	}
	c := cookies[0]
	if c.Domain != "" || !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode || c.Path != "/" {
		t.Fatalf("cookie security attributes violated: %+v", c)
	}

	// Expired / unknown session clears cookie and returns 401 behind RequireAuth.
	store.err = pgx.ErrNoRows
	req2 := httptest.NewRequest(http.MethodGet, "/api/v1/account", nil)
	req2.AddCookie(&http.Cookie{Name: mgr.SessionCookieName(), Value: "expired-token"})
	rec2 := httptest.NewRecorder()
	mgr.OptionalAuth(RequireAuth(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))).ServeHTTP(rec2, req2)

	if rec2.Code != http.StatusUnauthorized {
		t.Fatalf("expired session status = %d, want 401", rec2.Code)
	}
	if len(rec2.Result().Cookies()) != 1 || rec2.Result().Cookies()[0].MaxAge != -1 {
		t.Fatalf("expected cleared cookie on invalid session, got %+v", rec2.Result().Cookies())
	}
}

func TestRequireOrigin(t *testing.T) {
	mw := RequireOrigin("https://wemissher.com")
	okHandler := mw(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	// Safe GET without Origin passes.
	rec := httptest.NewRecorder()
	okHandler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/stories", nil))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("GET status = %d, want 204", rec.Code)
	}

	// POST from mismatched subdomain (e.g. bios.wemissher.com) is rejected.
	req := httptest.NewRequest(http.MethodPost, "/api/v1/stories", nil)
	req.Header.Set("Origin", "https://bios.wemissher.com")
	rec = httptest.NewRecorder()
	okHandler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("mismatched Origin POST status = %d, want 403", rec.Code)
	}

	// POST from allowed Origin passes.
	req = httptest.NewRequest(http.MethodPost, "/api/v1/stories", nil)
	req.Header.Set("Origin", "https://wemissher.com")
	rec = httptest.NewRecorder()
	okHandler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("matching Origin POST status = %d, want 204", rec.Code)
	}
}

func TestDiscordClientFlow(t *testing.T) {
	var seenVerifier string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v10/oauth2/token":
			if err := r.ParseForm(); err != nil {
				t.Fatalf("ParseForm: %v", err)
			}
			seenVerifier = r.FormValue("code_verifier")
			if r.FormValue("code") != "abc" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]string{
				"access_token": "discord-access-token",
				"token_type":   "Bearer",
			})
		case "/api/v10/users/@me":
			if r.Header.Get("Authorization") != "Bearer discord-access-token" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":          "123456789012345678",
				"username":    "spizl",
				"global_name": "Spizl",
				"avatar":      "a_hash",
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := NewDiscordClient("client-id", "client-secret", "https://api.wemissher.com/api/v1/auth/discord/callback", srv.URL)
	verifier, challenge, err := GeneratePKCE()
	if err != nil {
		t.Fatalf("GeneratePKCE: %v", err)
	}
	authURL := client.AuthorizeURL("state-123", challenge)
	parsed, err := url.Parse(authURL)
	if err != nil {
		t.Fatalf("parse authorize url: %v", err)
	}
	if parsed.Query().Get("scope") != "identify" || parsed.Query().Get("code_challenge_method") != "S256" {
		t.Fatalf("unexpected authorize url query: %s", parsed.RawQuery)
	}

	token, err := client.ExchangeCode(context.Background(), "abc", verifier)
	if err != nil || token != "discord-access-token" || seenVerifier != verifier {
		t.Fatalf("ExchangeCode() = %q, %v (seenVerifier=%q)", token, err, seenVerifier)
	}
	user, err := client.FetchCurrentUser(context.Background(), token)
	if err != nil || user.ID != "123456789012345678" || user.Username != "spizl" {
		t.Fatalf("FetchCurrentUser() = %+v, %v", user, err)
	}
}
