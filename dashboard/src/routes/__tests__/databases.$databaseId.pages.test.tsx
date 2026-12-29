import { beforeEach, describe, expect, it, vi } from "vitest";
import type { ReactNode } from "react";
import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { Route as IndexRoute } from "../databases.$databaseId.index";
import { Route as InfoRoute } from "../databases.$databaseId.info";
import { Route as LogsRoute } from "../databases.$databaseId.logs";
import { Route as MetricsRoute } from "../databases.$databaseId.metrics";
import { Route as PlanRoute } from "../databases.$databaseId.plan";
import { Route as AppsRoute } from "../databases.$databaseId.apps";
import { Route as RecoveryRoute } from "../databases.$databaseId.recovery";
import { Route as VersionUpgradeRoute } from "../databases.$databaseId.version-upgrade";
import {
  datastoreDetailHeaderGeometry as headerGeometry,
  renderDatabasePages,
  renderDatastorePendingFrame,
} from "@/test/datastore-pages";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { mockCapabilities } from "@/test/mocks/capabilities";

// w3/m641: a Postgres database's one long Overview, its section rail and its
// Overview/Logs tab bar became Render's pages, each at its own URL under one
// layout. Each page opens with its heading and holds exactly the cards its
// Render counterpart holds (docs/render-artifacts/postgres-dashboard.md §
// Page map), and no other page's. The real layout and page routes run; the
// data hooks are stubbed and every card stands in as a named marker.

const { card, storage, catalog, db, streams, seen } = vi.hoisted(() => ({
  card: (name: string) => () => <div data-card={name} />,
  // The resource the Logs, Metrics and Apps pages read (w6/m1158, w6/m1160).
  seen: { resource: "" as string | undefined },
  // What the workspace's plan allows a log stream override (w6/m1099):
  // nothing on Hobby, the default.
  streams: { eligibility: { canDrop: false, canRedirect: false } },
  // Whether an IP rule admits external traffic (w3/m675), its plan (w3/133),
  // whether the cached database is absent (cold pending frame), and its
  // status, reason and newer major (w6/203).
  db: {
    public: false,
    plan: "basic-1gb",
    missing: false,
    status: "available",
    statusReasonCode: null as string | null,
    versionUpgradeAvailable: null as string | null,
    readReplicas: [] as { id: string; name: string }[],
  },
  // The almost-full warning's usage read and the plan catalog (w3/m656).
  storage: {
    current: null as {
      storageUsedPercent: number | null;
      storageTotal: string | null;
    } | null,
  },
  catalog: {
    error: undefined as Error | undefined,
    current: [] as {
      id: string;
      name?: string;
      storageGB: number;
      maxStorageGB: number;
    }[],
  },
}));

// The Log Stream sections read the workspace's plan; a Hobby workspace (no
// section) is the default, as in the service Settings tests. Each section
// stands in as a marker naming the resource it edits.
vi.mock("@/features/observability/hooks/use-log-streams", () => ({
  useLogStreams: () => ({
    defaultStream: { endpoint: "", preview: "send", hasToken: false },
    overrides: [],
    eligibility: streams.eligibility,
    loading: false,
    error: undefined,
  }),
}));
vi.mock("@/features/observability/components/log-stream-section", () => ({
  LogStreamSection: ({ resourceId }: { resourceId: string }) => (
    <div data-card={`log-stream:${resourceId}`} />
  ),
}));

