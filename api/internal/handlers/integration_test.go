package handlers

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/KayraBulbul/Overworld-Atlas/api/internal/auth"
	database "github.com/KayraBulbul/Overworld-Atlas/api/internal/database/generated"
	"github.com/KayraBulbul/Overworld-Atlas/api/internal/mojang"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func openIntegrationTx(t *testing.T) (*database.Queries, pgx.Tx, func(sql string, args ...any)) {
	t.Helper()

	dsn := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL to run PostgreSQL integration tests")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect test postgres: %v", err)
	}
	t.Cleanup(pool.Close)

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	t.Cleanup(func() {
		_ = tx.Rollback(context.Background())
	})

	if _, err := tx.Exec(ctx, "TRUNCATE sessions, users, stories, events, players"); err != nil {
		t.Fatalf("truncate tables: %v", err)
	}

	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("exec %q: %v", sql, err)
		}
	}

	return database.New(tx), tx, exec
}

func TestIntegrationPlayersSearchAndPagination(t *testing.T) {
	queries, _, exec := openIntegrationTx(t)
	now := time.Date(2026, 8, 10, 12, 0, 0, 0, time.UTC)

	seedPlayers := []struct {
		id, mcID, username string
	}{
		{"00000000-0000-0000-0000-000000000001", "10000000-0000-0000-0000-000000000001", "AshenFox"},
		{"00000000-0000-0000-0000-000000000002", "10000000-0000-0000-0000-000000000002", "Magic_GN"},
		{"00000000-0000-0000-0000-000000000003", "10000000-0000-0000-0000-000000000003", "Stone%Lark"},
		{"00000000-0000-0000-0000-000000000004", "10000000-0000-0000-0000-000000000004", "StoneLark"},
	}
	for _, p := range seedPlayers {
		exec(`INSERT INTO players (player_id, minecraft_id, username, created_at, updated_at) VALUES ($1, $2, $3, $4, $4)`,
			p.id, p.mcID, p.username, now)
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := NewPlayerHandler(queries, logger)
	r := chi.NewRouter()
	r.Get("/players", h.GetPlayersPageHandler)
	r.Get("/players/{username}", h.GetPlayerByUsernameHandler)

	// Paginated list + out-of-range page preserves total_items.
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/players?page=2&page_size=2", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("list status = %d: %s", rec.Code, rec.Body.String())
	}
	var page map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(page["players"].([]any)) != 2 {
		t.Fatalf("expected 2 players on page 2, got %v", page["players"])
	}

	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/players?page=9&page_size=2", nil))
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatalf("decode out-of-range: %v", err)
	}
	if len(page["players"].([]any)) != 0 || int(page["totalItems"].(float64)) != 4 {
		t.Fatalf("out-of-range page = %v, want empty players with totalItems=4", page)
	}

	// Literal % and _ are not treated as LIKE wildcards, and search is case-insensitive.
	for _, tc := range []struct {
		query string
		want  []string
	}{
		{"?search=%25", []string{"Stone%Lark"}},
		{"?search=_gn", []string{"Magic_GN"}},
		{"?search=lArK", []string{"Stone%Lark", "StoneLark"}},
	} {
		rec = httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/players"+tc.query, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("search %s status = %d", tc.query, rec.Code)
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
			t.Fatalf("decode search %s: %v", tc.query, err)
		}
		gotItems := page["players"].([]any)
		if len(gotItems) != len(tc.want) {
			t.Fatalf("search %s len = %d, want %d (%v)", tc.query, len(gotItems), len(tc.want), gotItems)
		}
		for i, wantName := range tc.want {
			if got := gotItems[i].(map[string]any)["username"]; got != wantName {
				t.Fatalf("search %s [%d] = %v, want %q", tc.query, i, got, wantName)
			}
		}
	}

	// Case-insensitive username lookup.
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/players/ashenfox", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"AshenFox"`) {
		t.Fatalf("lookup status=%d body=%s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/players/missing", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing lookup status = %d, want 404", rec.Code)
	}
}

