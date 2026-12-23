import { z } from "zod";

/**
 * Insights contracts (Phase 8). Everything is computed on the server from what the student entered
 * (practice attempts, planner, exams, coding submissions). Levels need at least MIN_ATTEMPTS answers;
 * below that the API reports "not_enough_data" instead of guessing.
 */

export const MIN_ATTEMPTS = 5;
export const LEVELS = ["not_enough_data", "weak", "developing", "strong"] as const;
export type Level = (typeof LEVELS)[number];
export const LEVEL_LABELS: Record<Level, string> = { not_enough_data: "Not enough data", weak: "Needs work", developing: "Developing", strong: "Strong" };

export const TRENDS = ["unknown", "improving", "steady", "declining"] as const;
export type Trend = (typeof TRENDS)[number];
export const TREND_LABELS: Record<Trend, string> = { unknown: "", improving: "Improving", steady: "Steady", declining: "Declining" };

const num = z.number().nullable();

export const skillSchema = z.object({
  topic_id: z.string(),
  name: z.string(),
  kind: z.enum(["topic", "unit"]),
  questions: z.number(),
  attempts: z.number(),
  correct: z.number(),
  accuracy: num,
  low: num,
  high: num,
  level: z.enum(LEVELS),
  trend: z.enum(TRENDS),
  recent_accuracy: num,
  prior_accuracy: num,
  last_practiced: z.string().nullable(),
  days_since: num,
  review_due: z.boolean(),
  median_seconds: num,
});
export type Skill = z.infer<typeof skillSchema>;

export const examInfoSchema = z.object({ id: z.string(), title: z.string(), kind: z.string(), starts_at: z.string(), days_left: z.number(), percent: num });

export const subjectReportSchema = z.object({
  id: z.string(),
  name: z.string(),
  colour: z.string(),
  questions: z.number(),
  attempts: z.number(),
  correct: z.number(),
  accuracy: num,
  level: z.enum(LEVELS),
  skills: z.array(skillSchema),
  topics: z.object({ total: z.number(), not_started: z.number(), in_progress: z.number(), done: z.number() }),
  next_exam: examInfoSchema.nullable(),
});
export type SubjectReport = z.infer<typeof subjectReportSchema>;

export const actionSchema = z.object({
  type: z.enum(["practice", "topic", "coding", "planner", "question_bank", "exam"]),
  subject_id: z.string(),
  unit: z.string(),
  topic_id: z.string(),
  problem_id: z.string(),
});
export type Action = z.infer<typeof actionSchema>;

export const recSchema = z.object({ id: z.string(), kind: z.string(), score: z.number(), title: z.string(), reason: z.string(), action: actionSchema });
export type Rec = z.infer<typeof recSchema>;

export const insightsReportSchema = z.object({
  generated_at: z.string(),
  totals: z.object({ questions: z.number(), attempts: z.number(), correct: z.number(), accuracy: num }),
  subjects: z.array(subjectReportSchema),
  exams: z.array(examInfoSchema),
  past_exams: z.array(z.object({ subject_id: z.string(), subject: z.string(), title: z.string(), kind: z.string(), date: z.string(), percent: z.number() })),
  coding: z.object({ problems: z.number(), solved: z.number(), submissions: z.number(), accepted: z.number(), failures: z.record(z.string(), z.number()), top_failure: z.string() }),
  study: z.object({ done: z.number(), skipped: z.number(), missed: z.number(), consistency: num }),
  recommendations: z.array(recSchema),
  notes: z.array(z.string()),
});
export type InsightsReport = z.infer<typeof insightsReportSchema>;

export const pathSchema = z.object({
  subject_id: z.string(),
  subject: z.string(),
  next_exam: examInfoSchema.nullable(),
  steps: z.array(z.object({ kind: z.enum(["study_topic", "practise", "review"]), title: z.string(), reason: z.string(), minutes: z.number(), action: actionSchema })),
  total_minutes: z.number(),
  note: z.string(),
});
export type LearningPath = z.infer<typeof pathSchema>;

export const insightsStatusSchema = z.object({ ai: z.boolean(), consent: z.boolean(), daily_limit: z.number(), daily_remaining: z.number(), model: z.string() });
export type InsightsStatus = z.infer<typeof insightsStatusSchema>;

export const explanationSchema = z.object({ text: z.string(), model: z.string(), generated_at: z.string(), notice: z.string() });
export type Explanation = z.infer<typeof explanationSchema>;

/** "72%" from 0.7234; "n/a" when there is no data. */
export function formatAccuracy(v: number | null | undefined): string {
  return v === null || v === undefined ? "n/a" : `${Math.round(v * 100)}%`;
}

/** "62-81%": the 95% range the true accuracy plausibly lies in; empty when unknown. */
export function formatRange(low: number | null, high: number | null): string {
  return low === null || high === null ? "" : `${Math.round(low * 100)}–${Math.round(high * 100)}%`;
}

/** One sentence under a skill: counts and range, so a small sample never looks certain. */
export function describeSkill(s: Pick<Skill, "attempts" | "correct" | "accuracy" | "low" | "high" | "level">): string {
  if (s.attempts === 0) return "No attempts yet";
  const base = `${s.correct} of ${s.attempts} right (${formatAccuracy(s.accuracy)})`;
  if (s.level === "not_enough_data") return `${base}. Too few to grade: ${MIN_ATTEMPTS} needed`;
  return `${base}, likely ${formatRange(s.low, s.high)}`;
}

/** Practice-session filters for an action, as the PracticeLab "start" form expects them. */
export function practiceFilters(a: Pick<Action, "subject_id" | "unit" | "topic_id">): { subject_id?: string; topic_id?: string; unit?: string } {
  return { ...(a.subject_id ? { subject_id: a.subject_id } : {}), ...(a.topic_id ? { topic_id: a.topic_id } : {}), ...(a.unit ? { unit: a.unit } : {}) };
}
