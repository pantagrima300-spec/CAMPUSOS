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
const PID = "22222222-2222-4222-8222-222222222222";
const Q1 = "33333333-3333-4333-8333-333333333333";
const Q2 = "44444444-4444-4444-8444-444444444444";
const N1 = "55555555-5555-4555-8555-555555555555";

const profile = { user: session().user, workspace: { university: { id: "u", name: "Graphic Era University" }, department: null, programme: null, semester: 4, academic_year: "2025-26" } };
const subject = { id: SUB, name: "Data Structures", code: null, semester: 4, credits: null, colour: "#4f46e5", attendance_target: 75 };
const node = { id: N1, subject_id: SUB, topic_id: null, kind: "topic", title: "Shortest path", origin: "student", method: null, confidence: null, status: "confirmed" };
const paper = { id: PID, subject_id: SUB, document_id: null, title: "End-sem 2021", exam_year: 2021, exam_label: null, questions: 2, confirmed: 0, created_at: "2026-03-02T09:00:00Z" };
const pq = (id: string, over: object = {}) => ({
  id, paper_id: PID, subject_id: SUB, position: 1, label: "Q1", prompt: "Explain Dijkstra's algorithm. [10]", marks: 10, kind: "long", kind_method: "heuristic", status: "suggested",
  node_id: N1, node_title: "Shortest path", node_method: "title_match", node_confidence: 0.6, question_id: null, exam_year: 2021, ...over,
});
const base = {
  "POST /auth/refresh": () => ({ body: session() }),
  "GET /me": () => ({ body: profile }),
  "GET /academics/subjects": () => ({ body: { items: [subject] } }),
  "GET /assistant/documents": () => ({ body: { items: [] } }),
  "GET /knowledge/graph": () => ({ body: { nodes: [node], edges: [], external: [], links: {} } }),
};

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

