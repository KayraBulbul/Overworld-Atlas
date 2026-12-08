package handlers

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"
	"time"

	database "github.com/KayraBulbul/Overworld-Atlas/api/internal/database/generated"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/pashagolub/pgxmock/v4"
)

const (
	getPageOfUpcomingEventsSQL = `SELECT
  e.event_id, e.organiser_id, e.title, e.description, e.slug, e.start_date, e.end_date, e.created_at, e.updated_at, e.is_published, e.published_at,
  p.minecraft_id,
  p.username
FROM events AS e
JOIN players AS p
  ON e.organiser_id = p.player_id
WHERE e.is_published = TRUE AND e.start_date > $3::timestamptz
ORDER BY e.start_date ASC, e.title ASC, e.slug ASC
LIMIT $1 OFFSET $2`
	getUpcomingCountSQL = `SELECT COUNT(*)
FROM events
WHERE is_published = TRUE AND start_date > $1::timestamptz`
	getPageOfOngoingEventsSQL = `SELECT
  e.event_id, e.organiser_id, e.title, e.description, e.slug, e.start_date, e.end_date, e.created_at, e.updated_at, e.is_published, e.published_at,
  p.minecraft_id,
  p.username
FROM events AS e
JOIN players AS p
  ON e.organiser_id = p.player_id
WHERE
  e.is_published = TRUE
  AND e.start_date <= $3::timestamptz
  AND e.end_date IS NOT NULL
  AND e.end_date > $3::timestamptz
ORDER BY e.start_date ASC, e.title ASC, e.slug ASC
LIMIT $1 OFFSET $2`
	getOngoingCountSQL = `SELECT COUNT(*)
FROM events
WHERE
  is_published = TRUE
  AND start_date <= $1::timestamptz
  AND end_date IS NOT NULL
  AND end_date > $1::timestamptz`
	getPageOfPastEventsSQL = `SELECT
  e.event_id, e.organiser_id, e.title, e.description, e.slug, e.start_date, e.end_date, e.created_at, e.updated_at, e.is_published, e.published_at,
  p.minecraft_id,
  p.username
FROM events AS e
JOIN players AS p
  ON e.organiser_id = p.player_id
WHERE
  e.is_published = TRUE
  AND COALESCE(e.end_date, e.start_date) <= $3::timestamptz
ORDER BY COALESCE(e.end_date, e.start_date) DESC, e.title ASC, e.slug ASC
LIMIT $1 OFFSET $2`
	getPastCountSQL = `SELECT COUNT(*)
FROM events
WHERE
  is_published = TRUE
  AND COALESCE(end_date, start_date) <= $1::timestamptz`
	getEventBySlugSQL = `SELECT
  e.event_id, e.organiser_id, e.title, e.description, e.slug, e.start_date, e.end_date, e.created_at, e.updated_at, e.is_published, e.published_at,
  p.minecraft_id,
  p.username
FROM events AS e
JOIN players AS p
  ON e.organiser_id = p.player_id
WHERE e.slug = $1 AND e.is_published = TRUE`
)

var eventRowColumns = []string{
	"event_id",
	"organiser_id",
	"title",
	"description",
	"slug",
	"start_date",
	"end_date",
	"created_at",
	"updated_at",
	"is_published",
	"published_at",
	"minecraft_id",
	"username",
}

type eventsPageResponse struct {
	Events []struct {
		Slug        string `json:"slug"`
		Title       string `json:"title"`
		Description string `json:"description"`
		Organiser   struct {
			MinecraftID string `json:"minecraft_id"`
			Username    string `json:"username"`
		} `json:"organiser"`
		StartDate   string  `json:"start_date"`
		EndDate     *string `json:"end_date"`
		PublishedAt *string `json:"published_at"`
		Status      string  `json:"status"`
	} `json:"events"`
	Status     string `json:"status"`
	PageNum    uint32 `json:"page"`
	PageSize   uint32 `json:"page_size"`
	TotalItems uint32 `json:"total_items"`
	TotalPages uint32 `json:"total_pages"`
	Previous   bool   `json:"has_previous"`
	Next       bool   `json:"has_next"`
}

func newEventsHandlerTestDouble(t *testing.T, fixedNow time.Time) (*EventsHandler, pgxmock.PgxPoolIface) {
	t.Helper()

	db, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("create pgx mock: %v", err)
	}

	t.Cleanup(func() {
		if err := db.ExpectationsWereMet(); err != nil {
			t.Errorf("unmet database expectations: %v", err)
		}
	})

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := NewEventsHandler(database.New(db), logger)
	handler.now = func() time.Time { return fixedNow }
	return handler, db
}

