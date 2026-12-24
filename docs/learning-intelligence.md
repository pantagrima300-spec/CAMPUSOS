# Learning Intelligence Dashboard and cross-module workflows (Evolution Phase 7): plan

Status: **slices A (learning profile) and B (room sharing) built, backend and contract.** Slice B (room sharing) is built too. Slice C built too (revision suggestions, chain test, web and mobile screens), and goals (the owner asked for them after slice C); the sharing question was resolved by assumption (activity counts only).

## Objective

Give the student one evidence-based view of their own learning that joins data the modules already hold, where every number has a stated formula and a traceable source, and let the student decide what, if anything, study-room members may see. Then make the cross-module loop (syllabus → graph → planner → practice → diagnosis → recommendations → profile → planner) explicit and testable instead of implied.

This is a read-and-compose phase. It adds almost no new measurement; it must not invent progress the underlying modules cannot support.

## What already exists (audited)

| Spec item | Source today | State |
|---|---|---|
| Topic-level performance, estimated mastery, confidence | `adaptive.Estimates` (recency-weighted Beta posterior per confirmed topic, interval, `enough_evidence` rule, confident-error and guessed-right counts) | Exists. Estimate is hidden below `MinEvidence`. |
| Revision history | `question_attempts` history, `questions` review dates, `topics.last_studied_on`, `study_sessions` | Raw data exists; no single view. |
| Practice consistency | `question_attempts.created_at`, `practice_sessions` | Raw data only. |
| Study workload | `study_sessions` (planned / done / skipped minutes per date) | Raw data only. |
| Subject progress | `topics.status` per subject; `insights` per-subject skills | Two separate definitions exist (planner status vs. practice accuracy). |
| Repeated mistakes | `diagnosis` patterns (3-observation minimum) and repeated-question list | Exists. |
| Learning goals | none | **Gap.** No goals table. |
| Sharing control for rooms | `study_rooms`, `room_members`; no analytics sharing | **Gap.** |
| Planner revision priority from performance | planner scoring is independent of practice results | **Gap** (the loop's last step). |

`insights` already has overview, recommendations and AI explanation. Phase 7 does not replace it; the profile reuses its definitions where they exist and the dashboard links to it. Two metrics with the same name and different formulas would be a defect, so slice A starts by listing every figure `insights` shows and either reusing it or naming the difference.

## Design principles

1. **Compose through interfaces, not imports of storage.** A new `learning` module takes small read-only interfaces (topic estimates, mistake patterns, activity counts, workload) satisfied by the existing stores. No module learns another's tables; no new cross-module foreign keys.
2. **Every metric ships with `definition`, `source` and `min_evidence` in the response**, so the UI can show "how this is calculated" and the tests can check the formula.
3. **Withhold rather than extrapolate.** Below the minimum observations a metric is `null` with a reason, never a zero, never a smoothed guess.
4. **No predictions** (no exam score forecasts, no "you will pass"), no composite "learning score".
5. Estimated mastery is labelled as the student's recent performance on their own questions.

## Slices

**A. Learning profile (backend, read-only; no migration).** `GET /api/v1/learning/profile` returns, over a stated window (default 90 days): per-subject progress (topics done / in progress / not started, and, separately, practice accuracy with its interval and attempt count), topic mastery rows from the adaptive estimates, practice consistency (active days and answers per week for the last 8 weeks, plus the longest gap, with no streak gamification), study workload (planned, done and skipped minutes per week; completion rate only when at least 5 sessions were planned), revision (topics and questions due), repeated mistakes (diagnosis patterns, same minimum). Each metric carries definition, source and a `sufficient` flag. Unit tests on each formula with hand-computed expected values and on every withholding rule; integration test for isolation and thresholds.

**B. Sharing controls (migration 0022).** `learning_sharing(user_id, room_id, metric, shared)`; default nothing shared. `PUT /learning/sharing`, `GET /learning/sharing`, and `GET /rooms/{id}/shared-learning` which returns, per member who opted in, only the metrics they enabled for that room, only to current members. Leaving or being removed from a room ends visibility immediately. Allowed metrics are a small fixed list (for example weekly active days, planned-versus-done study minutes); mastery per topic and mistakes are **not** shareable in this phase, because exposing weaknesses to peers is the higher-risk choice and nothing in the spec asks for it. Tests: default is private, non-member and removed-member get 404, per-room scoping, the owner of a room cannot override a member, the response never contains an unshared metric, cascade on user delete.

**C. Workflows and screens.** (1) Explicit, tested workflows built on a small in-process event step (not a message broker): the loop's links are executed by named functions with fixed inputs and outputs, each covered by an integration test that walks the chain: confirm syllabus items → topics exist in graph → planner sessions exist for them → practice attempts recorded → diagnosis and adaptive estimates change → profile reflects it. (2) The one missing link, performance feeding revision priority, is added as a **suggestion** the planner shows ("these topics look weak, add revision?"), never an automatic reschedule, with the reason and the evidence count. (3) Web `/profile/learning` and mobile screen showing the sections above with "how this is calculated" disclosures; a goals feature only if the owner wants it (see questions).

## Database changes

None in A. B adds `learning_sharing`. C adds none unless goals are approved (`learning_goals`, private, with a target and a date, and progress computed from existing data, not entered).

## API changes

A: `GET /learning/profile?window_days=`. B: `GET|PUT /learning/sharing`, `GET /rooms/{id}/shared-learning`. C: `GET /planner/revision-suggestions`.

## Acceptance criteria

1. Every number the profile returns can be reproduced from rows with the documented formula; tests assert hand-computed values.
2. A metric with too little evidence is `null` with a reason; no zero-filled charts.
3. A second student never sees the first student's profile (404/empty), and room sharing exposes nothing that was not explicitly enabled for that room.
4. The full chain test in slice C fails if any link is removed.
5. No composite score, no forecast, no inflated default: a new student sees an honest empty profile.
6. Typecheck, Go suite, web and mobile tests, web build all pass; docs list limits.

## Risks and conflicts to settle

- **Two definitions of "progress"** (planner status vs. practice accuracy). Plan: show both, labelled differently, never merged.
- **Estimates depend on question-to-topic links the student must make.** With few links the profile will be mostly empty; that is the truthful result and the UI says so.
- **Seconds are client-reported** and unverified, so no time-based metric is used for anything but descriptive display.
- **Sharing is a privacy surface.** Kept to coarse activity counts, opt-in per room, revocable.

## Questions for the owner before slice B and C

1. Do you want **learning goals** (a target such as "finish unit 3 by 15 March" with computed progress)? The spec lists them; no data exists. If yes, it adds one table in slice C.
2. Are you comfortable with sharing limited to **activity counts** (active days, planned vs. done minutes), with mastery and mistakes staying private?

## Not planned

Predicted marks or ranks; peer comparison or leaderboards; any metric from AI-generated judgement; automatic rescheduling.

## Slice A as built

`GET /api/v1/learning/profile` (authenticated, no migration). Package `internal/modules/learning`: `Build` is a pure function over `Inputs`; `PGStore.Load` reads subjects with topic counts and practice answers, answers per UTC date, study sessions and stale topics (all filtered by `user_id`). Mastery (adaptive estimates) and mistake patterns (diagnosis) arrive as read-only functions adapted in `learning/wire`, so the learning package imports neither module.

Response: `subjects[]` (planner progress and practice accuracy kept as two separate figures), `mastery[]` (adaptive estimates, estimate null below the evidence minimum), `consistency` (8 Monday-start UTC weeks of active days and answers; longest gap), `workload` (planned/done/skipped minutes per week; completion rate), `revision`, `mistakes`, `metrics[]` (key, definition, source, minimum evidence for every figure) and a plain-language `statement`.

Withholding rules, all unit-tested: subject accuracy needs 10 answers (nine perfect answers are not shown as 100%); completion rate needs 5 finished sessions (done or skipped); consistency is "sufficient" from 3 active days; longest gap needs 2; planner percent is null for a subject with no topics. Answers dated outside the 8 weeks or in the future are ignored.

Tests: 5 unit tests with hand-computed values (including the Wilson interval 53%..89% for 15/20 and a 6-day gap), a PostgreSQL integration test (values through the API, empty subject withheld, a second student sees nothing), 2 contract tests.

**Limits.** Accuracy and mastery depend on practice questions the student entered or imported and linked to topics; with few links the profile is mostly empty, which is the truthful result. Dates are bucketed in UTC, so a late-evening answer in India can fall on the next UTC day. Study-session status is student-set. No goals, no sharing, no screens yet. Not run against the live API in a browser.

## Slice B as built (migration 0022)

Table `learning_sharing(user_id, room_id, metric)`, composite foreign key to `room_members(room_id, user_id)` with `ON DELETE CASCADE`: a choice can exist only while the student is a member, and leaving or being removed deletes it, so visibility ends in the same transaction as membership. No row means nothing shared (private by default). Rollback: `migrations/down/0022_learning_sharing.down.sql`.

Routes under `/api/v1/learning`: `GET /sharing` (the fixed list of shareable metrics, the caller's rooms and what is on for each, a plain statement), `PUT /sharing/{roomID}` `{metrics: []}` (replaces the set; empty turns sharing off; 422 for an unknown metric; 404 for a room the caller is not in or a malformed id), `GET /rooms/{roomID}` (members who opted in and exactly the metrics they enabled; 404 for non-members).

Shareable: `weekly_active_days` (current week, UTC, Monday start) and `weekly_study_minutes` (`done` and `still_planned`). **Not shareable by design:** topic mastery, mistakes, subjects, question text, results. A member's values are computed from the same profile code at request time, then reduced to the enabled keys. Users who block each other in either direction do not see each other's shared values. A room owner cannot enable sharing for someone else; only the student's own PUT writes their rows.

Tests: unit test that only enabled keys are ever emitted; PostgreSQL integration test (private by default, validation, non-member 404 on both routes, exact values with no leak of question text, subject or other metrics in the response body, self shown as `you`, blocks in both directions, empty set turns it off, leaving a room deletes the choice and hides the member); 2 contract tests.

**Limits.** Counts are current-week and approximate (UTC days, student-set session status). A member's values are computed on each view, one profile query set per opted-in member, which is fine for small rooms and would need caching for large ones. Sharing a count with a room is visible to current members for as long as they are in the room; this app cannot stop a member from screenshotting it. No screens yet (slice C). Questions on goals are still open.

## Slice C as built

**Route.** `GET /api/v1/learning/revision-suggestions`. It lives in the `learning` module (which already composes adaptive and diagnosis through functions) and not under `/planner` as first planned, so the planner module gains no dependency on adaptive. `learning.Store` gained `RevisionContext` (confirmed node to planner topic links, and the next planned session date per topic).

**Rule (`BuildRevision`, pure).** A confirmed graph node qualifies when its estimate is *weak* (enough evidence and the upper end of its 95% interval is below 60, the adaptive module's own definition) or it has linked questions past their review date. It becomes a suggestion only if the node is linked to a planner topic and that topic has no planned session today or later. Weak first (lowest estimate), then due (most overdue). Capped at 10. Each item carries its reason text and evidence; the report counts what was left out (`not_linked`, `already_planned`) so an empty list is explainable. The function never writes anything.

**Chain test.** `TestStudyLoopChain` (`internal/integration/learning_chain_test.go`): import syllabus as planner topics; import it into the graph (nodes auto-link to topics by title) and confirm; generate a plan; create linked questions and answer six wrong on Pointers and four right on Recursion; check the adaptive estimate, the profile's mastery and mistake count; check Pointers is *not* suggested while a session is planned, then is suggested (with attempts, reason and subject) once those sessions are skipped; Recursion (4/4) never is; the study-session row count is unchanged by reading suggestions; student B sees nothing. Mutation check: disabling the already-planned rule makes it fail at "link profile -> revision".

**Screens.** Web `/profile/learning` (nav "Learning Profile") and mobile `Learning` (dashboard card). Sections: suggestions, subjects (planner percent and practice accuracy kept apart), topic estimates (range or "not enough answers yet"), consistency, study sessions, repeated mistakes, and per-room sharing switches (private by default). Each section has "How this is calculated" built from the API's own metric definitions, so the text cannot drift from the formula.

**Limits.** The rule is a convention, not a validated model, and there is no evidence yet that acting on suggestions improves results. Suggestions need the student to have linked questions to confirmed graph nodes and nodes to planner topics; without that the page says so rather than guessing. "Add a session" links to the planner; it does not pre-fill a session. 
## Goals as built (migration 0025)

Three kinds, chosen so each can be counted from rows the app already holds and none needs a typed-in number: **topics done in a subject** (planner status `done`, counted today, not only since the goal began), **days with practice** (distinct UTC days with a practice answer between start and due date) and **study minutes done** (sessions marked `done` dated inside the range). A goal stores kind, optional subject, title, target, start and due date. Progress, percent, remaining, days left and status (`upcoming`, `active`, `met`, `missed`) are computed on every read by `Evaluate`; nothing about progress is stored or accepted from the client.

Deliberately not built: any "on track", pace or probability verdict (the screen shows the plain arithmetic: how many remain and how many days are left); goals shared with rooms (goals are private); recurring goals; notifications. `met` is evaluated live, so a goal reads as met only while the underlying data still meets the target (un-marking a topic changes it back); the date it was first met is not recorded. Limits: 20 goals per student (checked in the same SQL statement as the insert); a goal spans at most 366 days; target for topics cannot exceed the subject's current topic count at creation, but topics deleted later can make a goal unreachable, which shows as "missed" or stays active. Dates are UTC, so a late-evening answer in India may count for the next day. All three measures rest on student-set status or student-entered answers.

Tests: 2 unit (evaluation arithmetic and every validation rule, with hand-computed values), 1 PostgreSQL integration (`TestLearningGoals`: each kind's progress from seeded rows including excluded rows, live change when data changes, validation, isolation, update rules, missed status, cascade on subject delete, the 20-goal limit), 2 contract, 3 web, 3 mobile.
