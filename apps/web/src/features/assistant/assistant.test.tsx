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

const ev = (name: string, data: object) => `event: ${name}\ndata: ${JSON.stringify(data)}\n\n`;
/** A streamed reply: a start event, the answer in pieces, then the checked final message. */
const streamed = (result: { user_message: object; assistant_message: { content: string }; dropped_citations: number }, pieces?: string[]) => ({
  sse: [ev("start", { user_message: result.user_message }), ...(pieces ?? [result.assistant_message.content]).map((text) => ev("delta", { text })), ev("done", result)],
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
      [`POST /assistant/conversations/${CONV}/messages/stream`]: () =>
        streamed({
          user_message: msg({ role: "user", content: "Where is ATP made?" }),
          assistant_message: msg({ content: "Mitochondria make ATP [1].", basis: "grounded", model: "m", sources: [{ ref: 1, score: 0.03, chunk }] }),
          dropped_citations: 1,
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
    const sent = api.calls.find((c) => c.key === `POST /assistant/conversations/${CONV}/messages/stream`)!.body as Record<string, unknown>;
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
    await userEvent.click(await screen.findByRole("button", { name: "History" }, { timeout: 5000 }));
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

  it("sends a scan to OCR only after the student ticks the external-service box", async () => {
    const api = mockApi({
      ...base,
      "GET /assistant/status": () => ({ body: status({ ocr: true, ocr_max_pages: 20, ocr_pages_left: 40 }) }),
      "GET /assistant/documents": () => ({ body: { items: [doc({ needs_ocr: true, has_original: true, page_count: 3, chunk_count: 0, mime_type: "application/pdf" })] } }),
      [`POST /assistant/documents/${DOC}/reprocess`]: () => ({ body: { ...doc({ text_source: "ocr_vision", page_count: 3 }), warning: "Transcribed by an AI vision model." } }),
    });
    renderAt("/assistant");
    expect(await screen.findByText(/no text yet/i)).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /^Reprocess/ })).not.toBeInTheDocument();
    await userEvent.click(await screen.findByRole("button", { name: /with OCR/ }));
    const send = screen.getByRole("button", { name: "Send and read" });
    expect(send).toBeDisabled();
    expect(api.count(`POST /assistant/documents/${DOC}/reprocess`)).toBe(0);
    await userEvent.click(screen.getByLabelText(/will be sent to an external AI service/));
    await userEvent.click(send);
    await waitFor(() => expect(api.count(`POST /assistant/documents/${DOC}/reprocess`)).toBe(1));
    const call = api.calls.find((c) => c.key === `POST /assistant/documents/${DOC}/reprocess`)!;
    expect(call.body).toEqual({ method: "ocr", confirm_external: true });
  });

  it("offers no OCR button when the server has no OCR provider", async () => {
    mockApi({
      ...base,
      "GET /assistant/documents": () => ({ body: { items: [doc({ needs_ocr: true, has_original: true, page_count: 3, chunk_count: 0 })] } }),
    });
    renderAt("/assistant");
    expect(await screen.findByText("OCR is not set up on this server.")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /with OCR/ })).not.toBeInTheDocument();
  });

  describe("Assistant layout", () => {
    const CONV2 = "55555555-5555-4555-8555-555555555555";
    const iso = (daysAgo: number) => new Date(Date.now() - daysAgo * 86_400_000).toISOString();

    it("groups history by recency, renames a chat and starts a new one", async () => {
      let title = "Recent chat";
      const api = mockApi({
        ...base,
        "GET /assistant/conversations": () => ({
          body: {
            items: [
              { id: CONV, title, updated_at: new Date().toISOString() },
              { id: CONV2, title: "Ancient chat", updated_at: iso(40) },
            ],
          },
        }),
        [`PATCH /assistant/conversations/${CONV}`]: (c: { body?: unknown }) => {
          title = (c.body as { title: string }).title;
          return { status: 204 };
        },
      });
      renderAt("/assistant");
      await userEvent.click(await screen.findByRole("button", { name: "History" }, { timeout: 5000 }));
      const history = await screen.findByRole("navigation", { name: "Conversation history" }, { timeout: 5000 });
      expect(await within(history).findByText("Today")).toBeInTheDocument();
      expect(within(history).getByText("Older")).toBeInTheDocument();
      expect(within(history).queryByText("Previous 7 days")).not.toBeInTheDocument();
      await userEvent.click(within(history).getByRole("button", { name: "Rename conversation Recent chat" }));
      const box = within(history).getByLabelText("New title for Recent chat");
      await userEvent.clear(box);
      await userEvent.type(box, "Cell revision{enter}");
      await waitFor(() => expect(api.count(`PATCH /assistant/conversations/${CONV}`)).toBe(1));
      expect(api.calls.find((c) => c.key === `PATCH /assistant/conversations/${CONV}`)?.body).toEqual({ title: "Cell revision" });
      expect(await within(history).findByRole("button", { name: "Cell revision" })).toBeInTheDocument();
    });

    it("greets by name, offers quick actions and keeps every dashboard destination under All pages", async () => {
      mockApi(base);
      renderAt("/assistant");
      expect(await screen.findByText(/Hey, Sam!/, undefined, { timeout: 5000 })).toBeInTheDocument();
      expect(screen.getByText("How can I help you today?")).toBeInTheDocument();
      const main = within(screen.getByRole("main"));
      const quick = within(main.getByRole("region", { name: "Quick actions" }));
      expect(quick.getByRole("link", { name: "Open PracticeLab" })).toHaveAttribute("href", "/practice");
      expect(quick.getByRole("link", { name: "View Timetable" })).toHaveAttribute("href", "/academics/timetable");
      expect(quick.getByRole("link", { name: "Explore Rooms" })).toHaveAttribute("href", "/rooms");
      expect(quick.getByRole("link", { name: "Check Insights" })).toHaveAttribute("href", "/insights");
      expect(quick.getByRole("button", { name: "Upload Notes" })).toBeInTheDocument();
      const academics = within(main.getByRole("navigation", { name: "Jump to Academics" }));
      expect(academics.getByRole("link", { name: "Assignments" })).toHaveAttribute("href", "/academics/assignments");
      expect(main.queryByRole("link", { name: "AI Study Assistant" })).not.toBeInTheDocument();
    });

    it("lists documents beside the chat, filters them and picks sources from the list", async () => {
      mockApi({ ...base, "GET /assistant/documents": () => ({ body: { items: [doc(), doc({ id: "99999999-9999-4999-8999-999999999999", title: "Operating systems", filename: "os.pdf", size_bytes: 3 << 20 })] } }) });
      renderAt("/assistant");
      const panel = within(await screen.findByRole("complementary", { name: "Your documents" }, { timeout: 5000 }));
      expect(await panel.findByText("Operating systems", undefined, { timeout: 5000 })).toBeInTheDocument();
      expect(panel.getByText("3.0 MB")).toBeInTheDocument();
      await userEvent.type(panel.getByLabelText("Search your documents"), "cell");
      expect(panel.queryByText("Operating systems")).not.toBeInTheDocument();
      const sources = screen.getByLabelText("Sources");
      expect(sources).toHaveValue("all");
      await userEvent.click(panel.getByRole("button", { name: "Use Cell biology as a source" }));
      expect(panel.getByRole("button", { name: "Stop using Cell biology as a source" })).toHaveAttribute("aria-pressed", "true");
      expect(sources).toHaveValue("selected");
      await userEvent.selectOptions(sources, "all");
      expect(panel.getByRole("button", { name: "Use Cell biology as a source" })).toHaveAttribute("aria-pressed", "false");
    });

    it("a suggestion chip chooses the mode and fills the question without sending it", async () => {
      const api = mockApi(base);
      renderAt("/assistant");
      await userEvent.click(await screen.findByRole("button", { name: "Generate practice questions" }, { timeout: 5000 }));
      expect(screen.getByRole("radio", { name: "Practice questions" })).toHaveAttribute("aria-checked", "true");
      expect(screen.getByLabelText("Your question")).toHaveValue("Generate practice questions on ");
      expect(api.calls.some((c) => c.key.includes("/messages"))).toBe(false);
      expect(screen.getByRole("button", { name: "Summarise Cell biology" })).toBeInTheDocument();
    });

    it("sends with Enter (Shift+Enter adds a line), uses the chosen mode chip and lets a document chip be removed", async () => {
      const api = mockApi({
        ...base,
        "POST /assistant/conversations": () => ({ status: 201, body: { id: CONV, title: "New conversation", updated_at: "t" } }),
        [`POST /assistant/conversations/${CONV}/messages/stream`]: () =>
          streamed({ user_message: msg({ role: "user", content: "x" }), assistant_message: msg({ content: "ok", basis: "general" }), dropped_citations: 0 }),
        [`GET /assistant/conversations/${CONV}`]: () => ({ body: { conversation: { id: CONV, title: "t", updated_at: "t" }, messages: [] } }),
      });
      renderAt("/assistant");
      await userEvent.click(await screen.findByRole("checkbox", { name: "Use Cell biology" }, { timeout: 5000 }));
      const chips = screen.getByRole("list", { name: "Selected documents" });
      expect(within(chips).getByText("Cell biology")).toBeInTheDocument();
      await userEvent.click(screen.getByRole("radio", { name: "Practice questions" }));
      expect(screen.getByRole("radio", { name: "Practice questions" })).toHaveAttribute("aria-checked", "true");
      const box = screen.getByLabelText("Your question");
      await userEvent.type(box, "line one{Shift>}{Enter}{/Shift}line two");
      expect(api.count("POST /assistant/conversations")).toBe(0);
      await userEvent.type(box, "{Enter}");
      await waitFor(() => expect(api.count(`POST /assistant/conversations/${CONV}/messages/stream`)).toBe(1), { timeout: 5000 });
      expect(api.calls.find((c) => c.key === `POST /assistant/conversations/${CONV}/messages/stream`)?.body).toMatchObject({ content: "line one\nline two", mode: "quiz", document_ids: [DOC] });
      await userEvent.click(screen.getByRole("button", { name: "Stop using Cell biology" }));
      expect(screen.queryByRole("list", { name: "Selected documents" })).not.toBeInTheDocument();
    });
  });

  describe("streamed answers", () => {
    const STREAM = `POST /assistant/conversations/${CONV}/messages/stream`;
    const convRoutes = {
      "POST /assistant/conversations": () => ({ status: 201, body: { id: CONV, title: "New conversation", updated_at: "t" } }),
      [`GET /assistant/conversations/${CONV}`]: () => ({ body: { conversation: { id: CONV, title: "t", updated_at: "t" }, messages: [] } }),
    };

    it("shows the draft while it is written, without unchecked citation markers, and Stop discards it", async () => {
      const api = mockApi({ ...base, ...convRoutes, [STREAM]: () => ({ sse: [ev("start", { user_message: msg({ role: "user", content: "q" }) }), ev("delta", { text: "Mitochondria make ATP [1]" })], hold: true }) });
      renderAt("/assistant");
      await userEvent.type(await screen.findByLabelText("Your question", undefined, { timeout: 5000 }), "Where is ATP made?{Enter}");
      const draft = await screen.findByLabelText("Answer in progress", undefined, { timeout: 5000 });
      expect(draft).toHaveTextContent("Mitochondria make ATP");
      expect(draft).not.toHaveTextContent("[1]");
      expect(screen.getByText("Sources are checked when the answer finishes.")).toBeInTheDocument();
      await userEvent.click(screen.getByRole("button", { name: "Stop" }));
      expect(await screen.findByText(/Stopped\. That answer was not saved/)).toBeInTheDocument();
      expect(screen.queryByLabelText("Answer in progress")).not.toBeInTheDocument();
      expect(screen.getByRole("button", { name: "Send" })).toBeInTheDocument();
      expect(api.count(STREAM)).toBe(1);
    });

    it("replaces the draft with the checked final message", async () => {
      mockApi({
        ...base,
        ...convRoutes,
        [STREAM]: () =>
          streamed(
            { user_message: msg({ role: "user", content: "q" }), assistant_message: msg({ content: "Mitochondria make ATP [1].", basis: "grounded", sources: [{ ref: 1, score: 0.03, chunk }] }), dropped_citations: 0 },
            ["Mitochondria make ", "ATP [1] and [9]."],
          ),
        [`GET /assistant/conversations/${CONV}`]: () => ({
          body: { conversation: { id: CONV, title: "t", updated_at: "t" }, messages: [msg({ id: "66666666-6666-4666-8666-666666666666", role: "user", content: "q" }), msg({ content: "Mitochondria make ATP [1].", basis: "grounded", sources: [{ ref: 1, score: 0.03, chunk }] })] },
        }),
      });
      renderAt("/assistant");
      await userEvent.type(await screen.findByLabelText("Your question", undefined, { timeout: 5000 }), "q{Enter}");
      expect(await screen.findByRole("button", { name: "Show source 1" }, { timeout: 5000 })).toBeInTheDocument();
      await waitFor(() => expect(screen.queryByLabelText("Answer in progress")).not.toBeInTheDocument(), { timeout: 5000 });
      expect(screen.queryByText(/\[9\]/)).not.toBeInTheDocument();
    });

    it("shows a provider failure from the stream, keeps the question and offers to try again", async () => {
      mockApi({ ...base, ...convRoutes, [STREAM]: () => ({ sse: [ev("start", { user_message: msg({ role: "user", content: "q" }) }), ev("delta", { text: "half an ans" }), ev("error", { code: "ai_busy", message: "the AI provider is busy; try again in a minute" })] }) });
      renderAt("/assistant");
      const box = await screen.findByLabelText("Your question", undefined, { timeout: 5000 });
      await userEvent.type(box, "keep me{Enter}");
      expect(await screen.findByText("the AI provider is busy; try again in a minute", undefined, { timeout: 5000 })).toBeInTheDocument();
      expect(box).toHaveValue("keep me");
      expect(screen.queryByLabelText("Answer in progress")).not.toBeInTheDocument();
    });

    it("treats a stream that ends without a final message as a failure", async () => {
      mockApi({ ...base, ...convRoutes, [STREAM]: () => ({ sse: [ev("start", { user_message: msg({ role: "user", content: "q" }) }), ev("delta", { text: "cut" })] }) });
      renderAt("/assistant");
      await userEvent.type(await screen.findByLabelText("Your question", undefined, { timeout: 5000 }), "q{Enter}");
      expect(await screen.findByText(/cut off before it finished/, undefined, { timeout: 5000 })).toBeInTheDocument();
    });
  });

  describe("proposed actions", () => {
    const ACT = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa";
    const NAV = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb";
    const action = (over: object = {}) => ({
      id: ACT,
      kind: "create_assignment",
      summary: "Add assignment “DBMS lab record” for Database Systems, due Sun 27 Dec 2026, 14:29 (UTC+00:00)",
      fields: [{ label: "Subject", value: "Database Systems" }, { label: "Title", value: "DBMS lab record" }],
      status: "proposed",
      from_documents: false,
      expires_at: "2026-12-24T12:00:00Z",
      ...over,
    });
    const open = (actions: object[]) =>
      mockApi({
        ...base,
        "GET /assistant/conversations": () => ({ body: { items: [{ id: CONV, title: "Plan", updated_at: new Date().toISOString() }] } }),
        [`GET /assistant/conversations/${CONV}`]: () => ({
          body: { conversation: { id: CONV, title: "Plan", updated_at: "t" }, messages: [msg({ content: "I've prepared this for you.", basis: "action", actions })] },
        }),
        [`POST /assistant/actions/${ACT}/confirm`]: () => ({ body: action({ status: "confirmed" }) }),
        [`POST /assistant/actions/${ACT}/cancel`]: () => ({ body: action({ status: "cancelled" }) }),
      });
    const openChat = async () => {
      renderAt("/assistant");
      await userEvent.click(await screen.findByRole("button", { name: "History" }, { timeout: 5000 }));
      await userEvent.click(await screen.findByRole("button", { name: "Plan" }, { timeout: 5000 }));
    };

    it("shows the exact fields and changes nothing until Confirm is pressed", async () => {
      const api = open([action()]);
      await openChat();
      const card = within(await screen.findByRole("region", { name: /Proposed action: Add assignment/ }, { timeout: 5000 }));
      expect(card.getByText("Waiting for your confirmation")).toBeInTheDocument();
      expect(card.getByText("Database Systems")).toBeInTheDocument();
      expect(screen.getByText("Proposed for you to confirm")).toBeInTheDocument();
      expect(api.count(`POST /assistant/actions/${ACT}/confirm`)).toBe(0);
      await userEvent.click(card.getByRole("button", { name: "Confirm" }));
      expect(await card.findByText(/Done\. It was added/, undefined, { timeout: 5000 })).toBeInTheDocument();
      expect(card.queryByRole("button", { name: "Confirm" })).not.toBeInTheDocument();
      expect(api.count(`POST /assistant/actions/${ACT}/confirm`)).toBe(1);
    });

    it("Cancel leaves everything as it was", async () => {
      open([action()]);
      await openChat();
      const card = within(await screen.findByRole("region", { name: /Proposed action/ }, { timeout: 5000 }));
      await userEvent.click(card.getByRole("button", { name: "Cancel" }));
      expect(await card.findByText(/Cancelled\. Nothing was changed/, undefined, { timeout: 5000 })).toBeInTheDocument();
    });

    it("warns when the proposal was made while reading documents, and says plainly when it was refused", async () => {
      mockApiWithFailure();
      function mockApiWithFailure() {
        mockApi({
          ...base,
          "GET /assistant/conversations": () => ({ body: { items: [{ id: CONV, title: "Plan", updated_at: new Date().toISOString() }] } }),
          [`GET /assistant/conversations/${CONV}`]: () => ({
            body: { conversation: { id: CONV, title: "Plan", updated_at: "t" }, messages: [msg({ content: "ok", basis: "action", actions: [action({ from_documents: true })] })] },
          }),
          [`POST /assistant/actions/${ACT}/confirm`]: () => ({ body: action({ status: "failed", error: "choose one of your subjects" }) }),
        });
      }
      await openChat();
      const card = within(await screen.findByRole("region", { name: /Proposed action/ }, { timeout: 5000 }));
      expect(card.getByText(/used your documents\. Check every detail/)).toBeInTheDocument();
      await userEvent.click(card.getByRole("button", { name: "Confirm" }));
      expect(await card.findByText(/Not done: choose one of your subjects\. Nothing was changed/, undefined, { timeout: 5000 })).toBeInTheDocument();
    });

    it("renders a navigate proposal as a link, with nothing to confirm", async () => {
      open([action({ id: NAV, kind: "navigate", summary: "Open PracticeLab", to: "/practice", status: "info", fields: [{ label: "Page", value: "PracticeLab" }] })]);
      await openChat();
      const link = await screen.findByRole("link", { name: /Open PracticeLab →/ }, { timeout: 5000 });
      expect(link).toHaveAttribute("href", "/practice");
      expect(screen.queryByRole("button", { name: "Confirm" })).not.toBeInTheDocument();
    });
  });
});
