package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/KayraBulbul/Overworld-Atlas/api/internal/auth"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/pashagolub/pgxmock/v4"
)

func mustUUID(t *testing.T, raw string) pgtype.UUID {
	t.Helper()
	id, err := auth.ParseUUID(raw)
	if err != nil {
		t.Fatalf("parse uuid %q: %v", raw, err)
	}
	return id
}

func TestInternalListPendingNotificationsAndReminders(t *testing.T) {
	pool, queries, logger := newMockQueries(t)
	notifier := NewBotNotifier(queries, logger)
	handler := NewInternalHandler(queries, notifier, logger)
	fixedNow := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	handler.now = func() time.Time { return fixedNow }

	eventID := mustUUID(t, "11111111-1111-4111-8111-111111111111")
	mcID := mustUUID(t, "22222222-2222-4222-8222-222222222222")
	notifID := mustUUID(t, "33333333-3333-4333-8333-333333333333")
	startAt := pgtype.Timestamptz{Time: fixedNow.Add(30 * time.Minute), Valid: true}
	pubAt := pgtype.Timestamptz{Time: fixedNow.Add(-2 * time.Hour), Valid: true}

	eventRows := pgxmock.NewRows([]string{
		"event_id", "slug", "title", "description", "start_date", "end_date", "published_at",
		"minecraft_id", "username", "discord_id",
	}).AddRow(
		eventID, "dragon-night", "Dragon Night", "Fight the dragon", startAt, pgtype.Timestamptz{}, pubAt,
		mcID, "Spizl", pgtype.Text{String: "123456789012345678", Valid: true},
	)
	pool.ExpectQuery("FROM events AS e").
		WithArgs(
			pgtype.Timestamptz{Time: fixedNow, Valid: true},
			pgtype.Timestamptz{Time: fixedNow.Add(time.Hour), Valid: true},
		).
		WillReturnRows(eventRows)

	pool.ExpectExec("INSERT INTO bot_notifications").
		WithArgs(
			pgxmock.AnyArg(),
			NotificationKindEventReminder,
			pgtype.Text{String: "event_reminder_1h:11111111-1111-4111-8111-111111111111:" + "1796812200", Valid: true},
			pgxmock.AnyArg(),
			pgtype.Timestamptz{Time: fixedNow, Valid: true},
		).
		WillReturnResult(pgxmock.NewResult("INSERT", 1))

	pendingRows := pgxmock.NewRows([]string{
		"notification_id", "kind", "payload", "created_at",
	}).AddRow(
		notifID,
		NotificationKindStoryPublished,
		[]byte(`{"slug":"spawn-town","title":"Spawn Town","author":{"username":"Spizl","discordId":"123456789012345678"}}`),
		pgtype.Timestamptz{Time: fixedNow, Valid: true},
	)
	pool.ExpectQuery("FROM bot_notifications").
		WithArgs(int32(10)).
		WillReturnRows(pendingRows)

	req := httptest.NewRequest(http.MethodGet, "/internal/v1/notifications/pending?limit=10", nil)
	rec := httptest.NewRecorder()
	handler.ListPendingNotificationsHandler(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Notifications []BotNotificationItem `json:"notifications"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if len(resp.Notifications) != 1 || resp.Notifications[0].ID != auth.FormatUUID(notifID) {
		t.Fatalf("unexpected notifications: %+v", resp.Notifications)
	}
	if err := pool.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestInternalListPendingNotificationsRejectsBadLimit(t *testing.T) {
	_, queries, logger := newMockQueries(t)
	handler := NewInternalHandler(queries, nil, logger)

	for _, query := range []string{"?limit=0", "?limit=51", "?limit=abc"} {
		req := httptest.NewRequest(http.MethodGet, "/internal/v1/notifications/pending"+query, nil)
		rec := httptest.NewRecorder()
		handler.ListPendingNotificationsHandler(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("query=%s status=%d, want 400", query, rec.Code)
		}
	}
}

func TestInternalMarkNotificationDelivered(t *testing.T) {
	t.Run("marks existing notification delivered", func(t *testing.T) {
		pool, queries, logger := newMockQueries(t)
		handler := NewInternalHandler(queries, nil, logger)
		fixedNow := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
		handler.now = func() time.Time { return fixedNow }

		notifID := mustUUID(t, "33333333-3333-4333-8333-333333333333")
		pool.ExpectQuery("UPDATE bot_notifications").
			WithArgs(notifID, pgtype.Timestamptz{Time: fixedNow, Valid: true}).
			WillReturnRows(pgxmock.NewRows([]string{"notification_id"}).AddRow(notifID))

		req := httptest.NewRequest(http.MethodPost, "/internal/v1/notifications/33333333-3333-4333-8333-333333333333/delivered", nil)
		req.SetPathValue("id", "33333333-3333-4333-8333-333333333333")
		rec := httptest.NewRecorder()
		handler.MarkNotificationDeliveredHandler(rec, req)

		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"delivered"`) {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("returns 404 for unknown notification", func(t *testing.T) {
		pool, queries, logger := newMockQueries(t)
		handler := NewInternalHandler(queries, nil, logger)

		notifID := mustUUID(t, "44444444-4444-4444-8444-444444444444")
		pool.ExpectQuery("UPDATE bot_notifications").
			WithArgs(notifID, pgxmock.AnyArg()).
			WillReturnError(pgx.ErrNoRows)

		req := httptest.NewRequest(http.MethodPost, "/internal/v1/notifications/44444444-4444-4444-8444-444444444444/delivered", nil)
		req.SetPathValue("id", "44444444-4444-4444-8444-444444444444")
		rec := httptest.NewRecorder()
		handler.MarkNotificationDeliveredHandler(rec, req)

		if rec.Code != http.StatusNotFound {
			t.Fatalf("status=%d, want 404", rec.Code)
		}
	})

	t.Run("returns 400 for invalid uuid", func(t *testing.T) {
		_, queries, logger := newMockQueries(t)
		handler := NewInternalHandler(queries, nil, logger)

		req := httptest.NewRequest(http.MethodPost, "/internal/v1/notifications/not-a-uuid/delivered", nil)
		req.SetPathValue("id", "not-a-uuid")
		rec := httptest.NewRecorder()
		handler.MarkNotificationDeliveredHandler(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status=%d, want 400", rec.Code)
		}
	})
}

func TestInternalGetUserByDiscordID(t *testing.T) {
	t.Run("returns profile and content stats", func(t *testing.T) {
		pool, queries, logger := newMockQueries(t)
		handler := NewInternalHandler(queries, nil, logger)

		userID := mustUUID(t, "11111111-1111-4111-8111-111111111111")
		playerID := mustUUID(t, "22222222-2222-4222-8222-222222222222")
		mcID := mustUUID(t, "33333333-3333-4333-8333-333333333333")
		now := pgtype.Timestamptz{Time: time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC), Valid: true}

		userRows := pgxmock.NewRows([]string{
			"user_id", "discord_id", "discord_username", "discord_global_name", "discord_avatar",
			"role", "player_id", "theme_preference", "created_at", "updated_at",
			"minecraft_id", "player_username",
		}).AddRow(
			userID, "123456789012345678", "kayra", pgtype.Text{String: "Kayra", Valid: true}, pgtype.Text{},
			auth.RoleMember, playerID, pgtype.Text{}, now, now,
			mcID, pgtype.Text{String: "Spizl", Valid: true},
		)
		pool.ExpectQuery("FROM users AS u").
			WithArgs("123456789012345678").
			WillReturnRows(userRows)

		storyRows := pgxmock.NewRows([]string{
			"story_id", "author_id", "slug", "title", "excerpt", "is_published", "published_at",
			"created_at", "updated_at", "cover_object_key", "cover_thumb_key", "cover_width", "cover_height",
			"minecraft_id", "username",
		}).
			AddRow(mustUUID(t, "55555555-5555-4555-8555-555555555555"), playerID, "s1", "S1", "E1", true, now, now, now, pgtype.Text{}, pgtype.Text{}, pgtype.Int4{}, pgtype.Int4{}, mcID, "Spizl").
			AddRow(mustUUID(t, "66666666-6666-4666-8666-666666666666"), playerID, "s2", "S2", "E2", false, pgtype.Timestamptz{}, now, now, pgtype.Text{}, pgtype.Text{}, pgtype.Int4{}, pgtype.Int4{}, mcID, "Spizl")
		pool.ExpectQuery("FROM stories AS s").
			WithArgs(playerID).
			WillReturnRows(storyRows)

		eventRows := pgxmock.NewRows([]string{
			"event_id", "organiser_id", "slug", "title", "description", "start_date", "end_date",
			"is_published", "published_at", "created_at", "updated_at", "minecraft_id", "username",
		}).AddRow(mustUUID(t, "77777777-7777-4777-8777-777777777777"), playerID, "e1", "E1", "Desc", now, pgtype.Timestamptz{}, true, now, now, now, mcID, "Spizl")
		pool.ExpectQuery("FROM events AS e").
			WithArgs(playerID).
			WillReturnRows(eventRows)

		req := httptest.NewRequest(http.MethodGet, "/internal/v1/users/by-discord/123456789012345678", nil)
		req.SetPathValue("discordId", "123456789012345678")
		rec := httptest.NewRecorder()
		handler.GetUserByDiscordIDHandler(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
		var resp struct {
			User  AccountProfile    `json:"user"`
			Stats InternalUserStats `json:"stats"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if resp.User.Player == nil || resp.User.Player.Username != "Spizl" {
			t.Fatalf("unexpected player: %+v", resp.User.Player)
		}
		if resp.Stats.PublishedStories != 1 || resp.Stats.DraftStories != 1 || resp.Stats.PublishedEvents != 1 || resp.Stats.DraftEvents != 0 {
			t.Fatalf("unexpected stats: %+v", resp.Stats)
		}
	})

	t.Run("validates snowflake and handles 404", func(t *testing.T) {
		pool, queries, logger := newMockQueries(t)
		handler := NewInternalHandler(queries, nil, logger)

		badReq := httptest.NewRequest(http.MethodGet, "/internal/v1/users/by-discord/abc", nil)
		badReq.SetPathValue("discordId", "abc")
		badRec := httptest.NewRecorder()
		handler.GetUserByDiscordIDHandler(badRec, badReq)
		if badRec.Code != http.StatusBadRequest {
			t.Fatalf("status=%d, want 400", badRec.Code)
		}

		pool.ExpectQuery("FROM users AS u").
			WithArgs("999999999999999999").
			WillReturnError(pgx.ErrNoRows)

		missingReq := httptest.NewRequest(http.MethodGet, "/internal/v1/users/by-discord/999999999999999999", nil)
		missingReq.SetPathValue("discordId", "999999999999999999")
		missingRec := httptest.NewRecorder()
		handler.GetUserByDiscordIDHandler(missingRec, missingReq)
		if missingRec.Code != http.StatusNotFound {
			t.Fatalf("status=%d, want 404", missingRec.Code)
		}
	})
}

func TestBotNotifierResolvesAuthorDiscordID(t *testing.T) {
	pool, queries, logger := newMockQueries(t)
	notifier := NewBotNotifier(queries, logger)

	storyID := mustUUID(t, "11111111-1111-4111-8111-111111111111")
	playerID := mustUUID(t, "22222222-2222-4222-8222-222222222222")
	userID := mustUUID(t, "33333333-3333-4333-8333-333333333333")
	mcID := mustUUID(t, "44444444-4444-4444-8444-444444444444")
	now := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)

	pool.ExpectQuery("FROM users").
		WithArgs(playerID).
		WillReturnRows(
			pgxmock.NewRows([]string{"user_id", "discord_id", "role", "player_id"}).
				AddRow(userID, "123456789012345678", auth.RoleMember, playerID),
		)

	pool.ExpectExec("INSERT INTO bot_notifications").
		WithArgs(
			pgxmock.AnyArg(),
			NotificationKindStoryPublished,
			pgtype.Text{String: "story_published:11111111-1111-4111-8111-111111111111", Valid: true},
			pgxmock.AnyArg(),
			pgtype.Timestamptz{Time: now, Valid: true},
		).
		WillReturnResult(pgxmock.NewResult("INSERT", 1))

	if err := notifier.NotifyStoryPublishedTx(
		context.Background(),
		nil,
		storyID,
		playerID,
		"Spizl",
		mcID,
		"spawn-town",
		"Spawn Town",
		"Excerpt",
		pgtype.Timestamptz{Time: now, Valid: true},
		now,
	); err != nil {
		t.Fatalf("NotifyStoryPublishedTx() error = %v", err)
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestStoryPublishRollsBackOnOutboxFailure(t *testing.T) {
	pool, queries, logger := newMockQueries(t)
	notifier := NewBotNotifier(queries, logger)
	handler := NewStoryHandler(queries, logger)
	handler.SetTxStarter(pool)
	handler.SetNotifier(notifier)
	fixedNow := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	handler.now = func() time.Time { return fixedNow }

	playerID := mustUUID(t, "22222222-2222-4222-8222-222222222222")
	mcID := mustUUID(t, "44444444-4444-4444-8444-444444444444")
	nowTS := pgtype.Timestamptz{Time: fixedNow, Valid: true}

	pool.ExpectQuery("SELECT EXISTS").
		WithArgs("spawn-town").
		WillReturnRows(pgxmock.NewRows([]string{"exists"}).AddRow(false))

	pool.ExpectBegin()
	pool.ExpectQuery("INSERT INTO stories").
		WithArgs(
			pgxmock.AnyArg(), playerID, "Spawn Town", "Long enough story body for validation.",
			"Long enough story body for validation.", true, "spawn-town", nowTS, nowTS, true, nowTS,
			pgtype.Text{}, pgtype.Text{}, pgtype.Int4{}, pgtype.Int4{},
		).
		WillReturnRows(pgxmock.NewRows([]string{
			"story_id", "author_id", "title", "body", "excerpt", "excerpt_is_auto",
			"slug", "created_at", "updated_at", "is_published", "published_at",
			"cover_object_key", "cover_thumb_key", "cover_width", "cover_height",
		}).AddRow(
			mustUUID(t, "11111111-1111-4111-8111-111111111111"),
			playerID, "Spawn Town", "Long enough story body for validation.",
			"Long enough story body for validation.", true, "spawn-town", nowTS, nowTS, true, nowTS,
			pgtype.Text{}, pgtype.Text{}, pgtype.Int4{}, pgtype.Int4{},
		))

	pool.ExpectQuery("FROM users").
		WithArgs(playerID).
		WillReturnError(pgx.ErrNoRows)

	pool.ExpectExec("INSERT INTO bot_notifications").
		WithArgs(pgxmock.AnyArg(), NotificationKindStoryPublished, pgxmock.AnyArg(), pgxmock.AnyArg(), nowTS).
		WillReturnError(errors.New("simulated outbox write failure"))
	pool.ExpectRollback()

	body := bytes.NewBufferString(`{"title":"Spawn Town","body":"Long enough story body for validation.","isPublished":true}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/stories", body)
	req = req.WithContext(auth.WithUser(req.Context(), &auth.SessionUser{
		Role:              auth.RoleMember,
		PlayerID:          playerID,
		MinecraftID:       mcID,
		MinecraftUsername: "Spizl",
	}))
	rec := httptest.NewRecorder()
	handler.CreateStoryHandler(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500 on outbox tx rollback", rec.Code)
	}
	if err := pool.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestUpdateAndDeleteEventInvalidatePendingRemindersAtomically(t *testing.T) {
	t.Run("rescheduling published event clears stale pending reminders in tx", func(t *testing.T) {
		pool, queries, logger := newMockQueries(t)
		notifier := NewBotNotifier(queries, logger)
		handler := NewEventsHandler(queries, logger)
		handler.SetTxStarter(pool)
		handler.SetNotifier(notifier)
		fixedNow := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
		handler.now = func() time.Time { return fixedNow }

		eventID := mustUUID(t, "11111111-1111-4111-8111-111111111111")
		playerID := mustUUID(t, "22222222-2222-4222-8222-222222222222")
		mcID := mustUUID(t, "44444444-4444-4444-8444-444444444444")
		nowTS := pgtype.Timestamptz{Time: fixedNow, Valid: true}
		oldStart := pgtype.Timestamptz{Time: fixedNow.Add(30 * time.Minute), Valid: true}
		newStart := pgtype.Timestamptz{Time: fixedNow.Add(3 * time.Hour), Valid: true}

		pool.ExpectQuery("FROM events AS e").
			WithArgs("dragon-night").
			WillReturnRows(pgxmock.NewRows([]string{
				"event_id", "organiser_id", "slug", "title", "description", "start_date", "end_date",
				"is_published", "published_at", "created_at", "updated_at", "minecraft_id", "username",
			}).AddRow(
				eventID, playerID, "dragon-night", "Dragon Night", "Bring beds and potions.",
				oldStart, pgtype.Timestamptz{}, true, nowTS, nowTS, nowTS, mcID, "Spizl",
			))

		pool.ExpectBegin()
		pool.ExpectQuery("UPDATE events").
			WithArgs(eventID, "Dragon Night (Moved)", "Rescheduled by three hours.", newStart, pgtype.Timestamptz{}, true, nowTS, nowTS).
			WillReturnRows(pgxmock.NewRows([]string{
				"event_id", "organiser_id", "title", "description", "slug", "start_date", "end_date",
				"created_at", "updated_at", "is_published", "published_at",
			}).AddRow(
				eventID, playerID, "Dragon Night (Moved)", "Rescheduled by three hours.", "dragon-night",
				newStart, pgtype.Timestamptz{}, nowTS, nowTS, true, nowTS,
			))
		pool.ExpectExec("DELETE FROM bot_notifications").
			WithArgs("event_reminder_1h:11111111-1111-4111-8111-111111111111:").
			WillReturnResult(pgxmock.NewResult("DELETE", 1))
		pool.ExpectQuery("FROM users").
			WithArgs(playerID).
			WillReturnError(pgx.ErrNoRows)
		pool.ExpectExec("INSERT INTO bot_notifications").
			WithArgs(pgxmock.AnyArg(), NotificationKindEventPublished, pgtype.Text{String: "event_published:11111111-1111-4111-8111-111111111111", Valid: true}, pgxmock.AnyArg(), nowTS).
			WillReturnResult(pgxmock.NewResult("INSERT", 0))
		pool.ExpectCommit()

		payload := `{"title":"Dragon Night (Moved)","description":"Rescheduled by three hours.","startDate":"` + newStart.Time.Format(time.RFC3339) + `","isPublished":true}`
		req := httptest.NewRequest(http.MethodPatch, "/api/v1/events/dragon-night", bytes.NewBufferString(payload))
		req.SetPathValue("slug", "dragon-night")
		req = req.WithContext(auth.WithUser(req.Context(), &auth.SessionUser{
			Role:              auth.RoleMember,
			PlayerID:          playerID,
			MinecraftID:       mcID,
			MinecraftUsername: "Spizl",
		}))
		rec := httptest.NewRecorder()
		handler.UpdateEventHandler(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
		}
		if err := pool.ExpectationsWereMet(); err != nil {
			t.Fatalf("unmet expectations: %v", err)
		}
	})

	t.Run("deleting event clears pending reminders and publish notifications in tx", func(t *testing.T) {
		pool, queries, logger := newMockQueries(t)
		notifier := NewBotNotifier(queries, logger)
		handler := NewEventsHandler(queries, logger)
		handler.SetTxStarter(pool)
		handler.SetNotifier(notifier)

		eventID := mustUUID(t, "11111111-1111-4111-8111-111111111111")
		playerID := mustUUID(t, "22222222-2222-4222-8222-222222222222")
		mcID := mustUUID(t, "44444444-4444-4444-8444-444444444444")
		nowTS := pgtype.Timestamptz{Time: time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC), Valid: true}

		pool.ExpectQuery("FROM events AS e").
			WithArgs("dragon-night").
			WillReturnRows(pgxmock.NewRows([]string{
				"event_id", "organiser_id", "slug", "title", "description", "start_date", "end_date",
				"is_published", "published_at", "created_at", "updated_at", "minecraft_id", "username",
			}).AddRow(
				eventID, playerID, "dragon-night", "Dragon Night", "Bring beds and potions.",
				nowTS, pgtype.Timestamptz{}, true, nowTS, nowTS, nowTS, mcID, "Spizl",
			))

		pool.ExpectBegin()
		pool.ExpectExec("DELETE FROM events").
			WithArgs(eventID).
			WillReturnResult(pgxmock.NewResult("DELETE", 1))
		pool.ExpectExec("DELETE FROM bot_notifications").
			WithArgs("event_reminder_1h:11111111-1111-4111-8111-111111111111:").
			WillReturnResult(pgxmock.NewResult("DELETE", 1))
		pool.ExpectExec("DELETE FROM bot_notifications").
			WithArgs("event_published:11111111-1111-4111-8111-111111111111").
			WillReturnResult(pgxmock.NewResult("DELETE", 1))
		pool.ExpectCommit()

		req := httptest.NewRequest(http.MethodDelete, "/api/v1/events/dragon-night", nil)
		req.SetPathValue("slug", "dragon-night")
		req = req.WithContext(auth.WithUser(req.Context(), &auth.SessionUser{
			Role:              auth.RoleMember,
			PlayerID:          playerID,
			MinecraftID:       mcID,
			MinecraftUsername: "Spizl",
		}))
		rec := httptest.NewRecorder()
		handler.DeleteEventHandler(rec, req)

		if rec.Code != http.StatusNoContent {
			t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
		}
		if err := pool.ExpectationsWereMet(); err != nil {
			t.Fatalf("unmet expectations: %v", err)
		}
	})
}
