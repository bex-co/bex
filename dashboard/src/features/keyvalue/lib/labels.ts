import type { en } from "@/i18n";
import { ownValue } from "@/common/lib/own-value";
import { deriveStatus } from "@/features/keyvalue/lib/status";
import type { KeyValueStatusKey } from "@/features/keyvalue/types";

/**
 * Maps a resolved Key Value status key to its i18n badge label. Shared by the
 * list rows and the detail header so the same status renders the same word
 * everywhere (mirrors databases' STATUS_LABEL).
 */
export const STATUS_LABEL: Record<KeyValueStatusKey, keyof typeof en> = {
  available: "keyvalue.statusAvailable",
  creating: "keyvalue.statusCreating",
  restarting: "keyvalue.statusRestarting",
  unavailable: "keyvalue.statusUnavailable",
  suspended: "keyvalue.statusSuspended",
  unknown: "keyvalue.statusUnknown",
};

/**
 * An unavailable store's reason by bex-api's statusReasonCode, the operator's
 * Ready-condition reason (w5/m129). A code missing here shows bex-api's
 * English sentence instead.
 */
const STATUS_REASON_LABEL: Record<string, keyof typeof en> = {
  StatefulSetReadFailed: "keyvalue.statusReasonStatefulSetReadFailed",
  StatefulSetFailed: "keyvalue.statusReasonStatefulSetFailed",
  PVCReadFailed: "keyvalue.statusReasonPVCReadFailed",
  PVCResizeFailed: "keyvalue.statusReasonPVCResizeFailed",
  SecretFailed: "keyvalue.statusReasonSecretFailed",
  CredentialSecretFailed: "keyvalue.statusReasonCredentialSecretFailed",
  SecretRecreateFailed: "keyvalue.statusReasonSecretRecreateFailed",
  ServiceFailed: "keyvalue.statusReasonServiceFailed",
  NetworkPolicyFailed: "keyvalue.statusReasonNetworkPolicyFailed",
  BackupNetworkPolicyFailed: "keyvalue.statusReasonBackupNetworkPolicyFailed",
  BackupCronJobFailed: "keyvalue.statusReasonBackupCronJobFailed",
  TLSIssuerMissing: "keyvalue.statusReasonTLSIssuerMissing",
  CertificateFailed: "keyvalue.statusReasonCertificateFailed",
  CertificateCleanupFailed: "keyvalue.statusReasonCertificateCleanupFailed",
  StorageClassMissing: "keyvalue.statusReasonStorageClassMissing",
  StorageClassNotFound: "keyvalue.statusReasonStorageClassNotFound",
  StorageClassNotExpandable: "keyvalue.statusReasonStorageClassNotExpandable",
  StorageBlockedByQuota: "keyvalue.statusReasonStorageBlockedByQuota",
  PersistenceTransitionFailed:
    "keyvalue.statusReasonPersistenceTransitionFailed",
  PersistenceSourceUnknown: "keyvalue.statusReasonPersistenceSourceUnknown",
  StorageShrinkRejected: "keyvalue.statusReasonStorageShrinkRejected",
};

/** The translation key of an unavailable store's reason, if this dashboard knows its code. */
export function statusReasonLabel(
  code: string | null | undefined,
): keyof typeof en | undefined {
  return ownValue(STATUS_REASON_LABEL, code);
}

/**
 * The i18n label for a store's displayed status — one composition shared by the
 * badge and the detail page's Details row, so a suspended store can never read
 * "Suspended" in one and the raw "available" in the other (w1/m159).
 */
export function statusLabel(d: {
  status: string;
  suspended: boolean;
}): keyof typeof en {
  return STATUS_LABEL[deriveStatus(d).key];
}

/**
 * The note saying why none of a store's URLs connect, whatever its certificate
 * reads: no process runs while it is suspended (w3-routine/274) or restarting
 * (w3-routine/284). bex-api takes the open TLS listener as the proof of a
 * certificate, so it answers "pending" then for one issued long ago. Undefined
 * for a store being created or running, whose pending certificate really is
 * being issued.
 */
