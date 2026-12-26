import { act, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { mockCapabilities } from "@/test/mocks/capabilities";
import type { BillingReadiness } from "@/features/usage/hooks/use-billing-onboarding";
import { PaymentMethodRejection } from "@/graphql/schema-types";
import PaymentSetupPage from "..";

const billing = vi.hoisted(() => ({
  readiness: null as BillingReadiness | null,
  loading: false,
  error: undefined as Error | undefined,
  checkoutBusy: false,
  openCheckout: vi.fn(),
  openPortal: vi.fn(),
  refetch: vi.fn(),
  options: [] as unknown[],
}));

vi.mock("@/features/usage/hooks/use-billing-onboarding", () => ({
  useBillingOnboarding: (options: unknown) => {
    billing.options.push(options);
    return {
      readiness: billing.readiness,
      loading: billing.loading,
      error: billing.error,
      checkoutBusy: billing.checkoutBusy,
      portalBusy: false,
      openCheckout: billing.openCheckout,
      openPortal: billing.openPortal,
      refetch: billing.refetch,
    };
  },
}));

vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => ({
    currentWorkspaceId: "tea-a",
    currentWorkspace: {
      id: "tea-a",
      name: "acme",
      plan: "hobby",
      role: "admin",
    },
  }),
}));

// The self-host exit mounts a delete-account mutation; the wall itself never
// fires it, so a stub that records nothing is enough here. The exit's own
// behavior is covered in self-host-exit.test.tsx.
vi.mock("@apollo/client/react", () => ({
  useMutation: () => [vi.fn(), { loading: false }],
}));

const permissiveCapabilities = mockCapabilities();

function readiness(
  overrides: Partial<BillingReadiness> = {},
): BillingReadiness {
  return {
    workspaceId: "tea-a",
    mode: "test",
    customerReady: false,
    subscriptionReady: false,
    paymentMethodReady: false,
    paymentMethodBrand: "",
    paymentMethodLast4: "",
    paymentMethodRequired: true,
    paymentMethodOnboardingRequired: true,
    paymentMethodRejection: "",
    paymentMethodLockedUntil: "",
    lifecycle: {
      status: "healthy",
      reason: "",
      graceDeadline: "",
      enforcementOwned: false,
      recoveryPending: false,
      allowedActions: [],
      updatedAt: "",
      overdueInvoice: null,
    },
    tax: {
      configured: false,
      enabled: false,
      reason: "",
      productTaxCode: "",
      taxBehavior: "",
      registrationCount: 0,
    },
    ...overrides,
  };
}

function renderWall(initialEntry = "/setup/payment") {
  const rootRoute = createRootRoute();
  const wallRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/setup/payment",
    validateSearch: (search: Record<string, unknown>) => ({
      next: typeof search.next === "string" ? search.next : undefined,
      billing:
        search.billing === "success" || search.billing === "cancelled"
          ? (search.billing as "success" | "cancelled")
          : undefined,
    }),
    component: PaymentSetupPage,
  });
  const homeRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/",
    component: () => <p>Overview</p>,
  });
  const newServiceRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/services/new",
    component: () => <p>New service</p>,
  });
  const logoutRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/auth/logout",
    component: () => <p>Logout</p>,
  });
  const router = createRouter({
    routeTree: rootRoute.addChildren([
      wallRoute,
      homeRoute,
      newServiceRoute,
      logoutRoute,
    ]),
    history: createMemoryHistory({ initialEntries: [initialEntry] }),
    context: { client: {} as never, session: null },
  });
  return { ...render(<RouterProvider router={router} />), router };
}

beforeEach(() => {
  billing.readiness = null;
  billing.loading = false;
  billing.error = undefined;
  billing.checkoutBusy = false;
  billing.openCheckout.mockReset();
  billing.refetch.mockReset();
  billing.options.length = 0;
  vi.mocked(useCapabilities).mockReturnValue(permissiveCapabilities);
});

