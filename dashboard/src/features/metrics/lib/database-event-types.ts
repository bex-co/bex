import type { EventPickerItem } from "@/features/metrics/lib/event-picker";

// A Postgres's Metrics events picker (w37/m1007): Render's list of database
// event types (`event-timeline-utils-*.js` `w`, read 2026-12-11), each with
// its group, its startCase'd label, the search keywords Render gives it
// (`eventKeywords-*.js`) and the bex event types it stands for
// (docs/render-artifacts/metrics-page.md, "Postgres event markers").

/** Render's picker groups, in its order (`B`). */
export const DATABASE_EVENT_GROUPS = [
  "databaseStatus",
  "backups",
  "pitr",
  "upgrades",
  "highAvailability",
  "maintenance",
  "configuration",
] as const;

export type DatabaseEventGroup = (typeof DATABASE_EVENT_GROUPS)[number];

export interface DatabaseEventType extends EventPickerItem {
  group: DatabaseEventGroup;
  /**
   * The bex event types this Render type reads (`databaseEvents`' include).
   * Empty where bex emits none: Render's maintenance (w37/016), the pool
   * change bex records as the toggle, and the parameter overrides bex does not
   * have (w2/066 D2=A). A suspend and a resume read the owner's and the
   * platform's alike (w37/m1013).
   */
  bexTypes: readonly string[];
}

const type = (
  id: string,
  group: DatabaseEventGroup,
  bexTypes: readonly string[],
  keywords: readonly string[] = [],
): DatabaseEventType => ({
  id,
  group,
  labelKey: `metrics.databaseEventType.${id}`,
  bexTypes,
  keywords,
});

const PITR = ["point-in-time recovery", "base backup"];
const RECOVERY = ["recovery", "point-in-time recovery"];
const UPGRADE = ["Postgres version", "major version"];
const POOL = ["PgBouncer", "pooler"];
const CREDENTIALS = ["password", "role", "user"];

/**
 * Render's 32 database event types in its menu's order: by group, then by the
 * label without its status word, then by that word (`H`, `I`, `L`), read off
 * its English labels, as Render's dashboard has no other language.
 */
export const DATABASE_EVENT_TYPES: readonly DatabaseEventType[] = [
  type(
    "DatabaseAvailable",
    "databaseStatus",
    ["postgres_available"],
    ["recovered", "healthy"],
  ),
  type(
    "SuspenderRemoved",
    "databaseStatus",
    ["suspender_removed"],
    ["unpaused"],
  ),
  type(
    "SuspenderAdded",
    "databaseStatus",
    ["suspender_added"],
    ["paused", "stopped"],
  ),
  type("DatabaseCreated", "databaseStatus", ["postgres_created"]),
  type(
    "DatabaseRestarted",
    "databaseStatus",
    ["postgres_restarted"],
    ["reboot"],
  ),
  type(
    "DatabaseUnavailable",
    "databaseStatus",
    ["postgres_unavailable"],
    ["down", "outage", "OOM", "out of memory", "crashed"],
  ),
  type("DatabaseBackupStarted", "backups", ["postgres_backup_started"]),
  type("DatabaseBackupCompleted", "backups", ["postgres_backup_completed"]),
  type("DatabaseBackupFailed", "backups", ["postgres_backup_failed"]),
  type(
    "DatabaseRestoreSucceeded",
    "backups",
    ["postgres_restore_succeeded"],
    RECOVERY,
  ),
  type(
    "DatabaseRestoreFailed",
    "backups",
    ["postgres_restore_failed"],
    [...RECOVERY],
  ),
  type(
    "DatabaseWalArchiveFailed",
    "backups",
    ["postgres_wal_archive_failed"],
    ["write-ahead log", "point-in-time recovery"],
  ),
  type(
    "DatabasePitrCheckpointStarted",
    "pitr",
    ["postgres_pitr_checkpoint_started"],
    PITR,
  ),
  type(
    "DatabasePitrCheckpointCompleted",
    "pitr",
    ["postgres_pitr_checkpoint_completed"],
    PITR,
  ),
  type(
    "DatabasePitrCheckpointFailed",
    "pitr",
    ["postgres_pitr_checkpoint_failed"],
    PITR,
  ),
  type(
    "DatabaseUpgradeStarted",
    "upgrades",
    ["postgres_upgrade_started"],
    UPGRADE,
  ),
  type(
    "DatabaseUpgradeSucceeded",
    "upgrades",
    ["postgres_upgrade_succeeded"],
    UPGRADE,
  ),
  type(
    "DatabaseUpgradeFailed",
    "upgrades",
    ["postgres_upgrade_failed"],
    [...UPGRADE],
  ),
  type(
    "DatabaseClusterLeaderChanged",
    "highAvailability",
    ["postgres_cluster_leader_changed"],
    ["leader", "primary", "switchover"],
  ),
  type(
    "DatabaseHAStatusChanged",
    "highAvailability",
    ["postgres_ha_status_changed"],
    ["high availability", "standby"],
  ),
  type(
    "DatabaseReadReplicaStale",
    "highAvailability",
    ["postgres_read_replica_stale"],
    ["replication lag", "lag"],
  ),
  type("ReadReplicasChanged", "highAvailability", [
    "postgres_read_replicas_changed",
  ]),
  type("MaintenanceStarted", "maintenance", []),
  type("MaintenanceEnded", "maintenance", []),
  type("DatabaseConnectionPoolChanged", "configuration", [], POOL),
  type(
    "DatabaseConnectionPoolEnabledChanged",
    "configuration",
    ["postgres_connection_pool_enabled_changed"],
    POOL,
  ),
  type(
    "DatabaseCredentialsCreated",
    "configuration",
    ["postgres_credentials_created"],
    CREDENTIALS,
  ),
  type(
    "DatabaseCredentialsDeleted",
    "configuration",
    ["postgres_credentials_deleted"],
    CREDENTIALS,
  ),
  type(
    "DatabaseDiskAutoscalingEnabledChanged",
    "configuration",
    ["postgres_disk_autoscaling_enabled_changed"],
    ["storage"],
  ),
  type(
    "DatabaseDiskSizeGiBChanged",
    "configuration",
    ["postgres_disk_size_changed"],
    ["storage", "volume", "resize"],
  ),
  type(
    "DatabaseParameterOverridesChanged",
    "configuration",
    [],
    ["postgresql.conf", "settings"],
  ),
  type(
    "DatabasePlanChanged",
    "configuration",
    ["plan_changed"],
    ["instance type"],
  ),
];

