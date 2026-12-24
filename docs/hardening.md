# Hardening and production readiness (Evolution Phase 8, merged with original Phase 10): plan

Status: **audit and plan only. Nothing is built yet.** Review the decisions at the end before slice A starts.

## Objective

Make CampusOS safe to run for real students and repeatable to verify: a student can leave and take their data with them, sensitive actions leave a trace, every route is checked for authentication automatically, the schema can be rolled back and restored, the system has been measured under load, and CI proves all of it on every push. Success is **evidence that is re-runnable by anyone**, not a checklist of claims.

This phase adds almost no features. It is the phase where claims in the earlier docs ("isolated", "private by default", "forward-only", "to be verified in Phase 10") either become tested facts or are corrected.

## What already exists (audited, with evidence)

| Area | Current state |
|---|---|
| Passwords, tokens | Argon2id at the OWASP minimum parameters; HS256 pinned with `WithValidMethods`; refresh-token reuse is detected and audited; password minimum 8 |
| Transport and abuse limits | Global and tighter auth rate limits; CORS allow-list; 1 MiB JSON body cap, 8 MiB upload cap; server read/write timeouts; graceful shutdown |
| Isolation | Every student-owned table filters by `user_id`; composite foreign keys stop cross-student links; isolation is tested module by module |
| Account deletion cascade (schema only) | 34 tables reference `users` with `ON DELETE CASCADE`; 10 use `SET NULL` on purpose (audit log, shared reference data the student added, room messages and similar, so other members' history stays coherent); 18 more tables carry `user_id` and reach `users` through composite keys to a parent. **No endpoint deletes an account, and no test proves the cascade is complete.** |
| Audit log | Table exists; events written only for auth (register, login, failed login, refresh reuse) and room moderation. Nothing for document upload or delete, sharing changes, goals, code runs, or account changes |
| Container | API image is multi-stage, distroless, non-root. No image for the web app or the runner; no production compose file |
| CI | One workflow: gofmt, vet, `go test -race` against Postgres (pgvector), build, typecheck, JS tests, web build. Not covered: `services/code-runner` tests, migration rollback, any dependency or secret scanning, flaky-test visibility |
| Migrations | Embedded, forward-only through 0011; manual `down/` scripts for 0012 to 0025, exercised in tests for some (0012, 0014, 0016) but not as one round trip |
| Docs | `deployment.md` says "Not yet defined"; `data-model.md` says retention is "to be implemented and verified in Phase 10" |
| Not present at all | HSTS; backups and a restore drill; load or latency measurements; a route inventory test; dependency vulnerability scanning; data export |

## Gaps this phase must close (ranked by risk to students)

1. **No way to delete an account or export data**, while docs promise deletion. This is the largest privacy gap.
2. **Authentication is only checked per module by hand.** One forgotten middleware on a new route would go unnoticed.
3. **Audit coverage is thin**, so a student's or an admin's question "who did what" cannot be answered for most sensitive actions.
4. **No backup has ever been taken or restored.** An untested backup is not a backup.
5. **HSTS missing.** Correction: the API already sets `nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy: no-referrer`, a restrictive CSP and `Cache-Control: no-store`; only HSTS (production only) was absent. A content-security policy for the web app's own host is still open (slice B, deployment).
6. **Performance is unmeasured.** Several endpoints compose many queries on read (learning profile, adaptive estimates, room shared view per member); their cost under load is unknown.
7. **CI cannot catch** a broken rollback, a vulnerable dependency, or a runner regression.

## Slices

**A. Privacy, audit and response headers.**
(1) `DELETE /api/v1/me` with password re-entry: deletes the account in one transaction, revokes sessions, and anonymises room content through the existing `SET NULL` keys. Rooms the student owns: see decision 3. (2) `GET /api/v1/me/export`: the student's own rows as one JSON document (their own entries only, never other people's messages), with a documented schema version. (3) Audit events for: account deletion and export, document upload and delete, sharing changes, goal create/delete is **not** audited (low risk, high noise), code-runner use, AI-assistant use (already counted), failed re-authentication. Audit rows keep an action name and ids only, never content. A documented retention rule and a purge function for audit rows older than a stated period, and for expired refresh tokens. (4) Middleware adding `X-Content-Type-Options: nosniff`, `Cache-Control: no-store` on authenticated responses, `Referrer-Policy`, and HSTS when `Env=production` behind TLS. Tests: **schema-driven deletion test** that discovers every table with a `user_id` column from `information_schema` and fails if any row for the deleted user survives (so a table added later is covered automatically), plus export contains no other student's data, plus header tests.