describe("PaymentSetupPage", () => {
  it("walls a refused workspace: names it, opens Checkout, and offers the self-host and sign-out exits", async () => {
    billing.readiness = readiness();
    const user = userEvent.setup();
    const { router } = renderWall("/setup/payment?next=%2Fservices%2Fnew");

    expect(
      await screen.findByRole("heading", {
        level: 1,
        name: "Add a payment method",
      }),
    ).toBeInTheDocument();
    expect(screen.getByText("Payment method required")).toBeInTheDocument();
    expect(screen.getByText("Workspace: acme")).toBeInTheDocument();
    expect(screen.getByText("Stripe Test Mode")).toBeInTheDocument();

    await user.click(
      screen.getByRole("button", { name: "Add test payment method" }),
    );
    expect(billing.openCheckout).toHaveBeenCalledOnce();

    // The self-host exit is a button, not a link: it deletes the account, so it
    // must open a confirmation rather than navigate on a single click.
    expect(
      screen.getByRole("button", { name: "Delete this account and self-host" }),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("link", { name: /self-host/i }),
    ).not.toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Sign out" })).toHaveAttribute(
      "href",
      "/auth/logout",
    );
    // Still on the wall — nothing forwarded a refused workspace.
    expect(router.state.location.pathname).toBe("/setup/payment");
  });

  it("returns Stripe to the wall itself, deep link intact, and reads readiness every 25 s while no Checkout has started (w22/101)", async () => {
    billing.readiness = readiness();
    renderWall("/setup/payment?next=%2Fservices%2Fnew%3Ftype%3Dweb");
    await screen.findByText("Payment method required");
    // Every read waits on Stripe: a wall left open before Checkout must not
    // read it 1,800 times an hour.
    expect(billing.options.at(-1)).toMatchObject({
      active: true,
      pollInterval: 25_000,
      returnPath: "/setup/payment?next=%2Fservices%2Fnew%3Ftype%3Dweb",
    });
    expect(
      billing.options.every(
        (options) =>
          (options as { pollInterval: number }).pollInterval >= 25_000,
      ),
    ).toBe(true);
  });

  it("reads readiness every 2 s after Checkout returns, until the card shows, for at most ten minutes (w22/101)", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      billing.readiness = readiness();
      const { router } = renderWall(
        "/setup/payment?billing=success&next=%2Fservices%2Fnew",
      );
      await screen.findByText(
        "Payment method received — confirming with Stripe…",
      );
      expect(billing.options.at(-1)).toMatchObject({ pollInterval: 2_000 });

      // Nine minutes on, the webhook still has not landed: still 2 s.
      act(() => vi.advanceTimersByTime(9 * 60_000));
      expect(billing.options.at(-1)).toMatchObject({ pollInterval: 2_000 });

      // Past ten minutes a tab left open drops to the baseline.
      act(() => vi.advanceTimersByTime(60_000));
      await waitFor(() =>
        expect(billing.options.at(-1)).toMatchObject({ pollInterval: 25_000 }),
      );
      expect(router.state.location.pathname).toBe("/setup/payment");
    } finally {
      vi.useRealTimers();
    }
  });

  it("labels the live-mode button without the test qualifier", async () => {
    billing.readiness = readiness({ mode: "live" });
    renderWall();
    expect(
      await screen.findByRole("button", { name: "Add payment method" }),
    ).toBeInTheDocument();
    expect(screen.queryByText("Stripe Test Mode")).not.toBeInTheDocument();
  });

  it.each([
    ["live", "Add payment method"],
    ["test", "Add test payment method"],
  ])(
    "wraps a long %s-mode label inside the button, which stays 40 px tall on one line",
    async (mode, name) => {
      billing.readiness = readiness({ mode });
      renderWall();
      const button = await screen.findByRole("button", { name });
      expect(button).toHaveClass("h-auto", "min-h-10", "whitespace-normal");
      expect(button).not.toHaveClass("whitespace-nowrap");
      expect(button).not.toHaveClass("h-10");
    },
  );

  it("explains a canceled Checkout without leaving the wall", async () => {
    billing.readiness = readiness();
    renderWall("/setup/payment?billing=cancelled");
    expect(
      await screen.findByText(
        "Checkout was canceled. No payment method was added.",
      ),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Add test payment method" }),
    ).toBeInTheDocument();
  });

  it("shows the confirming status after a successful Checkout until the webhook commits", async () => {
    billing.readiness = readiness();
    renderWall("/setup/payment?billing=success");
    expect(await screen.findByRole("status")).toHaveTextContent(
      "Payment method received — confirming with Stripe…",
    );
  });

  it("says why a refused card did not bind instead of confirming forever (ADR091 D10.5)", async () => {
    billing.readiness = readiness({
      paymentMethodRejection: PaymentMethodRejection.PrepaidCard,
    });
    renderWall("/setup/payment?billing=success");
    expect(
      await screen.findByText(
        "Prepaid cards aren't accepted; add a credit or debit card.",
      ),
    ).toBeInTheDocument();
    expect(
      screen.queryByText("Payment method received — confirming with Stripe…"),
    ).not.toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Add test payment method" }),
    ).toBeInTheDocument();
  });

  it("continues to the deep link the moment the server says the gate is open", async () => {
    billing.readiness = readiness({ paymentMethodOnboardingRequired: false });
    const { router } = renderWall("/setup/payment?next=%2Fservices%2Fnew");
    await waitFor(() =>
      expect(router.state.location.pathname).toBe("/services/new"),
    );
    expect(await screen.findByText("New service")).toBeInTheDocument();
    expect(billing.openCheckout).not.toHaveBeenCalled();
  });

  it("falls back to the overview when there is no deep link", async () => {
    billing.readiness = readiness({ paymentMethodOnboardingRequired: false });
    const { router } = renderWall();
    await waitFor(() => expect(router.state.location.pathname).toBe("/"));
  });

  it("forwards a member who cannot bind a card here instead of walling them", async () => {
    vi.mocked(useCapabilities).mockReturnValue({
      ...permissiveCapabilities,
      canManageBilling: false,
    });
    billing.readiness = null;
    const { router } = renderWall("/setup/payment?next=%2Fservices%2Fnew");
    await waitFor(() =>
      expect(router.state.location.pathname).toBe("/services/new"),
    );
    // And never asked for a readiness they are not allowed to read.
    expect(billing.options[0]).toMatchObject({ active: false });
  });

  it("holds the wall's actions while readiness is unknown", async () => {
    billing.loading = true;
    renderWall();
    await screen.findByText("Payment method required");
    expect(
      screen.queryByRole("button", { name: /payment method/ }),
    ).not.toBeInTheDocument();
    expect(screen.getByRole("status")).toHaveTextContent("Continuing…");
  });

  it("is not a dead end when readiness cannot be read", async () => {
    billing.error = new Error("billing unavailable");
    const user = userEvent.setup();
    const { router } = renderWall("/setup/payment?next=%2Fservices%2Fnew");

    expect(
      await screen.findByText(/Billing details are unavailable right now/),
    ).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Try again" }));
    expect(billing.refetch).toHaveBeenCalledOnce();

    await user.click(
      screen.getByRole("link", { name: "Continue to the dashboard" }),
    );
    await waitFor(() =>
      expect(router.state.location.pathname).toBe("/services/new"),
    );
  });
});
