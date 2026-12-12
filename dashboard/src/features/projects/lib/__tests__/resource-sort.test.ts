import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, renderHook } from "@testing-library/react";
import {
  DEFAULT_ENV_GROUP_SORT,
  DEFAULT_RESOURCE_SORT,
  ENV_GROUP_SORT_KEYS,
  ENV_GROUP_SORT_STORAGE_KEY,
  RESOURCE_SORT_KEYS,
  RESOURCE_SORT_STORAGE_KEY,
  loadSortState,
  nextSortState,
  resetUnsavedSortStateForTests,
  resourceStatusRank,
  saveSortState,
  sortEnvGroupRows,
  sortResourceRows,
  usePersistedSort,
  type SortableEnvGroupLike,
} from "@/features/projects/lib/resource-sort";
import type { ResourceRow } from "@/features/projects/types";
import type { ServiceView } from "@/features/services/types";
import type { DatabaseView } from "@/features/databases/types";
import type { KeyValueView } from "@/features/keyvalue/types";
import type { DataCenterRef } from "@/common/lib/data-center";

const FSN1: DataCenterRef = { id: "fsn1", name: "Falkenstein, Germany" };

function serviceRow(
  id: string,
  name: string,
  overrides: Omit<Partial<ResourceRow>, "service"> & {
    service?: Partial<ServiceView>;
  } = {},
): ResourceRow {
  const { service: svcOverrides, ...rowOverrides } = overrides;
  const service = {
    id,
    name,
    type: "web_service",
    phase: "Running",
    suspended: false,
    dataCenter: FSN1,
    createdAt: "2026-01-01T00:00:00Z",
    updatedAt: "2026-06-01T00:00:00Z",
    blueprintId: null,
    ...svcOverrides,
  } as ServiceView;
  return {
    kind: "service",
    id,
    name,
    createdAt: service.createdAt,
    updatedAt: service.updatedAt ?? null,
    runtime: "Node",
    dataCenter: service.dataCenter ?? null,
    blueprintId: service.blueprintId ?? null,
    service,
    ...rowOverrides,
  };
}

function databaseRow(
  id: string,
  name: string,
  overrides: Omit<Partial<ResourceRow>, "database"> & {
    database?: Partial<DatabaseView>;
  } = {},
): ResourceRow {
  const { database: dbOverrides, ...rowOverrides } = overrides;
  const database: DatabaseView = {
    id,
    name,
    plan: "basic-1gb",
    version: "16",
    status: "available",
    diskSizeGB: 10,
    suspended: "not_suspended",
    createdAt: "2026-01-01T00:00:00Z",
    updatedAt: "2026-06-02T00:00:00Z",
    dataCenter: FSN1,
    public: true,
    expiresAt: null,
    blueprintId: null,
    ...dbOverrides,
  };
  return {
    kind: "database",
    id,
    name,
    createdAt: database.createdAt,
    updatedAt: database.updatedAt ?? null,
    runtime: `PostgreSQL ${database.version ?? "16"}`,
    dataCenter: database.dataCenter ?? null,
    blueprintId: database.blueprintId ?? null,
    database,
    ...rowOverrides,
  };
}

function keyValueRow(
  id: string,
  name: string,
  overrides: Omit<Partial<ResourceRow>, "keyValue"> & {
    keyValue?: Partial<KeyValueView>;
  } = {},
): ResourceRow {
  const { keyValue: kvOverrides, ...rowOverrides } = overrides;
  const keyValue: KeyValueView = {
    id,
    name,
    plan: "starter",
    version: "8",
    status: "available",
    suspended: false,
    createdAt: "2026-01-01T00:00:00Z",
    updatedAt: "2026-06-03T00:00:00Z",
    externalHost: null,
    public: false,
    dataCenter: FSN1,
    blueprintId: null,
    ...kvOverrides,
  };
  return {
    kind: "keyvalue",
    id,
    name,
    createdAt: keyValue.createdAt,
    updatedAt: keyValue.updatedAt ?? null,
    runtime: `Valkey ${keyValue.version ?? "8"}`,
    dataCenter: keyValue.dataCenter ?? null,
    blueprintId: keyValue.blueprintId ?? null,
    keyValue,
    ...rowOverrides,
  };
}

function sandboxRow(
  id: string,
  name: string,
  overrides: Partial<ResourceRow> = {},
): ResourceRow {
  return {
    kind: "sandboxgroup",
    id,
    name,
    createdAt: "2026-01-01T00:00:00Z",
    updatedAt: "2026-06-04T00:00:00Z",
    runtime: null,
    dataCenter: FSN1,
    blueprintId: null,
    ...overrides,
  };
}

