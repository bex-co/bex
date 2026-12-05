import { beforeEach, describe, expect, it, vi } from "vitest";
import { renderHook } from "@testing-library/react";
import { useProjectMetrics } from "../use-project-metrics";

// A Service Metrics chart (w3/m508) reads the view's project, filter document
// and, since w8/427, the region its Region picker names: Render's REGION
// beside PROJECT.

const mockUseQuery = vi.fn();
vi.mock("@apollo/client/react", () => ({
  useQuery: (...args: unknown[]) => mockUseQuery(...args),
}));

const DOC = { filters: [], version: 1 };

describe("useProjectMetrics", () => {
  beforeEach(() => {
    mockUseQuery.mockReset();
    mockUseQuery.mockReturnValue({
      data: undefined,
      loading: true,
      error: undefined,
    });
  });

  it("names the view's region in the chart's query", () => {
    renderHook(() =>
      useProjectMetrics(
        { project: "prj-observed", filterDocument: DOC, region: "frankfurt" },
        "cpu",
      ),
    );
    expect(mockUseQuery.mock.calls.at(-1)?.[1].variables.query).toMatchObject({
      project: "prj-observed",
      filterDocument: DOC,
      region: "frankfurt",
      name: "CPU",
    });
  });

  it("names no region for a project in one", () => {
    renderHook(() =>
      useProjectMetrics(
        { project: "prj-observed", filterDocument: DOC },
        "cpu",
      ),
    );
    expect(
      mockUseQuery.mock.calls.at(-1)?.[1].variables.query.region,
    ).toBeUndefined();
  });
});
