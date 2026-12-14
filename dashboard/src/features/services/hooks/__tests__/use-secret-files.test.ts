import { describe, it, expect, vi, beforeEach } from "vitest";
import { renderHook, act, waitFor } from "@testing-library/react";

const mockUseQuery = vi.fn();
const mockUseMutation = vi.fn();
const mockClientQuery = vi.fn();
vi.mock("@apollo/client/react", () => ({
  useQuery: (...args: unknown[]) => mockUseQuery(...args),
  useMutation: (...args: unknown[]) => mockUseMutation(...args),
  useApolloClient: () => ({ query: mockClientQuery }),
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
  useSecretFileNames,
  useRevealSecretFile,
  useSecretFileMutations,
} from "@/features/services/hooks/use-secret-files";

beforeEach(() => {
  mockUseQuery.mockReset();
  mockUseMutation.mockReset();
  mockClientQuery.mockReset();
  toastSuccess.mockReset();
  toastError.mockReset();
});

describe("useSecretFileNames", () => {
  it("maps the paged secret-file envelope to a names-only list, dropping nulls; id falls back to name", () => {
    mockUseQuery.mockReturnValue({
      data: {
        secretFiles: [
          {
            secretFile: {
              __typename: "SecretFileListValue",
              id: "cert.pem",
              name: "cert.pem",
            },
            cursor: "cert.pem",
          },
          {
            secretFile: {
              __typename: "SecretFileListValue",
              id: null,
              name: "key.pem",
            },
            cursor: "key.pem",
          },
          null,
          {
            secretFile: {
              __typename: "SecretFileListValue",
              id: "x",
              name: null,
            },
            cursor: "x",
          },
        ],
      },
      loading: false,
      error: undefined,
      refetch: vi.fn(),
    });

    const { result } = renderHook(() => useSecretFileNames("web"));
    expect(result.current.names).toEqual([
      { id: "cert.pem", name: "cert.pem" },
      { id: "key.pem", name: "key.pem" }, // id defaulted to name
    ]);
  });

  it("sorts secret-file names naturally with Render's numeric collator", async () => {
    const byteOrder = ["DBX.pem", "DB_URL.pem", "KEY_10.pem", "KEY_2.pem"].map(
      (name) => ({
        secretFile: { __typename: "SecretFileListValue", id: name, name },
        cursor: name,
      }),
    );
    const refetch = vi
      .fn()
      .mockResolvedValue({ data: { secretFiles: byteOrder } });
    mockUseQuery.mockReturnValue({
      data: { secretFiles: byteOrder },
      loading: false,
      error: undefined,
      refetch,
    });

    const { result } = renderHook(() => useSecretFileNames("web"));
    expect(result.current.names.map((entry) => entry.name)).toEqual([
      "DB_URL.pem",
      "DBX.pem",
      "KEY_2.pem",
      "KEY_10.pem",
    ]);

    let refetched: Awaited<ReturnType<typeof result.current.refetch>> = [];
    await act(async () => {
      refetched = await result.current.refetch();
    });
    expect(refetched.map((entry) => entry.name)).toEqual([
      "DB_URL.pem",
      "DBX.pem",
      "KEY_2.pem",
      "KEY_10.pem",
    ]);
  });

  it("returns an empty list (not a crash) when the list is null", () => {
    mockUseQuery.mockReturnValue({
      data: { secretFiles: null },
      loading: true,
      error: undefined,
      refetch: vi.fn(),
    });
    const { result } = renderHook(() => useSecretFileNames("web"));
    expect(result.current.names).toEqual([]);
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
    const { result, rerender } = renderHook(() => useSecretFileNames("web"));
    expect(result.current.loading).toBe(true);

    mockUseQuery.mockReturnValue({
      data: { secretFiles: [] },
      loading: true,
      error: undefined,
      refetch: vi.fn(),
    });
    rerender();
    expect(result.current.names).toEqual([]);
    expect(result.current.loading).toBe(false);
  });

  it("walks every cursor page and appends each name once", async () => {
    const first = Array.from({ length: 100 }, (_, i) => {
      const name = `file_${String(i).padStart(3, "0")}`;
      return { secretFile: { id: name, name }, cursor: name };
    });
    mockUseQuery.mockReturnValue({
      data: { secretFiles: first },
      loading: false,
      error: undefined,
      refetch: vi.fn(),
    });
    mockClientQuery.mockResolvedValue({
      data: {
        secretFiles: [
          {
            secretFile: { id: "file_100", name: "file_100" },
            cursor: "file_100",
          },
          {
            secretFile: { id: "file_101", name: "file_101" },
            cursor: "file_101",
          },
        ],
      },
    });

    const { result } = renderHook(() => useSecretFileNames("web"));
    await waitFor(() => expect(result.current.names).toHaveLength(102));
    expect(new Set(result.current.names.map((n) => n.id)).size).toBe(102);
    expect(mockClientQuery).toHaveBeenCalledWith(
      expect.objectContaining({
        variables: { serviceId: "web", cursor: "file_099", limit: 100 },
      }),
    );
  });
});

describe("useRevealSecretFile", () => {
  it("fetches one file's content on demand with the right variables and returns it", async () => {
    mockClientQuery.mockResolvedValue({
      data: { service: { secretFile: { content: "body" } } },
    });
    const { result } = renderHook(() => useRevealSecretFile("web"));
    const value = await result.current("cert.pem");
    expect(value).toBe("body");
    expect(mockClientQuery).toHaveBeenCalledWith(
      expect.objectContaining({ variables: { id: "web", name: "cert.pem" } }),
    );
  });

  // As a variable's value (w1/255).
  it("fails when the answer carries no content", async () => {
    mockClientQuery.mockResolvedValue({
      data: { service: { secretFile: null } },
    });
    const { result } = renderHook(() => useRevealSecretFile("web"));
    await expect(result.current("cert.pem")).rejects.toThrow();
  });
});

describe("useSecretFileMutations", () => {
  it("setFile writes, refetches, and toasts success (with the redeploy note)", async () => {
    const setSecretFile = vi.fn().mockResolvedValue({});
    mockUseMutation.mockImplementation(() => [setSecretFile]);
    const refetch = vi.fn().mockResolvedValue([]);

    const { result } = renderHook(() => useSecretFileMutations("web", refetch));
    let ok: boolean | undefined;
    await act(async () => {
      ok = await result.current.setFile("cert.pem", "body");
    });

    expect(ok).toBe(true);
    expect(setSecretFile).toHaveBeenCalledWith({
      variables: { serviceId: "web", name: "cert.pem", content: "body" },
    });
    expect(refetch).toHaveBeenCalled();
    expect(toastSuccess).toHaveBeenCalledWith(
      "Saved cert.pem",
      expect.objectContaining({
        description: "The service is redeploying to apply the change.",
      }),
    );
  });

  it("setFile surfaces a failure as an error toast and resolves false", async () => {
    const setSecretFile = vi.fn().mockRejectedValue(new Error("forbidden"));
    mockUseMutation.mockImplementation(() => [setSecretFile]);
    const refetch = vi.fn().mockResolvedValue([]);

    const { result } = renderHook(() => useSecretFileMutations("web", refetch));
    let ok: boolean | undefined;
    await act(async () => {
      ok = await result.current.setFile("cert.pem", "body");
    });

    expect(ok).toBe(false);
    expect(toastError).toHaveBeenCalledWith("Couldn't save cert.pem");
    expect(refetch).not.toHaveBeenCalled();
  });
});
