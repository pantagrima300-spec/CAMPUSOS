# Advanced Document Intelligence (Evolution Phase 5): plan

Status: **slices A and C built** (backend, contracts, web and mobile review screens). Slice B (OCR, originals, reprocessing) is not started. Decisions marked OPEN need the owner's answer before slice B. The owner chose to build slice A first and defer the OCR route.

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

