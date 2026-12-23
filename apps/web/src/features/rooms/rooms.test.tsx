import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router-dom";
import { afterEach, describe, expect, it, vi } from "vitest";
import App from "../../App";
import { setSession } from "../../lib/session";
import { mockApi, session } from "../../test/mockApi";
import { AuthProvider } from "../auth/AuthProvider";

const ME = session().user.id; // u1
const RID = "44444444-4444-4444-8444-444444444444";
const profile = {
  user: session().user,
  workspace: { university: { id: "u", name: "Graphic Era University" }, department: null, programme: null, semester: 4, academic_year: "2025-26" },
};
const person = { id: "99999999-9999-4999-8999-999999999999", display_name: "Asha" };
const room = (over: object = {}) => ({
  id: RID, title: "Algo night", goal: "Finish unit 3", subject_label: "Algorithms", visibility: "private", status: "open", my_role: "member", member_count: 2,
  owner: person, invite_code: null, last_seq: 7, created_at: "2026-03-02T09:00:00Z", ...over,
});
const members = [
  { user_id: person.id, display_name: "Asha", role: "owner", joined_at: "t", online: true },
  { user_id: ME, display_name: "Sam", role: "member", joined_at: "t", online: true },
];
const idle = { phase: "focus", status: "idle", duration_seconds: 0, remaining_seconds: 0, ends_at: null, server_time: new Date().toISOString() };
const detail = (r = room(), timer: object = idle) => ({ room: r, members, timer });
const msg = (id: string, seq: number, content: string, from = person) => ({ id, seq, sender_id: from.id, sender_name: from.display_name, content, created_at: "2026-03-02T09:00:00Z" });

const base = {
  "POST /auth/refresh": () => ({ body: session() }),
  "GET /me": () => ({ body: profile }),
  "GET /blocks": () => ({ body: { items: [] } }),
};
const roomRoutes = (over: Record<string, () => { status?: number; body?: unknown }> = {}) => ({
  ...base,
  [`GET /rooms/${RID}`]: () => ({ body: detail() }),
  [`GET /rooms/${RID}/messages`]: () => ({ body: { items: [msg("m1", 5, "Welcome!")], has_more: false } }),
  [`GET /rooms/${RID}/tasks`]: () => ({ body: { items: [] } }),
  [`GET /rooms/${RID}/resources`]: () => ({ body: { items: [] } }),
  [`POST /rooms/${RID}/ticket`]: () => ({ body: { ticket: "tk1", expires_in: 30 } }),
  ...over,
});

class FakeWebSocket {
  static all: FakeWebSocket[] = [];
  onopen: ((e: unknown) => void) | null = null;
  onmessage: ((e: { data: unknown }) => void) | null = null;
  onclose: ((e: { code?: number }) => void) | null = null;
  onerror: ((e: unknown) => void) | null = null;
  closed = false;
  constructor(readonly url: string) {
    FakeWebSocket.all.push(this);
  }
  close() {
    this.closed = true;
  }
  push(o: object) {
    act(() => this.onmessage?.({ data: JSON.stringify(o) }));
  }
  drop(code: number) {
    act(() => this.onclose?.({ code }));
  }
}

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
  FakeWebSocket.all = [];
});
const socket = async () => {
  await waitFor(() => expect(FakeWebSocket.all.length).toBeGreaterThan(0));
  return FakeWebSocket.all[FakeWebSocket.all.length - 1]!;
};

