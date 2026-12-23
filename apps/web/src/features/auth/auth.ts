import {
  profileSchema,
  sessionSchema,
  type LoginRequest,
  type Profile,
  type RegisterRequest,
  type Session,
} from "@campusos/api-contracts";
import { http } from "../../lib/http";
import { authedHttp, setSession } from "../../lib/session";

export async function register(input: RegisterRequest): Promise<Session> {
  const s = await http("/auth/register", sessionSchema, { method: "POST", body: input });
  setSession(s);
  return s;
}

export async function login(input: LoginRequest): Promise<Session> {
  const s = await http("/auth/login", sessionSchema, { method: "POST", body: input });
  setSession(s);
  return s;
}

export async function logout(): Promise<void> {
  try {
    await http("/auth/logout", null, { method: "POST", body: {} });
  } finally {
    setSession(null); // always forget the token locally, even if the request failed
  }
}

export const fetchProfile = (signal?: AbortSignal): Promise<Profile> => authedHttp("/me", profileSchema, { signal });
