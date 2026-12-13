import { beforeEach, describe, expect, it, vi } from "vitest";
import userEvent from "@testing-library/user-event";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { Route as DatabaseMetricsRoute } from "../databases.$databaseId.metrics";
import { Route as KeyValueMetricsRoute } from "../keyvalue.$keyValueId.metrics";
import { Route as DiskRoute } from "../services.$serviceId.disk";
import type { RangeSelection } from "@/features/metrics/lib/range";
import {
  renderDatabasePages,
  renderKeyValuePages,
} from "@/test/datastore-pages";

// w4/703: the datastore Metrics range (then the Key Value tab, the Postgres
// overview and the service Disk tab; a datastore's Metrics is its own page
// since w3/m641 and w3/m649) lived in the panel's own state, so a reload or a
// copied link dropped it while service Metrics and the datastore Logs tab kept
// theirs in the URL (w6/065). Each production mount runs through its real route
// component and validator; the panel is a stub that shows the range it was
// handed and offers the picks, since its own suite covers the picker.

const CUSTOM = {
  start: "2026-07-01T00:00:00.000Z",
  end: "2026-07-01T06:00:00.000Z",
};

vi.mock("@/features/metrics/components/datastore-metrics-panel", async () => {
  const { RANGE_PRESETS, makeCustomRange } = await import(
    "@/features/metrics/lib/range"
  );
  return {
    DatastoreMetricsPanel: ({
      kind,
      range,
      onRangeChange,
      connectionLimit,
      readReplicas,
      replica,
      onReplicaChange,
      percentage,
      onPercentageChange,
      inMemory,
    }: {
      kind: string;
      range?: RangeSelection;
      onRangeChange?: (range: RangeSelection) => void;
      connectionLimit?: number;
      readReplicas?: { id: string; name: string }[];
      replica?: string;
      onReplicaChange?: (replica: string | undefined) => void;
      percentage?: boolean;
      onPercentageChange?: (percentage: boolean) => void;
      inMemory?: boolean;
    }) => (
      <div>
        <p data-testid="metrics-connection-limit">
          {connectionLimit ?? "none"}
        </p>
        <p data-testid="metrics-read-replicas">
          {(readReplicas ?? []).map((r) => `${r.name}=${r.id}`).join(",") ||
            "none"}
        </p>
        <p data-testid="metrics-replica">{replica ?? "postgres"}</p>
        <p data-testid="metrics-percentage">{String(percentage)}</p>
        <p data-testid="metrics-in-memory">{String(Boolean(inMemory))}</p>
        <button onClick={() => onPercentageChange?.(false)}>pick total</button>
        <button onClick={() => onReplicaChange?.("reader-a")}>
          pick reader-a
        </button>
        <p data-testid="metrics-range">
          {kind}:
          {range == null
            ? "uncontrolled"
            : "startTime" in range
              ? `custom ${range.startTime}..${range.endTime}`
              : range.id}
        </p>
        <button onClick={() => onRangeChange?.(RANGE_PRESETS[2]!)}>
          pick 4h
        </button>
        <button
          onClick={() =>
            onRangeChange?.(
              makeCustomRange(CUSTOM.start, CUSTOM.end) as RangeSelection,
            )
          }
        >
          pick custom
        </button>
      </div>
    ),
  };
});

// Only the metrics section mounts on the Postgres overview; the other deferred
// panels are Apollo reads this route test does not provide.
vi.mock("@/common/components/deferred-mount", () => ({
  DeferredMount: ({
    hashId,
    children,
  }: {
    hashId?: string;
    children: ReactNode;
  }) => (hashId === "metrics" ? <>{children}</> : null),
}));

const stub = () => null;
const mockDatabase: {
  id: string;
  name: string;
  status: string;
  plan: string;
  suspended: boolean;
  highAvailabilityEnabled: boolean;
  readReplicas?: { id?: string; name: string }[];
} = {
  id: "dpg-main",
  name: "primary-db",
  status: "available",
  plan: "basic-1gb",
  suspended: false,
  highAvailabilityEnabled: false,
  readReplicas: [],
};

