package handlers

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/KayraBulbul/Overworld-Atlas/api/internal/auth"
	database "github.com/KayraBulbul/Overworld-Atlas/api/internal/database/generated"
	"github.com/KayraBulbul/Overworld-Atlas/api/internal/respond"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

const (
	defaultNotificationLimit int32 = 25
	maxNotificationLimit     int32 = 50
	defaultReminderWindow          = time.Hour
)

type InternalHandler struct {
	queries        *database.Queries
	notifier       *BotNotifier
	logger         *slog.Logger
	now            func() time.Time
	reminderWindow time.Duration
}

type BotNotificationItem struct {
	ID        string             `json:"id"`
	Kind      string             `json:"kind"`
	Payload   json.RawMessage    `json:"payload"`
	CreatedAt pgtype.Timestamptz `json:"createdAt"`
}

type InternalUserStats struct {
	PublishedStories int `json:"publishedStories"`
	DraftStories     int `json:"draftStories"`
	PublishedEvents  int `json:"publishedEvents"`
	DraftEvents      int `json:"draftEvents"`
}

func NewInternalHandler(queries *database.Queries, notifier *BotNotifier, logger *slog.Logger) *InternalHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &InternalHandler{
		queries:        queries,
		notifier:       notifier,
		logger:         logger,
		now:            func() time.Time { return time.Now().UTC() },
		reminderWindow: defaultReminderWindow,
	}
}

func (h *InternalHandler) ListPendingNotificationsHandler(w http.ResponseWriter, r *http.Request) {
	limit := defaultNotificationLimit
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > int(maxNotificationLimit) {
			respond.WithError(w, http.StatusBadRequest, "validation_error", "limit must be an integer between 1 and 50")
			return
		}
		limit = int32(parsed)
	}

	now := h.now().UTC()
	if h.notifier != nil {
		if err := h.notifier.EnqueueDueEventReminders(r.Context(), now, h.reminderWindow); err != nil {
			h.logger.Warn("error enqueueing due event reminders", "error", err)
		}
	}

	rows, err := h.queries.ListPendingBotNotifications(r.Context(), limit)
	if err != nil {
		serverError(w, h.logger, "error listing pending bot notifications", err)
		return
	}

	items := make([]BotNotificationItem, 0, len(rows))
	for _, row := range rows {
		payload := json.RawMessage(row.Payload)
		if len(payload) == 0 {
			payload = json.RawMessage(`{}`)
		}
		items = append(items, BotNotificationItem{
			ID:        auth.FormatUUID(row.NotificationID),
			Kind:      row.Kind,
			Payload:   payload,
			CreatedAt: row.CreatedAt,
		})
	}

	respond.WithJSON(w, http.StatusOK, struct {
		Notifications []BotNotificationItem `json:"notifications"`
	}{Notifications: items})
}

func (h *InternalHandler) MarkNotificationDeliveredHandler(w http.ResponseWriter, r *http.Request) {
	id, err := auth.ParseUUID(r.PathValue("id"))
	if err != nil {
		respond.WithError(w, http.StatusBadRequest, "validation_error", "Invalid notification ID.")
		return
	}

	now := pgtype.Timestamptz{Time: h.now().UTC(), Valid: true}
	_, err = h.queries.MarkBotNotificationDelivered(r.Context(), database.MarkBotNotificationDeliveredParams{
		NotificationID: id,
		DeliveredAt:    now,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		respond.WithError(w, http.StatusNotFound, "notification_not_found", "Notification not found.")
		return
	}
	if err != nil {
		serverError(w, h.logger, "error marking bot notification delivered", err)
		return
	}

	respond.WithJSON(w, http.StatusOK, struct {
		Status string `json:"status"`
	}{Status: "delivered"})
}

func isValidDiscordSnowflake(raw string) bool {
	if len(raw) < 15 || len(raw) > 22 {
		return false
	}
	for i := 0; i < len(raw); i++ {
		if raw[i] < '0' || raw[i] > '9' {
			return false
		}
	}
	return true
}

func (h *InternalHandler) GetUserByDiscordIDHandler(w http.ResponseWriter, r *http.Request) {
	discordID := strings.TrimSpace(r.PathValue("discordId"))
	if !isValidDiscordSnowflake(discordID) {
		respond.WithError(w, http.StatusBadRequest, "validation_error", "Invalid Discord ID.")
		return
	}

	user, err := h.queries.GetUserByDiscordID(r.Context(), discordID)
	if errors.Is(err, pgx.ErrNoRows) {
		respond.WithError(w, http.StatusNotFound, "user_not_found", "User not found.")
		return
	}
	if err != nil {
		serverError(w, h.logger, "error loading user by discord id", err)
		return
	}

	profile := profileFromUserRow(
		user.UserID,
		user.DiscordID,
		user.DiscordUsername,
		user.DiscordGlobalName,
		user.DiscordAvatar,
		user.Role,
		user.ThemePreference,
		user.PlayerID,
		user.MinecraftID,
		user.PlayerUsername,
	)

	var stats InternalUserStats
	if user.PlayerID.Valid {
		stories, err := h.queries.ListStoriesByAuthor(r.Context(), user.PlayerID)
		if err != nil {
			serverError(w, h.logger, "error loading user stories for internal lookup", err)
			return
		}
		for _, s := range stories {
			if s.IsPublished {
				stats.PublishedStories++
			} else {
				stats.DraftStories++
			}
		}

		events, err := h.queries.ListEventsByOrganiser(r.Context(), user.PlayerID)
		if err != nil {
			serverError(w, h.logger, "error loading user events for internal lookup", err)
			return
		}
		for _, ev := range events {
			if ev.IsPublished {
				stats.PublishedEvents++
			} else {
				stats.DraftEvents++
			}
		}
	}

	respond.WithJSON(w, http.StatusOK, struct {
		User  AccountProfile    `json:"user"`
		Stats InternalUserStats `json:"stats"`
	}{
		User:  profile,
		Stats: stats,
	})
}
