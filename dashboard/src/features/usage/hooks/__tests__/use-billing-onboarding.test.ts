import { act, renderHook } from "@testing-library/react";
import { toast } from "sonner";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  createCheckoutSession,
  createPortalSession,
} from "../../lib/billing-sessions";
import { useBillingOnboarding } from "../use-billing-onboarding";

const client = vi.hoisted(() => ({ mutate: vi.fn() }));
vi.mock("@apollo/client/react", () => ({
  useApolloClient: () => client,
  useQuery: () => ({ data: undefined, loading: false, refetch: vi.fn() }),
}));
vi.mock("@/features/workspaces/context/hooks", async () => {
  const { mockWorkspaceContext } = await import("@/test/mocks/workspace");
  return mockWorkspaceContext();
});
vi.mock("sonner", () => ({ toast: { error: vi.fn() } }));

const chunkError = new TypeError("Failed to fetch dynamically imported module");
const tab = { opener: window, close: vi.fn(), location: { assign: vi.fn() } };

beforeEach(() => {
  vi.clearAllMocks();
  vi.spyOn(window, "open").mockReturnValue(tab as unknown as Window);
  vi.spyOn(console, "error").mockImplementation(() => {});
});
afterEach(() => vi.restoreAllMocks());

describe("useBillingOnboarding", () => {
  it("loads what its buttons send once it is active, before a click", () => {
    const checkout = vi.spyOn(createCheckoutSession, "preload");
    const portal = vi.spyOn(createPortalSession, "preload");
    const { rerender } = renderHook(
      ({ active }) => useBillingOnboarding({ active }),
      { initialProps: { active: false } },
    );
    expect(checkout).not.toHaveBeenCalled();
    expect(portal).not.toHaveBeenCalled();
    rerender({ active: true });
    expect(checkout).toHaveBeenCalledOnce();
    expect(portal).toHaveBeenCalledOnce();
  });

  it("opens Checkout's tab within the click, then sends it to Stripe", async () => {
    client.mutate.mockResolvedValue({
      data: { createBillingCheckoutSession: { url: "https://stripe.test/c" } },
    });
    const { result } = renderHook(() =>
      useBillingOnboarding({ checkoutTarget: "new-tab" }),
    );
    let opened!: Promise<void>;
    act(() => {
      opened = result.current.openCheckout();
      // A tab opened after an await is a blocked popup.
      expect(window.open).toHaveBeenCalledOnce();
    });
    expect(result.current.checkoutBusy).toBe(true);
    await act(() => opened);
    expect(tab.location.assign).toHaveBeenCalledWith("https://stripe.test/c");
    expect(result.current.checkoutBusy).toBe(false);
  });

  it("says Checkout failed, and offers it again, when its document will not load", async () => {
    vi.spyOn(createCheckoutSession, "send").mockRejectedValue(chunkError);
    const { result } = renderHook(() =>
      useBillingOnboarding({ checkoutTarget: "new-tab" }),
    );
    await act(() => result.current.openCheckout());
    expect(toast.error).toHaveBeenCalledOnce();
    expect(tab.close).toHaveBeenCalledOnce();
    expect(result.current.checkoutBusy).toBe(false);
  });

  it("says the portal failed, and offers it again, when its document will not load", async () => {
    vi.spyOn(createPortalSession, "send").mockRejectedValue(chunkError);
    const { result } = renderHook(() => useBillingOnboarding());
    await act(() => result.current.openPortal());
    expect(toast.error).toHaveBeenCalledOnce();
    expect(result.current.portalBusy).toBe(false);
  });
});
