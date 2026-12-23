import { useFocusEffect } from "@react-navigation/native";
import { useCallback, useRef, useState } from "react";
import type { FieldErrors } from "@campusos/api-contracts";
import { ApiRequestError } from "../../lib/http";

/** Loads data whenever the screen gains focus, so returning from a form shows fresh data. */
export function useLoad<T>(fn: (signal: AbortSignal) => Promise<T>, deps: readonly unknown[] = []) {
  const [data, setData] = useState<T | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const fnRef = useRef(fn);
  fnRef.current = fn;
  const [tick, setTick] = useState(0);

  useFocusEffect(
    useCallback(() => {
      const ctl = new AbortController();
      setLoading(true);
      fnRef
        .current(ctl.signal)
        .then((d) => {
          setData(d);
          setError(null);
        })
        .catch((e: unknown) => {
          if (ctl.signal.aborted) return;
          setError(e instanceof ApiRequestError ? e.message : "Something went wrong. Please try again.");
        })
        .finally(() => {
          if (!ctl.signal.aborted) setLoading(false);
        });
      return () => ctl.abort();
    // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [tick, ...deps]),
  );
  return { data, error, loading, reload: () => setTick((n) => n + 1) };
}

/** Wraps a write: tracks pending state and maps API errors to field errors or a banner. */
export function useSubmit() {
  const [pending, setPending] = useState(false);
  const [errors, setErrors] = useState<FieldErrors>({});
  const [banner, setBanner] = useState<string | null>(null);

  async function run(action: () => Promise<unknown>, onOk?: () => void): Promise<boolean> {
    setPending(true);
    setErrors({});
    setBanner(null);
    try {
      await action();
      onOk?.();
      return true;
    } catch (e) {
      if (e instanceof ApiRequestError) {
        const fields = Object.fromEntries(Object.entries(e.fields).map(([k, v]) => [k, v.charAt(0).toUpperCase() + v.slice(1)]));
        setErrors(fields);
        setBanner(Object.keys(fields).length ? null : e.message);
      } else setBanner("Something went wrong. Please try again.");
      return false;
    } finally {
      setPending(false);
    }
  }
  return { pending, errors, setErrors, banner, setBanner, run };
}
