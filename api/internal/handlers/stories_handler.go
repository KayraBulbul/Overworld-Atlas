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
	Slug        string             `json:"slug"`
	Title       string             `json:"title"`
	Excerpt     string             `json:"excerpt"`
	Body        string             `json:"body"`
	Author      Player             `json:"author"`
	PublishedAt pgtype.Timestamptz `json:"published_at"`
	UpdatedAt   pgtype.Timestamptz `json:"updated_at"`
}

func NewStoryHandler(queries *database.Queries, logger *slog.Logger) *StoryHandler {
	return &StoryHandler{
		queries: queries,
		logger:  logger,
	}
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
		respond.WithError(w, http.StatusInternalServerError, "database_error", "error getting story page")
		s.logger.Error("error getting story page from database", "error", err)
		return
	}

	storyCount, err := s.queries.GetPublishedStoryCount(r.Context())
	if err != nil {
		respond.WithError(w, http.StatusInternalServerError, "database_error", "error getting story count")
		s.logger.Error("error getting published story count from database", "error", err)
		return
	}

	stories := make([]StorySummary, 0, len(dbStories))
	for _, story := range dbStories {
		stories = append(stories, StorySummary{
			Slug:    story.Slug,
			Title:   story.Title,
			Excerpt: story.Excerpt,
			Author: Player{
				MinecraftID: story.MinecraftID,
				Username:    story.Username,
			},
			PublishedAt: story.PublishedAt,
		})
	}

	meta := buildPaginationMeta(pagination, storyCount)

	type response struct {
		Stories    []StorySummary `json:"stories"`
		PageNum    uint32         `json:"page"`
		PageSize   uint32         `json:"page_size"`
		TotalItems uint32         `json:"total_items"`
		TotalPages uint32         `json:"total_pages"`
		Previous   bool           `json:"has_previous"`
		Next       bool           `json:"has_next"`
	}

	respond.WithJSON(w, http.StatusOK, response{
		Stories:    stories,
		PageNum:    meta.PageNum,
		PageSize:   meta.PageSize,
		TotalItems: meta.TotalItems,
		TotalPages: meta.TotalPages,
		Previous:   meta.Previous,
		Next:       meta.Next,
	})
}

func (s *StoryHandler) GetStoryBySlugHandler(w http.ResponseWriter, r *http.Request) {
	slug := strings.TrimSpace(r.PathValue("slug"))
	if slug == "" {
		respond.WithError(w, http.StatusNotFound, "story_not_found", "story not found")
		return
	}

	story, err := s.queries.GetStoryBySlug(r.Context(), slug)
	if errors.Is(err, pgx.ErrNoRows) {
		respond.WithError(w, http.StatusNotFound, "story_not_found", "story not found")
		return
	}
	if err != nil {
		respond.WithError(w, http.StatusInternalServerError, "database_error", "error getting story from database")
		s.logger.Error("error getting story from database", "error", err)
		return
	}

	respond.WithJSON(w, http.StatusOK, StoryDetail{
		Slug:    story.Slug,
		Title:   story.Title,
		Excerpt: story.Excerpt,
		Body:    story.Body,
		Author: Player{
			MinecraftID: story.MinecraftID,
			Username:    story.Username,
		},
		PublishedAt: story.PublishedAt,
		UpdatedAt:   story.UpdatedAt,
	})
}
