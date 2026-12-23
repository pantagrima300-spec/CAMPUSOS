import { describe, expect, it } from "vitest";
import { docDetailSchema, docItemPatchSchema, docListSchema } from "./docintel";

const ID = "11111111-1111-4111-8111-111111111111";

describe("docintel contracts", () => {
  it("parses an unanalysed document and tolerates null flags", () => {
    const d = docDetailSchema.parse({
      document_id: ID, title: "t", filename: "f.pdf", page_count: 1, analysed: false, engine_version: "", status: "not_analysed", doc_type: "", doc_type_method: "",
      doc_type_confidence: 0, doc_type_evidence: [], text_confidence: 0, analysed_at: null, reviewed_at: null,
      pages: [{ page_number: 1, chars: 10, confidence: 0.1, method: "text_layer", flags: null }], items: [], statement: "s",
    });
    expect(d.pages[0]?.flags).toEqual([]);
  });

  it("rejects an unknown status", () => {
    expect(docListSchema.safeParse({ items: [{ document_id: ID, title: "t", filename: "f", page_count: 1, status: "verified", doc_type: null, doc_type_confidence: null, text_confidence: null, pending_items: 0 }], statement: "s" }).success).toBe(false);
  });

  it("validates review patches", () => {
    expect(docItemPatchSchema.safeParse({ status: "confirmed" }).success).toBe(true);
    expect(docItemPatchSchema.safeParse({ status: "authoritative" }).success).toBe(false);
    expect(docItemPatchSchema.safeParse({ value: "   " }).success).toBe(false);
    expect(docItemPatchSchema.safeParse({ value: "Pointers" }).success).toBe(true);
  });
});

import { buildOutlineText, pendingCount, type DocItem } from "./docintel";

const item = (over: Partial<DocItem>): DocItem => ({
  id: ID, kind: "syllabus_item", level: "topic", position: 0, parent_position: null, label: "", value: "x", original_value: null, page_number: 1, confidence: 0.5, method: "m", status: "suggested", updated_at: "", ...over,
});

describe("outline hand-off", () => {
  it("uses only confirmed or corrected syllabus items, in order, with levels", () => {
    const text = buildOutlineText([
      item({ position: 2, level: "subtopic", value: "Pointers", status: "confirmed" }),
      item({ position: 0, level: "unit", value: "Arrays", status: "corrected" }),
      item({ position: 1, level: "topic", value: "Memory layout", status: "confirmed" }),
      item({ position: 3, level: "topic", value: "Rejected", status: "rejected" }),
      item({ position: 4, level: "topic", value: "Pending", status: "suggested" }),
      item({ position: 5, kind: "heading", value: "A heading", status: "confirmed" }),
    ]);
    expect(text).toBe("Unit 1: Arrays\nMemory layout\n    Pointers");
  });

  it("counts pending items, ignoring headings", () => {
    expect(pendingCount([item({}), item({ kind: "heading" }), item({ status: "confirmed" })])).toBe(1);
  });
});
