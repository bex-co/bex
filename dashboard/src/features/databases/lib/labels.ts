import type { en } from "@/i18n";
import { ownValue } from "@/common/lib/own-value";
import { deriveStatus } from "@/features/databases/lib/status";
import type { DatabaseStatusKey } from "@/features/databases/types";

/**
 * Maps a resolved database status key to its i18n badge label. Shared by the
 * list rows and the detail header so the same status renders the same word
 * everywhere (mirrors services' STATUS_LABEL).
 */
export const STATUS_LABEL: Record<DatabaseStatusKey, keyof typeof en> = {
  available: "databases.statusAvailable",
  creating: "databases.statusCreating",
  recovering: "databases.statusRecovering",
  recoveryFailed: "databases.statusRecoveryFailed",
  restarting: "databases.statusRestarting",
  upgrading: "databases.statusUpgrading",
  unavailable: "databases.statusUnavailable",
  suspended: "databases.statusSuspended",
  unknown: "databases.statusUnknown",
};

/** bex-api's statusReasonCode for a suspended database whose free plan expired (w8/m126). */
const FREE_EXPIRED_REASON = "POSTGRES_FREE_EXPIRED";

/** bex-api's statusReasonCode for a database suspended because its storage was full (w6/m730). */
export const STORAGE_FULL_REASON = "POSTGRES_STORAGE_FULL";

/**
 * bex-api's statusReasonCode for a running database that is down because its
 * storage is full, as after Resume Database until its storage grows (w6/m730
 * t005).
 */
export const STORAGE_FULL_UNAVAILABLE_REASON =
  "POSTGRES_STORAGE_FULL_UNAVAILABLE";

/**
 * The operator's Ready reason when a paid database's backup storage could not
 * be set up, so it has no backups although its plan includes them (w6/305).
 */
export const BACKUP_STORE_UNAVAILABLE_REASON = "BackupStoreUnavailable";

/** The reasons a suspended database names beside its status. */
const SUSPENDED_REASONS: ReadonlySet<string> = new Set([
  FREE_EXPIRED_REASON,
  STORAGE_FULL_REASON,
]);

/** Whether a suspended database's reason code says why it is suspended. */
export function isSuspendedReason(code: string | null | undefined): boolean {
  return code != null && SUSPENDED_REASONS.has(code);
}

/**
 * An unavailable database's (or a failed recovery's, w6/m731) reason by
 * bex-api's statusReasonCode, the operator's Ready-condition reason (w5/079).
 * A code missing here shows bex-api's English sentence instead.
 */
const STATUS_REASON_LABEL: Record<string, keyof typeof en> = {
  ClusterFailed: "databases.statusReasonClusterFailed",
  ClusterReadFailed: "databases.statusReasonClusterReadFailed",
  NetworkPolicyFailed: "databases.statusReasonNetworkPolicyFailed",
  DiskAutoscalingFailed: "databases.statusReasonDiskAutoscalingFailed",
  ExportFailed: "databases.statusReasonExportFailed",
  PoolerFailed: "databases.statusReasonPoolerFailed",
  PostUpgradeBackupFailed: "databases.statusReasonPostUpgradeBackupFailed",
  MajorVersionUpgradeFailed: "databases.statusReasonMajorVersionUpgradeFailed",
  StorageShrinkRejected: "databases.statusReasonStorageShrinkRejected",
  RecoveryUnavailable: "databases.statusReasonRecoveryUnavailable",
  RecoveryFailed: "databases.statusReasonRecoveryFailed",
  [BACKUP_STORE_UNAVAILABLE_REASON]:
    "databases.statusReasonBackupStoreUnavailable",
  ScheduledBackupFailed: "databases.statusReasonScheduledBackupFailed",
  ScheduledBackupCleanupFailed:
    "databases.statusReasonScheduledBackupCleanupFailed",
  ExtensionsFailed: "databases.statusReasonExtensionsFailed",
  // A suspended database's reasons: its free plan expired (w8/m126), or its
  // storage was full (w6/m730).
  [FREE_EXPIRED_REASON]: "databases.statusReasonFreeExpired",
  [STORAGE_FULL_REASON]: "databases.statusReasonStorageFull",
  [STORAGE_FULL_UNAVAILABLE_REASON]:
    "databases.statusReasonStorageFullUnavailable",
};

/** The translation key of an unavailable database's reason, if this dashboard knows its code. */
export function statusReasonLabel(
  code: string | null | undefined,
): keyof typeof en | undefined {
  return ownValue(STATUS_REASON_LABEL, code);
}

/**
 * The i18n label for a database's displayed status — one composition shared by
 * the badge and the detail page's Details row, so a suspended instance can
 * never read "Suspended" in one and the raw "available" in the other (w1/m159).
 */
export function statusLabel(d: {
  status: string;
  suspended: string;
}): keyof typeof en {
  return STATUS_LABEL[deriveStatus(d).key];
}
