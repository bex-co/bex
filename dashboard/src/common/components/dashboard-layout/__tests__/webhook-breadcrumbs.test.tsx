import { render, screen, within } from "@testing-library/react";
import {
  Outlet,
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { beforeEach, describe, expect, it, vi } from "vitest";
import en from "@/i18n/resources-en";
import { DashboardBreadcrumbs } from "../dashboard-breadcrumbs";

// w3-routine/213: webhook detail routes fell through DashboardBreadcrumbs to
// PageBreadcrumb, rendering a static non-clickable "Webhooks" span and the raw
// truncated whk-... ID instead of a clickable Webhooks link and the webhook's
// display name.
const state = vi.hoisted(() => ({
  endpoint: null as null | {
    id: string;
    name: string;
    url: string;
    ownerId: string | null;
  },
  loading: false,
  error: undefined as Error | undefined,
  calls: [] as Array<{ id: string; poll?: boolean }>,
}));

vi.mock("@/features/webhooks/hooks/use-webhook", () => ({
  useWebhook: (id: string, options?: { poll?: boolean }) => {
    state.calls.push({ id, poll: options?.poll });
    return {
      endpoint: state.endpoint,
      loading: state.loading,
      error: state.error,
      refetch: vi.fn(async () => undefined),
    };
  },
}));

function renderAt(pathname: string) {
  const root = createRootRoute({
    component: () => (
      <>
        <DashboardBreadcrumbs />
        <Outlet />
      </>
    ),
  });
  const routes = [
    "/webhooks",
    "/webhooks/new",
    "/webhook/$webhookId",
    "/webhook/$webhookId/activity",
    "/webhook/$webhookId/settings",
  ].map((path) =>
    createRoute({
      getParentRoute: () => root,
      path,
      component: () => null,
    }),
  );
  const router = createRouter({
    routeTree: root.addChildren(routes),
    history: createMemoryHistory({ initialEntries: [pathname] }),
    context: {} as never,
  });
  return render(<RouterProvider router={router} />);
}

beforeEach(() => {
  state.endpoint = null;
  state.loading = false;
  state.error = undefined;
  state.calls.length = 0;
});

describe("webhook breadcrumbs (w3-routine/213)", () => {
  it.each([
    "/webhook/whk-deploy1",
    "/webhook/whk-deploy1/activity",
    "/webhook/whk-deploy1/settings",
  ])(
    "renders clickable Webhooks link and webhook name on %s without starting a second poll",
    async (pathname) => {
      state.endpoint = {
        id: "whk-deploy1",
        name: "Deploy notifications",
        url: "https://hooks.example.com/deploy",
        ownerId: "tea-one",
      };
      renderAt(pathname);

      const nav = await screen.findByRole("navigation", {
        name: "Breadcrumbs",
      });
      const link = within(nav).getByRole("link", {
        name: en["common.navWebhooks"],
      });
      expect(link).toHaveAttribute("href", "/webhooks");
      expect(link).not.toHaveAttribute("aria-current");
      expect(link).not.toHaveAttribute("data-status");
      expect(nav).toHaveTextContent("Deploy notifications");
      expect(nav).not.toHaveTextContent("whk-deploy1");
      expect(state.calls).toContainEqual({ id: "whk-deploy1", poll: false });
    },
  );

  it("keeps the Webhooks link named when its mobile label is hidden", async () => {
    state.endpoint = {
      id: "whk-deploy1",
      name: "Deploy notifications",
      url: "https://hooks.example.com/deploy",
      ownerId: "tea-one",
    };
    renderAt("/webhook/whk-deploy1/activity");

    await screen.findByRole("navigation", { name: "Breadcrumbs" });
    const link = screen.getByRole("link", {
      name: en["common.navWebhooks"],
    });
    for (const span of link.querySelectorAll("span")) {
      span.style.display = "none";
    }

    expect(
      screen.getByRole("link", { name: en["common.navWebhooks"] }),
    ).toHaveAttribute("href", "/webhooks");
  });

  it("falls back to endpoint url when endpoint name is blank", async () => {
    state.endpoint = {
      id: "whk-unnamed1",
      name: "   ",
      url: "https://hooks.example.com/unnamed",
      ownerId: "tea-one",
    };
    renderAt("/webhook/whk-unnamed1/settings");

    const nav = await screen.findByRole("navigation", { name: "Breadcrumbs" });
    expect(
      within(nav).getByRole("link", { name: en["common.navWebhooks"] }),
    ).toHaveAttribute("href", "/webhooks");
    expect(nav).toHaveTextContent("https://hooks.example.com/unnamed");
    expect(nav).not.toHaveTextContent("whk-unnamed1");
  });

  it("renders a skeleton during a cold load without flashing the raw whk- id", async () => {
    state.endpoint = null;
    state.loading = true;
    renderAt("/webhook/whk-cold1/activity");

    const nav = await screen.findByRole("navigation", { name: "Breadcrumbs" });
    const link = within(nav).getByRole("link", {
      name: en["common.navWebhooks"],
    });
    expect(link).toHaveAttribute("href", "/webhooks");
    expect(link).not.toHaveAttribute("aria-current");
    expect(nav.querySelector("[data-slot='skeleton']")).toBeInTheDocument();
    expect(nav).not.toHaveTextContent("whk-cold1");
  });

  it("keeps the clickable Webhooks link without a stuck skeleton on settled not-found, forbidden, or error states", async () => {
    state.endpoint = null;
    state.loading = false;
    state.error = new Error("not found");
    renderAt("/webhook/whk-missing1/settings");

    const nav = await screen.findByRole("navigation", { name: "Breadcrumbs" });
    const link = within(nav).getByRole("link", {
      name: en["common.navWebhooks"],
    });
    expect(link).toHaveAttribute("href", "/webhooks");
    expect(link).not.toHaveAttribute("aria-current");
    expect(link).not.toHaveAttribute("data-status");
    expect(nav.querySelector("[data-slot='skeleton']")).toBeNull();
    expect(nav).not.toHaveTextContent("whk-missing1");
  });

  it("keeps /webhooks and /webhooks/new breadcrumbs unchanged", async () => {
    const { unmount } = renderAt("/webhooks");
    const listNav = await screen.findByRole("navigation", {
      name: "Breadcrumbs",
    });
    expect(listNav).toHaveTextContent(en["common.navWebhooks"]);
    expect(listNav.querySelectorAll("a")).toHaveLength(0);
    unmount();

    renderAt("/webhooks/new");
    const newNav = await screen.findByRole("navigation", {
      name: "Breadcrumbs",
    });
    const link = within(newNav).getByRole("link", {
      name: en["common.navWebhooks"],
    });
    expect(link).toHaveAttribute("href", "/webhooks");
    expect(link).not.toHaveAttribute("aria-current");
    expect(newNav).toHaveTextContent(en["webhooks.newTitle"]);
  });
});