describe("resource-sort", () => {
  let backing: Map<string, string>;

  beforeEach(() => {
    backing = new Map<string, string>();
    vi.mocked(window.localStorage.getItem).mockImplementation(
      (key: string) => backing.get(key) ?? null,
    );
    vi.mocked(window.localStorage.setItem).mockImplementation(
      (key: string, value: string) => {
        backing.set(key, String(value));
      },
    );
    vi.mocked(window.localStorage.removeItem).mockImplementation(
      (key: string) => {
        backing.delete(key);
      },
    );
    vi.mocked(window.localStorage.clear).mockImplementation(() => {
      backing.clear();
    });
    resetUnsavedSortStateForTests();
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  describe("nextSortState", () => {
    it("starts ascending on an inactive column and toggles on the active column", () => {
      const s1 = nextSortState(DEFAULT_RESOURCE_SORT, "name");
      expect(s1).toEqual({ key: "name", direction: "ascending" });
      expect(nextSortState(s1, "name")).toEqual({
        key: "name",
        direction: "descending",
      });
      expect(
        nextSortState({ key: "name", direction: "descending" }, "name"),
      ).toEqual({
        key: "name",
        direction: "ascending",
      });
    });
  });

  describe("loadSortState & saveSortState", () => {
    it("round-trips valid sort payloads in localStorage", () => {
      saveSortState(RESOURCE_SORT_STORAGE_KEY, {
        key: "runtime",
        direction: "ascending",
      });
      expect(
        loadSortState(
          RESOURCE_SORT_STORAGE_KEY,
          RESOURCE_SORT_KEYS,
          DEFAULT_RESOURCE_SORT,
        ),
      ).toEqual({ key: "runtime", direction: "ascending" });
    });

    it("falls back safely on corrupt JSON, unknown key, or invalid direction", () => {
      window.localStorage.setItem(RESOURCE_SORT_STORAGE_KEY, "{bad-json");
      expect(
        loadSortState(
          RESOURCE_SORT_STORAGE_KEY,
          RESOURCE_SORT_KEYS,
          DEFAULT_RESOURCE_SORT,
        ),
      ).toEqual(DEFAULT_RESOURCE_SORT);

      window.localStorage.setItem(
        RESOURCE_SORT_STORAGE_KEY,
        JSON.stringify({ sortKey: "bogus", sortDirection: "sideways" }),
      );
      expect(
        loadSortState(
          RESOURCE_SORT_STORAGE_KEY,
          RESOURCE_SORT_KEYS,
          DEFAULT_RESOURCE_SORT,
        ),
      ).toEqual(DEFAULT_RESOURCE_SORT);
    });

    it("falls back gracefully when localStorage.getItem or setItem throws", () => {
      vi.mocked(window.localStorage.getItem).mockImplementation(() => {
        throw new Error("storage blocked");
      });
      vi.mocked(window.localStorage.setItem).mockImplementation(() => {
        throw new Error("quota exceeded");
      });

      expect(() =>
        saveSortState(RESOURCE_SORT_STORAGE_KEY, {
          key: "name",
          direction: "ascending",
        }),
      ).not.toThrow();
      expect(
        loadSortState(
          RESOURCE_SORT_STORAGE_KEY,
          RESOURCE_SORT_KEYS,
          DEFAULT_RESOURCE_SORT,
        ),
      ).toEqual(DEFAULT_RESOURCE_SORT);
    });
  });

  describe("resourceStatusRank", () => {
    it("ranks severity 1 (in-progress) -> 2 (failed) -> 3 (warning) -> 4 (suspended) -> 5 (live) and null for sandbox groups", () => {
      const building = serviceRow("srv-b", "building", {
        service: { phase: "Building" },
      });
      const failed = serviceRow("srv-f", "failed", {
        service: { phase: "Failed" },
      });
      const suspended = serviceRow("srv-s", "suspended", {
        service: { suspended: true, phase: "Running" },
      });
      const running = serviceRow("srv-r", "running");
      const dbCreating = databaseRow("dpg-c", "db-creating", {
        database: { status: "creating" },
      });
      const dbUnavailable = databaseRow("dpg-u", "db-unavailable", {
        database: { status: "unavailable" },
      });
      const kvAvailable = keyValueRow("red-a", "kv-available");
      const sandbox = sandboxRow("sbg-1", "agents");

      expect(resourceStatusRank(building)).toBe(1);
      expect(resourceStatusRank(dbCreating)).toBe(1);
      expect(resourceStatusRank(failed)).toBe(2);
      expect(resourceStatusRank(dbUnavailable)).toBe(2);
      expect(resourceStatusRank(suspended)).toBe(4);
      expect(resourceStatusRank(running)).toBe(5);
      expect(resourceStatusRank(kvAvailable)).toBe(5);
      expect(resourceStatusRank(sandbox)).toBeNull();
    });
  });

  describe("sortResourceRows", () => {
    const typeLabel = (row: ResourceRow) => {
      if (row.kind === "service" && row.service?.type === "static_site")
        return "Static Site";
      if (row.kind === "service") return "Web Service";
      if (row.kind === "database") return "Postgres";
      if (row.kind === "keyvalue") return "Key Value";
      return "Sandbox Group";
    };
    // The Data center column sorts by the label it shows, not by id: abc1's
    // id sorts before fsn1's, its label after.
    const dataCenterLabel = (dataCenter: DataCenterRef) =>
      dataCenter.id === "fsn1" ? "Falkenstein" : dataCenter.name;
    const abc1: DataCenterRef = { id: "abc1", name: "Nuremberg, Germany" };

    const rows: ResourceRow[] = [
      serviceRow("srv-2", "Zeta", {
        runtime: "Python",
        dataCenter: abc1,
        updatedAt: "2026-06-02T00:00:00Z",
        service: { phase: "Failed" },
      }),
      serviceRow("srv-1", "alpha", {
        runtime: "Docker",
        dataCenter: FSN1,
        updatedAt: "2026-06-05T00:00:00Z",
        service: { phase: "Running" },
      }),
      databaseRow("dpg-1", "Beta", {
        runtime: "PostgreSQL 16",
        dataCenter: null,
        updatedAt: "not-a-timestamp",
        database: { status: "creating" },
      }),
      sandboxRow("sbg-1", "Gamma", {
        runtime: null,
        dataCenter: FSN1,
        updatedAt: null,
      }),
    ];

    it("sorts by name case-insensitively and tie-breaks identically named rows by id", () => {
      const dupes = [serviceRow("srv-b", "Same"), serviceRow("srv-a", "same")];
      expect(
        sortResourceRows(
          dupes,
          { key: "name", direction: "ascending" },
          typeLabel,
          dataCenterLabel,
        ).map((r) => r.id),
      ).toEqual(["srv-a", "srv-b"]);

      expect(
        sortResourceRows(
          rows,
          { key: "name", direction: "ascending" },
          typeLabel,
          dataCenterLabel,
        ).map((r) => r.name),
      ).toEqual(["alpha", "Beta", "Gamma", "Zeta"]);

      expect(
        sortResourceRows(
          rows,
          { key: "name", direction: "descending" },
          typeLabel,
          dataCenterLabel,
        ).map((r) => r.name),
      ).toEqual(["Zeta", "Gamma", "Beta", "alpha"]);
    });

    it("sorts by type label ascending and descending", () => {
      expect(
        sortResourceRows(
          rows,
          { key: "type", direction: "ascending" },
          typeLabel,
          dataCenterLabel,
        ).map((r) => r.id),
      ).toEqual(["dpg-1", "sbg-1", "srv-1", "srv-2"]);

      expect(
        sortResourceRows(
          rows,
          { key: "type", direction: "descending" },
          typeLabel,
          dataCenterLabel,
        ).map((r) => r.id),
      ).toEqual(["srv-1", "srv-2", "sbg-1", "dpg-1"]);
    });

    it("sorts by status severity rank and always keeps null (sandbox) last", () => {
      expect(
        sortResourceRows(
          rows,
          { key: "status", direction: "ascending" },
          typeLabel,
          dataCenterLabel,
        ).map((r) => r.id),
      ).toEqual(["dpg-1", "srv-2", "srv-1", "sbg-1"]);

      expect(
        sortResourceRows(
          rows,
          { key: "status", direction: "descending" },
          typeLabel,
          dataCenterLabel,
        ).map((r) => r.id),
      ).toEqual(["srv-1", "srv-2", "dpg-1", "sbg-1"]);
    });

    it("sorts by runtime, data center, and updatedAt with null or invalid values always last", () => {
      expect(
        sortResourceRows(
          rows,
          { key: "runtime", direction: "ascending" },
          typeLabel,
          dataCenterLabel,
        ).map((r) => r.id),
      ).toEqual(["srv-1", "dpg-1", "srv-2", "sbg-1"]);
      expect(
        sortResourceRows(
          rows,
          { key: "runtime", direction: "descending" },
          typeLabel,
          dataCenterLabel,
        ).map((r) => r.id),
      ).toEqual(["srv-2", "dpg-1", "srv-1", "sbg-1"]);

      expect(
        sortResourceRows(
          rows,
          { key: "dataCenter", direction: "descending" },
          typeLabel,
          dataCenterLabel,
        ).map((r) => r.id),
      ).toEqual(["srv-2", "srv-1", "sbg-1", "dpg-1"]);

      expect(
        sortResourceRows(
          rows,
          { key: "updatedAt", direction: "descending" },
          typeLabel,
          dataCenterLabel,
        ).map((r) => r.id),
      ).toEqual(["srv-1", "srv-2", "dpg-1", "sbg-1"]);
      expect(
        sortResourceRows(
          rows,
          { key: "updatedAt", direction: "ascending" },
          typeLabel,
          dataCenterLabel,
        ).map((r) => r.id),
      ).toEqual(["srv-2", "srv-1", "dpg-1", "sbg-1"]);
    });
  });

  describe("sortEnvGroupRows", () => {
    const groups: SortableEnvGroupLike[] = [
      {
        id: "evg-1",
        name: "shared-ws",
        envVarCount: 2,
        secretFileCount: 0,
        updatedAt: "2026-06-01T00:00:00Z",
        environmentLabel: null,
      },
      {
        id: "evg-2",
        name: "prod-secrets",
        envVarCount: 5,
        secretFileCount: 3,
        updatedAt: "2026-06-03T00:00:00Z",
        environmentLabel: "storefront / Production",
      },
      {
        id: "evg-3",
        name: "alpha-staging",
        envVarCount: 1,
        secretFileCount: 1,
        updatedAt: "2026-06-02T00:00:00Z",
        environmentLabel: "api / Staging",
      },
    ];

    it("sorts every EnvGroupSortKey and always places workspace-scoped groups last on environment", () => {
      expect(
        sortEnvGroupRows(groups, { key: "name", direction: "ascending" }).map(
          (g) => g.id,
        ),
      ).toEqual(["evg-3", "evg-2", "evg-1"]);

      expect(
        sortEnvGroupRows(groups, {
          key: "environment",
          direction: "ascending",
        }).map((g) => g.id),
      ).toEqual(["evg-3", "evg-2", "evg-1"]);
      expect(
        sortEnvGroupRows(groups, {
          key: "environment",
          direction: "descending",
        }).map((g) => g.id),
      ).toEqual(["evg-2", "evg-3", "evg-1"]);

      expect(
        sortEnvGroupRows(groups, {
          key: "varKeys",
          direction: "descending",
        }).map((g) => g.id),
      ).toEqual(["evg-2", "evg-1", "evg-3"]);

      expect(
        sortEnvGroupRows(groups, {
          key: "fileKeys",
          direction: "ascending",
        }).map((g) => g.id),
      ).toEqual(["evg-1", "evg-3", "evg-2"]);

      expect(
        sortEnvGroupRows(groups, DEFAULT_ENV_GROUP_SORT).map((g) => g.id),
      ).toEqual(["evg-2", "evg-3", "evg-1"]);
    });
  });

  describe("usePersistedSort", () => {
    it("persists toggles to localStorage and syncs across hooks sharing a key", () => {
      const first = renderHook(() =>
        usePersistedSort(
          RESOURCE_SORT_STORAGE_KEY,
          RESOURCE_SORT_KEYS,
          DEFAULT_RESOURCE_SORT,
        ),
      );
      const second = renderHook(() =>
        usePersistedSort(
          RESOURCE_SORT_STORAGE_KEY,
          RESOURCE_SORT_KEYS,
          DEFAULT_RESOURCE_SORT,
        ),
      );

      expect(first.result.current[0]).toEqual(DEFAULT_RESOURCE_SORT);

      act(() => {
        first.result.current[1]("name");
      });

      expect(first.result.current[0]).toEqual({
        key: "name",
        direction: "ascending",
      });
      expect(second.result.current[0]).toEqual({
        key: "name",
        direction: "ascending",
      });
      expect(window.localStorage.getItem(RESOURCE_SORT_STORAGE_KEY)).toBe(
        JSON.stringify({ sortKey: "name", sortDirection: "ascending" }),
      );
    });

    it("keeps working in memory when localStorage.setItem throws", () => {
      vi.mocked(window.localStorage.setItem).mockImplementation(() => {
        throw new Error("QuotaExceededError");
      });

      const { result } = renderHook(() =>
        usePersistedSort(
          ENV_GROUP_SORT_STORAGE_KEY,
          ENV_GROUP_SORT_KEYS,
          DEFAULT_ENV_GROUP_SORT,
        ),
      );

      act(() => {
        result.current[1]("varKeys");
      });
      expect(result.current[0]).toEqual({
        key: "varKeys",
        direction: "ascending",
      });

      act(() => {
        result.current[1]("varKeys");
      });
      expect(result.current[0]).toEqual({
        key: "varKeys",
        direction: "descending",
      });
    });
  });
});
