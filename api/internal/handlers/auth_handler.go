package handlers

import (
	"context"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/KayraBulbul/Overworld-Atlas/api/internal/auth"
	database "github.com/KayraBulbul/Overworld-Atlas/api/internal/database/generated"
	"github.com/KayraBulbul/Overworld-Atlas/api/internal/respond"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

const oauthStateTTL = 10 * time.Minute

type DiscordOAuthClient interface {
	Enabled() bool
	AuthorizeURL(state, codeChallenge string) string
	ExchangeCode(ctx context.Context, code, codeVerifier string) (string, error)
	FetchCurrentUser(ctx context.Context, accessToken string) (auth.DiscordUser, error)
}

type AuthHandler struct {
	queries         *database.Queries
	sessions        *auth.SessionManager
	discord         DiscordOAuthClient
	webBaseURL      string
	adminDiscordIDs map[string]struct{}
	logger          *slog.Logger
	now             func() time.Time
}

type oauthStateCookiePayload struct {
	State    string `json:"s"`
	Verifier string `json:"v"`
	Next     string `json:"n"`
}

func NewAuthHandler(
	queries *database.Queries,
	sessions *auth.SessionManager,
	discord DiscordOAuthClient,
	webBaseURL string,
	adminDiscordIDs map[string]struct{},
	logger *slog.Logger,
) *AuthHandler {
	admins := make(map[string]struct{}, len(adminDiscordIDs))
	for id := range adminDiscordIDs {
		admins[id] = struct{}{}
	}
	return &AuthHandler{
		queries:         queries,
		sessions:        sessions,
		discord:         discord,
		webBaseURL:      strings.TrimRight(webBaseURL, "/"),
		adminDiscordIDs: admins,
		logger:          logger,
		now:             func() time.Time { return time.Now().UTC() },
	}
}

func sanitizeNextPath(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || !strings.HasPrefix(trimmed, "/") || strings.HasPrefix(trimmed, "//") {
		return "/account"
	}
	if strings.ContainsAny(trimmed, "\r\n\\") {
		return "/account"
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Scheme != "" || parsed.Host != "" {
		return "/account"
	}
	return parsed.RequestURI()
}

func (h *AuthHandler) redirectAuthError(w http.ResponseWriter, r *http.Request, code string) {
	target := h.webBaseURL + "/?authError=" + url.QueryEscape(code)
	http.Redirect(w, r, target, http.StatusFound)
}

func (h *AuthHandler) DiscordLoginHandler(w http.ResponseWriter, r *http.Request) {
	if h.discord == nil || !h.discord.Enabled() {
		respond.WithError(w, http.StatusServiceUnavailable, "auth_not_configured", "Discord login is not configured on this server.")
		return
	}

	state, _, err := auth.GenerateToken()
	if err != nil {
		serverError(w, h.logger, "error generating oauth state", err)
		return
	}
	verifier, challenge, err := auth.GeneratePKCE()
	if err != nil {
		serverError(w, h.logger, "error generating oauth pkce", err)
		return
	}

	payloadBytes, err := json.Marshal(oauthStateCookiePayload{
		State:    state,
		Verifier: verifier,
		Next:     sanitizeNextPath(r.URL.Query().Get("next")),
	})
	if err != nil {
		serverError(w, h.logger, "error encoding oauth state", err)
		return
	}

	encoded := base64.RawURLEncoding.EncodeToString(payloadBytes)
	h.sessions.SetOAuthCookie(w, encoded, oauthStateTTL)
	http.Redirect(w, r, h.discord.AuthorizeURL(state, challenge), http.StatusFound)
}

func (h *AuthHandler) DiscordCallbackHandler(w http.ResponseWriter, r *http.Request) {
	h.sessions.ClearOAuthCookie(w)

	if h.discord == nil || !h.discord.Enabled() {
		h.redirectAuthError(w, r, "not_configured")
		return
	}

	if errParam := strings.TrimSpace(r.URL.Query().Get("error")); errParam != "" {
		h.redirectAuthError(w, r, "cancelled")
		return
	}

	cookie, err := r.Cookie(h.sessions.OAuthCookieName())
	if err != nil || strings.TrimSpace(cookie.Value) == "" {
		h.redirectAuthError(w, r, "invalid_state")
		return
	}
	rawPayload, err := base64.RawURLEncoding.DecodeString(cookie.Value)
	if err != nil {
		h.redirectAuthError(w, r, "invalid_state")
		return
	}
	var statePayload oauthStateCookiePayload
	if err := json.Unmarshal(rawPayload, &statePayload); err != nil {
		h.redirectAuthError(w, r, "invalid_state")
		return
	}

	queryState := r.URL.Query().Get("state")
	if statePayload.State == "" || subtle.ConstantTimeCompare([]byte(queryState), []byte(statePayload.State)) != 1 {
		h.redirectAuthError(w, r, "invalid_state")
		return
	}

	code := strings.TrimSpace(r.URL.Query().Get("code"))
	if code == "" {
		h.redirectAuthError(w, r, "invalid_state")
		return
	}

	accessToken, err := h.discord.ExchangeCode(r.Context(), code, statePayload.Verifier)
	if err != nil {
		h.logger.Warn("discord token exchange failed", "error", err)
		h.redirectAuthError(w, r, "discord_failed")
		return
	}

	discordUser, err := h.discord.FetchCurrentUser(r.Context(), accessToken)
	if err != nil {
		h.logger.Warn("discord user lookup failed", "error", err)
		h.redirectAuthError(w, r, "discord_failed")
		return
	}

	now := h.now().UTC()
	nowTS := pgtype.Timestamptz{Time: now, Valid: true}
	_, isBootstrapAdmin := h.adminDiscordIDs[discordUser.ID]

	var userID pgtype.UUID
	existing, err := h.queries.GetUserByDiscordID(r.Context(), discordUser.ID)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		if !isBootstrapAdmin {
			// Normal login never auto-creates an account or application for unrecognized users.
			h.redirectAuthError(w, r, "no_account")
			return
		}
		newUserID, uuidErr := auth.NewUUID()
		if uuidErr != nil {
			h.logger.Error("generate user uuid failed", "error", uuidErr)
			h.redirectAuthError(w, r, "server_error")
			return
		}
		created, createErr := h.queries.CreateUser(r.Context(), database.CreateUserParams{
			UserID:            newUserID,
			DiscordID:         discordUser.ID,
			DiscordUsername:   discordUser.Username,
			DiscordGlobalName: toPGText(discordUser.GlobalName),
			DiscordAvatar:     toPGText(discordUser.Avatar),
			Role:              auth.RoleAdmin,
			CreatedAt:         nowTS,
			UpdatedAt:         nowTS,
		})
		if createErr != nil {
			h.logger.Error("create bootstrap admin user failed", "error", createErr)
			h.redirectAuthError(w, r, "server_error")
			return
		}
		userID = created.UserID
	case err != nil:
		h.logger.Error("lookup user by discord id failed", "error", err)
		h.redirectAuthError(w, r, "server_error")
		return
	default:
		updated, updateErr := h.queries.UpdateUserDiscordProfile(r.Context(), database.UpdateUserDiscordProfileParams{
			UserID:            existing.UserID,
			DiscordUsername:   discordUser.Username,
			DiscordGlobalName: toPGText(discordUser.GlobalName),
			DiscordAvatar:     toPGText(discordUser.Avatar),
			PromoteAdmin:      isBootstrapAdmin,
			UpdatedAt:         nowTS,
		})
		if updateErr != nil {
			h.logger.Error("update user discord profile failed", "error", updateErr)
			h.redirectAuthError(w, r, "server_error")
			return
		}
		userID = updated.UserID
	}

	// Clean up any existing session cookie from a previous login on this browser.
	if oldRawToken, hasOld := h.sessions.ReadSessionToken(r); hasOld {
		if err := h.queries.DeleteSessionByTokenHash(r.Context(), auth.HashToken(oldRawToken)); err != nil {
			h.logger.Warn("failed to revoke previous session on re-login", "error", err)
		}
	}

	sessionID, err := auth.NewUUID()
	if err != nil {
		h.logger.Error("generate session uuid failed", "error", err)
		h.redirectAuthError(w, r, "server_error")
		return
	}
	rawToken, tokenHash, err := auth.GenerateToken()
	if err != nil {
		h.logger.Error("generate session token failed", "error", err)
		h.redirectAuthError(w, r, "server_error")
		return
	}

	expiresAt := now.Add(h.sessions.TTL())
	if _, err := h.queries.CreateSession(r.Context(), database.CreateSessionParams{
		SessionID:  sessionID,
		UserID:     userID,
		TokenHash:  tokenHash,
		ExpiresAt:  pgtype.Timestamptz{Time: expiresAt, Valid: true},
		LastSeenAt: nowTS,
		CreatedAt:  nowTS,
	}); err != nil {
		h.logger.Error("create session failed", "error", err)
		h.redirectAuthError(w, r, "server_error")
		return
	}

	// Best-effort opportunistic cleanup of expired sessions.
	if err := h.queries.DeleteExpiredSessions(r.Context(), nowTS); err != nil {
		h.logger.Warn("cleanup expired sessions failed", "error", err)
	}

	h.sessions.SetSessionCookie(w, rawToken, expiresAt)
	http.Redirect(w, r, h.webBaseURL+sanitizeNextPath(statePayload.Next), http.StatusFound)
}

func (h *AuthHandler) GetMeHandler(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		respond.WithJSON(w, http.StatusOK, struct {
			User *AccountProfile `json:"user"`
		}{User: nil})
		return
	}

	profile := accountProfileFromSession(user)
	respond.WithJSON(w, http.StatusOK, struct {
		User *AccountProfile `json:"user"`
	}{User: &profile})
}

func (h *AuthHandler) LogoutHandler(w http.ResponseWriter, r *http.Request) {
	if rawToken, ok := h.sessions.ReadSessionToken(r); ok {
		if err := h.queries.DeleteSessionByTokenHash(r.Context(), auth.HashToken(rawToken)); err != nil {
			h.logger.Warn("delete session on logout failed", "error", err)
		}
	}
	h.sessions.ClearSessionCookie(w)
	w.WriteHeader(http.StatusNoContent)
}
