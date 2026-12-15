import { useCallback, useMemo, useState } from "react";
import { useMutation, useQuery } from "@apollo/client/react";
import { toast } from "sonner";
import {
  EdgeCacheLastPurgeDocument,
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
import {
  type LastPurge,
  lastPurgeOf,
} from "@/features/services/lib/edge-cache-state";

// bex-api reads events at most 720 hours back (BEX_MAX_QUERY_HOURS).
const LAST_PURGE_WINDOW_MS = 720 * 60 * 60 * 1000;

export interface UseEdgeCacheLastPurgeResult {
  /** null reads "Never". */
  lastPurge: LastPurge;
  loading: boolean;
  refresh: () => void;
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
 * Reads Render's "Last purged" for Settings → Edge Caching (w1/m1127): the
 * service's newest deploy start, edge cache purge or edge cache enable, as
 * Render's section asks for them. An error or an empty history reads "Never"
 * rather than flashing an error in the Settings card. `enabled` false (a
 * service that caches nothing, which draws no Last purged row) asks nothing.
 * The window has no end, so an event made after the page opened is read.
 */
export function useEdgeCacheLastPurge(
  serviceId: string,
  enabled = true,
): UseEdgeCacheLastPurgeResult {
  const [startTime] = useState(() =>
    new Date(Date.now() - LAST_PURGE_WINDOW_MS).toISOString(),
  );
  const { data, loading, refetch } = useQuery(EdgeCacheLastPurgeDocument, {
    variables: { serviceId, startTime },
    skip: !enabled,
    fetchPolicy: "cache-and-network",
    errorPolicy: "all",
  });

  const lastPurge = useMemo(
    () => lastPurgeOf(data?.serviceEvents?.[0]),
    [data],
  );

  const refresh = useCallback(() => {
    if (enabled) void refetch().catch(() => {});
  }, [enabled, refetch]);

  return {
    lastPurge,
    loading: loading && data === undefined,
    refresh,
  };
}
