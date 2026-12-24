# API specification

Base path: `/api/v1`. Format: JSON. Machine-readable shapes live in `packages/api-contracts`; keep this file and the Zod
schemas in step with the Go handlers.

## Conventions

- Errors: `{"error": {"code": "<machine_code>", "message": "<text>", "fields"?: {"<field>": "<text>"}}}`.
  Validation failures are `422 validation_failed` with `fields`. Malformed bodies and unknown JSON fields are `400`.
- Authenticated routes need `Authorization: Bearer <access token>`; otherwise `401 unauthorized`.
- 429 responses include `Retry-After`. Every response carries `X-Request-ID`.
- Request bodies are limited to 1 MiB and must be a single JSON object.
- Lists return `{"items": [...]}`; cursor pagination will be defined with the first unbounded list.
- IDs in paths must be UUIDs; anything else is `404`.

## Clients and refresh tokens

| Client | How it identifies | Refresh token |
| --- | --- | --- |
| Website | sends `X-Client: web` | `HttpOnly; SameSite=Strict; Path=/api/v1/auth` cookie (`Secure` in production). **Not** in the response body |
| Mobile | no `X-Client` header | returned in the body; send it back as `{"refresh_token": "..."}`; store in secure storage |

Access tokens are HS256 JWTs valid 15 minutes. Refresh tokens are opaque, valid 30 days, rotated on every use. Reusing a
rotated token (outside a 10 s grace window for concurrent tabs) revokes the whole session.

## Health (public)

| Method | Path | Description |
| --- | --- | --- |
| GET | `/healthz` | Liveness |
| GET | `/readyz`, `/api/v1/health` | Readiness. 200, or 503 with `status: "degraded"` when PostgreSQL is unreachable |

## Auth (public, rate-limited to about 0.5 requests/s per IP, burst 10)

| Method | Path | Body | Result |
| --- | --- | --- | --- |
| POST | `/auth/register` | `{email, password (10-128 chars), display_name (1-80)}` | `201` session. `409 email_taken`, `422` |
| POST | `/auth/login` | `{email, password}` | `200` session. `401` with one generic message for unknown email or wrong password |
| POST | `/auth/refresh` | web: cookie. mobile: `{refresh_token}` | `200` new session. `401 unauthorized` |
| POST | `/auth/logout` | same as refresh | `204`; revokes the session; idempotent |

Session: `{user: {id, email, display_name}, access_token, expires_in, refresh_token? }`.

## Profile and workspace (authenticated)

| Method | Path | Description |
| --- | --- | --- |
| GET | `/me` | `{user, workspace}`; `workspace` is `null` until onboarding is done |
| PATCH | `/me` | `{display_name}` |
| PUT | `/me/workspace` | `{university_id, department_id\|null, programme_id\|null, semester (1-24), academic_year ("2025-26")}`. A department must belong to the university and a programme to the department, otherwise `422` |

The workspace is **self-reported** and never an official record. A user can only read or write their own; there is no user ID
in any path or body.

## Academics (authenticated; student-owned, under `/academics`)

All rows belong to the caller. Another student's id returns `404`. Lists return `{items: [...]}` (max 500). Writes return `422` with `fields` for invalid input and for a `subject_id` that is not the caller's.

| Method | Path | Notes |
| --- | --- | --- |
| GET | `/overview?date=YYYY-MM-DD` | The student's local date picks today's timetable. Returns `today_classes` (with `marked`), unfinished `assignments` overdue or due within 14 days, `exams` in the next 30 days, per-subject `attendance` summaries for the workspace semester, and `subject_count` |
| GET, POST | `/subjects` | `?semester=`. `{name, code?, semester, credits?, colour?, attendance_target? (default 75)}`. `409 duplicate` for the same name in the same semester |
| PUT, DELETE | `/subjects/{id}` | Full replace. Delete cascades to the subject's other rows |
| GET, POST | `/timetable` | `{subject_id, day_of_week 1-7, start_time HH:MM, end_time, room?, kind}` |
| PUT, DELETE | `/timetable/{id}` | |
| GET, POST | `/assignments` | `?status=&subject_id=`. `{subject_id, title, notes?, due_at (RFC 3339), status}` |
| PUT, DELETE | `/assignments/{id}` | |
| PATCH | `/assignments/{id}/status` | `{status}`; `completed_at` is set and cleared by the server |
| GET, POST | `/exams` | `?subject_id=`. Marks optional; `marks_obtained <= max_marks` |
| PUT, DELETE | `/exams/{id}` | |
| GET | `/attendance` | `?subject_id=&from=&to=` |
| PUT | `/attendance` | Upsert `{subject_id, on_date, status}`; dates beyond a 2-day time-zone allowance in the future are rejected |
| DELETE | `/attendance/{id}` | |
| GET | `/attendance/summary` | Per subject: counts, `percent` (null before any class is held), `status` (no_data, safe, at_edge, below), `can_miss`, `must_attend` |

