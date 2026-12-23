import { describe, expect, it } from "vitest";
import {
  isValidAcademicYear,
  loginRequestSchema,
  profileSchema,
  registerRequestSchema,
  sessionSchema,
  suggestAcademicYear,
  workspaceInputSchema,
} from "./index";

describe("isValidAcademicYear (must match the Go validator)", () => {
  it.each([
    ["2025-26", true],
    ["2099-00", true],
    ["2025-27", false],
    ["2025-2026", false],
    ["1999-00", false],
    ["25-26", false],
    ["", false],
  ])("%s -> %s", (input, expected) => {
    expect(isValidAcademicYear(input)).toBe(expected);
  });
});

describe("suggestAcademicYear", () => {
  it("uses the current year from July onwards and the previous year before", () => {
    expect(suggestAcademicYear(new Date(2026, 11, 22))).toBe("2026-27");
    expect(suggestAcademicYear(new Date(2026, 6, 1))).toBe("2026-27");
    expect(suggestAcademicYear(new Date(2026, 0, 15))).toBe("2025-26");
    expect(suggestAcademicYear(new Date(2026, 5, 30))).toBe("2025-26");
  });
  it("wraps the century correctly", () => {
    expect(suggestAcademicYear(new Date(2099, 8, 1))).toBe("2099-00");
  });
});

describe("registerRequestSchema", () => {
  it("normalises the email and trims the name", () => {
    const r = registerRequestSchema.parse({ email: "  A@B.CO ", password: "a-long-enough-password", display_name: "  Sam " });
    expect(r.email).toBe("a@b.co");
    expect(r.display_name).toBe("Sam");
  });
  it("rejects short passwords, blank names and bad emails with field-level messages", () => {
    const r = registerRequestSchema.safeParse({ email: "nope", password: "short", display_name: " " });
    expect(r.success).toBe(false);
    if (!r.success) expect(new Set(r.error.issues.map((i) => i.path[0]))).toEqual(new Set(["email", "password", "display_name"]));
  });
});

describe("loginRequestSchema", () => {
  it("does not enforce the length rule on login", () => {
    expect(loginRequestSchema.safeParse({ email: "a@b.co", password: "x" }).success).toBe(true);
  });
});

describe("workspaceInputSchema", () => {
  const base = { university_id: "11111111-1111-4111-8111-111111111111", department_id: null, programme_id: null, semester: 4, academic_year: "2025-26" };
  it("accepts a university-only workspace", () => expect(workspaceInputSchema.safeParse(base).success).toBe(true));
  it("rejects semester 0 and a malformed year", () => {
    expect(workspaceInputSchema.safeParse({ ...base, semester: 0 }).success).toBe(false);
    expect(workspaceInputSchema.safeParse({ ...base, academic_year: "2025" }).success).toBe(false);
  });
});

describe("response schemas", () => {
  it("accepts a web session without a refresh token", () => {
    expect(sessionSchema.safeParse({ user: { id: "1", email: "a@b.co", display_name: "A" }, access_token: "t", expires_in: 900 }).success).toBe(true);
  });
  it("accepts a profile with no workspace yet", () => {
    expect(profileSchema.safeParse({ user: { id: "1", email: "a@b.co", display_name: "A" }, workspace: null }).success).toBe(true);
  });
});
