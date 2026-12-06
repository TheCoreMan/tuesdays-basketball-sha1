package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"

	"github.com/TheCoreMan/tuesdays-basketball/internal/pgroster"
	"github.com/TheCoreMan/tuesdays-basketball/internal/sqliteroster"
	"go.laravel.com/db"
)

//go:generate sqlc generate

//go:embed sql/sqlite/schema.sql
var sqliteRosterSchema string

//go:embed sql/postgres/schema.sql
var postgresRosterSchema string

type player struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Phone    string `json:"phone"`
	Rank     int    `json:"rank"`
	Portrait *int   `json:"portrait,omitempty"`
}

type playerInput struct {
	Name     string `json:"name"`
	Phone    string `json:"phone"`
	Rank     int    `json:"rank"`
	Portrait *int   `json:"portrait"`
}

const portraitCount = 66

// Add the optional portrait in place so existing roster entries are preserved.
func ensureRoster(ctx context.Context) error {
	isPostgres := db.From(ctx).Dialect() == db.Postgres
	return db.Transaction(ctx, func(ctx context.Context) error {
		conn := db.From(ctx)
		schema := sqliteRosterSchema
		if isPostgres {
			if _, err := conn.Exec(ctx, "SELECT pg_advisory_xact_lock(?)", int64(21753017)); err != nil {
				return err
			}
			schema = postgresRosterSchema
		}
		if _, err := conn.Exec(ctx, schema); err != nil {
			return err
		}
		add := "ADD COLUMN"
		if isPostgres {
			add += " IF NOT EXISTS"
		} else {
			columns, err := conn.Select[string](ctx, `SELECT name FROM pragma_table_info('players') WHERE name = 'portrait'`)
			if err != nil || len(columns) > 0 {
				return err
			}
		}
		_, err := conn.Exec(ctx, fmt.Sprintf(`ALTER TABLE players %s portrait INTEGER CHECK (portrait BETWEEN 0 AND %d)`, add, portraitCount-1))
		return err
	})
}

func players(ctx context.Context) ([]player, error) {
	conn := db.From(ctx)
	if conn.Dialect() == db.Postgres {
		rows, err := pgroster.New(conn.Pool()).ListPlayers(ctx)
		return mapRows(rows, func(row pgroster.Player) player { return player(row) }), err
	}
	rows, err := sqliteroster.New(conn.Pool()).ListPlayers(ctx)
	return mapRows(rows, func(row sqliteroster.Player) player { return player(row) }), err
}

func poolPlayers(ctx context.Context, ranked bool) ([]teamPlayer, error) {
	conn := db.From(ctx)
	if conn.Dialect() == db.Postgres {
		q := pgroster.New(conn.Pool())
		if ranked {
			rows, err := q.ListRankedTeamPool(ctx)
			return mapRows(rows, func(r pgroster.ListRankedTeamPoolRow) teamPlayer {
				return teamPlayer{ID: r.ID, Name: r.Name, Rank: r.Rank, Portrait: r.Portrait}
			}), err
		}
		rows, err := q.ListTeamPool(ctx)
		return mapRows(rows, func(r pgroster.ListTeamPoolRow) teamPlayer {
			return teamPlayer{ID: r.ID, Name: r.Name, Portrait: r.Portrait}
		}), err
	}
	q := sqliteroster.New(conn.Pool())
	if ranked {
		rows, err := q.ListRankedTeamPool(ctx)
		return mapRows(rows, func(r sqliteroster.ListRankedTeamPoolRow) teamPlayer {
			return teamPlayer{ID: r.ID, Name: r.Name, Rank: r.Rank, Portrait: r.Portrait}
		}), err
	}
	rows, err := q.ListTeamPool(ctx)
	return mapRows(rows, func(r sqliteroster.ListTeamPoolRow) teamPlayer {
		return teamPlayer{ID: r.ID, Name: r.Name, Portrait: r.Portrait}
	}), err
}

func selectedPlayers(ctx context.Context, ids []int64) ([]teamPlayer, error) {
	conn := db.From(ctx)
	if conn.Dialect() == db.Postgres {
		// Bind the whole selection using pgx's JSON codec without a second
		// driver dependency for database/sql array bindings.
		idsJSON, err := json.Marshal(ids)
		if err != nil {
			return nil, err
		}
		rows, err := pgroster.New(conn.Pool()).GetSelectedPlayers(ctx, idsJSON)
		return mapRows(rows, func(r pgroster.GetSelectedPlayersRow) teamPlayer {
			return teamPlayer{ID: r.ID, Name: r.Name, Rank: r.Rank, Portrait: r.Portrait}
		}), err
	}
	rows, err := sqliteroster.New(conn.Pool()).GetSelectedPlayers(ctx, ids)
	return mapRows(rows, func(r sqliteroster.GetSelectedPlayersRow) teamPlayer {
		return teamPlayer{ID: r.ID, Name: r.Name, Rank: r.Rank, Portrait: r.Portrait}
	}), err
}

func insertPlayer(ctx context.Context, p playerInput) (player, error) {
	conn := db.From(ctx)
	if conn.Dialect() == db.Postgres {
		row, err := pgroster.New(conn.Pool()).CreatePlayer(ctx, pgroster.CreatePlayerParams(p))
		return player(row), err
	}
	row, err := sqliteroster.New(conn.Pool()).CreatePlayer(ctx, sqliteroster.CreatePlayerParams(p))
	return player(row), err
}

func savePlayer(ctx context.Context, id int64, p playerInput) (player, error) {
	conn := db.From(ctx)
	params := sqliteroster.UpdatePlayerParams{ID: id, Name: p.Name, Phone: p.Phone, Rank: p.Rank, Portrait: p.Portrait}
	if conn.Dialect() == db.Postgres {
		row, err := pgroster.New(conn.Pool()).UpdatePlayer(ctx, pgroster.UpdatePlayerParams(params))
		return player(row), err
	}
	row, err := sqliteroster.New(conn.Pool()).UpdatePlayer(ctx, params)
	return player(row), err
}

func removePlayer(ctx context.Context, id int64) error {
	conn := db.From(ctx)
	if conn.Dialect() == db.Postgres {
		_, err := pgroster.New(conn.Pool()).DeletePlayer(ctx, id)
		return err
	}
	_, err := sqliteroster.New(conn.Pool()).DeletePlayer(ctx, id)
	return err
}

func mapRows[T, U any](rows []T, convert func(T) U) []U {
	out := make([]U, len(rows))
	for i, row := range rows {
		out[i] = convert(row)
	}
	return out
}
