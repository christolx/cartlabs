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

// Last loaded values by key, kept for the lifetime of the browser session so a
// revisited page paints immediately and then refreshes in the background.
const resourceCache = new Map<string, unknown>();

/** Drop every cached value. Must run whenever the signed-in user changes. */
export function clearResourceCache() {
  resourceCache.clear();
}

/**
 * Loads client-side data after mount. The first load is deferred with
 * `setTimeout(0)` so state updates never run synchronously inside the effect.
 *
 * `fetcher` must be stable (wrap it in `useCallback`); a new identity triggers
 * a fresh load, just like the dependency list of a hand-written effect.
 *
 * `cacheKey` shows the previous value while the fresh load runs. Leave it out
 * where stale data is unsafe (checkout) or seeds uncontrolled form fields.
 */
export function useResource<T>(
  fetcher: () => Promise<T>,
  fallbackError: string,
  onSuccess?: (data: T) => void,
  cacheKey?: string,
): Resource<T> {
  const [data, setData] = useState<T | null>(() =>
    cacheKey ? ((resourceCache.get(cacheKey) as T | undefined) ?? null) : null,
  );
  const [loaded, setLoaded] = useState(() =>
    cacheKey ? resourceCache.has(cacheKey) : false,
  );
  const [error, setError] = useState("");
  const localUpdates = useRef(0);
  const updateData = useCallback<Resource<T>["setData"]>((value) => {
    localUpdates.current += 1;
    setData(value);
  }, []);
  const onSuccessRef = useRef(onSuccess);
  useEffect(() => {
    onSuccessRef.current = onSuccess;
  }, [onSuccess]);

  useEffect(() => {
    if (cacheKey && loaded) resourceCache.set(cacheKey, data);
  }, [cacheKey, data, loaded]);

  const reload = useCallback(async () => {
    setError("");
    const startedAt = localUpdates.current;
    try {
      const next = await fetcher();
      // A mutation finished while this load ran; its result is newer.
      if (startedAt !== localUpdates.current) return;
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

  return { data, setData: updateData, error, loaded, reload };
}
