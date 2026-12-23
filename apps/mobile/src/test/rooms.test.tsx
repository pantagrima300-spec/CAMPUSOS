import { act, fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import * as SecureStore from "expo-secure-store";
import { AuthProvider } from "../features/auth/AuthProvider";
import { RootNavigator } from "../navigation/RootNavigator";
import { mockApi, type Route } from "./mockApi";

const ME = "u1";
const user = { id: ME, email: "sam@example.com", display_name: "Sam" };
const session = { user, access_token: "acc", expires_in: 900, refresh_token: "ref-2" };
const profile = {
  user,
  workspace: { university: { id: "u", name: "Graphic Era University" }, department: null, programme: null, semester: 4, academic_year: "2025-26" },
};
const RID = "44444444-4444-4444-8444-444444444444";
const asha = { id: "99999999-9999-4999-8999-999999999999", display_name: "Asha" };
const room = (over: object = {}) => ({
  id: RID, title: "Algo night", goal: "Finish unit 3", subject_label: "Algorithms", visibility: "private", status: "open", my_role: "member", member_count: 2,
  owner: asha, invite_code: null, last_seq: 7, created_at: "2026-03-02T09:00:00Z", ...over,
});
const members = [
  { user_id: asha.id, display_name: "Asha", role: "owner", joined_at: "t", online: true },
  { user_id: ME, display_name: "Sam", role: "member", joined_at: "t", online: true },
];
const idle = { phase: "focus", status: "idle", duration_seconds: 0, remaining_seconds: 0, ends_at: null, server_time: new Date().toISOString() };
const detail = (r = room(), timer: object = idle) => ({ room: r, members, timer });
const msg = (id: string, seq: number, content: string) => ({ id, seq, sender_id: asha.id, sender_name: "Asha", content, created_at: "2026-03-02T09:00:00Z" });

const base: Record<string, Route> = {
  "POST /auth/refresh": () => ({ body: session }),
  "GET /me": () => ({ body: profile }),
  "GET /health": () => ({ body: { status: "ok", version: "t" } }),
  "GET /rooms": () => ({ body: { items: [room()] } }),
  "GET /rooms/discover": () => ({ body: { items: [] } }),
  "GET /blocks": () => ({ body: { items: [] } }),
};
const roomRoutes = (over: Record<string, Route> = {}): Record<string, Route> => ({
  ...base,
  [`GET /rooms/${RID}`]: () => ({ body: detail() }),
  [`GET /rooms/${RID}/messages`]: () => ({ body: { items: [msg("66666666-6666-4666-8666-666666666666", 5, "Welcome!")], has_more: false } }),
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
  constructor(readonly url: string) {
    FakeWebSocket.all.push(this);
  }
  close() {}
  async push(o: object) {
    await act(async () => this.onmessage?.({ data: JSON.stringify(o) }));
  }
  async drop(code: number) {
    await act(async () => this.onclose?.({ code }));
  }
}

beforeEach(() => {
  FakeWebSocket.all = [];
  (global as unknown as { WebSocket: unknown }).WebSocket = FakeWebSocket;
});

async function open(routes: Record<string, Route>, target: "list" | "room") {
  await SecureStore.setItemAsync("campusos.refresh_token", "ref-1");
  const api = mockApi({ ...base, ...routes });
  await render(
    <AuthProvider>
      <RootNavigator />
    </AuthProvider>,
  );
  await fireEvent.press(await screen.findByRole("button", { name: "Open Rooms" }));
  if (target === "room") await fireEvent.press(await screen.findByRole("button", { name: "Open Algo night" }));
  return api;
}
const socket = async () => {
  await waitFor(() => expect(FakeWebSocket.all.length).toBeGreaterThan(0));
  return FakeWebSocket.all[FakeWebSocket.all.length - 1]!;
};

describe("Rooms list", () => {
  it("shows my rooms and joins an open room from discovery", async () => {
    const other = "55555555-5555-4555-8555-555555555555";
    const api = await open({
      ...roomRoutes({
        "GET /rooms/discover": () => ({ body: { items: [{ id: other, title: "OS revision", goal: "Scheduling", subject_label: "OS", member_count: 3, owner: asha }] } }),
        [`POST /rooms/${other}/join`]: () => ({ body: detail(room({ id: other })) }), [`GET /rooms/${other}`]: () => ({ body: detail(room({ id: other })) }), [`GET /rooms/${other}/messages`]: () => ({ body: { items: [], has_more: false } }), [`GET /rooms/${other}/tasks`]: () => ({ body: { items: [] } }), [`GET /rooms/${other}/resources`]: () => ({ body: { items: [] } }), [`POST /rooms/${other}/ticket`]: () => ({ body: { ticket: "t", expires_in: 30 } }) }),
    }, "list");
    expect(await screen.findByText("Algo night")).toBeTruthy();
    await fireEvent.press(await screen.findByRole("button", { name: "Join OS revision" }));
    await waitFor(() => expect(api.count(`POST /rooms/${other}/join`)).toBe(1));
  });

  it("validates a new room and a short code on the device, sending nothing", async () => {
    const api = await open({}, "list");
    await fireEvent.press(await screen.findByRole("button", { name: "Create room" }));
    expect(await screen.findByText("Enter a title")).toBeTruthy();
    await fireEvent.changeText(screen.getByLabelText("Invite code"), "short");
    await fireEvent.press(screen.getByRole("button", { name: "Join room" }));
    expect(await screen.findByText("Enter the 10-character code you were given")).toBeTruthy();
    expect(api.count("POST /rooms")).toBe(0);
    expect(api.count("POST /rooms/join")).toBe(0);
  });

  it("normalises a pasted code and explains a wrong one without revealing anything", async () => {
    const api = await open({ "POST /rooms/join": () => ({ status: 404, body: { error: { code: "not_found", message: "not found" } } }) }, "list");
    await fireEvent.changeText(await screen.findByLabelText("Invite code"), " abcde-fghjk ");
    await fireEvent.press(screen.getByRole("button", { name: "Join room" }));
    expect(await screen.findByText(/That code did not match an open room/)).toBeTruthy();
    expect(api.body("POST /rooms/join")).toEqual({ invite_code: "ABCDEFGHJK" });
  });
});

describe("Room", () => {
  it("connects with a one-time ticket from the room's last sequence and shows history", async () => {
    await open(roomRoutes(), "room");
    expect(await screen.findByText("Welcome!")).toBeTruthy();
    const ws = await socket();
    expect(ws.url).toContain(`/api/v1/rooms/${RID}/events?ticket=tk1&after=7`);
    expect(ws.url).not.toMatch(/Bearer|access/i);
    await ws.push({ seq: 0, type: "ready" });
    expect(await screen.findByText("Live")).toBeTruthy();
  });

  it("shows a live message once even if replayed, and removes a deleted one", async () => {
    await open(roomRoutes(), "room");
    await screen.findByText("Welcome!");
    const ws = await socket();
    await ws.push({ seq: 0, type: "ready" });
    const ev = { seq: 8, type: "message.created", payload: msg("m2", 8, "Anyone up for trees?") };
    await ws.push(ev);
    await ws.push(ev);
    expect(await screen.findAllByText("Anyone up for trees?")).toHaveLength(1);
    await ws.push({ seq: 9, type: "message.deleted", payload: { id: "m2" } });
    await waitFor(() => expect(screen.queryByText("Anyone up for trees?")).toBeNull());
  });

  it("renders the server's timer for everyone and hides controls from members", async () => {
    const ends = new Date(Date.now() + 25 * 60_000).toISOString();
    const running = { phase: "focus", status: "running", duration_seconds: 1500, remaining_seconds: 1500, ends_at: ends, server_time: new Date().toISOString() };
    await open(roomRoutes({ [`GET /rooms/${RID}`]: () => ({ body: detail(room(), running) }) }), "room");
    expect(await screen.findByText("Focus time left")).toBeTruthy();
    expect(screen.getByRole("timer").props.accessibilityLabel).toMatch(/^2[45]:\d\d remaining$/);
    expect(screen.queryByRole("button", { name: "Focus 25" })).toBeNull();
    const ws = await socket();
    await ws.push({ seq: 8, type: "timer.updated", payload: { ...running, status: "paused", remaining_seconds: 600, ends_at: null } });
    expect(await screen.findByText("Focus paused")).toBeTruthy();
    expect(screen.getByRole("timer").props.accessibilityLabel).toBe("10:00 remaining");
  });

  it("gives a moderator the timer buttons and the invite code", async () => {
    const api = await open(roomRoutes({
      [`GET /rooms/${RID}`]: () => ({ body: detail(room({ my_role: "owner", invite_code: "ABCDEFGHJK" })) }),
      [`POST /rooms/${RID}/timer`]: () => ({ body: { ...idle, status: "running", remaining_seconds: 1500, duration_seconds: 1500, ends_at: new Date(Date.now() + 1500_000).toISOString() } }),
    }), "room");
    await fireEvent.press(await screen.findByRole("button", { name: "Focus 25" }));
    await waitFor(() => expect(api.count(`POST /rooms/${RID}/timer`)).toBe(1));
    expect(api.body(`POST /rooms/${RID}/timer`)).toEqual({ action: "start", phase: "focus", minutes: 25 });
    expect(screen.getByLabelText("Invite code")).toBeTruthy();
  });

  it("refuses unsafe links and empty messages on the device", async () => {
    const api = await open(roomRoutes(), "room");
    await fireEvent.changeText(await screen.findByLabelText("Link title"), "Evil");
    await fireEvent.changeText(screen.getByLabelText("Link (https://…)"), "javascript:alert(1)");
    await fireEvent.press(screen.getByRole("button", { name: "Add link" }));
    expect(await screen.findByText(/Enter a full http or https link/)).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Send" }));
    expect(await screen.findByText("Write a message")).toBeTruthy();
    expect(api.count(`POST /rooms/${RID}/resources`)).toBe(0);
    expect(api.count(`POST /rooms/${RID}/messages`)).toBe(0);
  });

  it("sends a trimmed message and shows it", async () => {
    const api = await open(roomRoutes({ [`POST /rooms/${RID}/messages`]: () => ({ status: 201, body: { ...msg("m9", 9, "Hello"), sender_id: ME, sender_name: "Sam" } }) }), "room");
    await fireEvent.changeText(await screen.findByLabelText("Message"), "  Hello  ");
    await fireEvent.press(screen.getByRole("button", { name: "Send" }));
    expect(await screen.findByText("Hello")).toBeTruthy();
    expect(api.body(`POST /rooms/${RID}/messages`)).toEqual({ content: "Hello" });
  });

  it("reports a message to the room's moderators", async () => {
    const api = await open(roomRoutes({ [`POST /rooms/${RID}/reports`]: () => ({ status: 201, body: { status: "received" } }) }), "room");
    await fireEvent.press(await screen.findByRole("link", { name: "Report message from Asha" }));
    await fireEvent.changeText(await screen.findByLabelText("What is wrong?"), "Off-topic spam");
    await fireEvent.press(screen.getByRole("button", { name: "Send report" }));
    await waitFor(() => expect(api.count(`POST /rooms/${RID}/reports`)).toBe(1));
    expect(api.body(`POST /rooms/${RID}/reports`)).toEqual({ target_type: "message", target_id: "66666666-6666-4666-8666-666666666666", reason: "Off-topic spam" });
    expect(await screen.findByText(/moderators will see your report/)).toBeTruthy();
  });

  it("blocks a member and reloads the chat", async () => {
    const api = await open(roomRoutes({ [`PUT /blocks/${asha.id}`]: () => ({ status: 204 }) }), "room");
    await fireEvent.press(await screen.findByRole("link", { name: "Block Asha" }));
    await waitFor(() => expect(api.count(`PUT /blocks/${asha.id}`)).toBe(1));
    await waitFor(() => expect(api.count(`GET /rooms/${RID}/messages`)).toBeGreaterThan(1));
  });

  it("returns to the rooms list when the server rejects the socket (removed)", async () => {
    await open(roomRoutes(), "room");
    await screen.findByText("Welcome!");
    const ws = await socket();
    await ws.push({ seq: 0, type: "ready" });
    await ws.drop(1008);
    expect(await screen.findByText("Your rooms")).toBeTruthy();
  });

  it("reconnects after a dropped connection and resumes from the last event", async () => {
    await open(roomRoutes(), "room");
    await screen.findByText("Welcome!");
    const first = await socket();
    await first.push({ seq: 0, type: "ready" });
    await first.push({ seq: 8, type: "tasks.changed" });
    await first.drop(1006);
    expect(await screen.findByText(/Connection lost/)).toBeTruthy();
    await waitFor(() => expect(FakeWebSocket.all.length).toBe(2), { timeout: 3000 });
    expect(FakeWebSocket.all[1]!.url).toContain("after=8");
  });

  it("shows a closed room as read-only", async () => {
    await open(roomRoutes({ [`GET /rooms/${RID}`]: () => ({ body: detail(room({ status: "closed" })) }) }), "room");
    expect(await screen.findByText(/This room is closed/)).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Send" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Add task" })).toBeNull();
  });
});
