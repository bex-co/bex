import { describe, it, expect, vi, beforeEach } from "vitest";
import { useState } from "react";
import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import i18n, { ensureLanguage, switchLanguage } from "@/i18n/init";
import {
  RouterProvider,
  createRouter,
  createRootRoute,
  createRoute,
  createMemoryHistory,
} from "@tanstack/react-router";
import { InMemoryCache } from "@apollo/client";
import { print, type DocumentNode } from "graphql";
import { ServiceSettingsPage } from "@/features/services/components/service-settings-page";
import { ServiceSettingsSkeleton } from "@/common/components/route-skeletons";
import type { ServiceView } from "@/features/services/types";
import type { UseLogStreamsResult } from "@/features/observability/hooks/use-log-streams";
import type { UseServerResult } from "@/features/services/hooks/use-server";
import * as definitions from "@/graphql/definitions";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { CREATE_REASON, mockCapabilities } from "@/test/mocks/capabilities";
import { expectSameSections } from "@/test/page-sections";
import type { ResourceActionsState } from "@/features/capabilities/hooks/use-resource-actions";
import { toResourceSnapshot } from "@/features/capabilities/lib/resource-actions";

// The Settings page is a client of useServer plus each section's own data
// hooks (CustomDomainsSection/InstanceTypeRow/...); mock all of them
// so the test can drive section presence/absence by service type alone,
// mirroring the pattern in services.$serviceId.test.tsx.
const serverState: UseServerResult = {
  service: null,
  loading: false,
  error: undefined,
  stale: false,
  refetch: vi.fn(async () => []),
};
// Render's image check (w1/m673) reads a registry through Apollo, which these
// tests do not render; the stand-in answers at once.
vi.mock(
  "@/features/services/hooks/use-image-check",
  async (importOriginal) => ({
    ...(await importOriginal<
      typeof import("@/features/services/hooks/use-image-check")
    >()),
    useImageCheck: (await import("@/test/image-check")).fakeUseImageCheck,
  }),
);

vi.mock("@/features/services/hooks/use-server", () => ({
  useServer: () => serverState,
}));

// The service's live action decisions: allowed unless a test sets its own.
const actionsState = vi.hoisted(() => ({
  current: null as ResourceActionsState | null,
}));
vi.mock("@/features/capabilities/hooks/use-resource-actions", async () => {
  const { mockAllowedResourceActions } =
    await import("@/test/mocks/resource-actions");
  const allowed = mockAllowedResourceActions("app");
  const useServerActions = () =>
    actionsState.current ?? allowed.useServerActions();
  return {
    ...allowed,
    useServerActions,
    useAdminOnlyProjection: useServerActions,
  };
});
// The Apollo cache the frame and a page still checking read decisions from.
const apolloCache = vi.hoisted(() => ({
  current: null as InMemoryCache | null,
}));

// The workspace's plan: Hobby unless a test moves it (w1/m1125).
const workspacePlan = vi.hoisted(() => ({ plan: "hobby" as string }));
vi.mock("@/features/workspaces/context/hooks", async () => {
  const { mockWorkspaceContext } = await import("@/test/mocks/workspace");
  const base = mockWorkspaceContext().useWorkspace();
  // One value per plan, so a render sees the same context object each time.
  const byPlan = new Map<string, object>();
  return {
    useWorkspace: () => {
      const { plan } = workspacePlan;
      if (!byPlan.has(plan)) {
        const currentWorkspace = { ...base.currentWorkspace, plan };
        byPlan.set(plan, {
          ...base,
          currentWorkspace,
          workspaces: [currentWorkspace],
        });
      }
      return byPlan.get(plan);
    },
  };
});
vi.mock("@apollo/client/react", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@apollo/client/react")>();
  return {
    ...actual,
    useApolloClient: () => ({
      cache: apolloCache.current,
      query: vi.fn().mockResolvedValue({
        data: {
          serverActions: [
            {
              action: "suspend",
              outcome: "allowed",
              reason: null,
              precondition: null,
            },
            {
              action: "resume",
              outcome: "allowed",
              reason: null,
              precondition: null,
            },
          ],
        },
      }),
    }),
  };
});

const linkedSourceState: {
  source: {
    id: string;
    name: string;
    source: string;
    kind: "git" | "image";
    nativeRuntime: "node" | null;
  } | null;
} = { source: null };
vi.mock(
  "@/features/services/hooks/use-build-sources",
  async (importOriginal) => ({
    ...(await importOriginal<
      typeof import("@/features/services/hooks/use-build-sources")
    >()),
    useBuildSources: () => ({ sources: [], loading: false }),
    useBuildSource: () => ({
      source: linkedSourceState.source,
      loading: false,
    }),
  }),
);
vi.mock("@/features/services/hooks/use-link-build-source", () => ({
  useLinkBuildSource: () => ({ linkBuildSource: vi.fn(), busy: false }),
}));
vi.mock("@/features/services/hooks/use-custom-domains", () => ({
  useCustomDomains: () => ({
    domains: [],
    loading: false,
    error: undefined,
    refetch: vi.fn(async () => []),
  }),
  useCustomDomainMutations: () => ({
    addDomain: vi.fn(),
    deleteDomain: vi.fn(),
    verifyDomain: vi.fn(),
    busy: false,
  }),
}));

vi.mock("@/features/services/hooks/use-custom-domain-owner", () => ({
  useCustomDomainOwner: () => ({
    refusal: null,
    limitReached: null,
    refetch: vi.fn(),
  }),
  useCustomDomainCountsByService: () => ({ services: [], hasMore: false }),
}));

// Render's Log Stream section reads the workspace's plan and overrides; a
// Hobby workspace (neither allowed) is the default here.
const logStreamState: UseLogStreamsResult = {
  defaultStream: { endpoint: "", preview: "send", hasToken: false },
  overrides: [],
  eligibility: { canDrop: false, canRedirect: false },
  loading: false,
  error: undefined,
};
vi.mock("@/features/observability/hooks/use-log-streams", () => ({
  useLogStreams: () => logStreamState,
}));
vi.mock("@/features/observability/hooks/use-log-stream-actions", () => ({
  useLogStreamActions: () => ({
    saveDefault: vi.fn(),
    removeDefault: vi.fn(),
    saveOverride: vi.fn(async () => null),
    resetOverride: vi.fn(async () => null),
    busy: false,
  }),
}));

vi.mock("@/features/services/hooks/use-instance-types", () => ({
  useInstanceTypes: () => ({
    instanceTypes: [],
    loading: false,
    error: undefined,
    byID: () => undefined,
  }),
}));

// The danger-zone card (w5/m14) is a client of useDeleteService (Apollo) —
// mock it so this page test stays about section presence, not the delete wire.
vi.mock("@/features/services/hooks/use-delete-service", () => ({
  useDeleteService: () => ({
    remove: vi.fn(async () => true),
    deleting: false,
  }),
}));

// The suspend/resume card calls useServiceLifecycle (Apollo mutations) —
// mock it so section-presence assertions don't hit Apollo.
vi.mock("@/features/services/hooks/use-service-lifecycle", () => ({
  useServiceLifecycle: () => ({
    pending: null,
    run: vi.fn(async () => ({ status: "success" as const })),
  }),
}));

// Scaling row (w5/m16) calls scaleService; mock so section-presence assertions
// don't hit Apollo.
vi.mock("@/features/services/hooks/use-scale-service", () => ({
  useScaleService: () => ({
    scaleService: vi.fn(async () => true),
    busy: false,
  }),
}));

// Health Check Path row (w5/m21) calls setHealthCheckPath via Apollo; mock it
// so section-presence assertions don't need an Apollo client.
vi.mock("@/features/services/hooks/use-health-check-path", () => ({
  useHealthCheckPath: () => ({
    setHealthCheckPath: vi.fn(async () => true),
    busy: false,
  }),
}));

// Platform Subdomain section (w7/m31) calls setSubdomainPolicy via Apollo;
// mock it so section-presence assertions don't need an Apollo client.
vi.mock("@/features/services/hooks/use-subdomain-policy", () => ({
  useSubdomainPolicy: () => ({
    setSubdomainPolicy: vi.fn(async () => true),
    busy: false,
  }),
}));

// Maintenance Mode section (w1/m37) calls setMaintenanceMode via Apollo; mock
// it so section-presence assertions don't need an Apollo client.
vi.mock("@/features/services/hooks/use-maintenance-mode", () => ({
  useMaintenanceMode: () => ({
    setMaintenanceMode: vi.fn(async () => true),
    busy: false,
  }),
}));

// Edge Caching section calls setCacheProfile/purgeServiceCache via Apollo;
// mock it so section-presence assertions don't need an Apollo client.
vi.mock("@/features/services/hooks/use-edge-cache", () => ({
  useEdgeCache: () => ({
    setCacheProfile: vi.fn(async () => true),
    purgeCache: vi.fn(async () => true),
    saving: false,
    purging: false,
  }),
  useEdgeCacheLastPurge: () => ({
    lastPurge: null,
    loading: false,
    refresh: vi.fn(),
  }),
}));

// Notifications row (w4/m21) calls setNotifyOnFail via Apollo; mock it so
// section-presence assertions don't need an Apollo client.
vi.mock("@/features/services/hooks/use-service-notifications", () => ({
  useServiceNotifications: () => ({
    setNotificationsToSend: vi.fn(async () => true),
    busy: false,
  }),
}));

// The row's "Use workspace default" label reads the workspace policy (w3/m271).
const ownerNotifications = vi.hoisted(() => ({
  settings: null,
  loading: false,
}));
vi.mock(
  "@/features/notifications/hooks/use-owner-notification-settings",
  () => ({
    useOwnerNotificationSettings: (ownerId: string | null | undefined) =>
      ownerId === "tea-owner"
        ? { settings: { notificationsToSend: "all" }, loading: false }
        : ownerNotifications,
  }),
);

vi.mock("@/features/services/hooks/use-display-name", () => ({
  useDisplayName: () => ({
    setDisplayName: vi.fn(async () => true),
    busy: false,
  }),
}));

vi.mock("@/features/services/hooks/use-registry-credential", () => ({
  useRegistryCredential: () => ({
    setRegistryCredential: vi.fn(async () => true),
    busy: false,
  }),
}));
vi.mock(
  "@/features/registry-credentials/hooks/use-registry-credential",
  () => ({
    useRegistryCredential: () => ({
      credential: { name: "Private GHCR" },
      loading: false,
    }),
  }),
);

vi.mock(
  "@/features/registry-credentials/hooks/use-registry-credentials",
  () => ({
    useRegistryCredentials: () => ({
      credentials: [
        {
          id: "rgc-private",
          name: "Private GHCR",
          host: "ghcr.io",
          username: "robot",
          expiresAt: null,
          status: "active",
          createdAt: null,
        },
      ],
      loading: false,
      error: undefined,
      refetch: vi.fn(),
    }),
  }),
);

vi.mock("@/features/services/hooks/use-subdomain-policy", () => ({
  useSubdomainPolicy: () => ({
    setSubdomainPolicy: vi.fn(async () => true),
    busy: false,
  }),
}));

vi.mock("@/features/services/hooks/use-service-networking", () => ({
  useServiceNetworking: () => ({
    saveAllowList: vi.fn(async () => true),
    saving: false,
  }),
}));

vi.mock("@/features/services/hooks/use-maintenance-mode", () => ({
  useMaintenanceMode: () => ({
    setMaintenanceMode: vi.fn(async () => true),
    busy: false,
  }),
}));

vi.mock("@/features/services/hooks/use-static-site", () => ({
  useStaticSiteMutations: () => ({
    setRoutes: vi.fn(async () => true),
    setHeaders: vi.fn(async () => true),
    setPublishPath: vi.fn(async () => true),
    busy: false,
  }),
}));

// DeployHookSection (w2/m33) owns an Apollo query/mutation pair. Keep this page
// test on section composition while the component/hook suites cover the real
// reveal, copy, rotation, and failure behavior.
vi.mock("@/features/services/hooks/use-deploy-hook", () => ({
  useDeployHook: () => ({
    url: "https://api.bex.co/v1/deploy-hooks/dhk-test",
    loading: false,
    error: undefined,
    regenerate: vi.fn(async () => true),
    regenerating: false,
  }),
}));

// The Branch combobox (w5/m54) reads useRepoBranches (Apollo); mock it empty.
vi.mock("@/features/services/hooks/use-repo-branches", () => ({
  useRepoBranches: () => ({ branches: [], loading: false }),
}));

// The Source combobox (w5/m54) reads useRepos + writes useSetRepo (Apollo).
vi.mock("@/features/services/hooks/use-repos", () => ({
  useRepos: () => ({ repos: [], loading: false, error: undefined }),
}));
vi.mock("@/features/services/hooks/use-set-repo", () => ({
  useSetRepo: () => ({ setRepo: vi.fn(async () => true), busy: false }),
}));

// CronDeploySection (w5/m18) calls useCronJob which hits Apollo; mock it.
vi.mock("@/features/services/hooks/use-cron-job", () => ({
  useCronJob: () => ({ updateCronJob: vi.fn(async () => true), busy: false }),
}));

