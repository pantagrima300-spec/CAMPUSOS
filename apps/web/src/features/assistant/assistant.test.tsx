import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router-dom";
import { afterEach, describe, expect, it, vi } from "vitest";
import App from "../../App";
import { setSession } from "../../lib/session";
import { mockApi, session } from "../../test/mockApi";
import { AuthProvider } from "../auth/AuthProvider";

const DOC = "11111111-1111-4111-8111-111111111111";
const CONV = "22222222-2222-4222-8222-222222222222";
const CHUNK = "33333333-3333-4333-8333-333333333333";
const profile = {
  user: session().user,
  workspace: { university: { id: "u", name: "Graphic Era University" }, department: null, programme: null, semester: 4, academic_year: "2025-26" },
};
const status = (over: object = {}) => ({ generation: true, embeddings: true, model: "m", embed_model: "e", consent: true, daily_limit: 60, daily_remaining: 58, max_upload_bytes: 8388608, max_documents: 50, ...over });
const doc = (over: object = {}) => ({ id: DOC, title: "Cell biology", filename: "cells.txt", mime_type: "text/plain", size_bytes: 120, subject_id: null, page_count: 0, chunk_count: 3, embedding_model: "e", created_at: "2026-03-02T09:00:00Z", ...over });
const chunk = { id: CHUNK, document_id: DOC, document_title: "Cell biology", index: 0, page: 4, content: "Mitochondria produce ATP." };
const msg = (over: object) => ({ id: "44444444-4444-4444-8444-444444444444", role: "assistant", content: "", mode: "ask", basis: null, model: null, created_at: "t", sources: [], ...over });
const base = {
  "POST /auth/refresh": () => ({ body: session() }),
  "GET /me": () => ({ body: profile }),
  "GET /assistant/status": () => ({ body: status() }),
  "GET /assistant/documents": () => ({ body: { items: [doc()] } }),
  "GET /assistant/conversations": () => ({ body: { items: [] } }),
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

describe("AI Study Assistant", () => {
  it("asks for consent before showing anything else, and sends nothing until given", async () => {
    let consent = false;
    const api = mockApi({
      ...base,
      "GET /assistant/status": () => ({ body: status({ consent }) }),
      "PUT /assistant/consent": () => {
        consent = true;
        return { status: 204 };
      },
    });
    renderAt("/assistant");
    expect(await screen.findByText("Before you start")).toBeInTheDocument();
    expect(screen.queryByText("Your documents")).not.toBeInTheDocument();
    expect(api.count("GET /assistant/documents")).toBe(0);
    await userEvent.click(screen.getByRole("button", { name: "I agree" }));
    expect(await screen.findByText("Your documents")).toBeInTheDocument();
    expect(api.count("PUT /assistant/consent")).toBe(1);
  });

  it("rejects an unsupported file on the device and uploads a valid one as multipart", async () => {
    const api = mockApi({
      ...base,
      "POST /assistant/documents": () => ({ status: 201, body: { ...doc({ id: "55555555-5555-4555-8555-555555555555", title: "Notes", embedding_model: null }), warning: "Semantic search is not configured on this server; this document is searched by keyword." } }),
    });
    renderAt("/assistant");
    const input = (await screen.findByLabelText("File")) as HTMLInputElement;
    await userEvent.upload(input, new File(["MZ"], "tool.exe"), { applyAccept: false });
    await userEvent.click(screen.getByRole("button", { name: "Upload" }));
    expect(await screen.findByText("Upload a PDF, .txt or .md file")).toBeInTheDocument();
    expect(api.count("POST /assistant/documents")).toBe(0);

    await userEvent.upload(input, new File(["hello notes"], "notes.txt", { type: "text/plain" }));
    await userEvent.type(screen.getByLabelText("Title (optional)"), "Notes");
    await userEvent.click(screen.getByRole("button", { name: "Upload" }));
    expect(await screen.findByText(/searched by keyword/)).toBeInTheDocument();
    const call = api.calls.find((c) => c.key === "POST /assistant/documents")!;
    const form = (call.body as { form: Record<string, unknown>; contentType: string | null }).form;
    expect((form.file as File).name).toBe("notes.txt");
    expect(form.title).toBe("Notes");
    expect((call.body as { contentType: string | null }).contentType).toBeNull(); // the browser must set the multipart boundary
  });

  it("asks a question about the selected document and shows basis and a citation that opens its source", async () => {
    const api = mockApi({
      ...base,
      "POST /assistant/conversations": () => ({ status: 201, body: { id: CONV, title: "New conversation", updated_at: "t" } }),
      [`POST /assistant/conversations/${CONV}/messages`]: () => ({
        body: {
          user_message: msg({ role: "user", content: "Where is ATP made?" }),
          assistant_message: msg({ content: "Mitochondria make ATP [1].", basis: "grounded", model: "m", sources: [{ ref: 1, score: 0.03, chunk }] }),
          dropped_citations: 1,
        },
      }),
      [`GET /assistant/conversations/${CONV}`]: () => ({
        body: {
          conversation: { id: CONV, title: "Where is ATP made?", updated_at: "t" },
          messages: [msg({ id: "66666666-6666-4666-8666-666666666666", role: "user", content: "Where is ATP made?" }), msg({ content: "Mitochondria make ATP [1].", basis: "grounded", model: "m", sources: [{ ref: 1, score: 0.03, chunk }] })],
        },
      }),
    });
    renderAt("/assistant");
    await userEvent.click(await screen.findByRole("checkbox", { name: "Use Cell biology" }));
    await userEvent.type(screen.getByLabelText("Your question"), "Where is ATP made?");
    await userEvent.click(screen.getByRole("button", { name: "Send" }));
    expect(await screen.findByText("From your documents")).toBeInTheDocument();
    expect(screen.getByText(/The model referred to 1 source that do not exist/)).toBeInTheDocument();
    const sent = api.calls.find((c) => c.key === `POST /assistant/conversations/${CONV}/messages`)!.body as Record<string, unknown>;
    expect(sent).toMatchObject({ content: "Where is ATP made?", mode: "ask", document_ids: [DOC], allow_general: false });

    const cite = screen.getByRole("button", { name: "Show source 1" });
    const details = cite.closest("div")!.querySelector("details")!;
    expect(details.open).toBe(false);
    await userEvent.click(cite);
    await waitFor(() => expect(details.open).toBe(true));
    expect(within(details).getByText(/Mitochondria produce ATP\./)).toBeInTheDocument();
    expect(within(details).getByText(/page 4/, { selector: "summary" })).toBeInTheDocument();
  });

  it("labels answers that are not from the documents and never styles them as grounded", async () => {
    mockApi({
      ...base,
      "GET /assistant/conversations": () => ({ body: { items: [{ id: CONV, title: "Old chat", updated_at: "t" }] } }),
      [`GET /assistant/conversations/${CONV}`]: () => ({
        body: {
          conversation: { id: CONV, title: "Old chat", updated_at: "t" },
          messages: [msg({ content: "From general knowledge (not from your documents): …", basis: "general" }), msg({ id: "77777777-7777-4777-8777-777777777777", content: "I could not find anything relevant.", basis: "insufficient" })],
        },
      }),
    });
    renderAt("/assistant");
    await userEvent.click(await screen.findByRole("button", { name: "Old chat" }));
    expect(await screen.findByText("General knowledge, not from your documents")).toBeInTheDocument();
    expect(screen.getByText("Not enough evidence in your documents")).toBeInTheDocument();
    expect(screen.queryByText("From your documents")).not.toBeInTheDocument();
  });

  it("says plainly when the AI provider is not configured, disables Send, and still searches", async () => {
    const api = mockApi({
      ...base,
      "GET /assistant/status": () => ({ body: status({ generation: false }) }),
      "POST /assistant/search": () => ({ body: { items: [{ ref: 1, score: 0.02, chunk }] } }),
    });
    renderAt("/assistant");
    expect(await screen.findByText(/not configured on this server/)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Send" })).toBeDisabled();
    await userEvent.type(screen.getByLabelText("Search text"), "ATP");
    await userEvent.click(screen.getByRole("button", { name: "Search" }));
    expect(await screen.findByText(/Cell biology, page 4/)).toBeInTheDocument();
    expect(api.count("POST /assistant/search")).toBe(1);
  });

  it("deletes a document only after confirmation", async () => {
    const api = mockApi({ ...base, [`DELETE /assistant/documents/${DOC}`]: () => ({ status: 204 }) });
    const confirm = vi.fn().mockReturnValueOnce(false).mockReturnValueOnce(true);
    vi.stubGlobal("confirm", confirm);
    renderAt("/assistant");
    const del = await screen.findByRole("button", { name: "Delete Cell biology" });
    await userEvent.click(del);
    expect(api.count(`DELETE /assistant/documents/${DOC}`)).toBe(0);
    await userEvent.click(del);
    await waitFor(() => expect(api.count(`DELETE /assistant/documents/${DOC}`)).toBe(1));
  });
});
