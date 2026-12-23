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
