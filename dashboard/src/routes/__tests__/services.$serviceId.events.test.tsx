import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { act, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { press } from "@/test/press";
import {
  RouterProvider,
  createRouter,
  createRootRoute,
  createRoute,
  createMemoryHistory,
  type AnyRouter,
} from "@tanstack/react-router";
import { ServiceEventsPage } from "@/features/services/components/service-events-page";
import { parseEventsSearch } from "@/features/events/service-event-catalog";
import { formatDateTime } from "@/common/lib/format";
import i18n, { ensureLanguage } from "@/i18n/init";
import type { UseServerResult } from "@/features/services/hooks/use-server";
import {
  DeployBuildAvailabilityDocument,
  ServiceEventsDocument,
  ServiceInstancesDocument,
} from "@/graphql/definitions";
import { parseLogSearch } from "@/features/logs/lib/log-search";
import {
  instancesFromSearch,
  parseServiceMetricsSearch,
} from "@/features/metrics/lib/metrics-search";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import {
  ACTIVITY_REASON,
  billingCapabilities,
  viewerCapabilities,
} from "@/test/mocks/capabilities";

// The Events tab reads server(id) for the cron-runs section; a null service
// (the common non-cron case) keeps that section out of the way.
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

// w4/561: a move event names its placements from these lists.
const placementState: {
  projects: { id: string; name: string }[];
  environments: Record<string, { id: string; name: string }[]>;
} = { projects: [], environments: {} };
vi.mock("@/features/projects/hooks/use-projects", () => ({
  useProjects: () => ({ projects: placementState.projects }),
}));
vi.mock("@/features/environments/hooks/use-environments", () => ({
  useEnvironments: (projectId: string | null) => ({
    environments: (projectId && placementState.environments[projectId]) || [],
  }),
}));

const instanceTypeNames: Record<string, string> = {
  starter: "Starter",
  standard: "Standard",
};
vi.mock("@/features/services/hooks/use-instance-types", () => ({
  useInstanceTypes: () => ({
    byID: (id: string | null | undefined) =>
      id && instanceTypeNames[id] ? { name: instanceTypeNames[id] } : undefined,
  }),
}));

const buildSourceList: { id: string; name: string }[] = [
  { id: "bds-one", name: "Monorepo" },
  { id: "bds-two", name: "Backend API" },
];
vi.mock("@/features/services/hooks/use-build-sources", () => ({
  useBuildSources: () => ({
    sources: buildSourceList,
    loading: false,
    error: undefined,
  }),
}));

// The members a stored subject resolves to through the roster; any other
// subject reads as itself.
const rosterEmails: Record<string, string> = {
  "usr-viewer": "dev@example.com",
  "usr-carol": "carol@example.com",
};
vi.mock("@/common/hooks/use-workspace-subject-label", () => ({
  useWorkspaceSubjectLabel: (subject: string, known?: string | null) =>
    known || rosterEmails[subject] || subject,
}));

const mockUseQuery = vi.fn();
const rollbackService = vi.fn();
const cancelDeploy = vi.fn();
vi.mock("@apollo/client/react", () => ({
  useQuery: (...args: unknown[]) => mockUseQuery(...args),
  useMutation: vi.fn(),
  useApolloClient: () => ({
    query: vi.fn().mockResolvedValue({
      data: {
        deployActions: [
          {
            action: "cancel_deploy",
            outcome: "allowed",
            reason: null,
            precondition: null,
          },
          {
            action: "rollback",
            outcome: "allowed",
            reason: null,
            precondition: null,
          },
        ],
      },
    }),
  }),
}));

vi.mock("@/features/capabilities/hooks/use-resource-actions", async () => {
  const { mockAllowedResourceActions } =
    await import("@/test/mocks/resource-actions");
  return mockAllowedResourceActions("app");
});

vi.mock("@/features/workspaces/context/hooks", async () => {
  const { mockWorkspaceContext } = await import("@/test/mocks/workspace");
  return mockWorkspaceContext();
});

function deployEvent(over: Record<string, unknown> = {}) {
  return {
    id: "evt-live-001",
    type: "deploy_ended",
    timestamp: "2026-07-14T14:30:00Z",
    cursor: "cursor-live-001",
    details: {
      deployId: "dep-live-001",
      deployStatus: "succeeded",
      preDeployStatus: "",
      actor: "dev@localhost",
      triggeredByUser: "dev@localhost",
      trigger: { manual: true },
    },
    ...over,
  };
}

// A deploy the events feed offers Rollback on: a previous deploy that a newer
// live deploy has since deactivated — never the current live one (w4/051).
function deactivatedDeployEvent() {
  return deployEvent({
    details: {
      deployId: "dep-live-001",
      deployStatus: "deactivated",
      preDeployStatus: "",
      actor: "dev@localhost",
      triggeredByUser: "dev@localhost",
      trigger: { manual: true },
    },
  });
}

// row is one feed event of type at the given hour of a fixed day.
function row(
  id: string,
  type: string,
  hour: number,
  details: Record<string, unknown>,
) {
  return {
    id,
    type,
    timestamp: `2026-08-28T${String(hour).padStart(2, "0")}:00:00Z`,
    cursor: `c-${id}`,
    details,
  };
}

// The route's component reads serviceId via Route.useParams(), so it needs a
// real router context — rebuild it rooted at the events path (mirrors
// services.$serviceId.settings.test.tsx's pattern). The deploys/$deployId
// destination route isn't mounted: TanStack's <Link> renders a real <a href>
// synchronously, so asserting on href proves the row points at the right
// page without the destination page needing to exist in this test; for the
// rollback case we assert the router's own post-navigate location instead
// (useNavigate is real here, not mocked).
function renderEvents(serviceId = "app", viewerEmail?: string) {
  const rootRoute = createRootRoute();
  const eventsRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/services/$serviceId/events",
    // The page now takes serviceId as a prop (shared by the /services and
    // /static route trees, w5/m57); pass the route's own param.
    component: () => <ServiceEventsPage serviceId={serviceId} />,
  });
  const router = createRouter({
    routeTree: rootRoute.addChildren([eventsRoute]),
    history: createMemoryHistory({
      initialEntries: [`/services/${serviceId}/events`],
    }),
    context: {
      client: {} as never,
      // The signed-in viewer, whom a row calls "you".
      session: viewerEmail
        ? ({ identity: { traits: { email: viewerEmail } } } as never)
        : null,
    },
  });
  const result = render(<RouterProvider router={router} />);
  return { router: router as AnyRouter, ...result };
}

beforeEach(async () => {
  mockUseQuery.mockReset();
  rollbackService.mockReset();
  cancelDeploy.mockReset();
  serverState.service = null;
  const { useMutation } = await import("@apollo/client/react");
  vi.mocked(useMutation).mockImplementation((doc: unknown) => {
    // Match by the mutation's own operation name (definitions[0].name.value)
    // rather than call order — robust to the two useMutation calls in
    // ServiceEventsPage being reordered.
    type OpDoc = { definitions?: Array<{ name?: { value?: string } }> };
    const opName = (doc as OpDoc)?.definitions?.[0]?.name?.value;
    if (opName === "RollbackService") {
      return [rollbackService, { loading: false }] as never;
    }
    return [cancelDeploy, { loading: false }] as never;
  });
});

// w9/m621: Render's role table gives the Billing role no "View service
// events"; bex-api refuses the feed to it (can_view_activity). A Viewer reads
// the feed as an Admin does.
describe("ServiceEventsPage per role (w9/m621)", () => {
  const requested = () =>
    mockUseQuery.mock.calls.map(([document]) => document as unknown);

  it("a Billing member sees why, and neither the feed nor its build read is requested", async () => {
    vi.mocked(useCapabilities).mockReturnValue(billingCapabilities());
    mockUseQuery.mockReturnValue({
      data: { serviceEvents: [deployEvent()] },
      loading: false,
      refetch: vi.fn(),
    });

    renderEvents("app");

    expect(await screen.findByText(ACTIVITY_REASON)).toBeInTheDocument();
    expect(screen.getByText("Not available to your role")).toBeInTheDocument();
    expect(screen.queryByRole("link")).not.toBeInTheDocument();
    expect(requested()).not.toContain(ServiceEventsDocument);
    expect(requested()).not.toContain(DeployBuildAvailabilityDocument);
  });

  it("a Viewer reads the feed", async () => {
    vi.mocked(useCapabilities).mockReturnValue(viewerCapabilities());
    mockUseQuery.mockReturnValue({
      data: { serviceEvents: [deployEvent()] },
      loading: false,
      refetch: vi.fn(),
    });

    renderEvents("app");

    expect(await screen.findByRole("link")).toHaveAttribute(
      "href",
      "/services/app/deploys/dep-live-001",
    );
    expect(screen.queryByText(ACTIVITY_REASON)).not.toBeInTheDocument();
    expect(requested()).toContain(ServiceEventsDocument);
  });
});

