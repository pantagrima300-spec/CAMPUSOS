import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router-dom";
import { afterEach, describe, expect, it, vi } from "vitest";
import App from "../../App";
import { setSession } from "../../lib/session";
import { mockApi, session } from "../../test/mockApi";
import { AuthProvider } from "../auth/AuthProvider";

const SID = "11111111-1111-4111-8111-111111111111";
const profile = { user: session().user, workspace: { university: { id: "u", name: "Graphic Era University" }, department: null, programme: null, semester: 4, academic_year: "2025-26" } };
const subject = { id: SID, name: "Data Structures", code: "CS201", semester: 4, credits: 4, colour: "#4f46e5", attendance_target: 75 };
const base = {
  "POST /auth/refresh": () => ({ body: session() }),
  "GET /me": () => ({ body: profile }),
  "GET /academics/subjects": () => ({ body: { items: [subject] } }),
  "GET /knowledge/gaps": () => ({ body: { gaps: [], unlinked_prerequisites: 0, notes: ["Only confirmed relationships are used."] } }),
  "GET /knowledge/recommendations": () => ({ body: { recommendations: [], notes: [] } }),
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

const node = (id: string, kind: string, title: string, status = "suggested", confidence: number | null = 0.7) => ({ id, subject_id: SID, topic_id: null, kind, title, origin: "extracted", method: "syllabus_import:numbered", confidence, status });
const edge = (id: string, from_id: string, to_id: string, kind = "CONTAINS", status = "suggested") => ({ id, from_id, to_id, kind, origin: "extracted", method: "m", confidence: 0.7, status });
const graph = { nodes: [node("u", "unit", "Unit 1: Foundations", "suggested", 0.9), node("t", "topic", "Arrays")], edges: [edge("e1", "u", "t")], external: [], links: {} };

describe("Knowledge graph", () => {
  it("shows suggestions as suggestions, with the reason they were guessed", async () => {
    mockApi({ ...base, "GET /knowledge/graph": () => ({ body: graph }) });
    renderAt("/knowledge");
    expect(await screen.findByRole("button", { name: "Confirm Arrays" }, { timeout: 5000 })).toBeInTheDocument();
    expect(screen.getAllByText("Suggested").length).toBeGreaterThan(0);
    expect(screen.getByText(/from your text: numbered or indented/)).toBeInTheDocument();
    expect(screen.getByText(/from your text: clear heading/)).toBeInTheDocument();
    expect(screen.getByText(/Nothing here is an official syllabus/)).toBeInTheDocument();
  });

  it("imports pasted text and reports what it did, including skipped lines", async () => {
    const api = mockApi({ ...base, "GET /knowledge/graph": () => ({ body: { nodes: [], edges: [], external: [], links: {} } }), "POST /knowledge/import": () => ({ status: 201, body: { created_nodes: 3, created_edges: 2, skipped: 1, linked_topics: 1 } }) });
    renderAt("/knowledge");
    await userEvent.click(await screen.findByRole("button", { name: "Suggest structure" }, { timeout: 5000 }));
    expect(await screen.findByText("Paste your syllabus text")).toBeInTheDocument();
    expect(api.count("POST /knowledge/import")).toBe(0);
    await userEvent.type(screen.getByLabelText("Syllabus text"), "Unit 1{enter}Arrays");
    await userEvent.click(screen.getByRole("button", { name: "Suggest structure" }));
    expect(await screen.findByText(/Added 3 suggested item\(s\) and 2 placement\(s\), 1 linked to planner topics by name\. 1 line\(s\) skipped/)).toBeInTheDocument();
    expect(api.calls.find((c) => c.key === "POST /knowledge/import")?.body).toEqual({ subject_id: SID, text: "Unit 1\nArrays" });
  });

  it("confirms and rejects individual suggestions and confirms all", async () => {
    const api = mockApi({
      ...base,
      "GET /knowledge/graph": () => ({ body: graph }),
      "PUT /knowledge/nodes/t/status": () => ({ body: node("t", "topic", "Arrays", "confirmed") }),
      "POST /knowledge/bulk": () => ({ body: { nodes: 2, edges: 1 } }),
    });
    renderAt("/knowledge");
    await userEvent.click(await screen.findByRole("button", { name: "Confirm Arrays" }, { timeout: 5000 }));
    await waitFor(() => expect(api.calls.find((c) => c.key === "PUT /knowledge/nodes/t/status")?.body).toEqual({ status: "confirmed" }));
    await userEvent.click(screen.getByRole("button", { name: "Confirm all 2 suggested" }));
    await waitFor(() => expect(api.calls.find((c) => c.key === "POST /knowledge/bulk")?.body).toEqual({ subject_id: SID, action: "confirm_suggested" }));
  });

  it("explains a rejected relationship instead of failing silently, and lists gaps with their reasons", async () => {
    mockApi({
      ...base,
      "GET /knowledge/graph": () => ({ body: { nodes: [node("a", "topic", "Arrays", "confirmed"), node("p", "topic", "Pointers", "confirmed")], edges: [], external: [], links: {} } }),
      "POST /knowledge/edges": () => ({ status: 409, body: { error: { code: "cycle", message: "this relationship would create a cycle" } } }),
      "GET /knowledge/gaps": () => ({ body: { gaps: [{ node: node("a", "topic", "Arrays", "confirmed"), prerequisite: node("p", "topic", "Pointers", "confirmed"), depth: 1, reason: 'You have started "Arrays", which needs "Pointers", and that is not started in your planner.' }], unlinked_prerequisites: 1, notes: ["Only confirmed relationships are used."] } }),
    });
    renderAt("/knowledge");
    expect(await screen.findByText(/which needs "Pointers"/, {}, { timeout: 5000 })).toBeInTheDocument();
    expect(screen.getByText(/1 confirmed prerequisite\(s\) are not linked/)).toBeInTheDocument();
    const form = screen.getByRole("form", { name: "Add relationship" });
    await userEvent.selectOptions(within(form).getByLabelText("This item"), "Pointers");
    await userEvent.selectOptions(within(form).getByLabelText("That item"), "Arrays");
    await userEvent.click(within(form).getByRole("button", { name: "Add relationship" }));
    expect(await screen.findByText("this relationship would create a cycle")).toBeInTheDocument();
  });

  it("is guarded: a student with no subjects is sent to add one", async () => {
    mockApi({ ...base, "GET /academics/subjects": () => ({ body: { items: [] } }) });
    renderAt("/knowledge");
    expect(await screen.findByText(/Add a subject in Academics first/, {}, { timeout: 5000 })).toBeInTheDocument();
  });

  it("draws the graph, opens a node, shows what is linked and links a suggested match", async () => {
    let linked = false;
    const api = mockApi({
      ...base,
      "GET /knowledge/graph": () => ({ body: { ...graph, nodes: [node("u", "unit", "Unit 1: Foundations", "confirmed"), node("t", "topic", "Binary search", "suggested")], links: { t: { documents: 0, questions: linked ? 1 : 0 } } } }),
      "GET /knowledge/nodes/t/links": () => ({ body: { documents: [], questions: linked ? [{ link_id: "l1", id: "q1", prompt: "Explain binary search", kind: "mcq", source_kind: "pyq", relation: "ASSESSED_BY" }] : [] } }),
      "GET /knowledge/nodes/t/suggestions": () => ({ body: { items: linked ? [] : [{ kind: "question", id: "q1", title: "Explain binary search", matched: ["binary", "search"] }], note: "It is a word match." } }),
      "POST /knowledge/nodes/t/links": () => { linked = true; return { status: 201, body: { documents: [], questions: [] } }; },
      "GET /knowledge/recommendations": () => ({ body: { recommendations: [{ id: "practice:t", kind: "no_practice", node_id: "t", score: 40, title: 'Add practice questions for "Binary search"', reason: "No question in your bank is linked to this item." }], notes: ["Linked questions are your own."] } }),
    });
    renderAt("/knowledge");
    await userEvent.click(await screen.findByRole("button", { name: "Graph" }, { timeout: 5000 }));
    const svg = await screen.findByRole("group", { name: "Knowledge graph" });
    expect(within(svg).getByRole("button", { name: "Binary search, topic, suggested" })).toBeInTheDocument();
    expect(screen.getByText(/Dashed = suggested/)).toBeInTheDocument();
    expect(screen.getByText("No question in your bank is linked to this item.")).toBeInTheDocument();
    await userEvent.click(within(svg).getByRole("button", { name: "Binary search, topic, suggested" }));
    expect(await screen.findByText(/matched: binary, search/)).toBeInTheDocument();
    expect(screen.getByText("It is a word match.")).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Link Explain binary search" }));
    await waitFor(() => expect(api.calls.find((c) => c.key === "POST /knowledge/nodes/t/links")?.body).toEqual({ question_id: "q1" }));
    expect(await screen.findByText(/Asked in a previous paper:/)).toBeInTheDocument();
  });
});
