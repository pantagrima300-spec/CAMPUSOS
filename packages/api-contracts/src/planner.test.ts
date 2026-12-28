import { describe, expect, it } from "vitest";
import { importInputSchema, explainPriority, minutesLabel, mondayOf, nowLocal, settingsSchema, topicInputSchema, topicUpdateSchema, windowSchema } from "./planner";

const sid = "11111111-1111-1111-1111-111111111111";

describe("topicInputSchema", () => {
  const ok = { subject_id: sid, title: " Binary trees ", difficulty: 4, estimated_minutes: 90 };
  it("trims the title", () => expect(topicInputSchema.parse(ok).title).toBe("Binary trees"));
  it.each([["difficulty 0", { difficulty: 0 }], ["difficulty 6", { difficulty: 6 }], ["minutes 10", { estimated_minutes: 10 }], ["minutes 961", { estimated_minutes: 961 }], ["fractional", { estimated_minutes: 60.5 }], ["blank title", { title: "  " }]])(
    "rejects %s",
    (_n, patch) => expect(topicInputSchema.safeParse({ ...ok, ...patch }).success).toBe(false),
  );
  it("update omits the subject", () => expect(topicUpdateSchema.safeParse({ title: "x", difficulty: 3, estimated_minutes: 60 }).success).toBe(true));
});

describe("settingsSchema", () => {
  const base = { max_minutes_per_day: 240, session_minutes: 50, break_minutes: 10, windows: [{ day_of_week: 1, start_time: "08:00", end_time: "10:00" }] };
  it("accepts valid settings", () => expect(settingsSchema.safeParse(base).success).toBe(true));
  it("rejects overlapping windows on the same day but not on different days", () => {
    const overlap = { ...base, windows: [...base.windows, { day_of_week: 1, start_time: "09:00", end_time: "11:00" }] };
    expect(settingsSchema.safeParse(overlap).success).toBe(false);
    const other = { ...base, windows: [...base.windows, { day_of_week: 2, start_time: "09:00", end_time: "11:00" }] };
    expect(settingsSchema.safeParse(other).success).toBe(true);
  });
  it("allows back-to-back windows", () => {
    const touching = { ...base, windows: [...base.windows, { day_of_week: 1, start_time: "10:00", end_time: "11:00" }] };
    expect(settingsSchema.safeParse(touching).success).toBe(true);
  });
  it.each([["daily limit 10", { max_minutes_per_day: 10 }], ["session 5", { session_minutes: 5 }], ["break 90", { break_minutes: 90 }]])("rejects %s", (_n, patch) =>
    expect(settingsSchema.safeParse({ ...base, ...patch }).success).toBe(false),
  );
  it("rejects a window that ends before it starts", () => expect(windowSchema.safeParse({ day_of_week: 1, start_time: "10:00", end_time: "09:00" }).success).toBe(false));
});

describe("importInputSchema", () => {
  it("rejects blank text and text over 64 KB (counted in bytes)", () => {
    expect(importInputSchema.safeParse({ text: "  \n " }).success).toBe(false);
    expect(importInputSchema.safeParse({ text: "Arrays" }).success).toBe(true);
    expect(importInputSchema.safeParse({ text: "é".repeat(33 * 1024) }).success).toBe(false);
  });
});

describe("helpers", () => {
  it("minutesLabel", () => {
    expect(minutesLabel(45)).toBe("45 min");
    expect(minutesLabel(60)).toBe("1 h");
    expect(minutesLabel(90)).toBe("1 h 30 min");
  });
  it("mondayOf finds the Monday on or before the date", () => {
    expect(mondayOf("2026-03-09")).toBe("2026-03-09");
    expect(mondayOf("2026-03-15")).toBe("2026-03-09");
    expect(mondayOf("2026-03-01")).toBe("2026-02-23");
    expect(mondayOf("2027-01-01")).toBe("2026-12-28");
  });
  it("nowLocal has the shape the API expects", () => expect(nowLocal(new Date(2026, 2, 9, 7, 5))).toBe("2026-03-09T07:05"));
  it("explainPriority names the main drivers, and says so when there are none", () => {
    expect(explainPriority({ score: 80, deadline: 100, exam: 90, difficulty: 50, incompletion: 100, revision: 0 })).toBe("Ranked high mainly because of a close deadline and an upcoming exam.");
    expect(explainPriority({ score: 3, deadline: 0, exam: 0, difficulty: 0, incompletion: 0, revision: 0 })).toMatch(/No deadline, exam or revision pressure/);
    expect(explainPriority({ score: 25, deadline: 0, exam: 0, difficulty: 50, incompletion: 100, revision: 0 })).toBe("Its score comes mainly from not being finished and its difficulty.");
  });
});