describe("ServiceEventsPage — deploy rows link to the deploy page (w9/m1/t004)", () => {
  it("links each stored deploy row to its exact deploy page", async () => {
    mockUseQuery.mockReturnValue({
      data: { serviceEvents: [deployEvent()] },
      loading: false,
      refetch: vi.fn(),
    });

    renderEvents("app");

    const link = await screen.findByRole("link");
    expect(link).toHaveAttribute("href", "/services/app/deploys/dep-live-001");
  });

  it("names the actor by the event's own email, not its user id (w4/602)", async () => {
    mockUseQuery.mockReturnValue({
      data: {
        serviceEvents: [
          deployEvent({
            details: {
              deployId: "dep-live-001",
              deployStatus: "succeeded",
              preDeployStatus: "",
              triggeredByUser: "usr-ada",
              trigger: {
                manual: true,
                user: { id: "usr-ada", email: "ada@example.com" },
              },
            },
          }),
        ],
      },
      loading: false,
      refetch: vi.fn(),
    });

    renderEvents("app");

    expect(
      await screen.findByTitle(
        "Manually triggered by ada@example.com via Dashboard",
      ),
    ).toBeInTheDocument();
    expect(screen.queryByText(/usr-ada/)).not.toBeInTheDocument();
  });

  // w1/m648: who acted, with their avatar, as Render's events feed.
  it("shows the actor's uploaded avatar beside their email", async () => {
    mockUseQuery.mockReturnValue({
      data: {
        serviceEvents: [
          deployEvent({
            details: {
              deployId: "dep-live-001",
              deployStatus: "succeeded",
              preDeployStatus: "",
              trigger: {
                manual: true,
                user: {
                  id: "usr-ada",
                  email: "ada@example.com",
                  avatarDownload: {
                    __typename: "PresignedDownload",
                    url: "https://api.bex.test/v1/avatars/k1",
                  },
                },
              },
            },
          }),
        ],
      },
      loading: false,
      refetch: vi.fn(),
    });

    renderEvents("app");

    expect(
      await screen.findByRole("img", {
        name: "User-uploaded Avatar for ada@example.com",
      }),
    ).toHaveAttribute("src", "https://api.bex.test/v1/avatars/k1");
  });

  it("shows a deploy's duration as the Deploys list does (w4/601)", async () => {
    const timed = (id: string, startedAt?: string) =>
      deployEvent({
        id,
        cursor: id,
        details: {
          deployId: `dep-${id}`,
          deployStatus: "succeeded",
          preDeployStatus: "",
          actor: "dev@localhost",
          triggeredByUser: "dev@localhost",
          trigger: { manual: true },
          ...(startedAt ? { startedAt } : {}),
          finishedAt: "2026-11-12T07:22:09.80142Z",
          image: `docker.io/library/nginx:${id}`,
        },
      });
    mockUseQuery.mockReturnValue({
      data: {
        serviceEvents: [
          timed("long", "2026-11-12T07:06:39.955445Z"),
          timed("unstarted"),
        ],
      },
      loading: false,
      refetch: vi.fn(),
    });

    renderEvents("app");

    const long = (await screen.findByText("docker.io/library/nginx:long"))
      .parentElement!;
    expect(within(long).getByText("15m 29s")).toBeInTheDocument();
    expect(screen.queryByText("930s")).not.toBeInTheDocument();
    const unstarted = screen.getByText(
      "docker.io/library/nginx:unstarted",
    ).parentElement!;
    expect(unstarted.children).toHaveLength(1);
  });

  it("presents deploy_started as in progress even though its status is empty", async () => {
    mockUseQuery.mockReturnValue({
      data: {
        serviceEvents: [
          deployEvent({
            type: "deploy_started",
            details: {
              deployId: "dep-live-001",
              deployStatus: "",
              preDeployStatus: "",
              trigger: { firstBuild: true },
            },
          }),
        ],
      },
      loading: false,
      refetch: vi.fn(),
    });

    renderEvents("app");

    expect(await screen.findByText("In Progress")).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: /^Cancel deploy / }),
    ).toBeInTheDocument();
    // The row's <time> hover carries the exact stamp via the shared formatter
    // ("July 14, 2026 at …") — computed through the helper so this holds in
    // any runner timezone.
    expect(
      screen.getByTitle(formatDateTime("2026-07-14T14:30:00Z")!),
    ).toBeInTheDocument();
  });

  it("does not offer cancel on a started event whose deploy already finished", async () => {
    mockUseQuery.mockReturnValue({
      data: {
        serviceEvents: [
          deployEvent(),
          deployEvent({
            id: "evt-started-001",
            type: "deploy_started",
            details: {
              deployId: "dep-live-001",
              deployStatus: "",
              preDeployStatus: "",
              trigger: { firstBuild: true },
            },
          }),
        ],
      },
      loading: false,
      refetch: vi.fn(),
    });

    renderEvents("app");

    expect(await screen.findByText("First deploy started")).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: /^Cancel deploy / }),
    ).not.toBeInTheDocument();
  });

  it("names non-deploy activity instead of presenting it as an unknown deploy", async () => {
    mockUseQuery.mockReturnValue({
      data: {
        serviceEvents: [
          deployEvent({
            id: "evt-scale-001",
            type: "instance_count_changed",
            details: {
              deployId: "",
              deployStatus: "",
              preDeployStatus: "",
              trigger: null,
            },
          }),
        ],
      },
      loading: false,
      refetch: vi.fn(),
    });

    renderEvents("app");

    expect(
      await screen.findByText("Instance count changed"),
    ).toBeInTheDocument();
    expect(screen.queryByText("Unknown")).not.toBeInTheDocument();
    expect(screen.queryByRole("link")).not.toBeInTheDocument();
  });

  // w8/m158: a running service's process that crashed or was killed for
  // memory is an Instance Failed event with that cause and the instance, not
  // a failed health check and not a cron run's wording.
  it("words a service's crash and memory kill as the instance's", async () => {
    const failed = (id: string, details: Record<string, unknown>) => ({
      ...deployEvent({ details: {} }),
      id,
      type: "server_failed",
      details: { instanceId: "web-7d9f5c-abcde", ...details },
    });
    mockUseQuery.mockReturnValue({
      data: {
        serviceEvents: [
          failed("evt-crash", { reasonCode: "non_zero_exit", exitCode: 3 }),
          failed("evt-oom", { reasonCode: "oom_killed", memoryLimit: "512Mi" }),
          failed("evt-exit0", { reasonCode: "early_exit" }),
        ],
      },
      loading: false,
      refetch: vi.fn(),
    });
    renderEvents("app");

    expect(
      await screen.findByText(
        /The instance's process exited with status 3 and was restarted\./,
      ),
    ).toBeInTheDocument();
    expect(
      screen.getByText(
        /The instance ran out of memory \(512 MB limit\) and was restarted\./,
      ),
    ).toBeInTheDocument();
    expect(
      screen.getByText(/The instance's process exited and was restarted\./),
    ).toBeInTheDocument();
    expect(screen.queryByText(/The run exited/)).not.toBeInTheDocument();
    expect(screen.getAllByText(/Instance web-7d9f5c-abcde/)).toHaveLength(3);
  });

  // w6/m634: a failed health check names what the check got back, in
  // Render's words; one that recorded nothing keeps the event's own sentence.
  it("names what a failed health check got back", async () => {
    const failed = (id: string, unhealthy: string) => ({
      ...deployEvent({ details: {} }),
      id,
      type: "server_failed",
      details: {
        instanceId: "web-7d9f5c-abcde",
        reasonCode: "readiness_failed",
        unhealthy,
      },
    });
    mockUseQuery.mockReturnValue({
      data: {
        serviceEvents: [
          failed("evt-503", "HTTP health check failed with status code 503"),
          failed("evt-none", "The instance failed its health check"),
        ],
      },
      loading: false,
      refetch: vi.fn(),
    });
    renderEvents("app");

    expect(
      await screen.findByText(
        /A running instance failed its health check: HTTP health check failed with status code 503\./,
      ),
    ).toBeInTheDocument();
    expect(
      screen.getByText(/^A running instance failed its health check\. · /),
    ).toBeInTheDocument();
    expect(
      screen.queryByText(/The instance failed its health check/),
    ).not.toBeInTheDocument();
  });

  // w5/m816: an instance the platform restarted for its failing health check
  // says so with what the check got back, and how its process answered the
  // restart: 137 as Render's troubleshooting page reads it.
  it("words a health-check restart and explains exit 137", async () => {
    const restarted = (
      id: string,
      exitCode: number | null,
      unhealthy: string,
    ) => ({
      ...deployEvent({ details: {} }),
      id,
      type: "server_failed",
      details: {
        instanceId: "srv-d0cjkelq67qs70c2pugg-sbpkm",
        reasonCode: "health_check_restart",
        exitCode,
        unhealthy,
      },
    });
    mockUseQuery.mockReturnValue({
      data: {
        serviceEvents: [
          restarted(
            "evt-137",
            137,
            "HTTP health check failed with status code 500",
          ),
          restarted("evt-143", 143, "The instance failed its health check"),
          restarted("evt-0", null, "The instance failed its health check"),
        ],
      },
      loading: false,
      refetch: vi.fn(),
    });
    renderEvents("app");

    expect(
      await screen.findByText(
        /^The instance kept failing its health check and was restarted\. Last result: HTTP health check failed with status code 500\. · Instance srv-d0cjkelq67qs70c2pugg-sbpkm/,
      ),
    ).toBeInTheDocument();
    expect(
      screen.getAllByText(
        /^The instance kept failing its health check and was restarted\. · /,
      ),
    ).toHaveLength(2);
    expect(
      screen.getByText(
        "Exit code 137 (SIGKILL): the instance did not shut down gracefully when it was restarted because of repeated health check failures.",
      ),
    ).toBeInTheDocument();
    expect(
      screen.getByText(
        "Its process exited with status 143 when it was restarted.",
      ),
    ).toBeInTheDocument();
    expect(screen.getAllByText(/exited with status|Exit code/)).toHaveLength(2);
  });

  // w10/m780: an instance the kubelet evicted says so and why, in Render's
  // words, never as a failed health check or a cron run's eviction.
  it("names why an instance was evicted", async () => {
    const evicted = (id: string, evictionReason: string | null) => ({
      ...deployEvent({ details: {} }),
      id,
      type: "server_failed",
      details: {
        instanceId: "web-7d9f5c-abcde",
        reasonCode: "evicted",
        evictionReason,
      },
    });
    mockUseQuery.mockReturnValue({
      data: {
        serviceEvents: [
          evicted(
            "evt-evict",
            "Size of ephemeral filesystem exceeded the limit of 1GB.",
          ),
          evicted("evt-none", null),
        ],
      },
      loading: false,
      refetch: vi.fn(),
    });
    renderEvents("app");

    expect(
      await screen.findByText(
        /^The instance was evicted and replaced\. Size of ephemeral filesystem exceeded the limit of 1GB\. · /,
      ),
    ).toBeInTheDocument();
    expect(
      screen.getByText(/^The instance was evicted and replaced\. · /),
    ).toBeInTheDocument();
    expect(screen.queryByText(/health check/)).not.toBeInTheDocument();
    expect(screen.queryByText(/The run was evicted/)).not.toBeInTheDocument();
  });

  // w8/m156: the registry keeps a bounded history of builds. A previous
  // deploy whose build is gone cannot be rolled back to, so its row offers no
  // Rollback; one whose build is stored keeps it.
  it("offers no Rollback on a previous deploy whose build is no longer stored", async () => {
    const events = {
      data: { serviceEvents: [deactivatedDeployEvent()] },
      loading: false,
      refetch: vi.fn(),
    };
    const availability =
      (buildAvailable: boolean, runtimeChanged = false) =>
      (doc: unknown) =>
        doc === DeployBuildAvailabilityDocument
          ? {
              data: {
                deploys: [
                  { id: "dep-live-001", buildAvailable, runtimeChanged },
                ],
              },
              loading: false,
            }
          : events;

    // Gone from the registry, or a Free web service's build 7 days old; or
    // built for another runtime (w41/m5).
    for (const answer of [availability(false), availability(true, true)]) {
      mockUseQuery.mockImplementation(answer);
      const gone = renderEvents("app");
      expect(await screen.findByText(/dep-live-001/)).toBeInTheDocument();
      expect(
        screen.queryByRole("link", { name: /^Rollback to / }),
      ).not.toBeInTheDocument();
      gone.unmount();
    }

    mockUseQuery.mockImplementation(availability(true));
    renderEvents("app");
    expect(
      await screen.findByRole("link", { name: /^Rollback to / }),
    ).toBeInTheDocument();
    mockUseQuery.mockReset();
  });

  // Rollback opens the deploy's Confirm Rollback page, which lists what the
  // rollback changes and dispatches it from there (w1/m646).
  it("links a previous deploy's Rollback to its Confirm Rollback page", async () => {
    mockUseQuery.mockReturnValue({
      data: { serviceEvents: [deactivatedDeployEvent()] },
      loading: false,
      refetch: vi.fn(),
    });

    renderEvents("app");

    expect(
      await screen.findByRole("link", { name: /^Rollback to / }),
    ).toHaveAttribute("href", "/services/app/deploys/dep-live-001/rollback");
    expect(rollbackService).not.toHaveBeenCalled();
  });

  // w1/157: Render's cron job has no Rollback in its dashboard, so a cron
  // job's previous deploy has no action in its Events.
  it("offers no Rollback on a cron job's previous deploy", async () => {
    serverState.service = { id: "app", type: "cron_job" } as never;
    mockUseQuery.mockReturnValue({
      data: { serviceEvents: [deactivatedDeployEvent()] },
      loading: false,
      refetch: vi.fn(),
    });

    renderEvents("app");

    expect(await screen.findByText(/dep-live-001/)).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: /^Rollback/ })).toBeNull();
    expect(screen.queryByRole("button", { name: /^Rollback/ })).toBeNull();
  });
});

// w4/568: an instance-count, autoscaling or plan change says what changed;
// a legacy row without the values keeps its bare label.
describe("ServiceEventsPage — configuration change values (w4/568)", () => {
  it("shows each change's before and after", async () => {
    mockUseQuery.mockReturnValue({
      data: {
        serviceEvents: [
          {
            id: "evt-count",
            type: "instance_count_changed",
            timestamp: "2026-08-28T09:00:00Z",
            cursor: "c-count",
            details: { fromInstances: 1, toInstances: 2 },
          },
          {
            id: "evt-auto-on",
            type: "autoscaling_config_changed",
            timestamp: "2026-08-28T08:00:00Z",
            cursor: "c-auto-on",
            details: { autoscalingMinTo: 1, autoscalingMaxTo: 2 },
          },
          {
            id: "evt-auto-off",
            type: "autoscaling_config_changed",
            timestamp: "2026-08-28T07:00:00Z",
            cursor: "c-auto-off",
            details: { autoscalingMinFrom: 1, autoscalingMaxFrom: 2 },
          },
          {
            id: "evt-plan",
            type: "plan_changed",
            timestamp: "2026-08-28T06:00:00Z",
            cursor: "c-plan",
            details: { planFrom: "starter", planTo: "standard" },
          },
          {
            id: "evt-plan-first",
            type: "plan_changed",
            timestamp: "2026-08-28T05:00:00Z",
            cursor: "c-plan-first",
            details: { planFrom: "", planTo: "starter" },
          },
          {
            id: "evt-auto-legacy",
            type: "autoscaling_config_changed",
            timestamp: "2026-08-28T04:00:00Z",
            cursor: "c-auto-legacy",
            details: {},
          },
        ],
      },
      loading: false,
      refetch: vi.fn(),
    });

    renderEvents("app");

    expect(await screen.findByText("Instances 1 → 2")).toBeInTheDocument();
    expect(
      screen.getByText("Autoscaling Off → 1–2 instances"),
    ).toBeInTheDocument();
    expect(
      screen.getByText("Autoscaling 1–2 instances → Off"),
    ).toBeInTheDocument();
    expect(
      screen.getByText("Compute plan Starter → Standard"),
    ).toBeInTheDocument();
    expect(screen.getByText("Compute plan none → Starter")).toBeInTheDocument();
    // The legacy row adds no third "Autoscaling …" line, Off → Off included.
    expect(screen.getAllByText(/^Autoscaling .+ → /)).toHaveLength(2);
  });

  // w4/m335: a change to a target alone no longer reads "1–3 → 1–3".
  it("names each side's CPU and memory targets, in en and zh", async () => {
    mockUseQuery.mockReturnValue({
      data: {
        serviceEvents: [
          {
            id: "evt-retarget",
            type: "autoscaling_config_changed",
            timestamp: "2026-08-28T08:00:00Z",
            cursor: "c-retarget",
            details: {
              autoscalingMinFrom: 1,
              autoscalingMaxFrom: 3,
              autoscalingCPUFrom: 70,
              autoscalingMinTo: 1,
              autoscalingMaxTo: 3,
              autoscalingCPUTo: 60,
              autoscalingMemoryTo: 80,
            },
          },
          {
            id: "evt-memory-off",
            type: "autoscaling_config_changed",
            timestamp: "2026-08-28T07:00:00Z",
            cursor: "c-memory-off",
            details: {
              autoscalingMinFrom: 2,
              autoscalingMaxFrom: 4,
              autoscalingMemoryFrom: 75,
            },
          },
          {
            id: "evt-before-targets",
            type: "autoscaling_config_changed",
            timestamp: "2026-08-28T06:00:00Z",
            cursor: "c-before-targets",
            details: { autoscalingMinTo: 1, autoscalingMaxTo: 2 },
          },
          {
            // w4/597: enabling the settings a disable kept.
            id: "evt-kept",
            type: "autoscaling_config_changed",
            timestamp: "2026-08-28T05:00:00Z",
            cursor: "c-kept",
            details: {
              autoscalingMinFrom: 2,
              autoscalingMaxFrom: 3,
              autoscalingCPUFrom: 50,
              autoscalingEnabledFrom: false,
              autoscalingMinTo: 2,
              autoscalingMaxTo: 3,
              autoscalingCPUTo: 50,
            },
          },
        ],
      },
      loading: false,
      refetch: vi.fn(),
    });

    renderEvents("app");

    expect(
      await screen.findByText(
        "Autoscaling 1–3 instances, CPU 70% → 1–3 instances, CPU 60%, memory 80%",
      ),
    ).toBeInTheDocument();
    expect(
      screen.getByText("Autoscaling 2–4 instances, memory 75% → Off"),
    ).toBeInTheDocument();
    // A row recorded before the targets were shows the range alone.
    expect(
      screen.getByText("Autoscaling Off → 1–2 instances"),
    ).toBeInTheDocument();
    // Settings a disable kept read as Off until they run again.
    expect(
      screen.getByText("Autoscaling Off → 2–3 instances, CPU 50%"),
    ).toBeInTheDocument();

    await act(() => i18n.changeLanguage("zh"));
    try {
      expect(
        await screen.findByText(
          "自动伸缩 1–3 个实例，CPU 70% → 1–3 个实例，CPU 60%，内存 80%",
        ),
      ).toBeInTheDocument();
      expect(
        screen.getByText("自动伸缩 2–4 个实例，内存 75% → 关闭"),
      ).toBeInTheDocument();
    } finally {
      await act(() => i18n.changeLanguage("en"));
    }
  });
});

