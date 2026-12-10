-- name: LockUserUploadQuota :exec
SELECT pg_advisory_xact_lock(hashtext($1::TEXT));

-- name: CreatePendingUpload :one
INSERT INTO pending_uploads (
  upload_id,
  user_id,
  purpose,
  object_key,
  thumb_key,
  content_type,
  thumb_content_type,
  size_bytes,
  thumb_size_bytes,
  width,
  height,
  created_at,
  expires_at
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
RETURNING
  upload_id,
  user_id,
  purpose,
  object_key,
  thumb_key,
  content_type,
  thumb_content_type,
  size_bytes,
  thumb_size_bytes,
  width,
  height,
  created_at,
  expires_at;

-- name: CountActivePendingUploadsByUser :one
SELECT COUNT(*)
FROM pending_uploads
WHERE user_id = $1 AND expires_at > $2;

-- name: GetPendingUploadForUser :one
SELECT
  upload_id,
  user_id,
  purpose,
  object_key,
  thumb_key,
  content_type,
  thumb_content_type,
  size_bytes,
  thumb_size_bytes,
  width,
  height,
  created_at,
  expires_at
FROM pending_uploads
WHERE upload_id = $1 AND user_id = $2 AND purpose = $3;

-- name: ConsumePendingUpload :one
DELETE FROM pending_uploads
WHERE upload_id = $1
  AND user_id = $2
  AND purpose = $3
  AND expires_at > $4
RETURNING
  upload_id,
  user_id,
  purpose,
  object_key,
  thumb_key,
  content_type,
  thumb_content_type,
  size_bytes,
  thumb_size_bytes,
  width,
  height,
  created_at,
  expires_at;

-- name: ListExpiredPendingUploads :many
SELECT
  upload_id,
  object_key,
  thumb_key,
  expires_at
FROM pending_uploads
WHERE expires_at <= $1
ORDER BY expires_at ASC
LIMIT $2;

-- name: DeletePendingUploadByID :exec
DELETE FROM pending_uploads
WHERE upload_id = $1;
