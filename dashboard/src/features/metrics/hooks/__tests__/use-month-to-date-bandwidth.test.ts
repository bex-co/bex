import { describe, it, expect, vi, beforeEach } from "vitest";
import { renderHook } from "@testing-library/react";
import { useMonthToDateBandwidth } from "@/features/metrics/hooks/use-month-to-date-bandwidth";

const mockUseQuery = vi.fn();

vi.mock("@apollo/client/react", () => ({
  useQuery: (...args: unknown[]) => mockUseQuery(...args),
}));

const MONTH = {
  egressBandwidthMB: 6,
  httpEgressBandwidthMB: 1,
  natEgressBandwidthMB: 2,
  privateLinkEgressBandwidthMB: 0,
  websocketEgressBandwidthMB: 3,
  degradedSources: ["direct", null],
};

// w6/m868: Render's "Usage this month" lists each traffic type under the
// total, and shows the box only once all five figures are known.
describe("useMonthToDateBandwidth", () => {
  beforeEach(() => mockUseQuery.mockReset());

  it("reads the total and each traffic type's figure for the resource", () => {
    mockUseQuery.mockReturnValue({
      data: { monthToDateBandwidth: MONTH },
      loading: false,
    });

    const { result } = renderHook(() => useMonthToDateBandwidth("dpg-x"));

    expect(mockUseQuery.mock.calls[0][1].variables).toEqual({
      resourceId: "dpg-x",
    });
    expect(result.current.figures).toEqual({
      total: 6,
      http: 1,
      websocket: 3,
      nat: 2,
      privatelink: 0,
    });
    expect(result.current.degradedSources).toEqual(["direct"]);
  });

  it("has no figures while any of the five is unknown", () => {
    for (const data of [
      undefined,
      { monthToDateBandwidth: null },
      { monthToDateBandwidth: { ...MONTH, natEgressBandwidthMB: null } },
    ]) {
      mockUseQuery.mockReturnValue({ data, loading: false });
      const { result } = renderHook(() => useMonthToDateBandwidth("srv-x"));
      expect(result.current.figures).toBeNull();
    }
  });
});
