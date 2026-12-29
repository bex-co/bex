import { act, renderHook } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { codedGraphQLError, uncodedGraphQLError } from "@/test/mocks/apollo";

const mockUseMutation = vi.fn();
vi.mock("@apollo/client/react", () => ({
  useMutation: (...args: unknown[]) => mockUseMutation(...args),
}));

const toastSuccess = vi.fn();
const toastError = vi.fn();
vi.mock("sonner", () => ({
  toast: {
    success: (...args: unknown[]) => toastSuccess(...args),
    error: (...args: unknown[]) => toastError(...args),
  },
}));

import { useRenameKeyValue } from "@/features/keyvalue/hooks/use-rename-key-value";

beforeEach(() => {
  mockUseMutation.mockReset();
  toastSuccess.mockReset();
  toastError.mockReset();
});

describe("useRenameKeyValue", () => {
  it("renames through the stable key value id", async () => {
    const mutate = vi.fn().mockResolvedValue({
      data: { renameKeyValue: { id: "red-stable", name: "new-name" } },
    });
    mockUseMutation.mockReturnValue([mutate]);
    const { result } = renderHook(() => useRenameKeyValue());

    let ok = false;
    await act(async () => {
      ok = await result.current.rename("red-stable", "new-name");
    });

    expect(ok).toBe(true);
    expect(mutate).toHaveBeenCalledWith({
      variables: { id: "red-stable", name: "new-name" },
    });
    expect(toastSuccess).toHaveBeenCalledWith(
      "Renamed Key Value store to new-name.",
    );
  });

  it("surfaces a workspace name collision", async () => {
    mockUseMutation.mockReturnValue([
      vi
        .fn()
        .mockRejectedValue(
          codedGraphQLError("CONFLICT", {}, "already exists in this workspace"),
        ),
    ]);
    const { result } = renderHook(() => useRenameKeyValue());

    await act(async () => {
      await result.current.rename("red-stable", "taken");
    });

    expect(toastError).toHaveBeenCalledWith(
      "A Key Value store with that name already exists in this workspace.",
    );
  });
});

// A taken name is recognized by bex-api's CONFLICT code (w6/m49), not by
// "already exists" in its wording (w5/m130).
describe("useRenameKeyValue without a code", () => {
  it("does not read a name collision from the wording alone", async () => {
    mockUseMutation.mockReturnValue([
      vi
        .fn()
        .mockRejectedValue(
          uncodedGraphQLError(
            `a key-value store named "taken" already exists in this workspace`,
          ),
        ),
    ]);
    const { result } = renderHook(() => useRenameKeyValue());
    await act(async () => {
      await result.current.rename("red-stable", "taken");
    });
    expect(toastError).toHaveBeenCalledTimes(1);
    expect(toastError).not.toHaveBeenCalledWith(
      "A Key Value store with that name already exists in this workspace.",
    );
  });
});
