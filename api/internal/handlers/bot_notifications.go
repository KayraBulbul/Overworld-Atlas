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
	NotificationKindStoryPublished       = "story_published"
	NotificationKindEventPublished       = "event_published"
	NotificationKindEventReminder        = "event_reminder"
	NotificationKindApplicationSubmitted = "application_submitted"
	NotificationKindApplicationApproved  = "application_approved"
	NotificationKindApplicationDenied    = "application_denied"
)

type applicationSubmittedPayload struct {
	DiscordID         string `json:"discordId"`
	MinecraftUsername string `json:"minecraftUsername"`
	Note              string `json:"note"`
}

type applicationDecisionPayload struct {
	DiscordID         string `json:"discordId"`
	MinecraftUsername string `json:"minecraftUsername"`
}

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

// runInTx runs fn inside a PostgreSQL transaction when txStarter is configured,
// or directly against queries when txStarter is nil (e.g. unit tests without tx mocks).
func runInTx(ctx context.Context, txStarter TxStarter, queries *database.Queries, fn func(q *database.Queries) error) error {
	if txStarter == nil {
		return fn(queries)
	}
	tx, err := txStarter.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := fn(queries.WithTx(tx)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// BotNotifier enqueues and invalidates deduplicated outbox notifications for the Discord bot.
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

func (n *BotNotifier) resolveQueries(q *database.Queries) *database.Queries {
	if q != nil {
		return q
	}
	if n != nil {
		return n.queries
	}
	return nil
}

func (n *BotNotifier) EnqueueWithQueries(
	ctx context.Context,
	q *database.Queries,
	kind, dedupeKey string,
	payload any,
	now time.Time,
) error {
	target := n.resolveQueries(q)
	if target == nil {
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

	return target.EnqueueBotNotification(ctx, database.EnqueueBotNotificationParams{
		NotificationID: notificationID,
		Kind:           kind,
		DedupeKey:      dedupe,
		Payload:        raw,
		CreatedAt:      pgtype.Timestamptz{Time: now.UTC(), Valid: true},
	})
}

func (n *BotNotifier) Enqueue(ctx context.Context, kind, dedupeKey string, payload any, now time.Time) error {
	return n.EnqueueWithQueries(ctx, nil, kind, dedupeKey, payload, now)
}

func (n *BotNotifier) lookupPlayerDiscordID(ctx context.Context, q *database.Queries, playerID pgtype.UUID) (*string, error) {
	target := n.resolveQueries(q)
	if target == nil || !playerID.Valid {
		return nil, nil
	}
	user, err := target.GetUserByPlayerID(ctx, playerID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("resolve discord id for notification: %w", err)
	}
	if user.DiscordID == "" {
		return nil, nil
	}
	id := user.DiscordID
	return &id, nil
}

func (n *BotNotifier) NotifyStoryPublishedTx(
	ctx context.Context,
	q *database.Queries,
	storyID pgtype.UUID,
	authorPlayerID pgtype.UUID,
	authorUsername string,
	authorMinecraftID pgtype.UUID,
	slug, title, excerpt string,
	publishedAt pgtype.Timestamptz,
	now time.Time,
) error {
	if n == nil || !storyID.Valid {
		return nil
	}
	discordID, err := n.lookupPlayerDiscordID(ctx, q, authorPlayerID)
	if err != nil {
		return err
	}
	payload := storyPublishedPayload{
		Slug:        slug,
		Title:       title,
		Excerpt:     excerpt,
		PublishedAt: publishedAt,
		Author: notificationActor{
			Username:    authorUsername,
			MinecraftID: authorMinecraftID,
			DiscordID:   discordID,
		},
	}
	dedupeKey := "story_published:" + auth.FormatUUID(storyID)
	return n.EnqueueWithQueries(ctx, q, NotificationKindStoryPublished, dedupeKey, payload, now)
}

func (n *BotNotifier) NotifyEventPublishedTx(
	ctx context.Context,
	q *database.Queries,
	eventID pgtype.UUID,
	organiserPlayerID pgtype.UUID,
	organiserUsername string,
	organiserMinecraftID pgtype.UUID,
	slug, title, description string,
	startDate, endDate, publishedAt pgtype.Timestamptz,
	now time.Time,
) error {
	if n == nil || !eventID.Valid {
		return nil
	}
	discordID, err := n.lookupPlayerDiscordID(ctx, q, organiserPlayerID)
	if err != nil {
		return err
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
			DiscordID:   discordID,
		},
	}
	dedupeKey := "event_published:" + auth.FormatUUID(eventID)
	return n.EnqueueWithQueries(ctx, q, NotificationKindEventPublished, dedupeKey, payload, now)
}

func (n *BotNotifier) CancelPendingStoryNotificationsTx(ctx context.Context, q *database.Queries, storyID pgtype.UUID) error {
	target := n.resolveQueries(q)
	if n == nil || target == nil || !storyID.Valid {
		return nil
	}
	return target.DeletePendingBotNotificationsByDedupePrefix(ctx, "story_published:"+auth.FormatUUID(storyID))
}

func (n *BotNotifier) CancelPendingEventRemindersTx(ctx context.Context, q *database.Queries, eventID pgtype.UUID) error {
	target := n.resolveQueries(q)
	if n == nil || target == nil || !eventID.Valid {
		return nil
	}
	return target.DeletePendingBotNotificationsByDedupePrefix(ctx, "event_reminder_1h:"+auth.FormatUUID(eventID)+":")
}

func (n *BotNotifier) CancelPendingEventNotificationsTx(ctx context.Context, q *database.Queries, eventID pgtype.UUID) error {
	target := n.resolveQueries(q)
	if n == nil || target == nil || !eventID.Valid {
		return nil
	}
	if err := target.DeletePendingBotNotificationsByDedupePrefix(ctx, "event_reminder_1h:"+auth.FormatUUID(eventID)+":"); err != nil {
		return err
	}
	return target.DeletePendingBotNotificationsByDedupePrefix(ctx, "event_published:"+auth.FormatUUID(eventID))
}

func (n *BotNotifier) NotifyApplicationSubmittedTx(
	ctx context.Context,
	q *database.Queries,
	applicationID pgtype.UUID,
	discordID, minecraftUsername, note string,
	now time.Time,
) error {
	if n == nil || !applicationID.Valid {
		return nil
	}
	payload := applicationSubmittedPayload{
		DiscordID:         discordID,
		MinecraftUsername: minecraftUsername,
		Note:              note,
	}
	dedupeKey := "application_submitted:" + auth.FormatUUID(applicationID)
	return n.EnqueueWithQueries(ctx, q, NotificationKindApplicationSubmitted, dedupeKey, payload, now)
}

func (n *BotNotifier) CancelPendingApplicationSubmittedTx(ctx context.Context, q *database.Queries, applicationID pgtype.UUID) error {
	target := n.resolveQueries(q)
	if n == nil || target == nil || !applicationID.Valid {
		return nil
	}
	return target.DeletePendingBotNotificationsByDedupePrefix(ctx, "application_submitted:"+auth.FormatUUID(applicationID))
}

func (n *BotNotifier) NotifyApplicationApprovedTx(
	ctx context.Context,
	q *database.Queries,
	applicationID pgtype.UUID,
	discordID, minecraftUsername string,
	now time.Time,
) error {
	if n == nil || !applicationID.Valid {
		return nil
	}
	payload := applicationDecisionPayload{
		DiscordID:         discordID,
		MinecraftUsername: minecraftUsername,
	}
	dedupeKey := "application_approved:" + auth.FormatUUID(applicationID)
	return n.EnqueueWithQueries(ctx, q, NotificationKindApplicationApproved, dedupeKey, payload, now)
}

func (n *BotNotifier) NotifyApplicationDeniedTx(
	ctx context.Context,
	q *database.Queries,
	applicationID pgtype.UUID,
	discordID, minecraftUsername string,
	now time.Time,
) error {
	if n == nil || !applicationID.Valid {
		return nil
	}
	payload := applicationDecisionPayload{
		DiscordID:         discordID,
		MinecraftUsername: minecraftUsername,
	}
	dedupeKey := "application_denied:" + auth.FormatUUID(applicationID)
	return n.EnqueueWithQueries(ctx, q, NotificationKindApplicationDenied, dedupeKey, payload, now)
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
