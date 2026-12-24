# Security

Status legend: **Done** is implemented and tested in this repository; **Planned** is a requirement for a named phase.

## Phase 0

| Control | Status |
| --- | --- |
| No secrets in source; `.env.example` has placeholders only; `.env` is git-ignored | Done |
| Config validated at startup; wildcard CORS rejected in production | Done (unit tested) |
| Security headers on all API responses | Done (unit tested) |
| CORS allow-list | Done (unit tested) |
| Per-IP rate limiting (in-process) | Done (unit tested); needs Redis and trusted-proxy handling before multi-instance deployment |
| Panic recovery without leaking details | Done (unit tested) |
| Client-supplied request IDs ignored (log forging) | Done (unit tested) |
| Logs exclude query strings, headers and bodies | Done |
| Readiness endpoint does not leak driver or host errors | Done (unit tested) |
| Database port bound to loopback in Compose | Done |
| Container runs as non-root on a distroless image | Done (not built here; Docker unavailable) |

## Phase 1 (unit-tested and verified against PostgreSQL)

| Control | Status |
| --- | --- |
| Argon2id hashing, malformed or hostile hash parameters rejected | Done |
| Same error and equalised timing for unknown email vs wrong password | Done |
| JWT: algorithm allow-list (`alg=none` rejected), issuer and expiry required | Done |
| Refresh tokens hashed at rest, rotated, reuse revokes session, logout revokes session | Done (unit-tested, and run against PostgreSQL in the integration test) |
| Web refresh token in HttpOnly SameSite=Strict cookie, never in the body; access token in memory only | Done |
| Cookie refresh requires `X-Client` header (CSRF defence in depth) | Done |
| Stricter rate limit on auth routes | Done |
| All data routes require a valid Bearer token (router-level test for every route) | Done |
| No user ID accepted from clients: `/me` routes read it from the token; unknown JSON fields rejected | Done |
| Foreign keys keep workspace university, department and programme consistent | Done (verified in the PostgreSQL integration test) |
| Audit log for register, login, failed login, token reuse (no secrets stored) | Done (verified in the PostgreSQL integration test) |
| Quota on student-added catalog rows; student rows can never be `verified` | Done |
| Path IDs validated as UUIDs before reaching SQL; all SQL parameterised | Done |

Gaps: no email verification, password reset, per-account lockout or account deletion yet (see ADR 0003).

## Phase 2 (Academic Command Center; verified against PostgreSQL)

| Control | Status |
| --- | --- |
| Every query filters on the authenticated `user_id`; no other user's id is accepted anywhere; updates and deletes need both row id and owner | Done |
| Child rows reference subjects by composite key `(subject_id, user_id)`, so the database refuses a timetable slot, assignment, exam or attendance row pointing at another student's subject | Done (integration test tries it as a second student: `422`) |
| Cross-user read, update and delete of another student's rows return `404` (not `403`), revealing nothing about existence | Done (integration test) |
| All academics routes require a valid Bearer token | Done (integration test: every list route unauthenticated gives `401`) |
| Validation mirrored in Go and Zod; unknown JSON fields rejected; lengths, ranges and enums enforced again by CHECK constraints | Done |
| List endpoints capped (500 rows) | Done |
| Account deletion cascades to all academic rows (`ON DELETE CASCADE`) | Schema done; the end-to-end deletion flow is a Phase 10 item |
| PostgreSQL Row-Level Security as defence in depth | **Not done**; isolation relies on application queries plus composite keys |

Attendance and marks are the student's own entries. The API does not present them as official.

## Planned

- **Mobile:** refresh token in `expo-secure-store` (keychain class AFTER_FIRST_UNLOCK_THIS_DEVICE_ONLY, so it is not restored to other devices from backups). Access token in memory only. Rotated token is stored before use; sign out clears it locally even when offline. Not verified on a physical device.
- **Isolation:** every student-owned query filtered by `user_id`; automated tests that user A cannot read or modify user B's data
  (IDOR); evaluate Row-Level Security.
- **Phase 3/5 uploads:** type and size validation by content, private object storage, scanning where feasible, retrieved
  document text never treated as instructions to the model, retrieval restricted to the requesting user's documents.
- **Phase 4:** membership and role checks on every WebSocket message; reporting, blocking and moderation.

## Phase 3 (planner)

