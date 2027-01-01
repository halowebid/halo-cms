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
git clone https://github.com/halowebid/halo-cms.git
cd halo-cms
```

Use Go 1.27, Node.js and pnpm from `package.json`, and Vite Plus. The
default database is PostgreSQL. The app also supports MySQL and SQLite.

1. Copy `.env.example` to `.env`. Set `DATABASE_URL`. For direct local
   setup, set `APP_ENV=local` and use a loopback `APP_URL` that matches the
   browser origin. No token is necessary. For remote, proxy, or production
   setup, set `SETUP_TOKEN` to the output of `openssl rand -hex 32`.
   Do not expose the local server through a proxy.
2. Run `vp install --frozen-lockfile` and `pnpm exec lefthook install`.
3. Run `go run . key:generate` to set a local app key.
4. Run `vp run dev`. Open <http://localhost:8000/setup>. To use a different
   port, set `APP_PORT` in `.env`.

### Docker Setup

Use a separate `.env` with `APP_ENV=local`, a new `APP_KEY`, and a unique
`POSTGRES_PASSWORD` from `openssl rand -hex 32`. Compose sets `DATABASE_URL`
for its own database. Check the project and database before migration.

```sh
docker compose build app
docker compose up -d --wait db
docker compose up -d --wait app
```

Set `SETUP_TOKEN` before starting Compose. Open `/setup` on `APP_URL`.
Only the HTTP port binds to host loopback. Check `/up`
for liveness and `/ready` for database access. Run `docker compose down` to
stop the services and keep the database volume.

If you reuse an existing Compose database volume, keep its original
PostgreSQL user and database settings until you migrate the data. Changing
these settings does not rename a user or database in an existing volume.

## Environment Variables

Use `.env.example` as a template. Keep `.env` out of Git. Set `APP_URL`
to the browser origin, generate `APP_KEY` once, and check `DATABASE_URL`
before you run migrations.

### Database and first install

Set `DATABASE_URL` before you start Laravel:

| Database | Example URL |
| --- | --- |
| PostgreSQL (default) | `postgres://postgres@127.0.0.1/laravel` |
| MySQL | `mysql://cms@127.0.0.1/halo_cms` |
| SQLite | `sqlite:storage/database.sqlite` |

Create the PostgreSQL or MySQL database first. For SQLite, keep the database
file in a writable, durable directory. Setup does not create a PostgreSQL or
MySQL database or change its credentials. The database user must be able to
create tables.

Open `/setup` at the configured `APP_URL`. If prompted, enter `SETUP_TOKEN` to prepare
the database. The wizard runs only pending migrations and will not prepare
an unrecognized database with existing tables. Set the site name, language,
and time zone. The public URL comes from `APP_URL` and is read-only. Enter
the token again if prompted and choose authentication. `AUTH_MODE` selects the initial
option. After setup, changing `AUTH_MODE` does not change the installed mode.
Open `/dashboard` for the overview. The first administrator can change the
site name, language, and time zone in Settings. Change `APP_URL` on the server
to change the public URL.

- **Laravel login:** The first administrator can create, edit, deactivate,
  and reactivate users. Give initial passwords to users through a secure
  channel. Existing users without a CMS access grant remain unchanged.
- **Accounts OIDC:** A person signs in to request access, then gives the
  request reference to the first administrator. The administrator confirms
  the reference before granting access. The person signs in again to enter
  the CMS. The administrator can revoke access from Users.
- **Authentication off:** Settings and Users do not allow changes. Users
  does not show account records.

Members can open Overview and their own Account page. Only the first
administrator can manage Settings and Users. There is no public registration.

| Mode | Behavior |
| --- | --- |
| `on`, `default`, or unset | Use Laravel email and password login. Setup creates one admin. |
| `oidc` | Use Accounts SSO. Only the identity verified during setup can sign in. |
| `off` or `false` | Allow access without sign-in. Use only on a trusted network. |

For Accounts, set `OIDC_CLIENTS_CLIENT_ID` and `OIDC_CLIENTS_CLIENT_SECRET`.
Register the exact `OIDC_REDIRECT_URI`, for example
`https://cms.example/auth/callback`. Use HTTPS outside local development.
Remove `SETUP_TOKEN` from the server environment after setup. Setup cannot
run again while the installation record exists.

### Upgrade an existing install

**Data loss:** Migration `2026_12_16_000000_drop_legacy_taxonomies` permanently
removes legacy taxonomies, terms, and entry assignments. It does not convert
these records. Confirm the target database and verify a backup before you
apply migrations. Category and tag post types and their relations stay intact.
Use collection post types and relation fields for new categories and tags.

