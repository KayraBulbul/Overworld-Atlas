package handlers

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/KayraBulbul/Overworld-Atlas/api/internal/auth"
	database "github.com/KayraBulbul/Overworld-Atlas/api/internal/database/generated"
	"github.com/KayraBulbul/Overworld-Atlas/api/internal/respond"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

const (
	EventStatusUpcoming = "upcoming"
	EventStatusOngoing  = "ongoing"
	EventStatusPast     = "past"

	minEventTitleRunes = 3
	maxEventTitleRunes = 160
	minEventDescRunes  = 10
	maxEventDescRunes  = 15000
)

type EventsHandler struct {
	queries   *database.Queries
	txStarter TxStarter
	notifier  *BotNotifier
	logger    *slog.Logger
	now       func() time.Time
}

type EventSummary struct {
	Slug        string             `json:"slug"`
	Title       string             `json:"title"`
	Description string             `json:"description"`
	Organiser   Player             `json:"organiser"`
	StartDate   pgtype.Timestamptz `json:"startDate"`
	EndDate     pgtype.Timestamptz `json:"endDate"`
	PublishedAt pgtype.Timestamptz `json:"publishedAt"`
	Status      string             `json:"status"`
}

type EventDetail struct {
	EventSummary
	UpdatedAt   pgtype.Timestamptz `json:"updatedAt"`
	IsPublished bool               `json:"isPublished"`
	CanManage   bool               `json:"canManage"`
}

func NewEventsHandler(queries *database.Queries, logger *slog.Logger) *EventsHandler {
	return &EventsHandler{
		queries: queries,
		logger:  logger,
		now:     func() time.Time { return time.Now().UTC() },
	}
}

func (e *EventsHandler) SetNotifier(notifier *BotNotifier) {
	e.notifier = notifier
}

func (e *EventsHandler) SetTxStarter(txStarter TxStarter) {
	e.txStarter = txStarter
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
	user, authenticated := auth.UserFromContext(r.Context())

	event, err := e.queries.GetEventBySlugAnyStatus(r.Context(), slug)
	if errors.Is(err, pgx.ErrNoRows) {
		respond.WithError(w, http.StatusNotFound, "event_not_found", "event not found")
		return
	}
	if err != nil {
		serverError(w, e.logger, "error getting event from database", err)
		return
	}

	canManage := authenticated && user.CanManageOwner(event.OrganiserID)
	if !event.IsPublished && !canManage {
		respond.WithError(w, http.StatusNotFound, "event_not_found", "event not found")
		return
	}

	w.Header().Add("Vary", "Cookie")
	if authenticated || !event.IsPublished {
		w.Header().Set("Cache-Control", "no-store")
	} else {
		w.Header().Set("Cache-Control", "private, no-cache")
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
		UpdatedAt:   event.UpdatedAt,
		IsPublished: event.IsPublished,
		CanManage:   canManage,
	})
}

type eventWriteRequest struct {
	Title       string  `json:"title"`
	Description string  `json:"description"`
	StartDate   string  `json:"startDate"`
	EndDate     *string `json:"endDate"`
	IsPublished *bool   `json:"isPublished"`
}

func validateEventFields(req eventWriteRequest) (title, description string, startDate, endDate pgtype.Timestamptz, errMsg string) {
	title = strings.TrimSpace(req.Title)
	description = strings.TrimSpace(req.Description)

	titleLen := utf8.RuneCountInString(title)
	if titleLen < minEventTitleRunes || titleLen > maxEventTitleRunes {
		return "", "", pgtype.Timestamptz{}, pgtype.Timestamptz{}, "Title must be between 3 and 160 characters."
	}

	descLen := utf8.RuneCountInString(description)
	if descLen < minEventDescRunes || descLen > maxEventDescRunes {
		return "", "", pgtype.Timestamptz{}, pgtype.Timestamptz{}, "Description must be between 10 and 15,000 characters."
	}

	parsedStart, err := time.Parse(time.RFC3339, strings.TrimSpace(req.StartDate))
	if err != nil {
		return "", "", pgtype.Timestamptz{}, pgtype.Timestamptz{}, "Start date must be a valid RFC3339 timestamp."
	}
	startDate = pgtype.Timestamptz{Time: parsedStart.UTC(), Valid: true}

	if req.EndDate != nil && strings.TrimSpace(*req.EndDate) != "" {
		parsedEnd, err := time.Parse(time.RFC3339, strings.TrimSpace(*req.EndDate))
		if err != nil {
			return "", "", pgtype.Timestamptz{}, pgtype.Timestamptz{}, "End date must be a valid RFC3339 timestamp."
		}
		if !parsedEnd.After(parsedStart) {
			return "", "", pgtype.Timestamptz{}, pgtype.Timestamptz{}, "End date must be after start date."
		}
		endDate = pgtype.Timestamptz{Time: parsedEnd.UTC(), Valid: true}
	}

	return title, description, startDate, endDate, ""
}

