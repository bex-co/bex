import { describe, it, expect, vi, beforeEach } from "vitest";
import { renderHook } from "@testing-library/react";
import { CombinedGraphQLErrors } from "@apollo/client/errors";
import { codedGraphQLError } from "@/test/mocks/apollo";
import { useMetrics } from "@/features/metrics/hooks/use-metrics";

const mockUseQuery = vi.fn();

vi.mock("@apollo/client/react", () => ({
  useQuery: (...args: unknown[]) => mockUseQuery(...args),
}));

describe("useMetrics", () => {
  beforeEach(() => {
    mockUseQuery.mockReset();
  });

  it("builds a Render-shaped MetricsQueryInput with a RESOURCE filter", () => {
    mockUseQuery.mockReturnValue({
      data: undefined,
      loading: true,
      error: undefined,
    });

    renderHook(() =>
      useMetrics("beancount-cms-v2", "cpu", {
        quantile: 0.95,
      }),
    );

    expect(mockUseQuery).toHaveBeenCalledWith(
      expect.anything(),
      expect.objectContaining({
        variables: {
          query: {
            filters: [{ field: "RESOURCE", values: ["beancount-cms-v2"] }],
            name: "CPU",
            start: undefined,
            end: undefined,
            resolution: undefined,
            parameters: [{ quantile: 0.95 }],
            aggregateAllMethod: undefined,
          },
        },
        pollInterval: 25_000,
      }),
    );
  });

  it("sends the status codes as one STATUS_CODE filters entry and group-by as aggregateBy", () => {
    mockUseQuery.mockReturnValue({
      data: undefined,
      loading: true,
      error: undefined,
    });

    renderHook(() =>
      useMetrics("app", "http_requests", {
        statusCodes: ["5xx", "404"],
        groupBy: "status",
      }),
    );

    expect(mockUseQuery).toHaveBeenCalledWith(
      expect.anything(),
      expect.objectContaining({
        variables: expect.objectContaining({
          query: expect.objectContaining({
            filters: [
              { field: "RESOURCE", values: ["app"] },
              { field: "STATUS_CODE", values: ["5xx", "404"] },
            ],
            aggregateBy: ["STATUS_CODE"],
          }),
        }),
      }),
    );

    renderHook(() => useMetrics("app", "http_requests", { groupBy: "method" }));
    expect(mockUseQuery).toHaveBeenLastCalledWith(
      expect.anything(),
      expect.objectContaining({
        variables: expect.objectContaining({
          query: expect.objectContaining({
            filters: [{ field: "RESOURCE", values: ["app"] }],
            aggregateBy: ["METHOD"],
          }),
        }),
      }),
    );

    renderHook(() => useMetrics("app", "http_requests", { groupBy: "host" }));
    expect(mockUseQuery).toHaveBeenLastCalledWith(
      expect.anything(),
      expect.objectContaining({
        variables: expect.objectContaining({
          query: expect.objectContaining({
            filters: [{ field: "RESOURCE", values: ["app"] }],
            aggregateBy: ["HOST"],
          }),
        }),
      }),
    );
  });

  it("sends aggregateAllMethod: MAX for a limit metric when aggregateMax is set", () => {
    mockUseQuery.mockReturnValue({
      data: undefined,
      loading: true,
      error: undefined,
    });

    renderHook(() => useMetrics("app", "memory_limit", { aggregateMax: true }));

    expect(mockUseQuery).toHaveBeenCalledWith(
      expect.anything(),
      expect.objectContaining({
        variables: expect.objectContaining({
          query: expect.objectContaining({
            name: "MEMORY_LIMIT",
            aggregateAllMethod: "MAX",
          }),
        }),
      }),
    );
  });

  it("sends percentage: true for a server-side percentage read (w5/m90)", () => {
    mockUseQuery.mockReturnValue({
      data: undefined,
      loading: true,
      error: undefined,
    });

    renderHook(() => useMetrics("app", "cpu", { percentage: true }));

    expect(mockUseQuery).toHaveBeenCalledWith(
      expect.anything(),
      expect.objectContaining({
        variables: expect.objectContaining({
          query: expect.objectContaining({
            name: "CPU",
            percentage: true,
          }),
        }),
      }),
    );
  });

  it("omits the percentage variable for an absolute read", () => {
    mockUseQuery.mockReturnValue({
      data: undefined,
      loading: true,
      error: undefined,
    });

    renderHook(() => useMetrics("app", "cpu", {}));

    expect(mockUseQuery).toHaveBeenCalledWith(
      expect.anything(),
      expect.objectContaining({
        variables: expect.objectContaining({
          query: expect.not.objectContaining({
            percentage: true,
          }),
        }),
      }),
    );
  });

  // w6/m868: Render's Outbound Bandwidth chart reads ENRICHED_BANDWIDTH, a
  // series per traffic type; plain bandwidth stays the BANDWIDTH total.
  it("reads bandwidth by traffic type as ENRICHED_BANDWIDTH, and the total as BANDWIDTH", () => {
    mockUseQuery.mockReturnValue({ data: undefined, loading: true });

    renderHook(() => useMetrics("web", "bandwidth", { byTrafficType: true }));
    expect(mockUseQuery.mock.calls.at(-1)?.[1].variables.query.name).toBe(
      "ENRICHED_BANDWIDTH",
    );
    renderHook(() => useMetrics("web", "bandwidth"));
    expect(mockUseQuery.mock.calls.at(-1)?.[1].variables.query.name).toBe(
      "BANDWIDTH",
    );
    // The option names only bandwidth's split.
    renderHook(() => useMetrics("web", "cpu", { byTrafficType: true }));
    expect(mockUseQuery.mock.calls.at(-1)?.[1].variables.query.name).toBe(
      "CPU",
    );
  });

  it("reports every traffic type's degraded source, once each", () => {
    const series = (source: string, degraded?: string) => ({
      unit: "bytes",
      labels: [
        { field: "TRAFFIC_SOURCE", value: source },
        ...(degraded ? [{ field: "degraded_sources", value: degraded }] : []),
      ],
      values: [],
    });
    mockUseQuery.mockReturnValue({
      data: {
        metrics: {
          series: [
            series("http", "http"),
            series("websocket"),
            series("nat", "direct,http"),
          ],
        },
      },
      loading: false,
    });

    const { result } = renderHook(() =>
      useMetrics("web", "bandwidth", { byTrafficType: true }),
    );

    expect(result.current.degradedSources).toEqual(["http", "direct"]);
  });

  it("defaults to a 25s poll interval and honors an override", () => {
    mockUseQuery.mockReturnValue({
      data: undefined,
      loading: false,
      error: undefined,
    });

    renderHook(() => useMetrics("app", "cpu", { pollIntervalMs: 5_000 }));

    expect(mockUseQuery).toHaveBeenCalledWith(
      expect.anything(),
      expect.objectContaining({ pollInterval: 5_000 }),
    );
  });

  it("maps GraphQL series into ChartSeries, dropping null entries", () => {
    mockUseQuery.mockReturnValue({
      loading: false,
      error: undefined,
      data: {
        metrics: {
          series: [
            {
              unit: "bytes",
              labels: [
                { field: "RESOURCE", value: "beancount-cms-v2" },
                { field: "INSTANCE", value: "web-1" },
                null, // a malformed label must not crash the mapping
              ],
              values: [
                { time: "2026-07-06T09:00:00Z", value: 1024 },
                { time: null, value: 2048 }, // dropped: no time
              ],
            },
            null, // a malformed series must not crash the mapping
          ],
        },
      },
    });

    const { result } = renderHook(() =>
      useMetrics("beancount-cms-v2", "memory"),
    );

    expect(result.current.series).toEqual([
      {
        unit: "bytes",
        labels: { RESOURCE: "beancount-cms-v2", INSTANCE: "web-1" },
        points: [{ timestamp: "2026-07-06T09:00:00Z", value: 1024 }],
      },
    ]);
    expect(result.current.unavailable).toBe(false);
  });

  it("reports unavailable (not a generic error) when bex-api has no source wired", () => {
    const unavailableError = codedGraphQLError("METRICS_UNAVAILABLE");
    mockUseQuery.mockReturnValue({
      data: undefined,
      loading: false,
      error: unavailableError,
    });

    const { result } = renderHook(() => useMetrics("app", "http_requests"));

    expect(result.current.unavailable).toBe(true);
    expect(result.current.error).toBeUndefined();
    expect(result.current.series).toEqual([]);
  });

  it("surfaces an unrelated GraphQL error as a real error, not unavailable", () => {
    const otherError = new CombinedGraphQLErrors({
      errors: [{ message: "not found" }],
    } as never);
    mockUseQuery.mockReturnValue({
      data: undefined,
      loading: false,
      error: otherError,
    });

    const { result } = renderHook(() => useMetrics("nope", "cpu"));

    expect(result.current.unavailable).toBe(false);
    expect(result.current.error).toBe(otherError);
  });

  it("sends hosts and paths as one HOST and one PATH filters entry alongside RESOURCE, and none for an empty list (w5/m58, w6/m870)", () => {
    mockUseQuery.mockReturnValue({
      data: undefined,
      loading: true,
      error: undefined,
    });

    renderHook(() =>
      useMetrics("app", "http_requests", {
        statusCodes: [],
        hosts: ["web.onbex.co"],
        paths: ["/api", "/health"],
      }),
    );

    expect(mockUseQuery).toHaveBeenCalledWith(
      expect.anything(),
      expect.objectContaining({
        variables: expect.objectContaining({
          query: expect.objectContaining({
            filters: [
              { field: "RESOURCE", values: ["app"] },
              { field: "HOST", values: ["web.onbex.co"] },
              { field: "PATH", values: ["/api", "/health"] },
            ],
          }),
        }),
      }),
    );
  });

  it("reports storeUnavailable (not a generic error) when a host/path filter hits no log store (w5/m58)", () => {
    const storeError = codedGraphQLError("LOG_STORE_UNAVAILABLE");
    mockUseQuery.mockReturnValue({
      data: undefined,
      loading: false,
      error: storeError,
    });

    const { result } = renderHook(() =>
      useMetrics("app", "http_requests", { hosts: ["web.onbex.co"] }),
    );

    expect(result.current.storeUnavailable).toBe(true);
    expect(result.current.unavailable).toBe(false);
    expect(result.current.error).toBeUndefined();
  });

  it("gates polling on tab visibility (w9/m62 t001)", () => {
    mockUseQuery.mockReturnValue({
      data: undefined,
      loading: true,
      error: undefined,
    });
    renderHook(() => useMetrics("svc", "cpu", { quantile: 0.95 }));
    const opts = mockUseQuery.mock.calls[0][1] as {
      skipPollAttempt?: () => boolean;
    };
    // The gate must be wired so a hidden tab skips the poll tick; assert it's
    // the shared predicate and that it reflects document visibility.
    expect(typeof opts.skipPollAttempt).toBe("function");
    vi.spyOn(document, "hidden", "get").mockReturnValue(true);
    expect(opts.skipPollAttempt!()).toBe(true);
    vi.restoreAllMocks();
  });
});
