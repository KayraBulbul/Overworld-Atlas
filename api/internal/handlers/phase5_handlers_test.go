package handlers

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

	"github.com/KayraBulbul/Overworld-Atlas/api/internal/auth"
	"github.com/KayraBulbul/Overworld-Atlas/api/internal/mojang"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/pashagolub/pgxmock/v4"
)

func TestSlugifyAndExcerptHelpers(t *testing.T) {
	if got := slugifyTitle("  The Great Bridge of 2026!  "); got != "the-great-bridge-of-2026" {
		t.Fatalf("slugifyTitle = %q", got)
	}
	if got := slugifyTitle("New"); got != "new-entry" {
		t.Fatalf("reserved slug 'New' = %q, want new-entry", got)
	}
	if got := slugifyTitle("!!!"); got != "entry" {
		t.Fatalf("punctuation-only slug = %q, want entry", got)
	}
	if got := sanitizeNextPath("https://evil.example/pwn"); got != "/account" {
		t.Fatalf("sanitizeNextPath absolute URL = %q, want /account", got)
	}
	if got := sanitizeNextPath("//evil.example/pwn"); got != "/account" {
		t.Fatalf("sanitizeNextPath protocol-relative = %q, want /account", got)
	}
	if got := sanitizeNextPath("/stories/new?draft=1"); got != "/stories/new?draft=1" {
		t.Fatalf("sanitizeNextPath valid relative = %q", got)
	}

	excerpt := deriveExcerpt("First paragraph with plenty of words.\n\nSecond paragraph ignored.", 25)
	if !strings.HasSuffix(excerpt, "...") || strings.Contains(excerpt, "Second") {
		t.Fatalf("unexpected excerpt: %q", excerpt)
	}
}

type stubDiscordOAuth struct {
	enabled     bool
	user        auth.DiscordUser
	exchangeErr error
	fetchErr    error
}

func (s *stubDiscordOAuth) Enabled() bool { return s.enabled }

func (s *stubDiscordOAuth) AuthorizeURL(state, challenge string) string {
	return "https://discord.com/oauth2/authorize?state=" + url.QueryEscape(state) + "&code_challenge=" + url.QueryEscape(challenge)
}

func (s *stubDiscordOAuth) ExchangeCode(_ context.Context, _, _ string) (string, error) {
	if s.exchangeErr != nil {
		return "", s.exchangeErr
	}
	return "tok", nil
}

func (s *stubDiscordOAuth) FetchCurrentUser(_ context.Context, _ string) (auth.DiscordUser, error) {
	if s.fetchErr != nil {
		return auth.DiscordUser{}, s.fetchErr
	}
	return s.user, nil
}

func TestDiscordOAuthCallbackRejectsUnrecognizedUser(t *testing.T) {
	pool, queries, logger := newMockQueries(t)
	sessions := auth.NewSessionManager(queries, logger, 30*24*time.Hour, true)
	discord := &stubDiscordOAuth{
		enabled: true,
		user:    auth.DiscordUser{ID: "555555555555555555", Username: "stranger"},
	}
	h := NewAuthHandler(queries, sessions, discord, "https://wemissher.com", map[string]struct{}{}, logger)

	// Step 1: Login initiates redirect & sets OAuth state cookie.
	loginRec := httptest.NewRecorder()
	h.DiscordLoginHandler(loginRec, httptest.NewRequest(http.MethodGet, "/api/v1/auth/discord/login?next=/stories/new", nil))
	if loginRec.Code != http.StatusFound {
		t.Fatalf("login status = %d, want 302", loginRec.Code)
	}
	loc, err := url.Parse(loginRec.Header().Get("Location"))
	if err != nil {
		t.Fatalf("parse location: %v", err)
	}
	state := loc.Query().Get("state")
	cookies := loginRec.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != "__Host-oa_oauth" || cookies[0].Domain != "" {
		t.Fatalf("unexpected oauth cookies: %+v", cookies)
	}

	// Step 2: Callback finds no user and redirects to Join flow without creating any row.
	pool.ExpectQuery("GetUserByDiscordID").WithArgs("555555555555555555").WillReturnError(pgx.ErrNoRows)

	cbReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/discord/callback?code=code123&state="+url.QueryEscape(state), nil)
	cbReq.AddCookie(cookies[0])
	cbRec := httptest.NewRecorder()
	h.DiscordCallbackHandler(cbRec, cbReq)

	if cbRec.Code != http.StatusFound {
		t.Fatalf("callback status = %d, want 302", cbRec.Code)
	}
	if got := cbRec.Header().Get("Location"); got != "https://wemissher.com/?join=no_account" {
		t.Fatalf("redirect = %q, want join=no_account", got)
	}
	// Ensure no session cookie was issued (only cleared oauth cookie).
	for _, c := range cbRec.Result().Cookies() {
		if c.Name == sessions.SessionCookieName() {
			t.Fatalf("unexpected session cookie set for unrecognized user: %+v", c)
		}
	}
}