// w4/563: an env-group link or unlink names its group; a row recorded
// before groups were named keeps the bare type label.
describe("ServiceEventsPage — env-group link titles (w4/563)", () => {
  it("names the group a link added or an unlink removed", async () => {
    mockUseQuery.mockReturnValue({
      data: {
        serviceEvents: [
          {
            id: "evt-link-1",
            type: "env_group_linked",
            timestamp: "2026-08-28T09:00:00Z",
            cursor: "cursor-link-1",
            details: { envGroupId: "evg-shared", envGroupName: "shared" },
          },
          {
            id: "evt-unlink-1",
            type: "env_group_unlinked",
            timestamp: "2026-08-28T08:00:00Z",
            cursor: "cursor-unlink-1",
            details: { envGroupId: "evg-old", envGroupName: "legacy" },
          },
          {
            id: "evt-link-0",
            type: "env_group_linked",
            timestamp: "2026-08-28T07:00:00Z",
            cursor: "cursor-link-0",
            details: {},
          },
        ],
      },
      loading: false,
      refetch: vi.fn(),
    });

    renderEvents("app");

    expect(
      await screen.findByText("Environment group shared linked"),
    ).toBeInTheDocument();
    expect(
      screen.getByText("Environment group legacy unlinked"),
    ).toBeInTheDocument();
    expect(screen.getByText("Environment group linked")).toBeInTheDocument();
  });
});

// w3-routine/254: a Maintenance Mode toggle says which way it went, in the
// Metrics timeline's words; a toggle recorded before its `enabled` was kept
// (w3-routine/m317) keeps the catalog title.
describe("ServiceEventsPage — Maintenance Mode titles (w3-routine/254)", () => {
  it("titles a toggle enabled or disabled by its maintenanceEnabled, in en and zh", async () => {
    mockUseQuery.mockReturnValue({
      data: {
        serviceEvents: [
          row("evt-maint-off", "maintenance_mode_enabled", 9, {
            maintenanceEnabled: false,
          }),
          row("evt-maint-on", "maintenance_mode_enabled", 8, {
            maintenanceEnabled: true,
          }),
          row("evt-maint-legacy", "maintenance_mode_enabled", 7, {
            maintenanceEnabled: null,
          }),
        ],
      },
      loading: false,
      refetch: vi.fn(),
    });

    renderEvents("app");

    expect(
      await screen.findByText("Maintenance mode disabled"),
    ).toBeInTheDocument();
    expect(screen.getByText("Maintenance mode enabled")).toBeInTheDocument();
    expect(
      screen.getByText("Maintenance mode config changed"),
    ).toBeInTheDocument();

    await act(() => i18n.changeLanguage("zh"));
    try {
      expect(await screen.findByText("维护模式已停用")).toBeInTheDocument();
      expect(screen.getByText("维护模式已启用")).toBeInTheDocument();
      expect(screen.getByText("维护模式配置已更改")).toBeInTheDocument();
    } finally {
      await act(() => i18n.changeLanguage("en"));
    }
  });
});

// w4/m337: a rename names both names, and a custom-domain row its hostname;
// rows recorded before either keep their bare titles.
describe("ServiceEventsPage — rename and custom-domain details (w4/m337)", () => {
  // w4/m669: an image pull failure names its cause, one of Render's four,
  // with what to do, worded by code in the dashboard's language; a failure
  // recorded before the cause was kept reads the API's own sentence.
  it("names an image pull failure's cause, in en and zh", async () => {
    const image = "docker.io/library/nginx:nope";
    mockUseQuery.mockReturnValue({
      data: {
        serviceEvents: [
          row("evt-pull-limited", "image_pull_failed", 9, {
            reasonCode: "image_pull_backoff",
            message: `The registry docker.io rate-limited the pull of the image ${image} (HTTP 429). Wait for the rate limit to reset, use a registry credential for an account with a higher rate limit, or mirror the image to another registry`,
            messageTemplate: {
              code: "image_registry_rate_limited",
              params: [
                { name: "host", value: "docker.io" },
                { name: "image", value: image },
              ],
              remainder: "",
              parts: [],
            },
          }),
          row("evt-pull-older", "image_pull_failed", 8, {
            reasonCode: "image_pull_backoff",
            message: "The image could not be pulled",
            messageTemplate: null,
          }),
        ],
      },
      loading: false,
      refetch: vi.fn(),
    });

    renderEvents("app");

    expect(
      await screen.findByText(
        `The registry docker.io rate-limited the pull of the image ${image} (HTTP 429). Wait for the rate limit to reset, use a registry credential for an account with a higher rate limit, or mirror the image to another registry`,
      ),
    ).toBeInTheDocument();
    expect(
      screen.getByText("The image could not be pulled"),
    ).toBeInTheDocument();
    // The cause replaces the generic reason line.
    expect(
      screen.queryByText("The runtime could not pull the configured image."),
    ).not.toBeInTheDocument();

    await act(() => i18n.changeLanguage("zh"));
    try {
      expect(
        await screen.findByText(
          `镜像仓库 docker.io 因速率限制拒绝了镜像 ${image} 的拉取（HTTP 429）。请等待速率限制重置，使用速率限制更高的账号的镜像仓库凭据，或将镜像镜像到其他镜像仓库`,
        ),
      ).toBeInTheDocument();
    } finally {
      await act(() => i18n.changeLanguage("en"));
    }
  });

  it("names the service's names and the domain, in en and zh", async () => {
    mockUseQuery.mockReturnValue({
      data: {
        serviceEvents: [
          row("evt-rename", "display_name_changed", 9, {
            displayNameFrom: "api",
            displayNameTo: "Checkout API",
          }),
          row("evt-added", "custom_domain_added", 8, {
            domain: "app.example.com",
          }),
          row("evt-verified", "custom_domain_verified", 7, {
            domain: "app.example.com",
          }),
          row("evt-removed", "custom_domain_removed", 6, {
            domain: "app.example.com",
          }),
          row("evt-rename-blank", "display_name_changed", 5, {
            displayNameFrom: "Checkout API",
            displayNameTo: " ",
          }),
          row("evt-rename-legacy", "display_name_changed", 5, {}),
          row("evt-added-legacy", "custom_domain_added", 4, {}),
        ],
      },
      loading: false,
      refetch: vi.fn(),
    });

    renderEvents("app");

    expect(
      await screen.findByText("Name api → Checkout API"),
    ).toBeInTheDocument();
    for (const title of [
      "Custom domain app.example.com added",
      "Custom domain app.example.com verified",
      "Custom domain app.example.com removed",
    ]) {
      expect(screen.getByText(title)).toBeInTheDocument();
    }
    expect(screen.getByText('Name Checkout API → " "')).toBeInTheDocument();
    expect(screen.getAllByText("Display name changed")).toHaveLength(3);
    expect(screen.getByText("Custom domain added")).toBeInTheDocument();
    expect(screen.getAllByText(/^Name /)).toHaveLength(2);

    await act(() => i18n.changeLanguage("zh"));
    try {
      expect(
        await screen.findByText("名称 api → Checkout API"),
      ).toBeInTheDocument();
      for (const title of [
        "已添加自定义域名 app.example.com",
        "自定义域名 app.example.com 已验证",
        "已移除自定义域名 app.example.com",
      ]) {
        expect(screen.getByText(title)).toBeInTheDocument();
      }
    } finally {
      await act(() => i18n.changeLanguage("en"));
    }
  });
});

describe("ServiceEventsPage — why auto-deploy turned off (w4/m431)", () => {
  it("says which action turned auto-deploy off, and nothing for an unknown reason", async () => {
    mockUseQuery.mockReturnValue({
      data: {
        serviceEvents: [
          row("evt-pin", "auto_deploy_disabled", 9, {
            autoDeployDisabledReason: "manual_deploy",
          }),
          row("evt-rollback", "auto_deploy_disabled", 8, {
            autoDeployDisabledReason: "rollback",
          }),
          row("evt-setting", "auto_deploy_disabled", 7, {
            autoDeployDisabledReason: "setting_change",
          }),
          row("evt-future", "auto_deploy_disabled", 6, {
            autoDeployDisabledReason: "some_new_reason",
          }),
        ],
      },
      loading: false,
      refetch: vi.fn(),
    });

    renderEvents("app");

    expect(
      await screen.findByText(
        "Turned off by a deploy of a specific commit, so later pushes don't replace it",
      ),
    ).toBeInTheDocument();
    expect(
      screen.getByText(
        "Turned off by a rollback, so later pushes don't replace it",
      ),
    ).toBeInTheDocument();
    expect(screen.getByText("Turned off in settings")).toBeInTheDocument();
    expect(screen.getAllByText("Auto-deploy updated")).toHaveLength(4);
    expect(screen.queryByText(/some_new_reason/)).not.toBeInTheDocument();
  });
});

describe("ServiceEventsPage — edge cache and pipeline minutes (w9/m345)", () => {
  it("names each edge-cache change and the refused build, with who did it, in en and zh", async () => {
    const cache = {
      edgeCacheTrigger: { user: { id: "usr-cache", email: "" } },
    };
    mockUseQuery.mockReturnValue({
      data: {
        serviceEvents: [
          row("evt-on", "edge_cache_enabled", 9, cache),
          row("evt-purge", "edge_cache_purged", 8, cache),
          row("evt-off", "edge_cache_disabled", 7, cache),
          row("evt-minutes", "pipeline_minutes_exhausted", 6, {
            deployId: "dep-refused",
            trigger: { manual: true, user: { id: "usr-dev", email: "" } },
          }),
        ],
      },
      loading: false,
      refetch: vi.fn(),
    });

    renderEvents("app");

    for (const title of [
      "Edge cache enabled",
      "Edge cache purged",
      "Edge cache disabled",
      "Pipeline minutes exhausted",
    ]) {
      expect(await screen.findByText(title)).toBeInTheDocument();
    }
    expect(screen.getAllByText("by usr-cache")).toHaveLength(3);
    expect(
      screen.getByText("Manually triggered via Dashboard"),
    ).toBeInTheDocument();
    // The refused build links to its deploy, as the deploy rows do.
    const refused = screen
      .getByText("Pipeline minutes exhausted")
      .closest("a") as HTMLAnchorElement;
    expect(refused.getAttribute("href")).toBe(
      "/services/app/deploys/dep-refused",
    );

    await act(() => i18n.changeLanguage("zh"));
    try {
      for (const title of [
        "边缘缓存已启用",
        "边缘缓存已清除",
        "边缘缓存已停用",
        "流水线分钟数已用尽",
      ]) {
        expect(await screen.findByText(title)).toBeInTheDocument();
      }
    } finally {
      await act(() => i18n.changeLanguage("en"));
    }
  });
});

