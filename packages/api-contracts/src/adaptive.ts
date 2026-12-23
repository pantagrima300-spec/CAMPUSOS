import { z } from "zod";

const guid = z.string().uuid();

/** One reason a question was suggested. `points` is its (hand-set) contribution to the ordering score. */
export const adaptiveReasonSchema = z.object({ code: z.string(), text: z.string(), points: z.number() });

export const adaptiveItemSchema = z.object({
  question_id: guid,
  prompt: z.string(),
  kind: z.string(),
  difficulty: z.number(),
  subject_name: z.string(),
  topics: z.array(z.string()).nullable().transform((v) => v ?? []),
  score: z.number(),
  reasons: z.array(adaptiveReasonSchema),
});
export type AdaptiveItem = z.infer<typeof adaptiveItemSchema>;

export const adaptiveResultSchema = z.object({
  items: z.array(adaptiveItemSchema),
  considered: z.number(),
  due_for_review: z.number().default(0),
  statement: z.string(),
});
export type AdaptiveResult = z.infer<typeof adaptiveResultSchema>;

export const adaptiveSessionInputSchema = z.object({
  subject_id: guid.optional(),
  limit: z.number().int().min(1).max(20).optional(),
});
export type AdaptiveSessionInput = z.infer<typeof adaptiveSessionInputSchema>;

export const adaptiveSessionSchema = z.object({ session_id: guid, recommendations: adaptiveResultSchema });
export type AdaptiveSession = z.infer<typeof adaptiveSessionSchema>;

const pct = z.number().nullable();
export const topicEstimateSchema = z.object({
  node_id: guid,
  title: z.string(),
  attempts: z.number(),
  effective_n: z.number(),
  enough_evidence: z.boolean(),
  estimate: pct,
  low: pct,
  high: pct,
  confident_errors: z.number(),
  guessed_right: z.number(),
  questions: z.number(),
  due_now: z.number(),
});
export type TopicEstimate = z.infer<typeof topicEstimateSchema>;

export const topicEstimatesSchema = z.object({
  items: z.array(topicEstimateSchema),
  statement: z.string(),
  half_life_days: z.number(),
  min_evidence: z.number(),
});
export type TopicEstimates = z.infer<typeof topicEstimatesSchema>;

const acc = z.number().nullable();
export const evaluationSchema = z.object({
  calibration: z.array(z.object({ confidence: z.number(), n: z.number(), correct: z.number(), accuracy: acc, low: acc, high: acc })),
  calibration_note: z.string(),
  forecast: z.object({ n: z.number(), brier: acc, baseline_brier: acc, verdict: z.string() }),
  reviews: z.object({
    repeats: z.number(), before_due_n: z.number(), before_due_accuracy: acc,
    at_or_after_due_n: z.number(), at_or_after_due_accuracy: acc, note: z.string(),
  }),
  coverage: z.object({
    questions: z.number(), attempted: z.number(), linked_to_topic: z.number(), topics: z.number(),
    topics_with_evidence: z.number(), attempts_with_confidence: z.number(), attempts: z.number(),
  }),
  trend: z.object({ first_half_n: z.number(), first_half_accuracy: acc, second_half_n: z.number(), second_half_accuracy: acc }),
  engagement: z.object({ sessions: z.number(), adaptive_sessions: z.number(), active_days: z.number() }),
  not_measured: z.array(z.string()),
  statement: z.string(),
});
export type Evaluation = z.infer<typeof evaluationSchema>;
