import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { DocumentNode } from "graphql";
import { ProjectLogViewPage } from "../project-log-view-page";
import { ProjectMetricsViewPage } from "@/features/metrics/components/project-metrics-view-page";
import { SavedSearchType } from "@/graphql/definitions";
import { FakeEventSource } from "@/test/mocks/event-source";
import { setupVirtualGeometry } from "@/test/virtual-geometry";

// Every resource runs in bex's one data center, so a Render region partitions
// nothing (ADR128 D5, w10/m1021): a project whose resources name two regions
// opens its log and metric views on all of them, with no Region picker, and
// none of their reads names a region. The pages render whole here; only the
// GraphQL layer and the workspace's resource lists are stood in for.

/** Each read the pages made: its operation and the variables it sent. */
const requests = vi.hoisted(
  () => [] as { operation: string; variables: Record<string, unknown> }[],
);
const answers = vi.hoisted(() => new Map<string, unknown>());

const operationName = (document: DocumentNode) =>
  document.definitions.flatMap((d) =>
    d.kind === "OperationDefinition" && d.name ? [d.name.value] : [],
  )[0] ?? "";

const NOW = Date.now();
const at = (minutesAgo: number) =>
  new Date(NOW - minutesAgo * 60_000).toISOString();

/** bex-api's answer to each read, by operation. */
function answer(operation: string, variables: Record<string, unknown>) {
  switch (operation) {
    case "SavedSearches":
      return {
        savedSearches: [
          {
            __typename: "SavedSearch",
            id: "svs-app",
            name: "Application Logs",
            type: SavedSearchType.ApplicationLogs,
            filters: { filters: [], version: 1 },
          },
          {
            __typename: "SavedSearch",
            id: "svs-met",
            name: "Service Metrics",
            type: SavedSearchType.Metrics,
            filters: { filters: [], version: 1 },
          },
        ],
      };
    case "Project":
      return {
        project: {
          __typename: "Project",
          id: "prj-shop",
          name: "shop",
          ownerId: "tea-test",
          environmentIds: ["evm-prod"],
          serviceIds: ["srv-web"],
          databaseIds: ["dpg-orders"],
          keyValueIds: [],
        },
      };
    // bex-api still lists a project's regions; the views must not ask.
    case "ProjectRegions":
      return { projectRegions: ["oregon", "frankfurt"] };
    case "Logs": {
      // A read that names a region gets that region's resources alone, as
      // bex-api's filter does.
      const lines = [
        { id: "a", resource: "srv-web", region: "oregon", message: "GET /" },
        { id: "b", resource: "dpg-orders", region: "frankfurt", message: "ok" },
      ].filter((l) => !variables["region"] || l.region === variables["region"]);
      return {
        logs: {
          __typename: "LogList",
          hasMore: false,
          nextStartTime: null,
          nextEndTime: null,
          logs: lines.map((l, i) => ({
            __typename: "LogEntry",
            id: l.id,
            timestamp: at(5 + i),
            message: l.message,
            resource: l.resource,
            type: "app",
            instance: `${l.resource}-1`,
            level: null,
            method: null,
            statusCode: null,
            host: null,
            path: null,
          })),
          resources: [
            {
              __typename: "LogResource",
              id: "srv-web",
              name: "storefront",
              type: "web_service",
              environmentId: "evm-prod",
            },
            {
              __typename: "LogResource",
              id: "dpg-orders",
              name: "orders-db",
              type: "postgres",
              environmentId: "evm-prod",
            },
          ],
        },
      };
    }
    case "ProjectLogLabelValues":
      return { logLabelValues: ["srv-web-1", "dpg-orders-1"] };
    case "Metrics":
      return {
        metrics: {
          series: ["srv-web", "dpg-orders"].map((resource) => ({
            unit: "cpu",
            labels: [{ field: "RESOURCE", value: resource }],
            values: [
              { time: at(10), value: 0.1 },
              { time: at(5), value: 0.2 },
            ],
            parameters: null,
          })),
        },
      };
    default:
      return undefined;
  }
}

vi.mock("@apollo/client/react", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@apollo/client/react")>()),
  useQuery: (
    document: DocumentNode,
    options: { variables?: Record<string, unknown>; skip?: boolean } = {},
  ) => {
    const operation = operationName(document);
    const variables = options.variables ?? {};
    if (!options.skip) requests.push({ operation, variables });
    // One answer per read, as Apollo's cache keeps it, so a hook that
    // compares answers sees the same one again.
    const key = JSON.stringify([operation, variables]);
    if (!options.skip && !answers.has(key)) {
      answers.set(key, answer(operation, variables));
    }
    const data = options.skip ? undefined : answers.get(key);
    return {
      data,
      previousData: undefined,
      loading: false,
      error: undefined,
      called: !options.skip,
      networkStatus: 7,
      refetch: async () => ({ data }),
      startPolling: () => undefined,
      stopPolling: () => undefined,
    };
  },
  useApolloClient: () => ({ query: async () => ({ data: undefined }) }),
  useMutation: () => [async () => ({ data: undefined }), { loading: false }],
}));

