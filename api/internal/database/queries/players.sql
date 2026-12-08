-- name: GetPlayerByUsername :one
SELECT
  minecraft_id,
  username
FROM players
WHERE username = $1;

-- name: GetPlayerRecordByUsername :one
SELECT
  player_id,
  minecraft_id,
  username
FROM players
WHERE username = $1;

-- name: GetPlayerByID :one
SELECT
  player_id,
  minecraft_id,
  username
FROM players
WHERE player_id = $1;

-- name: GetPlayerByMinecraftID :one
SELECT
  player_id,
  minecraft_id,
  username
FROM players
WHERE minecraft_id = $1;

-- name: ListAllPlayersForLinking :many
SELECT
  p.player_id,
  p.minecraft_id,
  p.username,
  u.user_id AS linked_user_id
FROM players AS p
LEFT JOIN users AS u
  ON u.player_id = p.player_id
ORDER BY p.username ASC;

-- name: CreatePlayer :one
INSERT INTO players (
  player_id,
  minecraft_id,
  username,
  created_at,
  updated_at
)
VALUES ($1, $2, $3, $4, $5)
RETURNING
  player_id,
  minecraft_id,
  username;

-- name: ListPlayersPage :many
SELECT
  minecraft_id,
  username
FROM players
WHERE strpos(LOWER(username::text), LOWER(sqlc.arg(search)::text)) > 0
ORDER BY username ASC
LIMIT $1 OFFSET $2;

-- name: CountPlayers :one
SELECT COUNT(*)
FROM players
WHERE strpos(LOWER(username::text), LOWER(sqlc.arg(search)::text)) > 0;
