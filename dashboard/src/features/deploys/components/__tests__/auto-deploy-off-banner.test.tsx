import { describe, expect, it, vi, beforeEach } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { DeployHistorySkeleton } from "../deploy-history-skeleton";
import { DeployHistoryView } from "../deploy-history-view";
import {
  autoDeployOff,
  showsManualOnlyBanner,
} from "../../lib/auto-deploy-off";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import {
  ACTIVITY_REASON,
  billingCapabilities,
  viewerCapabilities,
} from "@/test/mocks/capabilities";

// w3/064: Render's Deploys page "banner flagging when auto-deploys are
// disabled" (changelog 2026-09-03).
const serverState: {
  repo: string | null;
  autoDeploy: boolean | null;
  branch: string | null;
  pushDeliveryMethod?: string | null;
  autoDeployDisabledReason?: string | null;
  type?: string;
  plan?: string | null;
  suspended?: boolean;
  isGithubRepoEmpty?: boolean;
} = { repo: null, autoDeploy: null, branch: null };
vi.mock("@/features/services/hooks/use-server", () => ({
  useServer: () => ({
    service: { ...serverState },
    loading: false,
    error: undefined,
    refetch: vi.fn(),
  }),
}));
// The pending frame reads the spin-down decision off Apollo's cache, which
// here holds the same service (w4/m727).
vi.mock("@/features/services/hooks/use-cached-service-type", async () => {
  const { showsFreeSpinDownNotice } =
    await import("@/features/services/lib/auto-sleep");
  return {
    useCachedFreeSpinDown: () =>
      showsFreeSpinDownNotice({
        type: serverState.type ?? "web_service",
        plan: serverState.plan,
        suspended: serverState.suspended,
      }),
  };
});
vi.mock("../deploys-list-page", () => ({
  DeploysListPage: () => <div data-testid="deploy-list" />,
}));

function renderAt(path: string, pending = false) {
  const root = createRootRoute();
  const page = () =>
    pending ? (
      <DeployHistorySkeleton />
    ) : (
      <DeployHistoryView serviceId="web" search={{}} replaceSearch={() => {}} />
    );
  const routes = [
    createRoute({
      getParentRoute: () => root,
      path: "/services/$serviceId/deploys",
      component: page,
    }),
    createRoute({
      getParentRoute: () => root,
      path: "/static/$serviceId/deploys",
      component: page,
    }),
    createRoute({
      getParentRoute: () => root,
      path: "/services/$serviceId/settings",
      component: () => null,
    }),
    createRoute({
      getParentRoute: () => root,
      path: "/static/$serviceId/settings",
      component: () => null,
    }),
  ];
  const router = createRouter({
    routeTree: root.addChildren(routes),
    history: createMemoryHistory({ initialEntries: [path] }),
    context: { client: {} as never, session: null },
  });
  return render(<RouterProvider router={router} />);
}

