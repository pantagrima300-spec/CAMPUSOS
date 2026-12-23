# Document-type rules: evaluation (engine 1.0)

**Read this first.** The corpus is 20 short documents I wrote while building the rules (5 syllabus, 4 past paper, 3 assignment, 4 lecture notes, 4 other, plus one deliberately mixed). The rules were tuned by reading examples like these, so the score is an optimistic regression check, **not** an estimate of accuracy on real student documents. No real student document was used or should be added without the student's consent.

Reproduce: `cd services/api && go test ./internal/modules/docintel -run TestClassifierCorpus -v`

| Result | Value |
|---|---|
| Accuracy | 18 / 20 |
| syllabus | tp 5, fp 0, fn 0 |
| past paper | tp 4, fp 0, fn 0 |
| lecture notes | tp 3, fp 0, fn 1 |
| assignment | tp 2, fp 0, fn 1 |
| other | tp 4, fp 2, fn 0 |

**Failures (both deliberate hard cases):** an assignment phrased as "Homework ... hand in next Monday" and a lecture note that is plain prose with no cue words. Both fell back to "other" with confidence 0.2, which is the intended failure mode (abstain, let the student set the type) rather than a confident wrong label.

**What this does not show:** performance on scanned or noisy text, other languages, documents mixing several types, or unseen phrasing. Confidence values are heuristic scores, not calibrated probabilities. A fair evaluation needs a labelled set of real documents contributed with consent, split into tuning and held-out parts.

Not evaluated at all: heading detection, page-flag detection (table, maths, figure), metadata patterns, and the syllabus outline (the outline reuses the Phase 1 parser, whose accuracy is also unmeasured).
