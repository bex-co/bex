import { useCallback, useEffect, useState } from "react";
import { useApolloClient, useMutation, useQuery } from "@apollo/client/react";
import { useKeptAnswer } from "@/common/hooks/use-last-answer";
import { toast } from "sonner";
import {
  DatabaseRecoveryInfoDocument,
  DatabaseExportsDocument,
  DatabaseExportLinksDocument,
  CreateDatabaseExportDocument,
  RecoverDatabaseDocument,
  type DatabaseExportsQuery,
  type DatabaseRecoveryInfoQuery,
} from "@/graphql/definitions";
import {
  RESOURCE_POLL_INTERVAL_MS,
  skipPollWhenHidden,
} from "@/common/lib/polling";
import { useTranslations } from "@/common/hooks/use-translations";
import { nonNull } from "@/common/lib/non-null";
import { PRIMED_FETCH_POLICY } from "@/common/lib/fetch-policy";
import { openDownloadURL } from "@/common/lib/download-file";
import { mutationErrorMessage } from "@/common/lib/graphql-error";
import { placementErrorMessage } from "@/features/environments/lib/placement";

export interface BackupItem {
  id: string;
  status: string;
  createdAt: string | null;
}

/**
 * One export as the status poll reads it. It carries no download URL: bex-api
 * mints one only for a request that asks, and each such request is one recorded
 * download of the database (w21/105), so `downloadExport` asks when a person
 * presses Download and the 25-second poll never does.
 */
export interface ExportItem extends BackupItem {
  expiresAt: string | null;
  filename: string | null;
  failureReason: string | null;
}

type BackupNodes = NonNullable<
  DatabaseRecoveryInfoQuery["databaseRecoveryInfo"]
>["backups"];

type ExportNodes = DatabaseExportsQuery["databaseExports"];

/** Normalize a nullable list of backup nodes (base backups or exports) onto
 * the non-null BackupItem view — shared by the recovery-info and exports reads. */
function mapBackups(nodes: BackupNodes | undefined): BackupItem[] {
  return (nodes ?? []).filter(nonNull).map((b) => ({
    id: b.id ?? "",
    status: b.status ?? "",
    createdAt: b.createdAt ?? null,
  }));
}

function mapExports(nodes: ExportNodes | undefined): ExportItem[] {
  return (nodes ?? []).filter(nonNull).map((item) => ({
    id: item.id ?? "",
    status: item.status ?? "",
    createdAt: item.createdAt ?? null,
    expiresAt: item.expiresAt ?? null,
    filename: item.filename ?? null,
    failureReason: item.failureReason ?? null,
  }));
}

/**
 * How far back the workspace plan may restore (w7/m453, bex-api's
 * `retention`): the plan and its days, and the cheapest plan that restores
 * further back with its days (null on the longest window).
 */
export interface RecoveryRetention {
  plan: string;
  days: number;
  upgradePlan: string | null;
  upgradeDays: number | null;
}

export interface RecoveryInfo {
  enabled: boolean;
  earliestRecoveryTime: string | null;
  /**
   * The end of the last completed base backup, not the last restorable moment:
   * read it only to tell that the window is established (w3-routine/263).
   */
  latestRecoveryTime: string | null;
  backups: BackupItem[];
  /** Null where no plan applies (local dev, no store). */
  retention: RecoveryRetention | null;
  /**
   * The plans a recovery may choose, in catalog order: the source's and every
   * higher tier (bex-api's `recoveryPlans`, w6/m732). Empty without backups.
   */
  recoveryPlans: string[];
}

/**
 * A restore's choices. Without a plan or an environment the new database
 * copies the source's (Render's Copy Existing Settings).
 */
export interface RecoverInput {
  name: string;
  targetTime?: string;
  plan?: string;
  environmentId?: string;
  /** Render's datadogApiKey and datadogSite: omitted copies the source's. */
  datadogApiKey?: string;
  datadogSite?: string;
}

/**
 * Reads a database's recovery info (PITR window + backup list) and export
 * history, and drives restore-to-new-instance + create-export. A no-backup plan
 * returns `enabled:false`, not an error, so it still renders. Restore always
 * creates a NEW database — the source is untouched (docs/ADR009-postgresql-management.md). The Recovery page's
 * loader reads the info on every entry, so it mounts from that read.
 */
