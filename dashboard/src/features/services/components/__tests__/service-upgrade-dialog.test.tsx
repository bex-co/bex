import { describe, expect, it } from "vitest";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { ServiceUpgradeDialog } from "@/features/services/components/service-upgrade-dialog";
import type { UpgradeFeature } from "@/features/services/lib/free-upgrade";

/** The dialog on a Free service's tab, with the pages it leaves for. */
function renderOnTab(feature: UpgradeFeature) {
  const rootRoute = createRootRoute();
  const tab = createRoute({
    getParentRoute: () => rootRoute,
    path: `/services/$serviceId/${feature}`,
    component: () => (
      <ServiceUpgradeDialog serviceId="srv-free" feature={feature} />
    ),
  });
  const page = (path: string) =>
    createRoute({
      getParentRoute: () => rootRoute,
      path: `/services/$serviceId/${path}`,
      component: () => <p>{path} page</p>,
    });
  const router = createRouter({
    routeTree: rootRoute.addChildren([tab, page("events"), page("compute")]),
    history: createMemoryHistory({
      initialEntries: [`/services/srv-free/${feature}`],
    }),
    context: { client: {} as never, session: null },
  });
  render(<RouterProvider router={router} />);
  return router;
}

// w1/m693: Render's upgrade dialog (its `index` chunk's Upsell Upgrade Modal).
describe("ServiceUpgradeDialog", () => {
  it.each([
    [
      "shell",
      "Enable Shell Access",
      "Shell is not supported for free compute plans.",
    ],
    [
      "disk",
      "Enable Disk Access",
      "Disks are not supported for free compute plans.",
    ],
    [
      "jobs",
      "Enable One-Off Jobs",
      "One-off jobs are not supported for free compute plans.",
    ],
  ] as const)(
    "names what the %s tab needs, and what Starter also includes",
    async (feature, title, unsupported) => {
      renderOnTab(feature);
      const dialog = await screen.findByRole("dialog", { name: title });
      expect(dialog).toHaveAccessibleDescription(
        "Upgrade your instance and get more out of bex.",
      );
      expect(dialog).toHaveTextContent(
        `${unsupported} Upgrading to the Starter compute plan also includes:`,
      );
      expect(within(dialog).getByText("Starter")).toHaveClass("font-semibold");
      // Render's whole list, One-off jobs among them (w6/m999).
      expect(
        within(dialog)
          .getAllByRole("listitem")
          .map((item) => item.textContent),
      ).toEqual([
        "Zero downtime",
        "Web shell and SSH access",
        "Persistent Disks",
        "One-off jobs",
        "Scaling",
      ]);
    },
  );

  it("sends Review upgrade options to the service's Compute page", async () => {
    const user = userEvent.setup();
    const router = renderOnTab("disk");
    const review = await screen.findByRole("link", {
      name: "Review upgrade options",
    });
    expect(review).toHaveAttribute("href", "/services/srv-free/compute");

    await user.click(review);
    expect(await screen.findByText("compute page")).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/services/srv-free/compute");
  });

  it.each([
    [
      "Cancel",
      async (user: ReturnType<typeof userEvent.setup>) =>
        user.click(screen.getByRole("button", { name: "Cancel" })),
    ],
    [
      "the close button",
      async (user: ReturnType<typeof userEvent.setup>) =>
        user.click(screen.getByRole("button", { name: "Close" })),
    ],
    [
      "Escape",
      async (user: ReturnType<typeof userEvent.setup>) =>
        user.keyboard("{Escape}"),
    ],
  ])("leaves for the service's Events on %s", async (_, close) => {
    const user = userEvent.setup();
    const router = renderOnTab("shell");
    await screen.findByRole("dialog", { name: "Enable Shell Access" });

    await close(user);
    expect(await screen.findByText("events page")).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/services/srv-free/events");
    expect(screen.queryByRole("dialog")).toBeNull();
  });
});
