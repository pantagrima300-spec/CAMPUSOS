# Implementation status

| Phase | Status |
| --- | --- |
| 0 Foundation | Complete (see gaps) |
| 1 Identity | **API, web and mobile screens complete.** Database paths verified against PostgreSQL; mobile not yet run on a device or emulator |
| 2 Academic Command Center | **API, web and mobile screens complete.** API and web verified against PostgreSQL and in a browser; mobile verified by tests and bundling only, never run on a device |
| 3 Smart Study Planner | **API, web and mobile screens complete.** API and web verified against PostgreSQL and in a browser; mobile verified by tests and bundling only, never run on a device |
| 4 Group Study Rooms | **API, web and mobile screens complete.** API and web verified against PostgreSQL, with a two-user browser walkthrough; mobile verified by tests (mocked fetch and WebSocket) and typecheck only, never run on a device |
| 5 AI Study Assistant | **API, web and mobile screens complete.** API verified against PostgreSQL with fake AI providers; web verified in a browser with no providers configured; mobile verified by tests and bundling only, never run on a device. **The real Anthropic and embeddings calls have never been run** (no key was used) |
| 6 PracticeLab foundation | **API, web and mobile screens complete for the foundation scope** (own question bank, sessions, attempts, bookmarks). API and web verified against PostgreSQL and in a browser; mobile verified by tests and bundling only, never run on a device. No questions are shipped; there is no coding arena (Phase 7) or analytics (Phase 8) |
| 7 Coding Arena | **Runner, API, web and mobile screens complete for the scope below.** Isolation verified with real Docker on this machine (fork bomb, memory bomb, infinite loop, no network, read-only filesystem); API verified against PostgreSQL with a fake runner and against the real runner; web verified in a browser against the real runner; mobile verified by tests and bundling only, never run on a device. Python and JavaScript only |
| 8 Analytics and Adaptive Learning | **API, web and mobile screens complete for the scope below.** Rule-based and explainable, not a trained model. API verified against PostgreSQL (including a fake AI provider); web verified in a browser against the real API on thin real data; mobile verified by tests and bundling only. **The real AI provider call has never been run** (no key) and the analytics have never been run on a large, real student history |
| 9 Career and Opportunities | **API, web and mobile screens complete for the scope below.** A tracker for the student's own DSA log, projects and applications with a rule-based "what to do next" list. It ships no listings, scrapes nothing and verifies no posting. API verified against PostgreSQL; web verified in a browser against the real API; mobile verified by tests and bundling only, never run on a device |
| 10 | Not started |

## Phase 9 delivered

Career: placement-preparation tracking and an application tracker, all student-entered (migration 0011, `internal/modules/career`, `/api/v1/career`).

- **DSA log:** problems with topic (16 fixed topics), difficulty, status (todo, attempted, solved, revisit), optional platform/link/notes. `solved_at` is set when an item first becomes solved and cleared if it goes back; re-saving a solved item does not move it. Self-reported: not linked to the Coding Arena.
- **Projects:** portfolio entries (summary, role, tech, repo/demo links, highlights, status, featured, start date). "Ways to strengthen" are plain checks (missing summary, tech, repository link or highlights; ideas are exempt from link and highlight checks). It is a checklist, not a quality score.
- **Opportunities:** internship, job, hackathon, scholarship, competition or other, each with a **required source label** (where the student found it), optional link, location and deadline. Status pipeline (saved, applying, applied, interview, offer, rejected, withdrawn, ignored); every change is recorded as a system-made history entry, `applied_at` is set the first time it reaches applied, and history entries cannot be deleted. The student can add online-assessment, interview and note events (and remove those, not status history).
- **Readiness checklist:** seven items the student ticks (resume, GitHub, LinkedIn, aptitude, CS fundamentals, mock interview, HR questions). Nothing verifies them.
- **Overview and "what to do next"** (at most 8, deterministic, each with a reason): interview or assessment within 3 days, deadline within 7 days for saved/applying items, missed deadline still open, follow-up after 14 days without an update on an applied item, start the DSA log, uncovered topics (at most 2), revisit and stale-attempt nudges, no projects, project gaps, no opportunities tracked, and one checklist item. DSA coverage is shown against 5 solved per topic, labelled a rule of thumb.
- **Limits per student:** 1000 DSA items, 50 projects, 500 opportunities, 100 events per opportunity, enforced under an advisory lock (409 `limit_reached`).
- **Web:** Career section (Overview, DSA, Projects, Opportunities) with filters, forms validated with the shared contracts, status change with note, history and events. **Mobile:** overview with checklist, DSA, projects and opportunities screens (add, change status, delete with a confirm step). Mobile cannot edit existing entries or set deadlines and events; that is on the website.

## Phase 9 verification

