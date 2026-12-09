-- name: CreateApplication :one
INSERT INTO applications (
  application_id,
  user_id,
  minecraft_username,
  minecraft_uuid,
  introduction,
  rules_accepted_at,
  status,
  created_at,
  updated_at
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING
  application_id,
  user_id,
  minecraft_username,
  minecraft_uuid,
  introduction,
  rules_accepted_at,
  status,
  decision_reason,
  admin_note,
  reviewed_by,
  reviewed_at,
  created_at,
  updated_at;

-- name: GetApplicationByID :one
SELECT
  application_id,
  user_id,
  minecraft_username,
  minecraft_uuid,
  introduction,
  rules_accepted_at,
  status,
  decision_reason,
  admin_note,
  reviewed_by,
  reviewed_at,
  created_at,
  updated_at
FROM applications
WHERE application_id = $1;

-- name: GetApplicationByIDForUpdate :one
SELECT
  application_id,
  user_id,
  minecraft_username,
  minecraft_uuid,
  introduction,
  rules_accepted_at,
  status,
  decision_reason,
  admin_note,
  reviewed_by,
  reviewed_at,
  created_at,
  updated_at
FROM applications
WHERE application_id = $1
FOR UPDATE;

-- name: HasPendingApplicationByUserID :one
SELECT EXISTS(
  SELECT 1
  FROM applications
  WHERE
    user_id = $1
    AND status = 'pending'
);

-- name: ListApplicationsByUserID :many
SELECT
  application_id,
  user_id,
  minecraft_username,
  minecraft_uuid,
  introduction,
  rules_accepted_at,
  status,
  decision_reason,
  reviewed_at,
  created_at,
  updated_at
FROM applications
WHERE user_id = $1
ORDER BY created_at DESC, application_id DESC;

-- name: CountPendingApplications :one
SELECT COUNT(*)
FROM applications
WHERE status = 'pending';

-- name: ListAdminApplications :many
SELECT
  a.application_id,
  a.user_id,
  a.minecraft_username,
  a.minecraft_uuid,
  a.introduction,
  a.rules_accepted_at,
  a.status,
  a.decision_reason,
  a.admin_note,
  a.reviewed_by,
  a.reviewed_at,
  a.created_at,
  a.updated_at,
  u.discord_id,
  u.discord_username,
  u.discord_global_name,
  u.discord_avatar,
  u.role AS user_role,
  r.discord_username AS reviewer_discord_username,
  r.discord_global_name AS reviewer_discord_global_name
FROM applications AS a
INNER JOIN users AS u
  ON a.user_id = u.user_id
LEFT JOIN users AS r
  ON a.reviewed_by = r.user_id
WHERE
  sqlc.narg(status)::text IS NULL
  OR a.status = sqlc.narg(status)::text
ORDER BY
  CASE WHEN a.status = 'pending' THEN 0 ELSE 1 END ASC,
  CASE WHEN a.status = 'pending' THEN a.created_at END ASC,
  a.created_at DESC,
  a.application_id DESC
LIMIT 100;

-- name: GetAdminApplicationByID :one
SELECT
  a.application_id,
  a.user_id,
  a.minecraft_username,
  a.minecraft_uuid,
  a.introduction,
  a.rules_accepted_at,
  a.status,
  a.decision_reason,
  a.admin_note,
  a.reviewed_by,
  a.reviewed_at,
  a.created_at,
  a.updated_at,
  u.discord_id,
  u.discord_username,
  u.discord_global_name,
  u.discord_avatar,
  u.role AS user_role,
  r.discord_username AS reviewer_discord_username,
  r.discord_global_name AS reviewer_discord_global_name
FROM applications AS a
INNER JOIN users AS u
  ON a.user_id = u.user_id
LEFT JOIN users AS r
  ON a.reviewed_by = r.user_id
WHERE a.application_id = $1;

-- name: ApproveApplication :one
UPDATE applications
SET
  status = 'approved',
  minecraft_username = $2,
  minecraft_uuid = $3,
  decision_reason = $4,
  admin_note = $5,
  reviewed_by = $6,
  reviewed_at = $7,
  updated_at = $7
WHERE
  application_id = $1
  AND status = 'pending'
RETURNING
  application_id,
  user_id,
  minecraft_username,
  minecraft_uuid,
  introduction,
  rules_accepted_at,
  status,
  decision_reason,
  admin_note,
  reviewed_by,
  reviewed_at,
  created_at,
  updated_at;

-- name: DenyApplication :one
UPDATE applications
SET
  status = 'denied',
  decision_reason = $2,
  admin_note = $3,
  reviewed_by = $4,
  reviewed_at = $5,
  updated_at = $5
WHERE
  application_id = $1
  AND status = 'pending'
RETURNING
  application_id,
  user_id,
  minecraft_username,
  minecraft_uuid,
  introduction,
  rules_accepted_at,
  status,
  decision_reason,
  admin_note,
  reviewed_by,
  reviewed_at,
  created_at,
  updated_at;

-- name: WithdrawApplication :one
UPDATE applications
SET
  status = 'withdrawn',
  updated_at = $3
WHERE
  application_id = $1
  AND user_id = $2
  AND status = 'pending'
RETURNING
  application_id,
  user_id,
  minecraft_username,
  minecraft_uuid,
  introduction,
  rules_accepted_at,
  status,
  decision_reason,
  reviewed_at,
  created_at,
  updated_at;