func (e *EventsHandler) CreateEventHandler(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		respond.WithError(w, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
		return
	}
	if !user.HasLinkedPlayer() {
		respond.WithError(w, http.StatusForbidden, "player_link_required", "Link your Minecraft player profile before creating events.")
		return
	}

	var req eventWriteRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	title, description, startDate, endDate, errMsg := validateEventFields(req)
	if errMsg != "" {
		respond.WithError(w, http.StatusBadRequest, "validation_error", errMsg)
		return
	}

	isPublished := false
	if req.IsPublished != nil {
		isPublished = *req.IsPublished
	}

	slug, err := uniqueSlug(r.Context(), slugifyTitle(title), e.queries.EventSlugExists)
	if err != nil {
		serverError(w, e.logger, "error generating event slug", err)
		return
	}

	eventID, err := auth.NewUUID()
	if err != nil {
		serverError(w, e.logger, "error generating event id", err)
		return
	}

	nowTime := e.now().UTC()
	now := pgtype.Timestamptz{Time: nowTime, Valid: true}
	var publishedAt pgtype.Timestamptz
	if isPublished {
		publishedAt = now
	}

	var created database.Event
	err = runInTx(r.Context(), e.txStarter, e.queries, func(q *database.Queries) error {
		var txErr error
		created, txErr = q.CreateEvent(r.Context(), database.CreateEventParams{
			EventID:     eventID,
			OrganiserID: user.PlayerID,
			Title:       title,
			Description: description,
			Slug:        slug,
			StartDate:   startDate,
			EndDate:     endDate,
			CreatedAt:   now,
			UpdatedAt:   now,
			IsPublished: isPublished,
			PublishedAt: publishedAt,
		})
		if txErr != nil {
			return txErr
		}
		if created.IsPublished {
			return e.notifier.NotifyEventPublishedTx(
				r.Context(),
				q,
				created.EventID,
				created.OrganiserID,
				user.MinecraftUsername,
				user.MinecraftID,
				created.Slug,
				created.Title,
				created.Description,
				created.StartDate,
				created.EndDate,
				created.PublishedAt,
				nowTime,
			)
		}
		return nil
	})
	if err != nil {
		if isUniqueViolation(err) {
			respond.WithError(w, http.StatusConflict, "slug_conflict", "Could not reserve a unique slug; please try again.")
			return
		}
		serverError(w, e.logger, "error creating event", err)
		return
	}

	respond.WithJSON(w, http.StatusCreated, EventDetail{
		EventSummary: EventSummary{
			Slug:        created.Slug,
			Title:       created.Title,
			Description: created.Description,
			Organiser:   Player{MinecraftID: user.MinecraftID, Username: user.MinecraftUsername},
			StartDate:   created.StartDate,
			EndDate:     created.EndDate,
			PublishedAt: created.PublishedAt,
			Status:      deriveEventStatus(created.StartDate, created.EndDate, nowTime),
		},
		UpdatedAt:   created.UpdatedAt,
		IsPublished: created.IsPublished,
		CanManage:   true,
	})
}

