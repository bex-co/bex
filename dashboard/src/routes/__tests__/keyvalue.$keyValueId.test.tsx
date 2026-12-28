import { describe, it, expect, vi, beforeEach } from "vitest";
import userEvent from "@testing-library/user-event";
import { act, render, screen, within } from "@testing-library/react";
import {
  RouterProvider,
  createRouter,
  createRootRoute,
  createRoute,
  createMemoryHistory,
  type RouteComponent,
} from "@tanstack/react-router";
import { Route as LayoutRoute } from "../keyvalue.$keyValueId";
import { Route as IndexRoute } from "../keyvalue.$keyValueId.index";
import { Route as InfoRoute } from "../keyvalue.$keyValueId.info";
import { Route as LogsRoute } from "../keyvalue.$keyValueId.logs";
import { Route as MetricsRoute } from "../keyvalue.$keyValueId.metrics";
import type {
  KeyValueConnectionInfoView,
  KeyValueView,
} from "@/features/keyvalue/types";

const keyValueState: {
  keyValue: KeyValueView | null;
  loading: boolean;
  error: Error | undefined;
  refetch: () => Promise<unknown>;
} = { keyValue: null, loading: false, error: undefined, refetch: vi.fn() };
// A tiny external store so a test can change the resource and re-render the
// mounted page, as Apollo's watched query would after a mutation's write.
const kvStore = vi.hoisted(() => ({
  version: 0,
  listeners: new Set<() => void>(),
  connectionMounts: 0,
  /** What the Connections card has revealed. */
  revealed: null as KeyValueConnectionInfoView | null,
}));
function publishKeyValue() {
  kvStore.version += 1;
  kvStore.listeners.forEach((listener) => listener());
}

// The datastore lifecycle gate reads its projection through Apollo (w4/m578).
// The Log Stream sections read the workspace's plan; a Hobby workspace (no
// section) is the default, as in the service Settings tests.
vi.mock("@/features/observability/hooks/use-log-streams", () => ({
  useLogStreams: () => ({
    defaultStream: { endpoint: "", preview: "send", hasToken: false },
    overrides: [],
    eligibility: { canDrop: false, canRedirect: false },
    loading: false,
    error: undefined,
  }),
}));

vi.mock("@/features/capabilities/hooks/use-lifecycle-gate", async () => {
  const { mockAllowedLifecycleGate } =
    await import("@/test/mocks/lifecycle-gate");
  return mockAllowedLifecycleGate();
});

vi.mock("@/features/keyvalue/hooks/use-key-value", async () => {
  const { useSyncExternalStore } = await import("react");
  return {
    useKeyValue: () => {
      useSyncExternalStore(
        (listener) => {
          kvStore.listeners.add(listener);
          return () => kvStore.listeners.delete(listener);
        },
        () => kvStore.version,
      );
      return keyValueState;
    },
  };
});

vi.mock("@/features/keyvalue/hooks/use-delete-key-value", () => ({
  useDeleteKeyValue: () => ({ remove: vi.fn(), deleting: null }),
}));

const enableInternalAuth = vi.fn();
vi.mock("@/features/keyvalue/hooks/use-enable-key-value-internal-auth", () => ({
  useEnableKeyValueInternalAuth: () => ({
    enable: enableInternalAuth,
    loading: false,
  }),
}));

const lifecycleRun = vi.fn();
vi.mock("@/features/keyvalue/hooks/use-key-value-lifecycle", () => ({
  useKeyValueLifecycle: () => ({ pending: null, run: lifecycleRun }),
}));

const reveal = vi.fn();
vi.mock("@/features/keyvalue/hooks/use-connection-info", async () => {
  const { useEffect } = await import("react");
  return {
    // The header's Connect reads with it only once opened (w3/m675).
    fetchConnectionInfo: vi.fn(),
    useConnectionInfo: () => {
      useEffect(() => {
        kvStore.connectionMounts += 1;
      }, []);
      return {
        info: kvStore.revealed,
        loading: false,
        error: undefined,
        reveal,
        hide: vi.fn(),
      };
    },
  };
});

