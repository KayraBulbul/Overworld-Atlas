package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/KayraBulbul/Overworld-Atlas/api/internal/auth"
	database "github.com/KayraBulbul/Overworld-Atlas/api/internal/database/generated"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

const (
	NotificationKindStoryPublished = "story_published"
	NotificationKindEventPublished = "event_published"
	NotificationKindEventReminder  = "event_reminder"
)

type notificationActor struct {
	Username    string      `json:"username"`
	MinecraftID pgtype.UUID `json:"minecraftId"`
	DiscordID   *string     `json:"discordId,omitempty"`
}

type storyPublishedPayload struct {
	Slug        string             `json:"slug"`
	Title       string             `json:"title"`
	Excerpt     string             `json:"excerpt"`
	PublishedAt pgtype.Timestamptz `json:"publishedAt"`
	Author      notificationActor  `json:"author"`
}

type eventNotificationPayload struct {
	Slug        string             `json:"slug"`
	Title       string             `json:"title"`
	Description string             `json:"description"`
	StartDate   pgtype.Timestamptz `json:"startDate"`
	EndDate     pgtype.Timestamptz `json:"endDate"`
	PublishedAt pgtype.Timestamptz `json:"publishedAt"`
	Organiser   notificationActor  `json:"organiser"`
}

// BotNotifier enqueues deduplicated outbox notifications for the Discord bot.
// All notification calls are best-effort so bot delivery issues never fail user writes.
type BotNotifier struct {
	queries *database.Queries
	logger  *slog.Logger
}

func NewBotNotifier(queries *database.Queries, logger *slog.Logger) *BotNotifier {
	if logger == nil {
		logger = slog.Default()
	}
	return &BotNotifier{
		queries: queries,
		logger:  logger,
	}
}

func (n *BotNotifier) Enqueue(ctx context.Context, kind, dedupeKey string, payload any, now time.Time) error {
	if n == nil || n.queries == nil {
		return nil
	}

	raw, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal bot notification payload: %w", err)
	}

	notificationID, err := auth.NewUUID()
	if err != nil {
		return fmt.Errorf("generate bot notification id: %w", err)
	}

	var dedupe pgtype.Text
	if dedupeKey != "" {
		dedupe = pgtype.Text{String: dedupeKey, Valid: true}
	}

	return n.queries.EnqueueBotNotification(ctx, database.EnqueueBotNotificationParams{
		NotificationID: notificationID,
		Kind:           kind,
		DedupeKey:      dedupe,
		Payload:        raw,
		CreatedAt:      pgtype.Timestamptz{Time: now.UTC(), Valid: true},
	})
}

func (n *BotNotifier) lookupPlayerDiscordID(ctx context.Context, playerID pgtype.UUID) *string {
	if n == nil || n.queries == nil || !playerID.Valid {
		return nil
	}
	user, err := n.queries.GetUserByPlayerID(ctx, playerID)
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			n.logger.Warn("failed to resolve discord id for notification", "error", err)
		}
		return nil
	}
	if user.DiscordID == "" {
		return nil
	}
	id := user.DiscordID
	return &id
}

func (n *BotNotifier) NotifyStoryPublished(
	ctx context.Context,
	storyID pgtype.UUID,
	authorPlayerID pgtype.UUID,
	authorUsername string,
	authorMinecraftID pgtype.UUID,
	slug, title, excerpt string,
	publishedAt pgtype.Timestamptz,
	now time.Time,
) {
	if n == nil || n.queries == nil || !storyID.Valid {
		return
	}
	payload := storyPublishedPayload{
		Slug:        slug,
		Title:       title,
		Excerpt:     excerpt,
		PublishedAt: publishedAt,
		Author: notificationActor{
			Username:    authorUsername,
			MinecraftID: authorMinecraftID,
			DiscordID:   n.lookupPlayerDiscordID(ctx, authorPlayerID),
		},
	}
	dedupeKey := "story_published:" + auth.FormatUUID(storyID)
	if err := n.Enqueue(ctx, NotificationKindStoryPublished, dedupeKey, payload, now); err != nil {
		n.logger.Warn("failed to enqueue story published notification", "slug", slug, "error", err)
	}
}

func (n *BotNotifier) NotifyEventPublished(
	ctx context.Context,
	eventID pgtype.UUID,
	organiserPlayerID pgtype.UUID,
	organiserUsername string,
	organiserMinecraftID pgtype.UUID,
	slug, title, description string,
	startDate, endDate, publishedAt pgtype.Timestamptz,
	now time.Time,
) {
	if n == nil || n.queries == nil || !eventID.Valid {
		return
	}
	payload := eventNotificationPayload{
		Slug:        slug,
		Title:       title,
		Description: description,
		StartDate:   startDate,
		EndDate:     endDate,
		PublishedAt: publishedAt,
		Organiser: notificationActor{
			Username:    organiserUsername,
			MinecraftID: organiserMinecraftID,
			DiscordID:   n.lookupPlayerDiscordID(ctx, organiserPlayerID),
		},
	}
	dedupeKey := "event_published:" + auth.FormatUUID(eventID)
	if err := n.Enqueue(ctx, NotificationKindEventPublished, dedupeKey, payload, now); err != nil {
		n.logger.Warn("failed to enqueue event published notification", "slug", slug, "error", err)
	}
}

func (n *BotNotifier) EnqueueDueEventReminders(ctx context.Context, now time.Time, window time.Duration) error {
	if n == nil || n.queries == nil || window <= 0 {
		return nil
	}

	utcNow := now.UTC()
	rows, err := n.queries.ListEventsStartingBetween(ctx, database.ListEventsStartingBetweenParams{
		WindowStart: pgtype.Timestamptz{Time: utcNow, Valid: true},
		WindowEnd:   pgtype.Timestamptz{Time: utcNow.Add(window), Valid: true},
	})
	if err != nil {
		return fmt.Errorf("list events starting soon: %w", err)
	}

	for _, ev := range rows {
		var discordID *string
		if ev.DiscordID.Valid && ev.DiscordID.String != "" {
			id := ev.DiscordID.String
			discordID = &id
		}
		payload := eventNotificationPayload{
			Slug:        ev.Slug,
			Title:       ev.Title,
			Description: ev.Description,
			StartDate:   ev.StartDate,
			EndDate:     ev.EndDate,
			PublishedAt: ev.PublishedAt,
			Organiser: notificationActor{
				Username:    ev.Username,
				MinecraftID: ev.MinecraftID,
				DiscordID:   discordID,
			},
		}
		dedupeKey := fmt.Sprintf("event_reminder_1h:%s:%d", auth.FormatUUID(ev.EventID), ev.StartDate.Time.UTC().Unix())
		if err := n.Enqueue(ctx, NotificationKindEventReminder, dedupeKey, payload, utcNow); err != nil {
			n.logger.Warn("failed to enqueue event reminder notification", "slug", ev.Slug, "error", err)
		}
	}
	return nil
}
