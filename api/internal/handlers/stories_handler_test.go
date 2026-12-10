package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/KayraBulbul/Overworld-Atlas/api/internal/auth"
	"github.com/jackc/pgx/v5"
	"github.com/pashagolub/pgxmock/v4"
)

func TestStoriesPageHandler(t *testing.T) {
	pubAt := time.Date(2026, 7, 24, 12, 0, 0, 0, time.UTC)

	t.Run("returns paginated stories without body or internal IDs", func(t *testing.T) {
		pool, queries, logger := newMockQueries(t)
		h := NewStoryHandler(queries, logger)

		rows := pgxmock.NewRows([]string{"slug", "title", "excerpt", "published_at", "cover_object_key", "cover_thumb_key", "cover_width", "cover_height", "minecraft_id", "username"}).
			AddRow("bridge", "Bridge", "Short excerpt", pubAt, nil, nil, nil, nil, "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa", "StoneLark")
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

		rows := pgxmock.NewRows([]string{"slug", "title", "excerpt", "published_at", "cover_object_key", "cover_thumb_key", "cover_width", "cover_height", "minecraft_id", "username"})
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
	storyCols := []string{"story_id", "author_id", "slug", "title", "excerpt", "excerpt_is_auto", "body", "is_published", "published_at", "created_at", "updated_at", "cover_object_key", "cover_thumb_key", "cover_width", "cover_height", "minecraft_id", "username"}

	t.Run("returns published story detail without internal IDs", func(t *testing.T) {
		pool, queries, logger := newMockQueries(t)
		h := NewStoryHandler(queries, logger)

		rows := pgxmock.NewRows(storyCols).
			AddRow("11111111-1111-1111-1111-111111111111", "22222222-2222-2222-2222-222222222222", "bridge", "Bridge", "Excerpt", false, "Full body", true, pubAt, pubAt, pubAt, nil, nil, nil, nil, "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa", "StoneLark")
		pool.ExpectQuery("GetStoryBySlugAnyStatus").WithArgs("bridge").WillReturnRows(rows)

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
		if rec.Header().Get("Cache-Control") != "private, no-cache" || !strings.Contains(rec.Header().Get("Vary"), "Cookie") {
			t.Fatalf("expected private no-cache + Vary Cookie, got Cache-Control=%q Vary=%q", rec.Header().Get("Cache-Control"), rec.Header().Get("Vary"))
		}
	})

	t.Run("hides draft from guests and exposes draft to owner", func(t *testing.T) {
		pool, queries, logger := newMockQueries(t)
		h := NewStoryHandler(queries, logger)

		authorUUID, _ := auth.ParseUUID("22222222-2222-2222-2222-222222222222")
		mcUUID, _ := auth.ParseUUID("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa")

		// Guest gets 404.
		pool.ExpectQuery("GetStoryBySlugAnyStatus").WithArgs("secret-draft").WillReturnRows(
			pgxmock.NewRows(storyCols).AddRow("11111111-1111-1111-1111-111111111111", "22222222-2222-2222-2222-222222222222", "secret-draft", "Secret", "Excerpt", true, "Draft body", false, nil, pubAt, pubAt, nil, nil, nil, nil, "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa", "StoneLark"),
		)
		req := httptest.NewRequest(http.MethodGet, "/api/v1/stories/secret-draft", nil)
		req.SetPathValue("slug", "secret-draft")
		rec := httptest.NewRecorder()
		h.GetStoryBySlugHandler(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("guest draft status = %d, want 404", rec.Code)
		}

		// Owner gets 200 with isPublished=false and canManage=true.
		pool.ExpectQuery("GetStoryBySlugAnyStatus").WithArgs("secret-draft").WillReturnRows(
			pgxmock.NewRows(storyCols).AddRow("11111111-1111-1111-1111-111111111111", "22222222-2222-2222-2222-222222222222", "secret-draft", "Secret", "Excerpt", true, "Draft body", false, nil, pubAt, pubAt, nil, nil, nil, nil, "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa", "StoneLark"),
		)
		ownerReq := httptest.NewRequest(http.MethodGet, "/api/v1/stories/secret-draft", nil)
		ownerReq.SetPathValue("slug", "secret-draft")
		ownerReq = ownerReq.WithContext(auth.WithUser(ownerReq.Context(), &auth.SessionUser{
			Role:              auth.RoleMember,
			PlayerID:          authorUUID,
			MinecraftID:       mcUUID,
			MinecraftUsername: "StoneLark",
		}))
		rec = httptest.NewRecorder()
		h.GetStoryBySlugHandler(rec, ownerReq)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"canManage":true`) {
			t.Fatalf("owner draft status=%d body=%s", rec.Code, rec.Body.String())
		}
		if rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("Cache-Control = %q, want no-store", rec.Header().Get("Cache-Control"))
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
				pool.ExpectQuery("GetStoryBySlugAnyStatus").WithArgs("missing").WillReturnError(tc.err)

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
