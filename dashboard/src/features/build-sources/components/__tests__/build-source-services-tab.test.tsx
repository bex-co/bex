import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { mockCapabilities } from "@/test/mocks/capabilities";
import { mockWorkspaceContext } from "@/test/mocks/workspace";
import { MAX_BUILD_SOURCE_LINKED_SERVICES } from "@/features/build-sources/lib/linkable-services";
import type { BuildSourceView } from "@/features/build-sources/types";
import { BuildSourceDetailContext } from "../build-source-detail-context";
import { BuildSourceServicesTab } from "../build-source-services-tab";

const capabilitiesState = vi.hoisted(() => ({
  canCreate: true,
  canManage: true,
}));

const linkMock = vi.hoisted(() =>
  vi.fn(
    async (
      serviceId: string,
      _buildSourceId: string,
      _startCommand?: string,
      deploy?: boolean,
    ): Promise<{ ok: true; deployId: string | null } | { ok: false; error: string }> => ({
      ok: true,
      deployId: deploy ? `dep-${serviceId}` : null,
    }),
  ),
);
const refetchQueriesMock = vi.hoisted(() => vi.fn(async () => []));
const toastSuccess = vi.hoisted(() => vi.fn());
const toastWarning = vi.hoisted(() => vi.fn());
const toastError = vi.hoisted(() => vi.fn());

const linkableDataState = vi.hoisted(() => ({
  loading: false,
  error: undefined as Error | undefined,
  data: undefined as Record<string, unknown> | undefined,
  refetch: vi.fn(async () => ({})),
}));

vi.mock("sonner", () => ({
  toast: { success: toastSuccess, warning: toastWarning, error: toastError },
}));

vi.mock("@apollo/client/react", () => ({
  useApolloClient: () => ({
    refetchQueries: refetchQueriesMock,
  }),
  useQuery: () => ({
    data: linkableDataState.data,
    loading: linkableDataState.loading,
    error: linkableDataState.error,
    refetch: linkableDataState.refetch,
  }),
}));

vi.mock("@/features/workspaces/context/hooks", () =>
  mockWorkspaceContext("tea-1"),
);

vi.mock("@/features/capabilities/hooks/use-capabilities", () => ({
  useCapabilities: () =>
    mockCapabilities({
      canCreate: capabilitiesState.canCreate,
      canManage: capabilitiesState.canManage,
    }),
}));

vi.mock("@/features/services/hooks/use-services", () => ({
  useServices: () => ({
    services: [
      {
        id: "srv-linked",
        name: "api-web",
        type: "web_service",
        region: "frankfurt",
        autoDeploy: true,
        suspended: false,
      },
    ],
  }),
}));

vi.mock("@/features/services/hooks/use-link-build-source", () => ({
  useLinkBuildSource: () => ({
    linkBuildSource: linkMock,
    busy: false,
    lastError: null,
  }),
}));

const BASE_SOURCE: BuildSourceView = {
  id: "bds-git-1",
  name: "shared-api",
  ownerId: "tea-1",
  projectId: "prj-1",
  kind: "git",
  git: {
    repoUrl: "https://github.com/acme/shared-api",
    branch: "main",
    runtime: "node",
    region: "frankfurt",
    buildCommand: "npm ci && npm run build",
    rootDir: null,
    dockerfilePath: null,
    dockerContext: null,
    registryCredentialId: null,
    buildFilter: null,
  },
  image: null,
  serviceLinks: [{ id: "srv-linked", name: "api-web" }],
  latestBuild: null,
  createdAt: "2026-12-01T00:00:00Z",
  updatedAt: "2026-12-01T00:00:00Z",
  cursor: "bds-git-1",
};

