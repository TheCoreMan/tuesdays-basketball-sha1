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
	route.Get("/team-pool", func(r *web.Request) *web.Response {
		res := teamPool(r)
		if accessFor(r).organizer {
			res = res.WithHeader("X-Can-Preview", "1")
		}
		return res
	}).Name("teams.pool")
	route.Post("/teams", createTeams).Name("teams.store")
}

type accountKey struct{}

type accountRole struct {
	organizer bool
	preview   bool
}

func accessFor(r *web.Request) accountRole {
	role, _ := r.Value(accountKey{}).(accountRole)
	return role
}

func isOrganizer(r *web.Request) bool {
	role := accessFor(r)
	return role.organizer && !role.preview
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
			// Preview narrows an authenticated organizer's role for this request only.
			role := accountRole{organizer: organizer, preview: organizer && r.Header.Get("X-View-As-Player") == "1"}
			res = next(r.WithHTTP(r.Request.WithContext(context.WithValue(r.Context(), accountKey{}, role))))
		}
		return res.WithHeader("X-Content-Type-Options", "nosniff").WithHeader("Referrer-Policy", "no-referrer").WithHeader("Cache-Control", "no-store").WithHeader("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
	})
}
