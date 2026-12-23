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
const Q1 = "33333333-3333-4333-8333-333333333333";
const Q2 = "44444444-4444-4444-8444-444444444444";
const O1 = "66666666-6666-4666-8666-666666666661";
const O2 = "66666666-6666-4666-8666-666666666662";

const facets = { total: 2, subjects: [{ subject_id: SUB, name: "Data Structures", colour: "#4f46e5", total: 2, units: [] }], years: [], tags: [], needs_revision: 0 };
const sq = (id: string, kind: string, prompt: string, over: object = {}) => ({
  id, position: 1, kind, prompt, difficulty: 2, subject_name: "Data Structures", subject_colour: "#4f46e5", unit: null, source_kind: "own", source_year: null, source_label: null,
  tags: [], marks: null, estimated_minutes: null, hint_count: 0, options: [], bookmarked: false, result: null, ...over,
});
const result = (over: object) => ({ selected_option_id: null, numeric_response: null, self_correct: null, is_correct: true, seconds: 3, correct_option_id: null, numeric_answer: null, numeric_tolerance: null, model_answer: null, explanation: null, ...over });

const base: Record<string, Route> = {
  "POST /auth/refresh": () => ({ body: session }),
  "GET /me": () => ({ body: profile }),
  "GET /health": () => ({ body: { status: "ok", version: "t" } }),
  "GET /practice/facets": () => ({ body: facets }),
  "GET /practice/sessions": () => ({ body: { items: [] } }),
};

async function open(routes: Record<string, Route> = {}) {
  await SecureStore.setItemAsync("campusos.refresh_token", "ref-1");
  const api = mockApi({ ...base, ...routes });
  await render(
    <AuthProvider>
      <RootNavigator />
    </AuthProvider>,
  );
  await fireEvent.press(await screen.findByRole("button", { name: "Open PracticeLab" }));
  return api;
}