## Catalog (authenticated; shared reference metadata)

| Method | Path | Description |
| --- | --- | --- |
| GET | `/taxonomy` | Curated programme levels (diploma, undergraduate, postgraduate, doctoral), their programmes and the matching branch lists. Static, not an official register; clients also offer "Other" free text |
| GET | `/countries` | Countries that have universities, with counts |
| GET | `/states?country=` | States or regions of a country that have universities (empty for countries with no state data); 422 without `country` |
| GET | `/universities?q=&country=&state=` | Matches, verified names first. 20 rows for a free-text search; up to 300 (`truncated: true` when cut) when browsing a country or state |
| POST | `/universities` | `{name, country?}`. Returns the existing row (`200`) if the same slug exists, else `201` |
| GET / POST | `/universities/{id}/departments` | list / add `{name}` |
| GET / POST | `/departments/{id}/programmes` | list / add `{name, duration_terms?}` |

Names that match the taxonomy do not count toward the cap. Student-added entries are `source: "student"`, `verified: false`. Each student may add at most 25 entries (`429 quota_exceeded`).

## Planner (authenticated, prefix `/api/v1/planner`)

| Method | Path | Description |
| --- | --- | --- |
| GET, POST | `/topics` | `?subject_id=&status=`. Each topic carries a computed `priority` (score 0-100 plus the five components). Create: `{subject_id, title, difficulty 1-5, estimated_minutes 15-960}` |
| PUT, DELETE | `/topics/{id}` | |
| PATCH | `/topics/{id}/status` | `{status}` not_started, in_progress, done |
| POST | `/subjects/{id}/import` | `{text}` (max 64 KB). Splits pasted syllabus text into topics; returns `{created, skipped}`. Duplicates, bare headings and over-long lines are skipped and counted |
| GET, PUT | `/settings` | Weekly availability windows (ISO weekday, start, end; no overlap within a day) and limits: `max_minutes_per_day` 30-720, `session_minutes` 15-180, `break_minutes` 0-60 |
| GET | `/plan` | `?week_start=YYYY-MM-DD&now_local=YYYY-MM-DDTHH:MM`. Sessions, `unscheduled` (with reasons), `needs_availability`, `weights` |
| POST | `/plan/generate` | `{week_start, now_local}`. Replaces only `planned` sessions in that week; `done` and `skipped` ones stay |
| PATCH | `/sessions/{id}/status` | `{status}` planned, done, skipped. Done sets the topic's `last_studied_on` and moves not_started to in_progress |

`now_local` is the student's wall clock; the server does no time-zone conversion. `week_start` must be within 7 days back and 90 days ahead.

## Rooms (authenticated, prefix `/api/v1/rooms`; shared data, access only through membership; non-members get 404)

- `GET /rooms` mine, `POST /rooms` create, `GET /rooms/discover?q=` (same university only), `POST /rooms/join` (`{code}`), `GET/PATCH /rooms/{id}`, `POST /rooms/{id}/join|leave|close|invite-code|ticket`.
- Members: `DELETE /rooms/{id}/members/{uid}` (remove), `PATCH` (role, owner only).
- `tasks`, `messages` (`before_seq`, `limit` up to 100), `timer` (actions), `resources`, `reports` under `/rooms/{id}/`. `GET/POST/DELETE /blocks` for personal blocks.
- Realtime: `POST /rooms/{id}/ticket` returns a single-use 30 s ticket; connect to `GET /rooms/{id}/events?ticket=&after=seq` (no bearer header). Server-to-client only; any client data frame closes the socket. Events: `ready`, `resync`, `message.created`, `message.deleted`, `timer.updated` (carry data) and hints `tasks.changed`, `members.changed`, `resources.changed`, `room.changed`, `room.closed`, `presence.changed` (clients re-fetch over REST).
- Limits: 50 members per room, 10 open owned rooms, 30 joined, 100 tasks, 50 resources; chat 1 message/s (burst 5), 2000 characters.

