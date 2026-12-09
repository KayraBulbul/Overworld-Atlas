-- +goose Up
CREATE TABLE bot_notifications (
  notification_id UUID PRIMARY KEY,
  kind TEXT NOT NULL,
  dedupe_key TEXT UNIQUE,
  payload JSONB NOT NULL,
  created_at TIMESTAMPTZ NOT NULL,
  delivered_at TIMESTAMPTZ
);

CREATE INDEX idx_bot_notifications_pending
  ON bot_notifications (created_at ASC, notification_id ASC)
  WHERE delivered_at IS NULL;

-- +goose Down
DROP TABLE IF EXISTS bot_notifications;
