# Testing guide

| Layer | Command | Notes |
| --- | --- | --- |
| Go unit and handler tests | `cd services/api; go test ./... -race` | `-race` needs a C toolchain on Windows; CI runs it on Linux |
| Go PostgreSQL integration | set `TEST_DATABASE_URL`, then `go test ./internal/database -run Postgres -v` | Use a **disposable** database. Skipped when unset |
| Contracts | `npm test -w @campusos/api-contracts` | Zod schema tests |
| Web components | `npm test -w @campusos/web` | Vitest + Testing Library, `fetch` stubbed |
| Types | `npm run typecheck` | Strict TypeScript in all workspaces |
| Web build | `npm run web:build` | |
| Mobile logic + screens | `npm test -w @campusos/mobile` (shared fetch mock: `src/test/mockApi.ts`) | vitest (`*.test.ts`, pure logic) then jest-expo (`*.test.tsx`, screens with mocked `fetch` and in-memory secure store). Testing Library v14 is async: `await` render and fireEvent |
| Go PostgreSQL integration (identity, academics) | `cd services/api; go test ./internal/integration -v` with `TEST_DATABASE_URL` set | Use a disposable database. Without the variable the tests SKIP and still report ok: check the output says PASS |
| Planner scoring, scheduler and syllabus parser | `cd services/api; go test ./internal/modules/planner -v` | Includes a 400-iteration randomised invariant test (no overlaps, inside availability, daily cap, minutes conserved) |
| Rooms unit tests (timer, hub, tickets) | `cd services/api; go test ./internal/modules/rooms -race` | Deterministic timer property test; hub tests cover isolation and slow consumers |
| Rooms end to end with real WebSocket | `go test ./internal/integration -run TestRoomsEndToEnd -v` (needs `TEST_DATABASE_URL`) | About 11 s |
| Assistant units (chunking, PDF, prompt, citations, provider clients) | `cd services/api; go test ./internal/modules/assistant -race` | Provider clients are tested against `httptest` servers only |
| Assistant end to end | `go test ./internal/integration -run TestAssistantEndToEnd -v` (needs `TEST_DATABASE_URL`) | Uses fake generator and embedder; the real providers have not been exercised |
| Coding Arena end to end (fake runner) | `go test ./internal/integration -run TestCodingEndToEnd -v` (needs `TEST_DATABASE_URL`) | Queue, limits, retries and isolation between students |
| Code-runner unit tests | `cd services/code-runner; go test ./...` | No Docker needed |
| Code-runner real isolation | `cd services/code-runner; $env:RUNNER_TEST_DOCKER="1"; go test ./... -v` | Needs Docker and the `python:3.12-alpine` and `node:22-alpine` images already pulled; about 15 s |
| Judge against the real runner | start the runner, then `go test ./internal/modules/coding -run TestJudgeAgainstRealRunner -v` with `RUNNER_URL` and `RUNNER_TOKEN` set | Skipped when either is unset |
| Insights engine units | `cd services/api; go test ./internal/modules/insights -v` | Pure functions with a fixed clock; no database |
| Career engine and validation units | `cd services/api; go test ./internal/modules/career -v` | Pure functions with a fixed clock; no database |
| Career end to end | `go test ./internal/integration -run TestCareerEndToEnd -v` (needs `TEST_DATABASE_URL`) | Validation, isolation, caps, status history, checklist and overview against PostgreSQL |
| Knowledge parser and validation units | `cd services/api; go test ./internal/modules/knowledge -v` | Pure functions; no database |
| Knowledge graph, links and down migrations | `go test ./internal/integration -run TestKnowledge -v` (needs `TEST_DATABASE_URL`) | Isolation, constraints, cycles, review, caps; the down script runs in a rolled-back transaction |
| Insights end to end | `go test ./internal/integration -run TestInsightsEndToEnd -v` (needs `TEST_DATABASE_URL`) | Seeds attempts, exams, study sessions and coding rows; uses the fake AI generator |
| Mobile bundle | `cd apps/mobile; npx expo export --platform android` | Verifies Metro can bundle the app |

Principles: test failure paths (database down, malformed responses, bad config), not only success. Phase gates require the
relevant tests to pass before moving on. WebSocket tests, tenant/ownership isolation tests and
code-runner isolation tests are added in the phases that introduce those features.

## Evolution Phase 2 slice A

- Go unit: self-graded kinds validate and grade; marks, time and hint bounds; collection input; the collection filter is parameterised.
- Go integration (PostgreSQL): `TestPracticeAdvancedEndToEnd` (kinds, constraints enforced by the database itself, collections, isolation between two students, session from a collection, hints, self-assessed answer) and `TestPracticeAdvancedDownMigration`.
- Contracts, web and mobile tests cover the new form fields, hint reveal and collection creation.
- Known test-hygiene issue: older integration tests close the pool in a `defer` before their `t.Cleanup` deletes their users, so their rows stay in `campusos_test`. The new test registers pool closing as a cleanup so it removes its own data.

## Evolution Phase 2 slice B

- Go unit (`modules/pyq`): paper splitting (sections, sub-parts, out-of-sequence numbers, marks formats), classification, similarity, topic mapping, analysis counts, same-year papers are not a cross-year pattern, practice set excludes questions already in the bank, forecast-wording guard, validation.
- Go integration (PostgreSQL): `TestPYQEndToEnd` (paste and document ingestion, nothing counted until confirmed, edits and student mapping protected from re-matching, foreign graph node refused, analysis observed vs suggestions, similar, isolation between two students, promote into the bank with graph link, deleting a paper keeps the bank question) and `TestPYQDownMigration`.
- Contracts and web tests cover paper validation, review, add-to-bank, and the separation of observed history from suggestions.
- Not measured: extraction accuracy on real papers. The heuristics are tested on constructed examples only; do not quote an accuracy figure until a labelled set of the student's own papers has been checked.

