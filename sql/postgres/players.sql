-- name: ListPlayers :many
SELECT id, name, phone, rank, portrait FROM players ORDER BY lower(name), id;

-- name: ListTeamPool :many
SELECT id, name, portrait FROM players ORDER BY lower(name), id;

-- name: ListRankedTeamPool :many
SELECT id, name, rank, portrait FROM players ORDER BY lower(name), id;

-- name: GetSelectedPlayers :many
SELECT id, name, rank, portrait FROM players
WHERE id IN (
    SELECT CAST(value AS bigint) FROM jsonb_array_elements_text(sqlc.arg(player_ids)::jsonb) AS ids(value)
);

-- name: CreatePlayer :one
INSERT INTO players (name, phone, rank, portrait) VALUES ($1, $2, $3, $4)
RETURNING id, name, phone, rank, portrait;

-- name: UpdatePlayer :one
UPDATE players SET name = $1, phone = $2, rank = $3, portrait = $4 WHERE id = $5
RETURNING id, name, phone, rank, portrait;

-- name: DeletePlayer :one
DELETE FROM players WHERE id = $1 RETURNING id;