| Concern | Control | Verified by |
| --- | --- | --- |
| Cross-user access to topics, settings, sessions | every query filters on `user_id`; foreign rows return 404 | `TestPlannerEndToEnd` (second student) |
| Cross-user references | composite FKs `(subject_id, user_id)`, `(topic_id, user_id)` | integration test against PostgreSQL |
| Oversized or hostile syllabus text | 64 KB cap, 200-topic cap, 200-rune line cap, plain text only | unit tests |
| Plan inputs | `week_start` window and `now_local` format validated | handler tests |
| Row-Level Security | **Not implemented** (application-level checks only) | n/a |

## Phase 4 (rooms; verified against PostgreSQL)

| Control | Where |
| --- | --- |
| Membership check on every room read and write; non-members get 404 so room existence is not revealed | rooms store and integration test |
| WebSocket auth by single-use, room-bound 30 s ticket; membership re-checked at connect; access token never in a URL | hub and handler |
| Origin check on the socket from the CORS origin list; read-only socket; max 5 connections per user per room; slow consumers closed | handler and hub |
| Role rules (owner, moderator, member), server-side; owner cannot leave; removed users cannot rejoin alone | store |
| Chat rate limit, length limit, http(s)-only links without credentials, join and write limiters | handlers |
| Personal blocks filter history and live chat; reports go to room owner and moderators | store and hub |
| Audit rows for room close, member removal, role change | store |

Not done: row-level security, platform-wide moderation, multi-instance realtime.

## Phase 5 (assistant; verified against PostgreSQL with fake providers)

| Control | Where |
| --- | --- |
| Per-student isolation on every query; foreign ids are 404 or 422 and the model is never called with them | store and integration test |
| Explicit consent before any text goes to an AI provider; revocable; blocks use | handlers |
| Document text is data: only inside escaped `<source>` tags in the user turn, never in the system prompt; rules tell the model to ignore instructions inside sources | prompt builder and tests |
| Model output is treated as untrusted: citations validated server-side, rendered as plain text (no HTML or Markdown) | handlers and web |
| File type from content not the client's Content-Type; size, page, text and chunk caps; parser panics recovered; file never executed or stored | extract |
| Provider errors never include request or response bodies; document text is never logged | provider |
| Keys only from environment; plain-http provider URLs rejected in production; per-student daily question limit and rate limits | config and handlers |
| Deletion: document delete cascades to chunks and citations; conversation delete; account delete cascades everything | schema |

Not done: malware scanning of uploads, row-level security, provider retention review, abuse monitoring.

## Phase 6 (PracticeLab; verified against PostgreSQL)

- Every query filters by `user_id`; composite foreign keys stop a question pointing at another student's subject or topic. Another student's ids return 404 (tested for questions, sessions, answers, reveal and bookmarks).
- Session responses omit correct flags, model answers, numeric answers and explanations until a question is answered (tested on the raw JSON). Server-graded kinds cannot be revealed early.
- Filter text is parameterised and LIKE wildcards are escaped. Bank size (2000) and session size (50) are capped; the bank cap is enforced under an advisory lock.
- Limits: the answer time is reported by the client and unverified; short answers are self-assessed. Content is whatever the student typed, so it is not scanned or moderated (nothing is shared with others in this phase).

## Phase 8 (Insights; verified against PostgreSQL)

- Every aggregate filters by `user_id`; another student's subject id returns 404 (tested). Nothing is compared across students.
- The optional AI explanation sends only subject and skill names, counts, levels and recommendation text. Question text, notes, source code, problem titles, names and emails are excluded (asserted in a test against the captured prompt). It needs the student's existing AI consent and has a per-student daily quota recorded before the provider call; provider errors never echo request or response bodies.
- The model's reply is untrusted text rendered as text, not HTML, and labelled as AI-written. The prompt asks it to use only the given numbers, which is a request, not a guarantee.

## Phase 9 (Career; verified against PostgreSQL)

- Every statement filters by `user_id`; ids of other students return 404 for every verb, including events and status changes (tested). The events table's composite foreign key makes cross-user rows impossible at the database level.
- URLs are accepted only as http or https, with no embedded credentials, at most 500 characters. They are rendered as plain links with `rel="noopener noreferrer"`. **The server never fetches a stored URL**, so there is no server-side request forgery or scraping surface in this module.
- Opportunities require a source label so a student's own notes are never presented as a verified listing. The UI states that CampusOS verifies nothing.
- Client-supplied history cannot be forged (`status_change` is system-made) and system history cannot be deleted; caps are enforced under an advisory lock so concurrent requests cannot exceed them.
- Free-text fields are length-limited and rendered as text, never HTML.

## Evolution Phase 1 (knowledge graph; verified against PostgreSQL)

