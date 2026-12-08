package handlers

import (
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/KayraBulbul/Overworld-Atlas/api/internal/auth"
	database "github.com/KayraBulbul/Overworld-Atlas/api/internal/database/generated"
	"github.com/KayraBulbul/Overworld-Atlas/api/internal/respond"
	"github.com/jackc/pgx/v5/pgtype"
)

type AccountHandler struct {
	queries *database.Queries
	logger  *slog.Logger
	now     func() time.Time
}

type AccountStoryItem struct {
	StorySummary
	IsPublished bool               `json:"isPublished"`
	UpdatedAt   pgtype.Timestamptz `json:"updatedAt"`
}

type AccountEventItem struct {
	EventSummary
	IsPublished bool               `json:"isPublished"`
	UpdatedAt   pgtype.Timestamptz `json:"updatedAt"`
}

func NewAccountHandler(queries *database.Queries, logger *slog.Logger) *AccountHandler {
	return &AccountHandler{
		queries: queries,
		logger:  logger,
		now:     func() time.Time { return time.Now().UTC() },
	}
}

type updatePreferencesRequest struct {
	ThemePreference *string `json:"themePreference"`
}

func (h *AccountHandler) UpdatePreferencesHandler(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		respond.WithError(w, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
		return
	}

	var req updatePreferencesRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	var themeParam pgtype.Text
	if req.ThemePreference != nil {
		trimmed := strings.TrimSpace(*req.ThemePreference)
		if trimmed != "" {
			if trimmed != "light" && trimmed != "dark" {
				respond.WithError(w, http.StatusBadRequest, "validation_error", "themePreference must be 'light', 'dark', or null.")
				return
			}
			themeParam = pgtype.Text{String: trimmed, Valid: true}
		}
	}

	now := pgtype.Timestamptz{Time: h.now().UTC(), Valid: true}
	updated, err := h.queries.UpdateUserThemePreference(r.Context(), database.UpdateUserThemePreferenceParams{
		UserID:          user.UserID,
		ThemePreference: themeParam,
		UpdatedAt:       now,
	})
	if err != nil {
		serverError(w, h.logger, "error updating account preferences", err)
		return
	}

	profile := accountProfileFromSession(user)
	profile.ThemePreference = pgTextPtr(updated.ThemePreference)

	respond.WithJSON(w, http.StatusOK, struct {
		User AccountProfile `json:"user"`
	}{User: profile})
}

func (h *AccountHandler) ListMyStoriesHandler(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		respond.WithError(w, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
		return
	}

	if !user.PlayerID.Valid {
		respond.WithJSON(w, http.StatusOK, struct {
			Stories []AccountStoryItem `json:"stories"`
		}{Stories: []AccountStoryItem{}})
		return
	}

	rows, err := h.queries.ListStoriesByAuthor(r.Context(), user.PlayerID)
	if err != nil {
		serverError(w, h.logger, "error listing user stories", err)
		return
	}

	items := make([]AccountStoryItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, AccountStoryItem{
			StorySummary: StorySummary{
				Slug:        row.Slug,
				Title:       row.Title,
				Excerpt:     row.Excerpt,
				Author:      Player{MinecraftID: row.MinecraftID, Username: row.Username},
				PublishedAt: row.PublishedAt,
			},
			IsPublished: row.IsPublished,
			UpdatedAt:   row.UpdatedAt,
		})
	}

	respond.WithJSON(w, http.StatusOK, struct {
		Stories []AccountStoryItem `json:"stories"`
	}{Stories: items})
}

func (h *AccountHandler) ListMyEventsHandler(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		respond.WithError(w, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
		return
	}

	if !user.PlayerID.Valid {
		respond.WithJSON(w, http.StatusOK, struct {
			Events []AccountEventItem `json:"events"`
		}{Events: []AccountEventItem{}})
		return
	}

	rows, err := h.queries.ListEventsByOrganiser(r.Context(), user.PlayerID)
	if err != nil {
		serverError(w, h.logger, "error listing user events", err)
		return
	}

	now := h.now().UTC()
	items := make([]AccountEventItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, AccountEventItem{
			EventSummary: EventSummary{
				Slug:        row.Slug,
				Title:       row.Title,
				Description: row.Description,
				Organiser:   Player{MinecraftID: row.MinecraftID, Username: row.Username},
				StartDate:   row.StartDate,
				EndDate:     row.EndDate,
				PublishedAt: row.PublishedAt,
				Status:      deriveEventStatus(row.StartDate, row.EndDate, now),
			},
			IsPublished: row.IsPublished,
			UpdatedAt:   row.UpdatedAt,
		})
	}

	respond.WithJSON(w, http.StatusOK, struct {
		Events []AccountEventItem `json:"events"`
	}{Events: items})
}