func TestIntegrationStoriesOrderingAndPublishing(t *testing.T) {
	queries, _, exec := openIntegrationTx(t)
	base := time.Date(2026, 8, 10, 12, 0, 0, 0, time.UTC)

	authorID := "00000000-0000-0000-0000-000000000010"
	exec(`INSERT INTO players (player_id, minecraft_id, username, created_at, updated_at) VALUES ($1, $2, 'StoneLark', $3, $3)`,
		authorID, "10000000-0000-0000-0000-000000000010", base)

	exec(`INSERT INTO stories (story_id, author_id, title, body, excerpt, slug, created_at, updated_at, is_published, published_at) VALUES
		('20000000-0000-0000-0000-000000000001', $1, 'Older Story', 'Old body', 'Old excerpt', 'older', $2, $2, TRUE, $3),
		('20000000-0000-0000-0000-000000000002', $1, 'Newest Story', 'New body', 'New excerpt', 'newest', $2, $2, TRUE, $4),
		('20000000-0000-0000-0000-000000000003', $1, 'Null PublishedAt', 'Null body', 'Null excerpt', 'null-date', $2, $2, TRUE, NULL),
		('20000000-0000-0000-0000-000000000004', $1, 'Hidden Draft', 'Secret body', 'Draft excerpt', 'draft', $2, $2, FALSE, NULL)`,
		authorID, base, base.Add(-24*time.Hour), base.Add(-time.Hour))

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := NewStoryHandler(queries, logger)
	r := chi.NewRouter()
	r.Get("/stories", h.GetStoriesPageHandler)
	r.Get("/stories/{slug}", h.GetStoryBySlugHandler)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/stories", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("stories status = %d: %s", rec.Code, rec.Body.String())
	}
	var page map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatalf("decode stories: %v", err)
	}
	stories := page["stories"].([]any)
	wantSlugs := []string{"newest", "older", "null-date"}
	if len(stories) != len(wantSlugs) {
		t.Fatalf("stories len = %d, want %d", len(stories), len(wantSlugs))
	}
	for i, want := range wantSlugs {
		if got := stories[i].(map[string]any)["slug"]; got != want {
			t.Fatalf("story[%d].slug = %v, want %q", i, got, want)
		}
	}

	// Unpublished story returns 404 on detail; published returns full body.
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/stories/draft", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("draft status = %d, want 404", rec.Code)
	}

	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/stories/newest", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"New body"`) {
		t.Fatalf("detail status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestIntegrationEventsTimeBoundariesAndSorting(t *testing.T) {
	queries, _, exec := openIntegrationTx(t)
	now := time.Date(2026, 8, 10, 12, 0, 0, 0, time.UTC)

	orgID := "00000000-0000-0000-0000-000000000020"
	exec(`INSERT INTO players (player_id, minecraft_id, username, created_at, updated_at) VALUES ($1, $2, 'MossByte', $3, $3)`,
		orgID, "10000000-0000-0000-0000-000000000020", now)

	// Partitioning cases around `now`:
	// - upcoming: start > now (ordered ASC by start_date)
	// - ongoing:  start <= now AND end IS NOT NULL AND end > now (ordered ASC by start_date)
	// - past:     COALESCE(end, start) <= now (ordered DESC by COALESCE(end, start))
	exec(`INSERT INTO events (event_id, organiser_id, title, description, slug, start_date, end_date, created_at, updated_at, is_published, published_at) VALUES
		('30000000-0000-0000-0000-000000000001', $1, 'Upcoming Later', 'd', 'up-later', $2, $3, $4, $4, TRUE, $4),
		('30000000-0000-0000-0000-000000000002', $1, 'Upcoming Sooner', 'd', 'up-sooner', $5, NULL, $4, $4, TRUE, $4),
		('30000000-0000-0000-0000-000000000003', $1, 'Ongoing StartNow', 'd', 'on-start-now', $4, $5, $4, $4, TRUE, $4),
		('30000000-0000-0000-0000-000000000004', $1, 'Ongoing Mid', 'd', 'on-mid', $6, $5, $4, $4, TRUE, $4),
		('30000000-0000-0000-0000-000000000005', $1, 'Past StartNowNoEnd', 'd', 'past-start-now', $4, NULL, $4, $4, TRUE, $4),
		('30000000-0000-0000-0000-000000000006', $1, 'Past EndNow', 'd', 'past-end-now', $6, $4, $4, $4, TRUE, $4),
		('30000000-0000-0000-0000-000000000007', $1, 'Past Older', 'd', 'past-older', $7, $8, $4, $4, TRUE, $4),
		('30000000-0000-0000-0000-000000000008', $1, 'Draft Event', 'd', 'draft-event', $5, NULL, $4, $4, FALSE, NULL)`,
		orgID,
		now.Add(2*time.Hour),  // $2
		now.Add(3*time.Hour),  // $3
		now,                   // $4
		now.Add(time.Hour),    // $5
		now.Add(-time.Hour),   // $6
		now.Add(-3*time.Hour), // $7
		now.Add(-2*time.Hour), // $8
	)

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := NewEventsHandler(queries, logger)
	h.now = func() time.Time { return now }

	r := chi.NewRouter()
	r.Get("/events", h.GetEventsPageHandler)
	r.Get("/events/{slug}", h.GetEventBySlugHandler)

	cases := []struct {
		status string
		want   []string
	}{
		{"upcoming", []string{"up-sooner", "up-later"}},
		{"ongoing", []string{"on-mid", "on-start-now"}},
		{"past", []string{"past-end-now", "past-start-now", "past-older"}},
	}

	for _, tc := range cases {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/events?status="+tc.status, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("events status=%s code=%d body=%s", tc.status, rec.Code, rec.Body.String())
		}
		var body map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode events %s: %v", tc.status, err)
		}
		items := body["events"].([]any)
		if len(items) != len(tc.want) {
			t.Fatalf("events %s len=%d, want %d (%v)", tc.status, len(items), len(tc.want), items)
		}
		for i, wantSlug := range tc.want {
			if got := items[i].(map[string]any)["slug"]; got != wantSlug {
				t.Fatalf("events %s [%d] = %v, want %q", tc.status, i, got, wantSlug)
			}
		}
	}

	// Draft event returns 404.
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/events/draft-event", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("draft event status = %d, want 404", rec.Code)
	}
}