// BuildDeploySection (w5/m13, and w5/010 for git-sourced cron) is a client of
// useRootDir/useAutoDeploy/useGitConnection — mock them so this page test stays
// about section presence.
const setBuildCommand = vi.fn(async () => true);
const setDockerfilePath = vi.fn(async () => true);
const setDockerContext = vi.fn(async () => true);
const setAutoDeployTrigger = vi.fn(async () => true);
vi.mock("@/features/services/hooks/use-root-dir", () => ({
  useRootDir: () => ({ setRootDir: vi.fn(async () => true), busy: false }),
}));
vi.mock("@/features/services/hooks/use-build-command", () => ({
  useBuildCommand: () => ({
    setBuildCommand,
    busy: false,
  }),
}));
vi.mock("@/features/services/hooks/use-start-command", () => ({
  useStartCommand: () => ({
    setStartCommand: vi.fn(async () => true),
    busy: false,
  }),
}));
vi.mock("@/features/services/hooks/use-dockerfile-path", () => ({
  useDockerfilePath: () => ({
    setDockerfilePath,
    busy: false,
  }),
}));
vi.mock("@/features/services/hooks/use-docker-context", () => ({
  useDockerContext: () => ({
    setDockerContext,
    busy: false,
  }),
}));
vi.mock("@/features/services/hooks/use-pre-deploy-command", () => ({
  usePreDeployCommand: () => ({
    setPreDeployCommand: vi.fn(async () => true),
    busy: false,
  }),
}));
vi.mock("@/features/services/hooks/use-auto-deploy", () => ({
  useAutoDeploy: () => ({
    setAutoDeploy: vi.fn(async () => true),
    setAutoDeployTrigger,
    busy: false,
  }),
}));
vi.mock("@/features/services/hooks/use-build-filter", () => ({
  useBuildFilter: () => ({
    setBuildFilter: vi.fn(async () => true),
    busy: false,
  }),
}));
vi.mock("@/features/git/hooks/use-git-connection", () => ({
  useGitConnection: () => ({ connection: undefined }),
  useGitConnections: () => ({
    connections: [],
    connected: false,
    loading: false,
  }),
}));
vi.mock("@/features/services/hooks/use-set-image", () => ({
  useSetImage: () => ({ setImage: vi.fn(async () => true), busy: false }),
}));

function svc(overrides: Partial<ServiceView> = {}): ServiceView {
  return {
    id: "app",
    name: "app",
    type: "web_service",
    suspended: false,
    phase: "Running",
    url: "https://app.onbex.co",
    createdAt: "2026-01-01T00:00:00Z",
    replicas: 1,
    revision: "r1",
    plan: null,
    maintenanceMode: { enabled: false, uri: "" },
    outboundIps: null,
    schedule: null,
    command: null,
    runs: [],
    healthCheckPath: null,
    registryCredentialId: null,
    slug: null,
    internalAddress: null,
    sshAddress: null,
    repo: null,
    branch: null,
    rootDir: null,
    runtime: null,
    builder: null,
    buildCommand: null,
    startCommand: null,
    dockerfilePath: null,
    dockerContext: null,
    buildFilter: null,
    autoDeploy: null,
    autoDeployTrigger: null,
    notifyOnFail: null,
    notificationsToSend: null,
    preDeployCommand: null,
    renderSubdomainPolicy: null,
    publishPath: null,
    routes: [],
    headers: [],
    ipAllowList: null,
    ipAllowListEntries: null,
    ...overrides,
  };
}

// The route's component reads serviceId via Route.useParams(), so it needs a
// real router context — rebuild it as a minimal tree rooted at the settings
// path, mirroring services.$serviceId.test.tsx.
function renderSettings(serviceId = "app") {
  const rootRoute = createRootRoute();
  const settingsRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/services/$serviceId/settings",
    // The page now takes serviceId as a prop (shared by the /services and
    // /static route trees, w5/m57); pass the route's own param.
    component: () => <ServiceSettingsPage serviceId={serviceId} />,
  });
  const router = createRouter({
    routeTree: rootRoute.addChildren([settingsRoute]),
    history: createMemoryHistory({
      initialEntries: [`/services/${serviceId}/settings`],
    }),
    context: { client: {} as never, session: null },
  });
  return render(<RouterProvider router={router} />);
}

async function sectionHrefs(): Promise<Array<string | null>> {
  const navigation = await screen.findByRole("navigation", {
    name: "Settings sections",
  });
  return within(navigation)
    .getAllByRole("link")
    .map((link) => link.getAttribute("href"));
}

// Open Settings at a hash while the service read is pending, then land the
// read: the section or row the hash names renders only then. Returns the
// scrollIntoView mock, cleared of the calls made before the read landed, and
// a re-render.
async function loadAtHash(hash: string, service: ServiceView) {
  let reload = () => {};
  function Page() {
    const [, setTick] = useState(0);
    reload = () => setTick((tick) => tick + 1);
    return <ServiceSettingsPage serviceId="app" />;
  }
  const rootRoute = createRootRoute();
  const router = createRouter({
    routeTree: rootRoute.addChildren([
      createRoute({
        getParentRoute: () => rootRoute,
        path: "/services/$serviceId/settings",
        component: Page,
      }),
    ]),
    history: createMemoryHistory({
      initialEntries: [`/services/app/settings#${hash}`],
    }),
    context: { client: {} as never, session: null },
  });
  const scroll = vi.mocked(Element.prototype.scrollIntoView);
  serverState.service = null;
  serverState.loading = true;
  render(<RouterProvider router={router} />);
  await sectionHrefs();
  scroll.mockClear();

  serverState.service = service;
  serverState.loading = false;
  act(() => reload());
  return { scroll, reload };
}

beforeEach(() => {
  actionsState.current = null;
  apolloCache.current = new InMemoryCache();
  workspacePlan.plan = "hobby";
  linkedSourceState.source = null;
  serverState.service = null;
  serverState.loading = false;
  serverState.error = undefined;
  logStreamState.defaultStream = {
    endpoint: "",
    preview: "send",
    hasToken: false,
  };
  logStreamState.overrides = [];
  logStreamState.eligibility = { canDrop: false, canRedirect: false };
  logStreamState.loading = false;
  setBuildCommand.mockClear();
  setDockerfilePath.mockClear();
  setDockerContext.mockClear();
  setAutoDeployTrigger.mockClear();
});

// w5/m124: the page, its navigation and its pending skeleton are drawn from one
// section list, so for every type and source the skeleton reserves exactly the
// regions the page renders, in the same order, and as many navigation slots
// as the page has links.
describe("settings skeleton parity", () => {
  // Render's order (docs/render-artifacts/service-settings-page.md,
  // w1/m1125). A repo-backed service's Source opens its Build section; any
  // other source has a section of its own (w3-routine/241). Deploy follows as
  // a section of its own for every type, a static site's Publish Directory is
  // a row of Build (w1/m1200), and one "Delete or suspend" ends every page.
  const W = ["general", "source", "deploy"];
  const R = ["general", "build", "deploy"];
  const END = ["delete-or-suspend"];
  it.each([
    [
      "web_service",
      "repo",
      [
        ...R,
        "domains",
        "networking",
        "edge-caching",
        "notifications",
        "health-checks",
        "maintenance",
        ...END,
      ],
    ],
    [
      "web_service",
      "image",
      [
        ...W,
        "domains",
        "networking",
        "edge-caching",
        "notifications",
        "health-checks",
        "maintenance",
        ...END,
      ],
    ],
    ["private_service", "repo", [...R, "notifications", ...END]],
    ["private_service", "image", [...W, "notifications", ...END]],
    ["background_worker", "repo", [...R, "notifications", ...END]],
    ["background_worker", "image", [...W, "notifications", ...END]],
    [
      "cron_job",
      "repo",
      ["general", "compute", "build", "deploy", "notifications", ...END],
    ],
    [
      "cron_job",
      "image",
      ["general", "compute", "source", "deploy", "notifications", ...END],
    ],
    [
      "cron_job",
      "build-source",
      ["general", "compute", "source", "deploy", "notifications", ...END],
    ],
    [
      "static_site",
      "repo",
      [...R, "domains", "networking", "notifications", ...END],
    ],
  ] as const)(
    "renders a %s from %s as its skeleton previews it",
    async (type, source, expected) => {
      const repo = source === "repo" ? "https://github.com/acme/app" : null;
      const buildSourceId = source === "build-source" ? "bds-1" : null;
      const service = svc({
        type,
        repo,
        buildSourceId,
        runtime: repo ? "node" : null,
        url:
          type === "web_service" || type === "static_site"
            ? "https://app.onbex.co"
            : null,
        schedule: type === "cron_job" ? "*/15 * * * *" : null,
        // Render lists these only in the header's Connect menu, so no
        // Settings page shows them, whatever the type (w4/m711).
        outboundIps: { type: "shared", ips: ["203.0.113.7"] },
      });
      serverState.service = service;
      const page = renderSettings();
      const links = await sectionHrefs();
      expect(screen.queryByText(/203\.0\.113\.7/)).toBeNull();

      const { container } = render(
        <ServiceSettingsSkeleton service={service} />,
      );
      expect(expectSameSections(page.container, container)).toEqual([
        "navigation",
        ...expected,
      ]);
      page.unmount();
      const drawn = [
        ...container.querySelectorAll<HTMLElement>(
          "[data-skeleton-frame] > div > [data-skeleton-region]",
        ),
      ];
      // Every region draws its card, not just a named placeholder, but
      // Delete or suspend, which is Render's bare button group (w1/m1200).
      expect(
        drawn
          .filter(
            (region) =>
              !region.querySelector(
                '[data-slot="card"], [data-skeleton-row="delete-or-suspend"]',
              ),
          )
          .map((region) => region.dataset.skeletonRegion),
      ).toEqual([]);
      const navigation = container.querySelector(
        '[data-skeleton-region="section-navigation"]',
      );

      // The navigation links every section.
      expect(links).toEqual(expected.map((id) => `#${id}`));
      expect(
        navigation?.querySelectorAll('[data-slot="skeleton"]'),
      ).toHaveLength(links.length);
    },
  );

  // A service that has not loaded shows only the sections that wait for it.
  it("shows General, Notifications and Health Checks until the service loads", async () => {
    serverState.service = null;
    serverState.loading = true;
    renderSettings();

    expect(await sectionHrefs()).toEqual([
      "#general",
      "#notifications",
      "#health-checks",
    ]);
    expect(document.getElementById("deploy-hook")).toBeNull();
  });
});

// Render draws its ProtectedElements card in place of some sections for a
// member whose role may not change a service's settings: Build and Deploy
// (w1/m1200), titled "Build & Deploy" ("Deploy" for an image-backed service),
// and Custom Domains, Networking and Maintenance Mode (w1/293) under their own
// names, each with a lock whose tooltip carries the role's reason and no rows.
describe("a member without permission to change settings", () => {
  const contributor = () =>
    mockCapabilities({ role: "CONTRIBUTOR", canCreate: false });

  async function cardsIn(ids: string[]) {
    await waitFor(() =>
      expect(
        document.querySelectorAll('[data-slot="settings-no-permission"]'),
      ).toHaveLength(ids.length),
    );
    return ids.map((id) => document.getElementById(id)!);
  }

  it.each([
    [
      "a repo-backed web service",
      { repo: "https://github.com/acme/app", runtime: "node" },
      {
        build: "Build & Deploy",
        deploy: "Build & Deploy",
        domains: "Custom Domains",
        networking: "Networking",
        maintenance: "Maintenance Mode",
      },
    ],
    [
      // Render asks for the plan first: Maintenance Mode stays paid-only.
      "a Free web service",
      { repo: "https://github.com/acme/app", runtime: "node", plan: "free" },
      {
        build: "Build & Deploy",
        deploy: "Build & Deploy",
        domains: "Custom Domains",
        networking: "Networking",
      },
    ],
    [
      "a static site",
      { type: "static_site", repo: "https://github.com/acme/site" },
      {
        build: "Build & Deploy",
        deploy: "Build & Deploy",
        domains: "Custom Domains",
        networking: "Networking",
      },
    ],
    [
      "an image-backed web service",
      { repo: null, imagePath: "docker.io/library/nginx:1" },
      {
        source: "Deploy",
        deploy: "Deploy",
        domains: "Custom Domains",
        networking: "Networking",
        maintenance: "Maintenance Mode",
      },
    ],
    [
      "a repo-backed cron job",
      {
        type: "cron_job",
        url: null,
        repo: "https://github.com/acme/app",
        runtime: "node",
        schedule: "*/15 * * * *",
        command: "npm run report",
      },
      { build: "Build & Deploy", deploy: "Build & Deploy" },
    ],
  ] as const)(
    "shows %s's Contributor the card in place of the sections Render locks",
    async (_, overrides, titles: Record<string, string>) => {
      const ids = Object.keys(titles);
      vi.mocked(useCapabilities).mockReturnValue(contributor());
      serverState.service = svc(overrides as Partial<ServiceView>);
      renderSettings();

      const user = userEvent.setup();
      for (const section of await cardsIn(ids)) {
        const card = section.querySelector(
          '[data-slot="settings-no-permission"]',
        )!;
        expect(within(section).getByRole("heading").textContent).toBe(
          titles[section.id],
        );
        // The card holds only its title and the lock: no rows.
        expect(card.querySelector('[data-slot="card-content"]')).toBeNull();
        expect(within(section).queryByRole("textbox")).toBeNull();
        const lock = within(section).getByRole("img", { name: CREATE_REASON });
        await user.hover(lock.parentElement!);
        expect(await screen.findByRole("tooltip")).toHaveTextContent(
          CREATE_REASON,
        );
        await user.unhover(lock.parentElement!);
      }
      expect(screen.queryByText("Root Directory")).toBeNull();
      expect(screen.queryByText("Deploy Hook")).toBeNull();
      // The index still lists every section a card stands in for.
      expect(await sectionHrefs()).toEqual(
        expect.arrayContaining(ids.map((id) => `#${id}`)),
      );
    },
  );

  it("draws the held rows while the role is still checked, and the rows for a Developer", async () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ canCreate: false, loaded: false, loading: true }),
    );
    serverState.service = svc({ repo: "https://github.com/acme/app" });
    const page = renderSettings();
    expect(await screen.findByText("Root Directory")).toBeInTheDocument();
    expect(
      document.querySelector('[data-slot="settings-no-permission"]'),
    ).toBeNull();
    page.unmount();

    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "DEVELOPER" }),
    );
    renderSettings();
    expect(await screen.findByText("Root Directory")).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Add Custom Domain" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("switch", { name: "Toggle maintenance mode" }),
    ).toBeInTheDocument();
    expect(
      document.querySelector('[data-slot="settings-no-permission"]'),
    ).toBeNull();
  });

  it("lands an old #source link on Build's card", async () => {
    vi.mocked(useCapabilities).mockReturnValue(contributor());
    const { scroll } = await loadAtHash(
      "source",
      svc({ repo: "https://github.com/acme/app" }),
    );
    await waitFor(() =>
      expect(scroll.mock.contexts).toContain(document.getElementById("build")),
    );
  });

  it("draws the same card in the loading frame once the role is known", () => {
    vi.mocked(useCapabilities).mockReturnValue(contributor());
    const { container } = render(
      <ServiceSettingsSkeleton
        service={svc({ repo: "https://github.com/acme/app" })}
      />,
    );
    const cards = [
      ...container.querySelectorAll<HTMLElement>(
        '[data-skeleton-region] > [data-slot="settings-no-permission"]',
      ),
    ];
    expect(
      cards.map(
        (card) =>
          card.closest<HTMLElement>("[data-skeleton-region]")!.dataset
            .skeletonRegion,
      ),
    ).toEqual(["build", "deploy", "domains", "networking", "maintenance"]);
    expect(cards.map((card) => card.textContent)).toEqual([
      "Build & Deploy",
      "Build & Deploy",
      "Custom Domains",
      "Networking",
      "Maintenance Mode",
    ]);
  });

  // w1/293: the frame reserved an Admin's rows, so each section grew by the
  // reason's line when the page drew.
  it("reserves the role's reason under the frame's rows where the page draws it", async () => {
    vi.mocked(useCapabilities).mockReturnValue(contributor());
    const service = svc({ plan: "starter" });
    serverState.service = service;
    const page = renderSettings();
    await cardsIn(["source", "deploy", "domains", "networking", "maintenance"]);
    const reasons = (root: ParentNode, attribute: string) =>
      [...root.querySelectorAll<HTMLElement>(`[${attribute}]`)]
        .filter((el) => within(el).queryAllByText(CREATE_REASON).length > 0)
        .map((el) => el.getAttribute(attribute));
    const held = ["general", "edge-caching", "notifications", "health-checks"];
    const sections = document.querySelector(".service-settings-layout")!;
    expect(reasons(sections, "id")).toEqual(held);
    page.unmount();

    const frame = render(<ServiceSettingsSkeleton service={service} />);
    expect(reasons(frame.container, "data-skeleton-region")).toEqual(held);
    frame.unmount();

    // An Admin's frame reserves none.
    vi.mocked(useCapabilities).mockReturnValue(mockCapabilities());
    const admin = render(<ServiceSettingsSkeleton service={service} />);
    expect(reasons(admin.container, "data-skeleton-region")).toEqual([]);
  });
});

