import { fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import * as SecureStore from "expo-secure-store";
import { AuthProvider } from "../features/auth/AuthProvider";
import { RootNavigator } from "../navigation/RootNavigator";
import { mockApi, type Route } from "./mockApi";

const user = { id: "u1", email: "sam@example.com", display_name: "Sam" };
const session = { user, access_token: "acc", expires_in: 900, refresh_token: "ref-2" };
const profile = { user, workspace: { university: { id: "u", name: "Graphic Era University" }, department: null, programme: null, semester: 4, academic_year: "2025-26" } };
const ID = "55555555-5555-4555-8555-555555555555";
const SID = "66666666-6666-4666-8666-666666666666";
const diagnosis = { primary: "calculation_error", label: "possible", hypotheses: [{ category: "calculation_error", label: "possible", evidence: ["Your answer is the negative of the correct one."] }], explanation: "Check the sign.", limits: "A guess from rules, not a verdict.", engine_version: "1.0" };
const attempt = { attempt_id: ID, question_id: ID, prompt: "Address offset of a[3]?", subject: "C", kind: "numerical", answered_at: "2026-03-01T10:00:00Z", is_correct: false, topics: [], diagnosis, feedback: null };
const sub = { submission_id: SID, problem_id: null, problem_title: "Two Sum", language: "python", verdict: "wrong_answer", passed: 1, total: 3, submitted_at: "2026-03-01T10:00:00Z", diagnosis: { primary: "logic_error", label: "possible", hypotheses: [{ category: "logic_error", label: "possible", evidence: ["Some tests pass."] }], limits: "Guess.", engine_version: "1.0" }, feedback: null };
let lastUrl = "";
const base: Record<string, Route> = {
  "POST /auth/refresh": () => ({ body: session }),
  "GET /me": () => ({ body: profile }),
  "GET /health": () => ({ body: { status: "ok", version: "t" } }),
  "GET /diagnosis/recent": () => ({ body: { items: [attempt], engine_version: "1.0", limits: "Hypotheses only." } }),
  "GET /diagnosis/patterns": () => ({ body: { window_days: 90, wrong_answers: 1, min_observations: 3, categories: null, repeated_questions: null, note: "Too few wrong answers to show a pattern." } }),
  "GET /diagnosis/followup": () => ({ body: { missed_at_least_a_week_ago: 4, answered_again_later: 2, right_next_time: 1, enough_data: false, by_cause: null, note: "Not enough follow-ups yet." } }),
  [`GET /diagnosis/attempts/${ID}`]: () => ({ body: { attempt, notes: [{ document_id: ID, title: "Array notes", topic: "Arrays" }], practice: null } }),
  [`PUT /diagnosis/attempts/${ID}/feedback`]: () => ({ status: 204 }),
  "GET /diagnosis/coding/recent": () => ({ body: { items: [sub], engine_version: "1.0", limits: "Coding limits." } }),
  "GET /diagnosis/coding/patterns": () => ({ body: { window_days: 90, failed_submissions: 1, min_observations: 3, categories: null, problems_failed_repeatedly: null, note: "Coding note." } }),
  [`GET /diagnosis/coding/${SID}`]: () => {
    const n = Number(new URL(lastUrl).searchParams.get("hint") ?? 0);
    return { body: n === 0 ? { submission: sub } : { submission: sub, hint: { level: n, title: `Level ${n}`, text: `hint text ${n}`, has_next: n < 2 } } };
  },
};

async function open() {
  await SecureStore.setItemAsync("campusos.refresh_token", "ref-1");
  const api = mockApi(base);
  const inner = global.fetch;
  global.fetch = (async (i: RequestInfo | URL, init?: RequestInit) => {
    lastUrl = String(i);
    return inner(i, init);
  }) as typeof fetch;
  await render(
    <AuthProvider>
      <RootNavigator />
    </AuthProvider>,
  );
  await fireEvent.press(await screen.findByRole("button", { name: "Open Mistake Review" }));
  return api;
}

describe("Mistake Review (mobile)", () => {
  it("shows hedged diagnoses, patterns and the follow-up caveat", async () => {
    await open();
    expect(await screen.findByText("Possible: Calculation slip")).toBeTruthy();
    expect(screen.getByText("Hypotheses only.")).toBeTruthy();
    expect(await screen.findByText("Not enough follow-ups yet.")).toBeTruthy();
    expect(screen.queryByText(/right next time/)).toBeNull();
  });

  it("opens a detail with notes and records feedback", async () => {
    const api = await open();
    await fireEvent.press(await screen.findByRole("button", { name: "Address offset of a[3]?" }));
    expect(await screen.findByText("Check the sign.")).toBeTruthy();
    expect(screen.getByText(/Array notes/)).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Agree" }));
    await waitFor(() => expect(api.count(`PUT /diagnosis/attempts/${ID}/feedback`)).toBe(1));
    expect(api.body(`PUT /diagnosis/attempts/${ID}/feedback`)).toEqual({ verdict: "agree" });
    await fireEvent.press(screen.getByRole("radio", { name: "Careless slip" }));
    await fireEvent.press(screen.getByRole("button", { name: "Disagree" }));
    await waitFor(() => expect(api.count(`PUT /diagnosis/attempts/${ID}/feedback`)).toBe(2));
  });

  it("reveals coding hints one level at a time", async () => {
    await open();
    await fireEvent.press(await screen.findByRole("button", { name: "Coding mistakes" }));
    await fireEvent.press(await screen.findByRole("button", { name: "Two Sum" }));
    await fireEvent.press(await screen.findByRole("button", { name: "Show a hint" }));
    expect(await screen.findByText("hint text 1")).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Show the next hint" }));
    expect(await screen.findByText("hint text 2")).toBeTruthy();
    expect(screen.getByText("hint text 1")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Show the next hint" })).toBeNull();
  });
});
