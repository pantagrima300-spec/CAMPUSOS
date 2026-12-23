import type { Profile } from "@campusos/api-contracts";
import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from "react";
import { fetchProfile } from "../auth/auth";

interface ProfileContextValue {
  profile: Profile | null;
  error: string | null;
  loading: boolean;
  reload: () => void;
  setProfile: (p: Profile) => void;
}

const ProfileContext = createContext<ProfileContextValue | null>(null);

/** Loads the signed-in student's profile. Mount only while authenticated. */
export function ProfileProvider({ children }: { children: ReactNode }) {
  const [profile, setProfile] = useState<Profile | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [attempt, setAttempt] = useState(0);

  useEffect(() => {
    const ctrl = new AbortController();
    setError(null);
    fetchProfile(ctrl.signal)
      .then(setProfile)
      .catch((e: unknown) => {
        if (ctrl.signal.aborted) return;
        setError(e instanceof Error ? e.message : "Could not load your profile.");
      });
    return () => ctrl.abort();
  }, [attempt]);

  const reload = useCallback(() => setAttempt((n) => n + 1), []);
  const value = useMemo(() => ({ profile, error, loading: !profile && !error, reload, setProfile }), [profile, error, reload]);
  return <ProfileContext.Provider value={value}>{children}</ProfileContext.Provider>;
}

export function useProfile(): ProfileContextValue {
  const ctx = useContext(ProfileContext);
  if (!ctx) throw new Error("useProfile must be used inside <ProfileProvider>");
  return ctx;
}
