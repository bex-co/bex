import { useCallback, useMemo, useState } from "react";
import { useMutation, useQuery } from "@apollo/client/react";
import { toast } from "sonner";
import {
  EdgeCacheEventsDocument,
  PurgeServiceCacheDocument,
  SetCacheProfileDocument,
} from "@/graphql/definitions";
import { useTranslations } from "@/common/hooks/use-translations";
import { mutationErrorMessage } from "@/common/lib/graphql-error";
import { useAskForProtectedConfirmation } from "@/common/providers/protected-retry-context";
import {
  ProtectedConfirmationDismissed,
  withProtectedRetry,
} from "@/features/services/lib/protected-confirmation";

/** Comma-joined edge-cache event types matching `service-event-catalog.ts`. */
export const EDGE_CACHE_EVENT_TYPES =
  "edge_cache_enabled,edge_cache_disabled,edge_cache_purged";

/** Render's `?et=` query param value for the Edge Cache event group. */
export const EDGE_CACHE_RENDER_EVENT_TYPES =
  "EdgeCacheEnabled,EdgeCacheDisabled,EdgeCachePurged";

const EDGE_CACHE_EVENTS_LIMIT = 5;
const EDGE_CACHE_EVENTS_WINDOW_MS = 720 * 60 * 60 * 1000;
const EDGE_CACHE_REFRESH_SKEW_MS = 5_000;

export interface EdgeCacheEventView {
  id: string;
  type: string;
  timestamp: string;
  actorEmail: string | null;
}

export interface UseEdgeCacheEventsResult {
  events: EdgeCacheEventView[];
  loading: boolean;
  refresh: () => void;
}

function edgeCacheEventsWindow(skewMs = 0) {
  const end = Date.now() + skewMs;
  return {
    startTime: new Date(end - EDGE_CACHE_EVENTS_WINDOW_MS).toISOString(),
    endTime: new Date(end).toISOString(),
  };
}

export interface UseEdgeCacheResult {
  setCacheProfile: (id: string, profile: string) => Promise<boolean>;
  purgeCache: (id: string) => Promise<boolean>;
  saving: boolean;
  purging: boolean;
}

/**
 * Wires the Settings Edge Caching section to bex-api's `setCacheProfile` and
 * `purgeServiceCache` (Render's web-service edge caching). Each mutation
 * returns the Service's `plan`, `runningPlan`, `cacheProfile`, and
 * `savedCacheProfile`, which Apollo merges into the cached `server` document,
 * so the section re-reads the saved and active profiles on success.
 */
export function useEdgeCache(): UseEdgeCacheResult {
  const { t } = useTranslations();
  const [mutateProfile] = useMutation(SetCacheProfileDocument);
  const [mutatePurge] = useMutation(PurgeServiceCacheDocument);
  const [saving, setSaving] = useState(false);
  const [purging, setPurging] = useState(false);
  const askForConfirmation = useAskForProtectedConfirmation();

  const setCacheProfile = useCallback(
    async (id: string, profile: string) => {
      setSaving(true);
      try {
        await withProtectedRetry(askForConfirmation, (confirm) =>
          mutateProfile({ variables: { id, profile, confirm } }),
        );
        toast.success(t("services.edgeCachingSaved"));
        return true;
      } catch (err) {
        if (err instanceof ProtectedConfirmationDismissed) return false;
        toast.error(mutationErrorMessage(err, t("services.edgeCachingError")));
        return false;
      } finally {
        setSaving(false);
      }
    },
    [mutateProfile, t, askForConfirmation],
  );

  const purgeCache = useCallback(
    async (id: string) => {
      setPurging(true);
      try {
        await withProtectedRetry(askForConfirmation, (confirm) =>
          mutatePurge({ variables: { id, confirm } }),
        );
        toast.success(t("services.edgeCachingPurged"));
        return true;
      } catch (err) {
        if (err instanceof ProtectedConfirmationDismissed) return false;
        toast.error(
          mutationErrorMessage(err, t("services.edgeCachingPurgeError")),
        );
        return false;
      } finally {
        setPurging(false);
      }
    },
    [mutatePurge, t, askForConfirmation],
  );

  return { setCacheProfile, purgeCache, saving, purging };
}

/**
 * Reads the most recent edge-cache activity (`edge_cache_enabled`,
 * `edge_cache_disabled`, `edge_cache_purged`) for Settings → Edge Caching.
 * Errors and empty histories degrade silently so the Settings card never
 * flashes an error or empty table chrome.
 */
export function useEdgeCacheEvents(serviceId: string): UseEdgeCacheEventsResult {
  const [window] = useState(() => edgeCacheEventsWindow());
  const variables = useMemo(
    () => ({
      serviceId,
      type: EDGE_CACHE_EVENT_TYPES,
      startTime: window.startTime,
      endTime: window.endTime,
      limit: EDGE_CACHE_EVENTS_LIMIT,
    }),
    [serviceId, window.startTime, window.endTime],
  );
  const { data, loading, refetch } = useQuery(EdgeCacheEventsDocument, {
    variables,
    fetchPolicy: "cache-and-network",
    errorPolicy: "all",
  });

  const events = useMemo<EdgeCacheEventView[]>(() => {
    const out: EdgeCacheEventView[] = [];
    for (const row of data?.serviceEvents ?? []) {
      if (!row?.id || !row.type || !row.timestamp) continue;
      const email = row.details?.edgeCacheTrigger?.user?.email?.trim() || null;
      out.push({
        id: row.id,
        type: row.type,
        timestamp: row.timestamp,
        actorEmail: email,
      });
    }
    return out;
  }, [data]);

  const refresh = useCallback(() => {
    const nextWindow = edgeCacheEventsWindow(EDGE_CACHE_REFRESH_SKEW_MS);
    void refetch({
      serviceId,
      type: EDGE_CACHE_EVENT_TYPES,
      startTime: nextWindow.startTime,
      endTime: nextWindow.endTime,
      limit: EDGE_CACHE_EVENTS_LIMIT,
    }).catch(() => {});
  }, [refetch, serviceId]);

  return {
    events,
    loading: loading && data === undefined,
    refresh,
  };
}
