import { z } from "zod";

/**
 * PracticeLab contracts (Phase 6). The question bank is the student's own: nothing is supplied by
 * the platform, and a "previous-year" label is whatever the student typed, never verified.
 */

export const QUESTION_KINDS = ["mcq", "numerical", "short", "long", "conceptual", "interview"] as const;
export const SOURCE_KINDS = ["own", "pyq", "textbook", "other"] as const;
export const DIFFICULTIES = [1, 2, 3] as const;
export type QuestionKind = (typeof QUESTION_KINDS)[number];
export type SourceKind = (typeof SOURCE_KINDS)[number];

export const KIND_LABELS: Record<QuestionKind, string> = {
  mcq: "Multiple choice",
  numerical: "Numerical",
  short: "Short answer",
  long: "Long answer",
  conceptual: "Conceptual",
  interview: "Interview",
};

/** Written-answer kinds: the student reads the model answer and judges their own attempt (honour system). */
export const SELF_GRADED_KINDS: readonly QuestionKind[] = ["short", "long", "conceptual", "interview"];
export const isSelfGraded = (k: string): boolean => (SELF_GRADED_KINDS as readonly string[]).includes(k);
export const MAX_HINTS = 3;
export const SOURCE_LABELS: Record<SourceKind, string> = { own: "My own", pyq: "Previous year", textbook: "Textbook", other: "Other" };
export const DIFFICULTY_LABELS: Record<number, string> = { 1: "Easy", 2: "Medium", 3: "Hard" };

const guid = z.guid();

// ---- inputs ----

export const optionInputSchema = z.object({
  body: z.string().trim().min(1, "Enter the option text").max(500, "Use at most 500 characters"),
  is_correct: z.boolean(),
});

export const questionInputSchema = z
  .object({
    subject_id: z.guid("Choose a subject"),
    topic_id: z.union([z.guid(), z.null()]).default(null),
    unit: z.string().trim().max(120, "Use at most 120 characters").default(""),
    kind: z.enum(QUESTION_KINDS),
    prompt: z.string().trim().min(1, "Enter the question").max(4000, "Use at most 4000 characters"),
    difficulty: z.number().int().min(1).max(3).default(2),
    source_kind: z.enum(SOURCE_KINDS).default("own"),
    source_year: z.union([z.number().int().min(1990, "Year 1990 to 2100").max(2100, "Year 1990 to 2100"), z.null()]).default(null),
    source_label: z.string().trim().max(120, "Use at most 120 characters").default(""),
    explanation: z.string().trim().max(4000, "Use at most 4000 characters").default(""),
    model_answer: z.string().trim().max(4000, "Use at most 4000 characters").default(""),
    numeric_answer: z.union([z.number().finite(), z.null()]).default(null),
    numeric_tolerance: z.union([z.number().finite().min(0, "Zero or more"), z.null()]).default(null),
    tags: z.array(z.string().trim().min(1).max(32, "Tags are up to 32 characters")).max(8, "At most 8 tags").default([]),
    marks: z.union([z.number().int().min(1, "1 to 100").max(100, "1 to 100"), z.null()]).default(null),
    estimated_minutes: z.union([z.number().int().min(1, "1 to 240").max(240, "1 to 240"), z.null()]).default(null),
    hints: z.array(z.string().trim().min(1).max(500, "Hints are up to 500 characters")).max(3, "At most 3 hints").default([]),
    options: z.array(optionInputSchema).max(6, "At most 6 options").default([]),
  })
  .superRefine((q, ctx) => {
    const bad = (path: string, message: string) => ctx.addIssue({ code: "custom", path: [path], message });
    if (q.source_kind === "pyq" && q.source_year === null) bad("source_year", "Enter the exam year");
    if (q.source_kind !== "pyq" && q.source_year !== null) bad("source_year", "Only previous-year questions have an exam year");
    if (q.kind === "mcq") {
      const bodies = q.options.map((o) => o.body.toLowerCase());
      if (q.options.length < 2) bad("options", "Give at least 2 options");
      else if (new Set(bodies).size !== bodies.length) bad("options", "Options must be different");
      else if (q.options.filter((o) => o.is_correct).length !== 1) bad("options", "Mark exactly one option as correct");
    }
    if (q.kind === "numerical" && q.numeric_answer === null) bad("numeric_answer", "Enter the correct number");
    if (isSelfGraded(q.kind) && q.model_answer === "") bad("model_answer", "Enter the model answer");
  });
export type QuestionInput = z.infer<typeof questionInputSchema>;
export type QuestionFormInput = z.input<typeof questionInputSchema>;

