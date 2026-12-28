import { toDataCenterRef } from "@/common/lib/data-center";
import { heldByBilling } from "@/features/services/lib/status";
import type { DatabasesQuery, DatabaseQuery } from "@/graphql/definitions";
import type {
  DatabaseView,
  DatabaseDetailView,
  DatabaseStatus,
  DatabaseStatusKey,
  DatabaseStats,
} from "@/features/databases/types";

// Render's databaseStatus enum (backend/internal/postgres/service.go dbStatus):
// "available" once the CNPG cluster is healthy, "creating" while provisioning,
// "unavailable" on failure, and for a point-in-time recovery
// "recovery_in_progress" while its backup is restored and "recovery_failed"
// when that fails (w6/m731). The UI keys the badge on this, not on the
// App-style phase — Postgres has its own lifecycle.
export const AVAILABLE = "available";
export const CREATING = "creating";
export const UNAVAILABLE = "unavailable";

/** A single item as it comes off the `databases` query (fields nullable). */
type DatabaseNode = NonNullable<
  NonNullable<DatabasesQuery["databases"]>[number]
>;
type DatabaseDetailNode = NonNullable<DatabaseQuery["database"]>;

/**
 * Whether high availability is ON in the database's spec — the value bex-api's
 * HA plan rule checks (w2/m171). highAvailabilityEnabled lags it while the
 * standby starts or stops.
 */
export function highAvailabilityRequested(db: DatabaseDetailView): boolean {
  return db.highAvailabilityRequested ?? db.highAvailabilityEnabled;
}

/** Map a wire `Database` node onto the normalized DatabaseView. */
export function toDatabaseView(
  d: DatabaseNode | DatabaseDetailNode,
): DatabaseView {
  return {
    id: d.id ?? "",
    name: d.name ?? d.id ?? "",
    status: d.status ?? "",
    plan: d.plan ?? null,
    version: d.version ?? null,
    diskSizeGB: d.diskSizeGB ?? null,
    createdAt: d.createdAt ?? null,
    updatedAt: "updatedAt" in d ? (d.updatedAt ?? null) : null,
    expiresAt: "expiresAt" in d ? (d.expiresAt ?? null) : null,
    dataCenter: toDataCenterRef(d.dataCenter),
    public: d.public ?? false,
    suspended: d.suspended ?? "",
    blueprintId: "blueprintId" in d ? d.blueprintId || null : null,
  };
}

/** True when a database is suspended (hibernated) — Render's string enum. */
export const SUSPENDED = "suspended";
export function isSuspended(d: { suspended: string }): boolean {
  return d.suspended === SUSPENDED;
}

/**
 * Map the nullable `databases` query result onto the normalized view list —
 * drop null holes, map each node (mirrors services' toServiceViews so the list
 * hook stays thin).
 */
export function toDatabaseViews(
  nodes: DatabasesQuery["databases"] | undefined,
): DatabaseView[] {
  return (nodes ?? [])
    .filter((d): d is DatabaseNode => d != null)
    .map(toDatabaseView);
}

/** Map the single `database(id)` node onto the richer detail view. */
export function toDatabaseDetailView(
  d: DatabaseDetailNode,
): DatabaseDetailView {
  return {
    ...toDatabaseView(d),
    billingSuspended: heldByBilling(d.suspenders),
    ownerId: d.ownerId || null,
    primaryPostgresId:
      ("primaryPostgresID" in d ? d.primaryPostgresID : null) || null,
    projectId: "projectId" in d ? d.projectId || null : undefined,
    environmentId: "environmentId" in d ? d.environmentId || null : undefined,
    statusReason: d.statusReason || null,
    statusReasonCode: d.statusReasonCode || null,
    databaseName: d.databaseName ?? null,
    databaseUser: d.databaseUser ?? null,
    defaultUser: ("defaultUser" in d ? d.defaultUser : null) ?? null,
    // The view keeps "enabled" as the observed standby. Since w2/059 the wire's
    // highAvailabilityEnabled is the configured value (as on Render) and the
    // observed one is highAvailabilityReady; an older API has no Ready field
    // and reported the observed value as enabled. highAvailabilityRequested is
    // the configured value on both.
    highAvailabilityEnabled:
      d.highAvailabilityReady ?? d.highAvailabilityEnabled ?? false,
    highAvailabilityRequested:
      d.highAvailabilityRequested ?? d.highAvailabilityEnabled ?? false,
    hasDatadogAPIKey:
      ("hasDatadogAPIKey" in d ? d.hasDatadogAPIKey : null) ?? false,
    diskAutoscalingEnabled: d.diskAutoscalingEnabled ?? false,
    poolerEnabled: d.poolerEnabled ?? false,
    readReplicas: (d.readReplicas ?? [])
      .filter((r): r is NonNullable<typeof r> => r != null && r.name != null)
      .map((r) => ({
        ...(r.id ? { id: r.id } : {}),
        name: r.name!,
        connectionInfo: r.connectionInfo
          ? {
              internalHost: r.connectionInfo.internalHost ?? null,
              externalHost: r.connectionInfo.externalHost ?? null,
            }
          : null,
      })),
    // bex-api's contract for a private database is empty-string, not null
    // (w6/052) — normalize to null so truthiness checks and row-omission
    // work the same for both encodings.
    externalHost: d.externalHost || null,
    backupsEnabled: d.backupsEnabled ?? false,
    lastUpgradeRun: d.lastUpgradeRun
      ? {
          runId: d.lastUpgradeRun.runId,
          startedAt: d.lastUpgradeRun.startedAt,
          state: d.lastUpgradeRun.state,
          toVersion: d.lastUpgradeRun.toVersion,
          acknowledged: d.lastUpgradeRun.acknowledged,
        }
      : null,
    versionUpgradeAvailable: d.versionUpgradeAvailable ?? null,
    nextStorageIncreaseAt:
      "nextStorageIncreaseAt" in d ? (d.nextStorageIncreaseAt ?? null) : null,
  };
}

