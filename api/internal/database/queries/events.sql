-- name: GetEventBySlug :one
SELECT
  e.*,
  p.minecraft_id,
  p.username
FROM events AS e
JOIN players AS p
  ON e.organiser_id = p.player_id
WHERE e.slug = $1 AND e.is_published = TRUE;

-- name: GetLatestUpcomingEvent :one
SELECT
  e.*,
  p.minecraft_id,
  p.username
FROM events AS e
JOIN players AS p
  ON e.organiser_id = p.player_id
WHERE e.is_published = TRUE AND e.start_date > sqlc.arg(now)::timestamptz
ORDER BY e.start_date ASC, e.title ASC, e.slug ASC
LIMIT 1;

-- name: GetPageOfUpcomingEvents :many
SELECT
  e.*,
  p.minecraft_id,
  p.username
FROM events AS e
JOIN players AS p
  ON e.organiser_id = p.player_id
WHERE e.is_published = TRUE AND e.start_date > sqlc.arg(now)::timestamptz
ORDER BY e.start_date ASC, e.title ASC, e.slug ASC
LIMIT $1 OFFSET $2;

-- name: GetPageOfPastEvents :many
SELECT
  e.*,
  p.minecraft_id,
  p.username
FROM events AS e
JOIN players AS p
  ON e.organiser_id = p.player_id
WHERE
  e.is_published = TRUE
  AND COALESCE(e.end_date, e.start_date) <= sqlc.arg(now)::timestamptz
ORDER BY COALESCE(e.end_date, e.start_date) DESC, e.title ASC, e.slug ASC
LIMIT $1 OFFSET $2;

-- name: GetPageOfOngoingEvents :many
SELECT
  e.*,
  p.minecraft_id,
  p.username
FROM events AS e
JOIN players AS p
  ON e.organiser_id = p.player_id
WHERE
  e.is_published = TRUE
  AND e.start_date <= sqlc.arg(now)::timestamptz
  AND e.end_date IS NOT NULL
  AND e.end_date > sqlc.arg(now)::timestamptz
ORDER BY e.start_date ASC, e.title ASC, e.slug ASC
LIMIT $1 OFFSET $2;

-- name: GetUpcomingCount :one
SELECT COUNT(*)
FROM events
WHERE is_published = TRUE AND start_date > sqlc.arg(now)::timestamptz;

-- name: GetPastCount :one
SELECT COUNT(*)
FROM events
WHERE
  is_published = TRUE
  AND COALESCE(end_date, start_date) <= sqlc.arg(now)::timestamptz;

-- name: GetOngoingCount :one
SELECT COUNT(*)
FROM events
WHERE
  is_published = TRUE
  AND start_date <= sqlc.arg(now)::timestamptz
  AND end_date IS NOT NULL
  AND end_date > sqlc.arg(now)::timestamptz;
