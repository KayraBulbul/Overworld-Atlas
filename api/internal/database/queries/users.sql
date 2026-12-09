-- name: GetUserByID :one
SELECT
  u.user_id,
  u.discord_id,
  u.discord_username,
  u.discord_global_name,
  u.discord_avatar,
  u.role,
  u.player_id,
  u.theme_preference,
  u.created_at,
  u.updated_at,
  p.minecraft_id,
  p.username AS player_username
FROM users AS u
LEFT JOIN players AS p
  ON u.player_id = p.player_id
WHERE u.user_id = $1;

-- name: GetUserByDiscordID :one
SELECT
  u.user_id,
  u.discord_id,
  u.discord_username,
  u.discord_global_name,
  u.discord_avatar,
  u.role,
  u.player_id,
  u.theme_preference,
  u.created_at,
  u.updated_at,
  p.minecraft_id,
  p.username AS player_username
FROM users AS u
LEFT JOIN players AS p
  ON u.player_id = p.player_id
WHERE u.discord_id = $1;

-- name: GetUserByPlayerID :one
SELECT
  user_id,
  discord_id,
  role,
  player_id
FROM users
WHERE player_id = $1;

-- name: CreateUser :one
INSERT INTO users (
  user_id,
  discord_id,
  discord_username,
  discord_global_name,
  discord_avatar,
  role,
  player_id,
  theme_preference,
  created_at,
  updated_at
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
RETURNING
  user_id,
  discord_id,
  discord_username,
  discord_global_name,
  discord_avatar,
  role,
  player_id,
  theme_preference,
  created_at,
  updated_at;

-- name: UpdateUserDiscordProfile :one
UPDATE users
SET
  discord_username = $2,
  discord_global_name = $3,
  discord_avatar = $4,
  role = CASE WHEN sqlc.arg(promote_admin)::boolean THEN 'admin' ELSE role END,
  updated_at = $5
WHERE user_id = $1
RETURNING
  user_id,
  discord_id,
  discord_username,
  discord_global_name,
  discord_avatar,
  role,
  player_id,
  theme_preference,
  created_at,
  updated_at;

-- name: UpdateUserThemePreference :one
UPDATE users
SET
  theme_preference = $2,
  updated_at = $3
WHERE user_id = $1
RETURNING
  user_id,
  theme_preference,
  updated_at;

-- name: UpdateUserPlayerID :one
UPDATE users
SET
  player_id = $2,
  updated_at = $3
WHERE user_id = $1
RETURNING
  user_id,
  player_id,
  updated_at;

-- name: UpdateUserAdminFields :one
UPDATE users
SET
  role = $2,
  player_id = $3,
  updated_at = $4
WHERE user_id = $1
RETURNING
  user_id,
  discord_id,
  discord_username,
  discord_global_name,
  discord_avatar,
  role,
  player_id,
  theme_preference,
  created_at,
  updated_at;

-- name: ListUsersWithPlayers :many
SELECT
  u.user_id,
  u.discord_id,
  u.discord_username,
  u.discord_global_name,
  u.discord_avatar,
  u.role,
  u.player_id,
  u.theme_preference,
  u.created_at,
  u.updated_at,
  p.minecraft_id,
  p.username AS player_username
FROM users AS u
LEFT JOIN players AS p
  ON u.player_id = p.player_id
ORDER BY
  CASE u.role
    WHEN 'admin' THEN 0
    WHEN 'member' THEN 1
    ELSE 2
  END ASC,
  LOWER(u.discord_username) ASC,
  u.created_at ASC;

-- name: CountAdmins :one
SELECT COUNT(*)
FROM users
WHERE role = 'admin';

-- name: LockAdminRoleMutation :exec
SELECT pg_advisory_xact_lock(7042005);

-- name: GetUserByIDForUpdate :one
SELECT
  user_id,
  discord_id,
  discord_username,
  discord_global_name,
  discord_avatar,
  role,
  player_id,
  theme_preference,
  created_at,
  updated_at
FROM users
WHERE user_id = $1
FOR UPDATE;

-- name: UpsertUserForApply :one
INSERT INTO users (
  user_id,
  discord_id,
  discord_username,
  discord_global_name,
  discord_avatar,
  role,
  created_at,
  updated_at
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $7)
ON CONFLICT (discord_id) DO UPDATE
SET
  discord_username = EXCLUDED.discord_username,
  discord_global_name = EXCLUDED.discord_global_name,
  discord_avatar = EXCLUDED.discord_avatar,
  role = CASE WHEN sqlc.arg(promote_admin)::boolean THEN 'admin' ELSE users.role END,
  updated_at = EXCLUDED.updated_at
RETURNING
  user_id,
  discord_id,
  discord_username,
  discord_global_name,
  discord_avatar,
  role,
  player_id,
  theme_preference,
  created_at,
  updated_at;