type stubMojang struct {
	profile mojang.Profile
	err     error
}

func (s stubMojang) LookupProfile(_ context.Context, _ string) (mojang.Profile, error) {
	return s.profile, s.err
}

func TestStoryAndEventAuthoringPermissions(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	_, queries, _ := newMockQueries(t)
	sh := NewStoryHandler(queries, logger)
	eh := NewEventsHandler(queries, logger)

	// Member without linked player gets 403 player_link_required.
	unlinkedUser := &auth.SessionUser{
		Role: auth.RoleMember,
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/stories", strings.NewReader(`{"title":"Test","body":"Long enough story body"}`))
	req = req.WithContext(auth.WithUser(req.Context(), unlinkedUser))
	rec := httptest.NewRecorder()
	sh.CreateStoryHandler(rec, req)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "player_link_required") {
		t.Fatalf("unlinked story create status=%d body=%s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodPost, "/api/v1/events", strings.NewReader(`{"title":"Raid","description":"Long enough description","startDate":"2026-12-20T10:00:00Z"}`))
	req = req.WithContext(auth.WithUser(req.Context(), unlinkedUser))
	rec = httptest.NewRecorder()
	eh.CreateEventHandler(rec, req)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "player_link_required") {
		t.Fatalf("unlinked event create status=%d body=%s", rec.Code, rec.Body.String())
	}

	// Event endDate <= startDate fails validation.
	playerID, _ := auth.NewUUID()
	mcID, _ := auth.NewUUID()
	linkedUser := &auth.SessionUser{
		Role:              auth.RoleMember,
		PlayerID:          playerID,
		MinecraftID:       mcID,
		MinecraftUsername: "Spizl",
	}
	req = httptest.NewRequest(http.MethodPost, "/api/v1/events", strings.NewReader(`{"title":"Raid","description":"Long enough description","startDate":"2026-12-20T10:00:00Z","endDate":"2026-12-20T09:00:00Z"}`))
	req = req.WithContext(auth.WithUser(req.Context(), linkedUser))
	rec = httptest.NewRecorder()
	eh.CreateEventHandler(rec, req)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "End date must be after start date") {
		t.Fatalf("invalid end date status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestAdminSelfDemotionGuard(t *testing.T) {
	pool, queries, logger := newMockQueries(t)
	h := NewAdminHandler(queries, nil, stubMojang{}, logger)

	adminID, _ := auth.NewUUID()
	userCols := []string{
		"user_id", "discord_id", "discord_username", "discord_global_name", "discord_avatar",
		"role", "player_id", "theme_preference", "created_at", "updated_at",
	}
	now := time.Now().UTC()
	pool.ExpectQuery("GetUserByIDForUpdate").WithArgs(adminID).WillReturnRows(
		pgxmock.NewRows(userCols).AddRow(
			adminID, "123456789012345678", "spizl", nil, nil,
			auth.RoleAdmin, pgtype.UUID{}, pgtype.Text{}, now, now,
		),
	)

	req := httptest.NewRequest(http.MethodPatch, "/api/v1/admin/members/"+auth.FormatUUID(adminID), strings.NewReader(`{"role":"member"}`))
	req.SetPathValue("userId", auth.FormatUUID(adminID))
	req = req.WithContext(auth.WithUser(req.Context(), &auth.SessionUser{
		UserID: adminID,
		Role:   auth.RoleAdmin,
	}))
	rec := httptest.NewRecorder()
	h.UpdateMemberHandler(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("self demotion status = %d, want 400 (body=%s)", rec.Code, rec.Body.String())
	}
	var payload map[string]map[string]string
	_ = json.Unmarshal(rec.Body.Bytes(), &payload)
	if payload["error"]["code"] != "cannot_demote_self" {
		t.Fatalf("error code = %q, want cannot_demote_self", payload["error"]["code"])
	}
}

func TestAccountLinkAndUnlinkMinecraft(t *testing.T) {
	t.Run("rejects invalid username and unknown mojang profile", func(t *testing.T) {
		pool, queries, logger := newMockQueries(t)
		h := NewAccountHandler(queries, nil, stubMojang{err: mojang.ErrNotFound}, logger)
		userID, _ := auth.NewUUID()
		sessionUser := &auth.SessionUser{UserID: userID, Role: auth.RoleMember}

		// Invalid username
		req := httptest.NewRequest(http.MethodPost, "/api/v1/account/minecraft", strings.NewReader(`{"minecraftUsername":"bad name!"}`))
		req = req.WithContext(auth.WithUser(req.Context(), sessionUser))
		rec := httptest.NewRecorder()
		h.LinkMinecraftHandler(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("invalid username status = %d, want 400 (body=%s)", rec.Code, rec.Body.String())
		}

		// Unknown Mojang username
		pool.ExpectQuery("GetPlayerRecordByUsername").WithArgs("GhostPlayer").WillReturnError(pgx.ErrNoRows)
		req = httptest.NewRequest(http.MethodPost, "/api/v1/account/minecraft", strings.NewReader(`{"minecraftUsername":"GhostPlayer"}`))
		req = req.WithContext(auth.WithUser(req.Context(), sessionUser))
		rec = httptest.NewRecorder()
		h.LinkMinecraftHandler(rec, req)
		if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "minecraft_player_not_found") {
			t.Fatalf("missing mojang player status = %d body = %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("forbids applicant role from self-linking or unlinking", func(t *testing.T) {
		_, queries, logger := newMockQueries(t)
		h := NewAccountHandler(queries, nil, stubMojang{}, logger)
		userID, _ := auth.NewUUID()
		applicantUser := &auth.SessionUser{UserID: userID, Role: auth.RoleApplicant}

		req := httptest.NewRequest(http.MethodPost, "/api/v1/account/minecraft", strings.NewReader(`{"minecraftUsername":"MossByte"}`))
		req = req.WithContext(auth.WithUser(req.Context(), applicantUser))
		rec := httptest.NewRecorder()
		h.LinkMinecraftHandler(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("applicant link status = %d, want 403 (body=%s)", rec.Code, rec.Body.String())
		}

		unlinkReq := httptest.NewRequest(http.MethodDelete, "/api/v1/account/minecraft", nil)
		unlinkReq = unlinkReq.WithContext(auth.WithUser(unlinkReq.Context(), applicantUser))
		unlinkRec := httptest.NewRecorder()
		h.UnlinkMinecraftHandler(unlinkRec, unlinkReq)
		if unlinkRec.Code != http.StatusForbidden {
			t.Fatalf("applicant unlink status = %d, want 403 (body=%s)", unlinkRec.Code, unlinkRec.Body.String())
		}
	})

	t.Run("links via mojang and unlinks for member role", func(t *testing.T) {
		pool, queries, logger := newMockQueries(t)
		mcUUID, _ := auth.ParseUUID("10000000-0000-0000-0000-000000000222")
		h := NewAccountHandler(queries, nil, stubMojang{profile: mojang.Profile{ID: mcUUID, Name: "MossByte"}}, logger)

		userID, _ := auth.NewUUID()
		playerID, _ := auth.NewUUID()
		now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
		h.now = func() time.Time { return now }

		userCols := []string{
			"user_id", "discord_id", "discord_username", "discord_global_name", "discord_avatar",
			"role", "player_id", "theme_preference", "created_at", "updated_at",
		}
		fullUserCols := append(append([]string{}, userCols...), "minecraft_id", "player_username")

		// Link flow for an unlinked member
		pool.ExpectQuery("GetPlayerRecordByUsername").WithArgs("mossbyte").WillReturnError(pgx.ErrNoRows)
		pool.ExpectQuery("GetUserByIDForUpdate").WithArgs(userID).WillReturnRows(
			pgxmock.NewRows(userCols).AddRow(
				userID, "222222222222222222", "moss_dc", nil, nil,
				auth.RoleMember, pgtype.UUID{}, pgtype.Text{}, now, now,
			),
		)
		pool.ExpectQuery("GetPlayerRecordByUsername").WithArgs("MossByte").WillReturnError(pgx.ErrNoRows)
		pool.ExpectQuery("GetPlayerByMinecraftID").WithArgs(mcUUID).WillReturnError(pgx.ErrNoRows)
		pool.ExpectQuery("CreatePlayer").
			WithArgs(pgxmock.AnyArg(), mcUUID, "MossByte", pgtype.Timestamptz{Time: now, Valid: true}, pgtype.Timestamptz{Time: now, Valid: true}).
			WillReturnRows(pgxmock.NewRows([]string{"player_id", "minecraft_id", "username"}).AddRow(playerID, mcUUID, "MossByte"))
		pool.ExpectQuery("GetUserByPlayerID").WithArgs(playerID).WillReturnError(pgx.ErrNoRows)
		pool.ExpectQuery("UpdateUserPlayerID").
			WithArgs(userID, playerID, pgtype.Timestamptz{Time: now, Valid: true}).
			WillReturnRows(pgxmock.NewRows([]string{"user_id", "player_id", "updated_at"}).AddRow(userID, playerID, now))
		pool.ExpectQuery("GetUserByID").WithArgs(userID).WillReturnRows(
			pgxmock.NewRows(fullUserCols).AddRow(
				userID, "222222222222222222", "moss_dc", nil, nil,
				auth.RoleMember, playerID, pgtype.Text{}, now, now,
				mcUUID, pgtype.Text{String: "MossByte", Valid: true},
			),
		)

		req := httptest.NewRequest(http.MethodPost, "/api/v1/account/minecraft", strings.NewReader(`{"minecraftUsername":"mossbyte"}`))
		req = req.WithContext(auth.WithUser(req.Context(), &auth.SessionUser{UserID: userID, Role: auth.RoleMember}))
		rec := httptest.NewRecorder()
		h.LinkMinecraftHandler(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("link status = %d, want 200 (body=%s)", rec.Code, rec.Body.String())
		}
		var linkedResp struct {
			User AccountProfile `json:"user"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &linkedResp); err != nil {
			t.Fatalf("decode link response: %v", err)
		}
		if linkedResp.User.Player == nil || linkedResp.User.Player.Username != "MossByte" {
			t.Fatalf("expected linked player MossByte, got %+v", linkedResp.User.Player)
		}

		// Unlink flow
		pool.ExpectQuery("GetUserByIDForUpdate").WithArgs(userID).WillReturnRows(
			pgxmock.NewRows(userCols).AddRow(
				userID, "222222222222222222", "moss_dc", nil, nil,
				auth.RoleMember, playerID, pgtype.Text{}, now, now,
			),
		)
		pool.ExpectQuery("UpdateUserPlayerID").
			WithArgs(userID, pgtype.UUID{}, pgtype.Timestamptz{Time: now, Valid: true}).
			WillReturnRows(pgxmock.NewRows([]string{"user_id", "player_id", "updated_at"}).AddRow(userID, pgtype.UUID{}, now))
		pool.ExpectQuery("GetUserByID").WithArgs(userID).WillReturnRows(
			pgxmock.NewRows(fullUserCols).AddRow(
				userID, "222222222222222222", "moss_dc", nil, nil,
				auth.RoleMember, pgtype.UUID{}, pgtype.Text{}, now, now,
				pgtype.UUID{}, pgtype.Text{},
			),
		)

		unlinkReq := httptest.NewRequest(http.MethodDelete, "/api/v1/account/minecraft", nil)
		unlinkReq = unlinkReq.WithContext(auth.WithUser(unlinkReq.Context(), &auth.SessionUser{
			UserID:            userID,
			Role:              auth.RoleMember,
			PlayerID:          playerID,
			MinecraftID:       mcUUID,
			MinecraftUsername: "MossByte",
		}))
		unlinkRec := httptest.NewRecorder()
		h.UnlinkMinecraftHandler(unlinkRec, unlinkReq)

		if unlinkRec.Code != http.StatusOK {
			t.Fatalf("unlink status = %d, want 200 (body=%s)", unlinkRec.Code, unlinkRec.Body.String())
		}
		var unlinkedResp struct {
			User AccountProfile `json:"user"`
		}
		if err := json.Unmarshal(unlinkRec.Body.Bytes(), &unlinkedResp); err != nil {
			t.Fatalf("decode unlink response: %v", err)
		}
		if unlinkedResp.User.Player != nil || unlinkedResp.User.CanAuthor {
			t.Fatalf("expected unlinked user with canAuthor=false, got %+v", unlinkedResp.User)
		}
	})

	t.Run("rejects player already linked to another user", func(t *testing.T) {
		pool, queries, logger := newMockQueries(t)
		h := NewAccountHandler(queries, nil, stubMojang{}, logger)

		userID, _ := auth.NewUUID()
		otherUserID, _ := auth.NewUUID()
		playerID, _ := auth.NewUUID()
		mcUUID, _ := auth.ParseUUID("10000000-0000-0000-0000-000000000333")
		now := time.Now().UTC()
		userCols := []string{
			"user_id", "discord_id", "discord_username", "discord_global_name", "discord_avatar",
			"role", "player_id", "theme_preference", "created_at", "updated_at",
		}

		pool.ExpectQuery("GetPlayerRecordByUsername").WithArgs("Spizl").WillReturnRows(
			pgxmock.NewRows([]string{"player_id", "minecraft_id", "username"}).AddRow(playerID, mcUUID, "Spizl"),
		)
		pool.ExpectQuery("GetUserByIDForUpdate").WithArgs(userID).WillReturnRows(
			pgxmock.NewRows(userCols).AddRow(
				userID, "333333333333333333", "member_dc", nil, nil,
				auth.RoleMember, pgtype.UUID{}, pgtype.Text{}, now, now,
			),
		)
		pool.ExpectQuery("GetPlayerRecordByUsername").WithArgs("Spizl").WillReturnRows(
			pgxmock.NewRows([]string{"player_id", "minecraft_id", "username"}).AddRow(playerID, mcUUID, "Spizl"),
		)
		pool.ExpectQuery("GetUserByPlayerID").WithArgs(playerID).WillReturnRows(
			pgxmock.NewRows([]string{"user_id", "discord_id", "role", "player_id"}).AddRow(otherUserID, "111111111111111111", auth.RoleAdmin, playerID),
		)

		req := httptest.NewRequest(http.MethodPost, "/api/v1/account/minecraft", strings.NewReader(`{"minecraftUsername":"Spizl"}`))
		req = req.WithContext(auth.WithUser(req.Context(), &auth.SessionUser{UserID: userID, Role: auth.RoleMember}))
		rec := httptest.NewRecorder()
		h.LinkMinecraftHandler(rec, req)

		if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "player_already_linked") {
			t.Fatalf("already linked player status = %d body = %s", rec.Code, rec.Body.String())
		}
	})
}
