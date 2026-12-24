# Deployment guide (Evolution Phase 8, slice B)

Target assumed (the default chosen for this project): **one Linux VM running Docker Compose**, behind **Coolify's proxy** (Traefik)
for TLS (Caddy was removed). Nothing here has been run on a real server yet. The table says exactly what has and has not been checked.

| Item | Status |
|---|---|
| `infra/docker-compose.prod.yml` parses (`docker compose config`) | verified |
| API image builds (`services/api/Dockerfile`, non-root, distroless) | **not rebuilt in this slice**; `go build` of the same code passes |
| `web` image build (`apps/web/Dockerfile`) and `nginx -t` | **run locally** (Docker, 2026-12-24) |
| nginx behaviour with a stub API on a private network: `/api/` proxied with the path unchanged, SPA fallback, security headers, immutable asset caching, read-only container with all capabilities dropped, 502 while the API is down and 200 again after it is recreated | **run locally** |
| Coolify proxy, TLS issuance, `https://` end to end, real API behind nginx, assistant streaming and the room WebSocket through nginx, `X-Forwarded-For` as Coolify's proxy sends it | **not run** (needs a host and a domain). The earlier Caddy run (below) no longer applies to this layout |
| Reverse-proxy client-IP handling (`TRUSTED_PROXY_CIDRS`) | unit tested; **not tested behind a real proxy** |
| Production refusal of placeholder secrets | unit tested |
| Backup and restore drill | **run** against the development and test databases; the CI step is written but has not run on GitHub yet (see below) |
| Migration round trip, route inventory | automated tests, run on every `scripts/verify.sh` |

## Layout

```
internet ──443──▶ Coolify proxy (Traefik, TLS) ──▶ web:8080 (nginx) ──┬─ /api/*  ─▶ api:8080 ──▶ db (PostgreSQL 16 + pgvector, no published port)
                                                                      └─ /*      ─▶ static files built into the web image
code-runner: a separate host, reached over https by the API (never in this compose file)
```

The code-runner starts containers for untrusted code, which needs a Docker daemon (root-equivalent). Keep it off the
machine that holds the database. It is optional: without `RUNNER_URL` the Coding Arena refuses to run code.

## First deployment with Coolify

