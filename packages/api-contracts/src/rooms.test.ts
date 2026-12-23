import { describe, expect, it, vi } from "vitest";
import { RoomConnection, asDeletedMessageId, asMessage, asTimer, roomSocketUrl, type SocketLike } from "./roomConnection";
import {
  clock,
  clockOffsetMs,
  isSafeHttpUrl,
  joinCodeSchema,
  mergeMessages,
  messageInputSchema,
  remainingSeconds,
  resourceInputSchema,
  roomInputSchema,
  taskInputSchema,
  timerActionSchema,
  timerLabel,
  type Timer,
} from "./rooms";

const running = (endsAt: string, serverTime: string): Timer => ({ phase: "focus", status: "running", duration_seconds: 1500, remaining_seconds: 1500, ends_at: endsAt, server_time: serverTime });

describe("room input schemas", () => {
  it("normalises and bounds a room", () => {
    const ok = roomInputSchema.parse({ title: "  Algo   night ", goal: " ", subject_label: "", visibility: "private" });
    expect(ok.title).toBe("Algo night");
    expect(roomInputSchema.safeParse({ title: "", goal: "", subject_label: "", visibility: "private" }).success).toBe(false);
    expect(roomInputSchema.safeParse({ title: "x".repeat(101), goal: "", subject_label: "", visibility: "private" }).success).toBe(false);
    expect(roomInputSchema.safeParse({ title: "x", goal: "", subject_label: "", visibility: "public" }).success).toBe(false);
  });

  it("accepts a sloppily pasted invite code and rejects look-alike characters", () => {
    expect(joinCodeSchema.parse({ invite_code: " abcde-fghjk " }).invite_code).toBe("ABCDEFGHJK");
    expect(joinCodeSchema.safeParse({ invite_code: "ABCDEFGHJ0" }).success).toBe(false);
    expect(joinCodeSchema.safeParse({ invite_code: "SHORT" }).success).toBe(false);
  });

  it("limits messages and tasks", () => {
    expect(messageInputSchema.safeParse({ content: "   " }).success).toBe(false);
    expect(messageInputSchema.parse({ content: "  hi " }).content).toBe("hi");
    expect(messageInputSchema.safeParse({ content: "x".repeat(2001) }).success).toBe(false);
    expect(taskInputSchema.safeParse({ title: "", assigned_to: null }).success).toBe(false);
    expect(taskInputSchema.safeParse({ title: "Read", assigned_to: "not-an-id" }).success).toBe(false);
  });

  it("only allows http and https links without credentials", () => {
    for (const u of ["https://example.com/a?b=c", "http://example.com"]) expect(isSafeHttpUrl(u)).toBe(true);
    for (const u of ["javascript:alert(1)", "data:text/html,x", "file:///etc/passwd", "ftp://x.test", "//x.test", "https://u:p@x.test", "example.com", ""]) expect(isSafeHttpUrl(u)).toBe(false);
    expect(resourceInputSchema.safeParse({ title: "Notes", url: "javascript:alert(1)" }).success).toBe(false);
  });

  it("validates timer actions", () => {
    expect(timerActionSchema.safeParse({ action: "start", phase: "focus", minutes: 25 }).success).toBe(true);
    expect(timerActionSchema.safeParse({ action: "start", phase: "focus", minutes: 0 }).success).toBe(false);
    expect(timerActionSchema.safeParse({ action: "start", phase: "nap", minutes: 5 }).success).toBe(false);
    expect(timerActionSchema.safeParse({ action: "pause" }).success).toBe(true);
    expect(timerActionSchema.safeParse({ action: "explode" }).success).toBe(false);
  });
});