// Each Render status maps to a status key + badge variant. Keyed on the
// lower-cased status so a change in the backend's casing can't silently fall
// through to "unknown".
const STATUS_MAP: Record<string, DatabaseStatus> = {
  available: { key: "available", variant: "default" },
  creating: { key: "creating", variant: "outline" },
  // A recovery's statuses (w6/m731): Render's "Recovery In Progress" until its
  // backup is restored, then creating; "Recovery Failed" if that fails.
  recovery_in_progress: { key: "recovering", variant: "outline" },
  recovery_failed: { key: "recoveryFailed", variant: "destructive" },
  // Render's config_restart: a database that has served restarting (a manual
  // restart or a resume), distinct from a first provision (w4/m137).
  config_restart: { key: "restarting", variant: "outline" },
  upgrading: { key: "upgrading", variant: "secondary" },
  unavailable: { key: "unavailable", variant: "destructive" },
  suspended: { key: "suspended", variant: "secondary" },
};

function fromStatus(status: string): DatabaseStatus {
  return (
    STATUS_MAP[status.toLowerCase()] ?? { key: "unknown", variant: "outline" }
  );
}

/**
 * Resolve a database's display status. Suspension wins over readiness — either
 * via the dedicated `suspended` enum or via `status: "suspended"` on the wire
 * (Render's databaseStatus vocabulary, matched by bex since w5/061).
 */
export function deriveStatus(d: {
  status: string;
  suspended: string;
}): DatabaseStatus {
  if (isSuspended(d)) return { key: "suspended", variant: "secondary" };
  return fromStatus(d.status);
}

/** True while the database serves: neither suspended, converging nor down. */
export function isAvailable(d: { status: string; suspended: string }): boolean {
  return deriveStatus(d).key === "available";
}

/**
 * Why the database runs no queries right now, the SQL console's or Insights',
 * from a detail status key: a suspended database has no compute, one still
 * being recovered, created, upgraded offline or restarted is not serving yet
 * (w4/177, w6/m731), and a failed recovery never will: it stays failed until
 * it is deleted (w6/203).
 * Unavailable and unknown states, which can still recover by themselves, are
 * left to the server's own answer.
 */
const DATABASE_QUERY_BLOCKS = [
  "suspended",
  "recovering",
  "recoveryFailed",
  "creating",
  "upgrading",
  "restarting",
] as const satisfies readonly DatabaseStatusKey[];

export type DatabaseQueryBlock = (typeof DATABASE_QUERY_BLOCKS)[number];

export function databaseQueryBlock(
  statusKey: string,
): DatabaseQueryBlock | null {
  return (DATABASE_QUERY_BLOCKS as readonly string[]).includes(statusKey)
    ? (statusKey as DatabaseQueryBlock)
    : null;
}

/** The status keys of a database still converging. */
export const CONVERGING_KEYS: readonly DatabaseStatusKey[] = [
  "recovering",
  "creating",
  "restarting",
  "upgrading",
];

/** True while the database is still converging (used to poll the list live). */
export function isConverging(d: { status: string }): boolean {
  return CONVERGING_KEYS.includes(fromStatus(d.status).key);
}

/** Stat-tile counts computed from the live list (total / available / creating). */
export function computeStats(databases: DatabaseView[]): DatabaseStats {
  return {
    total: databases.length,
    available: databases.filter(isAvailable).length,
    creating: databases.filter((d) => deriveStatus(d).key === "creating")
      .length,
  };
}
