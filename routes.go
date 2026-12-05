package main

import (
	"crypto/sha256"
	"crypto/subtle"
	"net/http"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

func apiRoutes(route *routing.Router, _ *config.Config) {
	route = route.Limits(web.Limits{Body: 32 << 10, Uploads: 32 << 10}).Timeout(15 * time.Second).Middleware(web.MiddlewareFunc(protectWrites))
	route.Get("/players", listPlayers).Name("players.index")
	route.Post("/players", createPlayer).Name("players.store")
	route.Put("/players/{id}", updatePlayer).Name("players.update")
	route.Delete("/players/{id}", deletePlayer).Name("players.destroy")
	route.Post("/teams", createTeams).Name("teams.store")
}

func organizerAccess(user, password string) web.Middleware {
	userHash, passHash := sha256.Sum256([]byte(user)), sha256.Sum256([]byte(password))
	return web.MiddlewareFunc(func(r *web.Request, next web.Next) *web.Response {
		var res *web.Response
		if password != "" && (r.URL.Path != "/healthz" || r.Method != http.MethodHead) {
			u, p, ok := r.BasicAuth()
			uh, ph := sha256.Sum256([]byte(u)), sha256.Sum256([]byte(p))
			if !ok || subtle.ConstantTimeCompare(uh[:], userHash[:])&subtle.ConstantTimeCompare(ph[:], passHash[:]) != 1 {
				res = web.Text("Sign in to continue\n").WithStatus(http.StatusUnauthorized).WithHeader("WWW-Authenticate", `Basic realm="Tuesday Basketball", charset="UTF-8"`)
			}
		}
		if res == nil {
			res = next(r)
		}
		return res.WithHeader("X-Content-Type-Options", "nosniff").WithHeader("Referrer-Policy", "no-referrer").WithHeader("Cache-Control", "no-store").WithHeader("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
	})
}
