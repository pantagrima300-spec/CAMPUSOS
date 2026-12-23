import { describe, expect, it } from "vitest";
import { apiErrorSchema, healthResponseSchema } from "./index";

describe("healthResponseSchema", () => {
  it("accepts what the Go API returns", () => {
    const r = healthResponseSchema.parse({ status: "ok", version: "dev", checks: { database: "ok" } });
    expect(r.status).toBe("ok");
  });

  it("accepts liveness responses without checks", () => {
    expect(healthResponseSchema.safeParse({ status: "ok", version: "dev" }).success).toBe(true);
  });

  it("rejects unknown status values and missing fields", () => {
    expect(healthResponseSchema.safeParse({ status: "great", version: "x" }).success).toBe(false);
    expect(healthResponseSchema.safeParse({ status: "ok" }).success).toBe(false);
  });
});

describe("apiErrorSchema", () => {
  it("parses the error envelope", () => {
    expect(apiErrorSchema.safeParse({ error: { code: "not_found", message: "resource not found" } }).success).toBe(true);
  });
  it("rejects a bare string", () => {
    expect(apiErrorSchema.safeParse({ error: "nope" }).success).toBe(false);
  });
});
