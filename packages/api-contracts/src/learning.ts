import { z } from "zod";

const guid = z.string().uuid();
const list = <T extends z.ZodType>(s: T) => z.array(s).nullable().transform((v) => v ?? []);

export const learningSubjectSchema = z.object({
  subject_id: guid,
  name: z.string(),
  topics_total: z.number(),
  topics_done: z.number(),
  topics_in_progress: z.number(),
  topics_not_started: z.number(),
  planner_done_percent: z.number().nullable(),
  practice_answers: z.number(),
  practice_accuracy_percent: z.number().nullable(),
  accuracy_low: z.number().nullable(),
  accuracy_high: z.number().nullable(),
  accuracy_withheld_reason: z.string().optional(),
});

export const learningMasterySchema = z.object({
  node_id: guid,
  title: z.string(),
  attempts: z.number(),
  enough_evidence: z.boolean(),
  estimate: z.number().nullable(),
  low: z.number().nullable(),
  high: z.number().nullable(),
  confident_errors: z.number(),
  guessed_right: z.number(),
  due_now: z.number(),
});

export const learningProfileSchema = z.object({
  window_days: z.number(),
  generated_at: z.string(),
  subjects: list(learningSubjectSchema),
  mastery: list(learningMasterySchema),
  consistency: z.object({
    weeks: list(z.object({ week_start: z.string(), active_days: z.number(), answers: z.number() })),
    active_days: z.number(),
    longest_gap_days: z.number().nullable(),
    sufficient: z.boolean(),
    note: z.string().optional(),
  }),
  workload: z.object({
    weeks: list(z.object({ week_start: z.string(), planned_minutes: z.number(), done_minutes: z.number(), skipped_minutes: z.number() })),
    finished_sessions: z.number(),
    completion_percent: z.number().nullable(),
    note: z.string().optional(),
  }),
  revision: z.object({ topics_with_due_questions: z.number(), stale_in_progress_topics: z.number() }),
  mistakes: z.object({
    wrong_answers: z.number(),
    categories: list(z.object({ category: z.string(), count: z.number() })),
    repeated_questions: list(z.object({ question_id: guid, prompt: z.string(), subject: z.string(), misses: z.number() })),
    note: z.string(),
  }),
  metrics: list(z.object({ key: z.string(), definition: z.string(), source: z.string(), min_evidence: z.string() })),
  statement: z.string(),
});
export type LearningProfile = z.infer<typeof learningProfileSchema>;

// ---- room sharing ----

export const SHAREABLE_METRICS = ["weekly_active_days", "weekly_study_minutes"] as const;
export type ShareableMetric = (typeof SHAREABLE_METRICS)[number];

export const learningSharingSchema = z.object({
  metrics: list(z.object({ key: z.enum(SHAREABLE_METRICS), label: z.string(), description: z.string() })),
  rooms: list(z.object({ room_id: guid, title: z.string(), metrics: list(z.enum(SHAREABLE_METRICS)) })),
  statement: z.string(),
});
export type LearningSharing = z.infer<typeof learningSharingSchema>;

export const learningSharingInputSchema = z.object({ metrics: z.array(z.enum(SHAREABLE_METRICS)) });

export const roomLearningSchema = z.object({
  members: list(
    z.object({
      display_name: z.string(),
      you: z.boolean(),
      values: z.object({
        weekly_active_days: z.number().optional(),
        weekly_study_minutes: z.object({ done: z.number(), still_planned: z.number() }).optional(),
      }),
    }),
  ),
  week_start: z.string(),
  as_of: z.string(),
});
export type RoomLearning = z.infer<typeof roomLearningSchema>;

// ---- revision suggestions (advice only; nothing here changes the plan) ----

export const revisionSuggestionSchema = z.object({
  topic_id: guid,
  topic: z.string(),
  subject: z.string(),
  node_id: guid,
  node_title: z.string(),
  reason: z.enum(["weak", "due"]),
  text: z.string(),
  attempts: z.number(),
  estimate: z.number().nullable(),
  low: z.number().nullable(),
  high: z.number().nullable(),
  due_now: z.number(),
});

export const revisionReportSchema = z.object({
  items: list(revisionSuggestionSchema),
  considered: z.number(),
  not_linked: z.number(),
  already_planned: z.number(),
  statement: z.string(),
});
export type RevisionReport = z.infer<typeof revisionReportSchema>;

// ---- goals (private targets; progress is computed by the server from the student's own data) ----

export const GOAL_KINDS = ["topics_done", "practice_days", "study_minutes"] as const;
export type GoalKind = (typeof GOAL_KINDS)[number];

export const goalViewSchema = z.object({
  id: guid,
  kind: z.enum(GOAL_KINDS),
  subject_id: guid.nullable(),
  subject_name: z.string().optional(),
  title: z.string(),
  target: z.number(),
  start_date: z.string(),
  due_date: z.string(),
  progress: z.number(),
  percent: z.number(),
  remaining: z.number(),
  days_left: z.number(),
  status: z.enum(["upcoming", "active", "met", "missed"]),
});
export type GoalView = z.infer<typeof goalViewSchema>;

export const goalListSchema = z.object({
  items: list(goalViewSchema),
  kinds: list(z.object({ key: z.enum(GOAL_KINDS), label: z.string(), unit: z.string(), definition: z.string(), needs_subject: z.boolean() })),
  limit: z.number(),
  statement: z.string(),
});
export type GoalList = z.infer<typeof goalListSchema>;

export const goalInputSchema = z.object({
  kind: z.enum(GOAL_KINDS),
  subject_id: guid.optional(),
  title: z.string().max(80).optional(),
  target: z.number().int().min(1).max(100000),
  start_date: z.string().optional(),
  due_date: z.string(),
});
export type GoalInput = z.infer<typeof goalInputSchema>;
