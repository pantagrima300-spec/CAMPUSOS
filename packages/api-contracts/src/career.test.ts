import { describe, expect, it } from "vitest";
import {
  checklistLabel, daysLeftText, dsaInputSchema, eventInputSchema, opportunityInputSchema, projectInputSchema, splitList, topicLabel,
  DSA_TOPICS, DSA_TOPIC_LABELS, CHECKLIST_KEYS, CHECKLIST_LABELS,
} from "./career";

const opp = { kind: "job", title: "SDE", organisation: "", url: "", source_label: "Friend", location: "", deadline: null, status: "saved", notes: "" } as const;

describe("career contracts", () => {
  it("has a label for every topic and checklist key", () => {
    for (const t of DSA_TOPICS) expect(DSA_TOPIC_LABELS[t]).toBeTruthy();
    for (const k of CHECKLIST_KEYS) expect(CHECKLIST_LABELS[k]).toBeTruthy();
    expect(topicLabel("dp")).toBe("Dynamic programming");
    expect(topicLabel("unknown")).toBe("unknown");
    expect(checklistLabel("zzz")).toBe("zzz");
  });
  it("requires a source for opportunities", () => {
    expect(opportunityInputSchema.safeParse(opp).success).toBe(true);
    expect(opportunityInputSchema.safeParse({ ...opp, source_label: "  " }).success).toBe(false);
  });
  it("accepts only http(s) links", () => {
    expect(opportunityInputSchema.safeParse({ ...opp, url: "https://acme.example/jobs/1" }).success).toBe(true);
    for (const bad of ["javascript:alert(1)", "ftp://x.org/a", "https://user:pw@x.org", "acme.example"]) {
      expect(opportunityInputSchema.safeParse({ ...opp, url: bad }).success, bad).toBe(false);
    }
  });
  it("validates DSA and project limits", () => {
    const d = { title: "Two Sum", topic: "hashing", difficulty: 1, platform: "", url: "", status: "todo", notes: "" };
    expect(dsaInputSchema.safeParse(d).success).toBe(true);
    expect(dsaInputSchema.safeParse({ ...d, difficulty: 4 }).success).toBe(false);
    expect(dsaInputSchema.safeParse({ ...d, topic: "astrology" }).success).toBe(false);
    const p = { title: "P", summary: "", role: "", tech: [], repo_url: "", demo_url: "", status: "idea", highlights: [], featured: false, started_on: "" };
    expect(projectInputSchema.safeParse(p).success).toBe(true);
    expect(projectInputSchema.safeParse({ ...p, highlights: ["1", "2", "3", "4", "5", "6"] }).success).toBe(false);
    expect(projectInputSchema.safeParse({ ...p, started_on: "15/01/2026" }).success).toBe(false);
  });
  it("does not let clients create status_change events", () => {
    expect(eventInputSchema.safeParse({ kind: "status_change", at: "2026-01-01T10:00", note: "" }).success).toBe(false);
    expect(eventInputSchema.safeParse({ kind: "interview", at: "2026-01-01T10:00", note: "" }).success).toBe(true);
  });
  it("formats days and lists", () => {
    expect(daysLeftText(-1)).toBe("1 day overdue");
    expect(daysLeftText(-3)).toBe("3 days overdue");
    expect(daysLeftText(0)).toBe("today");
    expect(daysLeftText(1)).toBe("tomorrow");
    expect(daysLeftText(5)).toBe("in 5 days");
    expect(splitList("Go, React ,, SQL")).toEqual(["Go", "React", "SQL"]);
  });
});
