# Advanced Document Intelligence (Evolution Phase 5): plan

Status: **slices A, B and C built** (B: originals, opt-in vision-API OCR, reprocessing; see "Slice B as built"). The old text about slice B below is the original plan. Decisions marked OPEN need the owner's answer before slice B. The owner chose to build slice A first and defer the OCR route.

## Objective
Turn "upload, extract text, chunk" into a reviewable pipeline: Upload → Validation → Extraction → OCR if required → Structure detection → Semantic chunking → Metadata extraction → Student review → Indexing. Every extracted item keeps provenance (page, method), a confidence, and a review state; uncertain content is never treated as authoritative.

## What exists today (audited)
- `internal/modules/assistant`: upload (PDF via `ledongthuc/pdf`, .txt, .md; type from content; 8 MiB, 300 pages), page-aware chunking, optional embeddings, hybrid retrieval with citations, reprocess, delete. Tables `documents` (stores extracted text, **not the original file**) and `document_chunks` (page number, tsvector, vector).
- Processing is **synchronous** in the upload request; no job queue; no status column.
- No OCR (a scanned PDF is rejected with `ErrNoText`), no tables, diagrams, maths, classification or confidence anywhere.
- Consumers that benefit: Knowledge Graph (`knowledge.ParseHierarchy` turns *pasted* syllabus text into a draft outline), PYQ (pasted paper text, or an uploaded document's text), Assistant retrieval.

## Dependencies and conflicts
1. **OCR needs an engine that is not in Go and not installed here** (no Tesseract; `pdftotext` exists on this machine only). Options: Tesseract in an isolated container/sidecar like `code-runner` (needs a download: OPEN), or an external vision API (sends student documents to a third party; opt-in only, like the assistant's provider). Without either, scanned PDFs cannot be supported, and I will not pretend otherwise.
2. **The original file is not stored**, so "reprocess" can only re-chunk the stored text, not re-run OCR or a better extractor. Real reprocessing needs the original kept (encrypted-at-rest is a deployment matter; private per student, deleted with the document): OPEN.
3. Synchronous processing will not survive OCR (seconds per page). Needs a status column and a background worker, which the runner pattern from Phase 4 and the coding worker already show.
4. Tables, diagrams and mathematics cannot be extracted reliably from a text layer alone. Plan: detect and *flag* them with page references (so the student sees "page 4 appears to contain a table") and keep the raw text; do not claim structured table or LaTeX recovery without a measured method.

## Proposed slices
- **A. Pipeline foundation (no new dependencies).** Migration: `documents` gains `status` (queued/processing/ready/failed/needs_review), `error`, `doc_type`, `doc_type_method`, `doc_type_confidence`, `extraction_method`, `extraction_confidence`, `reviewed_at`; new `document_pages` (page, text, method, confidence, flags such as `low_text`, `table_suspected`, `math_suspected`, `figure_suspected`) and `document_extractions` (kind: syllabus_topic / heading / metadata, value, page, confidence, status suggested/confirmed/rejected/corrected, original value). Background worker with stale recovery. Per-page confidence from measurable signals (characters per page, share of printable/dictionary-like tokens, replacement characters), heading and structure detection, document classification (syllabus / lecture notes / past paper / assignment / other) with visible rules and confidence, syllabus extraction reusing `ParseHierarchy`, and the review API (confirm, reject, correct). Evaluation on a small labelled set that I write, with results reported honestly.
- **B. Originals, OCR and reprocessing (needs your decisions).** Store originals privately, add an OCR step behind an interface with a Tesseract sidecar implementation, per-page OCR confidence, reprocess with a chosen method, and a comparison of OCR text against the text layer where both exist.
- **C. Web and mobile.** Review screen (page view, flagged regions, suggested items with confidence and source page, correct or confirm), status polling, reprocess, "send confirmed topics to the Knowledge Graph" (a student action, never automatic), indexing only after review for syllabus documents, cross-document search with page-level citations.

## Acceptance criteria
- A text PDF, a text-layer PDF with a table, an empty-text PDF and a corrupt file each produce the right status, page flags and error message.
- Every extracted item shows page, method and confidence; nothing unconfirmed reaches the Knowledge Graph or Planner.
- Another student can never read, list, confirm or reprocess my documents or extractions (404), covered by an integration test.
- Classification and syllabus extraction are measured on a labelled set, with precision/recall and failure cases written up; no claim beyond that.
- Retention: deleting a document deletes pages, extractions, chunks and the original.

## Honest scope statement
Digital PDFs, text files, structure, classification, syllabus extraction, review and provenance are achievable and measurable now. Scanned-PDF OCR depends on decision 1; tables, diagrams and mathematical notation will be detected and flagged, not faithfully recovered, unless a verified method is added later.


---

## Slice A as built

Deviations from the plan above, and why:
- **Synchronous, on demand, no worker.** Analysis is pure string work on text already stored in `documents.extracted_text`, so it takes milliseconds. A background worker and a `status` column on `documents` were not added; they belong with OCR (slice B), where they are needed. Analysis is run by the student (or, in slice C, offered right after upload), not automatically on upload, so the Assistant's upload path is unchanged.
- **Separate tables instead of altering `documents`** (migration 0019): `document_analyses` (one row per analysed document), `document_pages`, `document_extractions`. All use composite foreign keys to `(documents.id, user_id)` and cascade on delete.

### What it does (package `internal/modules/docintel`, engine version 1.0)
- **Page quality.** Per page: character count, a confidence = wordlike x (1 - min(1, 10 x garble)) x min(1, chars/150), and flags `low_text`, `garbled`, `table_suspected` (3 consecutive column-gapped or pipe-separated lines), `math_suspected` (3 math symbols or 2 formula-like lines), `figure_suspected` ("Figure N" lines). It measures whether the text *looks readable*, not whether it is correct. Tables, mathematics and figures are **flagged, not extracted**.
- **Headings.** Cues in order of confidence: "Unit/Chapter/Module N" 0.85, numbered 0.65, ALL CAPS 0.55, short Title Case 0.35.
- **Document type.** Weighted visible phrases per type (syllabus, lecture notes, past paper, assignment, other); the evidence (phrase, weight, count) is returned. Weak evidence (score under 4) yields "other" at confidence 0.2 rather than a guess. The student can override the type; the override persists across re-analysis.
- **Metadata.** Course code, credits and year pattern-matched in the first two pages only; they are strings that look like such values, not checked against any record.
- **Syllabus outline.** For documents typed as syllabus, the existing `knowledge.ParseHierarchy` suggests a unit > topic > subtopic outline with page and confidence.
- **Review.** Every item is `suggested` until the student confirms, rejects or corrects it (a correction keeps the original value). Re-analysis replaces only still-suggested items; reviewed items are kept and never re-suggested. Nothing is sent to the Knowledge Graph, Planner or indexing by this slice.

### Evaluation
Document-type rules on a 20-document corpus written by the developer (not real student documents): see `docs/docintel-evaluation.md`. Page-quality, heading and syllabus-extraction accuracy have **not** been measured against labelled real documents.

### Limits
No OCR; scanned PDFs still yield no text and cannot be analysed. No tables, diagrams or maths recovery. English-centric rules. The original file is still not stored, so analysis can only be re-run on the stored text. No web or mobile screens yet (slice C). No audit-log entries for review actions (they change only the student's own derived data).

---

## Slice C as built (screens)

- **Web** (`/documents`, sidebar "Document Review"): document list with status, type and pending count; per document: analyse or re-analyse, type with the matched evidence and an override, per-page readability with plain-language flags, and the metadata, outline and heading items each with page, method, clarity, status and Confirm / Reject / Correct / Undo. "Add confirmed topics to the graph" is a student action: it appears only when something is confirmed or corrected, lets the student pick the subject, and sends only confirmed or corrected outline items (as `Unit N: ...` / topic / indented subtopic text) to the existing Knowledge Graph import. Suggested and rejected items are never sent. "Mark as reviewed" records the review.
- **Mobile** (`Docs`, `DocReview`; dashboard card): the same review without the graph hand-off (the mobile app has no Knowledge Graph screens yet; the screen says so).
- Shared logic (`buildOutlineText`, `pendingCount`, labels) lives in the contracts package and is unit-tested.

### Still open after slice C
- Review does not yet gate anything automatically: confirmed topics reach the graph only through the explicit button; the Planner does not read documents; assistant indexing is unchanged (documents are indexed on upload as before, so the pipeline's "Student review → Indexing" ordering is **not** implemented).
- Cross-document retrieval changes, OCR, originals and reprocessing (slice B).
- Not exercised in a live browser or on a device. The importer reads indentation and "Unit N:" lines; a confirmed outline that has subtopics but no confirmed topic above them will import those subtopics as topics.

## Slice B as built (originals, OCR, reprocessing)

Owner decisions: OCR route = **external vision API**; originals kept in **PostgreSQL `bytea`**.

- **Originals.** Migration 0026 `document_originals` (bytes, sha256; composite FK, cascade). Kept for every new upload (≤ 8 MiB). Documents uploaded before 0026 have none (`has_original=false`), so "re-extract from original" is unavailable for them. Deleted with the document or account. **Excluded from the data export** (checksums only). Stored unencrypted at the application level; at-rest encryption is a deployment matter.
- **Scanned PDFs** (no text layer) are now stored, not rejected: `needs_ocr=true`, no chunks, not searchable or usable by the assistant until text exists.
- **OCR** (`POST /assistant/documents/{id}/reprocess {method:"ocr", confirm_external:true}`): the whole PDF is sent to the configured vision provider (Anthropic Messages API client, `AI_OCR_ENABLED=true` + `AI_API_KEY`, optional `AI_OCR_MODEL`). Every run needs the student's existing AI consent **and** `confirm_external:true` (web checkbox, mobile alert). Limits: 20 pages per run, 60 pages per student per day (429 `ocr_daily_limit`), 5-minute timeout. Failures save nothing and use no quota (502 `ocr_bad_reply`/`ocr_failed`, 503 `ocr_unavailable`/`ai_busy`, 504 `ocr_timeout`). Audit entry `doc.ocr`. The reply must contain exact `=== PAGE n ===` markers in order or it is rejected.
- **Reprocess methods:** `stored_text` (default, old behaviour, refused for a scan), `original` (re-run the text extractor on the kept file), `ocr`. Replacing text deletes the old extraction, pages and analyses, so earlier citations and suggestions no longer apply.
- **Trust labelling.** OCR text has `text_source=ocr_vision`; every OCR page carries the flag `ocr_unverified` and the document becomes `needs_review`. The page "readability" score is the existing heuristic, **not** an OCR accuracy measure.
- **Not verified:** no real vision provider was called. Only a fake provider and an `httptest` server were used, so OCR quality, real latency/cost, and large-PDF behaviour are untested. Text inside a scan could try to instruct the model (prompt injection); the output is used only as text and is never executed, but it can be wrong or contain injected content.
- **Not built:** Tesseract/local route (so scans always leave the server), background jobs (OCR is synchronous), scans over 20 pages, comparison of OCR with text layer, gating assistant indexing on review.
- Tests: `assistant/ocr_test.go`, `docintel_test.go` (`TestOCRPagesAreFlaggedUnverified`), `config_test.go` (`TestOCRConfig`), integration `TestOCRAndOriginals` (mutation-checked: dropping the confirm check, and the daily limit, each fail it), web and mobile assistant tests.

### Slice B review (defects found and fixed)
- **Write timeout.** The API's 60 s `WriteTimeout` would have cut the connection during a longer OCR run (up to 5 min), so the student would see a failure after the provider had been billed. The OCR path now extends its own write deadline to 6 min.
- **Quota race.** The daily limit was checked before and logged after the provider call, so parallel requests could all pass the check. One OCR run per student at a time is now enforced (429 `ocr_in_progress`). This guard is per API process; with several API instances a shared lock (e.g. a database advisory lock) would be needed.
- **Still open:** a failed provider call is not counted against the quota (only the request rate limit bounds retries); no test exercises a real long-running call, only the lock logic (`TestOCRRunsOneAtATimePerStudent`).

### Parser fuzzing and the PDF decompression bomb (Phase 8 follow-up)
Fuzz targets (`assistant/fuzz_test.go`, `docintel/fuzz_test.go`) cover PDF extraction, text detection, chunking, OCR reply splitting and the analysis engine. They check invariants (clean UTF-8, bounded pages/chunks/items, scores in 0..1, bounded time), not just "no crash". `go test` runs only the seed corpus; explore with `go test ./internal/modules/assistant -run '^$' -fuzz FuzzExtractPDF -fuzztime 60s`.

Coverage achieved: about 40 s per target (60 s for the analysis engine), single machine, Windows. No crashes or invariant violations found by the fuzzer. That is a short run, not a proof; the PDF library is third-party and the fuzzer only reached shallow structure (few "interesting" inputs for PDF). The fuzzer's throughput stalled for stretches; direct worst-case timing of the chunker at 2 MiB (`TestChunkingWorstCaseInputsAreFast`) was fast (<250 ms), so the stalls look like fuzz-engine behaviour, not slow inputs. This is an unconfirmed reading.

**Real finding, found by a hand-built test, not by the fuzzer:** a decompression bomb. A 508 KiB PDF whose stream inflates to 256 MiB cost 18 s CPU and about 3.5 GiB of allocation in the API process before being rejected; cost is linear, so an 8 MiB upload at a high ratio could stall or exhaust memory. Any signed-in student could send one. Fixed with three guards in `extract.go`: (1) every zlib stream is inflated into a counter before parsing, total budget 64 MiB, over budget = refused (`ErrPDFTooComplex`); (2) at most 2 PDF parses at once (503 `busy` otherwise); (3) the caller waits at most 30 s. Cost of the guard: a PDF whose streams inflate past 64 MiB (for example many big raw-pixel images) is refused. Tests: `pdfbomb_test.go`.

Still open: the guard only recognises zlib (Flate) streams, so a bomb hidden behind another filter chain (ASCII85, LZW, nested object streams) is not caught by the budget (the 30 s wait and 2-slot cap still bound the damage, but the parse goroutine cannot be killed and keeps running). The robust fix is to run PDF parsing in a separate process with CPU and memory limits, as `services/code-runner` does for untrusted code. Not built.

### Isolated PDF parsing (Phase 8 follow-up)
PDF parsing can run in a separate `pdfworker` process (`cmd/pdfworker`, protocol in `assistant/pdfworker.go`). Set `PDF_WORKER_PATH`; the Docker image builds it into `/pdfworker` and sets the variable. Per request the API starts the worker with an **empty environment** (no JWT secret, database URL or API keys), sends the PDF on stdin, reads one JSON reply capped at 8 MiB, and **kills the process after 30 s**. At most 2 workers run at once (503 `busy` otherwise). On Linux the worker also sets hard limits: 20 s CPU (25 s hard), 1.5 GiB data segment, no core dumps, plus a soft 768 MiB Go memory target. The 64 MiB inflate budget still runs, now inside the worker. If `PDF_WORKER_PATH` is set but not a file, the API refuses to start (it does not silently fall back); if unset, parsing stays in-process with the weaker guards above, and production logs a warning.

What was verified: unit tests build the real worker and check a normal PDF, garbage, a text-less PDF, the bomb, kill-on-timeout and slot release, worker crash, garbage and oversized output, and that no API secrets reach the child (stand-in workers). A Linux build run in a `python:3.12-alpine` container confirmed the rlimits really apply (`/proc/<pid>/limits`), that a file inflating to 48 MiB passes through them, and that 80 MiB is refused.

Not verified or not provided:
- **Not a sandbox.** The worker runs as the same OS user with the same filesystem and network access as the API. It contains CPU, memory and crashes, not a code-execution exploit in the PDF library. For that, run it in a container without network and with a read-only filesystem, or add seccomp; the compose file only caps the whole API container (3 GiB, 256 pids).
- Windows and macOS get only the 30 s kill, no memory cap (development only).
- I did not make a file trip the CPU or data limit, so the exact failure behaviour of those limits (SIGXCPU or Go runtime crash, both seen by the API as a failed worker) is by design, not observed.
- One process per request costs about 10 to 20 ms of start-up; I did not benchmark it under load.
- The production compose stack was edited but never run.
