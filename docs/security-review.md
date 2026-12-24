# Security review (Evolution Phase 8, slice C)

A self-review organised by the OWASP ASVS areas that apply to this system. **It is not an independent audit or a
penetration test, and nobody other than the author has reviewed it.** Each item is marked:

- **Verified**: a test or a command I ran shows it (named).
- **Read**: I read the code and believe it holds; no test pins it.
- **Open**: a known weakness or an unchecked area.
- **N/A**: does not apply here.

Dependency and image vulnerability scanning was **not run**: it needs downloading a vulnerability database and was not
permitted. That is an open item, not a pass.

## 1. Authentication

| Item | Status | Evidence |
|---|---|---|
| Passwords hashed with Argon2id, per-password salt, constant-time compare | Read | `modules/auth/password.go` |
| Password policy: length only, 8 to 1024 characters | Verified | `ValidatePassword`, auth tests |
| Per-account sign-in throttle (10 failures in 15 min, temporary), common-password list | Verified | `TestLoginThrottleAfterRepeatedFailures`, `TestLoginThrottleOnPostgres`, `TestCommonPasswordsAreRefused` (a determined attacker can still keep one account throttled, a bounded denial of service; see `docs/security.md`) |
| Breached-password check (Pwned Passwords range API, opt-in `PWNED_CHECK`, fails open) | Verified (fake server and one live call) | `pwned_test.go`; off by default; not re-checked for existing accounts; no password-change endpoint yet |
| Unknown email takes the same work as a wrong password (no timing oracle) | Read | dummy hash in `auth/service.go` |
| JWT: HS256 only, `none` and wrong-key tokens rejected | Verified | `auth_test.go` (alg none, bad signature) |
| Production refuses weak `JWT_SECRET` (placeholder words, under 16 distinct characters, under 32 bytes) | Verified | `TestProductionRejectsPlaceholderSecrets` |
| Registration, login, refresh, logout rate limited per client IP, also behind a proxy | Verified | `TestRateLimitPerClientBehindProxy`, `TestClientIP` |

## 2. Session management

| Item | Status | Evidence |
|---|---|---|
| Refresh tokens stored as hashes, rotated on use, reuse of a revoked token revokes the whole family and is audited | Verified | `auth_test.go` reuse test (audit `refresh_token_reuse`) |
| Web refresh cookie `HttpOnly`, `SameSite=Strict`, `Secure` in production | Read | `modules/auth/handler.go` |
| Web access token kept in memory only, never `localStorage` | Read | comment and use in `apps/web/src/lib/session.ts`; the only `localStorage` use is the theme |
| Mobile refresh token in the platform secure store | Read | `apps/mobile/src/lib/tokenStore.ts` |
| Access tokens cannot be revoked: valid up to 15 minutes after logout or account deletion | **Open** (accepted) | JWT-only check; a deleted user's writes still fail on foreign keys |
| Expired refresh tokens and old audit rows purged | Verified | `TestPurgeRemovesOnlyOldRows` |

## 3. Access control

| Item | Status | Evidence |
|---|---|---|
| Every route except eight reviewed ones requires a valid token | Verified | `TestEveryRouteRequiresAuthentication` (213 routes) |
| Every query filters by the caller's user id; related rows use composite foreign keys `(id, user_id)` so a row cannot point at another student's row | Read; partly tested | A loose keyword search finds isolation checks (another student's id answers like a missing one) in 19 of 27 integration test files; I did not audit that every route is covered |
| Foreign ids answer 404, not 403 (existence not revealed) | Read; tested where isolation tests exist | same |
| Room membership and ownership enforced; WebSocket needs a one-time ticket and a checked origin | Read, ticket refusal Verified | `TestEveryRouteRequiresAuthentication` (ticket), `OriginPatterns` in `rooms/handlers.go` |
| Cross-tenant sweep: a second student calls every route with the first student's real ids | Verified | `TestCrossTenantSweep`, see below |
| Learning sharing exposes only metrics the student ticked, per room | Verified | `learning_sharing_test.go` |

**What the sweep does.** The victim student is seeded with rows in **all 51** tables that have a `user_id` column (the test
fails if a new table is added and not seeded, or listed as uncovered). An attacker with a valid account then sends about
23,000 requests to all 213 protected routes: every path parameter is filled with the victim's ids (the matching table's
ids first, then any id, sampled when a route has several parameters), and the same ids are also sent as query parameters
and in JSON bodies. It fails if (a) any 2xx response contains a victim id, a victim marker string or the victim's email,
(b) any response is a 5xx, (c) any row of the victim's, or of rooms the victim owns, differs afterwards (hash comparison
of every table), or (d) a row of the attacker's now contains a victim id. It found no leak. **Mutation-checked** in two
ways: removing the owner filter from `DELETE coding_problems` made it report changed victim data; removing it from
`GetQuestion` made it report a leak. Both mutations were reverted.