func TestGetEventsPageHandlerDefaultsToUpcomingWithPagination(t *testing.T) {
	fixedNow := time.Date(2026, time.August, 1, 9, 0, 0, 0, time.UTC)
	nowArg := pgtype.Timestamptz{Time: fixedNow, Valid: true}
	start := time.Date(2026, time.August, 8, 9, 0, 0, 0, time.UTC)
	handler, db := newEventsHandlerTestDouble(t, fixedNow)

	rows := pgxmock.NewRows(eventRowColumns).AddRow(
		"11111111-1111-1111-1111-111111111111",
		"22222222-2222-2222-2222-222222222222",
		"End City Expedition",
		"Restock rockets and bring spare gear.",
		"end-city-expedition",
		start,
		nil,
		fixedNow,
		fixedNow,
		true,
		fixedNow,
		"bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb",
		"MossByte",
	)
	db.ExpectQuery(regexp.QuoteMeta(getPageOfUpcomingEventsSQL)).
		WithArgs(int32(12), int32(0), nowArg).
		WillReturnRows(rows).
		RowsWillBeClosed()
	db.ExpectQuery(regexp.QuoteMeta(getUpcomingCountSQL)).
		WithArgs(nowArg).
		WillReturnRows(pgxmock.NewRows([]string{"count"}).AddRow(int64(1)))

	request := httptest.NewRequest(http.MethodGet, "/api/v1/events", nil)
	recorder := httptest.NewRecorder()
	handler.GetEventsPageHandler(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status code = %d, want %d", recorder.Code, http.StatusOK)
	}

	var raw map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &raw); err != nil {
		t.Fatalf("unmarshal raw response: %v", err)
	}
	firstEvent := raw["events"].([]any)[0].(map[string]any)
	for _, forbidden := range []string{"event_id", "organiser_id", "is_published"} {
		if _, exists := firstEvent[forbidden]; exists {
			t.Errorf("event summary unexpectedly leaked field %q", forbidden)
		}
	}

	var body eventsPageResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Status != EventStatusUpcoming || len(body.Events) != 1 {
		t.Fatalf("unexpected response: %+v", body)
	}
	if body.Events[0].Slug != "end-city-expedition" || body.Events[0].Organiser.Username != "MossByte" {
		t.Errorf("unexpected event: %+v", body.Events[0])
	}
	if body.Events[0].EndDate != nil {
		t.Errorf("end_date = %v, want nil", body.Events[0].EndDate)
	}
	if body.Events[0].Status != EventStatusUpcoming {
		t.Errorf("event status = %q, want upcoming", body.Events[0].Status)
	}
}

