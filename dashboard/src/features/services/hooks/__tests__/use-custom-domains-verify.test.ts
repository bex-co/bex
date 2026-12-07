import { act, renderHook } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { codedGraphQLError } from "@/test/mocks/apollo";
import { useCustomDomainMutations } from "@/features/services/hooks/use-custom-domains";

const refetch = vi.fn();
const mutation = vi.fn();
vi.mock("@apollo/client/react", () => ({
  useMutation: () => [mutation],
}));
const toast = vi.hoisted(() => ({
  success: vi.fn(),
  error: vi.fn(),
  info: vi.fn(),
}));
vi.mock("sonner", () => ({ toast }));

beforeEach(() => {
  refetch.mockReset().mockResolvedValue([]);
  mutation.mockReset();
  toast.success.mockReset();
  toast.error.mockReset();
  toast.info.mockReset();
});

// w22/m832: Re-check feedback distinguishes fully verified domains from
// DNS-verified domains retrying stalled TLS certificate issuance.
describe("useCustomDomainMutations verifyDomain", () => {
  it("shows success toast only when both DNS and TLS certificate are verified", async () => {
    mutation.mockResolvedValue({
      data: {
        verifyCustomDomain: {
          name: "app.example.com",
          domainType: "subdomain",
          verificationStatus: "verified",
          certificateStatus: "verified",
          serverStatus: "active",
        },
      },
    });
    const { result } = renderHook(() =>
      useCustomDomainMutations("srv-1", refetch),
    );
    await act(async () => {
      await result.current.verifyDomain("app.example.com");
    });
    expect(refetch).toHaveBeenCalledTimes(1);
    expect(toast.success).toHaveBeenCalledWith("app.example.com verified");
    expect(toast.info).not.toHaveBeenCalled();
  });

  it("shows TLS certificate retry info toast when DNS is verified but certificate is pending", async () => {
    mutation.mockResolvedValue({
      data: {
        verifyCustomDomain: {
          name: "app.example.com",
          domainType: "subdomain",
          verificationStatus: "verified",
          certificateStatus: "pending",
          serverStatus: "pending",
          certificateReason: "CAA record prevents issuance",
        },
      },
    });
    const { result } = renderHook(() =>
      useCustomDomainMutations("srv-1", refetch),
    );
    await act(async () => {
      await result.current.verifyDomain("app.example.com");
    });
    expect(refetch).toHaveBeenCalledTimes(1);
    expect(toast.info).toHaveBeenCalledWith(
      "DNS verified for app.example.com — retrying TLS certificate issuance.",
    );
    expect(toast.success).not.toHaveBeenCalled();
  });

  it("shows pending DNS info toast when DNS is still unverified", async () => {
    mutation.mockResolvedValue({
      data: {
        verifyCustomDomain: {
          name: "app.example.com",
          domainType: "subdomain",
          verificationStatus: "unverified",
          certificateStatus: "pending",
          serverStatus: "pending",
        },
      },
    });
    const { result } = renderHook(() =>
      useCustomDomainMutations("srv-1", refetch),
    );
    await act(async () => {
      await result.current.verifyDomain("app.example.com");
    });
    expect(refetch).toHaveBeenCalledTimes(1);
    expect(toast.info).toHaveBeenCalledWith(
      "app.example.com isn't verified yet — DNS may still be propagating.",
    );
    expect(toast.success).not.toHaveBeenCalled();
  });

  it("shows error toast when verifyCustomDomain rejects", async () => {
    mutation.mockRejectedValue(codedGraphQLError("INTERNAL", {}, "boom"));
    const { result } = renderHook(() =>
      useCustomDomainMutations("srv-1", refetch),
    );
    let view: unknown;
    await act(async () => {
      view = await result.current.verifyDomain("app.example.com");
    });
    expect(view).toBeNull();
    expect(toast.error).toHaveBeenCalled();
    expect(toast.success).not.toHaveBeenCalled();
    expect(toast.info).not.toHaveBeenCalled();
  });
});
