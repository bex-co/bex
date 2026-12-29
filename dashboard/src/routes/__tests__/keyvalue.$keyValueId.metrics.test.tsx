import { beforeEach, describe, expect, it, vi } from "vitest";
import { screen, waitFor } from "@testing-library/react";
import { Route as KeyValueMetricsRoute } from "../keyvalue.$keyValueId.metrics";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import {
  ACTIVITY_REASON,
  billingCapabilities,
} from "@/test/mocks/capabilities";
import {
  renderDatastorePendingFrame,
  renderKeyValuePages,
} from "@/test/datastore-pages";
import { expectSameSections } from "@/test/page-sections";

// w27/012: a Key Value's Metrics page and its loading frames draw the same
// sections. The page is the real route with the real panel; its reads answer
// empty.
const { read, instance } = vi.hoisted(() => ({
  read: {
    series: [],
    loading: false,
    unavailable: false,
    storeUnavailable: false,
    throttled: false,
    error: undefined,
    degradedSources: [],
  },
  // What the cache holds of the instance: nothing before its first read.
  instance: { known: true, inMemory: false },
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
vi.mock("@/features/keyvalue/hooks/use-key-value", () => ({
  useKeyValue: (id: string) => ({
    keyValue: instance.known
      ? {
          id,
          name: "sessions-cache",
          status: "available",
          plan: instance.inMemory ? "free" : "starter",
          inMemory: instance.inMemory,
          suspended: false,
        }
      : null,
    loading: !instance.known,
    error: undefined,
    refetch: vi.fn(),
  }),
}));
vi.mock("@/features/keyvalue/hooks/use-key-value-instance-types", () => ({
  useKeyValueInstanceTypes: () => ({ instanceTypes: [] }),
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

const URL = "/keyvalue/red-main/metrics";

/** The page's column of the last render: its heading and what the route draws. */
async function column(): Promise<Element> {
  const heading = (
    await screen.findAllByRole("heading", { level: 1, name: "Metrics" })
  ).at(-1)!;
  return heading.parentElement!;
}

async function drawPage(): Promise<Element> {
  await renderKeyValuePages({ "/metrics": KeyValueMetricsRoute }, URL);
  const page = await column();
  expect(page.querySelector("[data-skeleton-frame]")).toBeNull();
  return page;
}

async function expectFrame(): Promise<Element> {
  const frame = await column();
  await waitFor(() =>
    expect(
      frame.querySelector('[data-route-skeleton="keyvalue-metrics"]'),
    ).not.toBeNull(),
  );
  return frame;
}

/** The layout's frame, while the instance is read. */
async function drawFrame(): Promise<Element> {
  await renderDatastorePendingFrame("keyValue", URL);
  return expectFrame();
}

/** The page's own frame, while its code loads under the ready layout. */
async function drawRouteFrame(): Promise<Element> {
  const { options } = KeyValueMetricsRoute;
  await renderKeyValuePages(
    {
      "/metrics": {
        options: { ...options, component: options.pendingComponent },
      },
    },
    URL,
  );
  return expectFrame();
}

const part = (root: Element, name: string) =>
  root.querySelector(
    `[data-page-section="${name}"], [data-skeleton-region="${name}"]`,
  )!;

const chartTitles = (root: Element) =>
  [
    ...part(root, "charts").querySelectorAll(
      "div.text-sm.font-medium.text-foreground",
    ),
  ].map((title) => title.textContent);

const WITH_DISK = [
  "Disk",
  "Disk Activity",
  "CPU",
  "Memory",
  "Active Connections",
];

beforeEach(() => {
  instance.known = true;
  instance.inMemory = false;
});

describe("a Key Value's Metrics page and its loading frames", () => {
  it.each([
    ["with a disk", false, WITH_DISK],
    ["in memory", true, WITH_DISK.slice(1)],
  ])("draw the same sections and charts %s", async (_, inMemory, titles) => {
    instance.inMemory = inMemory;
    const page = await drawPage();
    expect(chartTitles(page)).toEqual(titles);

    for (const frame of [await drawFrame(), await drawRouteFrame()]) {
      expect(expectSameSections(page, frame)).toEqual([
        '<h1> outside the section list: "Metrics"',
        "stream-banner",
        "datastore-metrics",
        "network-metrics",
        "stream-footer",
      ]);
      expect(
        expectSameSections(
          part(page, "datastore-metrics"),
          part(frame, "datastore-metrics"),
        ).slice(1),
      ).toEqual(["metrics-range", "charts"]);
      expect(chartTitles(frame)).toEqual(titles);
      for (const prompt of ["stream-banner", "stream-footer"]) {
        expect(part(frame, prompt).textContent, prompt).toBe(
          part(page, prompt).textContent,
        );
      }
      // Render's upgrade notice, whose link waits for the page.
      const notice = part(frame, "charts").querySelector('[role="note"]');
      expect(notice?.textContent).toBe(
        part(page, "charts").querySelector('[role="note"]')?.textContent,
      );
      expect(Boolean(notice?.closest("[inert]"))).toBe(inMemory);
    }
  });

  // The range's own label too: its trigger is as wide as it (w3-routine/306).
  it("draw the same toolbar", async () => {
    const toolbar = (root: Element) =>
      [...part(root, "metrics-range").children].map((slot) => slot.textContent);
    const ready = toolbar(await drawPage());
    expect(ready).toEqual(["Last 12 hours", "PercentageTotal"]);
    expect(toolbar(await drawFrame())).toEqual(ready);
  });

  it("stand in one with a disk until the instance is known", async () => {
    instance.known = false;
    expect(chartTitles(await drawFrame())).toEqual(WITH_DISK);
  });

  it("draw the same reason for a role that may not read activity", async () => {
    vi.mocked(useCapabilities).mockReturnValue(billingCapabilities());
    const page = await drawPage();
    const frame = await drawFrame();
    for (const root of [page, frame]) {
      expect(root).toHaveTextContent(ACTIVITY_REASON);
      expect(part(root, "datastore-metrics")).toBeNull();
    }
  });
});