export const sessionInputSchema = z.object({
  subject_id: z.union([z.guid(), z.literal("")]).default(""),
  topic_id: z.union([z.guid(), z.literal("")]).default(""),
  unit: z.string().trim().max(120).default(""),
  kind: z.union([z.enum(QUESTION_KINDS), z.literal("")]).default(""),
  difficulty: z.number().int().min(0).max(3).default(0),
  source_kind: z.union([z.enum(SOURCE_KINDS), z.literal("")]).default(""),
  source_year: z.number().int().min(0).max(2100).default(0),
  tag: z.string().trim().max(32).default(""),
  bookmarked: z.boolean().default(false),
  collection_id: z.union([z.guid(), z.literal("")]).default(""),
  needs_revision: z.boolean().default(false),
  time_limit_minutes: z.number().int().min(0, "0 to 180").max(180, "0 to 180").default(0),
  count: z.number().int().min(1, "At least 1").max(50, "At most 50").default(10),
  order: z.enum(["random", "needs_work"]).default("random"),
});
export type SessionInput = z.infer<typeof sessionInputSchema>;
export type SessionFormInput = z.input<typeof sessionInputSchema>;

export const answerInputSchema = z.object({
  question_id: guid,
  selected_option_id: guid.optional(),
  numeric_response: z.number().finite().optional(),
  self_correct: z.boolean().optional(),
  seconds: z.number().int().min(0).max(7200).optional(),
  /** How sure the student was before seeing the result: 1 guessing, 2 fairly sure, 3 very sure. Their own report. */
  confidence: z.number().int().min(1).max(3).optional(),
});
export const CONFIDENCE_LABELS: Record<1 | 2 | 3, string> = { 1: "Guessing", 2: "Fairly sure", 3: "Very sure" };
export type AnswerInput = z.infer<typeof answerInputSchema>;

// ---- responses ----

export const optionSchema = z.object({ id: z.string(), body: z.string(), is_correct: z.boolean() });

export const questionSchema = z.object({
  id: z.string(),
  subject_id: z.string(),
  subject_name: z.string(),
  subject_colour: z.string(),
  topic_id: z.string().nullable(),
  unit: z.string().nullable(),
  kind: z.enum(QUESTION_KINDS),
  prompt: z.string(),
  difficulty: z.number(),
  source_kind: z.enum(SOURCE_KINDS),
  source_year: z.number().nullable(),
  source_label: z.string().nullable(),
  explanation: z.string().nullable(),
  model_answer: z.string().nullable(),
  numeric_answer: z.number().nullable(),
  numeric_tolerance: z.number().nullable(),
  tags: z.array(z.string()),
  marks: z.number().nullable(),
  estimated_minutes: z.number().nullable(),
  hints: z.array(z.string()),
  options: z.array(optionSchema),
  bookmarked: z.boolean(),
  attempts: z.number(),
  correct: z.number(),
  last_correct: z.boolean().nullable(),
  created_at: z.string(),
});
export type Question = z.infer<typeof questionSchema>;

export const questionListSchema = z.object({ items: z.array(questionSchema), total: z.number() });

export const resultSchema = z.object({
  selected_option_id: z.string().nullable(),
  numeric_response: z.number().nullable(),
  self_correct: z.boolean().nullable(),
  is_correct: z.boolean(),
  seconds: z.number().nullable(),
  confidence: z.number().nullable().default(null),
  correct_option_id: z.string().nullable(),
  numeric_answer: z.number().nullable(),
  numeric_tolerance: z.number().nullable(),
  model_answer: z.string().nullable(),
  explanation: z.string().nullable(),
});
export type Result = z.infer<typeof resultSchema>;

export const sessionQuestionSchema = z.object({
  id: z.string(),
  position: z.number(),
  kind: z.enum(QUESTION_KINDS),
  prompt: z.string(),
  difficulty: z.number(),
  subject_name: z.string(),
  subject_colour: z.string(),
  unit: z.string().nullable(),
  source_kind: z.enum(SOURCE_KINDS),
  source_year: z.number().nullable(),
  source_label: z.string().nullable(),
  tags: z.array(z.string()),
  marks: z.number().nullable(),
  estimated_minutes: z.number().nullable(),
  hint_count: z.number(),
  options: z.array(z.object({ id: z.string(), body: z.string() })),
  bookmarked: z.boolean(),
  result: resultSchema.nullable(),
});
export type SessionQuestion = z.infer<typeof sessionQuestionSchema>;

export const summarySchema = z.object({ total: z.number(), answered: z.number(), correct: z.number(), seconds: z.number() });
export type Summary = z.infer<typeof summarySchema>;