**What it cannot show.** The ids are real but the requests are generic: a `POST` with a bare body mostly fails validation
before reaching an ownership check, so creation-with-a-foreign-reference is only exercised where the generic body happens
to be valid (per-module tests cover the important cases, for example composite foreign keys reject a foreign subject id).
Request bodies never carry a valid invite code or ticket, so room join flows are not swept. The attacker is unrelated to
the victim; a student who is a legitimate *member* of a room is not tested for access beyond their role. Responses that
echo a filter (`"subject_id": "<the id I sent>"`) next to an empty result are tolerated. Rate limits were lifted.

## 4. Input handling

| Item | Status | Evidence |
|---|---|---|
| JSON bodies capped at 1 MiB, unknown fields rejected | Read | `httpx.DecodeJSON` |
| SQL is parameterised; the few dynamic fragments are constants or fixed whitelists (an integer constant limit, fixed `ORDER BY`, validated, quoted table names in the export) | Read | I read every `fmt.Sprintf` near SQL in `modules/`: `pyq`, `practice`, `coding`, `account` |
| Identifier path and query parameters validated as UUIDs before use | Read | `catalog.IsUUID` |
| Output encoding: React escapes by default; no `dangerouslySetInnerHTML` or `innerHTML` anywhere in the web app | Verified | `grep` over `apps/web/src` |
| Request validation errors list fields, not internals | Read | `httpx.Validation` |

## 5. File upload (assistant documents)

| Item | Status | Evidence |
|---|---|---|
| 8 MiB limit, 50 documents per student, content sniffed rather than trusting the extension, file name cleaned | Read | `assistant/handlers.go` upload handler, `DetectKind`, `cleanFilename` |
| Files never executed or served back as web content; stored as extracted text and chunks | Read | no static file route exists |
| No malware scanning | **Open** | Files are never executed or served back, but a parser exploit is still possible |
| PDF parsing isolated in a killable worker process (empty environment, 30 s kill, Linux rlimits) | Verified (Linux limits by hand in a container) | `pdfworker_test.go`, production-stack run; **not a sandbox** (same OS user, filesystem and network) |
| PDF decompression bomb refused before parsing (64 MiB inflate budget); fuzz targets for parsers | Verified | `pdfbomb_test.go`, `fuzz_test.go`; fuzzing was short (about 40 to 60 s per target), non-zlib bombs are not caught by the budget |

## 6. Untrusted code execution

| Item | Status | Evidence |
|---|---|---|
| Student code never runs in the API process; a separate runner with a bearer token compared in constant time | Verified/Read | `code-runner/main.go`, sandbox tests |
| Per run: no network, memory and pid limits, all capabilities dropped, read-only root, throw-away container | Read | `code-runner/sandbox.go` and README; `TestJudgeAgainstRealRunner` needs a live runner and is skipped by `scripts/verify.sh` |
| The runner needs a Docker daemon (root-equivalent) | **Open** (design) | Deploy on a separate host; see `docs/deployment.md` |
| No escape testing (seccomp profile, user namespaces, resource exhaustion by many parallel runs) | **Open** | |

## 7. Logging, privacy and errors

| Item | Status | Evidence |
|---|---|---|
| Request log carries id, method, path, status, duration, never bodies or query strings; panics are logged with a stack but return a generic 500 | Read | `middleware.Logger`, `Recoverer` |
| Audit rows hold action names and ids only | Verified | account, assistant, coding and learning tests assert on rows |
| Account deletion and export | Verified | `TestAccountDeleteAndExport`, schema test |
| Deleted data persists in backups until rotation | **Open** (documented) | `docs/deployment.md` |
| Passwords, tokens and the runner token never printed by scripts | Read | scripts redact URLs; `scripts/lib-pg.sh` never echoes `PGPASSWORD` |

## 8. Transport and configuration

| Item | Status | Evidence |
|---|---|---|
| nosniff, frame denial, no-referrer, restrictive CSP and no-store on API responses; HSTS in production | Verified | middleware and server tests |
| CORS allow-list only; wildcard refused in production | Verified | `TestLoadRejectsInvalid` |
| Static web app CSP (Caddyfile) | Partly verified | header served and an inline-script defect fixed (`csp.test.ts`); **no browser has run the app under it** (certificate refused), WebSocket under `connect-src 'self'` unobserved |
| TLS | Partly verified | Caddy internal CA for `localhost` worked, HTTP redirects to HTTPS; **real ACME issuance for a public name never run** |
| No secrets in the repository; `.env` ignored, `.env.example` and `infra/prod.env.example` hold placeholders | Verified | `git ls-files` pattern search found only test fixtures |
| Production API container runs non-root, read-only filesystem, no capabilities, memory and pid limits; database unpublished | Verified | `docker inspect` of the running stack, 2026-12-24 (`docs/deployment.md`) |

