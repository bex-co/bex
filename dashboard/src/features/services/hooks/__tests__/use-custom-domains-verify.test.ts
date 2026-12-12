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
  warning: vi.fn(),
  error: vi.fn(),
  info: vi.fn(),
}));
vi.mock("sonner", () => ({ toast }));

beforeEach(() => {
  refetch.mockReset().mockResolvedValue([]);
  mutation.mockReset();
  for (const fn of Object.values(toast)) fn.mockReset();
});

function verified(verificationStatus: "verified" | "unverified") {
  return {
    data: {
      verifyCustomDomain: {
        name: "app.example.com",
        domainType: "subdomain",
        verificationStatus,
        certificateStatus: "pending",
        serverStatus: "pending",
      },
    },
  };
}

async function verify(dnsVerified: boolean) {
  const { result } = renderHook(() =>
    useCustomDomainMutations("srv-1", refetch),
  );
  let view: unknown;
  await act(async () => {
    view = await result.current.verifyDomain({
      name: "app.example.com",
      dnsVerified,
    });
  });
  return view;
}

// Render's toasts for its Verify control (its dashboard bundle, w4/m968).
describe("useCustomDomainMutations verifyDomain", () => {
  it("says Verified <name> when the check verified the domain", async () => {
    mutation.mockResolvedValue(verified("verified"));
    const view = await verify(false);
    expect(refetch).toHaveBeenCalledTimes(1);
    expect(view).toMatchObject({ name: "app.example.com", dnsVerified: true });
    expect(toast.success).toHaveBeenCalledWith("Verified app.example.com");
    expect(toast.warning).not.toHaveBeenCalled();
  });

  // The section opens the DNS details instead.
  it("toasts nothing when the domain is still unverified", async () => {
    mutation.mockResolvedValue(verified("unverified"));
    const view = await verify(false);
    expect(view).toMatchObject({ dnsVerified: false });
    expect(toast.success).not.toHaveBeenCalled();
    expect(toast.info).not.toHaveBeenCalled();
    expect(toast.warning).not.toHaveBeenCalled();
  });

  // w22/m832: Verify on a verified domain asks for its certificate again.
  it("says the certificate refresh was requested for a verified domain", async () => {
    mutation.mockResolvedValue(verified("verified"));
    await verify(true);
    expect(toast.success).toHaveBeenCalledWith(
      "Certificate refresh requested for app.example.com",
    );
  });

  it("asks to try again, with bex-api's reason, when verifying failed", async () => {
    mutation.mockRejectedValue(
      codedGraphQLError(
        "BILLING_ENFORCED",
        {},
        "workspace billing enforcement is active",
      ),
    );
    const view = await verify(false);
    expect(view).toBeNull();
    expect(toast.warning).toHaveBeenCalledWith(
      "We weren't able to verify app.example.com. Try again?",
      { description: "Workspace billing enforcement is active" },
    );
    expect(toast.success).not.toHaveBeenCalled();
  });

  it("asks to try again when a certificate refresh failed", async () => {
    mutation.mockRejectedValue(new Error("Failed to fetch"));
    const view = await verify(true);
    expect(view).toBeNull();
    // A transport failure has no reason worth showing.
    expect(toast.warning).toHaveBeenCalledWith(
      "We weren't able to refresh the certificate for app.example.com. Try again?",
      undefined,
    );
  });
});
