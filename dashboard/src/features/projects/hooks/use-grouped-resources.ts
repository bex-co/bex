import { useMemo } from "react";
import { toDataCenterRef } from "@/common/lib/data-center";
import type { ServiceView } from "@/features/services/types";
import type { DatabaseView } from "@/features/databases/types";
import type { KeyValueView } from "@/features/keyvalue/types";
import type { ProjectView } from "@/features/projects/hooks/use-projects";
import type { ResourceGroup, ResourceRow } from "@/features/projects/types";
import type { EnvGroupView } from "@/features/env-groups/types";
import type { SandboxGroupItem } from "@/features/sandbox-groups/hooks/use-sandbox-groups";

export interface UseGroupedResourcesArgs {
  /** Null while the list is unread: a resource's own project then says whether
   *  it is ungrouped, and there are no groups. */
  projects: ProjectView[] | null;
  services: ServiceView[];
  databases: DatabaseView[];
  keyValues: KeyValueView[];
  /** The workspace's sandbox groups: those in no environment are ungrouped. */
  sandboxGroups: SandboxGroupItem[];
}

export interface UseGroupedResourcesResult {
  groups: ResourceGroup[];
  ungrouped: ResourceRow[];
}

/** Normalize a service into a merged-table `ResourceRow` (shared with the environments feature). */
export function toServiceRow(s: ServiceView): ResourceRow {
  return {
    kind: "service",
    id: s.id,
    name: s.name,
    createdAt: s.createdAt,
    // As Render's table: a rename or a saved setting ships nothing, so it moves
    // neither the row's time nor its place (w34-routine/595).
    updatedAt: s.lastDeployedAt ?? s.updatedAt ?? null,
    // A static site has no runtime on the wire (Render's object has none), but
    // its kind is the one fact the row certainly knows (w4/481).
    runtime:
      formatRuntime(s.runtime) ?? (s.type === "static_site" ? "Static" : null),
    dataCenter: s.dataCenter ?? null,
    blueprintId: s.blueprintId ?? null,
    buildSourceId: s.buildSourceId ?? null,
    service: s,
  };
}

/** Normalize a database into a merged-table `ResourceRow` (shared with the environments feature). */
export function toDatabaseRow(d: DatabaseView): ResourceRow {
  return {
    kind: "database",
    id: d.id,
    name: d.name,
    createdAt: d.createdAt,
    updatedAt: d.updatedAt ?? null,
    runtime: d.version ? `PostgreSQL ${d.version}` : "PostgreSQL",
    dataCenter: d.dataCenter ?? null,
    blueprintId: d.blueprintId ?? null,
    database: d,
  };
}

/** Normalize a key-value instance into a merged-table `ResourceRow` (shared with the environments feature). */
export function toKeyValueRow(k: KeyValueView): ResourceRow {
  return {
    kind: "keyvalue",
    id: k.id,
    name: k.name,
    createdAt: k.createdAt,
    updatedAt: k.updatedAt ?? null,
    runtime: k.version ? `Valkey ${k.version}` : "Valkey",
    dataCenter: k.dataCenter ?? null,
    blueprintId: k.blueprintId ?? null,
    keyValue: k,
  };
}

/** Normalize an environment group into the same table without inventing placement. */
export function toEnvGroupRow(group: EnvGroupView): ResourceRow {
  return {
    kind: "envgroup",
    id: group.id,
    name: group.name,
    createdAt: group.createdAt,
    updatedAt: group.updatedAt,
    runtime: null,
    dataCenter: null,
    blueprintId: null,
    envGroup: group,
  };
}

/**
 * Normalize a sandbox group into the same table (w22/m603): Render lists an
 * environment's groups with its services. A group runs in its data center
 * and has no runtime.
 */
export function toSandboxGroupRow(group: SandboxGroupItem): ResourceRow {
  return {
    kind: "sandboxgroup",
    id: group.id,
    name: group.name,
    createdAt: group.createdAt ?? null,
    updatedAt: group.updatedAt ?? null,
    runtime: null,
    dataCenter: toDataCenterRef(group.dataCenter),
    blueprintId: null,
    sandboxGroup: group,
  };
}

const RUNTIME_LABELS: Record<string, string> = {
  bun: "Bun",
  docker: "Docker",
  elixir: "Elixir",
  go: "Go",
  image: "Image",
  node: "Node",
  python: "Python",
  ruby: "Ruby",
  rust: "Rust",
  static: "Static",
};

/** Preserve unknown server runtimes verbatim instead of guessing a product label. */
function formatRuntime(runtime: string | null): string | null {
  if (!runtime) return null;
  return RUNTIME_LABELS[runtime.toLocaleLowerCase()] ?? runtime;
}

/**
 * Normalizes services + databases + key-value instances into one merged
 * resource list, grouped by project (Render parity: a project page shows
 * every resource type together, docs/render-artifacts — w1/m31 extension).
 * Generalizes the service-only grouping that used to live inline in
 * `routes/index.tsx` to all three resource kinds, joining on each project's
 * `serviceIds`/`databaseIds`/`keyValueIds`.
 *
 * The ungrouped list ends with the sandbox groups that are in no environment,
 * as Render's home page appends them to its Ungrouped Services (w22/031). A
 * group names its environment itself, so one in an environment is not
 * ungrouped, and a project card's rows stay the kinds its members list.
 */
export function useGroupedResources({
  projects,
  services,
  databases,
  keyValues,
  sandboxGroups,
}: UseGroupedResourcesArgs): UseGroupedResourcesResult {
  return useMemo(() => {
    const serviceById = new Map(services.map((s) => [s.id, s]));
    const databaseById = new Map(databases.map((d) => [d.id, d]));
    const keyValueById = new Map(keyValues.map((k) => [k.id, k]));
    const assignedServiceIds = new Set<string>();
    const assignedDatabaseIds = new Set<string>();
    const assignedKeyValueIds = new Set<string>();

    const groups: ResourceGroup[] = (projects ?? []).map((p) => {
      const rows: ResourceRow[] = [];
      for (const id of p.serviceIds) {
        const s = serviceById.get(id);
        if (s) {
          rows.push(toServiceRow(s));
          assignedServiceIds.add(id);
        }
      }
      for (const id of p.databaseIds) {
        const d = databaseById.get(id);
        if (d) {
          rows.push(toDatabaseRow(d));
          assignedDatabaseIds.add(id);
        }
      }
      for (const id of p.keyValueIds) {
        const k = keyValueById.get(id);
        if (k) {
          rows.push(toKeyValueRow(k));
          assignedKeyValueIds.add(id);
        }
      }
      return { id: p.id, name: p.name, rows };
    });

    const isUngrouped = (
      resource: { id: string; projectId?: string | null },
      assigned: Set<string>,
    ) => (projects ? !assigned.has(resource.id) : !resource.projectId);
    const ungrouped: ResourceRow[] = [
      ...services
        .filter((s) => isUngrouped(s, assignedServiceIds))
        .map(toServiceRow),
      ...databases
        .filter((d) => isUngrouped(d, assignedDatabaseIds))
        .map(toDatabaseRow),
      ...keyValues
        .filter((k) => isUngrouped(k, assignedKeyValueIds))
        .map(toKeyValueRow),
      ...sandboxGroups
        .filter((group) => !group.environmentId)
        .map(toSandboxGroupRow),
    ];

    return { groups, ungrouped };
  }, [projects, services, databases, keyValues, sandboxGroups]);
}
