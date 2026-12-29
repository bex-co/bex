import { beforeAll, describe, expect, it, vi } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import { Route as DatabaseLayoutRoute } from "../databases.$databaseId";
import { Route as DatabaseMetricsRoute } from "../databases.$databaseId.metrics";
import { DatastoreMetricsSkeleton } from "@/features/metrics/components/datastore-metrics-skeleton";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import {
  ACTIVITY_REASON,
  billingCapabilities,
} from "@/test/mocks/capabilities";
import {
  renderDatabasePages,
  renderDatastorePendingFrame,
} from "@/test/datastore-pages";
import { expectSameSections } from "@/test/page-sections";

// w27/011: a Postgres's Metrics page and its loading frames draw the same
// sections. The page is the real route with the real panel; its reads answer
// empty.
const read = vi.hoisted(() => ({
  series: [],
  loading: false,
  unavailable: false,
  storeUnavailable: false,
  throttled: false,
  error: undefined,
  degradedSources: [],
}));
vi.mock("@/features/metrics/hooks/use-datastore-metrics", () => ({
  useDatastoreMetrics: () => read,
}));
vi.mock("@/features/metrics/hooks/use-metrics", () => ({
  useMetrics: () => read,
}));
vi.mock("@/features/metrics/hooks/use-month-to-date-bandwidth", () => ({
  useMonthToDateBandwidth: () => ({ figures: null, loading: false }),
}));
vi.mock("@/features/metrics/hooks/use-database-events", () => ({
  useDatabaseEvents: () => ({ events: [], loading: false, settled: true }),
}));
vi.mock("@/features/metrics/hooks/use-metrics-retention", () => ({
  useMetricsRetentionBound: () => undefined,
}));
vi.mock("@/features/databases/components/insights-panel", () => ({
  InsightsPanel: () => <p>insights</p>,
}));
vi.mock("@/features/databases/hooks/use-database", () => ({
  useDatabase: () => ({
    database: {
      id: "dpg-main",
      name: "primary-db",
      status: "available",
      plan: "basic-1gb",
      suspended: false,
      readReplicas: [],
    },
    loading: false,
    error: undefined,
    refetch: vi.fn(),
  }),
}));
vi.mock("@/features/databases/hooks/use-database-instance-types", () => ({
  useDatabaseInstanceTypes: () => ({ instanceTypes: [] }),
}));
vi.mock("@/features/databases/hooks/use-database-lifecycle", () => ({
  useDatabaseLifecycle: () => ({ pending: null, run: vi.fn() }),
}));
// The breadcrumb's reads.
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

// The page's code loads here, after the mocks above: on a busy host that alone
// passes the 10 s a test has, so each test times only its own drawing.
beforeAll(async () => {
  await Promise.all([
    DatabaseLayoutRoute.options.component?.preload?.(),
    DatabaseLayoutRoute.options.pendingComponent?.preload?.(),
    DatabaseMetricsRoute.options.component?.preload?.(),
    import("@/features/metrics/components/datastore-metrics-panel"),
  ]);
}, 60_000);

const URL = "/databases/dpg-main/metrics";
/** The page's column, which holds its heading and what the route draws. */
const pageColumn = () =>
  document.querySelector('[data-page-section="insights"]')!.parentElement!;

async function drawPage(): Promise<Element> {
  await renderDatabasePages({ "/metrics": DatabaseMetricsRoute }, URL);
  // The panel's own chunk is in once its fallback frame is gone.
  await waitFor(() => {
    expect(pageColumn()).toBeInTheDocument();
    expect(
      pageColumn().querySelector("[data-skeleton-frame]"),
    ).not.toBeInTheDocument();
  });
  return pageColumn();
}

async function drawFrame(): Promise<Element> {
  await renderDatastorePendingFrame("database", URL);
  const frame = await waitFor(() => {
    const found = document.querySelector(
      '[data-route-skeleton="database-metrics"]',
    );
    expect(found).not.toBeNull();
    return found!;
  });
  return frame.parentElement!;
}

/** The metrics card: its toolbar, its charts and the event timeline. */
const card = (root: Element) =>
  root.querySelector(
    '[data-page-section="datastore-metrics"], [data-skeleton-region="datastore-metrics"]',
  )!;

/** What each slot of the toolbar reads, left to right. */
function toolbar(root: Element): (string | null)[] {
  const row = root.querySelector(
    '[data-page-section="metrics-range"], [data-skeleton-region="metrics-range"]',
  )!;
  const right = row.lastElementChild!;
  expect(right).toHaveClass("ml-auto");
  return [...row.children]
    .slice(0, -1)
    .concat(...right.children)
    .map((slot) => slot.textContent);
}

describe("a Postgres's Metrics page and its loading frame", () => {
  it("draw the same sections, and the same card", async () => {
    const page = await drawPage();
    const frame = await drawFrame();

    expect(expectSameSections(page, frame)).toEqual([
      '<h1> outside the section list: "Metrics"',
      "stream-banner",
      "datastore-metrics",
      "network-metrics",
      "stream-footer",
      "insights",
    ]);
    expect(expectSameSections(card(page), card(frame)).slice(1)).toEqual([
      "metrics-range",
      "charts",
      "event-timeline",
    ]);
  });

  // The range's own label too: its trigger is as wide as it (w3-routine/306).
  it("draw the same toolbar", async () => {
    const ready = toolbar(await drawPage());
    expect(ready).toEqual([
      "Last 12 hours",
      "PercentageTotal",
      "Charts",
      "Events 32",
      "",
    ]);
    expect(toolbar(await drawFrame())).toEqual(ready);
  });

  // The page's own chunk loads after the database does, behind this frame.
  it("draw the same sections while the panel's code loads", async () => {
    const page = await drawPage();
    const { container } = render(<DatastoreMetricsSkeleton kind="database" />);
    expectSameSections(page.querySelector("#metrics")!, container);
  });

  it("draw the same reason for a role that may not read activity", async () => {
    vi.mocked(useCapabilities).mockReturnValue(billingCapabilities());
    const page = await drawPage();
    const frame = await drawFrame();
    expect(screen.getAllByText(ACTIVITY_REASON)).toHaveLength(2);
    for (const root of [page, frame]) {
      expect(root).toHaveTextContent(ACTIVITY_REASON);
      expect(card(root)).toBeNull();
    }
  });
});
