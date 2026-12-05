# Tuesday Basketball

A small Laravel Go web app for managing a pickup basketball roster and building balanced five-person teams. The frontend is embedded in the Go binary; no npm install or frontend build is needed.

## Run locally

```sh
go run .
```

Open `http://localhost:8000`. The roster is saved to `basketball.db` by default. Set `SQLITE_PATH` to use another file, or `PORT` to switch ports. Keep the local app behind a private proxy or set `APP_PASSWORD` before exposing it. Phone numbers are visible to users who can access the roster.

## Build a lineup

1. Add roster players with a name, phone number, and a power ranking from 1 (lowest) to 10 (strongest).
2. Pick attendees and add any one-time guests. Guests are not added to the roster.
3. Generate the lineup. The app makes as many complete five-person teams as possible. Overflow starts on the bench (roster players in selection order, then guests in add order). For 12 attendees the result is two teams of five and two on the bench.
4. Swap players between teams or with the bench to make adjustments. Power totals update after each swap. Lineups live in the current page and aren't saved to the database.

For two teams, the app finds the smallest possible power gap for the ten initial starters. With more teams it uses a greedy assignment followed by improving swaps.

To enable a separate team-builder login, set `TEAM_BUILDER_PASSWORD` in the environment. Its username defaults to `deni` and can be overridden with `TEAM_BUILDER_USER`. This login can see player names and rankings and generate teams. It cannot see phone numbers or manage the roster. Use a unique password and never commit it to Git.

## Deploy to Laravel Cloud

Use Cloud's Go runtime. The app uses the official `go.laravel.com` framework for bootstrapping, HTTP routing, middleware, and database connections. See the [official Go deployment guide](https://laravel.com/cloud/docs/deploy-guides/go).

1. Import the GitHub repository and select the **Go** runtime. Use the repository root as the entrypoint.
2. Attach **Serverless Postgres** to the environment. Cloud injects `DATABASE_URL`, and the app creates the roster table on startup. The Cloud database starts empty; local SQLite data is not automatically copied.
3. Add `APP_ENV=production` and a strong, unique `APP_PASSWORD` of at least 16 characters as environment secrets. The default login name is `organizer`; set `APP_USER` to change it. Production refuses to start without both PostgreSQL and a password.
4. Use build command `CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o app .` and start command `./app`. Leave `PORT` to Cloud. Set the startup and readiness health-check path to `/healthz`.
5. Deploy, open the HTTPS application URL, and confirm that it prompts for the organizer login.

## Tests

```sh
go test ./...
```

To run the same API tests against PostgreSQL, set `TEST_DATABASE_URL` to a disposable test database and rerun with `go test -count=1 ./...`.
