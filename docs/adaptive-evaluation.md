# Adaptive engine: evaluation

Two kinds of evidence, kept apart.

1. **Per student, on real data** (`GET /adaptive/evaluation`, web page *PracticeLab > Evaluation*): confidence calibration, a walk-forward test of the topic estimate against a flat baseline, review-timing check, coverage, a descriptive trend, and engagement. Each figure shows its sample size; comparisons are withheld below 30 scored answers (and 5 answers per confidence level). No real-student results exist yet, so none are reported here.
2. **Simulated** (`go run ./cmd/adaptive-eval`): synthetic students from a forgetting model we wrote (see the header of `services/api/internal/modules/adaptive/sim.go`). It checks that the code behaves as designed and compares policies inside that model. **It says nothing about real learners**, and the model deliberately resembles the assumptions behind the scheduler, so a win for the scheduler here is partly circular.

Reproduce: `go run ./cmd/adaptive-eval -seeds 30 -trials 5000` from `services/api` (seeded, so the output is identical every run). The numbers below were produced by exactly that command.

## What the simulation found

- With 5 questions a day the adaptive order beat random by a clear margin (+0.065, 95% CI +0.053 to +0.077, 30 of 30 students) but beat the simple "least recently practised first" policy by only +0.013 (CI +0.005 to +0.022, 23 of 30). The simple policy captures most of the gain.
- With 2 questions a day adaptive had higher retention (0.472 against 0.425 and 0.415) **but attempted only 49% of the bank**, against 91% to 100% for the others: it concentrates on a few questions. Retention here counts unseen questions at the guess rate, so the metric rewards that; a student who wants to touch every question would be worse served. This is a real trade-off in the current weights.
- With 10 questions a day every policy reaches about 0.98 to 1.00 retention (a ceiling), so those differences (+0.002 against oldest-first) are not informative.
- Prerequisite handling is not exercised (the simulated bank has no prerequisite edges), so nothing here evaluates it.
- Adaptive answers are right more often (0.67 to 0.84) because it favours questions the simulated student can still recall; accuracy is therefore not a good measure of learning and is not used as one.

## Interval check on known truth

The topic-estimate 95% interval (normal approximation of the Beta posterior) should contain the true rate about 95% of the time. Measured coverage: 0.88 to 1.00 with 3 to 10 answers (lowest 0.884 at 10 answers and a true rate of 0.5), 0.93 to 0.98 at 30 answers, 0.945 to 0.954 at 100. So with fewer than about 30 answers the range is somewhat unreliable in both directions: sometimes too narrow, often wider than needed. A Wilson interval was tried as a replacement; it was not clearly better (worst small-sample cell 0.851), so the original was kept. The UI shows an estimate only from 3 effective answers and always with its range; this table is the reason that range should be read loosely until there are many more answers.

## Full output

### Adaptive engine: simulated evaluation

SIMULATED students from a forgetting model written for this test (see `sim.go`). This shows how the code behaves and how policies compare inside that model. It says nothing about real learners.

Seeds 1..30 per scenario; mean, SD and 95% t-interval over seeds; 6 topics x 8 questions, 60 days.

#### 2 questions per day (n = 30 simulated students)

| Policy | Retention at day 60 | SD | 95% CI | Share attempted | Accuracy of answers |
| --- | --- | --- | --- | --- | --- |
| random | 0.425 | 0.026 | 0.415 to 0.434 | 0.91 | 0.36 |
| oldest_first | 0.415 | 0.029 | 0.404 to 0.426 | 1.00 | 0.26 |
| adaptive | 0.472 | 0.035 | 0.459 to 0.485 | 0.49 | 0.67 |

Paired difference in retention, adaptive minus other (same simulated student):

| Versus | Mean | 95% CI | Seeds where adaptive was higher |
| --- | --- | --- | --- |
| random | +0.047 | +0.035 to +0.059 | 27 of 30 |
| oldest_first | +0.057 | +0.045 to +0.068 | 28 of 30 |

