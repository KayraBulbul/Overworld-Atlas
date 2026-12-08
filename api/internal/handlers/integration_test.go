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

	database "github.com/KayraBulbul/Overworld-Atlas/api/internal/database/generated"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func openIntegrationTx(t *testing.T) (*database.Queries, func(sql string, args ...any)) {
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

	if _, err := tx.Exec(ctx, "TRUNCATE stories, events, players"); err != nil {
		t.Fatalf("truncate tables: %v", err)
	}

	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("exec %q: %v", sql, err)
		}
	}

	return database.New(tx), exec
}

func TestIntegrationPlayersSearchAndPagination(t *testing.T) {
	queries, exec := openIntegrationTx(t)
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
	if len(page["players"].([]any)) != 0 || int(page["total_items"].(float64)) != 4 {
		t.Fatalf("out-of-range page = %v, want empty players with total_items=4", page)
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
	queries, exec := openIntegrationTx(t)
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
	queries, exec := openIntegrationTx(t)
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
