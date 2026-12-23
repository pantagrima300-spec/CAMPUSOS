import { z } from "zod";

/**
 * Coding Arena contracts (Phase 7). Problems and test cases are the student's own. Code runs in a separate,
 * isolated service and results come from real executions: the client never grades anything itself.
 */

export const CODE_LANGUAGES = ["python", "javascript"] as const;
export type CodeLanguage = (typeof CODE_LANGUAGES)[number];
export const LANGUAGE_LABELS: Record<CodeLanguage, string> = { python: "Python 3", javascript: "JavaScript (Node.js)" };
export const MAX_SOURCE_BYTES = 16000;
export const MAX_TEXT_CHARS = 20000;

export const VERDICTS = ["accepted", "wrong_answer", "time_limit", "memory_limit", "output_limit", "runtime_error", "internal_error", "ran", "skipped"] as const;
export type Verdict = (typeof VERDICTS)[number];

export const VERDICT_LABELS: Record<Verdict, string> = {
  accepted: "Accepted",
  wrong_answer: "Wrong answer",
  time_limit: "Time limit exceeded",
  memory_limit: "Memory limit exceeded",
  output_limit: "Too much output",
  runtime_error: "Runtime error",
  internal_error: "Judge error (not your code)",
  ran: "Ran",
  skipped: "Not run",
};

/** Plain-language hint under a verdict. */
export const VERDICT_HELP: Partial<Record<Verdict, string>> = {
  wrong_answer: "The program finished but its output did not match. Trailing spaces and blank lines are ignored; everything else must match exactly.",
  time_limit: "The program ran longer than the problem's time limit.",
  memory_limit: "The program used more memory than the problem allows.",
  output_limit: "The program printed far more than any test expects.",
  runtime_error: "The program crashed or exited with an error. See the error output.",
  internal_error: "The judge could not run your code. This is not a verdict on your solution; try again.",
};

export const isPass = (v: string | null) => v === "accepted" || v === "ran";

/** UTF-8 byte length (the server limits bytes, not characters). */
const utf8Bytes = (s: string) => {
  let n = 0;
  for (const ch of s) {
    const c = ch.codePointAt(0) ?? 0;
    n += c < 0x80 ? 1 : c < 0x800 ? 2 : c < 0x10000 ? 3 : 4;
  }
  return n;
};

// ---- inputs ----

export const testInputSchema = z.object({
  input: z.string().max(MAX_TEXT_CHARS, "At most 20000 characters").default(""),
  expected_output: z.string().refine((s) => s.trim() !== "", "Enter the expected output").pipe(z.string().max(MAX_TEXT_CHARS, "At most 20000 characters")),
});
export type TestInput = z.infer<typeof testInputSchema>;

export const problemInputSchema = z.object({
  title: z.string().trim().min(1, "Enter a title").max(120, "Use at most 120 characters"),
  statement: z.string().trim().min(1, "Describe the problem").max(8000, "Use at most 8000 characters"),
  difficulty: z.number().int().min(1).max(3).default(2),
  time_limit_ms: z.number().int("Whole number").min(500, "At least 500 ms").max(10000, "At most 10000 ms").default(2000),
  memory_mb: z.number().int("Whole number").min(32, "At least 32 MB").max(256, "At most 256 MB").default(128),
  tests: z.array(testInputSchema).min(1, "Add at least one test").max(30, "At most 30 tests"),
});
export type ProblemInput = z.infer<typeof problemInputSchema>;

const codeField = z.string().refine((s) => s.trim() !== "", "Write some code first").refine((s) => utf8Bytes(s) <= MAX_SOURCE_BYTES, "Code is too long (16 KB maximum)");

export const submitInputSchema = z.object({ language: z.enum(CODE_LANGUAGES), source: codeField });
export type SubmitInput = z.infer<typeof submitInputSchema>;
export const runInputSchema = submitInputSchema.extend({ stdin: z.string().max(MAX_TEXT_CHARS, "At most 20000 characters").default("") });
export type RunInput = z.input<typeof runInputSchema>;

/** A small starting point per language that reads input and prints output. */
export const STARTERS: Record<CodeLanguage, string> = {
  python: "# Read from standard input, write to standard output.\nname = input()\nprint(f\"Hello, {name}!\")\n",
  javascript: "// Read from standard input, write to standard output.\nconst lines = require(\"fs\").readFileSync(0, \"utf8\").split(\"\\n\");\nconsole.log(`Hello, ${lines[0]}!`);\n",
};

// ---- responses ----

export const testSchema = z.object({ id: z.string(), position: z.number(), input: z.string(), expected_output: z.string() });

export const problemSchema = z.object({
  id: z.string(),
  title: z.string(),
  statement: z.string(),
  difficulty: z.number(),
  time_limit_ms: z.number(),
  memory_mb: z.number(),
  test_count: z.number(),
  attempts: z.number(),
  solved: z.boolean(),
  tests: z.array(testSchema),
  created_at: z.string(),
});
export type Problem = z.infer<typeof problemSchema>;
export const problemListSchema = z.object({ items: z.array(problemSchema) });

export const codeResultSchema = z.object({
  position: z.number(),
  verdict: z.enum(VERDICTS),
  time_ms: z.number(),
  stdout: z.string(),
  stderr: z.string(),
  input: z.string(),
  expected: z.string(),
});
export type CodeResult = z.infer<typeof codeResultSchema>;

export const submissionSchema = z.object({
  id: z.string(),
  kind: z.enum(["run", "submit"]),
  problem_id: z.string().nullable(),
  problem_title: z.string().nullable(),
  language: z.enum(CODE_LANGUAGES),
  source: z.string(),
  stdin: z.string(),
  status: z.enum(["queued", "running", "done"]),
  verdict: z.enum(VERDICTS).nullable(),
  passed: z.number(),
  total: z.number(),
  max_time_ms: z.number(),
  error: z.string().nullable(),
  created_at: z.string(),
  finished_at: z.string().nullable(),
  results: z.array(codeResultSchema),
});
export type Submission = z.infer<typeof submissionSchema>;
export const submissionListSchema = z.object({ items: z.array(submissionSchema) });

export const codingStatusSchema = z.object({
  enabled: z.boolean(),
  reason: z.string(),
  languages: z.array(z.object({ id: z.string(), label: z.string() })),
});
export type CodingStatus = z.infer<typeof codingStatusSchema>;

/** One line summarising a finished submission, e.g. "Accepted · 2/2 tests · 12 ms". */
export function summariseSubmission(s: Pick<Submission, "kind" | "status" | "verdict" | "passed" | "total" | "max_time_ms">): string {
  if (s.status !== "done" || s.verdict === null) return s.status === "running" ? "Running…" : "Waiting in the queue…";
  const parts: string[] = [VERDICT_LABELS[s.verdict]];
  if (s.kind === "submit") parts.push(`${s.passed}/${s.total} tests`);
  if (s.max_time_ms > 0) parts.push(`${s.max_time_ms} ms`);
  return parts.join(" · ");
}
