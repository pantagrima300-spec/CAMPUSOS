import { describe, expect, it } from "vitest";
import { adaptiveResultSchema, adaptiveSessionInputSchema } from "./adaptive";
import { answerInputSchema, resultSchema } from "./practice";

const q = "6f1c1c1e-0a0b-4c3d-8e9f-0123456789ab";

describe("adaptive contracts", () => {
  it("bounds the confidence rating to 1-3 and keeps it optional", () => {
    expect(answerInputSchema.safeParse({ question_id: q }).success).toBe(true);
    expect(answerInputSchema.safeParse({ question_id: q, confidence: 3 }).success).toBe(true);
    expect(answerInputSchema.safeParse({ question_id: q, confidence: 0 }).success).toBe(false);
    expect(answerInputSchema.safeParse({ question_id: q, confidence: 4 }).success).toBe(false);
    expect(answerInputSchema.safeParse({ question_id: q, confidence: 2.5 }).success).toBe(false);
  });

  it("reads results from older servers that send no confidence", () => {
    const base = { selected_option_id: null, numeric_response: null, self_correct: true, is_correct: true, seconds: 1, correct_option_id: null, numeric_answer: null, numeric_tolerance: null, model_answer: null, explanation: null };
    expect(resultSchema.parse(base).confidence).toBeNull();
  });

  it("parses a recommendation list, tolerating a null topic list", () => {
    const r = adaptiveResultSchema.parse({
      items: [{ question_id: q, prompt: "p", kind: "short", difficulty: 2, subject_name: "S", topics: null, score: 20, reasons: [{ code: "unseen", text: "t", points: 20 }] }],
      considered: 1, statement: "s",
    });
    expect(r.items[0]!.topics).toEqual([]);
  });

  it("limits the suggested session size", () => {
    expect(adaptiveSessionInputSchema.safeParse({ limit: 20 }).success).toBe(true);
    expect(adaptiveSessionInputSchema.safeParse({ limit: 21 }).success).toBe(false);
    expect(adaptiveSessionInputSchema.safeParse({ subject_id: "nope" }).success).toBe(false);
  });
});

import { topicEstimatesSchema } from "./adaptive";
describe("topic estimates", () => {
  it("allows a missing estimate when there is too little evidence", () => {
    const r = topicEstimatesSchema.parse({
      statement: "s", half_life_days: 30, min_evidence: 3,
      items: [{ node_id: q, title: "T", attempts: 1, effective_n: 1, enough_evidence: false, estimate: null, low: null, high: null, confident_errors: 0, guessed_right: 0, questions: 1, due_now: 0 }],
    });
    expect(r.items[0]!.estimate).toBeNull();
  });
  it("defaults the due count for older servers", () => {
    expect(adaptiveResultSchema.parse({ items: [], considered: 0, statement: "s" }).due_for_review).toBe(0);
  });
});

import { evaluationSchema } from "./adaptive";
describe("evaluation", () => {
  it("accepts a report with no answers behind it", () => {
    const r = evaluationSchema.parse({
      calibration: [], calibration_note: "", forecast: { n: 0, brier: null, baseline_brier: null, verdict: "v" },
      reviews: { repeats: 0, before_due_n: 0, before_due_accuracy: null, at_or_after_due_n: 0, at_or_after_due_accuracy: null, note: "" },
      coverage: { questions: 0, attempted: 0, linked_to_topic: 0, topics: 0, topics_with_evidence: 0, attempts_with_confidence: 0, attempts: 0 },
      trend: { first_half_n: 0, first_half_accuracy: null, second_half_n: 0, second_half_accuracy: null },
      engagement: { sessions: 0, adaptive_sessions: 0, active_days: 0 }, not_measured: [], statement: "s",
    });
    expect(r.forecast.brier).toBeNull();
  });
});
