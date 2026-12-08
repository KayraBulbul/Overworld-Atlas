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
