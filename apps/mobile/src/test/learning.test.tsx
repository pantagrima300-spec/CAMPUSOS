import { fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import * as SecureStore from "expo-secure-store";
import { AuthProvider } from "../features/auth/AuthProvider";
import { RootNavigator } from "../navigation/RootNavigator";
import { mockApi, type Route } from "./mockApi";

const user = { id: "u1", email: "sam@example.com", display_name: "Sam" };
const session = { user, access_token: "acc", expires_in: 900, refresh_token: "ref-2" };
const profile = { user, workspace: { university: { id: "u", name: "Graphic Era University" }, department: null, programme: null, semester: 4, academic_year: "2025-26" } };
const ID = "55555555-5555-4555-8555-555555555555";
const NODE = "66666666-6666-4666-8666-666666666666";
const ROOM = "77777777-7777-4777-8777-777777777777";
const metrics = [
  { key: "mastery.estimate", definition: "Recency-weighted Beta mean.", source: "question_attempts", min_evidence: "3 effective answers" },
  { key: "revision.suggestions", definition: "Weak or due topics with no planned session.", source: "estimates", min_evidence: "3 answers" },
];
const prof = {
  window_days: 90, generated_at: "2026-03-01T00:00:00Z",
  subjects: [{ subject_id: ID, name: "Programming in C", topics_total: 4, topics_done: 1, topics_in_progress: 1, topics_not_started: 2, planner_done_percent: 25, practice_answers: 12, practice_accuracy_percent: 75, accuracy_low: 53, accuracy_high: 89 }],
  mastery: [{ node_id: NODE, title: "Pointers", attempts: 6, enough_evidence: true, estimate: 13, low: 0, high: 34, confident_errors: 1, guessed_right: 0, due_now: 0 }],
  consistency: { weeks: null, active_days: 0, longest_gap_days: null, sufficient: false, note: "Practise on at least 3 different days to see a pattern." },
  workload: { weeks: null, finished_sessions: 0, completion_percent: null, note: "Needs 5 finished sessions." },
  revision: { topics_with_due_questions: 0, stale_in_progress_topics: 0 },
  mistakes: { wrong_answers: 6, categories: null, repeated_questions: null, note: "Too few wrong answers to show a pattern." },
  metrics, statement: "This is your own recent activity, not a prediction.",
};
const revision = {
  items: [{ topic_id: ID, topic: "Pointers", subject: "Programming in C", node_id: NODE, node_title: "Pointers", reason: "weak", text: "Your recent answers on this topic: 13% (range 0% to 34%, from 6 answers).", attempts: 6, estimate: 13, low: 0, high: 34, due_now: 0 }],
  considered: 2, not_linked: 1, already_planned: 0, statement: "These are suggestions, not predictions and not automatic changes.",
};
const sharing = {
  metrics: [{ key: "weekly_active_days", label: "Active days this week", description: "How many days you practised." }],
  rooms: [{ room_id: ROOM, title: "Exam group", metrics: [] }],
  statement: "Nothing is shared unless you turn it on.",
};
const KINDS = [
  { key: "topics_done", label: "Topics done in a subject", unit: "topics", definition: "Topics you set to done.", needs_subject: true },
  { key: "practice_days", label: "Days with practice", unit: "days", definition: "Days with at least one answer.", needs_subject: false },
  { key: "study_minutes", label: "Study minutes done", unit: "minutes", definition: "Minutes of sessions you marked done.", needs_subject: false },
];
const goal = { id: ID, kind: "study_minutes", subject_id: null, title: "Exam week", target: 300, start_date: "2026-03-01", due_date: "2026-03-14", progress: 120, percent: 40, remaining: 180, days_left: 5, status: "active" };
const goals = (items: unknown[]) => ({ items, kinds: KINDS, limit: 20, statement: "Goals are private to you. Progress is counted, not typed in." });
let goalItems: unknown[] = [];
const base: Record<string, Route> = {
  "GET /learning/goals": () => ({ body: goals(goalItems) }),
  "GET /academics/subjects": () => ({ body: { items: [] } }),
  "POST /auth/refresh": () => ({ body: session }),
  "GET /me": () => ({ body: profile }),
  "GET /health": () => ({ body: { status: "ok", version: "t" } }),
  "GET /learning/profile": () => ({ body: prof }),
  "GET /learning/revision-suggestions": () => ({ body: revision }),
  "GET /learning/sharing": () => ({ body: sharing }),
  [`PUT /learning/sharing/${ROOM}`]: () => ({ status: 204 }),
};

beforeEach(() => {
  goalItems = [];
});

async function open(extra: Record<string, Route> = {}) {
  await SecureStore.setItemAsync("campusos.refresh_token", "ref-1");
  const api = mockApi({ ...base, ...extra });
  await render(
    <AuthProvider>
      <RootNavigator />
    </AuthProvider>,
  );
  await fireEvent.press(await screen.findByRole("button", { name: "Open Learning profile" }));
  return api;
}

describe("Learning profile (mobile)", () => {
  it("shows planner progress and practice accuracy separately, estimates with a range, and a suggestion with its evidence", async () => {
    await open();
    expect(await screen.findByText(/25% of 4 topics marked done/)).toBeTruthy();
    expect(screen.getByText(/75% correct \(range 53%–89%, 12 answers\)/)).toBeTruthy();
    expect(screen.getByText(/Pointers: 13% \(range 0%–34%\)/)).toBeTruthy();
    expect(await screen.findByText(/from 6 answers/)).toBeTruthy();
    expect(screen.getByText(/1 more are not linked to a planner topic/)).toBeTruthy();
    expect(screen.getByText("Needs 5 finished sessions.")).toBeTruthy();
  });

  it("reveals how a figure is calculated on request", async () => {
    await open();
    await screen.findByText(/Pointers: 13%/);
    await screen.findByText(/from 6 answers/); // suggestions have loaded, so link 0 is theirs and link 1 is the estimates
    expect(screen.queryByText(/Recency-weighted Beta mean/)).toBeNull();
    await fireEvent.press(screen.getAllByText("How this is calculated")[1]!);
    expect(await screen.findByText(/Recency-weighted Beta mean/)).toBeTruthy();
  });

  it("is private by default and sends exactly the chosen metric when turned on", async () => {
    const api = await open();
    await fireEvent.press(await screen.findByRole("button", { name: "Active days this week: private" }));
    await waitFor(() => expect(api.count(`PUT /learning/sharing/${ROOM}`)).toBe(1));
    expect(api.body(`PUT /learning/sharing/${ROOM}`)).toEqual({ metrics: ["weekly_active_days"] });
  });

  it("shows a goal's computed progress and no verdict about the future", async () => {
    goalItems = [goal];
    await open();
    expect(await screen.findByText(/120 of 300 minutes · In progress · 180 to go, 5 day\(s\) left/)).toBeTruthy();
    expect(screen.getByRole("progressbar", { name: "Exam week progress" })).toBeTruthy();
    expect(screen.queryByText(/on track|likely to|will reach/i)).toBeNull();
  });

  it("creates a goal with exactly the entered values and shows the server's field error", async () => {
    let attempt = 0;
    const api = await open({
      "POST /learning/goals": () => {
        attempt += 1;
        return attempt === 1
          ? { status: 422, body: { error: { code: "validation_failed", message: "invalid", fields: { due_date: "must be today or later" } } } }
          : { status: 201, body: { ...goal, title: "", target: 200 } };
      },
    });
    await fireEvent.changeText(await screen.findByLabelText(/^Target/), "200");
    await fireEvent.changeText(screen.getByLabelText("Due date (YYYY-MM-DD)"), "2026-03-01");
    await fireEvent.press(screen.getByRole("button", { name: "Add goal" }));
    expect(await screen.findByText("Must be today or later")).toBeTruthy();
    await fireEvent.changeText(screen.getByLabelText("Due date (YYYY-MM-DD)"), "2026-03-14");
    await fireEvent.press(screen.getByRole("button", { name: "Add goal" }));
    await waitFor(() => expect(api.count("POST /learning/goals")).toBe(2));
    expect(api.calls.filter((c) => c.key === "POST /learning/goals")[1]?.body).toEqual({ kind: "study_minutes", target: 200, due_date: "2026-03-14" });
  });

  it("deletes a goal", async () => {
    goalItems = [goal];
    const api = await open({ [`DELETE /learning/goals/${ID}`]: () => ({ status: 204 }) });
    await fireEvent.press(await screen.findByRole("link", { name: "Delete goal Exam week" }));
    await waitFor(() => expect(api.count(`DELETE /learning/goals/${ID}`)).toBe(1));
  });
});
