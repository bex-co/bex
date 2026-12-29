import type { ReactNode } from "react";
import { describe, expect, it, vi } from "vitest";
import { act, renderHook, waitFor } from "@testing-library/react";
import { ApolloClient, ApolloLink, InMemoryCache } from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import { Observable } from "@apollo/client/utilities";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { mockCapabilities } from "@/test/mocks/capabilities";
import { BillingStatus } from "@/graphql/schema-types";
import { useBillingOnboarding } from "../use-billing-onboarding";
import { createCheckoutSession } from "../../lib/billing-sessions";
import { useBillingStatus } from "../use-billing-status";

vi.unmock("@/features/usage/hooks/use-billing-status");
vi.mock("@/features/workspaces/context/hooks", async () => {
  const { mockWorkspaceContext } = await import("@/test/mocks/workspace");
  return mockWorkspaceContext();
});
const openCheckout = vi.hoisted(() => vi.fn(async () => undefined));
vi.mock("../use-billing-onboarding", () => ({
  useBillingOnboarding: vi.fn(() => ({
    readiness: null,
    loading: false,
    error: undefined,
    checkoutBusy: false,
    portalBusy: false,
    openCheckout,
    openPortal: vi.fn(),
    refetch: vi.fn(),
  })),
}));

/** A readiness answer in full, or Apollo keeps no cache entry for it. */
const answer = (over: Record<string, unknown>) => ({
  __typename: "WorkspaceBillingReadiness",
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
  billingStatus: BillingStatus.PaymentMethodRequired,
  lifecycle: null,
  tax: null,
  ...over,
});

/** Reads the hook against a bex-api that answers each read with the next of
 *  `answers` (the last one again once they run out). */
function read(...answers: Record<string, unknown>[]) {
  const asked = vi.fn();
  const link = new ApolloLink(
    () =>
      new Observable((observer) => {
        const next =
          answers[Math.min(asked.mock.calls.length, answers.length - 1)];
        asked();
        setTimeout(() => {
          observer.next({ data: { workspaceBillingReadiness: next } });
          observer.complete();
        });
      }),
  );
  const client = new ApolloClient({ link, cache: new InMemoryCache() });
  const wrapper = ({ children }: { children: ReactNode }) => (
    <ApolloProvider client={client}>{children}</ApolloProvider>
  );
  return { asked, ...renderHook(useBillingStatus, { wrapper }) };
}

describe("useBillingStatus (w37/068)", () => {
  it("is bex-api's billingStatus once read, and unknown before", async () => {
    const { result } = read(answer({ billingStatus: BillingStatus.Suspended }));
    expect(result.current.status).toBeNull();
    await waitFor(() =>
      expect(result.current.status).toBe(BillingStatus.Suspended),
    );
  });

  it("reads UNKNOWN, a check bex-api could not answer, as unknown", async () => {
    const { result, asked } = read(
      answer({ billingStatus: BillingStatus.Unknown }),
    );
    await waitFor(() => expect(asked).toHaveBeenCalled());
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(result.current.status).toBeNull();
  });

  it("asks nothing for a role that cannot view billing", async () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ canViewBilling: false, canManageBilling: false }),
    );
    const { result, asked } = read(answer({}));
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(asked).not.toHaveBeenCalled();
    expect(result.current.status).toBeNull();
    expect(result.current.addCardReason).toBe(
      "Your role can’t manage billing. Ask a workspace admin or billing member.",
    );
  });

  it("holds Add card until the date a removed card can be replaced", async () => {
    const { result } = read(
      answer({
        billingStatus: BillingStatus.PaymentMethodRemoved,
        paymentMethodLockedUntil: "2027-01-01T00:00:00Z",
      }),
    );
    await waitFor(() => expect(result.current.addCardReason).toMatch(/2027/));
  });

  it("loads what Add card sends only where a card is asked for", async () => {
    const preload = vi.spyOn(createCheckoutSession, "preload");
    const paid = read(answer({ billingStatus: BillingStatus.Active }));
    await waitFor(() =>
      expect(paid.result.current.status).toBe(BillingStatus.Active),
    );
    expect(preload).not.toHaveBeenCalled();
    read(answer({}));
    await waitFor(() => expect(preload).toHaveBeenCalledOnce());
    preload.mockRestore();
  });

  it("opens Checkout in a new tab and reads again until the card binds", async () => {
    const { result, asked } = read(
      answer({}),
      answer({}),
      answer({ billingStatus: BillingStatus.Active }),
    );
    await waitFor(() =>
      expect(result.current.status).toBe(BillingStatus.PaymentMethodRequired),
    );
    expect(result.current.addCardReason).toBeUndefined();
    expect(vi.mocked(useBillingOnboarding)).toHaveBeenCalledWith({
      active: false,
      checkoutTarget: "new-tab",
    });
    await new Promise((resolve) => setTimeout(resolve, 20));
    // No baseline poll: a page that asks for no card reads Stripe no more.
    expect(asked).toHaveBeenCalledOnce();

    act(() => result.current.addCard());
    expect(openCheckout).toHaveBeenCalledOnce();
    await waitFor(
      () => expect(result.current.status).toBe(BillingStatus.Active),
      { timeout: 6_000 },
    );
    // Bound: the window's 2 s reads stop with it.
    const reads = asked.mock.calls.length;
    await new Promise((resolve) => setTimeout(resolve, 2_500));
    expect(asked).toHaveBeenCalledTimes(reads);
  });
});