func TestGetEventsPageHandlerSupportsOngoingAndPastBuckets(t *testing.T) {
	fixedNow := time.Date(2026, time.August, 8, 10, 0, 0, 0, time.UTC)
	nowArg := pgtype.Timestamptz{Time: fixedNow, Valid: true}

	t.Run("ongoing", func(t *testing.T) {
		handler, db := newEventsHandlerTestDouble(t, fixedNow)
		start := time.Date(2026, time.August, 8, 9, 0, 0, 0, time.UTC)
		end := time.Date(2026, time.August, 8, 12, 0, 0, 0, time.UTC)

		db.ExpectQuery(regexp.QuoteMeta(getPageOfOngoingEventsSQL)).
			WithArgs(int32(5), int32(0), nowArg).
			WillReturnRows(pgxmock.NewRows(eventRowColumns).AddRow(
				"11111111-1111-1111-1111-111111111111",
				"22222222-2222-2222-2222-222222222222",
				"Harbour Build Night",
				"Shared dock build session.",
				"harbour-build-night",
				start,
				end,
				start,
				start,
				true,
				start,
				"cccccccc-cccc-cccc-cccc-cccccccccccc",
				"StoneLark",
			)).
			RowsWillBeClosed()
		db.ExpectQuery(regexp.QuoteMeta(getOngoingCountSQL)).
			WithArgs(nowArg).
			WillReturnRows(pgxmock.NewRows([]string{"count"}).AddRow(int64(1)))

		request := httptest.NewRequest(http.MethodGet, "/api/v1/events?status=ongoing&page_size=5", nil)
		recorder := httptest.NewRecorder()
		handler.GetEventsPageHandler(recorder, request)

		if recorder.Code != http.StatusOK {
			t.Fatalf("status code = %d, want %d", recorder.Code, http.StatusOK)
		}
		var body eventsPageResponse
		if err := json.NewDecoder(recorder.Body).Decode(&body); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if body.Status != EventStatusOngoing || len(body.Events) != 1 || body.Events[0].EndDate == nil {
			t.Errorf("unexpected ongoing response: %+v", body)
		}
	})

	t.Run("past empty page", func(t *testing.T) {
		handler, db := newEventsHandlerTestDouble(t, fixedNow)

		db.ExpectQuery(regexp.QuoteMeta(getPageOfPastEventsSQL)).
			WithArgs(int32(12), int32(0), nowArg).
			WillReturnRows(pgxmock.NewRows(eventRowColumns)).
			RowsWillBeClosed()
		db.ExpectQuery(regexp.QuoteMeta(getPastCountSQL)).
			WithArgs(nowArg).
			WillReturnRows(pgxmock.NewRows([]string{"count"}).AddRow(int64(0)))

		request := httptest.NewRequest(http.MethodGet, "/api/v1/events?status=past", nil)
		recorder := httptest.NewRecorder()
		handler.GetEventsPageHandler(recorder, request)

		if recorder.Code != http.StatusOK {
			t.Fatalf("status code = %d, want %d", recorder.Code, http.StatusOK)
		}
		var body eventsPageResponse
		if err := json.NewDecoder(recorder.Body).Decode(&body); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if body.Status != EventStatusPast || body.Events == nil || len(body.Events) != 0 || body.TotalItems != 0 {
			t.Errorf("unexpected empty past response: %+v", body)
		}
	})
}

func TestGetEventsPageHandlerRejectsInvalidStatusAndPagination(t *testing.T) {
	fixedNow := time.Date(2026, time.August, 8, 10, 0, 0, 0, time.UTC)
	tests := []struct {
		name   string
		target string
	}{
		{name: "unknown status", target: "/api/v1/events?status=archived"},
		{name: "empty status", target: "/api/v1/events?status="},
		{name: "invalid page_size", target: "/api/v1/events?page_size=51"},
		{name: "invalid page", target: "/api/v1/events?page=0"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler, _ := newEventsHandlerTestDouble(t, fixedNow)
			request := httptest.NewRequest(http.MethodGet, tt.target, nil)
			recorder := httptest.NewRecorder()
			handler.GetEventsPageHandler(recorder, request)

			if recorder.Code != http.StatusBadRequest {
				t.Fatalf("status code = %d, want %d", recorder.Code, http.StatusBadRequest)
			}
			body := decodeHandlerError(t, recorder)
			if body.Error.Code != "validation_error" {
				t.Errorf("error.code = %q, want validation_error", body.Error.Code)
			}
		})
	}
}

func TestGetEventsPageHandlerHandlesDatabaseFailure(t *testing.T) {
	fixedNow := time.Date(2026, time.August, 8, 10, 0, 0, 0, time.UTC)
	nowArg := pgtype.Timestamptz{Time: fixedNow, Valid: true}
	handler, db := newEventsHandlerTestDouble(t, fixedNow)

	db.ExpectQuery(regexp.QuoteMeta(getPageOfUpcomingEventsSQL)).
		WithArgs(int32(12), int32(0), nowArg).
		WillReturnError(errors.New("db offline"))

	request := httptest.NewRequest(http.MethodGet, "/api/v1/events?status=upcoming", nil)
	recorder := httptest.NewRecorder()
	handler.GetEventsPageHandler(recorder, request)

	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("status code = %d, want %d", recorder.Code, http.StatusInternalServerError)
	}
	body := decodeHandlerError(t, recorder)
	if body.Error.Code != "database_error" || body.Error.Message != "error getting upcoming events page" {
		t.Errorf("unexpected error: %+v", body.Error)
	}
}

