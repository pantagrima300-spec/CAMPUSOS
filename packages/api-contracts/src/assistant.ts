import { z } from "zod";
import { listOf } from "./identity";

/**
 * AI Study Assistant contracts (Phase 5). Answers are model output: `basis` says whether an answer
 * is backed by cited excerpts of the student's own documents, so clients can label it honestly.
 */

export const ASSISTANT_MODES = ["ask", "explain", "hint", "quiz", "summarise"] as const;
export const ASSISTANT_LEVELS = ["beginner", "intermediate", "advanced"] as const;
export const MAX_QUESTION = 4000;
export const MAX_UPLOAD_BYTES = 8 * 1024 * 1024;
export const ACCEPTED_EXTENSIONS = [".pdf", ".txt", ".md"] as const;

export const assistantStatusSchema = z.object({
  generation: z.boolean(),
  embeddings: z.boolean(),
  model: z.string().optional(),
  embed_model: z.string().optional(),
  consent: z.boolean(),
  daily_limit: z.number(),
  daily_remaining: z.number(),
  max_upload_bytes: z.number(),
  max_documents: z.number(),
  /** Scanned PDFs can be read by an external vision model, after the student confirms each time. */
  ocr: z.boolean().default(false),
  ocr_max_pages: z.number().default(0),
  ocr_pages_left: z.number().default(0),
});
export type AssistantStatus = z.infer<typeof assistantStatusSchema>;

export const documentSchema = z.object({
  id: z.guid(),
  title: z.string(),
  filename: z.string(),
  mime_type: z.string(),
  size_bytes: z.number(),
  subject_id: z.guid().nullable(),
  page_count: z.number(),
  chunk_count: z.number(),
  embedding_model: z.string().nullable(),
  created_at: z.string(),
  /** extracted: the file's own text; ocr_vision: transcribed by an AI vision model and not yet checked. */
  text_source: z.enum(["extracted", "ocr_vision"]).default("extracted"),
  /** A scanned PDF with no text yet. */
  needs_ocr: z.boolean().default(false),
  /** The uploaded file is kept, so it can be reprocessed. */
  has_original: z.boolean().default(false),
});
export type StudyDocument = z.infer<typeof documentSchema>;
export const documentListSchema = listOf(documentSchema);
/** Upload and reprocess reply: the document plus an optional warning (e.g. keyword search only). */
export const documentResultSchema = documentSchema.extend({ warning: z.string().optional() });
export type DocumentResult = z.infer<typeof documentResultSchema>;

export const REPROCESS_METHODS = ["stored_text", "original", "ocr"] as const;
export type ReprocessMethod = (typeof REPROCESS_METHODS)[number];

export const chunkSchema = z.object({
  id: z.guid(),
  document_id: z.guid(),
  document_title: z.string(),
  index: z.number(),
  page: z.number(), // 0 = no page information
  content: z.string(),
});
export type Chunk = z.infer<typeof chunkSchema>;
export const chunkListSchema = listOf(chunkSchema);

export const sourceSchema = z.object({ ref: z.number(), score: z.number(), chunk: chunkSchema });
export type Source = z.infer<typeof sourceSchema>;
export const sourceListSchema = listOf(sourceSchema);

export const conversationSchema = z.object({ id: z.guid(), title: z.string(), updated_at: z.string() });
export type Conversation = z.infer<typeof conversationSchema>;
export const conversationListSchema = listOf(conversationSchema);

export const BASES = ["grounded", "general", "insufficient", "action"] as const;

/** A change the assistant proposed. Nothing happens until the student confirms; see docs/api-spec.md. */
export const ACTION_STATUSES = ["info", "proposed", "confirmed", "failed", "cancelled", "expired"] as const;
export const assistantActionSchema = z.object({
  id: z.guid(),
  kind: z.enum(["navigate", "create_assignment", "create_exam", "add_study_topic"]),
  summary: z.string(),
  fields: z.array(z.object({ label: z.string(), value: z.string() })),
  to: z.string().optional(),
  status: z.enum(ACTION_STATUSES),
  error: z.string().optional(),
  from_documents: z.boolean(),
  expires_at: z.string(),
});
export type AssistantAction = z.infer<typeof assistantActionSchema>;
export const assistantMessageSchema = z.object({
  id: z.guid(),
  role: z.enum(["user", "assistant"]),
  content: z.string(),
  mode: z.enum(ASSISTANT_MODES),
  basis: z.enum(BASES).nullable(),
  model: z.string().nullable(),
  created_at: z.string(),
  sources: z.array(sourceSchema),
  actions: z
    .array(assistantActionSchema)
    .nullish()
    .transform((a) => a ?? []),
});
export type AssistantMessage = z.infer<typeof assistantMessageSchema>;

export const conversationDetailSchema = z.object({ conversation: conversationSchema, messages: z.array(assistantMessageSchema) });
export type ConversationDetail = z.infer<typeof conversationDetailSchema>;

export const askResultSchema = z.object({
  user_message: assistantMessageSchema,
  assistant_message: assistantMessageSchema,
  dropped_citations: z.number(),
});
export type AskResult = z.infer<typeof askResultSchema>;

export const askInputSchema = z.object({
  content: z.string().trim().min(1, "Write a question").max(MAX_QUESTION, "Use at most 4000 characters"),
  mode: z.enum(ASSISTANT_MODES).default("ask"),
  level: z.enum(ASSISTANT_LEVELS).or(z.literal("")).default(""),
  document_ids: z.array(z.guid()).max(10, "Select at most 10 documents").default([]),
  allow_general: z.boolean().default(false),
  /** Set by clients that can show confirmation cards; without it the assistant never proposes actions. */
  allow_actions: z.boolean().default(false),
});
export type AskInput = z.input<typeof askInputSchema>;

export const MODE_LABELS: Record<(typeof ASSISTANT_MODES)[number], string> = {
  ask: "Ask a question",
  explain: "Explain a concept",
  hint: "Hint only",
  quiz: "Practice questions",
  summarise: "Summarise",
};

/** How to describe where an answer came from. */
export function basisLabel(basis: AssistantMessage["basis"]): string {
  switch (basis) {
    case "grounded":
      return "From your documents";
    case "general":
      return "General knowledge, not from your documents";
    case "insufficient":
      return "Not enough evidence in your documents";
    case "action":
      return "Proposed for you to confirm";
    default:
      return "";
  }
}

/** Client-side file check mirroring the server (extension and size); the server decides for real. */
export function validateUpload(name: string, size: number): string | null {
  const lower = name.toLowerCase();
  if (!ACCEPTED_EXTENSIONS.some((e) => lower.endsWith(e))) return "Upload a PDF, .txt or .md file";
  if (size === 0) return "The file is empty";
  if (size > MAX_UPLOAD_BYTES) return "The file is larger than 8 MB";
  return null;
}

export type TextPart = { type: "text"; text: string } | { type: "cite"; ref: number };

/** Splits an answer into text and [n] citation markers so clients can render them as links. */
export function splitCitations(text: string): TextPart[] {
  const parts: TextPart[] = [];
  const re = /\[(\d{1,3})\]/g;
  let last = 0;
  for (let m = re.exec(text); m; m = re.exec(text)) {
    if (m.index > last) parts.push({ type: "text", text: text.slice(last, m.index) });
    parts.push({ type: "cite", ref: Number(m[1]) });
    last = m.index + m[0].length;
  }
  if (last < text.length) parts.push({ type: "text", text: text.slice(last) });
  return parts;
}