vi.mock("@/common/components/dashboard-layout", () => ({
  DashboardLayout: ({ children }: { children: ReactNode }) => (
    <main>{children}</main>
  ),
}));
vi.mock("@/features/workspaces/hooks/use-adopt-resource-workspace", () => ({
  useAdoptResourceWorkspace: () => false,
}));
vi.mock("@/common/components/deferred-mount", () => ({
  DeferredMount: ({ children }: { children: ReactNode }) => <>{children}</>,
}));
vi.mock("@/features/databases/hooks/use-database", () => ({
  useDatabase: (id: string) => ({
    database: db.missing
      ? null
      : {
          id,
          // A read replica's id names its Postgres (w6/m1158).
          primaryPostgresId: id.includes("-ro-") ? id.split("-ro-")[0] : null,
          name: id.includes("-ro-") ? id.split("-ro-")[1] : "orders-db",
          ownerId: "tea-1",
          status: db.status,
          statusReasonCode: db.statusReasonCode,
          versionUpgradeAvailable: db.versionUpgradeAvailable,
          plan: db.plan,
          version: "16",
          diskSizeGB: 10,
          createdAt: null,
          public: db.public,
          suspended: "not_suspended",
          highAvailabilityEnabled: false,
          readReplicas: db.readReplicas,
          databaseName: "orders",
          backupsEnabled: true,
        },
    loading: db.missing,
    error: undefined,
    refetch: vi.fn(),
  }),
}));
vi.mock("@/features/databases/hooks/use-database-lifecycle", () => ({
  useDatabaseLifecycle: () => ({ pending: null, run: vi.fn() }),
}));
vi.mock("@/features/databases/hooks/use-database-instance-types", () => ({
  useDatabaseInstanceTypes: () => ({
    instanceTypes: catalog.current,
    error: catalog.error,
  }),
}));
vi.mock("@/features/databases/hooks/use-database-storage", () => ({
  useDatabaseStorage: () => storage.current,
}));
// The header's Connect reads with the Info card's own fetch (w3/m675).
// One client for the whole file, as the provider's is.
const apolloClient = vi.hoisted(() => ({}));
vi.mock("@apollo/client/react", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@apollo/client/react")>()),
  useApolloClient: () => apolloClient,
  // A read replica's Delete Replica writes its Postgres's replica set.
  useMutation: () => [vi.fn(), { loading: false }],
}));
vi.mock("@/features/databases/hooks/use-connection-info", () => ({
  fetchConnectionInfo: async () => ({
    internalConnectionString:
      "postgresql://orders_user:pw@dpg-main-rw.ns.svc:5432/orders",
    externalConnectionString:
      "postgresql://orders_user:pw@dpg-main.db.bex.co:5432/orders",
  }),
}));
vi.mock("@/features/databases/components/database-metadata-card", () => ({
  DatabaseMetadataCard: card("details"),
}));
vi.mock("@/features/databases/components/connection-info-panel", () => ({
  ConnectionInfoPanel: card("connections"),
}));
vi.mock("@/features/databases/components/database-credentials-card", () => ({
  DatabaseCredentialsCard: card("credential-rotation"),
}));
vi.mock("@/features/databases/components/database-networking-card", () => ({
  DatabaseNetworkingCard: card("networking"),
}));
// The console's marker carries the reason it holds SQL (w6/203), and Insights'
// the reason it reads nothing (w42-routine/005).
vi.mock("@/features/databases/components/sql-console", () => ({
  SQLConsole: ({ blocked }: { blocked?: string | null }) => (
    <div data-card="sql-console" data-blocked={blocked ?? undefined} />
  ),
}));
vi.mock("@/features/databases/components/database-danger-actions", () => ({
  DatabaseDangerActions: card("danger-zone"),
}));
vi.mock("@/features/logs/components/datastore-log-viewer", () => ({
  DatastoreLogViewer: ({ resource }: { resource: string }) => {
    seen.resource = resource;
    return <div data-card="logs" />;
  },
}));
vi.mock("@/features/metrics/components/datastore-metrics-panel", () => ({
  DatastoreMetricsPanel: ({ resource }: { resource: string }) => {
    seen.resource = resource;
    return <div data-card="metrics" />;
  },
}));
vi.mock("@/features/databases/components/insights-panel", () => ({
  InsightsPanel: ({ blocked }: { blocked?: string | null }) => (
    <div data-card="insights" data-blocked={blocked ?? undefined} />
  ),
}));
vi.mock("@/features/databases/components/database-plan-section", () => ({
  DatabasePlanSection: card("plan"),
}));
vi.mock("@/features/databases/components/ha-panel", () => ({
  HAPanel: card("high-availability"),
}));
vi.mock("@/features/databases/components/admin-apps-panel", () => ({
  AdminAppsPanel: ({ databaseId }: { databaseId: string }) => {
    seen.resource = databaseId;
    return <div data-card="apps" />;
  },
}));
vi.mock("@/features/databases/components/database-version-upgrade", () => ({
  DatabaseVersionUpgrade: card("version-upgrade"),
}));
// Recovery's marker carries the status its Create export waits for
// (w3-routine/307).
vi.mock("@/features/databases/components/recovery-panel", () => ({
  RecoveryPanel: ({ status }: { status: string }) => (
    <div data-card="recovery" data-status={status} />
  ),
}));

const ROUTES = {
  "/": IndexRoute,
  "/info": InfoRoute,
  "/logs": LogsRoute,
  "/metrics": MetricsRoute,
  "/plan": PlanRoute,
  "/apps": AppsRoute,
  "/recovery": RecoveryRoute,
  "/version-upgrade": VersionUpgradeRoute,
};

const INFO = [
  "details",
  "connections",
  "credential-rotation",
  "networking",
  "sql-console",
  "danger-zone",
];

/** A read replica's override id (ADR129 D8c). */
const REPLICA = "dpg-main-ro-reports";

const cards = () =>
  [...document.querySelectorAll<HTMLElement>("[data-card]")].map(
    (element) => element.dataset.card,
  );

beforeEach(() => {
  document.body.innerHTML = "";
  storage.current = null;
  catalog.current = [];
  catalog.error = undefined;
  db.public = false;
  db.plan = "basic-1gb";
  db.missing = false;
  db.status = "available";
  db.statusReasonCode = null;
  db.versionUpgradeAvailable = null;
  db.readReplicas = [];
  streams.eligibility = { canDrop: false, canRedirect: false };
  seen.resource = undefined;
});

