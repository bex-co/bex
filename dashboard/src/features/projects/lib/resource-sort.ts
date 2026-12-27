import type { DataCenterRef } from "@/common/lib/data-center";
import { useCallback, useMemo, useSyncExternalStore } from "react";
import { deriveStatus as deriveServiceStatus } from "@/features/services/lib/status";
import {
  deriveServiceType,
  SERVICE_TYPE_LABEL,
} from "@/features/services/lib/service-type";
import { deriveStatus as deriveDatabaseStatus } from "@/features/databases/lib/status";
import { deriveStatus as deriveKeyValueStatus } from "@/features/keyvalue/lib/status";
import type { ResourceRow } from "@/features/projects/types";

/** Resolve the localized type label key for any `ResourceRow`. */
export function resourceTypeLabelKey(row: ResourceRow): string {
  if (row.kind === "service" && row.service) {
    return SERVICE_TYPE_LABEL[deriveServiceType(row.service.type)];
  }
  switch (row.kind) {
    case "service":
      return "projects.typeService";
    case "database":
      return "common.createTypePostgres";
    case "keyvalue":
      return "keyvalue.resourceType";
    case "sandboxgroup":
      return "sandboxGroups.resourceType";
    case "envgroup":
      return "projects.typeEnvGroup";
  }
}

export type SortDirection = "ascending" | "descending";

export interface SortState<K extends string> {
  key: K;
  direction: SortDirection;
}

export type ResourceSortKey =
  | "type"
  | "name"
  | "status"
  | "runtime"
  | "dataCenter"
  | "updatedAt";

export const RESOURCE_SORT_KEYS: readonly ResourceSortKey[] = [
  "type",
  "name",
  "status",
  "runtime",
  "dataCenter",
  "updatedAt",
];

export const DEFAULT_RESOURCE_SORT: SortState<ResourceSortKey> = {
  key: "updatedAt",
  direction: "descending",
};

export const RESOURCE_SORT_STORAGE_KEY = "bex-services-table-sort-options";

export type EnvGroupSortKey =
  | "name"
  | "environment"
  | "varKeys"
  | "fileKeys"
  | "updatedAt";

export const ENV_GROUP_SORT_KEYS: readonly EnvGroupSortKey[] = [
  "name",
  "environment",
  "varKeys",
  "fileKeys",
  "updatedAt",
];

export const DEFAULT_ENV_GROUP_SORT: SortState<EnvGroupSortKey> = {
  key: "updatedAt",
  direction: "descending",
};

export const ENV_GROUP_SORT_STORAGE_KEY = "bex-env-group-table-sort-options";

const VALID_DIRECTIONS: ReadonlySet<string> = new Set([
  "ascending",
  "descending",
]);

/** Next sort state when a column header is activated, matching Render's DataTable. */
export function nextSortState<K extends string>(
  current: SortState<K>,
  clickedKey: K,
): SortState<K> {
  if (current.key === clickedKey) {
    return {
      key: clickedKey,
      direction:
        current.direction === "ascending" ? "descending" : "ascending",
    };
  }
  return { key: clickedKey, direction: "ascending" };
}

function parseSortPayload<K extends string>(
  raw: string | null,
  validKeys: readonly K[],
  fallback: SortState<K>,
): SortState<K> {
  if (!raw) return fallback;
  try {
    const parsed: unknown = JSON.parse(raw);
    if (typeof parsed !== "object" || parsed === null) return fallback;
    const record = parsed as Record<string, unknown>;
    const key =
      typeof record.sortKey === "string" &&
      (validKeys as readonly string[]).includes(record.sortKey)
        ? (record.sortKey as K)
        : fallback.key;
    const direction =
      typeof record.sortDirection === "string" &&
      VALID_DIRECTIONS.has(record.sortDirection)
        ? (record.sortDirection as SortDirection)
        : fallback.direction;
    return { key, direction };
  } catch {
    return fallback;
  }
}

export function loadSortState<K extends string>(
  storageKey: string,
  validKeys: readonly K[],
  fallback: SortState<K>,
): SortState<K> {
  if (typeof window === "undefined") return fallback;
  try {
    return parseSortPayload(
      window.localStorage.getItem(storageKey),
      validKeys,
      fallback,
    );
  } catch {
    return fallback;
  }
}

export function saveSortState<K extends string>(
  storageKey: string,
  state: SortState<K>,
): void {
  if (typeof window === "undefined") return;
  try {
    window.localStorage.setItem(
      storageKey,
      JSON.stringify({ sortKey: state.key, sortDirection: state.direction }),
    );
  } catch {
    // Storage unavailable (private mode / quota exceeded) — caller keeps in-memory state.
  }
}

