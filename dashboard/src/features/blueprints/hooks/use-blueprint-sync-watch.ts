import { useEffect, useState } from "react";
import { config } from "@/config/config";
import {
  RESOURCE_POLL_INTERVAL_MS,
  useConvergingPoll,
} from "@/common/lib/polling";
import { isForbiddenError, isNotFoundError } from "@/common/lib/graphql-error";

interface WatchQuery {
  startPolling: (ms: number) => void;
  stopPolling: () => void;
  refetch: () => Promise<unknown>;
  observable: { getCurrentResult: () => { loading: boolean } };
  error?: Error;
}

/** The stream only invalidates. Always read through the normal scoped query. */
export function useBlueprintSyncWatch(
  { startPolling, stopPolling, refetch, observable, error }: WatchQuery,
  blueprintId: string,
  ownerId: string | null | undefined,
  syncId: string | undefined,
  enabled: boolean,
  applying: boolean,
) {
  const [connected, setConnected] = useState(false);
  // Clock-based expiry still needs a baseline check. Only fall back to
  // fast polling for a bounded time when live updates are unavailable.
  const retry = !!error && !isNotFoundError(error) && !isForbiddenError(error);
  useConvergingPoll(
    startPolling,
    stopPolling,
    false,
    enabled || retry,
    applying && !connected ? (syncId ?? blueprintId) : undefined,
  );

  useEffect(() => {
    if (!enabled) return;
    const params = new URLSearchParams();
    if (ownerId) params.set("ownerId", ownerId);
    if (syncId) params.set("syncId", syncId);
    const url = `${config.apiBaseUrl}/v1/blueprints/${encodeURIComponent(blueprintId)}/syncs/subscribe?${params}`;
    let source: EventSource | undefined;
    let retryTimer: ReturnType<typeof setTimeout> | undefined;
    let disposed = false;
    let refreshing = false;
    let dirty = false;

    // Apollo can share a pending poll with refetch. In that case (or for
    // hints received during our own request), read once more afterwards.
    function refresh() {
      if (disposed || document.hidden) return;
      if (refreshing) {
        dirty = true;
        return;
      }
      refreshing = true;
      dirty = observable.getCurrentResult().loading;
      void refetch()
        .catch(() => undefined)
        .finally(() => {
          refreshing = false;
          if (dirty) refresh();
        });
    }
    function close() {
      clearTimeout(retryTimer);
      source?.close();
      source = undefined;
    }
    function connect() {
      if (document.hidden || disposed || source) return;
      try {
        source = new EventSource(url, { withCredentials: true });
      } catch {
        return; // no EventSource support, keep polling
      }
      const current = source;
      // The first message comes AFTER LISTEN, including on native reconnect.
      current.onmessage = () => {
        if (current !== source) return;
        setConnected(true);
        refresh();
      };
      current.onerror = () => {
        if (current !== source) return;
        setConnected(false);
        if (current.readyState !== EventSource.CLOSED) return;
        // A replacement can make admission fail before the first event.
        close();
        refresh();
        retryTimer = setTimeout(connect, RESOURCE_POLL_INTERVAL_MS);
      };
    }
    function visibilityChanged() {
      if (document.hidden) {
        setConnected(false);
        close();
      } else {
        connect();
        if (!source) refresh();
      }
    }
    connect();
    document.addEventListener("visibilitychange", visibilityChanged);
    return () => {
      disposed = true;
      document.removeEventListener("visibilitychange", visibilityChanged);
      close();
    };
  }, [blueprintId, ownerId, syncId, enabled, refetch, observable]);
}