vi.mock("@/features/keyvalue/hooks/use-key-value-networking", () => ({
  useKeyValueNetworking: () => ({
    allowList: [],
    loading: false,
    savingAllowList: false,
    saveAllowList: vi.fn(),
  }),
}));

// DatastoreMetricsPanel (w3/m10) reads via Apollo's useQuery directly, which
// needs an ApolloProvider this route's test tree doesn't set up (no other
// panel here touches Apollo) — mocked at the hook boundary like every other
// panel's data hook above. Calls are recorded so a test can assert the panel
// receives the KeyValue's typed id (w5/m71: bex-api resolves
// datastoreMetrics.query.resource as the CR name, and CR names are the ids —
// passing the display name 404s into silent empty charts).
const datastoreMetricsCalls: { kind: string; resource: string }[] = [];
vi.mock("@/features/metrics/hooks/use-datastore-metrics", () => ({
  useDatastoreMetrics: (kind: string, resource: string) => {
    datastoreMetricsCalls.push({ kind, resource });
    return {
      series: [],
      loading: false,
      unavailable: false,
      error: undefined,
    };
  },
}));
// Its range picker's plan bound (w7/072) is an Apollo read too; the id it is
// asked for is recorded for the same typed-id check.
const metricsRetentionCalls: string[] = [];
vi.mock("@/features/metrics/hooks/use-metrics-retention", () => ({
  useMetricsRetentionBound: (resource: string) => {
    metricsRetentionCalls.push(resource);
    return undefined;
  },
}));
// A Postgres's chart markers read its events through Apollo (w37/m969).
vi.mock("@/features/metrics/hooks/use-database-events", () => ({
  useDatabaseEvents: () => ({ events: [] }),
}));

// The Network Metrics card's Outbound Bandwidth reads (w6/m868) are Apollo
// too, recorded for the same typed-id check.
const bandwidthCalls: string[] = [];
vi.mock("@/features/metrics/hooks/use-metrics", () => ({
  useMetrics: (resource: string) => {
    bandwidthCalls.push(resource);
    return {
      series: [],
      loading: false,
      unavailable: false,
      storeUnavailable: false,
      throttled: false,
      error: undefined,
      degradedSources: [],
    };
  },
}));
vi.mock("@/features/metrics/hooks/use-month-to-date-bandwidth", () => ({
  useMonthToDateBandwidth: (resource: string) => {
    bandwidthCalls.push(resource);
    return {
      figures: null,
      degradedSources: [],
      loading: false,
      error: undefined,
    };
  },
}));

// KeyValuePlanSection (m16) calls useKeyValueInstanceTypes (Apollo) and
// useUpdateKeyValuePlan (Apollo) — same pattern as DatastoreMetricsPanel above.
vi.mock("@/features/keyvalue/hooks/use-key-value-instance-types", () => ({
  useKeyValueInstanceTypes: () => ({
    instanceTypes: [
      {
        id: "starter",
        name: "Starter",
        cpu: "0.5",
        memory: "512 MB",
        storageGB: 1,
        connectionLimit: 250,
      },
    ],
    loading: false,
    error: undefined,
  }),
}));
vi.mock("@/features/keyvalue/hooks/use-update-key-value-plan", () => ({
  useUpdateKeyValuePlan: () => ({ updatePlan: vi.fn(), busy: false }),
}));

// KeyValueMaxmemoryPolicySection (w7/007) reads + writes via Apollo — mocked at
// the hook boundary like the plan section above (no ApolloProvider here).
vi.mock("@/features/keyvalue/hooks/use-set-key-value-maxmemory-policy", () => ({
  useSetKeyValueMaxmemoryPolicy: () => ({
    policy: "allkeys-lru",
    loading: false,
    saving: false,
    save: vi.fn(),
  }),
}));

const savePersistence = vi.fn();
vi.mock("@/features/keyvalue/hooks/use-set-key-value-persistence-mode", () => ({
  useSetKeyValuePersistenceMode: () => ({
    mode: "journal-snapshot",
    loading: false,
    saving: false,
    save: savePersistence,
  }),
}));

