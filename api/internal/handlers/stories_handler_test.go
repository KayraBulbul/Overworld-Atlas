package handlers

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"testing"
	"time"

	database "github.com/KayraBulbul/Overworld-Atlas/api/internal/database/generated"
	"github.com/jackc/pgx/v5"
	"github.com/pashagolub/pgxmock/v4"
)

const (
	getPageOfStoriesSQL = `SELECT
  s.story_id, s.author_id, s.title, s.body, s.excerpt, s.slug, s.created_at, s.updated_at, s.is_published, s.published_at,
  p.minecraft_id,
  p.username
FROM stories AS s
JOIN players AS p
  ON s.author_id = p.player_id
WHERE s.is_published = TRUE
ORDER BY s.published_at DESC NULLS LAST, s.title ASC, s.slug ASC
LIMIT $1 OFFSET $2`
	getPublishedStoryCountSQL = `SELECT COUNT(*)
FROM stories
WHERE is_published = TRUE`
	getStoryBySlugSQL = `SELECT
  s.story_id, s.author_id, s.title, s.body, s.excerpt, s.slug, s.created_at, s.updated_at, s.is_published, s.published_at,
  p.minecraft_id,
  p.username
FROM stories AS s
JOIN players AS p
  ON s.author_id = p.player_id
WHERE s.slug = $1 AND s.is_published = TRUE`
)

var storyRowColumns = []string{
	"story_id",
	"author_id",
	"title",
	"body",
	"excerpt",
	"slug",
	"created_at",
	"updated_at",
	"is_published",
	"published_at",
	"minecraft_id",
	"username",
}

type storiesPageResponse struct {
	Stories []struct {
		Slug    string `json:"slug"`
		Title   string `json:"title"`
		Excerpt string `json:"excerpt"`
		Author  struct {
			MinecraftID string `json:"minecraft_id"`
			Username    string `json:"username"`
		} `json:"author"`
		PublishedAt *string `json:"published_at"`
	} `json:"stories"`
	PageNum    uint32 `json:"page"`
	PageSize   uint32 `json:"page_size"`
	TotalItems uint32 `json:"total_items"`
	TotalPages uint32 `json:"total_pages"`
	Previous   bool   `json:"has_previous"`
	Next       bool   `json:"has_next"`
}

func newStoryHandlerTestDouble(t *testing.T) (*StoryHandler, pgxmock.PgxPoolIface) {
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
	return NewStoryHandler(database.New(db), logger), db
}

func TestGetStoriesPageHandlerUsesPaginationDefaults(t *testing.T) {
	handler, db := newStoryHandlerTestDouble(t)
	publishedAt := time.Date(2026, time.July, 24, 12, 0, 0, 0, time.UTC)

	rows := pgxmock.NewRows(storyRowColumns).AddRow(
		"11111111-1111-1111-1111-111111111111",
		"22222222-2222-2222-2222-222222222222",
		"The Bridge Beneath the Fog",
		"Full story body text.",
		"Three rebuilds and two missing shulker boxes.",
		"bridge-beneath-the-fog",
		publishedAt,
		publishedAt,
		true,
		publishedAt,
		"aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa",
		"StoneLark",
	)
	db.ExpectQuery(regexp.QuoteMeta(getPageOfStoriesSQL)).
		WithArgs(int32(12), int32(0)).
		WillReturnRows(rows).
		RowsWillBeClosed()
	db.ExpectQuery(regexp.QuoteMeta(getPublishedStoryCountSQL)).
		WillReturnRows(pgxmock.NewRows([]string{"count"}).AddRow(int64(15)))

	request := httptest.NewRequest(http.MethodGet, "/api/v1/stories", nil)
	recorder := httptest.NewRecorder()
	handler.GetStoriesPageHandler(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status code = %d, want %d", recorder.Code, http.StatusOK)
	}

	var raw map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &raw); err != nil {
		t.Fatalf("unmarshal raw response: %v", err)
	}
	rawStories := raw["stories"].([]any)
	firstStory := rawStories[0].(map[string]any)
	for _, forbidden := range []string{"story_id", "author_id", "is_published", "body"} {
		if _, exists := firstStory[forbidden]; exists {
			t.Errorf("summary unexpectedly leaked field %q", forbidden)
		}
	}

	var body storiesPageResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(body.Stories) != 1 {
		t.Fatalf("len(stories) = %d, want 1", len(body.Stories))
	}
	if body.Stories[0].Slug != "bridge-beneath-the-fog" {
		t.Errorf("slug = %q, want bridge-beneath-the-fog", body.Stories[0].Slug)
	}
	if body.Stories[0].Author.Username != "StoneLark" {
		t.Errorf("author.username = %q, want StoneLark", body.Stories[0].Author.Username)
	}
	if body.Stories[0].Author.MinecraftID != "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa" {
		t.Errorf("author.minecraft_id = %q, want expected UUID", body.Stories[0].Author.MinecraftID)
	}
	if body.PageNum != 1 || body.PageSize != 12 || body.TotalItems != 15 || body.TotalPages != 2 {
		t.Errorf("unexpected pagination: %+v", body)
	}
	if body.Previous || !body.Next {
		t.Errorf("has_previous/has_next = %t/%t, want false/true", body.Previous, body.Next)
	}
}