func (e *EventsHandler) UpdateEventHandler(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		respond.WithError(w, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
		return
	}

	slug := strings.TrimSpace(r.PathValue("slug"))
	existing, err := e.queries.GetEventBySlugAnyStatus(r.Context(), slug)
	if errors.Is(err, pgx.ErrNoRows) {
		respond.WithError(w, http.StatusNotFound, "event_not_found", "event not found")
		return
	}
	if err != nil {
		serverError(w, e.logger, "error loading event for update", err)
		return
	}

	if !user.CanManageOwner(existing.OrganiserID) {
		respond.WithError(w, http.StatusForbidden, "forbidden", "You do not have permission to edit this event.")
		return
	}

	var req eventWriteRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	title, description, startDate, endDate, errMsg := validateEventFields(req)
	if errMsg != "" {
		respond.WithError(w, http.StatusBadRequest, "validation_error", errMsg)
		return
	}

	isPublished := existing.IsPublished
	if req.IsPublished != nil {
		isPublished = *req.IsPublished
	}

	nowTime := e.now().UTC()
	now := pgtype.Timestamptz{Time: nowTime, Valid: true}
	publishedAt := existing.PublishedAt
	if isPublished && !publishedAt.Valid {
		publishedAt = now
	}

	var updated database.Event
	err = runInTx(r.Context(), e.txStarter, e.queries, func(q *database.Queries) error {
		var txErr error
		updated, txErr = q.UpdateEvent(r.Context(), database.UpdateEventParams{
			EventID:     existing.EventID,
			Title:       title,
			Description: description,
			StartDate:   startDate,
			EndDate:     endDate,
			IsPublished: isPublished,
			PublishedAt: publishedAt,
			UpdatedAt:   now,
		})
		if txErr != nil {
			return txErr
		}
		if updated.IsPublished {
			if txErr = e.notifier.CancelPendingEventRemindersTx(r.Context(), q, updated.EventID); txErr != nil {
				return txErr
			}
			return e.notifier.NotifyEventPublishedTx(
				r.Context(),
				q,
				updated.EventID,
				updated.OrganiserID,
				existing.Username,
				existing.MinecraftID,
				updated.Slug,
				updated.Title,
				updated.Description,
				updated.StartDate,
				updated.EndDate,
				updated.PublishedAt,
				nowTime,
			)
		}
		return e.notifier.CancelPendingEventNotificationsTx(r.Context(), q, updated.EventID)
	})
	if err != nil {
		serverError(w, e.logger, "error updating event", err)
		return
	}

	respond.WithJSON(w, http.StatusOK, EventDetail{
		EventSummary: EventSummary{
			Slug:        updated.Slug,
			Title:       updated.Title,
			Description: updated.Description,
			Organiser:   Player{MinecraftID: existing.MinecraftID, Username: existing.Username},
			StartDate:   updated.StartDate,
			EndDate:     updated.EndDate,
			PublishedAt: updated.PublishedAt,
			Status:      deriveEventStatus(updated.StartDate, updated.EndDate, nowTime),
		},
		UpdatedAt:   updated.UpdatedAt,
		IsPublished: updated.IsPublished,
		CanManage:   true,
	})
}

func (e *EventsHandler) DeleteEventHandler(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		respond.WithError(w, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
		return
	}

	slug := strings.TrimSpace(r.PathValue("slug"))
	existing, err := e.queries.GetEventBySlugAnyStatus(r.Context(), slug)
	if errors.Is(err, pgx.ErrNoRows) {
		respond.WithError(w, http.StatusNotFound, "event_not_found", "event not found")
		return
	}
	if err != nil {
		serverError(w, e.logger, "error loading event for delete", err)
		return
	}

	if !user.CanManageOwner(existing.OrganiserID) {
		respond.WithError(w, http.StatusForbidden, "forbidden", "You do not have permission to delete this event.")
		return
	}

	if err := runInTx(r.Context(), e.txStarter, e.queries, func(q *database.Queries) error {
		if err := q.DeleteEvent(r.Context(), existing.EventID); err != nil {
			return err
		}
		return e.notifier.CancelPendingEventNotificationsTx(r.Context(), q, existing.EventID)
	}); err != nil {
		serverError(w, e.logger, "error deleting event", err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
