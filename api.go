package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

func respond(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func fail(w http.ResponseWriter, status int, message string) {
	respond(w, status, map[string]string{"error": message})
}

func storeError(w http.ResponseWriter, err error) {
	if errors.Is(err, sql.ErrNoRows) {
		fail(w, 404, "Player not found.")
		return
	}
	log.Printf("roster database operation failed (%T)", err)
	fail(w, 500, "Could not access the roster. Please try again.")
}

func readJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	contentType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if contentType != "application/json" {
		fail(w, 415, "Send an application/json request.")
		return false
	}
	// Reject browser requests initiated by other sites. JSON also requires a CORS preflight.
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" && site != "none" {
		fail(w, 403, "Cross-origin requests are not allowed.")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		fail(w, 400, "Invalid JSON request.")
		return false
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		fail(w, 400, "Invalid JSON request.")
		return false
	}
	return true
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

func readPlayer(w http.ResponseWriter, r *http.Request) (p playerInput, ok bool) {
	if !readJSON(w, r, &p) {
		return p, false
	}
	if msg := normalize(&p.Name, p.Rank); msg != "" {
		fail(w, 422, msg)
		return p, false
	}
	p.Phone = strings.TrimSpace(p.Phone)
	digits := 0
	for _, c := range p.Phone {
		if c >= '0' && c <= '9' {
			digits++
		}
	}
	if digits < 7 || utf8.RuneCountInString(p.Phone) > 40 || strings.ContainsFunc(p.Phone, unicode.IsControl) {
		fail(w, 422, "Enter a phone number with at least 7 digits and no more than 40 characters.")
		return p, false
	}
	return p, true
}

func readID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		fail(w, 404, "Player not found.")
		return 0, false
	}
	return id, true
}

func (s *store) listPlayers(w http.ResponseWriter, r *http.Request) {
	p, err := s.players(r.Context())
	if err != nil {
		storeError(w, err)
		return
	}
	respond(w, 200, p)
}

func (s *store) createPlayer(w http.ResponseWriter, r *http.Request) {
	p, ok := readPlayer(w, r)
	if !ok {
		return
	}
	out := player{Name: p.Name, Phone: p.Phone, Rank: p.Rank}
	err := s.db.QueryRowContext(r.Context(), `INSERT INTO players (name,phone,rank) VALUES ($1,$2,$3) RETURNING id`, p.Name, p.Phone, p.Rank).Scan(&out.ID)
	if err != nil {
		storeError(w, err)
		return
	}
	respond(w, 201, out)
}

func (s *store) updatePlayer(w http.ResponseWriter, r *http.Request) {
	id, ok := readID(w, r)
	if !ok {
		return
	}
	p, ok := readPlayer(w, r)
	if !ok {
		return
	}
	var updated int64
	err := s.db.QueryRowContext(r.Context(), `UPDATE players SET name=$1,phone=$2,rank=$3 WHERE id=$4 RETURNING id`, p.Name, p.Phone, p.Rank, id).Scan(&updated)
	if err != nil {
		storeError(w, err)
		return
	}
	respond(w, 200, player{ID: updated, Name: p.Name, Phone: p.Phone, Rank: p.Rank})
}

func (s *store) deletePlayer(w http.ResponseWriter, r *http.Request) {
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" && site != "none" {
		fail(w, 403, "Cross-origin requests are not allowed.")
		return
	}
	id, ok := readID(w, r)
	if !ok {
		return
	}
	var deleted int64
	err := s.db.QueryRowContext(r.Context(), `DELETE FROM players WHERE id=$1 RETURNING id`, id).Scan(&deleted)
	if err != nil {
		storeError(w, err)
		return
	}
	w.WriteHeader(204)
}

func (s *store) createTeams(w http.ResponseWriter, r *http.Request) {
	var input struct {
		PlayerIDs []int64 `json:"playerIds"`
		Guests    []struct {
			Name string `json:"name"`
			Rank int    `json:"rank"`
		} `json:"guests"`
	}
	if !readJSON(w, r, &input) {
		return
	}
	if len(input.PlayerIDs)+len(input.Guests) > 100 {
		fail(w, 422, "Select no more than 100 players and guests.")
		return
	}
	selected := make([]teamPlayer, 0, len(input.PlayerIDs)+len(input.Guests))
	if len(input.PlayerIDs) > 0 {
		placeholders := make([]string, len(input.PlayerIDs))
		args := make([]any, len(input.PlayerIDs))
		seen := make(map[int64]bool)
		for i, id := range input.PlayerIDs {
			if seen[id] || id < 1 {
				fail(w, 422, "Select each roster player only once.")
				return
			}
			seen[id] = true
			placeholders[i] = fmt.Sprintf("$%d", i+1)
			args[i] = id
		}
		rows, err := s.db.QueryContext(r.Context(), `SELECT id,name,rank FROM players WHERE id IN (`+strings.Join(placeholders, ",")+`)`, args...)
		if err != nil {
			storeError(w, err)
			return
		}
		defer rows.Close()
		lookup := make(map[int64]teamPlayer)
		for rows.Next() {
			var p teamPlayer
			if err := rows.Scan(&p.ID, &p.Name, &p.Rank); err != nil {
				storeError(w, err)
				return
			}
			lookup[p.ID] = p
		}
		if err := rows.Err(); err != nil {
			storeError(w, err)
			return
		}
		for _, id := range input.PlayerIDs {
			p, ok := lookup[id]
			if !ok {
				fail(w, 409, "A selected player is no longer on the roster. Refresh and try again.")
				return
			}
			selected = append(selected, p)
		}
	}
	for _, g := range input.Guests {
		if msg := normalize(&g.Name, g.Rank); msg != "" {
			fail(w, 422, "Guest: "+msg)
			return
		}
		selected = append(selected, teamPlayer{Name: g.Name, Rank: g.Rank, Guest: true})
	}
	respond(w, 200, balance(selected))
}
