import { useCallback, useMemo, useState } from "react";
import { useMutation, useQuery } from "@apollo/client/react";
import { toast } from "sonner";
import {
  EdgeCacheLastPurgeDocument,
  PurgeServiceCacheDocument,
  SetCacheProfileDocument,
} from "@/graphql/definitions";
import { useTranslations } from "@/common/hooks/use-translations";
import {
  mutationErrorMessage,
  failedWriteKey,
} from "@/common/lib/graphql-error";
import { useAskForProtectedConfirmation } from "@/common/providers/protected-retry-context";
import {
  ProtectedConfirmationDismissed,
  withProtectedRetry,
} from "@/features/services/lib/protected-confirmation";
import {
  type LastPurge,
  lastPurgeOf,
} from "@/features/services/lib/edge-cache-state";

export interface UseEdgeCacheLastPurgeResult {
  /** null reads "Never". */
  lastPurge: LastPurge;
  loading: boolean;
  refresh: () => void;
}

type SaveErrorKey = "services.edgeCachingSaveError" | "common.outcomeUnknown";

export interface UseEdgeCacheResult {
  setCacheProfile: (id: string, profile: string) => Promise<boolean>;
  purgeCache: (id: string) => Promise<boolean>;
  saving: boolean;
  /** Why the last save was refused or got no answer; the next one clears it. */
  saveErrorKey: SaveErrorKey | null;
  clearSaveError: () => void;
  purging: boolean;
}

/**
 * Wires the Settings Edge Caching section to bex-api's `setCacheProfile` and
 * `purgeServiceCache` (Render's web-service edge caching). Each mutation
 * returns the Service's `plan`, `runningPlan`, `cacheProfile`, and
 * `savedCacheProfile`, which Apollo merges into the cached `server` document,
 * so the section re-reads the saved and active profiles on success. As on
 * Render, neither success toasts and a failed save reads under its field
 * (w1/m1201); a failed purge, which Render leaves silent, toasts.
 */
export function useEdgeCache(): UseEdgeCacheResult {
  const { t } = useTranslations();
  const [mutateProfile] = useMutation(SetCacheProfileDocument);
  const [mutatePurge] = useMutation(PurgeServiceCacheDocument);
  const [saving, setSaving] = useState(false);
  const [saveErrorKey, setSaveErrorKey] = useState<SaveErrorKey | null>(null);
  const [purging, setPurging] = useState(false);
  const askForConfirmation = useAskForProtectedConfirmation();

  const setCacheProfile = useCallback(
    async (id: string, profile: string) => {
      setSaving(true);
      setSaveErrorKey(null);
      try {
        await withProtectedRetry(askForConfirmation, (confirm) =>
          mutateProfile({ variables: { id, profile, confirm } }),
        );
        return true;
      } catch (err) {
        if (err instanceof ProtectedConfirmationDismissed) return false;
        setSaveErrorKey(failedWriteKey(err, "services.edgeCachingSaveError"));
        return false;
      } finally {
        setSaving(false);
      }
    },
    [mutateProfile, askForConfirmation],
  );

  const purgeCache = useCallback(
    async (id: string) => {
      setPurging(true);
      try {
        await withProtectedRetry(askForConfirmation, (confirm) =>
          mutatePurge({ variables: { id, confirm } }),
        );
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

  const clearSaveError = useCallback(() => setSaveErrorKey(null), []);

  return {
    setCacheProfile,
    purgeCache,
    saving,
    saveErrorKey,
    clearSaveError,
    purging,
  };
}

/**
 * Reads Render's "Last purged" for Settings → Edge Caching (w1/m1127): the
 * service's newest deploy start, edge cache purge or edge cache enable, as
 * Render's section asks for them. An error or an empty history reads "Never"
 * rather than flashing an error in the Settings card. `enabled` false (a
 * service that caches nothing, which draws no Last purged row) asks nothing.
 * The read has no window: `include` reaches the service's whole history and
 * leaves out a Restart, which keeps the cache (w1/m1201).
 */
export function useEdgeCacheLastPurge(
  serviceId: string,
  enabled = true,
): UseEdgeCacheLastPurgeResult {
  const { data, loading, refetch } = useQuery(EdgeCacheLastPurgeDocument, {
    variables: { serviceId },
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