// Render reads Networking's and Maintenance Mode's card from the service's own
// permission, which a protected environment keeps to Admins (w1/302).
describe("a Developer in a protected environment", () => {
  const ADMIN_ONLY = "This action is limited to admins.";
  const rows = (outcome: string) =>
    ["update_ip_allow_list", "toggle_maintenance_mode"].map((action) => ({
      __typename: "ActionDecision" as const,
      action,
      outcome,
      reason:
        outcome === "denied"
          ? "protected_environment_admin_required"
          : outcome === "unavailable"
            ? "authz_unavailable"
            : null,
      precondition: null,
    }));
  const refresh = async () => undefined;
  const answered = (outcome: string): ResourceActionsState => ({
    status: "ready",
    snapshot: toResourceSnapshot("tea-test", "app", rows(outcome)),
    refresh,
  });
  // What the route's loader, or the service header's check, left behind.
  const remember = (outcome: string) =>
    apolloCache.current!.writeQuery({
      query: definitions.ServerActionsDocument,
      variables: { id: "app", ownerId: "tea-test" },
      data: { serverActions: rows(outcome) },
    });
  const cardIds = (root: ParentNode, attribute: string) =>
    [...root.querySelectorAll('[data-slot="settings-no-permission"]')].map(
      (card) => card.closest(`[${attribute}]`)!.getAttribute(attribute),
    );
  async function pageCards() {
    await sectionHrefs();
    return cardIds(document, "id");
  }

  beforeEach(() => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "DEVELOPER", canManage: false }),
    );
    serverState.service = svc({ plan: "starter" });
  });

  it("sees the card, with the admin-only reason, for Networking and Maintenance Mode alone", async () => {
    actionsState.current = answered("denied");
    renderSettings();
    expect(await pageCards()).toEqual(["networking", "maintenance"]);
    for (const [id, title] of [
      ["networking", "Networking"],
      ["maintenance", "Maintenance Mode"],
    ]) {
      const section = within(document.getElementById(id)!);
      expect(section.getByRole("heading")).toHaveTextContent(title);
      expect(section.getByRole("img", { name: ADMIN_ONLY })).toBeVisible();
      expect(section.queryByRole("switch")).toBeNull();
    }
  });

  it("keeps a Free service's Maintenance Mode paid-only", async () => {
    serverState.service = svc({ plan: "free" });
    actionsState.current = answered("denied");
    renderSettings();
    expect(await pageCards()).toEqual(["networking"]);
  });

  it("draws the card in the frame and the first paint from the answer already read", async () => {
    remember("denied");
    const frame = render(
      <ServiceSettingsSkeleton service={serverState.service!} />,
    );
    expect(cardIds(frame.container, "data-skeleton-region")).toEqual([
      "networking",
      "maintenance",
    ]);
    frame.unmount();

    actionsState.current = { status: "checking", refresh };
    renderSettings();
    expect(await pageCards()).toEqual(["networking", "maintenance"]);
  });

  it.each<[string, ResourceActionsState, string | null]>([
    ["the action is allowed", answered("allowed"), null],
    [
      "the live answer allows what an older one refused",
      answered("allowed"),
      "denied",
    ],
    ["the decision could not be made", answered("unavailable"), null],
    ["nothing has answered yet", { status: "checking", refresh }, null],
    ["the check failed", { status: "unavailable", refresh }, "denied"],
  ])("draws the rows while %s", async (_, state, cached) => {
    if (cached) remember(cached);
    actionsState.current = state;
    renderSettings();
    expect(await pageCards()).toEqual([]);
    expect(
      screen.getByRole("switch", { name: "Toggle maintenance mode" }),
    ).toBeInTheDocument();
  });
});

// w1/m1125, production pin e65ee82b85b8: in a Scale workspace the frame left
// out Log Stream, which sits mid-page, and drew Networking's below-Scale view,
// so every section below them moved when the page drew.
describe("plan-dependent sections in the frame and the loading page", () => {
  const frameRegions = (service: ServiceView) => {
    const { container, unmount } = render(
      <ServiceSettingsSkeleton service={service} />,
    );
    const regions = [
      ...container.querySelectorAll<HTMLElement>(
        "[data-skeleton-frame] > div > [data-skeleton-region]",
      ),
    ].map((region) => region.dataset.skeletonRegion);
    return { container, regions, unmount };
  };

  it.each([
    ["hobby", false],
    ["pro", true],
    ["scale", true],
  ] as const)(
    "on %s, Log Stream's place is the same in the frame and in the page reading eligibility",
    async (plan, shown) => {
      workspacePlan.plan = plan;
      logStreamState.loading = true;
      const service = svc({ url: "https://app.onbex.co" });
      serverState.service = service;
      const page = renderSettings();
      const hrefs = await sectionHrefs();
      expect(hrefs.includes("#service-log-stream")).toBe(shown);
      if (shown) {
        // Not a "None" that may be wrong: the frame's card until it is read.
        const section = document.getElementById("service-log-stream");
        expect(section?.querySelector('[data-slot="skeleton"]')).not.toBeNull();
        expect(screen.queryByTestId("service-logstream-endpoint")).toBeNull();
      }
      page.unmount();

      expect(frameRegions(service).regions).toEqual(
        hrefs.map((href) => href?.slice(1)),
      );
    },
  );

  it("names the level of the service's own workspace in Notifications", async () => {
    serverState.service = svc();
    serverState.ownerId = "tea-owner";
    try {
      renderSettings();
      await sectionHrefs();
      expect(
        within(document.getElementById("notifications")!).getByRole("combobox"),
      ).toHaveTextContent("Use workspace default (All notifications)");
    } finally {
      serverState.ownerId = null;
    }
  });

  it("keeps the frame's Notifications card until the workspace's level is read", async () => {
    ownerNotifications.loading = true;
    try {
      serverState.service = svc();
      const page = renderSettings();
      await sectionHrefs();
      const section = () => document.getElementById("notifications")!;
      expect(section().querySelector('[data-slot="skeleton"]')).not.toBeNull();
      expect(within(section()).queryByRole("combobox")).toBeNull();
      page.unmount();

      // A service with a level of its own waits for nothing.
      serverState.service = svc({ notificationsToSend: "all" });
      renderSettings();
      await sectionHrefs();
      expect(within(section()).getByRole("combobox")).toBeInTheDocument();
    } finally {
      ownerNotifications.loading = false;
    }
  });

  it("draws Scale's rule editor with a row per rule, as the page lists them", async () => {
    workspacePlan.plan = "scale";
    const service = svc({
      url: "https://app.onbex.co",
      ipAllowListEntries: [
        { cidrBlock: "0.0.0.0/0", description: "everywhere" },
        { cidrBlock: "203.0.113.0/24", description: "office" },
      ],
    });
    serverState.service = service;
    const page = renderSettings();
    await sectionHrefs();
    const networking = document.getElementById("networking") as HTMLElement;
    expect(
      within(networking).getAllByRole("textbox", {
        name: /^CIDR block for rule/,
      }),
    ).toHaveLength(2);
    page.unmount();

    const { container } = frameRegions(service);
    const frame = container.querySelector(
      '[data-skeleton-region="networking"]',
    ) as HTMLElement;
    expect(
      frame.querySelector('[data-preview="ip-rules-editor"]'),
    ).not.toBeNull();
    expect(
      frame.querySelector('[data-preview="ip-rule-rows"]')?.children,
    ).toHaveLength(2);
    expect(
      frame.querySelector('[data-preview="ip-rules-clear-only"]'),
    ).toBeNull();
  });

  it.each([
    [
      "the open line",
      [{ cidrBlock: "0.0.0.0/0", description: "everywhere" }],
      "Open to all source IPs",
    ],
    ["the blocked line", [], "No rules: all inbound traffic"],
    [
      "its rules",
      [{ cidrBlock: "203.0.113.0/24", description: "office" }],
      "203.0.113.0/24",
    ],
  ] as const)(
    "draws the clear-only view below Scale with %s, as the page does",
    async (_, rules, text) => {
      workspacePlan.plan = "pro";
      const service = svc({
        url: "https://app.onbex.co",
        ipAllowListEntries: [...rules],
      });
      serverState.service = service;
      const page = renderSettings();
      await sectionHrefs();
      const networking = document.getElementById("networking") as HTMLElement;
      expect(networking).toHaveTextContent(text);
      expect(
        within(networking).queryByRole("textbox", {
          name: /^CIDR block for rule/,
        }),
      ).toBeNull();
      page.unmount();

      const { container } = frameRegions(service);
      const frame = container.querySelector(
        '[data-skeleton-region="networking"]',
      ) as HTMLElement;
      const view = frame.querySelector('[data-preview="ip-rules-clear-only"]');
      expect(view).not.toBeNull();
      expect(
        frame.querySelector('[data-preview="ip-rules-editor"]'),
      ).toBeNull();
      // Its copy is reserved, invisible, at the ready line's wrap.
      expect(view?.querySelector(".invisible")).toHaveTextContent(
        "Inbound IP rules for web services and static sites require the Scale plan",
      );
      expect(view).toHaveTextContent(text);
    },
  );
});

