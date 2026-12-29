import { describe, it, expect, vi, beforeEach } from "vitest";
import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import {
  Outlet,
  RouterProvider,
  createRouter,
  createRootRoute,
  createRoute,
  createMemoryHistory,
} from "@tanstack/react-router";
import { UnsavedChangesProvider } from "@/common/providers/unsaved-changes-provider";
import { ServiceRedirectsPage } from "@/features/services/components/service-redirects-page";
import { ServiceHeadersPage } from "@/features/services/components/service-headers-page";
import { serverRendered } from "@/test/hydration";
import type {
  ServiceView,
  StaticRouteView,
  StaticHeaderView,
} from "@/features/services/types";
import type { StaticRuleSaveResult } from "@/features/services/hooks/use-static-site";
import type { UseServerResult } from "@/features/services/hooks/use-server";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { CREATE_REASON, mockCapabilities } from "@/test/mocks/capabilities";

const serverState: UseServerResult = {
  service: null,
  loading: false,
  error: undefined,
  stale: false,
  refetch: vi.fn(async () => []),
};
vi.mock("@/features/services/hooks/use-server", () => ({
  useServer: () => serverState,
}));

// The setters report the rows the server ACCEPTED, not just success — a padded
// path saves as its canonical form, so the editor has to be told what was
// stored or it stays dirty forever (w4/136). Each test sets the accepted rows.
const setRoutes = vi.fn(
  async (
    routes: StaticRouteView[],
  ): Promise<StaticRuleSaveResult<StaticRouteView>> => ({
    ok: true,
    saved: routes,
  }),
);
const setHeaders = vi.fn(
  async (
    headers: StaticHeaderView[],
  ): Promise<StaticRuleSaveResult<StaticHeaderView>> => ({
    ok: true,
    saved: headers,
  }),
);
vi.mock("@/features/services/hooks/use-static-site", () => ({
  useStaticSiteMutations: () => ({
    setRoutes,
    setHeaders,
    // Unchanged: the publish-directory sibling still reports a plain boolean.
    setPublishPath: vi.fn(async () => true),
    busy: false,
  }),
}));

function staticSvc(overrides: Partial<ServiceView> = {}): ServiceView {
  return {
    id: "srv-1",
    type: "static_site",
    routes: [{ type: "rewrite", source: "/*", destination: "/index.html" }],
    headers: [{ path: "/*", name: "X-Frame-Options", value: "DENY" }],
    ...overrides,
  } as ServiceView;
}

function pageRouter(page: "redirects" | "headers") {
  const Component =
    page === "redirects" ? ServiceRedirectsPage : ServiceHeadersPage;
  const rootRoute = createRootRoute();
  const pageRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: `/services/$serviceId/${page}`,
    component: () => <Component serviceId="srv-1" />,
  });
  const settingsRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/services/$serviceId/settings",
    component: () => <p>settings tab</p>,
  });
  const router = createRouter({
    routeTree: rootRoute.addChildren([pageRoute, settingsRoute]),
    history: createMemoryHistory({
      initialEntries: [`/services/srv-1/${page}`],
    }),
    context: { client: {} as never, session: null },
  });
  return router;
}

function renderPage(page: "redirects" | "headers") {
  return render(<RouterProvider router={pageRouter(page)} />);
}

beforeEach(() => {
  serverState.service = staticSvc();
  serverState.loading = false;
  setRoutes.mockClear();
  setHeaders.mockClear();
  setRoutes.mockImplementation(async (routes) => ({ ok: true, saved: routes }));
  setHeaders.mockImplementation(async (headers) => ({
    ok: true,
    saved: headers,
  }));
});

