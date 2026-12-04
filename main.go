package main

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

//go:embed web/*
var assets embed.FS

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	password := os.Getenv("APP_PASSWORD")
	user := os.Getenv("APP_USER")
	if user == "" {
		user = "organizer"
	}
	dsn := os.Getenv("DATABASE_URL")
	if strings.EqualFold(os.Getenv("APP_ENV"), "production") {
		if len(password) < 16 {
			return errors.New("production requires an APP_PASSWORD of at least 16 characters")
		}
		if dsn == "" {
			return errors.New("production requires a PostgreSQL DATABASE_URL")
		}
	}
	path := os.Getenv("SQLITE_PATH")
	if path == "" {
		path = "basketball.db"
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	initCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	db, err := openStore(initCtx, path, dsn)
	cancel()
	if err != nil {
		return fmt.Errorf("could not initialize roster database: %w", err)
	}
	defer db.db.Close()
	port := os.Getenv("PORT")
	if port == "" {
		port = "8000"
	}
	server := &http.Server{Addr: ":" + port, Handler: appHandler(db, user, password), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 20 * time.Second, IdleTimeout: 60 * time.Second}
	log.Printf("Listening on %s", server.Addr)
	serverError := make(chan error, 1)
	go func() { serverError <- server.ListenAndServe() }()
	select {
	case err := <-serverError:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return server.Shutdown(shutdown)
	}
}

func appHandler(db *store, user, password string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/players", db.listPlayers)
	mux.HandleFunc("POST /api/players", db.createPlayer)
	mux.HandleFunc("PUT /api/players/{id}", db.updatePlayer)
	mux.HandleFunc("DELETE /api/players/{id}", db.deletePlayer)
	mux.HandleFunc("POST /api/teams", db.createTeams)
	web, err := fs.Sub(assets, "web")
	if err != nil {
		panic(err)
	}
	mux.Handle("GET /", http.FileServerFS(web))
	userHash, passHash := sha256.Sum256([]byte(user)), sha256.Sum256([]byte(password))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' https://fonts.googleapis.com; font-src 'self' https://fonts.gstatic.com; img-src 'self' data:; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		w.Header().Set("Cache-Control", "no-store")
		if r.URL.Path == "/healthz" && (r.Method == "GET" || r.Method == "HEAD") {
			w.WriteHeader(http.StatusOK)
			return
		}
		if password != "" {
			u, p, ok := r.BasicAuth()
			uh, ph := sha256.Sum256([]byte(u)), sha256.Sum256([]byte(p))
			if !ok || subtle.ConstantTimeCompare(uh[:], userHash[:])&subtle.ConstantTimeCompare(ph[:], passHash[:]) != 1 {
				w.Header().Set("WWW-Authenticate", `Basic realm="Tuesday Basketball", charset="UTF-8"`)
				http.Error(w, "Sign in to continue", http.StatusUnauthorized)
				return
			}
		}
		mux.ServeHTTP(w, r)
	})
}
