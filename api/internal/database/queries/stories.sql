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

-- name: GetStoryBySlugAnyStatus :one
SELECT
  s.story_id,
  s.author_id,
  s.slug,
  s.title,
  s.excerpt,
  s.excerpt_is_auto,
  s.body,
  s.is_published,
  s.published_at,
  s.created_at,
  s.updated_at,
  p.minecraft_id,
  p.username
FROM stories AS s
JOIN players AS p
  ON s.author_id = p.player_id
WHERE s.slug = $1;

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

-- name: ListStoriesByAuthor :many
SELECT
  s.story_id,
  s.author_id,
  s.slug,
  s.title,
  s.excerpt,
  s.is_published,
  s.published_at,
  s.created_at,
  s.updated_at,
  p.minecraft_id,
  p.username
FROM stories AS s
JOIN players AS p
  ON s.author_id = p.player_id
WHERE s.author_id = $1
ORDER BY s.updated_at DESC, s.story_id DESC;

-- name: StorySlugExists :one
SELECT EXISTS (
  SELECT 1
  FROM stories
  WHERE slug = $1
);

-- name: CreateStory :one
INSERT INTO stories (
  story_id,
  author_id,
  title,
  body,
  excerpt,
  excerpt_is_auto,
  slug,
  created_at,
  updated_at,
  is_published,
  published_at
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
RETURNING
  story_id,
  author_id,
  title,
  body,
  excerpt,
  excerpt_is_auto,
  slug,
  created_at,
  updated_at,
  is_published,
  published_at;

-- name: UpdateStory :one
UPDATE stories
SET
  title = $2,
  body = $3,
  excerpt = $4,
  excerpt_is_auto = $5,
  is_published = $6,
  published_at = $7,
  updated_at = $8
WHERE story_id = $1
RETURNING
  story_id,
  author_id,
  title,
  body,
  excerpt,
  excerpt_is_auto,
  slug,
  created_at,
  updated_at,
  is_published,
  published_at;

-- name: DeleteStory :exec
DELETE FROM stories
WHERE story_id = $1;