describe("PracticeLab", () => {
  it("explains an empty bank instead of offering a session", async () => {
    await open({ "GET /practice/facets": () => ({ body: { total: 0, subjects: [], years: [], tags: [], needs_revision: 0 } }) });
    expect(await screen.findByText(/question bank is empty/i)).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Start practising" })).toBeNull();
  });

  it("shows why a session could not start", async () => {
    await open({ "POST /practice/sessions": () => ({ status: 422, body: { error: { code: "validation_failed", message: "invalid", fields: { filters: "no questions match these filters; add questions or loosen the filters" } } } }) });
    await fireEvent.press(await screen.findByRole("button", { name: "Start practising" }));
    expect(await screen.findByText(/no questions match/i)).toBeTruthy();
  });

  it("runs a session: server-graded MCQ, self-assessed short answer, then a summary", async () => {
    let answered: Record<string, object> = {};
    let completed = false;
    const view = () => {
      const done = Object.values(answered) as { is_correct: boolean }[];
      return {
        id: SID, status: completed ? "completed" : "active", created_at: "2026-03-02T09:00:00Z", completed_at: completed ? "2026-03-02T09:10:00Z" : null, filters: { count: 2 },
        questions: [
          sq(Q1, "mcq", "Which is FIFO?", { options: [{ id: O1, body: "Queue" }, { id: O2, body: "Stack" }], result: answered[Q1] ?? null }),
          sq(Q2, "short", "Define deadlock", { result: answered[Q2] ?? null }),
        ],
        summary: { total: 2, answered: done.length, correct: done.filter((d) => d.is_correct).length, seconds: 6 },
        time_limit_seconds: null, deadline: null, server_time: "2026-03-02T09:00:00Z", expired: false,
      };
    };
    const api = await open({
      "POST /practice/sessions": () => ({ status: 201, body: view() }),
      [`GET /practice/sessions/${SID}`]: () => ({ body: view() }),
      [`POST /practice/sessions/${SID}/answers`]: ({ body }) => {
        const b = body as { question_id: string };
        const r = b.question_id === Q1 ? result({ selected_option_id: O2, is_correct: false, correct_option_id: O1, explanation: "A queue serves the oldest first." }) : result({ self_correct: true, model_answer: "Circular wait" });
        answered = { ...answered, [b.question_id]: r };
        return { status: 201, body: r };
      },
      [`POST /practice/sessions/${SID}/questions/${Q2}/reveal`]: () => ({ body: { model_answer: "Circular wait", explanation: null } }),
      [`POST /practice/sessions/${SID}/complete`]: () => {
        completed = true;
        return { body: view() };
      },
    });

    await fireEvent.press(await screen.findByRole("button", { name: "Start practising" }));
    expect(await screen.findByText("Question 1 of 2")).toBeTruthy();
    await fireEvent.press(screen.getByRole("radio", { name: "Stack" }));
    await fireEvent.press(screen.getByRole("button", { name: "Check answer" }));
    expect(await screen.findByText("Not quite")).toBeTruthy();
    expect(screen.getByText("Correct answer: Queue")).toBeTruthy();
    expect(api.calls.find((c) => c.key.endsWith("/answers"))!.body).toMatchObject({ question_id: Q1, selected_option_id: O2 });
    await fireEvent.press(screen.getByRole("button", { name: "Next question" }));

    expect(await screen.findByText("Question 2 of 2")).toBeTruthy();
    expect(screen.queryByText(/Model answer/)).toBeNull(); // hidden until asked for
    await fireEvent.press(screen.getByRole("button", { name: "Show model answer" }));
    expect(await screen.findByText("Model answer: Circular wait")).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "I got it right" }));
    await fireEvent.press(await screen.findByRole("button", { name: "See summary" }));

    expect(await screen.findByText(/You got 1 of 2 answered right \(50%\)/)).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Finish session" }));
    await waitFor(() => expect(screen.getByText("Session complete")).toBeTruthy());
    expect(api.count(`POST /practice/sessions/${SID}/complete`)).toBe(1);
  });

  it("validates a new question on the device before sending it", async () => {
    const api = await open({
      "GET /academics/subjects": () => ({ body: { items: [{ id: SUB, name: "Data Structures", code: null, semester: 4, credits: null, colour: "#4f46e5", attendance_target: 75 }] } }),
      "GET /practice/questions": () => ({ body: { items: [], total: 0 } }),
      "POST /practice/questions": () => ({ status: 201, body: {} }),
    });
    await fireEvent.press(await screen.findByRole("button", { name: "Question bank" }));
    await fireEvent.press(await screen.findByRole("button", { name: "Add question" }));
    expect(await screen.findByText("Enter the question")).toBeTruthy();
    expect(api.count("POST /practice/questions")).toBe(0);
  });
  it("shows marks and reveals hints one at a time for a long-answer question", async () => {
    const LQ = "77777777-7777-4777-8777-777777777777";
    const view = {
      id: SID, status: "active", created_at: "2026-03-02T09:00:00Z", completed_at: null, filters: { count: 1 },
      questions: [sq(LQ, "long", "Explain paging.", { marks: 10, estimated_minutes: 15, hint_count: 2 })],
      summary: { total: 1, answered: 0, correct: 0, seconds: 0 },
      time_limit_seconds: null, deadline: null, server_time: "2026-03-02T09:00:00Z", expired: false,
    };
    await open({
      "POST /practice/sessions": () => ({ status: 201, body: view }),
      [`GET /practice/sessions/${SID}`]: () => ({ body: view }),
      [`GET /practice/sessions/${SID}/questions/${LQ}/hints/1`]: () => ({ body: { n: 1, of: 2, hint: "Think about fragmentation" } }),
      [`GET /practice/sessions/${SID}/questions/${LQ}/hints/2`]: () => ({ body: { n: 2, of: 2, hint: "Compare tables" } }),
    });
    await fireEvent.press(await screen.findByRole("button", { name: "Start practising" }));
    expect(await screen.findByText(/10 marks/)).toBeTruthy();
    expect(screen.queryByText(/Think about fragmentation/)).toBeNull();
    await fireEvent.press(await screen.findByRole("button", { name: /Show a hint/ }));
    expect(await screen.findByText(/Think about fragmentation/)).toBeTruthy();
    await fireEvent.press(await screen.findByRole("button", { name: /Show another hint/ }));
    expect(await screen.findByText(/Compare tables/)).toBeTruthy();
    expect(screen.queryByRole("button", { name: /hint/i })).toBeNull();
    expect(await screen.findByRole("button", { name: "Show model answer" })).toBeTruthy();
  });
});
