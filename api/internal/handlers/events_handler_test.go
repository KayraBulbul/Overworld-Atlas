package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/pashagolub/pgxmock/v4"
)

func TestDeriveEventStatusBoundaries(t *testing.T) {
	now := time.Date(2026, 8, 10, 12, 0, 0, 0, time.UTC)
	ts := func(at time.Time) pgtype.Timestamptz { return pgtype.Timestamptz{Time: at, Valid: true} }

	tests := []struct {
		name  string
		start pgtype.Timestamptz
		end   pgtype.Timestamptz
		want  string
	}{
		{"future start without end", ts(now.Add(time.Second)), pgtype.Timestamptz{}, EventStatusUpcoming},
		{"start == now without end", ts(now), pgtype.Timestamptz{}, EventStatusPast},
		{"start == now with future end", ts(now), ts(now.Add(time.Hour)), EventStatusOngoing},
		{"past start with end == now", ts(now.Add(-time.Hour)), ts(now), EventStatusPast},
		{"past start with future end", ts(now.Add(-time.Hour)), ts(now.Add(time.Minute)), EventStatusOngoing},
		{"past start and past end", ts(now.Add(-2 * time.Hour)), ts(now.Add(-time.Hour)), EventStatusPast},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := deriveEventStatus(tc.start, tc.end, now); got != tc.want {
				t.Fatalf("deriveEventStatus() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestEventsPageHandler(t *testing.T) {
	fixedNow := time.Date(2026, 8, 10, 12, 0, 0, 0, time.UTC)

	t.Run("returns paginated events for status and leaks no internal IDs", func(t *testing.T) {
		pool, queries, logger := newMockQueries(t)
		h := NewEventsHandler(queries, logger)
		h.now = func() time.Time { return fixedNow }

		rows := pgxmock.NewRows([]string{"slug", "title", "description", "start_date", "end_date", "published_at", "minecraft_id", "username"}).
			AddRow("raid", "End Raid", "Bring rockets", fixedNow.Add(time.Hour), nil, fixedNow, "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb", "MossByte")
		pool.ExpectQuery("ListEventsPage").
			WithArgs(int32(12), int32(0), "upcoming", pgtype.Timestamptz{Time: fixedNow, Valid: true}).
			WillReturnRows(rows)
		pool.ExpectQuery("CountEvents").
			WithArgs("upcoming", pgtype.Timestamptz{Time: fixedNow, Valid: true}).
			WillReturnRows(pgxmock.NewRows([]string{"count"}).AddRow(int64(1)))

		rec := httptest.NewRecorder()
		h.GetEventsPageHandler(rec, httptest.NewRequest(http.MethodGet, "/api/v1/events", nil))

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		raw := rec.Body.String()
		if strings.Contains(raw, "event_id") || strings.Contains(raw, "organiser_id") {
			t.Fatalf("leaked internal ID: %s", raw)
		}
		var body struct {
			Events []EventSummary `json:"events"`
			Status string         `json:"status"`
			paginationMeta
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if body.Status != "upcoming" || len(body.Events) != 1 || body.Events[0].Slug != "raid" {
			t.Fatalf("unexpected body: %+v", body)
		}
	})

	t.Run("rejects invalid status and pagination", func(t *testing.T) {
		_, queries, logger := newMockQueries(t)
		h := NewEventsHandler(queries, logger)

		for _, url := range []string{"/api/v1/events?status=archived", "/api/v1/events?page=0"} {
			rec := httptest.NewRecorder()
			h.GetEventsPageHandler(rec, httptest.NewRequest(http.MethodGet, url, nil))
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("%s status = %d, want 400", url, rec.Code)
			}
		}
	})

	t.Run("maps db error to 500", func(t *testing.T) {
		pool, queries, logger := newMockQueries(t)
		h := NewEventsHandler(queries, logger)
		h.now = func() time.Time { return fixedNow }

		pool.ExpectQuery("ListEventsPage").
			WithArgs(int32(12), int32(0), "past", pgtype.Timestamptz{Time: fixedNow, Valid: true}).
			WillReturnError(errors.New("timeout"))

		rec := httptest.NewRecorder()
		h.GetEventsPageHandler(rec, httptest.NewRequest(http.MethodGet, "/api/v1/events?status=past", nil))
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500", rec.Code)
		}
	})
}

func TestEventBySlugHandler(t *testing.T) {
	fixedNow := time.Date(2026, 8, 10, 12, 0, 0, 0, time.UTC)
	eventCols := []string{"event_id", "organiser_id", "slug", "title", "description", "start_date", "end_date", "is_published", "published_at", "created_at", "updated_at", "minecraft_id", "username"}

	t.Run("returns detail with derived status", func(t *testing.T) {
		pool, queries, logger := newMockQueries(t)
		h := NewEventsHandler(queries, logger)
		h.now = func() time.Time { return fixedNow }

		rows := pgxmock.NewRows(eventCols).
			AddRow("11111111-1111-1111-1111-111111111111", "22222222-2222-2222-2222-222222222222", "raid", "End Raid", "Bring rockets", fixedNow.Add(-time.Hour), fixedNow.Add(time.Hour), true, fixedNow, fixedNow, fixedNow, "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb", "MossByte")
		pool.ExpectQuery("GetEventBySlugAnyStatus").WithArgs("raid").WillReturnRows(rows)

		req := httptest.NewRequest(http.MethodGet, "/api/v1/events/raid", nil)
		req.SetPathValue("slug", "raid")
		rec := httptest.NewRecorder()
		h.GetEventBySlugHandler(rec, req)

		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"ongoing"`) {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("maps ErrNoRows to 404 and db error to 500", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			err  error
			want int
		}{
			{"not found", pgx.ErrNoRows, http.StatusNotFound},
			{"db error", errors.New("boom"), http.StatusInternalServerError},
		} {
			t.Run(tc.name, func(t *testing.T) {
				pool, queries, logger := newMockQueries(t)
				h := NewEventsHandler(queries, logger)
				pool.ExpectQuery("GetEventBySlugAnyStatus").WithArgs("missing").WillReturnError(tc.err)

				req := httptest.NewRequest(http.MethodGet, "/api/v1/events/missing", nil)
				req.SetPathValue("slug", "missing")
				rec := httptest.NewRecorder()
				h.GetEventBySlugHandler(rec, req)
				if rec.Code != tc.want {
					t.Fatalf("status = %d, want %d", rec.Code, tc.want)
				}
			})
		}
	})
}