**B. Reproducible verification and operations.**
(1) **Route inventory test**: walk the router and fail unless every route outside a small, named allow-list (health and the auth endpoints, plus anything else shown to be intentionally public) answers 401 without a token. (2) **Migration round-trip test**: apply all, roll back 0025 down to 0012 in order, apply again, compare the schema (tables, columns, constraints) before and after. (3) One script, `scripts/verify` (PowerShell and bash), that starts a disposable Postgres, runs the whole Go and JS suites and prints a summary, so "reproducible testing" means one command. (4) CI additions: code-runner unit tests, the round trip, a job that fails if any integration test was skipped. (5) Backups: a documented `pg_dump` procedure and script, and **an actual restore drill** into a scratch database with row counts compared; the result is recorded in the docs with the date and the numbers. (6) Production notes: a compose file (API, Postgres, a TLS proxy), the environment variable list with what is mandatory in production (the API should refuse to start in production with a weak or default secret), a web image, and `deployment.md` written from what was actually run.

**C. Performance and the security review.**
(1) A small load tool (Go, standard library only, no download) that registers synthetic students, seeds realistic row counts, and measures latency percentiles and error rate for a stated mix of endpoints at stated concurrency. Reports hardware, data volume and numbers; no claim beyond that machine. (2) `EXPLAIN (ANALYZE)` on the heaviest queries with the plan and any index added in a migration only where it is shown to help. (3) A written security review against the OWASP ASVS areas that apply (authentication, session, access control, input handling, file upload, logging), each item marked verified (with the test or command), not applicable, or open. (4) Dependency and secret scanning, **if permitted** (decision 2).

## Database changes

None expected in A beyond what the deletion and purge need (a purge function; possibly an index on `audit_log (created_at)`). C may add indexes only where a measured plan justifies it. Every migration ships a down script and is covered by the round-trip test.

## API changes

A: `DELETE /me`, `GET /me/export`. No other route changes. Responses gain security headers.

## Acceptance criteria

1. Deleting an account removes **every** row for that student in every table that carries `user_id` (checked from the live schema, not a hand-written list), while other students' data and other members' room history are untouched.
2. The route inventory test fails if a route is added without authentication.
3. Rolling back and re-applying 0025 to 0012 yields an identical schema.
4. A backup is restored into an empty database and row counts match the source; the drill is recorded.
5. `scripts/verify` reproduces the full test result from a clean checkout and a fresh database with one command.
6. Load results are reported with hardware, data volume, concurrency, percentiles and error rate, and the documented limits state what was **not** measured.
7. Every claim in `security.md` is linked to a test or marked open.

## Risks and limits to state up front

- **Load tests on a laptop are not capacity planning.** The numbers describe this machine only. They show relative cost and catch pathological queries.
- **A restore drill proves the procedure, not the disaster plan.** Off-site copies, retention periods and who holds the keys are operational choices outside the repository.
- **Deletion is not erasure from backups.** A deleted account stays in old backups until they expire; the docs will state the backup retention period and say so to students.
- **Student-added reference data** (a university or department name a student typed) survives deletion with the author cleared, because other students may now use it. That will be stated plainly.
- Mobile has never run on a device and cannot be verified from here; the build configuration is documented but unverified.
- **Static analysis and vulnerability scanners find known issue classes, not all bugs.** Reported as such.

## Decisions I need from you before slice A

1. **Where will this run?** I will assume one Linux VM with Docker Compose and a TLS proxy (Caddy, which is already on your machine), because it is the smallest thing that is honestly production-shaped. If you intend a managed platform or a university server, the deployment notes change.
2. **May I run dependency and vulnerability scanners?** `npm audit` sends your package list to the npm registry, and the Go scanner (`govulncheck`) must be downloaded and queries the Go vulnerability database. I will not do either without your yes.
3. **Rooms owned by a deleted student.** My proposal: a room with other members passes ownership to the longest-standing member; a room with no other members is deleted; messages stay with the author cleared (already how the schema works). Alternative: close the room. Which do you prefer?
4. **Export scope.** My proposal: the student's own rows as JSON, excluding other people's content and excluding derived data that can be recomputed (embeddings). Is that enough, or do you want uploaded document text included in full?

## Not planned

Multi-region or high-availability setups; a managed secrets service; penetration testing by a third party; SOC or ISO compliance claims; any claim that the platform is "secure" rather than "reviewed against a stated list with these results".

## Follow-up: sign-in throttle and common-password list
Built and tested (`TestLoginThrottleAfterRepeatedFailures`, `TestCommonPasswordsAreRefused`, `TestLoginThrottleOnPostgres`). See `docs/security.md`. Remaining Phase 8 items: breached-password corpus, parser fuzzing, sweep with valid creation bodies, real production-stack and CI runs.

Breached-password check built (opt-in range API, fail-open); see `docs/security.md`. Remaining Phase 8 items: production stack and CI run for real, sweep gaps listed in `docs/security-review.md`.
