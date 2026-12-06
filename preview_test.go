package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.laravel.com/config"
	"go.laravel.com/db"
)

func TestOrganizerPlayerPreview(t *testing.T) {
	const (
		organizerPassword = "organizer-test-password"
		playerPassword    = "player-test-password"
		guestInput        = `{"playerIds":[1],"guests":[{"name":"A","rank":1},{"name":"B","rank":10},{"name":"C"}]}`
	)
	app, err := newApp(t.Context(), config.NewEnv(map[string]string{
		"DATABASE_URL": "sqlite::memory:", "APP_PASSWORD": organizerPassword,
		"TEAM_BUILDER_PASSWORD": playerPassword,
	}))
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	if _, err := db.From(app.Context(t.Context())).Exec(t.Context(),
		`INSERT INTO players (name,phone,rank,portrait) VALUES ('Regular','5555551234',7,0)`); err != nil {
		t.Fatal(err)
	}

	request := func(method, path, user, password, preview, body string, status int, canPreview bool) string {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		if user != "" {
			r.SetBasicAuth(user, password)
		}
		if preview != "" {
			r.Header.Set("X-View-As-Player", preview)
		}
		// Client claims about preview capability must never be trusted.
		r.Header.Set("X-Can-Preview", "1")
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		app.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %s as %q (preview %q): got %d, want %d: %s", method, path, user, preview, w.Code, status, w.Body)
		}
		wantHeader := ""
		if canPreview {
			wantHeader = "1"
		}
		if got := w.Header().Get("X-Can-Preview"); got != wantHeader {
			t.Fatalf("%s %s as %q (preview %q): got X-Can-Preview %q, want %q", method, path, user, preview, got, wantHeader)
		}
		if status == http.StatusUnauthorized && w.Header().Get("WWW-Authenticate") == "" {
			t.Fatal("preview must not bypass the authentication challenge")
		}
		return w.Body.String()
	}

	request("GET", "/api/team-pool", "", "", "1", "", 401, false)
	request("GET", "/api/players", "organizer", "wrong", "1", "", 401, false)
	organizerPool := request("GET", "/api/team-pool", "organizer", organizerPassword, "", "", 200, true)
	organizerRoster := request("GET", "/api/players", "organizer", organizerPassword, "", "", 200, false)
	if !strings.Contains(organizerPool, `"canManageRoster":true`) || !strings.Contains(organizerPool, `"rank":7`) ||
		!strings.Contains(organizerRoster, "5555551234") {
		t.Fatalf("organizer should see roster access, rank and phone: %s %s", organizerPool, organizerRoster)
	}

	for _, tc := range []struct {
		method, path, body string
		status             int
	}{
		{"GET", "/api/team-pool", "", 200},
		{"GET", "/api/players", "", 403},
		{"POST", "/api/players", `{"name":"New","phone":"5555550000","rank":5}`, 403},
		{"PUT", "/api/players/1", `{"name":"Changed","phone":"5555550000","rank":5}`, 403},
		{"DELETE", "/api/players/1", "", 403},
		{"POST", "/api/teams", guestInput, 200},
	} {
		asPlayer := request(tc.method, tc.path, "deni", playerPassword, "", tc.body, tc.status, false)
		inPreview := request(tc.method, tc.path, "organizer", organizerPassword, "1", tc.body, tc.status, tc.path == "/api/team-pool")
		if asPlayer != inPreview {
			t.Errorf("%s %s: organizer preview differs from Deni:\npreview: %s\nDeni: %s", tc.method, tc.path, inPreview, asPlayer)
		}
		for _, private := range []string{`"rank"`, `"phone"`, `"total"`, `"canManageRoster":true`} {
			if strings.Contains(inPreview, private) {
				t.Errorf("%s %s: preview exposed %s: %s", tc.method, tc.path, private, inPreview)
			}
		}
	}
	request("GET", "/api/team-pool", "deni", playerPassword, "1", "", 200, false)
	request("GET", "/api/players", "deni", playerPassword, "0", "", 403, false)

	// Without the header (another tab or after exiting), organizer privileges are unchanged.
	if got := request("GET", "/api/team-pool", "organizer", organizerPassword, "", "", 200, true); got != organizerPool {
		t.Errorf("organizer pool after exiting differs: %s", got)
	}
	if got := request("GET", "/api/players", "organizer", organizerPassword, "", "", 200, false); got != organizerRoster {
		t.Errorf("organizer roster after exiting differs: %s", got)
	}
}
