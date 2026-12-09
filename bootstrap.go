package main

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"strconv"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
)

//go:embed web/*
var assets embed.FS

func newApp(ctx context.Context, env *config.Env) (*laravel.App, error) {
	user := env.String("APP_USER", "organizer")
	password := env.String("APP_PASSWORD", "")
	teamUser := env.String("TEAM_BUILDER_USER", "deni")
	teamPassword := env.String("TEAM_BUILDER_PASSWORD", "")
	if teamPassword != "" && (teamUser == user || strings.Contains(teamUser, ":") || teamPassword == password) {
		return nil, errors.New("team builder credentials must be distinct from the organizer credentials, and the username cannot contain a colon")
	}
	dsn := env.String("DATABASE_URL", "")
	environment := strings.ToLower(env.String("APP_ENV", "local"))
	production := environment == "production"
	postgresURL := strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://")
	if production {
		if len(password) < 16 {
			return nil, errors.New("production requires an APP_PASSWORD of at least 16 characters")
		}
		if !postgresURL {
			return nil, errors.New("production requires a PostgreSQL DATABASE_URL")
		}
	}
	if dsn == "" {
		dsn = "sqlite:" + env.String("SQLITE_PATH", "basketball.db")
	}
	cfg := config.FromEnv(env)
	cfg.App.Env = config.Environment(environment)
	cfg.Database.URL = dsn
	cfg.Database.MaxConnections = 1
	if postgresURL {
		cfg.Database.MaxConnections = env.Int("DB_MAX_CONNECTIONS", 8)
	}
	if production {
		cfg.App.Debug = false
	}
	cfg.Server.Host = env.String("SERVER_HOST", "0.0.0.0")
	if port := env.String("PORT", ""); port != "" && env.String("SERVER_PORT", "") == "" {
		parsed, err := strconv.ParseUint(port, 10, 16)
		if err != nil || parsed == 0 {
			return nil, errors.New("PORT must be between 1 and 65535")
		}
		cfg.Server.Port = int(parsed)
	}
	// Only declared embedded files are served; no directories or disk fallback for assets.
	frontend, err := fs.Sub(assets, "web")
	if err != nil {
		return nil, err
	}
	files := http.FileServerFS(frontend)
	app, err := laravel.New(laravel.Options{
		Config: cfg, Env: env,
		Drivers: []db.Driver{postgres.Driver, sqlite.Driver},
		Routes: laravel.Routes{
			API: apiRoutes,
			Bare: func(route *routing.Router, _ *config.Config) {
				for _, path := range []string{"/", "/index.html", "/app.js", "/timer.js", "/styles.css", "/court.svg", "/portraits.png", "/favicon.svg", "/fonts/anton.woff2", "/fonts/pixelify.woff2", "/fonts/oxanium.woff2", "/fonts/Anton-OFL.txt", "/fonts/Pixelify-OFL.txt", "/fonts/Oxanium-OFL.txt"} {
					route.Handle("GET "+path, files)
				}

			},
			Health: "/healthz",
		},
		Middleware: func(m *laravel.Middleware, _ *config.Config) {
			m.Remove(middleware.HandleCORS{}, middleware.SpoofMethods{})
			m.Global.Prepend(accountAccess(user, password, teamUser, teamPassword))
		},
	})
	if err != nil {
		return nil, err
	}
	initCtx, cancel := context.WithTimeout(app.Context(ctx), 20*time.Second)
	defer cancel()
	if err := ensureRoster(initCtx); err != nil {
		_ = app.Close()
		return nil, fmt.Errorf("could not initialize roster database: %w", err)
	}
	return app, nil
}
