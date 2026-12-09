-- name: GetEventBySlug :one
SELECT
  e.slug,
  e.title,
  e.description,
  e.start_date,
  e.end_date,
  e.published_at,
  e.updated_at,
  p.minecraft_id,
  p.username
FROM events AS e
JOIN players AS p
  ON e.organiser_id = p.player_id
WHERE e.slug = $1 AND e.is_published = TRUE;

-- name: GetEventBySlugAnyStatus :one
SELECT
  e.event_id,
  e.organiser_id,
  e.slug,
  e.title,
  e.description,
  e.start_date,
  e.end_date,
  e.is_published,
  e.published_at,
  e.created_at,
  e.updated_at,
  p.minecraft_id,
  p.username
FROM events AS e
JOIN players AS p
  ON e.organiser_id = p.player_id
WHERE e.slug = $1;

-- name: ListEventsPage :many
SELECT
  e.slug,
  e.title,
  e.description,
  e.start_date,
  e.end_date,
  e.published_at,
  p.minecraft_id,
  p.username
FROM events AS e
JOIN players AS p
  ON e.organiser_id = p.player_id
WHERE
  e.is_published = TRUE
  AND CASE sqlc.arg(status)::text
    WHEN 'upcoming' THEN e.start_date > sqlc.arg(now)::timestamptz
    WHEN 'ongoing' THEN
      e.start_date <= sqlc.arg(now)::timestamptz
      AND e.end_date IS NOT NULL
      AND e.end_date > sqlc.arg(now)::timestamptz
    WHEN 'past' THEN COALESCE(e.end_date, e.start_date) <= sqlc.arg(now)::timestamptz
    ELSE FALSE
  END
ORDER BY
  CASE WHEN sqlc.arg(status)::text = 'past'
    THEN -EXTRACT(EPOCH FROM COALESCE(e.end_date, e.start_date))
    ELSE EXTRACT(EPOCH FROM e.start_date)
  END ASC,
  e.title ASC,
  e.slug ASC
LIMIT $1 OFFSET $2;

-- name: CountEvents :one
SELECT COUNT(*)
FROM events
WHERE
  is_published = TRUE
  AND CASE sqlc.arg(status)::text
    WHEN 'upcoming' THEN start_date > sqlc.arg(now)::timestamptz
    WHEN 'ongoing' THEN
      start_date <= sqlc.arg(now)::timestamptz
      AND end_date IS NOT NULL
      AND end_date > sqlc.arg(now)::timestamptz
    WHEN 'past' THEN COALESCE(end_date, start_date) <= sqlc.arg(now)::timestamptz
    ELSE FALSE
  END;

-- name: ListEventsByOrganiser :many
SELECT
  e.event_id,
  e.organiser_id,
  e.slug,
  e.title,
  e.description,
  e.start_date,
  e.end_date,
  e.is_published,
  e.published_at,
  e.created_at,
  e.updated_at,
  p.minecraft_id,
  p.username
FROM events AS e
JOIN players AS p
  ON e.organiser_id = p.player_id
WHERE e.organiser_id = $1
ORDER BY e.start_date DESC, e.event_id DESC;

-- name: EventSlugExists :one
SELECT EXISTS (
  SELECT 1
  FROM events
  WHERE slug = $1
);

-- name: CreateEvent :one
INSERT INTO events (
  event_id,
  organiser_id,
  title,
  description,
  slug,
  start_date,
  end_date,
  created_at,
  updated_at,
  is_published,
  published_at
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
RETURNING
  event_id,
  organiser_id,
  title,
  description,
  slug,
  start_date,
  end_date,
  created_at,
  updated_at,
  is_published,
  published_at;

-- name: UpdateEvent :one
UPDATE events
SET
  title = $2,
  description = $3,
  start_date = $4,
  end_date = $5,
  is_published = $6,
  published_at = $7,
  updated_at = $8
WHERE event_id = $1
RETURNING
  event_id,
  organiser_id,
  title,
  description,
  slug,
  start_date,
  end_date,
  created_at,
  updated_at,
  is_published,
  published_at;

-- name: DeleteEvent :exec
DELETE FROM events
WHERE event_id = $1;

-- name: ListEventsStartingBetween :many
SELECT
  e.event_id,
  e.slug,
  e.title,
  e.description,
  e.start_date,
  e.end_date,
  e.published_at,
  p.minecraft_id,
  p.username,
  u.discord_id
FROM events AS e
JOIN players AS p
  ON e.organiser_id = p.player_id
LEFT JOIN users AS u
  ON p.player_id = u.player_id
WHERE
  e.is_published = TRUE
  AND e.start_date > sqlc.arg(window_start)::timestamptz
  AND e.start_date <= sqlc.arg(window_end)::timestamptz
ORDER BY e.start_date ASC, e.event_id ASC;
