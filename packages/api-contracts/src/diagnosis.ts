import { z } from "zod";

const guid = z.string().uuid();

export const DIAGNOSIS_CATEGORIES = ["calculation_error", "missing_prerequisite", "conceptual_misunderstanding", "careless_slip", "unclear"] as const;
export type DiagnosisCategory = (typeof DIAGNOSIS_CATEGORIES)[number];
export const DIAGNOSIS_LABELS: Record<DiagnosisCategory, string> = {
  calculation_error: "Calculation slip",
  missing_prerequisite: "Missing prerequisite",
  conceptual_misunderstanding: "Possible misunderstanding",
  careless_slip: "Careless slip",
  unclear: "Unclear",
};

const categorySchema = z.enum(DIAGNOSIS_CATEGORIES);

export const hypothesisSchema = z.object({
  category: categorySchema,
  label: z.enum(["likely", "possible"]),
  evidence: z.array(z.string()),
});

export const diagnosisSchema = z.object({
  primary: categorySchema,
  label: z.enum(["likely", "possible", "unclear"]),
  hypotheses: z.array(hypothesisSchema).nullable().transform((v) => v ?? []),
  explanation: z.string(),
  limits: z.string(),
  engine_version: z.string(),
});
export type Diagnosis = z.infer<typeof diagnosisSchema>;

export const diagnosisFeedbackSchema = z.object({
  verdict: z.enum(["agree", "disagree", "unsure"]),
  corrected_category: categorySchema.nullable(),
  shown_category: categorySchema,
});
export type DiagnosisFeedback = z.infer<typeof diagnosisFeedbackSchema>;

export const diagnosedAttemptSchema = z.object({
  attempt_id: guid,
  question_id: guid,
  prompt: z.string(),
  subject: z.string(),
  kind: z.string(),
  answered_at: z.string(),
  is_correct: z.boolean(),
  topics: z.array(z.object({ id: guid, title: z.string() })).nullable().transform((v) => v ?? []),
  diagnosis: diagnosisSchema.nullable(),
  feedback: diagnosisFeedbackSchema.nullable(),
});
export type DiagnosedAttempt = z.infer<typeof diagnosedAttemptSchema>;

export const recentDiagnosesSchema = z.object({ items: z.array(diagnosedAttemptSchema), engine_version: z.string(), limits: z.string() });

export const attemptDiagnosisSchema = z.object({
  attempt: diagnosedAttemptSchema,
  notes: z.array(z.object({ document_id: guid, title: z.string(), topic: z.string() })).nullable().transform((v) => v ?? []),
  practice: z.array(z.object({ question_id: guid, prompt: z.string(), reason: z.string() })).nullable().transform((v) => v ?? []),
});
export type AttemptDiagnosis = z.infer<typeof attemptDiagnosisSchema>;

export const patternReportSchema = z.object({
  window_days: z.number(),
  wrong_answers: z.number(),
  min_observations: z.number(),
  categories: z.array(z.object({ category: categorySchema, count: z.number() })).nullable().transform((v) => v ?? []),
  repeated_questions: z.array(z.object({ question_id: guid, prompt: z.string(), subject: z.string(), misses: z.number() })).nullable().transform((v) => v ?? []),
  note: z.string(),
});
export type PatternReport = z.infer<typeof patternReportSchema>;

export const diagnosisFeedbackInputSchema = z
  .object({ verdict: z.enum(["agree", "disagree", "unsure"]), corrected_category: categorySchema.optional() })
  .refine((v) => v.corrected_category === undefined || v.verdict === "disagree", { message: "Only when you disagree", path: ["corrected_category"] });
export type DiagnosisFeedbackInput = z.infer<typeof diagnosisFeedbackInputSchema>;

// ---- coding submissions ----

export const CODE_CATEGORIES = ["syntax_error", "runtime_error", "complexity_issue", "output_format", "edge_case_failure", "logic_error", "unclear"] as const;
export type CodeCategory = (typeof CODE_CATEGORIES)[number];
export const CODE_CATEGORY_LABELS: Record<CodeCategory, string> = {
  syntax_error: "Syntax error",
  runtime_error: "Crash while running",
  complexity_issue: "Too slow or too large",
  output_format: "Output formatting",
  edge_case_failure: "Edge case",
  logic_error: "Logic error",
  unclear: "Unclear",
};
const codeCategory = z.enum(CODE_CATEGORIES);

export const codeDiagnosisSchema = z.object({
  primary: codeCategory,
  label: z.enum(["likely", "possible", "unclear"]),
  hypotheses: z.array(z.object({ category: codeCategory, label: z.enum(["likely", "possible"]), evidence: z.array(z.string()) })).nullable().transform((v) => v ?? []),
  limits: z.string(),
  engine_version: z.string(),
});

export const codeSubmissionDiagnosisSchema = z.object({
  submission_id: guid,
  problem_id: guid.nullable(),
  problem_title: z.string(),
  language: z.string(),
  verdict: z.string(),
  passed: z.number(),
  total: z.number(),
  submitted_at: z.string(),
  diagnosis: codeDiagnosisSchema.nullable(),
  feedback: z.object({ verdict: z.enum(["agree", "disagree", "unsure"]), corrected_category: codeCategory.nullable(), shown_category: codeCategory }).nullable(),
});
export type CodeSubmissionDiagnosis = z.infer<typeof codeSubmissionDiagnosisSchema>;

export const codeHintSchema = z.object({
  level: z.number().int().min(1).max(3),
  title: z.string(),
  text: z.string(),
  has_next: z.boolean(),
  test: z.object({ position: z.number(), input: z.string(), your_output: z.string(), expected_output: z.string() }).nullish(),
});
export type CodeHint = z.infer<typeof codeHintSchema>;

export const codeDiagnosisResponseSchema = z.object({ submission: codeSubmissionDiagnosisSchema, hint: codeHintSchema.optional() });
export const codeRecentSchema = z.object({ items: z.array(codeSubmissionDiagnosisSchema), engine_version: z.string(), limits: z.string() });

export const codePatternReportSchema = z.object({
  window_days: z.number(),
  failed_submissions: z.number(),
  min_observations: z.number(),
  categories: z.array(z.object({ category: codeCategory, count: z.number() })).nullable().transform((v) => v ?? []),
  problems_failed_repeatedly: z.array(z.object({ problem_id: guid, title: z.string(), failures: z.number() })).nullable().transform((v) => v ?? []),
  note: z.string(),
});

// ---- follow-up report (observational) ----

export const followupReportSchema = z.object({
  missed_at_least_a_week_ago: z.number(),
  answered_again_later: z.number(),
  right_next_time: z.number(),
  enough_data: z.boolean(),
  by_cause: z.array(z.object({ category: categorySchema, followed_up: z.number(), right_next_time: z.number() })).nullable().transform((v) => v ?? []),
  note: z.string(),
});
export type FollowupReport = z.infer<typeof followupReportSchema>;
