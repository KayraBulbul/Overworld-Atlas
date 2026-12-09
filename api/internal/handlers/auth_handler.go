package handlers

import (
	"bytes"
	"context"
	"crypto/subtle"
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

const (
	oauthStateTTL           = 10 * time.Minute
	oauthIntentLogin        = "login"
	oauthIntentApply        = "apply"
	oauthApplyStatePrefix   = "apply."
	oauthLoginStatePrefix   = "login."
	maxOAuthCookieValueSize = 3800
)

var errOAuthCookieTooLarge = errors.New("oauth state cookie exceeds safe browser size limit")

func encodeOAuthCookiePayload(sessions *auth.SessionManager, payload oauthStateCookiePayload) (string, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(payload); err != nil {
		return "", err
	}
	raw := bytes.TrimSuffix(buf.Bytes(), []byte("\n"))
	signed := sessions.SignOAuthPayload(raw)
	if len(signed) > maxOAuthCookieValueSize {
		return "", errOAuthCookieTooLarge
	}
	return signed, nil
}

type DiscordOAuthClient interface {
	Enabled() bool
	AuthorizeURL(state, codeChallenge string) string
	ExchangeCode(ctx context.Context, code, codeVerifier string) (string, error)
	FetchCurrentUser(ctx context.Context, accessToken string) (auth.DiscordUser, error)
}

type AuthHandler struct {
	queries         *database.Queries
	txStarter       TxStarter
	notifier        *BotNotifier
	sessions        *auth.SessionManager
	discord         DiscordOAuthClient
	webBaseURL      string
	adminDiscordIDs map[string]struct{}
	logger          *slog.Logger
	now             func() time.Time
}

type oauthStateCookiePayload struct {
	State             string `json:"s"`
	Verifier          string `json:"v"`
	Next              string `json:"n"`
	Intent            string `json:"i,omitempty"`
	MinecraftUsername string `json:"u,omitempty"`
	MinecraftUUID     string `json:"m,omitempty"`
	Introduction      string `json:"t,omitempty"`
	RulesAccepted     bool   `json:"r,omitempty"`
}

func (h *AuthHandler) SetTxStarter(txStarter TxStarter) {
	h.txStarter = txStarter
}

func (h *AuthHandler) SetNotifier(notifier *BotNotifier) {
	h.notifier = notifier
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

func (h *AuthHandler) redirectJoinNotice(w http.ResponseWriter, r *http.Request, code string) {
	target := h.webBaseURL + "/?join=" + url.QueryEscape(code)
	http.Redirect(w, r, target, http.StatusFound)
}

func (h *AuthHandler) DiscordLoginHandler(w http.ResponseWriter, r *http.Request) {
	if h.discord == nil || !h.discord.Enabled() {
		respond.WithError(w, http.StatusServiceUnavailable, "auth_not_configured", "Discord login is not configured on this server.")
		return
	}

	rawState, _, err := auth.GenerateToken()
	if err != nil {
		serverError(w, h.logger, "error generating oauth state", err)
		return
	}
	state := oauthLoginStatePrefix + rawState
	verifier, challenge, err := auth.GeneratePKCE()
	if err != nil {
		serverError(w, h.logger, "error generating oauth pkce", err)
		return
	}

	signed, err := encodeOAuthCookiePayload(h.sessions, oauthStateCookiePayload{
		State:    state,
		Verifier: verifier,
		Next:     sanitizeNextPath(r.URL.Query().Get("next")),
		Intent:   oauthIntentLogin,
	})
	if err != nil {
		serverError(w, h.logger, "error encoding oauth state", err)
		return
	}

	h.sessions.SetOAuthCookie(w, signed, oauthStateTTL)
	http.Redirect(w, r, h.discord.AuthorizeURL(state, challenge), http.StatusFound)
}

func (h *AuthHandler) DiscordCallbackHandler(w http.ResponseWriter, r *http.Request) {
	h.sessions.ClearOAuthCookie(w)

	if h.discord == nil || !h.discord.Enabled() {
		h.redirectAuthError(w, r, "not_configured")
		return
	}

	var statePayload oauthStateCookiePayload
	hasValidCookiePayload := false
	if cookie, err := r.Cookie(h.sessions.OAuthCookieName()); err == nil && strings.TrimSpace(cookie.Value) != "" {
		if rawPayload, validSig := h.sessions.VerifyOAuthPayload(cookie.Value); validSig {
			if unmarshalErr := json.Unmarshal(rawPayload, &statePayload); unmarshalErr == nil {
				hasValidCookiePayload = true
			}
		}
	}

	queryState := r.URL.Query().Get("state")
	isApplyIntent := (hasValidCookiePayload && statePayload.Intent == oauthIntentApply) ||
		strings.HasPrefix(queryState, oauthApplyStatePrefix)

	if errParam := strings.TrimSpace(r.URL.Query().Get("error")); errParam != "" {
		if isApplyIntent {
			h.redirectJoinNotice(w, r, "cancelled")
			return
		}
		h.redirectAuthError(w, r, "cancelled")
		return
	}

	if !hasValidCookiePayload {
		if isApplyIntent {
			h.redirectJoinNotice(w, r, "invalid_state")
			return
		}
		h.redirectAuthError(w, r, "invalid_state")
		return
	}

	if statePayload.State == "" || subtle.ConstantTimeCompare([]byte(queryState), []byte(statePayload.State)) != 1 {
		if isApplyIntent {
			h.redirectJoinNotice(w, r, "invalid_state")
			return
		}
		h.redirectAuthError(w, r, "invalid_state")
		return
	}

	code := strings.TrimSpace(r.URL.Query().Get("code"))
	if code == "" {
		if isApplyIntent {
			h.redirectJoinNotice(w, r, "invalid_state")
			return
		}
		h.redirectAuthError(w, r, "invalid_state")
		return
	}

	accessToken, err := h.discord.ExchangeCode(r.Context(), code, statePayload.Verifier)
	if err != nil {
		h.logger.Warn("discord token exchange failed", "error", err)
		if isApplyIntent {
			h.redirectJoinNotice(w, r, "discord_failed")
			return
		}
		h.redirectAuthError(w, r, "discord_failed")
		return
	}

	discordUser, err := h.discord.FetchCurrentUser(r.Context(), accessToken)
	if err != nil {
		h.logger.Warn("discord user lookup failed", "error", err)
		if isApplyIntent {
			h.redirectJoinNotice(w, r, "discord_failed")
			return
		}
		h.redirectAuthError(w, r, "discord_failed")
		return
	}

	if isApplyIntent {
		h.completeApplyCallback(w, r, statePayload, discordUser)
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
			// Normal login never auto-creates an account or application for unrecognized users;
			// send them straight to the Join application flow.
			h.redirectJoinNotice(w, r, "no_account")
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

func (h *AuthHandler) completeApplyCallback(
	w http.ResponseWriter,
	r *http.Request,
	statePayload oauthStateCookiePayload,
	discordUser auth.DiscordUser,
) {
	mcUsername, intro, validationErr := validateApplicationDraft(
		statePayload.MinecraftUsername,
		statePayload.Introduction,
		statePayload.RulesAccepted,
	)
	if validationErr != "" {
		h.redirectJoinNotice(w, r, "invalid_state")
		return
	}

	var mcUUID pgtype.UUID
	if trimmedUUID := strings.TrimSpace(statePayload.MinecraftUUID); trimmedUUID != "" {
		if parsed, err := auth.ParseUUID(trimmedUUID); err == nil {
			mcUUID = parsed
		}
	}

	now := h.now().UTC()
	nowTS := pgtype.Timestamptz{Time: now, Valid: true}
	_, isBootstrapAdmin := h.adminDiscordIDs[discordUser.ID]

	sessionID, err := auth.NewUUID()
	if err != nil {
		h.logger.Error("generate session uuid failed", "error", err)
		h.redirectJoinNotice(w, r, "server_error")
		return
	}
	rawToken, tokenHash, err := auth.GenerateToken()
	if err != nil {
		h.logger.Error("generate session token failed", "error", err)
		h.redirectJoinNotice(w, r, "server_error")
		return
	}
	expiresAt := now.Add(h.sessions.TTL())
	oldRawToken, hasOldSession := h.sessions.ReadSessionToken(r)

	// Revoke any previous browser session outside the main apply transaction so a best-effort
	// cleanup failure can never abort the PostgreSQL transaction.
	if hasOldSession {
		if delErr := h.queries.DeleteSessionByTokenHash(r.Context(), auth.HashToken(oldRawToken)); delErr != nil {
			h.logger.Warn("failed to revoke previous session on apply callback", "error", delErr)
		}
	}

	var applicationNotice string
	err = runInTx(r.Context(), h.txStarter, h.queries, func(q *database.Queries) error {
		newUserID, uuidErr := auth.NewUUID()
		if uuidErr != nil {
			return uuidErr
		}
		initialRole := auth.RoleApplicant
		if isBootstrapAdmin {
			initialRole = auth.RoleAdmin
		}
		upserted, upsertErr := q.UpsertUserForApply(r.Context(), database.UpsertUserForApplyParams{
			UserID:            newUserID,
			DiscordID:         discordUser.ID,
			DiscordUsername:   discordUser.Username,
			DiscordGlobalName: toPGText(discordUser.GlobalName),
			DiscordAvatar:     toPGText(discordUser.Avatar),
			Role:              initialRole,
			CreatedAt:         nowTS,
			PromoteAdmin:      isBootstrapAdmin,
		})
		if upsertErr != nil {
			return upsertErr
		}
		userID := upserted.UserID
		userRole := upserted.Role

		if userRole == auth.RoleMember || userRole == auth.RoleAdmin {
			applicationNotice = "already_member"
		} else {
			hasPending, pendingErr := q.HasPendingApplicationByUserID(r.Context(), userID)
			if pendingErr != nil {
				return pendingErr
			}
			if hasPending {
				applicationNotice = "already_pending"
			} else {
				appID, appUUIDErr := auth.NewUUID()
				if appUUIDErr != nil {
					return appUUIDErr
				}
				createdApp, createAppErr := q.CreateApplication(r.Context(), database.CreateApplicationParams{
					ApplicationID:     appID,
					UserID:            userID,
					MinecraftUsername: mcUsername,
					MinecraftUuid:     mcUUID,
					Introduction:      intro,
					RulesAcceptedAt:   nowTS,
					Status:            ApplicationStatusPending,
					CreatedAt:         nowTS,
					UpdatedAt:         nowTS,
				})
				if createAppErr != nil {
					return createAppErr
				}
				if notifyErr := h.notifier.NotifyApplicationSubmittedTx(
					r.Context(),
					q,
					createdApp.ApplicationID,
					discordUser.ID,
					createdApp.MinecraftUsername,
					createdApp.Introduction,
					now,
				); notifyErr != nil {
					return notifyErr
				}
				applicationNotice = "submitted"
			}
		}

		if _, sessErr := q.CreateSession(r.Context(), database.CreateSessionParams{
			SessionID:  sessionID,
			UserID:     userID,
			TokenHash:  tokenHash,
			ExpiresAt:  pgtype.Timestamptz{Time: expiresAt, Valid: true},
			LastSeenAt: nowTS,
			CreatedAt:  nowTS,
		}); sessErr != nil {
			return sessErr
		}
		return nil
	})
	if err != nil {
		h.logger.Error("apply oauth callback transaction failed", "error", err)
		h.redirectJoinNotice(w, r, "server_error")
		return
	}

	if err := h.queries.DeleteExpiredSessions(r.Context(), nowTS); err != nil {
		h.logger.Warn("cleanup expired sessions failed", "error", err)
	}

	h.sessions.SetSessionCookie(w, rawToken, expiresAt)
	http.Redirect(w, r, h.webBaseURL+"/account?applicationNotice="+url.QueryEscape(applicationNotice), http.StatusFound)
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
