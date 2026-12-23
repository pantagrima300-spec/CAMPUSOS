import { describe, expect, it } from "vitest";
import { VERDICTS, VERDICT_LABELS, isPass, problemInputSchema, runInputSchema, submissionSchema, submitInputSchema, summariseSubmission } from "./coding";

const base = { title: "Sum", statement: "Add two numbers.", tests: [{ input: "1 2", expected_output: "3" }] };

describe("coding contracts", () => {
  it("applies problem defaults and rejects bad limits", () => {
    expect(problemInputSchema.parse(base)).toMatchObject({ difficulty: 2, time_limit_ms: 2000, memory_mb: 128 });
    expect(problemInputSchema.safeParse({ ...base, time_limit_ms: 100 }).success).toBe(false);
    expect(problemInputSchema.safeParse({ ...base, memory_mb: 1024 }).success).toBe(false);
    expect(problemInputSchema.safeParse({ ...base, tests: [] }).success).toBe(false);
    expect(problemInputSchema.safeParse({ ...base, tests: Array(31).fill(base.tests[0]) }).success).toBe(false);
  });

  it("requires an expected output for every test, but allows empty input", () => {
    expect(problemInputSchema.safeParse({ ...base, tests: [{ input: "", expected_output: "x" }] }).success).toBe(true);
    expect(problemInputSchema.safeParse({ ...base, tests: [{ input: "1", expected_output: "  \n" }] }).success).toBe(false);
  });

  it("limits code by bytes, not characters", () => {
    expect(submitInputSchema.safeParse({ language: "python", source: "print(1)" }).success).toBe(true);
    expect(submitInputSchema.safeParse({ language: "python", source: " \n" }).success).toBe(false);
    expect(submitInputSchema.safeParse({ language: "python", source: "x".repeat(16001) }).success).toBe(false);
    expect(submitInputSchema.safeParse({ language: "python", source: "é".repeat(8001) }).success).toBe(false);
    expect(submitInputSchema.safeParse({ language: "ruby", source: "x" }).success).toBe(false);
    expect(runInputSchema.parse({ language: "javascript", source: "x" }).stdin).toBe("");
  });

  it("labels every verdict and treats only accepted and ran as passing", () => {
    for (const v of VERDICTS) expect(VERDICT_LABELS[v]).toBeTruthy();
    expect(isPass("accepted")).toBe(true);
    expect(isPass("ran")).toBe(true);
    expect(isPass("wrong_answer")).toBe(false);
    expect(isPass(null)).toBe(false);
  });

  it("summarises a submission in each state", () => {
    const s = { kind: "submit", status: "done", verdict: "accepted", passed: 2, total: 2, max_time_ms: 12 } as const;
    expect(summariseSubmission(s)).toBe("Accepted · 2/2 tests · 12 ms");
    expect(summariseSubmission({ ...s, kind: "run", verdict: "ran", max_time_ms: 0 })).toBe("Ran");
    expect(summariseSubmission({ ...s, status: "queued", verdict: null })).toMatch(/queue/);
    expect(summariseSubmission({ ...s, status: "running", verdict: null })).toBe("Running…");
  });

  it("parses a finished submission strictly", () => {
    const s = { id: "i", kind: "submit", problem_id: null, problem_title: "t", language: "python", source: "", stdin: "", status: "done", verdict: "wrong_answer", passed: 0, total: 1, max_time_ms: 3, error: null, created_at: "t", finished_at: "t", results: [{ position: 1, verdict: "wrong_answer", time_ms: 3, stdout: "1", stderr: "", input: "", expected: "2" }] };
    expect(submissionSchema.safeParse(s).success).toBe(true);
    expect(submissionSchema.safeParse({ ...s, verdict: "great" }).success).toBe(false);
    expect(submissionSchema.safeParse({ ...s, language: "cobol" }).success).toBe(false);
  });
});