describe("Rooms list", () => {
  it("lists my rooms and discoverable ones, and joins an open room", async () => {
    const api = mockApi({
      ...base,
      "GET /rooms": () => ({ body: { items: [room()] } }),
      "GET /rooms/discover": () => ({ body: { items: [{ id: "55555555-5555-4555-8555-555555555555", title: "OS revision", goal: "Scheduling", subject_label: "OS", member_count: 3, owner: person }] } }),
      "POST /rooms/55555555-5555-4555-8555-555555555555/join": () => ({ body: detail(room({ id: "55555555-5555-4555-8555-555555555555" })) }),
      "GET /rooms/55555555-5555-4555-8555-555555555555": () => ({ body: detail(room({ id: "55555555-5555-4555-8555-555555555555" })) }),
    });
    vi.stubGlobal("WebSocket", FakeWebSocket);
    renderAt("/rooms");
    expect(await screen.findByRole("link", { name: "Algo night" }, { timeout: 5000 })).toBeInTheDocument();
    expect(await screen.findByText("OS revision")).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Join OS revision" }));
    await waitFor(() => expect(api.count("POST /rooms/55555555-5555-4555-8555-555555555555/join")).toBe(1));
  });

  it("validates a new room on the device and sends nothing", async () => {
    const api = mockApi({ ...base, "GET /rooms": () => ({ body: { items: [] } }), "GET /rooms/discover": () => ({ body: { items: [] } }) });
    renderAt("/rooms");
    await userEvent.click(await screen.findByRole("button", { name: "Create room" }));
    expect(await screen.findByText("Enter a title")).toBeInTheDocument();
    expect(api.count("POST /rooms")).toBe(0);
  });

  it("normalises a pasted invite code and explains a wrong one without revealing anything", async () => {
    const api = mockApi({
      ...base,
      "GET /rooms": () => ({ body: { items: [] } }),
      "GET /rooms/discover": () => ({ body: { items: [] } }),
      "POST /rooms/join": () => ({ status: 404, body: { error: { code: "not_found", message: "not found" } } }),
    });
    renderAt("/rooms");
    const field = await screen.findByLabelText("Invite code");
    await userEvent.type(field, "short");
    await userEvent.click(screen.getByRole("button", { name: "Join room" }));
    expect(await screen.findByText("Enter the 10-character code you were given")).toBeInTheDocument();
    expect(api.count("POST /rooms/join")).toBe(0);
    await userEvent.clear(field);
    await userEvent.type(field, " abcde-fghjk ");
    await userEvent.click(screen.getByRole("button", { name: "Join room" }));
    expect(await screen.findByText(/That code did not match an open room/)).toBeInTheDocument();
    expect(api.calls.find((c) => c.key === "POST /rooms/join")?.body).toEqual({ invite_code: "ABCDEFGHJK" });
  });
});

