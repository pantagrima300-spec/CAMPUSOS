import { describe, expect, it } from "vitest";
import { learningProfileSchema } from "./learning";

const empty = {
  window_days: 90,
  generated_at: "2026-03-18T15:00:00Z",
  subjects: null,
  mastery: null,
  consistency: { weeks: null, active_days: 0, longest_gap_days: null, sufficient: false, note: "n" },
  workload: { weeks: null, finished_sessions: 0, completion_percent: null },
  revision: { topics_with_due_questions: 0, stale_in_progress_topics: 0 },
  mistakes: { wrong_answers: 0, categories: null, repeated_questions: null, note: "" },
  metrics: null,
  statement: "s",
};

describe("learning profile contract", () => {
  it("accepts an honest empty profile with null lists and withheld values", () => {
    const p = learningProfileSchema.parse(empty);
    expect(p.subjects).toEqual([]);
    expect(p.workload.completion_percent).toBeNull();
    expect(p.consistency.longest_gap_days).toBeNull();
  });

  it("rejects a profile that lacks the statement or a numeric count", () => {
    expect(learningProfileSchema.safeParse({ ...empty, statement: undefined }).success).toBe(false);
    expect(learningProfileSchema.safeParse({ ...empty, revision: { topics_with_due_questions: "2", stale_in_progress_topics: 0 } }).success).toBe(false);
  });
});

import { learningSharingInputSchema, roomLearningSchema } from "./learning";

describe("room sharing contracts", () => {
  it("only accepts the fixed shareable metrics", () => {
    expect(learningSharingInputSchema.safeParse({ metrics: ["weekly_active_days"] }).success).toBe(true);
    expect(learningSharingInputSchema.safeParse({ metrics: ["mastery"] }).success).toBe(false);
  });

  it("parses a room view with only the shared values", () => {
    const r = roomLearningSchema.parse({ members: [{ display_name: "A", you: false, values: { weekly_active_days: 2 } }], week_start: "2026-03-16", as_of: "2026-03-18T00:00:00Z" });
    expect(r.members[0]?.values.weekly_study_minutes).toBeUndefined();
    expect(roomLearningSchema.parse({ members: null, week_start: "x", as_of: "y" }).members).toEqual([]);
  });
});

import { revisionReportSchema } from "./learning";

describe("revision suggestions contract", () => {
  it("parses an empty report with a null list", () => {
    const r = revisionReportSchema.parse({ items: null, considered: 0, not_linked: 0, already_planned: 0, statement: "s" });
    expect(r.items).toEqual([]);
  });

  it("only accepts the two documented reasons", () => {
    const item = { topic_id: "3b241101-e2bb-4255-8caf-4136c566a962", topic: "Pointers", subject: "C", node_id: "3b241101-e2bb-4255-8caf-4136c566a963",
      node_title: "Pointers", reason: "weak", text: "t", attempts: 6, estimate: 13, low: 0, high: 34, due_now: 0 };
    const base = { considered: 1, not_linked: 0, already_planned: 0, statement: "s" };
    expect(revisionReportSchema.safeParse({ ...base, items: [item] }).success).toBe(true);
    expect(revisionReportSchema.safeParse({ ...base, items: [{ ...item, reason: "predicted_fail" }] }).success).toBe(false);
  });
});

import { goalInputSchema, goalListSchema } from "./learning";

describe("goal contracts", () => {
  it("accepts an empty list and rejects an unknown kind or status", () => {
    expect(goalListSchema.parse({ items: null, kinds: null, limit: 20, statement: "s" }).items).toEqual([]);
    const g = { id: "3b241101-e2bb-4255-8caf-4136c566a962", kind: "study_minutes", subject_id: null, title: "", target: 100, start_date: "2026-03-01", due_date: "2026-03-30",
      progress: 40, percent: 40, remaining: 60, days_left: 5, status: "active" };
    expect(goalListSchema.safeParse({ items: [g], kinds: [], limit: 20, statement: "s" }).success).toBe(true);
    expect(goalListSchema.safeParse({ items: [{ ...g, kind: "predicted_marks" }], kinds: [], limit: 20, statement: "s" }).success).toBe(false);
    expect(goalListSchema.safeParse({ items: [{ ...g, status: "on_track" }], kinds: [], limit: 20, statement: "s" }).success).toBe(false);
  });

  it("requires a whole, positive target and a due date", () => {
    expect(goalInputSchema.safeParse({ kind: "practice_days", target: 3, due_date: "2026-04-01" }).success).toBe(true);
    expect(goalInputSchema.safeParse({ kind: "practice_days", target: 0, due_date: "2026-04-01" }).success).toBe(false);
    expect(goalInputSchema.safeParse({ kind: "practice_days", target: 1.5, due_date: "2026-04-01" }).success).toBe(false);
    expect(goalInputSchema.safeParse({ kind: "practice_days", target: 3 }).success).toBe(false);
  });
});
