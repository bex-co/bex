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
import { codedGraphQLError } from "@/test/mocks/apollo";

beforeEach(() => {
  mockUseMutation.mockReset();
  mockUseQuery.mockReset();
  toastSuccess.mockReset();
  toastError.mockReset();
});

describe("useEdgeCache", () => {
  it("sends setCacheProfile with the chosen profile and toasts nothing, as Render's save does", async () => {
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
    expect(toastSuccess).not.toHaveBeenCalled();
    expect(result.current.saveErrorKey).toBeNull();
  });

  it("marks a refused save for the field, with no toast, until the next save or a clear", async () => {
    const mutate = vi
      .fn()
      .mockResolvedValue({})
      .mockRejectedValueOnce(
        new CombinedGraphQLErrors({
          errors: [
            {
              message:
                "cacheProfile must be no-cache: edge caching is not available for free web services; choose a paid plan first",
            },
          ],
        } as never),
      )
      .mockRejectedValueOnce(new Error("network"));
    mockUseMutation.mockReturnValue([mutate]);
    const { result } = renderHook(() => useEdgeCache());
    const save = (ok: boolean) =>
      act(async () => {
        expect(
          await result.current.setCacheProfile("srv-web", "origin-controlled"),
        ).toBe(ok);
      });

    await save(false);
    expect(result.current.saveErrorKey).toBe("services.edgeCachingSaveError");
    act(() => result.current.clearSaveError());
    expect(result.current.saveErrorKey).toBeNull();

    await save(false);
    expect(result.current.saveErrorKey).toBe("services.edgeCachingSaveError");
    await save(true);
    expect(result.current.saveErrorKey).toBeNull();
    expect(toastSuccess).not.toHaveBeenCalled();
    expect(toastError).not.toHaveBeenCalled();
  });

  it("does not call a save that may have gone through a failure", async () => {
    mockUseMutation.mockReturnValue([
      vi.fn().mockRejectedValue(codedGraphQLError("WRITE_OUTCOME_UNKNOWN")),
    ]);
    const { result } = renderHook(() => useEdgeCache());
    await act(async () => {
      await result.current.setCacheProfile("srv-web", "no-cache");
    });
    expect(result.current.saveErrorKey).toBe("common.outcomeUnknown");
  });

  it("purges without promising a restart, as Render's CDN purge needs none", async () => {
    const mutate = vi.fn().mockResolvedValue({});
    mockUseMutation.mockReturnValue([mutate]);
    const { result } = renderHook(() => useEdgeCache());

    await act(async () => {
      expect(await result.current.purgeCache("srv-web")).toBe(true);
    });

    expect(mutate).toHaveBeenCalledWith({ variables: { id: "srv-web" } });
    expect(toastSuccess).not.toHaveBeenCalled();
  });

  it("toasts a failed purge, which has no field to read under", async () => {
    mockUseMutation.mockReturnValue([
      vi.fn().mockRejectedValue(new Error("network")),
    ]);
    const { result } = renderHook(() => useEdgeCache());

    await act(async () => {
      expect(await result.current.purgeCache("srv-web")).toBe(false);
    });
    expect(toastError).toHaveBeenCalledTimes(1);
    expect(result.current.saveErrorKey).toBeNull();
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
        (a) => [
          a.name.value,
          a.value.kind === "ListValue"
            ? a.value.values.map((v) => ("value" in v ? v.value : null))
            : "value" in a.value
              ? a.value.value
              : null,
        ],
      ),
    );
    // Render's shape: `include` and no time bound, so an event of any age
    // counts and a Restart does not (w1/m1201).
    expect(Object.keys(args).sort()).toEqual(["include", "limit", "serviceId"]);
    expect(args.include).toEqual([
      "deploy_started",
      "edge_cache_purged",
      "edge_cache_enabled",
    ]);
    expect(args.limit).toBe("1");
    expect(options.variables).toEqual({ serviceId: "srv-web" });
    expect(options.skip).toBe(false);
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
