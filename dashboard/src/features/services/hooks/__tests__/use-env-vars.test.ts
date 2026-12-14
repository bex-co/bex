import { describe, it, expect, vi, beforeEach } from "vitest";
import { renderHook, act, waitFor } from "@testing-library/react";

const mockUseQuery = vi.fn();
const mockUseMutation = vi.fn();
const mockClientQuery = vi.fn();
const mockApolloClient = { query: mockClientQuery };
vi.mock("@apollo/client/react", () => ({
  useQuery: (...args: unknown[]) => mockUseQuery(...args),
  useMutation: (...args: unknown[]) => mockUseMutation(...args),
  useApolloClient: () => mockApolloClient,
}));

const toastSuccess = vi.fn();
const toastError = vi.fn();
vi.mock("sonner", () => ({
  toast: {
    success: (...a: unknown[]) => toastSuccess(...a),
    error: (...a: unknown[]) => toastError(...a),
  },
}));

import {
  useEnvVarKeys,
  useRevealEnvVar,
  useEnvVarMutations,
} from "@/features/services/hooks/use-env-vars";

beforeEach(() => {
  mockUseQuery.mockReset();
  mockUseMutation.mockReset();
  mockClientQuery.mockReset();
  toastSuccess.mockReset();
  toastError.mockReset();
});

describe("useEnvVarKeys", () => {
  it("maps the paged env-var envelope to keys only, dropping nulls; id falls back to key", () => {
    mockUseQuery.mockReturnValue({
      data: {
        envVars: [
          {
            envVar: { __typename: "EnvVarListValue", id: "FOO", key: "FOO" },
            cursor: "FOO",
          },
          {
            envVar: { __typename: "EnvVarListValue", id: null, key: "BAR" },
            cursor: "BAR",
          },
          null,
          {
            envVar: { __typename: "EnvVarListValue", id: "x", key: null },
            cursor: "x",
          },
        ],
      },
      loading: false,
      error: undefined,
      refetch: vi.fn(),
    });

    const { result } = renderHook(() => useEnvVarKeys("web"));
    expect(result.current.keys).toEqual([
      { id: "BAR", key: "BAR" }, // id defaulted to key
      { id: "FOO", key: "FOO" },
    ]);
  });

  it("sorts keys naturally with Render's numeric collator (KEY_2 before KEY_10, DB_URL before DBX)", async () => {
    const byteOrder = ["DBX", "DB_URL", "KEY_10", "KEY_2"].map((key) => ({
      envVar: { __typename: "EnvVarListValue", id: key, key },
      cursor: key,
    }));
    const refetch = vi.fn().mockResolvedValue({ data: { envVars: byteOrder } });
    mockUseQuery.mockReturnValue({
      data: { envVars: byteOrder },
      loading: false,
      error: undefined,
      refetch,
    });

    const { result } = renderHook(() => useEnvVarKeys("web"));
    expect(result.current.keys.map((entry) => entry.key)).toEqual([
      "DB_URL",
      "DBX",
      "KEY_2",
      "KEY_10",
    ]);

    let refetched: Awaited<ReturnType<typeof result.current.refetch>> = [];
    await act(async () => {
      refetched = await result.current.refetch();
    });
    expect(refetched.map((entry) => entry.key)).toEqual([
      "DB_URL",
      "DBX",
      "KEY_2",
      "KEY_10",
    ]);
  });

  it("sorts naturally across cursor pages while paginating with the raw API cursor", async () => {
    // Byte-wise order places KEY_100 on page 1 and KEY_2 on page 2.
    const first = Array.from({ length: 100 }, (_, i) => {
      const key = `KEY_${10 + i}`;
      return { envVar: { id: key, key }, cursor: key };
    });
    mockUseQuery.mockReturnValue({
      data: { envVars: first },
      loading: false,
      error: undefined,
      refetch: vi.fn(),
    });
    mockClientQuery.mockResolvedValue({
      data: {
        envVars: [
          { envVar: { id: "KEY_2", key: "KEY_2" }, cursor: "KEY_2" },
          { envVar: { id: "KEY_9", key: "KEY_9" }, cursor: "KEY_9" },
        ],
      },
    });

    const { result } = renderHook(() => useEnvVarKeys("web"));
    await waitFor(() => expect(result.current.keys).toHaveLength(102));
    expect(mockClientQuery).toHaveBeenCalledWith(
      expect.objectContaining({
        variables: { serviceId: "web", cursor: "KEY_109", limit: 100 },
      }),
    );
    expect(result.current.keys.slice(0, 4).map((entry) => entry.key)).toEqual([
      "KEY_2",
      "KEY_9",
      "KEY_10",
      "KEY_11",
    ]);
  });

  it("returns an empty list (not a crash) when the service is null", () => {
    mockUseQuery.mockReturnValue({
      data: { envVars: null },
      loading: true,
      error: undefined,
      refetch: vi.fn(),
    });
    const { result } = renderHook(() => useEnvVarKeys("web"));
    expect(result.current.keys).toEqual([]);
  });

  // A list Apollo's cache holds (an earlier visit) is drawn while
  // cache-and-network refreshes it: an empty one as its empty state, never
  // the loading rows (w1/211).
  it("is loading only until a first page is in hand, even an empty one", () => {
    mockUseQuery.mockReturnValue({
      data: undefined,
      loading: true,
      error: undefined,
      refetch: vi.fn(),
    });
    const { result, rerender } = renderHook(() => useEnvVarKeys("web"));
    expect(result.current.loading).toBe(true);

    mockUseQuery.mockReturnValue({
      data: { envVars: [] },
      loading: true,
      error: undefined,
      refetch: vi.fn(),
    });
    rerender();
    expect(result.current.keys).toEqual([]);
    expect(result.current.loading).toBe(false);
  });

  it("walks every cursor page and appends each key once", async () => {
    const first = Array.from({ length: 100 }, (_, i) => {
      const key = `KEY_${String(i).padStart(3, "0")}`;
      return { envVar: { id: key, key }, cursor: key };
    });
    mockUseQuery.mockReturnValue({
      data: { envVars: first },
      loading: false,
      error: undefined,
      refetch: vi.fn(),
    });
    mockClientQuery.mockResolvedValue({
      data: {
        envVars: [
          { envVar: { id: "KEY_100", key: "KEY_100" }, cursor: "KEY_100" },
          { envVar: { id: "KEY_101", key: "KEY_101" }, cursor: "KEY_101" },
        ],
      },
    });

    const { result } = renderHook(() => useEnvVarKeys("web"));
    await waitFor(() => expect(result.current.keys).toHaveLength(102));
    expect(new Set(result.current.keys.map((key) => key.id)).size).toBe(102);
    expect(mockClientQuery).toHaveBeenCalledWith(
      expect.objectContaining({
        variables: { serviceId: "web", cursor: "KEY_099", limit: 100 },
      }),
    );
  });
});