vi.mock("@/features/databases/hooks/use-database", () => ({
  useDatabase: () => ({
    database: mockDatabase,
    loading: false,
    error: undefined,
    refetch: vi.fn(),
  }),
}));
// The catalog the Metrics section reads its plan's connection limit from
// (w6/138); another plan's limit beside it proves the lookup is by plan.
vi.mock("@/features/databases/hooks/use-database-instance-types", () => ({
  useDatabaseInstanceTypes: () => ({
    instanceTypes: [
      { id: "free", maxConnections: 97 },
      { id: "basic-1gb", maxConnections: 100 },
    ],
    loading: false,
    error: undefined,
  }),
}));
vi.mock("@/features/databases/hooks/use-database-lifecycle", () => ({
  useDatabaseLifecycle: () => ({ pending: null, run: vi.fn() }),
}));
vi.mock("@/features/databases/components/database-metadata-card", () => ({
  DatabaseMetadataCard: stub,
}));
vi.mock("@/features/databases/components/database-row-actions", () => ({
  DatabaseRowActions: stub,
}));
vi.mock("@/features/databases/components/database-danger-actions", () => ({
  DatabaseDangerActions: stub,
}));
vi.mock("@/features/databases/components/connection-info-panel", () => ({
  ConnectionInfoPanel: stub,
}));

const mockKeyValue: {
  id: string;
  name: string;
  status: string;
  plan: string;
  version: string;
  createdAt: null;
  externalHost: null;
  public: boolean;
  suspended: boolean;
  region: null;
  inMemory?: boolean;
} = {
  id: "red-cache",
  name: "session-cache",
  status: "available",
  plan: "free",
  version: "8",
  createdAt: null,
  externalHost: null,
  public: false,
  suspended: false,
  region: null,
  inMemory: true,
};

vi.mock("@/features/keyvalue/hooks/use-key-value", () => ({
  useKeyValue: () => ({
    keyValue: mockKeyValue,
    loading: false,
    error: undefined,
    refetch: vi.fn(),
  }),
}));
vi.mock("@/features/keyvalue/hooks/use-key-value-lifecycle", () => ({
  useKeyValueLifecycle: () => ({ pending: null, run: vi.fn() }),
}));
vi.mock("@/features/keyvalue/hooks/use-delete-key-value", () => ({
  useDeleteKeyValue: () => ({ remove: vi.fn(), deleting: null }),
}));
vi.mock("@/features/keyvalue/hooks/use-key-value-instance-types", () => ({
  useKeyValueInstanceTypes: () => ({
    instanceTypes: [],
    loading: false,
    error: undefined,
  }),
}));

vi.mock("@/features/services/hooks/use-server", () => ({
  useServer: () => ({
    service: { id: "srv-disk", type: "web_service", plan: "starter" },
    loading: false,
    error: undefined,
    refetch: vi.fn(),
  }),
}));
vi.mock("@/features/services/hooks/use-disks", () => ({
  useDisk: () => ({
    disk: {
      id: "dsk-1",
      name: "data",
      mountPath: "/var/data",
      sizeGB: 10,
      serviceId: "srv-disk",
    },
    loading: false,
    error: undefined,
    refetch: vi.fn(),
  }),
  useDiskSnapshots: () => ({
    snapshots: [],
    loading: false,
    error: undefined,
    refetch: vi.fn(),
  }),
  useDiskSnapshotWarning: () => null,
  useDiskSnapshotHealth: () => ({
    warning: null,
    restore: null,
    refetch: vi.fn(),
  }),
  useDiskMutations: () => ({
    addDisk: vi.fn(),
    growDisk: vi.fn(),
    deleteDisk: vi.fn(),
    restoreSnapshot: vi.fn(),
    addError: null,
    clearAddError: vi.fn(),
    busy: false,
  }),
}));

