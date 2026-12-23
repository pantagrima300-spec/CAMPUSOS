import { describe, expect, it } from "vitest";
import { assignmentInputSchema, examInputSchema, overviewSchema, slotInputSchema, subjectInputSchema } from "./academics";

const sid = "11111111-1111-1111-1111-111111111111";

describe("subjectInputSchema", () => {
  const ok = { name: " Algorithms ", code: "", semester: 3, credits: null, colour: "#4f46e5", attendance_target: 75 };
  it("trims the name and turns a blank code into null", () => {
    const r = subjectInputSchema.parse(ok);
    expect(r.name).toBe("Algorithms");
    expect(r.code).toBeNull();
  });
  it.each([
    ["blank name", { name: "   " }],
    ["semester 25", { semester: 25 }],
    ["fractional target", { attendance_target: 74.5 }],
    ["target 0", { attendance_target: 0 }],
    ["target 101", { attendance_target: 101 }],
    ["named colour", { colour: "red" }],
    ["credits 41", { credits: 41 }],
  ])("rejects %s", (_n, patch) => {
    expect(subjectInputSchema.safeParse({ ...ok, ...patch }).success).toBe(false);
  });
});

describe("slotInputSchema", () => {
  const ok = { subject_id: sid, day_of_week: 1, start_time: "09:00", end_time: "09:50", room: null, kind: "lecture" as const };
  it("accepts a valid slot", () => expect(slotInputSchema.safeParse(ok).success).toBe(true));
  it("rejects an end time that is not after the start, reporting it on end_time", () => {
    const r = slotInputSchema.safeParse({ ...ok, end_time: "09:00" });
    expect(r.success).toBe(false);
    if (!r.success) expect(r.error.issues[0]?.path).toEqual(["end_time"]);
  });
  it.each(["9:00", "24:00", "09:60", ""])("rejects malformed time %j", (t) => {
    expect(slotInputSchema.safeParse({ ...ok, start_time: t }).success).toBe(false);
  });
});

describe("examInputSchema", () => {
  const ok = {
    subject_id: sid, title: "Midterm", kind: "midterm" as const, starts_at: "2026-03-01T09:00:00Z",
    duration_minutes: 90, location: null, syllabus_notes: null, max_marks: 50, marks_obtained: 40,
  };
  it("accepts valid marks", () => expect(examInputSchema.safeParse(ok).success).toBe(true));
  it("rejects marks above the maximum", () => expect(examInputSchema.safeParse({ ...ok, marks_obtained: 51 }).success).toBe(false));
  it("rejects marks without a maximum", () => expect(examInputSchema.safeParse({ ...ok, max_marks: null }).success).toBe(false));
  it("allows an exam with no marks yet", () => expect(examInputSchema.safeParse({ ...ok, marks_obtained: null }).success).toBe(true));
});

describe("assignmentInputSchema", () => {
  it("requires an ISO date-time with offset", () => {
    const base = { subject_id: sid, title: "Lab", notes: null, status: "todo" as const };
    expect(assignmentInputSchema.safeParse({ ...base, due_at: "2026-03-01T09:00:00Z" }).success).toBe(true);
    expect(assignmentInputSchema.safeParse({ ...base, due_at: "tomorrow" }).success).toBe(false);
    expect(assignmentInputSchema.safeParse({ ...base, due_at: "2026-03-01T09:00" }).success).toBe(false);
  });
});

describe("overviewSchema", () => {
  it("accepts an empty overview", () => {
    expect(overviewSchema.safeParse({ date: "2026-03-09", today_classes: [], assignments: [], exams: [], attendance: [], subject_count: 0 }).success).toBe(true);
  });
  it("allows a null attendance percent and must_attend", () => {
    const row = { subject_id: "a", name: "DS", colour: "#4f46e5", target: 75, present: 0, absent: 0, cancelled: 2, percent: null, status: "no_data", can_miss: 0, must_attend: null };
    expect(overviewSchema.safeParse({ date: "d", today_classes: [], assignments: [], exams: [], attendance: [row], subject_count: 1 }).success).toBe(true);
  });
});