describe("deploys manual-only banner (w10/m375, w35/m1083)", () => {
  beforeEach(() => {
    Object.assign(serverState, {
      repo: null,
      autoDeploy: null,
      branch: null,
      pushDeliveryMethod: null,
      autoDeployDisabledReason: null,
      type: "web_service",
      plan: "starter",
      suspended: false,
      isGithubRepoEmpty: false,
    });
  });

  // w4/m995: Render's notice while the repository has no commit to deploy.
  it("opens the history with Render's empty-repository notice, a cron job's in its own words, and drops it once a commit is pushed", async () => {
    Object.assign(serverState, { isGithubRepoEmpty: true });
    const { unmount } = renderAt("/services/web/deploys");
    expect(await screen.findByRole("note")).toHaveTextContent(
      "Your service has not been deployed because the repository is empty",
    );
    expect(screen.getByTestId("deploy-list")).toBeInTheDocument();
    unmount();

    Object.assign(serverState, { type: "cron_job" });
    const cron = renderAt("/services/web/deploys");
    expect(await screen.findByRole("note")).toHaveTextContent(
      "Your cron job has not been run because the repository is empty",
    );
    cron.unmount();

    Object.assign(serverState, { isGithubRepoEmpty: false });
    renderAt("/services/web/deploys");
    expect(await screen.findByTestId("deploy-list")).toBeInTheDocument();
    expect(screen.queryByRole("note")).toBeNull();
  });

  it("flags only a repo-backed service whose auto-deploy is off", () => {
    expect(
      autoDeployOff({ repo: "https://github.com/a/b", autoDeploy: false }),
    ).toBe(true);
    expect(
      autoDeployOff({ repo: "https://github.com/a/b", autoDeploy: true }),
    ).toBe(false);
    expect(
      autoDeployOff({ repo: "https://github.com/a/b", autoDeploy: null }),
    ).toBe(false);
    expect(autoDeployOff({ repo: null, autoDeploy: false })).toBe(false);
    expect(autoDeployOff(null)).toBe(false);
  });

  it("shows no Deploys banner when the owner turned Auto-Deploy Off on a covered repo (ready and pending)", async () => {
    Object.assign(serverState, {
      repo: "https://github.com/acme/web",
      autoDeploy: false,
      branch: "main",
      pushDeliveryMethod: "github_app",
      autoDeployDisabledReason: null,
    });
    expect(showsManualOnlyBanner(serverState)).toBe(false);

    const ready = renderAt("/services/web/deploys");
    expect(await screen.findByTestId("deploy-list")).toBeInTheDocument();
    expect(screen.queryByTestId("auto-deploy-off-banner")).toBeNull();
    ready.unmount();

    const { container } = renderAt("/services/web/deploys", true);
    await waitFor(() =>
      expect(
        container.querySelector('[data-route-skeleton="deploys-list"]'),
      ).not.toBeNull(),
    );
    expect(
      container.querySelector('[data-testid="auto-deploy-off-banner"]'),
    ).toBeNull();
  });

  it("leaves the explanation to the header when a rollback or specific-commit deploy turned it off (w4/m992, w35/m1083)", async () => {
    Object.assign(serverState, {
      repo: "https://github.com/acme/web",
      autoDeploy: false,
      branch: "main",
      pushDeliveryMethod: "unavailable",
      autoDeployDisabledReason: "rollback",
    });
    renderAt("/services/web/deploys");
    expect(await screen.findByTestId("deploy-list")).toBeInTheDocument();
    expect(screen.queryByTestId("auto-deploy-off-banner")).toBeNull();
  });

  it("is absent when auto-deploy is on, and for an image-backed service", async () => {
    Object.assign(serverState, {
      repo: "https://github.com/acme/web",
      autoDeploy: true,
      branch: "main",
      pushDeliveryMethod: "unavailable",
    });
    renderAt("/services/web/deploys");
    await screen.findByTestId("deploy-list");
    expect(screen.queryByTestId("auto-deploy-off-banner")).toBeNull();
  });

  it("the pending state has no banner when the ready page has none", async () => {
    Object.assign(serverState, { repo: null, autoDeploy: null, branch: null });
    const { container } = renderAt("/services/web/deploys", true);
    await waitFor(() =>
      expect(
        container.querySelector('[data-route-skeleton="deploys-list"]'),
      ).not.toBeNull(),
    );
    expect(
      container.querySelector('[data-testid="auto-deploy-off-banner"]'),
    ).toBeNull();
  });

  // w10/m375: a repo whose pushes can't reach bex deploys manually, as
  // Render's public Git URLs do, so the banner says so and links to no setting.
  it.each([false, true])(
    "for a repo whose pushes can't reach bex, says deploys are manual with no link (pending: %s)",
    async (pending) => {
      Object.assign(serverState, {
        repo: "https://github.com/someone-else/side-project",
        autoDeploy: false,
        branch: "main",
        pushDeliveryMethod: "unavailable",
      });
      renderAt("/services/web/deploys", pending);
      const banner = await screen.findByTestId("auto-deploy-off-banner");
      expect(banner).toHaveTextContent("Deploys are manual");
      expect(banner).toHaveTextContent(
        "bex doesn't receive this repo's pushes",
      );
      expect(screen.queryByRole("link")).toBeNull();
      if (!pending) {
        expect(
          banner.compareDocumentPosition(screen.getByTestId("deploy-list")) &
            Node.DOCUMENT_POSITION_FOLLOWING,
        ).toBeTruthy();
      }
    },
  );

  // w3-routine/264: a cron job has no Deploy Hook, so its banner names the
  // Manual Build button beside its deploy search.
  it.each([
    ["cron_job", false, "Manual Build", "Deploy Hook"],
    ["cron_job", true, "Manual Build", "Deploy Hook"],
    ["web_service", false, "Deploy Hook", "Manual Build"],
    ["web_service", true, "Deploy Hook", "Manual Build"],
  ])(
    "names the control a %s has (pending: %s)",
    async (type, pending, named, absent) => {
      Object.assign(serverState, {
        type,
        repo: "https://github.com/someone-else/side-project",
        autoDeploy: false,
        pushDeliveryMethod: "unavailable",
      });
      renderAt("/services/web/deploys", pending);
      const banner = await screen.findByTestId("auto-deploy-off-banner");
      expect(banner).toHaveTextContent(named);
      expect(banner).not.toHaveTextContent(absent);
    },
  );
});