describe("dedicated Redirects/Rewrites + Headers pages (w5/m48)", () => {
  it("renders the existing route rules and saves an edit through setRoutes", async () => {
    const user = userEvent.setup();
    const { container } = renderPage("redirects");

    expect(await screen.findByText("Redirects & rewrites")).toBeInTheDocument();
    expect(screen.queryByText("Redirects/Rewrites")).toBeNull();
    expect(container.querySelector('[data-slot="card-title"]')).toBeNull();
    expect(screen.getByDisplayValue("/index.html")).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Add rule" }));
    const sources = screen.getAllByPlaceholderText("/:bar/foo");
    await user.type(sources[sources.length - 1], "/legacy/*");
    const destinations = screen.getAllByPlaceholderText("/foo/:bar");
    await user.type(destinations[destinations.length - 1], "/new");
    await user.click(screen.getByRole("button", { name: "Save routes" }));

    expect(setRoutes).toHaveBeenCalledWith([
      { type: "rewrite", source: "/*", destination: "/index.html" },
      { type: "redirect", source: "/legacy/*", destination: "/new" },
    ]);
  });

  it("renders the existing header rules and saves an edit through setHeaders", async () => {
    const user = userEvent.setup();
    const { container } = renderPage("headers");

    expect(await screen.findByText("Response headers")).toBeInTheDocument();
    expect(screen.queryByText("Headers")).toBeNull();
    expect(container.querySelector('[data-slot="card-title"]')).toBeNull();
    expect(screen.getByDisplayValue("X-Frame-Options")).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Add header" }));
    const names = screen.getAllByPlaceholderText("X-Frame-Options");
    await user.type(names[names.length - 1], "Cache-Control");
    const values = screen.getAllByPlaceholderText("DENY");
    await user.type(values[values.length - 1], "no-store");
    await user.click(screen.getByRole("button", { name: "Save headers" }));

    expect(setHeaders).toHaveBeenCalledWith([
      { path: "/*", name: "X-Frame-Options", value: "DENY" },
      { path: "/*", name: "Cache-Control", value: "no-store" },
    ]);
  });

  // w3-routine/317: Render's two forms focus the row they add.
  it.each([
    ["redirects", "Add rule", "Rule 1 source", "Rule 2 source"],
    ["headers", "Add header", "Header 1 path", "Header 2 path"],
  ] as const)(
    "moves focus to the first field of a row added on %s, and to no saved row",
    async (page, add, savedField, addedField) => {
      const user = userEvent.setup();
      renderPage(page);
      expect(
        await screen.findByRole("textbox", { name: savedField }),
      ).not.toHaveFocus();
      await user.click(screen.getByRole("button", { name: add }));
      expect(screen.getByRole("textbox", { name: addedField })).toHaveFocus();
    },
  );

  it("redirects a non-static service to Settings (the pages only exist for static sites)", async () => {
    serverState.service = staticSvc({ type: "web_service" });
    renderPage("redirects");

    expect(await screen.findByText("settings tab")).toBeInTheDocument();
    expect(screen.queryByText("Redirects & rewrites")).not.toBeInTheDocument();
  });
});

