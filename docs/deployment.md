# Deployment guide (Evolution Phase 8, slice B)

Target assumed (the default chosen for this project): **one Linux VM running Docker Compose**, with Caddy in front for
TLS. Nothing here has been run on a real server yet. The table says exactly what has and has not been checked.

| Item | Status |
|---|---|
| `infra/docker-compose.prod.yml` parses (`docker compose config`) | verified |
| API image builds (`services/api/Dockerfile`, non-root, distroless) | **not rebuilt in this slice**; `go build` of the same code passes |
| Caddy, TLS issuance, the Caddyfile, `https://` end to end | **not run** (needs a host name and downloading the Caddy image) |
| Reverse-proxy client-IP handling (`TRUSTED_PROXY_CIDRS`) | unit tested; **not tested behind a real proxy** |
| Production refusal of placeholder secrets | unit tested |
| Backup and restore drill | **run** against the development and test databases; the CI step is written but has not run on GitHub yet (see below) |
| Migration round trip, route inventory | automated tests, run on every `scripts/verify.sh` |

## Layout

```
internet ──443──▶ Caddy ──┬─ /api/*  ─▶ api:8080 ──▶ db (PostgreSQL 16 + pgvector, no published port)
                          └─ /*      ─▶ static files from apps/web/dist
code-runner: a separate host, reached over https by the API (never in this compose file)
```

The code-runner starts containers for untrusted code, which needs a Docker daemon (root-equivalent). Keep it off the
machine that holds the database. It is optional: without `RUNNER_URL` the Coding Arena refuses to run code.

## First deployment

1. Install Docker Engine and the compose plugin. Open ports 80 and 443 only.
2. `cp infra/prod.env.example infra/prod.env` and fill it in. Generate secrets with `openssl rand -base64 48`. The API
   **refuses to start** in production if `JWT_SECRET` or `RUNNER_TOKEN` is a placeholder (contains words such as
   `replace`, `example`, `password`) or has fewer than 16 distinct characters. That is a guard against copied example
   values, not proof of randomness.
3. `npm ci && npm run web:build` (the web app is static files in `apps/web/dist`).
4. Migrate, then start:
   ```
   docker compose -f infra/docker-compose.prod.yml --env-file infra/prod.env run --rm migrate
   docker compose -f infra/docker-compose.prod.yml --env-file infra/prod.env up -d
   ```
   Migrations are a separate, deliberate step (`API_AUTO_MIGRATE=false`). Before a release that adds a migration, take a
   backup first.
5. Check `https://<SITE_ADDRESS>/api/v1/health`.

## Why `TRUSTED_PROXY_CIDRS` matters

Behind Caddy every request reaches the API from the proxy's address. The rate limiters key on the client address, so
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
- Docker images pulled for this run (golang:1.27-alpine, distroless static, caddy:2) remain in the local image cache.
