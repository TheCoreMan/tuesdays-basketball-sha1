package main

import (
	"encoding/json/v2"
	"fmt"
	"log/slog"
	"mime"
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"

	"go.laravel.com/db"
	"go.laravel.com/web"
)

func fail(status int, message string) *web.Response {
	return web.JSON(map[string]string{"error": message}).WithStatus(status)
}

func storeError(r *web.Request, err error) *web.Response {
	if db.IsNotFound(err) {
		return fail(404, "Player not found.")
	}
	slog.ErrorContext(r, "Roster query failed", "error_type", fmt.Sprintf("%T", err))
	return fail(500, "Could not access the roster. Please try again.")
}

func protectWrites(r *web.Request, next web.Next) *web.Response {
	if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions {
		return next(r)
	}
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" && site != "none" {
		return fail(403, "Cross-origin requests are not allowed.")
	}
	if r.Method == http.MethodPost || r.Method == http.MethodPut {
		mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if mediaType != "application/json" {
			return fail(415, "Send an application/json request.")
		}
	}
	return next(r)
}

func readJSON(r *web.Request, dst any) *web.Response {
	// Laravel has already bounded and buffered the body. Decode it strictly so
	// unknown fields still fail, rather than accidentally accepting a typo.
	if err := json.UnmarshalRead(r.Body, dst, json.RejectUnknownMembers(true)); err != nil {
		return fail(400, "Invalid JSON request.")
	}
	return nil
}

func normalize(name *string, rank int) string {
	*name = strings.TrimSpace(*name)
	if *name == "" || utf8.RuneCountInString(*name) > 80 || strings.ContainsFunc(*name, unicode.IsControl) {
		return "Enter a name between 1 and 80 characters."
	}
	if rank < 1 || rank > 10 {
		return "Power ranking must be a whole number from 1 to 10."
	}
	return ""
}

func readPlayer(r *web.Request) (p playerInput, invalid *web.Response) {
	if invalid := readJSON(r, &p); invalid != nil {
		return p, invalid
	}
	if msg := normalize(&p.Name, p.Rank); msg != "" {
		return p, fail(422, msg)
	}
	if !validPortrait(p.Portrait) {
		return p, fail(422, "Choose one of the available portraits or use Automatic.")
	}
	p.Phone = strings.TrimSpace(p.Phone)
	digits := 0
	for _, c := range p.Phone {
		if c >= '0' && c <= '9' {
			digits++
		}
	}
	if digits < 7 || utf8.RuneCountInString(p.Phone) > 40 || strings.ContainsFunc(p.Phone, unicode.IsControl) {
		return p, fail(422, "Enter a phone number with at least 7 digits and no more than 40 characters.")
	}
	return p, nil
}

func validPortrait(p *int) bool {
	return p == nil || (*p >= 0 && *p < portraitCount)
}

func listPlayers(r *web.Request) *web.Response {
	p, err := players(r)
	if err != nil {
		return storeError(r, err)
	}
	return web.JSON(p)
}

func teamPool(r *web.Request) *web.Response {
	organizer := isOrganizer(r)
	columns := "id,name,portrait"
	if organizer {
		columns += ",rank"
	}
	p, err := db.From(r).Select[teamPlayer](r, `SELECT `+columns+` FROM players ORDER BY lower(name),id`)
	if err != nil {
		return storeError(r, err)
	}
	return web.JSON(struct {
		CanManageRoster bool         `json:"canManageRoster"`
		Players         []teamPlayer `json:"players"`
	}{organizer, p})
}

func createPlayer(r *web.Request) *web.Response {
	p, invalid := readPlayer(r)
	if invalid != nil {
		return invalid
	}
	out, err := db.From(r).SelectOne[player](r, `INSERT INTO players (name,phone,rank,portrait) VALUES (?,?,?,?) RETURNING id,name,phone,rank,portrait`, p.Name, p.Phone, p.Rank, p.Portrait)
	if err != nil {
		return storeError(r, err)
	}
	return web.Created(out)
}

func updatePlayer(r *web.Request) *web.Response {
	id, err := r.PathInt("id")
	if err != nil || id < 1 {
		return fail(404, "Player not found.")
	}
	p, invalid := readPlayer(r)
	if invalid != nil {
		return invalid
	}
	out, err := db.From(r).SelectOne[player](r, `UPDATE players SET name=?,phone=?,rank=?,portrait=? WHERE id=? RETURNING id,name,phone,rank,portrait`, p.Name, p.Phone, p.Rank, p.Portrait, id)
	if err != nil {
		return storeError(r, err)
	}
	return web.JSON(out)
}

func deletePlayer(r *web.Request) *web.Response {
	id, err := r.PathInt("id")
	if err != nil || id < 1 {
		return fail(404, "Player not found.")
	}
	if _, err := db.From(r).SelectOne[int64](r, `DELETE FROM players WHERE id=? RETURNING id`, id); err != nil {
		return storeError(r, err)
	}
	return web.NoContent()
}

func createTeams(r *web.Request) *web.Response {
	organizer := isOrganizer(r)
	var input struct {
		PlayerIDs []int64 `json:"playerIds"`
		Guests    []struct {
			Name     string `json:"name"`
			Rank     int    `json:"rank"`
			Portrait *int   `json:"portrait"`
		} `json:"guests"`
	}
	if invalid := readJSON(r, &input); invalid != nil {
		return invalid
	}
	count := len(input.PlayerIDs) + len(input.Guests)
	if count < minPlayers {
		return fail(422, "Select at least four players to generate teams.")
	}
	if count > maxPlayers {
		return fail(422, "Select no more than 20 players and guests.")
	}
	selected := make([]teamPlayer, 0, count)
	if len(input.PlayerIDs) > 0 {
		seen := make(map[int64]bool, len(input.PlayerIDs))
		for _, id := range input.PlayerIDs {
			if seen[id] || id < 1 {
				return fail(422, "Select each roster player only once.")
			}
			seen[id] = true
		}
		matches, err := db.From(r).Select[teamPlayer](r, `SELECT id,name,rank,portrait FROM players WHERE id IN (?)`, db.In(input.PlayerIDs))
		if err != nil {
			return storeError(r, err)
		}
		if len(matches) != len(input.PlayerIDs) {
			return fail(409, "A selected player is no longer on the roster. Refresh and try again.")
		}
		lookup := make(map[int64]teamPlayer, len(matches))
		for _, p := range matches {
			if !organizer {
				p.Rank = privateWeight(p.Rank)
			}
			lookup[p.ID] = p
		}
		for _, id := range input.PlayerIDs {
			selected = append(selected, lookup[id])
		}
	}
	for _, g := range input.Guests {
		if !organizer {
			g.Rank = typicalGuestWeight
		}
		if msg := normalize(&g.Name, g.Rank); msg != "" {
			return fail(422, "Guest: "+msg)
		}
		if !validPortrait(g.Portrait) {
			return fail(422, "Guest: choose one of the available portraits.")
		}
		selected = append(selected, teamPlayer{Name: g.Name, Rank: g.Rank, Guest: true, Portrait: g.Portrait})
	}
	result := balance(selected)
	if !organizer {
		result.hideScores()
	}
	return web.JSON(result)
}
