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
  useEdgeCache,
  useEdgeCacheLastPurge,
} from "@/features/services/hooks/use-edge-cache";
import { EdgeCacheLastPurgeDocument } from "@/graphql/definitions";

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

describe("useEdgeCacheLastPurge", () => {
  it("asks for the newest deploy start, purge or enable, as Render's section does", () => {
    mockUseQuery.mockReturnValue({
      data: undefined,
      loading: true,
      refetch: vi.fn(),
    });

    const { result } = renderHook(() => useEdgeCacheLastPurge("srv-web"));

    const [document, options] = mockUseQuery.mock.calls[0];
    expect(document).toBe(EdgeCacheLastPurgeDocument);
    const field = EdgeCacheLastPurgeDocument.definitions
      .flatMap((d) => ("selectionSet" in d ? d.selectionSet.selections : []))
      .find((s) => s.kind === "Field" && s.name.value === "serviceEvents");
    const args = Object.fromEntries(
      (field && "arguments" in field ? (field.arguments ?? []) : []).map(
        (a) => [a.name.value, "value" in a.value ? a.value.value : null],
      ),
    );
    expect(args.type).toBe(
      "deploy_started,edge_cache_purged,edge_cache_enabled",
    );
    expect(args.limit).toBe("1");
    expect(options.variables.serviceId).toBe("srv-web");
    expect(options.skip).toBe(false);
    // bex-api's widest event window, with no end, so an event made after the
    // page opened is read too.
    expect(Object.keys(options.variables).sort()).toEqual([
      "serviceId",
      "startTime",
    ]);
    const span = Date.now() - Date.parse(options.variables.startTime);
    expect(span).toBeGreaterThanOrEqual(720 * 60 * 60 * 1000);
    expect(span).toBeLessThan(720 * 60 * 60 * 1000 + 60_000);
    // Loading before the first answer, so the row shows no "Never" yet.
    expect(result.current.loading).toBe(true);
    expect(result.current.lastPurge).toBeNull();
  });

  it("reads the newest event and refetches it on refresh", () => {
    const refetch = vi.fn().mockResolvedValue({});
    mockUseQuery.mockReturnValue({
      data: {
        serviceEvents: [
          {
            type: "edge_cache_purged",
            timestamp: "2026-12-04T10:00:00Z",
            details: {
              trigger: null,
              edgeCacheTrigger: {
                manual: true,
                system: false,
                user: {
                  id: "usr-1",
                  email: "alice@example.com",
                  avatarDownload: { url: "https://avatars.example/a.png" },
                },
              },
            },
          },
        ],
      },
      loading: false,
      refetch,
    });

    const { result } = renderHook(() => useEdgeCacheLastPurge("srv-web"));

    expect(result.current.loading).toBe(false);
    expect(result.current.lastPurge).toEqual({
      timestamp: "2026-12-04T10:00:00Z",
      by: {
        email: "alice@example.com",
        avatarURL: "https://avatars.example/a.png",
      },
    });
    act(() => {
      result.current.refresh();
    });
    expect(refetch).toHaveBeenCalledTimes(1);
  });

  it("asks nothing for a service that caches nothing", () => {
    const refetch = vi.fn();
    mockUseQuery.mockReturnValue({ data: undefined, loading: false, refetch });

    const { result } = renderHook(() =>
      useEdgeCacheLastPurge("srv-web", false),
    );

    expect(mockUseQuery.mock.calls[0][1].skip).toBe(true);
    act(() => {
      result.current.refresh();
    });
    expect(refetch).not.toHaveBeenCalled();
    expect(result.current.lastPurge).toBeNull();
  });

  it("reads Never when the events cannot be read", () => {
    mockUseQuery.mockReturnValue({
      data: undefined,
      loading: false,
      refetch: vi.fn().mockRejectedValue(new Error("network")),
    });

    const { result } = renderHook(() => useEdgeCacheLastPurge("srv-web"));
    expect(result.current.lastPurge).toBeNull();
    expect(result.current.loading).toBe(false);
    expect(() => result.current.refresh()).not.toThrow();
  });
});
