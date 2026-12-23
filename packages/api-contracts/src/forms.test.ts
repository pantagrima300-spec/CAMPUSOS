import { describe, expect, it } from "vitest";
import { addDays, dateAndTimeToIso, formatPercent, localDate, numOrNull } from "./forms";

describe("dateAndTimeToIso", () => {
  it("converts a valid local date and time to an instant", () => {
    const iso = dateAndTimeToIso("2026-03-01", "09:30");
    expect(new Date(iso).getHours()).toBe(9);
    expect(new Date(iso).getMinutes()).toBe(30);
  });
  it.each([["2026-02-31", "09:00"], ["2026-13-01", "09:00"], ["2026-03-01", "9:00"], ["2026-03-01", "24:00"], ["", "09:00"], ["2026-03-01", ""], ["01-03-2026", "09:00"]])(
    "rejects %j %j instead of guessing",
    (d, t) => expect(dateAndTimeToIso(d, t)).toBe(""),
  );
});

describe("addDays", () => {
  it("moves across month and year boundaries", () => {
    expect(addDays("2026-03-01", -1)).toBe("2026-02-28");
    expect(addDays("2026-12-31", 1)).toBe("2027-01-01");
    expect(addDays("2028-03-01", -1)).toBe("2028-02-29");
  });
  it("round-trips with localDate", () => expect(localDate(new Date(2026, 0, 5))).toBe("2026-01-05"));
});

describe("helpers", () => {
  it("numOrNull keeps blanks null and bad numbers NaN", () => {
    expect(numOrNull("  ")).toBeNull();
    expect(numOrNull("4.5")).toBe(4.5);
    expect(Number.isNaN(numOrNull("abc"))).toBe(true);
  });
  it("formatPercent rounds to one decimal", () => {
    expect(formatPercent(null)).toBe("–");
    expect(formatPercent(71.43)).toBe("71.4%");
    expect(formatPercent(100)).toBe("100.0%");
  });
});
