-- name: CreateSession :one
INSERT INTO sessions (
  session_id,
  user_id,
  token_hash,
  expires_at,
  last_seen_at,
  created_at
)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING
  session_id,
  user_id,
  token_hash,
  expires_at,
  last_seen_at,
  created_at;

-- name: GetSessionWithUserByTokenHash :one
SELECT
  s.session_id,
  s.expires_at,
  s.last_seen_at,
  u.user_id,
  u.discord_id,
  u.discord_username,
  u.discord_global_name,
  u.discord_avatar,
  u.role,
  u.player_id,
  u.theme_preference,
  p.minecraft_id,
  p.username AS player_username
FROM sessions AS s
JOIN users AS u
  ON s.user_id = u.user_id
LEFT JOIN players AS p
  ON u.player_id = p.player_id
WHERE s.token_hash = $1 AND s.expires_at > $2;

-- name: TouchSession :exec
UPDATE sessions
SET
  expires_at = $2,
  last_seen_at = $3
WHERE session_id = $1;

-- name: DeleteSessionByTokenHash :exec
DELETE FROM sessions
WHERE token_hash = $1;

-- name: DeleteSessionsByUserID :exec
DELETE FROM sessions
WHERE user_id = $1;

-- name: DeleteExpiredSessions :exec
DELETE FROM sessions
WHERE expires_at <= $1;
