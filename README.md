# Sunnyvale Tuesday Basketball

A small Laravel Go web app for managing a pickup basketball roster and building balanced pickup matchups. The frontend is embedded in the Go binary; no npm install or frontend build is needed.

## Interactive code tutorial

Open [`docs/tutorial/index.html`](docs/tutorial/index.html) in a browser from your local checkout. The standalone tutorial walks through a practice lineup, traces the request through the Laravel Go SDK, and explains how to deploy this repository to Laravel Cloud.

## Run locally

```sh
go run .
```

Open `http://localhost:8000`. The roster is saved to `basketball.db` by default. Set `SQLITE_PATH` to use another file, or `PORT` to switch ports. Keep the local app behind a private proxy or set `APP_PASSWORD` before exposing it. Phone numbers are visible to users who can access the roster.

## Build a lineup

1. Add roster players with a name, phone number, and a power ranking from 1 (lowest) to 10 (strongest). Choose an arcade portrait when adding or editing a player, or leave it on **Automatic** for a consistent default.
2. Pick attendees and add any one-time guests. Guests are not added to the roster.
3. Generate the lineup. At least four players are required. The app makes the largest even matchup up to 5x5: 2x2 and 3x3 use half court; 4x4 and 5x5 use full court. Up to 20 players and guests can attend. After the starters, each complete group of five gets a place in the queue and a power total; any leftovers are on the bench. Queue order follows roster selection order, then guests in add order.
4. Swap players between teams or with the bench to make adjustments. Power totals update after each swap. Lineups live in the current page and aren't saved to the database.

The app finds the smallest possible power gap for the initial starters, using exact rankings for organizers. Roster portraits stay the same across reloads and lineups and follow players when they swap.

Organizers can use **View as player** to preview the restricted team-builder view in the current tab, then choose **Back to organizer view** to return. Switching modes clears the current draft and does not change the signed-in account.

Portrait sprites: NBA Jam (SNES), from the supplied sprite sheet ripped by MATRESS87.

To enable a separate team-builder login, set `TEAM_BUILDER_PASSWORD` in the environment. Its username defaults to `deni` and can be overridden with `TEAM_BUILDER_USER`. This login can see names and portraits, but never receives individual rankings, exact totals, or phone numbers. The server balances using broad skill bands and a default weight for guests, and shows squad-level descriptions instead of scores. After a manual swap, affected squads say **Adjusted lineup**. This login cannot manage the roster. Use a unique password and never commit it to Git.

## Run a game

Open **Game timer** and tap **Start** for a 10-minute countdown. Use **Pause** and **Resume** for stoppages. The clock beeps with 4, 2, and 1 minute left and plays a longer buzzer at zero. Use **Test beep** to check your volume before tip-off and keep the page open and the screen awake.

Tap **Show scoreboard** to give either team **+2** or **+3** points. You can undo the last basket or reset both scores without changing the clock. The timer and scores stay in place when you switch between the app’s tabs, but don’t survive a page reload.

## Deploy to Laravel Cloud

Use Cloud's Go runtime. The app uses the official `go.laravel.com` framework for bootstrapping, HTTP routing, middleware, and database connections. See the [official Laravel Go deployment guide](https://laravel.com/cloud/docs/deploy-guides/laravel-go).

1. Import the GitHub repository and select the **Go** runtime. Use the repository root as the entrypoint.
2. Attach **Serverless Postgres** to the environment. Cloud injects `DATABASE_URL`, and the app creates the roster table on startup. The Cloud database starts empty; local SQLite data is not automatically copied.
3. Add `APP_ENV=production` and a strong, unique `APP_PASSWORD` of at least 16 characters as environment secrets. The default login name is `organizer`; set `APP_USER` to change it. Production refuses to start without both PostgreSQL and a password.
4. Set `SERVER_HOST=::` so Cloud's IPv6 probes can reach the server. Leave `SERVER_PORT` unset and let Cloud supply `PORT`. Set the startup and readiness health-check path to `/healthz`.
5. Use build command `CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o app .` and start command `./app`. Remove any prefilled npm steps or `./app migrate --force` deploy command; the assets are embedded and the schema is initialized on startup.
6. Deploy, open the HTTPS application URL, and confirm that it prompts for the organizer login.

## Tests

```sh
go test ./...
```

To run the same API tests against PostgreSQL, set `TEST_DATABASE_URL` to a disposable test database and rerun with `go test -count=1 ./...`.

## Update database queries

Roster queries live in `sql/sqlite` and `sql/postgres`. After editing them, run `go generate ./...` with sqlc v1.31.1 on your `PATH` and commit the generated Go files under `internal/`. Builds and deployments use the checked-in code and don't need sqlc installed. Laravel Go still owns database connections and runs the startup schema setup.
