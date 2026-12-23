# Adaptive engine: methods, assumptions and what was deliberately not built

Everything here describes one student's own data. Nothing is a measure of knowledge, intelligence or exam outcome.

## In use

| Component | Method | Assumptions / known weaknesses |
| --- | --- | --- |
| Review schedule (`schedule.go`) | SuperMemo SM-2 update, stateless fold over the attempt history. Answer quality from correctness and confidence (wrong 1, wrong-but-guessing 2, right-but-guessing 3, right 4, right-and-very-sure 5). First correct interval 1/2/4 days by quality, then 6 days, then interval x ease; a miss resets to 1 day; ease floor 1.3. | SM-2's constants are a published convention, not fitted. Self-graded answers are honour-system. Short sessions give few repeats, so ease barely moves. Not compared with any alternative scheduler. |
| Topic estimate (`Estimates`) | Beta(1+right, 1+wrong) posterior over recency-weighted answers (half-life 30 days); mean and a normal-approximation 95% interval; shown only with at least 3 effective answers. | Treats questions in a topic as exchangeable and answers as independent; ignores question difficulty and repeated attempts at the same question (a memorised answer inflates it). The half-life is a convention. The interval is approximate, and can be wrong near 0% and 100%. |
| Selector (`Rank`) | Hand-weighted points per reason (see `docs/api-spec.md`). | Weights are judgement, unvalidated. Direct prerequisites only. Needs confirmed graph links. |

## Considered and not implemented, and why

- **Bayesian Knowledge Tracing.** Needs, per skill, the parameters P(learn), P(guess), P(slip), P(init), normally fitted by EM from many students' answer sequences. One student has tens of answers per topic, so the parameters are unidentifiable: any values we chose would be invented, and the output would look more precise than the evidence allows. It would also need a defensible mapping from questions to skills, which in CampusOS is the student's own and optional.
- **Item Response Theory.** Item difficulty and discrimination are estimated from many students answering the same items. Each CampusOS question belongs to one student, so there is no population to calibrate against. The student-set difficulty label (1 to 3) is used as a label only.
- **Confidence-aware mastery model.** Confidence is stored and used for review intervals and for flagging confident errors and lucky guesses. Turning it into a fitted calibration curve needs enough answers per student to see whether their confidence predicts correctness; the harness for that is slice C.

These can be revisited if a consented, aggregated, de-identified dataset ever exists (not part of the current product, which is student-private). Until then, adding them would be for appearance.

## Checks that exist

- `schedule_test.go`: intervals by confidence, growth over a run, reset on a miss, ease floor, determinism, due date = last answer + interval.
- `Estimates` tests: too little evidence gives no number; the interval is wide at 5 answers and narrows with more; old answers are discounted; counters for confident errors and lucky guesses.
- Wording test: no "mastery", "predict" or "will appear" in what the student sees.

## Not yet measured (slice C)

Whether the ordering helps, whether the intervals are well chosen, and whether stated confidence is calibrated against correctness for a given student.
