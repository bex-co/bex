// bex-native projection of a managed-Postgres row, mapped from bex-api's Render
// dashboard-shaped GraphQL `Database` (backend/internal/postgres/graphql.go).
// The wire type carries Render's `status` enum (available/creating/unavailable)
// and a string `suspended` enum; this view normalizes what the UI renders so
// pages never re-derive Render's encoding (mirrors services' ServiceView).

import type { DataCenterRef } from "@/common/lib/data-center";

export interface DatabaseView {
  /** Immutable Postgres id (dpg-... for new resources); detail-page deep-link param. */
  id: string;
  name: string;
  /** Render's databaseStatus enum, verbatim (available/creating/unavailable). */
  status: string;
  /** Plan spelling from the tiers catalog (e.g. "basic-1gb"), or null. */
  plan: string | null;
  /** PostgreSQL major version, or null when the operator default was used. */
  version: string | null;
  /** Provisioned disk size in GB, or null. */
  diskSizeGB: number | null;
  createdAt: string | null;
  /** Authoritative last resource mutation time; absent on legacy fixtures. */
  updatedAt?: string | null;
  /**
   * Render's free-database expiry (RFC 3339), null for a paid plan (w8/m126;
   * ADR009 §Free-plan expiry). Absent on legacy fixtures.
   */
  expiresAt?: string | null;
  /**
   * Where it runs (GraphQL `dataCenter`, ADR128), shown in place of Render's
   * region (w10/m1021); null when the API answers none.
   */
  dataCenter?: DataCenterRef | null;
  /** Whether the external (public) endpoint is enabled. */
  public: boolean;
  /** Render's string suspended enum ("suspended" / "not_suspended"). */
  suspended: string;
  /** Billing holds the suspension (`suspenders`); detail query only. */
  billingSuspended?: boolean;
  /** The Blueprint managing this database (w3/m721), or null when unmanaged. */
  blueprintId?: string | null;
  /**
   * The database's project (w3-routine/234). Three readings, never collapsed:
   * `undefined` = not selected, `null` = in no project, a string = that id.
   */
  projectId?: string | null;
}

/** Host-only connection info for one named read replica (no password). */
export interface ReadReplicaConnectionInfo {
  internalHost: string | null;
  externalHost: string | null;
}

/** One named read replica as returned in the database detail view. */
export interface ReadReplicaView {
  /** Its id, `<database id>-ro-<key>`, which a rename keeps: the resource its metrics read (w6/m871). */
  id?: string;
  name: string;
  connectionInfo: ReadReplicaConnectionInfo | null;
}

/** The extra fields the detail query reads beyond the list projection. */
export interface DatabaseDetailView extends DatabaseView {
  /** The owning workspace (`tea-…`), which the detail page selects (w4/641). */
  ownerId?: string | null;
  /**
   * A read replica's Postgres (bex-api `primaryPostgresID`, w5/m1055), null
   * for a primary: a replica's id opens its own pages (w6/m1158). Absent on
   * legacy fixtures.
   */
  primaryPostgresId?: string | null;
  /** The database's environment, read the same three ways as `projectId`. */
  environmentId?: string | null;
  /** Why an unavailable database is unavailable (bex-api statusReason), else null. */
  statusReason?: string | null;
  /** The code of statusReason (the operator's Ready reason), else null. */
  statusReasonCode?: string | null;
  /** Normalized (unquoted-identifier) database name. */
  databaseName: string | null;
  /** Owner role, `<db>_user`. */
  databaseUser: string | null;
  /**
   * The login the connection info uses now: the rotated default after a new
   * default credential, else the owner (w4/610). Null from a list read.
   */
  defaultUser?: string | null;
  /** Observed: the standby is running (≥2 ready instances). */
  highAvailabilityEnabled: boolean;
  /**
   * Spec intent (bex-api `highAvailabilityRequested`, w2/m171): what the HA
   * switch shows while the standby converges. Absent → the observed value.
   */
  highAvailabilityRequested?: boolean;
  /**
   * Whether a Datadog API key is set (GraphQL `hasDatadogAPIKey`), which Info
   * › General's Datadog API Key toggle reads (w6/m1098). The key is never
   * readable. Absent on legacy fixtures.
   */
  hasDatadogAPIKey?: boolean;
  /** Render's diskAutoscalingEnabled read field. */
  diskAutoscalingEnabled: boolean;
  poolerEnabled: boolean;
  /** Named read replicas, each with host-only connection info (no password). */
  readReplicas: ReadReplicaView[];
  /** SNI host for the external endpoint, or null when private. */
  externalHost: string | null;
  /** Whether the operator has configured continuous physical backups. */
  backupsEnabled: boolean;
  /**
   * The last major-version upgrade (bex-api `lastUpgradeRun`, w3/m676), null
   * before bex-api accepted one. Absent on legacy fixtures.
   */
  lastUpgradeRun?: DatabaseUpgradeRunView | null;
  /**
   * The one major an in-place upgrade targets, the latest bex runs (bex-api
   * `versionUpgradeAvailable`). Absent on legacy fixtures.
   */
  versionUpgradeAvailable?: string | null;
  /**
   * When storage may next grow (RFC 3339; bex-api `nextStorageIncreaseAt`),
   * null when an increase is allowed now. Absent on legacy fixtures. The
   * Plan page's storage control renders the server's 6-hour cooldown from it
   * instead of walking an edit into POSTGRES_STORAGE_INCREASE_TOO_SOON.
   */
  nextStorageIncreaseAt?: string | null;
}

