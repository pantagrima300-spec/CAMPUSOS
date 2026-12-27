import { API_PREFIX, apiErrorSchema } from "@campusos/api-contracts";
import type { ZodType } from "zod";

export const BASE_URL = process.env.EXPO_PUBLIC_API_BASE_URL ?? "http://localhost:8080";

export class ApiRequestError extends Error {
  constructor(
    message: string,
    readonly status: number,
    readonly code: string,
    readonly fields: Record<string, string> = {},
  ) {
    super(message);
    this.name = "ApiRequestError";
  }
}

export interface HttpOptions {
  method?: "GET" | "POST" | "PUT" | "PATCH" | "DELETE";
  body?: unknown;
  token?: string | null;
  signal?: AbortSignal;
}

export async function http<T>(path: string, schema: ZodType<T> | null, opts: HttpOptions = {}): Promise<T> {
  const headers: Record<string, string> = { Accept: "application/json" };
  const isForm = typeof FormData !== "undefined" && opts.body instanceof FormData;
  if (opts.body !== undefined && !isForm) headers["Content-Type"] = "application/json";
  if (opts.token) headers.Authorization = `Bearer ${opts.token}`;

  let res: Response;
  try {
    res = await fetch(`${BASE_URL}${API_PREFIX}${path}`, {
      method: opts.method ?? "GET",
      headers,
      body: opts.body === undefined ? undefined : isForm ? (opts.body as FormData) : JSON.stringify(opts.body),
      signal: opts.signal,
    });
  } catch (cause) {
    if (cause instanceof Error && cause.name === "AbortError") throw cause;
    throw new ApiRequestError("Cannot reach the CampusOS server. Check your connection and try again.", 0, "network_error");
  }

  if (!res.ok) throw await toError(res);
  if (res.status === 204 || schema === null) return undefined as T;

  const body: unknown = await res.json().catch(() => null);
  const parsed = schema.safeParse(body);
  if (!parsed.success) throw new ApiRequestError("Unexpected response from the server.", res.status, "bad_response");
  return parsed.data;
}

async function toError(res: Response): Promise<ApiRequestError> {
  const body: unknown = await res.json().catch(() => null);
  const env = apiErrorSchema.safeParse(body);
  if (env.success) return new ApiRequestError(env.data.error.message, res.status, env.data.error.code, env.data.error.fields);
  return new ApiRequestError("Something went wrong. Please try again.", res.status, "unknown");
}