const listenersByKey = new Map<string, Set<() => void>>();
const unsavedByKey = new Map<string, string>();

function subscribeStorageKey(storageKey: string, listener: () => void) {
  let set = listenersByKey.get(storageKey);
  if (!set) {
    set = new Set();
    listenersByKey.set(storageKey, set);
  }
  set.add(listener);
  const onStorage = (event: StorageEvent) => {
    if (event.key === storageKey || event.key === null) {
      unsavedByKey.delete(storageKey);
      listener();
    }
  };
  window.addEventListener("storage", onStorage);
  return () => {
    set.delete(listener);
    window.removeEventListener("storage", onStorage);
  };
}

function readSnapshot<K extends string>(
  storageKey: string,
  validKeys: readonly K[],
  fallback: SortState<K>,
): string {
  const unsaved = unsavedByKey.get(storageKey);
  if (unsaved !== undefined) return unsaved;
  const loaded = loadSortState(storageKey, validKeys, fallback);
  return `${loaded.key}:${loaded.direction}`;
}

function writeSnapshot<K extends string>(
  storageKey: string,
  state: SortState<K>,
): void {
  const token = `${state.key}:${state.direction}`;
  const payload = JSON.stringify({
    sortKey: state.key,
    sortDirection: state.direction,
  });
  let persisted = false;
  if (typeof window !== "undefined") {
    try {
      window.localStorage.setItem(storageKey, payload);
      persisted = window.localStorage.getItem(storageKey) === payload;
    } catch {
      persisted = false;
    }
  }
  if (persisted) {
    unsavedByKey.delete(storageKey);
  } else {
    unsavedByKey.set(storageKey, token);
  }
  const listeners = listenersByKey.get(storageKey);
  if (listeners) {
    for (const listener of listeners) listener();
  }
}

/**
 * Persisted table sort state backed by localStorage via `useSyncExternalStore`.
 * SSR and initial hydration read `fallback` so server and client HTML agree;
 * updates synchronize across tables sharing the same storage key and fall back
 * cleanly to in-memory state when storage throws.
 */
export function usePersistedSort<K extends string>(
  storageKey: string,
  validKeys: readonly K[],
  fallback: SortState<K>,
): [SortState<K>, (clickedKey: K) => void] {
  const fallbackToken = `${fallback.key}:${fallback.direction}`;
  const snapshot = useSyncExternalStore(
    useCallback(
      (listener) => subscribeStorageKey(storageKey, listener),
      [storageKey],
    ),
    () => readSnapshot(storageKey, validKeys, fallback),
    () => fallbackToken,
  );

  const state = useMemo(
    () => parseSnapshot(snapshot, fallback),
    [snapshot, fallback],
  );

  const toggle = useCallback(
    (clickedKey: K) => {
      const current = parseSnapshot(
        readSnapshot(storageKey, validKeys, fallback),
        fallback,
      );
      writeSnapshot(storageKey, nextSortState(current, clickedKey));
    },
    [storageKey, validKeys, fallback],
  );

  return [state, toggle];
}

function parseSnapshot<K extends string>(
  snapshot: string,
  fallback: SortState<K>,
): SortState<K> {
  const sep = snapshot.indexOf(":");
  if (sep <= 0) return fallback;
  return {
    key: snapshot.slice(0, sep) as K,
    direction: snapshot.slice(sep + 1) as SortDirection,
  };
}

/** Clear in-memory fallback cache between unit tests. */
export function resetUnsavedSortStateForTests(): void {
  unsavedByKey.clear();
}

const SERVICE_STATUS_RANK: Record<string, number> = {
  pending: 1,
  building: 1,
  deploying: 1,
  failed: 2,
  sleeping: 3,
  deleting: 3,
  suspended: 4,
  canceled: 4,
  unknown: 4,
  running: 5,
};

const DATASTORE_STATUS_RANK: Record<string, number> = {
  creating: 1,
  recovering: 1,
  restarting: 1,
  upgrading: 1,
  unavailable: 2,
  recoveryFailed: 2,
  suspended: 4,
  unknown: 4,
  available: 5,
};

/**
 * Numeric status severity rank matching Render's `ServicesTable` (`Zie`):
 * 1 = in-progress, 2 = failed/unavailable, 3 = warning/sleeping,
 * 4 = suspended/canceled/unknown, 5 = live/available; null for sandbox/env groups.
 */
