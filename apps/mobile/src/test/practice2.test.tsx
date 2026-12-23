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

describe("PracticeLab evolution (mobile)", () => {
  it("starts a timed revision session", async () => {
    const api = await open({ "POST /practice/sessions": () => ({ status: 201, body: view() }), [`GET /practice/sessions/${SID}`]: () => ({ body: view() }) });
    await fireEvent.press(await screen.findByRole("checkbox", { name: /Only questions I last got wrong \(2\)/ }));
    await fireEvent.changeText(screen.getByLabelText("Time limit in minutes (0 = none)"), "15");
    await fireEvent.press(screen.getByRole("button", { name: "Start practising" }));
    await waitFor(() => expect(api.count("POST /practice/sessions")).toBe(1));
    expect(api.body("POST /practice/sessions")).toMatchObject({ needs_revision: true, time_limit_minutes: 15 });
  });

  it("counts down from the server's clock", async () => {
    await open({
      "POST /practice/sessions": () => ({ status: 201, body: view({ time_limit_seconds: 90, deadline: "2026-03-02T09:01:30Z" }) }),
      [`GET /practice/sessions/${SID}`]: () => ({ body: view({ time_limit_seconds: 90, deadline: "2026-03-02T09:01:30Z" }) }),
    });
    await fireEvent.press(await screen.findByRole("button", { name: "Start practising" }));
    const timer = await screen.findByRole("timer");
    expect(String(timer.props.accessibilityLabel)).toMatch(/Time left 1:(30|29)/);
  });

  it("stops accepting answers once the time is up", async () => {
    await open({
      "POST /practice/sessions": () => ({ status: 201, body: view({ expired: true, time_limit_seconds: 60, deadline: "2026-03-02T09:01:00Z", server_time: "2026-03-02T09:30:00Z" }) }),
      [`GET /practice/sessions/${SID}`]: () => ({ body: view({ expired: true, time_limit_seconds: 60, deadline: "2026-03-02T09:01:00Z", server_time: "2026-03-02T09:30:00Z" }) }),
    });
    await fireEvent.press(await screen.findByRole("button", { name: "Start practising" }));
    expect(await screen.findByText(/Time is up\. Answers can no longer be saved/)).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Show model answer" })).toBeNull();
  });

  it("shows progress with its caveat and starts a revision session", async () => {
    const api = await open({
      "GET /practice/progress": () => ({
        body: {
          overall: { attempts: 5, correct: 3, accuracy: 60, questions_attempted: 4, currently_right: 3, needs_revision: 1, avg_seconds: 12, timed_attempts: 5, active_days: 1 },
          daily: [{ date: "2026-03-02", attempts: 5, correct: 3 }],
          subjects: [{ subject_id: SUB, name: "Data Structures", colour: "#4f46e5", bank: 4, attempted: 4, attempts: 5, correct: 3, accuracy: 60, needs_revision: 1 }],
          kinds: [{ kind: "short", attempts: 5, correct: 3, accuracy: 60 }],
          weak_units: [{ subject_id: SUB, subject_name: "Data Structures", unit: "Unit 1", attempts: 4, correct: 2, accuracy: 50 }],
          window_days: 30, statement: "Estimated from your own practice answers. This is not a measure of verified knowledge.",
        },
      }),
      "POST /practice/sessions": () => ({ status: 201, body: view() }),
      [`GET /practice/sessions/${SID}`]: () => ({ body: view() }),
    }, "My progress");
    expect(await screen.findByText(/not a measure of verified knowledge/)).toBeTruthy();
    expect(screen.getByText(/Right across all answers: 60%/)).toBeTruthy();
    expect(screen.getByText(/Unit 1: 50% right over 4 answers/)).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Practise what I got wrong" }));
    await waitFor(() => expect(api.count("POST /practice/sessions")).toBe(1));
    expect(api.body("POST /practice/sessions")).toMatchObject({ needs_revision: true, time_limit_minutes: 0 });
  });

  it("creates a collection after validating the name", async () => {
    let items: object[] = [];
    const api = await open({
      "GET /practice/collections": () => ({ body: { items } }),
      "POST /practice/collections": () => {
        items = [{ id: "77777777-7777-4777-8777-777777777777", name: "Exam week", description: null, questions: 2, created_at: "2026-03-02T09:00:00Z" }];
        return { status: 201, body: { items } };
      },
    }, "Collections");
    await fireEvent.press(await screen.findByRole("button", { name: "Create collection" }));
    expect(await screen.findByText("Enter a name")).toBeTruthy();
    expect(api.count("POST /practice/collections")).toBe(0);
    await fireEvent.changeText(screen.getByLabelText("Name"), "Exam week");
    await fireEvent.press(screen.getByRole("button", { name: "Create collection" }));
    await waitFor(() => expect(api.count("POST /practice/collections")).toBe(1));
    expect(await screen.findByText(/Exam week · 2 questions/)).toBeTruthy();
  });

  it("adds a past paper, then confirms a question for review", async () => {
    let status = "suggested";
    const api = await open({
      "GET /pyq/papers": () => ({ body: { items: [] } }),
      "POST /pyq/papers": () => ({ status: 201, body: { paper, questions: [pq()] } }),
      [`GET /pyq/papers/${PID}`]: () => ({ body: { paper, questions: [pq({ status })] } }),
      "GET /knowledge/graph": () => ({ body: { nodes: [], edges: [], external: [], links: {} } }),
      [`PUT /pyq/questions/${Q1}`]: ({ body }) => {
        status = (body as { status: string }).status;
        return { body: pq({ status }) };
      },
    }, "Past papers");
    await fireEvent.press(await screen.findByRole("radio", { name: "Data Structures" }));
    await fireEvent.press(await screen.findByRole("button", { name: "Add a paper" }));
    await fireEvent.press(await screen.findByRole("button", { name: "Find questions" }));
    expect(await screen.findByText("Enter a title")).toBeTruthy();
    expect(api.count("POST /pyq/papers")).toBe(0);
    await fireEvent.changeText(screen.getByLabelText("Paper title"), "End-sem 2021");
    await fireEvent.changeText(screen.getByLabelText("Paper text"), "1. Explain Dijkstra's algorithm. [10]");
    await fireEvent.press(screen.getByRole("button", { name: "Find questions" }));
    await waitFor(() => expect(api.count("POST /pyq/papers")).toBe(1));
    expect(api.body("POST /pyq/papers")).toMatchObject({ subject_id: SUB, title: "End-sem 2021", document_id: null });
    expect((await screen.findAllByText(/Explain Dijkstra's algorithm\./)).length).toBeGreaterThan(0);
    expect(screen.getByText(/To review/)).toBeTruthy();
    expect(screen.getByText(/Long answer \(guessed\)/)).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: /Confirm: Explain/ }));
    await waitFor(() => expect(api.count(`PUT /pyq/questions/${Q1}`)).toBe(1));
    expect(api.body(`PUT /pyq/questions/${Q1}`)).toEqual({ status: "confirmed" });
  });

  it("keeps observed history and suggestions apart in the analysis", async () => {
    await open({
      "GET /pyq/papers": () => ({ body: { items: [paper] } }),
      "GET /pyq/analysis": () => ({
        body: {
          subject_id: SUB, notice: "These counts describe only the papers you uploaded and confirmed. They are not official, they are not a forecast.",
          observed: {
            papers: 2, years: [2021, 2022], confirmed: 4, pending: 1, mapped: 3, unmapped: 1, by_kind: [],
            topics: [{ node_id: N1, title: "Shortest path", count: 2, marks: 18, years: [{ year: 2021, count: 1 }, { year: 2022, count: 1 }], years_seen: 2 }],
            recurring: [], statement: "Observed in your uploaded papers.",
          },
          recommendations: { statement: "Suggestions for you to judge, not findings.", not_observed: [{ node_id: "x", title: "Hashing" }], practice_set: [] },
        },
      }),
    }, "Past papers");
    await fireEvent.press(await screen.findByRole("radio", { name: "Data Structures" }));
    await fireEvent.press(await screen.findByRole("radio", { name: "Analysis" }));
    expect(await screen.findByText("Observed in your uploaded papers")).toBeTruthy();
    expect(screen.getByText("Suggestions (not findings)")).toBeTruthy();
    expect(screen.getAllByText(/not a forecast/).length).toBeGreaterThan(0);
    expect(screen.getByText(/1 more are waiting for review and are not counted/)).toBeTruthy();
    expect(screen.getByText(/Shortest path: 2 \(67%\)/)).toBeTruthy();
    expect(screen.getByText(/Hashing\. This may only mean/)).toBeTruthy();
  });
});
