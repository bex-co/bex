import { beforeEach, describe, expect, it, vi } from "vitest";
import { renderHook } from "@testing-library/react";
import { useProjectChart } from "../use-project-metrics";

// One chart of a project's Service Metrics page (w2/m853, w2/m854) sends
// GraphQL `metrics(query:)` as Render's page does: PROJECT, ENVIRONMENT when
// one is picked, and the section's RESOURCE_TYPE in `filters`, the page's
// document beside them. It names no REGION: every resource runs in bex's one
// data center (ADR128 D5).

const mockUseQuery = vi.fn();
vi.mock("@apollo/client/react", () => ({
  useQuery: (...args: unknown[]) => mockUseQuery(...args),
}));

const DOC = {
  version: 1,
  filters: [{ field: "ENVIRONMENT", operator: "IS", values: ["evm-prod"] }],
};
const WINDOW = {
  startTime: "2026-12-07T22:00:00.000Z",
  endTime: "2026-12-08T10:00:00.000Z",
};
const LATENCY = {
  name: "HTTP_LATENCY",
  aggregationMethod: "QUANTILE",
  aggregateBy: ["RESOURCE"],
  quantile: 0.9,
  resolution: 240,
};

const lastOptions = () => mockUseQuery.mock.calls.at(-1)?.[1];

describe("useProjectChart", () => {
  beforeEach(() => {
    mockUseQuery.mockReset();
    mockUseQuery.mockReturnValue({
      data: undefined,
      loading: true,
      error: undefined,
    });
  });

  it("sends Render's query for the section's resource types", () => {
    const { result } = renderHook(() =>
      useProjectChart(
        {
          project: "prj-1",
          environmentId: "evm-prod",
          resourceTypes: ["server"],
          filterDocument: DOC,
        },
        LATENCY,
        WINDOW,
      ),
    );
    expect(lastOptions().variables.query).toEqual({
      filters: [
        { field: "PROJECT", values: ["prj-1"] },
        { field: "ENVIRONMENT", values: ["evm-prod"] },
        { field: "RESOURCE_TYPE", values: ["server"] },
      ],
      filterDocument: DOC,
      name: "HTTP_LATENCY",
      start: WINDOW.startTime,
      end: WINDOW.endTime,
      resolution: 240,
      aggregationMethod: "QUANTILE",
      aggregateBy: ["RESOURCE"],
      parameters: [{ quantile: 0.9 }],
    });
    expect(lastOptions().skip).toBe(false);
    // Still reading: not answered.
    expect(result.current.answered).toBe(false);
  });

  it("names no environment unless picked, no percentile off latency, and no document on a custom range", () => {
    renderHook(() =>
      useProjectChart(
        { project: "prj-1", resourceTypes: ["postgres"] },
        { name: "MEMORY", aggregationMethod: "NONE", resolution: 30 },
        WINDOW,
      ),
    );
    const query = lastOptions().variables.query;
    expect(query.filters.map((f: { field: string }) => f.field)).toEqual([
      "PROJECT",
      "RESOURCE_TYPE",
    ]);
    expect(query.parameters).toBeUndefined();
    expect(query.aggregateBy).toBeUndefined();
    expect(query.filterDocument).toBeUndefined();
  });

  it("reads nothing for a section with no resource type, or when told not to", () => {
    const scope = { project: "prj-1", filterDocument: DOC };
    renderHook(() =>
      useProjectChart({ ...scope, resourceTypes: [] }, LATENCY, WINDOW),
    );
    expect(lastOptions().skip).toBe(true);
    const { result } = renderHook(() =>
      useProjectChart(
        { ...scope, resourceTypes: ["server"] },
        LATENCY,
        WINDOW,
        {
          skip: true,
        },
      ),
    );
    expect(lastOptions().skip).toBe(true);
    // A read never sent counts as answered (Hobby's Response Times).
    expect(result.current.answered).toBe(true);
  });

  it("is not answered on the render its read is first sent in, before Apollo reports loading", () => {
    mockUseQuery.mockReturnValue({
      data: undefined,
      loading: false,
      error: undefined,
    });
    const { result } = renderHook(() =>
      useProjectChart(
        { project: "prj-1", resourceTypes: ["server"] },
        LATENCY,
        WINDOW,
      ),
    );
    expect(result.current.answered).toBe(false);
  });

  it("answers the series it read", () => {
    mockUseQuery.mockReturnValue({
      data: {
        metrics: {
          series: [
            {
              unit: "cpu",
              labels: [{ field: "RESOURCE", value: "srv-web" }],
              values: [{ time: "2026-12-08T10:00:00Z", value: 0.5 }],
            },
          ],
        },
      },
      loading: false,
      error: undefined,
    });
    const { result } = renderHook(() =>
      useProjectChart(
        {
          project: "prj-1",
          resourceTypes: ["server", "cron_job"],
          filterDocument: DOC,
        },
        { name: "CPU", aggregationMethod: "NONE", resolution: 30 },
        WINDOW,
      ),
    );
    expect(result.current.series).toEqual([
      {
        unit: "cpu",
        labels: { RESOURCE: "srv-web" },
        points: [{ timestamp: "2026-12-08T10:00:00Z", value: 0.5 }],
      },
    ]);
    expect(result.current.answered).toBe(true);
  });

  it("names each source its series' degraded_sources labels name, once", () => {
    const read = (...degraded: (string | undefined)[]) => {
      mockUseQuery.mockReturnValue({
        data: {
          metrics: {
            series: degraded.map((sources, i) => ({
              unit: "MB",
              labels: [
                { field: "RESOURCE", value: `srv-${i}` },
                ...(sources
                  ? [{ field: "degraded_sources", value: sources }]
                  : []),
              ],
              values: [{ time: "2026-12-08T10:00:00Z", value: 0 }],
            })),
          },
        },
        loading: false,
        error: undefined,
      });
      return renderHook(() =>
        useProjectChart(
          { project: "prj-1", resourceTypes: ["server"] },
          { name: "BANDWIDTH", aggregationMethod: "NONE", resolution: 30 },
          WINDOW,
        ),
      ).result.current.degradedSources;
    };
    expect([...read("http", "direct,http", undefined)].sort()).toEqual([
      "direct",
      "http",
    ]);
    expect(read(undefined, undefined)).toEqual([]);
  });

  // Render's project page shows an error where its service pages keep the old
  // chart (w39/001).
  it("keeps the last answer while another filter is read, and drops it if that read fails", () => {
    const answered = {
      data: {
        metrics: { series: [{ unit: "cpu", labels: [], values: [] }] },
      },
      loading: false,
      error: undefined,
    };
    mockUseQuery.mockReturnValue(answered);
    const { result, rerender } = renderHook(
      ({ environmentId }: { environmentId?: string }) =>
        useProjectChart(
          { project: "prj-1", environmentId, resourceTypes: ["server"] },
          LATENCY,
          { ...WINDOW, windowKey: "12h" },
        ),
      { initialProps: {} },
    );
    expect(result.current).toMatchObject({ refetching: false, answered: true });

    mockUseQuery.mockReturnValue({
      data: undefined,
      loading: true,
      error: undefined,
    });
    rerender({ environmentId: "evm-prod" });
    expect(result.current.series).toHaveLength(1);
    expect(result.current).toMatchObject({
      refetching: true,
      loading: false,
      answered: false,
    });

    mockUseQuery.mockReturnValue({
      data: undefined,
      loading: false,
      error: new Error("offline"),
    });
    rerender({ environmentId: "evm-prod" });
    expect(result.current.series).toEqual([]);
    expect(result.current.error).toBeDefined();
  });
});
