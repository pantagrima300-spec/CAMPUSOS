import { sessionSchema, type Session } from "@campusos/api-contracts";
import type { ZodType } from "zod";
import { ApiRequestError, http, type HttpOptions } from "./http";
import { tokenStore } from "./tokenStore";

/** Access token: memory only. Refresh token: secure storage (see tokenStore). */
let accessToken: string | null = null;
let inflight: Promise<Session | null> | null = null;

/** Stores a fresh session. Mobile clients must receive a refresh token. */
export async function startSession(s: Session): Promise<void> {
  if (!s.refresh_token) throw new ApiRequestError("Unexpected response from the server.", 200, "bad_response");
  // Persist the rotated token BEFORE exposing the session, so a crash cannot leave a stale token behind.
  await tokenStore.set(s.refresh_token);
  accessToken = s.access_token;
}

export async function endSession(): Promise<void> {
  accessToken = null;
  await tokenStore.clear();
}

export const getAccessToken = (): string | null => accessToken;

/**
 * Exchanges the stored refresh token for a new session (single-flight).
 * Resolves null when there is no usable session. A network failure rejects
 * WITHOUT deleting the token, so being offline never signs the student out.
 */
export function refreshSession(): Promise<Session | null> {
  inflight ??= (async () => {
    const stored = await tokenStore.get();
    if (!stored) return null;
    try {
      const s = await http("/auth/refresh", sessionSchema, { method: "POST", body: { refresh_token: stored } });
      await startSession(s);
      return s;
    } catch (e) {
      if (e instanceof ApiRequestError && e.status === 401) {
        await endSession();
        return null;
      }
      throw e;
    }
  })().finally(() => {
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
