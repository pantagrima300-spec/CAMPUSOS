# CampusOS evolution: Phase 0 foundation audit and roadmap

Scope: the "Advanced Intelligence, Research and Product Evolution" prompt. Based on the repository as it stands after Phase 9 of the original build. Nothing here was changed in code; this is a read-only audit plus a plan. Statements marked **(verified)** were checked in the repo or by running its tests in this session; **(not checked)** means I did not look.

## 1. Reference materials

| Reference | State |
| --- | --- |
| Repository | Inspected. |
| Figma link in this prompt | **Not provided: the prompt still contains the literal text `[PASTE FIGMA LINK HERE]`.** The earlier Figma Make link (CampusOS Student Workspace) was applied to web and mobile in an earlier session; that is the only Figma reference I have. No new design was inspected. |
| Optimisation book | **Not provided in the prompt** (placeholder text). Two candidates exist in `Desktop\AP NOTES`: *Optimization Algorithms in Machine Learning* and *Evolutionary Machine Learning Techniques*. I only read the tables of contents. The first has chapters on PSO (4.3), GA (4.5), Grey Wolf Optimizer foundations and mathematical model (ch. 6) and a Modified GWO (ch. 9, applied there to neural-network training for stock prediction). The second is an edited multi-author volume (GA, PSO, GWO, multi-objective PSO, feature selection). **I have not read any equations or pseudocode, so nothing is implemented from either yet.** Please confirm which one is "the book" before Phase 4. |

## 2. Existing feature inventory (what the code actually does)

| Area | Reality | Gap against the new prompt |
| --- | --- | --- |
| Identity, workspace | Email/password, JWT access + rotating refresh cookie, university/department/programme/semester as student-chosen metadata. Audit log table exists and is written by auth and rooms. | Audit log not written by most data modules. |
| Academics | Subjects, timetable, assignments, exams, self-tracked attendance. | None blocking. |
| Planner | `topics` (flat: title, difficulty 1-5, minutes, status), availability windows, transparent priority score, **deterministic greedy scheduler**, pasted-text syllabus import (`syllabus.go`: regex list-marker stripping, one level, no hierarchy). | **No hierarchy, no prerequisites, no unit/subtopic, no extraction from uploaded syllabus files.** |
| Assistant | Upload PDF/txt/md, text extraction (`ledongthuc/pdf`), chunking, Postgres full-text retrieval; optional embeddings with a `vector` column (null when no provider). Consent and daily quota. | **No OCR (scanned PDFs are rejected), no tables/diagrams/math, no page-level provenance or confidence, no student review step, no reprocessing.** pgvector is installed but unused without an embedding provider. |
| PracticeLab | Own question bank: kinds `mcq`, `numerical`, `short`; unit as free text; optional topic link; difficulty 1-3; source `own/pyq/textbook/other` + year + label; sessions, attempts, bookmarks. | **No long-answer, programming, conceptual or interview kinds; no marks, estimated time, collections; no PYQ file ingestion, similarity, frequency analysis or coverage gaps; no timer or hints.** |
| Coding Arena | Separate `code-runner` service, Docker sandbox per run, queue in Postgres, hidden tests judged server-side. | **Python and JavaScript only** (no C++, Java, Go); no memory/runtime display, hints, editorial or complexity guidance (to verify). |
| Insights | Rule-based, explainable skills and recommendations, Wilson intervals, level gating at 5 attempts, trend, review-due, learning path, optional AI explanation. | **This is the "Stage 1 explainable baseline" of the Adaptive Engine, already built.** No BKT/IRT, no confidence ratings, no prerequisite use, no evaluation harness. |
| Career | Phase 9 tracker. | Out of the new prompt's scope. |
| Rooms | Shared rooms, chat, timers, WebSocket. | Analytics sharing controls do not exist. |
| Optimisation | **Nothing** beyond the greedy scheduler. No experiment framework, no Python service. | Entire System 4 is new. |
| Error diagnosis | **Nothing.** Attempts store correctness and time only (no wrong-answer category, no confidence). | Entire System 6 is new. |
| Knowledge graph | **Nothing** (no nodes/edges, no prerequisites). | Entire System 1 is new. |

Do not read the existing UI as proof of the above: the table is from the schema, handlers and tests.

## 3. Database and API assessment