1. A Linux server with Coolify installed (follow Coolify's own install docs) and a domain whose DNS A record points at it.
2. In Coolify: New Resource, Public/Private repository, `pantagrima300-spec/CAMPUSOS`, branch `main`, build pack
   **Docker Compose**, compose file `/infra/docker-compose.prod.yml`.
3. Domains: on the **web** service set `https://<your host>:8080` (the `:8080` tells Coolify which container port to
   route to). Leave `api` and `db` without a domain: they must stay private.
4. Environment variables (Coolify's panel; never in the repository, never in chat). Generate secrets with
   `openssl rand -base64 48`:
   `SITE_ADDRESS` (the host name only, no `https://`), `POSTGRES_PASSWORD`, `JWT_SECRET`, `AUDIT_RETENTION_DAYS`,
   `API_AUTO_MIGRATE=true` for the first deploy and for releases with migrations (one instance only), optional
   `AI_API_KEY`, `RUNNER_URL`, `RUNNER_TOKEN`. The API **refuses to start** in production if `JWT_SECRET` or
   `RUNNER_TOKEN` is a placeholder (words such as `replace`, `example`, `password`) or has fewer than 16 distinct
   characters. That guards against copied examples, not against weak randomness.
5. Deploy. Check `https://<host>/api/v1/health` (should report `database: ok`), then sign up in the browser.
6. Take a backup before any release that adds a migration (see below). Run it with the db container name that
   `docker ps` shows on the server.

Without Coolify the same compose file builds and runs, but publishes no port, so you would need your own TLS proxy
in front of the `web` service.

The `web` container is an nginx image built from `apps/web/Dockerfile` (context: repository root). `infra/nginx.conf`
serves the static app (a template: `PORT`, `DNS_RESOLVER` and `API_UPSTREAM` come from the environment, with Compose defaults set in the Dockerfile), proxies `/api/` to `api:8080` with buffering off (assistant streaming) and WebSocket upgrade,
trusts `X-Forwarded-For` only from private addresses (Coolify's proxy) and **overwrites** it for the API with the real
client address. Because nginx trusts private addresses, the real client address is only as trustworthy as Coolify's proxy: it must replace (not forward) a client-sent `X-Forwarded-For`, which Traefik does by default unless trusted forwarded-header ranges are configured (for example behind Cloudflare). Check this on the real host. The `Server: nginx` header is still sent (version hidden). Its security headers are the ones the Caddyfile used to send.

## Render (free-plan test deployment, `render.yaml`)

Deployed on 2026-12-24 from `render.yaml` as a Blueprint: free Postgres 16 (`campusos-db`), the API as a free web service
(`campusos-api`) and the nginx web image (`campusos-web`), all in Singapore. **What was verified on that deployment:** the
27 migrations (including the pgvector one) apply on Render's Postgres; `/api/v1/health` through the web service reports
`database: ok`; the login page loads over https with the security headers; the browser console showed one real CSP defect
(`font-src`), fixed afterwards.

Limits of this setup, all Render's free-plan rules: free web services sleep after 15 minutes idle (about a minute to wake);
free Postgres **expires 30 days after creation** (this one: 2027-01-23) and is 1 GB; free instance hours are shared with the
other services in the workspace (750 per month); a free web service **cannot receive private-network traffic**, so nginx
reaches the API by its public https address and the API is also reachable directly at its onrender.com address.

**Rate limiting is shared on this setup.** Requests reach the API from the web service's one outbound address, so every
student counts against the same per-address limits (login: 0.5 per second, burst 10). Fine for a demo with a few people; for a
class, use paid plans with the API as a private service (`type: pserv`, `API_HOSTPORT`) so the API sees real client
addresses. Not verified: the room WebSocket and assistant streaming through Render's edge, sign-up and sign-in on this
deployment, and the `TRUSTED_PROXY_CIDRS` value for Render's network.

## Railway (three services from this repository)

Railway cannot build this repository as one app (it tried Railpack on the repository root and failed, which is expected
for a monorepo). Create **three services in one project**, each with its own build:

| Service | Source | Settings |
|---|---|---|
| `db` | Docker image `pgvector/pgvector:pg16` | add a **volume** mounted at `/var/lib/postgresql/data`; variables `POSTGRES_USER=campusos`, `POSTGRES_DB=campusos`, `POSTGRES_PASSWORD=<random>`, `PGDATA=/var/lib/postgresql/data/pgdata` |
| `api` | this GitHub repo, **Root Directory `/services/api`** (Railway then uses its `Dockerfile`) | variables below |
| `web` | this GitHub repo, **Root Directory `/`**, variable `RAILWAY_DOCKERFILE_PATH=apps/web/Dockerfile` | variables below; give it the public domain |

`api` variables: `CAMPUSOS_ENV=production`, `DATABASE_URL=postgres://campusos:<POSTGRES_PASSWORD>@db.railway.internal:5432/campusos?sslmode=disable`,
`JWT_SECRET=<random, 48+ bytes>`, `API_HTTP_ADDR=:8080`, `API_AUTO_MIGRATE=true`, `CORS_ALLOWED_ORIGINS=https://<the web service's public host>`,
`AUDIT_RETENTION_DAYS=365`, and `TRUSTED_PROXY_CIDRS` (see the warning). No public domain for `api` or `db`.

`web` variables: `API_UPSTREAM=http://api.railway.internal:8080` and `DNS_RESOLVER=[fd12::10] valid=5s ipv6=on`
(Railway's private DNS; the value comes from Railway forum posts, not from its documentation, so check it against the
current private-networking docs if the site returns 502). Leave `PORT` to Railway: nginx listens on it.

**Warning, rate limiting:** the API must trust the address nginx connects from, or every student shares one rate-limit
bucket. On Railway that private address range is not something I have verified. After the first deploy, log in from two
different networks and confirm the API sees different client addresses (or set `TRUSTED_PROXY_CIDRS` to Railway's private range, never to
`0.0.0.0/0`, which the API refuses).

Not verified: all of the Railway wiring above (no Railway deployment has run yet), the pgvector image on Railway's volumes,
and how much usage the three services consume against the trial credit.

## Why `TRUSTED_PROXY_CIDRS` matters

Behind the web container every request reaches the API from that container's address. The rate limiters key on the client address, so
without this setting **all students would share one bucket**, and the login limit (0.5 per second, burst 10) would lock
everyone out together. The compose file gives the internal network a fixed subnet and tells the API to trust it. The API
reads `X-Forwarded-For` from the right, skipping trusted addresses, and ignores the header entirely from any other peer,
so a client cannot pick its own bucket. If you use a different proxy or network, set the variable to *its* network, and
never to `0.0.0.0/0` (the API refuses that).

## Backups and restore

- `scripts/backup.sh` writes a compressed `pg_dump` (custom format) to `BACKUP_DIR`. With Compose:
  `DB_CONTAINER=campusos-db-1 PGPASSWORD=... scripts/backup.sh` (use the container name `docker ps` shows).
- `scripts/restore-drill.sh [file]` restores a dump (or a fresh one) into a throw-away database, compares the **row
  count of every table and the applied migration versions** with the source, and drops the scratch database. It exits
  non-zero on any difference and when fewer than 20 tables come back. CI is configured to run it on every push (not yet seen running).
- Measured here: the development database restores to 63 tables / 10,404 rows and the test database to 64 tables /
  13,052 rows, each identical to its source. I also changed one row after taking a dump and confirmed the drill failed.
- A dump contains every student's data. Encrypt it, restrict access, and keep it off the repository (`backups/` and
  `*.dump` are git-ignored). **A deletion request is not applied to existing backups**; they age out when you rotate
  them. Choose a rotation period (for example 30 days) and state it in your privacy notice.
- Not covered: off-site copies, encryption tooling, scheduling (use cron or a systemd timer around `backup.sh`),
  point-in-time recovery (needs WAL archiving) and a restore into a fresh server rather than a second database. Run the
  drill on the real host after the first deployment, and again after any PostgreSQL upgrade.

## Rolling back

`services/api/migrations/down/` holds manual rollbacks for 0012 onward (0001 to 0011 are forward-only). They restore the
**structure**, not the data of dropped columns or tables. `TestMigrationRoundTrip` proves that applying every rollback
returns the schema to what 0001 to 0011 produce and that re-applying everything gives back the original schema. Roll
back the API image first, then the database, and only after taking a backup.

## Monitoring (not built)

There is a liveness probe (`/healthz`), a readiness probe (`/readyz`) and structured JSON logs with request ids.
There are no metrics, alerts or dashboards. At minimum, watch the health endpoint from outside, disk space on the
database volume, and the daily `retention purge` log line.

## Known gaps

No staging environment, no zero-downtime deploys (restart takes seconds), a single database instance, no secret manager
integration (secrets live in `infra/prod.env` on the host, file mode 600), no automated image or dependency scanning
(not permitted yet), and the web app's CSP in the Caddyfile has not been tried against a real browser session.

## PDF worker
The API image now also contains `/pdfworker` and sets `PDF_WORKER_PATH=/pdfworker`. When running the API outside Docker, build it (`go build -o pdfworker ./cmd/pdfworker` in `services/api`) and set `PDF_WORKER_PATH`; otherwise parsing runs inside the API process and production logs a warning. The compose file caps the API container at 3 GiB memory and 256 processes.

## Production stack: first real run (2026-12-24, local machine)
**Historical (Caddy layout, now replaced by Coolify's proxy + nginx; the API, database and hardening results still apply, the proxy and TLS results do not).**

Run once on a development PC with `SITE_ADDRESS=localhost` (Caddy's internal CA), throwaway secrets, project name `campusos-prod`; torn down afterwards (volumes, secrets and backup deleted). This is a smoke test of the files in `infra/`, not a production deployment.

**Verified working**
- `docker compose build` of the API image (both `/api` and `/pdfworker`, distroless, nonroot); `run --rm migrate` applied 0001 to 0026; `up -d` started db (healthy), api and caddy.
- Through Caddy over TLS: `/api/v1/health` 200 with `database: ok`; HTTP redirects to HTTPS (308); security headers present (HSTS, CSP, nosniff, frame deny, referrer policy, no `Server`); SPA routes fall back to `index.html`; CORS grants only the configured origin and nothing to a foreign origin; unauthenticated `/me` is 401.
- Registration from a web client sets the refresh cookie `HttpOnly; Secure; SameSite=Strict`, scoped to `/api/v1/auth`, and keeps the refresh token out of the JSON body.
- Hardening as configured: API runs as `nonroot`, read-only root filesystem, all capabilities dropped, `no-new-privileges`, 3 GiB memory and 256-process limits; the database publishes no port; only Caddy publishes 80/443.
- PDF handling inside that locked-down container with `PDF_WORKER_PATH=/pdfworker`: a normal PDF is accepted (201), a 150 KiB decompression bomb is refused in 0.14 s (422), a corrupt PDF is refused (422). The API starts only if the worker path is a real file, so the worker path is valid; I could not observe the worker process itself (distroless has no shell).
- Spoofed `X-Forwarded-For` values did not buy fresh login rate-limit buckets (40 of 45 requests still limited versus 31 of 45 without spoofing). Caddy's address (172.28.0.4) is inside `TRUSTED_PROXY_CIDRS` (172.28.0.0/24).
- `docker restart` of the API: recovers, data intact. `scripts/backup.sh` and `scripts/restore-drill.sh` against the production database: restore identical to source (66 tables, migrations 0001 to 0026).

**Defect found and fixed:** `index.html` contained an inline theme script, which Caddy's CSP (`default-src 'self'`) blocks in a browser (dark-mode users would see a flash of the wrong theme, plus a console violation). The script is now `apps/web/public/theme-init.js`; `src/test/csp.test.ts` fails if an inline script returns. Found by static inspection, not in a browser (see below).

**Not verified**
- **No browser ran the app under the production CSP.** The in-app browser rejected Caddy's local certificate and I did not install a CA or bypass the check. Other CSP interactions (for example WebSocket under `connect-src 'self'`, which older Safari versions do not treat as covering `wss:`) are therefore unobserved.
- WebSocket (room chat) through Caddy; real certificate issuance (ACME) for a public name; HTTP/3; behaviour under load; the code-runner (not part of this stack by design); AI provider paths; the CI workflow (never run on GitHub).
- With a single client address the test cannot show whether the rate limiter keys on the real client or on the proxy; only that spoofing does not help and that the trusted range matches Caddy's address.
- The compose file's `name: campusos` collides with the development project of the same name on one machine (`campusos-db-1`); I ran it with `-p campusos-prod`. Use a distinct project name if both live on the same Docker host.
- Docker images pulled for this run (golang:1.27.5-alpine, distroless static, caddy:2) remain in the local image cache.
