import { z } from "zod";

/**
 * Career contracts (Phase 9). CampusOS is a tracker: every record here was typed in by the student.
 * Nothing is listed, verified or recommended by CampusOS itself, so every opportunity carries the
 * student's own `source_label` (where they found it).
 */

export const DSA_TOPICS = ["arrays", "strings", "hashing", "two_pointers", "sliding_window", "linked_list", "stack_queue", "recursion", "sorting_searching", "trees", "heaps", "graphs", "dp", "greedy", "bit_manipulation", "math"] as const;
export type DsaTopic = (typeof DSA_TOPICS)[number];
export const DSA_TOPIC_LABELS: Record<DsaTopic, string> = {
  arrays: "Arrays", strings: "Strings", hashing: "Hashing", two_pointers: "Two pointers", sliding_window: "Sliding window", linked_list: "Linked list",
  stack_queue: "Stack and queue", recursion: "Recursion", sorting_searching: "Sorting and searching", trees: "Trees", heaps: "Heaps", graphs: "Graphs",
  dp: "Dynamic programming", greedy: "Greedy", bit_manipulation: "Bit manipulation", math: "Math",
};
export const DSA_STATUSES = ["todo", "attempted", "solved", "revisit"] as const;
export type DsaStatus = (typeof DSA_STATUSES)[number];
export const DSA_STATUS_LABELS: Record<DsaStatus, string> = { todo: "To do", attempted: "Attempted", solved: "Solved", revisit: "Revisit" };
export const DSA_DIFFICULTY_LABELS: Record<number, string> = { 1: "Easy", 2: "Medium", 3: "Hard" };

export const PROJECT_STATUSES = ["idea", "building", "shipped"] as const;
export type ProjectStatus = (typeof PROJECT_STATUSES)[number];
export const PROJECT_STATUS_LABELS: Record<ProjectStatus, string> = { idea: "Idea", building: "Building", shipped: "Shipped" };

export const OPP_KINDS = ["internship", "job", "hackathon", "scholarship", "competition", "other"] as const;
export type OppKind = (typeof OPP_KINDS)[number];
export const OPP_KIND_LABELS: Record<OppKind, string> = { internship: "Internship", job: "Job", hackathon: "Hackathon", scholarship: "Scholarship", competition: "Competition", other: "Other" };
export const OPP_STATUSES = ["saved", "applying", "applied", "interview", "offer", "rejected", "withdrawn", "ignored"] as const;
export type OppStatus = (typeof OPP_STATUSES)[number];
export const OPP_STATUS_LABELS: Record<OppStatus, string> = { saved: "Saved", applying: "Applying", applied: "Applied", interview: "Interview", offer: "Offer", rejected: "Rejected", withdrawn: "Withdrawn", ignored: "Ignored" };
export const EVENT_KINDS = ["online_assessment", "interview", "note"] as const;
export type EventKind = (typeof EVENT_KINDS)[number];
export const EVENT_KIND_LABELS: Record<string, string> = { online_assessment: "Online assessment", interview: "Interview", note: "Note", status_change: "Status change" };

export const CHECKLIST_KEYS = ["resume", "github", "linkedin", "aptitude", "cs_fundamentals", "mock_interview", "hr_questions"] as const;
export type ChecklistKey = (typeof CHECKLIST_KEYS)[number];
export const CHECKLIST_LABELS: Record<ChecklistKey, string> = {
  resume: "Resume written and proofread", github: "GitHub profile tidy", linkedin: "LinkedIn profile ready", aptitude: "Aptitude practice done",
  cs_fundamentals: "CS fundamentals revised (OS, DBMS, networks)", mock_interview: "At least one mock interview", hr_questions: "HR questions prepared",
};

export const DSA_TARGET_PER_TOPIC = 5;

// ---- inputs (mirror the server's validation) ----

