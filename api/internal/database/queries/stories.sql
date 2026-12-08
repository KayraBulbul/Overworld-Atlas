-- name: GetStoryBySlug :one
SELECT
  s.slug,
  s.title,
  s.excerpt,
  s.body,
  s.published_at,
  s.updated_at,
  p.minecraft_id,
  p.username
FROM stories AS s
JOIN players AS p
  ON s.author_id = p.player_id
WHERE s.slug = $1 AND s.is_published = TRUE;

-- name: GetPageOfStories :many
SELECT
  s.slug,
  s.title,
  s.excerpt,
  s.published_at,
  p.minecraft_id,
  p.username
FROM stories AS s
JOIN players AS p
  ON s.author_id = p.player_id
WHERE s.is_published = TRUE
ORDER BY s.published_at DESC NULLS LAST, s.title ASC, s.slug ASC
LIMIT $1 OFFSET $2;

-- name: GetPublishedStoryCount :one
SELECT COUNT(*)
FROM stories
WHERE is_published = TRUE;
