# AI Error Diagnosis (Evolution Phase 6): plan and as-built notes

Status: **slices A, B and C built** (backend, contracts, web and mobile screens). The optional language-model comparison was deliberately not built (see slice C notes).

## Objective
Analyse a student's wrong answers, name the *possible* cause with the evidence behind it and a visible uncertainty label, point to the student's own relevant notes, recommend targeted practice, track repeated patterns, and (later) measure whether targeted practice helps. For coding, use failed-test outcomes for progressive hints.

## Research standards applied (master prompt section 14)
1. **Baseline first**: a deterministic, rule-based diagnoser over data we already hold. No language model in slice A.
2. **Measurable**: the only ground truth for "why did this student get it wrong" is the student. So the API records the student's agree / disagree / correction on every diagnosis, and that agreement rate is the real accuracy signal. Until enough feedback exists, no accuracy claim is made.
3. **Advanced method later** (slice C, optional): an LLM-written explanation or classification, compared against the rule baseline on the same student-labelled attempts, behind the existing AI consent gate.

## What data exists (audited)
- `question_attempts`: correctness, selected option, numeric response, self-grade (short answers), self-reported confidence 1–3, client-reported seconds (unverified), timestamps. `questions`: kind, numeric answer and tolerance, explanation, model answer. Knowledge graph: node links for questions and documents, confirmed REQUIRES edges.
- Coding: `coding_submissions` (verdict, language, source) and `coding_results` per test (verdict, stdout, stderr, input, expected). Tests are the student's own.
- **Not available**: the student's working, free-text reasoning, which option was a "trap" (distractors carry no meaning), a language-model call for explanations (the assistant's generator exists but is consent-gated).

## What can and cannot be told apart (honest scope)
Spec categories vs what the data supports:
- **Calculation error** (numerical only): detectable from the response versus the answer (sign flip, power of ten, near miss).
- **Missing prerequisite**: detectable when a confirmed REQUIRES prerequisite has enough attempts and low accuracy.
- **Conceptual misunderstanding**: only *suggested* by confident wrong answers and repeated failure; never established.
- **Careless slip**: suggested by "answered correctly before" or an unusually quick answer.
- **Incorrect formula vs reasoning error**: not separable from final answers alone. These are reported as "unclear", not guessed.
- **Syntax / edge case / complexity** (coding): slice B, from verdicts and stderr.
Every diagnosis is a ranked hypothesis list with evidence strings, labelled "likely" (medium evidence) or "possible" (weak), or "unclear" when nothing fired. There is no numeric probability.

## Slices
- **A (this slice, backend).** Practice-answer diagnoser, per-attempt evidence, recommendations (student's own linked notes, practice on the weak prerequisite or the same topic), repeated-pattern report with a minimum-observation rule, student feedback storage, simulation-based check that the rules do what they claim.
- **B.** Coding diagnosis and progressive hints (levels that never print expected output before the student has seen a failing case themselves).
- **C.** Optional LLM explanation compared with the baseline, "did targeted practice help" report (observational, with regression-to-the-mean caveats), web and mobile screens.

## Acceptance criteria (slice A)
- Another student's attempt returns 404 on every route.
- Each rule has a unit test on constructed facts, including the cases where it must *not* fire.
- A correct attempt is never diagnosed.
- Patterns below 3 observations are reported as insufficient, not as findings.
- Feedback is stored per attempt and can be changed.

---

## Slice A as built (`internal/modules/diagnosis`, routes `/api/v1/diagnosis`, migration 0020)

- **Computed on request, not stored.** Only the student's feedback is stored (`diagnosis_feedback`, one row per attempt, composite foreign key to the attempt so it cannot reference another student's attempt; the migration adds a redundant `UNIQUE (id, user_id)` to `question_attempts` for that purpose).
- **Rules (engine 1.0).** Strength is `Medium` ("likely") or `Weak` ("possible"); there is no probability.
  - *Calculation* (numerical questions): sign flipped (medium); response is the answer x 10^k for k in -3..3, k not 0 (medium); within 5% of the answer but outside tolerance (weak, or medium when within 5x the tolerance).
  - *Missing prerequisite*: a confirmed REQUIRES prerequisite of the question's topics with at least 3 answers in 90 days and under 50% right (medium; evidence lists the counts).
  - *Conceptual*: very sure (confidence 3) on a non-numerical wrong answer (medium); missed 3 or more times and never right (medium); under 40% right on the topic with at least 4 answers (weak); very sure on a numerical answer that matches no slip pattern (weak).
  - *Careless slip*: right last time (medium) or right earlier (weak); answered in at most 25% of the student's own median time, only when the student has 10 or more timed answers (client-reported seconds, unverified).
  - Nothing fires: `unclear`, which is shown as a result, not hidden.
  - Ranking: strength, then calculation, prerequisite, conceptual, slip. Other fired rules stay visible as alternatives.
- **Recommendations.** The student's own notes linked to the question's topics and to any weak prerequisite (via Knowledge Graph links, so only documents the student attached); up to five of the student's own other questions, on the weak prerequisite if there is one, else the same topics, else the same subject, wrong-last first, then unattempted.
- **Patterns.** Over the last 90 days (at most 300 wrong answers): primary-cause counts, shown only when at least 3; `unclear` is always shown so the unexplained share is visible; questions missed 3 or more times. Fewer than 3 wrong answers yields a "not enough" note.
- **Not explained here:** the underlying concept. The text per category is fixed guidance, not subject teaching (that needs retrieval plus a model, slice C).
- Topic and prerequisite accuracy are computed "as of now", not as of the attempt's time, so an old attempt can be explained using later answers.