export function resourceStatusRank(row: ResourceRow): number | null {
  if (row.kind === "service" && row.service) {
    return SERVICE_STATUS_RANK[deriveServiceStatus(row.service).key] ?? 4;
  }
  if (row.kind === "database" && row.database) {
    return DATASTORE_STATUS_RANK[deriveDatabaseStatus(row.database).key] ?? 4;
  }
  if (row.kind === "keyvalue" && row.keyValue) {
    return DATASTORE_STATUS_RANK[deriveKeyValueStatus(row.keyValue).key] ?? 4;
  }
  return null;
}

export function compareText(a: string, b: string): number {
  return a.localeCompare(b, undefined, { sensitivity: "base", numeric: true });
}

export function parseTimestamp(
  value: string | null | undefined,
): number | null {
  if (!value) return null;
  const parsed = Date.parse(value);
  return Number.isNaN(parsed) ? null : parsed;
}

export function compareNullable<T>(
  a: T | null,
  b: T | null,
  direction: SortDirection,
  compare: (left: T, right: T) => number,
): number {
  if (a === null && b === null) return 0;
  // Null / unavailable values always sort last, matching Render's DataTable.
  if (a === null) return 1;
  if (b === null) return -1;
  const diff = compare(a, b);
  return direction === "ascending" ? diff : -diff;
}

export function tieBreak(
  a: { name: string; id: string },
  b: { name: string; id: string },
): number {
  const byName = compareText(a.name, b.name);
  if (byName !== 0) return byName;
  return a.id.localeCompare(b.id);
}

/** Pure deterministic sort for `ResourceTable` rows. */
export function sortResourceRows(
  rows: readonly ResourceRow[],
  sort: SortState<ResourceSortKey>,
  labelForType: (row: ResourceRow) => string,
  labelForDataCenter: (dataCenter: DataCenterRef) => string,
): ResourceRow[] {
  return [...rows].sort((a, b) => {
    let diff = 0;
    switch (sort.key) {
      case "type":
        diff = compareNullable(
          labelForType(a) || null,
          labelForType(b) || null,
          sort.direction,
          compareText,
        );
        break;
      case "name":
        diff = compareNullable(a.name, b.name, sort.direction, compareText);
        break;
      case "status":
        diff = compareNullable(
          resourceStatusRank(a),
          resourceStatusRank(b),
          sort.direction,
          (l, r) => l - r,
        );
        break;
      case "runtime":
        diff = compareNullable(
          a.runtime,
          b.runtime,
          sort.direction,
          compareText,
        );
        break;
      case "dataCenter":
        diff = compareNullable(
          a.dataCenter ? labelForDataCenter(a.dataCenter) : null,
          b.dataCenter ? labelForDataCenter(b.dataCenter) : null,
          sort.direction,
          compareText,
        );
        break;
      case "updatedAt":
        diff = compareNullable(
          parseTimestamp(a.updatedAt),
          parseTimestamp(b.updatedAt),
          sort.direction,
          (l, r) => l - r,
        );
        break;
    }
    return diff !== 0 ? diff : tieBreak(a, b);
  });
}

export interface SortableEnvGroupLike {
  id: string;
  name: string;
  /** Null where the group's names are hidden (`envGroupCount`). */
  envVarCount: number | null;
  secretFileCount: number | null;
  updatedAt: string | null;
  environmentLabel: string | null;
}

/** Pure deterministic sort for `EnvGroupsTable` and environment env-group rows. */
export function sortEnvGroupRows<T extends SortableEnvGroupLike>(
  rows: readonly T[],
  sort: SortState<EnvGroupSortKey>,
): T[] {
  return [...rows].sort((a, b) => {
    let diff = 0;
    switch (sort.key) {
      case "name":
        diff = compareNullable(a.name, b.name, sort.direction, compareText);
        break;
      case "environment":
        diff = compareNullable(
          a.environmentLabel,
          b.environmentLabel,
          sort.direction,
          compareText,
        );
        break;
      case "varKeys":
        diff = compareNullable(
          a.envVarCount,
          b.envVarCount,
          sort.direction,
          (l, r) => l - r,
        );
        break;
      case "fileKeys":
        diff = compareNullable(
          a.secretFileCount,
          b.secretFileCount,
          sort.direction,
          (l, r) => l - r,
        );
        break;
      case "updatedAt":
        diff = compareNullable(
          parseTimestamp(a.updatedAt),
          parseTimestamp(b.updatedAt),
          sort.direction,
          (l, r) => l - r,
        );
        break;
    }
    return diff !== 0 ? diff : tieBreak(a, b);
  });
}
