-- name: EnqueueBotNotification :exec
INSERT INTO bot_notifications (
  notification_id,
  kind,
  dedupe_key,
  payload,
  created_at
)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (dedupe_key) DO NOTHING;

-- name: ListPendingBotNotifications :many
SELECT
  notification_id,
  kind,
  payload,
  created_at
FROM bot_notifications
WHERE delivered_at IS NULL
ORDER BY created_at ASC, notification_id ASC
LIMIT $1;

-- name: MarkBotNotificationDelivered :one
UPDATE bot_notifications
SET delivered_at = COALESCE(delivered_at, $2)
WHERE notification_id = $1
RETURNING notification_id;

-- name: DeletePendingBotNotificationsByDedupePrefix :exec
DELETE FROM bot_notifications
WHERE
  delivered_at IS NULL
  AND STARTS_WITH(dedupe_key, sqlc.arg(dedupe_prefix)::text);