/** Every type's id, the picker's default: every type picked. */
export const DATABASE_EVENT_TYPE_IDS: readonly string[] =
  DATABASE_EVENT_TYPES.map((t) => t.id);

const KNOWN = new Set(DATABASE_EVENT_TYPE_IDS);

/**
 * The pick a URL's `et` names, as Render's picker reads it: absent (or empty)
 * is every type; otherwise the ids it names that the list has, in the list's
 * order, so an `et` naming none of them picks nothing.
 */
export function databaseEventTypesFromParam(
  et: string | undefined,
): readonly string[] {
  if (!et) return DATABASE_EVENT_TYPE_IDS;
  const named = new Set(et.split(",").map((id) => id.trim()));
  return DATABASE_EVENT_TYPE_IDS.filter((id) => named.has(id));
}

/**
 * The `et` a pick writes: the picked ids, or nothing while every type is
 * picked (Render drops the key at its default) or none is (its URL default
 * is the empty list, so it drops the key then too).
 */
export function databaseEventTypesToParam(
  picked: readonly string[],
): string | undefined {
  const ids = DATABASE_EVENT_TYPE_IDS.filter((id) => picked.includes(id));
  return ids.length === 0 || ids.length === DATABASE_EVENT_TYPE_IDS.length
    ? undefined
    : ids.join(",");
}

/**
 * The read a pick asks for, as Render's page reads it: no `include` while
 * every type is picked, else the picked types' bex names, sorted. A pick
 * naming no type bex emits (nothing picked, or only types bex never records)
 * reads nothing: bex reads an empty `include` as every type.
 */
export function databaseEventsInclude(picked: readonly string[]): {
  skip: boolean;
  include?: string[];
} {
  const ids = picked.filter((id) => KNOWN.has(id));
  if (new Set(ids).size === DATABASE_EVENT_TYPE_IDS.length) {
    return { skip: false };
  }
  const include = [
    ...new Set(
      DATABASE_EVENT_TYPES.filter((t) => ids.includes(t.id)).flatMap(
        (t) => t.bexTypes,
      ),
    ),
  ].sort();
  return include.length === 0 ? { skip: true } : { skip: false, include };
}