const DEFAULT_LINKABLE_DATA = {
  projects: [
    { id: "prj-1", name: "Core" },
    { id: "prj-2", name: "Other" },
  ],
  workspaceEnvironments: [
    {
      id: "env-prod",
      projectId: "prj-1",
      name: "production",
      protectedStatus: "protected",
      serviceIds: ["srv-prod-web"],
    },
    {
      id: "env-stage",
      projectId: "prj-1",
      name: "staging",
      protectedStatus: "unprotected",
      serviceIds: [
        "srv-linked",
        "srv-cron-off",
        "srv-worker-susp",
        "srv-oregon",
        "srv-static",
      ],
    },
  ],
  services: [
    {
      id: "srv-linked",
      name: "api-web",
      displayName: null,
      type: "web_service",
      region: "frankfurt",
      runtime: "node",
      builder: null,
      startCommand: "node api.js",
      command: null,
      autoDeploy: true,
      autoDeployTrigger: "commit",
      suspended: "not_suspended",
      suspenders: [],
      buildSourceId: "bds-git-1",
      projectId: "prj-1",
      environmentId: "env-stage",
    },
    {
      id: "srv-prod-web",
      name: "prod-api",
      displayName: null,
      type: "web_service",
      region: "frankfurt",
      runtime: "node",
      builder: null,
      startCommand: "node prod.js",
      command: null,
      autoDeploy: true,
      autoDeployTrigger: "commit",
      suspended: "not_suspended",
      suspenders: [],
      buildSourceId: null,
      projectId: "prj-1",
      environmentId: "env-prod",
    },
    {
      id: "srv-cron-off",
      name: "nightly-cron",
      displayName: null,
      type: "cron_job",
      region: "frankfurt",
      runtime: "node",
      builder: null,
      startCommand: null,
      command: "node cron.js",
      autoDeploy: false,
      autoDeployTrigger: "off",
      suspended: "not_suspended",
      suspenders: [],
      buildSourceId: null,
      projectId: "prj-1",
      environmentId: "env-stage",
    },
    {
      id: "srv-worker-susp",
      name: "paused-worker",
      displayName: null,
      type: "background_worker",
      region: "frankfurt",
      runtime: "node",
      builder: null,
      startCommand: "node worker.js",
      command: null,
      autoDeploy: true,
      autoDeployTrigger: "commit",
      suspended: "suspended",
      suspenders: ["user"],
      buildSourceId: null,
      projectId: "prj-1",
      environmentId: "env-stage",
    },
    {
      id: "srv-oregon",
      name: "oregon-svc",
      displayName: null,
      type: "web_service",
      region: "oregon",
      runtime: "node",
      builder: null,
      startCommand: "node oregon.js",
      command: null,
      autoDeploy: true,
      autoDeployTrigger: "commit",
      suspended: "not_suspended",
      suspenders: [],
      buildSourceId: null,
      projectId: "prj-1",
      environmentId: "env-stage",
    },
    {
      id: "srv-static",
      name: "docs-site",
      displayName: null,
      type: "static_site",
      region: "frankfurt",
      runtime: null,
      builder: null,
      startCommand: null,
      command: null,
      autoDeploy: true,
      autoDeployTrigger: "commit",
      suspended: "not_suspended",
      suspenders: [],
      buildSourceId: null,
      projectId: "prj-1",
      environmentId: "env-stage",
    },
  ],
};

function renderServicesTab(source: BuildSourceView = BASE_SOURCE) {
  const refetch = vi.fn(async () => source);
  const rootRoute = createRootRoute();
  const routes = [
    createRoute({
      getParentRoute: () => rootRoute,
      path: "/",
      component: () => (
        <BuildSourceDetailContext.Provider
          value={{
            buildSource: source,
            refetch,
            openTriggerBuild: vi.fn(),
          }}
        >
          <BuildSourceServicesTab />
        </BuildSourceDetailContext.Provider>
      ),
    }),
    createRoute({
      getParentRoute: () => rootRoute,
      path: "/services/$serviceId",
      component: () => null,
    }),
    createRoute({
      getParentRoute: () => rootRoute,
      path: "/services/$serviceId/settings",
      component: () => null,
    }),
  ];
  const router = createRouter({
    routeTree: rootRoute.addChildren(routes),
    history: createMemoryHistory({ initialEntries: ["/"] }),
    context: { client: {} as never, session: null },
  });
  return { refetch, ...render(<RouterProvider router={router} />) };
}

beforeEach(() => {
  vi.clearAllMocks();
  capabilitiesState.canCreate = true;
  capabilitiesState.canManage = true;
  linkableDataState.loading = false;
  linkableDataState.error = undefined;
  linkableDataState.data = DEFAULT_LINKABLE_DATA;
  linkMock.mockImplementation(async (serviceId, _bds, _start, deploy) => ({
    ok: true,
    deployId: deploy ? `dep-${serviceId}` : null,
  }));
});

