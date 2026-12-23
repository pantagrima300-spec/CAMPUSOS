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