## 9. Denial of service

| Item | Status | Evidence |
|---|---|---|
| Per-IP rate limit (global and tighter for authentication), body size caps, per-student daily limits for AI and code runs, queue caps | Verified/Read | middleware tests, config |
| Performance under load, reads only | Measured | `docs/performance.md` |
| Rate limits are in memory per API process: not shared if more than one instance runs | **Open** (design) | Fine for one VM; needs a shared store to scale out |
| Expensive endpoints (profile, adaptive) have no per-student limit beyond the global one | **Open** | up to about 160 ms each at 3,600 answers |

## Top open items, in the order I would fix them (updated at the Phase 8 final review)

1. Run a dependency, image and secret scan (`npm audit`, `govulncheck`, an image scanner). **Never run**: needs the owner's permission to download vulnerability data. This is the largest unchecked area.
2. Open the app in a real browser against the production stack (trusted certificate, WebSocket room chat, CSP console) and run the CI workflow on GitHub once. Neither has happened.
3. Run PDF parsing in a container with no network and a read-only filesystem (or seccomp), not just a separate process.
4. Make access tokens revocable for deleted accounts if 15 minutes is too long; add per-student limits on the expensive endpoints; share rate limits and the OCR guard across instances if more than one API instance is ever run.
5. Sweep gaps: WebSocket, multipart upload, AI and runner routes, two-step flows, concurrency races, room owner or moderator as the attacker.
6. Independent review: nobody other than the author has reviewed any of this.

Done since the first version of this list: the sweep with valid bodies and a room-member attacker, the production-stack run, parser fuzzing and isolation, per-account throttling and the breached-password check.

## Follow-up: document parser fuzzing
Fuzz targets added; PDF decompression-bomb DoS found and mitigated (budget, concurrency cap, timeout). Residual risk: non-Flate bombs; parser is not process-isolated. See `docs/document-intelligence.md`.

## Cross-tenant sweep, extended (Phase 8 follow-up)
Three tests now cover tenant isolation (`internal/integration/cross_tenant*_test.go`):
1. `TestCrossTenantSweep`: unchanged idea (213 routes, ~24k requests, victim ids in path, query and body, attacker is a stranger). It now also reports **routes never judged on ids** (every answer was 401/403/422/429, so the sweep says nothing about them): 4 of 213 (`GET /planner/plan`, `GET /states`, `POST /assistant/documents`, `POST /insights/explain`; each needs parameters, a multipart file, rate-limit headroom or an AI provider the sweep does not supply). The metric is crude: a 404 counts as "judged" even if it came from a missing prerequisite.
2. `TestCrossTenantSweepAsRoomMember`: the same sweep as a student who legitimately shares one room with the victim. That student may see that room (its id, contents, the victim's display name there) and nothing else; the allowance is explicit in the test. Changes to the victim's rooms are checked by "every row that existed before still exists unchanged" (a member leaving legitimately bumps the room's event counter and adds a `members.changed` event; settings columns are compared without the counters), not by a hash.
3. `TestCrossTenantReferences`: 35 requests with **valid bodies** that refer to other objects (subject, topic, question, session, collection, graph nodes, document, room, opportunity, attempt, problem, submission). Each runs as a control (all ids the caller's own; must succeed, proving the body is valid) and as an attack (one id swapped for the victim's; must be refused, reveal nothing, change nothing). A failing control fails the test, so a wrong body cannot produce a vacuous pass. Mutation check: removing the membership condition in learning-sharing `Set` made it fail (the database foreign key limited the damage to a 500 and no write, so isolation there rests on two layers).

Findings: no isolation defect. Two seeding artefacts were found and fixed in the tests: seeded rooms had no `room_timers` row, so `GET /rooms/{id}` answered 404 to everyone and the room-member view was never exercised; and the test client opened a new connection per request, which on Windows exhausted sockets and threads (an intermittent "thread exhaustion" crash of the test, not of the server). The final check that the attacker's rows do not contain victim ids now ignores non-UUID ids, which matched by chance inside hashes.

Limits: the 35 cases are hand-written, not generated, so a new route needs a new case; the generic sweep still covers it with invalid bodies. Only one swapped id per attack. Not covered: WebSocket traffic, multipart uploads, AI/runner-backed routes (answer 503 here), two-step flows (create then reference the created id), concurrency races, an attacker who is a room *owner* or moderator.

## Follow-up: production stack run
First real run of `infra/` (see `docs/deployment.md`): headers, cookie flags, CORS, container hardening, PDF worker and proxy trust behaved as designed. One defect found and fixed: an inline script that the production CSP would block. No browser verification was possible (certificate), so CSP behaviour is checked statically only.