func TestGetStoriesPageHandlerReturnsSuccessfulEmptyPage(t *testing.T) {
	handler, db := newStoryHandlerTestDouble(t)

	db.ExpectQuery(regexp.QuoteMeta(getPageOfStoriesSQL)).
		WithArgs(int32(3), int32(0)).
		WillReturnRows(pgxmock.NewRows(storyRowColumns)).
		RowsWillBeClosed()
	db.ExpectQuery(regexp.QuoteMeta(getPublishedStoryCountSQL)).
		WillReturnRows(pgxmock.NewRows([]string{"count"}).AddRow(int64(0)))

	request := httptest.NewRequest(http.MethodGet, "/api/v1/stories?page=1&page_size=3", nil)
	recorder := httptest.NewRecorder()
	handler.GetStoriesPageHandler(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status code = %d, want %d", recorder.Code, http.StatusOK)
	}

	var body storiesPageResponse
	if err := json.NewDecoder(recorder.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Stories == nil || len(body.Stories) != 0 {
		t.Fatalf("stories = %#v, want non-nil empty slice", body.Stories)
	}
	if body.PageSize != 3 || body.TotalItems != 0 || body.TotalPages != 0 || body.Previous || body.Next {
		t.Errorf("unexpected empty pagination metadata: %+v", body)
	}
}

func TestGetStoriesPageHandlerRejectsInvalidPagination(t *testing.T) {
	tests := []struct {
		name    string
		target  string
		message string
	}{
		{name: "non-integer page_size", target: "/api/v1/stories?page_size=abc", message: "page_size must be an integer"},
		{name: "zero page_size", target: "/api/v1/stories?page_size=0", message: "page size must be at least 1"},
		{name: "excessive page_size", target: "/api/v1/stories?page_size=51", message: "page size is too large (must be 50 or less)"},
		{name: "non-integer page", target: "/api/v1/stories?page=abc", message: "page must be an integer"},
		{name: "zero page", target: "/api/v1/stories?page=0", message: "page must be at least 1"},
		{
			name:    "excessive page",
			target:  "/api/v1/stories?page=" + strconv.FormatInt(int64(math.MaxInt32/12)+2, 10),
			message: "page is too large",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler, _ := newStoryHandlerTestDouble(t)
			request := httptest.NewRequest(http.MethodGet, tt.target, nil)
			recorder := httptest.NewRecorder()
			handler.GetStoriesPageHandler(recorder, request)

			if recorder.Code != http.StatusBadRequest {
				t.Fatalf("status code = %d, want %d", recorder.Code, http.StatusBadRequest)
			}
			body := decodeHandlerError(t, recorder)
			if body.Error.Code != "validation_error" || body.Error.Message != tt.message {
				t.Errorf("error = %+v, want validation_error / %q", body.Error, tt.message)
			}
		})
	}
}

func TestGetStoriesPageHandlerHandlesDatabaseFailures(t *testing.T) {
	t.Run("page query failure", func(t *testing.T) {
		handler, db := newStoryHandlerTestDouble(t)
		db.ExpectQuery(regexp.QuoteMeta(getPageOfStoriesSQL)).
			WithArgs(int32(12), int32(0)).
			WillReturnError(errors.New("connection refused"))

		request := httptest.NewRequest(http.MethodGet, "/api/v1/stories", nil)
		recorder := httptest.NewRecorder()
		handler.GetStoriesPageHandler(recorder, request)

		if recorder.Code != http.StatusInternalServerError {
			t.Fatalf("status code = %d, want %d", recorder.Code, http.StatusInternalServerError)
		}
		body := decodeHandlerError(t, recorder)
		if body.Error.Code != "database_error" || body.Error.Message != "error getting story page" {
			t.Errorf("error = %+v, want generic database_error", body.Error)
		}
	})

	t.Run("count query failure", func(t *testing.T) {
		handler, db := newStoryHandlerTestDouble(t)
		db.ExpectQuery(regexp.QuoteMeta(getPageOfStoriesSQL)).
			WithArgs(int32(12), int32(0)).
			WillReturnRows(pgxmock.NewRows(storyRowColumns)).
			RowsWillBeClosed()
		db.ExpectQuery(regexp.QuoteMeta(getPublishedStoryCountSQL)).
			WillReturnError(errors.New("timeout"))

		request := httptest.NewRequest(http.MethodGet, "/api/v1/stories", nil)
		recorder := httptest.NewRecorder()
		handler.GetStoriesPageHandler(recorder, request)

		if recorder.Code != http.StatusInternalServerError {
			t.Fatalf("status code = %d, want %d", recorder.Code, http.StatusInternalServerError)
		}
		body := decodeHandlerError(t, recorder)
		if body.Error.Code != "database_error" || body.Error.Message != "error getting story count" {
			t.Errorf("error = %+v, want generic database_error", body.Error)
		}
	})
}

