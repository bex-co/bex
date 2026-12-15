import { beforeEach, describe, expect, it, vi } from "vitest";
import { act, renderHook } from "@testing-library/react";
import { uncodedGraphQLError } from "@/test/mocks/apollo";

const mutate = vi.fn();
vi.mock("@apollo/client/react", () => ({
  useMutation: () => [mutate],
}));
const toastSuccess = vi.fn();
const toastError = vi.fn();
vi.mock("sonner", () => ({
  toast: {
    success: (...a: unknown[]) => toastSuccess(...a),
    error: (...a: unknown[]) => toastError(...a),
  },
}));

import { useUpdateDatabaseDatadog } from "@/features/databases/hooks/use-update-database-datadog";

beforeEach(() => {
  mutate.mockReset();
  mutate.mockResolvedValue({ data: {} });
  toastSuccess.mockReset();
  toastError.mockReset();
});

// w6/m1098: what Render's Add Datadog API Key and Remove Datadog API key send.
describe("useUpdateDatabaseDatadog", () => {
  it("adds a key with its site and toasts nothing, as Render's dialog does", async () => {
    const { result } = renderHook(() => useUpdateDatabaseDatadog());
    let refusal: string | null = "unset";
    await act(async () => {
      refusal = await result.current.add("dpg-orders", "dd-key", "US3");
    });
    expect(refusal).toBeNull();
    expect(mutate).toHaveBeenCalledWith({
      variables: {
        id: "dpg-orders",
        datadogAPIKey: "dd-key",
        datadogSite: "US3",
      },
    });
    expect(toastSuccess).not.toHaveBeenCalled();
  });

  it("answers the server's refusal for the dialog instead of a toast", async () => {
    mutate.mockRejectedValue(
      uncodedGraphQLError("That is not a Datadog API key"),
    );
    const { result } = renderHook(() => useUpdateDatabaseDatadog());
    let refusal: string | null = null;
    await act(async () => {
      refusal = await result.current.add("dpg-orders", "bad key", "US1");
    });
    expect(refusal).toBe("That is not a Datadog API key");
    expect(toastError).not.toHaveBeenCalled();
  });

  it("removes with an empty key and site, and says so", async () => {
    const { result } = renderHook(() => useUpdateDatabaseDatadog());
    let removed = false;
    await act(async () => {
      removed = await result.current.remove("dpg-orders");
    });
    expect(removed).toBe(true);
    expect(mutate).toHaveBeenCalledWith({
      variables: { id: "dpg-orders", datadogAPIKey: "", datadogSite: "" },
    });
    expect(toastSuccess).toHaveBeenCalledWith("Datadog API key removed.");
  });

  it("toasts Render's error when the removal fails", async () => {
    mutate.mockRejectedValue(new Error("network down"));
    const { result } = renderHook(() => useUpdateDatabaseDatadog());
    let removed = true;
    await act(async () => {
      removed = await result.current.remove("dpg-orders");
    });
    expect(removed).toBe(false);
    expect(toastError).toHaveBeenCalledWith(
      "An error occurred while removing the Datadog API key.",
    );
  });
});
