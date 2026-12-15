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

import {
  useDeleteService,
  type DeleteServiceResult,
} from "@/features/services/hooks/use-delete-service";
import { codedGraphQLError } from "@/test/mocks/apollo";

beforeEach(() => {
  mockUseMutation.mockReset();
  toastSuccess.mockReset();
  toastError.mockReset();
});

describe("useDeleteService", () => {
  it("fires deleteService with the id and toasts success on the name", async () => {
    const mutate = vi.fn().mockResolvedValue({});
    mockUseMutation.mockReturnValue([mutate]);

    const { result } = renderHook(() => useDeleteService());
    let outcome: DeleteServiceResult | undefined;
    await act(async () => {
      outcome = await result.current.remove("web", "web");
    });

    expect(outcome).toEqual({ status: "success" });
    expect(mutate).toHaveBeenCalledWith(
      expect.objectContaining({ variables: { id: "web", confirm: undefined } }),
    );
    expect(toastSuccess).toHaveBeenCalledWith("Deleted web");
    expect(toastError).not.toHaveBeenCalled();
  });

  it("evicts the deleted Service from the cache so the list drops the row", async () => {
    const mutate = vi.fn().mockResolvedValue({});
    mockUseMutation.mockReturnValue([mutate]);

    const { result } = renderHook(() => useDeleteService());
    await act(async () => {
      await result.current.remove("web", "web");
    });

    // The mutation carries an `update` that evicts the normalized Service entity
    // — that's what removes it from every cached `services` list read.
    const { update } = mutate.mock.calls[0][0];
    const cache = {
      identify: vi.fn().mockReturnValue("Service:web"),
      evict: vi.fn(),
      gc: vi.fn(),
    };
    update(cache);

    expect(cache.identify).toHaveBeenCalledWith({
      __typename: "Service",
      id: "web",
    });
    expect(cache.evict).toHaveBeenCalledWith({ id: "Service:web" });
    expect(cache.gc).toHaveBeenCalled();
  });

  it("answers a failure with Render's sentence for the dialog, and no toast", async () => {
    const mutate = vi.fn().mockRejectedValue(new Error("network down"));
    mockUseMutation.mockReturnValue([mutate]);

    const { result } = renderHook(() => useDeleteService());
    let outcome: DeleteServiceResult | undefined;
    await act(async () => {
      outcome = await result.current.remove("web", "web");
    });

    expect(outcome).toEqual({
      status: "error",
      message: "Unable to fully delete the service. Try again?",
    });
    expect(toastError).not.toHaveBeenCalled();
    expect(toastSuccess).not.toHaveBeenCalled();
  });

  it("answers the server's own refusal in its words", async () => {
    const mutate = vi
      .fn()
      .mockRejectedValue(
        codedGraphQLError("FORBIDDEN", {}, "Your role can't delete this."),
      );
    mockUseMutation.mockReturnValue([mutate]);

    const { result } = renderHook(() => useDeleteService());
    let outcome: DeleteServiceResult | undefined;
    await act(async () => {
      outcome = await result.current.remove("web", "web");
    });

    expect(outcome).toEqual({
      status: "error",
      message: "Your role can't delete this.",
    });
  });

  it("tracks deleting only for the duration of the in-flight mutation", async () => {
    let resolveMutate: (v: unknown) => void = () => {};
    const mutate = vi.fn(
      () =>
        new Promise((resolve) => {
          resolveMutate = resolve;
        }),
    );
    mockUseMutation.mockReturnValue([mutate]);

    const { result } = renderHook(() => useDeleteService());
    expect(result.current.deleting).toBe(false);

    let pending!: Promise<DeleteServiceResult>;
    act(() => {
      pending = result.current.remove("web", "web");
    });
    expect(result.current.deleting).toBe(true);

    await act(async () => {
      resolveMutate({});
      await pending;
    });
    expect(result.current.deleting).toBe(false);
  });

  it("returns the server's exact protected confirmation without error toast", async () => {
    const mutate = vi.fn().mockRejectedValue(
      codedGraphQLError("PROTECTED_ENVIRONMENT_CONFIRMATION_REQUIRED", {
        confirm: "sudo delete service web",
      }),
    );
    mockUseMutation.mockReturnValue([mutate]);

    const { result } = renderHook(() => useDeleteService());
    let outcome: DeleteServiceResult | undefined;
    await act(async () => {
      outcome = await result.current.remove("web", "web");
    });

    expect(outcome).toEqual({
      status: "confirmation_required",
      confirmation: "sudo delete service web",
    });
    expect(toastError).not.toHaveBeenCalled();
  });
});