func TestGetStoryBySlugHandlerReturnsStoryDetail(t *testing.T) {
	handler, db := newStoryHandlerTestDouble(t)
	publishedAt := time.Date(2026, time.July, 24, 12, 0, 0, 0, time.UTC)
	updatedAt := time.Date(2026, time.July, 25, 8, 30, 0, 0, time.UTC)

	db.ExpectQuery(regexp.QuoteMeta(getStoryBySlugSQL)).
		WithArgs("bridge-beneath-the-fog").
		WillReturnRows(pgxmock.NewRows(storyRowColumns).AddRow(
			"11111111-1111-1111-1111-111111111111",
			"22222222-2222-2222-2222-222222222222",
			"The Bridge Beneath the Fog",
			"Full story body text.",
			"Three rebuilds and two missing shulker boxes.",
			"bridge-beneath-the-fog",
			publishedAt,
			updatedAt,
			true,
			publishedAt,
			"aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa",
			"StoneLark",
		))

	request := httptest.NewRequest(http.MethodGet, "/api/v1/stories/bridge-beneath-the-fog", nil)
	request.SetPathValue("slug", "bridge-beneath-the-fog")
	recorder := httptest.NewRecorder()
	handler.GetStoryBySlugHandler(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status code = %d, want %d", recorder.Code, http.StatusOK)
	}

	var raw map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &raw); err != nil {
		t.Fatalf("unmarshal raw response: %v", err)
	}
	for _, forbidden := range []string{"story_id", "author_id", "is_published"} {
		if _, exists := raw[forbidden]; exists {
			t.Errorf("detail unexpectedly leaked field %q", forbidden)
		}
	}

	var body struct {
		Slug    string `json:"slug"`
		Title   string `json:"title"`
		Excerpt string `json:"excerpt"`
		Body    string `json:"body"`
		Author  struct {
			MinecraftID string `json:"minecraft_id"`
			Username    string `json:"username"`
		} `json:"author"`
		PublishedAt *string `json:"published_at"`
		UpdatedAt   *string `json:"updated_at"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Slug != "bridge-beneath-the-fog" || body.Body != "Full story body text." || body.Excerpt != "Three rebuilds and two missing shulker boxes." {
		t.Errorf("unexpected story detail: %+v", body)
	}
	if body.Author.Username != "StoneLark" || body.Author.MinecraftID != "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa" {
		t.Errorf("unexpected author: %+v", body.Author)
	}
	if body.PublishedAt == nil || body.UpdatedAt == nil {
		t.Errorf("expected published_at and updated_at timestamps")
	}
}

func TestGetStoryBySlugHandlerReturnsNotFoundAndDatabaseError(t *testing.T) {
	t.Run("missing or unpublished slug returns 404", func(t *testing.T) {
		handler, db := newStoryHandlerTestDouble(t)
		db.ExpectQuery(regexp.QuoteMeta(getStoryBySlugSQL)).
			WithArgs("draft-story").
			WillReturnError(pgx.ErrNoRows)

		request := httptest.NewRequest(http.MethodGet, "/api/v1/stories/draft-story", nil)
		request.SetPathValue("slug", "draft-story")
		recorder := httptest.NewRecorder()
		handler.GetStoryBySlugHandler(recorder, request)

		if recorder.Code != http.StatusNotFound {
			t.Fatalf("status code = %d, want %d", recorder.Code, http.StatusNotFound)
		}
		body := decodeHandlerError(t, recorder)
		if body.Error.Code != "story_not_found" || body.Error.Message != "story not found" {
			t.Errorf("error = %+v, want story_not_found", body.Error)
		}
	})

	t.Run("blank slug returns 404 without querying database", func(t *testing.T) {
		handler, _ := newStoryHandlerTestDouble(t)
		request := httptest.NewRequest(http.MethodGet, "/api/v1/stories/", nil)
		request.SetPathValue("slug", "   ")
		recorder := httptest.NewRecorder()
		handler.GetStoryBySlugHandler(recorder, request)

		if recorder.Code != http.StatusNotFound {
			t.Fatalf("status code = %d, want %d", recorder.Code, http.StatusNotFound)
		}
	})

	t.Run("database failure returns 500 without leaking error text", func(t *testing.T) {
		handler, db := newStoryHandlerTestDouble(t)
		db.ExpectQuery(regexp.QuoteMeta(getStoryBySlugSQL)).
			WithArgs("bridge-beneath-the-fog").
			WillReturnError(errors.New("pq: secret internal error"))

		request := httptest.NewRequest(http.MethodGet, "/api/v1/stories/bridge-beneath-the-fog", nil)
		request.SetPathValue("slug", "bridge-beneath-the-fog")
		recorder := httptest.NewRecorder()
		handler.GetStoryBySlugHandler(recorder, request)

		if recorder.Code != http.StatusInternalServerError {
			t.Fatalf("status code = %d, want %d", recorder.Code, http.StatusInternalServerError)
		}
		body := decodeHandlerError(t, recorder)
		if body.Error.Code != "database_error" || body.Error.Message != "error getting story from database" {
			t.Errorf("error = %+v, want generic database_error", body.Error)
		}
	})
}