describe("Room page", () => {
  it("connects with a one-time ticket from the room's last sequence and shows history", async () => {
    mockApi(roomRoutes());
    vi.stubGlobal("WebSocket", FakeWebSocket);
    renderAt(`/rooms/${RID}`);
    expect(await screen.findByText("Welcome!")).toBeInTheDocument();
    const ws = await socket();
    expect(ws.url).toContain(`/api/v1/rooms/${RID}/events?ticket=tk1&after=7`);
    expect(ws.url).not.toMatch(/token|Bearer/i);
    ws.push({ seq: 0, type: "ready" });
    expect(await screen.findByText("Live")).toBeInTheDocument();
  });

  it("shows a chat message that arrives over the socket, once, even if replayed", async () => {
    mockApi(roomRoutes());
    vi.stubGlobal("WebSocket", FakeWebSocket);
    renderAt(`/rooms/${RID}`);
    await screen.findByText("Welcome!");
    const ws = await socket();
    ws.push({ seq: 0, type: "ready" });
    const ev = { seq: 8, type: "message.created", payload: msg("m2", 8, "Anyone up for trees?") };
    ws.push(ev);
    ws.push(ev);
    expect(await screen.findAllByText("Anyone up for trees?")).toHaveLength(1);
    ws.push({ seq: 9, type: "message.deleted", payload: { id: "m2" } });
    await waitFor(() => expect(screen.queryByText("Anyone up for trees?")).not.toBeInTheDocument());
  });

  it("renders the server's timer and lets only moderators control it", async () => {
    const ends = new Date(Date.now() + 25 * 60_000).toISOString();
    const running = { phase: "focus", status: "running", duration_seconds: 1500, remaining_seconds: 1500, ends_at: ends, server_time: new Date().toISOString() };
    mockApi(roomRoutes({ [`GET /rooms/${RID}`]: () => ({ body: detail(room(), running) }) }));
    vi.stubGlobal("WebSocket", FakeWebSocket);
    renderAt(`/rooms/${RID}`);
    const timer = await screen.findByRole("timer");
    expect(timer.textContent).toMatch(/^2[45]:\d\d$/);
    expect(screen.getByText("Focus time left")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Focus 25" })).not.toBeInTheDocument();
    expect(screen.getByText(/Only the owner and moderators control the timer/)).toBeInTheDocument();
    // a pause pushed by the server freezes it for everyone
    const ws = await socket();
    ws.push({ seq: 8, type: "timer.updated", payload: { ...running, status: "paused", remaining_seconds: 600, ends_at: null } });
    expect(await screen.findByText("Focus paused")).toBeInTheDocument();
    expect(screen.getByRole("timer").textContent).toBe("10:00");
  });

  it("gives a moderator the timer buttons and sends the chosen action", async () => {
    const api = mockApi(roomRoutes({
      [`GET /rooms/${RID}`]: () => ({ body: detail(room({ my_role: "owner", invite_code: "ABCDEFGHJK" })) }),
      [`POST /rooms/${RID}/timer`]: () => ({ body: { ...idle, status: "running", remaining_seconds: 1500, duration_seconds: 1500, ends_at: new Date(Date.now() + 1500_000).toISOString() } }),
    }));
    vi.stubGlobal("WebSocket", FakeWebSocket);
    renderAt(`/rooms/${RID}`);
    await userEvent.click(await screen.findByRole("button", { name: "Focus 25" }));
    await waitFor(() => expect(api.count(`POST /rooms/${RID}/timer`)).toBe(1));
    expect(api.calls.find((c) => c.key === `POST /rooms/${RID}/timer`)?.body).toEqual({ action: "start", phase: "focus", minutes: 25 });
    expect(await screen.findByLabelText("Invite code")).toHaveTextContent("ABCDEFGHJK");
  });

  it("refuses unsafe links on the device", async () => {
    const api = mockApi(roomRoutes());
    vi.stubGlobal("WebSocket", FakeWebSocket);
    renderAt(`/rooms/${RID}`);
    const form = await screen.findByRole("form", { name: "Add a link" });
    await userEvent.type(within(form).getByLabelText("Link title"), "Evil");
    await userEvent.type(within(form).getByLabelText("Link (https://…)"), "javascript:alert(1)");
    await userEvent.click(within(form).getByRole("button", { name: "Add link" }));
    expect(await screen.findByText(/Enter a full http or https link/)).toBeInTheDocument();
    expect(api.count(`POST /rooms/${RID}/resources`)).toBe(0);
  });

  it("sends a message and trims it, and refuses an empty one without calling the API", async () => {
    const api = mockApi(roomRoutes({ [`POST /rooms/${RID}/messages`]: () => ({ status: 201, body: msg("m9", 9, "Hello", { id: ME, display_name: "Sam" }) }) }));
    vi.stubGlobal("WebSocket", FakeWebSocket);
    renderAt(`/rooms/${RID}`);
    await userEvent.click(await screen.findByRole("button", { name: "Send" }));
    expect(await screen.findByText("Write a message")).toBeInTheDocument();
    expect(api.count(`POST /rooms/${RID}/messages`)).toBe(0);
    await userEvent.type(screen.getByLabelText("Message"), "  Hello  ");
    await userEvent.click(screen.getByRole("button", { name: "Send" }));
    expect(await screen.findByText("Hello")).toBeInTheDocument();
    expect(api.calls.find((c) => c.key === `POST /rooms/${RID}/messages`)?.body).toEqual({ content: "Hello" });
  });

  it("leaves the room page when the server rejects the socket (removed)", async () => {
    mockApi({ ...roomRoutes(), "GET /rooms": () => ({ body: { items: [] } }), "GET /rooms/discover": () => ({ body: { items: [] } }) });
    vi.stubGlobal("WebSocket", FakeWebSocket);
    renderAt(`/rooms/${RID}`);
    await screen.findByText("Welcome!");
    const ws = await socket();
    ws.push({ seq: 0, type: "ready" });
    ws.drop(1008);
    expect(await screen.findByRole("heading", { name: "Study Rooms" })).toBeInTheDocument();
  });

  it("reconnects after a dropped connection and resumes from the last event", async () => {
    mockApi(roomRoutes());
    vi.stubGlobal("WebSocket", FakeWebSocket);
    renderAt(`/rooms/${RID}`);
    await screen.findByText("Welcome!");
    const first = await socket();
    first.push({ seq: 0, type: "ready" });
    first.push({ seq: 8, type: "tasks.changed" });
    first.drop(1006);
    expect(await screen.findByText(/Connection lost/)).toBeInTheDocument();
    await waitFor(() => expect(FakeWebSocket.all.length).toBe(2), { timeout: 3000 });
    expect(FakeWebSocket.all[1]!.url).toContain("after=8");
  });

  it("shows a closed room as read-only", async () => {
    mockApi(roomRoutes({ [`GET /rooms/${RID}`]: () => ({ body: detail(room({ status: "closed" })) }) }));
    vi.stubGlobal("WebSocket", FakeWebSocket);
    renderAt(`/rooms/${RID}`);
    expect(await screen.findByText(/This room is closed/)).toBeInTheDocument();
    expect(screen.queryByRole("form", { name: "Send a message" })).not.toBeInTheDocument();
    expect(screen.queryByRole("form", { name: "Add a task" })).not.toBeInTheDocument();
  });

  it("explains when you are not a member", async () => {
    mockApi({ ...base, [`GET /rooms/${RID}`]: () => ({ status: 404, body: { error: { code: "not_found", message: "not found" } } }) });
    renderAt(`/rooms/${RID}`);
    expect(await screen.findByText(/does not exist, or you are not a member/)).toBeInTheDocument();
  });
});
