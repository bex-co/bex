import { describe, it, expect, vi, beforeEach } from "vitest";
import { act, renderHook } from "@testing-library/react";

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

import { CombinedGraphQLErrors } from "@apollo/client/errors";
import { useSubdomainPolicy } from "@/features/services/hooks/use-subdomain-policy";

beforeEach(() => {
  mockUseMutation.mockReset();
  toastSuccess.mockReset();
  toastError.mockReset();
});

describe("useSubdomainPolicy (w4/844)", () => {
  it.each([
    ["enabled", "Platform subdomain has been enabled for web."],
    ["disabled", "Platform subdomain has been disabled for web."],
  ])("toasts the %s state and the service name", async (policy, message) => {
    mockUseMutation.mockReturnValue([vi.fn().mockResolvedValue({})]);
    const { result } = renderHook(() => useSubdomainPolicy());

    await act(async () => {
      expect(
        await result.current.setSubdomainPolicy("srv-1", policy, "web"),
      ).toBe(true);
    });
    expect(toastSuccess).toHaveBeenCalledWith(message);
    expect(result.current.error).toBeNull();
  });

  it("returns Render's inline error, and no toast, when the failure has no reason", async () => {
    mockUseMutation.mockReturnValue([vi.fn().mockRejectedValue(new Error(""))]);
    const { result } = renderHook(() => useSubdomainPolicy());

    await act(async () => {
      expect(
        await result.current.setSubdomainPolicy("srv-1", "disabled", "web"),
      ).toBe(false);
    });
    expect(result.current.error).toBe(
      "An error occurred while disabling platform subdomain. Please try again.",
    );
    expect(toastError).not.toHaveBeenCalled();
  });

  it("keeps the server's own reason", async () => {
    mockUseMutation.mockReturnValue([
      vi.fn().mockRejectedValue(
        new CombinedGraphQLErrors({
          data: null,
          errors: [
            {
              message:
                "add a custom domain before disabling the platform subdomain",
            },
          ],
        }),
      ),
    ]);
    const { result } = renderHook(() => useSubdomainPolicy());

    await act(async () => {
      await result.current.setSubdomainPolicy("srv-1", "disabled", "web");
    });
    expect(result.current.error).toMatch(/^Add a custom domain/);
  });
});