export function closedNoteLabel(d: {
  status: string;
  suspended: boolean;
}): keyof typeof en | undefined {
  switch (deriveStatus(d).key) {
    case "suspended":
      return "keyvalue.connSuspended";
    case "restarting":
      return "keyvalue.connRestarting";
    default:
      return undefined;
  }
}

// Maxmemory (eviction) policies bex offers, matching the KeyValue CRD's enum
// (lego/types/v1alpha1/keyvalue_types.go) and Render's Key Value form
// (docs/render-artifacts/key-value.md). `allkeys-lru` leads — Render's
// cache-oriented default. Shared by the create wizard and the detail-page
// editor (w7/007) so both offer the same ladder from one source.
export const MAXMEMORY_POLICIES = [
  "allkeys-lru",
  "allkeys-lfu",
  "volatile-lru",
  "volatile-lfu",
  "allkeys-random",
  "volatile-random",
  "volatile-ttl",
  "noeviction",
] as const;

/** The recommended-for-caches default; also the create wizard's initial value. */
export const RECOMMENDED_MAXMEMORY_POLICY: (typeof MAXMEMORY_POLICIES)[number] =
  "allkeys-lru";

/**
 * bex-api reads the eviction policy back with UNDERSCORES (`allkeys_lfu`,
 * keyvalue/service.go), while the UI option vocabulary — and the CRD/save path —
 * spells it with HYPHENS (`allkeys-lfu`). Map the read onto the UI form so the
 * detail-page selector shows the saved policy instead of a blank when the two
 * spellings disagree (w4/046). `noeviction` (no separator) is unchanged either
 * way. Empty (a pending/absent read) and any value that doesn't resolve to a
 * known policy pass through untouched — never fabricate a policy the store did
 * not report. Save is unaffected: it already sends the hyphen UI value, which
 * the backend accepts. Wire spelling on REST/GraphQL/MCP stays underscored.
 */
export function maxmemoryPolicyToUi(apiValue: string): string {
  const hyphenated = apiValue.replace(/_/g, "-");
  return (MAXMEMORY_POLICIES as readonly string[]).includes(hyphenated)
    ? hyphenated
    : apiValue;
}

/** Persistence modes offered at create and on the detail editor (w4/066). */
export const PERSISTENCE_MODES = [
  "journal-snapshot",
  "snapshot",
  "off",
] as const;

/** Each persistence mode's label, at create and on the detail editor. */
export const PERSISTENCE_LABEL_KEYS: Record<
  (typeof PERSISTENCE_MODES)[number],
  keyof typeof en
> = {
  "journal-snapshot": "keyvalue.persistenceJournalSnapshot",
  snapshot: "keyvalue.persistenceSnapshot",
  off: "keyvalue.persistenceOff",
};

/** Normalize underscored API reads onto the hyphen UI vocabulary. */
export function persistenceModeToUi(apiValue: string): string {
  const hyphenated = apiValue.replace(/_/g, "-");
  return (PERSISTENCE_MODES as readonly string[]).includes(hyphenated)
    ? hyphenated
    : apiValue;
}

/**
 * Whether a restart keeps the store's keys: only a known persisted mode
 * reloads them. Off reloads nothing, and an unknown or unread mode is treated
 * as Off, so a restarting change asks for the typed phrase (w4/m263).
 */
export function persistenceKeepsData(mode: string): boolean {
  return mode === "journal-snapshot" || mode === "snapshot";
}

/** The typed phrase every change that empties a store asks for. */
export function keyValueClearPhrase(name: string): string {
  return `sudo clear key value ${name}`;
}

/** The "(recommended …)" note after a policy token: a space before a
 *  half-width parenthesis, none before a full-width one (zh, ja). */
export function recommendedSuffix(note: string): string {
  return /^[（［【]/.test(note) ? note : ` ${note}`;
}
