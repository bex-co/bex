import { useApolloClient, useMutation, useQuery } from "@apollo/client/react";
import { refreshServer } from "@/features/services/lib/refresh-server";
import {
  savedKey,
  type SavedKeys,
  type StartedDeploy,
} from "@/features/services/hooks/use-open-started-deploy";
import { useKeptAnswer } from "@/common/hooks/use-last-answer";
import { useCallback, useState } from "react";
import { toast } from "sonner";

import {
  AddDiskDocument,
  DiskSnapshotHealthDocument,
  DiskSnapshotsDocument,
  DisksDocument,
  RemoveDiskDocument,
  RestoreDiskSnapshotDocument,
  UpdateDiskDocument,
} from "@/graphql/definitions";
import { adminOnlyErrorMessage } from "@/features/capabilities/lib/admin-only";
import {
  RESOURCE_POLL_INTERVAL_MS,
  skipPollWhenHidden,
  useConvergingPoll,
} from "@/common/lib/polling";
import { useTranslations } from "@/common/hooks/use-translations";
import { DASHBOARD_DISK_NAME } from "@/features/services/lib/disk";

/** A service's persistent disk, as the Disk tab presents it. */
export interface DiskView {
  id: string;
  name: string;
  mountPath: string;
  sizeGB: number;
  serviceId: string;
}

/** One stored snapshot. `snapshotKey` expires 24 hours after it is listed. */
export interface DiskSnapshotView {
  createdAt: string;
  snapshotKey: string;
  instanceId: string;
}

export interface UseDiskResult {
  /** The service's disk, or null when it has none. */
  disk: DiskView | null;
  loading: boolean;
  error: Error | undefined;
  /** The disk is older than a refresh that failed (`useKeptAnswer`). */
  stale: boolean;
  refetch: () => Promise<void>;
}

/**
 * Reads the one disk a service may have. Render allows at most one per service,
 * so the list query is collapsed to a single value here rather than making every
 * caller reason about an array that can only ever hold zero or one entry.
 */
export function useDisk(
  serviceId: string,
  // A Free service's Disk tab is the upgrade dialog alone (w1/m693): it has
  // no disk to read or poll.
  { skip = false }: { skip?: boolean } = {},
): UseDiskResult {
  const { data, loading, error, stale, refetch } = useKeptAnswer(
    useQuery(DisksDocument, {
      variables: { serviceId },
      skip,
      fetchPolicy: "cache-and-network",
      errorPolicy: "none",
      pollInterval: RESOURCE_POLL_INTERVAL_MS,
      skipPollAttempt: skipPollWhenHidden,
    }),
  );

  const refetchDisk = useCallback(async () => {
    await refetch();
  }, [refetch]);

  // The generated types are nullable field-by-field (GraphQL's schema allows
  // it); normalize once here so no component has to defend against a disk with
  // a null mount path.
  const first = data?.disks?.[0];
  return {
    disk: first
      ? {
          id: first.id ?? "",
          name: first.name ?? "",
          mountPath: first.mountPath ?? "",
          sizeGB: first.sizeGB ?? 0,
          serviceId: first.serviceId ?? "",
        }
      : null,
    // Only the FIRST load counts as loading. This query is cache-and-network and
    // polls, so Apollo raises `loading` again on every background refetch — and
    // a diskless service has nothing else to render, so the caller would swap
    // its add form for a skeleton every few seconds and destroy the mount path
    // the tenant was halfway through typing. Verified against production
    // 2026-08-24: the form vanished ~2s after opening, and the skeleton
    // appeared in the same frame. Once `data` has arrived, an empty list is a
    // real answer ("no disk"), not a pending one.
    loading: loading && data === undefined,
    error,
    stale,
    refetch: refetchDisk,
  };
}

export interface UseDiskSnapshotsResult {
  snapshots: DiskSnapshotView[];
  loading: boolean;
  error: Error | undefined;
  /** The list is older than a refresh that failed (`useKeptAnswer`). */
  stale: boolean;
  refetch: () => Promise<void>;
}

/**
 * Lists a disk's snapshots. Skipped entirely when the service has no disk, so a
 * diskless service never asks the API for snapshots that cannot exist.
 */
