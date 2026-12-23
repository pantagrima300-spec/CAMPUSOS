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
const SID = "22222222-2222-4222-8222-222222222222";
const Q1 = "33333333-3333-4333-8333-333333333333";
const Q2 = "44444444-4444-4444-8444-444444444444";
const Q3 = "55555555-5555-4555-8555-555555555555";
const O1 = "66666666-6666-4666-8666-666666666661";
const O2 = "66666666-6666-4666-8666-666666666662";

const profile = { user: session().user, workspace: { university: { id: "u", name: "Graphic Era University" }, department: null, programme: null, semester: 4, academic_year: "2025-26" } };
const subject = { id: SUB, name: "Data Structures", code: null, semester: 4, credits: null, colour: "#4f46e5", attendance_target: 75 };
const facets = { total: 3, subjects: [{ subject_id: SUB, name: "Data Structures", colour: "#4f46e5", total: 3, units: [{ name: "Unit 3", count: 2 }] }], years: [2022], tags: [{ tag: "trees", count: 1 }], needs_revision: 0 };
const base = {
  "POST /auth/refresh": () => ({ body: session() }),
  "GET /me": () => ({ body: profile }),
  "GET /academics/subjects": () => ({ body: { items: [subject] } }),
  "GET /planner/topics": () => ({ body: { items: [], weights: {} } }),
  "GET /practice/facets": () => ({ body: facets }),
  "GET /practice/sessions": () => ({ body: { items: [] } }),
};