- Every statement filters by `user_id`; composite foreign keys make cross-student nodes and edges impossible in the database, and ids from another student return 404 (tested for every verb).
- Machine suggestions cannot be mistaken for student decisions: database CHECK plus API rules; only the student can confirm. Gap reports use confirmed relationships only.
- Writes are serialised per student with an advisory lock so the cycle, one-parent and cap rules cannot be raced. Import text is limited to 64 KB and 300 items and is parsed with plain string rules (no code execution, no network, no AI call).
- Links (slice B): composite foreign keys stop a link to another student's document or question; adding a link re-checks ownership server-side; suggestions read only the caller's own rows and are never stored. Document bodies are not read for matching.
- Not yet covered: audit-log entries for graph changes.

## Evolution Phase 2 slice A (PracticeLab collections and hints; verified against PostgreSQL)

- Collections and their items are filtered by `user_id` on every statement; composite foreign keys stop a collection from holding another student's question. Another student's collection id returns 404 on read, rename, delete and membership change, and filtering by it returns nothing.
- Hints are returned one per request from a session the student owns, never in bulk, and the model answer of a written question is still withheld until the student asks to reveal or answers. Hints are written by the student; use is not logged.
- Collection creation is capped (50) under a per-student advisory lock so concurrent requests cannot exceed it.

## Evolution Phase 2 slice B (past papers; verified against PostgreSQL)

- Every statement filters by `user_id`; composite foreign keys stop a paper pointing at another student's subject or document, and a question at another student's graph node. Another student's paper, question, document or subject returns 404 or a validation error, and their analysis is empty.
- Input is bounded: 120 KB of text, 200 questions per paper, 60 papers and 3000 extracted questions per student (checked under a per-student advisory lock). Parsing uses linear-time (RE2) patterns, so a hostile paper cannot cause catastrophic backtracking. The text is only ever stored and returned as plain text (the web UI renders it as text, never as HTML).
- Papers are supplied by the student; the platform ships none. The page asks the student to use papers they are allowed to keep. No copyright check is possible and none is claimed.
- Output wording is guarded by a test: the analysis states what was observed and never uses forecast wording.
- Not yet covered: audit-log entries for paper uploads and deletions.

## Evolution Phase 2 slice C (timed sessions and progress; verified against PostgreSQL)

- The time limit is enforced by the server clock in the handler and in the insert statement itself, so a modified client cannot answer late. The per-answer seconds a client reports remain unverified and are labelled so.
- Progress aggregates read only the caller's rows (`user_id` on every statement, plus the optional subject filter); another student's subject id yields empty results.

## Untrusted code execution

Applies to Phase 7. Submitted code is hostile input.

- Runs only in `services/code-runner`, a separate process and container, never in the API.
- Per-job CPU, memory, process-count, wall-time and output-size limits; no network; read-only root filesystem with a small
  scratch directory; unprivileged user; fresh container per job, removed afterwards.
- The runner holds no database or storage credentials. The API assigns jobs from a queue and evaluates hidden tests on the
  trusted side; the student's program only sees input.
- Isolation and limit tests are required before the feature ships (fork bomb, memory bomb, infinite loop, network attempt,
  filesystem escape).

### Phase 7 status (verified)

All five required isolation tests now exist and pass against real Docker (`RUNNER_TEST_DOCKER=1`): fork bomb, memory bomb, infinite loop, network attempt, filesystem escape, plus output flood, `noexec` scratch, unprivileged user and no leftover containers. Each run uses `--network none`, memory and swap caps, one CPU, a 64-process cap, `--cap-drop ALL`, `no-new-privileges`, read-only root, `noexec` tmpfs, uid 65534, no mounts; the source travels in an environment variable. The runner requires a bearer token of 32+ characters (constant-time compare) and holds no database credentials. The API compares output itself, bounds the queue per student and per day, and treats a sandbox failure as a retry, not a verdict.

**Not solved:** access to a Docker socket is root-equivalent on the runner host, and Docker is not a hardened boundary against kernel exploits. Run the runner on its own VM on a private interface with TLS (the API requires https for `RUNNER_URL` in production) and consider gVisor or a microVM runtime. This was tested on a developer machine, not a production host.

## AI and privacy

Review the AI provider's data-retention terms before any real student document is sent to it. Provide deletion controls for
documents and derived embeddings. Never log private document contents.

## Document intelligence (Evolution Phase 5, slice A)

