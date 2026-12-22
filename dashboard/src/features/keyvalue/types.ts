// bex-native projection of a managed Key Value (Valkey) row, mapped from
// bex-api's Render dashboard-shaped GraphQL `KeyValue`
// (backend/internal/keyvalue/graphql.go). The wire type carries Render's
// `status` enum (available/creating/unavailable) and a string `suspended`
// enum; this view normalizes what the UI renders so pages never re-derive
// Render's encoding (mirrors databases' DatabaseView). Unlike Database, there
// is no separate detail-only field set — `keyValue(id)` returns the same
// shape as the list, so one view covers both.

import type { DataCenterRef } from "@/common/lib/data-center";

export interface KeyValueView {
  /** Key Value store name — Render's opaque id; also the detail-page deep-link param. */
  id: string;
  name: string;
  /** The owning workspace (`tea-…`); detail query only (w4/641). */
  ownerId?: string | null;
  /**
   * The project and environment the store sits in (w3-routine/234). Three
   * readings, never collapsed: `undefined` = not selected (list rows),
   * `null` = in no project or environment, a string = that id. Detail query
   * only.
   */
  projectId?: string | null;
  environmentId?: string | null;
  /** Render's keyValueStatus enum, verbatim (available/creating/unavailable). */
  status: string;
  /** Plan spelling from the tiers catalog (e.g. "free"), or null. */
  plan: string | null;
  /** Effective Valkey major version, including the operator default. */
  version: string | null;
  createdAt: string | null;
  /** Authoritative last resource mutation time; absent on legacy fixtures. */
  updatedAt?: string | null;
  /** SNI host for the external endpoint, or null when private. */
  externalHost: string | null;
  /** Whether the external (public) endpoint is enabled. */
  public: boolean;
  /** Derived from Render's string `suspended` enum (services/lib/status's isSuspended), not a raw boolean field. */
  suspended: boolean;
  /** Billing holds the suspension (`suspenders`); detail query only. */
  billingSuspended?: boolean;
  /**
   * Where it runs (GraphQL `dataCenter`, ADR128), shown in place of Render's
   * region (w10/m1021); null when the API answers none.
   */
  dataCenter?: DataCenterRef | null;
  /** Why an unavailable store is unavailable (bex-api statusReason), else null; detail query only. */
  statusReason?: string | null;
  /** The code of statusReason (the operator's Ready reason), else null. */
  statusReasonCode?: string | null;
  /** Whether internal connections require the password; detail query only. */
  internalAuth?: boolean;
  /** The external endpoint's certificate state (w4/m357); detail query only. */
  externalCertificate?: string | null;
  /**
   * Render's in-memory Free Key Value (w4/m726): no disk, so an upgrade
   * deletes its data. False for a Free store created before w4/m726, which
   * keeps its volume; detail query only.
   */
  inMemory?: boolean;
  /** The Blueprint managing this store (w3/m721), or null when unmanaged. */
  blueprintId?: string | null;
}

/** The connection strings, fetched on demand (never in the list). The
 * password lives inside the `redis://` URI itself — unlike Postgres, there is
 * no standalone password field. */
export interface KeyValueConnectionInfoView {
  internalConnectionString: string;
  externalConnectionString: string;
  cliCommand: string;
  /**
   * Whether the external endpoint is open (bex-api externalCertificate,
   * w4/m357): "publiclyTrusted", "pending", "failed", or "" for a private store.
   */
  externalCertificate?: string;
}

/** One catalog plan as the create form's picker consumes it. */
export interface KeyValueInstanceTypeView {
  /** spec.plan spelling — what createKeyValue accepts. */
  id: string;
  name: string;
  cpu: string;
  memory: string;
  storageGB: number;
  /** Always-on monthly price ("7.00"), "" when the sheet lists none (w4/156). */
  monthlyUsd: string;
  /**
   * The plan's client connection limit (Render's figure, w6/m456); undefined
   * when the catalog sends none, and then no card or row shows a number.
   */
  connectionLimit?: number;
  /** False for a temporarily paused tier ; its card is disabled. */
  available?: boolean;
  unavailableReason?: string;
}

/** A resolved status key (i18n label) + the badge variant it renders as. */
export type KeyValueStatusKey =
  | "available"
  | "creating"
  | "restarting"
  | "unavailable"
  | "suspended"
  | "unknown";

export type KeyValueBadgeVariant =
  | "default"
  | "secondary"
  | "outline"
  | "destructive";

export interface KeyValueStatus {
  key: KeyValueStatusKey;
  variant: KeyValueBadgeVariant;
}

export interface KeyValueStats {
  total: number;
  available: number;
  creating: number;
}
