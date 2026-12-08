-- name: GetPlayerByUsername :one
SELECT
  minecraft_id,
  username
FROM players
WHERE username = $1;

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