vi.mock("@/features/projects/hooks/use-projects", () => ({
  useProjects: () => ({ projects: [], loading: false, error: undefined }),
}));
vi.mock("@/features/environments/hooks/use-environments", () => ({
  useEnvironments: () => ({
    environments: [],
    loading: false,
    error: undefined,
  }),
}));

const MOUNTS = [
  {
    // A Key Value instance's Metrics is its own page (w3/m649).
    name: "Key Value Metrics page",
    route: KeyValueMetricsRoute,
    path: "/keyvalue/$keyValueId/metrics",
    base: "/keyvalue/red-cache/metrics?",
    kind: "keyvalue",
    defaultRange: "12h",
    keeps: {},
  },
  {
    // A Postgres database's Metrics is its own page (w3/m641).
    name: "Postgres Metrics page",
    route: DatabaseMetricsRoute,
    path: "/databases/$databaseId/metrics",
    base: "/databases/dpg-main/metrics?",
    kind: "database",
    defaultRange: "12h",
    keeps: {},
  },
  {
    // Render's Disk tab Recent Metrics card defaults to 48 hours (2d, w35/m827).
    name: "service Disk tab",
    route: DiskRoute,
    path: "/services/$serviceId/disk",
    base: "/services/srv-disk/disk?",
    kind: "service",
    defaultRange: "2d",
    keeps: {},
  },
] as const;

type Mount = (typeof MOUNTS)[number];

async function renderAt(mount: Mount, href: string) {
  if (mount.kind === "database") {
    return renderDatabasePages({ "/metrics": DatabaseMetricsRoute }, href);
  }
  if (mount.kind === "keyvalue") {
    return renderKeyValuePages({ "/metrics": KeyValueMetricsRoute }, href);
  }
  const root = createRootRoute();
  const page = createRoute({
    getParentRoute: () => root,
    path: mount.path,
    validateSearch: mount.route.options.validateSearch,
    component: mount.route.options.component,
  });
  const router = createRouter({
    routeTree: root.addChildren([page]),
    history: createMemoryHistory({ initialEntries: [href] }),
    context: { client: {} as never, session: null },
  });
  await router.load();
  render(<RouterProvider router={router} />);
  return router;
}

const shownRange = () => screen.findByTestId("metrics-range");
const join = (mount: Mount, query: string) =>
  mount.base.endsWith("?") ? `${mount.base}${query}` : `${mount.base}&${query}`;

beforeEach(() => {
  cleanup();
});

describe.each(MOUNTS)("$name range URL state (w4/703)", (mount) => {
  it("opens on Render's default window when the URL names no range", async () => {
    await renderAt(mount, mount.base);
    expect(await shownRange()).toHaveTextContent(
      `${mount.kind}:${mount.defaultRange}`,
    );
  });

  it("opens a copied ?range=4h link on that preset without rewriting the URL", async () => {
    const router = await renderAt(mount, join(mount, "range=4h"));
    expect(await shownRange()).toHaveTextContent(`${mount.kind}:4h`);
    expect(router.history.length).toBe(1);
  });

  it("writes a pick to the URL, keeps it across a reload, and clears custom bounds on a preset", async () => {
    const user = userEvent.setup({ pointerEventsCheck: 0 });
    const router = await renderAt(mount, mount.base);

    await user.click(
      await screen.findByRole("button", { name: "pick custom" }),
    );
    await waitFor(() =>
      expect(router.state.location.search).toEqual({
        ...mount.keeps,
        range: "custom",
        rangeStart: CUSTOM.start,
        rangeEnd: CUSTOM.end,
      }),
    );
    expect(await shownRange()).toHaveTextContent(
      `${mount.kind}:custom ${CUSTOM.start}..${CUSTOM.end}`,
    );

    // Reload: a fresh router at the written URL restores the custom window.
    const customHref = router.state.location.href;
    cleanup();
    const reloaded = await renderAt(mount, customHref);
    expect(await shownRange()).toHaveTextContent(
      `${mount.kind}:custom ${CUSTOM.start}..${CUSTOM.end}`,
    );

    // A preset pick replaces the custom bounds instead of leaving them stale.
    await user.click(screen.getByRole("button", { name: "pick 4h" }));
    await waitFor(() =>
      expect(reloaded.state.location.search).toEqual({
        ...mount.keeps,
        range: "4h",
      }),
    );
    expect(await shownRange()).toHaveTextContent(`${mount.kind}:4h`);

    const presetHref = reloaded.state.location.href;
    cleanup();
    await renderAt(mount, presetHref);
    expect(await shownRange()).toHaveTextContent(`${mount.kind}:4h`);
  });
});

