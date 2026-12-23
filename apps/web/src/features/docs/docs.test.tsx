import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router-dom";
import { afterEach, describe, expect, it, vi } from "vitest";
import App from "../../App";
import { setSession } from "../../lib/session";
import { mockApi, session } from "../../test/mockApi";
import { AuthProvider } from "../auth/AuthProvider";

const DID = "55555555-5555-4555-8555-555555555555";
const SUB = "11111111-1111-4111-8111-111111111111";
const I1 = "66666666-6666-4666-8666-666666666661";
const I2 = "66666666-6666-4666-8666-666666666662";
const I3 = "66666666-6666-4666-8666-666666666663";
const profile = { user: session().user, workspace: { university: { id: "u", name: "Graphic Era University" }, department: null, programme: null, semester: 4, academic_year: "2025-26" } };
const subject = { id: SUB, name: "Data Structures", code: null, semester: 4, credits: null, colour: "#4f46e5", attendance_target: 75 };
const mk = (id: string, over: object) => ({ id, kind: "syllabus_item", level: "topic", position: 0, parent_position: null, label: "", value: "x", original_value: null, page_number: 1, confidence: 0.7, method: "syllabus_import:numbered", status: "suggested", updated_at: "2026-03-02T09:00:00Z", ...over });
const detail = (items: object[], over: object = {}) => ({
  document_id: DID, title: "DS syllabus", filename: "ds.pdf", page_count: 2, analysed: true, engine_version: "1.0", status: "needs_review", doc_type: "syllabus", doc_type_method: "rules", doc_type_confidence: 0.8,
  doc_type_evidence: [{ term: "syllabus", weight: 3, count: 1 }], text_confidence: 0.82, analysed_at: "2026-03-02T09:00:00Z", reviewed_at: null,
  pages: [{ page_number: 1, chars: 600, confidence: 0.9, method: "text_layer", flags: [] }, { page_number: 2, chars: 400, confidence: 0.6, method: "text_layer", flags: ["table_suspected"] }],
  items, statement: "Suggestions come from simple, visible rules. Nothing here is verified.", ...over,
});
const summary = { document_id: DID, title: "DS syllabus", filename: "ds.pdf", page_count: 2, status: "needs_review", doc_type: "syllabus", doc_type_confidence: 0.8, text_confidence: 0.82, pending_items: 2 };
const base = {
  "POST /auth/refresh": () => ({ body: session() }),
  "GET /me": () => ({ body: profile }),
  "GET /academics/subjects": () => ({ body: { items: [subject] } }),
  "GET /docintel/documents": () => ({ body: { items: [summary], statement: "s" } }),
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

describe("Document review", () => {
  it("shows page flags, type evidence and provenance; confirming sends a status", async () => {
    const user = userEvent.setup();
    const d = detail([mk(I1, { level: "unit", value: "Arrays" }), mk(I2, { value: "Pointers", position: 1 })]);
    const api = mockApi({
      ...base,
      [`GET /docintel/documents/${DID}`]: () => ({ body: d }),
      [`PATCH /docintel/items/${I1}`]: () => ({ body: mk(I1, { status: "confirmed" }) }),
    });
    renderAt("/documents");
    await user.click(await screen.findByRole("button", { name: "Open" }, T));
    expect(await screen.findByText(/May contain a table \(not extracted as one\)/, undefined, T)).toBeInTheDocument();
    expect(screen.getByText(/guessed by rules/)).toBeInTheDocument();
    expect(screen.getByText(/“syllabus” ×1/)).toBeInTheDocument();
    expect(screen.getAllByText(/page 1 · syllabus_import:numbered/).length).toBe(2);
    expect(screen.getByText(/Nothing here is verified/)).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Confirm Arrays" }));
    await waitFor(() => expect(api.count(`PATCH /docintel/items/${I1}`)).toBe(1), T);
    expect(api.calls.find((c) => c.key === `PATCH /docintel/items/${I1}`)?.body).toEqual({ status: "confirmed" });
  });

  it("sends a correction as a value", async () => {
    const user = userEvent.setup();
    const api = mockApi({
      ...base,
      [`GET /docintel/documents/${DID}`]: () => ({ body: detail([mk(I2, { value: "Pointrs" })]) }),
      [`PATCH /docintel/items/${I2}`]: () => ({ body: mk(I2, { status: "corrected", value: "Pointers" }) }),
    });
    renderAt("/documents");
    await user.click(await screen.findByRole("button", { name: "Open" }, T));
    await user.click(await screen.findByRole("button", { name: "Correct Pointrs" }, T));
    const f = screen.getByLabelText("Corrected value");
    await user.clear(f);
    await user.type(f, "Pointers");
    await user.click(screen.getByRole("button", { name: "Save" }));
    await waitFor(() => expect(api.calls.find((c) => c.key === `PATCH /docintel/items/${I2}`)?.body).toEqual({ value: "Pointers" }), T);
  });

  it("offers the graph hand-off only for confirmed items and sends just those", async () => {
    const user = userEvent.setup();
    const d = detail([
      mk(I1, { level: "unit", value: "Arrays", position: 0, status: "confirmed" }),
      mk(I2, { value: "Pointers", position: 1, status: "corrected" }),
      mk(I3, { value: "Guess", position: 2, status: "suggested" }),
    ]);
    const api = mockApi({
      ...base,
      [`GET /docintel/documents/${DID}`]: () => ({ body: d }),
      "POST /knowledge/import": () => ({ status: 201, body: { created_nodes: 2, created_edges: 0, skipped: 0, linked_topics: 0 } }),
    });
    renderAt("/documents");
    await user.click(await screen.findByRole("button", { name: "Open" }, T));
    await user.click(await screen.findByRole("button", { name: "Add confirmed topics to the graph" }, T));
    await waitFor(() => expect(api.count("POST /knowledge/import")).toBe(1), T);
    expect(api.calls.find((c) => c.key === "POST /knowledge/import")?.body).toEqual({ subject_id: SUB, text: "Unit 1: Arrays\nPointers" });
    expect(await screen.findByText(/Added 2 topics/)).toBeInTheDocument();
  });

  it("does not offer the hand-off before anything is confirmed", async () => {
    const user = userEvent.setup();
    mockApi({ ...base, [`GET /docintel/documents/${DID}`]: () => ({ body: detail([mk(I1, { value: "Arrays" })]) }) });
    renderAt("/documents");
    await user.click(await screen.findByRole("button", { name: "Open" }, T));
    expect(await screen.findByText(/Suggested and rejected items are never used/, undefined, T)).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Add confirmed topics to the graph" })).toBeNull();
  });

  it("analyses a document that has not been analysed and can change its type", async () => {
    const user = userEvent.setup();
    let analysed = false;
    const api = mockApi({
      ...base,
      [`GET /docintel/documents/${DID}`]: () => ({ body: analysed ? detail([]) : detail([], { analysed: false, status: "not_analysed", pages: [] }) }),
      [`POST /docintel/documents/${DID}/analyse`]: () => { analysed = true; return { body: detail([]) }; },
      [`PUT /docintel/documents/${DID}/type`]: () => ({ body: detail([], { doc_type: "past_paper", doc_type_method: "student" }) }),
    });
    renderAt("/documents");
    await user.click(await screen.findByRole("button", { name: "Open" }, T));
    expect(await screen.findByText(/has not been analysed yet/, undefined, T)).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Analyse this document" }));
    await waitFor(() => expect(api.count(`POST /docintel/documents/${DID}/analyse`)).toBe(1), T);
    const sel = await screen.findByLabelText("Change the type", undefined, T);
    await user.selectOptions(sel, "past_paper");
    await waitFor(() => expect(api.calls.find((c) => c.key === `PUT /docintel/documents/${DID}/type`)?.body).toEqual({ doc_type: "past_paper" }), T);
    expect(within(document.body).getByText(/set by you/)).toBeInTheDocument();
  });
});
