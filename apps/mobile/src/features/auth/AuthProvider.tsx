import type { LoginRequest, RegisterRequest } from "@campusos/api-contracts";
import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from "react";
import { refreshSession } from "../../lib/session";
import * as authApi from "./auth";

type AuthState =
  | { status: "loading" }
  | { status: "anonymous" }
  | { status: "authenticated" }
  /** Stored credentials exist but the server could not be reached; do not sign the student out. */
  | { status: "offline" };

interface AuthContextValue {
  state: AuthState;
  retry: () => void;
  signIn: (input: LoginRequest) => Promise<void>;
  signUp: (input: RegisterRequest) => Promise<void>;
  signOut: () => Promise<void>;
}

const AuthContext = createContext<AuthContextValue | null>(null);

export function AuthProvider({ children }: { children: ReactNode }) {
  const [state, setState] = useState<AuthState>({ status: "loading" });
  const [attempt, setAttempt] = useState(0);

  // Restore the session on launch from the refresh token in secure storage.
  useEffect(() => {
    let cancelled = false;
    setState({ status: "loading" });
    refreshSession()
      .then((s) => !cancelled && setState({ status: s ? "authenticated" : "anonymous" }))
      .catch(() => !cancelled && setState({ status: "offline" }));
    return () => {
      cancelled = true;
    };
  }, [attempt]);

  const signIn = useCallback(async (input: LoginRequest) => {
    await authApi.login(input);
    setState({ status: "authenticated" });
  }, []);
  const signUp = useCallback(async (input: RegisterRequest) => {
    await authApi.register(input);
    setState({ status: "authenticated" });
  }, []);
  const signOut = useCallback(async () => {
    await authApi.logout();
    setState({ status: "anonymous" });
  }, []);
  const retry = useCallback(() => setAttempt((n) => n + 1), []);

  const value = useMemo(() => ({ state, retry, signIn, signUp, signOut }), [state, retry, signIn, signUp, signOut]);
  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export function useAuth(): AuthContextValue {
  const ctx = useContext(AuthContext);
  if (!ctx) throw new Error("useAuth must be used inside <AuthProvider>");
  return ctx;
}