| Check | Result |
| --- | --- |
| Career unit tests (validation, URL schemes, source required, gaps, deadlines, follow-ups, events, checklist, cap and determinism, featured-project preference) | Pass |
| `TestCareerEndToEnd` against PostgreSQL: 401s, validation, DSA timestamps, isolation (another student's ids return 404 for every verb including events and status), caps, status history and `applied_at`, status history not deletable, checklist, overview, cascade on delete | Pass |
| Full `go test ./...`, `go vet`, `gofmt`, runner `go vet` | Pass |
| Contracts 123, web 87, mobile 14 + 73 tests; typecheck; web build; Expo exports for android and ios | Pass |
| Browser against the real API with the dev account: empty overview with honest notes; the form refused a missing source and then saved the opportunity, which then listed with its source | Pass |

## Phase 9 limitations

- **A tracker, not a job board.** CampusOS ships no listings, does no scraping or automatic discovery, and does not verify that a posting, deadline or company is real. "Opportunity discovery" is limited to the student's own search, filters, deadlines and follow-ups.
- Stored links are never fetched by the server (no preview, no checks). They are accepted only as http or https, shown as plain links that open in a new tab with `noopener noreferrer`.
- Recommendation thresholds (3, 7 and 14 days, 5 per topic, scores) are untuned choices made for clarity. There is no readiness score or placement prediction.
- The DSA topic list and the 5-per-topic target are rules of thumb, not a syllabus or an industry standard. Solved status is self-reported.
- No resume builder or export, no reminders or push notifications (Phase 10), no calendar sync, no pagination UI beyond the caps.
- Mobile screens were tested with mocked fetch and bundled, never run on a device. Behaviour with large amounts of real data is untested.

## Evolution Phase 1 (slice A): Knowledge Graph

Delivered (see `docs/evolution-audit.md` for the plan): migration 0012 with a manual down script (`migrations/down/`, not run by the migrator, tested inside a rolled-back transaction), `internal/modules/knowledge`, `/api/v1/knowledge`, contracts, and a web "Knowledge Graph" page.

- **Model:** nodes (unit, topic, subtopic, concept; optional link to a planner topic) and edges (CONTAINS, REQUIRES, RELATED_TO, FOLLOWS). Every node and edge stores origin (`student` or `extracted`), method, a heuristic confidence and a review status (`suggested`, `confirmed`, `rejected`). A database CHECK stops student-made items from being merely "suggested". Student-confirmed = status confirmed (origin keeps saying it was extracted).
- **Import:** pasted syllabus text becomes a suggested unit > topic > subtopic outline from visible cues only (Unit/Module/Chapter headings, numbering, indentation, semicolon lists). Confidence is 0.9 for headings, 0.7 for numbered or indented lines, 0.5 for plain lines: an **uncalibrated heuristic, not a probability**. Topics are linked to a planner topic only on an exact (case-insensitive) title match in the same subject. Re-importing adds nothing new.
- **Rules:** CONTAINS stays inside one subject, goes from a higher to a lower level, and a node has at most one live parent. CONTAINS, REQUIRES and FOLLOWS are acyclic (checked with a recursive query under a per-student advisory lock). REQUIRES and RELATED_TO may cross subjects. Rejecting a node rejects its relationships. Caps: 2000 nodes, 6000 edges, 300 per import.
- **Traversal:** recursive-CTE prerequisite chains (`confirmed` only by default, suggested on request), and a **possible prerequisite gap** report: a node whose linked planner topic is started while a confirmed prerequisite's linked topic is not started. It is a prompt to check, not a statement about knowledge. Prerequisites without a planner link are counted, not judged.
- **Not in slice A:** a drawn graph, attaching documents or practice questions (EXPLAINED_BY, PRACTISED_BY, ASSESSED_BY), extraction from uploaded files (needs the document pipeline), recommendations that use the graph, mobile screens, audit-log entries.

Verification: parser and validation unit tests; `TestKnowledgeGraphEndToEnd` (isolation for every verb, database constraints, cycles, one-parent rule, confirmed-only gaps, review cascade, bulk review, caps, deletion behaviour) and `TestKnowledgeDownMigration` against PostgreSQL; full Go suite, contracts 127, web 92, mobile 14 + 73, typecheck and web build pass. **The page was not checked in a live browser this time** (the session had to be signed in again), only by component tests with mocked fetch.

## Evolution Phase 1 (slice B): links, drawn graph, graph recommendations

Delivered: migration 0013 (`knowledge_links`, with manual down script), link, suggestion and recommendation endpoints, an SVG graph view and a node panel on the Knowledge Graph page.

- **Links:** the student attaches their own uploaded documents and practice questions to a node. A link is always student-made; composite foreign keys make links to another student's documents or questions impossible, and links disappear when the document, question or node is deleted (the document or question itself stays). The relation is derived, not stored: document = EXPLAINED_BY, question = PRACTISED_BY, or ASSESSED_BY when the question is marked as a previous-year paper question. Up to 100 links per node.
- **Suggestions:** computed on request, never stored. Whole-word match of the node title's significant words against question text, unit and tags, and against document titles and file names only (not document bodies). An item matches on the full phrase or on at least half of the title's words. Every suggestion shows the words that matched. It is a word match, not a semantic one: "queue" does not match "queues". Embeddings were not used.
- **Recommendations** (`GET /recommendations`, at most 8, deterministic, each with a reason): start a prerequisite before a topic that needs it (from the confirmed-only gap report), add practice questions for a confirmed topic with none linked, link notes for a confirmed topic with none. They describe the structure and what is linked, **not how well the student knows anything**; the page says so.
- **Graph view:** `layoutGraph` (contracts, pure, tested) places the CONTAINS outline left to right and draws other live relationships as curves; dashed means suggested. Rejected items and other-subject relationships are not drawn (the latter are counted and listed under Relationships). It adds no data the outline lacks.

Not done: attaching a question or document that the title match does not suggest (only suggested matches can be linked from the page, though the API accepts any of the student's own), document-body or semantic matching, drag-to-edit in the graph, mobile screens, audit-log entries, use of the graph by the planner or Insights, and a live browser check.

Verification: unit tests for matching, recommendations and layout; `TestKnowledgeLinksEndToEnd` (suggestions, derived relations, duplicates, cap, rejected node, isolation for every verb, database constraints, recommendations, cascades) and both down-migration tests against PostgreSQL; full Go suite, contracts 128, web 93, mobile 14 + 73, typecheck and web build pass.

## Phase 1 delivered

- API: register, login, refresh (rotation + reuse detection), logout, `/me`, display-name update, workspace upsert, university /
  department / programme catalog with student-added entries, audit log, per-route rate limits.
- Web: register, login, onboarding (search or add university, department, programme, semester, academic year), dashboard,
  route guards, session restore via HttpOnly cookie, sign out.
- Mobile (Expo): register, login, onboarding and dashboard with native stack navigation. The refresh token lives in
  `expo-secure-store` (device-only keychain class) and is persisted before the rotated session is exposed; a network or 5xx
  failure on launch keeps the student signed in with a retry, only a 401 clears credentials; sign out clears local credentials
  even if the server is unreachable.
- Contracts: identity, catalog and workspace schemas shared with the API tests' expectations (academic-year rule is duplicated
  in Go and TypeScript and tested on both sides).

## Phase 2 delivered

- API (`/academics`): subjects, weekly timetable, assignments with status, exams with optional marks, self-tracked attendance with "can miss / must attend" arithmetic, and one `/overview` for the home screen.
- Web: Academics section (overview, subjects, timetable, assignments, exams, attendance) linked from the dashboard.
- Mobile: Academics home (overview) plus Subjects, Timetable, Assignments, Exams and Attendance screens, opened from the dashboard.
- Contracts: Zod schemas for all of the above, mirroring the API rules, plus form helpers shared by web and mobile (`forms.ts`: validation to field errors, date/time conversion that rejects impossible dates such as 2026-02-31, attendance wording).

## Phase 3 delivered

- API (`/planner`): topics with computed priority, syllabus import from pasted text, availability and limits, deterministic weekly plan generation, session done/skip.
- Contracts: planner schemas, `explainPriority`, `mondayOf`, `nowLocal` helpers.
- Web: Planner section (This week, Topics, Availability) linked from the dashboard.
- Mobile: Planner (week view with generate, done, skip, undo, not-scheduled list), Topics (status, priority explanation, syllabus import, add, delete) and Availability (windows plus limits), opened from the dashboard.

## Phase 3 verification

| Check | Result |
| --- | --- |
| `gofmt`, `go vet`, full `go test ./...` with `TEST_DATABASE_URL` set (integration tests ran, not skipped) | Pass |
| Planner unit and property tests (priority bounds, scheduler hard constraints over 400 random cases, syllabus parser) | Pass |
| `TestPlannerEndToEnd` on PostgreSQL: isolation between two students, priority order, settings validation, generated plan respects availability, timetable classes, daily cap and non-overlap, planned + unscheduled minutes equal the estimate, regeneration keeps completed sessions | Pass |
| Contract tests 74, web tests 39, mobile vitest 14, mobile jest 23, typecheck all workspaces, web build | Pass |
| Mobile Phase 3: 11 new screen tests (34 jest total) covering availability gating, wall-clock plan generation, session done, priority explanation, status change, import, on-device validation, window overlap, save payload; both Expo bundles export | Pass (fetch mocked; never run on a device or emulator) |
| Browser walkthrough: import a pasted syllabus (9 added, 1 duplicate skipped), add a Monday 09:00-12:00 window, generate next week's plan, mark a session done | Pass (one run, Chromium-based pane) |

Property tests found one real defect (overlapping availability windows produced overlapping sessions); fixed by merging windows.

## Phase 4 delivered

- API (`/rooms`, `/blocks`, WebSocket `/rooms/{id}/events`): rooms (private by invite code, or discoverable within the owner's university), roles (owner, moderator, member), chat with history, tasks, resource links, server-authoritative shared timer, presence, reports, personal blocks, close room.
- Realtime: the WebSocket is read-only push, authenticated by a one-time 30 s ticket so the access token never appears in a URL. Events are persisted per room (`seq`, last 500 kept); clients replay with `?after=N` and get `resync` if the log was trimmed.
- Contracts: room schemas, timer helpers (`remainingSeconds`, `clockOffsetMs`), framework-agnostic reconnecting `RoomConnection`.
- Web: Rooms list/discover/join and a room page (timer, chat, tasks, members, links, settings). Mobile: equivalent Rooms and Room screens.

## Phase 4 verification

| Check | Result |
| --- | --- |
| `gofmt`, `go vet`, full `go test ./... -count=1` with `TEST_DATABASE_URL` (integration ran, not skipped) | Pass |
| Rooms unit tests with `-race` (timer property test, invite codes, hub tickets, broadcast isolation, slow consumer, kick, connection cap) | Pass |
| `TestRoomsEndToEnd` on PostgreSQL with a real WebSocket client (also with `-race`): non-member 404s, discovery scoping, permissions, timer identical across clients and frozen while paused, replay of missed events, resync after trim, rate limit, removal bans, audit rows, cascade delete | Pass |
| Contract tests 93, web 52, mobile vitest 14, mobile jest 48, typecheck all workspaces, web build | Pass |
| Browser walkthrough with two local test users: create, discover, join, live chat, live member count, shared timer showing the same countdown | Pass (partial: pause/resume, tasks, links and removal were covered by the integration test, not by hand) |

## Phase 4 limitations

- The hub is in memory and single-instance; several API replicas would need LISTEN/NOTIFY or Redis fan-out.
- Reports reach only the room's owner and moderators; there is no platform-wide moderation.
- Links only; no file sharing (belongs with Phase 5 uploads). No audio or video. No push notifications.
- A member removed from a room cannot be un-banned (no API or UI).
- Role checks read the database per request and are not locked against concurrent role changes.
- Mobile was never run on a device or emulator; its tests mock `fetch` and WebSocket.
- Row-level security is still not implemented; isolation is enforced in application queries.

## Phase 5 delivered

- API (`/assistant`): consent gate, document upload (PDF, .txt, .md; type detected from content, 8 MiB), page-aware chunking, optional embeddings, hybrid retrieval, conversations, five modes (ask, explain, hint, quiz, summarise), cited answers, reprocess, delete, chunk inspection, retrieval-only search.
- Honest degradation: with no `AI_API_KEY` questions return 503 `ai_unavailable` while upload and keyword search still work; with no `EMBED_*` settings retrieval is keyword-only and the UI says so.
- Answer integrity: sources are numbered; the server removes `[n]` markers that match no supplied source and reports how many; `basis` is `grounded` only if at least one valid citation remains; with no retrieved evidence and general knowledge not allowed the model is not called at all.
- Contracts and web: Assistant page (consent, upload, document list with excerpt viewer, search, chat with source panels and basis labels).
- Mobile: Assistant screen (consent, file picker via `expo-document-picker`, document list with excerpt viewer, reprocess and confirmed delete, search, conversations) and a chat screen (modes, level, general-knowledge toggle, tappable citations that open their source, basis labels).

## Phase 5 verification

| Check | Result |
| --- | --- |
| `gofmt`, `go vet`, full `go test ./... -count=1` with `TEST_DATABASE_URL` (integration ran) | Pass |
| Unit tests (with `-race`): chunker bounds, overlap, page integrity, Unicode, chunk cap; PDF extraction from a hand-built PDF; file-type detection; prompt keeps document text out of the system prompt and cannot close its tag; citation validation; rank fusion; Anthropic and embeddings clients against `httptest` servers (headers, body, batching, error mapping without leaking bodies); config rules | Pass |
| `TestAssistantEndToEnd` on PostgreSQL with fake generator and embedder: consent gate, upload validation (exe, empty, blank, binary, oversize 413, corrupt PDF, foreign subject), page numbers kept through reprocess, two-student isolation (404 and 422 on every route, model never called with another student's document), keyword and vector-only retrieval, citation dropping, basis labelling, no-evidence short-circuit, modes, provider failure (502/503, nothing saved, quota refunded), daily limit, delete cascade, consent revoke, account deletion | Pass |
| Contract tests 98, web tests 58 (6 new), mobile vitest 14 and jest 54 (6 new: consent, file rejection and multipart upload, asking with a citation that opens its source, basis labels, provider-not-configured, confirmed delete), typecheck, web build, both Expo bundles export | Pass (mobile: fetch and the file picker are mocked; never run on a device or emulator) |
| Browser walkthrough with no AI keys: consent, real multipart upload through the Vite proxy, "keyword search only" notice, search returned the excerpt, Send disabled with an explanation | Pass |

## Phase 8 delivered

Insights: analytics, recommendations, learning paths and an optional AI explanation, computed on read from what the student already entered. No new tracking tables (migration `0010` only logs AI uses for a daily quota). Module `internal/modules/insights` (pure engine `engine.go`, store, handlers), contracts `insights.ts`, web `features/insights`, mobile `features/insights`. Also added a `topic_id` filter to PracticeLab sessions so "practise this topic" really is that topic.

- **Skills:** a skill is a planner topic when questions are linked to one, otherwise the question's unit (or "General"). Per skill: attempts, accuracy with a Wilson 95% range, level (needs 5 attempts: strong at 80%+, developing at 60%+, otherwise weak, else "not enough data"), trend (last 14 days against earlier, only when both have 4+ attempts and differ by 10 points), last practised and a review-due flag (expanding gaps of 2, 5 and 14 days for weak, developing and strong; 3 when ungraded), median seconds (client-reported).
- **Recommendations** (at most 8, 3 per subject): weak skill, declining skill, review due, not enough data, exam within 14 days with no practice, unstudied planner topics before an exam, a coding problem with 3+ failed submissions, low study-plan consistency, or an empty bank. Scores are multiplied up to 3x when the subject's exam is within 14 days. Each carries the evidence in words and an action that opens the right screen or starts a targeted practice session.
- **Learning path** per subject: study unfinished topics (in progress first, then by planner order), practise weak skills, ungraded skills, developing skills, then review stale strong skills. Capped at 12 steps. Minutes are suggestions (planner estimate for topics, 20/15/15/10 otherwise), not measurements.
- **AI explanation** (optional): a short plain-language summary of the figures. Needs a configured provider, the student's existing assistant consent, and a daily quota (10). It receives only subject and skill names, counts, levels and recommendation text; question text, notes, code, problem titles and names are not sent (tested).

## Phase 8 verification

| Check | Result |
| --- | --- |
| Engine unit tests: Wilson intervals, level gating, trend windows (incl. the exact-10-point float edge case this found), review intervals, exam urgency, per-subject cap, determinism over 20 runs, path ordering and cap, empty and thin data | Pass |
| `TestInsightsEndToEnd` against PostgreSQL: seeded attempts, exam, study sessions and coding submissions; judge errors excluded; isolation between students (404 for another student's subject); AI consent, quota (including failures), per-student quota, and no private text in the prompt | Pass |
| `TestPracticeEndToEnd` extended with the topic filter | Pass |
| Full `go test ./...`, `go vet`, `gofmt` | Pass |
| Contracts 117, web 82, mobile 14 + 69 tests; typecheck; web build; Expo exports for android and ios | Pass |
| Browser against the real API with the real dev account (thin data): honest "too few answers", no invented percentages, nudge to practise, path from real planner topics, "Start practice" created a real session | Pass |

## Phase 8 limitations

- **Rule-based, not machine learning.** Thresholds (5 attempts, 80/60%, 14-day windows, 10-point trend, review gaps, score weights) are chosen for explainability and were **not tuned or validated** against learning outcomes. The review gaps are a Leitner-style rule, not a fitted memory model. Do not read the levels as measurements of ability.
- **Only your own data.** Questions are written and self-graded (short answers) by the student, so accuracy reflects the question bank's quality and honesty. Seconds per question are client-reported. Exam marks are as entered.
- **No prediction.** There is no predicted score, grade or rank, and nothing compares you with other students.
- A subject with no practice questions does not appear in analytics at all, so an upcoming exam in such a subject produces no recommendation (add questions to include it). Skills split by topic link or unit label, so the same material labelled two ways is two skills. Coding problems have no subject, so coding insights are overall only.
- The AI explanation is unverified output: it is labelled as such, limited to the given figures by instruction only (not enforced), and counted against a quota even when the provider fails. The real provider has not been called.
- Analytics are recomputed on every request (about a handful of aggregate queries); fine for one student's data, not load-tested. No history of past reports or charts over time.
- Mobile never run on a device.

## Phase 7 delivered

Coding Arena. Students write their own problems (statement, difficulty, time and memory limits, up to 30 test cases) and solve them in a plain code editor in Python or JavaScript. **Run** executes the code on the student's own input; **Submit** judges it against every test. Submissions are queued in PostgreSQL; a worker in the API process claims them (`FOR UPDATE SKIP LOCKED`, lease with heartbeat, three attempts) and calls the separate `services/code-runner` service, which runs each program in a throwaway Docker container. The API, not the runner or the client, compares output (CRLF normalised, trailing whitespace and trailing blank lines ignored, otherwise exact). Judging stops at the first failing test. Verdicts: accepted, wrong answer, time limit, memory limit, output limit, runtime error, judge error. A sandbox or runner failure is retried and, if it persists, reported as a judge error, never as a wrong answer. Per-student limits: 3 queued or running, 300 per rolling day, 100 problems. Migration `0009`, module `internal/modules/coding`, contracts `coding.ts`, web `features/coding`, mobile `features/coding`, service `services/code-runner`.

## Phase 7 verification

| Check | Result |
| --- | --- |
| Runner unit tests (flags, validation, marker parsing, output caps, token auth) | Pass |
| Runner real-Docker isolation tests (`RUNNER_TEST_DOCKER=1`): python and node, runtime and syntax errors, infinite loop, sleep, memory bomb, output flood, fork bomb, no network, read-only root with uid 65534 and no host paths, `noexec` scratch, no leftover containers | Pass (about 15 s) |
| API unit tests (output comparison, validation, judge with a scripted runner) | Pass |
| `TestCodingEndToEnd` against PostgreSQL with a fake runner: validation, isolation between students, caps, queue and daily limits, accepted / TLE / crash / wrong answer, retries of infrastructure failures, stale-lease reclaim, history kept when a problem is deleted | Pass |
| `TestJudgeAgainstRealRunner` (`RUNNER_URL`, `RUNNER_TOKEN`): both languages, wrong token rejected, wrong answer with skipped tests, time limit, runtime error, memory limit | Pass |
| Config tests for `RUNNER_*` and `CODE_*` | Pass |
| Full `go test ./...`, `go vet` | Pass |
| Contracts 111, web 77, mobile 14 + 65 tests; typecheck; web build; Expo exports for android and ios | Pass |
| Browser against the real API and runner: create a problem with two tests, submit a wrong solution (expected vs actual shown, second test skipped), a correct one (2/2), an infinite loop (time limit, 2010 ms); history lists all three | Pass |

## Phase 7 limitations

- **Python and JavaScript only.** C, C++ and Java need a compile step and are not supported.
- **Problems are only the student's own.** CampusOS ships none and there is no sharing or curated set. Because the author sees every test there are no hidden tests; a wrong expected output written by the student yields a wrong verdict.
- **Isolation was verified with Docker Desktop on this machine only.** Docker is not a hardened multi-tenant boundary and its socket is root-equivalent: a production deployment needs the runner on its own host or VM, a private interface, TLS, and ideally gVisor or a microVM runtime. None of that is set up here, and the runner is not part of CI by default.
- One runner with fixed concurrency (default 2); no autoscaling. Timing has about 10 ms resolution and includes interpreter start-up, so limits are approximate.
- The editor is a plain text area: no syntax highlighting or autocomplete. No problem editing on mobile (add, delete only). No code or output search.
- Source is limited to 16 KiB, stdin and expected output to 20000 characters each.
- Mobile was never run on a device or emulator.

## Phase 6 delivered

PracticeLab foundation: a per-student question bank (multiple choice, numerical with tolerance, short answer) organised Subject > Unit > Question, with optional planner topic, difficulty, tags, source kind (own, previous-year with exam year, textbook, other), explanation and bookmarks; practice sessions drawn by filter (subject, unit, type, difficulty, source, year, tag, bookmarked) with random or "needs work first" order; server-graded answers; answers and explanations hidden until answered; per-session summary and history. Migration `0008`, module `internal/modules/practice`, contracts `practice.ts`, web `features/practice`, mobile `features/practice`.

## Phase 6 verification

| Check | Result |
| --- | --- |
| Go unit tests (validation, grading incl. tolerance and float noise, answer hiding, parameterised filters) | Pass |
| `TestPracticeEndToEnd` against PostgreSQL: validation, cross-student isolation (questions, sessions, answers, reveal, bookmarks, foreign subject/topic), filters, facets, edit, answer-hiding on raw JSON, one answer per question, completed-session lock, needs-work ordering, cascade deletes | Pass |
| Full `go test ./...` | Pass |
| Contracts 105, web 72, mobile 14 + 60 tests, typecheck | Pass |
| Browser against the real API: add a question, start a session, answer wrongly, see the correct answer and explanation | Pass |
| Mobile (Jest only): empty bank, failed start, session with MCQ and self-assessed short answer to summary, on-device validation | Pass |

## Phase 6 limitations

- **The platform provides no questions, and "previous-year" is a label the student types**; nothing is verified, sourced or checked for copyright. "Department-specific structures" are interpreted as the Subject > Unit hierarchy plus type-specific fields (numerical answers with tolerance for engineering subjects); the workspace department is stored on each question for future sharing but is unused.
- Short answers are self-assessed (honour system). Seconds per question are measured by the client and unverified.
- Explanations are only what the student writes; AI-generated explanations and question generation from documents are not built (they belong with Phase 8 AI integration).
- A student can only practise questions in their own bank: no sharing, no room practice, no import from files. No question editing on mobile (add, bookmark and delete only), and the mobile form uses four fixed option slots.
- Attempts are one per question per session; there is no timer, no per-topic analytics, no spaced repetition or recommendation (Phase 8). The question list shows the newest 100 and has no pagination UI.
- Deleting a question deletes its attempt history. Editing a question keeps earlier results as graded at the time.
- Question text is not rendered as Markdown or LaTeX; formulas must be written as plain text.

## UI redesign (web): Figma Make "CampusOS Student Workspace"

Web now follows the supplied Figma design: DM Sans / Manrope (self-hosted), sidebar + top bar + mobile bottom tabs (`AppShell`), page headers, violet palette, and a light/dark theme (`lib/theme.tsx`, class on `<html>`, saved in `localStorage["campusos.theme"]`, follows the system until the user chooses). Verified: typecheck, 67 web tests, build, and a programmatic WCAG AA contrast audit of 7 routes in both themes (no failures); visual check at desktop and 375px widths.

Limitations:
- **Mobile** uses the same palette and a light/dark theme (`apps/mobile/src/theme.tsx`: `ThemeProvider`, `useTheme`, `makeStyles`; follows the device until the student taps the toggle on the dashboard, choice stored in SecureStore). Not done on mobile: DM Sans/Manrope fonts (system font is used), the sidebar/bottom-tab layout (stack navigation is unchanged), and any run on a real device or emulator; only Jest, typecheck and Expo bundle exports were run. Dark mode on mobile was not inspected visually and was not contrast-audited.
- The design's search, notifications and sample figures (names, study hours) are not reproduced: there is no backend for them and they would be fabricated data. Unbuilt modules (PracticeLab, Placement, Opportunity Hub) appear disabled as "Coming later".
- Contrast was audited on the routes with data in a dev account; empty/error states and onboarding/auth screens were not audited. Dark mode was not checked on every screen by eye.

## Phase 5 limitations

- **The real model and embedding providers were never called.** The Anthropic Messages client and the OpenAI-compatible embeddings client are tested only against local fake HTTP servers. Answer quality, latency and cost are unmeasured, and retrieval quality has no evaluation set yet.
- Mobile uploads use React Native's `{uri, name, type}` file part, which Jest's FormData cannot represent; the test asserts the arguments passed to `FormData.append` and that no JSON Content-Type is sent, but a real upload from a device or emulator has never been run. The picker is mocked.
- Citations show which excerpts the answer used, not that the answer is correct; the model can still misread a source. The UI says to check important claims.
- Relevance is not thresholded unless `EMBED_MIN_SIMILARITY` is set (default 0), because nearest-neighbour search always returns something and a sensible value depends on the embedding model. Without it the model decides whether weak excerpts answer the question.
- Keyword search uses English stemming and OR matching; other languages work poorly without embeddings.
- Embeddings have no ANN index (the dimension is configurable); each search scans one student's chunks. Fine for tens of documents, not for large libraries.
- Processing is synchronous inside the upload request (limits: 8 MiB, 300 PDF pages, 2 MiB of text, 600 chunks, 50 documents). No job queue, no OCR, no DOCX or slides.
- The original file is not stored (no object storage yet); only extracted text and chunks are. Upload scanning for malware is not done; the file is parsed, never executed, and the PDF parser's panics are recovered.
- Reprocessing replaces chunks, so earlier answers keep their text but lose their source links; the UI says so.
- Conversation memory is the last six turns; no long-term memory.
- The syllabus-to-topics helper from the spec is not built here (the planner's pasted-text import still works).
- Token counts are stored per answer but there is no cost dashboard; the per-student daily question limit is the only cost control.
- Document text is sent to third-party providers when configured: review their retention terms before real use, as noted under Security.



- Mobile planner has no topic edit form (add, status change and delete only) and uses typed HH:MM times rather than a picker.
- Syllabus input is pasted text only; no file upload or extraction (belongs with Phase 5 documents).
- Priority weights are fixed constants and unvalidated assumptions; "configurable" currently means editing code.
- Done topics are never scheduled, so spaced revision of finished topics is not planned; the revision term applies to in-progress topics only.
- Deadline and exam urgency is per subject (nearest unfinished assignment or upcoming exam), not per topic.
- No context-switch minimisation or learning-effectiveness model; the schedule is a greedy heuristic, not an optimum.
- Times are wall-clock with no time-zone conversion; undoing a completed session does not revert the topic's status.
- Briefly after marking a session done the web "Not scheduled" list can show a stale reason until the refetch lands.

## Phase 2 verification

| Check | Result |
| --- | --- |
| Go unit tests: attendance maths (table plus an exhaustive consistency check against the definitions), validation for every input type | Pass |
| Go + PostgreSQL integration (`TestAcademicsEndToEnd`): two students; create, validate, duplicate; cross-user read, update and delete give 404; attaching rows to another student's subject gives 422; assignment completion timestamps; marks limits; attendance upsert; summary maths over HTTP; overview; cascade on subject delete; unauthenticated 401 | Pass |
| Contract tests: 54 total (35 new, including the shared form helpers) | Pass |
| Mobile screen tests (jest-expo): 23 total, 12 new (overview, subject validation and defaults, server rejection banner, timetable guard and time validation, impossible-date refusal, due-instant payload, assignment status, attendance display and marking, previous-day marking, future-day blocked) | Pass (fetch mocked) |
| Mobile Metro bundles: Android 957 modules, iOS 962 modules | Pass |
| Web tests: 29 total (10 new: overview, subject validation and defaults, server error display, timetable guard and time validation, assignment status, attendance display and marking, wording of every attendance status) | Pass |
| Web production build; TypeScript typecheck (all workspaces) | Pass |
| Manual browser run against the live API and Postgres (Chromium pane): add subjects, validation error, add a Tuesday class, mark attendance on three dates; overview shows today's class as present and the attendance warning with the correct "next 5 classes" figure | Pass (one run; the assignments and exams screens were exercised by component tests only, not by hand) |

A bug found by the integration test and missed by the unit tests: `decode` bound `Validate` as a method value before the JSON was read, so every create was validated against an empty struct. Fixed by passing method expressions; the integration test now covers it.

## Phase 1 verification

| Check | Result |
| --- | --- |
| `gofmt`, `go vet`, Go unit tests (config, auth, catalog, profile, router, middleware) | Pass |
| TypeScript typecheck (web, mobile, contracts) | Pass |
| Web tests: 21 (guards, login, register, session refresh, status) | Pass |
| Contract tests: 19 (includes the shared academic-year helper) | Pass |
| Mobile logic tests (vitest): 14 (token store, single-flight refresh, rotation persistence, offline vs 401 handling) | Pass |
| Mobile screen tests (jest-expo + Testing Library): 11 (validation, server field errors, generic login failure, secure-store writes, session restore, onboarding redirect, dashboard label, rejected-token logout, offline retry) | Pass (fetch mocked; these do not prove the real API contract, the integration test and web walkthrough do) |
| Mobile Metro bundles (`expo export`) Android 946 modules, iOS 951 modules | Pass |
| Web production build | Pass |
| **PostgreSQL** (pgvector/pg16 in Docker): migrations `0001`-`0003`, composite-FK rejection, `internal/integration` end-to-end test (register, duplicate email, login, catalog, onboarding, FK mismatches, user isolation, refresh rotation, reuse detection, logout, audit rows) | Pass |
| Manual browser walkthrough against a live API and Postgres: anonymous redirect, form validation, register, add university/department/programme, invalid semester blocked, save workspace, dashboard, reload restores session via HttpOnly cookie (JS sees no cookies or storage), sign out revokes session, wrong password shows one generic error, correct login, audit rows and Argon2id hash present in the database | Pass (one run, Chromium-based pane only; not repeated on other browsers or mobile widths) |
| API Docker image, GitHub Actions | Not run (the `db` Compose service is verified) |
| Mobile app launch on a device or emulator | **Not run.** Layout, keyboard handling and real SecureStore behaviour are unverified |

Local note: port 5432 was blocked by Windows on the development machine, so `.env` sets `POSTGRES_PORT=55432`. Tests use a separate
`campusos_test` database.

The walkthrough left a test account (`walkthrough@example.test`) in the local dev database only.

## Known limitations

- Mobile Phase 2 has no edit forms (add and delete only), no date or time picker (dates are typed as YYYY-MM-DD and HH:MM, validated on the device), and has not been run on a device or emulator.
- Attendance allows one record per subject per day; the web UI does not show which status is already recorded for the chosen date.
- Overdue and "due soon" use the server clock; due times are stored as instants and shown in the browser's time zone.
- No PostgreSQL Row-Level Security yet (see security.md). The web UI has no edit form for timetable slots, assignments or exams (delete and re-add); the API supports PUT.
- Mobile has not been launched on a phone or emulator; push notifications and deep-link routes are not implemented.
- React is pinned to exactly 19.3.0 (root `overrides`, web, mobile) and `react-test-renderer` to 19.3.0. Two React copies in a
  monorepo cause "Invalid hook call" in the mobile app; React Native requires a matching renderer version. Revisit when upgrading Expo.
- Android release builds block cleartext HTTP, so a production build needs an HTTPS API URL.
- No email verification, password reset or account deletion yet.
- No test covers the web refresh-cookie flow end to end through a real browser, nor CORS with credentials across origins.
- The per-student cap on added catalog entries is checked before inserting, so two simultaneous requests can exceed it slightly.
- Catalog entries added by students are visible to all students and are not moderated; a report and review mechanism is not built.
- The Knowledge Graph screen exists on the web only; the mobile app has no knowledge-graph feature.
- The mobile icons and splash image in `apps/mobile/assets` are the default Expo template artwork, not CampusOS branding.
- Changing the email, changing the password and resetting a forgotten password are not implemented (the API only supports `PATCH /me` for the display name, and the web has no screen for it).
- A study session dated after the student's local today cannot be marked done (API returns 422; the web and mobile buttons are disabled). Sessions of earlier days can still be marked done.

## Evolution Phase 2 (slice A): question kinds, marks, hints and collections

**Built and tested** (Go unit + PostgreSQL integration, contracts, web, mobile):

- New question kinds `long`, `conceptual`, `interview`, self-assessed exactly like `short` (the student reads the model answer and judges their own attempt; this is an honour-system judgement, never a server grade). `mcq` and `numerical` stay server-graded.
- Optional `marks` (1-100), `estimated_minutes` (1-240, the student's own estimate) and up to 3 `hints` per question. Session responses carry only `hint_count`; each hint is fetched one at a time (`GET /sessions/{id}/questions/{qid}/hints/{n}`), so a hint cannot leak the next one.
- Personal collections (max 50 per student; name unique case-insensitively; a question can be in several). A collection can filter the bank and start a practice session. Deleting a collection never deletes questions.
- Web: question form (marks, time, hints, new kinds), hint reveal in sessions, a collections panel and per-question collection picker in the bank, collection filter on the bank and the session start form. Mobile: new kinds, marks/time/hints in the add form and hints/marks in the session screen.
- Migration `0014_practice_advanced` with a manual rollback in `migrations/down/` that refuses to run while questions of the new kinds exist (it never deletes student data).

**Limitations (honest list):**

- Hint use is not recorded, so it does not yet affect any statistic.
- No `programming` kind in the bank: programming practice stays in the Coding Arena (language expansion is a later slice).
- Mobile has no collections screens yet (it shows and practises the new kinds, marks and hints).
- Marks and estimated time are student-entered and are not used for scheduling or scoring yet.
- Not done in this slice: PYQ paper ingestion and intelligence, timed practice, revise-incorrect sets, progress tracking (slices B and C).
- No live browser check was done for this slice (the browser pane needs a signed-in session).

## Evolution Phase 2 (slice B): past-paper (PYQ) intelligence

**Built and tested** (Go unit + PostgreSQL integration, contracts, web):

- **Ingestion.** The student pastes a paper's text, or picks one of their own uploaded documents (its already-extracted text is reused; there is no OCR, so a scanned paper with no text layer yields nothing). Questions are split by numbering (`1.`, `Q1`, `2)`), sections and instruction lines are skipped, sub-parts `(a)(b)` stay inside their parent, an out-of-sequence number is treated as a continuation. Marks are read from `[5]`, `(5 marks)`, `5M`. Limits: 120 KB of text, 200 questions per paper, 60 papers and 3000 extracted questions per student.
- **Classification** into mcq / numerical / short / long / conceptual by wording, marks and option lines. It is a labelled guess ("guessed" in the UI); the student can change it.
- **Topic mapping** to the student's own **confirmed** Knowledge Graph nodes by whole-word title match (reusing the Phase 1 matcher). The score is an uncalibrated heuristic. A mapping the student chose is never overwritten by re-matching. With no confirmed graph nodes nothing is mapped, and the page says so.
- **Review before counting.** Every extracted question starts as "to review". Only confirmed questions enter the analysis. Questions can be edited, re-typed, re-mapped, confirmed in bulk or discarded.
- **Similarity** is lexical (Jaccard overlap of word sets), only across different papers, and is labelled as shared words, not meaning.
- **Analysis**, in two clearly separate parts. *Observed in your uploaded papers*: questions per topic with years and marks, question-type mix, similar questions that appear in two or more different years. *Suggestions (not findings)*: confirmed topics with no question in the papers (with a reminder that this may only reflect which papers were uploaded) and a practice set of unadded questions whose reasons only state what was observed. The response carries a fixed notice that the counts are not official and not a forecast.
- **Add to bank.** A paper has no answers, so the student writes them; the question joins the bank as a previous-year question (year and paper title set from the paper) and is linked to its graph node. Deleting a paper keeps bank questions made from it.
- Web: Past papers tab (add paper, review, analysis). Migration `0015_pyq` with a manual rollback.

**Limitations (honest list):**

- Extraction is heuristic. Papers with two-column layouts, tables, equations, unusual numbering or scanned pages will be split badly; that is why the student reviews everything. No accuracy figure has been measured on real papers, so none is claimed.
- Topic mapping is word overlap only: it misses synonyms and can match a common word. No semantic or embedding matching yet.
- Frequencies describe the papers uploaded, which may be few and unrepresentative; the UI says so and never calls a topic "likely" or "important".
- Similarity is capped at 1500 confirmed questions per subject for the recurring-question search.
- No mobile screens for past papers yet. Timed practice, revise-incorrect sets and progress tracking (slice C) and the Coding Arena languages are not built. No live browser check (needs a signed-in session).

## Evolution Phase 2 (slice C): timed practice, revision sets, progress

**Built and tested** (Go unit + PostgreSQL integration, contracts, web; mobile fixtures updated):

- **Timed sessions.** `time_limit_minutes` (1-180, 0 = none) on `POST /practice/sessions`. The deadline is `created_at + limit` on the **server** clock; answers after it (plus a 5-second grace for network delay) are refused with 409 `time_up`, enforced in the API and again in the insert statement. Finishing a session is always allowed. The session response carries `deadline`, `server_time` and `expired`, so the web countdown is measured from the server's reading, not the device clock. The clock keeps running if the student leaves (no pause).
- **Revise what you got wrong.** `needs_revision` draws only from questions whose most recent attempt was wrong; the start form shows the count (`needs_revision` in `/facets`). A later right answer removes the question from the pool.
- **Progress** (`GET /practice/progress?subject_id`, web "Progress" tab): answers given, accuracy over all answers, "right last time" per question, days practised in the last 30 (UTC days), answers per day, per-subject and per-type accuracy, units with the lowest accuracy (only units with at least 3 answers), a "Practise what I got wrong" button. Every response carries a caveat that the figures are estimates from the student's own answers and not verified knowledge.
- Migration `0016_timed_sessions` with a manual rollback.

**Limitations (honest list):**

- Accuracy on few answers is noisy; the page says so and hides units under 3 answers, but it applies no statistical correction or confidence interval.
- Self-assessed (written) answers are the student's own judgement; times are reported by the device and are not verified.
- A timed session cannot be paused, and a question left unanswered counts as unanswered, not wrong.
- No mobile timer, revision toggle or progress screen yet. No live browser check (needs a signed-in session).
- **Not done in Phase 2:** Advanced Coding Arena languages (C++, Java, Go). They need new sandbox images, which means new downloads that need your permission first; the runner is also unchanged and hidden tests remain hidden as before. Programming questions in the bank, mobile for slices B and C, and audit-log entries are also open.

## Evolution Phase 2 (mobile): parity for slices A, B and C

React Native screens in `apps/mobile/src/features/practice/`, using the same endpoints and contracts as the web app:

- **Start form**: collection picker, time limit (minutes, 0 = none) and "only questions I last got wrong" toggle.
- **Session**: a countdown driven by the server's clock (`secondsLeft`), a time-up banner, and no further answering once the session has expired. The server remains the authority (409 `time_up`).
- **Progress** (`ProgressScreen`): overall, by subject, by type, weak units, last 30 days, with the "estimated, not verified knowledge" statement and a one-tap revision session.
- **Collections** (`CollectionsScreen`) and a per-question collection picker in the question bank.
- **Past papers** (`PapersScreen`, `PaperScreen`): paste text, confirm/unconfirm, change topic, promote to the bank, discard, bulk review, re-run topic matching, and an analysis that keeps "Observed in your uploaded papers" apart from "Suggestions (not findings)".

Tests: `apps/mobile/src/test/practice2.test.tsx` (7). Mobile total 81; contracts 139, web 106. `tsc` is clean and the Expo android and ios exports succeed.

Limitations: no run on a device or emulator (jest and bundling only); the countdown is tested at render, not by ticking; paper input is pasted text only (no file picker or OCR); topic-matching and question-splitting accuracy is unmeasured.

## Evolution Phase 3 (slice A): confidence capture and an explainable "what next" selector

Built: migration 0017 (optional per-answer confidence 1-3); `GET /adaptive/next` and `POST /adaptive/session` (package `internal/modules/adaptive`: pure `Rank` plus a PostgreSQL snapshot store, wired in `server.go` and `cmd/api/main.go`); `CreateSessionFromQuestions` in the practice store; contracts `adaptive.ts` and `confidence` on answers/results; web "Suggested next" panel on PracticeLab and a "How sure are you?" rating on each question (optional), with feedback when a very sure answer was wrong or a right answer was a guess.

How it decides: hand-set points per reason (table in `docs/api-spec.md`), from the last answer and its confidence, review interval, weak-topic evidence (Wilson interval, at least 3 answers), confirmed prerequisite edges and difficulty fit. Every point is shown to the student as a sentence. It reuses the same Wilson-interval idea as the Insights baseline.

Tests: 7 unit tests (`adaptive_test.go`: ordering, confidence effect, review intervals, prerequisite gap, score = sum of reasons and determinism, no over-claiming wording, difficulty fit), 1 integration test (`TestAdaptiveNextAndConfidence`: confidence validation and echo, graph-aware ordering, session from recommendations keeps order, validation, another user sees nothing), 4 contract tests, 4 web tests.

Limitations (honest):
- The weights are judgements, **not fitted or validated**; nothing here shows the order improves learning. Slice C (offline evaluation harness) is where that is measured, and until then no effectiveness claim is made.
- No mastery estimate, BKT or IRT yet (slice B decides, from data volume, whether any is justified; with a single student's few answers they likely are not).
- Questions with no confirmed graph link get no topic or prerequisite reasons. Only direct prerequisites are used, not transitive ones.
- Spaced repetition is a fixed three-step interval, not a learned schedule.
- Mobile screens for confidence and suggestions are not built yet ("Phase 3 mobile").
- Not exercised in a live browser.

## Evolution Phase 3 (slice B): spaced-repetition schedule and topic estimates

Built: `schedule.go` (SM-2-style stateless schedule from the full attempt history; replaces slice A's fixed 1/3/7-day intervals), `Estimates` and `GET /adaptive/topics` (recency-weighted Beta estimate with an approximate 95% interval, shown only with at least 3 effective answers), `due_for_review` on `/next`, contracts, and web "Topic estimates" panel plus a due count. No new migration (the schedule is computed from existing attempts, so it cannot drift from the data). Methods, assumptions and the reasons BKT and IRT were **not** built are in `docs/adaptive-methods.md`.

Tests: 6 new unit tests (schedule growth/reset/floor/determinism, history-aware ranking, cautious estimates, recency discount, wording), integration additions (topics endpoint, due count, isolation, validation), 3 contract tests, 1 web test.

Limitations: SM-2 constants and the 30-day half-life are conventions, not fitted or compared; the estimate ignores question difficulty and memorisation of repeated questions; the interval is a normal approximation; topic estimates need confirmed graph links; no effectiveness or calibration measurement yet (slice C); mobile not built.

## Evolution Phase 3 (slice C): offline evaluation harness

Built: `evaluate.go` and `GET /adaptive/evaluation` (confidence calibration with Wilson ranges, walk-forward Brier test of the topic estimate against a running-accuracy baseline, review-timing check, coverage, descriptive trend, engagement; verdicts withheld below 30 scored answers or 5 answers per confidence level; an explicit "not measured" list), web page *PracticeLab > Evaluation*, contracts; `sim.go` and `cmd/adaptive-eval` (seeded simulation of random, oldest-first and adaptive policies over 30 seeds and three workloads, paired differences with t-intervals, and an interval-coverage check on known truth). Results and their interpretation: `docs/adaptive-evaluation.md`.

Findings that changed nothing in the product but should be known: the adaptive order beats random but only marginally beats a simple oldest-first policy in the simulation, it trades coverage for retention at low daily budgets, and the topic interval under-covers at small samples. A Wilson replacement was tried and rejected.

Tests: 8 new unit tests (reproducibility, equal budgets, hand-checked statistics, paired comparisons, interval coverage, evaluation cases, wording), integration additions, contract and web tests.

Limitations: simulation results depend on a model we wrote and are partly circular; no real-student results exist; relevance and learning improvement are not measured; mobile not built. Phase 3 is otherwise complete.

## Evolution Phase 3 (mobile): parity for slices A, B and C

React Native, same endpoints and contracts as web (`apps/mobile/src/features/practice/`): optional "How sure are you?" rating on each question (sent as `confidence`, with feedback for a very sure wrong answer and a lucky guess); "Suggested next" with every reason and a due-for-review count, and "Practise these N" (starts an adaptive session); "Topic estimates" with ranges and an explicit "not enough answers" state; an Evaluation screen (`EvaluationScreen`) showing calibration, the estimate-versus-baseline test, review timing, coverage, trend, engagement and the "what this does not measure" list, all with sample sizes.

Tests: `apps/mobile/src/test/practice3.test.tsx` (7). Mobile total 88; `tsc` clean; Android and iOS Expo exports succeed.

Limitations: not run on a device or emulator (jest and bundling only); the same limits as the web slices apply (unvalidated weights, small-sample estimates, no real-student results).

## Evolution Phase 4 (slice A): optimisation lab foundation

Built (package `internal/optlab`, command `cmd/optlab`, no database, API or UI yet): shared problem model; hard constraints enforced by a decoder and re-checked by an independent validator; a six-part weighted soft objective; random-key encoding shared by all search algorithms; the shipped greedy scheduler as baseline, a deadline-aware greedy, random search, and a real-coded genetic algorithm, all under an equal evaluation budget; a seeded synthetic instance generator with four workloads; a reproducible experiment runner with paired comparisons, stability, runtime and convergence. Design decisions and caveats: `docs/optimisation-lab.md`. Results and what they do and do not support: `docs/optlab-report.md`.

Headline (synthetic instances, our own objective): 100% feasible for all; the GA scored highest on every workload, but a deadline-aware greedy captures most of the gain over the shipped scheduler, random search loses to it, and the GA gives up coverage under heavy load to win the weighted objective.

Decisions taken: Go in-process rather than a Python service; no assumption about the unsupplied book; Modified GWO not implemented (formulation cannot be verified).

Tests: 11 (hand-computed objective, preference and revision terms, validator catches each hard constraint, decoder feasible for any key vector across all workloads, baselines feasible, reproducible generation, instance validation, budget/determinism/convergence monotonicity, reproducible experiment with paired counts, seed independence, statistics).

Not yet: PSO and GWO (slice B); API, stored history, charts, export (slice C); weight-sensitivity analysis; any parameter tuning; web and mobile screens.

## Evolution Phase 4 (slice B): PSO, GWO and a weight-sensitivity check

Built: `swarm.go` (global-best PSO, original GWO), evaluator refactor so each algorithm's update rule can be tested on a plain objective, `WeightPresets` and `-weights` flag, head-to-head paired comparisons between search algorithms. Report with interpretation and limits: `docs/optlab-report.md`.

Headline (synthetic instances, our objective): GA and GWO are statistically tied on heavy and overloaded workloads (GA slightly ahead, at most +0.015, on light and medium); PSO with default constants is weaker and is not clearly better than the deadline-aware greedy under overload; every search beats random search and the shipped scheduler; when deadlines dominate the objective under heavy load a simple deadline rule matches GA and GWO. The ordering held across four weight presets; margins did not. All schedules were 100% feasible. No tuning was done.

Tests added: sphere-function check that GA, PSO and GWO each beat random sampling at equal budget and reach the optimum region (validates the update rules independently of scheduling), budget and determinism for PSO and GWO including tiny budgets, weight presets (scores change, component values do not, unknown preset rejected), and the extra paired comparisons.

Not yet: API, stored history, dashboard, charts, export, web and mobile screens (slice C); a fair tuning study; Modified GWO.

## Evolution Phase 4 (slice C): API, history, dashboard and export

Built: migration 0018 (+ rollback), `internal/modules/optimisation` (validated input, bounded background runner, Postgres store with per-user isolation, stale-job recovery, JSON and CSV export, reproducibility metadata), `/api/v1/optlab` routes wired into the server and `cmd/api`, contracts (`optlab.ts`), web dashboard at `/optlab` (configuration, constraints and objectives, status polling, results with intervals, comparative and convergence SVG charts with data tables, paired comparisons, reproducibility panel, history, authenticated export download) and a sidebar entry. `optlab.RunCtx` makes runs cancellable; `Weights` gained JSON tags and a custom-weights option.

Tests added: input validation and caps, config-hash determinism, CSV shape, runner outcomes (success, error, panic), cancellation versus shutdown, concurrency cap; integration test (auth, validation, per-user busy rule, other user unaffected, isolation of get/delete/export, cancel by delete, done report and metadata with 100% feasibility, history privacy, JSON and CSV exports with 422 for bad format/table, stale recovery); contract tests; web tests for form validation, submission payload, budget cap, finished-experiment view with charts and exports, failed experiment.

Limits: results are for generated weeks under our own objective; an in-process runner (a restart fails running jobs, which the student must re-run); export download not exercised in a real browser; no mobile screen yet; no automatic check that old stored results still reproduce under a newer engine version.

## Evolution Phase 4 (mobile): Optimisation Research Lab

Built: `Optlab` and `OptlabResult` screens (configuration with the same bounds as the server, budget counter, constraints and objectives, history, polling status, results with interval bars and a spoken summary per row, convergence checkpoints, paired comparisons, reproducibility metadata, delete/cancel), registered in the navigator, with a dashboard card. 5 mobile tests (empty state, validation then submit payload, budget cap, finished experiment and delete, failed experiment).

Limits: no export on mobile (web only); convergence is shown as checkpoints, not a plotted curve; not run on a device or emulator.

## Evolution Phase 5 (slice A): document analysis, provenance and review

Built: migration 0019 (+ rollback), `internal/modules/docintel` (page quality with confidence and flags, heading detection, rule-based document type with visible evidence and student override, metadata patterns, syllabus outline via the Phase 1 parser, review states with corrections), `/api/v1/docintel` routes, contracts (`docintel.ts`), plan and as-built notes in `docs/document-intelligence.md`, evaluation in `docs/docintel-evaluation.md`.

Tests: unit tests for page scoring and each flag, weighted confidence, headings, metadata (first two pages only), classifier abstention and repeat cap, syllabus status and override; a 20-document corpus check (18/20, reported with its limits); integration test on PostgreSQL (auth, per-student isolation on every route and item, analysis with pages and provenance, confirm/correct/reject, re-analysis keeps and does not duplicate reviewed items, override persists, validation 422s, plain-text document, cascade delete); contract tests.

Not done: OCR and scanned PDFs, tables, diagrams and mathematics beyond flagging, storing originals, a background worker, web and mobile screens, sending confirmed topics to the Knowledge Graph, indexing gated on review, cross-document retrieval changes, any measurement of heading, flag or outline accuracy on real documents.

## Evolution Phase 5 (slice C): document review screens

Built: web page `/documents` (nav "Document Review") and mobile `Docs` and `DocReview` screens (dashboard card): analyse, type override with evidence, page readability and flags, metadata, outline and headings with confirm, reject, correct and undo, mark reviewed. Web only: add confirmed or corrected outline items to a chosen subject's Knowledge Graph (explicit button, nothing else is ever sent). Contracts gained `buildOutlineText` and `pendingCount`.

Tests: contracts +2 (outline builder uses only confirmed or corrected syllabus items in order with levels; pending count), web 5 (flags and provenance, confirm payload, correction payload, hand-off sends only confirmed items, no hand-off before confirmation, analyse and type change), mobile 4 (provenance and confirm, correction, analyse, type change and review).

Not done: gating assistant indexing on review, planner use of documents, OCR, originals, reprocessing, a mobile Knowledge Graph hand-off, live browser or device checks.

## Evolution Phase 6 (slice A): rule-based error diagnosis

Built: migration 0020 (+ rollback), `internal/modules/diagnosis` (baseline rule diagnoser with evidence and "likely/possible/unclear" labels, recommendations from the student's own linked notes and questions, repeated-pattern report with a minimum-observation rule, student feedback storage), `/api/v1/diagnosis` routes, contracts (`diagnosis.ts`), plan and as-built notes in `docs/error-diagnosis.md`.

Tests: rule unit tests including negative cases, ranking and tie-break, pattern minimums, an injected-cause check (consistency only, with a 1.3% false-alarm rate on random numerical errors), PostgreSQL integration test (isolation, diagnosis plus recommendations, correct answers refused, feedback, patterns, cascade), 4 contract tests.

Not done: coding diagnosis and hints (slice B), any language-model explanation or comparison with the baseline, "did targeted practice help" measurement, web and mobile screens (slice C), any measure of real accuracy (needs student feedback).

## Evolution Phase 6 (slice B): coding diagnosis and progressive hints

Built: migration 0021 (+ rollback), rule-based diagnosis of judged submissions (syntax, crash, complexity, output formatting, edge case, logic) from verdicts, per-test results and parsed error text; three-level hints where only level 3 shows the student's own failing test; repeated-outcome notes; cause patterns with the 3-observation minimum; feedback storage; routes under `/api/v1/diagnosis/coding`; contracts.

Tests: unit tests on 15 real captured error outputs (Python 3.14, Node 24) for name, line and category; complexity, wrong-answer shapes (formatting, empty input, only zero, only negative, all fail, partial), formatting-only false positives, hint levels never leaking the expected output before level 3, repeated outcomes, pattern minimum; PostgreSQL integration test (isolation, run submissions excluded, hint levels, validation, feedback, recent and patterns, cascade); 3 contract tests.

Not done: language-model explanation or comparison with the rules, "did targeted practice help" report, screens (web and mobile) for any diagnosis, languages beyond Python and JavaScript, any measure of real accuracy.

## Evolution Phase 6 (slice C): follow-up report and Mistake Review screens

Built: `GET /api/v1/diagnosis/followup` (observational, minimum-count rules, caveat note), contract schema, web `/mistakes` page (practice and coding tabs, feedback controls, hint ladder, patterns, follow-up), mobile `Mistakes` screen and dashboard card, navigation entry.

Tests: unit test of the follow-up report (eligibility by age, hidden causes under 3, no report under 10); PostgreSQL integration test (auth, isolation, thresholds); contract test; 3 web and 3 mobile component tests (hedged wording, feedback bodies, hints revealed one level at a time).

Not done: language-model explanation compared with the rules (needs labelled data and the consent gate first), any controlled evidence that targeted practice helps, live-browser verification, any measure of real accuracy.

## Evolution Phase 7 (slice A): learning profile

Built: `GET /api/v1/learning/profile` composing subject progress, adaptive mastery, practice consistency, study workload, revision and mistake patterns, with withholding rules and a definition, source and minimum evidence per metric; contract; plan in `docs/learning-intelligence.md`.

Tests: 5 unit, 1 PostgreSQL integration, 2 contract.

Not done: sharing controls (slice B), workflows, planner revision suggestions, goals and screens (slice C), live-browser verification.

## Evolution Phase 7 (slice B): room sharing controls

Built: migration 0022 (+ rollback), per-room opt-in sharing of two current-week activity counts, member view limited to enabled keys, cascade on leaving, block handling, routes, contracts.

Tests: 1 unit, 1 PostgreSQL integration (privacy defaults, leak check on the response body, membership, blocks, cascade), 2 contract.

Not done: screens (slice C), workflows and planner revision suggestions (slice C), goals (decision open), caching for large rooms.

## Evolution Phase 7 (slice C): workflows, revision suggestions and screens

Built: `GET /api/v1/learning/revision-suggestions` (the last link of the study loop: practice results feed a suggestion in the planner, never an automatic change); `TestStudyLoopChain`, an integration test that walks syllabus, planner topics, confirmed graph nodes, planned sessions, practice answers, adaptive estimates, mistakes, learning profile and suggestion through the public API, with a named assertion per link; web page `/profile/learning` and mobile `Learning` screen (empty-profile honesty, planner progress and practice accuracy shown separately, "how this is calculated" per figure, per-room sharing controls); contract `revisionReportSchema`.

Tests: 3 unit (rules, evidence floor, cap), 1 chain integration (checked by breaking one link on purpose: the test failed and named it), 2 contract, 3 web, 3 mobile.

Not done / decisions: **learning goals were not built** (the owner has not answered; it would add one table and is a separate decision). The suggestion list is a small rule, not a validated model: the 60% line is borrowed from the adaptive module and the 10-item cap is a convention. No evidence yet that following the suggestions improves results. The "in-process event step" in the original plan was not needed: each link is an ordinary function or endpoint, which the chain test covers without a broker. Not viewed in a browser with real data yet; mobile never run on a device.

## Evolution Phase 7 (goals)

Built: migration 0025 (+ rollback), private learning goals of three kinds with progress computed on read, `GET|POST /learning/goals`, `PUT|DELETE /learning/goals/{id}`, contracts, a Goals section on the web Learning Profile and the mobile Learning screen (progress bar with a text equivalent, create, delete, server field errors).

Tests: 2 unit, 1 PostgreSQL integration, 2 contract, 3 web, 3 mobile.

Not done / limits: no pace or on-track verdict (by design), no editing of a goal in the UI (the API supports it), no recurring goals, no reminders. Goal progress depends on student-set topic and session status. Not viewed in a browser with real data; mobile never run on a device.

## Evolution Phase 8 slice A (privacy, audit, HSTS): built

Built: account deletion with password re-entry and room handover, own-data JSON export, audit events with a retention purge, HSTS in production, web page `/account` ("Your data") and mobile `Account` screen. Verified by Go integration tests against PostgreSQL (schema-driven deletion test, handover, export contents, audit rows, purge; mutation-checked: removing the handover and adding an unreviewed table both fail), web tests and mobile tests. Limits are listed in `docs/security.md`. Not done: slices B and C below; no dependency scanning (not permitted yet); not exercised in a browser or on a device.

## Evolution Phase 8 slice B (verification and operations): built

Built: `internal/app` (shared module wiring), route-inventory test, migration round-trip test, production secret validation, trusted-proxy client IP (`TRUSTED_PROXY_CIDRS`), `scripts/verify.sh`, `scripts/backup.sh`, `scripts/restore-drill.sh`, CI additions, `infra/docker-compose.prod.yml` + `Caddyfile` + `prod.env.example`, and a rewritten `docs/deployment.md`. See `docs/testing.md` and `docs/deployment.md` for what was verified. **Not done / not verified:** the production stack has not been run (needs a host name and a Caddy image download); CI changes have not run on GitHub; no off-site or encrypted backups, scheduling, or point-in-time recovery; no monitoring beyond health probes and logs; no staging. Slice C (load measurements, query plans, security review) is next.

## Evolution Phase 8 slice C (performance and security review): built

Built: `cmd/loadtest` (stdlib load tool), `scripts/loadtest/{run.sh,seed.sql}` (scratch database with synthetic volume, optional `auto_explain` capture), `docs/performance.md` (measured numbers and limits), `docs/security-review.md` (ASVS-style self-review with verified / read / open marks). Findings: zero errors in 23,000 requests; slowest route `/learning/profile` at 75 ms p50 with 360 answers per student and 162 ms with 3,600; every heavy query used an index scan, so **no index or migration was added**. **Not done:** no dependency or image scanning (needs permission), no write-path, WebSocket, upload, login or code-runner load, no cross-tenant sweep over every route, no independent review. The security review lists six open items in priority order. This completes the planned Phase 8 slices; the production stack and the CI changes have still never run.

## Evolution Phase 8: cross-tenant sweep (built)

`TestCrossTenantSweep` closes the biggest "read, not tested" item in the security review: all 213 routes, about 23,000 requests, victim seeded in all 51 user tables. No leak and no data change found; mutation-checked by removing an owner filter on one read and one delete. Limits: generic request bodies mostly fail validation before ownership checks, no valid invite codes or tickets, attacker is unrelated to the victim (no room-member roles). See `docs/security-review.md`.

## Evolution Phase 8 (hardening and production readiness): plan

Audited the foundation and wrote `docs/hardening.md` (merged with original Phase 10): what exists with evidence, seven ranked gaps, three slices (A privacy, audit and headers; B reproducible verification and operations; C performance and security review), acceptance criteria and honest limits. **No code was changed.** Four decisions are open (hosting target, permission to run dependency scanners, rooms owned by a deleted student, export scope).

## Evolution Phase 5 (slice B): originals, OCR, reprocessing

Built: originals in PostgreSQL (0026), scanned PDFs accepted (`needs_ocr`), opt-in external vision-API OCR with per-run confirmation and quotas, reprocess methods `stored_text|original|ocr`, OCR pages flagged `ocr_unverified`, web and mobile controls. Details and decisions: `docs/document-intelligence.md`.

Limitations: OCR never run against a real provider (quality unverified); scans always leave the server (no local OCR); synchronous, 20 pages/run; pre-0026 documents have no original; originals not encrypted at application level; assistant indexing not gated on review.

## Evolution Phase 8: final status review (2026-12-24)

**Planned slices:** A (privacy, audit, headers), B (reproducible verification, operations), C (performance, security review): all built. **Follow-ups built after the slices, each tested:** cross-tenant sweep (as a stranger, as a room member, and 35 valid-body reference attacks with positive controls), document-parser fuzz targets, a PDF decompression-bomb fix, PDF parsing in an isolated worker process, per-account sign-in throttle plus common-password list, opt-in breached-password check, and a first real run of the production stack (one defect found and fixed). Phase 5 slice B (originals, OCR, reprocessing) was reviewed in the same stretch (two defects fixed).

**Evidence at this review:** `scripts/verify.sh` passes: gofmt, vet, build, 308 Go tests under the race detector (1 allowed skip: the real-runner judge), code-runner tests, JavaScript typecheck, web and mobile tests and the web build; backup restore drill passes (66 tables, migrations 0001 to 0026). The production stack was built and run once locally and torn down.

**Defects found by this phase's own checks (and fixed):** OCR write timeout and quota race; PDF decompression bomb (18 s and 3.5 GiB for a 508 KiB file); inline script blocked by the production CSP; test-harness socket exhaustion and a room-timer seeding gap that had hidden the room view from the sweep.

**Not verified, in order of importance:** dependency, image and secret scanning (never run, needs permission); the app in a real browser under the production CSP, and real certificate issuance; the CI workflow on GitHub; WebSocket traffic through the proxy; behaviour under write-path load; the real OCR provider; the code-runner on a production host; mobile on a device. Nothing here has had an independent review.

**Known design limits kept on purpose:** the sign-in throttle is temporary (so a known email can be kept throttled); the breached-password check fails open; the PDF worker is not a sandbox; originals are not encrypted at the application level; in-memory rate limits and the OCR guard assume one API instance.

**Verdict:** Phase 8's planned scope is complete and the evidence above is reproducible with one command. It is **not** a statement that the system is secure or production-ready: the scan, a browser run under the production CSP, the CI run and an independent review are still missing.

## Assistant chat redesign: slice 2, streamed answers (web)

**Built:** `POST /assistant/conversations/{id}/messages/stream` (server-sent events; contract in `api-spec.md`). `ask` was split into `prepareAsk` (validation, consent, daily limit, retrieval, prompt) and `askPlan.finish` (citation check) so the plain and streamed endpoints share every check. `AnthropicGenerator.Stream` parses the provider's event stream; a generator without `Stream` still works (the whole answer arrives as one piece). The web assistant shows the draft as it is written, with citation markers hidden until the checked final message replaces it, and has a Stop button.

**Decisions and why:**
- The draft is not trusted: citations are validated only once the answer is complete, so the grounding guarantee is unchanged. The cost is that `[n]` markers appear only at the end.
- Stop, a dropped connection or a provider failure saves nothing and does not use up a question (the stored question is removed). A student could start and stop repeatedly to make the provider do unpaid-for work; the existing per-student ask rate limit bounds that, but it is not a cost cap.
- The API's 60 s write timeout is lifted for this response only (3 minutes, the model call itself is capped at 90 s).
- `infra/nginx.conf` sets `proxy_buffering off` for `/api/` so the proxy does not buffer events (this replaced the Caddyfile's `flush_interval -1` when Caddy was removed for Coolify).

**Tested:** provider event parser (normal, split pieces, overload, errors, early end, garbage, cancellation, consumer failure, no provider text in errors); end-to-end with a scripted streaming model against PostgreSQL (event order, reconciled citations, provider failure, deterministic no-evidence answer, JSON errors before streaming, privacy of conversations and documents, Stop cancels the model call and leaves no message and no quota use); web parser (chunks split inside a multi-byte character, CRLF, no trailing blank line, errors) and the chat screen (draft, Stop, failure, cut-off stream).

**Not verified:** no real AI provider was ever called, so the Anthropic event format is implemented from its documentation and checked only against fakes. Streaming through the production Caddy proxy and a real browser over TLS was not run. Mobile still uses the non-streaming endpoint.

## Assistant chat redesign: slice 3, confirm-gated actions (web)

Built: migration 0027, tool calling in the provider layer (Anthropic `tool_use`, from documentation, fake-tested only), action validation and catalogue, confirm/cancel endpoints, confirmation cards in the web assistant, cross-tenant sweep coverage for `assistant_actions`. Tests: `modules/assistant/actions_test.go`, `integration/assistant_actions_test.go` (9 sections), web assistant tests. Not done: mobile cards, goals/practice-session/study-plan actions, real-provider run.