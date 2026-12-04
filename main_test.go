package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRosterAndTeamsAPI(t *testing.T) {
	path := filepath.Join(t.TempDir(), "roster.db")
	t.Run("SQLite", func(t *testing.T) { testRoster(t, path, "") })
	if dsn := os.Getenv("TEST_DATABASE_URL"); dsn != "" {
		t.Run("PostgreSQL", func(t *testing.T) { testRoster(t, "", dsn) })
	}
}

func testRoster(t *testing.T, path, dsn string) {
	t.Helper()
	db, err := openStore(context.Background(), path, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.db.Close()
	handler := appHandler(db, "organizer", "some-test-password")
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
	request("GET", "/api/players", nil, 401, false)
	request("POST", "/api/players", playerInput{Name: "Mia", Phone: "555-010-1234", Rank: 11}, 422, true)
	created := request("POST", "/api/players", playerInput{Name: "  Mia  ", Phone: "555-010-1234", Rank: 9}, 201, true)
	var p player
	if err := json.Unmarshal(created.Body.Bytes(), &p); err != nil || p.Name != "Mia" || p.ID < 1 {
		t.Fatalf("unexpected player: %+v (%v)", p, err)
	}
	endpoint := fmt.Sprintf("/api/players/%d", p.ID)
	defer db.db.Exec(`DELETE FROM players WHERE id=$1`, p.ID)
	request("PUT", endpoint, playerInput{Name: "Mia", Phone: p.Phone, Rank: 8}, 200, true)
	var listed []player
	if err := json.Unmarshal(request("GET", "/api/players", nil, 200, true).Body.Bytes(), &listed); err != nil || len(listed) == 0 {
		t.Fatalf("unexpected players: %+v (%v)", listed, err)
	}
	var result lineup
	guests := make([]map[string]any, 11)
	for i := range guests {
		guests[i] = map[string]any{"name": fmt.Sprint("Guest ", i+1), "rank": i%10 + 1}
	}
	request("POST", "/api/teams", map[string]any{"playerIds": []int64{p.ID, p.ID}}, 422, true)
	response := request("POST", "/api/teams", map[string]any{"playerIds": []int64{p.ID}, "guests": guests}, 200, true)
	if strings.Contains(response.Body.String(), p.Phone) {
		t.Fatal("phone number leaked into lineup")
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil || len(result.Teams) != 2 || len(result.Bench) != 2 {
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
		reopened, err := openStore(context.Background(), path, "")
		if err != nil {
			t.Fatal(err)
		}
		defer reopened.db.Close()
		after, err := reopened.players(context.Background())
		if err != nil || len(after) != 1 || after[0].ID != p.ID || after[0].Rank != 8 {
			t.Fatalf("expected saved roster and no guests: %+v (%v)", after, err)
		}
	}
	request("DELETE", endpoint, nil, 204, true)
	request("POST", "/api/teams", map[string]any{"playerIds": []int64{p.ID}}, 409, true)
	request("DELETE", endpoint, nil, 404, true)
	r := httptest.NewRequest(http.MethodPost, "/api/teams", strings.NewReader(`{}`))
	r.SetBasicAuth("organizer", "some-test-password")
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Sec-Fetch-Site", "same-site")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatalf("cross-origin write status = %d", w.Code)
	}
}

func TestBalance(t *testing.T) {
	rng := rand.New(rand.NewSource(42))
	for n := 0; n <= 100; n++ {
		players := make([]teamPlayer, n)
		for i := range players {
			players[i] = teamPlayer{ID: int64(i + 1), Rank: 1 + rng.Intn(10)}
		}
		out := balance(players)
		if len(out.Teams) != n/5 || len(out.Bench) != n%5 {
			t.Fatalf("%d attendees: wrong team or bench count", n)
		}
		seen := map[int64]bool{}
		for _, team := range out.Teams {
			total := 0
			if len(team.Players) != 5 {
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
		for i, p := range out.Bench {
			if seen[p.ID] || p != players[n/5*5+i] {
				t.Fatalf("%d attendees: incorrect bench player", n)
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