## Evolution Phase 2 slice C

- Go unit: time-limit validation, deadline and grace arithmetic, untimed sessions never expire, percent and 30-day filling, weakest-unit selection (minimum 3 answers), revision filter is parameterised SQL.
- Go integration (PostgreSQL): `TestPracticeTimedRevisionProgress` (server-side expiry by moving the session start back, grace period, revision pool shrinking after a right answer, progress totals, weak units, subject filter, isolation) and `TestTimedSessionsDownMigration`.
- Contracts and web tests cover the countdown arithmetic, the timed/revision start form, time-up behaviour and the progress page with its caveat. The web countdown ticking is checked once at render; a tick-by-tick test with fake timers is not written.

## Evolution Phase 8 slice A

- Go integration: `TestAccountSchemaDeletionGuarantees`, `TestAccountDeleteAndExport`, `TestPurgeRemovesOnlyOldRows`, plus audit assertions in the assistant, learning-sharing and coding tests. Unit: `TestAuditRetention`, `TestHSTS`, `TestHSTSOnlyInProduction`.
- Web `account.test.tsx` and mobile `account.test.tsx`: deletion needs a password, server field error shown, statement then sign-out, export is offered.

## Evolution Phase 8 slice B

One command runs everything: `scripts/verify.sh` (add `--drill` for the backup restore drill, `--no-db` to skip PostgreSQL tests, which is never a sign-off). It runs gofmt, vet, build and `go test -race` for the API, the code-runner checks, and JS typecheck, tests and web build. **It fails if any integration test was skipped** other than `TestJudgeAgainstRealRunner`, which needs a running code-runner with Docker images. The race detector runs only where a C compiler exists.

- `TestEveryRouteRequiresAuthentication`: all 213 protected routes answer 401 without credentials; the allow-list cannot go stale (each entry must be a real route). Mutation-checked by disabling the auth middleware.
- `TestMigrationRoundTrip`: on scratch databases, applies every `down` script newest first and requires the schema to equal migrations 0001 to 0011, then re-applies all and requires the original schema. Compares columns (type, nullability, default), constraints, indexes, functions and triggers; it does not compare data. Also fails if a migration after 0011 has no down script. Mutation-checked by commenting out one `DROP TABLE`.
- Config: placeholder secrets rejected in production but accepted in development; `TRUSTED_PROXY_CIDRS` parsing.
- Middleware: `ClientIP` (spoofing ignored from untrusted peers, multi-hop, malformed, IPv6) and per-client rate limiting behind a proxy.
- `scripts/restore-drill.sh`: dump, restore into a scratch database, compare every table's row count and the migration versions. Mutation-checked: a row added to the source after the dump makes it fail.
- CI additionally runs the code-runner tests and the restore drill, and fails on unexpected skips. These CI changes have not run on GitHub yet.

## Cross-tenant sweep (Evolution Phase 8)

`TestCrossTenantSweep` (see `docs/security-review.md` section 3): victim seeded in all 51 `user_id` tables, an unrelated attacker sends ~23,000 requests to all 213 routes with the victim's ids in path, query and body. Fails on any leak in a 2xx response, any 5xx, any change to the victim's data (per-table hashes), or any attacker row containing a victim id. 503 from an unconfigured AI or runner is ignored. Mutation-checked twice (see the review). Takes about 25 seconds.

## Evolution Phase 8 slice C

Not unit tests: measurements. `scripts/loadtest/run.sh` builds a scratch database with synthetic volume, starts the API on it, drives a 16-route read mix and prints per-route p50/p95/p99 and error counts; `LOAD_EXPLAIN=2` also captures the real plans of statements over 2 ms. Results and limits are in `docs/performance.md`; they are not asserted by any test, so a regression would not fail the build. The security review in `docs/security-review.md` says which claims are pinned by a test and which were only read.

## Phase 5 slice B tests
`TestOCRAndOriginals` (fake OCR provider: consent, confirmation, quota, page limit, bad reply saves nothing, isolation, deletion), OCR client unit tests with `httptest`, `TestOCRConfig`, web and mobile assistant OCR tests. The cross-tenant sweep and migration round-trip cover migration 0026. No real vision provider is exercised by any test.

## Fuzzing
Fuzz targets in `assistant/fuzz_test.go` and `docintel/fuzz_test.go`; `go test` runs the seeds only. Run `go test ./internal/modules/<pkg> -run '^$' -fuzz <Target> -fuzztime 60s` to explore. Crashers would be saved under `testdata/fuzz/` and become permanent regression tests (none found so far). `pdfbomb_test.go` and `TestChunkingWorstCaseInputsAreFast` cover resource exhaustion.

`pdfworker_test.go` builds the real worker and stand-in workers (timeout kill, crash, garbage and oversized output, environment isolation). The Linux rlimit check was run by hand in a container (not part of `verify.sh`).

`TestCrossTenantSweep`, `TestCrossTenantSweepAsRoomMember` and `TestCrossTenantReferences` (valid-body reference attacks with positive controls) run in the normal integration suite (~35 s together). See `docs/security-review.md`.