#### 5 questions per day (n = 30 simulated students)

| Policy | Retention at day 60 | SD | 95% CI | Share attempted | Accuracy of answers |
| --- | --- | --- | --- | --- | --- |
| random | 0.775 | 0.031 | 0.764 to 0.787 | 1.00 | 0.58 |
| oldest_first | 0.827 | 0.035 | 0.814 to 0.840 | 1.00 | 0.43 |
| adaptive | 0.840 | 0.039 | 0.826 to 0.855 | 1.00 | 0.70 |

Paired difference in retention, adaptive minus other (same simulated student):

| Versus | Mean | 95% CI | Seeds where adaptive was higher |
| --- | --- | --- | --- |
| random | +0.065 | +0.053 to +0.077 | 30 of 30 |
| oldest_first | +0.013 | +0.005 to +0.022 | 23 of 30 |

#### 10 questions per day (n = 30 simulated students)

| Policy | Retention at day 60 | SD | 95% CI | Share attempted | Accuracy of answers |
| --- | --- | --- | --- | --- | --- |
| random | 0.983 | 0.009 | 0.980 to 0.987 | 1.00 | 0.80 |
| oldest_first | 0.997 | 0.002 | 0.997 to 0.998 | 1.00 | 0.76 |
| adaptive | 0.999 | 0.000 | 0.999 to 0.999 | 1.00 | 0.84 |

Paired difference in retention, adaptive minus other (same simulated student):

| Versus | Mean | 95% CI | Seeds where adaptive was higher |
| --- | --- | --- | --- |
| random | +0.016 | +0.012 to +0.019 | 30 of 30 |
| oldest_first | +0.002 | +0.001 to +0.003 | 30 of 30 |

#### Does the topic-estimate 95% interval contain the true chance? (known truth, 5000 trials per cell)

| Answers | True chance | Coverage | Mean width |
| --- | --- | --- | --- |
| 3 | 0.10 | 0.971 | 0.59 |
| 3 | 0.30 | 0.970 | 0.69 |
| 3 | 0.50 | 1.000 | 0.72 |
| 3 | 0.80 | 0.894 | 0.65 |
| 3 | 0.95 | 0.991 | 0.56 |
| 5 | 0.10 | 0.993 | 0.48 |
| 5 | 0.30 | 0.970 | 0.60 |
| 5 | 0.50 | 0.935 | 0.64 |
| 5 | 0.80 | 0.942 | 0.55 |
| 5 | 0.95 | 0.977 | 0.44 |
| 10 | 0.10 | 0.986 | 0.35 |
| 10 | 0.30 | 0.929 | 0.49 |
| 10 | 0.50 | 0.884 | 0.52 |
| 10 | 0.80 | 0.969 | 0.44 |
| 10 | 0.95 | 0.990 | 0.30 |
| 30 | 0.10 | 0.935 | 0.21 |
| 30 | 0.30 | 0.951 | 0.31 |
| 30 | 0.50 | 0.955 | 0.34 |
| 30 | 0.80 | 0.930 | 0.28 |
| 30 | 0.95 | 0.984 | 0.16 |
| 100 | 0.10 | 0.954 | 0.12 |
| 100 | 0.30 | 0.951 | 0.18 |
| 100 | 0.50 | 0.945 | 0.19 |
| 100 | 0.80 | 0.952 | 0.15 |
| 100 | 0.95 | 0.948 | 0.09 |

## Not evaluated

- Whether the suggestions improve learning in real students (needs a controlled comparison across students, which CampusOS does not and should not collect without consent).
- Recommendation relevance as judged by students: suggestions are not logged, only whether a session started from them.
- Any link to exam results.
- Sensitivity of the simulation to its own assumptions (forgetting curve, guess rate, stability gain, confidence noise); one configuration was run.
