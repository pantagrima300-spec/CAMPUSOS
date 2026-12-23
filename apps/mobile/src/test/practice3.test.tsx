import { fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import * as SecureStore from "expo-secure-store";
import { AuthProvider } from "../features/auth/AuthProvider";
import { RootNavigator } from "../navigation/RootNavigator";
import { mockApi, type Route } from "./mockApi";

const user = { id: "u1", email: "sam@example.com", display_name: "Sam" };
const session = { user, access_token: "acc", expires_in: 900, refresh_token: "ref-2" };
const profile = { user, workspace: { university: { id: "u", name: "Graphic Era University" }, department: null, programme: null, semester: 4, academic_year: "2025-26" } };
const SUB = "11111111-1111-4111-8111-111111111111";
const SID = "22222222-2222-4222-8222-222222222222";
const PID = "55555555-5555-4555-8555-555555555555";
const Q1 = "33333333-3333-4333-8333-333333333333";
const N1 = "66666666-6666-4666-8666-666666666661";
const subject = { id: SUB, name: "Data Structures", code: null, semester: 4, credits: null, colour: "#4f46e5", attendance_target: 75 };
const facets = { total: 3, subjects: [{ subject_id: SUB, name: "Data Structures", colour: "#4f46e5", total: 3, units: [] }], years: [], tags: [], needs_revision: 2 };
const sq = { id: Q1, position: 1, kind: "short", prompt: "Define deadlock", difficulty: 2, subject_name: "Data Structures", subject_colour: "#4f46e5", unit: null, source_kind: "own", source_year: null, source_label: null, tags: [], marks: null, estimated_minutes: null, hint_count: 0, options: [], bookmarked: false, result: null };
const view = (over: object = {}) => ({
  id: SID, status: "active", created_at: "2026-03-02T09:00:00Z", completed_at: null, filters: { count: 1 }, questions: [sq], summary: { total: 1, answered: 0, correct: 0, seconds: 0 },
  time_limit_seconds: null, deadline: null, server_time: "2026-03-02T09:00:00Z", expired: false, ...over,
});
const paper = { id: PID, subject_id: SUB, document_id: null, title: "End-sem 2021", exam_year: 2021, exam_label: null, questions: 1, confirmed: 0, created_at: "2026-03-02T09:00:00Z" };
const pq = (over: object = {}) => ({
  id: Q1, paper_id: PID, subject_id: SUB, position: 1, label: "Q1", prompt: "Explain Dijkstra's algorithm.", marks: 10, kind: "long", kind_method: "heuristic", status: "suggested",
  node_id: N1, node_title: "Shortest path", node_method: "title_match", node_confidence: 0.6, question_id: null, exam_year: 2021, ...over,
});
const base: Record<string, Route> = {
  "POST /auth/refresh": () => ({ body: session }),
  "GET /me": () => ({ body: profile }),
  "GET /health": () => ({ body: { status: "ok", version: "t" } }),
  "GET /academics/subjects": () => ({ body: { items: [subject] } }),
  "GET /practice/facets": () => ({ body: facets }),
  "GET /practice/sessions": () => ({ body: { items: [] } }),
  "GET /practice/collections": () => ({ body: { items: [] } }),
};

async function open(routes: Record<string, Route> = {}, screenButton?: string) {
  await SecureStore.setItemAsync("campusos.refresh_token", "ref-1");
  const api = mockApi({ ...base, ...routes });
  await render(
    <AuthProvider>
      <RootNavigator />
    </AuthProvider>,
  );
  await fireEvent.press(await screen.findByRole("button", { name: "Open PracticeLab" }));
  if (screenButton) await fireEvent.press(await screen.findByRole("button", { name: screenButton }));
  return api;
}

const suggestion = (over: object = {}) => ({
  items: [{ question_id: Q1, prompt: "Define deadlock", kind: "short", difficulty: 2, subject_name: "Data Structures", topics: ["Pointers"], score: 95,
    reasons: [{ code: "wrong_last", text: "You got this wrong the last time you answered it (1 day ago).", points: 40 }, { code: "confident_wrong", text: "You said you were very sure, so the idea behind it is worth re-checking.", points: 20 }] }],
  considered: 3, due_for_review: 2, statement: "A suggested order for your own questions. The scores are hand-set heuristics, not probabilities, and this is not a measure of what you know.", ...over,
});
const result = { selected_option_id: null, numeric_response: null, self_correct: false, is_correct: false, seconds: 3, confidence: 3, correct_option_id: null, numeric_answer: null, numeric_tolerance: null, model_answer: "A cycle of waiting", explanation: null };

describe("PracticeLab adaptive (mobile)", () => {
  it("shows why each question is suggested and starts a session from them", async () => {
    const api = await open({
      "GET /adaptive/next": () => ({ body: suggestion() }),
      "POST /adaptive/session": () => ({ status: 201, body: { session_id: SID, recommendations: suggestion() } }),
      [`GET /practice/sessions/${SID}`]: () => ({ body: view() }),
    });
    expect(await screen.findByText(/not a measure of what you know/)).toBeTruthy();
    expect(screen.getByText(/You got this wrong the last time/)).toBeTruthy();
    expect(screen.getByText(/very sure, so the idea behind it/)).toBeTruthy();
    expect(screen.getByText(/2 questions are due for review/)).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Practise these 1" }));
    await waitFor(() => expect(api.count("POST /adaptive/session")).toBe(1));
    expect(await screen.findByText("Define deadlock")).toBeTruthy();
  });

  it("says so when nothing stands out", async () => {
    await open({ "GET /adaptive/next": () => ({ body: suggestion({ items: [], due_for_review: 0 }) }) });
    expect(await screen.findByText(/Nothing stands out right now/)).toBeTruthy();
  });

  it("shows topic estimates with their range, or says there is too little evidence", async () => {
    await open({
      "GET /adaptive/topics": () => ({
        body: {
          statement: "Estimated from your own recent answers. It is not a measure of what you know and says nothing about an exam.", half_life_days: 30, min_evidence: 3,
          items: [
            { node_id: N1, title: "Pointers", attempts: 5, effective_n: 4.6, enough_evidence: true, estimate: 30, low: 10, high: 58, confident_errors: 2, guessed_right: 0, questions: 3, due_now: 1 },
            { node_id: "66666666-6666-4666-8666-666666666662", title: "Arrays", attempts: 1, effective_n: 1, enough_evidence: false, estimate: null, low: null, high: null, confident_errors: 0, guessed_right: 1, questions: 2, due_now: 0 },
          ],
        },
      }),
    });
    expect(await screen.findByText(/Roughly 30% right recently; the range is 10% to 58% from 5 answers/)).toBeTruthy();
    expect(screen.getByText(/Not enough answers yet for an estimate \(needs 3; you have 1\)/)).toBeTruthy();
    expect(screen.getByText(/2 wrong while very sure/)).toBeTruthy();
  });

  const sessionRoutes = () => {
    let answered = false;
    return {
      "POST /practice/sessions": () => ({ status: 201, body: view() }),
      [`GET /practice/sessions/${SID}`]: () => ({ body: answered ? view({ questions: [{ ...sq, result }], summary: { total: 1, answered: 1, correct: 0, seconds: 3 } }) : view() }),
      [`POST /practice/sessions/${SID}/questions/${Q1}/reveal`]: () => ({ body: { model_answer: "A cycle of waiting", explanation: null } }),
      [`POST /practice/sessions/${SID}/answers`]: () => {
        answered = true;
        return { status: 201, body: result };
      },
    };
  };

  it("sends the confidence rating with the answer and reflects it in the feedback", async () => {
    const api = await open(sessionRoutes());
    await fireEvent.press(await screen.findByRole("button", { name: "Start practising" }));
    await fireEvent.press(await screen.findByRole("radio", { name: "Very sure" }));
    await fireEvent.press(screen.getByRole("button", { name: "Show model answer" }));
    await fireEvent.press(await screen.findByRole("button", { name: "I got it wrong" }));
    await waitFor(() => expect(api.count(`POST /practice/sessions/${SID}/answers`)).toBe(1));
    expect(api.body(`POST /practice/sessions/${SID}/answers`)).toMatchObject({ question_id: Q1, self_correct: false, confidence: 3 });
    expect(await screen.findByText(/worth re-checking/)).toBeTruthy();
  });

  it("leaves confidence out when the student does not rate", async () => {
    const api = await open(sessionRoutes());
    await fireEvent.press(await screen.findByRole("button", { name: "Start practising" }));
    await fireEvent.press(await screen.findByRole("button", { name: "Show model answer" }));
    await fireEvent.press(await screen.findByRole("button", { name: "I got it right" }));
    await waitFor(() => expect(api.count(`POST /practice/sessions/${SID}/answers`)).toBe(1));
    expect(api.body(`POST /practice/sessions/${SID}/answers`)).not.toHaveProperty("confidence");
  });

  it("shows the evaluation with sample sizes and what is not measured", async () => {
    await open({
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
    }, "Evaluation");
    expect(await screen.findByText(/Guessing: 2 of 6 right \(33%, range 10% to 70%\)/)).toBeTruthy();
    expect(screen.getByText(/Fairly sure: no answers/)).toBeTruthy();
    expect(screen.getByText(/12 answers scored/)).toBeTruthy();
    expect(screen.getByText(/Too few answers to judge/)).toBeTruthy();
    expect(screen.getByText(/2 started from suggestions/)).toBeTruthy();
    expect(screen.getByText(/not proof the suggestions caused/)).toBeTruthy();
    expect(screen.getByText(/needs a controlled comparison/)).toBeTruthy();
  });

  it("explains an empty evaluation", async () => {
    await open({
      "GET /adaptive/evaluation": () => ({
        body: {
          calibration: [], calibration_note: "", forecast: { n: 0, brier: null, baseline_brier: null, verdict: "" },
          reviews: { repeats: 0, before_due_n: 0, before_due_accuracy: null, at_or_after_due_n: 0, at_or_after_due_accuracy: null, note: "" },
          coverage: { questions: 0, attempted: 0, linked_to_topic: 0, topics: 0, topics_with_evidence: 0, attempts_with_confidence: 0, attempts: 0 },
          trend: { first_half_n: 0, first_half_accuracy: null, second_half_n: 0, second_half_accuracy: null },
          engagement: { sessions: 0, adaptive_sessions: 0, active_days: 0 }, not_measured: [], statement: "s",
        },
      }),
    }, "Evaluation");
    expect(await screen.findByText(/nothing to evaluate/)).toBeTruthy();
  });
});