const trimmed = (max: number, label: string) => z.string().trim().max(max, `${label} must be at most ${max} characters`);
export const careerUrlSchema = z
  .string()
  .trim()
  .max(500, "Link is too long")
  .refine((v) => v === "" || /^https?:\/\/[^\s/@]+(:\d+)?([/?#]\S*)?$/i.test(v), "Use a full http:// or https:// link");

export const dsaInputSchema = z.object({
  title: trimmed(160, "Title").min(1, "Enter a title"),
  topic: z.enum(DSA_TOPICS),
  difficulty: z.number().int().min(1).max(3),
  platform: trimmed(40, "Platform"),
  url: careerUrlSchema,
  status: z.enum(DSA_STATUSES),
  notes: trimmed(2000, "Notes"),
});
export type DsaInput = z.infer<typeof dsaInputSchema>;

const listOf = (maxItems: number, maxLen: number, label: string) =>
  z.array(z.string().trim().min(1).max(maxLen, `Each ${label} must be at most ${maxLen} characters`)).max(maxItems, `At most ${maxItems} ${label}s`);

export const projectInputSchema = z.object({
  title: trimmed(120, "Title").min(1, "Enter a title"),
  summary: trimmed(1000, "Summary"),
  role: trimmed(80, "Role"),
  tech: listOf(10, 30, "technology"),
  repo_url: careerUrlSchema,
  demo_url: careerUrlSchema,
  status: z.enum(PROJECT_STATUSES),
  highlights: listOf(5, 200, "highlight"),
  featured: z.boolean(),
  started_on: z.string().refine((v) => v === "" || /^\d{4}-\d{2}-\d{2}$/.test(v), "Use YYYY-MM-DD"),
});
export type ProjectInput = z.infer<typeof projectInputSchema>;

export const opportunityInputSchema = z.object({
  kind: z.enum(OPP_KINDS),
  title: trimmed(160, "Title").min(1, "Enter a title"),
  organisation: trimmed(120, "Organisation"),
  url: careerUrlSchema,
  source_label: trimmed(120, "Source").min(1, "Say where you found this (for example: placement cell notice)"),
  location: trimmed(80, "Location"),
  deadline: z.string().nullable(),
  status: z.enum(OPP_STATUSES),
  notes: trimmed(2000, "Notes"),
});
export type OpportunityInput = z.infer<typeof opportunityInputSchema>;

export const statusInputSchema = z.object({ status: z.enum(OPP_STATUSES), note: trimmed(500, "Note") });
export const eventInputSchema = z.object({ kind: z.enum(EVENT_KINDS), at: z.string().min(1, "Choose a date and time"), note: trimmed(500, "Note") });

// ---- responses ----

export const dsaItemSchema = z.object({
  id: z.string(), title: z.string(), topic: z.enum(DSA_TOPICS), difficulty: z.number(), platform: z.string().nullable(), url: z.string().nullable(),
  status: z.enum(DSA_STATUSES), notes: z.string().nullable(), solved_at: z.string().nullable(), last_practiced_at: z.string().nullable(), created_at: z.string(),
});
export type DsaItem = z.infer<typeof dsaItemSchema>;

export const projectSchema = z.object({
  id: z.string(), title: z.string(), summary: z.string(), role: z.string().nullable(), tech: z.array(z.string()), repo_url: z.string().nullable(), demo_url: z.string().nullable(),
  status: z.enum(PROJECT_STATUSES), highlights: z.array(z.string()), featured: z.boolean(), started_on: z.string().nullable(), gaps: z.array(z.string()), created_at: z.string(),
});
export type Project = z.infer<typeof projectSchema>;

export const oppEventSchema = z.object({ id: z.string(), kind: z.string(), at: z.string(), note: z.string().nullable(), status_to: z.string().nullable() });
export type OppEvent = z.infer<typeof oppEventSchema>;

export const opportunitySchema = z.object({
  id: z.string(), kind: z.enum(OPP_KINDS), title: z.string(), organisation: z.string(), url: z.string().nullable(), source_label: z.string(), location: z.string().nullable(),
  deadline: z.string().nullable(), status: z.enum(OPP_STATUSES), applied_at: z.string().nullable(), notes: z.string().nullable(), events: z.array(oppEventSchema), created_at: z.string(),
});
export type Opportunity = z.infer<typeof opportunitySchema>;

export const dsaListSchema = z.object({ items: z.array(dsaItemSchema) });
export const projectListSchema = z.object({ items: z.array(projectSchema) });
export const opportunityListSchema = z.object({ items: z.array(opportunitySchema) });

const dueSchema = z.object({ id: z.string(), title: z.string(), organisation: z.string(), kind: z.string(), status: z.string(), deadline: z.string(), days_left: z.number() });
export const careerActionSchema = z.object({ type: z.enum(["dsa", "project", "opportunity", "opportunities", "checklist"]), topic: z.string(), id: z.string(), key: z.string() });
export const careerRecSchema = z.object({ id: z.string(), kind: z.string(), score: z.number(), title: z.string(), reason: z.string(), action: careerActionSchema });
export type CareerRec = z.infer<typeof careerRecSchema>;

export const careerOverviewSchema = z.object({
  generated_at: z.string(),
  dsa: z.object({
    total: z.number(), solved: z.number(), covered_topics: z.number(), target_per_topic: z.number(),
    topics: z.array(z.object({ topic: z.string(), total: z.number(), todo: z.number(), attempted: z.number(), solved: z.number(), revisit: z.number() })),
  }),
  projects: z.object({ total: z.number(), shipped: z.number(), featured: z.number(), with_gaps: z.number() }),
  opportunities: z.object({
    total: z.number(), by_status: z.record(z.string(), z.number()), open: z.number(), deadlines: z.array(dueSchema), overdue: z.array(dueSchema),
    follow_ups: z.array(z.object({ id: z.string(), title: z.string(), organisation: z.string(), days_since: z.number() })),
    events: z.array(z.object({ opportunity_id: z.string(), title: z.string(), organisation: z.string(), kind: z.string(), at: z.string(), note: z.string(), days_left: z.number() })),
  }),
  checklist: z.array(z.object({ key: z.string(), done: z.boolean() })),
  recommendations: z.array(careerRecSchema),
  notes: z.array(z.string()),
});
export type CareerOverview = z.infer<typeof careerOverviewSchema>;

// ---- helpers ----

export function checklistLabel(key: string): string {
  return (CHECKLIST_LABELS as Record<string, string>)[key] ?? key;
}
export function topicLabel(topic: string): string {
  return (DSA_TOPIC_LABELS as Record<string, string>)[topic] ?? topic;
}
export function daysLeftText(days: number): string {
  if (days < 0) return `${-days} day${days === -1 ? "" : "s"} overdue`;
  if (days === 0) return "today";
  if (days === 1) return "tomorrow";
  return `in ${days} days`;
}
/** Splits "a, b ,, c" into trimmed non-empty items (for tech and highlights fields). */
export function splitList(text: string, separator: RegExp = /,/): string[] {
  return text.split(separator).map((s) => s.trim()).filter(Boolean);
}
