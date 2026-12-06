package main

import (
	"context"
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
	organizer := route.Middleware(web.MiddlewareFunc(organizerOnly))
	organizer.Get("/players", listPlayers).Name("players.index")
	organizer.Post("/players", createPlayer).Name("players.store")
	organizer.Put("/players/{id}", updatePlayer).Name("players.update")
	organizer.Delete("/players/{id}", deletePlayer).Name("players.destroy")
	route.Get("/team-pool", teamPool).Name("teams.pool")
	route.Post("/teams", createTeams).Name("teams.store")
}

type organizerKey struct{}

func isOrganizer(r *web.Request) bool {
	allowed, _ := r.Value(organizerKey{}).(bool)
	return allowed
}

func organizerOnly(r *web.Request, next web.Next) *web.Response {
	if !isOrganizer(r) {
		return fail(http.StatusForbidden, "The roster is only available to organizers.")
	}
	return next(r)
}

func accountAccess(user, password, teamUser, teamPassword string) web.Middleware {
	userHash, passHash := sha256.Sum256([]byte(user)), sha256.Sum256([]byte(password))
	teamUserHash, teamPassHash := sha256.Sum256([]byte(teamUser)), sha256.Sum256([]byte(teamPassword))
	return web.MiddlewareFunc(func(r *web.Request, next web.Next) *web.Response {
		var res *web.Response
		organizer := password == "" && teamPassword == ""
		if !organizer {
			u, p, ok := r.BasicAuth()
			uh, ph := sha256.Sum256([]byte(u)), sha256.Sum256([]byte(p))
			organizer = ok && password != "" && subtle.ConstantTimeCompare(uh[:], userHash[:])&subtle.ConstantTimeCompare(ph[:], passHash[:]) == 1
			teamBuilder := ok && teamPassword != "" && subtle.ConstantTimeCompare(uh[:], teamUserHash[:])&subtle.ConstantTimeCompare(ph[:], teamPassHash[:]) == 1
			if !organizer && !teamBuilder {
				res = web.Text("Sign in to continue\n").WithStatus(http.StatusUnauthorized).WithHeader("WWW-Authenticate", `Basic realm="Sunnyvale Tuesday Basketball", charset="UTF-8"`)
			}
		}
		if res == nil {
			res = next(r.WithHTTP(r.Request.WithContext(context.WithValue(r.Context(), organizerKey{}, organizer))))
		}
		return res.WithHeader("X-Content-Type-Options", "nosniff").WithHeader("Referrer-Policy", "no-referrer").WithHeader("Cache-Control", "no-store").WithHeader("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
	})
}