describe("a Postgres database's pages (w3/m641)", () => {
  it.each([
    ["/databases/dpg-main", "Info", 2, INFO],
    ["/databases/dpg-main/info", "Info", 2, INFO],
    ["/databases/dpg-main/logs", "Logs", 1, ["logs"]],
    ["/databases/dpg-main/metrics", "Metrics", 1, ["metrics", "insights"]],
    ["/databases/dpg-main/plan", "Plan", 2, ["plan", "high-availability"]],
    ["/databases/dpg-main/apps", "Apps", 2, ["apps"]],
    ["/databases/dpg-main/recovery", "Recovery", 2, ["recovery"]],
  ])(
    "%s opens %s with only its cards",
    async (href, heading, level, expected) => {
      await renderDatabasePages(ROUTES, href);

      expect(
        await screen.findByRole("heading", { level, name: heading }),
      ).toBeVisible();
      if (level === 2) {
        expect(
          screen.getByRole("heading", { level: 1, name: "orders-db" }),
        ).toBeVisible();
      }
      await waitFor(() => expect(cards()).toEqual(expected));
      // The old tab bar and section rail are gone.
      expect(screen.queryByRole("button", { name: "Overview" })).toBeNull();
      expect(screen.queryByRole("navigation")).toBeNull();
    },
  );

  // A full load of an old Overview anchor: the router keeps the server's
  // match on hydration, so Info itself sends a moved card's anchor on.
  it("sends a moved card's anchor on from Info, the hash kept", async () => {
    const router = await renderDatabasePages(
      { "/info": InfoRoute, "/recovery": RecoveryRoute },
      "/databases/dpg-main/info#recovery",
    );

    await waitFor(() =>
      expect(router.state.location.pathname).toBe(
        "/databases/dpg-main/recovery",
      ),
    );
    expect(router.state.location.hash).toBe("recovery");
    await waitFor(() => expect(cards()).toEqual(["recovery"]));
  });

  it("keeps an anchor of a card still on Info", async () => {
    const router = await renderDatabasePages(
      { "/info": InfoRoute },
      "/databases/dpg-main/info#sql-console",
    );

    await waitFor(() => expect(cards()).toEqual(INFO));
    expect(router.state.location.pathname).toBe("/databases/dpg-main/info");
    expect(document.getElementById("sql-console")).not.toBeNull();
  });

  // w3/133, w3/147, w6/m1096: Render's Postgres Connect note links Info's
  // `#networking`, Render ids each Info card after its title (`#general`,
  // `#connections`, `#credentials` while the credentials card is titled
  // Credentials), its `urls` chunk links `/d/<id>#delete-database`
  // (`#danger-zone`), and the Access control card's old `#access-control`
  // lands on its first successor, Credential Rotation.
  it.each([
    ["/info", "general", "metadata"],
    ["/info", "connections", "connection"],
    ["/info", "credential-rotation", "credential-rotation"],
    ["/info", "credentials", "credential-rotation"],
    ["/info", "access-control", "credential-rotation"],
    ["", "access-control", "credential-rotation"],
    ["/info", "networking", "networking"],
    ["", "delete-database", "danger-zone"],
    ["/info", "delete-database", "danger-zone"],
    // The Observability page's Overrides rows (w6/m1099).
    ["/info", "service-log-stream", "service-log-stream"],
  ])("scrolls %s#%s to #%s", async (subpath, anchor, cardId) => {
    // A Scale workspace, whose Info carries the Log Stream sections.
    streams.eligibility = { canDrop: true, canRedirect: true };
    db.readReplicas = [{ id: REPLICA, name: "reports" }];
    const scrolled: string[] = [];
    const spy = vi
      .spyOn(Element.prototype, "scrollIntoView")
      .mockImplementation(function (this: Element) {
        scrolled.push(this.id);
      });
    try {
      const router = await renderDatabasePages(
        { "/": IndexRoute, "/info": InfoRoute },
        `/databases/dpg-main${subpath}#${anchor}`,
      );
      await waitFor(() => expect(scrolled.at(-1)).toBe(cardId));
      expect(new Set(scrolled)).toEqual(new Set([cardId]));
      expect(router.state.location.pathname).toBe(
        `/databases/dpg-main${subpath}`,
      );
      expect(router.state.location.hash).toBe(anchor);
    } finally {
      spy.mockRestore();
    }
  });
});

// w6/m1099: Render's database page draws its Log Stream section after the
// Networking card for every role, when the workspace's plan allows an
// override. bex's Info carries the Postgres's after its Networking card
// (w6/m1096) and before the SQL console it adds. A read replica's is on the
// replica's own Info (w6/m1158), never on its Postgres's.
describe("a Postgres database's Log Stream sections (w6/m1099)", () => {
  const WITH_SECTIONS = [
    "details",
    "connections",
    "credential-rotation",
    "networking",
    "log-stream:dpg-main",
    "sql-console",
    "danger-zone",
  ];

  beforeEach(() => {
    db.readReplicas = [{ id: REPLICA, name: "reports" }];
  });

  it.each([
    ["Scale", { canDrop: true, canRedirect: true }, WITH_SECTIONS],
    ["Pro", { canDrop: true, canRedirect: false }, WITH_SECTIONS],
    ["Hobby", { canDrop: false, canRedirect: false }, INFO],
  ])(
    "on %s, Info holds the sections its plan allows",
    async (_plan, eligibility, expected) => {
      streams.eligibility = eligibility;
      await renderDatabasePages(
        { "/info": InfoRoute },
        "/databases/dpg-main/info",
      );

      await waitFor(() => expect(cards()).toEqual(expected));
    },
  );
});

