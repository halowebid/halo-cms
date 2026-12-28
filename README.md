# halo-cms

A self-hosted Laravel for Go application with a public welcome page, an account
page, and optional sign-in through Yopem Accounts.

![halo-cms preview](./preview.png)

## Features

### Public and private pages

Serve the welcome page as HTML. When sign-in is required, the browser
renders the account page after Laravel checks access.

## Tech Stack

- **Backend**: Laravel for Go 0.7
- **Frontend**: Inertia.js v3, React, and TypeScript
- **UI**: Yopem UI and StyleX
- **Database**: PostgreSQL
- **Authentication**: Optional Yopem Accounts sign-in via OIDC
- **Build tools**: Go, Vite Plus, and pnpm

## Prerequisites

### For Local Development

- Git and Go 1.27 (see `go.mod`)
- [Vite Plus](https://viteplus.dev/) and the Node.js and pnpm versions in `package.json`
- A dedicated PostgreSQL database

### For Docker Setup

- Docker Engine with Docker Compose

## Installation

### Local Development Setup

```sh
git clone https://github.com/yopem/halo-cms.git
cd halo-cms
```

Use Go 1.27, Node.js and pnpm from `package.json`, Vite Plus, and a local
PostgreSQL database. Start with a fresh database. The Go app uses Nano IDs
for user records.

1. Copy `.env.example` to `.env`. Set `DATABASE_URL` to your local database.
2. Run `vp install --frozen-lockfile` and `pnpm exec lefthook install`.
3. Run `go run . key:generate` to set a local app key.
4. Run `go run . migrate` against the local database.
5. Run `vp run dev`. Open <http://localhost:8000>. To use a different
   port, set `APP_PORT` in `.env`.

### Docker Setup

Use a separate `.env` with `APP_ENV=local`, a new `APP_KEY`, and a unique
`POSTGRES_PASSWORD` from `openssl rand -hex 32`. Compose sets `DATABASE_URL`
for its own database. Check the project and database before migration.

```sh
docker compose build app
docker compose up -d --wait db
docker compose run --rm --no-deps app migrate
docker compose up -d --wait app
```

Open `APP_URL`. Only the HTTP port binds to host loopback. Check `/up`
for liveness and `/ready` for database access. Run `docker compose down` to
stop the services and keep the database volume.

If you reuse an existing Compose database volume, keep its original
PostgreSQL user and database settings until you migrate the data. Changing
these settings does not rename a user or database in an existing volume.

## Environment Variables

Use `.env.example` as a template. Keep `.env` out of Git. Set `APP_URL`
to the browser origin, generate `APP_KEY` once, and check `DATABASE_URL`
before you run migrations.

### Sign in with Accounts

`AUTH_MODE=off` does not require sign-in. Use this mode only on a trusted
network.

To require sign-in for the account page, set `AUTH_MODE=true` and configure
`OIDC_CLIENTS_CLIENT_ID` and
`OIDC_CLIENTS_CLIENT_SECRET` in the server environment. The
Accounts registration must allow the exact value of
`OIDC_REDIRECT_URI`, such as `http://localhost:8000/auth/callback`.
Do not commit client credentials.

### Analytics

Analytics is off by default. Set `PUBLIC_ANALYTICS_ENABLED=true` and set
`PUBLIC_ANALYTICS_PRIVACY_URL` to an HTTPS privacy notice for both the asset
build and the server. For Google Analytics 4, set `PUBLIC_GA_MEASUREMENT_ID`
and the server-only `GA_MEASUREMENT_PROTOCOL_SECRET`. For Umami Cloud, set
`PUBLIC_UMAMI_WEBSITE_ID` and
`PUBLIC_UMAMI_SCRIPT_URL=https://cloud.umami.is/script.js`. Rebuild assets
with `vp run build:ssr` after public settings change. Other Umami origins are
not supported.

Visitors can accept, reject, or withdraw consent. The app sends only the welcome
page view to its own server, which relays it to configured providers. The
browser does not send page URLs, query strings, or referrers. The server
uses a session-scoped identifier for Google Analytics. Configure provider
privacy settings and disclose this processing in the privacy notice.

## Usage

Open `/` to check the welcome page. Visit `/account` to check access with
your current `AUTH_MODE` setting.

### Run the browser smoke test

Run `pnpm exec playwright install --only-shell chromium` once. Build and
serve the app under test on a local HTTP port with `AUTH_MODE=off`. Run:

```sh
node tests/browser-smoke.ts http://127.0.0.1:8000 /tmp/halo-cms-browser-smoke.zip
```

The test checks the app name and guest menu. It opens two versions of the
worker in a fresh browser, then checks update dismissal, update acceptance,
and the offline fallback. It does not change the app's files. Open the saved
trace with
`pnpm exec playwright show-trace /tmp/halo-cms-browser-smoke.zip`.

## Available Commands

| Command | Purpose |
| --- | --- |
| `vp run dev` | Start local development servers. |
| `vp run build:ssr` | Build browser and server assets. |
| `vp run ssr` | Start the internal rendering server. |
| `vp run check` | Check formatting and lint rules. |
| `vp run types:check` | Check TypeScript types. |

### Production assets

Run `vp run build:ssr` to build the browser and SSR assets. Run `vp run ssr`
alongside Laravel on the same host. The SSR listener binds to loopback. Do not
publish its port. Use the Laravel origin for the site and its assets.

Set `APP_URL` to the public HTTPS URL, set `APP_DEBUG=false`, and use
`AUTH_MODE=true` if the site requires sign-in. Set rate limits at the edge.
If you use a reverse proxy, pass the client IP and trust only the proxy
addresses in `bootstrap/app.go`. If you run more than one instance, use a shared
cache for the application rate limits. Enable HSTS with `includeSubDomains`
at the edge only after you verify HTTPS on the host and its subdomains.

### Checks

Run `vp run check`, `vp run types:check`, and
`pnpm exec react-doctor . --scope full --verbose`. Check formatting with
`git ls-files -z "*.go" | xargs -0 gofmt -l` (expect no output), then run
`go vet -mod=readonly ./...` and focused `go test` commands. For example,
`go test -mod=readonly ./tests/feature -run TestVersionAPI`.

Git hooks check staged files for commits and committed files for pushes to
`origin`. Use a disposable test database for tests that require PostgreSQL.

## License

[GNU Affero General Public License v3.0 or later](LICENSE)
(`AGPL-3.0-or-later`).
