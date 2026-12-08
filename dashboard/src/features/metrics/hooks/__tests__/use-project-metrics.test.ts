import { beforeEach, describe, expect, it, vi } from "vitest";
import { renderHook } from "@testing-library/react";
import { useProjectChart } from "../use-project-metrics";

// One chart of a project's Service Metrics page (w2/m853) sends GraphQL
// `metrics(query:)` as Render's page does: PROJECT, REGION when the Region
// picker names one, and the section's RESOURCE_TYPE in `filters`, the view's
// filter document beside them.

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
    renderHook(() =>
      useProjectChart(
        { project: "prj-1", filterDocument: DOC, region: "frankfurt" },
        ["server"],
        LATENCY,
        WINDOW,
      ),
    );
    expect(lastOptions().variables.query).toEqual({
      filters: [
        { field: "PROJECT", values: ["prj-1"] },
        { field: "REGION", values: ["frankfurt"] },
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
  });

  it("names no region for a project in one, and no percentile off latency", () => {
    renderHook(() =>
      useProjectChart(
        { project: "prj-1", filterDocument: DOC },
        ["postgres"],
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
  });

  it("reads nothing for a section with no resource type, or when told not to", () => {
    const scope = { project: "prj-1", filterDocument: DOC };
    renderHook(() => useProjectChart(scope, [], LATENCY, WINDOW));
    expect(lastOptions().skip).toBe(true);
    renderHook(() =>
      useProjectChart(scope, ["server"], LATENCY, WINDOW, { skip: true }),
    );
    expect(lastOptions().skip).toBe(true);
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
        { project: "prj-1", filterDocument: DOC },
        ["server", "cron_job"],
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
  });
});