export function useDiskSnapshots(
  diskId: string | null,
): UseDiskSnapshotsResult {
  const { data, loading, error, stale, refetch } = useKeptAnswer(
    useQuery(DiskSnapshotsDocument, {
      variables: { id: diskId ?? "" },
      skip: !diskId,
      fetchPolicy: "cache-and-network",
      errorPolicy: "none",
    }),
  );

  const refetchSnapshots = useCallback(async () => {
    await refetch();
  }, [refetch]);

  return {
    snapshots: (data?.diskSnapshots ?? []).flatMap((s) =>
      s?.snapshotKey
        ? [
            {
              createdAt: s.createdAt ?? "",
              snapshotKey: s.snapshotKey,
              instanceId: s.instanceId ?? "",
            },
          ]
        : [],
    ),
    // First load only, for the same reason as useDisk above: otherwise the
    // snapshots card flashes a skeleton over the list on every refetch.
    loading: loading && data === undefined,
    error,
    stale,
    refetch: refetchSnapshots,
  };
}

export interface UseDiskMutationsResult {
  addDisk: (input: { mountPath: string; sizeGB: number }) => Promise<boolean>;
  growDisk: (diskId: string, sizeGB: number) => Promise<boolean>;
  deleteDisk: (diskId: string) => Promise<boolean>;
  restoreSnapshot: (diskId: string, snapshotKey: string) => Promise<boolean>;
  /** Why the last add failed (the server's reason, else generic copy), kept visible beside the toast. */
  addError: string | null;
  clearAddError: () => void;
  busy: boolean;
}

/**
 * The disk write verbs. Each one refetches before resolving, so the caller's UI
 * reflects the server rather than an optimistic guess — attaching a disk
 * redeploys the service, and a restore stops it, so what the API decided is the
 * only thing worth showing. A save that started a deploy reads the service
 * again too, so its header shows the deploy at once; the page stays, as
 * Render's Disk page does (w7/m1098).
 */
export function useDiskMutations(
  serviceId: string,
  refetch: () => Promise<void>,
): UseDiskMutationsResult {
  const { t } = useTranslations();
  const client = useApolloClient();
  const [busy, setBusy] = useState(false);
  const [addError, setAddError] = useState<string | null>(null);
  const [addDiskMutation] = useMutation(AddDiskDocument);
  const [updateDiskMutation] = useMutation(UpdateDiskDocument);
  const [removeDiskMutation] = useMutation(RemoveDiskDocument);
  const [restoreMutation] = useMutation(RestoreDiskSnapshotDocument);

  const run = useCallback(
    async (
      // Resolves to what the write answers of the deploy it started.
      action: () => Promise<StartedDeploy | null | undefined>,
      // The toast's texts, and the values they name.
      { values, ...keys }: SavedKeys & { values?: Record<string, string> },
      onError?: (message: string) => void,
    ) => {
      setBusy(true);
      try {
        const saved = await action();
        // The write has landed: a failed read of the service is its poll's.
        if (saved?.latestDeployId)
          void refreshServer(client, serviceId).catch(() => undefined);
        await refetch();
        toast.success(t(savedKey(keys, saved), values));
        return true;
      } catch (error) {
        const message = adminOnlyErrorMessage(
          error,
          t("common.errorDefaultMessage"),
          t,
        );
        onError?.(message);
        toast.error(message);
        return false;
      } finally {
        setBusy(false);
      }
    },
    [client, serviceId, refetch, t],
  );

  const addDisk = useCallback(
    async ({ mountPath, sizeGB }: { mountPath: string; sizeGB: number }) => {
      setAddError(null);
      return run(
        async () => {
          const { data } = await addDiskMutation({
            // Render's dashboard has no name field and names the disk
            // `disk`, so the API-level name is never empty.
            variables: {
              serviceId,
              name: DASHBOARD_DISK_NAME,
              mountPath,
              sizeGB,
            },
          });
          return data?.addDisk;
        },
        {
          success: "services.diskAddSuccess",
          deploying: "services.diskAddDeploying",
        },
        setAddError,
      );
    },
    [addDiskMutation, run, serviceId],
  );

  const growDisk = useCallback(
    (diskId: string, sizeGB: number) =>
      run(
        async () => {
          const { data } = await updateDiskMutation({
            variables: { id: diskId, sizeGB },
          });
          return data?.updateDisk;
        },
        {
          success: "services.diskResizeSuccess",
          values: { size: String(sizeGB) },
        },
      ),
    [run, updateDiskMutation],
  );

  const deleteDisk = useCallback(
    (diskId: string) =>
      run(
        async () => {
          const { data } = await removeDiskMutation({
            variables: { id: diskId },
          });
          return data?.removeDisk;
        },
        { success: "services.diskDeleteSuccess" },
      ),
    [removeDiskMutation, run],
  );

  const restoreSnapshot = useCallback(
    (diskId: string, snapshotKey: string) =>
      run(
        async () => {
          await restoreMutation({ variables: { id: diskId, snapshotKey } });
          return null; // a restore deploys nothing
        },
        { success: "services.diskRestoreStarted" },
      ),
    [restoreMutation, run],
  );

  return {
    addDisk,
    growDisk,
    deleteDisk,
    restoreSnapshot,
    addError,
    clearAddError: useCallback(() => setAddError(null), []),
    busy,
  };
}