// The workspace's resource lists the metrics page joins the project against:
// its web service reads back oregon and its Postgres frankfurt.
vi.mock("@/features/environments/hooks/use-environments", () => ({
  useEnvironments: () => ({
    environments: [
      {
        id: "evm-prod",
        name: "Production",
        serviceIds: ["srv-web"],
        databaseIds: ["dpg-orders"],
        keyValueIds: [],
      },
    ],
    loading: false,
    error: undefined,
  }),
}));
vi.mock("@/features/services/hooks/use-services", () => ({
  useServices: () => ({
    services: [
      {
        id: "srv-web",
        name: "storefront",
        type: "web_service",
        region: "oregon",
        environmentId: "evm-prod",
      },
    ],
    loading: false,
    error: undefined,
  }),
}));
vi.mock("@/features/databases/hooks/use-databases", () => ({
  useDatabases: () => ({
    databases: [{ id: "dpg-orders", name: "orders-db", region: "frankfurt" }],
    loading: false,
    error: undefined,
  }),
}));
vi.mock("@/features/keyvalue/hooks/use-key-values", () => ({
  useKeyValues: () => ({ keyValues: [], loading: false, error: undefined }),
}));
vi.mock("@/features/logs/hooks/use-log-retention", () => ({
  useLogRetentionBound: () => undefined,
}));
vi.mock("@/features/metrics/hooks/use-metrics-retention", () => ({
  useMetricsRetentionBound: () => undefined,
}));
vi.mock("@/features/workspaces/context/hooks", async () =>
  (await import("@/test/mocks/workspace")).mockWorkspaceContext(),
);
vi.mock("@/features/workspaces/context", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/features/workspaces/context")>()),
  ...(await import("@/test/mocks/workspace")).mockWorkspaceContext(),
}));
vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  Link: (await import("@/test/mocks/router-link")).PlainLink,
  useNavigate: () => () => Promise.resolve(),
}));

setupVirtualGeometry();

const sent = (operation: string) =>
  requests.filter((r) => r.operation === operation).map((r) => r.variables);

const tails: FakeEventSource[] = [];
const createEventSource = (url: string) => {
  const source = new FakeEventSource(url);
  tails.push(source);
  return source;
};

const regionPicker = () => screen.queryByRole("combobox", { name: /region/i });

beforeEach(() => {
  requests.length = 0;
  answers.clear();
  tails.length = 0;
});

describe("a project whose resources name two regions", () => {
  it("opens its log view on every resource, with no Region picker and no region in any read", async () => {
    const user = userEvent.setup();
    render(
      <ProjectLogViewPage
        projectId="prj-shop"
        viewType={SavedSearchType.ApplicationLogs}
        search={{ savedSearchId: "svs-app" }}
        onSearchChange={() => undefined}
        createEventSource={createEventSource}
      />,
    );

    // The oregon service's line and the frankfurt Postgres's, in one view.
    expect(
      await screen.findByRole("link", { name: "[storefront]" }),
    ).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "[orders-db]" })).toBeVisible();
    expect(regionPicker()).not.toBeInTheDocument();

    expect(sent("ProjectRegions")).toEqual([]);
    expect(sent("Logs").length).toBeGreaterThan(0);
    for (const variables of sent("Logs")) {
      expect(variables).toMatchObject({ project: "prj-shop" });
      expect(variables).not.toHaveProperty("region");
    }

    // A chip's values: the project's label values, read with no region.
    await user.click(screen.getByRole("textbox", { name: "Search logs" }));
    await user.keyboard("instance:");
    const values = await screen.findByRole("listbox", {
      name: "Common filter values",
    });
    expect(within(values).getAllByRole("option")).toHaveLength(2);
    expect(sent("ProjectLogLabelValues").length).toBeGreaterThan(0);
    for (const variables of sent("ProjectLogLabelValues")) {
      expect(variables).toMatchObject({ project: "prj-shop", type: "app" });
      expect(variables).not.toHaveProperty("region");
    }
    expect(sent("ProjectRegions")).toEqual([]);
  });

  it("tails every resource, naming no region", () => {
    render(
      <ProjectLogViewPage
        projectId="prj-shop"
        viewType={SavedSearchType.ApplicationLogs}
        search={{ savedSearchId: "svs-app", r: "live" }}
        onSearchChange={() => undefined}
        createEventSource={createEventSource}
      />,
    );
    expect(tails.length).toBeGreaterThan(0);
    for (const tail of tails) {
      const url = new URL(tail.url, "http://dashboard.test");
      expect(url.searchParams.get("project")).toBe("prj-shop");
      expect(url.searchParams.has("region")).toBe(false);
    }
    expect(regionPicker()).not.toBeInTheDocument();
  });

  it("charts every resource on its Service Metrics view, with no Region picker and no REGION in any read", async () => {
    render(
      <ProjectMetricsViewPage
        projectId="prj-shop"
        search={{ savedSearchId: "svs-met" }}
        onSearchChange={() => undefined}
      />,
    );

    // The oregon service's sections and the frankfurt Postgres's.
    expect(
      await screen.findByRole("heading", { name: "Postgres Metrics" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("heading", { name: "Application Metrics" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("heading", { name: "Network Metrics" }),
    ).toBeInTheDocument();
    expect(regionPicker()).not.toBeInTheDocument();

    expect(sent("ProjectRegions")).toEqual([]);
    const reads = sent("Metrics");
    expect(reads.length).toBeGreaterThan(0);
    for (const variables of reads) {
      const query = variables["query"] as { filters: { field: string }[] };
      expect(query.filters).toContainEqual({
        field: "PROJECT",
        values: ["prj-shop"],
      });
      expect(query.filters.map((f) => f.field)).not.toContain("REGION");
    }
    // Postgres's charts read the frankfurt database alongside the oregon
    // service's.
    expect(
      reads.some((v) =>
        (v["query"] as { filters: { values: string[] }[] }).filters.some((f) =>
          f.values.includes("postgres"),
        ),
      ),
    ).toBe(true);
  });
});