## Assistant (authenticated, prefix `/api/v1/assistant`; all data private to the student)

- `GET /status` (providers configured, consent, daily quota), `PUT|DELETE /consent`.
- `GET|POST /documents` (POST is `multipart/form-data`: `file`, optional `title`, `subject_id`), `GET|PATCH|DELETE /documents/{id}`, `POST /documents/{id}/reprocess` (body `{method: stored_text|original|ocr, confirm_external}`; empty body = `stored_text`; `ocr` needs AI consent, `confirm_external:true` (422), a server OCR provider (503 `ocr_unavailable`), PDF original ≤20 pages, 60 pages/day (429 `ocr_daily_limit`); document and `/assistant/status` expose `text_source`, `needs_ocr`, `has_original`, `ocr`, `ocr_max_pages`, `ocr_pages_left`), `GET /documents/{id}/chunks?after=&limit=`, `POST /search` (`{query, document_ids}`, retrieval only).
- `GET|POST /conversations`, `GET|PATCH|DELETE /conversations/{id}`, `POST /conversations/{id}/messages` (`{content, mode, level, document_ids, allow_general}`).
- `POST /conversations/{id}/messages/stream`: same body and same checks as `/messages`, answered as `text/event-stream`. Problems found before the answer starts (validation, consent, daily limit, unknown conversation or document, no AI provider) are ordinary JSON errors with the usual status. Otherwise: `start {user_message}`, zero or more `delta {text}`, then either `done {user_message, assistant_message, dropped_citations}` or `error {code, message}`. The `delta` text is a draft: citation markers are checked against the supplied sources only when the answer is complete, so clients must replace the draft with `assistant_message` from `done`. If the client disconnects or the provider fails, nothing is saved and the question does not count towards the daily limit.
- `allow_actions` (optional, default false, on the ask body): the client can show confirmation cards. Only then may the model propose actions. Mobile does not send it yet.
- Messages may carry `actions[]` (`id, kind, summary, fields, status, from_documents, expires_at, error, to`). Kinds: `navigate`, `create_assignment`, `create_exam`, `add_study_topic`. Basis `action` marks a reply that is only a proposal.
- `POST /actions/{id}/confirm`: runs the stored proposal once, as the confirming student, through the normal endpoint (`POST /academics/assignments`, `/academics/exams`, `/planner/topics`), so every normal check applies. 404 if not yours, 409 `action_expired` (after 15 minutes) or `action_already_decided`. A refused endpoint stores `failed` with its message.
- `POST /actions/{id}/cancel`: marks the proposal cancelled; 404 if not yours, 409 if already decided.- Answers carry `basis` (`grounded`, `general`, `insufficient`) and `sources` (`ref`, `score`, `chunk` with document title, page and text). `dropped_citations` counts invalid `[n]` markers the server removed.
- Errors: 403 `consent_required`, 503 `ai_unavailable` (not configured), 503 `ai_busy`, 502 `ai_failed`, 429 `daily_limit` or `rate_limited`, 413 `too_large`, 409 `document_limit`. Documents or conversations that are not yours are 404; foreign ids in `document_ids` are 422.

## PracticeLab (authenticated, prefix `/api/v1/practice`; all data private to the student)

