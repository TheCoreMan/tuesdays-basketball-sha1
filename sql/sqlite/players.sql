-- name: ListPlayers :many
SELECT id, name, phone, rank, portrait FROM players ORDER BY lower(name), id;

-- name: ListTeamPool :many
SELECT id, name, portrait FROM players ORDER BY lower(name), id;

-- name: ListRankedTeamPool :many
SELECT id, name, rank, portrait FROM players ORDER BY lower(name), id;

-- name: GetSelectedPlayers :many
SELECT id, name, rank, portrait FROM players WHERE id IN (sqlc.slice('player_ids'));

-- name: CreatePlayer :one
INSERT INTO players (name, phone, rank, portrait) VALUES (?, ?, ?, ?)
RETURNING id, name, phone, rank, portrait;

-- name: UpdatePlayer :one
UPDATE players SET name = ?, phone = ?, rank = ?, portrait = ? WHERE id = ?
RETURNING id, name, phone, rank, portrait;

-- name: DeletePlayer :one
DELETE FROM players WHERE id = ? RETURNING id;
