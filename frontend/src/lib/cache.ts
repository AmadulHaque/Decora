import { useCallback, useEffect, useRef, useState } from "react";
import { errorMessage } from "./api";

interface CacheEntry<T = unknown> {
  data: T;
  updatedAt: number;
}

const MAX_ENTRIES = 100;

const entries = new Map<string, CacheEntry>();
const inflight = new Map<string, Promise<unknown>>();

export function readCache<T>(key: string): T | undefined {
  return entries.get(key)?.data as T | undefined;
}

export function writeCache<T>(key: string, data: T): void {
  entries.delete(key);
  entries.set(key, { data, updatedAt: Date.now() });
  while (entries.size > MAX_ENTRIES) {
    const oldest = entries.keys().next().value;
    if (oldest === undefined) break;
    entries.delete(oldest);
  }
}

export function clearCache(key?: string): void {
  if (key === undefined) entries.clear();
  else entries.delete(key);
}

/**
 * Runs `load`, writes the result to the cache and shares the request with any
 * other caller that asks for the same key while it is still in flight.
 */
export async function fetchCached<T>(
  key: string,
  load: () => Promise<T>,
  force = false,
): Promise<T> {
  if (!force) {
    const pending = inflight.get(key) as Promise<T> | undefined;
    if (pending) return pending;
  }
  const promise = load()
    .then((data) => {
      writeCache(key, data);
      return data;
    })
    .finally(() => {
      if (inflight.get(key) === promise) inflight.delete(key);
    });
  inflight.set(key, promise);
  return promise;
}

export interface CachedQuery<T> {
  data: T | undefined;
  error: string;
  loading: boolean;
  refreshing: boolean;
  refresh: () => void;
  revalidate: () => Promise<void>;
  setData: (next: T | ((prev: T | undefined) => T | undefined)) => void;
}

interface QueryState<T> {
  key: string;
  data: T | undefined;
  error: string;
  loading: boolean;
  refreshing: boolean;
}

function stateFor<T>(key: string): QueryState<T> {
  const cached = key ? readCache<T>(key) : undefined;
  return {
    key,
    data: cached,
    error: "",
    loading: key !== "" && cached === undefined,
    refreshing: false,
  };
}

/**
 * Stale-while-revalidate cache for page data.
 *
 * A remount paints the cached value immediately (no skeleton), then revalidates
 * in the background and swaps in the fresh value when it arrives.
 */
export function useCachedQuery<T>(
  key: string,
  load: () => Promise<T>,
  refreshKey = 0,
  enabled = true,
): CachedQuery<T> {
  const loadRef = useRef(load);
  loadRef.current = load;

  const activeKey = enabled ? key : "";
  const [state, setState] = useState<QueryState<T>>(() => stateFor<T>(activeKey));
  const [tick, setTick] = useState(0);

  // Reset synchronously during render when the key changes so the new key's
  // cached value paints on this pass instead of flashing the previous value.
  if (state.key !== activeKey) {
    setState(stateFor<T>(activeKey));
  }

  const applyData = useCallback(
    (next: T | ((prev: T | undefined) => T | undefined)) => {
      setState((prev) => {
        const value =
          typeof next === "function"
            ? (next as (previous: T | undefined) => T | undefined)(prev.data)
            : next;
        if (activeKey && value !== undefined) writeCache(activeKey, value);
        return {
          ...prev,
          data: value,
          error: "",
          loading: false,
          refreshing: false,
        };
      });
    },
    [activeKey],
  );

  const revalidate = useCallback(async () => {
    if (!activeKey) return;
    try {
      const data = await fetchCached(activeKey, () => loadRef.current(), true);
      setState({ key: activeKey, data, error: "", loading: false, refreshing: false });
    } catch (e) {
      setState((prev) =>
        prev.key === activeKey
          ? { ...prev, error: errorMessage(e), loading: false, refreshing: false }
          : prev,
      );
    }
  }, [activeKey]);

  useEffect(() => {
    if (!activeKey) return;
    let alive = true;
    setState((prev) =>
      prev.key === activeKey
        ? {
            ...prev,
            loading: prev.data === undefined,
            refreshing: prev.data !== undefined,
          }
        : prev,
    );
    fetchCached(activeKey, () => loadRef.current())
      .then((data) => {
        if (!alive) return;
        setState({ key: activeKey, data, error: "", loading: false, refreshing: false });
      })
      .catch((e) => {
        if (!alive) return;
        setState((prev) =>
          prev.key === activeKey
            ? { ...prev, error: errorMessage(e), loading: false, refreshing: false }
            : prev,
        );
      });
    return () => {
      alive = false;
    };
  }, [activeKey, refreshKey, tick]);

  const refresh = useCallback(() => setTick((value) => value + 1), []);

  return {
    data: state.data,
    error: state.error,
    loading: state.loading,
    refreshing: state.refreshing,
    refresh,
    revalidate,
    setData: applyData,
  };
}