- `GET /facets` (subjects with units, exam years, tags and counts, for filters).
- `GET /questions?subject_id&unit&kind&difficulty&source_kind&source_year&tag&bookmarked&q&limit&offset`, `POST /questions`, `GET|PUT|DELETE /questions/{id}`, `PUT|DELETE /questions/{id}/bookmark`. Kinds: `mcq` (2-6 options, exactly one correct), `numerical` (answer plus tolerance), `short` (model answer). `pyq` questions require an exam year.
- `POST /sessions` (filters, `count` 1-50, `order` random or needs_work; 422 `filters` when nothing matches), `GET /sessions`, `GET|DELETE /sessions/{id}`, `POST /sessions/{id}/answers`, `POST /sessions/{id}/questions/{qid}/reveal` (short answers only), `POST /sessions/{id}/complete`.
- A session response contains no answers, explanations or correct flags until a question is answered. One answer per question per session (409 `already_answered`); answering a completed session is 409 `session_completed`.

- Collections: `GET|POST /collections` (POST and PUT reply with the refreshed list; 409 `name_taken`, 409 `collections_full`), `PUT|DELETE /collections/{id}`, `PUT|DELETE /collections/{id}/questions/{qid}` (idempotent; 404 unless both belong to the student), `GET /questions/{id}/collections`. `collection_id` filters `GET /questions` and `POST /sessions`.
- Kinds are `mcq`, `numerical`, `short`, `long`, `conceptual`, `interview`; questions accept optional `marks`, `estimated_minutes` and `hints` (max 3). `GET /sessions/{id}/questions/{qid}/hints/{n}` returns one hint (1-based; 404 when out of range). `reveal` works for every written-answer kind.

## Past papers (authenticated, prefix `/api/v1/pyq`; private to the student; foreign ids return 404)

- `GET /papers?subject_id`, `POST /papers` (`subject_id`, `title`, `exam_year`, `exam_label`, and exactly one of `text` or `document_id`; replies 201 with `{paper, questions}`; 422 `text` when no question is recognised), `GET|DELETE /papers/{id}`, `POST /papers/{id}/remap` (re-run topic matching; student choices are kept), `POST /papers/{id}/review` (`action` confirm or discard, applies to questions still to review).
- `PUT /questions/{id}` (any of `prompt`, `marks`, `clear_marks`, `kind`, `status` confirmed or suggested, `node_id`; `""` clears the topic), `DELETE /questions/{id}`, `GET /questions/{id}/similar`, `POST /questions/{id}/promote` (confirmed questions only; student supplies kind, answer side and difficulty; 409 `already_added`, 409 `not_confirmed`; reply `{question_id}`).
- `GET /analysis?subject_id` (required): `{observed, recommendations, notice}`. `observed` is computed from confirmed questions only; `recommendations` is separate and worded as suggestions.

- Timed and revision sessions: `POST /sessions` accepts `time_limit_minutes` (0-180) and `needs_revision`. Session responses include `time_limit_seconds`, `deadline`, `server_time` and `expired`; answering after the deadline plus a 5 s grace is 409 `time_up`. `GET /facets` includes `needs_revision`.
- `GET /progress?subject_id` (optional): `{overall, daily (30 UTC days), subjects, kinds, weak_units, window_days, statement}`.

## Coding Arena (authenticated, prefix `/api/v1/coding`; all data private to the student)

- `GET /status`: `{enabled, reason, languages}`; `enabled` is false when no runner is configured or reachable.
- `GET|POST /problems`, `GET|PUT|DELETE /problems/{id}`: problem with `tests[]` (list view returns `test_count`, `attempts`, `solved`, no tests). Limits 100 problems, 30 tests.
- `POST /problems/{id}/submissions` (202): `{language, source}`; judged against all tests. `POST /runs` (202): `{language, source, stdin}`; free run.
- `GET /submissions[?problem_id=&limit=]` (no source in the list), `GET /submissions/{id}` (poll until `status` is `done`), `DELETE /submissions/{id}` (409 `not_finished` while queued or running).
- Errors: 503 `runner_unavailable`, 429 `too_many_queued` / `daily_limit`, 409 `problem_limit`. Another student's ids return 404.

## Insights (authenticated, prefix `/api/v1/insights`; computed from the student's own data)

