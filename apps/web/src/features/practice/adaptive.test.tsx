import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router-dom";
import { afterEach, describe, expect, it, vi } from "vitest";
import App from "../../App";
import { setSession } from "../../lib/session";
import { mockApi, session } from "../../test/mockApi";
import { AuthProvider } from "../auth/AuthProvider";

const SUB = "11111111-1111-4111-8111-111111111111";
const SID = "22222222-2222-4222-8222-222222222222";
const Q1 = "33333333-3333-4333-8333-333333333333";
const profile = { user: session().user, workspace: { university: { id: "u", name: "Graphic Era University" }, department: null, programme: null, semester: 4, academic_year: "2025-26" } };
const subject = { id: SUB, name: "Data Structures", code: null, semester: 4, credits: null, colour: "#4f46e5", attendance_target: 75 };
const facets = { total: 3, subjects: [{ subject_id: SUB, name: "Data Structures", colour: "#4f46e5", total: 3, units: [] }], years: [], tags: [], needs_revision: 2 };
const base = {
  "POST /auth/refresh": () => ({ body: session() }),
  "GET /me": () => ({ body: profile }),
  "GET /academics/subjects": () => ({ body: { items: [subject] } }),
  "GET /planner/topics": () => ({ body: { items: [], weights: {} } }),
  "GET /practice/facets": () => ({ body: facets }),
  "GET /practice/sessions": () => ({ body: { items: [] } }),
};
const sq = { id: Q1, position: 1, kind: "short", prompt: "Define deadlock", difficulty: 2, subject_name: "Data Structures", subject_colour: "#4f46e5", unit: null, source_kind: "own", source_year: null, source_label: null, tags: [], marks: null, estimated_minutes: null, hint_count: 0, options: [], bookmarked: false, result: null };
const view = (over: object) => ({
  id: SID, status: "active", created_at: "2026-03-02T09:00:00Z", completed_at: null, filters: { count: 1 }, questions: [sq], summary: { total: 1, answered: 0, correct: 0, seconds: 0 },
  time_limit_seconds: null, deadline: null, server_time: "2026-03-02T09:00:00Z", expired: false, ...over,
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
const T = { timeout: 5000 };

const suggestion = (over: object = {}) => ({
  items: [
    { question_id: Q1, prompt: "Define deadlock", kind: "short", difficulty: 2, subject_name: "Data Structures", topics: ["Pointers"], score: 95,
      reasons: [{ code: "wrong_last", text: "You got this wrong the last time you answered it (1 day ago).", points: 40 }, { code: "confident_wrong", text: "You said you were very sure, so the idea behind it is worth re-checking.", points: 20 }] },
  ],
  considered: 3, statement: "A suggested order for your own questions. The scores are hand-set heuristics, not probabilities, and this is not a measure of what you know.", ...over,
});

describe("Adaptive suggestions and confidence", () => {
  it("shows why each question is suggested and starts a session from them", async () => {
    const user = userEvent.setup();
    const api = mockApi({
      ...base,
      "GET /adaptive/next": () => ({ body: suggestion() }),
      "POST /adaptive/session": () => ({ status: 201, body: { session_id: SID, recommendations: suggestion() } }),
      [`GET /practice/sessions/${SID}`]: () => ({ body: view({}) }),
    });
    renderAt("/practice");
    expect(await screen.findByRole("heading", { name: "Suggested next" }, T)).toBeInTheDocument();
    expect(screen.getByText(/not a measure of what you know/)).toBeInTheDocument();
    expect(screen.getByText(/You got this wrong the last time/)).toBeInTheDocument();
    expect(screen.getByText(/very sure, so the idea behind it/)).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Practise these 1" }));
    await waitFor(() => expect(api.count("POST /adaptive/session")).toBe(1));
    expect(await screen.findByText("Define deadlock", {}, T)).toBeInTheDocument();
  });

  it("shows topic estimates with their uncertainty, and says when there is too little evidence", async () => {
    const N1 = "44444444-4444-4444-8444-444444444441";
    const N2 = "44444444-4444-4444-8444-444444444442";
    mockApi({
      ...base,
      "GET /adaptive/next": () => ({ body: suggestion({ due_for_review: 2 }) }),
      "GET /adaptive/topics": () => ({
        body: {
          statement: "Estimated from your own recent answers. It is not a measure of what you know and says nothing about an exam.", half_life_days: 30, min_evidence: 3,
          items: [
            { node_id: N1, title: "Pointers", attempts: 5, effective_n: 4.6, enough_evidence: true, estimate: 30, low: 10, high: 58, confident_errors: 2, guessed_right: 0, questions: 3, due_now: 1 },
            { node_id: N2, title: "Arrays", attempts: 1, effective_n: 1, enough_evidence: false, estimate: null, low: null, high: null, confident_errors: 0, guessed_right: 1, questions: 2, due_now: 0 },
          ],
        },
      }),
    });
    renderAt("/practice");
    expect(await screen.findByText(/Roughly 30% right recently; the range is 10% to 58% from 5 answers/, {}, T)).toBeInTheDocument();
    expect(screen.getByText(/Not enough answers yet for an estimate \(needs 3; you have 1\)/)).toBeInTheDocument();
    expect(screen.getByText(/2 wrong while very sure/)).toBeInTheDocument();
    expect(screen.getByText(/2 questions are due for review on your spaced-repetition schedule/)).toBeInTheDocument();
  });

  it("says so when nothing needs attention, and hides the panel for an empty bank", async () => {
    mockApi({ ...base, "GET /adaptive/next": () => ({ body: suggestion({ items: [] }) }) });
    renderAt("/practice");
    expect(await screen.findByText(/Nothing stands out right now/, {}, T)).toBeInTheDocument();
  });

  it("sends the confidence rating with the answer and reflects it in the feedback", async () => {
    const user = userEvent.setup();
    const result = { selected_option_id: null, numeric_response: null, self_correct: false, is_correct: false, seconds: 3, confidence: 3, correct_option_id: null, numeric_answer: null, numeric_tolerance: null, model_answer: "A cycle of waiting", explanation: null };
    let answered = false;
    const api = mockApi({
      ...base,
      "GET /adaptive/next": () => ({ body: suggestion({ items: [], considered: 0 }) }),
      [`GET /practice/sessions/${SID}`]: () => ({ body: view(answered ? { questions: [{ ...sq, result }], summary: { total: 1, answered: 1, correct: 0, seconds: 3 } } : {}) }),
      [`POST /practice/sessions/${SID}/questions/${Q1}/reveal`]: () => ({ body: { model_answer: "A cycle of waiting", explanation: null } }),
      [`POST /practice/sessions/${SID}/answers`]: () => {
        answered = true;
        return { status: 201, body: result };
      },
    });
    renderAt(`/practice/session/${SID}`);
    await user.click(await screen.findByRole("radio", { name: "Very sure" }, T));
    await user.click(screen.getByRole("button", { name: "Show model answer" }));
    await user.click(await screen.findByRole("button", { name: "I got it wrong" }, T));
    await waitFor(() => expect(api.count(`POST /practice/sessions/${SID}/answers`)).toBe(1));
    expect(api.calls.find((c) => c.key === `POST /practice/sessions/${SID}/answers`)?.body).toMatchObject({ question_id: Q1, self_correct: false, confidence: 3 });
    expect(await screen.findByText(/worth re-checking/, {}, T)).toBeInTheDocument();
  });

  it("leaves confidence out when the student does not rate", async () => {
    const user = userEvent.setup();
    const api = mockApi({
      ...base,
      [`GET /practice/sessions/${SID}`]: () => ({ body: view({}) }),
      [`POST /practice/sessions/${SID}/questions/${Q1}/reveal`]: () => ({ body: { model_answer: "m", explanation: null } }),
      [`POST /practice/sessions/${SID}/answers`]: () => ({ status: 201, body: { selected_option_id: null, numeric_response: null, self_correct: true, is_correct: true, seconds: 1, correct_option_id: null, numeric_answer: null, numeric_tolerance: null, model_answer: "m", explanation: null } }),
    });
    renderAt(`/practice/session/${SID}`);
    await user.click(await screen.findByRole("button", { name: "Show model answer" }, T));
    await user.click(await screen.findByRole("button", { name: "I got it right" }, T));
    await waitFor(() => expect(api.count(`POST /practice/sessions/${SID}/answers`)).toBe(1));
    expect(api.calls.find((c) => c.key === `POST /practice/sessions/${SID}/answers`)?.body).not.toHaveProperty("confidence");
  });

  it("shows the evaluation with sample sizes and what is not measured", async () => {
    mockApi({
      ...base,
      "GET /adaptive/evaluation": () => ({
        body: {
          calibration: [
            { confidence: 1, n: 6, correct: 2, accuracy: 0.333, low: 0.1, high: 0.7 },
            { confidence: 2, n: 0, correct: 0, accuracy: null, low: null, high: null },
            { confidence: 3, n: 8, correct: 7, accuracy: 0.875, low: 0.53, high: 0.98 },
          ],
          calibration_note: "Not enough rated answers at every level to compare them (each level needs at least 5).",
          forecast: { n: 12, brier: 0.21, baseline_brier: 0.25, verdict: "Too few answers to judge (needs at least 30 answers on topics with 3 or more earlier answers)." },
          reviews: { repeats: 5, before_due_n: 2, before_due_accuracy: 1, at_or_after_due_n: 3, at_or_after_due_accuracy: 0.333, note: "Only a hint." },
          coverage: { questions: 20, attempted: 14, linked_to_topic: 10, topics: 4, topics_with_evidence: 2, attempts_with_confidence: 14, attempts: 22 },
          trend: { first_half_n: 11, first_half_accuracy: 0.5, second_half_n: 11, second_half_accuracy: 0.6 },
          engagement: { sessions: 5, adaptive_sessions: 2, active_days: 4 },
          not_measured: ["Whether following the suggestions improves learning: that needs a controlled comparison."],
          statement: "These figures describe your own answers so far, with the number of answers behind each one.",
        },
      }),
    });
    renderAt("/practice/evaluation");
    expect(await screen.findByText(/Guessing: 2 of 6 right \(33%, range 10% to 70%\)/, {}, T)).toBeInTheDocument();
    expect(screen.getByText(/Fairly sure: no answers/)).toBeInTheDocument();
    expect(screen.getByText(/12 answers scored/)).toBeInTheDocument();
    expect(screen.getByText(/Too few answers to judge/)).toBeInTheDocument();
    expect(screen.getByText(/2 started from suggestions/)).toBeInTheDocument();
    expect(screen.getByText(/not proof the suggestions caused/)).toBeInTheDocument();
    expect(screen.getByText(/needs a controlled comparison/)).toBeInTheDocument();
  });

  it("explains an empty evaluation", async () => {
    mockApi({
      ...base,
      "GET /adaptive/evaluation": () => ({
        body: {
          calibration: [], calibration_note: "", forecast: { n: 0, brier: null, baseline_brier: null, verdict: "" },
          reviews: { repeats: 0, before_due_n: 0, before_due_accuracy: null, at_or_after_due_n: 0, at_or_after_due_accuracy: null, note: "" },
          coverage: { questions: 0, attempted: 0, linked_to_topic: 0, topics: 0, topics_with_evidence: 0, attempts_with_confidence: 0, attempts: 0 },
          trend: { first_half_n: 0, first_half_accuracy: null, second_half_n: 0, second_half_accuracy: null },
          engagement: { sessions: 0, adaptive_sessions: 0, active_days: 0 }, not_measured: [], statement: "s",
        },
      }),
    });
    renderAt("/practice/evaluation");
    expect(await screen.findByText(/nothing to evaluate/, {}, T)).toBeInTheDocument();
  });
});
