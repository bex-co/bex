import type { DataCenterRef } from "@/common/lib/data-center";
import type { ServiceView } from "@/features/services/types";
import type { DatabaseView } from "@/features/databases/types";
import type { KeyValueView } from "@/features/keyvalue/types";
import type { EnvGroupView } from "@/features/env-groups/types";
import type { SandboxGroupItem } from "@/features/sandbox-groups/hooks/use-sandbox-groups";

/** Every resource kind rendered in an Environment's unified operating table. */
export type ResourceKind =
  "service" | "database" | "keyvalue" | "envgroup" | "sandboxgroup";

/** The kinds a project lists by id; an environment lists its env groups too. */
export const PROJECT_RESOURCE_KINDS = [
  "service",
  "database",
  "keyvalue",
] as const;
export type ProjectResourceKind = (typeof PROJECT_RESOURCE_KINDS)[number];

/**
 * One row in the unified Projects page's merged table — a service, database,
 * or key-value instance normalized to the same shape so they can share one
 * `<Table>` with a Type column. `service`/`database`/`keyValue` carries the
 * original view (only the one matching `kind` is set) for the kind-specific
 * status badge + row-actions component.
 */
export interface ResourceRow {
  kind: ResourceKind;
  id: string;
  name: string;
  createdAt: string | null;
  /**
   * The Updated column: when a service last deployed, else the resource's last
   * mutation time. Never substituted with createdAt.
   */
  updatedAt: string | null;
  /** Server-backed runtime/product label; null means the fact is unavailable. */
  runtime: string | null;
  /**
   * Where it runs (ADR128), shown in the Data center column in place of
   * Render's Region (w10/m1021); null means the fact is unavailable.
   */
  dataCenter: DataCenterRef | null;
  /** The Blueprint managing this resource, or null when unmanaged (w3/m721). */
  blueprintId?: string | null;
  /** The Build Source this service builds from, or null when standalone (w2/m814). */
  buildSourceId?: string | null;
  service?: ServiceView;
  database?: DatabaseView;
  keyValue?: KeyValueView;
  envGroup?: EnvGroupView;
  /** A sandbox group placed in the environment (w22/m603), as Render lists it. */
  sandboxGroup?: SandboxGroupItem;
}

/** Stable selection identity across filters and resource kinds. */
export function resourceSelectionKey(
  row: Pick<ResourceRow, "kind" | "id">,
): string {
  return `${row.kind}:${row.id}`;
}

/**
 * True when a resource row is a service linked to a Build Source (w2/m814).
 * Checks both the normalized `ResourceRow.buildSourceId` and the underlying
 * `ServiceView.buildSourceId` so fixtures that populate either match.
 */
export function isBuildSourceService(row: ResourceRow): boolean {
  if (row.kind !== "service") return false;
  return Boolean(row.buildSourceId ?? row.service?.buildSourceId);
}

export interface ResourceGroup {
  id: string;
  name: string;
  rows: ResourceRow[];
}