/** A disk whose nightly snapshots should exist but don't (w6/m152). */
export type DiskSnapshotWarning =
  | { state: "overdue"; dueBy: string }
  | { state: "unavailable" }
  | { state: "failing"; stage: DiskSnapshotFailureStage };

/** Where a failed nightly backup stopped (lego/types DiskSnapshotFailure*, w6/m154). */
const KNOWN_FAILURE_STAGES = ["read", "upload", "config"] as const;

/** A known stage, or "other" for one this client does not know yet, which
 *  still warrants the generic warning. */
export type DiskSnapshotFailureStage =
  (typeof KNOWN_FAILURE_STAGES)[number] | "other";

/** Active or latest disk snapshot restore lifecycle state (w35/m826). */
export type DiskRestoreState = "pending" | "running" | "failed" | "succeeded";

const KNOWN_RESTORE_STATES = [
  "pending",
  "running",
  "failed",
  "succeeded",
] as const;

export interface DiskRestoreStatus {
  state: DiskRestoreState;
  reason: string;
  message: string;
  requestedAt: string | null;
  completedAt: string | null;
}

export interface UseDiskSnapshotHealthResult {
  warning: DiskSnapshotWarning | null;
  restore: DiskRestoreStatus | null;
  /** Whether that restore is still to finish. */
  restoring: boolean;
  refetch: () => Promise<void>;
}

const NOOP = () => {};

/**
 * Reads nightly snapshot health and the active/latest restore lifecycle for a
 * disk. Polls at the fast converging cadence while a restore is pending or
 * running, then drops back to the baseline resource interval once settled.
 */
export function useDiskSnapshotHealth(
  diskId: string | null,
): UseDiskSnapshotHealthResult {
  const { data, refetch, startPolling, stopPolling } = useKeptAnswer(
    useQuery(DiskSnapshotHealthDocument, {
      variables: { id: diskId ?? "" },
      skip: !diskId,
      fetchPolicy: "cache-and-network",
      errorPolicy: "none",
      skipPollAttempt: skipPollWhenHidden,
    }),
  );
  const health = data?.diskSnapshotHealth;

  let warning: DiskSnapshotWarning | null = null;
  if (health?.state === "unavailable") {
    warning = { state: "unavailable" };
  } else if (health?.state === "failing") {
    const stage = KNOWN_FAILURE_STAGES.find((known) => known === health.reason);
    warning = { state: "failing", stage: stage ?? "other" };
  } else if (health?.state === "overdue" && health.dueBy) {
    warning = { state: "overdue", dueBy: health.dueBy };
  }

  const rawRestore = health?.restore;
  const restoreState = KNOWN_RESTORE_STATES.find(
    (known) => known === rawRestore?.state,
  );
  const restore: DiskRestoreStatus | null =
    rawRestore && restoreState
      ? {
          state: restoreState,
          reason: rawRestore.reason ?? "",
          message: rawRestore.message ?? "",
          requestedAt: rawRestore.requestedAt ?? null,
          completedAt: rawRestore.completedAt ?? null,
        }
      : null;

  const restoring =
    restore?.state === "pending" || restore?.state === "running";
  useConvergingPoll(
    startPolling ?? NOOP,
    stopPolling ?? NOOP,
    restoring,
    Boolean(diskId),
  );

  const refetchHealth = useCallback(async () => {
    if (refetch) await refetch();
  }, [refetch]);

  return { warning, restore, restoring, refetch: refetchHealth };
}

/**
 * The disk's snapshot warning, if any. Null when snapshots are on schedule,
 * while loading, on any error, and for a verdict this client cannot render
 * (an unknown state, or overdue without a due time): the card then shows the
 * list alone, as before this check existed.
 */
export function useDiskSnapshotWarning(
  diskId: string | null,
): DiskSnapshotWarning | null {
  return useDiskSnapshotHealth(diskId).warning;
}