const filtersSchema = z.object({
  subject_id: z.string().optional(),
  topic_id: z.string().optional(),
  unit: z.string().optional(),
  kind: z.string().optional(),
  difficulty: z.number().optional(),
  source_kind: z.string().optional(),
  source_year: z.number().optional(),
  tag: z.string().optional(),
  bookmarked: z.boolean().optional(),
  collection_id: z.string().optional(),
  needs_revision: z.boolean().optional(),
  time_limit_minutes: z.number().optional(),
  count: z.number().optional(),
  order: z.string().optional(),
});

export const sessionViewSchema = z.object({
  id: z.string(),
  status: z.enum(["active", "completed"]),
  created_at: z.string(),
  completed_at: z.string().nullable(),
  filters: filtersSchema,
  questions: z.array(sessionQuestionSchema),
  summary: summarySchema,
  time_limit_seconds: z.number().nullable(),
  deadline: z.string().nullable(),
  server_time: z.string(),
  expired: z.boolean(),
});
export type SessionView = z.infer<typeof sessionViewSchema>;

export const sessionListSchema = z.object({
  items: z.array(sessionViewSchema.omit({ questions: true, deadline: true, server_time: true, expired: true })),
});

export const revealSchema = z.object({ model_answer: z.string().nullable(), explanation: z.string().nullable() });

export const hintSchema = z.object({ n: z.number(), of: z.number(), hint: z.string() });

export const collectionInputSchema = z.object({
  name: z.string().trim().min(1, "Enter a name").max(80, "Use at most 80 characters"),
  description: z.string().trim().max(500, "Use at most 500 characters").default(""),
});
export type CollectionInput = z.infer<typeof collectionInputSchema>;

export const collectionSchema = z.object({
  id: z.string(),
  name: z.string(),
  description: z.string().nullable(),
  questions: z.number(),
  created_at: z.string(),
});
export type Collection = z.infer<typeof collectionSchema>;
export const collectionListSchema = z.object({ items: z.array(collectionSchema) });
export const questionCollectionsSchema = z.object({ collection_ids: z.array(z.string()) });

export const facetsSchema = z.object({
  total: z.number(),
  subjects: z.array(
    z.object({
      subject_id: z.string(),
      name: z.string(),
      colour: z.string(),
      total: z.number(),
      units: z.array(z.object({ name: z.string(), count: z.number() })),
    }),
  ),
  years: z.array(z.number()),
  tags: z.array(z.object({ tag: z.string(), count: z.number() })),
  needs_revision: z.number(),
});
export type Facets = z.infer<typeof facetsSchema>;

const pct = z.number().nullable();
export const progressSchema = z.object({
  overall: z.object({
    attempts: z.number(), correct: z.number(), accuracy: pct, questions_attempted: z.number(), currently_right: z.number(),
    needs_revision: z.number(), avg_seconds: pct, timed_attempts: z.number(), active_days: z.number(),
  }),
  daily: z.array(z.object({ date: z.string(), attempts: z.number(), correct: z.number() })),
  subjects: z.array(z.object({
    subject_id: z.string(), name: z.string(), colour: z.string(), bank: z.number(), attempted: z.number(), attempts: z.number(),
    correct: z.number(), accuracy: pct, needs_revision: z.number(),
  })),
  kinds: z.array(z.object({ kind: z.string(), attempts: z.number(), correct: z.number(), accuracy: pct })),
  weak_units: z.array(z.object({ subject_id: z.string(), subject_name: z.string(), unit: z.string(), attempts: z.number(), correct: z.number(), accuracy: z.number() })),
  window_days: z.number(),
  statement: z.string(),
});
export type Progress = z.infer<typeof progressSchema>;

/** Whole seconds left until a server deadline, measured from the server's clock reading, never below 0. */
export function secondsLeft(deadline: string, serverTime: string, elapsedMsSinceFetch: number): number {
  const left = Date.parse(deadline) - Date.parse(serverTime) - elapsedMsSinceFetch;
  return Math.max(0, Math.ceil(left / 1000));
}

/** "m:ss" for a number of seconds. */
export function formatClock(total: number): string {
  const s = Math.max(0, Math.floor(total));
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, "0")}`;
}

/** Score as a whole percentage, or null when nothing has been answered. */
export function scorePercent(s: Pick<Summary, "answered" | "correct">): number | null {
  return s.answered === 0 ? null : Math.round((s.correct / s.answered) * 100);
}

/** Splits "a, b ,A" into normalised tags the way the server will: lowercase, trimmed, unique. */
export function parseTags(text: string): string[] {
  const seen = new Set<string>();
  for (const t of text.split(",")) {
    const v = t.trim().replace(/\s+/g, " ").toLowerCase();
    if (v) seen.add(v);
  }
  return [...seen];
}