// w9/m621: Render's role table gives the Billing role no "View service
// events"; bex-api refuses the deploy history to it (can_view_activity). The
// history (stubbed here: its own suite covers its reads) never mounts for it,
// so neither does its useDeploys read. A Viewer reads it as an Admin does.
describe("deploy history per role (w9/m621)", () => {
  beforeEach(() => {
    Object.assign(serverState, {
      repo: "https://github.com/acme/web",
      autoDeploy: false,
      branch: "main",
      pushDeliveryMethod: null,
    });
  });

  it("a Billing member sees why, and no list or banner", async () => {
    vi.mocked(useCapabilities).mockReturnValue(billingCapabilities());
    renderAt("/services/web/deploys");

    expect(await screen.findByText(ACTIVITY_REASON)).toBeInTheDocument();
    expect(screen.queryByTestId("deploy-list")).toBeNull();
    expect(screen.queryByTestId("auto-deploy-off-banner")).toBeNull();
  });

  it("a Viewer reads the history", async () => {
    vi.mocked(useCapabilities).mockReturnValue(viewerCapabilities());
    renderAt("/static/web/deploys");

    expect(await screen.findByTestId("deploy-list")).toBeInTheDocument();
    expect(screen.queryByText(ACTIVITY_REASON)).toBeNull();
  });
});

// w4/m727: Render's `qN` opens a Free web service's Deploys page on its
// spin-down notice, above the auto-deploy-off banner and the list, and the
// pending state draws it too so the list does not shift.
describe("Free spin-down notice on the Deploys page (w4/m727)", () => {
  const NOTICE =
    "Your free instance will spin down with inactivity, which can delay requests by 50 seconds or more.";

  beforeEach(() => {
    vi.mocked(useCapabilities).mockReturnValue(viewerCapabilities());
    Object.assign(serverState, {
      repo: "https://github.com/acme/web",
      autoDeploy: false,
      branch: "main",
      pushDeliveryMethod: "unavailable",
      type: "web_service",
      plan: "free",
      suspended: false,
    });
  });

  it.each([false, true])(
    "opens a Free web service's history, before the banner (pending: %s)",
    async (pending) => {
      renderAt("/services/web/deploys", pending);
      const notice = (await screen.findByText(NOTICE)).closest(
        '[data-free-notice="spin-down"]',
      ) as HTMLElement;
      // The pending frame is aria-hidden, so the link is found by its text.
      expect(screen.getByText("Upgrade now").closest("a")).toHaveAttribute(
        "href",
        "/services/web/compute",
      );
      expect(
        notice.compareDocumentPosition(
          screen.getByTestId("auto-deploy-off-banner"),
        ) & Node.DOCUMENT_POSITION_FOLLOWING,
      ).toBeTruthy();
    },
  );

  it.each([
    ["a paid web service", { plan: "standard" }],
    ["a suspended Free web service", { suspended: true }],
    ["a Free private service", { type: "private_service" }],
  ])("is absent for %s, ready and pending", async (_, over) => {
    Object.assign(serverState, over);
    const ready = renderAt("/services/web/deploys");
    await screen.findByTestId("deploy-list");
    expect(screen.queryByText(NOTICE)).toBeNull();
    ready.unmount();

    const { container } = renderAt("/services/web/deploys", true);
    await waitFor(() =>
      expect(
        container.querySelector('[data-route-skeleton="deploys-list"]'),
      ).not.toBeNull(),
    );
    expect(screen.queryByText(NOTICE)).toBeNull();
  });
});
