import { sessionSchema, type Session } from "@campusos/api-contracts";
import type { ZodType } from "zod";
import { ApiRequestError, http, httpBlob, type HttpOptions } from "./http";

/**
 * The access token lives only in memory (never localStorage), so an XSS bug
 * cannot read a long-lived credential. The refresh token is an HttpOnly cookie
 * that JavaScript cannot see; reloading the page restores the session by
 * calling /auth/refresh.
 */
let accessToken: string | null = null;
let inflight: Promise<Session | null> | null = null;

export function setSession(s: Session | null): void {
  accessToken = s?.access_token ?? null;
}

/** Single-flight refresh. Resolves null when there is no valid session. */
export function refreshSession(): Promise<Session | null> {
  inflight ??= http("/auth/refresh", sessionSchema, { method: "POST", body: {} })
    .then((s) => {
      accessToken = s.access_token;
      return s;
    })
    .catch((e: unknown) => {
      if (e instanceof ApiRequestError && e.status === 401) {
        accessToken = null;
        return null;
      }
      throw e;
    })
    .finally(() => {
      inflight = null;
    });
  return inflight;
}

/** Authenticated request. On 401 it refreshes once and retries. */
export async function authedHttp<T>(path: string, schema: ZodType<T> | null, opts: Omit<HttpOptions, "token"> = {}): Promise<T> {
  try {
    return await http(path, schema, { ...opts, token: accessToken });
  } catch (e) {
    if (!(e instanceof ApiRequestError) || e.status !== 401) throw e;
    const s = await refreshSession();
    if (!s) throw e;
    return http(path, schema, { ...opts, token: accessToken });
  }
}

/** Authenticated file download (refreshes once on 401, like authedHttp). */
export async function authedDownload(path: string): Promise<Blob> {
  try {
    return await httpBlob(path, accessToken);
  } catch (e) {
    if (!(e instanceof ApiRequestError) || e.status !== 401) throw e;
    const s = await refreshSession();
    if (!s) throw e;
    return httpBlob(path, accessToken);
  }
}
