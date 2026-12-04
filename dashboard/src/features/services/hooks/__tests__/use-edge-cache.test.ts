import { act, renderHook } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { CombinedGraphQLErrors } from "@apollo/client/errors";

const mockUseMutation = vi.fn();
const mockUseQuery = vi.fn();
vi.mock("@apollo/client/react", () => ({
  useMutation: (...args: unknown[]) => mockUseMutation(...args),
  useQuery: (...args: unknown[]) => mockUseQuery(...args),
}));

const toastSuccess = vi.fn();
const toastError = vi.fn();
vi.mock("sonner", () => ({
  toast: {
    success: (...args: unknown[]) => toastSuccess(...args),
    error: (...args: unknown[]) => toastError(...args),
  },
}));

import {
  EDGE_CACHE_EVENT_TYPES,
  useEdgeCache,
  useEdgeCacheEvents,
} from "@/features/services/hooks/use-edge-cache";

beforeEach(() => {
  mockUseMutation.mockReset();
  mockUseQuery.mockReset();
  toastSuccess.mockReset();
  toastError.mockReset();
});

describe("useEdgeCache", () => {
  it("sends setCacheProfile with the chosen profile and reports success", async () => {
    const mutate = vi.fn().mockResolvedValue({});
    mockUseMutation.mockReturnValue([mutate]);
    const { result } = renderHook(() => useEdgeCache());

    await act(async () => {
      expect(
        await result.current.setCacheProfile("srv-web", "origin-controlled"),
      ).toBe(true);
    });

    expect(mutate).toHaveBeenCalledWith({
      variables: { id: "srv-web", profile: "origin-controlled" },
    });
    expect(toastSuccess).toHaveBeenCalledWith("Edge caching updated.");
  });

  it("surfaces bex-api's free-plan refusal instead of a false success", async () => {
    mockUseMutation.mockReturnValue([
      vi.fn().mockRejectedValue(
        new CombinedGraphQLErrors({
          errors: [
            {
              message:
                "edge caching is not available for free web services; choose a paid plan first",
            },
          ],
        } as never),
      ),
    ]);
    const { result } = renderHook(() => useEdgeCache());

    await act(async () => {
      expect(
        await result.current.setCacheProfile("srv-web", "origin-controlled"),
      ).toBe(false);
    });

    expect(toastSuccess).not.toHaveBeenCalled();
    expect(toastError).toHaveBeenCalledWith(
      expect.stringContaining("not available for free web services"),
    );
  });

  it("purges without promising a restart, as Render's CDN purge needs none", async () => {
    const mutate = vi.fn().mockResolvedValue({});
    mockUseMutation.mockReturnValue([mutate]);
    const { result } = renderHook(() => useEdgeCache());

    await act(async () => {
      expect(await result.current.purgeCache("srv-web")).toBe(true);
    });

    expect(mutate).toHaveBeenCalledWith({ variables: { id: "srv-web" } });
    expect(toastSuccess).toHaveBeenCalledWith("Cache purge started.");
  });
});

describe("useEdgeCacheEvents", () => {
  it("queries the edge-cache event types within a 720h window and maps actor emails", () => {
    const refetch = vi.fn().mockResolvedValue({});
    mockUseQuery.mockReturnValue({
      data: {
        serviceEvents: [
          {
            id: "evt-1",
            type: "edge_cache_purged",
            timestamp: "2026-12-04T10:00:00Z",
            details: {
              edgeCacheTrigger: {
                user: { id: "usr-1", email: "alice@example.com" },
              },
            },
          },
          {
            id: "evt-2",
            type: "edge_cache_enabled",
            timestamp: "2026-12-04T09:00:00Z",
            details: { edgeCacheTrigger: { user: { id: "usr-2", email: "" } } },
          },
          null,
        ],
      },
      loading: false,
      refetch,
    });

    const { result } = renderHook(() => useEdgeCacheEvents("srv-web"));

    const [, options] = mockUseQuery.mock.calls[0];
    expect(options.variables.serviceId).toBe("srv-web");
    expect(options.variables.type).toBe(EDGE_CACHE_EVENT_TYPES);
    expect(options.variables.limit).toBe(5);
    const spanMs =
      Date.parse(options.variables.endTime) -
      Date.parse(options.variables.startTime);
    expect(spanMs).toBe(720 * 60 * 60 * 1000);

    expect(result.current.loading).toBe(false);
    expect(result.current.events).toEqual([
      {
        id: "evt-1",
        type: "edge_cache_purged",
        timestamp: "2026-12-04T10:00:00Z",
        actorEmail: "alice@example.com",
      },
      {
        id: "evt-2",
        type: "edge_cache_enabled",
        timestamp: "2026-12-04T09:00:00Z",
        actorEmail: null,
      },
    ]);

    act(() => {
      result.current.refresh();
    });
    expect(refetch).toHaveBeenCalledTimes(1);
    const refreshedVars = refetch.mock.calls[0][0];
    expect(refreshedVars.serviceId).toBe("srv-web");
    expect(refreshedVars.type).toBe(EDGE_CACHE_EVENT_TYPES);
    expect(
      Date.parse(refreshedVars.endTime) - Date.parse(refreshedVars.startTime),
    ).toBe(720 * 60 * 60 * 1000);
    expect(Date.parse(refreshedVars.endTime)).toBeGreaterThan(
      Date.parse(options.variables.endTime),
    );
  });

  it("degrades silently to an empty list when data is unavailable", () => {
    mockUseQuery.mockReturnValue({
      data: undefined,
      loading: false,
      refetch: vi.fn().mockRejectedValue(new Error("network")),
    });

    const { result } = renderHook(() => useEdgeCacheEvents("srv-web"));
    expect(result.current.events).toEqual([]);
    expect(result.current.loading).toBe(false);
    expect(() => result.current.refresh()).not.toThrow();
  });
});