/** One major-version upgrade's attempt, Render's lastUpgradeRun. */
export interface DatabaseUpgradeRunView {
  runId: string;
  /** When bex-api accepted the upgrade (RFC 3339). */
  startedAt: string;
  /** Render's state: IN_PROGRESS, SUCCEEDED or FAILED. */
  state: string;
  toVersion: string;
  /** Whether a member dismissed the result. */
  acknowledged: boolean;
}

/** Full connection strings (with password) for one named read replica. */
export interface ReplicaConnectionStrings {
  name: string;
  internalConnectionString: string | null;
  externalConnectionString: string | null;
}

/** The connection strings + password, fetched on demand (never in the list). */
export interface ConnectionInfoView {
  password: string;
  internalConnectionString: string;
  externalConnectionString: string;
  psqlCommand: string;
  /**
   * PEM certificate bundle of the database's private server CA — what an
   * external verify-full client must trust. Empty for internal-only databases
   * and for public ones serving a publicly trusted certificate (w2/m245),
   * whose Render-shaped external string verifies against system roots.
   */
  serverCaCertificate: string;
  /**
   * The certificate the external endpoint presents (bex-api
   * externalCertificate, w4/m357): "publiclyTrusted", "pending", "failed", or
   * "" when there is no external endpoint or managed public certificate.
   */
  externalCertificate?: string;
  /**
   * The pooled URLs (PgBouncer): "" while pooling is off or before the
   * operator publishes the pooler's hosts. The Connections card lists them
   * while pooling is on (w6/m1096).
   */
  internalConnectionPoolString?: string;
  externalConnectionPoolString?: string;
  /**
   * Each read replica's pooled URLs, where published: Render pools every
   * replica of a pooled database, each in its own pool (w6/m458, w6/m467).
   */
  replicaConnectionPoolStrings?: {
    name: string;
    internal: string;
    external: string;
  }[];
  /** Per-replica full connection strings (populated when readReplicas exist). */
  readReplicaConnectionStrings: ReplicaConnectionStrings[];
}

/** One catalog plan as the create dialog's picker consumes it. */
export interface DatabaseInstanceTypeView {
  /** spec.plan spelling — what createDatabase accepts. */
  id: string;
  name: string;
  cpu: string;
  memory: string;
  /** The storage a new database gets when its create names none, in GB. */
  storageGB: number;
  /** Limits and capabilities supplied by the API's tier policy. */
  maxStorageGB: number | null;
  supportsDiskAutoscaling: boolean;
  supportsConnectionPooling: boolean;
  maxReadReplicas: number;
  /** Storage a database needs before it may carry read replicas, in GB. */
  readReplicaMinStorageGB: number;
  /** The plan offers high availability (at least 1 CPU; w8/m43). */
  supportsHighAvailability: boolean;
  /** Always-on monthly price ("14.00"), "" when the sheet lists none (w4/156). */
  monthlyUsd: string;
  /**
   * One GB of one instance's storage a month on this plan ("0.21"; "0.00" for
   * Free's included storage), the plan review's Storage line rate (w3/m674).
   */
  storageMonthlyUsdPerGB: string;
  /**
   * The plan's connection limit, the "Limit" Render's Active Connections
   * chart reads beside its title (w6/138); undefined when the catalog has
   * none.
   */
  maxConnections?: number;
}

/** A resolved status key (i18n label) + the badge variant it renders as. */
export type DatabaseStatusKey =
  | "available"
  | "creating"
  | "recovering"
  | "recoveryFailed"
  | "restarting"
  | "upgrading"
  | "unavailable"
  | "suspended"
  | "unknown";

export type DatabaseBadgeVariant =
  "default" | "secondary" | "outline" | "destructive";

export interface DatabaseStatus {
  key: DatabaseStatusKey;
  variant: DatabaseBadgeVariant;
}

export interface DatabaseStats {
  total: number;
  available: number;
  creating: number;
}

// --- Insights types (w2/m25) ---

export interface ProcessView {
  pid: number;
  userName: string;
  applicationName: string;
  state: string;
  query?: string | null;
  waitEventType?: string | null;
  waitEvent?: string | null;
  durationSeconds: number;
}

export interface TopQueryView {
  query: string;
  calls: number;
  totalTimeMs: number;
  meanTimeMs: number;
  rows: number;
  sharedHitBlks: number;
  sharedReadBlks: number;
}

export interface DatabaseSizeView {
  name: string;
  sizeBytes: number;
  sizePretty: string;
}

export interface TableSizeView {
  schema: string;
  name: string;
  sizeBytes: number;
  sizePretty: string;
}

export interface DatabaseSizesView {
  database: DatabaseSizeView;
  tables: TableSizeView[];
}

export interface TableScanView {
  schema: string;
  name: string;
  seqScans: number;
  seqScanRows: number;
  indexScans: number;
  indexScanRows: number;
  liveRows: number;
  deadRows: number;
}

/** One login of a database, as Credential Rotation lists it (w6/470). */
export interface DatabaseCredentialView {
  username: string;
  default: boolean;
  /** When it was issued; null when bex-api does not know. */
  createdAt: string | null;
  /** Its sessions now: undefined while they are counted, null when the
   *  database could not be asked, which is not 0. */
  openConnections: number | null | undefined;
}

export interface ParameterOverrideView {
  name: string;
  setting: string;
  unit?: string | null;
  source: string;
  description?: string | null;
}
