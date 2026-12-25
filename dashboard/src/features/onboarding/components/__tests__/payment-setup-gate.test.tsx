import { render, screen, waitFor } from "@testing-library/react";
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import type { Session } from "@ory/client-fetch";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { mockCapabilities } from "@/test/mocks/capabilities";
import { PaymentSetupGate } from "../payment-setup-gate";

const query = vi.hoisted(() => ({
  data: undefined as
    | {
        workspaceBillingReadiness: {
          paymentMethodOnboardingRequired: boolean | null;
        } | null;
      }
    | undefined,
  calls: [] as Array<{ skip?: boolean; variables?: unknown }>,
}));

vi.mock("@apollo/client/react", () => ({
  useQuery: (
    _doc: unknown,
    options: { skip?: boolean; variables?: unknown },
  ) => {
    query.calls.push(options);
    return { data: options.skip ? undefined : query.data, loading: false };
  },
}));

const workspace = vi.hoisted(() => ({ id: "tea-a" as string | null }));
vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => ({ currentWorkspaceId: workspace.id }),
}));

const permissiveCapabilities = mockCapabilities();

const signedInBy = (method: string) =>
  ({
    authentication_methods: [{ method, aal: "aal1" }],
  }) as unknown as Session;

function renderGate(
  initialPath = "/",
  { route = "/", session = null as Session | null } = {},
) {
  // The gate reads the browser location (not the memory router's) for `next`,
  // the same way the login bounce does.
  window.history.replaceState({}, "", initialPath);
  const rootRoute = createRootRoute();
  const appRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: route,
    component: () => (
      <PaymentSetupGate>
        <p>App content</p>
      </PaymentSetupGate>
    ),
  });
  const wallRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/setup/payment",
    validateSearch: (search: Record<string, unknown>) => ({
      next: typeof search.next === "string" ? search.next : undefined,
    }),
    component: () => <p>Payment wall</p>,
  });
  const router = createRouter({
    routeTree: rootRoute.addChildren([appRoute, wallRoute]),
    history: createMemoryHistory({ initialEntries: [route] }),
    context: { client: {} as never, session },
  });
  return { ...render(<RouterProvider router={router} />), router };
}

beforeEach(() => {
  query.data = undefined;
  query.calls.length = 0;
  workspace.id = "tea-a";
  vi.mocked(useCapabilities).mockReturnValue(permissiveCapabilities);
});

describe("PaymentSetupGate", () => {
  it("sends a refused workspace's billing manager to the wall with the current href as next", async () => {
    query.data = {
      workspaceBillingReadiness: { paymentMethodOnboardingRequired: true },
    };
    const { router } = renderGate("/services/new?type=web");

    await waitFor(() =>
      expect(router.state.location.pathname).toBe("/setup/payment"),
    );
    expect(router.state.location.search).toEqual({
      next: "/services/new?type=web",
    });
    expect(await screen.findByText("Payment wall")).toBeInTheDocument();
    expect(screen.queryByText("App content")).not.toBeInTheDocument();
  });

  // "Forgot password" ends on Account Settings, where the new password is
  // chosen: an account with no card yet has to reach it too.
  it.each(["/settings", "/auth/reset-password"])(
    "leaves %s to someone account recovery just signed in",
    async (route) => {
      query.data = {
        workspaceBillingReadiness: { paymentMethodOnboardingRequired: true },
      };
      const { router } = renderGate(route, {
        route,
        session: signedInBy("code_recovery"),
      });
      expect(await screen.findByText("App content")).toBeInTheDocument();
      expect(router.state.location.pathname).toBe(route);
    },
  );

  // Switching away selects the other workspace only once this route mounts.
  it("lets a refused workspace be switched away from", async () => {
    query.data = {
      workspaceBillingReadiness: { paymentMethodOnboardingRequired: true },
    };
    const { router } = renderGate("/w/tea-b", { route: "/w/tea-b" });
    expect(await screen.findByText("App content")).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/w/tea-b");
  });

  it.each([
    ["any other page, after a recovery", "/services", "code_recovery"],
    ["Account Settings, after a password sign-in", "/settings", "password"],
    ["Account Settings, after a provider sign-in", "/settings", "oidc"],
  ])("still sends %s to the wall", async (_what, route, method) => {
    query.data = {
      workspaceBillingReadiness: { paymentMethodOnboardingRequired: true },
    };
    const { router } = renderGate(route, {
      route,
      session: signedInBy(method),
    });
    await waitFor(() =>
      expect(router.state.location.pathname).toBe("/setup/payment"),
    );
    expect(router.state.location.search).toEqual({ next: route });
  });

  it("renders the app when the server says a create would pass", async () => {
    query.data = {
      workspaceBillingReadiness: { paymentMethodOnboardingRequired: false },
    };
    const { router } = renderGate();
    expect(await screen.findByText("App content")).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/");
  });

  it("fails open while readiness is unknown", async () => {
    query.data = undefined;
    renderGate();
    expect(await screen.findByText("App content")).toBeInTheDocument();
  });

  it("never gates a member who cannot bind a card, and does not even ask", async () => {
    vi.mocked(useCapabilities).mockReturnValue({
      ...permissiveCapabilities,
      canManageBilling: false,
    });
    query.data = {
      workspaceBillingReadiness: { paymentMethodOnboardingRequired: true },
    };
    const { router } = renderGate();
    expect(await screen.findByText("App content")).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/");
    expect(query.calls.every((call) => call.skip === true)).toBe(true);
  });

  // w36/m1148: a non-manager's read is a refused, audited Stripe lookup, so
  // the gate asks nothing until capabilities have answered.
  it.each([
    ["still checking", { loading: true, loaded: false }],
    ["unavailable", { unavailable: true, loaded: false }],
  ])(
    "asks nothing while capabilities are %s, and renders the app",
    async (_name, overrides) => {
      vi.mocked(useCapabilities).mockReturnValue(mockCapabilities(overrides));
      query.data = {
        workspaceBillingReadiness: { paymentMethodOnboardingRequired: true },
      };
      const { router } = renderGate();
      expect(await screen.findByText("App content")).toBeInTheDocument();
      expect(router.state.location.pathname).toBe("/");
      expect(query.calls.length).toBeGreaterThan(0);
      expect(query.calls.every((call) => call.skip === true)).toBe(true);
    },
  );

  it("waits for a workspace before asking", async () => {
    workspace.id = null;
    query.data = {
      workspaceBillingReadiness: { paymentMethodOnboardingRequired: true },
    };
    renderGate();
    expect(await screen.findByText("App content")).toBeInTheDocument();
    expect(query.calls.every((call) => call.skip === true)).toBe(true);
  });
});
