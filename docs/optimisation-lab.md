# Optimisation Research Lab

Research question: *which optimisation strategy produces the most effective feasible personalised study schedules under different workloads?* This document describes the shared problem model and what has been built. Results are in `docs/optlab-report.md`.

## Decisions (made by Claude with the user's go-ahead; revisit if you disagree)

- **Go, in-process, not a Python service.** The algorithms are small, the existing scheduler is Go, and a service would need a new container image (no download without permission). The boundary is a pure function from a `Problem` to a `Solution` (`algo.go`), so a Python service could replace it later without touching the API. This follows the brief's "do not introduce microservices unnecessarily"; move computation out only if profiling justifies it (a 4000-evaluation run takes about 0.1 to 0.2 s).
- **The optimisation book was never supplied**, so nothing here claims to follow it. Algorithms are implemented from their standard published formulations and named as such in the code. **Modified GWO is not implemented**: the brief allows it only if its formulation is verified, and that cannot be done without the source.
- **A real-valued random-key encoding** is shared by every search algorithm: one ordering key and one preferred-day key per session unit. A decoder turns any vector into a schedule that satisfies the hard constraints by construction, which also lets continuous methods (PSO, GWO) use the same genome as the GA.

## The problem (`model.go`)

Inputs: days with availability windows, classes (blocked time) and already-studied minutes; tasks (minutes, priority, difficulty, subject, optional deadline day, optional "revises task X"); settings (daily limit, session length, break); preferred study periods; objective weights.

Difficulty enters the problem **only through priority** (the generator sets priority from importance and difficulty). It is not a separate term in the objective; that is a simplification.

**Hard constraints** (checked by `Violations`, independent of the decoder): sessions inside availability, outside classes, never overlapping, a break between sessions in the same stretch of free time, daily minutes (including already completed ones) within the limit, no task over-scheduled.

**Soft objectives** (`objective.go`, each 0 to 1, combined with default weights): coverage 0.35 (priority-weighted share of work placed), deadline 0.25 (share of deadline work placed on or before the due day), balance 0.15 (`1/(1+CV)` of daily minutes), context switching 0.10 (fewer subject changes between consecutive same-day sessions), preference 0.10 (minutes inside preferred periods), revision 0.05 (revision minutes placed after the last session of the task being revised). **These weights are my judgement, not validated**; the conclusions below depend on them.

## Algorithms (`algo.go`)

| Name | What it is |
| --- | --- |
| `greedy` | The scheduler CampusOS ships (`planner.Schedule`), unchanged. Knows nothing about deadlines, subjects, preferences or revision. |
| `greedy_edf` | Deterministic rule that knows the objective: earliest deadline first, then priority; earliest day with room; revision last. Shares the decoder. Exists so search must beat a sensible heuristic, not just the shipped scheduler. |
| `random` | Random search with the same evaluation budget. The sanity baseline for every metaheuristic. |
| `ga` | Real-coded genetic algorithm: tournament selection (3), BLX-0.5 crossover (p 0.9), Gaussian mutation, elitism 2, population 40. Textbook defaults, **not tuned**. |
| `pso` | Global-best particle swarm (Kennedy and Eberhart 1995) with inertia weight (Shi and Eberhart 1998) and the Clerc-Kennedy constants (w 0.7298, c1 = c2 = 1.49618), 30 particles, velocity clamp 0.2. **Not tuned.** |
| `gwo` | The original Grey Wolf Optimizer (Mirjalili, Mirjalili and Lewis 2014): alpha, beta and delta guide a 30-wolf pack, a falls linearly 2 to 0 over the budget. **Not tuned. No modified variant.** |

Citations are from memory and should be checked against the originals before they are quoted in any write-up. All search algorithms get the same evaluation budget on the same instance, not the same iteration count.

## Experiments (`experiment.go`, `cmd/optlab`)

Instances are generated (`generate.go`): a synthetic week with evening availability on weekdays, longer weekend windows, some evening classes, 6/10/14/18 tasks for light/medium/heavy/overloaded workloads (demand 0.35/0.7/1.0/1.4 of capacity), deadlines on about half the tasks and revision tasks for about a quarter. **They are invented test beds, not models of real students.**

Reproducibility: instance seeds are 1..N; each algorithm run's seed is derived from (instance, repeat, algorithm name), so adding an algorithm never changes another's numbers. The same command prints the same numbers except run times. Each run's schedule is re-checked by the independent validator and the report states the share that passed. Statistics: mean, SD, 95% t-interval, paired differences per instance against each deterministic baseline with better/worse/equal counts, run time, stability (mean SD of the objective across repeats on the same instance) and convergence (mean best-so-far at 20 points of the budget).

Run: `go run ./cmd/optlab -instances 20 -repeats 3 -evals 4000` from `services/api`. `-weights coverage_first|deadline_first|equal` re-runs the study under other objective weightings to see how far a conclusion depends on our default; `-algos` and `-workloads` select subsets. Pairwise comparisons are reported against both deterministic baselines and between every pair of search algorithms.

## API, history and dashboard (slice C)

- Package `internal/modules/optimisation`, mounted at `/api/v1/optlab` (see `docs/api-spec.md`). Experiments are validated, stored (`optlab_experiments`, migration 0018), run in a bounded background runner (2 at once server-wide, 1 active per student, 50 stored per student, at most 1,000,000 objective evaluations per experiment) and stored with reproducibility metadata (engine version, Go version, SHA-256 of the configuration, seed rules, weights).
- Cancellation: deleting a running experiment cancels it between runs. Server shutdown fails running experiments with a clear message; on startup any leftover queued or running row is marked failed, so nothing is stuck forever.
- The web dashboard (`/optlab`) offers configuration (workload, instances, repeats, evaluation budget, algorithms, preset or custom weights), shows constraints, objectives and the dataset, polls while running, and presents results with 95% intervals, a comparative chart, a convergence chart (both SVG, each with a text or table equivalent), paired comparisons, the reproducibility panel, history, and exports (JSON and three CSV tables).
- Reproducibility is guaranteed only for the same engine version: re-running a stored configuration should reproduce every number except run times. Nothing yet checks this automatically against old stored results.
- Limits: results describe generated weeks under our own objective; the lab does not use or recommend anything about a student's real plan; runs share the API process's CPU (bounded, but a dedicated worker would be better at scale); the mobile app has no export (the web app does).

## Mobile

`Optlab` (configure, constraints, history) and `OptlabResult` (status with polling, results with 95% interval bars, convergence at 25/50/75/100% of the budget, paired comparisons, reproducibility, delete) reuse the web contracts and validation. Charts are plain views with a spoken summary per row; there is no SVG dependency. Export is web-only for now.

## Not built yet

Mobile export (JSON/CSV share); a fair parameter-tuning study for the metaheuristics; Modified GWO (needs a verifiable source); real student data (deliberately not used).
