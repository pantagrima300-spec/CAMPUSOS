import { z } from "zod";

/**
 * Group Study Rooms contracts (Phase 4). Writes go through REST; the WebSocket only pushes
 * events, most of which say "this resource changed, re-fetch it".
 */

export const VISIBILITIES = ["private", "discoverable"] as const;
export const ROOM_ROLES = ["owner", "moderator", "member"] as const;
export const REPORT_TARGETS = ["message", "user", "room"] as const;

const guid = z.guid("Choose an option");
const clean = (s: string) => s.trim().replace(/\s+/g, " ");

// ---- inputs ----

export const roomInputSchema = z.object({
  title: z.string().transform(clean).pipe(z.string().min(1, "Enter a title").max(100, "Use at most 100 characters")),
  goal: z.string().transform(clean).pipe(z.string().max(500, "Use at most 500 characters")),
  subject_label: z.string().transform(clean).pipe(z.string().max(100, "Use at most 100 characters")),
  visibility: z.enum(VISIBILITIES, "Choose who can find this room"),
});
export type RoomInput = z.infer<typeof roomInputSchema>;

/** Invite codes are 10 characters; pasted codes may have spaces or dashes and any case. */
export function normaliseInvite(s: string): string {
  return s.toUpperCase().replace(/[\s-]/g, "");
}
export const INVITE_ALPHABET = /^[ABCDEFGHJKLMNPQRSTUVWXYZ23456789]{10}$/;
export const joinCodeSchema = z.object({
  invite_code: z.string().transform(normaliseInvite).pipe(z.string().regex(INVITE_ALPHABET, "Enter the 10-character code you were given")),
});

export const messageInputSchema = z.object({
  content: z.string().transform((s) => s.trim()).pipe(z.string().min(1, "Write a message").max(2000, "Use at most 2000 characters")),
});

export const taskInputSchema = z.object({
  title: z.string().transform(clean).pipe(z.string().min(1, "Enter a title").max(200, "Use at most 200 characters")),
  assigned_to: guid.nullable(),
});
export type TaskInput = z.infer<typeof taskInputSchema>;

export const resourceInputSchema = z.object({
  title: z.string().transform(clean).pipe(z.string().min(1, "Enter a title").max(200, "Use at most 200 characters")),
  url: z
    .string()
    .transform((s) => s.trim())
    .pipe(
      z
        .string()
        .min(1, "Enter a link")
        .max(2048, "That link is too long")
        .refine((u) => isSafeHttpUrl(u), "Enter a full http or https link without a username or password"),
    ),
});

export const reportInputSchema = z.object({
  target_type: z.enum(REPORT_TARGETS),
  target_id: guid.nullable(),
  reason: z.string().transform(clean).pipe(z.string().min(1, "Say what is wrong").max(500, "Use at most 500 characters")),
});

export const timerActionSchema = z.discriminatedUnion("action", [
  z.object({ action: z.literal("start"), phase: z.enum(["focus", "break"]), minutes: z.number().int().min(1, "At least 1 minute").max(180, "At most 180 minutes") }),
  z.object({ action: z.literal("pause") }),
  z.object({ action: z.literal("resume") }),
  z.object({ action: z.literal("reset") }),
]);
export type TimerAction = z.infer<typeof timerActionSchema>;

/**
 * Only absolute http(s) links without credentials. Mirrors the server rule with a pattern
 * (no URL global: this package compiles for web, React Native and Node alike); the server is
 * the authority and re-checks with a real parser.
 */
