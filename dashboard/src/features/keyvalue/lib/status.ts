import { toDataCenterRef } from "@/common/lib/data-center";
import type { KeyValuesQuery, KeyValueQuery } from "@/graphql/definitions";
import { heldByBilling, isSuspended } from "@/features/services/lib/status";
import type {
  KeyValueView,
  KeyValueStatus,
  KeyValueStats,
} from "@/features/keyvalue/types";

// Render's keyValueStatus enum (backend/internal/keyvalue/service.go kvView):
// "available" once the Valkey StatefulSet is ready, "creating" while first
// provisioning, "config_restart" while a store that has served restarts,
// "unavailable" on failure, "suspended" when Spec.Suspended (Render's
// databaseStatus vocabulary, reused by Key Value — w5/061, w4/m137).
export const AVAILABLE = "available";
export const CREATING = "creating";
export const UNAVAILABLE = "unavailable";
export const SUSPENDED = "suspended";

/** A single item as it comes off the `keyValues` query (fields nullable). */
type KeyValueNode = NonNullable<
  NonNullable<KeyValuesQuery["keyValues"]>[number]
>;
type KeyValueDetailNode = NonNullable<KeyValueQuery["keyValue"]>;

/** Map a wire `KeyValue` node onto the normalized KeyValueView. Shared by the
 * list and detail queries; the detail-only reason fields are null from a list
 * node. */
export function toKeyValueView(
  d: KeyValueNode | KeyValueDetailNode,
): KeyValueView {
  return {
    id: d.id ?? "",
    name: d.name ?? d.id ?? "",
    ownerId: "ownerId" in d ? d.ownerId || null : undefined,
    projectId: "projectId" in d ? d.projectId || null : undefined,
    environmentId: "environmentId" in d ? d.environmentId || null : undefined,
    status: d.status ?? "",
    plan: d.plan ?? null,
    version: d.version ?? null,
    createdAt: d.createdAt ?? null,
    updatedAt: "updatedAt" in d ? (d.updatedAt ?? null) : null,
    // bex-api's contract for a private store is empty-string, not null
    // (w6/052) — normalize to null so truthiness checks and row-omission
    // work the same for both encodings.
    externalHost: d.externalHost || null,
    public: d.public ?? false,
    suspended: isSuspended(d.suspended ?? null),
    billingSuspended:
      "suspenders" in d ? heldByBilling(d.suspenders) : undefined,
    dataCenter: toDataCenterRef(d.dataCenter),
    statusReason: "statusReason" in d ? d.statusReason || null : null,
    statusReasonCode:
      "statusReasonCode" in d ? d.statusReasonCode || null : null,
    internalAuth: "internalAuth" in d ? (d.internalAuth ?? false) : undefined,
    externalCertificate:
      "externalCertificate" in d ? d.externalCertificate || null : undefined,
    inMemory: "inMemory" in d ? (d.inMemory ?? false) : undefined,
    blueprintId: "blueprintId" in d ? d.blueprintId || null : null,
  };
}

/**
 * Map the nullable `keyValues` query result onto the normalized view list —
 * drop null holes, map each node (mirrors databases' toDatabaseViews).
 */
export function toKeyValueViews(
  nodes: KeyValuesQuery["keyValues"] | undefined,
): KeyValueView[] {
  return (nodes ?? [])
    .filter((d): d is KeyValueNode => d != null)
    .map(toKeyValueView);
}

// Each Render status maps to a status key + badge variant. Keyed on the
// lower-cased status so a change in the backend's casing can't silently fall
// through to "unknown".
const STATUS_MAP: Record<string, KeyValueStatus> = {
  available: { key: "available", variant: "default" },
  creating: { key: "creating", variant: "outline" },
  // Render's config_restart: a store that has served restarting after a config
  // change or a resume (w4/m137), distinct from a first provision.
  config_restart: { key: "restarting", variant: "outline" },
  unavailable: { key: "unavailable", variant: "destructive" },
  suspended: { key: "suspended", variant: "secondary" },
};

function fromStatus(status: string): KeyValueStatus {
  return (
    STATUS_MAP[status.toLowerCase()] ?? { key: "unknown", variant: "outline" }
  );
}

/**
 * Resolve a Key Value store's display status. Suspension wins over readiness —
 * either via the dedicated `suspended` enum or via `status: "suspended"` on the
 * wire (Render's databaseStatus vocabulary, matched by bex since w5/061).
 */
export function deriveStatus(d: {
  status: string;
  suspended: boolean;
}): KeyValueStatus {
  if (d.suspended) return { key: "suspended", variant: "secondary" };
  return fromStatus(d.status);
}

/** True while the store is still converging (used to poll the list/detail live). */
export function isConverging(d: { status: string }): boolean {
  const key = fromStatus(d.status).key;
  return key === "creating" || key === "restarting";
}

/** Stat-tile counts computed from the live list (total / available / creating). */
export function computeStats(stores: KeyValueView[]): KeyValueStats {
  return {
    total: stores.length,
    available: stores.filter((d) => deriveStatus(d).key === "available").length,
    creating: stores.filter((d) => deriveStatus(d).key === "creating").length,
  };
}