## Checks
- Unit tests for each rule including where it must not fire (needs enough attempts, a correct answer is never diagnosed, a speed signal needs a personal median, repeated misses with an earlier success do not count), ranking and tie-break, pattern minimums.
- `TestInjectedCauses`: 2,000 attempts with causes injected exactly as the rules define them were all recovered, and the calculation rule fired on 26 of 2,000 (1.3%) random wrong numerical answers. This only shows the code does what the rules say. **It is not evidence that the rules identify real students' reasons.**
- Integration test on PostgreSQL: 401 and per-student 404 on every route, a sign-flip with a weak prerequisite (calculation first, prerequisite as alternative, the student's note and prerequisite practice recommended, the missed question not recommended), a correct answer gets nothing and refuses feedback, feedback validation and change, patterns respect the minimum, cascade delete.

## Limits
Validity is unmeasured until students rate diagnoses; the feedback endpoint exists for that, but no screen yet. Conceptual and slip hypotheses are weak proxies. Multiple-choice distractors carry no meaning here, so a wrong option says little. Short answers are self-graded, so their correctness is the student's own judgement. English-free (numbers and history only), so no language limits, but also no content understanding.

---

## Slice B as built: coding diagnosis and progressive hints (migration 0021)

Routes (same prefix): `GET /coding/recent`, `GET /coding/{submission_id}` (optionally `?hint=1|2|3`), `GET /coding/patterns`, `PUT /coding/{submission_id}/feedback`. Only judged `submit` submissions are diagnosed; accepted, plain `run` and `internal_error` outcomes (not the student's code) are not.

**Rules (engine 1.0), from the verdict, per-test results and the error text:**
- *Syntax error*: the failing test's error is SyntaxError, IndentationError or TabError (likely; the line is read from the traceback).
- *Crash while running*: any other exception name (likely), with a plain-language meaning for common ones (NameError/ReferenceError, TypeError, IndexError, KeyError, ZeroDivisionError, ValueError, RecursionError/RangeError, AttributeError, EOFError); an output-limit verdict is treated as a probable endless loop. An EOFError on a test with no input adds a weak edge-case hypothesis.
- *Too slow or too large*: time or memory limit (likely); notes when larger inputs took longer.
- *Output formatting*: wrong answer where the output equals the expected output after collapsing whitespace, ignoring letter case, or comparing numbers token by token (likely).
- *Edge case*: wrong answer where the failing test is empty, the only one containing a zero or a negative number, a single value among longer passing tests, or smaller than every passing test (likely when other tests passed, weak otherwise).
- *Logic error*: wrong answer on every test, or on some tests with no edge shape (possible only).
- Repeated identical outcomes on the same problem are noted in the evidence.

**Hints** (three fixed levels per category, chosen by the primary cause): 1 "Think" (a question), 2 "Where to look" (line number, kind of input, what to check), 3 shows the failing test (input, your output, expected) or the error message. Levels 1 and 2 never contain expected output (unit- and integration-tested). **Tests here are the student's own**, so nothing is hidden from them; the schema has no hidden-test flag. If hidden tests are ever added, level 3 must be restricted to tests the student has already seen.

**Evidence base.** The 15 error-text fixtures in `testdata/stderr.json` are real output captured by running small broken programs with Python 3.14 and Node 24 on the development machine (the sandbox uses Python 3.12 and Node 22, whose messages differ slightly); parsing of exception name and line is tested on all of them. The category rules for wrong answers are tested on constructed cases only.

**Limits.** A wrong answer is the weakest evidence: "logic error" is a fallback, not a diagnosis. The rules read test shape and error text, not the student's code, so they cannot find the faulty line for a wrong answer. Edge-shape detection depends on the student having written informative tests. Only Python and JavaScript. No measure of real accuracy until feedback accumulates (feedback is collected from the Mistake Review screens).


## Slice C as built: follow-up report and screens

**Follow-up report** (`GET /api/v1/diagnosis/followup`). For wrong answers in the last 90 days (up to 300) that are at least 7 days old, it reports how many were answered again at least a day later and how many of those were right the next time, overall and per diagnosed cause. It reports nothing until 10 follow-ups exist, and shows a cause only with 3 or more follow-ups. The note says in plain words that it is **observational**: it does not know what the student practised, questions a student returns to are not a random sample, spacing alone raises recall, and a miss followed by a right answer is partly regression to the mean. It is **not** evidence that targeted practice or any recommendation works; showing that would need a comparison (for example weak-topic practice versus none on matched topics) which this app does not run.

**Mistake Review screens.** Web `/mistakes` (Practice and Coding tabs) and mobile `Mistakes` (dashboard card): recent wrong answers and failed submissions with the cause worded likely / possible / unclear, evidence, the fixed limits statement, the student's own linked notes, suggested practice, Agree / Not sure / Disagree-with-correction feedback, patterns, the follow-up card, and a coding hint ladder that reveals one level per request (level 3 shows the student's own failing test).

**Deliberately not built: language-model explanation compared with the rules.** A fair comparison needs student-labelled diagnoses to score both methods against, and none exist yet (the feedback endpoints only now have screens). Running a model without that would produce a nicer-sounding explanation with no measurement of whether it is more correct, and would send the student's answers to an external provider, which needs the existing AI consent gate. Revisit once enough feedback has accumulated to measure the rule baseline's agreement rate.

**Limits.** The follow-up numbers are descriptive and small-sample for most students. Screens were covered by component tests with a mocked API and have not been exercised against the live API in a browser. Rule accuracy is still unmeasured on real students.