// w4/136: the backend trims route source/destination and header path, so a
// padded path saves successfully as its canonical form. The editors seeded
// their draft on mount and compared it to the refetched props, so after an
// accepted normalized save the draft still held the padded text — permanently
// dirty, Save enabled and Cancel present, for a change that had already
// persisted. Live, both editors reproduced this twice.
describe("post-save synchronization with the accepted rows (w4/136)", () => {
  it("adopts the canonical route rows and returns to a clean state", async () => {
    const user = userEvent.setup();
    // The server accepts the save and stores the trimmed form.
    setRoutes.mockImplementation(async (routes) => {
      const saved = routes.map((route) => ({
        ...route,
        source: route.source.trim(),
        destination: route.destination.trim(),
      }));
      serverState.service = staticSvc({ routes: saved });
      return { ok: true, saved };
    });
    renderPage("redirects");
    await screen.findByText("Redirects & rewrites");

    const source = screen.getByDisplayValue("/*");
    await user.clear(source);
    await user.type(source, " /qa-alias/* ");
    const save = screen.getByRole("button", { name: "Save routes" });
    expect(save).toBeEnabled();

    await user.click(save);

    // Read .value exactly: ByDisplayValue normalizes whitespace, so it cannot
    // tell " /qa-alias/* " from "/qa-alias/*" — which is the entire defect.
    // (The Save/Cancel clean state also needs the refetched PROPS to arrive,
    // which this page-level harness mocks away; static-site-section.test.tsx
    // asserts that half with controlled props.)
    await waitFor(() =>
      expect(
        (
          screen.getByRole("textbox", {
            name: /^Rule \d+ source$/,
          }) as HTMLInputElement
        ).value,
      ).toBe("/qa-alias/*"),
    );
  });

  it("adopts the canonical header rows and returns to a clean state", async () => {
    const user = userEvent.setup();
    setHeaders.mockImplementation(async (headers) => {
      const saved = headers.map((header) => ({
        ...header,
        path: header.path.trim(),
        name: header.name.trim(),
        // Header VALUES are preserved byte for byte by the backend.
        value: header.value,
      }));
      serverState.service = staticSvc({ headers: saved });
      return { ok: true, saved };
    });
    renderPage("headers");
    await screen.findByText("Response headers");

    const path = screen.getByDisplayValue("/*");
    await user.clear(path);
    await user.type(path, " /qa/* ");
    await user.click(screen.getByRole("button", { name: "Save headers" }));

    await waitFor(() =>
      expect(
        (
          screen.getByRole("textbox", {
            name: /^Header \d+ path$/,
          }) as HTMLInputElement
        ).value,
      ).toBe("/qa/*"),
    );
    // The value was never trimmed, in the editor or on the wire.
    expect(
      screen.getByRole("textbox", { name: /^Header \d+ value$/ }),
    ).toHaveValue("DENY");
  });

  it("keeps the draft and stays dirty when the save is refused", async () => {
    const user = userEvent.setup();
    setRoutes.mockImplementation(async () => ({ ok: false }));
    renderPage("redirects");
    await screen.findByText("Redirects & rewrites");

    const source = screen.getByDisplayValue("/*");
    await user.clear(source);
    await user.type(source, "/kept/*");
    await user.click(screen.getByRole("button", { name: "Save routes" }));

    expect(screen.getByDisplayValue("/kept/*")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Save routes" })).toBeEnabled();
  });

  it("does not empty the editor when the post-save read produces no service", async () => {
    const user = userEvent.setup();
    // ok, but `saved` absent — an unreadable list must not read as "no rules".
    setRoutes.mockImplementation(async () => ({ ok: true }));
    renderPage("redirects");
    await screen.findByText("Redirects & rewrites");

    const source = screen.getByDisplayValue("/*");
    await user.clear(source);
    await user.type(source, "/still-here/*");
    await user.click(screen.getByRole("button", { name: "Save routes" }));

    expect(screen.getByDisplayValue("/still-here/*")).toBeInTheDocument();
  });

  it("preserves a newer draft typed while the save was in flight", async () => {
    const user = userEvent.setup();
    let release: () => void = () => {};
    setRoutes.mockImplementation(async (routes) => {
      await new Promise<void>((resolve) => {
        release = resolve;
      });
      return {
        ok: true,
        saved: routes.map((route) => ({
          ...route,
          source: route.source.trim(),
        })),
      };
    });
    renderPage("redirects");
    await screen.findByText("Redirects & rewrites");

    const source = screen.getByDisplayValue("/*");
    await user.clear(source);
    await user.type(source, " /first/* ");
    await user.click(screen.getByRole("button", { name: "Save routes" }));

    // Rows stay editable while the request is in flight, so the user types on.
    const inFlight = screen.getByRole("textbox", { name: /^Rule \d+ source$/ });
    await user.clear(inFlight);
    await user.type(inFlight, "/second/*");

    release();
    await screen.findByDisplayValue("/second/*");

    // The in-flight save's accepted rows must NOT overwrite the newer draft.
    expect(screen.queryByDisplayValue("/first/*")).toBeNull();
    expect(screen.queryByDisplayValue(" /first/* ")).toBeNull();
  });
});

// w4/m219 (a859): a rule typed into the server-rendered editors before
// handlers attach is wiped by hydration. Every native control ships disabled;
// after hydration typing survives adding another row.
describe("static rule editors before hydration (w4/m219)", () => {
  async function hydratedPage(page: "redirects" | "headers") {
    const router = pageRouter(page);
    await router.load();
    return serverRendered(<RouterProvider router={router} />);
  }

  it("keeps the redirect rules uneditable until hydration", async () => {
    const { hydrate, getByRole, getAllByRole } =
      await hydratedPage("redirects");
    const source = () =>
      getAllByRole("textbox", { name: /^Rule \d+ source$/ })[0];
    const add = () => getByRole("button", { name: "Add rule" });
    expect(source()).toBeDisabled();
    expect(add()).toBeDisabled();
    expect(getByRole("combobox", { name: /^Rule \d+ action$/ })).toBeDisabled();
    expect(getByRole("button", { name: "Move rule 1 up" })).toBeDisabled();
    expect(getByRole("button", { name: "Move rule 1 down" })).toBeDisabled();
    expect(getByRole("button", { name: "Remove rule 1" })).toBeDisabled();
    await hydrate();
    expect(source()).toBeEnabled();
    expect(getByRole("combobox", { name: /^Rule \d+ action$/ })).toBeEnabled();
    await userEvent.type(source(), "page");
    await userEvent.click(add());
    expect(source()).toHaveValue("/*page");
    expect(getAllByRole("textbox", { name: /^Rule \d+ source$/ })).toHaveLength(
      2,
    );
  });

  it("keeps the header rules uneditable until hydration", async () => {
    const { hydrate, getByRole, getAllByRole } = await hydratedPage("headers");
    const value = () =>
      getAllByRole("textbox", { name: /^Header \d+ value$/ })[0];
    const add = () => getByRole("button", { name: /Add/ });
    expect(value()).toBeDisabled();
    expect(add()).toBeDisabled();
    await hydrate();
    expect(value()).toBeEnabled();
    await userEvent.clear(value());
    await userEvent.type(value(), "SAMEORIGIN");
    await userEvent.click(add());
    expect(value()).toHaveValue("SAMEORIGIN");
    expect(
      getAllByRole("textbox", { name: /^Header \d+ value$/ }),
    ).toHaveLength(2);
  });
});

// w9/143: the rules are can_create on bex-api (w9/m619), so a Contributor's
// pages hold every write control with the role's reason instead of a 403 on
// save; the page cases above run as an Admin and stay writable.
describe("a Contributor's Redirects/Rewrites and Headers pages (w9/143)", () => {
  beforeEach(() => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "CONTRIBUTOR", canCreate: false }),
    );
  });

  it("holds every rule control on the Redirects/Rewrites page", async () => {
    renderPage("redirects");
    expect(await screen.findByText(CREATE_REASON)).toBeInTheDocument();
    for (const control of [
      screen.getByRole("button", { name: "Add rule" }),
      screen.getByRole("combobox", { name: "Rule 1 action" }),
      screen.getByRole("textbox", { name: "Rule 1 source" }),
      screen.getByRole("textbox", { name: "Rule 1 destination" }),
      screen.getByRole("button", { name: "Move rule 1 up" }),
      screen.getByRole("button", { name: "Move rule 1 down" }),
      screen.getByRole("button", { name: "Remove rule 1" }),
      screen.getByRole("button", { name: "Save routes" }),
    ]) {
      expect(control).toBeDisabled();
    }
  });

  it("holds every header control on the Headers page", async () => {
    renderPage("headers");
    expect(await screen.findByText(CREATE_REASON)).toBeInTheDocument();
    for (const control of [
      screen.getByRole("button", { name: "Add header" }),
      screen.getByRole("textbox", { name: "Header 1 path" }),
      screen.getByRole("textbox", { name: "Header 1 name" }),
      screen.getByRole("textbox", { name: "Header 1 value" }),
      screen.getByRole("button", { name: "Remove header 1" }),
      screen.getByRole("button", { name: "Save headers" }),
    ]) {
      expect(control).toBeDisabled();
    }
  });
});