// w6/m1158: a read replica's id opens its own pages, as Render's
// `/d/<replica id>` does (docs/render-artifacts/postgres-dashboard.md § Read
// replica pages): Info with General, the Postgres Instance card, Connections,
// its own Log Stream section and Delete and Restart Replica; Logs and Metrics
// reading the replica; and Render's one line on Plan and Recovery.
describe("a read replica's pages (w6/m1158)", () => {
  const sections = () =>
    [...document.querySelectorAll<HTMLElement>("section[id], [data-card]")].map(
      (element) => element.dataset.card ?? element.id,
    );

  it.each([`/databases/${REPLICA}`, `/databases/${REPLICA}/info`])(
    "%s opens the replica's Info, in Render's order",
    async (href) => {
      streams.eligibility = { canDrop: true, canRedirect: true };
      await renderDatabasePages(ROUTES, href);

      expect(
        await screen.findByRole("heading", { level: 2, name: "Info" }),
      ).toBeVisible();
      await waitFor(() =>
        expect(sections()).toEqual([
          "metadata",
          "details",
          "postgres-instance",
          "connection",
          "connections",
          "service-log-stream",
          `log-stream:${REPLICA}`,
          "danger-zone",
        ]),
      );
      // The compute plan card and the delete card, as Render draws them.
      expect(screen.getByText("Postgres Instance")).toBeVisible();
      expect(
        screen.getByText(
          /Replicas track their primary database's compute plan/,
        ),
      ).toBeVisible();
      expect(
        screen.getByRole("button", { name: "Delete Replica" }),
      ).toBeVisible();
      expect(
        screen.getByRole("button", { name: "Restart Replica" }),
      ).toBeVisible();
      expect(screen.queryByRole("button", { name: /Suspend/ })).toBeNull();
    },
  );

  it("shows Render's line on Plan, linking the primary's Plan", async () => {
    await renderDatabasePages(ROUTES, `/databases/${REPLICA}/plan`);

    expect(
      await screen.findByText(/Replicas track their primary database's plan\./),
    ).toBeVisible();
    expect(
      screen.getByRole("link", { name: "upgrade the primary's plan" }),
    ).toHaveAttribute("href", "/databases/dpg-main/plan");
    expect(cards()).toEqual([]);
  });

  it("shows Render's line on Recovery, and no backups", async () => {
    await renderDatabasePages(ROUTES, `/databases/${REPLICA}/recovery`);

    expect(
      await screen.findByText("Backups are only taken for primary databases."),
    ).toBeVisible();
    expect(cards()).toEqual([]);
  });

  // w6/m1160: Render's route draws the Apps page for a replica, for its own
  // id, though its sidebar has no Apps entry.
  it("draws the Apps page for the replica's own id", async () => {
    const router = await renderDatabasePages(
      ROUTES,
      `/databases/${REPLICA}/apps`,
    );

    expect(
      await screen.findByRole("heading", { level: 2, name: "Apps" }),
    ).toBeVisible();
    await waitFor(() => expect(cards()).toEqual(["apps"]));
    expect(seen.resource).toBe(REPLICA);
    expect(router.state.location.pathname).toBe(`/databases/${REPLICA}/apps`);
  });

  // w6/m1160: Render's VersionUpgrade draws nothing for a replica (its gate
  // is a paid primary), so the URL keeps the layout with nothing under the
  // header: no versions, no steps, and no read or write of its own.
  it("draws Render's empty version-upgrade page for the replica", async () => {
    const router = await renderDatabasePages(
      ROUTES,
      `/databases/${REPLICA}/version-upgrade`,
    );

    expect(
      await screen.findByRole("heading", { level: 1, name: "reports" }),
    ).toBeVisible();
    await waitFor(() =>
      expect(router.state.location.pathname).toBe(
        `/databases/${REPLICA}/version-upgrade`,
      ),
    );
    expect(cards()).toEqual([]);
    expect(screen.queryByRole("heading", { level: 2 })).toBeNull();
    expect(screen.queryByRole("button", { name: /Upgrade/ })).toBeNull();
  });

  it("still draws the Postgres's own version-upgrade page", async () => {
    await renderDatabasePages(ROUTES, "/databases/dpg-main/version-upgrade");

    await waitFor(() => expect(cards()).toEqual(["version-upgrade"]));
  });

  it.each([
    ["logs", "logs"],
    ["metrics", "metrics"],
  ])("reads the replica on its %s", async (page, marker) => {
    await renderDatabasePages(ROUTES, `/databases/${REPLICA}/${page}`);

    await waitFor(() => expect(cards()).toContain(marker));
    expect(seen.resource).toBe(REPLICA);
  });

  // The Observability page's Overrides row linked the replica's section on
  // its Postgres's Info until w6/m1158; the old link lands on the replica's.
  it("sends the old anchor on its Postgres's Info to the replica's Info", async () => {
    streams.eligibility = { canDrop: true, canRedirect: true };
    db.readReplicas = [{ id: REPLICA, name: "reports" }];
    const router = await renderDatabasePages(
      { "/info": InfoRoute },
      `/databases/dpg-main/info#service-log-stream-${REPLICA}`,
    );

    await waitFor(() =>
      expect(router.state.location.pathname).toBe(`/databases/${REPLICA}/info`),
    );
    expect(router.state.location.hash).toBe("service-log-stream");
    await waitFor(() => expect(cards()).toContain(`log-stream:${REPLICA}`));
  });
});

// w3/m656: Render's almost-full warning leads Info and Plan, above Info's
// title, and Recovery under its title; no other page draws it.
describe("a Postgres database's almost-full warning (w3/m656)", () => {
  const GIB = 1024 ** 3;
  const ALMOST_FULL = {
    storageUsedPercent: 90,
    storageTotal: String(10 * GIB),
  };
  const WARNING = /^Your database is almost full\./;

  const alert = () => screen.queryByRole("alert");
  const precedes = (first: Element, second: Element) =>
    Boolean(
      first.compareDocumentPosition(second) & Node.DOCUMENT_POSITION_FOLLOWING,
    );

  it.each([
    ["/databases/dpg-main", "Info"],
    ["/databases/dpg-main/info", "Info"],
    ["/databases/dpg-main/plan", "Plan"],
  ])("leads %s, above its heading", async (href, heading) => {
    storage.current = ALMOST_FULL;
    await renderDatabasePages(ROUTES, href);

    const title = await screen.findByRole("heading", {
      level: 2,
      name: heading,
    });
    const warning = await screen.findByRole("alert");
    expect(warning).toHaveTextContent(WARNING);
    expect(precedes(warning, title)).toBe(true);
  });

  it("leads Recovery's card, under its heading", async () => {
    storage.current = ALMOST_FULL;
    await renderDatabasePages(ROUTES, "/databases/dpg-main/recovery");

    const title = await screen.findByRole("heading", {
      level: 2,
      name: "Recovery",
    });
    const warning = await screen.findByRole("alert");
    await waitFor(() => expect(cards()).toEqual(["recovery"]));
    const recovery = document.querySelector("[data-card=recovery]")!;
    expect(precedes(title, warning) && precedes(warning, recovery)).toBe(true);
  });

  it.each([
    ["logs", 1],
    ["metrics", 1],
    ["apps", 2],
  ] as const)("is not on %s", async (page, level) => {
    storage.current = ALMOST_FULL;
    await renderDatabasePages(ROUTES, `/databases/dpg-main/${page}`);

    await screen.findByRole("heading", { level });
    await waitFor(() => expect(cards().length).toBeGreaterThan(0));
    expect(alert()).toBeNull();
  });

  it.each([
    [
      "below Render's line",
      { storageUsedPercent: 80, storageTotal: String(10 * GIB) },
    ],
    [
      "with 5 GiB or more left",
      { storageUsedPercent: 95, storageTotal: String(200 * GIB) },
    ],
    [
      "without a usage read",
      { storageUsedPercent: null, storageTotal: String(10 * GIB) },
    ],
    ["before the read answers", null],
  ])("does not show %s", async (_name, usage) => {
    storage.current = usage;
    await renderDatabasePages(ROUTES, "/databases/dpg-main/info");

    await waitFor(() => expect(cards()).toEqual(INFO));
    expect(alert()).toBeNull();
  });

  it("links the Plan page's storage control, Render's /plan#storage", async () => {
    storage.current = ALMOST_FULL;
    catalog.current = [{ id: "basic-1gb", storageGB: 5, maxStorageGB: 16384 }];
    await renderDatabasePages(ROUTES, "/databases/dpg-main/info");

    const link = await screen.findByRole("link", {
      name: "increase its storage",
    });
    expect(link).toHaveAttribute("href", "/databases/dpg-main/plan#storage");
    expect(screen.getByRole("alert")).toHaveTextContent(
      "Your database is almost full. This may lead to errors reading from or writing to your database and can prevent automated backups. Consider clearing some space in your database or increase its storage.",
    );
  });

  it("links a fixed plan's picker instead", async () => {
    storage.current = ALMOST_FULL;
    catalog.current = [{ id: "basic-1gb", storageGB: 1, maxStorageGB: 1 }];
    await renderDatabasePages(ROUTES, "/databases/dpg-main/plan");

    const link = await screen.findByRole("link", {
      name: "upgrade to a compute plan with more storage",
    });
    expect(link).toHaveAttribute("href", "/databases/dpg-main/plan");
  });

  it("asks support once the storage is at its plan's maximum", async () => {
    storage.current = ALMOST_FULL;
    catalog.current = [{ id: "basic-1gb", storageGB: 5, maxStorageGB: 10 }];
    await renderDatabasePages(ROUTES, "/databases/dpg-main/info");

    expect(await screen.findByRole("alert")).toHaveTextContent(
      /or contact support to create a custom compute plan\.$/,
    );
    expect(screen.queryByRole("link", { name: /storage|plan/ })).toBeNull();
    // The words "contact support" are the link (w2/m1124).
    expect(
      within(screen.getByRole("alert")).getByRole("link", {
        name: "contact support",
      }),
    ).toHaveAttribute("href", "mailto:support@bex.co");
  });
});

// w6/203: a failed point-in-time recovery's Info page. bex's notice leads it
// with the reason and Delete Database, and the SQL console, which Render has
// no counterpart for, holds SQL with the same way out. Everything else stays
// as Render draws it for a RECOVERY_FAILED database (its dashboard bundle,
// 2026-12-01): every card, Restart and Suspend beside Delete in the danger
// zone, and the newer major's banner on a paid primary. Only Render's
// version-upgrade page refuses to start, as bex's does short of available.
describe("a failed recovery's Info page (w6/203)", () => {
  beforeEach(() => {
    db.status = "recovery_failed";
    db.statusReasonCode = "RecoveryFailed";
    db.versionUpgradeAvailable = "18";
  });

  it("leads with the notice and holds the SQL console, keeping Render's cards", async () => {
    await renderDatabasePages(ROUTES, "/databases/dpg-main/info");

    const notice = await screen.findByRole("alert");
    expect(notice).toHaveTextContent("Recovery failed");
    expect(
      within(notice).getByRole("link", { name: "Delete Database" }),
    ).toHaveAttribute("href", "#danger-zone");
    await waitFor(() => expect(cards()).toEqual(INFO));
    expect(
      document.querySelector<HTMLElement>("[data-card=sql-console]")!.dataset
        .blocked,
    ).toBe("recoveryFailed");
    expect(screen.getByText("PostgreSQL 18 is available.")).toBeVisible();
  });

  it.each([
    ["config_restart", "restarting"],
    ["available", undefined],
  ])(
    "tells Insights why a %s database answers nothing",
    async (status, why) => {
      db.status = status;
      db.statusReasonCode = null;
      await renderDatabasePages(ROUTES, "/databases/dpg-main/metrics");

      await waitFor(() => expect(cards()).toEqual(["metrics", "insights"]));
      expect(
        document.querySelector<HTMLElement>("[data-card=insights]")!.dataset
          .blocked,
      ).toBe(why);
    },
  );

  it.each([
    ["suspended", "suspended"],
    ["config_restart", "restarting"],
    ["available", "available"],
  ])(
    "tells Recovery that a database reading %s is %s (w3-routine/307)",
    async (status, key) => {
      db.status = status;
      db.statusReasonCode = null;
      await renderDatabasePages(ROUTES, "/databases/dpg-main/recovery");

      await waitFor(() => expect(cards()).toEqual(["recovery"]));
      expect(
        document.querySelector<HTMLElement>("[data-card=recovery]")!.dataset
          .status,
      ).toBe(key);
    },
  );

  it("lets an available database's console run", async () => {
    db.status = "available";
    db.statusReasonCode = null;
    await renderDatabasePages(ROUTES, "/databases/dpg-main/info");

    await waitFor(() => expect(cards()).toEqual(INFO));
    expect(screen.queryByRole("alert")).toBeNull();
    expect(
      document.querySelector<HTMLElement>("[data-card=sql-console]")!.dataset
        .blocked,
    ).toBeUndefined();
  });
});

// w3/m675 + w3/133: every header-bearing page carries Render's header: the
// POSTGRESQL eyebrow, the name and plan badge opening Plan (plus "Upgrade
// your instance" on Free), View docs and Connect, the Service ID row with a
// copy button, no status badge, and no overflow menu
// (docs/render-artifacts/postgres-dashboard.md § Header). Logs and Metrics
// have none (w3/117, below).
describe("a Postgres database's header (w3/m675, w3/133)", () => {
  const PAGES = ["", "/info", "/plan", "/apps", "/recovery"];

  it.each(PAGES)(
    "/databases/dpg-main%s carries Render's header",
    async (page) => {
      catalog.current = [
        {
          id: "basic-1gb",
          name: "Basic-1gb",
          storageGB: 5,
          maxStorageGB: 16384,
        },
      ];
      await renderDatabasePages(ROUTES, `/databases/dpg-main${page}`);

      const heading = await screen.findByRole("heading", {
        level: 1,
        name: "orders-db",
      });
      const header = heading.closest<HTMLElement>(".border-b")!;
      // Eyebrow, Service ID row and copy button.
      expect(within(header).getByText("PostgreSQL")).toBeVisible();
      expect(within(header).getByText("Service ID:")).toBeVisible();
      expect(within(header).getByText("dpg-main")).toBeVisible();
      expect(
        within(header).getByRole("button", { name: "Copy service ID" }),
      ).toBeEnabled();
      // Paid plan: badge links Plan, no "Upgrade your instance", no status badge.
      expect(
        within(header).getByRole("link", { name: "Basic-1gb" }),
      ).toHaveAttribute("href", "/databases/dpg-main/plan");
      expect(
        within(header).queryByRole("link", { name: "Upgrade your instance" }),
      ).toBeNull();
      expect(within(header).queryByText("Available")).toBeNull();
      const docs = within(header).getByRole("link", { name: "View docs" });
      expect(docs).toHaveAttribute(
        "href",
        "https://bex.co/docs/platform/postgres",
      );
      expect(docs).toHaveAttribute("target", "_blank");
      expect(
        within(header).getByRole("button", { name: "Connect" }),
      ).toBeEnabled();
      // Suspend, Resume, Restart and Delete are in Info's danger zone only.
      expect(
        within(header).queryByRole("button", { name: "Actions for orders-db" }),
      ).toBeNull();
    },
  );

  it.each([
    [
      "by plan id",
      "free",
      [{ id: "free", name: "Free", storageGB: 1, maxStorageGB: 1 }],
    ],
    [
      "by catalogue name",
      "tier-0",
      [{ id: "tier-0", name: "Free", storageGB: 1, maxStorageGB: 1 }],
    ],
  ])(
    "adds 'Upgrade your instance' on a Free plan (%s), linking /plan",
    async (_case, plan, types) => {
      db.plan = plan;
      catalog.current = types;
      await renderDatabasePages(ROUTES, "/databases/dpg-main/info");

      const upgrade = await screen.findByRole("link", {
        name: "Upgrade your instance",
      });
      expect(upgrade).toHaveAttribute("href", "/databases/dpg-main/plan");
    },
  );

  // The server render and the first paint have no catalogue yet: the raw id
  // would flash, and differ from what the client hydrates.
  it("holds the badge's place, with no raw id, until the catalogue answers", async () => {
    await renderDatabasePages(ROUTES, "/databases/dpg-main");

    await screen.findByRole("heading", { level: 1, name: "orders-db" });
    expect(screen.queryByRole("link", { name: "basic-1gb" })).toBeNull();
    expect(screen.queryByText("basic-1gb")).toBeNull();
  });

  it.each([
    ["the catalogue fails", [], new Error("catalogue down")],
    [
      "the catalogue lacks the plan",
      [{ id: "pro-4gb", name: "Pro-4gb", storageGB: 5, maxStorageGB: 16384 }],
      undefined,
    ],
  ])("names the plan by its id when %s", async (_case, types, error) => {
    catalog.current = types;
    catalog.error = error;
    await renderDatabasePages(ROUTES, "/databases/dpg-main");

    expect(
      await screen.findByRole("link", { name: "basic-1gb" }),
    ).toHaveAttribute("href", "/databases/dpg-main/plan");
  });

  it("connects a private database's services, and sends the external URL to its IP rules", async () => {
    const user = userEvent.setup();
    const router = await renderDatabasePages(
      ROUTES,
      "/databases/dpg-main/apps",
    );
    await user.click(await screen.findByRole("button", { name: "Connect" }));

    expect(
      await screen.findByText(
        "postgresql://orders_user:pw@dpg-main-rw.ns.svc:5432/orders",
      ),
    ).toBeVisible();
    expect(screen.getByText("Internal Database URL")).toBeVisible();
    await user.click(screen.getByRole("tab", { name: "External" }));
    const panel = screen.getByRole("tabpanel", { name: "External" });
    expect(panel).toHaveTextContent(
      "External traffic not allowed. Add IP addresses in the Networking section.",
    );
    expect(within(panel).queryByText("PSQL Command")).toBeNull();

    await user.click(within(panel).getByRole("link", { name: "Networking" }));

    await waitFor(() =>
      expect(router.state.location.pathname).toBe("/databases/dpg-main/info"),
    );
    expect(router.state.location.hash).toBe("networking");
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("offers a public database's external URL and bex psql", async () => {
    db.public = true;
    const user = userEvent.setup();
    await renderDatabasePages(ROUTES, "/databases/dpg-main");
    await user.click(await screen.findByRole("button", { name: "Connect" }));
    await user.click(screen.getByRole("tab", { name: "External" }));

    expect(
      await screen.findByText(
        "postgresql://orders_user:pw@dpg-main.db.bex.co:5432/orders",
      ),
    ).toBeVisible();
    expect(
      screen.getByRole("group", { name: "PSQL Command" }),
    ).toHaveTextContent("bex psql dpg-main");
  });

  it("disables Connect, with the reason, for a member who cannot reveal secrets", async () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({
        role: "VIEWER",
        canViewSensitive: false,
        reasonKey: (action) =>
          action === "can_view_sensitive"
            ? "capabilities.reasonCanViewSensitive"
            : undefined,
      }),
    );
    const user = userEvent.setup();
    await renderDatabasePages(ROUTES, "/databases/dpg-main");

    const connect = await screen.findByRole("button", { name: "Connect" });
    expect(connect).toBeDisabled();
    await user.hover(connect.parentElement!);
    expect(
      (await screen.findAllByText(/Your role can.t reveal secret values/))
        .length,
    ).toBeGreaterThan(0);
  });

  // The pending frame reserves the eyebrow, title+plan, actions and Service ID
  // rows (the skeleton rule, w3/133): jsdom has no layout, so compare
  // what sets the geometry on cold (no cache), paid and Free loads.
  it.each([
    ["cold load", "basic-1gb", true],
    ["cached paid database", "basic-1gb", false],
    ["cached Free database", "free", false],
  ])(
    "reserves the ready header's rows and boxes while pending (%s)",
    async (_case, plan, coldPending) => {
      db.plan = plan;
      catalog.current = [
        {
          id: plan,
          name: plan === "free" ? "Free" : "Basic-1gb",
          storageGB: plan === "free" ? 1 : 5,
          maxStorageGB: plan === "free" ? 1 : 16384,
        },
      ];
      await renderDatabasePages(ROUTES, "/databases/dpg-main");
      const ready = headerGeometry(
        (await screen.findByRole("heading", { level: 1 })).closest(
          ".border-b",
        )!,
      );
      document.body.innerHTML = "";

      db.missing = coldPending;
      await renderDatastorePendingFrame("database", "/databases/dpg-main");
      const pending = headerGeometry(
        await waitFor(() => {
          const header = document.querySelector(
            '[data-skeleton-region="resource-header"]',
          );
          expect(header).not.toBeNull();
          return header!;
        }),
      );

      expect(pending).toEqual(ready);
      expect(ready.eyebrow.label).toBe("PostgreSQL");
      expect(ready.serviceId.text).toBe("Service ID:dpg-main");
      expect(ready.serviceId.copySize).toBe("size-8");
      expect(ready.actions.boxes.map((box) => box.label)).toEqual([
        "View docs",
        "Connect",
      ]);
    },
  );
});

// w3/117: Render's Postgres layout passes `hideResourceHeader` on its Logs and
// Metrics pages, so the log explorer and the charts open at the page's top;
// the sidebar and the breadcrumb still name the database. The pending frame
// leaves the header out too, so it opens where the ready page does.
describe("a Postgres database's Logs and Metrics pages (w3/117)", () => {
  const resourceHeader = () =>
    document.querySelector('[data-skeleton-region="resource-header"]');

  it.each([
    ["logs", "Logs", ["logs"]],
    ["metrics", "Metrics", ["metrics", "insights"]],
  ])("/%s draws no database header", async (page, heading, expected) => {
    catalog.current = [
      { id: "basic-1gb", name: "Basic-1gb", storageGB: 5, maxStorageGB: 16384 },
    ];
    await renderDatabasePages(ROUTES, `/databases/dpg-main/${page}`);

    // w3-routine/228: with DatastoreHeader omitted, the page heading promotes
    // to the sole `<h1>` so header-hidden routes keep a valid outline.
    const title = await screen.findByRole("heading", {
      level: 1,
      name: heading,
    });
    await waitFor(() => expect(cards()).toEqual(expected));
    expect(screen.getAllByRole("heading", { level: 1 })).toHaveLength(1);
    expect(
      screen.queryByRole("heading", { level: 2, name: heading }),
    ).toBeNull();
    expect(screen.queryByText("PostgreSQL")).toBeNull();
    expect(screen.queryByText("orders-db")).toBeNull();
    expect(screen.queryByText("Service ID:")).toBeNull();
    expect(screen.queryByRole("link", { name: "Basic-1gb" })).toBeNull();
    expect(screen.queryByRole("link", { name: "View docs" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Connect" })).toBeNull();
    // The page's heading is the first thing in the scroller.
    const scroller = title.closest("[data-page-scroll]")!;
    expect(scroller.previousElementSibling).toBeNull();
  });

  it.each([
    ["logs", "Logs"],
    ["metrics", "Metrics"],
  ])(
    "/%s's pending frame draws no header frame either",
    async (page, heading) => {
      await renderDatastorePendingFrame(
        "database",
        `/databases/dpg-main/${page}`,
      );

      await waitFor(() =>
        expect(
          document.querySelector('[data-skeleton-region="active-page"]'),
        ).not.toBeNull(),
      );
      expect(resourceHeader()).toBeNull();
      expect(
        screen.getByRole("heading", { level: 1, name: heading }),
      ).toBeVisible();
      expect(
        document.querySelector('[data-route-skeleton="database-detail"]'),
      ).not.toBeNull();
    },
  );

  it.each(["", "/info", "/plan", "/apps", "/recovery"])(
    "/databases/dpg-main%s's pending frame keeps the header frame",
    async (page) => {
      await renderDatastorePendingFrame(
        "database",
        `/databases/dpg-main${page}`,
      );

      await waitFor(() => expect(resourceHeader()).not.toBeNull());
    },
  );

  // w3/173: the Logs loading frame reserves the stream status line only when
  // the URL names Live tail (`range=live` or Render's `r=live`).
  it.each([
    ["/databases/dpg-main/logs", 1],
    ["/databases/dpg-main/logs?range=live", 2],
    ["/databases/dpg-main/logs?r=live", 2],
  ])(
    "%s's pending frame has %i element(s) in its log panel",
    async (href, expectedChildren) => {
      await renderDatastorePendingFrame("database", href);

      const status = await waitFor(() => {
        const el = document.querySelector(
          '[data-skeleton-region="log-lines"] [role="status"]',
        );
        expect(el).not.toBeNull();
        return el!;
      });
      expect(status.children).toHaveLength(expectedChildren);
    },
  );
});
