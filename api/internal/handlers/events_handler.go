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
	Slug        string             `json:"slug"`
	Title       string             `json:"title"`
	Description string             `json:"description"`
	Organiser   Player             `json:"organiser"`
	StartDate   pgtype.Timestamptz `json:"start_date"`
	EndDate     pgtype.Timestamptz `json:"end_date"`
	PublishedAt pgtype.Timestamptz `json:"published_at"`
	UpdatedAt   pgtype.Timestamptz `json:"updated_at"`
	Status      string             `json:"status"`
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
	query := r.URL.Query()
	if query.Has("status") {
		status = strings.TrimSpace(query.Get("status"))
		if status != EventStatusUpcoming && status != EventStatusOngoing && status != EventStatusPast {
			respond.WithError(w, http.StatusBadRequest, "validation_error", "status must be one of: upcoming, ongoing, past")
			return
		}
	}

	nowTime := e.now().UTC()
	now := pgtype.Timestamptz{
		Time:  nowTime,
		Valid: true,
	}

	events := make([]EventSummary, 0)
	var totalItems int64

	switch status {
	case EventStatusUpcoming:
		dbEvents, err := e.queries.GetPageOfUpcomingEvents(r.Context(), database.GetPageOfUpcomingEventsParams{
			Limit:  pagination.pageSize,
			Offset: pagination.offset,
			Now:    now,
		})
		if err != nil {
			respond.WithError(w, http.StatusInternalServerError, "database_error", "error getting upcoming events page")
			e.logger.Error("error getting upcoming events page from database", "error", err)
			return
		}

		totalItems, err = e.queries.GetUpcomingCount(r.Context(), now)
		if err != nil {
			respond.WithError(w, http.StatusInternalServerError, "database_error", "error getting upcoming event count")
			e.logger.Error("error getting upcoming event count", "error", err)
			return
		}

		for _, event := range dbEvents {
			events = append(events, EventSummary{
				Slug:        event.Slug,
				Title:       event.Title,
				Description: event.Description,
				Organiser: Player{
					MinecraftID: event.MinecraftID,
					Username:    event.Username,
				},
				StartDate:   event.StartDate,
				EndDate:     event.EndDate,
				PublishedAt: event.PublishedAt,
				Status:      EventStatusUpcoming,
			})
		}

	case EventStatusOngoing:
		dbEvents, err := e.queries.GetPageOfOngoingEvents(r.Context(), database.GetPageOfOngoingEventsParams{
			Limit:  pagination.pageSize,
			Offset: pagination.offset,
			Now:    now,
		})
		if err != nil {
			respond.WithError(w, http.StatusInternalServerError, "database_error", "error getting ongoing events page")
			e.logger.Error("error getting ongoing events page from database", "error", err)
			return
		}

		totalItems, err = e.queries.GetOngoingCount(r.Context(), now)
		if err != nil {
			respond.WithError(w, http.StatusInternalServerError, "database_error", "error getting ongoing event count")
			e.logger.Error("error getting ongoing event count", "error", err)
			return
		}

		for _, event := range dbEvents {
			events = append(events, EventSummary{
				Slug:        event.Slug,
				Title:       event.Title,
				Description: event.Description,
				Organiser: Player{
					MinecraftID: event.MinecraftID,
					Username:    event.Username,
				},
				StartDate:   event.StartDate,
				EndDate:     event.EndDate,
				PublishedAt: event.PublishedAt,
				Status:      EventStatusOngoing,
			})
		}

	case EventStatusPast:
		dbEvents, err := e.queries.GetPageOfPastEvents(r.Context(), database.GetPageOfPastEventsParams{
			Limit:  pagination.pageSize,
			Offset: pagination.offset,
			Now:    now,
		})
		if err != nil {
			respond.WithError(w, http.StatusInternalServerError, "database_error", "error getting past events page")
			e.logger.Error("error getting past events page from database", "error", err)
			return
		}

		totalItems, err = e.queries.GetPastCount(r.Context(), now)
		if err != nil {
			respond.WithError(w, http.StatusInternalServerError, "database_error", "error getting past event count")
			e.logger.Error("error getting past event count", "error", err)
			return
		}

		for _, event := range dbEvents {
			events = append(events, EventSummary{
				Slug:        event.Slug,
				Title:       event.Title,
				Description: event.Description,
				Organiser: Player{
					MinecraftID: event.MinecraftID,
					Username:    event.Username,
				},
				StartDate:   event.StartDate,
				EndDate:     event.EndDate,
				PublishedAt: event.PublishedAt,
				Status:      EventStatusPast,
			})
		}
	}

	meta := buildPaginationMeta(pagination, totalItems)

	type response struct {
		Events     []EventSummary `json:"events"`
		Status     string         `json:"status"`
		PageNum    uint32         `json:"page"`
		PageSize   uint32         `json:"page_size"`
		TotalItems uint32         `json:"total_items"`
		TotalPages uint32         `json:"total_pages"`
		Previous   bool           `json:"has_previous"`
		Next       bool           `json:"has_next"`
	}

	respond.WithJSON(w, http.StatusOK, response{
		Events:     events,
		Status:     status,
		PageNum:    meta.PageNum,
		PageSize:   meta.PageSize,
		TotalItems: meta.TotalItems,
		TotalPages: meta.TotalPages,
		Previous:   meta.Previous,
		Next:       meta.Next,
	})
}

func (e *EventsHandler) GetEventBySlugHandler(w http.ResponseWriter, r *http.Request) {
	slug := strings.TrimSpace(r.PathValue("slug"))
	if slug == "" {
		respond.WithError(w, http.StatusNotFound, "event_not_found", "event not found")
		return
	}

	event, err := e.queries.GetEventBySlug(r.Context(), slug)
	if errors.Is(err, pgx.ErrNoRows) {
		respond.WithError(w, http.StatusNotFound, "event_not_found", "event not found")
		return
	}
	if err != nil {
		respond.WithError(w, http.StatusInternalServerError, "database_error", "error getting event from database")
		e.logger.Error("error getting event from database", "error", err)
		return
	}

	nowTime := e.now().UTC()

	respond.WithJSON(w, http.StatusOK, EventDetail{
		Slug:        event.Slug,
		Title:       event.Title,
		Description: event.Description,
		Organiser: Player{
			MinecraftID: event.MinecraftID,
			Username:    event.Username,
		},
		StartDate:   event.StartDate,
		EndDate:     event.EndDate,
		PublishedAt: event.PublishedAt,
		UpdatedAt:   event.UpdatedAt,
		Status:      deriveEventStatus(event.StartDate, event.EndDate, nowTime),
	})
}
