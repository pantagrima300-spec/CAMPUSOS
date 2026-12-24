import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router-dom";
import { afterEach, describe, expect, it, vi } from "vitest";
import App from "../../App";
import { setSession } from "../../lib/session";
import { mockApi, session } from "../../test/mockApi";
import { AuthProvider } from "../auth/AuthProvider";

const ID = "55555555-5555-4555-8555-555555555555";
const NODE = "66666666-6666-4666-8666-666666666666";
const ROOM = "77777777-7777-4777-8777-777777777777";
const profileMe = { user: session().user, workspace: { university: { id: "u", name: "Graphic Era University" }, department: null, programme: null, semester: 4, academic_year: "2025-26" } };
const metrics = [
  { key: "mastery.estimate", definition: "Recency-weighted Beta mean.", source: "question_attempts", min_evidence: "3 effective answers" },
  { key: "revision.suggestions", definition: "Weak or due topics with no planned session.", source: "estimates", min_evidence: "3 answers" },
];
const emptyProfile = {
  window_days: 90, generated_at: "2026-03-01T00:00:00Z", subjects: null, mastery: null,
  consistency: { weeks: null, active_days: 0, longest_gap_days: null, sufficient: false, note: "Practise on at least 3 different days to see a pattern." },
  workload: { weeks: null, finished_sessions: 0, completion_percent: null, note: "Needs 5 finished sessions." },
  revision: { topics_with_due_questions: 0, stale_in_progress_topics: 0 },
  mistakes: { wrong_answers: 0, categories: null, repeated_questions: null, note: "Too few wrong answers to show a pattern." },
  metrics, statement: "This is your own recent activity, not a prediction.",
};
const fullProfile = {
  ...emptyProfile,
  subjects: [{ subject_id: ID, name: "Programming in C", topics_total: 4, topics_done: 1, topics_in_progress: 1, topics_not_started: 2, planner_done_percent: 25, practice_answers: 12, practice_accuracy_percent: 75, accuracy_low: 53, accuracy_high: 89 }],
  mastery: [{ node_id: NODE, title: "Pointers", attempts: 6, enough_evidence: true, estimate: 13, low: 0, high: 34, confident_errors: 1, guessed_right: 0, due_now: 0 }],
};
const noSuggestions = { items: null, considered: 0, not_linked: 0, already_planned: 0, statement: "Suggestions only." };
const withSuggestion = {
  items: [{ topic_id: ID, topic: "Pointers", subject: "Programming in C", node_id: NODE, node_title: "Pointers", reason: "weak", text: "Your recent answers on this topic: 13% (range 0% to 34%, from 6 answers).", attempts: 6, estimate: 13, low: 0, high: 34, due_now: 0 }],
  considered: 2, not_linked: 1, already_planned: 0, statement: "These are suggestions, not predictions and not automatic changes.",
};
const sharing = (metricsOn: string[]) => ({
  metrics: [{ key: "weekly_active_days", label: "Active days this week", description: "How many days you practised." }, { key: "weekly_study_minutes", label: "Study minutes this week", description: "Done and still planned." }],
  rooms: [{ room_id: ROOM, title: "Exam group", metrics: metricsOn }],
  statement: "Nothing is shared unless you turn it on.",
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
const KINDS = [
  { key: "topics_done", label: "Topics done in a subject", unit: "topics", definition: "Topics you set to done.", needs_subject: true },
  { key: "practice_days", label: "Days with practice", unit: "days", definition: "Days with at least one answer.", needs_subject: false },
  { key: "study_minutes", label: "Study minutes done", unit: "minutes", definition: "Minutes of sessions you marked done.", needs_subject: false },
];
const goal = { id: ID, kind: "study_minutes", subject_id: null, title: "Exam week", target: 300, start_date: "2026-03-01", due_date: "2026-03-14", progress: 120, percent: 40, remaining: 180, days_left: 5, status: "active" };
const goals = (items: unknown[]) => ({ items, kinds: KINDS, limit: 20, statement: "Goals are private to you. Progress is counted, not typed in." });
const base = {
  "POST /auth/refresh": () => ({ body: session() }),
  "GET /me": () => ({ body: profileMe }),
  "GET /learning/goals": () => ({ body: goals([]) }),
  "GET /academics/subjects": () => ({ body: { items: [{ id: ID, name: "Programming in C", semester: 2, code: null, credits: null, teacher: null, colour: null }] } }),
};

describe("Learning profile", () => {
  it("shows an honest empty profile: no zeros, no charts, a reason for every withheld section", async () => {
    mockApi({ ...base, "GET /learning/profile": () => ({ body: emptyProfile }), "GET /learning/revision-suggestions": () => ({ body: noSuggestions }), "GET /learning/sharing": () => ({ body: { ...sharing([]), rooms: null } }) });
    renderAt("/profile/learning");
    expect(await screen.findByRole("heading", { name: "Learning profile" }, T)).toBeInTheDocument();
    expect(await screen.findByText(/Nothing to suggest right now/, undefined, T)).toBeInTheDocument();
    expect(screen.getByText(/Practise on at least 3 different days/)).toBeInTheDocument();
    expect(screen.getByText("Needs 5 finished sessions.")).toBeInTheDocument();
    expect(screen.getByText(/not in any study room/)).toBeInTheDocument();
    expect(screen.queryByText(/%/)).toBeNull(); // no invented percentages anywhere
  }, 20000);

  it("shows planner progress and practice accuracy separately, estimates with their range, and a suggestion with its evidence", async () => {
    mockApi({ ...base, "GET /learning/profile": () => ({ body: fullProfile }), "GET /learning/revision-suggestions": () => ({ body: withSuggestion }), "GET /learning/sharing": () => ({ body: sharing([]) }) });
    renderAt("/profile/learning");
    expect(await screen.findByText(/25% of 4 topics marked done/, undefined, T)).toBeInTheDocument();
    expect(screen.getByText(/75% correct \(range 53%–89%, 12 answers\)/)).toBeInTheDocument();
    expect(screen.getByText(/13% \(range 0%–34%\)/)).toBeInTheDocument();
    const worth = (await screen.findByRole("heading", { name: "Worth revising" }, T)).closest("div")!;
    expect(within(worth).getByText(/from 6 answers/)).toBeInTheDocument();
    expect(within(worth).getByRole("link", { name: "Add a session in the planner" })).toHaveAttribute("href", "/planner");
    expect(within(worth).getByText(/1 more are not linked to a planner topic/)).toBeInTheDocument();
    expect(screen.getAllByText("How this is calculated").length).toBeGreaterThan(1);
  }, 20000);

  it("turns a sharing choice on for one room and sends exactly the chosen metrics", async () => {
    const api = mockApi({
      ...base,
      "GET /learning/profile": () => ({ body: emptyProfile }),
      "GET /learning/revision-suggestions": () => ({ body: noSuggestions }),
      "GET /learning/sharing": () => ({ body: sharing([]) }),
      [`PUT /learning/sharing/${ROOM}`]: () => ({ status: 204, body: null }),
    });
    renderAt("/profile/learning");
    const box = await screen.findByRole("checkbox", { name: /Active days this week/ }, T);
    expect(box).not.toBeChecked(); // private by default
    await userEvent.click(box);
    await waitFor(() => expect(api.calls.some((c) => c.key === `PUT /learning/sharing/${ROOM}`)).toBe(true), T);
    expect(api.calls.find((c) => c.key === `PUT /learning/sharing/${ROOM}`)?.body).toEqual({ metrics: ["weekly_active_days"] });
  }, 20000);

  it("shows a goal's computed progress with a text equivalent, and no verdict about the future", async () => {
    mockApi({ ...base, "GET /learning/goals": () => ({ body: goals([goal]) }), "GET /learning/profile": () => ({ body: emptyProfile }), "GET /learning/revision-suggestions": () => ({ body: noSuggestions }), "GET /learning/sharing": () => ({ body: sharing([]) }) });
    renderAt("/profile/learning");
    const bar = await screen.findByRole("progressbar", { name: "Exam week progress" }, T);
    expect(bar).toHaveAttribute("aria-valuenow", "40");
    expect(screen.getByText(/120 of 300 minutes · In progress · 180 to go, 5 day\(s\) left/)).toBeInTheDocument();
    expect(screen.queryByText(/on track|likely to|will reach/i)).toBeNull();
  }, 20000);

  it("creates a goal with exactly the entered values and shows the server's field errors", async () => {
    let attempt = 0;
    const api = mockApi({
      ...base,
      "GET /learning/profile": () => ({ body: emptyProfile }),
      "GET /learning/revision-suggestions": () => ({ body: noSuggestions }),
      "GET /learning/sharing": () => ({ body: sharing([]) }),
      "POST /learning/goals": () => {
        attempt += 1;
        return attempt === 1 ? { status: 422, body: { error: { code: "validation_failed", message: "invalid", fields: { due_date: "must be today or later" } } } } : { status: 201, body: { ...goal, title: "", target: 200 } };
      },
    });
    renderAt("/profile/learning");
    await userEvent.type(await screen.findByLabelText(/Target/, undefined, T), "200");
    await userEvent.type(screen.getByLabelText("Due date"), "2026-03-01");
    await userEvent.click(screen.getByRole("button", { name: "Add goal" }));
    expect(await screen.findByText("Must be today or later", undefined, T)).toBeInTheDocument();
    await userEvent.clear(screen.getByLabelText("Due date"));
    await userEvent.type(screen.getByLabelText("Due date"), "2026-03-14");
    await userEvent.click(screen.getByRole("button", { name: "Add goal" }));
    await waitFor(() => expect(api.calls.filter((c) => c.key === "POST /learning/goals")).toHaveLength(2), T);
    expect(api.calls.filter((c) => c.key === "POST /learning/goals")[1]?.body).toEqual({ kind: "study_minutes", target: 200, due_date: "2026-03-14" });
  }, 20000);

  it("deletes a goal", async () => {
    const api = mockApi({
      ...base,
      "GET /learning/goals": () => ({ body: goals([goal]) }),
      "GET /learning/profile": () => ({ body: emptyProfile }),
      "GET /learning/revision-suggestions": () => ({ body: noSuggestions }),
      "GET /learning/sharing": () => ({ body: sharing([]) }),
      [`DELETE /learning/goals/${ID}`]: () => ({ status: 204, body: null }),
    });
    renderAt("/profile/learning");
    await userEvent.click(await screen.findByRole("button", { name: "Delete goal Exam week" }, T));
    await waitFor(() => expect(api.calls.some((c) => c.key === `DELETE /learning/goals/${ID}`)).toBe(true), T);
  }, 20000);
});
