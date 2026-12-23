import {
  healthResponseSchema,
  profileSchema,
  sessionSchema,
  type HealthResponse,
  type LoginRequest,
  type Profile,
  type RegisterRequest,
  type Session,
} from "@campusos/api-contracts";
import { ApiRequestError, http } from "../../lib/http";
import { authedHttp, endSession, startSession } from "../../lib/session";
import { tokenStore } from "../../lib/tokenStore";

export async function register(input: RegisterRequest): Promise<Session> {
  const s = await http("/auth/register", sessionSchema, { method: "POST", body: input });
  await startSession(s);
  return s;
}

export async function login(input: LoginRequest): Promise<Session> {
  const s = await http("/auth/login", sessionSchema, { method: "POST", body: input });
  await startSession(s);
  return s;
}

/** Revokes the session on the server (best effort) and always clears local credentials. */
export async function logout(): Promise<void> {
  try {
    const token = await tokenStore.get();
    if (token) await http("/auth/logout", null, { method: "POST", body: { refresh_token: token } });
  } catch {
    // Offline sign-out still removes local credentials; the server token expires on its own.
  } finally {
    await endSession();
  }
}

export const fetchProfile = (signal?: AbortSignal): Promise<Profile> => authedHttp("/me", profileSchema, { signal });

/** 503 "degraded" health bodies are a result, not an error. */
export async function fetchHealth(signal?: AbortSignal): Promise<HealthResponse> {
  try {
    return await http("/health", healthResponseSchema, { signal });
  } catch (e) {
    if (e instanceof ApiRequestError && e.status === 503) return { status: "degraded", version: "unknown" };
    throw e;
  }
}
