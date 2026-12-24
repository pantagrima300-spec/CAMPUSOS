import { fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import * as DocumentPicker from "expo-document-picker";
import * as SecureStore from "expo-secure-store";
import { Alert } from "react-native";
import { AuthProvider } from "../features/auth/AuthProvider";
import { RootNavigator } from "../navigation/RootNavigator";
import { mockApi, type Route } from "./mockApi";

jest.mock("expo-document-picker", () => ({ getDocumentAsync: jest.fn() }));
const picker = DocumentPicker.getDocumentAsync as jest.Mock;

const user = { id: "u1", email: "sam@example.com", display_name: "Sam" };
const session = { user, access_token: "acc", expires_in: 900, refresh_token: "ref-2" };
const profile = {
  user,
  workspace: { university: { id: "u", name: "Graphic Era University" }, department: null, programme: null, semester: 4, academic_year: "2025-26" },
};
const DOC = "11111111-1111-4111-8111-111111111111";
const CONV = "22222222-2222-4222-8222-222222222222";
const CHUNK = "33333333-3333-4333-8333-333333333333";
const status = (over: object = {}) => ({ generation: true, embeddings: true, model: "m", embed_model: "e", consent: true, daily_limit: 60, daily_remaining: 58, max_upload_bytes: 8388608, max_documents: 50, ...over });
const doc = (over: object = {}) => ({ id: DOC, title: "Cell biology", filename: "cells.txt", mime_type: "text/plain", size_bytes: 120, subject_id: null, page_count: 0, chunk_count: 3, embedding_model: "e", created_at: "2026-03-02T09:00:00Z", ...over });
const chunk = { id: CHUNK, document_id: DOC, document_title: "Cell biology", index: 0, page: 4, content: "Mitochondria produce ATP." };
const msg = (over: object) => ({ id: "44444444-4444-4444-8444-444444444444", role: "assistant", content: "", mode: "ask", basis: null, model: null, created_at: "t", sources: [], ...over });

const base: Record<string, Route> = {
  "POST /auth/refresh": () => ({ body: session }),
  "GET /me": () => ({ body: profile }),
  "GET /health": () => ({ body: { status: "ok", version: "t" } }),
  "GET /assistant/status": () => ({ body: status() }),
  "GET /assistant/documents": () => ({ body: { items: [doc()] } }),
  "GET /assistant/conversations": () => ({ body: { items: [] } }),
};

async function open(routes: Record<string, Route> = {}) {
  await SecureStore.setItemAsync("campusos.refresh_token", "ref-1");
  const api = mockApi({ ...base, ...routes });
  await render(
    <AuthProvider>
      <RootNavigator />
    </AuthProvider>,
  );
  await fireEvent.press(await screen.findByRole("button", { name: "Open Assistant" }));
  return api;
}

describe("Assistant", () => {
  it("asks for consent first and records it", async () => {
    let consent = false;
    const api = await open({
      "GET /assistant/status": () => ({ body: status({ consent }) }),
      "PUT /assistant/consent": () => {
        consent = true;
        return { status: 204 };
      },
    });
    expect(await screen.findByText("Before you start")).toBeTruthy();
    expect(screen.queryByText("Your documents")).toBeNull();
    await fireEvent.press(screen.getByRole("button", { name: "I agree" }));
    expect(await screen.findByText("Your documents")).toBeTruthy();
    expect(api.count("PUT /assistant/consent")).toBe(1);
  });

  it("rejects an unsupported file on the device, then uploads a valid one as multipart", async () => {
    const api = await open({
      "POST /assistant/documents": () => ({ status: 201, body: { ...doc({ id: "55555555-5555-4555-8555-555555555555", title: "Notes", embedding_model: null }), warning: "Semantic search is not configured on this server; this document is searched by keyword." } }),
    });
    await screen.findByText("Your documents");
    picker.mockResolvedValueOnce({ canceled: false, assets: [{ uri: "file:///c/tool.exe", name: "tool.exe", size: 10, mimeType: "application/octet-stream" }] });
    await fireEvent.press(screen.getByRole("button", { name: "Choose a file" }));
    expect(await screen.findByText("Upload a PDF, .txt or .md file")).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Upload" }));
    expect(api.count("POST /assistant/documents")).toBe(0);

    const append = jest.spyOn(FormData.prototype, "append");
    picker.mockResolvedValueOnce({ canceled: false, assets: [{ uri: "file:///c/notes.txt", name: "notes.txt", size: 11, mimeType: "text/plain" }] });
    await fireEvent.press(screen.getByRole("button", { name: "Choose a file" }));
    expect(await screen.findByText("Selected: notes.txt")).toBeTruthy();
    await fireEvent.changeText(screen.getByLabelText("Title (optional)"), "Notes");
    await fireEvent.press(screen.getByRole("button", { name: "Upload" }));
    expect(await screen.findByText(/searched by keyword/)).toBeTruthy();
    const sent = api.body("POST /assistant/documents") as { multipart: boolean; contentType: string | null };
    expect(sent.multipart).toBe(true);
    expect(sent.contentType).toBeNull(); // the multipart boundary must come from fetch, not a JSON header
    expect(append).toHaveBeenCalledWith("file", { uri: "file:///c/notes.txt", name: "notes.txt", type: "text/plain" });
    expect(append).toHaveBeenCalledWith("title", "Notes");
    append.mockRestore();
  });

  it("asks about a selected document and shows basis plus a citation that opens its source", async () => {
    const answer = msg({ content: "Mitochondria make ATP [1].", basis: "grounded", model: "m", sources: [{ ref: 1, score: 0.03, chunk }] });
    const api = await open({
      "POST /assistant/conversations": () => ({ status: 201, body: { id: CONV, title: "New conversation", updated_at: "t" } }),
      [`POST /assistant/conversations/${CONV}/messages`]: () => ({ body: { user_message: msg({ role: "user", content: "Where is ATP made?" }), assistant_message: answer, dropped_citations: 1 } }),
      [`GET /assistant/conversations/${CONV}`]: () => ({ body: { conversation: { id: CONV, title: "Where is ATP made?", updated_at: "t" }, messages: [msg({ id: "66666666-6666-4666-8666-666666666666", role: "user", content: "Where is ATP made?" }), answer] } }),
    });
    await fireEvent.press(await screen.findByRole("button", { name: "Use Cell biology" }));
    await fireEvent.press(screen.getByRole("button", { name: "New conversation" }));
    await fireEvent.changeText(await screen.findByLabelText("Your question"), "Where is ATP made?");
    await fireEvent.press(screen.getByRole("button", { name: "Send" }));
    expect(await screen.findByText("From your documents")).toBeTruthy();
    expect(screen.getByText(/The model referred to 1 source that do not exist/)).toBeTruthy();
    expect(api.body(`POST /assistant/conversations/${CONV}/messages`)).toMatchObject({ content: "Where is ATP made?", mode: "ask", document_ids: [DOC], allow_general: false });
    expect(screen.queryByText("Mitochondria produce ATP.")).toBeNull();
    await fireEvent.press(screen.getByRole("button", { name: "Show source 1" }));
    expect(await screen.findByText("Mitochondria produce ATP.")).toBeTruthy();
    expect(screen.getByText(/page 4/)).toBeTruthy();
  });

  it("labels non-grounded answers and never calls them grounded", async () => {
    await open({
      "GET /assistant/conversations": () => ({ body: { items: [{ id: CONV, title: "Old chat", updated_at: "t" }] } }),
      [`GET /assistant/conversations/${CONV}`]: () => ({
        body: { conversation: { id: CONV, title: "Old chat", updated_at: "t" }, messages: [msg({ content: "From general knowledge (not from your documents): …", basis: "general" }), msg({ id: "77777777-7777-4777-8777-777777777777", content: "I could not find anything relevant.", basis: "insufficient" })] },
      }),
    });
    await fireEvent.press(await screen.findByRole("link", { name: "Open Old chat" }));
    expect(await screen.findByText("General knowledge, not from your documents")).toBeTruthy();
    expect(screen.getByText("Not enough evidence in your documents")).toBeTruthy();
    expect(screen.queryByText("From your documents")).toBeNull();
  });

  it("says plainly when the AI provider is not configured, disables asking, and still searches", async () => {
    const api = await open({
      "GET /assistant/status": () => ({ body: status({ generation: false }) }),
      "POST /assistant/search": () => ({ body: { items: [{ ref: 1, score: 0.02, chunk }] } }),
    });
    expect(await screen.findByText(/not configured on this server/)).toBeTruthy();
    expect(screen.getByRole("button", { name: "New conversation" }).props.accessibilityState.disabled).toBe(true);
    await fireEvent.changeText(screen.getByLabelText("Search text"), "ATP");
    await fireEvent.press(screen.getByRole("button", { name: "Search" }));
    expect(await screen.findByText(/Cell biology, page 4/)).toBeTruthy();
    expect(api.count("POST /assistant/search")).toBe(1);
  });

  it("deletes a document only after the confirmation", async () => {
    const alert = jest.spyOn(Alert, "alert").mockImplementation(() => {});
    const api = await open({ [`DELETE /assistant/documents/${DOC}`]: () => ({ status: 204 }) });
    await fireEvent.press(await screen.findByRole("link", { name: "Delete" }));
    expect(api.count(`DELETE /assistant/documents/${DOC}`)).toBe(0);
    const buttons = alert.mock.calls[0]![2]!;
    await fireEvent.press(screen.getByText("Your documents")); // unrelated press changes nothing
    expect(api.count(`DELETE /assistant/documents/${DOC}`)).toBe(0);
    buttons.find((b) => b.text === "Delete")!.onPress!();
    await waitFor(() => expect(api.count(`DELETE /assistant/documents/${DOC}`)).toBe(1));
    alert.mockRestore();
  });

  it("confirms before sending a scan to OCR, then sends the explicit confirmation", async () => {
    const alert = jest.spyOn(Alert, "alert").mockImplementation(() => {});
    const api = await open({
      "GET /assistant/status": () => ({ body: status({ ocr: true, ocr_max_pages: 20, ocr_pages_left: 40 }) }),
      "GET /assistant/documents": () => ({ body: { items: [doc({ needs_ocr: true, has_original: true, page_count: 3, chunk_count: 0 })] } }),
      [`POST /assistant/documents/${DOC}/reprocess`]: () => ({ body: { ...doc({ text_source: "ocr_vision" }), warning: "Transcribed by an AI vision model." } }),
    });
    expect(await screen.findByText(/no text yet/i)).toBeTruthy();
    expect(screen.queryByRole("link", { name: "Reprocess" })).toBeNull();
    await fireEvent.press(await screen.findByRole("link", { name: "Read with OCR" }));
    expect(api.count(`POST /assistant/documents/${DOC}/reprocess`)).toBe(0);
    const buttons = alert.mock.calls[0]![2]!;
    buttons.find((b) => b.text === "Send and read")!.onPress!();
    await waitFor(() => expect(api.count(`POST /assistant/documents/${DOC}/reprocess`)).toBe(1));
    expect(api.calls.find((c) => c.key === `POST /assistant/documents/${DOC}/reprocess`)!.body).toEqual({ method: "ocr", confirm_external: true });
    alert.mockRestore();
  });
});