// KeyValueNameSection's rename hook wraps Apollo's useMutation — mocked at the
// hook boundary like every other data hook above (no ApolloProvider here).
vi.mock("@/features/keyvalue/hooks/use-rename-key-value", () => ({
  useRenameKeyValue: () => ({ rename: vi.fn(), busy: false }),
}));
// The topbar breadcrumb places the store in its project and environment
// (w4/144); mocked at the hook boundary like every other data hook here.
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
function kv(overrides: Partial<KeyValueView> = {}): KeyValueView {
  return {
    id: "red-sessions",
    name: "sessions-cache",
    status: "available",
    plan: "starter",
    version: "8",
    createdAt: null,
    externalHost: null,
    public: false,
    suspended: false,
    dataCenter: null,
    ...overrides,
  };
}

// The real layout and its pages (w3/m649), with a home route for the dead-id
// redirect; the loader and the auth guard stay out, the data hooks are mocked.
function renderPage(initialPath = "/keyvalue/sessions-cache") {
  const rootRoute = createRootRoute();
  const homeRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/",
    component: () => <div>services home</div>,
  });
  const layout = createRoute({
    getParentRoute: () => rootRoute,
    path: "/keyvalue/$keyValueId",
    component: LayoutRoute.options.component as RouteComponent,
  });
  const pages = Object.entries({
    "/": IndexRoute,
    "/info": InfoRoute,
    "/logs": LogsRoute,
    "/metrics": MetricsRoute,
  }).map(([path, page]) =>
    createRoute({
      getParentRoute: () => layout,
      path,
      component: page.options.component as RouteComponent,
      validateSearch: page.options.validateSearch as never,
    }),
  );
  const router = createRouter({
    // The file Routes' options are typed for the generated tree, not this one.
    routeTree: rootRoute.addChildren([
      homeRoute,
      layout.addChildren(pages as never) as never,
    ]),
    history: createMemoryHistory({
      initialEntries: [initialPath],
    }),
    context: { client: {} as never, session: null },
  });
  render(<RouterProvider router={router} />);
  return router;
}

beforeEach(() => {
  keyValueState.keyValue = null;
  kvStore.revealed = null;
  keyValueState.loading = false;
  keyValueState.error = undefined;
  lifecycleRun.mockReset();
  reveal.mockReset();
  savePersistence.mockReset();
  datastoreMetricsCalls.length = 0;
  metricsRetentionCalls.length = 0;
  bandwidthCalls.length = 0;
});

