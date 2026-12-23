import { describe, expect, it } from "vitest";
import { LEVELS, LEVEL_LABELS, describeSkill, formatAccuracy, formatRange, pathSchema, practiceFilters, insightsReportSchema } from "./insights";

const empty = {
  generated_at: "2026-03-10T12:00:00Z",
  totals: { questions: 0, attempts: 0, correct: 0, accuracy: null },
  subjects: [], exams: [], past_exams: [],
  coding: { problems: 0, solved: 0, submissions: 0, accepted: 0, failures: {}, top_failure: "" },
  study: { done: 0, skipped: 0, missed: 0, consistency: null },
  recommendations: [], notes: [],
};

describe("insights contracts", () => {
  it("accepts an empty report and rejects an unknown level", () => {
    expect(insightsReportSchema.safeParse(empty).success).toBe(true);
    const skill = { topic_id: "", name: "Trees", kind: "unit", questions: 3, attempts: 0, correct: 0, accuracy: null, low: null, high: null, level: "great", trend: "unknown", recent_accuracy: null, prior_accuracy: null, last_practiced: null, days_since: null, review_due: false, median_seconds: null };
    const sub = { id: "s", name: "DS", colour: "#fff", questions: 3, attempts: 0, correct: 0, accuracy: null, level: "not_enough_data", skills: [skill], topics: { total: 0, not_started: 0, in_progress: 0, done: 0 }, next_exam: null };
    expect(insightsReportSchema.safeParse({ ...empty, subjects: [sub] }).success).toBe(false);
    expect(insightsReportSchema.safeParse({ ...empty, subjects: [{ ...sub, skills: [{ ...skill, level: "weak" }] }] }).success).toBe(true);
  });

  it("labels every level", () => {
    for (const l of LEVELS) expect(LEVEL_LABELS[l]).toBeTruthy();
  });

  it("formats percentages and ranges, with n/a for no data", () => {
    expect(formatAccuracy(0.7234)).toBe("72%");
    expect(formatAccuracy(null)).toBe("n/a");
    expect(formatRange(0.616, 0.812)).toBe("62–81%");
    expect(formatRange(null, null)).toBe("");
  });

  it("describes a skill so a small sample never looks certain", () => {
    expect(describeSkill({ attempts: 0, correct: 0, accuracy: null, low: null, high: null, level: "not_enough_data" })).toBe("No attempts yet");
    expect(describeSkill({ attempts: 3, correct: 3, accuracy: 1, low: 0.44, high: 1, level: "not_enough_data" })).toBe("3 of 3 right (100%). Too few to grade: 5 needed");
    expect(describeSkill({ attempts: 10, correct: 3, accuracy: 0.3, low: 0.11, high: 0.6, level: "weak" })).toBe("3 of 10 right (30%), likely 11–60%");
  });

  it("builds practice filters only from what is set", () => {
    expect(practiceFilters({ subject_id: "s", unit: "", topic_id: "" })).toEqual({ subject_id: "s" });
    expect(practiceFilters({ subject_id: "s", unit: "Trees", topic_id: "" })).toEqual({ subject_id: "s", unit: "Trees" });
    expect(practiceFilters({ subject_id: "", unit: "", topic_id: "" })).toEqual({});
    expect(practiceFilters({ subject_id: "s", unit: "", topic_id: "t" })).toEqual({ subject_id: "s", topic_id: "t" });
  });

  it("parses a learning path", () => {
    const p = { subject_id: "s", subject: "DS", next_exam: null, steps: [{ kind: "study_topic", title: "Study: Heaps", reason: "Not started yet.", minutes: 45, action: { type: "topic", subject_id: "s", unit: "", topic_id: "t", problem_id: "" } }], total_minutes: 45, note: "" };
    expect(pathSchema.safeParse(p).success).toBe(true);
    expect(pathSchema.safeParse({ ...p, steps: [{ ...p.steps[0], kind: "nap" }] }).success).toBe(false);
  });
});
