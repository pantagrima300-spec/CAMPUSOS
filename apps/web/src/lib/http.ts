import { API_PREFIX, apiErrorSchema } from "@campusos/api-contracts";
import type { ZodType } from "zod";

/** Base URL of the API. Empty means same-origin (Vite proxies /api in dev). */
const BASE_URL: string = import.meta.env.VITE_API_BASE_URL ?? "";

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

/**
 * Sends a request and validates a successful JSON body against `schema`.
 * Non-2xx responses become ApiRequestError using the shared error envelope.
 * `X-Client: web` makes the API keep the refresh token in an HttpOnly cookie.
 */
export async function http<T>(path: string, schema: ZodType<T> | null, opts: HttpOptions = {}): Promise<T> {
  const headers: Record<string, string> = { Accept: "application/json", "X-Client": "web" };
  // FormData sets its own multipart boundary header; everything else is JSON.
  const isForm = typeof FormData !== "undefined" && opts.body instanceof FormData;
  if (opts.body !== undefined && !isForm) headers["Content-Type"] = "application/json";
  if (opts.token) headers.Authorization = `Bearer ${opts.token}`;

  let res: Response;
  try {
    res = await fetch(`${BASE_URL}${API_PREFIX}${path}`, {
      method: opts.method ?? "GET",
      headers,
      body: opts.body === undefined ? undefined : isForm ? (opts.body as FormData) : JSON.stringify(opts.body),
      credentials: "include",
      signal: opts.signal,
    });
  } catch (cause) {
    if (cause instanceof DOMException && cause.name === "AbortError") throw cause;
    throw new ApiRequestError("Cannot reach the CampusOS API. Check your connection and try again.", 0, "network_error");
  }

  if (res.status === 204 || schema === null) {
    if (!res.ok) throw await toError(res);
    return undefined as T;
  }
  if (!res.ok) throw await toError(res);

  const body: unknown = await res.json().catch(() => null);
  const parsed = schema.safeParse(body);
  if (!parsed.success) throw new ApiRequestError("Unexpected response from the API.", res.status, "bad_response");
  return parsed.data;
}

async function toError(res: Response): Promise<ApiRequestError> {
  const body: unknown = await res.json().catch(() => null);
  const env = apiErrorSchema.safeParse(body);
  if (env.success) return new ApiRequestError(env.data.error.message, res.status, env.data.error.code, env.data.error.fields);
  return new ApiRequestError("Something went wrong. Please try again.", res.status, "unknown");
}

/** Fetches a file (e.g. an export). Non-2xx responses become ApiRequestError like every other call. */
export async function httpBlob(path: string, token: string | null): Promise<Blob> {
  let res: Response;
  try {
    res = await fetch(`${BASE_URL}${API_PREFIX}${path}`, {
      headers: { "X-Client": "web", ...(token ? { Authorization: `Bearer ${token}` } : {}) },
      credentials: "include",
    });
  } catch {
    throw new ApiRequestError("Cannot reach the CampusOS API. Check your connection and try again.", 0, "network_error");
  }
  if (!res.ok) throw await toError(res);
  return res.blob();
}

export interface SseEvent {
  event: string;
  data: unknown;
}

/**
 * POSTs JSON and reads a text/event-stream reply, calling onEvent for each event as it arrives.
 * A non-2xx reply (validation, quota, auth) is an ordinary JSON error and becomes ApiRequestError before any
 * event is read. Resolves when the stream ends; aborting `signal` rejects with an AbortError.
 */
export async function httpStream(path: string, body: unknown, opts: { token?: string | null; signal?: AbortSignal }, onEvent: (e: SseEvent) => void): Promise<void> {
  const headers: Record<string, string> = { Accept: "text/event-stream", "Content-Type": "application/json", "X-Client": "web" };
  if (opts.token) headers.Authorization = `Bearer ${opts.token}`;
  let res: Response;
  try {
    res = await fetch(`${BASE_URL}${API_PREFIX}${path}`, { method: "POST", headers, body: JSON.stringify(body), credentials: "include", signal: opts.signal });
  } catch (cause) {
    if (cause instanceof DOMException && cause.name === "AbortError") throw cause;
    throw new ApiRequestError("Cannot reach the CampusOS API. Check your connection and try again.", 0, "network_error");
  }
  if (!res.ok) throw await toError(res);
  if (!res.body) throw new ApiRequestError("Unexpected response from the API.", res.status, "bad_response");
  const reader = res.body.getReader();
  const decoder = new TextDecoder();
  let buf = "";
  const flush = (block: string) => {
    let event = "message";
    const data: string[] = [];
    for (const line of block.split("\n")) {
      if (line.startsWith("event:")) event = line.slice(6).trim();
      else if (line.startsWith("data:")) data.push(line.slice(5).replace(/^ /, ""));
    }
    if (data.length === 0) return;
    try {
      onEvent({ event, data: JSON.parse(data.join("\n")) as unknown });
    } catch (e) {
      if (e instanceof SyntaxError) throw new ApiRequestError("Unexpected response from the API.", res.status, "bad_response");
      throw e;
    }
  };
  try {
    for (;;) {
      let chunk: ReadableStreamReadResult<Uint8Array>;
      try {
        chunk = await reader.read();
      } catch (cause) {
        if (cause instanceof DOMException && cause.name === "AbortError") throw cause;
        throw new ApiRequestError("The connection dropped before the answer finished.", 0, "network_error");
      }
      if (chunk.done) break;
      buf += decoder.decode(chunk.value, { stream: true }).replace(/\r\n/g, "\n");
      let i: number;
      while ((i = buf.indexOf("\n\n")) >= 0) {
        flush(buf.slice(0, i));
        buf = buf.slice(i + 2);
      }
    }
  } finally {
    void reader.cancel().catch(() => undefined);
  }
  if (buf.trim()) flush(buf);
}
