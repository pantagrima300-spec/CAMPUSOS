# Data model

Migrations in `services/api/migrations` are the source of truth. This document explains the intent.

## Ownership model (student-first)

| Kind | Examples | Isolation boundary |
| --- | --- | --- |
| Shared reference metadata | `universities`, `departments`, `programmes` | Readable by all; **not** a tenant boundary |
| Student-owned data | subjects, timetable, assignments, notes, documents, attempts, plans | `user_id` (owner) |
| Explicitly shared data | study rooms, shared resources | Membership / sharing rows |

`university_id` on reference rows and on a student's workspace is a *label* that helps organise their data. It does not
mean the university is a partner and it does not grant access to anything. A student can enter a university that does not
exist yet; such rows have `source = 'student'` and `verified = false`.

Because student data is isolated by owner, backend queries always filter by the authenticated `user_id`. Phase 1 adds
automated cross-user access tests, and PostgreSQL Row-Level Security on `user_id` will be evaluated as defence in depth.

## Phase 0 tables

- `universities(id, name, slug UNIQUE, country, source, verified, ...)`
- `departments(id, university_id -> universities, name, UNIQUE(university_id, name), UNIQUE(id, university_id))`
- `programmes(id, university_id, department_id, name, duration_terms)` with a composite foreign key
  `(department_id, university_id) -> departments(id, university_id)`, so a programme cannot point at a department of a
  different university. This is covered by the PostgreSQL integration test.
- `users(id, email citext UNIQUE, password_hash, display_name, deleted_at, ...)`
- `schema_migrations(version, name, applied_at)` is managed by the migration runner.

All primary keys are UUIDs, timestamps are `timestamptz`, and `updated_at` is maintained by a trigger.

## Phase 1 tables (migration `0003`)

- `workspaces(user_id PK -> users, university_id -> universities, department_id, programme_id, current_semester 1-24, academic_year 'YYYY-YY')`.
  Composite foreign keys `(department_id, university_id) -> departments` and `(programme_id, department_id) -> programmes` make an
  inconsistent combination impossible at the database level. A programme requires a department (CHECK).
- `refresh_tokens(id, user_id, family_id, token_hash UNIQUE, expires_at, revoked_at)`: SHA-256 hashes only; one `family_id` per login.
- `audit_log(id, user_id, action, created_at)`: security events only; `user_id` becomes NULL if the account is deleted.
- `created_by` added to `universities`, `departments`, `programmes` to enforce the per-student contribution cap.

## Phase 2 tables (migration `0004`)

All carry `user_id` (cascade on account deletion). Every child table has the composite foreign key `(subject_id, user_id) -> subjects(id, user_id)`.

- `subjects(name, code, semester 1-24, credits, colour, attendance_target 1-100)`; unique per user on `(lower(name), semester)`.
- `timetable_slots(subject_id, day_of_week 1-7 ISO, start_time, end_time, room, kind)`; CHECK `end_time > start_time`.
- `assignments(subject_id, title, notes, due_at, status todo|in_progress|done, completed_at)`; CHECK that `completed_at` is set exactly when done.
- `exams(subject_id, title, kind, starts_at, duration_minutes, location, syllabus_notes, max_marks, marks_obtained)`; CHECK marks do not exceed the maximum.
- `attendance_records(subject_id, on_date, status present|absent|cancelled)`; unique per user, subject and day (a double lab counts once; a documented simplification).

Deleting a subject deletes its slots, assignments, exams and attendance. The web UI asks for confirmation first.

Attendance maths (`Summarise` in `modules/academics`): percentage = present / (present + absent); cancelled classes are ignored. `can_miss` is the largest k with present/(held+k) >= target, and `must_attend` the smallest n with (present+n)/(held+n) >= target, both in integer arithmetic. A test checks both definitions exhaustively over a grid of inputs.

## Planner (migration 0005)

