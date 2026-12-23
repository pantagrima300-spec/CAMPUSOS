import { fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import * as SecureStore from "expo-secure-store";
import { AuthProvider } from "../features/auth/AuthProvider";
import { RootNavigator } from "../navigation/RootNavigator";
import { mockApi, type Route } from "./mockApi";

const user = { id: "u1", email: "sam@example.com", display_name: "Sam" };
const session = { user, access_token: "acc", expires_in: 900, refresh_token: "ref-2" };
const profile = { user, workspace: { university: { id: "u", name: "Graphic Era University" }, department: null, programme: null, semester: 4, academic_year: "2025-26" } };
const DID = "55555555-5555-4555-8555-555555555555";
const I1 = "66666666-6666-4666-8666-666666666661";
const mk = (id: string, over: object = {}) => ({ id, kind: "syllabus_item", level: "topic", position: 0, parent_position: null, label: "", value: "Pointers", original_value: null, page_number: 1, confidence: 0.7, method: "syllabus_import:numbered", status: "suggested", updated_at: "2026-03-02T09:00:00Z", ...over });
const detail = (items: object[], over: object = {}) => ({
  document_id: DID, title: "DS syllabus", filename: "ds.pdf", page_count: 2, analysed: true, engine_version: "1.0", status: "needs_review", doc_type: "syllabus", doc_type_method: "rules", doc_type_confidence: 0.8,
  doc_type_evidence: [{ term: "syllabus", weight: 3, count: 1 }], text_confidence: 0.82, analysed_at: "2026-03-02T09:00:00Z", reviewed_at: null,
  pages: [{ page_number: 1, chars: 600, confidence: 0.9, method: "text_layer", flags: [] }, { page_number: 2, chars: 400, confidence: 0.6, method: "text_layer", flags: ["table_suspected"] }],
  items, statement: "Suggestions come from simple, visible rules. Nothing here is verified.", ...over,
});
const summary = { document_id: DID, title: "DS syllabus", filename: "ds.pdf", page_count: 2, status: "needs_review", doc_type: "syllabus", doc_type_confidence: 0.8, text_confidence: 0.82, pending_items: 1 };
const base: Record<string, Route> = {
  "POST /auth/refresh": () => ({ body: session }),
  "GET /me": () => ({ body: profile }),
  "GET /health": () => ({ body: { status: "ok", version: "t" } }),
  "GET /docintel/documents": () => ({ body: { items: [summary], statement: "s" } }),
};

async function open(routes: Record<string, Route> = {}) {
  await SecureStore.setItemAsync("campusos.refresh_token", "ref-1");
  const api = mockApi({ ...base, ...routes });
  await render(
    <AuthProvider>
      <RootNavigator />
    </AuthProvider>,
  );
  await fireEvent.press(await screen.findByRole("button", { name: "Open Document review" }));
  await fireEvent.press(await screen.findByRole("link", { name: "Open" }));
  return api;
}

describe("Document review (mobile)", () => {
  it("shows type evidence, page flags and provenance, and confirms an item", async () => {
    const api = await open({
      [`GET /docintel/documents/${DID}`]: () => ({ body: detail([mk(I1)]) }),
      [`PATCH /docintel/items/${I1}`]: () => ({ body: mk(I1, { status: "confirmed" }) }),
    });
    expect(await screen.findByText(/May contain a table \(not extracted as one\)/)).toBeTruthy();
    expect(screen.getByText(/guessed by rules/)).toBeTruthy();
    expect(screen.getByText(/page 1 · syllabus_import:numbered/)).toBeTruthy();
    await fireEvent.press(screen.getByRole("link", { name: "Confirm Pointers" }));
    await waitFor(() => expect(api.count(`PATCH /docintel/items/${I1}`)).toBe(1));
    expect(api.body(`PATCH /docintel/items/${I1}`)).toEqual({ status: "confirmed" });
  });

  it("sends a correction as a value", async () => {
    const api = await open({
      [`GET /docintel/documents/${DID}`]: () => ({ body: detail([mk(I1, { value: "Pointrs" })]) }),
      [`PATCH /docintel/items/${I1}`]: () => ({ body: mk(I1, { status: "corrected", value: "Pointers" }) }),
    });
    await fireEvent.press(await screen.findByRole("link", { name: "Correct Pointrs" }));
    await fireEvent.changeText(screen.getByLabelText("Corrected value"), "Pointers");
    await fireEvent.press(screen.getByRole("button", { name: "Save" }));
    await waitFor(() => expect(api.body(`PATCH /docintel/items/${I1}`)).toEqual({ value: "Pointers" }));
  });

  it("analyses a document that has not been analysed", async () => {
    let analysed = false;
    const api = await open({
      [`GET /docintel/documents/${DID}`]: () => ({ body: analysed ? detail([]) : detail([], { analysed: false, status: "not_analysed", pages: [] }) }),
      [`POST /docintel/documents/${DID}/analyse`]: () => { analysed = true; return { body: detail([]) }; },
    });
    expect(await screen.findByText(/has not been analysed yet/)).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Analyse this document" }));
    await waitFor(() => expect(api.count(`POST /docintel/documents/${DID}/analyse`)).toBe(1));
    expect(await screen.findByText(/What kind of document is it/)).toBeTruthy();
  });

  it("changes the type and marks the document reviewed", async () => {
    const api = await open({
      [`GET /docintel/documents/${DID}`]: () => ({ body: detail([]) }),
      [`PUT /docintel/documents/${DID}/type`]: () => ({ body: detail([], { doc_type: "past_paper", doc_type_method: "student" }) }),
      [`POST /docintel/documents/${DID}/review`]: () => ({ body: detail([], { status: "ready" }) }),
    });
    await fireEvent.press(await screen.findByRole("radio", { name: "Past paper" }));
    await waitFor(() => expect(api.body(`PUT /docintel/documents/${DID}/type`)).toEqual({ doc_type: "past_paper" }));
    await fireEvent.press(screen.getByRole("button", { name: "Mark as reviewed" }));
    await waitFor(() => expect(api.count(`POST /docintel/documents/${DID}/review`)).toBe(1));
  });
});