describe("a Key Value instance's Info page", () => {
  it("renders an available store's metadata and Render's bottom danger actions", async () => {
    keyValueState.keyValue = kv({ status: "available", suspended: false });
    renderPage();

    expect(
      await screen.findByRole("heading", { name: "sessions-cache" }),
    ).toBeInTheDocument();
    // Details row shows the derived status (no status badge in the header,
    // matching Render — w3/133).
    expect(screen.getByText("Available")).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Suspend Key Value Instance" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Delete Key Value Instance" }),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: /^Actions for / }),
    ).not.toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Reveal connection info" }),
    ).toBeInTheDocument();
  });

  it("renders a Resume action when the store is suspended", async () => {
    keyValueState.keyValue = kv({ suspended: true });
    renderPage();

    expect(
      await screen.findByRole("button", { name: "Resume Key Value Instance" }),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Suspend Key Value Instance" }),
    ).not.toBeInTheDocument();
  });

  it("reads the suspended status and the plan's name in the Details card (w1/m159)", async () => {
    // A suspended store still reports status "available" on the wire; the
    // Details card derives Suspended instead of printing the raw wire value.
    keyValueState.keyValue = kv({ suspended: true, plan: "starter" });
    renderPage();

    expect(await screen.findByText("Suspended")).toBeInTheDocument();
    expect(screen.queryByText("available")).not.toBeInTheDocument();
    expect(screen.getAllByText("Starter").length).toBeGreaterThanOrEqual(1);
    expect(screen.queryByText("starter")).not.toBeInTheDocument();
  });

  it("renders a creating store without connection credentials revealed", async () => {
    keyValueState.keyValue = kv({ status: "creating", plan: "free" });
    renderPage();

    expect(await screen.findByText("Creating")).toBeInTheDocument();
    // The Reveal control is present, but nothing sensitive is ever pre-rendered.
    expect(
      screen.getByRole("button", { name: "Reveal connection info" }),
    ).toBeInTheDocument();
    expect(screen.queryByText(/redis:\/\//)).not.toBeInTheDocument();
  });

  // w4/222: a revealed Connections snapshot belongs to one publication state.
  // When a confirmed access change flips `public`, the panel remounts so the
  // old external URL can't be copied; a rename or status poll keeps it.
  it("remounts Connections only when public access changes", async () => {
    keyValueState.keyValue = kv({ status: "available", public: true });
    renderPage();
    await screen.findByRole("button", { name: "Reveal connection info" });
    const initial = kvStore.connectionMounts;

    act(() => {
      keyValueState.keyValue = kv({
        status: "available",
        public: true,
        name: "renamed-cache",
      });
      publishKeyValue();
    });
    expect(kvStore.connectionMounts).toBe(initial);

    act(() => {
      keyValueState.keyValue = kv({
        status: "available",
        public: false,
        name: "renamed-cache",
      });
      publishKeyValue();
    });
    expect(kvStore.connectionMounts).toBe(initial + 1);
  });

  // w3-routine/284: the strings are revealed once, while the store is
  // suspended, so they read "pending" for a certificate issued long ago.
  // Neither the restart that a resume starts nor its end may bring that up.
  it("says nothing of an issued certificate from a suspension to the store's return", async () => {
    const store = kv({
      public: true,
      suspended: true,
      status: "suspended",
      externalCertificate: "pending",
    });
    keyValueState.keyValue = store;
    kvStore.revealed = {
      internalConnectionString: "redis://kv:6379",
      externalConnectionString: "rediss://kv:s3cr3t@kv.kv.bex.co:6379",
      cliCommand: " REDISCLI_AUTH=s3cr3t valkey-cli --user kv --tls",
      externalCertificate: "pending",
    };
    renderPage();
    const poll = (now: Partial<KeyValueView>) =>
      act(() => {
        keyValueState.keyValue = { ...store, suspended: false, ...now };
        publishKeyValue();
      });

    expect(
      await screen.findByText(/^This instance is suspended/),
    ).toBeInTheDocument();
    expect(screen.queryByText(/certificate/i)).not.toBeInTheDocument();

    poll({ status: "config_restart" });
    expect(screen.queryByText(/^This instance is suspended/)).toBeNull();
    expect(
      screen.getByText(
        "This instance is restarting and accepts connections again once it is available.",
      ),
    ).toBeInTheDocument();
    expect(screen.queryByText(/certificate/i)).not.toBeInTheDocument();

    poll({ status: "available", externalCertificate: "publiclyTrusted" });
    expect(screen.queryByText(/^This instance is restarting/)).toBeNull();
    expect(screen.queryByText(/certificate/i)).not.toBeInTheDocument();
    expect(
      screen.getByText("rediss://kv:s3cr3t@kv.kv.bex.co:6379"),
    ).toBeInTheDocument();
  });

  // w3/m706: Render's Key Value draws Page not found in place.
  it("draws Page not found in place for a dead store id", async () => {
    keyValueState.keyValue = null;
    keyValueState.loading = false;
    const router = renderPage();

    expect(
      await screen.findByRole("heading", { name: "Page not found" }),
    ).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/keyvalue/sessions-cache");
    expect(screen.queryByText("services home")).not.toBeInTheDocument();
  });

  it("draws An error occurred, never Page not found, when the query fails", async () => {
    keyValueState.keyValue = null;
    keyValueState.loading = false;
    keyValueState.error = new Error("bex-api unreachable");
    const router = renderPage();

    expect(
      await screen.findByRole("heading", { name: "An error occurred" }),
    ).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/keyvalue/sessions-cache");
  });

  it("omits the External host row entirely for a private store (w6/052)", async () => {
    // The backend contract for no public access is empty-string, not null —
    // the row must not render as a labelled blank (or a dash) either way.
    keyValueState.keyValue = kv({ public: false, externalHost: "" });
    renderPage();

    await screen.findByRole("heading", { name: "sessions-cache" });
    expect(screen.queryByText("External host")).not.toBeInTheDocument();
  });

  it("renders the External host row when public access is on", async () => {
    keyValueState.keyValue = kv({
      public: true,
      externalHost: "sessions-cache.kv.bex.co",
    });
    renderPage();

    expect(await screen.findByText("External host")).toBeInTheDocument();
    expect(screen.getByText("sessions-cache.kv.bex.co")).toBeInTheDocument();
  });

  // w10/m1021: where Render's card has Region, the page names the data center
  // the API answers (ADR128).
  it("renders the Data center row from the API's data center", async () => {
    keyValueState.keyValue = kv({
      dataCenter: { id: "fsn1", name: "Falkenstein, Germany" },
    });
    renderPage();

    expect(
      (await screen.findByText("Data center", { selector: "dt" }))
        .nextElementSibling,
    ).toHaveTextContent("Falkenstein, Germany");
    expect(screen.queryByText("Region")).not.toBeInTheDocument();
  });

  it("omits the Data center row when the API answers none", async () => {
    keyValueState.keyValue = kv({ dataCenter: null });
    renderPage();

    await screen.findByRole("heading", { name: "sessions-cache" });
    expect(screen.queryByText("Data center")).not.toBeInTheDocument();
  });

  it("renders the metrics panel on its own page, feeding it the typed id (w5/m71)", async () => {
    // bex-api resolves datastoreMetrics.query.resource as the KeyValue CR
    // name, and CR names are the typed ids — a display name 404s into charts
    // that silently render "No data in range".
    keyValueState.keyValue = kv({ id: "red-sessions", name: "sessions-cache" });
    renderPage("/keyvalue/sessions-cache/metrics");

    // Render's Active Connections chart reads the store's plan limit (w6/m459).
    expect(await screen.findByText("Limit 250")).toBeInTheDocument();
    expect(datastoreMetricsCalls.length).toBeGreaterThan(0);
    for (const call of datastoreMetricsCalls) {
      expect(call).toEqual({ kind: "keyvalue", resource: "red-sessions" });
    }
    expect(metricsRetentionCalls.length).toBeGreaterThan(0);
    expect(new Set(metricsRetentionCalls)).toEqual(new Set(["red-sessions"]));
    // Render's Network Metrics card reads the store's bandwidth by its id too.
    expect(screen.getByText("Network Metrics")).toBeInTheDocument();
    expect(new Set(bandwidthCalls)).toEqual(new Set(["red-sessions"]));
  });

  it("does not render the metrics panel on Info", async () => {
    keyValueState.keyValue = kv({ id: "red-sessions", name: "sessions-cache" });
    renderPage();

    await screen.findByRole("heading", { name: "sessions-cache" });
    expect(datastoreMetricsCalls).toHaveLength(0);
  });
});