describe("Past papers", () => {
  it("validates, extracts questions from pasted text and opens them for review", async () => {
    const user = userEvent.setup();
    let created = false;
    const api = mockApi({
      ...base,
      "GET /pyq/papers": () => ({ body: { items: created ? [paper] : [] } }),
      "POST /pyq/papers": () => (created = true, { status: 201, body: { paper, questions: [pq(Q1), pq(Q2, { position: 2, label: "Q2", prompt: "Define a heap.", marks: 2, kind: "short", node_id: null, node_title: null, node_method: null, node_confidence: null })] } }),
      [`GET /pyq/papers/${PID}`]: () => ({ body: { paper, questions: [pq(Q1), pq(Q2, { position: 2, label: "Q2", prompt: "Define a heap.", marks: 2, kind: "short", node_id: null, node_title: null, node_method: null, node_confidence: null })] } }),
    });
    renderAt("/practice/pyq");
    await user.click(await screen.findByRole("button", { name: "Add a paper" }, T));
    await user.click(screen.getByRole("button", { name: "Find questions" }));
    expect(await screen.findByText("Enter a title", undefined, T)).toBeInTheDocument();
    expect(api.count("POST /pyq/papers")).toBe(0);
    await user.type(screen.getByLabelText("Paper title"), "End-sem 2021");
    await user.type(screen.getByLabelText("Paper text"), "1. Explain Dijkstra's algorithm. (10 marks)");
    await user.click(screen.getByRole("button", { name: "Find questions" }));
    await waitFor(() => expect(api.count("POST /pyq/papers")).toBe(1));
    expect(api.calls.find((c) => c.key === "POST /pyq/papers")!.body).toMatchObject({ subject_id: SUB, title: "End-sem 2021", exam_year: new Date().getFullYear(), text: "1. Explain Dijkstra's algorithm. (10 marks)", document_id: null });
    expect(await screen.findByText(/Explain Dijkstra's algorithm/, undefined, T)).toBeInTheDocument();
    expect(screen.getAllByText("To review").length).toBe(2);
    expect(screen.getByText(/suggested by word match/)).toBeInTheDocument();
    expect(screen.getByText(/Long answer \(guessed\)/)).toBeInTheDocument();
  }, 20000);

  it("confirms a question and lets the student change its topic", async () => {
    const user = userEvent.setup();
    const api = mockApi({
      ...base,
      "GET /pyq/papers": () => ({ body: { items: [paper] } }),
      [`GET /pyq/papers/${PID}`]: () => ({ body: { paper, questions: [pq(Q1)] } }),
      [`PUT /pyq/questions/${Q1}`]: ({ body }) => ({ body: pq(Q1, body as object) }),
    });
    renderAt("/practice/pyq");
    await user.click(await screen.findByRole("button", { name: "Review End-sem 2021" }, T));
    await user.click(await screen.findByRole("button", { name: /Confirm: Explain/ }, T));
    await waitFor(() => expect(api.count(`PUT /pyq/questions/${Q1}`)).toBe(1));
    expect(api.calls.find((c) => c.key === `PUT /pyq/questions/${Q1}`)!.body).toEqual({ status: "confirmed" });
    await user.selectOptions(screen.getByLabelText(/^Topic/), "");
    await waitFor(() => expect(api.count(`PUT /pyq/questions/${Q1}`)).toBe(2));
    expect(api.calls.filter((c) => c.key === `PUT /pyq/questions/${Q1}`)[1]!.body).toEqual({ node_id: "" });
  });

  it("asks for the answer side before adding a question to the bank", async () => {
    const user = userEvent.setup();
    const api = mockApi({
      ...base,
      "GET /pyq/papers": () => ({ body: { items: [{ ...paper, confirmed: 1 }] } }),
      [`GET /pyq/papers/${PID}`]: () => ({ body: { paper, questions: [pq(Q1, { status: "confirmed" })] } }),
      [`POST /pyq/questions/${Q1}/promote`]: () => ({ status: 201, body: { question_id: "99999999-9999-4999-8999-999999999999" } }),
    });
    renderAt("/practice/pyq");
    await user.click(await screen.findByRole("button", { name: "Review End-sem 2021" }, T));
    await user.click(await screen.findByRole("button", { name: /Add to bank: Explain/ }, T));
    await user.click(screen.getByRole("button", { name: "Add to bank" }));
    expect(await screen.findByText("Enter the model answer", undefined, T)).toBeInTheDocument();
    expect(api.count(`POST /pyq/questions/${Q1}/promote`)).toBe(0);
    await user.type(screen.getByLabelText("Model answer"), "Greedy relaxation.");
    await user.click(screen.getByRole("button", { name: "Add to bank" }));
    await waitFor(() => expect(api.count(`POST /pyq/questions/${Q1}/promote`)).toBe(1));
    expect(api.calls.find((c) => c.key.endsWith("/promote"))!.body).toMatchObject({ kind: "long", model_answer: "Greedy relaxation." });
  });

  it("keeps observed history and suggestions apart, and never forecasts", async () => {
    const user = userEvent.setup();
    mockApi({
      ...base,
      "GET /pyq/papers": () => ({ body: { items: [paper] } }),
      "GET /pyq/analysis": () => ({
        body: {
          subject_id: SUB, notice: "These counts describe only the papers you uploaded and confirmed. They are not official, they are not a forecast, and they say nothing about what a future exam will ask.",
          observed: {
            papers: 2, years: [2021, 2022], confirmed: 4, pending: 1, mapped: 3, unmapped: 1, by_kind: [{ kind: "long", count: 2, marks: 18 }],
            topics: [{ node_id: N1, title: "Shortest path", count: 2, marks: 18, years: [{ year: 2021, count: 1 }, { year: 2022, count: 1 }], years_seen: 2 }],
            recurring: [{ items: [{ id: Q1, year: 2021, label: "Q2", prompt: "Explain Dijkstra" }, { id: Q2, year: 2022, label: "Q1", prompt: "Describe Dijkstra" }], years: [2021, 2022], node_id: N1 }], statement: "Observed in your uploaded papers.",
          },
          recommendations: { statement: "Suggestions for you to judge, not findings.", not_observed: [{ node_id: "x", title: "Hashing" }], practice_set: [{ id: Q2, year: 2022, label: "Q1", prompt: "Describe Dijkstra", reason: "A similar question appears in 2 different years of your papers.", node_id: N1 }] },
        },
      }),
    });
    renderAt("/practice/pyq");
    await user.click(await screen.findByRole("button", { name: "Analysis" }, T));
    expect(await screen.findByRole("note", undefined, T)).toHaveTextContent("not a forecast");
    expect(screen.getByRole("heading", { name: "Observed in your uploaded papers" })).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "Suggestions (not findings)" })).toBeInTheDocument();
    const row = screen.getByRole("row", { name: /Shortest path/ });
    expect(within(row).getByText("67%")).toBeInTheDocument();
    expect(screen.getByText(/1 more are waiting for review and are not counted/)).toBeInTheDocument();
    expect(screen.getByText(/Seen in 2021, 2022/)).toBeInTheDocument();
    expect(screen.getByText(/Hashing/)).toBeInTheDocument();
    expect(document.body.textContent?.toLowerCase()).not.toMatch(/likely to appear|will be asked|expected to appear|predict/);
  });

  it("explains that nothing is counted until questions are confirmed", async () => {
    const user = userEvent.setup();
    mockApi({
      ...base,
      "GET /pyq/papers": () => ({ body: { items: [] } }),
      "GET /pyq/analysis": () => ({ body: { subject_id: SUB, notice: "n", observed: { papers: 1, years: [], confirmed: 0, pending: 3, mapped: 0, unmapped: 0, by_kind: [], topics: [], recurring: [], statement: "s" }, recommendations: { statement: "r", not_observed: [], practice_set: [] } } }),
    });
    renderAt("/practice/pyq");
    await user.click(await screen.findByRole("button", { name: "Analysis" }, T));
    expect(await screen.findByText(/only confirmed questions are counted/i, undefined, T)).toBeInTheDocument();
    expect(screen.getByText(/3 waiting for review/)).toBeInTheDocument();
  });
});