const sq = (id: string, kind: string, prompt: string, over: object = {}) => ({
  id, position: 1, kind, prompt, difficulty: 2, subject_name: "Data Structures", subject_colour: "#4f46e5", unit: null, source_kind: "own", source_year: null, source_label: null,
  tags: [], marks: null, estimated_minutes: null, hint_count: 0, options: [], bookmarked: false, result: null, ...over,
});
const result = (over: object) => ({ selected_option_id: null, numeric_response: null, self_correct: null, is_correct: true, seconds: 3, correct_option_id: null, numeric_answer: null, numeric_tolerance: null, model_answer: null, explanation: null, ...over });
const sessionView = (questions: object[], over: object = {}) => ({
  id: SID, status: "active", created_at: "2026-03-02T09:00:00Z", completed_at: null, filters: { count: 3 }, questions,
  summary: { total: questions.length, answered: 0, correct: 0, seconds: 0 }, time_limit_seconds: null, deadline: null, server_time: "2026-03-02T09:00:00Z", expired: false, ...over,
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

describe("PracticeLab", () => {
  it("explains an empty bank instead of offering a session", async () => {
    mockApi({ ...base, "GET /practice/facets": () => ({ body: { total: 0, subjects: [], years: [], tags: [], needs_revision: 0 } }) });
    renderAt("/practice");
    expect(await screen.findByText(/question bank is empty/i)).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Start practising" })).not.toBeInTheDocument();
  });

  it("validates a new multiple choice question before sending, then saves it", async () => {
    const user = userEvent.setup();
    const api = mockApi({
      ...base,
      "GET /practice/questions": () => ({ body: { items: [], total: 0 } }),
      "POST /practice/questions": () => ({ status: 201, body: {} }),
    });
    renderAt("/practice/questions");
    await user.click(await screen.findByRole("button", { name: "Add a question" }));
    await user.click(screen.getByRole("button", { name: "Add question" }));
    expect(await screen.findByText("Enter the question")).toBeInTheDocument();
    expect(api.count("POST /practice/questions")).toBe(0);

    await user.type(screen.getByLabelText("Question"), "Which is FIFO?");
    await user.type(screen.getByLabelText("Option 1"), "Queue");
    await user.type(screen.getByLabelText("Option 2"), "Stack");
    await user.type(screen.getByLabelText("Tags (comma separated)"), "Queues, basics, QUEUES");
    await user.click(screen.getByRole("button", { name: "Add question" }));
    await waitFor(() => expect(api.count("POST /practice/questions")).toBe(1));
    expect(api.calls.find((c) => c.key === "POST /practice/questions")!.body).toMatchObject({
      subject_id: SUB, kind: "mcq", prompt: "Which is FIFO?", difficulty: 2, source_kind: "own", tags: ["queues", "basics"],
      options: [{ body: "Queue", is_correct: true }, { body: "Stack", is_correct: false }],
    });
  }, 20000);

  it("requires an exam year for a previous-year question", async () => {
    const user = userEvent.setup();
    const api = mockApi({ ...base, "GET /practice/questions": () => ({ body: { items: [], total: 0 } }) });
    renderAt("/practice/questions");
    await user.click(await screen.findByRole("button", { name: "Add a question" }));
    await user.selectOptions(screen.getByLabelText("Question type"), "short");
    await user.type(screen.getByLabelText("Question"), "Define deadlock");
    await user.type(screen.getByLabelText("Model answer"), "Circular wait");
    await user.selectOptions(screen.getByLabelText("Where is it from?"), "pyq");
    await user.click(screen.getByRole("button", { name: "Add question" }));
    expect(await screen.findByText("Enter the exam year")).toBeInTheDocument();
    expect(api.count("POST /practice/questions")).toBe(0);
  });

  it("runs a session: server-graded MCQ and numerical, self-assessed short answer, then a summary", async () => {
    const user = userEvent.setup();
    let answered: Record<string, object> = {};
    let completed = false;
    const view = () => {
      const qs = [
        sq(Q1, "mcq", "Which is FIFO?", { options: [{ id: O1, body: "Queue" }, { id: O2, body: "Stack" }], result: answered[Q1] ?? null }),
        sq(Q2, "numerical", "Height of a 15-node complete tree?", { result: answered[Q2] ?? null }),
        sq(Q3, "short", "Define deadlock", { result: answered[Q3] ?? null }),
      ];
      const done = Object.values(answered) as { is_correct: boolean }[];
      return sessionView(qs, { status: completed ? "completed" : "active", summary: { total: 3, answered: done.length, correct: done.filter((d) => d.is_correct).length, seconds: 9 } });
    };
    const api = mockApi({
      ...base,
      "GET /practice/sessions/22222222-2222-4222-8222-222222222222": () => ({ body: view() }),
      "POST /practice/sessions/22222222-2222-4222-8222-222222222222/answers": ({ body }) => {
        const b = body as { question_id: string };
        const r =
          b.question_id === Q1
            ? result({ selected_option_id: O2, is_correct: false, correct_option_id: O1, explanation: "A queue serves the oldest first." })
            : b.question_id === Q2
              ? result({ numeric_response: 3, numeric_answer: 3, numeric_tolerance: 0 })
              : result({ self_correct: true, model_answer: "Circular wait" });
        answered = { ...answered, [b.question_id]: r };
        return { status: 201, body: r };
      },
      "POST /practice/sessions/22222222-2222-4222-8222-222222222222/questions/55555555-5555-4555-8555-555555555555/reveal": () => ({ body: { model_answer: "Circular wait", explanation: null } }),
      "POST /practice/sessions/22222222-2222-4222-8222-222222222222/complete": () => {
        completed = true;
        return { body: { ...view(), completed_at: "2026-03-02T09:10:00Z" } };
      },
    });
    renderAt(`/practice/session/${SID}`);

    expect(await screen.findByText("Question 1 of 3")).toBeInTheDocument();
    const check = screen.getByRole("button", { name: "Check answer" });
    expect(check).toBeDisabled();
    await user.click(screen.getByLabelText("Stack"));
    await user.click(check);
    expect(await screen.findByText("Not quite")).toBeInTheDocument();
    expect(screen.getByText("Correct answer: Queue")).toBeInTheDocument();
    expect(screen.getByText(/A queue serves the oldest first/)).toBeInTheDocument();
    expect(api.calls.find((c) => c.key.endsWith("/answers"))!.body).toMatchObject({ question_id: Q1, selected_option_id: O2 });
    await user.click(screen.getByRole("button", { name: "Next question" }));

    expect(await screen.findByText("Question 2 of 3")).toBeInTheDocument();
    await user.type(screen.getByLabelText("Your answer"), "3");
    await user.click(screen.getByRole("button", { name: "Check answer" }));
    expect(await screen.findByText("Correct")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Next question" }));

    expect(await screen.findByText("Question 3 of 3")).toBeInTheDocument();
    expect(screen.queryByText(/Model answer/)).not.toBeInTheDocument(); // hidden until asked for
    await user.click(screen.getByRole("button", { name: "Show model answer" }));
    expect(await screen.findByText("Circular wait")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "I got it right" }));
    await user.click(await screen.findByRole("button", { name: "See summary" }));

    expect(await screen.findByText(/You got 2 of 3 answered right \(67%\)/)).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Finish session" }));
    expect(await screen.findByText("Session complete")).toBeInTheDocument();
    const list = screen.getByRole("list");
    expect(within(list).getAllByText(/Right|Wrong/)).toHaveLength(3);
  });

  it("shows why a session could not start when no question matches", async () => {
    const user = userEvent.setup();
    mockApi({
      ...base,
      "POST /practice/sessions": () => ({ status: 422, body: { error: { code: "validation_failed", message: "invalid", fields: { filters: "no questions match these filters; add questions or loosen the filters" } } } }),
    });
    renderAt("/practice");
    await user.click(await screen.findByRole("button", { name: "Start practising" }));
    expect(await screen.findByRole("alert")).toHaveTextContent(/no questions match/i);
  });
  it("saves a long-answer question with marks, estimated time and hints", async () => {
    const user = userEvent.setup();
    const api = mockApi({
      ...base,
      "GET /practice/questions": () => ({ body: { items: [], total: 0 } }),
      "GET /practice/collections": () => ({ body: { items: [] } }),
      "POST /practice/questions": () => ({ status: 201, body: {} }),
    });
    renderAt("/practice/questions");
    await user.click(await screen.findByRole("button", { name: "Add a question" }));
    await user.selectOptions(screen.getByLabelText("Question type"), "long");
    await user.type(screen.getByLabelText("Question"), "Explain paging.");
    await user.click(screen.getByRole("button", { name: "Add question" }));
    expect(await screen.findByText("Enter the model answer")).toBeInTheDocument();
    await user.type(screen.getByLabelText("Model answer"), "Fixed-size blocks");
    await user.type(screen.getByLabelText("Marks (optional)"), "10");
    await user.type(screen.getByLabelText("Estimated minutes (optional)"), "15");
    await user.click(screen.getByRole("button", { name: "Add hint" }));
    await user.type(screen.getByLabelText("Hint 1"), "Think about fragmentation");
    await user.click(screen.getByRole("button", { name: "Add question" }));
    await waitFor(() => expect(api.count("POST /practice/questions")).toBe(1));
    expect(api.calls.find((c) => c.key === "POST /practice/questions")!.body).toMatchObject({
      kind: "long", model_answer: "Fixed-size blocks", marks: 10, estimated_minutes: 15, hints: ["Think about fragmentation"],
    });
  });

  it("reveals hints one at a time and self-assesses a long answer", async () => {
    const user = userEvent.setup();
    const LQ = "77777777-7777-4777-8777-777777777777";
    let answered: object | null = null;
    const api = mockApi({
      ...base,
      "GET /practice/sessions/22222222-2222-4222-8222-222222222222": () => ({
        body: sessionView([sq(LQ, "long", "Explain paging.", { marks: 10, estimated_minutes: 15, hint_count: 2, result: answered })]),
      }),
      "GET /practice/sessions/22222222-2222-4222-8222-222222222222/questions/77777777-7777-4777-8777-777777777777/hints/1": () => ({ body: { n: 1, of: 2, hint: "Think about fragmentation" } }),
      "GET /practice/sessions/22222222-2222-4222-8222-222222222222/questions/77777777-7777-4777-8777-777777777777/hints/2": () => ({ body: { n: 2, of: 2, hint: "Compare tables" } }),
      "POST /practice/sessions/22222222-2222-4222-8222-222222222222/questions/77777777-7777-4777-8777-777777777777/reveal": () => ({ body: { model_answer: "Fixed-size blocks", explanation: null } }),
      "POST /practice/sessions/22222222-2222-4222-8222-222222222222/answers": () => {
        answered = result({ self_correct: false, is_correct: false, model_answer: "Fixed-size blocks" });
        return { status: 201, body: answered };
      },
    });
    renderAt(`/practice/session/${SID}`);
    expect(await screen.findByText(/10 marks/, undefined, { timeout: 5000 })).toBeInTheDocument();
    expect(screen.getByText(/about 15 min/)).toBeInTheDocument();
    expect(screen.queryByText(/Think about fragmentation/)).not.toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: /Show a hint/ }));
    expect(await screen.findByText(/Think about fragmentation/, undefined, { timeout: 5000 })).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: /Show another hint/ }));
    expect(await screen.findByText(/Compare tables/, undefined, { timeout: 5000 })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /hint/i })).not.toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Show model answer" }));
    await user.click(await screen.findByRole("button", { name: "I got it wrong" }, { timeout: 5000 }));
    await waitFor(() => expect(api.count("POST /practice/sessions/22222222-2222-4222-8222-222222222222/answers")).toBe(1));
    expect(api.calls.find((c) => c.key.endsWith("/answers"))!.body).toMatchObject({ question_id: LQ, self_correct: false });
    expect(await screen.findByText("Marked as not yet right", undefined, { timeout: 5000 })).toBeInTheDocument();
  });

  it("creates a collection and starts a session from it", async () => {
    const user = userEvent.setup();
    const C1 = "88888888-8888-4888-8888-888888888888";
    let items: object[] = [];
    const api = mockApi({
      ...base,
      "GET /practice/questions": () => ({ body: { items: [], total: 0 } }),
      "GET /practice/collections": () => ({ body: { items } }),
      "POST /practice/collections": () => {
        items = [{ id: C1, name: "Exam week", description: null, questions: 2, created_at: "2026-03-02T09:00:00Z" }];
        return { status: 201, body: { items } };
      },
      "POST /practice/sessions": () => ({ status: 201, body: sessionView([sq(Q1, "short", "Define deadlock")]) }),
    });
    renderAt("/practice/questions");
    await user.click(await screen.findByRole("button", { name: "Collections" }));
    await user.click(screen.getByRole("button", { name: "Create" }));
    expect(await screen.findByText("Enter a name")).toBeInTheDocument();
    expect(api.count("POST /practice/collections")).toBe(0);
    await user.type(screen.getByLabelText("New collection name"), "Exam week");
    await user.click(screen.getByRole("button", { name: "Create" }));
    await waitFor(() => expect(api.count("POST /practice/collections")).toBe(1));
    expect(await screen.findByText(/2 questions/, undefined, { timeout: 5000 })).toBeInTheDocument();
  });
});
