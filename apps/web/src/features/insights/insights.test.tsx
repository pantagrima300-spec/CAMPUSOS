import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router-dom";
import { afterEach, describe, expect, it, vi } from "vitest";
import App from "../../App";
import { setSession } from "../../lib/session";
import { mockApi, session } from "../../test/mockApi";
import { AuthProvider } from "../auth/AuthProvider";

const SUB = "11111111-1111-4111-8111-111111111111";
const TOP = "22222222-2222-4222-8222-222222222222";
const SESS = "33333333-3333-4333-8333-333333333333";
const profile = { user: session().user, workspace: { university: { id: "u", name: "Graphic Era University" }, department: null, programme: null, semester: 4, academic_year: "2025-26" } };
const base = {
  "POST /auth/refresh": () => ({ body: session() }),
  "GET /me": () => ({ body: profile }),
  "GET /insights/status": () => ({ body: { ai: false, consent: false, daily_limit: 10, daily_remaining: 10, model: "" } }),
};

const skill = (over: object) => ({
  topic_id: "", name: "Trees", kind: "unit", questions: 10, attempts: 10, correct: 3, accuracy: 0.3, low: 0.11, high: 0.6, level: "weak", trend: "unknown",
  recent_accuracy: null, prior_accuracy: null, last_practiced: "2026-03-09T10:00:00Z", days_since: 1, review_due: false, median_seconds: 12, ...over,
});
const action = (over: object) => ({ type: "practice", subject_id: SUB, unit: "Trees", topic_id: "", problem_id: "", ...over });
const report = (over: object = {}) => ({
  generated_at: "2026-03-10T12:00:00Z",
  totals: { questions: 16, attempts: 12, correct: 4, accuracy: 0.333 },
  subjects: [{
    id: SUB, name: "Data Structures", colour: "#4f46e5", questions: 16, attempts: 12, correct: 4, accuracy: 0.333, level: "weak",
    skills: [skill({}), skill({ name: "Sorting", questions: 6, attempts: 2, correct: 1, accuracy: 0.5, low: 0.09, high: 0.91, level: "not_enough_data" }), skill({ name: "Graphs", level: "developing", accuracy: 0.7, correct: 7, trend: "declining", review_due: true })],
    topics: { total: 1, not_started: 1, in_progress: 0, done: 0 }, next_exam: { id: "e", title: "Midterm", kind: "midterm", starts_at: "2026-03-14T09:00:00Z", days_left: 4, percent: null },
  }],
  exams: [], past_exams: [],
  coding: { problems: 1, solved: 0, submissions: 3, accepted: 0, failures: { wrong_answer: 3 }, top_failure: "wrong_answer" },
  study: { done: 1, skipped: 1, missed: 1, consistency: 0.333 },
  recommendations: [{ id: "weak:a", kind: "weak_skill", score: 150, title: "Practise Trees (Data Structures)", reason: "You got 3 of 10 attempts right (30%); Midterm is in 4 days.", action: action({}) }],
  notes: ["All figures come from questions and results you entered yourself."],
  ...over,
});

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