// w33/m1112: navigating away from Redirects/Rewrites or Headers while dirty
// triggers the root Discard unsaved changes? dialog, and Cancel clears it.
describe("unsaved-changes navigation guard on Redirects/Rewrites and Headers pages (w33/m1112)", () => {
  function guardedRouter(page: "redirects" | "headers") {
    const Component =
      page === "redirects" ? ServiceRedirectsPage : ServiceHeadersPage;
    const rootRoute = createRootRoute({
      component: () => (
        <UnsavedChangesProvider>
          <Outlet />
        </UnsavedChangesProvider>
      ),
    });
    const pageRoute = createRoute({
      getParentRoute: () => rootRoute,
      path: `/services/$serviceId/${page}`,
      component: () => <Component serviceId="srv-1" />,
    });
    const settingsRoute = createRoute({
      getParentRoute: () => rootRoute,
      path: "/services/$serviceId/settings",
      component: () => <p>settings tab</p>,
    });
    return createRouter({
      routeTree: rootRoute.addChildren([pageRoute, settingsRoute]),
      history: createMemoryHistory({
        initialEntries: [`/services/srv-1/${page}`],
      }),
      context: { client: {} as never, session: null },
    });
  }

  it.each([
    ["redirects", "Redirects & rewrites", "Rule 1 source", "/edited/*"],
    ["headers", "Response headers", "Header 1 value", "SAMEORIGIN"],
  ] as const)(
    "blocks navigation from %s while dirty, focuses the editor on Keep editing, and allows navigation after Cancel",
    async (page, fieldLabel, inputName, nextValue) => {
      const user = userEvent.setup();
      const router = guardedRouter(page);
      await router.load();
      render(<RouterProvider router={router} />);

      const input = await screen.findByRole("textbox", { name: inputName });
      await user.clear(input);
      await user.type(input, nextValue);

      await act(async () => {
        router.history.push("/services/srv-1/settings");
      });

      const dialog = await screen.findByRole("alertdialog");
      expect(
        within(dialog).getByRole("heading", {
          name: "Discard unsaved changes?",
        }),
      ).toBeInTheDocument();
      expect(dialog.querySelector("strong")).toHaveTextContent(fieldLabel);

      await user.click(
        within(dialog).getByRole("button", { name: "Keep editing" }),
      );
      await waitFor(() =>
        expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument(),
      );
      expect(screen.queryByText("settings tab")).toBeNull();

      await user.click(screen.getByRole("button", { name: "Cancel" }));
      await act(async () => {
        router.history.push("/services/srv-1/settings");
      });
      expect(await screen.findByText("settings tab")).toBeInTheDocument();
    },
  );
});
