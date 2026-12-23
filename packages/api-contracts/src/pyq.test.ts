import { describe, expect, it } from "vitest";
import { pyqAnalysisSchema, pyqPaperInputSchema, pyqPromoteInputSchema, topicShare } from "./pyq";

const sub = "6f1c1c1e-0a0b-4c3d-8e9f-0123456789ab";

describe("pyq contracts", () => {
  it("needs exactly one of pasted text or a document, and a sensible year", () => {
    const base = { subject_id: sub, title: "End-sem", exam_year: 2022 };
    expect(pyqPaperInputSchema.safeParse(base).success).toBe(false);
    expect(pyqPaperInputSchema.safeParse({ ...base, text: "1. Define x" }).success).toBe(true);
    expect(pyqPaperInputSchema.safeParse({ ...base, document_id: sub }).success).toBe(true);
    expect(pyqPaperInputSchema.safeParse({ ...base, document_id: sub, text: "1. x" }).success).toBe(false);
    expect(pyqPaperInputSchema.safeParse({ ...base, exam_year: 1980, text: "1. x" }).success).toBe(false);
    expect(pyqPaperInputSchema.safeParse({ ...base, text: "é".repeat(70000) }).success).toBe(false); // 140 000 bytes
  });

  it("asks the student for the answer side when adding to the bank", () => {
    expect(pyqPromoteInputSchema.safeParse({ kind: "long" }).success).toBe(false);
    expect(pyqPromoteInputSchema.safeParse({ kind: "long", model_answer: "x" }).success).toBe(true);
    expect(pyqPromoteInputSchema.safeParse({ kind: "numerical" }).success).toBe(false);
    expect(pyqPromoteInputSchema.safeParse({ kind: "numerical", numeric_answer: 3 }).success).toBe(true);
    expect(pyqPromoteInputSchema.safeParse({ kind: "mcq", options: [{ body: "a", is_correct: true }, { body: "b", is_correct: true }] }).success).toBe(false);
  });

  it("parses an empty analysis", () => {
    const a = {
      subject_id: sub, notice: "n",
      observed: { papers: 0, years: [], confirmed: 0, pending: 0, mapped: 0, unmapped: 0, by_kind: [], topics: [], recurring: [], statement: "s" },
      recommendations: { statement: "r", not_observed: [], practice_set: [] },
    };
    expect(pyqAnalysisSchema.safeParse(a).success).toBe(true);
  });

  it("computes topic share only when something is mapped", () => {
    expect(topicShare({ count: 1 }, 0)).toBeNull();
    expect(topicShare({ count: 1 }, 3)).toBe(33);
  });
});
