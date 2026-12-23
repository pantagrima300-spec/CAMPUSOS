import { z } from "zod";

const guid = z.string().uuid();

export const DOC_TYPES = ["syllabus", "lecture_notes", "past_paper", "assignment", "other"] as const;
export const DOC_TYPE_LABELS: Record<(typeof DOC_TYPES)[number], string> = {
  syllabus: "Syllabus",
  lecture_notes: "Lecture notes",
  past_paper: "Past paper",
  assignment: "Assignment",
  other: "Other",
};
export const PAGE_FLAG_LABELS: Record<string, string> = {
  low_text: "Little or no text on this page",
  garbled: "Text looks garbled",
  table_suspected: "May contain a table (not extracted as one)",
  math_suspected: "May contain mathematical notation (may be mangled)",
  figure_suspected: "May contain a figure or diagram (not extracted)",
};

export const docPageSchema = z.object({
  page_number: z.number(),
  chars: z.number(),
  confidence: z.number(),
  method: z.string(),
  flags: z.array(z.string()).nullable().transform((v) => v ?? []),
});

export const docItemStatusSchema = z.enum(["suggested", "confirmed", "rejected", "corrected"]);
export type DocItemStatus = z.infer<typeof docItemStatusSchema>;

export const docItemSchema = z.object({
  id: guid,
  kind: z.enum(["heading", "syllabus_item", "metadata"]),
  level: z.string(),
  position: z.number(),
  parent_position: z.number().nullable(),
  label: z.string(),
  value: z.string(),
  original_value: z.string().nullable(),
  page_number: z.number().nullable(),
  confidence: z.number(),
  method: z.string(),
  status: docItemStatusSchema,
  updated_at: z.string(),
});
export type DocItem = z.infer<typeof docItemSchema>;

export const docDetailSchema = z.object({
  document_id: guid,
  title: z.string(),
  filename: z.string(),
  page_count: z.number(),
  analysed: z.boolean(),
  engine_version: z.string(),
  status: z.enum(["not_analysed", "ready", "needs_review"]),
  doc_type: z.string(),
  doc_type_method: z.string(),
  doc_type_confidence: z.number(),
  doc_type_evidence: z.array(z.object({ term: z.string(), weight: z.number(), count: z.number() })),
  text_confidence: z.number(),
  analysed_at: z.string().nullable(),
  reviewed_at: z.string().nullable(),
  pages: z.array(docPageSchema),
  items: z.array(docItemSchema),
  statement: z.string(),
});
export type DocDetail = z.infer<typeof docDetailSchema>;

export const docSummarySchema = z.object({
  document_id: guid,
  title: z.string(),
  filename: z.string(),
  page_count: z.number(),
  status: z.enum(["not_analysed", "ready", "needs_review"]),
  doc_type: z.string().nullable(),
  doc_type_confidence: z.number().nullable(),
  text_confidence: z.number().nullable(),
  pending_items: z.number(),
});
export const docListSchema = z.object({ items: z.array(docSummarySchema), statement: z.string() });
export type DocSummary = z.infer<typeof docSummarySchema>;

export const docItemPatchSchema = z.union([
  z.object({ status: z.enum(["confirmed", "rejected", "suggested"]) }),
  z.object({ value: z.string().trim().min(1, "Enter a value").max(300) }),
]);
export type DocItemPatch = z.infer<typeof docItemPatchSchema>;

/**
 * Builds pasted-syllabus text from the items a student confirmed or corrected, in the shape the Knowledge
 * Graph importer reads: "Unit N: title" headings, topics at the left margin, subtopics indented. Suggested
 * and rejected items are never included.
 */
export function buildOutlineText(items: DocItem[]): string {
  const keep = items
    .filter((i) => i.kind === "syllabus_item" && (i.status === "confirmed" || i.status === "corrected"))
    .sort((a, b) => a.position - b.position);
  let unit = 0;
  return keep
    .map((i) => {
      if (i.level === "unit") return `Unit ${++unit}: ${i.value}`;
      return i.level === "subtopic" ? `    ${i.value}` : i.value;
    })
    .join("\n");
}

/** Items still waiting for a decision, excluding headings (which are informational). */
export const pendingCount = (items: DocItem[]): number => items.filter((i) => i.status === "suggested" && i.kind !== "heading").length;
