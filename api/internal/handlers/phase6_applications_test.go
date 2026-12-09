package handlers

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/KayraBulbul/Overworld-Atlas/api/internal/auth"
	"github.com/KayraBulbul/Overworld-Atlas/api/internal/mojang"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/pashagolub/pgxmock/v4"
)

func TestStartApplicationValidationAndMojangFallback(t *testing.T) {
	t.Run("rejects invalid inputs and non-existent mojang profile", func(t *testing.T) {
		pool, queries, logger := newMockQueries(t)
		sessions := auth.NewSessionManager(queries, logger, 30*24*time.Hour, true)
		discord := &stubDiscordOAuth{enabled: true}
		h := NewApplicationsHandler(queries, nil, sessions, discord, stubMojang{err: mojang.ErrNotFound}, nil, logger)

		// Rules not accepted
		rec := httptest.NewRecorder()
		h.StartApplicationHandler(rec, httptest.NewRequest(http.MethodPost, "/api/v1/applications/start", strings.NewReader(
			`{"minecraftUsername":"NewPlayer","introduction":"Friend of Spizl looking to build.","rulesAccepted":false}`,
		)))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("rules=false status = %d, want 400 (body=%s)", rec.Code, rec.Body.String())
		}

		// Introduction too short
		rec = httptest.NewRecorder()
		h.StartApplicationHandler(rec, httptest.NewRequest(http.MethodPost, "/api/v1/applications/start", strings.NewReader(
			`{"minecraftUsername":"NewPlayer","introduction":"hi","rulesAccepted":true}`,
		)))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("short intro status = %d, want 400 (body=%s)", rec.Code, rec.Body.String())
		}

		// Non-existent Mojang profile returns 404
		pool.ExpectQuery("GetPlayerRecordByUsername").WithArgs("GhostPlayer").WillReturnError(pgx.ErrNoRows)
		rec = httptest.NewRecorder()
		h.StartApplicationHandler(rec, httptest.NewRequest(http.MethodPost, "/api/v1/applications/start", strings.NewReader(
			`{"minecraftUsername":"GhostPlayer","introduction":"Friend of Spizl looking to build.","rulesAccepted":true}`,
		)))
		if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "minecraft_player_not_found") {
			t.Fatalf("unknown mojang status = %d, body = %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("rejects username already linked to an existing member", func(t *testing.T) {
		pool, queries, logger := newMockQueries(t)
		sessions := auth.NewSessionManager(queries, logger, 30*24*time.Hour, true)
		discord := &stubDiscordOAuth{enabled: true}
		h := NewApplicationsHandler(queries, nil, sessions, discord, stubMojang{}, nil, logger)

		playerID, _ := auth.NewUUID()
		mcUUID, _ := auth.ParseUUID("10000000-0000-0000-0000-000000000111")
		ownerID, _ := auth.NewUUID()

		pool.ExpectQuery("GetPlayerRecordByUsername").WithArgs("Spizl").WillReturnRows(
			pgxmock.NewRows([]string{"player_id", "minecraft_id", "username"}).AddRow(playerID, mcUUID, "Spizl"),
		)
		pool.ExpectQuery("GetUserByPlayerID").WithArgs(playerID).WillReturnRows(
			pgxmock.NewRows([]string{"user_id", "discord_id", "role", "player_id"}).AddRow(ownerID, "111111111111111111", auth.RoleAdmin, playerID),
		)

		rec := httptest.NewRecorder()
		h.StartApplicationHandler(rec, httptest.NewRequest(http.MethodPost, "/api/v1/applications/start", strings.NewReader(
			`{"minecraftUsername":"Spizl","introduction":"Friend of Spizl looking to build.","rulesAccepted":true}`,
		)))
		if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "player_already_linked") {
			t.Fatalf("already linked status = %d body = %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("gracefully falls back when mojang is unreachable and sets oauth apply cookie", func(t *testing.T) {
		pool, queries, logger := newMockQueries(t)
		sessions := auth.NewSessionManager(queries, logger, 30*24*time.Hour, true)
		discord := &stubDiscordOAuth{enabled: true}
		h := NewApplicationsHandler(queries, nil, sessions, discord, stubMojang{err: errors.New("mojang timeout")}, nil, logger)

		pool.ExpectQuery("GetPlayerRecordByUsername").WithArgs("BuilderBee").WillReturnError(pgx.ErrNoRows)

		rec := httptest.NewRecorder()
		h.StartApplicationHandler(rec, httptest.NewRequest(http.MethodPost, "/api/v1/applications/start", strings.NewReader(
			`{"minecraftUsername":"BuilderBee","introduction":"Looking forward to building a lighthouse.","rulesAccepted":true}`,
		)))
		if rec.Code != http.StatusOK {
			t.Fatalf("start status = %d, want 200 (body=%s)", rec.Code, rec.Body.String())
		}
		var resp struct {
			AuthorizeURL string `json:"authorizeUrl"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode start response: %v", err)
		}
		if !strings.Contains(resp.AuthorizeURL, "https://discord.com/oauth2/authorize?state=") {
			t.Fatalf("unexpected authorizeUrl: %q", resp.AuthorizeURL)
		}
		cookies := rec.Result().Cookies()
		if len(cookies) != 1 || cookies[0].Name != "__Host-oa_oauth" || !cookies[0].HttpOnly {
			t.Fatalf("unexpected cookies: %+v", cookies)
		}
	})
}

func TestDiscordApplyCallbackEndToEnd(t *testing.T) {
	t.Run("creates applicant user, pending application, bot notification, and session", func(t *testing.T) {
		pool, queries, logger := newMockQueries(t)
		sessions := auth.NewSessionManager(queries, logger, 30*24*time.Hour, true)
		discord := &stubDiscordOAuth{
			enabled: true,
			user:    auth.DiscordUser{ID: "777777777777777777", Username: "newcomer_dc"},
		}
		mcUUID, _ := auth.ParseUUID("10000000-0000-0000-0000-000000000777")
		notifier := NewBotNotifier(queries, logger)
		appH := NewApplicationsHandler(queries, nil, sessions, discord, stubMojang{profile: mojang.Profile{ID: mcUUID, Name: "NewcomerMC"}}, notifier, logger)
		authH := NewAuthHandler(queries, sessions, discord, "https://wemissher.com", map[string]struct{}{}, logger)
		authH.SetNotifier(notifier)
		now := time.Date(2026, 12, 9, 14, 0, 0, 0, time.UTC)
		authH.now = func() time.Time { return now }

		// Step 1: Start application
		pool.ExpectQuery("GetPlayerRecordByUsername").WithArgs("newcomermc").WillReturnError(pgx.ErrNoRows)
		pool.ExpectQuery("GetPlayerByMinecraftID").WithArgs(mcUUID).WillReturnError(pgx.ErrNoRows)

		startRec := httptest.NewRecorder()
		appH.StartApplicationHandler(startRec, httptest.NewRequest(http.MethodPost, "/api/v1/applications/start", strings.NewReader(
			`{"minecraftUsername":"newcomermc","introduction":"Invited by Spizl to build near spawn.","rulesAccepted":true}`,
		)))
		if startRec.Code != http.StatusOK {
			t.Fatalf("start status = %d body = %s", startRec.Code, startRec.Body.String())
		}
		var startResp struct {
			AuthorizeURL string `json:"authorizeUrl"`
		}
		_ = json.Unmarshal(startRec.Body.Bytes(), &startResp)
		parsedURL, _ := url.Parse(startResp.AuthorizeURL)
		state := parsedURL.Query().Get("state")
		oauthCookie := startRec.Result().Cookies()[0]

		// Step 2: Callback upserts applicant user + application + bot notification + session
		newUserID, _ := auth.NewUUID()
		newAppID, _ := auth.NewUUID()
		nowTS := pgtype.Timestamptz{Time: now, Valid: true}

		pool.ExpectQuery("UpsertUserForApply").
			WithArgs(pgxmock.AnyArg(), "777777777777777777", "newcomer_dc", pgtype.Text{}, pgtype.Text{}, auth.RoleApplicant, nowTS, false).
			WillReturnRows(pgxmock.NewRows([]string{
				"user_id", "discord_id", "discord_username", "discord_global_name", "discord_avatar",
				"role", "player_id", "theme_preference", "created_at", "updated_at",
			}).AddRow(newUserID, "777777777777777777", "newcomer_dc", pgtype.Text{}, pgtype.Text{}, auth.RoleApplicant, pgtype.UUID{}, pgtype.Text{}, nowTS, nowTS))
		pool.ExpectQuery("HasPendingApplicationByUserID").WithArgs(newUserID).WillReturnRows(
			pgxmock.NewRows([]string{"exists"}).AddRow(false),
		)
		pool.ExpectQuery("CreateApplication").
			WithArgs(pgxmock.AnyArg(), newUserID, "NewcomerMC", mcUUID, "Invited by Spizl to build near spawn.", nowTS, ApplicationStatusPending, nowTS, nowTS).
			WillReturnRows(pgxmock.NewRows([]string{
				"application_id", "user_id", "minecraft_username", "minecraft_uuid", "introduction",
				"rules_accepted_at", "status", "decision_reason", "admin_note", "reviewed_by",
				"reviewed_at", "created_at", "updated_at",
			}).AddRow(
				newAppID, newUserID, "NewcomerMC", mcUUID, "Invited by Spizl to build near spawn.",
				nowTS, ApplicationStatusPending, pgtype.Text{}, pgtype.Text{}, pgtype.UUID{},
				pgtype.Timestamptz{}, nowTS, nowTS,
			))
		pool.ExpectExec("INSERT INTO bot_notifications").
			WithArgs(pgxmock.AnyArg(), NotificationKindApplicationSubmitted, pgtype.Text{String: "application_submitted:" + auth.FormatUUID(newAppID), Valid: true}, pgxmock.AnyArg(), nowTS).
			WillReturnResult(pgxmock.NewResult("INSERT", 1))
		pool.ExpectQuery("CreateSession").
			WithArgs(pgxmock.AnyArg(), newUserID, pgxmock.AnyArg(), pgxmock.AnyArg(), nowTS, nowTS).
			WillReturnRows(pgxmock.NewRows([]string{"session_id", "user_id", "token_hash", "expires_at", "last_seen_at", "created_at"}).
				AddRow(pgtype.UUID{}, newUserID, "hash", nowTS, nowTS, nowTS))
		pool.ExpectExec("DeleteExpiredSessions").WithArgs(nowTS).WillReturnResult(pgxmock.NewResult("DELETE", 0))

		cbReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/discord/callback?code=ok&state="+url.QueryEscape(state), nil)
		cbReq.AddCookie(oauthCookie)
		cbRec := httptest.NewRecorder()
		authH.DiscordCallbackHandler(cbRec, cbReq)

		if cbRec.Code != http.StatusFound {
			t.Fatalf("callback status = %d, want 302", cbRec.Code)
		}
		if got := cbRec.Header().Get("Location"); got != "https://wemissher.com/account?applicationNotice=submitted" {
			t.Fatalf("redirect = %q, want /account?applicationNotice=submitted", got)
		}
		hasSession := false
		for _, c := range cbRec.Result().Cookies() {
			if c.Name == sessions.SessionCookieName() && c.Value != "" {
				hasSession = true
			}
		}
		if !hasSession {
			t.Fatalf("expected session cookie after apply callback")
		}
	})

	t.Run("does not downgrade existing member on apply callback", func(t *testing.T) {
		pool, queries, logger := newMockQueries(t)
		sessions := auth.NewSessionManager(queries, logger, 30*24*time.Hour, true)
		discord := &stubDiscordOAuth{
			enabled: true,
			user:    auth.DiscordUser{ID: "888888888888888888", Username: "veteran_dc"},
		}
		appH := NewApplicationsHandler(queries, nil, sessions, discord, stubMojang{err: errors.New("offline")}, nil, logger)
		authH := NewAuthHandler(queries, sessions, discord, "https://wemissher.com", map[string]struct{}{}, logger)
		now := time.Date(2026, 12, 9, 14, 0, 0, 0, time.UTC)
		authH.now = func() time.Time { return now }

		pool.ExpectQuery("GetPlayerRecordByUsername").WithArgs("VeteranMC").WillReturnError(pgx.ErrNoRows)
		startRec := httptest.NewRecorder()
		appH.StartApplicationHandler(startRec, httptest.NewRequest(http.MethodPost, "/api/v1/applications/start", strings.NewReader(
			`{"minecraftUsername":"VeteranMC","introduction":"Already a member trying join.","rulesAccepted":true}`,
		)))
		var startResp struct {
			AuthorizeURL string `json:"authorizeUrl"`
		}
		_ = json.Unmarshal(startRec.Body.Bytes(), &startResp)
		parsedURL, _ := url.Parse(startResp.AuthorizeURL)
		state := parsedURL.Query().Get("state")
		oauthCookie := startRec.Result().Cookies()[0]

		userID, _ := auth.NewUUID()
		nowTS := pgtype.Timestamptz{Time: now, Valid: true}
		userCols := []string{
			"user_id", "discord_id", "discord_username", "discord_global_name", "discord_avatar",
			"role", "player_id", "theme_preference", "created_at", "updated_at",
		}

		pool.ExpectQuery("UpsertUserForApply").
			WithArgs(pgxmock.AnyArg(), "888888888888888888", "veteran_dc", pgtype.Text{}, pgtype.Text{}, auth.RoleApplicant, nowTS, false).
			WillReturnRows(pgxmock.NewRows(userCols).AddRow(
				userID, "888888888888888888", "veteran_dc", pgtype.Text{}, pgtype.Text{},
				auth.RoleMember, pgtype.UUID{}, pgtype.Text{}, nowTS, nowTS,
			))
		pool.ExpectQuery("CreateSession").
			WithArgs(pgxmock.AnyArg(), userID, pgxmock.AnyArg(), pgxmock.AnyArg(), nowTS, nowTS).
			WillReturnRows(pgxmock.NewRows([]string{"session_id", "user_id", "token_hash", "expires_at", "last_seen_at", "created_at"}).
				AddRow(pgtype.UUID{}, userID, "hash", nowTS, nowTS, nowTS))
		pool.ExpectExec("DeleteExpiredSessions").WithArgs(nowTS).WillReturnResult(pgxmock.NewResult("DELETE", 0))

		cbReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/discord/callback?code=ok&state="+url.QueryEscape(state), nil)
		cbReq.AddCookie(oauthCookie)
		cbRec := httptest.NewRecorder()
		authH.DiscordCallbackHandler(cbRec, cbReq)

		if cbRec.Code != http.StatusFound || cbRec.Header().Get("Location") != "https://wemissher.com/account?applicationNotice=already_member" {
			t.Fatalf("redirect = %d %q, want already_member", cbRec.Code, cbRec.Header().Get("Location"))
		}
	})

	t.Run("redirects to join=cancelled when discord authorization is cancelled", func(t *testing.T) {
		pool, queries, logger := newMockQueries(t)
		sessions := auth.NewSessionManager(queries, logger, 30*24*time.Hour, true)
		discord := &stubDiscordOAuth{enabled: true}
		appH := NewApplicationsHandler(queries, nil, sessions, discord, stubMojang{err: errors.New("offline")}, nil, logger)
		authH := NewAuthHandler(queries, sessions, discord, "https://wemissher.com", map[string]struct{}{}, logger)

		pool.ExpectQuery("GetPlayerRecordByUsername").WithArgs("CancelBee").WillReturnError(pgx.ErrNoRows)
		startRec := httptest.NewRecorder()
		appH.StartApplicationHandler(startRec, httptest.NewRequest(http.MethodPost, "/api/v1/applications/start", strings.NewReader(
			`{"minecraftUsername":"CancelBee","introduction":"Changed my mind on Discord.","rulesAccepted":true}`,
		)))
		oauthCookie := startRec.Result().Cookies()[0]

		cbReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/discord/callback?error=access_denied", nil)
		cbReq.AddCookie(oauthCookie)
		cbRec := httptest.NewRecorder()
		authH.DiscordCallbackHandler(cbRec, cbReq)

		if cbRec.Code != http.StatusFound || cbRec.Header().Get("Location") != "https://wemissher.com/?join=cancelled" {
			t.Fatalf("redirect = %d %q, want join=cancelled", cbRec.Code, cbRec.Header().Get("Location"))
		}
	})

	t.Run("rejects tampered oauth cookie attempting to forge minecraft uuid", func(t *testing.T) {
		pool, queries, logger := newMockQueries(t)
		sessions := auth.NewSessionManager(queries, logger, 30*24*time.Hour, true)
		sessions.SetOAuthSigningSecret("test-client-secret")
		discord := &stubDiscordOAuth{
			enabled: true,
			user:    auth.DiscordUser{ID: "777777777777777777", Username: "attacker_dc"},
		}
		appH := NewApplicationsHandler(queries, nil, sessions, discord, stubMojang{err: errors.New("offline")}, nil, logger)
		authH := NewAuthHandler(queries, sessions, discord, "https://wemissher.com", map[string]struct{}{}, logger)

		pool.ExpectQuery("GetPlayerRecordByUsername").WithArgs("AttackerMC").WillReturnError(pgx.ErrNoRows)
		startRec := httptest.NewRecorder()
		appH.StartApplicationHandler(startRec, httptest.NewRequest(http.MethodPost, "/api/v1/applications/start", strings.NewReader(
			`{"minecraftUsername":"AttackerMC","introduction":"Attempting cookie tamper.","rulesAccepted":true}`,
		)))
		var startResp struct {
			AuthorizeURL string `json:"authorizeUrl"`
		}
		_ = json.Unmarshal(startRec.Body.Bytes(), &startResp)
		parsedURL, _ := url.Parse(startResp.AuthorizeURL)
		state := parsedURL.Query().Get("state")
		origCookie := startRec.Result().Cookies()[0]

		// Decode payload part, plant a forged Minecraft UUID, keep original signature.
		encodedPayload, sig, _ := strings.Cut(origCookie.Value, ".")
		rawBytes, _ := base64.RawURLEncoding.DecodeString(encodedPayload)
		var forged oauthStateCookiePayload
		_ = json.Unmarshal(rawBytes, &forged)
		forged.MinecraftUUID = "10000000-0000-0000-0000-000000000999"
		forgedBytes, _ := json.Marshal(forged)
		tamperedCookie := &http.Cookie{
			Name:  origCookie.Name,
			Value: base64.RawURLEncoding.EncodeToString(forgedBytes) + "." + sig,
		}

		cbReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/discord/callback?code=ok&state="+url.QueryEscape(state), nil)
		cbReq.AddCookie(tamperedCookie)
		cbRec := httptest.NewRecorder()
		authH.DiscordCallbackHandler(cbRec, cbReq)

		if cbRec.Code != http.StatusFound || cbRec.Header().Get("Location") != "https://wemissher.com/?join=invalid_state" {
			t.Fatalf("tampered cookie redirect = %d %q, want join=invalid_state", cbRec.Code, cbRec.Header().Get("Location"))
		}
	})

	t.Run("routes expired or missing apply cookie to join=invalid_state via state prefix", func(t *testing.T) {
		_, queries, logger := newMockQueries(t)
		sessions := auth.NewSessionManager(queries, logger, 30*24*time.Hour, true)
		discord := &stubDiscordOAuth{enabled: true}
		authH := NewAuthHandler(queries, sessions, discord, "https://wemissher.com", map[string]struct{}{}, logger)

		cbReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/discord/callback?code=ok&state=apply.expiredtoken", nil)
		cbRec := httptest.NewRecorder()
		authH.DiscordCallbackHandler(cbRec, cbReq)

		if cbRec.Code != http.StatusFound || cbRec.Header().Get("Location") != "https://wemissher.com/?join=invalid_state" {
			t.Fatalf("expired apply redirect = %d %q, want join=invalid_state", cbRec.Code, cbRec.Header().Get("Location"))
		}
	})

	t.Run("handles 1000-char HTML-heavy intro under cookie limit and rejects oversized payload", func(t *testing.T) {
		pool, queries, logger := newMockQueries(t)
		sessions := auth.NewSessionManager(queries, logger, 30*24*time.Hour, true)
		discord := &stubDiscordOAuth{enabled: true}
		appH := NewApplicationsHandler(queries, nil, sessions, discord, stubMojang{err: errors.New("offline")}, nil, logger)

		// 1000 chars of <, >, & must NOT bloat via HTML escaping and must fit cleanly under 3800 bytes.
		htmlIntro := strings.Repeat("<>&", 333) + "<"
		pool.ExpectQuery("GetPlayerRecordByUsername").WithArgs("HtmlTester").WillReturnError(pgx.ErrNoRows)
		body, _ := json.Marshal(submitApplicationRequest{
			MinecraftUsername: "HtmlTester",
			Introduction:      htmlIntro,
			RulesAccepted:     true,
		})
		rec := httptest.NewRecorder()
		appH.StartApplicationHandler(rec, httptest.NewRequest(http.MethodPost, "/api/v1/applications/start", strings.NewReader(string(body))))
		if rec.Code != http.StatusOK {
			t.Fatalf("html intro status = %d, want 200 (body=%s)", rec.Code, rec.Body.String())
		}
		cookie := rec.Result().Cookies()[0]
		if len(cookie.Value) > maxOAuthCookieValueSize {
			t.Fatalf("cookie len = %d, exceeds limit %d", len(cookie.Value), maxOAuthCookieValueSize)
		}

		// Oversized cookie helper guard returns errOAuthCookieTooLarge.
		if _, err := encodeOAuthCookiePayload(sessions, oauthStateCookiePayload{
			State:        "apply.abc",
			Verifier:     "ver",
			Next:         "/account",
			Intent:       oauthIntentApply,
			Introduction: strings.Repeat("a", 4000),
		}); !errors.Is(err, errOAuthCookieTooLarge) {
			t.Fatalf("expected errOAuthCookieTooLarge, got %v", err)
		}
	})
}

func TestWithdrawApproveAndDenyApplication(t *testing.T) {
	t.Run("withdraws pending application and cancels pending bot notification", func(t *testing.T) {
		pool, queries, logger := newMockQueries(t)
		notifier := NewBotNotifier(queries, logger)
		h := NewApplicationsHandler(queries, nil, nil, nil, stubMojang{}, notifier, logger)
		now := time.Date(2026, 12, 9, 15, 0, 0, 0, time.UTC)
		h.now = func() time.Time { return now }
		nowTS := pgtype.Timestamptz{Time: now, Valid: true}

		userID, _ := auth.NewUUID()
		appID, _ := auth.NewUUID()
		mcUUID, _ := auth.ParseUUID("10000000-0000-0000-0000-000000000444")

		pool.ExpectQuery("GetApplicationByIDForUpdate").WithArgs(appID).WillReturnRows(
			pgxmock.NewRows([]string{
				"application_id", "user_id", "minecraft_username", "minecraft_uuid", "introduction",
				"rules_accepted_at", "status", "decision_reason", "admin_note", "reviewed_by",
				"reviewed_at", "created_at", "updated_at",
			}).AddRow(
				appID, userID, "ApplicantMC", mcUUID, "Hello world introduction.",
				nowTS, ApplicationStatusPending, pgtype.Text{}, pgtype.Text{}, pgtype.UUID{},
				pgtype.Timestamptz{}, nowTS, nowTS,
			),
		)
		pool.ExpectQuery("WithdrawApplication").WithArgs(appID, userID, nowTS).WillReturnRows(
			pgxmock.NewRows([]string{
				"application_id", "user_id", "minecraft_username", "minecraft_uuid", "introduction",
				"rules_accepted_at", "status", "decision_reason", "reviewed_at", "created_at", "updated_at",
			}).AddRow(
				appID, userID, "ApplicantMC", mcUUID, "Hello world introduction.",
				nowTS, ApplicationStatusWithdrawn, pgtype.Text{}, pgtype.Timestamptz{}, nowTS, nowTS,
			),
		)
		pool.ExpectExec("DELETE FROM bot_notifications").
			WithArgs("application_submitted:" + auth.FormatUUID(appID)).
			WillReturnResult(pgxmock.NewResult("DELETE", 1))

		req := httptest.NewRequest(http.MethodPost, "/api/v1/account/applications/"+auth.FormatUUID(appID)+"/withdraw", nil)
		req.SetPathValue("applicationId", auth.FormatUUID(appID))
		req = req.WithContext(auth.WithUser(req.Context(), &auth.SessionUser{UserID: userID, Role: auth.RoleApplicant}))
		rec := httptest.NewRecorder()
		h.WithdrawApplicationHandler(rec, req)

		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"withdrawn"`) {
			t.Fatalf("withdraw status = %d body = %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("approves pending application, links player, promotes to member, and enqueues alert", func(t *testing.T) {
		pool, queries, logger := newMockQueries(t)
		notifier := NewBotNotifier(queries, logger)
		h := NewApplicationsHandler(queries, nil, nil, nil, stubMojang{}, notifier, logger)
		now := time.Date(2026, 12, 9, 16, 0, 0, 0, time.UTC)
		h.now = func() time.Time { return now }
		nowTS := pgtype.Timestamptz{Time: now, Valid: true}

		adminID, _ := auth.NewUUID()
		applicantID, _ := auth.NewUUID()
		appID, _ := auth.NewUUID()
		playerID, _ := auth.NewUUID()
		mcUUID, _ := auth.ParseUUID("10000000-0000-0000-0000-000000000555")

		appCols := []string{
			"application_id", "user_id", "minecraft_username", "minecraft_uuid", "introduction",
			"rules_accepted_at", "status", "decision_reason", "admin_note", "reviewed_by",
			"reviewed_at", "created_at", "updated_at",
		}
		userCols := []string{
			"user_id", "discord_id", "discord_username", "discord_global_name", "discord_avatar",
			"role", "player_id", "theme_preference", "created_at", "updated_at",
		}
		fullUserCols := append(append([]string{}, userCols...), "minecraft_id", "player_username")
		adminAppCols := append(append([]string{}, appCols...),
			"discord_id", "discord_username", "discord_global_name", "discord_avatar", "user_role",
			"reviewer_discord_username", "reviewer_discord_global_name",
		)

		pool.ExpectQuery("GetApplicationByID").WithArgs(appID).WillReturnRows(
			pgxmock.NewRows(appCols).AddRow(
				appID, applicantID, "StoneLark", mcUUID, "Excited to join the SMP!",
				nowTS, ApplicationStatusPending, pgtype.Text{}, pgtype.Text{}, pgtype.UUID{},
				pgtype.Timestamptz{}, nowTS, nowTS,
			),
		)
		pool.ExpectQuery("GetApplicationByIDForUpdate").WithArgs(appID).WillReturnRows(
			pgxmock.NewRows(appCols).AddRow(
				appID, applicantID, "StoneLark", mcUUID, "Excited to join the SMP!",
				nowTS, ApplicationStatusPending, pgtype.Text{}, pgtype.Text{}, pgtype.UUID{},
				pgtype.Timestamptz{}, nowTS, nowTS,
			),
		)
		pool.ExpectQuery("GetUserByIDForUpdate").WithArgs(applicantID).WillReturnRows(
			pgxmock.NewRows(userCols).AddRow(
				applicantID, "555555555555555555", "stonelark_dc", pgtype.Text{}, pgtype.Text{},
				auth.RoleApplicant, pgtype.UUID{}, pgtype.Text{}, nowTS, nowTS,
			),
		)
		pool.ExpectQuery("GetPlayerRecordByUsername").WithArgs("StoneLark").WillReturnError(pgx.ErrNoRows)
		pool.ExpectQuery("GetPlayerByMinecraftID").WithArgs(mcUUID).WillReturnError(pgx.ErrNoRows)
		pool.ExpectQuery("CreatePlayer").
			WithArgs(pgxmock.AnyArg(), mcUUID, "StoneLark", nowTS, nowTS).
			WillReturnRows(pgxmock.NewRows([]string{"player_id", "minecraft_id", "username"}).AddRow(playerID, mcUUID, "StoneLark"))
		pool.ExpectQuery("GetUserByPlayerID").WithArgs(playerID).WillReturnError(pgx.ErrNoRows)
		pool.ExpectQuery("UpdateUserAdminFields").
			WithArgs(applicantID, auth.RoleMember, playerID, nowTS).
			WillReturnRows(pgxmock.NewRows(userCols).AddRow(
				applicantID, "555555555555555555", "stonelark_dc", pgtype.Text{}, pgtype.Text{},
				auth.RoleMember, playerID, pgtype.Text{}, nowTS, nowTS,
			))
		pool.ExpectQuery("ApproveApplication").
			WithArgs(appID, "StoneLark", mcUUID, pgtype.Text{}, pgtype.Text{String: "Whitelisted on server", Valid: true}, adminID, nowTS).
			WillReturnRows(pgxmock.NewRows(appCols).AddRow(
				appID, applicantID, "StoneLark", mcUUID, "Excited to join the SMP!",
				nowTS, ApplicationStatusApproved, pgtype.Text{}, pgtype.Text{String: "Whitelisted on server", Valid: true}, adminID,
				nowTS, nowTS, nowTS,
			))
		pool.ExpectExec("INSERT INTO bot_notifications").
			WithArgs(pgxmock.AnyArg(), NotificationKindApplicationApproved, pgtype.Text{String: "application_approved:" + auth.FormatUUID(appID), Valid: true}, pgxmock.AnyArg(), nowTS).
			WillReturnResult(pgxmock.NewResult("INSERT", 1))
		pool.ExpectQuery("GetAdminApplicationByID").WithArgs(appID).WillReturnRows(
			pgxmock.NewRows(adminAppCols).AddRow(
				appID, applicantID, "StoneLark", mcUUID, "Excited to join the SMP!",
				nowTS, ApplicationStatusApproved, pgtype.Text{}, pgtype.Text{String: "Whitelisted on server", Valid: true}, adminID,
				nowTS, nowTS, nowTS,
				"555555555555555555", "stonelark_dc", pgtype.Text{}, pgtype.Text{}, auth.RoleMember,
				pgtype.Text{String: "spizl_dc", Valid: true}, pgtype.Text{String: "Spizl", Valid: true},
			),
		)
		pool.ExpectQuery("GetUserByID").WithArgs(applicantID).WillReturnRows(
			pgxmock.NewRows(fullUserCols).AddRow(
				applicantID, "555555555555555555", "stonelark_dc", pgtype.Text{}, pgtype.Text{},
				auth.RoleMember, playerID, pgtype.Text{}, nowTS, nowTS,
				mcUUID, pgtype.Text{String: "StoneLark", Valid: true},
			),
		)

		req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/applications/"+auth.FormatUUID(appID)+"/approve", strings.NewReader(`{"adminNote":"Whitelisted on server"}`))
		req.SetPathValue("applicationId", auth.FormatUUID(appID))
		req = req.WithContext(auth.WithUser(req.Context(), &auth.SessionUser{UserID: adminID, Role: auth.RoleAdmin}))
		rec := httptest.NewRecorder()
		h.ApproveApplicationHandler(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("approve status = %d, want 200 (body=%s)", rec.Code, rec.Body.String())
		}
		var resp struct {
			Application AdminApplication `json:"application"`
			Member      AccountProfile   `json:"member"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode approve response: %v", err)
		}
		if resp.Application.Status != ApplicationStatusApproved || resp.Member.Role != auth.RoleMember || resp.Member.Player == nil || resp.Member.Player.Username != "StoneLark" {
			t.Fatalf("unexpected approve response: %+v", resp)
		}
	})

	t.Run("denies pending application with reason and enqueues denied alert", func(t *testing.T) {
		pool, queries, logger := newMockQueries(t)
		notifier := NewBotNotifier(queries, logger)
		h := NewApplicationsHandler(queries, nil, nil, nil, stubMojang{}, notifier, logger)
		now := time.Date(2026, 12, 9, 17, 0, 0, 0, time.UTC)
		h.now = func() time.Time { return now }
		nowTS := pgtype.Timestamptz{Time: now, Valid: true}

		adminID, _ := auth.NewUUID()
		applicantID, _ := auth.NewUUID()
		appID, _ := auth.NewUUID()

		appCols := []string{
			"application_id", "user_id", "minecraft_username", "minecraft_uuid", "introduction",
			"rules_accepted_at", "status", "decision_reason", "admin_note", "reviewed_by",
			"reviewed_at", "created_at", "updated_at",
		}
		fullUserCols := []string{
			"user_id", "discord_id", "discord_username", "discord_global_name", "discord_avatar",
			"role", "player_id", "theme_preference", "created_at", "updated_at",
			"minecraft_id", "player_username",
		}
		adminAppCols := append(append([]string{}, appCols...),
			"discord_id", "discord_username", "discord_global_name", "discord_avatar", "user_role",
			"reviewer_discord_username", "reviewer_discord_global_name",
		)

		pool.ExpectQuery("GetApplicationByIDForUpdate").WithArgs(appID).WillReturnRows(
			pgxmock.NewRows(appCols).AddRow(
				appID, applicantID, "StrangerMC", pgtype.UUID{}, "Random intro message.",
				nowTS, ApplicationStatusPending, pgtype.Text{}, pgtype.Text{}, pgtype.UUID{},
				pgtype.Timestamptz{}, nowTS, nowTS,
			),
		)
		pool.ExpectQuery("GetUserByID").WithArgs(applicantID).WillReturnRows(
			pgxmock.NewRows(fullUserCols).AddRow(
				applicantID, "666666666666666666", "stranger_dc", pgtype.Text{}, pgtype.Text{},
				auth.RoleApplicant, pgtype.UUID{}, pgtype.Text{}, nowTS, nowTS,
				pgtype.UUID{}, pgtype.Text{},
			),
		)
		pool.ExpectQuery("DenyApplication").
			WithArgs(appID, pgtype.Text{String: "Please tell us who referred you.", Valid: true}, pgtype.Text{String: "No mutuals", Valid: true}, adminID, nowTS).
			WillReturnRows(pgxmock.NewRows(appCols).AddRow(
				appID, applicantID, "StrangerMC", pgtype.UUID{}, "Random intro message.",
				nowTS, ApplicationStatusDenied, pgtype.Text{String: "Please tell us who referred you.", Valid: true}, pgtype.Text{String: "No mutuals", Valid: true}, adminID,
				nowTS, nowTS, nowTS,
			))
		pool.ExpectExec("INSERT INTO bot_notifications").
			WithArgs(pgxmock.AnyArg(), NotificationKindApplicationDenied, pgtype.Text{String: "application_denied:" + auth.FormatUUID(appID), Valid: true}, pgxmock.AnyArg(), nowTS).
			WillReturnResult(pgxmock.NewResult("INSERT", 1))
		pool.ExpectQuery("GetAdminApplicationByID").WithArgs(appID).WillReturnRows(
			pgxmock.NewRows(adminAppCols).AddRow(
				appID, applicantID, "StrangerMC", pgtype.UUID{}, "Random intro message.",
				nowTS, ApplicationStatusDenied, pgtype.Text{String: "Please tell us who referred you.", Valid: true}, pgtype.Text{String: "No mutuals", Valid: true}, adminID,
				nowTS, nowTS, nowTS,
				"666666666666666666", "stranger_dc", pgtype.Text{}, pgtype.Text{}, auth.RoleApplicant,
				pgtype.Text{String: "spizl_dc", Valid: true}, pgtype.Text{String: "Spizl", Valid: true},
			),
		)

		req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/applications/"+auth.FormatUUID(appID)+"/deny", strings.NewReader(
			`{"decisionReason":"Please tell us who referred you.","adminNote":"No mutuals"}`,
		))
		req.SetPathValue("applicationId", auth.FormatUUID(appID))
		req = req.WithContext(auth.WithUser(req.Context(), &auth.SessionUser{UserID: adminID, Role: auth.RoleAdmin}))
		rec := httptest.NewRecorder()
		h.DenyApplicationHandler(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("deny status = %d, want 200 (body=%s)", rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), `"status":"denied"`) || !strings.Contains(rec.Body.String(), `"Please tell us who referred you."`) {
			t.Fatalf("unexpected deny body: %s", rec.Body.String())
		}
	})

	t.Run("blocks approval when applicant is already linked to a different player", func(t *testing.T) {
		pool, queries, logger := newMockQueries(t)
		h := NewApplicationsHandler(queries, nil, nil, nil, stubMojang{}, nil, logger)
		now := time.Date(2026, 12, 9, 17, 30, 0, 0, time.UTC)
		nowTS := pgtype.Timestamptz{Time: now, Valid: true}

		adminID, _ := auth.NewUUID()
		applicantID, _ := auth.NewUUID()
		appID, _ := auth.NewUUID()
		existingPlayerID, _ := auth.NewUUID()
		newPlayerID, _ := auth.NewUUID()
		mcUUID, _ := auth.ParseUUID("10000000-0000-0000-0000-000000000888")

		appCols := []string{
			"application_id", "user_id", "minecraft_username", "minecraft_uuid", "introduction",
			"rules_accepted_at", "status", "decision_reason", "admin_note", "reviewed_by",
			"reviewed_at", "created_at", "updated_at",
		}
		userCols := []string{
			"user_id", "discord_id", "discord_username", "discord_global_name", "discord_avatar",
			"role", "player_id", "theme_preference", "created_at", "updated_at",
		}

		pool.ExpectQuery("GetApplicationByID").WithArgs(appID).WillReturnRows(
			pgxmock.NewRows(appCols).AddRow(
				appID, applicantID, "SecondAccount", mcUUID, "Applying with a second MC account.",
				nowTS, ApplicationStatusPending, pgtype.Text{}, pgtype.Text{}, pgtype.UUID{},
				pgtype.Timestamptz{}, nowTS, nowTS,
			),
		)
		pool.ExpectQuery("GetApplicationByIDForUpdate").WithArgs(appID).WillReturnRows(
			pgxmock.NewRows(appCols).AddRow(
				appID, applicantID, "SecondAccount", mcUUID, "Applying with a second MC account.",
				nowTS, ApplicationStatusPending, pgtype.Text{}, pgtype.Text{}, pgtype.UUID{},
				pgtype.Timestamptz{}, nowTS, nowTS,
			),
		)
		pool.ExpectQuery("GetUserByIDForUpdate").WithArgs(applicantID).WillReturnRows(
			pgxmock.NewRows(userCols).AddRow(
				applicantID, "888888888888888888", "multi_dc", pgtype.Text{}, pgtype.Text{},
				auth.RoleApplicant, existingPlayerID, pgtype.Text{}, nowTS, nowTS,
			),
		)
		pool.ExpectQuery("GetPlayerRecordByUsername").WithArgs("SecondAccount").WillReturnRows(
			pgxmock.NewRows([]string{"player_id", "minecraft_id", "username"}).AddRow(newPlayerID, mcUUID, "SecondAccount"),
		)
		pool.ExpectQuery("GetUserByPlayerID").WithArgs(newPlayerID).WillReturnError(pgx.ErrNoRows)

		req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/applications/"+auth.FormatUUID(appID)+"/approve", strings.NewReader(`{}`))
		req.SetPathValue("applicationId", auth.FormatUUID(appID))
		req = req.WithContext(auth.WithUser(req.Context(), &auth.SessionUser{UserID: adminID, Role: auth.RoleAdmin}))
		rec := httptest.NewRecorder()
		h.ApproveApplicationHandler(rec, req)

		if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "applicant_already_linked") {
			t.Fatalf("overwrite guard status = %d body = %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("blocks promoting an applicant in Members tab while they have a pending application", func(t *testing.T) {
		pool, queries, logger := newMockQueries(t)
		adminH := NewAdminHandler(queries, nil, stubMojang{}, logger)
		now := time.Date(2026, 12, 9, 18, 0, 0, 0, time.UTC)

		adminID, _ := auth.NewUUID()
		applicantID, _ := auth.NewUUID()
		userCols := []string{
			"user_id", "discord_id", "discord_username", "discord_global_name", "discord_avatar",
			"role", "player_id", "theme_preference", "created_at", "updated_at",
		}

		pool.ExpectQuery("GetUserByIDForUpdate").WithArgs(applicantID).WillReturnRows(
			pgxmock.NewRows(userCols).AddRow(
				applicantID, "999999999999999999", "pending_dc", pgtype.Text{}, pgtype.Text{},
				auth.RoleApplicant, pgtype.UUID{}, pgtype.Text{}, now, now,
			),
		)
		pool.ExpectQuery("HasPendingApplicationByUserID").WithArgs(applicantID).WillReturnRows(
			pgxmock.NewRows([]string{"exists"}).AddRow(true),
		)

		req := httptest.NewRequest(http.MethodPatch, "/api/v1/admin/members/"+auth.FormatUUID(applicantID), strings.NewReader(`{"role":"member"}`))
		req.SetPathValue("userId", auth.FormatUUID(applicantID))
		req = req.WithContext(auth.WithUser(req.Context(), &auth.SessionUser{UserID: adminID, Role: auth.RoleAdmin}))
		rec := httptest.NewRecorder()
		adminH.UpdateMemberHandler(rec, req)

		if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "pending_application_exists") {
			t.Fatalf("member promotion guard status = %d body = %s", rec.Code, rec.Body.String())
		}
	})
}