describe("ServiceSettingsPage", () => {
  it("links every visible repo-backed web-service section in page order", async () => {
    serverState.service = svc({
      repo: "https://github.com/acme/app",
      runtime: "node",
      builder: "native",
    });
    renderSettings();

    const hrefs = await sectionHrefs();

    expect(hrefs).toEqual([
      "#general",
      "#build",
      "#deploy",
      "#domains",
      "#networking",
      "#edge-caching",
      "#notifications",
      "#health-checks",
      "#maintenance",
      "#delete-or-suspend",
    ]);
    for (const href of hrefs) {
      expect(document.getElementById(href!.slice(1))).toBeInTheDocument();
    }
  });

  // w6/m46 t002/t006. A private service (and a worker) is never served at a
  // public host: bex-api refuses a custom domain on one and the operator never
  // builds it an Ingress. Offering the card would be an Add button that can
  // only fail, and the platform-subdomain toggle folded into it read "Enabled"
  // with a live `.onbex.co` link — the UI agreeing with the very bug this
  // milestone fixed.
  it.each(["private_service", "background_worker"])(
    "offers no custom-domain or platform-subdomain settings to a %s",
    async (type) => {
      serverState.service = svc({ type, url: null });
      renderSettings();

      const hrefs = await sectionHrefs();

      expect(hrefs).not.toContain("#domains");
      expect(hrefs).not.toContain("#networking");
      expect(document.getElementById("networking")).toBeNull();
      expect(document.getElementById("domains")).toBeNull();
      expect(
        screen.queryByText("Platform Subdomain", { exact: false }),
      ).toBeNull();
    },
  );

  // w8/406: Render gives a private service only its default TCP check, so a
  // Health Check Path is a web-service setting; bex-api refuses one elsewhere.
  it("offers no Health Check Path to a private service, and keeps it for a web service", async () => {
    serverState.service = svc({ type: "private_service", url: null });
    const page = renderSettings();

    expect(await sectionHrefs()).not.toContain("#health-checks");
    expect(document.getElementById("health-checks")).toBeNull();
    expect(screen.queryByText("Health Check Path")).toBeNull();
    page.unmount();

    serverState.service = svc({ healthCheckPath: "/healthz" });
    renderSettings();

    expect(await sectionHrefs()).toContain("#health-checks");
    expect(
      within(document.getElementById("health-checks")!).getByText(
        "Health Check Path",
      ),
    ).toBeInTheDocument();
  });

  // Edge caching is web_service only: bex-api's setCacheProfile refuses every
  // other type, so no other type gets the section or its navigation link.
  it.each(["private_service", "background_worker", "cron_job", "static_site"])(
    "offers no Edge Caching section to a %s",
    async (type) => {
      serverState.service = svc({ type, url: null });
      renderSettings();

      expect(await sectionHrefs()).not.toContain("#edge-caching");
      expect(document.getElementById("edge-caching")).toBeNull();
      expect(screen.queryByText("Edge Caching")).toBeNull();
    },
  );

  it("renders the Edge Caching section for a web service", async () => {
    serverState.service = svc({ cacheProfile: "origin-controlled" });
    renderSettings();

    expect(await sectionHrefs()).toContain("#edge-caching");
    const section = document.getElementById("edge-caching")!;
    expect(
      within(section).getByRole("combobox", { name: "Cacheable File Types" }),
    ).toHaveTextContent(/^Common static files$/);
    expect(section).toHaveTextContent("Last purgedNeverPurge cache");
  });

  // Render's Settings has no Runtime row: a runtime changes through Build ›
  // Source › Edit, whose Update Source dialog asks for it (w4/851). Branch is
  // followed by Root Directory on every type, and nothing on the page is a
  // Runtime picker until that dialog opens.
  it.each([
    ["web service", { runtime: "python", builder: "native" }],
    [
      "private service",
      { type: "private_service", runtime: "node", builder: "native" },
    ],
    [
      "background worker",
      { type: "background_worker", runtime: "docker", builder: "dockerfile" },
    ],
    [
      "cron job",
      {
        type: "cron_job",
        schedule: "0 * * * *",
        runtime: "go",
        builder: "native",
      },
    ],
    ["static site", { type: "static_site", runtime: null, builder: null }],
  ] as const)("draws no Runtime row for a %s", async (_, overrides) => {
    serverState.service = svc({
      url: null,
      repo: "https://github.com/acme/app",
      ...overrides,
    });
    renderSettings();

    expect(await sectionHrefs()).not.toContain("#runtime");
    expect(screen.queryByRole("combobox", { name: "Runtime" })).toBeNull();
    const branch = document.querySelector('[data-slot="branch-row"]')!;
    expect(branch.nextElementSibling).toHaveTextContent(/^Root Directory/);
  });

  // w3-routine/241: Render's page has one Build section whose first row is
  // Source ("The build source for your <type>", the repository with Edit).
  describe("one Build section, Source first (w3-routine/241)", () => {
    function headings(): string[] {
      return screen
        .getAllByRole("heading", { level: 2 })
        .map((heading) => heading.textContent ?? "");
    }

    it.each([
      [
        "web service",
        { runtime: "node", builder: "native" },
        "The build source for your Web Service",
      ],
      [
        "static site",
        { type: "static_site", runtime: null, builder: null },
        "The build source for your Static Site",
      ],
      [
        "cron job",
        {
          type: "cron_job",
          url: null,
          schedule: "*/15 * * * *",
          command: "node cron.js",
          runtime: "node",
          builder: "native",
        },
        "The build source for your Cron Job",
      ],
    ] as const)(
      "draws a repo-backed %s's Source as the first row of its one Build section",
      async (_, overrides, help) => {
        serverState.service = svc({
          repo: "https://github.com/acme/app",
          branch: "release",
          ...overrides,
        });
        renderSettings();

        const navigation = await screen.findByRole("navigation", {
          name: "Settings sections",
        });
        expect(headings().filter((text) => text === "Build")).toHaveLength(1);
        const build = document.getElementById("build")!;
        expect(
          within(build).getByRole("heading", { level: 2, name: "Build" }),
        ).toBeInTheDocument();
        const content = build.querySelector('[data-slot="card-content"]')!;
        const source = content.firstElementChild as HTMLElement;
        expect(source.id).toBe("source");
        expect(source).toHaveTextContent("Source");
        expect(source).toHaveTextContent(help);
        expect(within(source).getByText(/acme \/ app/)).toBeInTheDocument();
        expect(
          within(source).getByRole("button", { name: "Edit" }),
        ).toBeInTheDocument();
        expect(source.nextElementSibling).toHaveTextContent("Branchrelease");
        // No Source card of its own, and the index names no section twice.
        expect(document.querySelector("section#source")).toBeNull();
        const labels = within(navigation)
          .getAllByRole("link")
          .map((link) => link.textContent);
        expect(new Set(labels).size).toBe(labels.length);
      },
    );

    it("names a cron job's Build section by its heading, its Deploy beside it", async () => {
      serverState.service = svc({
        type: "cron_job",
        url: null,
        repo: "https://github.com/acme/app",
        schedule: "*/15 * * * *",
        command: "node cron.js",
        runtime: "node",
        builder: "native",
      });
      renderSettings();

      const navigation = await screen.findByRole("navigation", {
        name: "Settings sections",
      });
      expect(
        within(navigation)
          .getAllByRole("link")
          .slice(0, 4)
          .map((link) => [link.getAttribute("href"), link.textContent]),
      ).toEqual([
        ["#general", "General"],
        ["#compute", "Compute"],
        ["#build", "Build"],
        ["#deploy", "Deploy"],
      ]);
    });

    it("keeps an image-backed service's Image section, with no Build", async () => {
      serverState.service = svc({
        repo: null,
        runtime: "image",
        imagePath: "docker.io/acme/app:1",
      });
      renderSettings();

      await sectionHrefs();
      expect(headings().filter((text) => text === "Image")).toHaveLength(1);
      expect(headings()).not.toContain("Build");
      const source = document.getElementById("source")!;
      expect(source.tagName).toBe("SECTION");
      expect(
        within(source).getByText("Source", { selector: "dt" }),
      ).toBeInTheDocument();
      expect(
        within(source).getByText("Credential", { selector: "dt" }),
      ).toBeInTheDocument();
    });

    // Anchors from before w1/m1125 name rows now inside a section: #source
    // and #registry-credential in Build, #danger-zone and #suspend in "Delete
    // or suspend" (the header's suspended notice links #suspend). #deploy,
    // the header's Auto-Deploy Settings button (w35/m1083), is a section of
    // its own. Each renders only once the service read lands.
    it.each([
      ["source", "#build #source"],
      ["registry-credential", "#build #registry-credential"],
      ["deploy", "section#deploy"],
      ["danger-zone", "#delete-or-suspend #danger-zone"],
      ["suspend", "#delete-or-suspend #suspend"],
    ])(
      "scrolls a repo-backed Docker service's #%s to %s",
      async (hash, selector) => {
        const { scroll } = await loadAtHash(
          hash,
          svc({
            repo: "https://github.com/acme/app",
            runtime: "docker",
            builder: "dockerfile",
          }),
        );

        await waitFor(() => {
          const target = document.querySelector(selector);
          expect(target).not.toBeNull();
          expect(scroll.mock.contexts).toContain(target);
        });
      },
    );

    // A native build has no Registry Credential row: the old anchor lands on
    // the Build section it lived in.
    it("scrolls a native service's #registry-credential to its Build section", async () => {
      const { scroll } = await loadAtHash(
        "registry-credential",
        svc({
          repo: "https://github.com/acme/app",
          runtime: "node",
          builder: "native",
        }),
      );

      await waitFor(() =>
        expect(scroll.mock.contexts).toContain(
          document.querySelector("section#build"),
        ),
      );
      expect(document.getElementById("registry-credential")).toBeNull();
    });
  });

  // static_site is the other publicly-routed type and has no coverage of this
  // gate; web_service's is the full-href-list assertion above.
  it("still offers custom domains and networking to a static site", async () => {
    serverState.service = svc({ type: "static_site", repo: null });
    renderSettings();

    expect(await sectionHrefs()).toEqual(
      expect.arrayContaining(["#domains", "#networking"]),
    );
    expect(document.getElementById("domains")).toBeInTheDocument();
    expect(document.getElementById("networking")).toBeInTheDocument();
  });

  it("keeps the section navigation free of unavailable cron-service links", async () => {
    serverState.service = svc({
      type: "cron_job",
      url: null,
      repo: null,
      schedule: "*/15 * * * *",
      command: "npm run send-nightly-report",
    });
    renderSettings();

    const hrefs = await sectionHrefs();

    expect(hrefs).toEqual([
      "#general",
      "#compute",
      "#source",
      "#deploy",
      "#notifications",
      "#delete-or-suspend",
    ]);
    for (const href of hrefs) {
      expect(document.getElementById(href!.slice(1))).toBeInTheDocument();
    }
  });

  it("shows the mutable Service Name while making the immutable id explicit", async () => {
    serverState.service = svc({
      id: "stable-service-id",
      name: "Customer API",
      displayName: "Customer API",
    });
    renderSettings("stable-service-id");

    expect(await screen.findByText("Service Name")).toBeInTheDocument();
    expect(screen.getByRole("textbox", { name: "Service Name" })).toHaveValue(
      "Customer API",
    );
    expect(
      screen.getByText(
        "The service ID remains stable-service-id; URLs and infrastructure do not change.",
      ),
    ).toBeInTheDocument();
  });

  it("shows Custom Domains, no instance stepper (moved to Scaling, w7/m43), and only the image Deploy card, for a web service", async () => {
    serverState.service = svc({ type: "web_service" });
    renderSettings();

    expect(
      await screen.findByText("Custom Domains", { selector: ":not(a)" }),
    ).toBeInTheDocument();
    // Manual instance count lives on the Scaling tab beside autoscaling
    // (w7/m43 — Render's placement; supersedes the w5/m16 Settings stepper).
    expect(screen.queryByText("Instance count")).not.toBeInTheDocument();
    expect(
      screen.getByText("Deploy Hook", { selector: ":not(a)" }),
    ).toBeInTheDocument();
    expect(
      screen.getByText("Maintenance Mode", { selector: ":not(a)" }),
    ).toBeInTheDocument();
    // An image-backed service has no Build & Deploy: its Deploy card stands
    // alone (w4/m166, w5/m124).
    expect(
      screen.getByText("Deploy", { selector: ":not(a)" }),
    ).toBeInTheDocument();
    expect(
      screen.queryByText("Build", {
        selector: '#build [data-slot="card-title"]',
      }),
    ).toBeNull();
  });

  it.each(["web_service", "private_service", "background_worker"] as const)(
    "lets an image-backed %s edit its Docker Command (w4/m166)",
    async (type) => {
      serverState.service = svc({
        type,
        repo: null,
        startCommand: "/http-echo -text=hello",
      });
      renderSettings();

      expect(await sectionHrefs()).toContain("#deploy");
      expect(await screen.findByText("Docker Command")).toBeInTheDocument();
      expect(
        screen.getByDisplayValue("/http-echo -text=hello"),
      ).toBeInTheDocument();
      expect(
        screen.getByRole("button", { name: "Edit Docker Command" }),
      ).toBeInTheDocument();
    },
  );

  // w2/m262 t003: a service linked to a build source builds nothing of its
  // own: its Deploy card asks for a Start Command when the source is native,
  // and the source, not the service, holds the registry credential.
  it("gives a service linked to a native build source a Start Command and no registry section", async () => {
    linkedSourceState.source = {
      id: "bds-1",
      name: "Mono",
      source: "https://github.com/acme/mono",
      kind: "git",
      nativeRuntime: "node",
    };
    serverState.service = svc({
      repo: null,
      buildSourceId: "bds-1",
      startCommand: "npm start",
    });
    renderSettings();

    const hrefs = await sectionHrefs();
    expect(hrefs).toContain("#deploy");
    expect(hrefs).not.toContain("#registry-credential");
    expect(await screen.findByText("Start Command")).toBeInTheDocument();
    expect(screen.queryByText("Docker Command")).toBeNull();
  });

  // w5/m124: an image service's one Deploy card holds the Pre-Deploy Command,
  // its Docker Command and the Deploy Hook, as a repo service's does, with no
  // Auto-Deploy (there is no git push to follow) and no second hook card.
  it("gives an image-backed service the repo Deploy card, without Auto-Deploy", async () => {
    serverState.service = svc({
      repo: null,
      // Paid, so the commands are editable; the fixture's null plan is an
      // untiered service, whose Pre-Deploy row locks (see below).
      plan: "starter",
      preDeployCommand: "npm run migrate",
    });
    renderSettings();

    await screen.findByText("Docker Command");
    const deploy = within(document.getElementById("deploy") as HTMLElement);
    expect(deploy.getByDisplayValue("npm run migrate")).toBeInTheDocument();
    expect(
      deploy.getByRole("button", { name: "Edit Pre-Deploy Command" }),
    ).toBeInTheDocument();
    expect(
      deploy.getByRole("button", { name: "Edit Docker Command" }),
    ).toBeInTheDocument();
    expect(deploy.getByText("Deploy Hook")).toBeInTheDocument();
    expect(deploy.queryByText("Auto-Deploy")).toBeNull();
    expect(document.getElementById("deploy-hook")).toBeNull();
    expect(await sectionHrefs()).not.toContain("#deploy-hook");
  });

  // w4/548: an image service that has never gone live has no instances to
  // replace when its command changes.
  it("tells a never-live image service that nothing is serving yet", async () => {
    const user = userEvent.setup();
    serverState.service = svc({
      repo: null,
      revision: "",
      startCommand: "./serve",
    });
    renderSettings();

    await user.click(
      await screen.findByRole("button", { name: "Edit Docker Command" }),
    );
    await user.type(screen.getByDisplayValue("./serve"), "2");
    await user.click(screen.getByRole("button", { name: "Save changes" }));
    const dialog = await screen.findByRole("alertdialog");
    expect(dialog).toHaveTextContent(
      "Nothing is serving yet — it goes live when a deploy succeeds.",
    );
    expect(dialog).not.toHaveTextContent("old instances are replaced");
  });

  describe("Log Stream (w6/267)", () => {
    it("has no Log Stream section in a Hobby workspace", async () => {
      serverState.service = svc({});
      renderSettings();

      expect(await sectionHrefs()).not.toContain("#service-log-stream");
      expect(document.getElementById("service-log-stream")).toBeNull();
    });

    it("shows a Pro workspace's service the default destination after Notifications", async () => {
      logStreamState.eligibility = { canDrop: true, canRedirect: false };
      logStreamState.defaultStream = {
        endpoint: "logs.example.com:514",
        preview: "send",
        hasToken: true,
      };
      serverState.service = svc({});
      renderSettings();

      const hrefs = await sectionHrefs();
      expect(hrefs.indexOf("#service-log-stream")).toBe(
        hrefs.indexOf("#notifications") + 1,
      );
      expect(
        await screen.findByTestId("service-logstream-endpoint"),
      ).toHaveTextContent("logs.example.com:514");
      expect(screen.getByTestId("service-logstream-token")).toHaveTextContent(
        "••••••",
      );
      expect(
        screen.getByRole("link", { name: "Set by workspace default" }),
      ).toHaveAttribute("href", "/observability#log-streams");
    });

    it("shows an override, and a drop as excluded with no token", async () => {
      logStreamState.eligibility = { canDrop: true, canRedirect: true };
      logStreamState.overrides = [
        {
          resourceId: "app",
          setting: "drop",
          endpoint: "",
          hasToken: false,
          resource: { id: "app", name: "app", type: "SERVER", subtype: "web" },
        },
      ];
      serverState.service = svc({});
      renderSettings();

      expect(
        await screen.findByTestId("service-logstream-endpoint"),
      ).toHaveTextContent("None - Exclude logs");
      expect(screen.queryByTestId("service-logstream-token")).toBeNull();
      expect(
        screen.getByRole("link", { name: "Overrides workspace default" }),
      ).toBeInTheDocument();
    });

    it("opens Override on Scale with the forward choice, and disables Reset without an override", async () => {
      logStreamState.eligibility = { canDrop: true, canRedirect: true };
      serverState.service = svc({});
      const user = userEvent.setup();
      renderSettings();

      await user.click(
        await screen.findByRole("button", {
          name: "Override service log stream",
        }),
      );
      expect(
        screen.getByRole("menuitem", { name: "Reset to default" }),
      ).toHaveAttribute("aria-disabled", "true");
      await user.click(screen.getByRole("menuitem", { name: "Override" }));

      expect(
        await screen.findByRole("heading", {
          name: "Override default log stream",
        }),
      ).toBeInTheDocument();
      expect(
        screen.getByLabelText("Forward to a different destination"),
      ).toBeChecked();
      // The service is fixed: the dialog does not ask which one.
      expect(screen.queryByLabelText("Service")).toBeNull();
    });
  });

  // Render's Log Stream comes after Notifications on a server's page, before
  // them on a cron job's, and not at all on a static site's (w1/m1125).
  it.each([
    [
      "web_service",
      {},
      ["#notifications", "#service-log-stream", "#health-checks"],
    ],
    [
      "cron_job",
      { url: null, schedule: "*/15 * * * *", command: "node cron.js" },
      ["#deploy", "#service-log-stream", "#notifications"],
    ],
  ] as const)(
    "places a %s's Log Stream as Render does",
    async (type, overrides, around) => {
      logStreamState.eligibility = { canDrop: true, canRedirect: false };
      serverState.service = svc({ type, ...overrides });
      renderSettings();

      const hrefs = await waitFor(async () => {
        const links = await sectionHrefs();
        expect(links).toContain("#service-log-stream");
        return links;
      });
      const start = hrefs.indexOf(around[0]);
      expect(hrefs.slice(start, start + around.length)).toEqual(around);
    },
  );

  it("gives a static site no Log Stream section, as on Render", async () => {
    logStreamState.eligibility = { canDrop: true, canRedirect: true };
    serverState.service = svc({
      type: "static_site",
      repo: "https://github.com/acme/docs",
    });
    renderSettings();

    expect(await sectionHrefs()).not.toContain("#service-log-stream");
    expect(document.getElementById("service-log-stream")).toBeNull();
  });

  // Render's last section: "Delete or suspend", a bare button group, Delete
  // <Type> then Suspend <Type> (Resume <Type> while suspended), with no card,
  // heading or sentence; only the index names it (w1/m1200).
  it.each([
    ["a running", false, "Suspend Web Service"],
    ["a suspended", true, "Resume Web Service"],
  ])(
    "ends %s service's page with Render's Delete or suspend buttons, delete first",
    async (_, suspended, verb) => {
      serverState.service = svc({ suspended });
      renderSettings();

      const navigation = await screen.findByRole("navigation", {
        name: "Settings sections",
      });
      const links = within(navigation).getAllByRole("link");
      expect(links.at(-1)).toHaveAttribute("href", "#delete-or-suspend");
      expect(links.at(-1)).toHaveTextContent("Delete or suspend");
      const section = document.getElementById("delete-or-suspend")!;
      expect(section.querySelector('[data-slot="card"]')).toBeNull();
      expect(within(section).queryByRole("heading")).toBeNull();
      const group = section.querySelector<HTMLElement>(
        '[data-slot="delete-or-suspend"]',
      )!;
      expect(group).toHaveClass("inline-flex", "flex-wrap", "gap-4");
      expect([...group.children].map((child) => child.id)).toEqual([
        "danger-zone",
        "suspend",
      ]);
      expect(
        within(group)
          .getAllByRole("button")
          .map((b) => b.textContent),
      ).toEqual(["Delete Web Service", verb]);
      // Nothing but the two buttons: no sentence beside them.
      expect(group.textContent).toBe(`Delete Web Service${verb}`);
    },
  );

  it("names each type in its Delete and Suspend buttons", async () => {
    serverState.service = svc({
      type: "background_worker",
      url: null,
    });
    renderSettings();

    expect(
      await screen.findByRole("button", { name: "Delete Background Worker" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Suspend Background Worker" }),
    ).toBeInTheDocument();
  });

  it("gives a repo-backed service no separate image Deploy card", async () => {
    serverState.service = svc({
      repo: "https://github.com/acme/app",
      runtime: "docker",
      builder: "dockerfile",
    });
    renderSettings();

    // Its Docker Command lives in Build & Deploy: exactly one editor.
    expect(
      await screen.findAllByRole("button", { name: "Edit Docker Command" }),
    ).toHaveLength(1);
  });

  // Settings IA alignment with Render's section layout (w5/m52). Where
  // Render's General card has Region, it names the data center the API
  // answers (ADR128, w10/m1021).
  it("titles the first card 'General' with a read-only Data center row", async () => {
    serverState.service = svc({
      region: "oregon",
      dataCenter: { id: "fsn1", name: "Falkenstein, Germany" },
    });
    renderSettings();

    expect(
      await screen.findByText("General", { selector: ":not(a)" }),
    ).toBeInTheDocument();
    const dataCenter = screen.getByRole("textbox", { name: "Data center" });
    expect(dataCenter).toHaveValue("Falkenstein, Germany");
    expect(dataCenter).toBeDisabled();
    expect(
      screen.queryByRole("textbox", { name: "Region" }),
    ).not.toBeInTheDocument();
    expect(screen.queryByDisplayValue(/oregon/i)).not.toBeInTheDocument();
  });

  it("names fsn1 in English and Japanese", async () => {
    serverState.service = svc({
      dataCenter: { id: "fsn1", name: "Falkenstein, Germany" },
    });
    const { unmount } = renderSettings();
    expect(
      await screen.findByRole("textbox", { name: "Data center" }),
    ).toHaveValue("Falkenstein, Germany");
    unmount();

    await ensureLanguage("ja");

    await i18n.changeLanguage("ja");
    try {
      renderSettings();
      expect(
        await screen.findByRole("textbox", { name: "データセンター" }),
      ).toHaveValue("ファルケンシュタイン（ドイツ）");
    } finally {
      await i18n.changeLanguage("en");
    }
  });

  it("shows the API's name for a data center it does not know", async () => {
    serverState.service = svc({
      dataCenter: { id: "xyz9", name: "Elsewhere, Mars" },
    });
    renderSettings();
    expect(
      await screen.findByRole("textbox", { name: "Data center" }),
    ).toHaveValue("Elsewhere, Mars");
  });

  // A static site runs in the data center too, so its General card names it
  // where Render's static Settings omit Region (w5/m57/t003).
  it("shows a static site's Data center row", async () => {
    serverState.service = svc({
      type: "static_site",
      repo: null,
      dataCenter: { id: "fsn1", name: "Falkenstein, Germany" },
    });
    renderSettings();
    expect(
      await screen.findByRole("textbox", { name: "Data center" }),
    ).toHaveValue("Falkenstein, Germany");
  });

  it("hides the Data center row when the API answers none", async () => {
    serverState.service = svc({ region: "oregon", dataCenter: null });
    renderSettings();

    await screen.findByText("General", { selector: ":not(a)" });
    expect(
      screen.queryByRole("textbox", { name: "Data center" }),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole("textbox", { name: "Region" }),
    ).not.toBeInTheDocument();
  });

  it("splits Build and Deploy into separate cards for a repo-backed service", async () => {
    serverState.service = svc({
      repo: "https://github.com/acme/app",
      runtime: "node",
      builder: "native",
    });
    renderSettings();

    expect(
      await screen.findByText("Build", {
        selector: '#build [data-slot="card-title"]',
      }),
    ).toBeInTheDocument();
    expect(
      screen.getByText("Deploy", { selector: ":not(a)" }),
    ).toBeInTheDocument();
    // Deploy Hook is embedded in the Deploy card (not a standalone card).
    expect(
      screen.getByText("Deploy Hook", { selector: ":not(a)" }),
    ).toBeInTheDocument();
  });

  it("folds the Platform Subdomain toggle into the Custom Domains card", async () => {
    serverState.service = svc({ type: "web_service" });
    renderSettings();

    expect(
      await screen.findByText("Custom Domains", { selector: ":not(a)" }),
    ).toBeInTheDocument();
    expect(screen.getByText("Platform Subdomain")).toBeInTheDocument();
  });

  it("shows no instance count and no Maintenance Mode for a background_worker", async () => {
    serverState.service = svc({ type: "background_worker" });
    renderSettings();

    await screen.findByText("Service Name");
    expect(screen.queryByText("Instance count")).not.toBeInTheDocument();
    expect(
      screen.queryByText("Maintenance Mode", { selector: ":not(a)" }),
    ).not.toBeInTheDocument();
  });

  it("shows a Deploy section (schedule + command), hides Custom Domains and instance count for a cron job", async () => {
    serverState.service = svc({
      type: "cron_job",
      url: null,
      schedule: "*/15 * * * *",
      command: "npm run send-nightly-report",
    });
    renderSettings();

    expect(
      await screen.findByText("Deploy", { selector: ":not(a)" }),
    ).toBeInTheDocument();
    expect(screen.getByRole("textbox", { name: "Schedule" })).toHaveValue(
      "*/15 * * * *",
    );
    expect(screen.getByRole("textbox", { name: "Docker Command" })).toHaveValue(
      "npm run send-nightly-report",
    );
    expect(
      screen.queryByText("Custom Domains", { selector: ":not(a)" }),
    ).not.toBeInTheDocument();
    expect(screen.queryByText("Instance count")).not.toBeInTheDocument();
    expect(screen.queryByText("Max shutdown delay")).not.toBeInTheDocument();
  });

  // w8/m69: a native cron's command is its start command, with no override.
  it("shows a native-runtime cron's start command as its Command", async () => {
    serverState.service = svc({
      type: "cron_job",
      url: null,
      schedule: "*/15 * * * *",
      command: "",
      repo: "https://github.com/acme/reports",
      branch: "main",
      runtime: "node",
      builder: "native",
      startCommand: "[[ 1 = 1 ]] && printf ok",
    });
    renderSettings();

    expect(await screen.findByRole("textbox", { name: "Command" })).toHaveValue(
      "[[ 1 = 1 ]] && printf ok",
    );
  });

  it("exposes Dockerfile Path and Docker Build Context Directory in Build for a Docker repo-backed cron job (w22/m849)", async () => {
    const user = userEvent.setup();
    const service = svc({
      type: "cron_job",
      url: null,
      schedule: "*/15 * * * *",
      command: "npm run send-nightly-report",
      repo: "https://github.com/acme/reports",
      branch: "main",
      runtime: "docker",
      builder: "dockerfile",
      startCommand: "bin/cron",
      dockerfilePath: "docker/Dockerfile.cron",
      dockerContext: "services/cron",
    });
    serverState.service = service;
    renderSettings();

    // Both the cron Deploy section (schedule/command) and Build render.
    expect(
      await screen.findByText("Deploy", { selector: ":not(a)" }),
    ).toBeInTheDocument();
    expect(
      screen.getByText("Build", {
        selector: '#build [data-slot="card-title"]',
      }),
    ).toBeInTheDocument();
    expect(screen.getByText("Auto-Deploy")).toBeInTheDocument();
    // The repo is the Build card's Source row, as on Render (w3-routine/241).
    const sourceRow = document.getElementById("source")!;
    expect(sourceRow.closest("section")?.id).toBe("build");
    expect(
      await within(sourceRow).findByText(/acme \/ reports/),
    ).toBeInTheDocument();
    // Docker repo-backed cron exposes Dockerfile Path + Docker Build Context
    // Directory in Build (keeping Pre-Deploy, Start/Docker Command, and Build
    // Command out of Build), while Deploy shows Docker Command (w22/m849, w35/m935).
    const buildSection = document.getElementById("build")!;
    expect(
      within(buildSection).queryByText("Docker Command"),
    ).not.toBeInTheDocument();
    expect(
      within(buildSection).queryByText("Start Command"),
    ).not.toBeInTheDocument();
    expect(
      within(buildSection).queryByText("Pre-Deploy Command"),
    ).not.toBeInTheDocument();
    expect(
      within(buildSection).queryByText("Build Command"),
    ).not.toBeInTheDocument();
    expect(
      within(document.getElementById("deploy")!).getByRole("textbox", {
        name: "Docker Command",
      }),
    ).toHaveValue("npm run send-nightly-report");
    expect(
      screen.getByRole("textbox", { name: "Dockerfile Path" }),
    ).toHaveValue("docker/Dockerfile.cron");
    expect(
      screen.getByRole("textbox", { name: "Docker Build Context Directory" }),
    ).toHaveValue("services/cron");

    await user.click(
      screen.getByRole("button", { name: "Edit Dockerfile Path" }),
    );
    const dfInput = screen.getByRole("textbox", { name: "Dockerfile Path" });
    await user.clear(dfInput);
    await user.type(dfInput, "Dockerfile.prod");
    await user.click(screen.getByRole("button", { name: "Save changes" }));
    await user.click(
      within(await screen.findByRole("alertdialog")).getByRole("button", {
        name: "Save changes",
      }),
    );
    expect(setDockerfilePath).toHaveBeenCalledWith("app", "Dockerfile.prod");

    await user.click(
      screen.getByRole("button", {
        name: "Edit Docker Build Context Directory",
      }),
    );
    const ctxInput = screen.getByRole("textbox", {
      name: "Docker Build Context Directory",
    });
    await user.clear(ctxInput);
    await user.type(ctxInput, "apps/cron");
    await user.click(screen.getByRole("button", { name: "Save changes" }));
    await user.click(
      within(await screen.findByRole("alertdialog")).getByRole("button", {
        name: "Save changes",
      }),
    );
    expect(setDockerContext).toHaveBeenCalledWith("app", "apps/cron");

    // Pending skeleton matches the ready Build fields for a Docker cron.
    const { container } = render(<ServiceSettingsSkeleton service={service} />);
    const buildRegion = container.querySelector(
      '[data-skeleton-region="build"]',
    );
    expect(buildRegion).toHaveTextContent("Dockerfile Path");
    expect(buildRegion).toHaveTextContent("Docker Build Context Directory");
    expect(
      [
        ...buildRegion!.querySelectorAll(
          '[data-skeleton-row="editable-field"]',
        ),
      ].map((row) => row.textContent),
    ).not.toContainEqual(expect.stringContaining("Build Command"));
  });

  it("exposes editable Build Command in Build for a native repo-backed cron job (w22/m849)", async () => {
    const user = userEvent.setup();
    const service = svc({
      type: "cron_job",
      url: null,
      schedule: "*/15 * * * *",
      command: "",
      repo: "https://github.com/acme/reports",
      branch: "main",
      runtime: "node",
      builder: "native",
      buildCommand: "npm ci",
      startCommand: "node cron.js",
    });
    serverState.service = service;
    renderSettings();

    const buildInput = await screen.findByRole("textbox", {
      name: "Build Command",
    });
    expect(buildInput).toHaveValue("npm ci");
    expect(screen.queryByText("Dockerfile Path")).not.toBeInTheDocument();
    expect(
      screen.queryByText("Docker Build Context Directory"),
    ).not.toBeInTheDocument();
    expect(screen.queryByText("Pre-Deploy Command")).not.toBeInTheDocument();
    expect(screen.queryByText("Start Command")).not.toBeInTheDocument();

    await user.click(
      screen.getByRole("button", { name: "Edit build command" }),
    );
    await user.clear(buildInput);
    await user.type(buildInput, "npm run build:cron");
    await user.click(screen.getByRole("button", { name: "Save changes" }));
    const dialog = await screen.findByRole("alertdialog");
    expect(dialog).toHaveTextContent(
      "Future scheduled runs will use the new build once it succeeds.",
    );
    expect(dialog).not.toHaveTextContent("old instances are replaced");
    await user.click(
      within(dialog).getByRole("button", { name: "Save changes" }),
    );
    expect(setBuildCommand).toHaveBeenCalledWith("app", "npm run build:cron");

    const { container } = render(<ServiceSettingsSkeleton service={service} />);
    const buildRegion = container.querySelector(
      '[data-skeleton-region="build"]',
    );
    expect(buildRegion).toHaveTextContent("Build Command");
    expect(buildRegion).not.toHaveTextContent("Dockerfile Path");
  });

  // w3-routine/264: a cron job's Settings has no Deploy Hook, so its help for a
  // repo whose pushes can't reach bex names the Deploys page's Manual Build.
  it.each([
    [
      "cron_job",
      "or deploy with Manual Build on the Deploys page.",
      "Deploy Hook",
    ],
    ["web_service", "or trigger deploys with the Deploy Hook.", "Manual Build"],
  ])(
    "tells a %s on an unreachable repo to use a control it has, in the page and its loading frame",
    async (type, remedy, absent) => {
      const service = svc({
        type,
        repo: "https://github.com/acme/reports",
        branch: "main",
        runtime: "node",
        builder: "native",
        schedule: type === "cron_job" ? "*/15 * * * *" : null,
        autoDeploy: true,
        autoDeployTrigger: "commit",
        pushDeliveryMethod: "unavailable",
      });
      serverState.service = service;
      const page = renderSettings();
      const hint = await screen.findByText(/^Auto-deploy can't run/);
      expect(hint).toHaveTextContent(remedy);
      expect(hint).not.toHaveTextContent(absent);
      page.unmount();

      render(<ServiceSettingsSkeleton service={service} />);
      const reserved = screen.getByText(/^Auto-deploy can't run/);
      expect(reserved).toHaveTextContent(remedy);
      expect(reserved).not.toHaveTextContent(absent);
    },
  );

  it("exposes editable On/Off Auto-Deploy in Deploy for a Build-Source-linked cron job without repo Build fields (w22/m849)", async () => {
    const user = userEvent.setup();
    linkedSourceState.source = {
      id: "bds-cron",
      name: "Shared Mono",
      source: "https://github.com/acme/mono",
      kind: "git",
      nativeRuntime: "node",
    };
    const service = svc({
      type: "cron_job",
      url: null,
      repo: null,
      buildSourceId: "bds-cron",
      autoDeploy: false,
      autoDeployTrigger: "off",
      schedule: "0 6 * * *",
      command: "node nightly.js",
    });
    serverState.service = service;
    renderSettings();

    const hrefs = await sectionHrefs();
    expect(hrefs).toEqual([
      "#general",
      "#compute",
      "#source",
      "#deploy",
      "#notifications",
      "#delete-or-suspend",
    ]);
    expect(document.getElementById("build")).toBeNull();
    expect(screen.queryByText("Root Directory")).not.toBeInTheDocument();
    expect(screen.queryByText("Build Command")).not.toBeInTheDocument();
    expect(screen.queryByText("Build Filters")).not.toBeInTheDocument();
    expect(screen.queryByText("Pre-Deploy Command")).not.toBeInTheDocument();

    const deploySection = within(document.getElementById("deploy")!);
    expect(
      deploySection.getByText(
        "Automatically deploy this service whenever a new build of the linked Build Source succeeds.",
      ),
    ).toBeInTheDocument();
    const select = deploySection.getByRole("combobox", { name: "Auto-Deploy" });
    expect(select).toHaveTextContent("Off");

    await user.click(
      deploySection.getByRole("button", { name: "Edit Auto-Deploy" }),
    );
    await user.click(select);
    expect(
      screen.getAllByRole("option").map((option) => option.textContent),
    ).toEqual(["On", "Off"]);
    await user.click(screen.getByRole("option", { name: "On" }));
    await user.click(
      deploySection.getByRole("button", { name: "Save changes" }),
    );
    expect(setAutoDeployTrigger).toHaveBeenCalledWith("app", "commit");

    const { container } = render(<ServiceSettingsSkeleton service={service} />);
    const deployRegion = container.querySelector(
      '[data-skeleton-region="deploy"]',
    );
    expect(deployRegion).toHaveTextContent("Auto-Deploy");
    expect(deployRegion).toHaveTextContent(
      "Automatically deploy this service whenever a new build of the linked Build Source succeeds.",
    );
  });

  it("hides command and Dockerfile controls for a git-sourced static site", async () => {
    serverState.service = svc({
      type: "static_site",
      repo: "https://github.com/acme/docs",
      branch: "main",
      runtime: "docker",
      builder: "dockerfile",
      startCommand: "bin/server",
      dockerfilePath: "docker/Dockerfile.static",
      publishPath: "dist",
      routes: [],
      headers: [],
    });
    renderSettings();

    expect(
      await screen.findByText("Build", {
        selector: '#build [data-slot="card-title"]',
      }),
    ).toBeInTheDocument();
    expect(screen.queryByText("Docker Command")).not.toBeInTheDocument();
    expect(screen.queryByText("Dockerfile Path")).not.toBeInTheDocument();
    expect(
      screen.queryByText("Docker Build Context Directory"),
    ).not.toBeInTheDocument();
  });

  // w4/246: a static rebuild publishes a new revision prefix
  // atomically (ADR029) — the drain/replace-instances copy is native-only.
  // w4/548: with no release live yet (no active revision), neither promises
  // a version that keeps serving.
  it.each([
    [
      "static_site",
      "r1",
      "Your site keeps serving its current published version until the new build publishes successfully.",
      "Existing requests will be drained",
    ],
    [
      "web_service",
      "r1",
      "Existing requests will be drained before old instances are replaced.",
      "published version",
    ],
    [
      "static_site",
      "",
      "Your site isn't published yet — it goes live when this build succeeds.",
      "keeps serving",
    ],
    [
      "web_service",
      "",
      "Nothing is serving yet — it goes live when a deploy succeeds.",
      "Existing requests will be drained",
    ],
  ])(
    "describes the %s build-command change accurately (revision %j)",
    async (type, revision, expected, absent) => {
      const user = userEvent.setup();
      serverState.service = svc({
        type,
        revision,
        repo: "https://github.com/acme/site",
        branch: "main",
        runtime: "node",
        builder: "native",
        buildCommand: "npm run build",
        publishPath: type === "static_site" ? "dist" : null,
        routes: [],
        headers: [],
      });
      renderSettings();

      await user.click(
        await screen.findByRole("button", { name: "Edit build command" }),
      );
      const input = screen.getByDisplayValue("npm run build");
      await user.clear(input);
      await user.type(input, "npm run build:v2");
      await user.click(screen.getByRole("button", { name: "Save changes" }));

      const dialog = screen.getByRole("alertdialog");
      expect(within(dialog).getByText(expected, { exact: false })).toBeTruthy();
      expect(
        within(dialog).queryByText(absent, { exact: false }),
      ).not.toBeInTheDocument();
    },
  );

  it("hides the Compute Plan row for a static site (no sized pod, w5/m48)", async () => {
    serverState.service = svc({
      type: "static_site",
      repo: "https://github.com/acme/docs",
      branch: "main",
      publishPath: "dist",
      routes: [],
      headers: [],
    });
    renderSettings();

    expect(await screen.findByText("Publish Directory")).toBeInTheDocument();
    expect(screen.queryByText("Compute Plan")).not.toBeInTheDocument();
  });

  it("keeps the Compute Plan row for a web service (guard against over-gating)", async () => {
    serverState.service = svc();
    renderSettings();

    expect(await screen.findByText("Compute Plan")).toBeInTheDocument();
  });

  // w3/m554: a cron job has no Compute page. Its plan is the Compute section
  // right after General, as on Render's cron Settings (`id="compute"`).
  it("holds a cron job's plan in a Compute section after General, with Edit", async () => {
    serverState.service = svc({
      type: "cron_job",
      url: null,
      schedule: "*/15 * * * *",
      command: "npm run report",
    });
    renderSettings();

    await waitFor(() =>
      expect(document.getElementById("compute")).not.toBeNull(),
    );
    const section = document.getElementById("compute")!;
    expect(section.previousElementSibling?.id).toBe("general");
    expect(
      within(section).getByText("Compute", {
        selector: '[data-slot="card-title"]',
      }),
    ).toBeInTheDocument();
    expect(
      within(section).getByRole("button", { name: "Edit" }),
    ).toBeInTheDocument();
    // General no longer repeats the plan as a row linking to a Compute page.
    expect(screen.queryByText("Compute Plan")).not.toBeInTheDocument();
    expect(document.querySelector('a[href$="/compute"]')).toBeNull();
  });

  it("gives no other type a Compute section on Settings", async () => {
    serverState.service = svc();
    renderSettings();

    expect(await screen.findByText("Compute Plan")).toBeInTheDocument();
    expect(document.getElementById("compute")).toBeNull();
    expect(await sectionHrefs()).not.toContain("#compute");
  });

  // The section waits for the service read, so the router's own hash scroll
  // ran before it existed: the page scrolls it into view once it renders.
  it("scrolls #compute into view once a cron job's section renders", async () => {
    const { scroll, reload } = await loadAtHash(
      "compute",
      svc({
        type: "cron_job",
        url: null,
        schedule: "*/15 * * * *",
        command: "npm run report",
      }),
    );

    await waitFor(() =>
      expect(scroll.mock.contexts).toContain(
        document.getElementById("compute"),
      ),
    );
    const calls = scroll.mock.calls.length;
    act(() => reload());
    // Once: a later render does not pull the page back to the section.
    expect(scroll.mock.calls).toHaveLength(calls);
  });

  // Render puts a static site's Publish Directory in Build, after Build
  // Command (w1/m1200); Settings has no Static Site section, and Redirects/
  // Rewrites and Headers are pages of the service's sidebar (w5/m48).
  it("draws a static site's Publish Directory in Build after Build Command, with no Static Site section", async () => {
    serverState.service = svc({
      type: "static_site",
      repo: "https://github.com/acme/docs",
      branch: "main",
      buildCommand: "npm run build",
      publishPath: "dist",
      routes: [],
      headers: [],
    });
    renderSettings();

    const row = await waitFor(() => {
      const found = document.getElementById("static-site");
      expect(found).not.toBeNull();
      return found!;
    });
    expect(row.tagName).not.toBe("SECTION");
    const build = document.getElementById("build")!;
    expect(build.contains(row)).toBe(true);
    expect(within(row).getByText("Publish Directory")).toBeInTheDocument();
    // Its row follows Build Command's, and Build Filters follow it.
    const text = build.textContent ?? "";
    expect(text.indexOf("Build Command")).toBeLessThan(
      text.indexOf("Publish Directory"),
    );
    expect(text.indexOf("Publish Directory")).toBeLessThan(
      text.indexOf("Build Filters"),
    );
    expect(await sectionHrefs()).not.toContain("#static-site");
    expect(screen.queryByText("Static Site", { selector: "h2" })).toBeNull();
    expect(
      screen.queryByRole("link", { name: "Redirects/Rewrites" }),
    ).toBeNull();
    // The editors themselves are not on Settings.
    expect(screen.queryByText("Add rule")).not.toBeInTheDocument();
    expect(screen.queryByText("Add header")).not.toBeInTheDocument();
  });

  // A direct load in a Pro or Scale workspace: the shell does not know the
  // plan yet, so Log Stream's section appears only once eligibility answers,
  // above Delete or suspend. Scrolling before that would leave the button
  // group pushed below the fold (dev-1 walk, w1/m1200).
  it("waits for Log Stream's place before landing #suspend", async () => {
    workspacePlan.plan = "";
    logStreamState.loading = true;
    const { scroll, reload } = await loadAtHash("suspend", svc());
    await waitFor(() =>
      expect(document.getElementById("suspend")).not.toBeNull(),
    );
    expect(scroll.mock.contexts).not.toContain(
      document.getElementById("suspend"),
    );

    logStreamState.loading = false;
    logStreamState.eligibility = { canDrop: true, canRedirect: true };
    act(() => reload());
    expect(document.getElementById("service-log-stream")).not.toBeNull();
    await waitFor(() =>
      expect(scroll.mock.contexts).toContain(
        document.getElementById("suspend"),
      ),
    );
  });

  it("lands an old #static-site link on the Publish Directory row", async () => {
    const { scroll } = await loadAtHash(
      "static-site",
      svc({
        type: "static_site",
        repo: "https://github.com/acme/docs",
        publishPath: "dist",
      }),
    );

    await waitFor(() =>
      expect(scroll.mock.contexts).toContain(
        document.getElementById("static-site"),
      ),
    );
    expect(document.getElementById("static-site")?.tagName).toBe("DIV");
  });

  // w4/498: an image cron's image was nowhere on the page.
  it("names an image-backed cron job's image in the Source card", async () => {
    serverState.service = svc({
      type: "cron_job",
      url: null,
      repo: null,
      imagePath: "docker.io/library/busybox:1.37",
      schedule: "*/30 * * * *",
      command: "sh -c date",
    });
    renderSettings();

    const sourceCard = await waitFor(() => {
      const el = document.getElementById("source");
      expect(el).not.toBeNull();
      return el!;
    });
    expect(
      within(sourceCard).getByText("docker.io/library/busybox:1.37"),
    ).toBeInTheDocument();
    expect(
      within(sourceCard).getByRole("button", { name: /edit/i }),
    ).toBeInTheDocument();
  });

  it("hides Build & Deploy for an image-backed cron job (nothing to build)", async () => {
    serverState.service = svc({
      type: "cron_job",
      url: null,
      schedule: "*/15 * * * *",
      command: "npm run send-nightly-report",
      repo: null,
    });
    renderSettings();

    expect(
      await screen.findByText("Deploy", { selector: ":not(a)" }),
    ).toBeInTheDocument();
    expect(
      screen.queryByText("Build", {
        selector: '#build [data-slot="card-title"]',
      }),
    ).not.toBeInTheDocument();
    expect(screen.queryByText("Auto-Deploy")).not.toBeInTheDocument();
  });

  it("shows an image service's credential in the Image section as a read-only row", async () => {
    serverState.service = svc({
      repo: null,
      registryCredentialId: "rgc-private",
    });
    renderSettings();

    expect(await screen.findByRole("link", { name: "Image" })).toHaveAttribute(
      "href",
      "#source",
    );
    const image = within(document.getElementById("source")!);
    expect(image.getByText("Image")).toBeInTheDocument();
    expect(
      image.getByText("Credential", { selector: "dt" }),
    ).toBeInTheDocument();
    expect(image.getByText("Private GHCR")).toBeInTheDocument();
    expect(image.queryByRole("combobox")).toBeNull();
    expect(await sectionHrefs()).not.toContain("#registry-credential");
  });

  // Render draws Registry Credential as a row of Build, after Root Directory
  // and before Dockerfile Path, for a Docker build (w1/m1125); the section
  // of its own is gone from the page and its index.
  it("offers registry credential attach as a Build row for a repository Docker build", async () => {
    serverState.service = svc({
      repo: "https://github.com/acme/private-base",
      runtime: "docker",
      builder: "dockerfile",
    });
    renderSettings();

    expect(await sectionHrefs()).not.toContain("#registry-credential");
    const build = document.getElementById("build")!;
    const row = await within(build).findByRole("combobox", {
      name: "Registry Credential",
    });
    const rows = [
      ...build.querySelectorAll<HTMLElement>('[data-slot="card-content"] > *'),
    ];
    const at = (text: string) =>
      rows.findIndex((el) => el.textContent?.startsWith(text));
    const registry = rows.findIndex((el) => el.contains(row));
    expect(rows[registry].id).toBe("registry-credential");
    expect(at("Root Directory")).toBe(registry - 1);
    expect(at("Dockerfile Path")).toBe(registry + 1);
  });

  it.each([
    ["a native repository build", { runtime: "node", builder: "native" }],
    [
      "a Docker build linked to a build source",
      { runtime: "docker", builder: "dockerfile", buildSourceId: "bds-1" },
    ],
  ] as const)("has no registry credential row for %s", async (_, overrides) => {
    serverState.service = svc({
      repo: "https://github.com/acme/native",
      ...overrides,
    });
    renderSettings();

    await sectionHrefs();
    expect(
      screen.queryByRole("combobox", { name: "Registry Credential" }),
    ).not.toBeInTheDocument();
    expect(document.getElementById("registry-credential")).toBeNull();
  });

  it("shows the Build Command row for a native-runtime repo service (w5/m51)", async () => {
    serverState.service = svc({
      repo: "https://github.com/acme/native",
      runtime: "node",
      builder: "native",
      buildCommand: "yarn build",
    });
    renderSettings();

    await screen.findByText("Build", {
      selector: '#build [data-slot="card-title"]',
    });
    expect(screen.getByRole("textbox", { name: "Build Command" })).toHaveValue(
      "yarn build",
    );
  });

  it("hides Build Command for a Docker-runtime repo service, showing Dockerfile Path instead (w5/m51)", async () => {
    serverState.service = svc({
      repo: "https://github.com/acme/dockerized",
      runtime: "docker",
      builder: "dockerfile",
      dockerfilePath: "Dockerfile",
    });
    renderSettings();

    await screen.findByText("Build", {
      selector: '#build [data-slot="card-title"]',
    });
    expect(
      screen.queryByRole("textbox", { name: "Build Command" }),
    ).not.toBeInTheDocument();
    expect(screen.getByText("Dockerfile Path")).toBeInTheDocument();
  });

  it("reads the Docker Build Context Directory back the way the server reports it (w8/m128)", async () => {
    serverState.service = svc({
      repo: "https://github.com/render-examples/twingate-example",
      rootDir: "example-pserv",
      runtime: "docker",
      builder: "dockerfile",
      dockerfilePath: "./Dockerfile",
      dockerContext: ".",
    });
    renderSettings();

    await screen.findByText("Build", {
      selector: '#build [data-slot="card-title"]',
    });
    expect(
      screen.getByRole("textbox", { name: "Docker Build Context Directory" }),
    ).toHaveValue(".");
  });
});

// w4/m727, w37/m889: Render's Settings → General points a Free service at its
// remaining free usage and its Free docs page, under its compute plan, and its
// loading frame reserves the notice's box so General does not grow when the
// page arrives.
describe("Settings → General's free usage notice (w4/m727, w37/m889)", () => {
  const NOTICE =
    "See remaining free usage, or learn about free service limits.";
  const DOCS = "https://bex.co/docs/platform/free-and-plan-limits";
  const usageNotice = () =>
    document.querySelector<HTMLElement>('[data-free-notice="usage"]');

  /** The notice's two links, checked where each one goes. */
  function expectBothLinks(notice: HTMLElement, usage: string, limits: string) {
    expect(within(notice).getByRole("link", { name: usage })).toHaveAttribute(
      "href",
      "/billing#free-usage",
    );
    const docs = within(notice).getByRole("link", { name: limits });
    expect(docs).toHaveAttribute("href", DOCS);
    expect(docs).toHaveAttribute("target", "_blank");
    expect(docs).toHaveAttribute("rel", "noreferrer");
  }

  it("shows under a Free service's plan, linking the Billing page's included usage and the Free docs page", async () => {
    serverState.service = svc({ plan: "free" });
    renderSettings();

    const notice = (
      await screen.findByRole("link", { name: "remaining free usage" })
    ).closest<HTMLElement>('[data-free-notice="usage"]');
    expect(notice).toHaveTextContent(NOTICE);
    expectBothLinks(
      notice as HTMLElement,
      "remaining free usage",
      "free service limits",
    );
  });

  // Render shows the notice with no suspension check (w4/m727), so a Free
  // service suspended by its owner or for spent Free hours keeps both links.
  it.each([
    ["by its owner", { manuallySuspended: true }],
    [
      "for spent Free instance hours",
      {
        billingSuspended: true,
        billingSuspension: "free_tier_usage_exceeded",
      },
    ],
  ])("keeps both links on a Free service suspended %s", async (_, over) => {
    serverState.service = svc({ plan: "free", suspended: true, ...over });
    renderSettings();

    await screen.findByRole("link", { name: "free service limits" });
    const notice = usageNotice() as HTMLElement;
    expect(notice).toHaveTextContent(NOTICE);
    expectBothLinks(notice, "remaining free usage", "free service limits");
  });

  it("links both in every language, the sentence whole around them", async () => {
    const LINKS = {
      en: ["remaining free usage", "free service limits"],
      de: ["verbleibende kostenlose Nutzung", "Limits für kostenlose Dienste"],
      es: ["uso gratuito restante", "límites de los servicios gratuitos"],
      ja: ["残りの無料利用枠", "無料サービスの制限"],
      ko: ["남은 무료 사용량", "무료 서비스 한도"],
      pt: ["uso gratuito restante", "limites dos serviços gratuitos"],
      ru: ["оставшийся бесплатный лимит", "ограничениях бесплатных сервисов"],
      zh: ["剩余免费额度", "免费服务限制"],
    };
    serverState.service = svc({ plan: "free" });
    try {
      for (const [lang, [usage, limits]] of Object.entries(LINKS)) {
        await switchLanguage(lang);
        const { unmount } = renderSettings();
        await screen.findByRole("link", { name: limits });
        const notice = usageNotice() as HTMLElement;
        expectBothLinks(notice, usage, limits);
        expect(notice).toHaveTextContent(
          i18n.t("services.freeUsageNotice", { usage, limits }),
        );
        unmount();
      }
    } finally {
      await i18n.changeLanguage("en");
    }
  }, 60_000);

  it.each([
    ["a paid service", { plan: "starter" }],
    ["an untiered service", { plan: null }],
  ])("is absent for %s", async (_, over) => {
    serverState.service = svc(over);
    renderSettings();

    await screen.findByText("Compute Plan");
    expect(usageNotice()).toBeNull();
    expect(
      screen.queryByRole("link", { name: "free service limits" }),
    ).toBeNull();
  });

  // w5/m928: the notice is about the Free hours the instances use, so it
  // follows the plan they run until the deploy that applies a saved plan.
  it("shows for a paid plan saved on Free-running instances", async () => {
    serverState.service = svc({ plan: "starter", runningPlan: "free" });
    renderSettings();

    expect(
      (
        await screen.findByRole("link", { name: "remaining free usage" })
      ).closest('[data-free-notice="usage"]'),
    ).toHaveTextContent(NOTICE);
  });

  it("is absent for Free saved on paid-running instances", async () => {
    serverState.service = svc({ plan: "free", runningPlan: "starter" });
    renderSettings();

    await screen.findByText("Compute Plan");
    expect(usageNotice()).toBeNull();
  });

  it.each([
    ["free", undefined, 1],
    ["starter", undefined, 0],
    ["starter", "free", 1],
    ["free", "starter", 0],
  ])(
    "its loading frame reserves it on a %s plan running %s",
    (plan, runningPlan, count) => {
      const { container } = render(
        <ServiceSettingsSkeleton service={svc({ plan, runningPlan })} />,
      );
      const general = container.querySelector(
        '[data-skeleton-region="general"]',
      );
      expect(
        general?.querySelectorAll('[data-skeleton-item="free-usage-notice"]'),
      ).toHaveLength(count);
      // Both labels are laid out, so the frame wraps where the notice does.
      if (count) expect(general).toHaveTextContent(NOTICE);
    },
  );
});

// w1/m1124: as on Render, a Free web service spins down after a fixed 15
// minutes without inbound traffic, which is not a setting. General offers no
// idle window on any plan, its loading frame reserves the rows the page
// draws, and no operation the dashboard sends names the retired field or
// mutation.
describe("Settings → General has no idle window (w1/m1124)", () => {
  const FSN1 = { id: "fsn1", name: "Falkenstein, Germany" };

  it.each([
    ["a Free web service", "free"],
    ["an untiered web service", null],
    ["a paid web service", "starter"],
  ])("draws no Idle timeout row for %s", async (_, plan) => {
    serverState.service = svc({ type: "web_service", plan, dataCenter: FSN1 });
    renderSettings();

    await screen.findByText("Compute Plan");
    const general = document.getElementById("general") as HTMLElement;
    expect(within(general).queryByText(/idle timeout/i)).toBeNull();
    expect(within(general).queryByText(/sleep/i)).toBeNull();
    expect(within(general).queryAllByRole("combobox")).toEqual([]);
  });

  it.each([
    ["a Free web service", { plan: "free", dataCenter: FSN1 }],
    ["a paid web service", { plan: "starter", dataCenter: FSN1 }],
    ["a private service", { type: "private_service", url: null }],
    ["a background worker", { type: "background_worker", url: null }],
    [
      "a cron job",
      {
        type: "cron_job",
        url: null,
        schedule: "*/15 * * * *",
        dataCenter: FSN1,
      },
    ],
    ["a static site", { type: "static_site", dataCenter: FSN1 }],
  ] as const)(
    "reserves %s's General rows in its loading frame",
    async (_, over) => {
      const service = svc(over);
      serverState.service = service;
      const page = renderSettings();
      await screen.findByText("Service Name");
      const rows = document.querySelectorAll(
        '#general [data-slot="card-content"] > div > *',
      ).length;
      page.unmount();

      const { container } = render(
        <ServiceSettingsSkeleton service={service} />,
      );
      expect(rows).toBeGreaterThan(1);
      expect(
        container.querySelectorAll(
          '[data-skeleton-region="general"] [data-slot="card-content"] > div > *',
        ),
      ).toHaveLength(rows);
    },
  );

  // w1/284: a client navigation from another service draws the frame before
  // the parent route has read this one, from the route's representative shape.
  // Every service has a data center (ADR128), so that frame reserves the row
  // too; only a Free service's notice, whose plan it cannot know, may still
  // grow the card.
  it.each([
    [
      "a repo-backed web service",
      {
        repo: "https://github.com/acme/app",
        runtime: "node",
        plan: "starter",
        dataCenter: FSN1,
      },
      false,
    ],
    [
      "a static site",
      {
        type: "static_site",
        repo: "https://github.com/acme/site",
        dataCenter: FSN1,
      },
      true,
    ],
  ] as const)(
    "reserves %s's General rows before the service has loaded",
    async (_, over, staticSite) => {
      serverState.service = svc(over);
      const page = renderSettings();
      await screen.findByText("Service Name");
      const rows = [
        ...document.querySelectorAll(
          '#general [data-slot="card-content"] > div > *',
        ),
      ].map((row) => row.textContent);
      page.unmount();

      const { container } = render(
        <ServiceSettingsSkeleton staticSite={staticSite} />,
      );
      const frame = [
        ...container.querySelectorAll(
          '[data-skeleton-region="general"] [data-slot="card-content"] > div > *',
        ),
      ];
      expect(rows).toEqual([
        expect.stringContaining("Service Name"),
        expect.stringContaining("Data center"),
        ...(staticSite ? [] : [expect.stringContaining("Compute Plan")]),
      ]);
      expect(frame).toHaveLength(rows.length);
      expect(frame[1]).toHaveTextContent("Data center");
    },
  );

  it("sends no operation naming the idle window", () => {
    const documents = Object.entries(definitions).filter(([name]) =>
      name.endsWith("Document"),
    );
    expect(documents.map(([name]) => name)).toContain("ServerDocument");
    expect(
      documents
        .filter(([, document]) =>
          /\b(idleTTLSeconds|setIdleTimeout)\b/.test(
            print(document as DocumentNode),
          ),
        )
        .map(([name]) => name),
    ).toEqual([]);
  });
});

// w1/m1128: Render's Settings have no port field and no shutdown delay
// control. A service's port is its PORT variable, the port its image declares
// or the one bex detects, and its shutdown delay is set through the API or
// render.yaml. Neither the page nor its loading frame offers either, for any
// type, and no operation the dashboard sends sets them.
describe("Settings has no Port section and no Max shutdown delay row (w1/m1128)", () => {
  it.each([
    ["a repo-backed web service", { type: "web_service", port: 8080 }],
    ["an image-backed web service", { type: "web_service", port: 80 }],
    ["a web service with a disk", { type: "web_service", hasDisk: true }],
    [
      "a private service",
      {
        type: "private_service",
        url: null,
        port: 5432,
        openPorts: [{ port: 5432, protocol: "TCP" }],
      },
    ],
    ["a background worker", { type: "background_worker", url: null }],
    ["a cron job", { type: "cron_job", url: null, schedule: "*/15 * * * *" }],
    ["a static site", { type: "static_site" }],
  ] satisfies [string, Partial<ServiceView>][])(
    "offers neither on %s's page or frame",
    async (name, over) => {
      const service = svc({
        ...over,
        repo: name.includes("repo") ? "https://github.com/acme/app" : null,
      });
      serverState.service = service;
      const page = renderSettings();

      await screen.findByText("Service Name");
      expect(await sectionHrefs()).not.toContain("#port");
      expect(document.getElementById("port")).toBeNull();
      expect(screen.queryByRole("spinbutton", { name: "Port" })).toBeNull();
      expect(screen.queryByText("Max shutdown delay")).toBeNull();
      expect(
        screen.queryByRole("button", { name: "Edit max shutdown delay" }),
      ).toBeNull();
      page.unmount();

      const { container } = render(
        <ServiceSettingsSkeleton service={service} />,
      );
      expect(
        container.querySelector('[data-skeleton-region="port"]'),
      ).toBeNull();
      expect(container).not.toHaveTextContent("Max shutdown delay");
      expect(container).not.toHaveTextContent(/\$PORT/);
    },
  );

  it("sends no operation that sets a port or a shutdown delay", () => {
    const documents = Object.entries(definitions).filter(([name]) =>
      name.endsWith("Document"),
    );
    expect(documents.map(([name]) => name)).toContain("CreateServiceDocument");
    expect(
      documents
        .filter(([, document]) =>
          /\b(setPort|setMaxShutdownDelay)\b|\$port\b/.test(
            print(document as DocumentNode),
          ),
        )
        .map(([name]) => name),
    ).toEqual([]);
  });
});

// w1/m1126: on a Free web service, Edge Caching and Maintenance Mode are
// Render's paid-only sections (rows dimmed under a footer with the Paid
// badge, Render's sentence and Upgrade), and Pre-Deploy Command is Render's
// locked input. The loading frame draws the same footers where the page does,
// and a paid service's page and frame draw none.
describe("A Free web service's paid-only settings (w1/m1126)", () => {
  const GATED = {
    "edge-caching": "Edge Caching is only available for paid instances.",
    maintenance: "Maintenance mode is only available for paid instances.",
  };
  const REPO = {
    repo: "https://github.com/acme/app",
    branch: "main",
    runtime: "node",
    builder: "native",
  };

  it.each([
    ["Free", "free", true, null],
    // Render locks the row whatever it holds (w1/285).
    ["Free legacy-command", "free", true, "npm run migrate"],
    ["paid", "starter", false, null],
  ])(
    "a %s web service's page and loading frame agree on the gates",
    async (_, plan, gated, preDeployCommand) => {
      const service = svc({ plan, preDeployCommand, ...REPO });
      serverState.service = service;
      const page = renderSettings();
      await screen.findByText("Maintenance Mode", {
        selector: '[data-slot="card-title"]',
      });

      const footers = (root: ParentNode, selector: string) =>
        Object.keys(GATED).map((id) =>
          [
            ...root.querySelectorAll<HTMLElement>(
              `${selector.replace("ID", id)} ${
                root === document
                  ? '[data-paid-only="footer"]'
                  : '[data-skeleton-item="paid-only-footer"]'
              }`,
            ),
          ].map((footer) => [footer.className, footer.textContent]),
        );
      const ready = footers(document, "#ID");
      expect(ready).toEqual(
        Object.values(GATED).map((sentence) =>
          gated ? [[expect.any(String), `Paid${sentence}Upgrade`]] : [],
        ),
      );
      // Each footer's badge is Render's Paid badge.
      for (const footer of document.querySelectorAll(
        '[data-paid-only="footer"]',
      )) {
        expect(footer.querySelector("[data-paid-badge]")).toHaveTextContent(
          "Paid",
        );
      }
      for (const id of Object.keys(GATED)) {
        const body = document.querySelector(
          `#${id} [data-slot="card-content"]`,
        );
        expect(body?.hasAttribute("inert")).toBe(gated);
      }
      // Pre-Deploy Command: the lock and its tooltip instead of a line.
      const deploy = document.getElementById("deploy") as HTMLElement;
      expect(
        within(deploy).queryByRole("button", { name: "Gated feature" }) !==
          null,
      ).toBe(gated);
      expect(
        within(deploy).queryByRole("button", {
          name: "Edit Pre-Deploy Command",
        }) !== null,
      ).toBe(!gated);
      expect(
        within(deploy).getByRole("textbox", { name: "Pre-Deploy Command" }),
      ).toHaveValue(preDeployCommand ?? "");
      page.unmount();

      const { container } = render(
        <ServiceSettingsSkeleton service={service} />,
      );
      expect(footers(container, '[data-skeleton-region="ID"]')).toEqual(ready);
      expect(
        container.querySelector('[data-skeleton-region="deploy"]'),
      ).not.toHaveTextContent(/paid/i);
    },
  );
});

// An untiered service is not paid either: bex-api's PaidPlan refuses its
// Pre-Deploy command exactly as Free's ("An empty tier is the free tier"),
// so Settings gates the row for both spellings of the omitted plan — null
// (GraphQL) and "" (bex-api's REST spelling) — in the page and its frame.
describe("An untiered web service's Pre-Deploy Command (w1/m1126)", () => {
  const REPO = {
    repo: "https://github.com/acme/app",
    branch: "main",
    runtime: "node",
    builder: "native",
  };

  it.each([
    ["graphql-null", null],
    ["rest-empty", ""],
  ])(
    "locks Pre-Deploy on an untiered (%s) service, page and frame alike",
    async (_, plan) => {
      const service = svc({ plan, ...REPO });
      serverState.service = service;
      const page = renderSettings();
      await screen.findByText("Maintenance Mode", {
        selector: '[data-slot="card-title"]',
      });

      const deploy = document.getElementById("deploy") as HTMLElement;
      expect(
        within(deploy).getByRole("button", { name: "Gated feature" }),
      ).toBeInTheDocument();
      expect(
        within(deploy).queryByRole("button", {
          name: "Edit Pre-Deploy Command",
        }),
      ).toBeNull();
      page.unmount();

      const { container } = render(
        <ServiceSettingsSkeleton service={service} />,
      );
      // The frame's rows are aria-hidden reserves: a locked row draws the
      // touch spacer where its pencil skeleton would sit.
      const frameRow = [
        ...container.querySelectorAll<HTMLElement>(
          '[data-skeleton-region="deploy"] [data-skeleton-row="editable-field"]',
        ),
      ].find((row) => row.textContent?.includes("Pre-Deploy Command"));
      expect(frameRow).toBeDefined();
      expect(frameRow?.querySelector("[data-touch-spacer]")).not.toBeNull();
    },
  );
});

// w3-routine/268: while a deploy already carries the saved compute plan, the Edge
// Caching card and its loading frame say so instead of naming the next deploy.
describe("ServiceSettingsPage edge caching while a deploy applies the plan (w3-routine/268)", () => {
  const cases = [
    {
      change: "upgrade",
      over: {
        plan: "starter",
        runningPlan: "free",
        cacheProfile: "no-cache",
        savedCacheProfile: "origin-controlled",
      },
      applying:
        "Takes effect when the current deploy finishes and activates the paid compute plan.",
      waiting:
        "Takes effect after your next deploy activates the paid compute plan.",
    },
    {
      change: "downgrade",
      over: {
        plan: "free",
        runningPlan: "starter",
        cacheProfile: "origin-controlled",
        savedCacheProfile: "no-cache",
      },
      applying:
        "Edge caching remains active until the current deploy finishes and applies the Free plan.",
      waiting:
        "Edge caching remains active until your next deploy applies the Free plan.",
    },
  ].flatMap(({ change, over, applying, waiting }) => [
    { change, over, flag: true, text: applying },
    { change, over, flag: false, text: waiting },
  ]);

  it.each(cases)(
    "$change with undeployedChangesApplying=$flag",
    async ({ over, flag, text }) => {
      const service = svc({
        type: "web_service",
        ...over,
        undeployedChanges: true,
        undeployedChangesApplying: flag,
      });
      const { container, unmount } = render(
        <ServiceSettingsSkeleton service={service} />,
      );
      expect(container).toHaveTextContent(text);
      unmount();

      serverState.service = service;
      renderSettings();
      expect(await screen.findByText(text)).toBeInTheDocument();
    },
  );
});

// w3-routine/270: the maintenance mode card and its loading frame do the same.
describe("ServiceSettingsPage maintenance mode while a deploy applies the plan (w3-routine/270)", () => {
  const applying =
    "This service still runs Free. You can turn on maintenance mode when the current deploy finishes.";
  const waiting =
    "This service still runs Free. Deploy it to apply its saved compute plan, then turn on maintenance mode.";

  it.each([
    { flag: true, text: applying, other: waiting },
    { flag: false, text: waiting, other: applying },
  ])(
    "upgrade with undeployedChangesApplying=$flag",
    async ({ flag, text, other }) => {
      const service = svc({
        type: "web_service",
        plan: "starter",
        runningPlan: "free",
        undeployedChanges: true,
        undeployedChangesApplying: flag,
      });
      const { container, unmount } = render(
        <ServiceSettingsSkeleton service={service} />,
      );
      expect(container).toHaveTextContent(text);
      expect(container).not.toHaveTextContent(other);
      unmount();

      serverState.service = service;
      renderSettings();
      expect(await screen.findByText(text)).toBeInTheDocument();
      expect(screen.queryByText(other)).not.toBeInTheDocument();
      expect(
        screen.getByRole("switch", { name: /maintenance mode/i }),
      ).toBeDisabled();
    },
  );
});
