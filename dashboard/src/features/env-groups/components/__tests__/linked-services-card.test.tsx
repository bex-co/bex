import { describe, expect, it, vi } from "vitest";
import { useState } from "react";
import {
  act,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { LinkedServicesCard } from "@/features/env-groups/components/linked-services-card";
import { EnvGroupDetailContentSkeleton } from "@/features/env-groups/components/env-group-detail-skeleton";
import type { EnvGroupView } from "@/features/env-groups/types";
import type { ServiceView } from "@/features/services/types";
import { useAdminOnlyActions } from "@/features/capabilities/hooks/use-admin-only-actions";
import { ADMIN_ONLY_REASON, adminOnlyAs } from "@/test/mocks/admin-only";
import { press } from "@/test/press";
import userEvent from "@testing-library/user-event";

function service(
  id: string,
  name: string,
  overrides: Partial<ServiceView> = {},
): ServiceView {
  return { id, name, ...overrides } as unknown as ServiceView;
}

type CardProps = {
  group: EnvGroupView;
  services: ServiceView[];
  serviceEnvironmentById: ReadonlyMap<string, string>;
  scopeReady?: boolean;
  servicesLoading?: boolean;
  error?: Error;
};

function renderCard(initial: CardProps) {
  let setProps: (update: (prev: CardProps) => CardProps) => void = () => {};
  function Harness() {
    const [props, set] = useState(initial);
    setProps = set;
    return (
      <LinkedServicesCard
        group={props.group}
        services={props.services}
        linkGroup={linkGroup}
        unlinkGroup={unlinkGroup}
        // The page's busy covers its reads as well as a link in flight.
        busy={!(props.scopeReady ?? true) || (props.servicesLoading ?? false)}
        error={props.error}
        serviceEnvironmentById={props.serviceEnvironmentById}
        scopeReady={props.scopeReady ?? true}
        servicesLoading={props.servicesLoading ?? false}
      />
    );
  }
  const root = createRootRoute();
  const route = createRoute({
    getParentRoute: () => root,
    path: "/",
    component: Harness,
  });
  const router = createRouter({
    routeTree: root.addChildren([route]),
    history: createMemoryHistory({ initialEntries: ["/"] }),
    context: { client: {} as never, session: null },
  });
  return {
    ...render(<RouterProvider router={router} />),
    update: (patch: Partial<CardProps>) =>
      act(() => setProps((prev) => ({ ...prev, ...patch }))),
  };
}

const linkGroup = vi.fn(async () => true);
const unlinkGroup = vi.fn(async () => true);

const WORKSPACE_GROUP: EnvGroupView = {
  id: "eg-1",
  name: "shared",
  ownerId: "tea-1",
  environmentId: null,
  createdAt: null,
  updatedAt: null,
  revision: "1",
  availability: null,
  serviceLinks: ["web"],
  envVarKeys: [],
  secretFileNames: [],
};

describe("LinkedServicesCard — w6/m48 workspace-scope compatibility", () => {
  it("shows no out-of-scope warning for a workspace-scoped group linked to a workspace-scoped service", async () => {
    renderCard({
      group: WORKSPACE_GROUP,
      services: [service("web", "web")],
      serviceEnvironmentById: new Map(), // "web" absent => environment-less
    });

    await screen.findByRole("link", { name: "web" }); // linked-service row rendered
    expect(screen.queryByText(/Linked outside/i)).not.toBeInTheDocument();
  });

  it("lists another unlinked, environment-less service as available to link", async () => {
    renderCard({
      group: WORKSPACE_GROUP,
      services: [service("web", "web"), service("api", "api")],
      serviceEnvironmentById: new Map(),
    });

    const selector = await screen.findByRole("combobox", {
      name: "Select a service",
    });
    fireEvent.keyDown(selector, { key: "ArrowDown" });
    fireEvent.click(await screen.findByRole("option", { name: "api" }));
    expect(
      screen.getByRole("combobox", { name: "Select a service" }),
    ).toHaveTextContent("api");
    expect(
      screen.getByRole("button", { name: /link service/i }),
    ).toBeInTheDocument();
  });

  it("still flags a genuinely cross-scope link and excludes it from available", async () => {
    renderCard({
      // Environment-scoped: a workspace group links to any service (w8/179).
      group: { ...WORKSPACE_GROUP, environmentId: "env-staging" },
      services: [service("web", "web"), service("api", "api")],
      serviceEnvironmentById: new Map([
        ["web", "env-prod"], // linked "web" is actually in env-prod: genuine mismatch
        ["api", "env-prod"], // candidate "api" is also in env-prod: incompatible
      ]),
    });

    expect(await screen.findByText(/Linked outside/i)).toBeInTheDocument();
    // "api" is in another environment than the group, so no compatible
    // candidate exists — the Link Service control stays hidden.
    expect(screen.queryByText("Select a service")).not.toBeInTheDocument();
  });
});

// w4/150: each row's Unlink (which redeploys that service) names the service.
describe("LinkedServicesCard — row control names (w4/150)", () => {
  it("shows the id, once, of a service whose name shows nothing (w6/465)", async () => {
    renderCard({
      group: { ...WORKSPACE_GROUP, serviceLinks: ["srv-web"] },
      services: [service("srv-web", " ")],
      serviceEnvironmentById: new Map(),
    });

    await screen.findByRole("link", { name: "srv-web" });
    expect(screen.getAllByText("srv-web")).toHaveLength(1);
    expect(
      screen.getByRole("button", { name: "Unlink srv-web" }),
    ).toBeInTheDocument();
  });

  it("names each Unlink control after its service", async () => {
    renderCard({
      group: { ...WORKSPACE_GROUP, serviceLinks: ["srv-web", "srv-api"] },
      services: [service("srv-web", "storefront"), service("srv-api", "api")],
      serviceEnvironmentById: new Map(),
    });

    expect(
      await screen.findByRole("button", { name: "Unlink storefront" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Unlink api" }),
    ).toBeInTheDocument();
  });
});

// w4/257: on a fresh load the scope index is empty until its
// query resolves, and every linked row of an Environment-scoped group read as
// "Legacy link outside this group's Environment" for several seconds.
describe("LinkedServicesCard — scope index still loading (w4/257)", () => {
  const ENV_GROUP: EnvGroupView = {
    ...WORKSPACE_GROUP,
    environmentId: "env-prod",
    serviceLinks: ["srv-web"],
  };

  it("makes no incompatibility claim until the index resolves, then none for a match", async () => {
    const { update } = renderCard({
      group: ENV_GROUP,
      services: [],
      serviceEnvironmentById: new Map(),
      scopeReady: false,
    });

    await screen.findByRole("link", { name: "srv-web" });
    expect(screen.queryByText(/Linked outside/i)).not.toBeInTheDocument();
    expect(screen.getByTestId("linked-row-pending")).toBeInTheDocument();

    update({
      services: [service("srv-web", "storefront")],
      serviceEnvironmentById: new Map([["srv-web", "env-prod"]]),
      scopeReady: true,
    });

    expect(
      await screen.findByRole("link", { name: "storefront" }),
    ).toBeInTheDocument();
    expect(screen.getByText("srv-web")).toBeInTheDocument();
    expect(screen.queryByText(/Linked outside/i)).not.toBeInTheDocument();
    expect(screen.queryByTestId("linked-row-pending")).not.toBeInTheDocument();
  });

  it("warns once a genuine mismatch settles, and Unlink still works", async () => {
    const { update } = renderCard({
      group: ENV_GROUP,
      services: [service("srv-web", "storefront")],
      serviceEnvironmentById: new Map(),
      scopeReady: false,
    });
    await screen.findByRole("link", { name: "storefront" });
    expect(screen.queryByText(/Linked outside/i)).not.toBeInTheDocument();

    update({
      serviceEnvironmentById: new Map([["srv-web", "env-staging"]]),
      scopeReady: true,
    });

    expect(await screen.findByText(/Linked outside/i)).toBeInTheDocument();
    unlinkGroup.mockClear();
    fireEvent.click(screen.getByRole("button", { name: "Unlink storefront" }));
    expect(unlinkGroup).toHaveBeenCalledWith("eg-1", "srv-web");
  });

  it("leaves a failed index read to the error alert, with no warning or placeholder", async () => {
    renderCard({
      group: ENV_GROUP,
      services: [],
      serviceEnvironmentById: new Map(),
      scopeReady: false,
      error: new Error("environment index failed"),
    });

    expect(await screen.findByRole("alert")).toBeInTheDocument();
    expect(screen.queryByText(/Linked outside/i)).not.toBeInTheDocument();
    expect(screen.queryByTestId("linked-row-pending")).not.toBeInTheDocument();
  });
});

// w4/m594: a link or an unlink changes the service's environment variables,
// which a protected environment keeps to Admins.
describe("LinkedServicesCard — a protected group's links", () => {
  it("disables Link and Unlink for a Developer with Render's reason, and sends nothing", async () => {
    adminOnlyAs("developer");
    const user = userEvent.setup();
    unlinkGroup.mockClear();
    renderCard({
      group: { ...WORKSPACE_GROUP, environmentId: "env-prod" },
      services: [service("web", "web"), service("api", "api")],
      serviceEnvironmentById: new Map([
        ["web", "env-prod"],
        ["api", "env-prod"],
      ]),
    });
    // The router renders the card after a tick: ask once it is drawn.
    const unlink = await screen.findByRole("button", { name: /unlink web/i });
    expect(useAdminOnlyActions).toHaveBeenCalledWith("envGroup", "eg-1");
    expect(unlink).toBeDisabled();
    await user.hover(unlink.parentElement!);
    expect(await screen.findByRole("tooltip")).toHaveTextContent(
      ADMIN_ONLY_REASON,
    );
    await user.click(unlink);
    expect(unlinkGroup).not.toHaveBeenCalled();
    expect(
      screen.getByRole("combobox", { name: "Select a service" }),
    ).toBeDisabled();
    expect(
      screen.getByRole("button", { name: /link service/i }),
    ).toBeDisabled();
    adminOnlyAs("admin");
  });
});

// w1/214: a linked group's Linked Services card kept neither the frame's
// height nor its own while the group's services loaded. The card's loading
// state keeps the picker's row and each row's id line, and the group's frame
// draws its rows as the card does.
describe("LinkedServicesCard — loading rows (w1/214)", () => {
  const LINKED: EnvGroupView = {
    ...WORKSPACE_GROUP,
    serviceLinks: ["srv-web"],
  };

  it("keeps the picker's row and each row's id line until the services are read", async () => {
    const { update } = renderCard({
      group: LINKED,
      services: [],
      serviceEnvironmentById: new Map(),
      servicesLoading: true,
    });

    await screen.findByRole("link", { name: "srv-web" });
    expect(
      screen.getByRole("combobox", { name: "Select a service" }),
    ).toBeDisabled();
    const link = screen.getByRole("button", { name: /link service/i });
    expect(link).toBeDisabled();
    // No spinner while it waits for the reads: it would widen the button and
    // wrap the row where the finished card keeps it on one line.
    expect(link.querySelector(".animate-spin")).toBeNull();
    expect(screen.getByTestId("linked-row-pending")).toBeInTheDocument();

    update({
      services: [service("srv-web", "storefront"), service("srv-api", "api")],
      servicesLoading: false,
    });

    expect(
      await screen.findByRole("link", { name: "storefront" }),
    ).toBeInTheDocument();
    expect(screen.getByText("srv-web")).toBeInTheDocument();
    expect(screen.queryByTestId("linked-row-pending")).not.toBeInTheDocument();
    expect(
      screen.getByRole("combobox", { name: "Select a service" }),
    ).toBeEnabled();
  });

  it("lets a failed services read speak for itself, with no picker or placeholder", async () => {
    renderCard({
      group: LINKED,
      services: [],
      serviceEnvironmentById: new Map(),
      servicesLoading: true,
      error: new Error("services failed"),
    });

    expect(await screen.findByRole("alert")).toBeInTheDocument();
    expect(screen.queryByRole("combobox")).not.toBeInTheDocument();
    expect(screen.queryByTestId("linked-row-pending")).not.toBeInTheDocument();
  });

  it("is the row the group's frame draws", async () => {
    const card = renderCard({
      group: LINKED,
      services: [],
      serviceEnvironmentById: new Map(),
      servicesLoading: true,
    });
    await screen.findByRole("link", { name: "srv-web" });
    const cardRow = card.container.querySelector("li")!;
    const cardUnlink = within(cardRow).getByRole("button", {
      name: "Unlink srv-web",
    });

    const frame = render(<EnvGroupDetailContentSkeleton />);
    const frameRows = frame.container.querySelectorAll(
      '[data-skeleton-region="linked-services"] li',
    );
    expect(frameRows).toHaveLength(1);
    const frameRow = frameRows[0] as HTMLElement;

    // The list's border and dividers, the row's padding and alignment, and
    // its text column.
    expect(frameRow.parentElement!.className).toBe(
      cardRow.parentElement!.className,
    );
    expect(frameRow.className).toBe(cardRow.className);
    expect(frameRow.firstElementChild!.className).toBe(
      cardRow.firstElementChild!.className,
    );
    // The name's line, then the id's 16 px line the card holds while loading.
    const [nameLine, idLine] = [...frameRow.firstElementChild!.children];
    expect(nameLine).toHaveClass("h-6");
    expect(idLine.outerHTML).toBe(
      within(cardRow).getByTestId("linked-row-pending").outerHTML,
    );
    // Unlink's box: the ready button's own variant, size, icon and label.
    const frameUnlink = frameRow.querySelector<HTMLElement>("span.invisible")!;
    expect(
      [...frameUnlink.classList].filter((name) => name !== "invisible").sort(),
    ).toEqual([...cardUnlink.classList].sort());
    expect(frameUnlink.textContent).toBe(cardUnlink.textContent);
    expect(frameUnlink.querySelector("svg")!.getAttribute("class")).toBe(
      cardUnlink.querySelector("svg")!.getAttribute("class"),
    );
  });
});

// w35/m1086: Linked Services rows display each service's type icon, runtime,
// repository and branch (or configured image path for image-backed services).
describe("LinkedServicesCard — service metadata rows (w35/m1086)", () => {
  it("shows type icon, runtime badge, repository link and branch for repo-backed services", async () => {
    renderCard({
      group: { ...WORKSPACE_GROUP, serviceLinks: ["srv-web", "srv-docs"] },
      services: [
        service("srv-web", "storefront", {
          type: "web_service",
          runtime: "node",
          repo: "https://github.com/acme/storefront.git",
          branch: "main",
        }),
        service("srv-docs", "docs-site", {
          type: "static_site",
          runtime: null,
          repo: "https://github.com/acme/docs",
          branch: "prod",
        }),
      ],
      serviceEnvironmentById: new Map(),
    });

    const webLink = await screen.findByRole("link", { name: "storefront" });
    const webRow = webLink.closest("li")!;
    expect(webLink).toHaveAttribute("href", "/services/srv-web");
    expect(
      within(webRow).getByRole("img", { name: "Web Service" }),
    ).toBeInTheDocument();
    expect(within(webRow).getByText("Node")).toBeInTheDocument();
    const repoLink = within(webRow).getByRole("link", {
      name: /github\.com · acme \/ storefront/,
    });
    expect(repoLink).toHaveAttribute(
      "href",
      "https://github.com/acme/storefront/tree/main",
    );
    expect(repoLink).toHaveTextContent("main");

    const docsLink = screen.getByRole("link", { name: "docs-site" });
    const docsRow = docsLink.closest("li")!;
    expect(docsLink).toHaveAttribute("href", "/static/srv-docs");
    expect(
      within(docsRow).getByRole("img", { name: "Static Site" }),
    ).toBeInTheDocument();
    expect(within(docsRow).getByText("Static")).toBeInTheDocument();
    expect(
      within(docsRow).getByRole("link", { name: /github\.com · acme \/ docs/ }),
    ).toHaveAttribute("href", "https://github.com/acme/docs/tree/prod");
  });

  it("shows type icon, runtime badge and image path for an image-backed service", async () => {
    renderCard({
      group: { ...WORKSPACE_GROUP, serviceLinks: ["crn-nightly"] },
      services: [
        service("crn-nightly", "nightly-sync", {
          type: "cron_job",
          runtime: "image",
          repo: null,
          branch: null,
          imagePath: "ghcr.io/acme/nightly:1.2",
        }),
      ],
      serviceEnvironmentById: new Map(),
    });

    const cronLink = await screen.findByRole("link", { name: "nightly-sync" });
    const cronRow = cronLink.closest("li")!;
    expect(
      within(cronRow).getByRole("img", { name: "Cron Job" }),
    ).toBeInTheDocument();
    expect(within(cronRow).getByText("Image")).toBeInTheDocument();
    expect(
      within(cronRow).getByText("ghcr.io/acme/nightly:1.2"),
    ).toBeInTheDocument();
    // Only the service name itself is a link; image path is not a repo link.
    expect(within(cronRow).getAllByRole("link")).toHaveLength(1);
  });

  it("renders a non-URL repository label as plain text with its branch", async () => {
    renderCard({
      group: { ...WORKSPACE_GROUP, serviceLinks: ["srv-custom"] },
      services: [
        service("srv-custom", "internal-worker", {
          type: "background_worker",
          runtime: "go",
          repo: "local/repo",
          branch: "release",
        }),
      ],
      serviceEnvironmentById: new Map(),
    });

    const workerLink = await screen.findByRole("link", {
      name: "internal-worker",
    });
    const row = workerLink.closest("li")!;
    expect(
      within(row).getByRole("img", { name: "Background Worker" }),
    ).toBeInTheDocument();
    expect(within(row).getByText("Go")).toBeInTheDocument();
    expect(within(row).getByText("local/repo")).toBeInTheDocument();
    expect(within(row).getByText("release")).toBeInTheDocument();
    expect(within(row).getAllByRole("link")).toHaveLength(1);
  });
});

// A linked or unlinked service leaves the list its button was on, and the next
// Tab starts from the control that follows, not from the top of the page.
describe("LinkedServicesCard — where the keyboard goes (w3-routine/327)", () => {
  const SERVICES = ["api", "db", "web"].map((id) => service(id, id));

  function renderLinks(serviceLinks: string[]) {
    const { update } = renderCard({
      group: { ...WORKSPACE_GROUP, serviceLinks },
      services: SERVICES,
      serviceEnvironmentById: new Map(),
    });
    return (links: string[]) =>
      update({ group: { ...WORKSPACE_GROUP, serviceLinks: links } });
  }

  it.each([
    ["a middle row", ["api", "db", "web"], "db", "Unlink web"],
    ["the last row", ["api", "web"], "web", "Unlink api"],
  ])(
    "Unlink on %s goes to the row now in its place, or to the last",
    async (_name, links, unlinked, next) => {
      const show = renderLinks(links);
      unlinkGroup.mockImplementationOnce(async () => {
        show(links.filter((id) => id !== unlinked));
        return true;
      });
      await press(
        userEvent.setup(),
        await screen.findByRole("button", { name: `Unlink ${unlinked}` }),
      );
      expect(screen.getByRole("button", { name: next })).toHaveFocus();
    },
  );

  it("Unlink on the only row goes to the service list", async () => {
    const show = renderLinks(["web"]);
    unlinkGroup.mockImplementationOnce(async () => {
      show([]);
      return true;
    });
    await press(
      userEvent.setup(),
      await screen.findByRole("button", { name: "Unlink web" }),
    );
    expect(screen.getByRole("combobox")).toHaveFocus();
  });

  it("Link Service goes back to the service list, or to the row it added when none is left to link", async () => {
    const user = userEvent.setup();
    const show = renderLinks(["web"]);
    async function link(id: string, links: string[]) {
      const picker = await screen.findByRole("combobox");
      fireEvent.keyDown(picker, { key: "ArrowDown" });
      fireEvent.click(await screen.findByRole("option", { name: id }));
      // The closing list gives the focus back to its picker first.
      await waitFor(() => expect(picker).toHaveFocus());
      linkGroup.mockImplementationOnce(async () => {
        show(links);
        return true;
      });
      await press(user, screen.getByRole("button", { name: "Link Service" }));
    }

    await link("db", ["web", "db"]);
    expect(screen.getByRole("combobox")).toHaveFocus();
    await link("api", ["web", "db", "api"]);
    expect(screen.queryByRole("combobox")).toBeNull();
    expect(screen.getByRole("button", { name: "Unlink api" })).toHaveFocus();
  });
});