- Every route is authenticated; every query filters by `user_id` and composite foreign keys tie pages, analyses and extractions to the owner's document, so another student's document or item id returns 404 (integration-tested on each route).
- The engine reads only the stored extracted text of the student's own document; it parses no file and runs no external program. Input is bounded (documents are already capped at 2 MiB of text; syllabus parsing is skipped above 120,000 characters, headings are capped at 200, item values at 300 characters).
- Extracted values (course code, credits, year) are text patterns, never evidence of institutional affiliation or an official record, and nothing extracted is used by other modules until a student action says so.
- Deleting a document deletes all derived rows. Review actions are not audit-logged because they change only the student's own derived data.

## Error diagnosis (Evolution Phase 6, slice A)

- Authenticated, student-scoped: every query filters by `user_id`; feedback uses a composite foreign key to the student's own attempt; another student's attempt id returns 404 (integration-tested).
- No data leaves the server and no model is called. Diagnoses are labelled as hypotheses and never as findings about ability; categories below 3 observations are not reported as patterns.

## Reporting

This is a student project. Report security issues privately to the repository owner rather than in a public issue.

## Learning sharing (Phase 7B)

Private by default. A sharing row needs live room membership (composite foreign key, cascade), is written only by the student about themselves, and exposes only two fixed current-week counts; the member view recomputes values server-side and returns only enabled keys. Non-members get 404 on both read and write; blocked pairs are hidden from each other.

## Learning goals (Phase 7)

Goals are private: every statement filters by `user_id`, and another student's goal id (or subject id) answers exactly like a missing one (404 on change/delete, a generic field error on create, so existence is not revealed). The subject link is a composite foreign key to `subjects(id, user_id)`, so a goal cannot point at someone else's subject even by a crafted id. Progress is computed by the server from the student's own rows; the client cannot submit it. Inputs are bounded (target 1 to 100000, 366-day span, 80-character title, 20 goals checked atomically in the insert). Goals are not part of room sharing.

## Account deletion, export, audit and HSTS (Evolution Phase 8, slice A)

- `DELETE /me` requires the current password in the body (wrong password: 422 on `password` and an `account.delete_denied` audit row), is rate limited like login, and returns a plain statement of what happened. `GET /me/export` streams the student's own rows as JSON (`schema_version` 1), excluding other people's messages, embeddings, binary columns, refresh tokens and the audit log.
- Audited actions (action name and ids only, no content): `account.deleted`, `account.delete_denied`, `account.exported`, `doc.uploaded`, `doc.deleted`, `ai.consent_granted`, `ai.consent_revoked`, `code.<kind>:<language>`, `learning.sharing:<room>:<metrics>`. The deletion row is stored with no user id.
- HSTS is sent only when `Env=production` (never on plain-HTTP development).
- Known limits: access tokens already issued stay valid until they expire (JWT-only check), though any write by a deleted user fails on its foreign key; the export is streamed, so a mid-stream failure yields invalid JSON rather than a partial file that looks valid; deleted data remains in database backups until they rotate; repeated consent PUTs are audited each time.

## Verification and operations (Evolution Phase 8, slice B)

- **Every route needs a token unless reviewed.** `TestEveryRouteRequiresAuthentication` builds the API with the same wiring as the binary (`internal/app`), walks every registered route and calls it with no credentials: 213 protected routes must answer 401. The only exceptions are eight routes in a reviewed allow-list with a reason each (health probes, register, login, refresh, logout, and the room WebSocket, which uses a one-time ticket). A new route that forgets the auth middleware fails this test. Limit: it proves *unauthenticated* callers are refused, not that one student cannot reach another's data; that is covered per module by the isolation tests.
- **Production refuses weak secrets.** With `CAMPUSOS_ENV=production`, `JWT_SECRET` and `RUNNER_TOKEN` are rejected when they contain placeholder words or have fewer than 16 distinct characters. Development and test accept them.
- **Client address behind a proxy.** `TRUSTED_PROXY_CIDRS` lists the reverse proxy's network. Only requests whose direct peer is in that list have `X-Forwarded-For` read (right to left, skipping trusted hops). Without it the header is ignored, so a client cannot pick its own rate-limit bucket. A `/0` network is refused. A design flaw found while writing the deployment: without this, all students behind one proxy would share one rate-limit bucket.
- **Backups** are dumps of all student data: encrypt, restrict, never commit. See `docs/deployment.md` for the restore drill and for what deletion does *not* do to old backups.