describe("ServiceEventsPage — service_moved placement details (w6/m134)", () => {
  afterEach(() => {
    placementState.projects = [];
    placementState.environments = {};
  });

  function movedEvent(details: Record<string, unknown>) {
    return {
      id: "evt-move-1",
      type: "service_moved",
      timestamp: "2026-08-28T09:00:00Z",
      cursor: "cursor-move-1",
      details,
    };
  }

  it("renders both from→to dimensions of a full move", async () => {
    mockUseQuery.mockReturnValue({
      data: {
        serviceEvents: [
          movedEvent({
            projectFrom: "prj-old",
            projectTo: "prj-new",
            environmentFrom: "env-old",
            environmentTo: "env-new",
          }),
        ],
      },
      loading: false,
      refetch: vi.fn(),
    });

    renderEvents("app");

    expect(await screen.findByText("Service moved")).toBeInTheDocument();
    expect(screen.getByText("Project prj-old → prj-new")).toBeInTheDocument();
    expect(
      screen.getByText("Environment env-old → env-new"),
    ).toBeInTheDocument();
  });

  // w4/561: the detail names each placement as the project page does; a side
  // that no longer exists reads as its id, so the row never goes blank.
  it("names the placements, and keeps the id of one that is gone", async () => {
    placementState.projects = [
      { id: "prj-old", name: "storefront" },
      { id: "prj-new", name: "checkout" },
    ];
    placementState.environments = {
      "prj-old": [{ id: "env-old", name: "qa-alpha" }],
      "prj-new": [{ id: "env-new", name: "qa-beta" }],
    };
    mockUseQuery.mockReturnValue({
      data: {
        serviceEvents: [
          movedEvent({
            projectFrom: "prj-old",
            projectTo: "prj-new",
            environmentFrom: "env-old",
            environmentTo: "env-new",
          }),
          {
            ...movedEvent({
              projectFrom: "prj-new",
              projectTo: "prj-new",
              environmentFrom: "env-new",
              environmentTo: "env-deleted",
            }),
            id: "evt-move-2",
            cursor: "cursor-move-2",
          },
        ],
      },
      loading: false,
      refetch: vi.fn(),
    });

    renderEvents("app");

    expect(
      await screen.findByText("Project storefront → checkout"),
    ).toBeInTheDocument();
    expect(
      screen.getByText("Environment qa-alpha → qa-beta"),
    ).toBeInTheDocument();
    expect(
      screen.getByText("Environment qa-beta → env-deleted"),
    ).toBeInTheDocument();
  });

  it("reads an absent placement side as none, and skips an unchanged dimension", async () => {
    mockUseQuery.mockReturnValue({
      data: {
        serviceEvents: [
          // An environment-only move: the project pair is identical and must
          // not render a "changed" line for it.
          movedEvent({
            projectFrom: "prj-1",
            projectTo: "prj-1",
            environmentFrom: null,
            environmentTo: "env-new",
          }),
        ],
      },
      loading: false,
      refetch: vi.fn(),
    });

    renderEvents("app");

    expect(await screen.findByText("Service moved")).toBeInTheDocument();
    expect(screen.getByText("Environment none → env-new")).toBeInTheDocument();
    expect(screen.queryByText(/^Project /)).not.toBeInTheDocument();
  });
});

describe("ServiceEventsPage — the feed is fail-open (w6/m122)", () => {
  // The 2026-08-27 live capture: custom_domain_verified sat between two
  // custom_domain_added rows that rendered, and it did not — the tab filtered
  // `events ∩ catalog`, and the filter's own option list came from that same
  // catalog, so no user action could reveal it.
  function configEvent(type: string, id: string, timestamp: string) {
    return {
      id,
      type,
      timestamp,
      cursor: `cursor-${id}`,
      details: { actor: "dev@localhost" },
    };
  }

  it("renders the event type that used to be filtered away", async () => {
    mockUseQuery.mockReturnValue({
      data: {
        serviceEvents: [
          configEvent("custom_domain_added", "evt-1", "2026-08-27T11:54:08Z"),
          configEvent(
            "custom_domain_verified",
            "evt-2",
            "2026-08-27T11:54:07Z",
          ),
          configEvent("custom_domain_added", "evt-3", "2026-08-27T11:52:55Z"),
        ],
      },
      loading: false,
      refetch: vi.fn(),
    });

    renderEvents("app");

    expect(
      await screen.findByText("Custom domain verified"),
    ).toBeInTheDocument();
    expect(screen.getAllByText("Custom domain added")).toHaveLength(2);
  });

  it("renders a type absent from the catalog under the generic label", async () => {
    mockUseQuery.mockReturnValue({
      data: {
        serviceEvents: [
          configEvent("a_future_backend_type", "evt-9", "2026-08-27T12:00:00Z"),
        ],
      },
      loading: false,
      refetch: vi.fn(),
    });

    renderEvents("app");

    // The bullet that separates a real fix from one that merely clears today's
    // backlog: an uncatalogued type still reaches the reader.
    expect(
      await screen.findByText("Service settings changed"),
    ).toBeInTheDocument();
    expect(screen.queryByText("No matching events")).not.toBeInTheDocument();
  });

  it("filters one build setting by its own name while the feed title stays generic (w4/223)", async () => {
    mockUseQuery.mockReturnValue({
      data: {
        serviceEvents: [
          configEvent(
            "max_shutdown_delay_changed",
            "evt-1",
            "2026-08-27T11:54:08Z",
          ),
          configEvent(
            "root_directory_changed",
            "evt-2",
            "2026-08-27T11:54:07Z",
          ),
        ],
      },
      loading: false,
      refetch: vi.fn(),
    });

    renderEvents("app");
    expect(
      await screen.findAllByText("Build and deploy settings changed"),
    ).toHaveLength(2);

    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: "Filter events" }));
    await user.click(screen.getByRole("checkbox", { name: "All events" }));
    await user.click(
      screen.getByRole("checkbox", { name: "Max shutdown delay changed" }),
    );
    await user.keyboard("{Escape}");

    // One row left, still under the feed's shared title.
    expect(
      screen.getAllByText("Build and deploy settings changed"),
    ).toHaveLength(1);
    expect(screen.queryByText("No matching events")).not.toBeInTheDocument();

    await user.click(
      screen.getByRole("button", { name: /^(Filter events|Event types)/ }),
    );
    await user.click(
      screen.getByRole("checkbox", { name: "Max shutdown delay changed" }),
    );
    await user.click(
      screen.getByRole("checkbox", { name: "Root directory changed" }),
    );
    await user.keyboard("{Escape}");
    expect(
      screen.getAllByText("Build and deploy settings changed"),
    ).toHaveLength(1);
  });

  it("counts the window's own feed, not the post-filter subset", async () => {
    mockUseQuery.mockReturnValue({
      data: {
        serviceEvents: [
          configEvent("custom_domain_added", "evt-1", "2026-08-27T11:54:08Z"),
          configEvent(
            "custom_domain_verified",
            "evt-2",
            "2026-08-27T11:54:07Z",
          ),
          configEvent("a_future_backend_type", "evt-3", "2026-08-27T11:52:55Z"),
        ],
      },
      loading: false,
      refetch: vi.fn(),
    });

    renderEvents("app");

    // A window that fits in one page is read whole: the exact count, no "+".
    expect(await screen.findByText("3 events")).toBeInTheDocument();

    // Hiding a group narrows the list, and the count says how much of the
    // read feed is showing — of the window's own total, not the subset.
    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: "Filter events" }));
    await user.click(screen.getByRole("checkbox", { name: "Configuration" }));

    // Close the popover first: its own option labels would otherwise satisfy a
    // document-wide text query and hide whether the FEED changed.
    await user.keyboard("{Escape}");

    expect(screen.getByText("Showing 1 of 3")).toBeInTheDocument();
    expect(
      screen.queryByText("Custom domain verified"),
    ).not.toBeInTheDocument();
    // The uncatalogued row survives a catalog-group deselection — it is not a
    // member of any catalog group, so nothing in the catalog can hide it.
    expect(screen.getByText("Service settings changed")).toBeInTheDocument();
  });
});

// w4/700: the page reads 20 events at a time, so on a busy service the badge
// counted the pages read so far — 20, then 40, then 60 — while the window held
// 261. While older events remain, it states a floor, never a total.
describe("ServiceEventsPage — the count badge never states a total it has not read (w4/700)", () => {
  function domainEvent(n: number) {
    const id = `evt-${String(n).padStart(3, "0")}`;
    return {
      id,
      type: "custom_domain_added",
      timestamp: new Date(
        Date.UTC(2026, 10, 16, 12, 0, 0) - n * 60_000,
      ).toISOString(),
      cursor: `cursor-${id}`,
      details: { actor: "dev@localhost", domain: `d${n}.example.com` },
    };
  }

  // A feed whose first page is full (the hook asks for 20) and whose next
  // page is the window's last: `fetchMore` merges it the way Apollo would.
  function pagedFeed(firstPage: number, olderPage: number) {
    let data = {
      serviceEvents: Array.from({ length: firstPage }, (_, i) =>
        domainEvent(i),
      ),
    };
    const older = Array.from({ length: olderPage }, (_, i) =>
      domainEvent(firstPage + i),
    );
    const fetchMore = vi.fn(
      async ({
        updateQuery,
      }: {
        updateQuery: (
          previous: typeof data,
          input: { fetchMoreResult: typeof data },
        ) => typeof data;
      }) => {
        // After the button was drawn off, as over a network.
        await new Promise((answered) => setTimeout(answered, 0));
        data = updateQuery(data, { fetchMoreResult: { serviceEvents: older } });
        return { data: { serviceEvents: older } };
      },
    );
    mockUseQuery.mockImplementation(() => ({
      data,
      loading: false,
      error: undefined,
      fetchMore,
      refetch: vi.fn(),
    }));
    return fetchMore;
  }

  it("reads 20+ while older events remain, and the exact total once the history is read", async () => {
    const fetchMore = pagedFeed(20, 5);
    renderEvents("app");

    expect(await screen.findByText("20+ events")).toBeInTheDocument();
    expect(screen.queryByText("20 events")).not.toBeInTheDocument();

    // Hiding every row empties the list; the count keeps the floor it read.
    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: "Filter events" }));
    await user.click(screen.getByRole("checkbox", { name: "Configuration" }));
    await user.keyboard("{Escape}");
    expect(screen.getByText("No matching events")).toBeInTheDocument();
    expect(screen.getByText("Showing 0 of 20+")).toBeInTheDocument();
    await user.click(
      screen.getByRole("button", { name: /^(Filter events|Event types)/ }),
    );
    await user.click(screen.getByRole("checkbox", { name: "Configuration" }));
    await user.keyboard("{Escape}");

    await user.click(screen.getByRole("button", { name: "Load older events" }));
    expect(fetchMore).toHaveBeenCalledTimes(1);

    // The older page was short: the window is read to its end, so the badge
    // states the total, with no "+".
    expect(await screen.findByText("25 events")).toBeInTheDocument();
    expect(screen.queryByText(/\d+\+ events/)).not.toBeInTheDocument();
    expect(
      screen.getByText(
        "You've reached the beginning of this service's history.",
      ),
    ).toBeInTheDocument();
  });

  it("takes the keyboard to the first event that came after Load older (w3-routine/343)", async () => {
    pagedFeed(20, 5);
    renderEvents("app");
    await press(
      userEvent.setup(),
      await screen.findByRole("button", { name: "Load older events" }),
    );
    expect(await screen.findByText("25 events")).toBeInTheDocument();
    // An event's row holds no control: the row has the focus.
    expect(document.activeElement).toHaveTextContent("d20.example.com");
    expect(document.activeElement).not.toHaveTextContent("d19.example.com");
  });

  it("words the floor in zh", async () => {
    pagedFeed(20, 0);
    renderEvents("app");
    await screen.findByText("20+ events");

    await act(() => i18n.changeLanguage("zh"));
    try {
      expect(await screen.findByText("至少 20 条事件")).toBeInTheDocument();
    } finally {
      await act(() => i18n.changeLanguage("en"));
    }
  });
});