// w6/138: Render's Postgres Active Connections chart reads the database's plan
// limit beside its title, as the Key Value one does (w6/m459).
it("hands the Postgres metrics panel its plan's connection limit", async () => {
  await renderAt(MOUNTS[1], MOUNTS[1].base);
  expect(
    await screen.findByTestId("metrics-connection-limit"),
  ).toHaveTextContent(/^100$/);
});

// w6/m871: the Postgres Metrics page hands the panel each read replica by
// its id and name, so it charts their lag and reads one replica's metrics.
it("forwards the read replicas to the Postgres metrics panel", async () => {
  mockDatabase.readReplicas = [];
  await renderAt(MOUNTS[1], MOUNTS[1].base);
  expect(await screen.findByTestId("metrics-read-replicas")).toHaveTextContent(
    "none",
  );

  cleanup();
  mockDatabase.readReplicas = [
    { id: "dpg-main-ro-reader-a", name: "reader-a" },
  ];
  await renderAt(MOUNTS[1], MOUNTS[1].base);
  expect(await screen.findByTestId("metrics-read-replicas")).toHaveTextContent(
    "reader-a=dpg-main-ro-reader-a",
  );
  mockDatabase.readReplicas = [];
});

// w6/m871: the unit (`u`, service Metrics' key) and the read replica shown
// (`replica`) live in the URL beside the range, so a reload and a copied link
// keep them, and each write keeps the others.
it.each([MOUNTS[0], MOUNTS[1]])(
  "$name keeps Percentage/Total and the replica in the URL",
  async (mount) => {
    const user = userEvent.setup({ pointerEventsCheck: 0 });
    const router = await renderAt(mount, join(mount, "range=4h"));
    expect(await screen.findByTestId("metrics-percentage")).toHaveTextContent(
      "true",
    );

    await user.click(screen.getByRole("button", { name: "pick total" }));
    await waitFor(() =>
      expect(router.state.location.search).toEqual({
        range: "4h",
        u: "total",
      }),
    );
    expect(screen.getByTestId("metrics-percentage")).toHaveTextContent("false");
    if (mount.kind === "database") {
      await user.click(screen.getByRole("button", { name: "pick reader-a" }));
      await waitFor(() =>
        expect(router.state.location.search).toEqual({
          range: "4h",
          u: "total",
          replica: "reader-a",
        }),
      );
    }

    const href = router.state.location.href;
    cleanup();
    await renderAt(mount, href);
    expect(await screen.findByTestId("metrics-percentage")).toHaveTextContent(
      "false",
    );
    expect(screen.getByTestId("metrics-range")).toHaveTextContent(
      `${mount.kind}:4h`,
    );
    if (mount.kind === "database") {
      expect(screen.getByTestId("metrics-replica")).toHaveTextContent(
        "reader-a",
      );
    }
  },
);

// w5/m855: the Key Value Metrics page forwards inMemory so an in-memory Free
// store skips disk reads and renders Render's upgrade footer to /plan.
it("forwards inMemory to the Key Value metrics panel", async () => {
  mockKeyValue.inMemory = true;
  await renderAt(MOUNTS[0], MOUNTS[0].base);
  expect(await screen.findByTestId("metrics-in-memory")).toHaveTextContent(
    "true",
  );

  cleanup();
  mockKeyValue.inMemory = false;
  await renderAt(MOUNTS[0], MOUNTS[0].base);
  expect(await screen.findByTestId("metrics-in-memory")).toHaveTextContent(
    "false",
  );
  mockKeyValue.inMemory = true;
});
