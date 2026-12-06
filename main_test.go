package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
)

func TestProductionRequirements(t *testing.T) {
	for _, tc := range []struct {
		dsn, password, want string
	}{
		{"", "", "APP_PASSWORD"},
		{"sqlite::memory:", "long-enough-for-tests", "PostgreSQL DATABASE_URL"},
	} {
		env := config.NewEnv(map[string]string{
			"APP_ENV": "production", "DATABASE_URL": tc.dsn, "APP_PASSWORD": tc.password,
		})
		if app, err := newApp(t.Context(), env); err == nil {
			_ = app.Close()
			t.Fatalf("expected startup to reject invalid %s", tc.want)
		} else if !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("expected error about %s, got %v", tc.want, err)
		}
	}
}

func TestRosterAndTeamsAPI(t *testing.T) {
	path := filepath.Join(t.TempDir(), "roster.db")
	t.Run("SQLite", func(t *testing.T) { testRoster(t, path, "") })
	if dsn := os.Getenv("TEST_DATABASE_URL"); dsn != "" {
		t.Run("PostgreSQL", func(t *testing.T) { testRoster(t, "", dsn) })
	}
}

func TestTeamBuilderPermissions(t *testing.T) {
	app, err := newApp(t.Context(), config.NewEnv(map[string]string{
		"DATABASE_URL": "sqlite::memory:", "APP_PASSWORD": "organizer-test-password",
		"TEAM_BUILDER_PASSWORD": "guest-test",
	}))
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	conn := db.From(app.Context(t.Context()))
	if _, err := conn.Exec(t.Context(), `INSERT INTO players (name,phone,rank,portrait) VALUES ('Regular','5555551234',7,0)`); err != nil {
		t.Fatal(err)
	}
	guests := make([]map[string]any, 15)
	for i := range guests {
		guests[i] = map[string]any{"name": fmt.Sprintf("Guest %d", i+1), "portrait": i + 1}
	}
	teamBody := func() string {
		b, err := json.Marshal(map[string]any{"playerIds": []int{1}, "guests": guests})
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	var privateResult string
	for _, tc := range []struct {
		method, path, user, pass, body string
		status                         int
	}{
		{"GET", "/api/team-pool", "deni", "wrong", "", 401},
		{"GET", "/api/team-pool", "deni", "guest-test", "", 200},
		{"GET", "/api/players", "deni", "guest-test", "", 403},
		{"POST", "/api/players", "deni", "guest-test", `{}`, 403},
		{"PUT", "/api/players/1", "deni", "guest-test", `{}`, 403},
		{"DELETE", "/api/players/1", "deni", "guest-test", "", 403},
		{"POST", "/api/teams", "deni", "guest-test", `{"playerIds":[1]}`, 422},
		{"POST", "/api/teams", "deni", "guest-test", teamBody(), 200},
		{"GET", "/api/team-pool", "organizer", "organizer-test-password", "", 200},
		{"GET", "/api/players", "organizer", "organizer-test-password", "", 200},
	} {
		r := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
		r.SetBasicAuth(tc.user, tc.pass)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		app.ServeHTTP(w, r)
		if w.Code != tc.status {
			t.Fatalf("%s %s as %s: got %d, want %d: %s", tc.method, tc.path, tc.user, w.Code, tc.status, w.Body)
		}
		if tc.user == "deni" && (strings.Contains(w.Body.String(), "5555551234") || strings.Contains(w.Body.String(), `"phone"`)) {
			t.Fatal("team builder was sent a phone number")
		}
		if tc.user == "deni" && (strings.Contains(w.Body.String(), `"rank"`) || strings.Contains(w.Body.String(), `"total"`)) {
			t.Fatal("team builder was sent a score")
		}
		if tc.path == "/api/team-pool" && tc.status == 200 {
			var pool struct {
				CanManageRoster bool
				Players         []teamPlayer
			}
			wantRank := 0
			if tc.user == "organizer" {
				wantRank = 7
			}
			if err := json.Unmarshal(w.Body.Bytes(), &pool); err != nil || pool.CanManageRoster != (tc.user == "organizer") || len(pool.Players) != 1 || pool.Players[0].Rank != wantRank || pool.Players[0].Portrait == nil || *pool.Players[0].Portrait != 0 {
				t.Fatalf("unexpected player pool for %s: %s", tc.user, w.Body)
			}
		}
		if tc.path == "/api/teams" && tc.status == 200 {
			var result lineup
			if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || len(result.Teams) != 2 || len(result.Queue) != 1 || len(result.Bench) != 1 {
				t.Fatalf("unexpected private lineup: %s (%v)", w.Body, err)
			}
			for _, group := range append(result.Teams, result.Queue...) {
				if group.Strength != "Solid squad" {
					t.Fatalf("unexpected private team summary: %+v", group)
				}
			}
			if p := result.Teams[0].Players[0]; p.Portrait == nil || *p.Portrait != 0 {
				t.Fatalf("configured portrait missing: %+v", p)
			}
			if p := result.Bench[0]; p.Portrait == nil || *p.Portrait != 15 {
				t.Fatalf("guest portrait missing: %+v", p)
			}
			privateResult = w.Body.String()
		}
	}
	if _, err := conn.Exec(t.Context(), `UPDATE players SET rank=5 WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	for i := range guests {
		guests[i]["rank"] = 1 + i%10
	}
	r := httptest.NewRequest("POST", "/api/teams", strings.NewReader(teamBody()))
	r.SetBasicAuth("deni", "guest-test")
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	app.ServeHTTP(w, r)
	if w.Code != 200 || w.Body.String() != privateResult {
		t.Fatal("changing an exact rank within a band or supplying a guest rank should not change the private lineup")
	}
}

func testRoster(t *testing.T, path, dsn string) {
	t.Helper()
	env := config.NewEnv(map[string]string{"SQLITE_PATH": path, "DATABASE_URL": dsn, "APP_PASSWORD": "some-test-password"})
	if dsn == "" {
		// Start with a database made by the old server: no migration history or Laravel metadata.
		previous, err := db.Open(db.Config{URL: "sqlite:" + path}, sqlite.Driver)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := previous.Exec(t.Context(), `CREATE TABLE players (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL, phone TEXT NOT NULL, rank INTEGER NOT NULL CHECK (rank BETWEEN 1 AND 10))`); err != nil {
			t.Fatal(err)
		}
		if _, err := previous.Exec(t.Context(), `INSERT INTO players (id,name,phone,rank) VALUES (42,'Legacy player','555-555-1234',7)`); err != nil {
			t.Fatal(err)
		}
		if err := previous.Close(); err != nil {
			t.Fatal(err)
		}
	}
	handler, err := newApp(t.Context(), env)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = handler.Close() })
	request := func(method, path string, input any, status int, auth bool) *httptest.ResponseRecorder {
		t.Helper()
		b, _ := json.Marshal(input)
		r := httptest.NewRequest(method, path, bytes.NewReader(b))
		r.Header.Set("Content-Type", "application/json")
		if auth {
			r.SetBasicAuth("organizer", "some-test-password")
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %s: status %d, want %d: %s", method, path, w.Code, status, w.Body.String())
		}
		return w
	}
	request("GET", "/healthz", nil, 200, false)
	request("HEAD", "/healthz", nil, 200, false)
	request("GET", "/", nil, 401, false)
	page := request("GET", "/", nil, 200, true)
	if !strings.Contains(page.Body.String(), "Sunnyvale Tuesday Basketball") || !strings.Contains(page.Body.String(), "ARCADE EDITION") || page.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("arcade page or security headers missing")
	}
	request("GET", "/fonts/anton.woff2", nil, 200, true)
	if icon := request("GET", "/favicon.svg", nil, 200, true); !strings.Contains(icon.Body.String(), "<title>Sunnyvale basketball</title>") || !strings.Contains(icon.Header().Get("Content-Type"), "image/svg+xml") {
		t.Fatal("basketball favicon missing")
	}
	request("GET", "/fonts/", nil, 404, true)
	request("POST", "/api/teams", map[string]string{"typo": "rank"}, 400, true)
	request("GET", "/api/players", nil, 401, false)
	request("POST", "/api/players", playerInput{Name: "Mia", Phone: "555-010-1234", Rank: 11}, 422, true)
	portrait, invalidPortrait := 0, portraitCount
	request("POST", "/api/players", playerInput{Name: "Mia", Phone: "555-010-1234", Rank: 8, Portrait: &invalidPortrait}, 422, true)
	created := request("POST", "/api/players", playerInput{Name: "  Mia  ", Phone: "555-010-1234", Rank: 9, Portrait: &portrait}, 201, true)
	var p player
	if err := json.Unmarshal(created.Body.Bytes(), &p); err != nil || p.Name != "Mia" || p.ID < 1 || p.Portrait == nil || *p.Portrait != portrait {
		t.Fatalf("unexpected player: %+v (%v)", p, err)
	}
	endpoint := fmt.Sprintf("/api/players/%d", p.ID)
	defer db.From(handler.Context(t.Context())).Exec(t.Context(), `DELETE FROM players WHERE id=?`, p.ID)
	portrait = portraitCount - 1
	request("PUT", endpoint, playerInput{Name: "Mia", Phone: p.Phone, Rank: 8, Portrait: &portrait}, 200, true)
	var listed []player
	if err := json.Unmarshal(request("GET", "/api/players", nil, 200, true).Body.Bytes(), &listed); err != nil || len(listed) == 0 {
		t.Fatalf("unexpected players: %+v (%v)", listed, err)
	}
	var result lineup
	guests := make([]map[string]any, maxPlayers)
	for i := range guests {
		guests[i] = map[string]any{"name": fmt.Sprint("Guest ", i+1), "rank": i%10 + 1}
	}
	request("POST", "/api/teams", map[string]any{"playerIds": []int64{p.ID, p.ID}, "guests": guests[:2]}, 422, true)
	if w := request("POST", "/api/teams", map[string]any{"playerIds": []int64{p.ID}, "guests": guests[:2]}, 422, true); !strings.Contains(w.Body.String(), "at least four") {
		t.Fatal("missing minimum player error")
	}
	if w := request("POST", "/api/teams", map[string]any{"playerIds": []int64{p.ID}, "guests": guests}, 422, true); !strings.Contains(w.Body.String(), "no more than 20") {
		t.Fatal("missing maximum player error")
	}
	request("POST", "/api/teams", map[string]any{"playerIds": []int64{p.ID}, "guests": guests[:maxPlayers-1]}, 200, true)
	response := request("POST", "/api/teams", map[string]any{"playerIds": []int64{p.ID}, "guests": guests[:11]}, 200, true)
	if strings.Contains(response.Body.String(), p.Phone) {
		t.Fatal("phone number leaked into lineup")
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil || len(result.Teams) != 2 || len(result.Bench) != 2 || result.TeamSize != 5 || result.Court != "full" {
		t.Fatalf("unexpected lineup: %+v (%v)", result, err)
	}
	for _, b := range result.Bench {
		if !b.Guest {
			t.Fatalf("unexpected bench player: %+v", b)
		}
	}
	if !strings.Contains(response.Body.String(), `"rank":8`) {
		t.Fatal("updated rank missing")
	}
	if dsn == "" {
		reopened, err := newApp(t.Context(), env)
		if err != nil {
			t.Fatal(err)
		}
		defer reopened.Close()
		after, err := players(reopened.Context(t.Context()))
		if err != nil || len(after) != 2 || after[0].ID != 42 || after[0].Portrait != nil || after[1].ID != p.ID || after[1].Rank != 8 || after[1].Portrait == nil || *after[1].Portrait != portrait {
			t.Fatalf("expected saved roster and no guests: %+v (%v)", after, err)
		}
	}
	if cleared := request("PUT", endpoint, playerInput{Name: "Mia", Phone: p.Phone, Rank: 8}, 200, true); strings.Contains(cleared.Body.String(), `"portrait"`) {
		t.Fatal("resetting to Automatic should clear the saved portrait")
	}
	var second player
	w := request("POST", "/api/players", playerInput{Name: "Lee", Phone: "555-010-5678", Rank: 5}, 201, true)
	if err := json.Unmarshal(w.Body.Bytes(), &second); err != nil || second.ID < 1 {
		t.Fatalf("could not decode second player: %s (%v)", w.Body, err)
	}
	defer db.From(handler.Context(t.Context())).Exec(t.Context(), `DELETE FROM players WHERE id=?`, second.ID)
	w = request("POST", "/api/teams", map[string]any{"playerIds": []int64{second.ID, p.ID}, "guests": guests[:2]}, 200, true)
	var pair lineup
	if err := json.Unmarshal(w.Body.Bytes(), &pair); err != nil || len(pair.Teams) != 2 || len(pair.Teams[0].Players) != 2 || pair.Teams[0].Players[0].ID != second.ID {
		t.Fatalf("expected the first selected player to lead Team 1: %s (%v)", w.Body, err)
	}
	request("DELETE", fmt.Sprintf("/api/players/%d", second.ID), nil, 204, true)
	request("DELETE", endpoint, nil, 204, true)
	request("POST", "/api/teams", map[string]any{"playerIds": []int64{p.ID}, "guests": guests[:3]}, 409, true)
	request("DELETE", endpoint, nil, 404, true)
	r := httptest.NewRequest(http.MethodPost, "/api/teams", strings.NewReader(`{}`))
	r.SetBasicAuth("organizer", "some-test-password")
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Sec-Fetch-Site", "same-site")
	blocked := httptest.NewRecorder()
	handler.ServeHTTP(blocked, r)
	if blocked.Code != 403 {
		t.Fatalf("cross-origin write status = %d", blocked.Code)
	}
}

func TestBalance(t *testing.T) {
	rng := rand.New(rand.NewSource(42))
	for n := 0; n <= maxPlayers; n++ {
		players := make([]teamPlayer, n)
		for i := range players {
			players[i] = teamPlayer{ID: int64(i + 1), Rank: 1 + rng.Intn(10)}
		}
		out := balance(players)
		if n < 4 {
			if len(out.Teams) != 0 || out.TeamSize != 0 {
				t.Fatalf("%d attendees: unexpectedly generated a game", n)
			}
			continue
		}
		size := min(5, n/2)
		court := "half"
		if n >= 8 {
			court = "full"
		}
		waiting := n - 2*size
		if len(out.Teams) != 2 || len(out.Queue) != waiting/5 || len(out.Bench) != waiting%5 || out.TeamSize != size || out.Court != court {
			t.Fatalf("%d attendees: wrong team or bench count", n)
		}
		seen := map[int64]bool{}
		for _, team := range out.Teams {
			total := 0
			if len(team.Players) != size {
				t.Fatalf("%d attendees: team has %d players", n, len(team.Players))
			}
			for _, p := range team.Players {
				if seen[p.ID] {
					t.Fatalf("%d attendees: duplicate player %d", n, p.ID)
				}
				seen[p.ID] = true
				total += p.Rank
			}
			if total != team.Total {
				t.Fatalf("%d attendees: power total is %d, want %d", n, team.Total, total)
			}
		}
		next := 2 * size
		for _, queued := range out.Queue {
			if len(queued.Players) != 5 {
				t.Fatalf("%d attendees: queued team has %d players", n, len(queued.Players))
			}
			total := 0
			for _, p := range queued.Players {
				if p != players[next] || seen[p.ID] {
					t.Fatalf("%d attendees: incorrect queued player", n)
				}
				seen[p.ID] = true
				total += p.Rank
				next++
			}
			if queued.Total != total {
				t.Fatalf("%d attendees: queued team total is %d, want %d", n, queued.Total, total)
			}
		}
		for i, p := range out.Bench {
			if seen[p.ID] || p != players[next+i] {
				t.Fatalf("%d attendees: incorrect bench player", n)
			}
		}
		// Independently compute reachable power totals for exactly size starters.
		var reachable [6][51]bool
		reachable[0][0] = true
		total := 0
		for _, p := range players[:2*size] {
			total += p.Rank
			for k := size; k > 0; k-- {
				for score := p.Rank; score <= size*10; score++ {
					reachable[k][score] = reachable[k][score] || reachable[k-1][score-p.Rank]
				}
			}
		}
		gap := abs(out.Teams[0].Total - out.Teams[1].Total)
		for score, possible := range reachable[size] {
			if possible && abs(total-2*score) < gap {
				t.Fatalf("%d attendees: gap %d is not optimal", n, gap)
			}
		}
	}
	players := make([]teamPlayer, 10)
	for i, v := range []int{10, 1, 2, 9, 3, 8, 4, 7, 5, 6} {
		players[i].Rank = v
	}
	out := balance(players)
	if gap := abs(out.Teams[0].Total - out.Teams[1].Total); gap != 1 {
		t.Fatalf("5v5 scores should split 27–28, gap=%d", gap)
	}
}
