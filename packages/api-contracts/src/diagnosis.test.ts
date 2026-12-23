import { describe, expect, it } from "vitest";
import { attemptDiagnosisSchema, diagnosisFeedbackInputSchema, patternReportSchema, recentDiagnosesSchema } from "./diagnosis";

const ID = "11111111-1111-4111-8111-111111111111";
const attempt = { attempt_id: ID, question_id: ID, prompt: "p", subject: "s", kind: "numerical", answered_at: "2026-03-01T00:00:00Z", is_correct: false, topics: null, diagnosis: null, feedback: null };

describe("diagnosis contracts", () => {
  it("parses a diagnosis with null lists", () => {
    const r = attemptDiagnosisSchema.parse({
      attempt: { ...attempt, diagnosis: { primary: "unclear", label: "unclear", hypotheses: null, explanation: "e", limits: "l", engine_version: "1.0" } },
      notes: null,
      practice: null,
    });
    expect(r.attempt.topics).toEqual([]);
    expect(r.attempt.diagnosis?.hypotheses).toEqual([]);
    expect(r.notes).toEqual([]);
  });

  it("rejects a certain label or an unknown category", () => {
    const base = { primary: "unclear", label: "unclear", hypotheses: [], explanation: "e", limits: "l", engine_version: "1.0" };
    expect(recentDiagnosesSchema.safeParse({ items: [{ ...attempt, diagnosis: { ...base, label: "certain" } }], engine_version: "1", limits: "l" }).success).toBe(false);
    expect(recentDiagnosesSchema.safeParse({ items: [{ ...attempt, diagnosis: { ...base, primary: "telepathy" } }], engine_version: "1", limits: "l" }).success).toBe(false);
  });

  it("validates feedback input", () => {
    expect(diagnosisFeedbackInputSchema.safeParse({ verdict: "agree" }).success).toBe(true);
    expect(diagnosisFeedbackInputSchema.safeParse({ verdict: "agree", corrected_category: "careless_slip" }).success).toBe(false);
    expect(diagnosisFeedbackInputSchema.safeParse({ verdict: "disagree", corrected_category: "careless_slip" }).success).toBe(true);
  });

  it("parses an empty pattern report", () => {
    expect(patternReportSchema.parse({ window_days: 90, wrong_answers: 1, min_observations: 3, categories: null, repeated_questions: null, note: "n" }).categories).toEqual([]);
  });
});

import { codeDiagnosisResponseSchema, codePatternReportSchema } from "./diagnosis";

describe("coding diagnosis contracts", () => {
  const sub = { submission_id: ID, problem_id: null, problem_title: "t", language: "python", verdict: "wrong_answer", passed: 1, total: 2, submitted_at: "2026-03-01T00:00:00Z", diagnosis: null, feedback: null };

  it("parses a level-3 hint with the student's own test, and a hint without a test", () => {
    const r = codeDiagnosisResponseSchema.parse({ submission: sub, hint: { level: 3, title: "Your test", text: "x", has_next: false, test: { position: 3, input: "", your_output: "0", expected_output: "1" } } });
    expect(r.hint?.test?.position).toBe(3);
    expect(codeDiagnosisResponseSchema.parse({ submission: sub, hint: { level: 1, title: "Think", text: "x", has_next: true } }).hint?.test).toBeUndefined();
  });

  it("rejects hint levels outside 1 to 3 and unknown categories", () => {
    expect(codeDiagnosisResponseSchema.safeParse({ submission: sub, hint: { level: 4, title: "t", text: "x", has_next: false } }).success).toBe(false);
    expect(codeDiagnosisResponseSchema.safeParse({ submission: { ...sub, diagnosis: { primary: "bad_vibes", label: "likely", hypotheses: [], limits: "l", engine_version: "1" } } }).success).toBe(false);
  });

  it("parses an empty pattern report", () => {
    expect(codePatternReportSchema.parse({ window_days: 90, failed_submissions: 0, min_observations: 3, categories: null, problems_failed_repeatedly: null, note: "n" }).categories).toEqual([]);
  });
});

import { followupReportSchema } from "./diagnosis";

describe("follow-up report contract", () => {
  it("tolerates a null cause list and rejects unknown categories", () => {
    const base = { missed_at_least_a_week_ago: 4, answered_again_later: 2, right_next_time: 1, enough_data: false, note: "n" };
    expect(followupReportSchema.parse({ ...base, by_cause: null }).by_cause).toEqual([]);
    expect(followupReportSchema.safeParse({ ...base, by_cause: [{ category: "telepathy", followed_up: 3, right_next_time: 1 }] }).success).toBe(false);
  });
});