- 11 migrations, PostgreSQL 16 with `pgvector` and `pgcrypto`. **Only `*.up.sql` files exist: there are no down migrations and no rollback strategy** (the prompt asks for one). Verified by listing the migrations directory.
- Ownership model is strong and consistent: `UNIQUE (id, user_id)` plus composite foreign keys, so cross-student references are impossible at the database level. New graph tables should follow it.
- `topics` is the natural anchor for the graph, but it is flat and per-student. A graph needs either new `knowledge_nodes` that optionally point at `topics`, or a migration extending `topics`. I recommend new tables and a one-way link, because changing `topics` would ripple through the planner, practice and insights modules (all use it).
- Retention is documented as "to be implemented in Phase 10"; Phase 10 of the original plan (mobile completion, security review, deployment, backups) **has not been done**. `docs/deployment.md` says "Not yet defined".
- No shared event mechanism between modules (modules call each other's stores directly or compose in SQL). The "cross-module workflows" in System 8 need a small, explicit in-process event or service boundary; a message broker is not justified.

## 4. Security assessment

Present: argon2/bcrypt-style password handling and token rotation (see `docs/security.md`), per-user filtering on every statement, rate limiting, input validation, upload sniffing by content, sandboxed code execution, consent for sending document text to third parties.
Gaps relevant to the new prompt: no OCR sandboxing (OCR and PDF parsing of hostile files should run out-of-process), audit log coverage is narrow, no backup/restore or retention implementation, no down migrations, the Python optimisation service would add a new trust boundary that must not have database credentials, and room-sharing of analytics needs an explicit consent model.

## 5. Figma assessment

Web and mobile follow the earlier Figma Make reference with light and dark themes. **Not compared against any new frame.** I will not claim fidelity to a design I have not seen. Mobile was never run on a device, only tested and bundled.

## 6. Technical debt and constraints

- Mobile has never run on a real device or emulator.
- Intelligence thresholds in Insights and Career are untuned judgement calls (documented as such).
- Docker is needed for the runner and for tests against PostgreSQL; CI runs Go tests with `-race`, JS typecheck, tests and the web build. CI does not start the runner or run integration tests against Postgres unless configured **(not checked in detail)**.
- A student-level corpus is tiny. Anything statistical (BKT parameter fitting, IRT calibration, PYQ frequency analysis) will have very little data per student; see feasibility below.

## 7. Dependency map of the eight systems

```
Document Intelligence (5) ──► Knowledge Graph (1) ──► Planner changes ──┐
                                   │                                    ▼
PracticeLab+PYQ (2) ◄──────────────┤                       Optimisation Lab (4)  (needs only
   │                               │                       existing topics/availability, so
   ▼                               ▼                       it is independent of 1, 5)
Adaptive Engine (3) ◄── Error Diagnosis (6, needs attempts with wrong-answer data)
   │
   ▼
Learning Dashboard (7) ──► Cross-module workflows (8) ──► Hardening (all)
```

Key observations:
- **System 4 (Optimisation Lab) has no dependency on the graph or documents.** It needs only topics, availability and fixed classes, all of which exist. It can be built any time after the audit.
- System 1 is the hub: 2, 3, 5 and 6 all want topic-level links. It rightly comes first.
- System 5 (OCR) is heavy and risky; the graph does not need it. Graph v1 can ingest the existing pasted/uploaded text.
- System 3 stage 1 exists (Insights). Stages 2-4 need prerequisite edges (System 1) and richer attempt data (System 2).

## 8. Research feasibility

- **Optimisation study:** feasible and well-posed (compare greedy, GA, PSO, GWO under identical constraints, seeds, statistics). Discrete scheduling needs a defined encoding (e.g. random-key or permutation-with-repair) for PSO/GWO, which are continuous methods; the repair/decoding rule affects results as much as the algorithm and must be fixed and reported. Real student schedules are small, so a plain greedy or exact method may win; the experiment must be allowed to show that. Synthetic workloads must be labelled synthetic.
- **Modified GWO:** the supplied book has one (ch. 9). It is formulated for neural-network weight training, so using it for scheduling requires an adaptation I would have to justify, or it should be omitted, as the prompt says.
- **BKT / IRT:** need many responses per skill per student (BKT) or per item across many students (IRT). One student's own self-written question bank cannot support IRT calibration; BKT parameters cannot be fit per student. Realistic path: keep the explainable estimator, add a simple spaced-repetition model, and evaluate BKT with fixed prior parameters only on simulated data, labelled as such. Learning-improvement claims need controlled use over time that does not exist yet.
- **PYQ intelligence:** frequency and coverage over a student's own uploaded papers is feasible; similarity via lexical methods first, embeddings only if a provider is configured. It must say "observed in your uploaded papers", never "likely to appear".
- **Error diagnosis:** categories cannot be derived from correctness alone. Needs either student self-tagging of mistakes (reliable, simple) or an LLM guess (labelled uncertain, unevaluated). I recommend self-tag plus rules first.
- **OCR / tables / math:** needs an OCR engine (e.g. Tesseract) in a sandboxed worker. Quality on handwriting and math notation will be poor; extraction must carry confidence and a review step.

## 9. Conflicts with the existing architecture (to decide, not to ignore)

1. **Python optimisation service** vs. "do not introduce microservices unnecessarily": acceptable if it is a stateless job runner like `code-runner` (no DB access, Go API owns persistence). Justification: the algorithms are research code that benefits from NumPy and fast iteration. Alternative: implement them in Go inside the API's module, which avoids a new service but makes research iteration slower. **Decision needed.**
2. **More coding languages (C++, Java, Go)** require new Docker images (downloads, which I will ask about before pulling) and compile steps in the runner.
3. **Question kinds** (`long`, `code`, `conceptual`, `interview`) require changing CHECK constraints on `questions`; doable by migration without data loss.
4. **Rollback strategy**: introduce `*.down.sql` files from the new phases onward, and document that earlier migrations are forward-only.
5. **The prompt's phases are numbered 0-8, the original build's 0-10.** Original Phase 10 (production readiness) is still outstanding and overlaps new Phase 8. I propose merging them.

## 10. Roadmap

Each phase ends with tests, security notes, honest limitations, changed files and a suggested commit message, and stops for your review.

| Phase | Deliverable | Smallest safe slice first | Acceptance |
| --- | --- | --- | --- |
| 1 Knowledge Graph | `knowledge_nodes`, `knowledge_edges` (kind, provenance `extracted/student`, confidence, status `suggested/confirmed/rejected`), node-to-topic link; recursive-CTE traversal (prerequisite chain, gaps, cycle prevention); import hierarchy from pasted or uploaded syllabus text with review/correct UI; attach documents and questions to nodes; navigable graph view; recommendation hook returning "revise prerequisite X" with reason | Nodes, edges, hierarchy import, review UI, prerequisite-gap query | Isolation test, cycle rejection, confirmed vs suggested separation, extraction never auto-confirmed, tests on traversal, web + mobile read view |
| 2 Advanced PracticeLab | New kinds and metadata (marks, time, collections), PYQ paper ingestion with review, topic mapping, lexical similarity, frequency/coverage report labelled as observed history, timed sets, hints | Metadata + kinds + collections, then PYQ pipeline | Migration with data preserved, no "prediction" wording, tests |
| 3 Adaptive Engine | Stage 1 reuse of Insights; confidence ratings; spaced-repetition scheduling; next-question selector using graph prerequisites; offline evaluation harness (calibration, coverage); BKT/IRT only on simulated data and labelled | Confidence capture + selector with reasons | Evaluation numbers reported with sample sizes; no mastery claims |
| 4 Optimisation Lab | Shared constraint model and objective in Go or Python (decision above); greedy, GA, PSO, GWO (+MGWO only if verified in the book and justified); seeded experiment runner, repeated trials, mean/SD/CI, convergence logs, export, dashboard | Constraint model + objective + greedy + GA with tests, then PSO/GWO | Reproducible from a stored seed/config; hard constraints 100% enforced; results include cases where greedy wins |
| 5 Document Intelligence | Sandboxed extraction worker, OCR, page provenance and confidence, review/reprocess, structure detection feeding the graph | Page-level provenance and confidence for digital PDFs, then OCR | Hostile-file tests, ownership tests, uncertain text flagged |
| 6 Error Diagnosis | Student mistake tagging, rule-based diagnosis, uncertain-label UI, repeated-pattern tracking, coding hints from failed-test class without leaking hidden tests | Self-tagging and rules | No leakage test, measured before/after on targeted practice only if data exist |
| 7 Dashboard and workflows | Learning profile with defined metric formulas, sharing controls for rooms, explicit workflow chain with events | Metric catalogue first | Every metric traceable; sharing off by default |
| 8 Hardening | Down migrations, audit coverage, backups/restore drill, retention, load tests, CI with Postgres + runner, original Phase 10 items | | Documented and exercised |

**Suggested order tweak:** build Phase 4 (Optimisation Lab) earlier if the research is the priority, because it has no dependencies. I kept the prompt's order as the default.

## 11. Smallest safe first milestone

Phase 1, slice A: migration `0012_knowledge_graph` (nodes + edges + provenance/confidence/status + composite ownership keys, with a down migration), a Go `knowledge` module (CRUD, recursive traversal, cycle rejection, hierarchy import from syllabus text that reuses `ParseSyllabus` and produces **suggested** nodes only), contracts, a minimal web review screen, and tests. Visual graph rendering and cross-subject links come in slice B after you have reviewed slice A.
