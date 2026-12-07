import { describe, it, expect, vi, beforeEach } from "vitest";
import { renderHook, act } from "@testing-library/react";

const mockUseMutation = vi.fn();
vi.mock("@apollo/client/react", () => ({
  useMutation: (...args: unknown[]) => mockUseMutation(...args),
}));

const toastSuccess = vi.fn();
const toastError = vi.fn();
vi.mock("sonner", () => ({
  toast: {
    success: (...a: unknown[]) => toastSuccess(...a),
    error: (...a: unknown[]) => toastError(...a),
  },
}));

import { useDeleteRegistryCredential } from "@/features/registry-credentials/hooks/use-delete-registry-credential";

beforeEach(() => {
  mockUseMutation.mockReset();
  toastSuccess.mockReset();
  toastError.mockReset();
});

describe("useDeleteRegistryCredential", () => {
  it("fires deleteRegistryCredential, toasts Render's success and resolves null", async () => {
    const mutate = vi.fn().mockResolvedValue({});
    mockUseMutation.mockReturnValue([mutate]);

    const { result } = renderHook(() => useDeleteRegistryCredential());
    let reason: string | null | undefined;
    await act(async () => {
      reason = await result.current.remove("rgc-1", "ghcr.io");
    });

    expect(reason).toBeNull();
    expect(mutate).toHaveBeenCalledWith({
      variables: { id: "rgc-1", ownerId: null },
    });
    expect(toastSuccess).toHaveBeenCalledWith("Successfully removed ghcr.io");
  });

  // w1/222: Render's Remove Credential dialog shows the failure in itself, so
  // the hook hands the reason back instead of toasting it.
  it("resolves a failure's reason, toasting nothing", async () => {
    const mutate = vi.fn().mockRejectedValue(new Error("forbidden"));
    mockUseMutation.mockReturnValue([mutate]);

    const { result } = renderHook(() => useDeleteRegistryCredential());
    let reason: string | null | undefined;
    await act(async () => {
      reason = await result.current.remove("rgc-1", "ghcr.io");
    });

    expect(reason).toBe("Couldn't remove ghcr.io");
    expect(toastError).not.toHaveBeenCalled();
    expect(toastSuccess).not.toHaveBeenCalled();
  });

  it("tracks the deleting id only for the duration of the in-flight mutation", async () => {
    let resolveMutate: (v: unknown) => void = () => {};
    const mutate = vi.fn(
      () =>
        new Promise((resolve) => {
          resolveMutate = resolve;
        }),
    );
    mockUseMutation.mockReturnValue([mutate]);

    const { result } = renderHook(() => useDeleteRegistryCredential());
    expect(result.current.deleting).toBeNull();

    let pending!: Promise<string | null>;
    act(() => {
      pending = result.current.remove("rgc-1", "ghcr.io");
    });
    expect(result.current.deleting).toBe("rgc-1");

    await act(async () => {
      resolveMutate({});
      await pending;
    });
    expect(result.current.deleting).toBeNull();
  });
});
