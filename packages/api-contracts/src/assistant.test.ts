import { describe, expect, it } from "vitest";
import { askInputSchema, basisLabel, documentResultSchema, assistantMessageSchema, splitCitations, validateUpload } from "./assistant";

describe("assistant contracts", () => {
  it("validates uploads by extension and size", () => {
    expect(validateUpload("Notes.PDF", 10)).toBeNull();
    expect(validateUpload("a.md", 10)).toBeNull();
    expect(validateUpload("a.exe", 10)).toMatch(/PDF/);
    expect(validateUpload("a.txt", 0)).toMatch(/empty/);
    expect(validateUpload("a.txt", 8 * 1024 * 1024 + 1)).toMatch(/8 MB/);
  });

  it("splits citations out of text and keeps order", () => {
    expect(splitCitations("A [1] and B [2][3].")).toEqual([
      { type: "text", text: "A " },
      { type: "cite", ref: 1 },
      { type: "text", text: " and B " },
      { type: "cite", ref: 2 },
      { type: "cite", ref: 3 },
      { type: "text", text: "." },
    ]);
    expect(splitCitations("no cites")).toEqual([{ type: "text", text: "no cites" }]);
    expect(splitCitations("[x] [1a]")).toEqual([{ type: "text", text: "[x] [1a]" }]);
  });

  it("applies ask defaults and rejects bad input", () => {
    const ok = askInputSchema.parse({ content: "  What is ATP? " });
    expect(ok).toMatchObject({ content: "What is ATP?", mode: "ask", level: "", document_ids: [], allow_general: false });
    expect(askInputSchema.safeParse({ content: "  " }).success).toBe(false);
    expect(askInputSchema.safeParse({ content: "x".repeat(4001) }).success).toBe(false);
    expect(askInputSchema.safeParse({ content: "x", mode: "rap" }).success).toBe(false);
    expect(askInputSchema.safeParse({ content: "x", document_ids: ["nope"] }).success).toBe(false);
  });

  it("labels every basis, never calling uncited answers grounded", () => {
    expect(basisLabel("grounded")).toBe("From your documents");
    expect(basisLabel("general")).toMatch(/not from your documents/);
    expect(basisLabel("insufficient")).toMatch(/Not enough/);
    expect(basisLabel(null)).toBe("");
  });

  it("parses API shapes strictly", () => {
    const id = "6f1c1c1e-0a0b-4c3d-8e9f-0123456789ab";
    const base = { id, title: "t", filename: "f.txt", mime_type: "text/plain", size_bytes: 1, subject_id: null, page_count: 0, chunk_count: 1, embedding_model: null, created_at: "2026-01-01T00:00:00Z" };
    expect(documentResultSchema.safeParse({ ...base, warning: "keyword only" }).success).toBe(true);
    expect(documentResultSchema.safeParse({ ...base, chunk_count: "1" }).success).toBe(false);
    const msg = { id, role: "assistant", content: "x", mode: "ask", basis: "grounded", model: null, created_at: "t", sources: [] };
    expect(assistantMessageSchema.safeParse(msg).success).toBe(true);
    expect(assistantMessageSchema.safeParse({ ...msg, basis: "verified" }).success).toBe(false);
  });
});
