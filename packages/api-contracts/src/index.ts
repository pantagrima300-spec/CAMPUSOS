import { z } from "zod";


export const apiErrorSchema = z.object({
  error: z.object({
    code: z.string(),
    message: z.string(),
    fields: z.record(z.string(), z.string()).optional(),
  }),
});
export type ApiError = z.infer<typeof apiErrorSchema>;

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
