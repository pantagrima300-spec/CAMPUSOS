import { fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import * as SecureStore from "expo-secure-store";
import { AuthProvider } from "../features/auth/AuthProvider";
import { RootNavigator } from "../navigation/RootNavigator";
import { mockApi, type Route } from "./mockApi";

const user = { id: "u1", email: "sam@example.com", display_name: "Sam" };
const session = { user, access_token: "acc", expires_in: 900, refresh_token: "ref-2" };
const profile = { user, workspace: { university: { id: "u", name: "Graphic Era University" }, department: null, programme: null, semester: 4, academic_year: "2025-26" } };
const SUB = "11111111-1111-4111-8111-111111111111";
const SESS = "33333333-3333-4333-8333-333333333333";

const skill = (over: object) => ({
  topic_id: "", name: "Trees", kind: "unit", questions: 10, attempts: 10, correct: 3, accuracy: 0.3, low: 0.11, high: 0.6, level: "weak", trend: "unknown",
  recent_accuracy: null, prior_accuracy: null, last_practiced: "2026-03-09T10:00:00Z", days_since: 1, review_due: false, median_seconds: 12, ...over,
});
const action = { type: "practice", subject_id: SUB, unit: "Trees", topic_id: "", problem_id: "" };
const overview = {
  generated_at: "2026-03-10T12:00:00Z",
  totals: { questions: 16, attempts: 12, correct: 4, accuracy: 0.333 },
  subjects: [{
    id: SUB, name: "Data Structures", colour: "#4f46e5", questions: 16, attempts: 12, correct: 4, accuracy: 0.333, level: "weak",
    skills: [skill({}), skill({ name: "Sorting", questions: 6, attempts: 2, correct: 1, accuracy: 0.5, low: 0.09, high: 0.91, level: "not_enough_data" })],
    topics: { total: 0, not_started: 0, in_progress: 0, done: 0 }, next_exam: { id: "e", title: "Midterm", kind: "midterm", starts_at: "2026-03-14T09:00:00Z", days_left: 4, percent: null },
  }],
  exams: [], past_exams: [],
  coding: { problems: 1, solved: 0, submissions: 3, accepted: 0, failures: { wrong_answer: 3 }, top_failure: "wrong_answer" },
  study: { done: 0, skipped: 0, missed: 0, consistency: null },
  recommendations: [{ id: "weak:a", kind: "weak_skill", score: 150, title: "Practise Trees (Data Structures)", reason: "You got 3 of 10 attempts right (30%); Midterm is in 4 days.", action }],
  notes: ["All figures come from questions and results you entered yourself."],
};
const path = { subject_id: SUB, subject: "Data Structures", next_exam: null, total_minutes: 20, note: "Minutes are suggestions.", steps: [{ kind: "practise", title: "Practise: Trees", reason: "Weak so far: 30% over 10 attempts.", minutes: 20, action }] };
const sessionView = { id: SESS, status: "active", created_at: "2026-03-10T12:00:00Z", completed_at: null, filters: {}, questions: [], summary: { total: 0, answered: 0, correct: 0, seconds: 0 } };

const base: Record<string, Route> = {
  "POST /auth/refresh": () => ({ body: session }),
  "GET /me": () => ({ body: profile }),
  "GET /health": () => ({ body: { status: "ok", version: "t" } }),
  "GET /insights/overview": () => ({ body: overview }),
  "GET /insights/path": () => ({ body: path }),
  "GET /insights/status": () => ({ body: { ai: false, consent: false, daily_limit: 10, daily_remaining: 10, model: "" } }),
};

async function open(routes: Record<string, Route> = {}) {
  await SecureStore.setItemAsync("campusos.refresh_token", "ref-1");
  const api = mockApi({ ...base, ...routes });
  await render(
    <AuthProvider>
      <RootNavigator />
    </AuthProvider>,
  );
  await fireEvent.press(await screen.findByRole("button", { name: "Open Insights" }));
  return api;
}

describe("Insights", () => {
  it("shows levels with sample sizes, and the reason behind each recommendation", async () => {
    await open();
    expect(await screen.findByText("You got 3 of 10 attempts right (30%); Midterm is in 4 days.")).toBeTruthy();
    expect(screen.getByText(/3 of 10 right \(30%\), likely 11–60%/)).toBeTruthy();
    expect(screen.getByText(/1 of 2 right \(50%\)\. Too few to grade: 5 needed/)).toBeTruthy();
    expect(await screen.findByText("Weak so far: 30% over 10 attempts. About 20 min (suggested).")).toBeTruthy();
    expect(await screen.findByText("No AI provider is configured on this server. Everything above works without it.")).toBeTruthy();
  });

  it("starts a targeted practice session from a recommendation", async () => {
    const api = await open({
      "POST /practice/sessions": () => ({ status: 201, body: sessionView }),
      [`GET /practice/sessions/${SESS}`]: () => ({ body: sessionView }),
    });
    await fireEvent.press((await screen.findAllByRole("button", { name: "Start practice: Practise Trees (Data Structures)" }))[0]!);
    await waitFor(() => expect(api.count("POST /practice/sessions")).toBe(1));
    expect(api.body("POST /practice/sessions")).toMatchObject({ subject_id: SUB, unit: "Trees", count: 10, order: "needs_work" });
  });

  it("guides an empty student to add questions instead of showing numbers", async () => {
    await open({
      "GET /insights/overview": () => ({ body: { ...overview, totals: { questions: 0, attempts: 0, correct: 0, accuracy: null }, subjects: [], notes: ["Your question bank is empty, so there is nothing to analyse yet."], recommendations: [{ id: "empty:bank", kind: "empty_bank", score: 100, title: "Add your first practice questions", reason: "Your question bank is empty, so there is no practice data to learn from.", action: { ...action, type: "question_bank", subject_id: "", unit: "" } }] } }),
    });
    expect(await screen.findByText("Add your first practice questions")).toBeTruthy();
    expect(screen.getByText(/accuracy n\/a/)).toBeTruthy();
    expect(screen.queryByText("Strengths and weaknesses")).toBeNull();
  });

  it("only offers the AI explanation once the student has agreed", async () => {
    const api = await open({
      "GET /insights/status": () => ({ body: { ai: true, consent: false, daily_limit: 10, daily_remaining: 10, model: "m" } }),
    });
    expect(await screen.findByText(/Agree to share data with the AI provider in the AI Study Assistant first/)).toBeTruthy();
    expect((await screen.findByRole("button", { name: "Explain my progress" })).props.accessibilityState?.disabled).toBe(true);
    expect(api.count("POST /insights/explain")).toBe(0);
  });
});
