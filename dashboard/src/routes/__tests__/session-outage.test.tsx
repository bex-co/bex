import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import {
  Outlet,
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  type AnyRoute,
} from "@tanstack/react-router";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import ErrorPage from "@/common/root-route/error-page";
import { requireAuth } from "@/common/lib/auth/auth";
import { invalidateSessionCache } from "@/common/server-fn/session";

const toSession = vi.hoisted(() => vi.fn());
vi.mock("@/common/lib/ory/frontend", () => ({
  createFrontendApi: () => ({ toSession }),
}));
vi.mock(
  "@/common/components/dashboard-layout/contextual-rails",
  async (importOriginal) => ({
    ...(await importOriginal<
      typeof import("@/common/components/dashboard-layout/contextual-rails")
    >()),
    preloadContextualRailForMatches: () => Promise.resolve(),
  }),
);

import { Route as RootRoute } from "@/routes/__root";

const LIVE = { id: "session-1", identity: { id: "user-1" } };
const refused = (status: number, id?: string) => ({
  response: new Response(JSON.stringify({ error: { id } }), { status }),
});
/** Kratos never answers: the check's own deadline is what ends the call. */
const stalled = (_params: unknown, { signal }: { signal: AbortSignal }) =>
  new Promise((_resolve, reject) => {
    if (signal.aborted) reject(signal.reason);
    signal.addEventListener("abort", () => reject(signal.reason));
  });

const HREF = "/project/prj-1?env=evm-1&q=api#environments";

/** The app's root check and guard, around a guarded and a public page. */
function open(href: string) {
  const root = createRootRoute({
    component: Outlet,
    beforeLoad: RootRoute.options.beforeLoad as never,
  }) as unknown as AnyRoute;
  const page = (path: string, text: string, guarded: boolean) =>
    createRoute({
      getParentRoute: () => root,
      path,
      component: () => <div>{text}</div>,
      ...(guarded ? { beforeLoad: requireAuth() as never } : {}),
    });
  const router = createRouter({
    routeTree: root.addChildren([
      page("/project/$projectId", "Guarded page", true),
      page("/auth/login", "Sign-in page", false),
      page("/legal/terms", "Public page", false),
    ]),
    history: createMemoryHistory({ initialEntries: [href] }),
    defaultErrorComponent: ErrorPage,
    defaultPendingMinMs: 0,
    context: { client: {} } as never,
  });
  render(<RouterProvider router={router as never} />);
  return router;
}

// w39/m3: a Kratos fault is not a sign-out.
describe("a page opened while Kratos is failing", () => {
  beforeEach(() => {
    invalidateSessionCache();
    toSession.mockReset();
    // React and the router report the intentional boundary failure.
    vi.spyOn(console, "error").mockImplementation(() => {});
    vi.spyOn(console, "warn").mockImplementation(() => {});
  });
  afterEach(() => vi.restoreAllMocks());

  it.each([
    ["answers 500", () => Promise.reject(refused(500))],
    ["answers 503", () => Promise.reject(refused(503))],
    ["is unreachable", () => Promise.reject(new TypeError("fetch failed"))],
    ["stalls", stalled],
  ])(
    "shows a retry page when it %s, and Retry returns to the same URL",
    async (_, fault) => {
      vi.spyOn(AbortSignal, "timeout").mockReturnValue(AbortSignal.abort());
      toSession.mockImplementation(fault);
      const router = open(HREF);
      expect(
        await screen.findByText("We couldn't load this page"),
      ).toBeVisible();
      expect(router.state.location.href).toBe(HREF);

      toSession.mockResolvedValue(LIVE);
      fireEvent.click(screen.getByRole("button", { name: "Try again" }));

      expect(await screen.findByText("Guarded page")).toBeVisible();
      expect(router.state.location.href).toBe(HREF);
    },
  );

  it("lets a return from sign-in through once Kratos recovers", async () => {
    toSession.mockRejectedValueOnce(refused(503));
    const router = open("/auth/login");
    expect(await screen.findByText("Sign-in page")).toBeVisible();

    toSession.mockResolvedValue(LIVE);
    await router.navigate({ href: HREF } as never);

    expect(await screen.findByText("Guarded page")).toBeVisible();
  });

  it("still draws a public page", async () => {
    toSession.mockRejectedValue(refused(503));
    open("/legal/terms");
    expect(await screen.findByText("Public page")).toBeVisible();
  });

  it.each([
    ["a 401 to sign-in", refused(401), undefined],
    [
      "a pending second factor to its challenge",
      refused(403, "session_aal2_required"),
      "aal2",
    ],
  ])("still sends %s", async (_, answer, aal) => {
    toSession.mockRejectedValue(answer);
    const router = open(HREF);
    expect(await screen.findByText("Sign-in page")).toBeVisible();
    await waitFor(() =>
      expect(router.state.location.search).toMatchObject({ next: HREF }),
    );
    expect((router.state.location.search as { aal?: string }).aal).toBe(aal);
  });
});
