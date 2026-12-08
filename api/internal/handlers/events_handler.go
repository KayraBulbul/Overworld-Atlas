package handlers

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	database "github.com/KayraBulbul/Overworld-Atlas/api/internal/database/generated"
	"github.com/KayraBulbul/Overworld-Atlas/api/internal/respond"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

const (
	EventStatusUpcoming = "upcoming"
	EventStatusOngoing  = "ongoing"
	EventStatusPast     = "past"
)

type EventsHandler struct {
	queries *database.Queries
	logger  *slog.Logger
	now     func() time.Time
}

type EventSummary struct {
	Slug        string             `json:"slug"`
	Title       string             `json:"title"`
	Description string             `json:"description"`
	Organiser   Player             `json:"organiser"`
	StartDate   pgtype.Timestamptz `json:"start_date"`
	EndDate     pgtype.Timestamptz `json:"end_date"`
	PublishedAt pgtype.Timestamptz `json:"published_at"`
	Status      string             `json:"status"`
}

type EventDetail struct {
	EventSummary
	UpdatedAt pgtype.Timestamptz `json:"updated_at"`
}

func NewEventsHandler(queries *database.Queries, logger *slog.Logger) *EventsHandler {
	return &EventsHandler{
		queries: queries,
		logger:  logger,
		now:     func() time.Time { return time.Now().UTC() },
	}
}

func deriveEventStatus(startDate, endDate pgtype.Timestamptz, now time.Time) string {
	if startDate.Valid && startDate.Time.After(now) {
		return EventStatusUpcoming
	}
	if endDate.Valid && endDate.Time.After(now) {
		return EventStatusOngoing
	}
	return EventStatusPast
}

func (e *EventsHandler) GetEventsPageHandler(w http.ResponseWriter, r *http.Request) {
	pagination, errMsg := parsePagination(r)
	if errMsg != "" {
		respond.WithError(w, http.StatusBadRequest, "validation_error", errMsg)
		return
	}

	status := EventStatusUpcoming
	if query := r.URL.Query(); query.Has("status") {
		status = strings.TrimSpace(query.Get("status"))
		if status != EventStatusUpcoming && status != EventStatusOngoing && status != EventStatusPast {
			respond.WithError(w, http.StatusBadRequest, "validation_error", "status must be one of: upcoming, ongoing, past")
			return
		}
	}

	now := pgtype.Timestamptz{Time: e.now().UTC(), Valid: true}

	dbEvents, err := e.queries.ListEventsPage(r.Context(), database.ListEventsPageParams{
		Limit:  pagination.pageSize,
		Offset: pagination.offset,
		Status: status,
		Now:    now,
	})
	if err != nil {
		serverError(w, e.logger, "error getting events page", err)
		return
	}

	totalItems, err := e.queries.CountEvents(r.Context(), database.CountEventsParams{
		Status: status,
		Now:    now,
	})
	if err != nil {
		serverError(w, e.logger, "error getting event count", err)
		return
	}

	events := make([]EventSummary, 0, len(dbEvents))
	for _, event := range dbEvents {
		events = append(events, EventSummary{
			Slug:        event.Slug,
			Title:       event.Title,
			Description: event.Description,
			Organiser:   Player{MinecraftID: event.MinecraftID, Username: event.Username},
			StartDate:   event.StartDate,
			EndDate:     event.EndDate,
			PublishedAt: event.PublishedAt,
			Status:      status,
		})
	}

	respond.WithJSON(w, http.StatusOK, struct {
		Events []EventSummary `json:"events"`
		Status string         `json:"status"`
		paginationMeta
	}{
		Events:         events,
		Status:         status,
		paginationMeta: buildPaginationMeta(pagination, totalItems),
	})
}

func (e *EventsHandler) GetEventBySlugHandler(w http.ResponseWriter, r *http.Request) {
	slug := strings.TrimSpace(r.PathValue("slug"))

	event, err := e.queries.GetEventBySlug(r.Context(), slug)
	if errors.Is(err, pgx.ErrNoRows) {
		respond.WithError(w, http.StatusNotFound, "event_not_found", "event not found")
		return
	}
	if err != nil {
		serverError(w, e.logger, "error getting event from database", err)
		return
	}

	respond.WithJSON(w, http.StatusOK, EventDetail{
		EventSummary: EventSummary{
			Slug:        event.Slug,
			Title:       event.Title,
			Description: event.Description,
			Organiser:   Player{MinecraftID: event.MinecraftID, Username: event.Username},
			StartDate:   event.StartDate,
			EndDate:     event.EndDate,
			PublishedAt: event.PublishedAt,
			Status:      deriveEventStatus(event.StartDate, event.EndDate, e.now().UTC()),
		},
		UpdatedAt: event.UpdatedAt,
	})
}