export function useRecovery(id: string) {
  const { t } = useTranslations();
  const infoQuery = useKeptAnswer(
    useQuery(DatabaseRecoveryInfoDocument, {
      variables: { id },
      fetchPolicy: PRIMED_FETCH_POLICY,
      errorPolicy: "none",
      pollInterval: RESOURCE_POLL_INTERVAL_MS,
      skipPollAttempt: skipPollWhenHidden,
    }),
  );
  const raw = infoQuery.data?.databaseRecoveryInfo;
  const enabled = raw?.enabled ?? false;
  const recoveryInfoUnavailable = Boolean(infoQuery.error && !infoQuery.stale);
  // Exports only exist for backed-up databases — skip the round-trip otherwise
  // (the panel hides the exports list when recovery is disabled or unreadable).
  const exportsQuery = useKeptAnswer(
    useQuery(DatabaseExportsDocument, {
      variables: { id },
      fetchPolicy: "cache-and-network",
      errorPolicy: "none",
      skip: !enabled || recoveryInfoUnavailable,
      skipPollAttempt: skipPollWhenHidden,
    }),
  );
  const {
    data: exportsData,
    refetch: refetchExports,
    startPolling,
    stopPolling,
  } = exportsQuery;
  const client = useApolloClient();
  const [downloadingExportId, setDownloadingExportId] = useState<string | null>(
    null,
  );
  const [createExportMut, { loading: exporting }] = useMutation(
    CreateDatabaseExportDocument,
  );
  const [recoverMut, { loading: recovering }] = useMutation(
    RecoverDatabaseDocument,
  );

  const info: RecoveryInfo = {
    enabled,
    earliestRecoveryTime: raw?.earliestRecoveryTime ?? null,
    latestRecoveryTime: raw?.latestRecoveryTime ?? null,
    backups: mapBackups(raw?.backups),
    retention: raw?.retention
      ? {
          plan: raw.retention.plan,
          days: raw.retention.days,
          upgradePlan: raw.retention.upgradePlan ?? null,
          upgradeDays: raw.retention.upgradeDays ?? null,
        }
      : null,
    recoveryPlans: raw?.recoveryPlans ?? [],
  };

  const exports = mapExports(exportsData?.databaseExports);
  const exportInProgress = exports.some(
    (item) => item.status === "created" || item.status === "running",
  );

  useEffect(() => {
    if (!enabled || recoveryInfoUnavailable) {
      stopPolling();
      return stopPolling;
    }
    // Fast while an export is running, baseline cadence otherwise so the list
    // still reflects exports started elsewhere.
    startPolling(exportInProgress ? 5_000 : RESOURCE_POLL_INTERVAL_MS);
    return stopPolling;
  }, [
    enabled,
    exportInProgress,
    recoveryInfoUnavailable,
    startPolling,
    stopPolling,
  ]);

  const createExport = useCallback(async () => {
    try {
      await createExportMut({ variables: { id } });
      toast.success(t("databases.recoveryExportStarted"));
      void refetchExports();
    } catch (err) {
      toast.error(
        mutationErrorMessage(err, t("databases.recoveryExportError")),
      );
    }
  }, [createExportMut, id, refetchExports, t]);

  // Mints this export's fresh 15-minute URL and hands it to the browser. Every
  // press is its own request (`no-cache`), so it is one recorded download, a URL
  // that has expired is never reused, and no export's URL enters Apollo's cache.
  const downloadExport = useCallback(
    async (item: ExportItem) => {
      setDownloadingExportId(item.id);
      try {
        const { data } = await client.query({
          query: DatabaseExportLinksDocument,
          variables: { id },
          fetchPolicy: "no-cache",
          errorPolicy: "none",
        });
        const url = data?.databaseExports?.find((e) => e?.id === item.id)?.url;
        if (!url) {
          toast.error(t("databases.recoveryDownloadUnavailable"));
          void refetchExports();
          return;
        }
        openDownloadURL(url, item.filename);
      } catch (err) {
        toast.error(
          mutationErrorMessage(err, t("databases.recoveryDownloadError")),
        );
      } finally {
        setDownloadingExportId(null);
      }
    },
    [client, id, refetchExports, t],
  );

  const recover = useCallback(
    async (input: RecoverInput): Promise<string | null> => {
      try {
        const result = await recoverMut({
          variables: {
            id,
            name: input.name,
            targetTime: input.targetTime || null,
            ...(input.plan ? { plan: input.plan } : {}),
            ...(input.environmentId
              ? { environmentId: input.environmentId }
              : {}),
            ...(input.datadogApiKey
              ? {
                  datadogApiKey: input.datadogApiKey,
                  ...(input.datadogSite
                    ? { datadogSite: input.datadogSite }
                    : {}),
                }
              : {}),
          },
        });
        const recoveredID = result.data?.recoverDatabase?.id;
        if (!recoveredID) throw new Error("recoverDatabase returned no id");
        toast.success(
          t("databases.recoveryRestoreStarted", { name: input.name }),
        );
        return recoveredID;
      } catch (e) {
        toast.error(
          placementErrorMessage(e, t("databases.recoveryRestoreError"), t),
        );
        return null;
      }
    },
    [recoverMut, id, t],
  );

  return {
    info,
    exports,
    exportInProgress,
    loading: infoQuery.loading,
    error: infoQuery.error,
    stale: infoQuery.stale,
    exporting,
    recovering,
    createExport,
    downloadExport,
    downloadingExportId,
    recover,
  };
}
