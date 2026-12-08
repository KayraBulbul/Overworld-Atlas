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
	"github.com/pashagolub/pgxmock/v4"
)

func TestStoriesPageHandler(t *testing.T) {
	pubAt := time.Date(2026, 7, 24, 12, 0, 0, 0, time.UTC)

	t.Run("returns paginated stories without body or internal IDs", func(t *testing.T) {
		pool, queries, logger := newMockQueries(t)
		h := NewStoryHandler(queries, logger)

		rows := pgxmock.NewRows([]string{"slug", "title", "excerpt", "published_at", "minecraft_id", "username"}).
			AddRow("bridge", "Bridge", "Short excerpt", pubAt, "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa", "StoneLark")
		pool.ExpectQuery("GetPageOfStories").WithArgs(int32(12), int32(0)).WillReturnRows(rows)
		pool.ExpectQuery("GetPublishedStoryCount").WillReturnRows(pgxmock.NewRows([]string{"count"}).AddRow(int64(1)))

		rec := httptest.NewRecorder()
		h.GetStoriesPageHandler(rec, httptest.NewRequest(http.MethodGet, "/api/v1/stories", nil))

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		raw := rec.Body.String()
		for _, forbidden := range []string{"story_id", "author_id", `"body"`} {
			if strings.Contains(raw, forbidden) {
				t.Fatalf("leaked field %s in list response: %s", forbidden, raw)
			}
		}
		var body struct {
			Stories []StorySummary `json:"stories"`
			paginationMeta
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if len(body.Stories) != 1 || body.Stories[0].Slug != "bridge" || body.TotalItems != 1 {
			t.Fatalf("unexpected body: %+v", body)
		}
	})

	t.Run("returns empty array when no published stories exist", func(t *testing.T) {
		pool, queries, logger := newMockQueries(t)
		h := NewStoryHandler(queries, logger)

		rows := pgxmock.NewRows([]string{"slug", "title", "excerpt", "published_at", "minecraft_id", "username"})
		pool.ExpectQuery("GetPageOfStories").WithArgs(int32(3), int32(0)).WillReturnRows(rows)
		pool.ExpectQuery("GetPublishedStoryCount").WillReturnRows(pgxmock.NewRows([]string{"count"}).AddRow(int64(0)))

		rec := httptest.NewRecorder()
		h.GetStoriesPageHandler(rec, httptest.NewRequest(http.MethodGet, "/api/v1/stories?page_size=3", nil))
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"stories":[]`) {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("returns 400 on invalid pagination and 500 on db failure", func(t *testing.T) {
		pool, queries, logger := newMockQueries(t)
		h := NewStoryHandler(queries, logger)

		rec := httptest.NewRecorder()
		h.GetStoriesPageHandler(rec, httptest.NewRequest(http.MethodGet, "/api/v1/stories?page_size=99", nil))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", rec.Code)
		}

		pool.ExpectQuery("GetPageOfStories").WithArgs(int32(12), int32(0)).WillReturnError(errors.New("db down"))
		rec = httptest.NewRecorder()
		h.GetStoriesPageHandler(rec, httptest.NewRequest(http.MethodGet, "/api/v1/stories", nil))
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500", rec.Code)
		}
	})
}

func TestStoryBySlugHandler(t *testing.T) {
	pubAt := time.Date(2026, 7, 24, 12, 0, 0, 0, time.UTC)

	t.Run("returns published story detail without internal IDs", func(t *testing.T) {
		pool, queries, logger := newMockQueries(t)
		h := NewStoryHandler(queries, logger)

		rows := pgxmock.NewRows([]string{"slug", "title", "excerpt", "body", "published_at", "updated_at", "minecraft_id", "username"}).
			AddRow("bridge", "Bridge", "Excerpt", "Full body", pubAt, pubAt, "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa", "StoneLark")
		pool.ExpectQuery("GetStoryBySlug").WithArgs("bridge").WillReturnRows(rows)

		req := httptest.NewRequest(http.MethodGet, "/api/v1/stories/bridge", nil)
		req.SetPathValue("slug", "bridge")
		rec := httptest.NewRecorder()
		h.GetStoryBySlugHandler(rec, req)

		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"Full body"`) {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), "story_id") || strings.Contains(rec.Body.String(), "author_id") {
			t.Fatalf("leaked internal ID: %s", rec.Body.String())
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
				h := NewStoryHandler(queries, logger)
				pool.ExpectQuery("GetStoryBySlug").WithArgs("missing").WillReturnError(tc.err)

				req := httptest.NewRequest(http.MethodGet, "/api/v1/stories/missing", nil)
				req.SetPathValue("slug", "missing")
				rec := httptest.NewRecorder()
				h.GetStoryBySlugHandler(rec, req)
				if rec.Code != tc.want {
					t.Fatalf("status = %d, want %d", rec.Code, tc.want)
				}
			})
		}
	})
}
