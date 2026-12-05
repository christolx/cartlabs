"use client";

import {
  useCallback,
  useEffect,
  useRef,
  useState,
  type Dispatch,
  type SetStateAction,
} from "react";
import { errorMessage } from "@/lib/api/browser";

export type Resource<T> = {
  /** Last successfully loaded value; `null` until the first load succeeds. */
  data: T | null;
  /** Replace data locally, e.g. after a mutation returns the new record. */
  setData: Dispatch<SetStateAction<T | null>>;
  /** Error message from the latest failed load; cleared when a load starts. */
  error: string;
  /** True once any load has succeeded, even when the loaded value is null. */
  loaded: boolean;
  /** Fetch again. Never rejects: failures land in `error`. */
  reload: () => Promise<void>;
};

/**
 * Loads client-side data after mount. The first load is deferred with
 * `setTimeout(0)` so state updates never run synchronously inside the effect.
 *
 * `fetcher` must be stable (wrap it in `useCallback`); a new identity triggers
 * a fresh load, just like the dependency list of a hand-written effect.
 */
export function useResource<T>(
  fetcher: () => Promise<T>,
  fallbackError: string,
  onSuccess?: (data: T) => void,
): Resource<T> {
  const [data, setData] = useState<T | null>(null);
  const [loaded, setLoaded] = useState(false);
  const [error, setError] = useState("");
  const onSuccessRef = useRef(onSuccess);
  useEffect(() => {
    onSuccessRef.current = onSuccess;
  }, [onSuccess]);

  const reload = useCallback(async () => {
    setError("");
    try {
      const next = await fetcher();
      setData(next);
      setLoaded(true);
      onSuccessRef.current?.(next);
    } catch (cause) {
      setError(errorMessage(cause, fallbackError));
    }
  }, [fetcher, fallbackError]);

  useEffect(() => {
    const timer = window.setTimeout(() => void reload(), 0);
    return () => window.clearTimeout(timer);
  }, [reload]);

  return { data, setData, error, loaded, reload };
}
