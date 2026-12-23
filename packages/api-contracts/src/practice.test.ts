import { describe, expect, it } from "vitest";
import { collectionInputSchema, isSelfGraded, parseTags, questionInputSchema, scorePercent, sessionInputSchema, sessionViewSchema } from "./practice";

const sub = "6f1c1c1e-0a0b-4c3d-8e9f-0123456789ab";
const mcq = { subject_id: sub, kind: "mcq", prompt: " Which is FIFO? ", options: [{ body: "Stack", is_correct: false }, { body: "Queue", is_correct: true }] };

describe("practice contracts", () => {
  it("applies defaults and trims", () => {
    const q = questionInputSchema.parse(mcq);
    expect(q).toMatchObject({ prompt: "Which is FIFO?", difficulty: 2, source_kind: "own", source_year: null, tags: [], unit: "" });
  });

  it("checks the options of a multiple choice question", () => {
    const bad = (options: { body: string; is_correct: boolean }[]) => questionInputSchema.safeParse({ ...mcq, options }).success;
    expect(bad([{ body: "a", is_correct: true }])).toBe(false);
    expect(bad([{ body: "a", is_correct: false }, { body: "b", is_correct: false }])).toBe(false);
    expect(bad([{ body: "a", is_correct: true }, { body: "b", is_correct: true }])).toBe(false);
    expect(bad([{ body: "a", is_correct: true }, { body: "A", is_correct: false }])).toBe(false);
    expect(bad([{ body: "a", is_correct: true }, { body: "b", is_correct: false }])).toBe(true);
  });

  it("requires the kind-specific answer", () => {
    expect(questionInputSchema.safeParse({ subject_id: sub, kind: "numerical", prompt: "n" }).success).toBe(false);
    expect(questionInputSchema.safeParse({ subject_id: sub, kind: "numerical", prompt: "n", numeric_answer: 3 }).success).toBe(true);
    expect(questionInputSchema.safeParse({ subject_id: sub, kind: "short", prompt: "s" }).success).toBe(false);
    expect(questionInputSchema.safeParse({ subject_id: sub, kind: "short", prompt: "s", model_answer: "m" }).success).toBe(true);
  });

  it("ties the exam year to previous-year questions", () => {
    const base = { subject_id: sub, kind: "short", prompt: "s", model_answer: "m" };
    expect(questionInputSchema.safeParse({ ...base, source_kind: "pyq" }).success).toBe(false);
    expect(questionInputSchema.safeParse({ ...base, source_kind: "pyq", source_year: 2022 }).success).toBe(true);
    expect(questionInputSchema.safeParse({ ...base, source_year: 2022 }).success).toBe(false);
    expect(questionInputSchema.safeParse({ ...base, source_kind: "pyq", source_year: 1800 }).success).toBe(false);
  });

  it("bounds the session size", () => {
    expect(sessionInputSchema.parse({})).toMatchObject({ count: 10, order: "random", kind: "", bookmarked: false });
    expect(sessionInputSchema.safeParse({ count: 51 }).success).toBe(false);
    expect(sessionInputSchema.safeParse({ count: 0 }).success).toBe(false);
  });

  it("normalises tags and computes scores", () => {
    expect(parseTags(" Graphs, graphs ,, DP  Tabulation ")).toEqual(["graphs", "dp tabulation"]);
    expect(scorePercent({ answered: 0, correct: 0 })).toBeNull();
    expect(scorePercent({ answered: 3, correct: 2 })).toBe(67);
  });

  it("parses a session whose questions are unanswered", () => {
    const q = { id: "q", position: 1, kind: "mcq", prompt: "p", difficulty: 1, subject_name: "s", subject_colour: "#fff", unit: null, source_kind: "own", source_year: null, source_label: null, tags: [], marks: null, estimated_minutes: null, hint_count: 0, options: [{ id: "o", body: "b" }], bookmarked: false, result: null };
    const s = { id: "s", status: "active", created_at: "t", completed_at: null, filters: { count: 5 }, questions: [q], summary: { total: 1, answered: 0, correct: 0, seconds: 0 }, time_limit_seconds: null, deadline: null, server_time: "2026-03-02T09:00:00Z", expired: false };
    expect(sessionViewSchema.safeParse(s).success).toBe(true);
    expect(sessionViewSchema.safeParse({ ...s, status: "paused" }).success).toBe(false);
  });
});

describe("practice slice A contracts", () => {
  it("treats every written kind as self-graded and the rest as server-graded", () => {
    for (const k of ["short", "long", "conceptual", "interview"] as const) expect(isSelfGraded(k)).toBe(true);
    expect(isSelfGraded("mcq")).toBe(false);
    expect(isSelfGraded("numerical")).toBe(false);
  });
  it("requires a model answer for the new kinds and bounds marks, time and hints", () => {
    const base = { subject_id: "11111111-1111-4111-8111-111111111111", prompt: "Explain" };
    expect(questionInputSchema.safeParse({ ...base, kind: "long" }).success).toBe(false);
    expect(questionInputSchema.safeParse({ ...base, kind: "long", model_answer: "x", marks: 10, estimated_minutes: 15, hints: ["a"] }).success).toBe(true);
    expect(questionInputSchema.safeParse({ ...base, kind: "long", model_answer: "x", marks: 0 }).success).toBe(false);
    expect(questionInputSchema.safeParse({ ...base, kind: "long", model_answer: "x", estimated_minutes: 241 }).success).toBe(false);
    expect(questionInputSchema.safeParse({ ...base, kind: "long", model_answer: "x", hints: ["a", "b", "c", "d"] }).success).toBe(false);
  });
  it("validates collection names", () => {
    expect(collectionInputSchema.safeParse({ name: "  " }).success).toBe(false);
    expect(collectionInputSchema.safeParse({ name: "Exam week" }).success).toBe(true);
  });
});

import { formatClock, progressSchema, secondsLeft } from "./practice";
describe("practice slice C contracts", () => {
  it("counts down from the server clock, not the device clock", () => {
    // deadline 10 minutes after the server's reading; 4.2 s have passed since the reading was fetched
    expect(secondsLeft("2026-03-02T09:10:00Z", "2026-03-02T09:00:00Z", 4200)).toBe(596);
    expect(secondsLeft("2026-03-02T09:10:00Z", "2026-03-02T09:11:00Z", 0)).toBe(0);
  });
  it("formats clock time", () => {
    expect(formatClock(596)).toBe("9:56");
    expect(formatClock(5)).toBe("0:05");
    expect(formatClock(-3)).toBe("0:00");
  });
  it("accepts an empty progress report", () => {
    const p = {
      overall: { attempts: 0, correct: 0, accuracy: null, questions_attempted: 0, currently_right: 0, needs_revision: 0, avg_seconds: null, timed_attempts: 0, active_days: 0 },
      daily: [], subjects: [], kinds: [], weak_units: [], window_days: 30, statement: "s",
    };
    expect(progressSchema.safeParse(p).success).toBe(true);
  });
  it("bounds the time limit", () => {
    expect(sessionInputSchema.safeParse({ time_limit_minutes: 181 }).success).toBe(false);
    expect(sessionInputSchema.parse({}).time_limit_minutes).toBe(0);
  });
});
