-- name: CreateScreenshot :one
INSERT INTO screenshots (
  screenshot_id,
  uploader_id,
  title,
  caption,
  object_key,
  thumb_key,
  content_type,
  size_bytes,
  width,
  height,
  taken_at,
  dimension,
  coord_x,
  coord_y,
  coord_z,
  created_at,
  updated_at
)
VALUES (
  $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17
)
RETURNING
  screenshot_id,
  uploader_id,
  title,
  caption,
  object_key,
  thumb_key,
  content_type,
  size_bytes,
  width,
  height,
  taken_at,
  dimension,
  coord_x,
  coord_y,
  coord_z,
  created_at,
  updated_at;

-- name: GetScreenshotByID :one
SELECT
  sc.screenshot_id,
  sc.uploader_id,
  sc.title,
  sc.caption,
  sc.object_key,
  sc.thumb_key,
  sc.content_type,
  sc.size_bytes,
  sc.width,
  sc.height,
  sc.taken_at,
  sc.dimension,
  sc.coord_x,
  sc.coord_y,
  sc.coord_z,
  sc.created_at,
  sc.updated_at,
  p.minecraft_id,
  p.username
FROM screenshots AS sc
JOIN players AS p
  ON sc.uploader_id = p.player_id
WHERE sc.screenshot_id = $1;

-- name: GetPageOfScreenshots :many
SELECT
  sc.screenshot_id,
  sc.uploader_id,
  sc.title,
  sc.caption,
  sc.object_key,
  sc.thumb_key,
  sc.content_type,
  sc.size_bytes,
  sc.width,
  sc.height,
  sc.taken_at,
  sc.dimension,
  sc.coord_x,
  sc.coord_y,
  sc.coord_z,
  sc.created_at,
  sc.updated_at,
  p.minecraft_id,
  p.username
FROM screenshots AS sc
JOIN players AS p
  ON sc.uploader_id = p.player_id
ORDER BY sc.created_at DESC, sc.screenshot_id DESC
LIMIT $1 OFFSET $2;

-- name: GetScreenshotCount :one
SELECT COUNT(*)
FROM screenshots;

-- name: GetPageOfScreenshotsByDimension :many
SELECT
  sc.screenshot_id,
  sc.uploader_id,
  sc.title,
  sc.caption,
  sc.object_key,
  sc.thumb_key,
  sc.content_type,
  sc.size_bytes,
  sc.width,
  sc.height,
  sc.taken_at,
  sc.dimension,
  sc.coord_x,
  sc.coord_y,
  sc.coord_z,
  sc.created_at,
  sc.updated_at,
  p.minecraft_id,
  p.username
FROM screenshots AS sc
JOIN players AS p
  ON sc.uploader_id = p.player_id
WHERE sc.dimension = $1
ORDER BY sc.created_at DESC, sc.screenshot_id DESC
LIMIT $2 OFFSET $3;

-- name: GetScreenshotCountByDimension :one
SELECT COUNT(*)
FROM screenshots
WHERE dimension = $1;

-- name: ListScreenshotsByUploader :many
SELECT
  sc.screenshot_id,
  sc.uploader_id,
  sc.title,
  sc.caption,
  sc.object_key,
  sc.thumb_key,
  sc.content_type,
  sc.size_bytes,
  sc.width,
  sc.height,
  sc.taken_at,
  sc.dimension,
  sc.coord_x,
  sc.coord_y,
  sc.coord_z,
  sc.created_at,
  sc.updated_at,
  p.minecraft_id,
  p.username
FROM screenshots AS sc
JOIN players AS p
  ON sc.uploader_id = p.player_id
WHERE sc.uploader_id = $1
ORDER BY sc.created_at DESC, sc.screenshot_id DESC
LIMIT 200;

-- name: UpdateScreenshot :one
UPDATE screenshots
SET
  title = $2,
  caption = $3,
  taken_at = $4,
  dimension = $5,
  coord_x = $6,
  coord_y = $7,
  coord_z = $8,
  updated_at = $9
WHERE screenshot_id = $1
RETURNING
  screenshot_id,
  uploader_id,
  title,
  caption,
  object_key,
  thumb_key,
  content_type,
  size_bytes,
  width,
  height,
  taken_at,
  dimension,
  coord_x,
  coord_y,
  coord_z,
  created_at,
  updated_at;

-- name: DeleteScreenshot :exec
DELETE FROM screenshots
WHERE screenshot_id = $1;
