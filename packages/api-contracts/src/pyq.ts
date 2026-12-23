import { z } from "zod";
import { countBytes } from "./knowledge";
import { QUESTION_KINDS } from "./practice";

/**
 * Previous-year-paper intelligence (Evolution Phase 2, slice B). Papers are supplied by the student;
 * everything reported is what was OBSERVED in those papers. Nothing here is official or predictive.
 */

export const PYQ_MAX_TEXT_BYTES = 120 * 1024;

export const pyqPaperInputSchema = z
  .object({
    subject_id: z.guid("Choose a subject"),
    title: z.string().trim().min(1, "Enter a title").max(160, "Use at most 160 characters"),
    exam_year: z.number().int("Enter the exam year").min(1990, "Year 1990 to 2100").max(2100, "Year 1990 to 2100"),
    exam_label: z.string().trim().max(80, "Use at most 80 characters").default(""),
    document_id: z.union([z.guid(), z.null()]).default(null),
    text: z.string().default(""),
  })
  .superRefine((p, ctx) => {
    const bad = (message: string) => ctx.addIssue({ code: "custom", path: ["text"], message });
    const hasText = p.text.trim() !== "";
    if (!hasText && p.document_id === null) bad("Paste the paper's text or choose an uploaded document");
    if (hasText && p.document_id !== null) bad("Use pasted text or a document, not both");
    if (countBytes(p.text) > PYQ_MAX_TEXT_BYTES) bad("At most 120 KB of text");
  });
export type PyqPaperInput = z.infer<typeof pyqPaperInputSchema>;

export const pyqPaperSchema = z.object({
  id: z.string(),
  subject_id: z.string(),
  document_id: z.string().nullable(),
  title: z.string(),
  exam_year: z.number(),
  exam_label: z.string().nullable(),
  questions: z.number(),
  confirmed: z.number(),
  created_at: z.string(),
});
export type PyqPaper = z.infer<typeof pyqPaperSchema>;
export const pyqPaperListSchema = z.object({ items: z.array(pyqPaperSchema) });

export const pyqQuestionSchema = z.object({
  id: z.string(),
  paper_id: z.string(),
  subject_id: z.string(),
  position: z.number(),
  label: z.string().nullable(),
  prompt: z.string(),
  marks: z.number().nullable(),
  kind: z.enum(QUESTION_KINDS),
  kind_method: z.enum(["heuristic", "student"]),
  status: z.enum(["suggested", "confirmed"]),
  node_id: z.string().nullable(),
  node_title: z.string().nullable(),
  node_method: z.enum(["title_match", "student"]).nullable(),
  node_confidence: z.number().nullable(),
  question_id: z.string().nullable(),
  exam_year: z.number(),
});
export type PyqQuestion = z.infer<typeof pyqQuestionSchema>;

export const pyqPaperDetailSchema = z.object({ paper: pyqPaperSchema, questions: z.array(pyqQuestionSchema) });
export type PyqPaperDetail = z.infer<typeof pyqPaperDetailSchema>;

export const pyqEditSchema = z.object({
  prompt: z.string().trim().min(1, "Enter the question").max(4000, "Use at most 4000 characters").optional(),
  marks: z.number().int().min(1, "1 to 100").max(100, "1 to 100").optional(),
  clear_marks: z.boolean().optional(),
  kind: z.enum(QUESTION_KINDS).optional(),
  status: z.enum(["suggested", "confirmed"]).optional(),
  /** "" clears the mapping; an id is the student's own choice. */
  node_id: z.string().optional(),
});
export type PyqEdit = z.infer<typeof pyqEditSchema>;

export const pyqKindCountSchema = z.object({ kind: z.string(), count: z.number(), marks: z.number() });
export const pyqTopicSchema = z.object({
  node_id: z.string(),
  title: z.string(),
  count: z.number(),
  marks: z.number(),
  years: z.array(z.object({ year: z.number(), count: z.number() })),
  years_seen: z.number(),
});
export type PyqTopic = z.infer<typeof pyqTopicSchema>;
export const pyqClusterSchema = z.object({
  items: z.array(z.object({ id: z.string(), year: z.number(), label: z.string(), prompt: z.string() })),
  years: z.array(z.number()),
  node_id: z.string().nullable(),
});
export type PyqCluster = z.infer<typeof pyqClusterSchema>;

export const pyqAnalysisSchema = z.object({
  subject_id: z.string(),
  observed: z.object({
    papers: z.number(),
    years: z.array(z.number()),
    confirmed: z.number(),
    pending: z.number(),
    mapped: z.number(),
    unmapped: z.number(),
    by_kind: z.array(pyqKindCountSchema),
    topics: z.array(pyqTopicSchema),
    recurring: z.array(pyqClusterSchema),
    statement: z.string(),
  }),
  recommendations: z.object({
    statement: z.string(),
    not_observed: z.array(z.object({ node_id: z.string(), title: z.string() })),
    practice_set: z.array(
      z.object({ id: z.string(), year: z.number(), label: z.string(), prompt: z.string(), reason: z.string(), node_id: z.string().nullable() }),
    ),
  }),
  notice: z.string(),
});
export type PyqAnalysis = z.infer<typeof pyqAnalysisSchema>;

export const pyqSimilarSchema = z.object({
  items: z.array(z.object({ id: z.string(), year: z.number(), label: z.string(), prompt: z.string(), similarity: z.number() })),
  statement: z.string(),
});

export const pyqPromoteInputSchema = z
  .object({
    kind: z.enum(QUESTION_KINDS),
    difficulty: z.number().int().min(1).max(3).default(2),
    model_answer: z.string().trim().max(4000, "Use at most 4000 characters").default(""),
    explanation: z.string().trim().max(4000, "Use at most 4000 characters").default(""),
    numeric_answer: z.union([z.number().finite(), z.null()]).default(null),
    numeric_tolerance: z.union([z.number().finite().min(0, "Zero or more"), z.null()]).default(null),
    options: z.array(z.object({ body: z.string().trim().min(1, "Enter the option text").max(500), is_correct: z.boolean() })).max(6).default([]),
  })
  .superRefine((p, ctx) => {
    const bad = (path: string, message: string) => ctx.addIssue({ code: "custom", path: [path], message });
    if (p.kind === "mcq") {
      if (p.options.length < 2) bad("options", "Give at least 2 options");
      else if (p.options.filter((o) => o.is_correct).length !== 1) bad("options", "Mark exactly one option as correct");
    } else if (p.kind === "numerical") {
      if (p.numeric_answer === null) bad("numeric_answer", "Enter the correct number");
    } else if (p.model_answer === "") bad("model_answer", "Enter the model answer");
  });
export type PyqPromoteInput = z.infer<typeof pyqPromoteInputSchema>;
export const pyqPromotedSchema = z.object({ question_id: z.string() });

/** Whole-number share of a topic among the questions mapped to some topic, or null when none are. */
export function topicShare(topic: Pick<PyqTopic, "count">, mapped: number): number | null {
  return mapped === 0 ? null : Math.round((topic.count / mapped) * 100);
}