describe("ServiceEventsPage — failed deploys badge their own status + reason (w1/m138)", () => {
  function failedDeployEvent(over: Record<string, unknown> = {}) {
    return deployEvent({
      id: "evt-build-fail-001",
      details: {
        deployId: "dep-build-fail-001",
        deployStatus: "failed",
        fullDeployStatus: "build_failed",
        failureReason: "image pull failed: not found",
        preDeployStatus: "",
        trigger: { manual: true },
      },
      ...over,
    });
  }

  it("badges a build failure as Build Failed, not Failed, and shows its reason", async () => {
    mockUseQuery.mockReturnValue({
      data: { serviceEvents: [failedDeployEvent()] },
      loading: false,
      refetch: vi.fn(),
    });

    renderEvents("app");

    expect(await screen.findByText("Build Failed")).toBeInTheDocument();
    expect(
      screen.getByText("image pull failed: not found"),
    ).toBeInTheDocument();
    // The lossy update_failed mapping must not fire when the backend named
    // the kind: no bare "Failed" badge.
    expect(screen.queryByText("Failed")).not.toBeInTheDocument();
  });

  it("badges a pre-deploy failure as Pre-Deploy Failed with its reason", async () => {
    mockUseQuery.mockReturnValue({
      data: {
        serviceEvents: [
          failedDeployEvent({
            id: "evt-predeploy-fail-001",
            details: {
              deployId: "dep-predeploy-fail-001",
              deployStatus: "failed",
              fullDeployStatus: "pre_deploy_failed",
              failureReason: "migration exited 1",
              preDeployStatus: "failed",
              trigger: { manual: true },
            },
          }),
        ],
      },
      loading: false,
      refetch: vi.fn(),
    });

    renderEvents("app");

    expect(await screen.findByText("Pre-Deploy Failed")).toBeInTheDocument();
    expect(screen.getByText("migration exited 1")).toBeInTheDocument();
  });

  it("keeps the old mapping for legacy failed events without the new field", async () => {
    mockUseQuery.mockReturnValue({
      data: {
        serviceEvents: [
          deployEvent({
            id: "evt-legacy-fail-001",
            details: {
              deployId: "dep-legacy-fail-001",
              deployStatus: "failed",
              preDeployStatus: "",
              trigger: { manual: true },
            },
          }),
        ],
      },
      loading: false,
      refetch: vi.fn(),
    });

    renderEvents("app");

    expect(await screen.findByText("Failed")).toBeInTheDocument();
  });

  it("shows no reason on a succeeded deploy", async () => {
    mockUseQuery.mockReturnValue({
      data: { serviceEvents: [deployEvent()] },
      loading: false,
      refetch: vi.fn(),
    });

    const { container } = renderEvents("app");

    expect(await screen.findByText("Live")).toBeInTheDocument();
    // The reason line is the only text-destructive <p> the row renders.
    expect(container.querySelector("p.text-destructive")).toBeNull();
  });
});

describe("ServiceEventsPage — deploy trigger sentences", () => {
  it.each([
    [{ envUpdated: true }, "Environment updated"],
    [{ updatedProperty: "Plan" }, "Compute plan updated"],
    [{ deployHook: true }, "Triggered via Deploy Hook"],
    [{ deployHook: true, manual: true }, "Triggered via Deploy Hook"],
    [{ manual: true }, "Manually triggered via Dashboard"],
    [{ firstBuild: true }, "First deploy started"],
    [{ newCommit: "abc123" }, "New commit via Auto-Deploy"],
  ])("describes trigger %j", async (trigger, label) => {
    mockUseQuery.mockReturnValue({
      data: {
        serviceEvents: [
          row("evt-trigger", "deploy_started", 12, {
            deployId: "dep-trigger",
            trigger,
          }),
        ],
      },
      loading: false,
      refetch: vi.fn(),
    });

    renderEvents("app");

    expect(await screen.findByText(label)).toBeInTheDocument();
  });

  it("links the rollback target and preserves a separate cache line", async () => {
    mockUseQuery.mockReturnValue({
      data: {
        serviceEvents: [
          row("evt-rollback", "deploy_started", 12, {
            deployId: "dep-new",
            trigger: {
              rollback: true,
              rollbackTargetDeployId: "dep-old",
              clearCache: true,
            },
          }),
        ],
      },
      loading: false,
      refetch: vi.fn(),
    });
    renderEvents("app");

    expect(
      await screen.findByRole("link", { name: "dep-old" }),
    ).toHaveAttribute("href", "/services/app/deploys/dep-old");
    expect(screen.getByText("Build cache cleared").tagName).toBe("P");
  });

  it("identifies an automatic deploy using a linked build", async () => {
    mockUseQuery.mockReturnValue({
      data: {
        serviceEvents: [
          row("evt-build-deploy", "deploy_started", 12, {
            deployId: "dep-build",
            buildId: "bld-new",
            trigger: { newCommit: "abc123" },
          }),
        ],
      },
      loading: false,
      refetch: vi.fn(),
    });
    renderEvents("app");

    expect(
      await screen.findByText("New Build via Auto-Deploy"),
    ).toBeInTheDocument();
  });

  it("renders zero_downtime_redeploy_started with its trigger cause and zero_downtime_redeploy_ended", async () => {
    mockUseQuery.mockReturnValue({
      data: {
        serviceEvents: [
          {
            id: "evt-zdr-end",
            type: "zero_downtime_redeploy_ended",
            timestamp: "2026-11-19T01:01:00Z",
            cursor: "c-3",
            details: {},
          },
          {
            id: "evt-zdr-start-ca",
            type: "zero_downtime_redeploy_started",
            timestamp: "2026-11-19T01:00:30Z",
            cursor: "c-2",
            details: { redeployTrigger: "node_consolidation" },
          },
          {
            id: "evt-zdr-start-rep",
            type: "zero_downtime_redeploy_started",
            timestamp: "2026-11-19T01:00:00Z",
            cursor: "c-1",
            details: { redeployTrigger: "node_replacement" },
          },
        ],
      },
      loading: false,
      refetch: vi.fn(),
    });

    renderEvents("app");

    expect(
      await screen.findByText("Zero-downtime redeploy ended"),
    ).toBeInTheDocument();
    expect(screen.getAllByText("Zero-downtime redeploy started")).toHaveLength(
      2,
    );
    expect(screen.getByText("Node replaced")).toBeInTheDocument();
    expect(screen.getByText("Node removed by autoscaling")).toBeInTheDocument();
  });

  it("renders artifact_source_changed (attach, switch, detach) and artifact_fetch_failed with build id and message", async () => {
    mockUseQuery.mockReturnValue({
      data: {
        serviceEvents: [
          {
            id: "evt-art-fail",
            type: "artifact_fetch_failed",
            timestamp: "2026-11-19T02:03:00Z",
            cursor: "c-4",
            details: {
              deployId: "dep-bs-1",
              buildId: "bld-0123456789abcdefghij",
              message: "image pull failed: manifest unknown",
              reasonCode: "image_pull_backoff",
            },
          },
          {
            id: "evt-art-detach",
            type: "artifact_source_changed",
            timestamp: "2026-11-19T02:02:00Z",
            cursor: "c-3",
            details: { fromBuildSourceId: "bds-two" },
          },
          {
            id: "evt-art-relink",
            type: "artifact_source_changed",
            timestamp: "2026-11-19T02:01:00Z",
            cursor: "c-2",
            details: {
              fromBuildSourceId: "bds-one",
              toBuildSourceId: "bds-two",
            },
          },
          {
            id: "evt-art-attach",
            type: "artifact_source_changed",
            timestamp: "2026-11-19T02:00:00Z",
            cursor: "c-1",
            details: { toBuildSourceId: "bds-deleted" },
          },
        ],
      },
      loading: false,
      refetch: vi.fn(),
    });

    renderEvents("app");

    expect(
      await screen.findByText("Artifact fetch failed"),
    ).toBeInTheDocument();
    expect(screen.getByText("bld-0123456789abcdefghij")).toBeInTheDocument();
    expect(
      screen.getByText("image pull failed: manifest unknown"),
    ).toBeInTheDocument();
    expect(screen.getAllByText("Build source changed")).toHaveLength(3);
    expect(
      screen.getByText("Unlinked from build source Backend API"),
    ).toBeInTheDocument();
    expect(
      screen.getByText("Build source Monorepo → Backend API"),
    ).toBeInTheDocument();
    // Deleted or unknown build source falls back to its id.
    expect(
      screen.getByText("Linked to build source bds-deleted"),
    ).toBeInTheDocument();
  });
});

// w3/m707, w3/160: Render's Events page keeps the types it shows in its URL
// (`?et=DeployEnded,ServerFailed`), so a link opens the filter on them,
// changes keep `?et=` updated in Render's spelling (bex's snake_case where
// Render has none), every type selected removes it, and a reload restores it.
describe("ServiceEventsPage — Render's ?et= syncs with the filter (w3/m707, w3/160)", () => {
  const feed = {
    data: {
      serviceEvents: [
        deployEvent(),
        {
          id: "evt-scale",
          type: "instance_count_changed",
          timestamp: "2026-07-14T14:15:00Z",
          cursor: "cursor-scale",
          details: { fromInstances: 1, toInstances: 2 },
        },
        {
          id: "evt-domain",
          type: "custom_domain_added",
          timestamp: "2026-07-14T14:00:00Z",
          cursor: "cursor-domain",
          details: { actor: "dev@localhost" },
        },
      ],
    },
    loading: false,
    refetch: vi.fn(),
  };

  function renderAt(
    initialEntry = "/services/app/events",
    path:
      | "/services/$serviceId/events"
      | "/static/$serviceId/events" = "/services/$serviceId/events",
  ) {
    const rootRoute = createRootRoute();
    const eventsRoute = createRoute({
      getParentRoute: () => rootRoute,
      path,
      validateSearch: parseEventsSearch,
      component: function EventsRouteWrapper() {
        const { serviceId } = eventsRoute.useParams();
        const { et } = eventsRoute.useSearch();
        return <ServiceEventsPage serviceId={serviceId} eventTypes={et} />;
      },
    });
    const router = createRouter({
      routeTree: rootRoute.addChildren([eventsRoute]),
      history: createMemoryHistory({
        initialEntries: [initialEntry],
      }),
      context: { client: {} as never, session: null },
    });
    const view = render(<RouterProvider router={router} />);
    return { router, ...view };
  }

  it("shows only the types the link names", async () => {
    mockUseQuery.mockReturnValue(feed);
    renderAt("/services/app/events?et=DeployEnded");

    expect(await screen.findByText("Showing 1 of 3")).toBeInTheDocument();
    expect(screen.queryByText("Custom domain added")).not.toBeInTheDocument();
  });

  it("takes the keyboard to the filter after Show all events (w3-routine/343)", async () => {
    mockUseQuery.mockReturnValue(feed);
    renderAt("/services/app/events?et=MaintenanceModeEnabled");
    await press(
      userEvent.setup(),
      await screen.findByRole("button", { name: "Show all events" }),
    );
    expect(await screen.findByText("3 events")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Filter events" })).toHaveFocus();
  });

  it("shows everything for a link naming no type bex has", async () => {
    mockUseQuery.mockReturnValue(feed);
    renderAt("/services/app/events?et=MaintenanceStarted,MaintenanceEnded");

    expect(await screen.findByText("3 events")).toBeInTheDocument();
    expect(screen.getByText("Custom domain added")).toBeInTheDocument();
  });

  it("writes Render's spelling and bex snake_case on filter changes, restores on reload, and removes et when all are selected", async () => {
    mockUseQuery.mockReturnValue(feed);
    const first = renderAt("/services/app/events");
    expect(await screen.findByText("3 events")).toBeInTheDocument();
    expect(first.router.state.location.search).toEqual({});

    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: "Filter events" }));
    // Clear all, then pick a Render-aliased type and a bex-only type.
    await user.click(screen.getByRole("checkbox", { name: "All events" }));
    expect(screen.getByText("No event types selected")).toBeInTheDocument();
    expect(first.router.state.location.search).toEqual({});

    await user.click(
      screen.getByRole("checkbox", { name: "Instance count changed" }),
    );
    await user.click(
      screen.getByRole("checkbox", { name: "Custom domain added" }),
    );
    await user.keyboard("{Escape}");

    await vi.waitFor(() =>
      expect(first.router.state.location.search).toEqual({
        et: "ExtraInstancesChanged,custom_domain_added",
      }),
    );
    expect(screen.getByText("Showing 2 of 3")).toBeInTheDocument();
    expect(screen.getByText("Instance count changed")).toBeInTheDocument();
    expect(screen.getByText("Custom domain added")).toBeInTheDocument();
    expect(screen.queryByText("Deploy ended")).not.toBeInTheDocument();

    // Reload at the exact URL the filter wrote and verify the filter restores.
    const savedHref = first.router.state.location.href;
    first.unmount();

    const reloaded = renderAt(savedHref);
    expect(await screen.findByText("Showing 2 of 3")).toBeInTheDocument();
    expect(screen.getByText("Instance count changed")).toBeInTheDocument();
    expect(screen.getByText("Custom domain added")).toBeInTheDocument();
    expect(screen.queryByText("Deploy ended")).not.toBeInTheDocument();

    // Re-selecting every type removes `et` from the URL.
    await user.click(screen.getByRole("button", { name: "Event types: 2" }));
    await user.click(screen.getByRole("checkbox", { name: "All events" }));
    await user.keyboard("{Escape}");

    await vi.waitFor(() =>
      expect(reloaded.router.state.location.search).toEqual({}),
    );
    expect(screen.getByText("3 events")).toBeInTheDocument();
    expect(reloaded.router.state.location.pathname).toBe(
      "/services/app/events",
    );
  });

  it("keeps ?et= in sync on static-site events and clears et on Show all events", async () => {
    mockUseQuery.mockReturnValue(feed);
    const { router } = renderAt(
      "/static/site-1/events?et=ServerFailed",
      "/static/$serviceId/events",
    );

    expect(await screen.findByText("Showing 0 of 3")).toBeInTheDocument();
    expect(router.state.location.search).toEqual({ et: "ServerFailed" });

    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: "Show all events" }));

    await vi.waitFor(() => expect(router.state.location.search).toEqual({}));
    expect(screen.getByText("3 events")).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/static/site-1/events");
  });

  it("keeps the zero-selected state when unchecking All events from a filtered URL", async () => {
    mockUseQuery.mockReturnValue(feed);
    const { router } = renderAt("/services/app/events?et=DeployEnded");
    expect(await screen.findByText("Showing 1 of 3")).toBeInTheDocument();

    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: "Event types: 1" }));
    await user.click(screen.getByRole("checkbox", { name: "Deploy ended" }));
    await user.keyboard("{Escape}");

    await vi.waitFor(() => expect(router.state.location.search).toEqual({}));
    expect(screen.getByText("No event types selected")).toBeInTheDocument();

    // Navigating to a new `?et=` while mounted re-seeds the filter.
    await act(() =>
      router.navigate({
        to: "/services/$serviceId/events",
        params: { serviceId: "app" },
        search: { et: "ExtraInstancesChanged" },
      }),
    );
    expect(await screen.findByText("Showing 1 of 3")).toBeInTheDocument();
    expect(screen.getByText("Instance count changed")).toBeInTheDocument();
    expect(screen.queryByText("Deploy ended")).not.toBeInTheDocument();
  });
});

