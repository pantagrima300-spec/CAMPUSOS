# Performance measurements (Evolution Phase 8, slice C)

What was measured, on what, and what it does **not** show. Reproduce with `scripts/loadtest/run.sh` (needs Go and the
development PostgreSQL container; it creates and drops its own database `campusos_load` and never touches the dev or
test data).

## Method

- `services/api/cmd/loadtest`: standard library only. A closed-loop test: each of *c* workers sends the next request when
  the last one finishes, picking from a fixed mix of 16 read endpoints (the aggregation-heavy ones students open most)
  and one of 20 synthetic students at random. Five seconds of warm-up are discarded. p50/p95/p99/max are per route.
- `scripts/loadtest/seed.sql` adds synthetic data: background students that never log in, plus subjects, topics,
  questions, practice sessions and answers for every student (60% right, random timings).
- Rate limits are lifted for the run: this measures handlers and queries, not the limiter.
- **Machine:** Windows 11, 16 logical CPUs. The load tool, the API **and** PostgreSQL (a Docker Desktop container) all
  share it. Real deployments will differ; treat numbers as relative, not as a capacity promise.

## Results

| Run | Data | Concurrency | Requests | Errors | Throughput | Overall p50 / p95 / p99 |
|---|---|---|---|---|---|---|
| A | 320 students, 360 answers each (115,200 answers, 28,800 questions) | 16 | 18,328 | 0 | 611 req/s | 23 ms / 74 ms / 94 ms |
| B | 70 students, **3,600 answers each** (252,000 answers) | 8 | 5,116 | 0 | 171 req/s | 29 ms / 158 ms / 205 ms |

Selected routes, p50 / p99 (run A, then run B):

| Route | A | B |
|---|---|---|
| `/me`, `/academics/subjects`, `/learning/goals` | 5 ms / 11 ms | 5 ms / 22 ms |
| `/planner/plan`, `/knowledge/graph` | 20 ms / 35 ms | 21 ms / 56 ms (graph 20 ms / 57 ms) |
| `/practice/progress` | 33 ms / 56 ms | 85 ms / 132 ms |
| `/adaptive/next` | 30 ms / 49 ms | 60 ms / 111 ms |
| `/learning/revision-suggestions` | 37 ms / 66 ms | 64 ms / 119 ms |
| `/learning/profile` (slowest route) | 75 ms / 117 ms | 162 ms / 253 ms |

**Reading it:** at 10 times more answers per student, the heaviest routes roughly doubled, so they grow with the size of
a student's history, but gently. Nothing errored and no route went past 300 ms at the largest volume tried.

## Query plans

`LOAD_EXPLAIN=2 scripts/loadtest/run.sh` enables `auto_explain` on the scratch database and logs the real plan (with
timings) of every statement over 2 ms while the load runs. The top statements by total time were the question list,
the per-subject summaries, the practice facets, the planner topic list and the adaptive unit query; **every one of them
used index scans** (`questions_user_subject`, `question_attempts_user_question`, `topics_user_subject`,
`subjects_user_semester`) with a single execution under 9 ms. The only sequential scans were on tables that were empty
in the test (bookmarks, study sessions, assignments, exams). **No index was added: the evidence did not call for one,
and an unneeded index only slows writes.**

## Limits of these numbers

- One machine, client and server sharing CPUs; no network latency; PostgreSQL in a desktop container.
- Reads only. No writes under load (answering questions, creating sessions), no WebSocket rooms, no uploads, no
  code-runner or AI calls, and no login storm (password hashing with Argon2id is deliberately slow, so login throughput
  is its own question, bounded by the 0.5 per second per IP limit).
- Synthetic data is uniform: every student has the same shape. Real data is skewed; a student with 50,000 answers or a
  syllabus with thousands of topics was not tried.
- `/learning/profile` loads a window of answers and computes in Go; it was not profiled below the SQL level. If it
  becomes a problem the first thing to look at is caching or narrowing the window, not an index.
- Closed-loop load understates tail latency compared with real arrivals.