describe("timer maths", () => {
  it("counts down to the server's deadline, correcting for a wrong device clock", () => {
    const serverNow = Date.parse("2026-03-02T09:00:00Z");
    const deviceNow = serverNow - 5 * 60_000; // device is 5 minutes slow
    const t = running("2026-03-02T09:25:00Z", "2026-03-02T09:00:00Z");
    const off = clockOffsetMs(t.server_time, deviceNow);
    expect(remainingSeconds(t, off, deviceNow)).toBe(1500);
    expect(remainingSeconds(t, off, deviceNow + 60_000)).toBe(1440);
    expect(remainingSeconds(t, off, deviceNow + 1500_000)).toBe(0);
    expect(remainingSeconds(t, off, deviceNow + 99_999_000)).toBe(0); // never negative
  });

  it("does not move while paused, idle or finished", () => {
    const base = { phase: "focus", duration_seconds: 60, ends_at: null, server_time: "2026-03-02T09:00:00Z" } as const;
    expect(remainingSeconds({ ...base, status: "paused", remaining_seconds: 42 }, 0, 1e15)).toBe(42);
    expect(remainingSeconds({ ...base, status: "idle", remaining_seconds: 0 }, 0, 1e15)).toBe(0);
    expect(remainingSeconds({ ...base, status: "finished", remaining_seconds: 0 }, 0, 1e15)).toBe(0);
  });

  it("formats clocks and labels", () => {
    expect(clock(1500)).toBe("25:00");
    expect(clock(249)).toBe("04:09");
    expect(clock(3900)).toBe("1:05:00");
    expect(clock(-5)).toBe("00:00");
    const t = running("2026-03-02T09:25:00Z", "2026-03-02T09:00:00Z");
    expect(timerLabel(t, 10)).toBe("Focus time left");
    expect(timerLabel(t, 0)).toBe("Focus finished");
    expect(timerLabel({ ...t, status: "paused", phase: "break" }, 10)).toBe("Break paused");
  });
});

describe("mergeMessages", () => {
  const m = (id: string, seq: number) => ({ id, seq, sender_id: null, sender_name: "A", content: id, created_at: "x" });
  it("dedupes by id and orders by seq", () => {
    const out = mergeMessages([m("b", 2), m("a", 1)], [m("c", 3), m("b", 2)]);
    expect(out.map((x) => x.id)).toEqual(["a", "b", "c"]);
  });
});

class FakeSocket implements SocketLike {
  onopen: SocketLike["onopen"] = null;
  onmessage: SocketLike["onmessage"] = null;
  onclose: SocketLike["onclose"] = null;
  onerror: SocketLike["onerror"] = null;
  closed: [number | undefined, string | undefined] | null = null;
  constructor(readonly url: string) {}
  close(code?: number, reason?: string) {
    this.closed = [code, reason];
  }
  send(o: object) {
    this.onmessage?.({ data: JSON.stringify(o) });
  }
}

function harness(initialSeq = 5, getTicket?: () => Promise<string>) {
  const sockets: FakeSocket[] = [];
  const timers: (() => void)[] = [];
  const events: string[] = [];
  const statuses: string[] = [];
  const resync = vi.fn();
  const rejected = vi.fn();
  let n = 0;
  const conn = new RoomConnection({
    getTicket: getTicket ?? (async () => `t${++n}`),
    urlFor: (t, after) => `ws://x/${t}?after=${after}`,
    createSocket: (u) => {
      const s = new FakeSocket(u);
      sockets.push(s);
      return s;
    },
    initialSeq,
    onEvent: (e) => events.push(`${e.type}:${e.seq}`),
    onResync: resync,
    onStatus: (s) => statuses.push(s),
    onRejected: rejected,
    setTimer: (fn) => {
      timers.push(fn);
      return timers.length;
    },
    clearTimer: () => {},
    random: () => 0,
  });
  return { conn, sockets, timers, events, statuses, resync, rejected };
}
const tick = () => Promise.resolve().then(() => Promise.resolve()).then(() => Promise.resolve());