describe("Insights", () => {
  it("tells a new student there is nothing to analyse, with a way forward", async () => {
    mockApi({ ...base, "GET /insights/overview": () => ({ body: report({ totals: { questions: 0, attempts: 0, correct: 0, accuracy: null }, subjects: [], coding: { problems: 0, solved: 0, submissions: 0, accepted: 0, failures: {}, top_failure: "" }, study: { done: 0, skipped: 0, missed: 0, consistency: null }, notes: ["Your question bank is empty, so there is nothing to analyse yet."], recommendations: [{ id: "empty:bank", kind: "empty_bank", score: 100, title: "Add your first practice questions", reason: "Your question bank is empty, so there is no practice data to learn from.", action: action({ type: "question_bank", subject_id: "", unit: "" }) }] }) }) });
    renderAt("/insights");
    expect(await screen.findByText("Add your first practice questions")).toBeInTheDocument();
    expect(screen.getByText(/nothing to analyse yet/)).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Add your first practice questions" })).toHaveAttribute("href", "/practice/questions");
    expect(screen.queryByText("Strengths and weaknesses")).not.toBeInTheDocument();
    expect(screen.getAllByText("n/a").length).toBeGreaterThan(0); // no invented percentages
  });

  it("shows levels, sample sizes and the reason for each recommendation", async () => {
    mockApi({ ...base, "GET /insights/overview": () => ({ body: report() }), [`GET /insights/path`]: () => ({ body: { subject_id: SUB, subject: "Data Structures", next_exam: null, steps: [], total_minutes: 0, note: "Nothing needs attention right now." } }) });
    renderAt("/insights");
    expect(await screen.findByText("You got 3 of 10 attempts right (30%); Midterm is in 4 days.")).toBeInTheDocument();
    const section = screen.getByRole("heading", { name: "Strengths and weaknesses" }).closest("section")!;
    expect(within(section).getByText(/3 of 10 right \(30%\), likely .*10 questions in your bank/)).toBeInTheDocument();
    expect(within(section).getByText("1 of 2 right (50%). Too few to grade: 5 needed · 6 questions in your bank")).toBeInTheDocument();
    expect(within(section).getAllByText("Needs work")).toHaveLength(2); // the subject and its weakest skill
    expect(within(section).getByText("Declining")).toBeInTheDocument();
    expect(within(section).getByText("Review due")).toBeInTheDocument();
    expect(await screen.findByText("No AI provider is configured on this server. Everything above works without it.")).toBeInTheDocument();
  });

  it("starts a targeted practice session from a recommendation", async () => {
    const user = userEvent.setup();
    const api = mockApi({
      ...base,
      "GET /insights/overview": () => ({ body: report() }),
      "GET /insights/path": () => ({ body: { subject_id: SUB, subject: "Data Structures", next_exam: null, steps: [], total_minutes: 0, note: "" } }),
      "POST /practice/sessions": () => ({ status: 201, body: { id: SESS, status: "active", created_at: "2026-03-10T12:00:00Z", completed_at: null, filters: {}, questions: [], summary: { total: 0, answered: 0, correct: 0, seconds: 0 } } }),
      [`GET /practice/sessions/${SESS}`]: () => ({ body: { id: SESS, status: "active", created_at: "2026-03-10T12:00:00Z", completed_at: null, filters: {}, questions: [], summary: { total: 0, answered: 0, correct: 0, seconds: 0 } } }),
    });
    renderAt("/insights");
    await user.click((await screen.findAllByRole("button", { name: "Practise Trees (Data Structures)" }))[0]!);
    await waitFor(() => expect(api.count("POST /practice/sessions")).toBe(1));
    expect(api.calls.find((c) => c.key === "POST /practice/sessions")!.body).toMatchObject({ subject_id: SUB, unit: "Trees", count: 10, order: "needs_work" });
  });

  it("builds a learning path for the chosen subject", async () => {
    mockApi({
      ...base,
      "GET /insights/overview": () => ({ body: report() }),
      "GET /insights/path": () => ({ body: { subject_id: SUB, subject: "Data Structures", next_exam: { id: "e", title: "Midterm", kind: "midterm", starts_at: "2026-03-14T09:00:00Z", days_left: 4, percent: null }, total_minutes: 65, note: "Minutes are suggestions.", steps: [
        { kind: "study_topic", title: "Study: Heaps", reason: "Not started yet.", minutes: 45, action: action({ type: "topic", topic_id: TOP, unit: "" }) },
        { kind: "practise", title: "Practise: Trees", reason: "Weak so far: 30% over 10 attempts.", minutes: 20, action: action({}) }] } }),
    });
    renderAt("/insights");
    expect(await screen.findByText("Not started yet. About 45 min (suggested).")).toBeInTheDocument();
    expect(screen.getByText(/65 minutes in total\. Minutes are suggestions\./)).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Study: Heaps" })).toHaveAttribute("href", "/planner/topics");
  });

  it("explains in words only after the student has agreed, and labels the result", async () => {
    const user = userEvent.setup();
    let consent = false;
    mockApi({
      ...base,
      "GET /insights/status": () => ({ body: { ai: true, consent, daily_limit: 10, daily_remaining: 9, model: "m" } }),
      "GET /insights/overview": () => ({ body: report() }),
      "GET /insights/path": () => ({ body: { subject_id: SUB, subject: "Data Structures", next_exam: null, steps: [], total_minutes: 0, note: "" } }),
      "POST /insights/explain": () => ({ body: { text: "Trees need work first.", model: "m", generated_at: "2026-03-10T12:00:00Z", notice: "Written by an AI model from the numbers above. It can be wrong." } }),
    });
    const { unmount } = renderAt("/insights");
    expect(await screen.findByText(/You need to agree to share data with the AI provider first/)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Explain my progress" })).toBeDisabled();
    unmount();
    consent = true;
    renderAt("/insights");
    await user.click(await screen.findByRole("button", { name: "Explain my progress" }));
    expect(await screen.findByText("Trees need work first.")).toBeInTheDocument();
    expect(screen.getByText(/It can be wrong/)).toBeInTheDocument();
  });
});