- `topics(subject_id, title, difficulty 1-5, estimated_minutes 15-960, status, sort_order, last_studied_on)`; unique per subject on `lower(title)`; composite FK `(subject_id, user_id)`.
- `planner_settings(user_id PK, max_minutes_per_day, session_minutes, break_minutes)`.
- `availability_windows(day_of_week 1-7, start_time, end_time)`; CHECK `end_time > start_time`.
- `study_sessions(topic_id, on_date, start_time, end_time, minutes, status planned|done|skipped)`; composite FK `(topic_id, user_id)`.

Priority (`modules/planner/scoring.go`) = 0.30 D + 0.25 E + 0.20 C + 0.15 I + 0.10 R, each 0-100. D: nearest unfinished assignment of the subject (100 within 24 h or overdue, linear to 0 at 14 days). E: nearest upcoming exam (same shape, 30 days). C: (difficulty-1)*25. I: 100 / 50 / 0 for not started / in progress / done. R: days since last studied / 14 for in-progress topics only. The weights are **initial product assumptions, not validated educational science**; they are constants (`DefaultWeights`), changed by editing code.

Scheduler (`schedule.go`): deterministic greedy. Topics sorted by priority; each is cut into sessions of at most `session_minutes`, placed on the least-loaded day that has room (earliest wins ties). Hard constraints: inside availability, never over timetable classes or other sessions, daily cap (completed minutes count), nothing in the past. Work that does not fit is returned in `unscheduled` with a reason, never dropped silently.

## Rooms (migration 0006): the first shared data

`study_rooms`, `room_members` (one owner enforced by a unique partial index), `room_removed`, `room_tasks`, `room_messages` (identity `seq`), `room_resources`, `room_timers` (stores `ends_at` while running or `remaining_seconds` while paused), `room_events` (per-room `seq`, last 500 kept), `room_reports`, `user_blocks`. Access is granted only by a `room_members` row; student-owned tables elsewhere remain `user_id`-isolated.

## Assistant (migration 0007): private to one student

`assistant_consent`, `documents` (extracted text kept, original file not), `document_chunks` (generated `tsvector`, untyped-dimension `vector` filtered by `embedding_model`), `assistant_conversations`, `assistant_messages` (`basis`, model, token counts), `assistant_message_sources` (chunk reference only: excerpt text is never copied, so deleting a document removes what cited it). Every child uses `(id, user_id)` composite keys.

## PracticeLab (migration 0008): private to one student

`questions` (subject required, optional planner topic, unit, kind, difficulty 1-3, source kind and exam year, tags, explanation; `department_id` is copied from the student workspace for future sharing and is not used for access), `question_options`, `question_bookmarks`, `practice_sessions` (filters stored as JSON), `practice_session_questions` (the questions fixed when a session starts) and `question_attempts` (one per question per session; `is_correct` is decided when answered and never rewritten). All foreign keys are composite on `(id, user_id)`. Deleting a question or subject deletes its attempts. No questions are seeded.

## Coding Arena (migration 0009): private to one student

`coding_problems`, `coding_tests` (composite FK on `(problem_id, user_id)`, cascade), `coding_submissions` (kind run or submit, queue columns `status`, `attempts`, `locked_until`; `problem_title` snapshot; FK `ON DELETE SET NULL (problem_id)` so history survives deleting the problem; CHECK constraints tie `verdict` to `status = 'done'`) and `coding_results` (per-test verdict, time, truncated stdout and stderr, copy of input and expected output). The runner has no database access.

## Insights (migration 0010)

`insights_ai_uses (user_id, created_at)`: one row per AI explanation request, used only for the daily quota. It stores no text. Everything else in Insights is computed on read from `questions`, `question_attempts`, `topics`, `exams`, `study_sessions` and the coding tables.

## PracticeLab advanced (migration 0014)

- `questions` gains `marks`, `estimated_minutes`, `hints text[]` (max 3) and the kinds `long`, `conceptual`, `interview`; the model-answer CHECK is now "a written-answer kind has a model answer, other kinds have none".
- `question_collections` (unique `lower(name)` per student) and `question_collection_items` (composite foreign keys to both the collection and the question, so a cross-student item is impossible).
- **Rollback:** `migrations/down/0014_practice_advanced.down.sql` (run before the 0013 script); it raises an error rather than delete questions of the new kinds.

