import { z } from "zod";

/**
 * Smart Study Planner contracts (Phase 3). Priority scores are a transparent heuristic
 * computed by the API; the weights are product assumptions, not validated educational science.
 */

export const TOPIC_STATUSES = ["not_started", "in_progress", "done"] as const;
export const SESSION_STATUSES = ["planned", "done", "skipped"] as const;

/** UTF-8 size of a string, without relying on TextEncoder being typed in every target. */
function utf8Bytes(s: string): number {
  let n = 0;
  for (const ch of s) {
    const c = ch.codePointAt(0) ?? 0;
    n += c < 0x80 ? 1 : c < 0x800 ? 2 : c < 0x10000 ? 3 : 4;
  }
  return n;
}

const hhmm = z.string().regex(/^([01]\d|2[0-3]):[0-5]\d$/, "Use HH:MM, 24-hour");
const guid = z.guid("Choose a subject");

// ---- inputs ----

export const topicInputSchema = z.object({
  subject_id: guid,
  title: z.string().trim().min(1, "Enter a title").max(200, "Use at most 200 characters"),
  difficulty: z.number().int("Whole number").min(1, "1 (easy) to 5 (hard)").max(5, "1 (easy) to 5 (hard)"),
  estimated_minutes: z.number().int("Whole number").min(15, "At least 15 minutes").max(960, "At most 960 minutes"),
});
export type TopicInput = z.infer<typeof topicInputSchema>;

export const topicUpdateSchema = topicInputSchema.omit({ subject_id: true });
export type TopicUpdate = z.infer<typeof topicUpdateSchema>;

export const importInputSchema = z.object({
  text: z.string().refine((t) => t.trim().length > 0, "Paste at least one topic").refine((t) => utf8Bytes(t) <= 64 * 1024, "Too long (64 KB maximum)"),
});

export const windowSchema = z
  .object({ day_of_week: z.number().int().min(1).max(7), start_time: hhmm, end_time: hhmm })
  .refine((w) => !hhmm.safeParse(w.start_time).success || !hhmm.safeParse(w.end_time).success || w.end_time > w.start_time, {
    path: ["end_time"],
    message: "Must be after the start time",
  });
export type Window = z.infer<typeof windowSchema>;

export const settingsSchema = z
  .object({
    max_minutes_per_day: z.number().int().min(30, "At least 30").max(720, "At most 720"),
    session_minutes: z.number().int().min(15, "At least 15").max(180, "At most 180"),
    break_minutes: z.number().int().min(0, "At least 0").max(60, "At most 60"),
    windows: z.array(windowSchema).max(50),
  })
  .superRefine((s, ctx) => {
    const byDay = new Map<number, Window[]>();
    for (const w of s.windows) byDay.set(w.day_of_week, [...(byDay.get(w.day_of_week) ?? []), w]);
    for (const ws of byDay.values()) {
      const sorted = [...ws].sort((a, b) => a.start_time.localeCompare(b.start_time));
      for (let i = 1; i < sorted.length; i++) {
        if (sorted[i]!.start_time < sorted[i - 1]!.end_time) {
          ctx.addIssue({ code: "custom", path: ["windows"], message: "Windows on the same day must not overlap" });
          return;
        }
      }
    }
  });
export type Settings = z.infer<typeof settingsSchema>;

// ---- responses ----

export const prioritySchema = z.object({
  score: z.number(),
  deadline: z.number(),
  exam: z.number(),
  difficulty: z.number(),
  incompletion: z.number(),
  revision: z.number(),
});
export type Priority = z.infer<typeof prioritySchema>;

export const topicSchema = z.object({
  id: z.string(),
  subject_id: z.string(),
  title: z.string(),
  difficulty: z.number(),
  estimated_minutes: z.number(),
  status: z.enum(TOPIC_STATUSES),
  studied_minutes: z.number(),
  last_studied_on: z.string().nullable(),
  /** null for finished topics */
  priority: prioritySchema.nullable(),
});
export type Topic = z.infer<typeof topicSchema>;

export const weightsSchema = z.object({ deadline: z.number(), exam: z.number(), difficulty: z.number(), incompletion: z.number(), revision: z.number() });
export const topicListSchema = z.object({ items: z.array(topicSchema), weights: weightsSchema });

export const importResultSchema = z.object({ created: z.number(), skipped: z.number() });

export const settingsResponseSchema = z.object({
  max_minutes_per_day: z.number(),
  session_minutes: z.number(),
  break_minutes: z.number(),
  windows: z.array(z.object({ day_of_week: z.number(), start_time: z.string(), end_time: z.string() })),
});

export const studySessionSchema = z.object({
  id: z.string(),
  topic_id: z.string(),
  topic_title: z.string(),
  subject_id: z.string(),
  subject_name: z.string(),
  subject_colour: z.string(),
  on_date: z.string(),
  start_time: z.string(),
  end_time: z.string(),
  minutes: z.number(),
  status: z.enum(SESSION_STATUSES),
});
export type StudySession = z.infer<typeof studySessionSchema>;

export const unscheduledSchema = z.object({
  topic_id: z.string(),
  title: z.string(),
  subject_name: z.string(),
  remaining_minutes: z.number(),
  reason: z.string(),
});
export type Unscheduled = z.infer<typeof unscheduledSchema>;

export const planViewSchema = z.object({
  week_start: z.string(),
  sessions: z.array(studySessionSchema),
  unscheduled: z.array(unscheduledSchema),
  needs_availability: z.boolean(),
  weights: weightsSchema,
});
export type PlanView = z.infer<typeof planViewSchema>;

// ---- helpers ----

/** "1 h 30 min", "45 min". */
export function minutesLabel(m: number): string {
  const h = Math.floor(m / 60);
  const r = m % 60;
  if (h === 0) return `${r} min`;
  return r === 0 ? `${h} h` : `${h} h ${r} min`;
}

/** The Monday on or before the given local date (YYYY-MM-DD), as YYYY-MM-DD. */
export function mondayOf(date: string): string {
  const [y, m, d] = date.split("-").map(Number) as [number, number, number];
  const dt = new Date(y, m - 1, d);
  const back = (dt.getDay() + 6) % 7;
  const pad = (n: number) => String(n).padStart(2, "0");
  const out = new Date(y, m - 1, d - back);
  return `${out.getFullYear()}-${pad(out.getMonth() + 1)}-${pad(out.getDate())}`;
}

/** Local wall-clock "YYYY-MM-DDTHH:MM", sent so the server schedules from the student's own "now". */
export function nowLocal(d: Date = new Date()): string {
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

/** One line explaining a priority score in the student's terms. */
export function explainPriority(p: Priority): string {
  const parts: [string, number][] = [
    ["a close deadline", p.deadline * 0.3],
    ["an upcoming exam", p.exam * 0.25],
    ["high difficulty", p.difficulty * 0.2],
    ["not being finished", p.incompletion * 0.15],
    ["needing revision", p.revision * 0.1],
  ];
  const top = parts.filter(([, v]) => v >= 5).sort((a, b) => b[1] - a[1]).slice(0, 2).map(([n]) => n);
  return top.length === 0 ? "No deadline, exam or revision pressure; ranked by difficulty and progress only." : `Ranked high mainly because of ${top.join(" and ")}.`;
}