Back up the database and set a new `SETUP_TOKEN` before updating an older
installation without an installation record. Open `/setup`, confirm the
backup, and apply the pending migrations. The CMS stays locked until you
complete setup. Existing users and entries stay intact. Operators can
also apply reviewed migrations with `go run . migrate`.
For Laravel login, use an email not already in `users`. To keep Accounts,
select OIDC and sign in with the intended admin identity. Legacy
`AUTH_MODE=true` selects OIDC in the wizard; use `oidc` in new configuration.
Previous sessions do not grant access to the upgraded CMS. If the database
already has an installation record, apply pending migrations with
`go run . migrate`. The wizard does not reopen or change existing access.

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
the auth mode you selected during setup.

### Save email fields

The browser checks email syntax when you submit the editor form. It can
block an incomplete address such as `unfinished` before the request starts.
The delivery API accepts incomplete addresses with `?status=draft` on types
that support drafts. Required fields, length limits, configured patterns and
uniqueness still apply. The server checks email syntax at publication and
on every save for types without drafts.

### Save password fields

Use Password for a top-level, non-translated field. This field does not
create a login. Enter up to 72 bytes and save the form manually. Autosave
does not save passwords. Leave the input blank to keep the current password.

A save replaces the document password immediately, even on a draft. The
CMS stores only a hash, separately from revisions. Publishing and restoring
revisions do not change the password. Content bundles omit password hashes.
Use a database backup for recovery. A content bundle cannot restore a
document with a required password field.

### Run the browser smoke test

Run `pnpm exec playwright install --only-shell chromium` once. Build and
serve the app under test on a local HTTP port. Complete setup with auth off. Run:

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

### Rebuild delivery projections

After a restore, verify the target database and object files. Keep writes
paused. Apply pending migrations, then run `go run . projections:rebuild`.
This command replaces derived data for active schemas. It does not change
content revisions or publish drafts. Compare public results for each locale
and check file access before you enable writes.

During a schema change, activation prepares the candidate in batches. If
activation stops, retry the same candidate to resume. The previous schema
stays active until the final check succeeds.

### Create a migration converter

Run these commands from the repository root. Use a new plugin ID. The tool
creates a directory with the same name and does not replace existing files.

```sh
go run ./tools/converter -id example-text -language ts
pnpm exec tsc --ignoreConfig --strict --target ES2022 --module NodeNext example-text/converter.mts
```

For JavaScript, use `-language js` and omit the compile step. Both options
use `plugin.json`, `fixture.json`, and the `convert` export in `converter.mjs`.
The example trims `input.text` and reports missing or blank text. Run
`go test -mod=readonly ./tools/converter -run '^TestConverterCLI$'` to check
both examples in the plugin worker. This does not install a plugin or start
an import.

### Check a plugin before deployment

```sh
go run ./tools/check-plugin ./example-text
```

Use a directory with `plugin.json` and `package.json`. Lexical version ranges must match
the host exactly. The check compares server exports with route
and document action handlers. Bundle external server imports first. The check
reads module exports without running plugin code. It does not check function
signatures or replace manifest validation. A failure returns exit code 1 and
JSON diagnostics with the file, contribution, cause, and repair.

### Upgrade a reviewed plugin

Pass the reviewed local directory to `plugins.Register`. A dashboard manifest
alone cannot replace an installed plugin. If the catalog is offline, keep the
installed files in place. The application does not fetch another version.

For an installed node, include `node-fixtures.json` in the reviewed directory.
Use saved inputs and expected outputs from the previous release. Include each
installed node type and schema version. For example:

```json
[
  {
    "input": { "type": "cards:listing", "schemaVersion": 1, "id": "villa" },
    "output": { "propertyId": "villa" }
  }
]
```

Registration runs each named `historicalReader` in the candidate server entry.
It expects `{ok: true, output: ...}` with the exact fixture output. Use only
trusted code: the worker receives no grants, but it is not an OS sandbox.
Use at most 64 fixtures and 512 KiB in total. A failed check keeps the installed
version. Review `nodeFixtures` and `pendingCapabilities` separately. A successful
check does not approve new permissions.

### Production assets

Run `vp run build:ssr` to build the browser and SSR assets. Run `vp run ssr`
alongside Laravel on the same host. The SSR listener binds to loopback. Do not
publish its port. Use the Laravel origin for the site and its assets.

Set `APP_URL` to the public HTTPS URL and set `APP_DEBUG=false`. Set rate limits at the edge.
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

[MIT License](LICENSE).