it("drops an armed persistence confirmation when navigating to another store", async () => {
  const user = userEvent.setup({ pointerEventsCheck: 0 });
  keyValueState.keyValue = kv();
  const router = renderPage("/keyvalue/red-sessions");
  await user.click(
    await screen.findByRole("button", { name: "Edit persistence mode" }),
  );
  await user.click(screen.getByRole("combobox", { name: "Persistence mode" }));
  await user.click(screen.getByRole("option", { name: "Off" }));
  await user.click(screen.getByRole("button", { name: "Save changes" }));
  const dialog = screen.getByRole("alertdialog");
  await user.type(
    within(dialog).getByRole("textbox"),
    "sudo clear key value sessions-cache",
  );
  expect(
    within(dialog).getByRole("button", { name: "Delete data and change mode" }),
  ).toBeEnabled();

  keyValueState.keyValue = kv({ id: "red-other", name: "another-cache" });
  await act(async () => {
    await router.navigate({
      to: "/keyvalue/$keyValueId",
      params: { keyValueId: "red-other" },
    });
  });
  expect(screen.queryByRole("alertdialog")).toBeNull();
  expect(
    await screen.findByRole("heading", { name: "another-cache" }),
  ).toBeInTheDocument();
  expect(
    screen.getByRole("combobox", { name: "Persistence mode" }),
  ).toBeDisabled();
  expect(savePersistence).not.toHaveBeenCalled();
});