describe("BuildSourceServicesTab & LinkServicesModal (w36/m838)", () => {
  it("disables Link services button with Render's tooltip at 150 linked services", async () => {
    const user = userEvent.setup();
    const atCapSource: BuildSourceView = {
      ...BASE_SOURCE,
      serviceLinks: Array.from(
        { length: MAX_BUILD_SOURCE_LINKED_SERVICES },
        (_, i) => ({ id: `srv-${i}`, name: `svc-${i}` }),
      ),
    };
    renderServicesTab(atCapSource);

    const button = await screen.findByRole("button", { name: "Link services" });
    expect(button).toBeDisabled();

    // Hovering the PermissionTooltip wrapper surfaces Render's 150-cap copy.
    await user.hover(button.parentElement!);
    expect(
      (
        await screen.findAllByText(
          "A Build Source can have at most 150 linked services.",
        )
      ).length,
    ).toBeGreaterThan(0);
  });

  it("shows eligible rows + ineligible summary unsearched, and disabled ineligible rows with reasons when searching", async () => {
    const user = userEvent.setup();
    renderServicesTab();

    await user.click(
      await screen.findByRole("button", { name: "Link services" }),
    );
    const dialog = await screen.findByRole("dialog");

    // Unsearched: eligible services visible, ineligible rows hidden.
    expect(within(dialog).getByText("prod-api")).toBeInTheDocument();
    expect(within(dialog).getByText("nightly-cron")).toBeInTheDocument();
    expect(within(dialog).getByText("paused-worker")).toBeInTheDocument();
    expect(within(dialog).queryByText("oregon-svc")).toBeNull();
    expect(within(dialog).queryByText("docs-site")).toBeNull();

    // Unsearched summary sentence lists ineligible reasons with counts.
    const summary = within(dialog).getByTestId("ineligible-summary");
    expect(summary).toHaveTextContent("Not seeing a service?");
    expect(summary).toHaveTextContent(
      "Already linked to this Build Source (1)",
    );
    expect(summary).toHaveTextContent("In a different region (1)");
    expect(summary).toHaveTextContent(
      "Static sites can't link to a Build Source (1)",
    );

    // Search reveals disabled ineligible row with its per-row reason.
    const searchInput = within(dialog).getByPlaceholderText("Search services…");
    await user.type(searchInput, "oregon");
    expect(within(dialog).getByText("oregon-svc")).toBeInTheDocument();
    expect(
      within(dialog).getByTestId("ineligible-reason-srv-oregon"),
    ).toHaveTextContent("In a different region");
    expect(
      within(dialog).getByRole("checkbox", { name: "Select oregon-svc" }),
    ).toBeDisabled();
  });

  it("enforces remaining 150-service capacity budget on multi-select checkboxes", async () => {
    const user = userEvent.setup();
    const nearCapSource: BuildSourceView = {
      ...BASE_SOURCE,
      serviceLinks: Array.from(
        { length: MAX_BUILD_SOURCE_LINKED_SERVICES - 1 },
        (_, i) => ({ id: `srv-existing-${i}`, name: `existing-${i}` }),
      ),
    };
    renderServicesTab(nearCapSource);

    await user.click(
      await screen.findByRole("button", { name: "Link services" }),
    );
    const dialog = await screen.findByRole("dialog");

    const prodCheckbox = within(dialog).getByRole("checkbox", {
      name: "Select prod-api",
    });
    const cronCheckbox = within(dialog).getByRole("checkbox", {
      name: "Select nightly-cron",
    });
    expect(cronCheckbox).toBeEnabled();

    // Selecting 1 service consumes the sole remaining slot; other checkboxes disable.
    await user.click(prodCheckbox);
    const disabledCronCheckbox = within(dialog).getByRole("checkbox", {
      name: "Select nightly-cron",
    });
    expect(disabledCronCheckbox).toBeDisabled();
    await user.hover(disabledCronCheckbox.parentElement!);
    expect(
      (
        await screen.findAllByText(
          "A Build Source can have at most 150 linked services.",
        )
      ).length,
    ).toBeGreaterThan(0);
  });

  it("shows Protected Environment warning, footer deploy count, and submits batch with deploy flags & Git lead order", async () => {
    const user = userEvent.setup();
    const { refetch } = renderServicesTab();

    await user.click(
      await screen.findByRole("button", { name: "Link services" }),
    );
    const dialog = await screen.findByRole("dialog");

    // Select auto-deploy-off cron first -> 0 services deploying, no protected banner.
    await user.click(
      within(dialog).getByRole("checkbox", { name: "Select nightly-cron" }),
    );
    expect(
      within(dialog).queryByTestId("protected-env-warning"),
    ).toBeNull();
    expect(
      within(dialog).getByTestId("link-footer-deploy-status"),
    ).toHaveTextContent("No services will deploy right away");

    // Select suspended auto-deploy-on worker -> still 0 deploying.
    await user.click(
      within(dialog).getByRole("checkbox", { name: "Select paused-worker" }),
    );
    expect(
      within(dialog).getByTestId("link-footer-deploy-status"),
    ).toHaveTextContent("No services will deploy right away");

    // Select Protected Environment service (auto-deploy on, active) -> warning + 1 deploying.
    await user.click(
      within(dialog).getByRole("checkbox", { name: "Select prod-api" }),
    );
    expect(
      within(dialog).getByTestId("protected-env-warning"),
    ).toHaveTextContent(
      "Build Sources sit outside Protected Environment controls. Anyone with access to this source can influence what deploys in Core / production.",
    );
    expect(
      within(dialog).getByTestId("link-footer-deploy-status"),
    ).toHaveTextContent("1 service will deploy right away");

    await user.click(
      within(dialog).getByRole("button", { name: "Link 3 services" }),
    );

    await waitFor(() => expect(linkMock).toHaveBeenCalledTimes(3));
    // Git Build Source must link the auto-deploying service first.
    expect(linkMock.mock.calls[0]).toEqual([
      "srv-prod-web",
      "bds-git-1",
      "node prod.js",
      true,
    ]);
    expect(linkMock).toHaveBeenCalledWith(
      "srv-cron-off",
      "bds-git-1",
      "node cron.js",
      false,
    );
    expect(linkMock).toHaveBeenCalledWith(
      "srv-worker-susp",
      "bds-git-1",
      "node worker.js",
      false,
    );

    expect(refetch).toHaveBeenCalled();
    expect(refetchQueriesMock).toHaveBeenCalled();
    expect(toastSuccess).toHaveBeenCalledWith("Linked 3 services", {
      description: "1 deploying · 1 with auto-deploy off · 1 suspended",
    });
  });

  it("surfaces per-service partial failures inline and keeps only failed services selected for retry", async () => {
    const user = userEvent.setup();
    linkMock.mockImplementation(async (serviceId, _bds, _start, deploy) => {
      if (serviceId === "srv-cron-off") {
        return { ok: false, error: "cron link refused" };
      }
      return { ok: true, deployId: deploy ? `dep-${serviceId}` : null };
    });

    renderServicesTab();
    await user.click(
      await screen.findByRole("button", { name: "Link services" }),
    );
    const dialog = await screen.findByRole("dialog");

    await user.click(
      within(dialog).getByRole("checkbox", { name: "Select prod-api" }),
    );
    await user.click(
      within(dialog).getByRole("checkbox", { name: "Select nightly-cron" }),
    );
    await user.click(
      within(dialog).getByRole("button", { name: "Link 2 services" }),
    );

    const failureAlert = await within(dialog).findByTestId(
      "link-batch-failures",
    );
    expect(failureAlert).toHaveTextContent("1 service could not be linked");
    expect(failureAlert).toHaveTextContent("nightly-cron: cron link refused");

    // Partial success toast fired, modal stays open with only the failed row checked.
    expect(toastWarning).toHaveBeenCalledWith("Linked 1 service", {
      description: "1 deploying",
    });
    expect(
      within(dialog).getByRole("checkbox", { name: "Select nightly-cron" }),
    ).toBeChecked();
    expect(
      within(dialog).getByRole("checkbox", { name: "Select prod-api" }),
    ).not.toBeChecked();
  });

  it("marks Protected Environment services ineligible for non-Admin members when searching", async () => {
    const user = userEvent.setup();
    capabilitiesState.canCreate = true;
    capabilitiesState.canManage = false;
    renderServicesTab();

    await user.click(
      await screen.findByRole("button", { name: "Link services" }),
    );
    const dialog = await screen.findByRole("dialog");

    expect(within(dialog).queryByText("prod-api")).toBeNull();
    expect(within(dialog).getByTestId("ineligible-summary")).toHaveTextContent(
      "You don't have permission to change this service (1)",
    );

    await user.type(
      within(dialog).getByPlaceholderText("Search services…"),
      "prod-api",
    );
    expect(
      within(dialog).getByTestId("ineligible-reason-srv-prod-web"),
    ).toHaveTextContent("You don't have permission to change this service");
    expect(
      within(dialog).getByRole("checkbox", { name: "Select prod-api" }),
    ).toBeDisabled();
  });

  it("renders a load error with retry action when LinkableServices fails", async () => {
    const user = userEvent.setup();
    linkableDataState.data = undefined;
    linkableDataState.error = new Error("network down");
    renderServicesTab();

    await user.click(
      await screen.findByRole("button", { name: "Link services" }),
    );
    const dialog = await screen.findByRole("dialog");
    expect(
      within(dialog).getByText("Could not load workspace services."),
    ).toBeInTheDocument();

    await user.click(within(dialog).getByRole("button", { name: "Try again" }));
    expect(linkableDataState.refetch).toHaveBeenCalledTimes(1);
  });
});
