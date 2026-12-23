import { render, screen, waitFor } from "@testing-library/react";
import {
  RouterProvider,
  createMemoryHistory,
  createRootRouteWithContext,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import type { Session } from "@ory/client-fetch";
import { describe, expect, it } from "vitest";
import type { RouterContext } from "@/common/types/router-context";
import { PasswordSetupGate } from "../password-setup-gate";

function renderGate(methods: string[], path = "/") {
  window.history.replaceState({}, "", path);
  const rootRoute = createRootRouteWithContext<RouterContext>()();
  const app = createRoute({
    getParentRoute: () => rootRoute,
    path: "/",
    component: () => (
      <PasswordSetupGate>
        <p>App content</p>
      </PasswordSetupGate>
    ),
  });
  const step = createRoute({
    getParentRoute: () => rootRoute,
    path: "/setup/password",
    validateSearch: (search: Record<string, unknown>) => ({
      next: typeof search.next === "string" ? search.next : undefined,
    }),
    component: () => <p>Password step</p>,
  });
  const session = {
    authentication_methods: methods.map((method) => ({ method, aal: "aal1" })),
  } as unknown as Session;
  const router = createRouter({
    routeTree: rootRoute.addChildren([app, step]),
    history: createMemoryHistory({ initialEntries: ["/"] }),
    context: { client: {} as never, session },
  });
  render(<RouterProvider router={router} />);
  return router;
}

describe("PasswordSetupGate (ADR075 D8)", () => {
  it("brings an unfinished sign-up back to its password, keeping the page", async () => {
    const router = renderGate(["code"], "/services/new?type=web");
    await waitFor(() =>
      expect(router.state.location.pathname).toBe("/setup/password"),
    );
    expect(router.state.location.search).toEqual({
      next: "/services/new?type=web",
    });
    expect(screen.queryByText("App content")).not.toBeInTheDocument();
  });

  it.each([[["code", "password"]], [["password"]], [["oidc"]], [[]]])(
    "lets a session signed in with %j through",
    async (methods) => {
      renderGate(methods);
      expect(await screen.findByText("App content")).toBeInTheDocument();
    },
  );
});
