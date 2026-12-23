import { z } from "zod";

/**
 * Shared API contracts. The web and mobile clients validate every response
 * against these schemas, so a backend change that breaks a contract fails
 * loudly on the client instead of producing undefined behaviour.
 *
 * Source of truth for shapes: docs/api-spec.md and the Go handlers.
 */

/** Standard error envelope returned by every non-2xx API response. */
export const apiErrorSchema = z.object({
  error: z.object({
    code: z.string(),
    message: z.string(),
    /** Per-field messages on 422 validation_failed responses. */
    fields: z.record(z.string(), z.string()).optional(),
  }),
});
export type ApiError = z.infer<typeof apiErrorSchema>;

/** GET /healthz, GET /readyz, GET /api/v1/health */
export const healthResponseSchema = z.object({
  status: z.enum(["ok", "degraded"]),
  version: z.string(),
  checks: z.record(z.string(), z.string()).optional(),
});
export type HealthResponse = z.infer<typeof healthResponseSchema>;

export const API_PREFIX = "/api/v1";

export * from "./identity";
export * from "./academics";
export * from "./planner";
export * from "./rooms";
export * from "./assistant";
export * from "./roomConnection";
export * from "./forms";
export * from "./practice";
export * from "./coding";
export * from "./insights";
export * from "./career";
export * from "./knowledge";
export * from "./pyq";
export * from "./adaptive";
export * from "./optlab";
export * from "./docintel";
export * from "./diagnosis";
export * from "./learning";