## Past papers (migration 0015)

- `pyq_papers` (subject, optional source document, title, exam year, label) and `pyq_questions` (extracted question text, marks, kind with `kind_method` heuristic/student, `status` suggested/confirmed, optional `node_id` into the student's knowledge graph with `node_method` title_match/student and an uncalibrated `node_confidence`, optional `question_id` of the bank question made from it). Composite foreign keys keep every reference inside one student's data. `node_method`/`node_confidence` are meaningful only while `node_id` is set (deleting the node nulls just `node_id`).
- Extracted questions are kept apart from `questions` because a paper has no model answers and the bank requires them for written kinds.
- **Rollback:** `migrations/down/0015_pyq.down.sql` (run before the 0014 script). Bank questions made from papers are kept.

## Confidence ratings (migration 0017)

- `question_attempts.confidence` smallint, 1 to 3, null when not given (older attempts, or skipped). It is the student's own report. **Rollback:** `migrations/down/0017_confidence.down.sql` (run first, before 0016); attempts are kept.

## Timed sessions (migration 0016)

- `practice_sessions.time_limit_seconds` (60 to 10800, null = untimed). The deadline is `created_at` plus the limit on the database clock. **Rollback:** `migrations/down/0016_timed_sessions.down.sql` (run first, before 0015).

## Conventions for later phases

- Every student-owned table has `user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE`.
- Documents, embeddings and AI conversations are private by default and deleted with the account.
- Forward-only migrations; schema changes never happen outside `migrations/`.

## Retention and deletion (Phase 8 slice A, built and tested)

`DELETE /api/v1/me` hard-deletes the `users` row in one transaction; 34 tables cascade from it and 18 more reach it through composite parent keys. A test reads `information_schema` and fails if any foreign key to `users` is neither `CASCADE` nor on a reviewed list of intentional `SET NULL` keys, or if a `user_id` table is not reachable by cascade, so a table added later is covered automatically. Room messages the student wrote stay, with `sender_id` cleared. Rooms they owned pass to the longest-standing other member (`joined_at`, then user id) and are deleted if nobody else is in them. Reference data a student added (universities, departments, programmes) stays with its author cleared. `audit_log` rows keep an action name and ids only, never content; those older than `AUDIT_RETENTION_DAYS` (default 365) and refresh tokens expired for more than 7 days are purged daily. Backups are not rewritten on deletion.

## Career (migration 0011)

- `dsa_items (id, user_id, title, topic, difficulty 1-3, platform, url, status, notes, solved_at, last_practiced_at, ...)`: topic and status are CHECK-constrained.
- `projects (id, user_id, title, summary, role, tech text[], repo_url, demo_url, status, highlights text[], featured, started_on, ...)`.
- `opportunities (id, user_id, kind, title, organisation, url, source_label NOT NULL, location, deadline, status, applied_at, notes, ...)` with `UNIQUE (id, user_id)`.
- `opportunity_events (id, opportunity_id, user_id, kind, at, note, status_to)`: composite foreign key `(opportunity_id, user_id)` so an event can never belong to another student's opportunity; cascades on delete.
- `career_checklist (user_id, key, done)`, primary key `(user_id, key)`.
- All cascade from `users`; `updated_at` triggers on the first three tables.

## Knowledge graph (migration 0012)

- `knowledge_nodes (id, user_id, subject_id, topic_id, kind, title, origin, method, confidence, status)`: composite foreign keys to `subjects` and `topics` (the topic link is cleared if the topic is deleted); unique per (student, subject, kind, lower(title)); CHECK that only `extracted` items can be `suggested`.
- `knowledge_edges (id, user_id, from_id, to_id, kind, origin, method, confidence, status)`: composite foreign keys to `knowledge_nodes` so an edge cannot join two students' nodes; unique per (student, from, to, kind); no self edges.
- **Rollback:** `migrations/down/0012_knowledge_graph.down.sql` drops both tables and the bookkeeping row. Apply it by hand. Earlier migrations (0001 to 0011) are forward-only.

## Knowledge links (migration 0013)

- `knowledge_links (id, user_id, node_id, document_id, question_id)`: exactly one of document or question (CHECK); composite foreign keys to `knowledge_nodes`, `documents` and `questions`, all cascading; unique per (node, document) and (node, question). The relation is derived at read time from the question's `source_kind`.
- **Rollback:** `migrations/down/0013_knowledge_links.down.sql` (run before the 0012 script).

## Optimisation Lab (migration 0018)

- `optlab_experiments`: `id`, `user_id` (cascade delete), `name` (<= 80), `config` jsonb, `status` (queued, running, done, failed), `error`, `report` jsonb, `meta` jsonb (reproducibility metadata), `created_at`, `started_at`, `finished_at`. `UNIQUE (id, user_id)`; `CHECK ((status = 'done') = (report IS NOT NULL))`; index on `(user_id, created_at DESC)`. Holds only generated-instance results, never student data. **Rollback:** `migrations/down/0018_optlab.down.sql` (run first; also removes the `schema_migrations` row); stored experiments are lost.

## Document intelligence (migration 0019)

- `document_analyses` (one per analysed document: engine version, status, type with method, confidence and evidence, text confidence, metadata, `analysed_at`, `reviewed_at`), `document_pages` (page, chars, confidence, method, flags) and `document_extractions` (kind heading/syllabus_item/metadata, level, position, parent, label, value, original value when corrected, page, confidence, method, status suggested/confirmed/rejected/corrected). All carry `user_id` with composite foreign keys to `documents (id, user_id)` and cascade on delete, so deleting a document removes everything derived from it. **Rollback:** `migrations/down/0019_docintel.down.sql` (documents and chunks are untouched).

## Error diagnosis (migration 0020)

- `diagnosis_feedback` (one row per attempt: shown category and label, the student's verdict agree/disagree/unsure, an optional corrected category only for `disagree`, engine version). Composite foreign key to `question_attempts (id, user_id)`, which migration 0020 makes possible by adding `UNIQUE (id, user_id)` to `question_attempts`. Diagnoses are not stored. **Rollback:** `migrations/down/0020_diagnosis.down.sql` (drops the table and the added constraint; attempts are untouched).

## Coding diagnosis (migration 0021)

- `coding_diagnosis_feedback` (one row per submission: shown category and label, verdict, optional corrected category, engine version), composite foreign key to `coding_submissions (id, user_id)`, cascade on delete. **Rollback:** `migrations/down/0021_coding_diagnosis.down.sql`.

## learning_sharing (0022)

`(user_id, room_id, metric)` primary key; `metric` limited to `weekly_active_days`, `weekly_study_minutes`; composite foreign key `(room_id, user_id)` to `room_members` with cascade, so a choice cannot outlive membership. Private by default (no row).

## learning_goals (migration 0025)

`id`, `user_id` (cascade), `kind` (`topics_done|practice_days|study_minutes`), `subject_id` (set exactly when kind is `topics_done`; composite FK to `subjects(id, user_id)`, cascade), `title` (at most 80), `target` (1 to 100000), `start_date`, `due_date` (not before start), timestamps. Stores only what the student chose; progress is computed on read from `topics`, `question_attempts` and `study_sessions`. Rollback: `migrations/down/0025_learning_goals.down.sql`.

### Migration 0026 (document originals and OCR)
`document_originals(document_id PK, user_id, content bytea, sha256, created_at)` with composite FK to `documents(id,user_id)` ON DELETE CASCADE. `documents.text_source` (`extracted`|`ocr_vision`) and `documents.needs_ocr`. `document_ocr_runs(id, user_id, document_id, pages, model, created_at)` is the per-student OCR quota log (index user_id, created_at DESC). Down script: `migrations/down/0026_document_originals.down.sql`.

`assistant_actions` (migration 0027): one row per model proposal (`kind`, validated `params`, server-rendered `summary`, `status` info/proposed/confirmed/failed/cancelled/expired, `from_documents`, `expires_at`, `decided_at`); composite FKs to the message and conversation, so a proposal can never point at another student's data.