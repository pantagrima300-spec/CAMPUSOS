import { z } from "zod";
import { messageSchema, timerSchema, type RoomMessage, type Timer } from "./rooms";

export const roomEventSchema = z.object({
  seq: z.number().default(0),
  type: z.string(),
  payload: z.unknown().optional(),
  at: z.string().optional(),
});
export type RoomEvent = z.infer<typeof roomEventSchema>;

export type ConnectionStatus = "connecting" | "live" | "reconnecting" | "closed";

export interface SocketLike {
  onopen: ((ev: unknown) => void) | null;
  onmessage: ((ev: { data: unknown }) => void) | null;
  onclose: ((ev: { code?: number }) => void) | null;
  onerror: ((ev: unknown) => void) | null;
  close(code?: number, reason?: string): void;
}

export interface RoomConnectionOptions {
  getTicket: () => Promise<string>;
  urlFor: (ticket: string, after: number) => string;
  createSocket: (url: string) => SocketLike;
  initialSeq: number;
  onEvent: (e: RoomEvent) => void;
  onResync: () => void;
  onStatus: (s: ConnectionStatus) => void;
  onRejected?: () => void;
  setTimer?: (fn: () => void, ms: number) => unknown;
  clearTimer?: (h: unknown) => void;
  random?: () => number;
}

const timers = {
  set: (fn: () => void, ms: number): unknown => (globalThis as unknown as { setTimeout: (f: () => void, m: number) => unknown }).setTimeout(fn, ms),
  clear: (h: unknown): void => (globalThis as unknown as { clearTimeout: (h: unknown) => void }).clearTimeout(h),
};

export class RoomConnection {
  private seq: number;
  private sock: SocketLike | null = null;
  private attempt = 0;
  private stopped = false;
  private timer: unknown = null;
  private gen = 0;

  constructor(private readonly o: RoomConnectionOptions) {
    this.seq = o.initialSeq;
  }

  get lastSeq(): number {
    return this.seq;
  }

  start(): void {
    this.stopped = false;
    void this.connect();
  }

  stop(): void {
    this.stopped = true;
    this.gen++;
    if (this.timer !== null) (this.o.clearTimer ?? timers.clear)(this.timer);
    this.sock?.close(1000, "bye");
    this.sock = null;
    this.o.onStatus("closed");
  }

  private async connect(): Promise<void> {
    const gen = ++this.gen;
    this.o.onStatus(this.attempt === 0 ? "connecting" : "reconnecting");
    let ticket: string;
    try {
      ticket = await this.o.getTicket();
    } catch (e) {
      if (gen === this.gen && !this.stopped) {
        if (isForbidden(e)) {
          this.stopped = true;
          this.o.onStatus("closed");
          this.o.onRejected?.();
        } else this.retry();
      }
      return;
    }
    if (gen !== this.gen || this.stopped) return;
    const sock = this.o.createSocket(this.o.urlFor(ticket, this.seq));
    this.sock = sock;
    sock.onmessage = (m) => {
      if (gen !== this.gen) return;
      let ev: RoomEvent;
      try {
        ev = roomEventSchema.parse(JSON.parse(String(m.data)));
      } catch {
        return;
      }
      if (ev.type === "ready") {
        this.attempt = 0;
        this.o.onStatus("live");
      }
      if (ev.type === "resync") {
        this.o.onResync();
        return;
      }
      if (ev.seq > 0) {
        if (ev.seq <= this.seq) return;
        this.seq = ev.seq;
      }
      this.o.onEvent(ev);
    };
    sock.onclose = (c) => {
      if (gen !== this.gen || this.stopped) return;
      this.sock = null;
      if (c.code === 1008) {
        this.stopped = true;
        this.o.onStatus("closed");
        this.o.onRejected?.();
        return;
      }
      this.retry();
    };
    sock.onerror = () => {
    };
  }

  rebase(seq: number): void {
    this.seq = Math.max(this.seq, seq);
  }

  private retry(): void {
    this.o.onStatus("reconnecting");
    const base = Math.min(30_000, 500 * 2 ** this.attempt++);
    const delay = base / 2 + (this.o.random ?? Math.random)() * (base / 2);
    this.timer = (this.o.setTimer ?? timers.set)(() => void this.connect(), delay);
  }
}

function isForbidden(e: unknown): boolean {
  const s = (e as { status?: number } | null)?.status;
  return s === 403 || s === 404;
}


export function asMessage(e: RoomEvent): RoomMessage | null {
  const r = messageSchema.safeParse(e.payload);
  return e.type === "message.created" && r.success ? r.data : null;
}
export function asDeletedMessageId(e: RoomEvent): string | null {
  const r = z.object({ id: z.string() }).safeParse(e.payload);
  return e.type === "message.deleted" && r.success ? r.data.id : null;
}
export function asTimer(e: RoomEvent): Timer | null {
  const r = timerSchema.safeParse(e.payload);
  return e.type === "timer.updated" && r.success ? r.data : null;
}

export function roomSocketUrl(apiBase: string, roomId: string, ticket: string, after: number): string {
  const base = apiBase.replace(/^http/, "ws").replace(/\/+$/, "");
  return `${base}/api/v1/rooms/${roomId}/events?ticket=${encodeURIComponent(ticket)}&after=${after}`;
}