// w3/162: Render's ServerFailed row offers a Debug dropdown linking Logs
// ([-1h, +1m]), Metrics ([-1h, +15m], i=<slug>-<suffix>) and SSH for that
// instance, disabling SSH with Render's tooltip when the instance is gone.
describe("Instance failed Debug menu (w3/162)", () => {
  function queryParamsFromHref(href: string): Record<string, string> {
    const url = new URL(href, "https://dashboard.bex.co");
    return Object.fromEntries(url.searchParams.entries());
  }

  function mockFeedWithInstances(
    serviceEvents: unknown[],
    runningIds: string[],
  ) {
    mockUseQuery.mockImplementation((doc: unknown) => {
      if (doc === ServiceEventsDocument) {
        return {
          data: { serviceEvents },
          loading: false,
          refetch: vi.fn(),
        };
      }
      if (doc === ServiceInstancesDocument) {
        return {
          data: {
            serviceInstances: runningIds.map((id) => ({
              id,
              createdAt: "2026-11-27T14:00:00Z",
              acceptsShell: true,
            })),
          },
          loading: false,
          refetch: vi.fn(),
        };
      }
      return { data: undefined, loading: false, refetch: vi.fn() };
    });
  }

  it("opens Logs, Metrics and SSH over Render's windows when the instance is still running", async () => {
    const serviceId = "srv-web";
    const instanceId = "srv-web-abc12";
    serverState.service = {
      id: serviceId,
      slug: "my-api",
      type: "web_service",
    } as NonNullable<UseServerResult["service"]>;
    mockFeedWithInstances(
      [
        {
          id: "evt-fail-1",
          type: "server_failed",
          timestamp: "2026-11-27T15:30:00.000Z",
          cursor: "c-fail-1",
          details: {
            instanceId,
            reasonCode: "oom_killed",
            memoryLimit: "512Mi",
          },
        },
      ],
      [instanceId],
    );

    renderEvents(serviceId);

    const user = userEvent.setup();
    const trigger = await screen.findByRole("button", {
      name: `Debug instance ${instanceId}`,
    });
    expect(trigger).toHaveTextContent("Debug");

    await user.click(trigger);

    const logsLink = await screen.findByRole("menuitem", { name: "Logs" });
    expect(logsLink).toHaveAttribute("href");
    const logsHref = logsLink.getAttribute("href") ?? "";
    expect(logsHref.startsWith(`/services/${serviceId}/logs?`)).toBe(true);
    const parsedLogs = parseLogSearch(queryParamsFromHref(logsHref));
    expect(parsedLogs.instance).toBe(instanceId);
    expect(parsedLogs.range).toBe("custom");
    expect(parsedLogs.rangeStart).toBe("2026-11-27T14:30:00.000Z");
    expect(parsedLogs.rangeEnd).toBe("2026-11-27T15:31:00.000Z");

    const metricsLink = screen.getByRole("menuitem", { name: "Metrics" });
    const metricsHref = metricsLink.getAttribute("href") ?? "";
    expect(metricsHref.startsWith(`/services/${serviceId}/metrics?`)).toBe(
      true,
    );
    const parsedMetrics = parseServiceMetricsSearch(
      queryParamsFromHref(metricsHref),
    );
    expect(parsedMetrics.i).toBe("my-api-abc12");
    expect(instancesFromSearch(parsedMetrics.i, serviceId)).toEqual([
      instanceId,
    ]);
    expect(parsedMetrics.range).toBe("custom");
    expect(parsedMetrics.rangeStart).toBe("2026-11-27T14:30:00.000Z");
    expect(parsedMetrics.rangeEnd).toBe("2026-11-27T15:45:00.000Z");

    const sshLink = screen.getByRole("menuitem", { name: "SSH" });
    expect(sshLink).not.toHaveAttribute("aria-disabled", "true");
    expect(sshLink).toHaveAttribute(
      "href",
      `/services/${serviceId}/shell/${instanceId.split("-").at(-1)}`,
    );
  });

  it("disables SSH with Render's tooltip when the failed instance is no longer running", async () => {
    const serviceId = "srv-web";
    const instanceId = "srv-web-gone1";
    serverState.service = {
      id: serviceId,
      slug: "my-api",
      type: "web_service",
    } as NonNullable<UseServerResult["service"]>;
    mockFeedWithInstances(
      [
        {
          id: "evt-fail-gone",
          type: "server_failed",
          timestamp: "2026-11-27T15:30:00.000Z",
          cursor: "c-fail-gone",
          details: { instanceId, reasonCode: "non_zero_exit", exitCode: 1 },
        },
      ],
      ["srv-web-other"],
    );

    renderEvents(serviceId);

    const user = userEvent.setup();
    await user.click(
      await screen.findByRole("button", {
        name: `Debug instance ${instanceId}`,
      }),
    );

    const sshItem = await screen.findByRole("menuitem", { name: "SSH" });
    expect(sshItem).toHaveAttribute("aria-disabled", "true");
    expect(sshItem).not.toHaveAttribute("href");
    expect(sshItem).toHaveAccessibleDescription(
      "You can only SSH into running instances. This one is not available.",
    );
    expect(screen.getByRole("menuitem", { name: "Logs" })).toHaveAttribute(
      "href",
    );
    expect(screen.getByRole("menuitem", { name: "Metrics" })).toHaveAttribute(
      "href",
    );
  });

  it("omits the Debug menu for whole-service failures and skips reading serviceInstances", async () => {
    const serviceId = "srv-web";
    serverState.service = {
      id: serviceId,
      slug: "my-api",
      type: "web_service",
    } as NonNullable<UseServerResult["service"]>;
    mockFeedWithInstances(
      [
        {
          id: "evt-fail-no-id",
          type: "server_failed",
          timestamp: "2026-11-27T15:30:00.000Z",
          cursor: "c-fail-no-id",
          details: { instanceId: "", reasonCode: "readiness_failed" },
        },
        {
          id: "evt-fail-service-id",
          type: "server_failed",
          timestamp: "2026-11-27T15:31:00.000Z",
          cursor: "c-fail-service-id",
          details: { instanceId: serviceId, reasonCode: "readiness_failed" },
        },
      ],
      [],
    );

    renderEvents(serviceId);

    expect(await screen.findByText("2 events")).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: /debug/i }),
    ).not.toBeInTheDocument();

    const instanceCalls = mockUseQuery.mock.calls.filter(
      ([doc]) => doc === ServiceInstancesDocument,
    );
    expect(
      instanceCalls.every(([, opts]) => (opts as { skip?: boolean })?.skip),
    ).toBe(true);
  });
});

// w4/m727: Render's `qN` opens a Free web service's Events page on its
// spin-down notice, with Upgrade now to the plan; a paid or suspended service,
// and a static site, gets none. Hibernating is not a suspension.
describe("ServiceEventsPage — Render's Free spin-down notice (w4/m727)", () => {
  const NOTICE =
    "Your free instance will spin down with inactivity, which can delay requests by 50 seconds or more.";

  function serviceWith(over: Record<string, unknown>) {
    serverState.service = {
      id: "app",
      type: "web_service",
      plan: "free",
      suspended: false,
      phase: "Running",
      ...over,
    } as NonNullable<UseServerResult["service"]>;
  }

  beforeEach(() => {
    mockUseQuery.mockReturnValue({
      data: { serviceEvents: [deployEvent()] },
      loading: false,
      refetch: vi.fn(),
    });
  });

  it.each([
    ["running", { phase: "Running" }],
    ["hibernated", { phase: "Hibernated" }],
  ])(
    "opens a %s Free web service's feed, Upgrade now going to Compute",
    async (_, over) => {
      serviceWith(over);
      renderEvents("app");

      const notice = (await screen.findByText(NOTICE)).closest(
        '[data-free-notice="spin-down"]',
      );
      expect(notice).not.toBeNull();
      expect(
        within(notice as HTMLElement).getByRole("link", {
          name: "Upgrade now",
        }),
      ).toHaveAttribute("href", "/services/app/compute");
      // Above the feed, not inside it.
      expect(notice?.nextElementSibling).toHaveTextContent("1 event");
    },
  );

  it.each([
    ["a paid web service", { plan: "starter" }],
    ["a suspended Free web service", { suspended: true }],
    ["a Free static site", { type: "static_site" }],
  ])("is absent for %s", async (_, over) => {
    serviceWith(over);
    renderEvents("app");

    expect(await screen.findByText("1 event")).toBeInTheDocument();
    expect(screen.queryByText(NOTICE)).not.toBeInTheDocument();
  });

  it("says why nothing deployed while the repository is empty, and stops once it has a commit (w4/m995)", async () => {
    serviceWith({ plan: "starter", isGithubRepoEmpty: true });
    const { unmount } = renderEvents("app");
    expect(await screen.findByRole("note")).toHaveTextContent(
      "Your service has not been deployed because the repository is empty",
    );
    unmount();

    serviceWith({ plan: "starter", isGithubRepoEmpty: false });
    renderEvents("app");
    expect(await screen.findByText("1 event")).toBeInTheDocument();
    expect(screen.queryByRole("note")).toBeNull();
  });
});