describe("useRevealEnvVar", () => {
  it("fetches one value on demand with the right variables and returns it", async () => {
    mockClientQuery.mockResolvedValue({
      data: { service: { envVar: { value: "s3cret" } } },
    });
    const { result } = renderHook(() => useRevealEnvVar("web"));
    const value = await result.current("FOO");
    expect(value).toBe("s3cret");
    expect(mockClientQuery).toHaveBeenCalledWith(
      expect.objectContaining({ variables: { id: "web", key: "FOO" } }),
    );
  });

  // A row shows and copies what comes back, so an answer with no value is a
  // failed read, never an empty value (w1/255).
  it("fails when the answer carries no value", async () => {
    mockClientQuery.mockResolvedValue({ data: { service: { envVar: null } } });
    const { result } = renderHook(() => useRevealEnvVar("web"));
    await expect(result.current("FOO")).rejects.toThrow();
  });

  it("returns an empty value as itself", async () => {
    mockClientQuery.mockResolvedValue({
      data: { service: { envVar: { value: "" } } },
    });
    const { result } = renderHook(() => useRevealEnvVar("web"));
    expect(await result.current("FOO")).toBe("");
  });
});

describe("useEnvVarMutations", () => {
  it("setVar writes, refetches, and toasts success (with the redeploy note)", async () => {
    const setEnvVar = vi.fn().mockResolvedValue({});
    mockUseMutation.mockImplementation(() => [setEnvVar]);
    const refetch = vi.fn().mockResolvedValue([]);

    const { result } = renderHook(() => useEnvVarMutations("web", refetch));
    let ok: boolean | undefined;
    await act(async () => {
      ok = await result.current.setVar("FOO", "bar");
    });

    expect(ok).toBe(true);
    expect(setEnvVar).toHaveBeenCalledWith({
      variables: {
        serviceId: "web",
        key: "FOO",
        value: "bar",
        generateValue: undefined,
      },
    });
    expect(refetch).toHaveBeenCalled();
    expect(toastSuccess).toHaveBeenCalledWith(
      "Saved FOO",
      expect.objectContaining({
        description: "The service is redeploying to apply the change.",
      }),
    );
  });

  it("setVar surfaces a failure as an error toast and resolves false", async () => {
    const setEnvVar = vi.fn().mockRejectedValue(new Error("forbidden"));
    mockUseMutation.mockImplementation(() => [setEnvVar]);
    const refetch = vi.fn().mockResolvedValue([]);

    const { result } = renderHook(() => useEnvVarMutations("web", refetch));
    let ok: boolean | undefined;
    await act(async () => {
      ok = await result.current.setVar("FOO", "bar");
    });

    expect(ok).toBe(false);
    expect(toastError).toHaveBeenCalledWith("Couldn't save FOO");
    expect(refetch).not.toHaveBeenCalled();
  });

  it("setVar sends generateValue without a conflicting literal", async () => {
    const setEnvVar = vi.fn().mockResolvedValue({});
    mockUseMutation.mockImplementation(() => [setEnvVar]);
    const refetch = vi.fn().mockResolvedValue([]);
    const { result } = renderHook(() => useEnvVarMutations("web", refetch));

    await act(async () => {
      await result.current.setVar("TOKEN", "ignored", true);
    });

    expect(setEnvVar).toHaveBeenCalledWith({
      variables: {
        serviceId: "web",
        key: "TOKEN",
        value: undefined,
        generateValue: true,
      },
    });
  });
});