describe("RoomConnection", () => {
  it("connects with the last seen sequence and goes live on ready", async () => {
    const h = harness(5);
    h.conn.start();
    await tick();
    expect(h.sockets[0]!.url).toBe("ws://x/t1?after=5");
    h.sockets[0]!.send({ seq: 0, type: "ready" });
    expect(h.statuses).toEqual(["connecting", "live"]);
  });

  it("ignores events it has already seen and advances its position", async () => {
    const h = harness(5);
    h.conn.start();
    await tick();
    const s = h.sockets[0]!;
    s.send({ seq: 5, type: "tasks.changed" }); // duplicate of what we had
    s.send({ seq: 6, type: "tasks.changed" });
    s.send({ seq: 6, type: "tasks.changed" }); // replay overlap
    s.send({ seq: 7, type: "message.created" });
    s.send({ seq: 0, type: "presence.changed" }); // not in the log: always delivered
    expect(h.events).toEqual(["tasks.changed:6", "message.created:7", "presence.changed:0"]);
    expect(h.conn.lastSeq).toBe(7);
  });

  it("reconnects with backoff from where it left off and resets after a clean connect", async () => {
    const h = harness(0);
    h.conn.start();
    await tick();
    h.sockets[0]!.send({ seq: 3, type: "tasks.changed" });
    h.sockets[0]!.onclose?.({ code: 1006 });
    expect(h.statuses.at(-1)).toBe("reconnecting");
    expect(h.timers).toHaveLength(1);
    h.timers[0]!();
    await tick();
    expect(h.sockets[1]!.url).toBe("ws://x/t2?after=3"); // fresh ticket, resumes at 3
    h.sockets[1]!.send({ seq: 0, type: "ready" });
    expect(h.statuses.at(-1)).toBe("live");
  });

  it("asks the caller to reload when the server says the log was trimmed", async () => {
    const h = harness(1);
    h.conn.start();
    await tick();
    h.sockets[0]!.send({ seq: 0, type: "resync" });
    expect(h.resync).toHaveBeenCalledTimes(1);
    h.conn.rebase(500);
    expect(h.conn.lastSeq).toBe(500);
  });

  it("stops for good when the server closes with a policy violation (removed)", async () => {
    const h = harness();
    h.conn.start();
    await tick();
    h.sockets[0]!.onclose?.({ code: 1008 });
    expect(h.rejected).toHaveBeenCalledTimes(1);
    expect(h.timers).toHaveLength(0);
    expect(h.statuses.at(-1)).toBe("closed");
  });

  it("does not retry when the ticket request is refused, but retries a network failure", async () => {
    const refused = harness(0, async () => {
      throw Object.assign(new Error("nope"), { status: 404 });
    });
    refused.conn.start();
    await tick();
    expect(refused.rejected).toHaveBeenCalled();
    expect(refused.timers).toHaveLength(0);

    const flaky = harness(0, async () => {
      throw new Error("offline");
    });
    flaky.conn.start();
    await tick();
    expect(flaky.rejected).not.toHaveBeenCalled();
    expect(flaky.timers).toHaveLength(1);
  });

  it("stop() closes the socket and prevents late events and retries", async () => {
    const h = harness();
    h.conn.start();
    await tick();
    const s = h.sockets[0]!;
    h.conn.stop();
    expect(s.closed?.[0]).toBe(1000);
    s.send({ seq: 9, type: "tasks.changed" });
    s.onclose?.({ code: 1006 });
    expect(h.events).toEqual([]);
    expect(h.timers).toHaveLength(0);
  });

  it("ignores garbage frames", async () => {
    const h = harness();
    h.conn.start();
    await tick();
    h.sockets[0]!.onmessage?.({ data: "not json" });
    h.sockets[0]!.onmessage?.({ data: JSON.stringify({ nope: 1 }) });
    expect(h.events).toEqual([]);
  });
});

describe("event helpers and url", () => {
  it("extracts typed payloads and refuses mismatches", () => {
    const msg = { id: "m", seq: 4, sender_id: "u", sender_name: "A", content: "hi", created_at: "t" };
    expect(asMessage({ seq: 4, type: "message.created", payload: msg })?.content).toBe("hi");
    expect(asMessage({ seq: 4, type: "tasks.changed", payload: msg })).toBeNull();
    expect(asMessage({ seq: 4, type: "message.created", payload: { id: 1 } })).toBeNull();
    expect(asDeletedMessageId({ seq: 5, type: "message.deleted", payload: { id: "m" } })).toBe("m");
    const timer = { phase: "focus", status: "idle", duration_seconds: 0, remaining_seconds: 0, ends_at: null, server_time: "t" };
    expect(asTimer({ seq: 6, type: "timer.updated", payload: timer })?.status).toBe("idle");
  });

  it("builds the socket url from the api base", () => {
    expect(roomSocketUrl("http://localhost:8080", "r1", "a b", 3)).toBe("ws://localhost:8080/api/v1/rooms/r1/events?ticket=a%20b&after=3");
    expect(roomSocketUrl("https://api.example.com/", "r1", "t", 0)).toBe("wss://api.example.com/api/v1/rooms/r1/events?ticket=t&after=0");
  });
});