// w1/260: an API deploy's row reads Render's sentence, naming the person its
// key belongs to and the client that sent it.
describe("ServiceEventsPage — an API deploy names its client (w1/260)", () => {
  const VIEWER = "dev@example.com";
  const AGENT = "render-cli/2.1.0";

  function apiRow(
    id: string,
    trigger: Record<string, unknown>,
    email?: string,
    type = "deploy_started",
  ) {
    return row(id, type, 12, {
      deployId: `dep-${id}`,
      trigger: {
        withApiKey: true,
        userAgent: AGENT,
        ...trigger,
        user: email ? { id: `usr-${id}`, email } : null,
      },
    });
  }

  function feed(...serviceEvents: unknown[]) {
    mockUseQuery.mockReturnValue({
      data: { serviceEvents },
      loading: false,
      refetch: vi.fn(),
    });
    return renderEvents("app", VIEWER);
  }

  /** The sentence as drawn: the title's words, less the avatar's letter. */
  function drawn(sentence: string): string {
    const copy = screen.getByTitle(sentence).cloneNode(true) as HTMLElement;
    copy.querySelectorAll("[data-slot]").forEach((node) => node.remove());
    return copy.textContent ?? "";
  }

  it.each([
    [
      "en",
      `Triggered by you via ${AGENT}`,
      "Triggered by carol@example.com via API",
      `Triggered via ${AGENT}`,
    ],
    [
      "zh",
      `由你通过 ${AGENT} 触发`,
      "由 carol@example.com 通过 API 触发",
      `通过 ${AGENT} 触发`,
    ],
    [
      "ja",
      `あなたが ${AGENT} 経由でトリガー`,
      "carol@example.com が API 経由でトリガー",
      `${AGENT} 経由でトリガー`,
    ],
    [
      "ko",
      `내가 ${AGENT}(으)로 트리거`,
      "carol@example.com님이 API(으)로 트리거",
      `${AGENT}(으)로 트리거됨`,
    ],
    [
      "es",
      `Activado por ti mediante ${AGENT}`,
      "Activado por carol@example.com mediante API",
      `Activado mediante ${AGENT}`,
    ],
    [
      "pt",
      `Disparado por você via ${AGENT}`,
      "Disparado por carol@example.com via API",
      `Disparado via ${AGENT}`,
    ],
    [
      "de",
      `Von dir über ${AGENT} ausgelöst`,
      "Von carol@example.com über API ausgelöst",
      `Über ${AGENT} ausgelöst`,
    ],
    [
      "ru",
      `Запущено вами через ${AGENT}`,
      "Запущено пользователем carol@example.com через API",
      `Запущено через ${AGENT}`,
    ],
  ])("words it in %s", async (language, mine, theirs, nobodys) => {
    await ensureLanguage(language);
    await act(() => i18n.changeLanguage(language));
    try {
      feed(
        apiRow("mine", {}, VIEWER),
        apiRow("theirs", { userAgent: null }, "carol@example.com"),
        apiRow("nobodys", {}),
      );

      expect(await screen.findByTitle(mine)).toHaveTextContent(mine);
      expect(drawn(theirs)).toBe(theirs);
      expect(drawn(nobodys)).toBe(nobodys);
      // The sentence names the person, so no separate "by" item repeats them.
      expect(screen.getAllByText(/carol@example\.com/)).toHaveLength(1);
    } finally {
      await act(() => i18n.changeLanguage("en"));
    }
  });

  it.each([
    [
      { rollback: true, rollbackTargetDeployId: "dep-prior" },
      "Rollback to dep-prior by carol@example.com",
    ],
    [{ manual: true }, "Manually triggered by carol@example.com via Dashboard"],
    [{ envUpdated: true }, "Environment updated by carol@example.com"],
    [
      { updatedProperty: "Build Command" },
      "Build Command updated by carol@example.com",
    ],
  ])("keeps trigger %j ahead of API attribution", async (trigger, label) => {
    feed(apiRow("kept", trigger, "carol@example.com"));

    expect(await screen.findByTitle(label)).toBeInTheDocument();
    expect(
      screen.queryByTitle(/Triggered by carol@example.com via render-cli/),
    ).not.toBeInTheDocument();
  });

  it("uses the first deploy title without a duplicate trigger", async () => {
    feed(apiRow("first", { firstBuild: true }, VIEWER));

    expect(
      await screen.findByRole("link", { name: "First deploy started" }),
    ).toBeInTheDocument();
    expect(screen.queryByTitle(/Triggered/)).not.toBeInTheDocument();
  });

  it("identifies the API client on a static-site rollback", async () => {
    serverState.service = {
      id: "app",
      type: "static_site",
    } as NonNullable<UseServerResult["service"]>;
    feed(
      apiRow("static", { rollback: true, rollbackTargetDeployId: "dep-prior" }),
    );

    expect(
      await screen.findByTitle(`Triggered via ${AGENT}`),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("link", { name: "dep-prior" }),
    ).not.toBeInTheDocument();
  });

  it.each(["build_started", "pipeline_minutes_exhausted"])(
    "names the client on %s",
    async (type) => {
      feed(apiRow("fact", {}, undefined, type));

      expect(
        await screen.findByTitle(`Triggered via ${AGENT}`),
      ).toBeInTheDocument();
    },
  );

  it("keeps the cleared build cache beside the sentence", async () => {
    feed(apiRow("cache", { clearCache: true }));

    expect(
      await screen.findByTitle(`Triggered via ${AGENT}`),
    ).toBeInTheDocument();
    expect(screen.getByText("Build cache cleared")).toBeInTheDocument();
  });

  it("shows the client as text only, whatever it holds", async () => {
    const hostile = "<img src=x onerror=alert(1)> {user} $t(common.appName)";
    const { container } = feed(apiRow("hostile", { userAgent: hostile }));

    expect(
      await screen.findByTitle(`Triggered via ${hostile}`),
    ).toHaveTextContent(`Triggered via ${hostile}`);
    expect(container.querySelector("img")).toBeNull();
  });

  it("names nobody for a key with no person behind it", async () => {
    feed(
      row("keyonly", "deploy_started", 12, {
        deployId: "dep-keyonly",
        trigger: {
          withApiKey: true,
          userAgent: null,
          user: { id: "0f9d2c1e-key-client", email: "" },
        },
      }),
    );

    expect(await screen.findByTitle("Triggered via API")).toBeInTheDocument();
    expect(screen.queryByText(/key-client/)).not.toBeInTheDocument();
  });

  it("addresses the reader on their own Dashboard deploy", async () => {
    feed(
      apiRow(
        "dash",
        { withApiKey: false, userAgent: null, manual: true },
        VIEWER,
      ),
    );

    expect(
      await screen.findByTitle("Manually triggered by you via Dashboard"),
    ).toBeInTheDocument();
    expect(screen.queryByText(VIEWER)).not.toBeInTheDocument();
  });
});

// w3-routine/246: a row with no trigger sentence names who acted on its own
// "by" line. The viewer reads "by you" there, as the trigger sentences and
// Cron Runs word it and as Render titles "Suspended by you"; another member
// keeps their email and avatar (w1/m648, w4/602).
describe("ServiceEventsPage — the viewer's own actions read by you (w3-routine/246)", () => {
  const VIEWER = "dev@example.com";
  const avatar = (key: string) => ({
    __typename: "PresignedDownload",
    url: `https://api.bex.test/v1/avatars/${key}`,
  });
  const viewer = {
    id: "usr-viewer",
    email: VIEWER,
    avatarDownload: avatar("me"),
  };
  const carol = {
    id: "usr-carol",
    email: "carol@example.com",
    avatarDownload: avatar("carol"),
  };

  function feed(...serviceEvents: unknown[]) {
    mockUseQuery.mockReturnValue({
      data: { serviceEvents },
      loading: false,
      refetch: vi.fn(),
    });
    return renderEvents("app", VIEWER);
  }

  it("words the viewer's own suspend, resume, deploy end, restart and restore as by you", async () => {
    feed(
      row("suspend", "suspender_added", 12, {
        actor: "user",
        suspendedByUser: viewer,
      }),
      row("resume", "suspender_removed", 11, {
        actor: "user",
        resumedByUser: viewer,
      }),
      row("ended", "deploy_ended", 10, {
        deployId: "dep-ended",
        deployStatus: "succeeded",
        triggeredByUser: "usr-viewer",
      }),
      row("restart", "server_restarted", 9, { triggeredByUser: "usr-viewer" }),
      row("restore", "disk_snapshot_restored", 8, {
        triggeredByUser: "usr-viewer",
      }),
    );

    for (const title of [
      "Suspended",
      "Resumed",
      "Server restarted",
      "Disk snapshot restored",
    ]) {
      expect(await screen.findByText(title)).toBeInTheDocument();
    }
    expect(screen.getAllByText("by you")).toHaveLength(5);
    // No row names the viewer by email, and none draws their avatar.
    expect(screen.queryByText(new RegExp(VIEWER))).not.toBeInTheDocument();
    expect(
      screen.queryByRole("img", { name: `User-uploaded Avatar for ${VIEWER}` }),
    ).not.toBeInTheDocument();
  });

  it("reads the viewer's own email in any case as by you", async () => {
    feed(
      row("suspend", "suspender_added", 12, {
        actor: "user",
        suspendedByUser: { id: "usr-viewer", email: " Dev@Example.COM " },
      }),
    );

    expect(await screen.findByText("by you")).toBeInTheDocument();
  });

  it("names another member by email with their avatar", async () => {
    feed(
      row("suspend", "suspender_added", 12, {
        actor: "user",
        suspendedByUser: carol,
      }),
      row("ended", "deploy_ended", 10, {
        deployId: "dep-ended",
        deployStatus: "succeeded",
        triggeredByUser: "usr-carol",
      }),
    );

    expect(await screen.findByText("Suspended")).toBeInTheDocument();
    expect(screen.getAllByText("by carol@example.com")).toHaveLength(2);
    expect(
      screen.getByRole("img", {
        name: "User-uploaded Avatar for carol@example.com",
      }),
    ).toHaveAttribute("src", "https://api.bex.test/v1/avatars/carol");
    expect(screen.queryByText("by you")).not.toBeInTheDocument();
  });

  it("keeps an actor that names no person as it reads today", async () => {
    feed(
      row("ended", "deploy_ended", 10, {
        deployId: "dep-ended",
        deployStatus: "succeeded",
        triggeredByUser: "usr-removed",
      }),
    );

    expect(await screen.findByText("by usr-removed")).toBeInTheDocument();
    expect(screen.queryByText("by you")).not.toBeInTheDocument();
  });

  it("words it in the viewer's language", async () => {
    await ensureLanguage("de");
    await act(() => i18n.changeLanguage("de"));
    try {
      feed(
        row("suspend", "suspender_added", 12, {
          actor: "user",
          suspendedByUser: viewer,
        }),
      );

      expect(await screen.findByText("von dir")).toBeInTheDocument();
    } finally {
      await act(() => i18n.changeLanguage("en"));
    }
  });
});

// w38/m1052: failed job_run_ended rows display localized exit code, OOM memory
// limit, eviction reason, or 30-day timeout copy (never cron's 12-hour copy),
// while succeeded, canceled, and legacy rows show no failure reason.
describe("ServiceEventsPage — job_run_ended failure reasons (w38/m1052)", () => {
  const evict = "Size of ephemeral filesystem exceeded the limit of 1GB.";

  function feed(...serviceEvents: unknown[]) {
    mockUseQuery.mockReturnValue({
      data: { serviceEvents },
      loading: false,
      refetch: vi.fn(),
    });
    return renderEvents("app", "dev@example.com");
  }

  it("renders every failed job_run_ended variant and omits reasons on succeeded/canceled/legacy rows", async () => {
    feed(
      row("job-exit", "job_run_ended", 10, {
        status: "failed",
        reasonCode: "non_zero_exit",
        exitCode: 42,
      }),
      row("job-oom", "job_run_ended", 9, {
        status: "failed",
        reasonCode: "oom_killed",
        exitCode: 137,
        memoryLimit: "2Gi",
      }),
      row("job-oom-legacy", "job_run_ended", 8, {
        status: "failed",
        reasonCode: "oom_killed",
        exitCode: 137,
      }),
      row("job-evict-reason", "job_run_ended", 7, {
        status: "failed",
        reasonCode: "evicted",
        evictionReason: evict,
      }),
      row("job-evict-bare", "job_run_ended", 6, {
        status: "failed",
        reasonCode: "evicted",
      }),
      row("job-timeout", "job_run_ended", 5, {
        status: "failed",
        reasonCode: "timed_out",
      }),
      row("job-image", "job_run_ended", 4, {
        status: "failed",
        reasonCode: "image_pull_backoff",
      }),
      row("job-legacy-fail", "job_run_ended", 4, {
        status: "failed",
      }),
      row("job-succeeded", "job_run_ended", 3, {
        status: "succeeded",
        reasonCode: "non_zero_exit",
        exitCode: 1,
      }),
      row("job-canceled", "job_run_ended", 2, {
        status: "canceled",
        reasonCode: "timed_out",
      }),
    );

    expect(
      await screen.findByText("The job exited with status 42."),
    ).toBeInTheDocument();
    expect(
      screen.getByText(
        "The job ran out of memory (2 GB limit) and was stopped.",
      ),
    ).toBeInTheDocument();
    expect(
      screen.getByText("The job ran out of memory and was stopped."),
    ).toBeInTheDocument();
    expect(
      screen.getByText(
        `The job was evicted from its node before it finished. ${evict}`,
      ),
    ).toBeInTheDocument();
    expect(
      screen.getByText("The job was evicted from its node before it finished."),
    ).toBeInTheDocument();
    expect(
      screen.getByText("The job hit the 30-day limit and was stopped."),
    ).toBeInTheDocument();
    expect(
      screen.getByText("The runtime could not pull the configured image."),
    ).toBeInTheDocument();
    // Never cron's 12-hour timeout copy, and never any failure text for the
    // succeeded (exit 1) or canceled (timed_out) rows.
    expect(screen.queryByText(/12-hour/)).not.toBeInTheDocument();
    expect(
      screen.queryByText("The job exited with status 1."),
    ).not.toBeInTheDocument();
    expect(
      screen.getAllByText("The job hit the 30-day limit and was stopped."),
    ).toHaveLength(1);
  });
});