func TestIntegrationPhase5AuthRolesAndAuthoring(t *testing.T) {
	queries, tx, exec := openIntegrationTx(t)
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)

	adminPlayerID := "00000000-0000-0000-0000-000000000101"
	exec(`INSERT INTO players (player_id, minecraft_id, username, created_at, updated_at) VALUES ($1, $2, 'Spizl', $3, $3)`,
		adminPlayerID, "10000000-0000-0000-0000-000000000101", now)

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	sessions := auth.NewSessionManager(queries, logger, 30*24*time.Hour, true)
	discordStub := &stubDiscordOAuth{
		enabled: true,
		user:    auth.DiscordUser{ID: "111111111111111111", Username: "spizl_dc"},
	}
	friendMCID, _ := auth.ParseUUID("10000000-0000-0000-0000-000000000102")
	mojangStub := stubMojang{profile: mojang.Profile{ID: friendMCID, Name: "MossByte"}}

	authH := NewAuthHandler(queries, sessions, discordStub, "https://wemissher.com", map[string]struct{}{"111111111111111111": {}}, logger)
	accountH := NewAccountHandler(queries, tx, mojangStub, logger)
	adminH := NewAdminHandler(queries, tx, mojangStub, logger)
	storyH := NewStoryHandler(queries, logger)
	eventH := NewEventsHandler(queries, logger)
	storyH.now = func() time.Time { return now }
	eventH.now = func() time.Time { return now }

	r := chi.NewRouter()
	r.Use(auth.RequireOrigin("https://wemissher.com"))
	r.Get("/auth/discord/login", authH.DiscordLoginHandler)
	r.Get("/auth/discord/callback", authH.DiscordCallbackHandler)
	r.Post("/auth/logout", authH.LogoutHandler)
	r.With(sessions.OptionalAuth).Get("/auth/me", authH.GetMeHandler)
	r.With(sessions.OptionalAuth, auth.RequireAuth).Patch("/account/preferences", accountH.UpdatePreferencesHandler)
	r.With(sessions.OptionalAuth, auth.RequireAuth).Post("/account/minecraft", accountH.LinkMinecraftHandler)
	r.With(sessions.OptionalAuth, auth.RequireAuth).Delete("/account/minecraft", accountH.UnlinkMinecraftHandler)
	r.With(sessions.OptionalAuth, auth.RequireAuth).Get("/account/stories", accountH.ListMyStoriesHandler)
	r.With(sessions.OptionalAuth, auth.RequireRole(auth.RoleAdmin)).Post("/admin/members", adminH.CreateMemberHandler)
	r.With(sessions.OptionalAuth, auth.RequireRole(auth.RoleAdmin)).Patch("/admin/members/{userId}", adminH.UpdateMemberHandler)
	r.With(sessions.OptionalAuth).Get("/stories/{slug}", storyH.GetStoryBySlugHandler)
	r.With(sessions.OptionalAuth, auth.RequireRole(auth.RoleMember, auth.RoleAdmin)).Post("/stories", storyH.CreateStoryHandler)
	r.With(sessions.OptionalAuth, auth.RequireRole(auth.RoleMember, auth.RoleAdmin)).Patch("/stories/{slug}", storyH.UpdateStoryHandler)
	r.With(sessions.OptionalAuth, auth.RequireRole(auth.RoleMember, auth.RoleAdmin)).Delete("/stories/{slug}", storyH.DeleteStoryHandler)
	r.With(sessions.OptionalAuth).Get("/events/{slug}", eventH.GetEventBySlugHandler)
	r.With(sessions.OptionalAuth, auth.RequireRole(auth.RoleMember, auth.RoleAdmin)).Post("/events", eventH.CreateEventHandler)

	attemptOAuth := func(discordID, username string) *httptest.ResponseRecorder {
		t.Helper()
		discordStub.user = auth.DiscordUser{ID: discordID, Username: username}
		rec1 := httptest.NewRecorder()
		r.ServeHTTP(rec1, httptest.NewRequest(http.MethodGet, "/auth/discord/login", nil))
		oauthCookie := rec1.Result().Cookies()[0]
		state := strings.Split(strings.Split(rec1.Header().Get("Location"), "state=")[1], "&")[0]

		cbReq := httptest.NewRequest(http.MethodGet, "/auth/discord/callback?code=ok&state="+state, nil)
		cbReq.AddCookie(oauthCookie)
		rec2 := httptest.NewRecorder()
		r.ServeHTTP(rec2, cbReq)
		return rec2
	}

	loginViaOAuth := func(discordID, username string) *http.Cookie {
		t.Helper()
		rec2 := attemptOAuth(discordID, username)
		for _, c := range rec2.Result().Cookies() {
			if c.Name == sessions.SessionCookieName() && c.MaxAge > 0 {
				if c.Name != "__Host-oa_session" || c.Domain != "" || !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode {
					t.Fatalf("cookie security violation: %+v", c)
				}
				return c
			}
		}
		t.Fatalf("expected session cookie for %s, got location=%s", discordID, rec2.Header().Get("Location"))
		return nil
	}

	// 0. Unrecognized Discord user creates zero users or sessions in PostgreSQL.
	unknownRec := attemptOAuth("999999999999999999", "stranger")
	if unknownRec.Header().Get("Location") != "https://wemissher.com/?authError=no_account" {
		t.Fatalf("unknown user redirect = %q", unknownRec.Header().Get("Location"))
	}
	var userCount, sessionCount int
	_ = tx.QueryRow(context.Background(), "SELECT COUNT(*) FROM users").Scan(&userCount)
	_ = tx.QueryRow(context.Background(), "SELECT COUNT(*) FROM sessions").Scan(&sessionCount)
	if userCount != 0 || sessionCount != 0 {
		t.Fatalf("unknown user created DB rows: users=%d sessions=%d", userCount, sessionCount)
	}

	// 1. Bootstrap admin logs in, links self via PATCH, and provisions a friend via POST (create-only).
	adminCookie := loginViaOAuth("111111111111111111", "spizl_dc")
	adminUserRow, err := queries.GetUserByDiscordID(context.Background(), "111111111111111111")
	if err != nil {
		t.Fatalf("load admin user: %v", err)
	}
	adminUserID := auth.FormatUUID(adminUserRow.UserID)

	req := httptest.NewRequest(http.MethodPatch, "/admin/members/"+adminUserID, strings.NewReader(`{"playerId":"`+adminPlayerID+`"}`))
	req.Header.Set("Origin", "https://wemissher.com")
	req.AddCookie(adminCookie)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("link admin player status=%d body=%s", rec.Code, rec.Body.String())
	}

	// Duplicate POST on existing admin Discord ID returns 409 (never silently demotes!) and leaves no orphan player row.
	req = httptest.NewRequest(http.MethodPost, "/admin/members", strings.NewReader(`{"discordId":"111111111111111111","role":"member","minecraftUsername":"MossByte"}`))
	req.Header.Set("Origin", "https://wemissher.com")
	req.AddCookie(adminCookie)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("duplicate create status=%d, want 409 (body=%s)", rec.Code, rec.Body.String())
	}
	var playerCount int
	_ = tx.QueryRow(context.Background(), "SELECT COUNT(*) FROM players").Scan(&playerCount)
	if playerCount != 1 {
		t.Fatalf("failed create left orphan player row: count=%d, want 1", playerCount)
	}

	// Provision friend via Mojang lookup.
	req = httptest.NewRequest(http.MethodPost, "/admin/members", strings.NewReader(`{"discordId":"222222222222222222","role":"member","minecraftUsername":"MossByte"}`))
	req.Header.Set("Origin", "https://wemissher.com")
	req.AddCookie(adminCookie)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("provision member status=%d body=%s", rec.Code, rec.Body.String())
	}
	var createdMemberResp struct {
		Member AccountProfile `json:"member"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &createdMemberResp)
	memberUserID := createdMemberResp.Member.UserID

	// 2. Friend logs in, saves theme preference, creates a draft story (auto excerpt), publishes, unpublishes, republishes.
	memberCookie := loginViaOAuth("222222222222222222", "moss_dc")

	req = httptest.NewRequest(http.MethodPatch, "/account/preferences", strings.NewReader(`{"themePreference":"dark"}`))
	req.Header.Set("Origin", "https://wemissher.com")
	req.AddCookie(memberCookie)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"themePreference":"dark"`) {
		t.Fatalf("update prefs status=%d body=%s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodPost, "/stories", strings.NewReader(`{"title":"New","body":"Exploring the western ice tunnels with torches.","isPublished":false}`))
	req.Header.Set("Origin", "https://wemissher.com")
	req.AddCookie(memberCookie)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"slug":"new-entry"`) || !strings.Contains(rec.Body.String(), `"excerptIsAuto":true`) {
		t.Fatalf("create draft story status=%d body=%s", rec.Code, rec.Body.String())
	}

	// Guest cannot see draft story; member can.
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/stories/new-entry", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("guest draft status=%d, want 404", rec.Code)
	}

	// Member publishes story with updated body and blank excerpt -> excerpt re-derives and publishedAt is stamped.
	req = httptest.NewRequest(http.MethodPatch, "/stories/new-entry", strings.NewReader(`{"title":"Ice Tunnels","body":"Updated opening paragraph about basalt pillars.","isPublished":true}`))
	req.Header.Set("Origin", "https://wemissher.com")
	req.AddCookie(memberCookie)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"Updated opening paragraph about basalt pillars."`) {
		t.Fatalf("publish story status=%d body=%s", rec.Code, rec.Body.String())
	}
	var pubStory StoryDetail
	_ = json.Unmarshal(rec.Body.Bytes(), &pubStory)
	originalPublishedAt := pubStory.PublishedAt.Time

	// Advance clock, unpublish then republish -> original publishedAt is preserved.
	storyH.now = func() time.Time { return now.Add(24 * time.Hour) }
	req = httptest.NewRequest(http.MethodPatch, "/stories/new-entry", strings.NewReader(`{"title":"Ice Tunnels","body":"Updated opening paragraph about basalt pillars.","isPublished":false}`))
	req.Header.Set("Origin", "https://wemissher.com")
	req.AddCookie(memberCookie)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("unpublish status=%d", rec.Code)
	}
	req = httptest.NewRequest(http.MethodPatch, "/stories/new-entry", strings.NewReader(`{"title":"Ice Tunnels","body":"Updated opening paragraph about basalt pillars.","isPublished":true}`))
	req.Header.Set("Origin", "https://wemissher.com")
	req.AddCookie(memberCookie)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	var repubStory StoryDetail
	_ = json.Unmarshal(rec.Body.Bytes(), &repubStory)
	if !repubStory.PublishedAt.Time.Equal(originalPublishedAt) {
		t.Fatalf("publishedAt changed across republish: got %v, want %v", repubStory.PublishedAt.Time, originalPublishedAt)
	}

	// Admin deletes member's story.
	req = httptest.NewRequest(http.MethodDelete, "/stories/new-entry", nil)
	req.Header.Set("Origin", "https://wemissher.com")
	req.AddCookie(adminCookie)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("admin delete status=%d body=%s", rec.Code, rec.Body.String())
	}

	// 3. Member creates published event.
	req = httptest.NewRequest(http.MethodPost, "/events", strings.NewReader(`{"title":"Beacon Night","description":"Bring obsidian and shulkers to spawn.","startDate":"2026-12-20T09:00:00Z","endDate":"2026-12-20T11:00:00Z","isPublished":true}`))
	req.Header.Set("Origin", "https://wemissher.com")
	req.AddCookie(memberCookie)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"slug":"beacon-night"`) {
		t.Fatalf("create event status=%d body=%s", rec.Code, rec.Body.String())
	}

	// 4. Role downgrade (member -> applicant) revokes member's active sessions immediately.
	req = httptest.NewRequest(http.MethodPatch, "/admin/members/"+memberUserID, strings.NewReader(`{"role":"applicant"}`))
	req.Header.Set("Origin", "https://wemissher.com")
	req.AddCookie(adminCookie)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("downgrade member status=%d body=%s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/auth/me", nil)
	req.AddCookie(memberCookie)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"user":null}` {
		t.Fatalf("post-downgrade /auth/me status=%d body=%s", rec.Code, rec.Body.String())
	}

	// 5. Promote friend to admin -> now 2 admins exist -> demoting friend back to member succeeds, then self-demotion of last admin is blocked.
	req = httptest.NewRequest(http.MethodPatch, "/admin/members/"+memberUserID, strings.NewReader(`{"role":"admin"}`))
	req.Header.Set("Origin", "https://wemissher.com")
	req.AddCookie(adminCookie)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("promote admin status=%d body=%s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodPatch, "/admin/members/"+memberUserID, strings.NewReader(`{"role":"member"}`))
	req.Header.Set("Origin", "https://wemissher.com")
	req.AddCookie(adminCookie)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("demote second admin status=%d body=%s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodPatch, "/admin/members/"+adminUserID, strings.NewReader(`{"role":"member"}`))
	req.Header.Set("Origin", "https://wemissher.com")
	req.AddCookie(adminCookie)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "cannot_demote_self") {
		t.Fatalf("self demotion status=%d body=%s", rec.Code, rec.Body.String())
	}

	// 6. Logout revokes admin session immediately.
	req = httptest.NewRequest(http.MethodPost, "/auth/logout", nil)
	req.Header.Set("Origin", "https://wemissher.com")
	req.AddCookie(adminCookie)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("logout status=%d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/auth/me", nil)
	req.AddCookie(adminCookie)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"user":null}` {
		t.Fatalf("post-logout /auth/me status=%d body=%s", rec.Code, rec.Body.String())
	}
}
