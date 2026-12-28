import type { ReactNode } from "react";
import { describe, expect, it, vi } from "vitest";
import { renderHook, waitFor } from "@testing-library/react";
import { ApolloClient, ApolloLink, InMemoryCache } from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import { Observable } from "@apollo/client/utilities";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { mockCapabilities } from "@/test/mocks/capabilities";
import { usePaymentMethodRemoved } from "../use-payment-method-removed";

vi.unmock("@/features/usage/hooks/use-payment-method-removed");
vi.mock("@/features/workspaces/context/hooks", async () => {
  const { mockWorkspaceContext } = await import("@/test/mocks/workspace");
  return mockWorkspaceContext();
});

/** Reads the hook against a bex-api that answers `readiness`. */
function read(readiness: Record<string, unknown> | Error) {
  const asked = vi.fn();
  const settled = vi.fn();
  const link = new ApolloLink((operation) => {
    asked(operation.operationName);
    return new Observable((observer) => {
      setTimeout(() => {
        if (readiness instanceof Error) {
          observer.error(readiness);
        } else {
          observer.next({
            data: { workspaceBillingReadiness: readiness },
          });
          observer.complete();
        }
        settled();
      });
    });
  });
  const client = new ApolloClient({ link, cache: new InMemoryCache() });
  const wrapper = ({ children }: { children: ReactNode }) => (
    <ApolloProvider client={client}>{children}</ApolloProvider>
  );
  return {
    asked,
    settled,
    ...renderHook(usePaymentMethodRemoved, { wrapper }),
  };
}

/** A readiness answer in full, or Apollo keeps no cache entry for it. */
const answer = (over: Record<string, unknown>) => ({
  __typename: "BillingReadiness",
  workspaceId: "tea-test",
  mode: "test",
  customerReady: true,
  subscriptionReady: true,
  paymentMethodReady: false,
  paymentMethodBrand: null,
  paymentMethodLast4: null,
  paymentMethodRequired: true,
  paymentMethodOnboardingRequired: false,
  paymentMethodRemoved: false,
  paymentMethodRejection: null,
  paymentMethodLockedUntil: null,
  billingStatus: "PAYMENT_METHOD_REQUIRED",
  lifecycle: null,
  tax: null,
  ...over,
});

describe("usePaymentMethodRemoved (w1/295)", () => {
  it("is true once the workspace's payment method was removed", async () => {
    const { result } = read(answer({ paymentMethodRemoved: true }));
    // Live until the answer lands, as Render's strip is.
    expect(result.current).toBe(false);
    await waitFor(() => expect(result.current).toBe(true));
  });

  it.each([
    ["never added one", answer({ paymentMethodReady: false })],
    [
      "never added one and is held at sign-up",
      answer({ paymentMethodOnboardingRequired: true }),
    ],
    ["has one", answer({ paymentMethodReady: true })],
    ["cannot be read", new Error("offline")],
  ])("is false for a workspace that %s", async (_, readiness) => {
    const { result, settled } = read(readiness);
    await waitFor(() => expect(settled).toHaveBeenCalled());
    expect(result.current).toBe(false);
  });

  it("asks nothing for a role that cannot view billing", async () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ canViewBilling: false }),
    );
    const { result, asked } = read(answer({ paymentMethodRemoved: true }));
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(asked).not.toHaveBeenCalled();
    expect(result.current).toBe(false);
  });
});