// w37/024: only a superseded deploy_ended carries reasonCode "superseded".
// Its row says so once, in the Deploys rows' words (w3-routine/266). Every
// other cancel reason the deploy code writes omits reasonCode, and its row
// displays its own cancel reason without claiming a newer deploy replaced it.
describe("ServiceEventsPage — deploy_ended superseded reasonCode (w37/024)", () => {
  const SUPERSEDED_COPY = "A newer deploy replaced this deploy.";

  function feed(...serviceEvents: unknown[]) {
    mockUseQuery.mockReturnValue({
      data: { serviceEvents },
      loading: false,
      refetch: vi.fn(),
    });
    return renderEvents("app", "dev@example.com");
  }

  it.each([
    [
      "superseded by newer release",
      "Superseded by a newer release",
      "superseded_by_newer_release",
      [] as Array<{ name: string; value: string }>,
      "Canceled when a newer deploy started",
    ],
    [
      "superseded by deploy id",
      "Superseded by dep-newer01",
      "superseded_by",
      [{ name: "deploy", value: "dep-newer01" }],
      "Canceled when dep-newer01 started",
    ],
  ])(
    "says once that a newer deploy replaced this one for %s",
    async (_, cancelReason, code, params, sentence) => {
      feed(
        row("sup", "deploy_ended", 10, {
          deployId: "dep-sup",
          deployStatus: "canceled",
          cancelReason,
          cancelReasonTemplate: { code, params, remainder: "", parts: [] },
          reasonCode: "superseded",
        }),
      );

      expect(
        await screen.findByText(
          (_text, el) => el?.tagName === "P" && el.textContent === sentence,
        ),
      ).toBeInTheDocument();
      expect(screen.queryByText(cancelReason)).not.toBeInTheDocument();
      expect(screen.queryByText(SUPERSEDED_COPY)).not.toBeInTheDocument();
    },
  );

  it("links the deploy that replaced this one", async () => {
    feed(
      row("sup", "deploy_ended", 10, {
        deployId: "dep-sup",
        deployStatus: "canceled",
        cancelReason: "Superseded by dep-newer01",
        cancelReasonTemplate: {
          code: "superseded_by",
          params: [{ name: "deploy", value: "dep-newer01" }],
          remainder: "",
          parts: [],
        },
        reasonCode: "superseded",
      }),
    );

    expect(
      await screen.findByRole("link", { name: "dep-newer01" }),
    ).toHaveAttribute("href", "/services/app/deploys/dep-newer01");
  });

  // Every step carries its deploy's cancel reason, and only a step that was
  // canceled itself says so (w3-routine/269).
  const SUPERSEDED_STEP = {
    deployId: "dep-sup",
    cancelReason: "Superseded by dep-newer01",
    cancelReasonTemplate: {
      code: "superseded_by",
      params: [{ name: "deploy", value: "dep-newer01" }],
      remainder: "",
      parts: [],
    },
  };

  it("words a canceled build's superseded deploy once", async () => {
    feed(
      row("build", "build_ended", 10, {
        ...SUPERSEDED_STEP,
        status: "canceled",
        reasonCode: "superseded",
      }),
    );

    expect(
      await screen.findByText(
        (_text, el) =>
          el?.tagName === "P" &&
          el.textContent === "Canceled when dep-newer01 started",
      ),
    ).toBeInTheDocument();
    expect(screen.queryByText(SUPERSEDED_COPY)).not.toBeInTheDocument();
  });

  it.each([
    ["build_started", "", "Build started"],
    ["build_ended", "succeeded", "Build ended"],
    ["pre_deploy_started", "", "Pre-deploy started"],
  ])(
    "says nothing of the cancel on a %s row that was not canceled (%s)",
    async (type, status, title) => {
      const { container } = feed(
        row("step", type, 10, { ...SUPERSEDED_STEP, status, reasonCode: "" }),
      );

      expect(await screen.findByText(title)).toBeInTheDocument();
      expect(container).not.toHaveTextContent(
        /superseded|canceled|dep-newer01/i,
      );
    },
  );

  it("keeps the superseded sentence on a build with no cancel reason", async () => {
    feed(
      row("build", "build_ended", 10, {
        deployId: "dep-sup",
        status: "canceled",
        reasonCode: "superseded",
      }),
    );

    expect(await screen.findByText(SUPERSEDED_COPY)).toBeInTheDocument();
  });

  it.each([
    ["user cancel", "", null],
    [
      "suspend cancel",
      "Canceled when the service was suspended",
      {
        code: "canceled_suspended",
        params: [],
        remainder: "",
        parts: [],
      },
    ],
    [
      "legacy suspend cancel",
      "Canceled: the service was suspended",
      {
        code: "canceled_suspended",
        params: [],
        remainder: "",
        parts: [],
      },
    ],
    [
      "restart cancel",
      "Canceled by restart dep-restart01, which kept the running release: what this deploy was applying was not deployed",
      {
        code: "canceled_by_restart",
        params: [{ name: "deploy", value: "dep-restart01" }],
        remainder: "",
        parts: [],
      },
    ],
    [
      "canceled along with deploy",
      "Canceled along with dep-newer02",
      {
        code: "canceled_along_with",
        params: [{ name: "deploy", value: "dep-newer02" }],
        remainder: "",
        parts: [],
      },
    ],
    [
      "canceled along with newer",
      "Canceled along with a newer deploy",
      {
        code: "canceled_along_with_newer",
        params: [],
        remainder: "",
        parts: [],
      },
    ],
    [
      "service gone",
      "The service no longer exists",
      {
        code: "restart_service_gone",
        params: [],
        remainder: "",
        parts: [],
      },
    ],
    [
      "restart wait timed out",
      "The deploy this restart waited for did not finish within 3h0m0s",
      {
        code: "restart_wait_timed_out",
        params: [{ name: "wait", value: "3h0m0s" }],
        remainder: "",
        parts: [],
      },
    ],
    [
      "deploy wait timed out",
      "The deploy this one waited for did not finish within 3h0m0s",
      {
        code: "deploy_wait_timed_out",
        params: [{ name: "wait", value: "3h0m0s" }],
        remainder: "",
        parts: [],
      },
    ],
    [
      "deferred deploy could not run",
      'the deploy could not run: conflict: service "web" is suspended',
      null,
    ],
    [
      "deferred restart could not run",
      'the restart could not run: conflict: service "web" is suspended',
      null,
    ],
    [
      "deferred rollback could not run",
      'the rollback could not run: conflict: service "web" is suspended',
      null,
    ],
    ["build trigger failed", "the build trigger failed", null],
    ["planned service deleted", "the service was deleted", null],
    ["planned service suspended", "the service is suspended", null],
    [
      "planned service unlinked",
      "the service was unlinked from the build source",
      null,
    ],
    ["carrier build canceled", "build bld-abc123 was canceled", null],
  ])(
    "omits the superseded sentence for %s",
    async (_, cancelReason, cancelReasonTemplate) => {
      feed(
        row("cancel", "deploy_ended", 10, {
          deployId: "dep-cancel",
          deployStatus: "canceled",
          cancelReason,
          cancelReasonTemplate,
          reasonCode: "",
        }),
      );

      expect(await screen.findByText("Deploy ended")).toBeInTheDocument();
      if (cancelReason) {
        const expectedText =
          cancelReasonTemplate?.code === "canceled_suspended"
            ? "Canceled when the service was suspended"
            : cancelReason;
        expect(screen.getByText(expectedText)).toBeInTheDocument();
      }
      expect(screen.queryByText(SUPERSEDED_COPY)).not.toBeInTheDocument();
    },
  );
});

// w3-routine/266: the row names who canceled the deploy, as the Deploys rows do.
describe("ServiceEventsPage — who canceled a deploy (w3-routine/266)", () => {
  function canceledFeed(reason: Record<string, unknown>) {
    mockUseQuery.mockReturnValue({
      data: {
        serviceEvents: [
          row("cancel", "deploy_ended", 10, {
            deployId: "dep-cancel",
            deployStatus: "canceled",
            cancelReason: "",
            cancelReasonTemplate: null,
            reasonCode: "",
            reason: {
              canceledBy: null,
              canceledWithApiKey: false,
              newDeploy: null,
              ...reason,
            },
          }),
        ],
      },
      loading: false,
      refetch: vi.fn(),
    });
    return renderEvents("app", "dev@example.com");
  }
  const person = (email: string) => ({
    id: "usr-1",
    email,
    avatarDownload: null,
  });

  it.each([
    [false, "Canceled by you"],
    [true, "Canceled by you via API"],
  ])(
    "calls the viewer you (API key: %s), beside the ban icon",
    async (canceledWithApiKey, sentence) => {
      const { container } = canceledFeed({
        canceledBy: person("dev@example.com"),
        canceledWithApiKey,
      });

      expect(await screen.findByText(sentence)).toBeInTheDocument();
      expect(container.querySelector(".lucide-ban")).toBeInTheDocument();
      expect(
        container.querySelector(".lucide-circle-check"),
      ).not.toBeInTheDocument();
    },
  );

  it.each([
    [false, /^Canceled by .*sam@example\.com$/],
    [true, /^Canceled by .*sam@example\.com via API$/],
  ])(
    "names another member by email (API key: %s)",
    async (canceledWithApiKey, sentence) => {
      canceledFeed({
        canceledBy: person("sam@example.com"),
        canceledWithApiKey,
      });

      const user = await screen.findByTestId("deploy-canceled-by-user");
      expect(user.closest("p")).toHaveTextContent(sentence);
    },
  );

  it("adds no sentence for a cancel that names nobody", async () => {
    canceledFeed({});

    expect(await screen.findByText("Deploy ended")).toBeInTheDocument();
    expect(screen.queryByText(/^Canceled (by|when)/)).not.toBeInTheDocument();
  });
});

// w3-routine/300: a cron run's end names who triggered it in `user`. When
// someone canceled it, `user` and `reason.canceledBy` are that person instead.
describe("ServiceEventsPage — who canceled or triggered a cron run (w3-routine/300)", () => {
  const VIEWER = "dev@example.com";
  const person = (email: string) => ({
    id: `usr-${email}`,
    email,
    avatarDownload: { url: `https://api.bex.test/v1/avatars/${email}` },
  });
  const avatar = {
    name: "User-uploaded Avatar for sam@example.com",
  };

  async function cronRunEnded(details: Record<string, unknown>) {
    mockUseQuery.mockReturnValue({
      data: {
        serviceEvents: [
          row("run", "cron_job_run_ended", 10, {
            status: "succeeded",
            user: null,
            reason: null,
            ...details,
          }),
        ],
      },
      loading: false,
      refetch: vi.fn(),
    });
    renderEvents("app", VIEWER);
    expect(await screen.findByText("Cron run finished")).toBeInTheDocument();
  }
  const canceledBy = (user: ReturnType<typeof person>) => ({
    status: "canceled",
    user,
    reason: { canceledBy: user, canceledWithApiKey: false },
  });

  it("says a run the viewer canceled was canceled by you, and not that it ran by you", async () => {
    await cronRunEnded(canceledBy(person(VIEWER)));

    expect(screen.getByText("Canceled by you")).toBeInTheDocument();
    expect(screen.queryByText("by you")).not.toBeInTheDocument();
  });

  it("names another member who canceled a run once, with their avatar", async () => {
    await cronRunEnded(canceledBy(person("sam@example.com")));

    const sentence = screen.getByTestId("deploy-canceled-by-user").closest("p");
    expect(sentence).toHaveTextContent(/^Canceled by .*sam@example\.com$/);
    expect(screen.getByRole("img", avatar)).toBeInTheDocument();
    expect(screen.getAllByText(/sam@example\.com/)).toHaveLength(1);
  });

  it.each(["succeeded", "failed"])(
    "says a run the viewer triggered that %s is by you",
    async (status) => {
      await cronRunEnded({ status, user: person(VIEWER) });

      expect(screen.getByText("by you")).toBeInTheDocument();
      expect(screen.queryByText(/^Canceled by/)).not.toBeInTheDocument();
    },
  );

  it("names another member who triggered a run, with their avatar", async () => {
    await cronRunEnded({ user: person("sam@example.com") });

    expect(screen.getByText("by sam@example.com")).toBeInTheDocument();
    expect(screen.getByRole("img", avatar)).toBeInTheDocument();
  });

  // A suspension by the platform stops a run nobody canceled.
  it("does not say the viewer canceled a run of theirs the platform stopped", async () => {
    await cronRunEnded({ status: "canceled", user: person(VIEWER) });

    expect(screen.getByText("by you")).toBeInTheDocument();
    expect(screen.queryByText(/^Canceled by/)).not.toBeInTheDocument();
  });

  it.each([
    ["a scheduled run", {}],
    ["a scheduled run the platform stopped", { status: "canceled" }],
    [
      "a run an account since deleted canceled",
      {
        status: "canceled",
        user: { id: "usr-gone", email: "", avatarDownload: null },
        reason: { canceledBy: null, canceledWithApiKey: false },
      },
    ],
  ])("names nobody on %s", async (_, details) => {
    await cronRunEnded(details);

    expect(screen.queryByText(/\bby\b/)).not.toBeInTheDocument();
  });
});