export function isSafeHttpUrl(u: string): boolean {
  return /^https?:\/\/[^\s/?#@]*[A-Za-z0-9\]][^\s/?#@]*([/?#]\S*)?$/i.test(u);
}

// ---- responses ----

export const personSchema = z.object({ id: z.string(), display_name: z.string() });
export type Person = z.infer<typeof personSchema>;

export const roomSchema = z.object({
  id: z.string(),
  title: z.string(),
  goal: z.string(),
  subject_label: z.string(),
  visibility: z.enum(VISIBILITIES),
  status: z.enum(["open", "closed"]),
  my_role: z.enum(ROOM_ROLES),
  member_count: z.number(),
  owner: personSchema,
  /** Only for the owner and moderators. */
  invite_code: z.string().nullable(),
  last_seq: z.number(),
  created_at: z.string(),
});
export type Room = z.infer<typeof roomSchema>;

export const discoverItemSchema = z.object({
  id: z.string(),
  title: z.string(),
  goal: z.string(),
  subject_label: z.string(),
  member_count: z.number(),
  owner: personSchema,
});
export type DiscoverItem = z.infer<typeof discoverItemSchema>;

export const memberSchema = z.object({
  user_id: z.string(),
  display_name: z.string(),
  role: z.enum(ROOM_ROLES),
  joined_at: z.string(),
  online: z.boolean(),
});
export type Member = z.infer<typeof memberSchema>;

export const timerSchema = z.object({
  phase: z.enum(["focus", "break"]),
  status: z.enum(["idle", "running", "paused", "finished"]),
  duration_seconds: z.number(),
  remaining_seconds: z.number(),
  ends_at: z.string().nullable(),
  server_time: z.string(),
});
export type Timer = z.infer<typeof timerSchema>;

export const roomDetailSchema = z.object({ room: roomSchema, members: z.array(memberSchema), timer: timerSchema });
export type RoomDetail = z.infer<typeof roomDetailSchema>;

export const taskSchema = z.object({
  id: z.string(),
  title: z.string(),
  status: z.enum(["todo", "done"]),
  assigned_to: z.string().nullable(),
  assignee_name: z.string().nullable(),
  created_by: z.string().nullable(),
  created_at: z.string(),
});
export type RoomTask = z.infer<typeof taskSchema>;

export const messageSchema = z.object({
  id: z.string(),
  seq: z.number(),
  sender_id: z.string().nullable(),
  sender_name: z.string(),
  content: z.string(),
  created_at: z.string(),
});
export type RoomMessage = z.infer<typeof messageSchema>;
export const messagePageSchema = z.object({ items: z.array(messageSchema), has_more: z.boolean() });

export const resourceSchema = z.object({
  id: z.string(),
  title: z.string(),
  url: z.string(),
  added_by: z.string().nullable(),
  added_by_name: z.string(),
  created_at: z.string(),
});
export type RoomResource = z.infer<typeof resourceSchema>;

export const reportSchema = z.object({
  id: z.string(),
  reporter_name: z.string(),
  target_type: z.enum(REPORT_TARGETS),
  target_id: z.string().nullable(),
  reason: z.string(),
  created_at: z.string(),
});
export type RoomReport = z.infer<typeof reportSchema>;

export const ticketSchema = z.object({ ticket: z.string(), expires_in: z.number() });
export const inviteCodeSchema = z.object({ invite_code: z.string() });

// ---- timer maths (the server is the only clock) ----

/**
 * Offset between the server's clock and this device's, from a timer's `server_time`.
 * Add it to Date.now() to get server time. Half the request latency is ignored on purpose.
 */
export function clockOffsetMs(serverTime: string, clientNowMs: number): number {
  return Date.parse(serverTime) - clientNowMs;
}

/** Seconds left to show right now. Paused and idle timers never move; running ones count to ends_at. */
export function remainingSeconds(t: Timer, offsetMs: number, clientNowMs: number): number {
  if (t.status === "paused") return t.remaining_seconds;
  if (t.status !== "running" || !t.ends_at) return t.status === "finished" ? 0 : t.remaining_seconds;
  return Math.max(0, Math.ceil((Date.parse(t.ends_at) - (clientNowMs + offsetMs)) / 1000));
}

/** "25:00", "04:09", "1:05:00". */
export function clock(totalSeconds: number): string {
  const s = Math.max(0, Math.floor(totalSeconds));
  const h = Math.floor(s / 3600);
  const m = Math.floor((s % 3600) / 60);
  const pad = (n: number) => String(n).padStart(2, "0");
  return h > 0 ? `${h}:${pad(m)}:${pad(s % 60)}` : `${pad(m)}:${pad(s % 60)}`;
}

export function timerLabel(t: Timer, remaining: number): string {
  const what = t.phase === "focus" ? "Focus" : "Break";
  switch (t.status) {
    case "idle":
      return "No timer running";
    case "paused":
      return `${what} paused`;
    case "finished":
      return `${what} finished`;
    default:
      return remaining > 0 ? `${what} time left` : `${what} finished`;
  }
}

// ---- chat list helpers ----

/** Adds a message once (by id) and keeps the list ordered by seq. */
export function mergeMessages(current: RoomMessage[], incoming: RoomMessage[]): RoomMessage[] {
  const byId = new Map(current.map((m) => [m.id, m]));
  for (const m of incoming) byId.set(m.id, m);
  return [...byId.values()].sort((a, b) => a.seq - b.seq);
}