## Document originals and OCR (Phase 5 slice B)
- OCR sends the student's whole PDF to a third-party vision API. It is off unless the operator sets `AI_OCR_ENABLED` and an API key, and each run needs the student's AI consent plus an explicit per-run confirmation. Quotas: 20 pages/run, 60 pages/student/day. Provider errors are mapped without echoing bodies.
- Originals are per-student (composite FK, 404 for others), are excluded from export (checksum only), and are deleted with the document or account. Audit: `doc.uploaded`, `doc.ocr`.
- Both new tables are seeded in the cross-tenant sweep. OCR output is untrusted text (possible prompt injection in the scan), flagged `ocr_unverified`.

## Sign-in throttle and common passwords (Phase 8 follow-up)
- After 10 failed sign-ins for one account within 15 minutes, further sign-ins for that account get 429 `too_many_attempts`, even with the right password, until failures age out (counted from `audit_log` `login_failed`; `login_throttled` is audited). Deliberately temporary: a permanent lockout would let anyone lock a victim out. The per-IP rate limit still applies. Trade-off: an attacker who knows an email can keep that account unusable by repeating failures every 15 minutes (a bounded denial of service). The 429 does reveal that the email has an account, which registration (409) already does.
- Registration refuses ~60 very common passwords from a built-in list (case-insensitive). This is **not** a breached-password check; a real one needs a breach corpus or a third-party range query, which needs the owner's decision.
- Not done: per-IP/per-account distributed throttling across several API instances (it reads shared PostgreSQL, so it does hold across instances, but is not rate-optimised), CAPTCHA, MFA.

## Isolated PDF parsing
Untrusted PDFs are parsed in a separate `pdfworker` process (empty environment, killed after 30 s, CPU and memory rlimits on Linux, max 2 at a time) when `PDF_WORKER_PATH` is set; the Docker image sets it. Contains denial of service and parser crashes. It is not a sandbox against code execution (same OS user, filesystem and network). See `docs/document-intelligence.md`.

## Breached-password check (Phase 8 follow-up)
Registration can refuse passwords found in known breaches using the Pwned Passwords **range API** (k-anonymity), chosen by the owner over an offline list. Enable with `PWNED_CHECK=true` (**off by default**; `PWNED_BASE_URL` overrides the endpoint).
- **What leaves the server:** only the first 5 hex characters of the password's SHA-1, to `api.pwnedpasswords.com`, with `Add-Padding: true`, no cookies or account data, and a generic User-Agent. The password and the rest of the hash stay local; matching happens here. The provider still learns that a registration happened on this server at that time (and the IP of the server, not the student). Redirects are not followed; timeout 2 s.
- **Fails open:** if the service is unreachable or answers an error, registration proceeds and a warning is logged (never the password). A third-party outage must not stop students signing up, at the cost that the check can be skipped. Anyone who can block the server's outbound traffic can disable the check.
- Refusal is any match with a count above zero (422 on `password`: "has appeared in a known data breach"). Padding rows (count 0) never count. The call is made only after the email and length checks pass and the common-password list did not already refuse, so junk requests cannot trigger outbound calls.
- There is no password-change endpoint yet; when one is added it must call the same check.
- Verified only against a fake range server in tests (exact request path and headers, padding rows, fail-open on down service and on 500). One live check was made on 2026-12-24 (owner-approved) through the real client code: the known-breached word "password" returned a count of 52,373,976 in about 0.5 s, and a random 32-character string returned 0, both with the padded response format parsed correctly. Only two 5-character hash prefixes were sent. That shows the endpoint and format work today; it says nothing about rate limits under load or long-term availability, and the live check is not part of the test suite (it would make every test run depend on a third party).
- Not covered: existing accounts are not re-checked at sign-in; the check is only as good as the corpus (it cannot know new breaches, and a password absent from it is not "safe").

## Assistant actions (slice 3)

The model can only *propose*; the student confirms each action on a card. Controls: opt-in per request (`allow_actions`); fixed catalogue of four kinds, no delete or update; every field validated on the server (subject ids must belong to the student, lengths, dates 2000-2100, ranges); at most 3 proposals per message and 40 per student per day; proposals expire after 15 minutes; the summary shown is rendered by the server from the validated fields, not model text; confirmation is an atomic claim (a double click runs once) and executes through the normal endpoint with the student's own token, so ownership and rate limits still apply; tool calls are ignored when tools were not offered; audit rows `ai.action_confirmed.*` / `ai.action_failed.*`. If documents were in context the card is flagged "influenced by your documents".

Residual risk: prompt injection in a document can still make the model *propose* something misleading. It cannot execute anything without a click, and the card shows exact fields, but a student who confirms without reading is not protected. Dates are shown with the offset the model gave (UTC if none). Tested only against fakes; no real provider has been called.