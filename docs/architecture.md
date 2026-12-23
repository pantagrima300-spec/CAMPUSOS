# Architecture

## Principles

1. **Student-first.** The primary user and data owner is the individual student. No ERP, faculty or administrator workflows.
2. **Modular monolith first.** One Go service with module boundaries that could be extracted later. No microservices until
   there is operational evidence for them.
3. **One backend, two clients.** Web and mobile share the API, auth and Zod contracts in `packages/api-contracts`.
4. **Untrusted code never runs in the API.** Code execution is a separate service (Phase 7).
5. **Private by default.** Every user-owned row carries `user_id`; sharing is explicit.

## Components

| Component | Path | Phase 0 state |
| --- | --- | --- |
| Go API | `services/api` | Config, structured logging, middleware (request ID, recover, security headers, CORS, rate limit), `/healthz`, `/readyz`, migration runner |
| Migrations | `services/api/migrations` | `0001` extensions, `0002` universities / departments / programmes / users |
| Web | `apps/web` | Vite + React shell, live API status, honest build-status list |
| Mobile | `apps/mobile` | Expo shell, same status check and tokens |
| Contracts | `packages/api-contracts` | Health and error-envelope schemas |
| Code runner | `services/code-runner` | Placeholder only |

## API module layout

Each feature is a package under `internal/modules/<name>` that owns its handlers, service logic and SQL. Cross-module
calls go through exported interfaces, never through another module's tables. `internal/server` is the only place that
wires modules into the router.

## Request pipeline

`WithRequestID -> Recoverer -> Logger -> SecurityHeaders -> CORS -> RateLimit -> route`

The logger records method, path (no query string), status and duration only, so tokens and personal data are not logged.

## Planned runtime topology

Web and mobile call the API over HTTPS. The API talks to PostgreSQL (with pgvector). Redis (rate limits and job coordination),
S3-compatible storage (uploads) and the AI provider are added only when the phase that needs them lands. The code runner
receives jobs from a queue and returns results; it has no database credentials.

## Known Phase 0 limitations

- The rate limiter is in-process and keyed by remote address; it is not suitable behind a load balancer or multiple
  replicas. Replace with Redis and a trusted-proxy strategy before production.
- No authentication yet.
- Docker is required to run the database; PostgreSQL behaviour was not exercised in the environment where Phase 0 was
  written (see implementation status).