- `GET /overview`: totals, per-subject skills (level, accuracy with 95% range, trend, review due), upcoming and past exams, coding and study summaries, `recommendations[]` (each with `reason` and an `action`) and `notes`.
- `GET /path?subject_id=`: ordered steps for one subject. 422 for a missing or malformed id, 404 for a subject that is not the caller's.
- `GET /status`: `{ai, consent, daily_limit, daily_remaining, model}`.
- `POST /explain`: optional AI summary. 503 `ai_unavailable` (no provider) or `ai_busy`, 502 `ai_failed`, 403 `consent_required`, 409 `no_data`, 429 `daily_limit`.
- PracticeLab sessions also accept `topic_id` (a planner topic) as a filter.

## Learning profile (authenticated, prefix `/api/v1/learning`; computed on read from the student's own data)

- `GET /profile`: per-subject progress (planner percent and practice accuracy with 95% interval, each `null` with a reason when evidence is thin), topic mastery estimates, 8-week practice consistency, study workload and completion rate, revision counts, mistake patterns, `metrics[]` with a definition, source and minimum evidence for every figure, and a `statement`. No composite score and no predictions.

- `GET /sharing`, `PUT /sharing/{roomID}` (`{metrics: []}`, 204), `GET /rooms/{roomID}`: opt-in, per-room sharing of current-week activity counts (`weekly_active_days`, `weekly_study_minutes`). Private by default; ends when the student leaves or is removed; 404 for non-members and malformed ids; 422 for unknown metrics. Mastery and mistakes are never shareable.
- `GET /revision-suggestions`: weak or due topics worth revising, as **advice only** (it never writes to the plan). A topic is suggested when its estimate is weak (whole 95% interval under 60%, from at least 3 effective answers) or it has linked questions past their review date, its graph node is linked to a planner topic, and that topic has no planned session today or later. At most 10, weak first, each with `reason`, plain-language `text` and the evidence (`attempts`, `estimate`, `low`, `high`, `due_now`). `not_linked` and `already_planned` count what was left out and why; `considered` counts topics with any practice evidence.
- `GET|POST /goals`, `PUT|DELETE /goals/{id}`: private learning goals. Kinds: `topics_done` (needs `subject_id`; target at most the subject's topic count), `practice_days` (target at most the days in the range), `study_minutes`. Body `{kind, subject_id?, title?, target, start_date?, due_date}` (start defaults to today, due date today or later, at most 366 days, title at most 80 characters, 20 goals at most). `PUT` changes only `{title, target, due_date}`; a past due date may be kept unchanged. Every goal is returned with computed `progress`, `percent` (capped at 100), `remaining`, `days_left` (including the due date) and `status` (`upcoming|active|met|missed`); the list also returns `kinds[]` with each kind's definition. Another student's goal or subject is 404/422 exactly like a missing one. Progress is never accepted from the client.

## Career (authenticated, prefix `/api/v1/career`; all data private to the student; another student's id returns 404)

- `GET /overview`: DSA coverage, project and opportunity summaries (deadlines within 30 days, overdue, follow-ups, upcoming events), checklist, `recommendations[]` (each with `reason` and an `action`) and honest `notes`.
- `GET|POST /dsa`, `PUT|DELETE /dsa/{id}`: list filters `topic`, `status`, `q` (400 for an unknown topic or status).
- `GET|POST /projects`, `PUT|DELETE /projects/{id}`: responses include `gaps[]`.
- `GET|POST /opportunities` (filters `status`, `kind`, `q`), `GET|PUT|DELETE /opportunities/{id}`. `source_label` is required. `status` is accepted only on create; afterwards use the status endpoint. PUT keeps status and history.
- `PUT /opportunities/{id}/status`: `{status, note}`; records a `status_change` event; no event when the status is unchanged.
- `POST /opportunities/{id}/events`: `{kind: online_assessment|interview|note, at, note}`; `status_change` cannot be created by clients. `DELETE /opportunities/{id}/events/{eid}` removes client-made events only (404 for status history).
- `PUT /checklist/{key}`: `{done}`, 204; unknown key 404.
- Links must be http or https without credentials. Errors: 422 validation, 409 `limit_reached`, 404.

## Knowledge graph (authenticated, prefix `/api/v1/knowledge`; private to the student; foreign ids return 404)

- `GET /graph?subject_id=`: `{nodes, edges, external}` (external = other-subject nodes at the far end of cross-subject edges). Rejected items are included with their status.
- `GET /gaps?subject_id=`, `GET /nodes/{id}/prerequisites?include_suggested=`.
- `POST /import` `{subject_id, text}` creates suggestions: `{created_nodes, created_edges, skipped, linked_topics}`. `POST /bulk` `{subject_id, action: confirm_suggested|discard_suggested}`.
- `POST /nodes`, `PUT /nodes/{id}` (title, topic link), `PUT /nodes/{id}/status` (`confirmed|rejected`), `DELETE /nodes/{id}`.
- `GET /recommendations?subject_id=`: `{recommendations[], notes[]}` (prerequisite_gap, no_practice, no_material), each with `reason`.
- `GET /nodes/{id}/links`, `POST /nodes/{id}/links` (`{document_id}` or `{question_id}`, 201 with the updated list; 409 duplicate, rejected node or `limit_reached`; 404 for another student's item), `DELETE /links/{id}`, `GET /nodes/{id}/suggestions` (`{items[], note}`, up to 10, each with `matched` words).
- `GET /graph` also returns `links`: node id to `{documents, questions}` counts.
- `POST /edges`, `PUT /edges/{id}/status`, `DELETE /edges/{id}`. Errors: 409 `cycle`, `conflict` (duplicate, second parent, wrong hierarchy, rejected item), `limit_reached`; 422 validation.

## Adaptive practice (authenticated, prefix `/api/v1/adaptive`; computed from the student's own data)
- `GET /next?subject_id=&limit=` (limit 1-20, default 5): the student's own questions in a suggested practice order. Each item carries `score`, `topics` and `reasons[]` (`code`, `text`, `points`); the score is exactly the sum of the points. `considered` is how many questions were scored; only positive scores are returned. A `statement` says the scores are hand-set heuristics, not probabilities, and not a measure of knowledge.
- `POST /session {subject_id?, limit?}`: starts a practice session on those questions in that order (201 `{session_id, recommendations}`); 422 if there is nothing to recommend.
- Answers to `POST /practice/sessions/{id}/answers` accept an optional `confidence` (1 guessing, 2 fairly sure, 3 very sure; 422 outside that); the result echoes it.
- `GET /topics?subject_id=`: per confirmed topic with linked questions: raw `attempts`, recency-weighted `effective_n`, `enough_evidence` (at least 3), `estimate`/`low`/`high` (whole percents, null without enough evidence), `confident_errors`, `guessed_right`, `questions`, `due_now`, plus `statement`, `half_life_days`, `min_evidence`. `/next` also returns `due_for_review`. Methods and limits: `docs/adaptive-methods.md`.
- Weights (in `internal/modules/adaptive/adaptive.go`): last answer wrong +40; very sure and wrong +20; right but guessing +25; never attempted +20; weak topic (at least 3 answers and the upper end of the 95% Wilson interval below 0.6) +20; weak prerequisite of a dependent topic +15; question whose confirmed prerequisite is weak -30; due for review +15; right and not yet due -25; difficulty suits the topic's accuracy +10; two or more steps too hard -10. Review dates come from an SM-2-style schedule over the whole attempt history (`schedule.go`). Only confirmed graph nodes, confirmed REQUIRES edges and the student's own links are used.

## Optimisation Research Lab (authenticated, prefix `/api/v1/optlab`; private to the student; foreign ids return 404)

Runs seeded comparisons of scheduling algorithms on **generated** study weeks (no student data is read). Runs happen in the background of the API process, bounded by size and concurrency.

| Method and path | Purpose |
|---|---|
| `GET /meta` | Engine version, algorithms and descriptions, workloads, weight presets, hard constraints, objective terms, dataset description, limits, honest statement |
| `POST /experiments` | Start an experiment. Body: `name?`, `workload` (light, medium, heavy, overloaded), `instances` 5–20, `repeats` 1–5, `evaluations` 200–5000, `algorithms` (any of random, ga, pso, gwo; the two greedy baselines always run), and either `weights_preset` (default, coverage_first, deadline_first, equal) or `custom_weights` (six numbers 0–10). Returns **202** with the experiment (status queued/running). 422 for invalid input or when instances x repeats x algorithms x evaluations exceeds 1,000,000. **409** `experiment_running` if one of your experiments is already queued or running; **409** `experiments_full` at 50 stored. |
| `GET /experiments` | History summaries, newest first |
| `GET /experiments/{id}` | Status, config, and when `done`: `report` (results with 95% intervals, paired comparisons vs baselines, convergence) and `meta` (engine version, Go version, SHA-256 configuration hash, seed rules, weights, duration) |
| `DELETE /experiments/{id}` | Delete; a running experiment is cancelled |
| `GET /experiments/{id}/export?format=json` or `format=csv&table=results\|paired\|convergence` | Download. 409 `not_finished` until done; 422 for another format or table |

Limits: 2 experiments run at once server-wide; jobs left queued or running by a crash are marked `failed` at the next start.
## Document intelligence (authenticated, prefix `/api/v1/docintel`; derived from the student's own uploaded documents; foreign ids return 404)

| Method and path | Purpose |
|---|---|
| `GET /documents` | The student's documents with analysis status (`not_analysed`, `needs_review`, `ready`), type, confidences and number of pending suggestions |
| `GET /documents/{id}` | Detail: type with method (`rules` or `student`), evidence phrases, text confidence, per-page confidence and flags, and every extracted item with page, method, confidence and review status |
| `POST /documents/{id}/analyse` | (Re-)run the analysis on the stored text. Replaces still-suggested items only; reviewed items are kept |
| `PUT /documents/{id}/type` | `{doc_type}`: syllabus, lecture_notes, past_paper, assignment, other. Student override, kept across re-analysis |
| `PATCH /items/{id}` | `{status: confirmed\|rejected\|suggested}` or `{value}` (a correction; the original is kept). 422 for both together or an invalid value |
| `POST /documents/{id}/review` | Mark the document reviewed (status becomes `ready`) |

## Error diagnosis (authenticated, prefix `/api/v1/diagnosis`; computed from the student's own attempts; foreign ids return 404)

| Method and path | Purpose |
|---|---|
| `GET /recent?limit=` | The student's recent wrong answers (90 days, 1 to 50) each with its diagnosis: primary cause, label `likely`/`possible`/`unclear`, ranked hypotheses with evidence strings, fixed guidance, limits, and any feedback |
| `GET /attempts/{id}` | One attempt with its diagnosis, the student's own linked notes (including for a weak prerequisite) and up to five practice suggestions. A correct attempt has no diagnosis |
| `GET /patterns` | Primary-cause counts (only causes seen 3 or more times, plus `unclear`) and questions missed 3 or more times, with an explicit note when there is not enough data |
| `PUT /attempts/{id}/feedback` | `{verdict: agree\|disagree\|unsure, corrected_category?}` (a correction only with `disagree`). 409 for a correct attempt |

| `GET /diagnosis/followup` | Observational follow-up on wrong answers 7+ days old: how many were answered again 1+ day later and were right (overall; per cause only with 3+ follow-ups; nothing reported under 10). Includes a caveat note; not evidence that practice works |

### Coding diagnosis (same prefix)

| Method and path | Purpose |
|---|---|
| `GET /diagnosis/coding/recent?limit=` | Recent non-accepted judged submissions (90 days) with diagnosis (primary cause, `likely`/`possible`/`unclear`, evidence, limits) |
| `GET /diagnosis/coding/{id}` | One submission with its diagnosis. `?hint=1..3` adds that hint level only; level 3 includes the failing test (the student's own). 422 for another level, 409 when there is nothing to hint about |
| `GET /diagnosis/coding/patterns` | Cause counts (3 or more only, plus `unclear`) and problems failed 3 or more times |
| `PUT /diagnosis/coding/{id}/feedback` | `{verdict, corrected_category?}` as for practice answers; 409 for an undiagnosed submission |

## Account (authenticated, prefix `/api/v1/me`)

- `DELETE /me` body `{password}` → 200 `{deleted, rooms_handed_over, rooms_deleted, statement}`; 422 `password` if wrong. Irreversible.
- `GET /me/export` → attachment `campusos-export.json` (own rows only; see `docs/security.md`).

## Planned

Rooms and WebSocket events (4), assistant (5), practice (6 to 8), placement and opportunities (9).
