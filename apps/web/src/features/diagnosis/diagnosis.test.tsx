import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router-dom";
import { afterEach, describe, expect, it, vi } from "vitest";
import App from "../../App";
import { setSession } from "../../lib/session";
import { mockApi, session } from "../../test/mockApi";
import { AuthProvider } from "../auth/AuthProvider";

const ID = "55555555-5555-4555-8555-555555555555";
const SID = "66666666-6666-4666-8666-666666666666";
const profile = { user: session().user, workspace: { university: { id: "u", name: "Graphic Era University" }, department: null, programme: null, semester: 4, academic_year: "2025-26" } };
const diagnosis = { primary: "calculation_error", label: "possible", hypotheses: [{ category: "calculation_error", label: "possible", evidence: ["Your answer is the negative of the correct one."] }], explanation: "Check the sign.", limits: "A guess from rules, not a verdict.", engine_version: "1.0" };
const attempt = { attempt_id: ID, question_id: ID, prompt: "Address offset of a[3]?", subject: "C", kind: "numerical", answered_at: "2026-03-01T10:00:00Z", is_correct: false, topics: [], diagnosis, feedback: null };
const sub = { submission_id: SID, problem_id: null, problem_title: "Two Sum", language: "python", verdict: "wrong_answer", passed: 1, total: 3, submitted_at: "2026-03-01T10:00:00Z", diagnosis: { primary: "logic_error", label: "possible", hypotheses: [{ category: "logic_error", label: "possible", evidence: ["Some tests pass."] }], limits: "Guess.", engine_version: "1.0" }, feedback: null };
const hint = (level: number, hasNext: boolean) => ({ level, title: `Level ${level}`, text: `hint text ${level}`, has_next: hasNext });
const base = {
  "POST /auth/refresh": () => ({ body: session() }),
  "GET /me": () => ({ body: profile }),
  "GET /diagnosis/recent": () => ({ body: { items: [attempt], engine_version: "1.0", limits: "Hypotheses only." } }),
  "GET /diagnosis/patterns": () => ({ body: { window_days: 90, wrong_answers: 1, min_observations: 3, categories: null, repeated_questions: null, note: "Too few wrong answers to show a pattern." } }),
  "GET /diagnosis/followup": () => ({ body: { missed_at_least_a_week_ago: 4, answered_again_later: 2, right_next_time: 1, enough_data: false, by_cause: null, note: "Not enough follow-ups yet." } }),
  [`GET /diagnosis/attempts/${ID}`]: () => ({ body: { attempt, notes: [{ document_id: ID, title: "Array notes", topic: "Arrays" }], practice: null } }),
};
function renderAt(path: string) {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <QueryClientProvider client={client}>
      <MemoryRouter initialEntries={[path]}>
        <AuthProvider>
          <App />
        </AuthProvider>
      </MemoryRouter>
    </QueryClientProvider>,
  );
}
afterEach(() => {
  vi.unstubAllGlobals();
  setSession(null);
});
const T = { timeout: 5000 };

describe("Mistake Review", () => {
  it("shows hedged diagnoses, the limits, patterns and the follow-up caveat", async () => {
    mockApi(base);
    renderAt("/mistakes");
    expect(await screen.findByRole("heading", { name: "Mistake Review" }, T)).toBeInTheDocument();
    expect(await screen.findByText("Possible: Calculation slip", undefined, T)).toBeInTheDocument();
    expect(screen.getByText("Hypotheses only.")).toBeInTheDocument();
    expect(screen.getByText("Too few wrong answers to show a pattern.")).toBeInTheDocument();
    expect(await screen.findByText("Not enough follow-ups yet.", undefined, T)).toBeInTheDocument();
    expect(screen.queryByText(/right next time/)).not.toBeInTheDocument();
  });

  it("opens a detail with notes and records feedback including a correction", async () => {
    const user = userEvent.setup();
    const api = mockApi({ ...base, [`PUT /diagnosis/attempts/${ID}/feedback`]: () => ({ status: 204, body: null }) });
    renderAt("/mistakes");
    await user.click(await screen.findByRole("button", { name: /Address offset/ }, T));
    expect(await screen.findByText("Check the sign.", undefined, T)).toBeInTheDocument();
    expect(screen.getByText(/Array notes/)).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Agree" }));
    await waitFor(() => expect(api.count(`PUT /diagnosis/attempts/${ID}/feedback`)).toBe(1), T);
    expect(api.calls.find((c) => c.key.startsWith("PUT"))?.body).toEqual({ verdict: "agree" });

    await user.selectOptions(screen.getByLabelText("What was it really?"), "careless_slip");
    await user.click(screen.getByRole("button", { name: "Disagree" }));
    await waitFor(() => expect(api.count(`PUT /diagnosis/attempts/${ID}/feedback`)).toBe(2), T);
    expect(api.calls.filter((c) => c.key.startsWith("PUT"))[1]?.body).toEqual({ verdict: "disagree", corrected_category: "careless_slip" });
  });

  it("reveals coding hints one level at a time", { timeout: 20000 }, async () => {
    const user = userEvent.setup();
    const api = mockApi({
      ...base,
      "GET /diagnosis/coding/recent": () => ({ body: { items: [sub], engine_version: "1.0", limits: "Coding limits." } }),
      "GET /diagnosis/coding/patterns": () => ({ body: { window_days: 90, failed_submissions: 1, min_observations: 3, categories: null, problems_failed_repeatedly: null, note: "Coding note." } }),
      [`GET /diagnosis/coding/${SID}`]: () => {
        const last = String(vi.mocked(fetch).mock.calls.at(-1)?.[0]);
        const n = Number(new URL(last, "http://localhost").searchParams.get("hint") ?? 0);
        return { body: n === 0 ? { submission: sub } : { submission: sub, hint: hint(n, n < 2) } };
      },
    });
    renderAt("/mistakes");
    await user.click(await screen.findByRole("tab", { name: "Coding" }, T));
    await user.click(await screen.findByRole("button", { name: /Two Sum/ }, T));
    await user.click(await screen.findByRole("button", { name: "Show a hint" }, T));
    expect(await screen.findByText("hint text 1", undefined, T)).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Show the next hint" }));
    expect(await screen.findByText("hint text 2", undefined, T)).toBeInTheDocument();
    expect(screen.getByText("hint text 1")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Show the next hint" })).not.toBeInTheDocument();
    expect(api.count(`GET /diagnosis/coding/${SID}`)).toBe(3);
  });
});
