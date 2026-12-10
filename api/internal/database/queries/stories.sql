-- name: GetStoryBySlug :one
SELECT
  s.slug,
  s.title,
  s.excerpt,
  s.body,
  s.published_at,
  s.updated_at,
  s.cover_object_key,
  s.cover_thumb_key,
  s.cover_width,
  s.cover_height,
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
  s.cover_object_key,
  s.cover_thumb_key,
  s.cover_width,
  s.cover_height,
  p.minecraft_id,
  p.username
FROM stories AS s
JOIN players AS p
  ON s.author_id = p.player_id
WHERE s.slug = $1;

-- name: GetStoryByIDForUpdate :one
SELECT
  story_id,
  author_id,
  slug,
  title,
  excerpt,
  excerpt_is_auto,
  body,
  is_published,
  published_at,
  created_at,
  updated_at,
  cover_object_key,
  cover_thumb_key,
  cover_width,
  cover_height
FROM stories
WHERE story_id = $1
FOR UPDATE;

-- name: GetPageOfStories :many
SELECT
  s.slug,
  s.title,
  s.excerpt,
  s.published_at,
  s.cover_object_key,
  s.cover_thumb_key,
  s.cover_width,
  s.cover_height,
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
  s.cover_object_key,
  s.cover_thumb_key,
  s.cover_width,
  s.cover_height,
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
  published_at,
  cover_object_key,
  cover_thumb_key,
  cover_width,
  cover_height
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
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
  published_at,
  cover_object_key,
  cover_thumb_key,
  cover_width,
  cover_height;

-- name: UpdateStory :one
UPDATE stories
SET
  title = $2,
  body = $3,
  excerpt = $4,
  excerpt_is_auto = $5,
  is_published = $6,
  published_at = $7,
  updated_at = $8,
  cover_object_key = $9,
  cover_thumb_key = $10,
  cover_width = $11,
  cover_height = $12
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
  published_at,
  cover_object_key,
  cover_thumb_key,
  cover_width,
  cover_height;

-- name: DeleteStory :exec
DELETE FROM stories
WHERE story_id = $1;