func TestGetEventBySlugHandlerDerivesStatusAtExactBoundaries(t *testing.T) {
	start := time.Date(2026, time.August, 8, 9, 0, 0, 0, time.UTC)
	end := time.Date(2026, time.August, 8, 11, 0, 0, 0, time.UTC)

	tests := []struct {
		name       string
		now        time.Time
		endDate    any
		wantStatus string
	}{
		{name: "before start is upcoming", now: start.Add(-time.Second), endDate: end, wantStatus: EventStatusUpcoming},
		{name: "at start with end is ongoing", now: start, endDate: end, wantStatus: EventStatusOngoing},
		{name: "between start and end is ongoing", now: start.Add(time.Hour), endDate: end, wantStatus: EventStatusOngoing},
		{name: "at end is past", now: end, endDate: end, wantStatus: EventStatusPast},
		{name: "before start without end is upcoming", now: start.Add(-time.Second), endDate: nil, wantStatus: EventStatusUpcoming},
		{name: "at start without end is past", now: start, endDate: nil, wantStatus: EventStatusPast},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler, db := newEventsHandlerTestDouble(t, tt.now)

			db.ExpectQuery(regexp.QuoteMeta(getEventBySlugSQL)).
				WithArgs("end-city-expedition").
				WillReturnRows(pgxmock.NewRows(eventRowColumns).AddRow(
					"11111111-1111-1111-1111-111111111111",
					"22222222-2222-2222-2222-222222222222",
					"End City Expedition",
					"Restock rockets.",
					"end-city-expedition",
					start,
					tt.endDate,
					start,
					start,
					true,
					start,
					"bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb",
					"MossByte",
				))

			request := httptest.NewRequest(http.MethodGet, "/api/v1/events/end-city-expedition", nil)
			request.SetPathValue("slug", "end-city-expedition")
			recorder := httptest.NewRecorder()
			handler.GetEventBySlugHandler(recorder, request)

			if recorder.Code != http.StatusOK {
				t.Fatalf("status code = %d, want %d", recorder.Code, http.StatusOK)
			}

			var body struct {
				Slug      string `json:"slug"`
				Status    string `json:"status"`
				Organiser struct {
					Username string `json:"username"`
				} `json:"organiser"`
			}
			if err := json.NewDecoder(recorder.Body).Decode(&body); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if body.Slug != "end-city-expedition" {
				t.Errorf("slug = %q, want end-city-expedition", body.Slug)
			}
			if body.Status != tt.wantStatus {
				t.Errorf("status = %q, want %q", body.Status, tt.wantStatus)
			}
			if body.Organiser.Username != "MossByte" {
				t.Errorf("organiser.username = %q, want MossByte", body.Organiser.Username)
			}
		})
	}
}

func TestGetEventBySlugHandlerReturnsNotFoundAndDatabaseError(t *testing.T) {
	fixedNow := time.Date(2026, time.August, 8, 10, 0, 0, 0, time.UTC)

	t.Run("not found", func(t *testing.T) {
		handler, db := newEventsHandlerTestDouble(t, fixedNow)
		db.ExpectQuery(regexp.QuoteMeta(getEventBySlugSQL)).
			WithArgs("missing-event").
			WillReturnError(pgx.ErrNoRows)

		request := httptest.NewRequest(http.MethodGet, "/api/v1/events/missing-event", nil)
		request.SetPathValue("slug", "missing-event")
		recorder := httptest.NewRecorder()
		handler.GetEventBySlugHandler(recorder, request)

		if recorder.Code != http.StatusNotFound {
			t.Fatalf("status code = %d, want %d", recorder.Code, http.StatusNotFound)
		}
		body := decodeHandlerError(t, recorder)
		if body.Error.Code != "event_not_found" {
			t.Errorf("error.code = %q, want event_not_found", body.Error.Code)
		}
	})

	t.Run("database error", func(t *testing.T) {
		handler, db := newEventsHandlerTestDouble(t, fixedNow)
		db.ExpectQuery(regexp.QuoteMeta(getEventBySlugSQL)).
			WithArgs("broken-event").
			WillReturnError(errors.New("connection lost"))

		request := httptest.NewRequest(http.MethodGet, "/api/v1/events/broken-event", nil)
		request.SetPathValue("slug", "broken-event")
		recorder := httptest.NewRecorder()
		handler.GetEventBySlugHandler(recorder, request)

		if recorder.Code != http.StatusInternalServerError {
			t.Fatalf("status code = %d, want %d", recorder.Code, http.StatusInternalServerError)
		}
		body := decodeHandlerError(t, recorder)
		if body.Error.Code != "database_error" || body.Error.Message != "error getting event from database" {
			t.Errorf("unexpected error: %+v", body.Error)
		}
	})
}
