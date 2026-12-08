package handlers

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"

	database "github.com/KayraBulbul/Overworld-Atlas/api/internal/database/generated"
	"github.com/KayraBulbul/Overworld-Atlas/api/internal/respond"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type StoryHandler struct {
	queries *database.Queries
	logger  *slog.Logger
}

type StorySummary struct {
	Slug        string             `json:"slug"`
	Title       string             `json:"title"`
	Excerpt     string             `json:"excerpt"`
	Author      Player             `json:"author"`
	PublishedAt pgtype.Timestamptz `json:"published_at"`
}

type StoryDetail struct {
	StorySummary
	Body      string             `json:"body"`
	UpdatedAt pgtype.Timestamptz `json:"updated_at"`
}

func NewStoryHandler(queries *database.Queries, logger *slog.Logger) *StoryHandler {
	return &StoryHandler{queries: queries, logger: logger}
}

func (s *StoryHandler) GetStoriesPageHandler(w http.ResponseWriter, r *http.Request) {
	pagination, errMsg := parsePagination(r)
	if errMsg != "" {
		respond.WithError(w, http.StatusBadRequest, "validation_error", errMsg)
		return
	}

	dbStories, err := s.queries.GetPageOfStories(r.Context(), database.GetPageOfStoriesParams{
		Limit:  pagination.pageSize,
		Offset: pagination.offset,
	})
	if err != nil {
		serverError(w, s.logger, "error getting story page", err)
		return
	}

	storyCount, err := s.queries.GetPublishedStoryCount(r.Context())
	if err != nil {
		serverError(w, s.logger, "error getting story count", err)
		return
	}

	stories := make([]StorySummary, 0, len(dbStories))
	for _, story := range dbStories {
		stories = append(stories, StorySummary{
			Slug:        story.Slug,
			Title:       story.Title,
			Excerpt:     story.Excerpt,
			Author:      Player{MinecraftID: story.MinecraftID, Username: story.Username},
			PublishedAt: story.PublishedAt,
		})
	}

	respond.WithJSON(w, http.StatusOK, struct {
		Stories []StorySummary `json:"stories"`
		paginationMeta
	}{
		Stories:        stories,
		paginationMeta: buildPaginationMeta(pagination, storyCount),
	})
}

func (s *StoryHandler) GetStoryBySlugHandler(w http.ResponseWriter, r *http.Request) {
	slug := strings.TrimSpace(r.PathValue("slug"))

	story, err := s.queries.GetStoryBySlug(r.Context(), slug)
	if errors.Is(err, pgx.ErrNoRows) {
		respond.WithError(w, http.StatusNotFound, "story_not_found", "story not found")
		return
	}
	if err != nil {
		serverError(w, s.logger, "error getting story from database", err)
		return
	}

	respond.WithJSON(w, http.StatusOK, StoryDetail{
		StorySummary: StorySummary{
			Slug:        story.Slug,
			Title:       story.Title,
			Excerpt:     story.Excerpt,
			Author:      Player{MinecraftID: story.MinecraftID, Username: story.Username},
			PublishedAt: story.PublishedAt,
		},
		Body:      story.Body,
		UpdatedAt: story.UpdatedAt,
	})
}
