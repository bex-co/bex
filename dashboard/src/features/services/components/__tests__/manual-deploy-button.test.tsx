import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { ManualDeployButton } from "@/features/services/components/manual-deploy-button";
import type { ServiceView } from "@/features/services/types";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import {
  toResourceSnapshot,
  type ResourceActionInput,
} from "@/features/capabilities/lib/resource-actions";
import { mockCapabilities } from "@/test/mocks/capabilities";
import { usePipelineMinutesExceeded } from "@/features/usage/hooks/use-pipeline-minutes-exceeded";

const mockNavigate = vi.fn();
vi.mock("@tanstack/react-router", () => ({
  useNavigate: () => mockNavigate,
  Link: ({
    to,
    hash,
    children,
    className,
  }: {
    to: string;
    hash?: string;
    children: React.ReactNode;
    className?: string;
  }) => (
    <a href={hash ? `${to}#${hash}` : to} className={className}>
      {children}
    </a>
  ),
}));

const trigger = vi.fn();
const restart = vi.fn();
vi.mock("@/features/services/hooks/use-trigger-deploy", () => ({
  useTriggerDeploy: () => ({ deploying: false, trigger, restart }),
}));

const apolloQuery = vi.fn();
vi.mock("@apollo/client/react", () => ({
  useApolloClient: () => ({ query: apolloQuery }),
}));

const buildSourceBuildsState: {
  builds: Array<{
    id: string;
    buildSourceId: string;
    status: string;
    succeeded: boolean;
    commitId: string | null;
    commitUrl: string | null;
    imageRef: string | null;
    imageSha: string | null;
    createdAt: string | null;
  }>;
  loading: boolean;
  error: Error | undefined;
  refetch: ReturnType<typeof vi.fn>;
} = {
  builds: [],
  loading: false,
  error: undefined,
  refetch: vi.fn(),
};
vi.mock("@/features/services/hooks/use-build-sources", () => ({
  useBuildSourceBuilds: () => buildSourceBuildsState,
}));

// The commit picker's reads (w2/m861): the branch's latest commits, and a
// lookup per ref the list does not hold, recorded in lookedUp.
interface PickerCommitFixture {
  id: string;
  shortId: string;
  message: string;
  url: string;
}
function commitFixture(id: string, message: string): PickerCommitFixture {
  return {
    id,
    shortId: id.slice(0, 7),
    message,
    url: `https://github.com/bex-co/bex/commit/${id}`,
  };
}
const LISTED = commitFixture(
  "abcdef1234567890abcdef1234567890abcdef12",
  "Fix the header\n\nA longer body",
);
const latestCommits: {
  commits: PickerCommitFixture[] | undefined;
  loading: boolean;
  error: unknown;
  unlistable: boolean;
  refetch: ReturnType<typeof vi.fn>;
} = {
  commits: [LISTED],
  loading: false,
  error: undefined,
  unlistable: false,
  refetch: vi.fn(),
};
let lookupAnswers: Record<
  string,
  { commit: PickerCommitFixture | null; error?: unknown }
> = {};
const lookupRefetch = vi.fn();
const lookedUp: string[] = [];
vi.mock("@/features/services/hooks/use-repo-commits", () => ({
  LATEST_COMMITS: 10,
  useLatestCommits: () => latestCommits,
  useCommitLookup: (_serviceId: string, ref: string) => {
    if (ref === "") {
      return {
        commit: undefined,
        loading: false,
        error: undefined,
        refetch: lookupRefetch,
      };
    }
    if (!lookedUp.includes(ref)) lookedUp.push(ref);
    const answer = lookupAnswers[ref] ?? { commit: null };
    return {
      commit: answer.error ? undefined : answer.commit,
      loading: false,
      error: answer.error,
      refetch: lookupRefetch,
    };
  },
}));

const VIEW_DEPLOYS = { onViewDeploys: expect.any(Function) };
const refresh = vi.fn();
const allowedDeploy: ResourceActionInput[] = [
  { action: "deploy", outcome: "allowed", reason: null, precondition: null },
];
const deniedDeploy: ResourceActionInput[] = [
  {
    action: "deploy",
    outcome: "denied",
    reason: "insufficient_permission",
    precondition: null,
  },
];
const allowedRestart: ResourceActionInput[] = [
  { action: "restart", outcome: "allowed", reason: null, precondition: null },
];
let deployRows = allowedDeploy;
let serverRows: ResourceActionInput[] = allowedRestart;
const useServerActionsSpy = vi.fn();
vi.mock("@/features/capabilities/hooks/use-resource-actions", () => ({
  useDeployActions: () => ({
    status: "ready",
    snapshot: toResourceSnapshot(workspaceId, "web", deployRows),
    refresh,
  }),
  useServerActions: (serviceId: string | null) => {
    useServerActionsSpy(serviceId);
    return {
      status: "ready",
      snapshot: toResourceSnapshot(workspaceId, "web", serverRows),
      refresh,
    };
  },
}));

let workspaceId = "tea-test";
vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => ({ currentWorkspaceId: workspaceId }),
}));

function svc(overrides: Partial<ServiceView> = {}): ServiceView {
  return {
    id: "web",
    name: "web",
    slug: null,
    type: "web_service",
    suspended: false,
    phase: "Running",
    url: "https://web.onbex.co",
    internalAddress: null,
    createdAt: null,
    sshAddress: null,
    replicas: 1,
    revision: "r1",
    plan: "starter",
    schedule: null,
    command: null,
    runs: [],
    repo: null,
    branch: null,
    rootDir: null,
    runtime: null,
    builder: null,
    buildCommand: null,
    startCommand: null,
    dockerfilePath: null,
    dockerContext: null,
    registryCredentialId: null,
    buildFilter: null,
    autoDeploy: null,
    autoDeployTrigger: null,
    notifyOnFail: null,
    notificationsToSend: null,
    healthCheckPath: null,
    preDeployCommand: null,
    renderSubdomainPolicy: null,
    publishPath: null,
    routes: [],
    headers: [],
    ipAllowList: null,
    ipAllowListEntries: null,
    maintenanceMode: null,
    outboundIps: null,
    ...overrides,
  };
}

beforeEach(() => {
  workspaceId = "tea-test";
  deployRows = allowedDeploy;
  serverRows = allowedRestart;
  useServerActionsSpy.mockReset();
  vi.mocked(useCapabilities).mockReturnValue(mockCapabilities());
  refresh.mockReset().mockResolvedValue(undefined);
  apolloQuery.mockReset().mockResolvedValue({
    data: {
      deployActions: allowedDeploy,
      serverActions: allowedRestart,
      viewerCapabilities: {
        ...mockCapabilities(),
        fresh: true,
        grants: [{ action: "can_create", outcome: "allowed", reason: null }],
      },
    },
  });
  mockNavigate.mockReset();
  trigger.mockReset();
  restart.mockReset();
  buildSourceBuildsState.builds = [];
  buildSourceBuildsState.loading = false;
  buildSourceBuildsState.error = undefined;
  buildSourceBuildsState.refetch.mockReset();
  latestCommits.commits = [LISTED];
  latestCommits.loading = false;
  latestCommits.error = undefined;
  latestCommits.unlistable = false;
  latestCommits.refetch.mockReset();
  lookupAnswers = {};
  lookupRefetch.mockReset();
  lookedUp.length = 0;
});

describe("ManualDeployButton permission freshness", () => {
  const repo = { repo: "https://github.com/bex-co/bex", autoDeploy: true };

  describe.each([
    ["Deploy latest commit", null],
    ["Clear build cache & deploy", null],
    ["Restart service", "Restart"],
    ["Deploy a specific commit", "Deploy commit"],
  ] as const)("%s", (menuItem, confirm) => {
    it.each(["denied", "unavailable"])(
      "dispatches nothing when the fresh decision is %s",
      async (outcome) => {
        if (outcome === "unavailable") {
          apolloQuery.mockRejectedValue(new Error("permission request failed"));
        } else {
          apolloQuery.mockResolvedValue({
            data: {
              deployActions: [
                {
                  action: "deploy",
                  outcome: "denied",
                  reason: "insufficient_permission",
                  precondition: null,
                },
              ],
            },
          });
        }
        const user = userEvent.setup();
        render(<ManualDeployButton service={svc(repo)} pending={false} />);
        await user.click(screen.getByRole("button", { name: "Manual Deploy" }));
        await user.click(screen.getByRole("menuitem", { name: menuItem }));
        if (confirm === "Deploy commit") {
          await user.click(screen.getByRole("radio", { name: /abcdef1/ }));
        }
        if (confirm) {
          await user.click(screen.getByRole("button", { name: confirm }));
        }
        expect(trigger, menuItem).not.toHaveBeenCalled();
        expect(restart, menuItem).not.toHaveBeenCalled();
        expect(mockNavigate, menuItem).not.toHaveBeenCalled();
      },
    );
  });

  it.each(["workspace", "resource", "generation"])(
    "discards a restart confirmation after the %s changes",
    async (change) => {
      const user = userEvent.setup();
      const { rerender } = render(
        <ManualDeployButton service={svc()} pending={false} />,
      );
      await user.click(screen.getByRole("button", { name: "Manual Deploy" }));
      await user.click(
        screen.getByRole("menuitem", { name: "Restart service" }),
      );
      expect(screen.getByRole("alertdialog")).toBeInTheDocument();
      if (change === "workspace") workspaceId = "tea-second";
      if (change === "generation") {
        vi.mocked(useCapabilities).mockReturnValue(
          mockCapabilities({ generation: 2 }),
        );
      }
      rerender(
        <ManualDeployButton
          service={svc(
            change === "resource" ? { id: "other", name: "other" } : {},
          )}
          pending={false}
        />,
      );
      expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
      expect(restart).not.toHaveBeenCalled();
    },
  );

  it("discards the commit draft after access changes", async () => {
    const user = userEvent.setup();
    const { rerender } = render(
      <ManualDeployButton service={svc(repo)} pending={false} />,
    );
    await user.click(screen.getByRole("button", { name: "Manual Deploy" }));
    await user.click(
      screen.getByRole("menuitem", { name: "Deploy a specific commit" }),
    );
    await user.type(screen.getByLabelText("Commit SHA"), "header");
    await user.click(screen.getByRole("radio", { name: /abcdef1/ }));
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ generation: 2 }),
    );
    rerender(<ManualDeployButton service={svc(repo)} pending={false} />);
    expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Manual Deploy" }));
    await user.click(
      screen.getByRole("menuitem", { name: "Deploy a specific commit" }),
    );
    expect(screen.getByLabelText("Commit SHA")).toHaveValue("");
    expect(screen.getByRole("radio", { name: /abcdef1/ })).not.toBeChecked();
    expect(
      screen.getByRole("button", { name: "Deploy commit" }),
    ).toBeDisabled();
    expect(trigger).not.toHaveBeenCalled();
  });

  // Render's role table gives a Contributor "Trigger service deploys", and
  // its Manual Deploy menu offers a specific commit as a deploy (w9/m622).
  it("offers a Contributor every Manual Deploy entry and deploys a specific commit", async () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "CONTRIBUTOR", canCreate: false }),
    );
    // The fresh recheck reads the deploy decision alone: a Contributor holds
    // no can_create, and the deploy still goes through.
    apolloQuery.mockResolvedValue({
      data: {
        deployActions: allowedDeploy,
        serverActions: allowedRestart,
        viewerCapabilities: {
          ...mockCapabilities({ role: "CONTRIBUTOR", canCreate: false }),
          fresh: true,
          grants: [
            {
              action: "can_create",
              outcome: "denied",
              reason: "insufficient_permission",
            },
          ],
        },
      },
    });
    trigger.mockResolvedValue("dep-contrib-pin");
    const user = userEvent.setup();
    render(<ManualDeployButton service={svc(repo)} pending={false} />);
    await user.click(screen.getByRole("button", { name: "Manual Deploy" }));
    for (const name of [
      "Deploy latest commit",
      "Deploy a specific commit",
      "Clear build cache & deploy",
      "Restart service",
    ]) {
      expect(screen.getByRole("menuitem", { name })).not.toHaveAttribute(
        "aria-disabled",
        "true",
      );
    }
    await user.click(
      screen.getByRole("menuitem", { name: "Deploy a specific commit" }),
    );
    await user.click(screen.getByRole("radio", { name: /abcdef1/ }));
    await user.click(screen.getByRole("button", { name: "Deploy commit" }));
    await waitFor(() =>
      expect(trigger).toHaveBeenCalledExactlyOnceWith("web", {
        commitId: LISTED.id,
        disableAutoDeploy: true,
      }),
    );
  });

  // A service whose release never went live names no_running_instance on the
  // restart row while deploys stay allowed: only Restart is held, with the
  // row's reason, and choosing it opens nothing.
  it("holds Restart service with the restart row's reason while deploys stay allowed", async () => {
    serverRows = [
      {
        action: "restart",
        outcome: "allowed",
        reason: null,
        precondition: "no_running_instance",
      },
    ];
    const user = userEvent.setup();
    render(<ManualDeployButton service={svc()} pending={false} />);
    await user.click(screen.getByRole("button", { name: "Manual Deploy" }));
    const item = screen.getByRole("menuitem", { name: "Restart service" });
    expect(item).toHaveAttribute("aria-disabled", "true");
    await user.hover(item);
    const tooltip = await screen.findByRole("tooltip");
    expect(tooltip).toHaveTextContent(
      "This service has no live deploy yet. Deploy it first, or wait for a running deploy to go live.",
    );
    // Too long for a phone's width on one line.
    expect(tooltip.closest('[data-slot="tooltip-content"]')).toHaveClass(
      "max-w-(--radix-tooltip-content-available-width)",
    );
    await user.click(item);
    expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
    expect(restart).not.toHaveBeenCalled();
    expect(
      screen.getByRole("menuitem", { name: "Deploy latest reference" }),
    ).not.toHaveAttribute("aria-disabled", "true");
  });

  // A live service linked to a build source that has not built: a deploy has
  // no build to ship, and a restart re-runs the live release (w27/m1143).
  it("restarts a service whose deploy waits for its build source", async () => {
    deployRows = [
      {
        action: "deploy",
        outcome: "allowed",
        reason: null,
        precondition: "build_source_not_built",
      },
    ];
    restart.mockResolvedValue("dep-9");
    const user = userEvent.setup();
    render(
      <ManualDeployButton
        service={svc({ buildSourceId: "bs-1" })}
        pending={false}
      />,
    );
    await user.click(screen.getByRole("button", { name: "Manual Deploy" }));
    const deploy = screen.getByRole("menuitem", {
      name: "Deploy latest build",
    });
    expect(deploy).toHaveAttribute("aria-disabled", "true");
    await user.hover(deploy);
    expect(await screen.findByRole("tooltip")).toHaveTextContent(
      "This service's build source has not built yet. Build it first.",
    );
    await user.click(screen.getByRole("menuitem", { name: "Restart service" }));
    await user.click(screen.getByRole("button", { name: "Restart" }));
    await waitFor(() => expect(restart).toHaveBeenCalledWith("web"));
  });

  // The restart confirm rechecks the restart row, not the deploy decision: a
  // fresh denial dispatches nothing.
  it("dispatches no restart when the fresh restart decision is denied", async () => {
    apolloQuery.mockResolvedValue({
      data: {
        deployActions: allowedDeploy,
        serverActions: [
          {
            action: "restart",
            outcome: "denied",
            reason: "insufficient_permission",
            precondition: null,
          },
        ],
      },
    });
    const user = userEvent.setup();
    render(<ManualDeployButton service={svc()} pending={false} />);
    await user.click(screen.getByRole("button", { name: "Manual Deploy" }));
    await user.click(screen.getByRole("menuitem", { name: "Restart service" }));
    await user.click(screen.getByRole("button", { name: "Restart" }));
    expect(restart).not.toHaveBeenCalled();
    expect(mockNavigate).not.toHaveBeenCalled();
  });

  // A Viewer and a Billing member get no deploy: every entry is held with
  // the role's reason, and choosing one opens nothing.
  it("holds every entry with the role's reason when deploy and restart are denied", async () => {
    deployRows = deniedDeploy;
    serverRows = [{ ...deniedDeploy[0], action: "restart" }];
    const user = userEvent.setup();
    render(<ManualDeployButton service={svc(repo)} pending={false} />);
    await user.click(screen.getByRole("button", { name: "Manual Deploy" }));
    for (const name of [
      "Deploy latest commit",
      "Deploy a specific commit",
      "Clear build cache & deploy",
      "Restart service",
    ]) {
      const item = screen.getByRole("menuitem", { name });
      expect(item).toHaveAttribute("aria-disabled", "true");
    }
    await user.hover(
      screen.getByRole("menuitem", { name: "Deploy a specific commit" }),
    );
    expect(
      await screen.findAllByText(
        "Your role can’t perform this action. Ask a workspace admin.",
      ),
    ).not.toHaveLength(0);
    await user.click(
      screen.getByRole("menuitem", { name: "Deploy a specific commit" }),
    );
    expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
    expect(trigger).not.toHaveBeenCalled();
  });
});

describe("ManualDeployButton — navigate to the new deploy's page (w9/m1/t004)", () => {
  it("navigates to the new deploy's page once the trigger resolves an id", async () => {
    trigger.mockResolvedValue("dep-new-1");
    const user = userEvent.setup();
    render(<ManualDeployButton service={svc()} pending={false} />);

    await user.click(screen.getByRole("button", { name: /Manual Deploy/i }));
    await user.click(screen.getByText("Deploy latest reference"));

    expect(trigger).toHaveBeenCalledWith("web", VIEW_DEPLOYS);
    expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
    await waitFor(() =>
      expect(mockNavigate).toHaveBeenCalledWith({
        to: "/services/$serviceId/deploys/$deployId",
        params: { serviceId: "web", deployId: "dep-new-1" },
      }),
    );
  });

  it("does not navigate when the trigger fails (already toasted, no deploy id)", async () => {
    trigger.mockResolvedValue(null);
    const user = userEvent.setup();
    render(<ManualDeployButton service={svc()} pending={false} />);

    await user.click(screen.getByRole("button", { name: /Manual Deploy/i }));
    await user.click(screen.getByText("Deploy latest reference"));

    expect(trigger).toHaveBeenCalledWith("web", VIEW_DEPLOYS);
    expect(mockNavigate).not.toHaveBeenCalled();
  });

  it("Clear build cache & deploy triggers with clearCache=clear (w3/m46 Render parity)", async () => {
    trigger.mockResolvedValue("dep-clear-1");
    const user = userEvent.setup();
    render(
      <ManualDeployButton
        service={svc({ repo: "https://github.com/bex-co/bex" })}
        pending={false}
      />,
    );

    await user.click(screen.getByRole("button", { name: /Manual Deploy/i }));
    await user.click(screen.getByText("Clear build cache & deploy"));

    // The plain deploy sends no options; only clear-cache passes clearCache.
    expect(trigger).toHaveBeenCalledWith("web", {
      clearCache: "clear",
      ...VIEW_DEPLOYS,
    });
    await waitFor(() =>
      expect(mockNavigate).toHaveBeenCalledWith({
        to: "/services/$serviceId/deploys/$deployId",
        params: { serviceId: "web", deployId: "dep-clear-1" },
      }),
    );
  });

  it("offers no build cache to clear on an image-backed service (w4/m141)", async () => {
    const user = userEvent.setup();
    render(<ManualDeployButton service={svc()} pending={false} />);

    await user.click(screen.getByRole("button", { name: /Manual Deploy/i }));
    expect(
      screen.queryByText("Clear build cache & deploy"),
    ).not.toBeInTheDocument();
  });

  it("offers no Restart service for a cron job (Render: not supported, w8/040)", async () => {
    const user = userEvent.setup();
    render(
      <ManualDeployButton
        service={svc({ type: "cron_job" })}
        pending={false}
      />,
    );

    await user.click(screen.getByRole("button", { name: /Manual Deploy/i }));
    expect(screen.queryByText("Restart service")).not.toBeInTheDocument();
  });

  it("Restart service confirms, then restarts on the running release and opens its deploy (w1/m148)", async () => {
    restart.mockResolvedValue("dep-restart-1");
    const user = userEvent.setup();
    render(<ManualDeployButton service={svc()} pending={false} />);

    await user.click(screen.getByRole("button", { name: /Manual Deploy/i }));
    await user.click(screen.getByText("Restart service"));

    // The header used to restart with no confirmation, through the same
    // parameter-free trigger as "Deploy latest", which built the branch head.
    const dialog = await screen.findByRole("alertdialog");
    expect(dialog).toHaveTextContent(
      "web restarts on the commit or image it is running now. Commits pushed since are not deployed.",
    );
    expect(restart).not.toHaveBeenCalled();
    await user.click(screen.getByRole("button", { name: "Restart" }));

    expect(restart).toHaveBeenCalledWith("web");
    expect(trigger).not.toHaveBeenCalled();
    await waitFor(() =>
      expect(mockNavigate).toHaveBeenCalledWith({
        to: "/services/$serviceId/deploys/$deployId",
        params: { serviceId: "web", deployId: "dep-restart-1" },
      }),
    );
  });

  it("cancelling the restart confirmation restarts nothing", async () => {
    const user = userEvent.setup();
    render(<ManualDeployButton service={svc()} pending={false} />);

    await user.click(screen.getByRole("button", { name: /Manual Deploy/i }));
    await user.click(screen.getByText("Restart service"));
    await user.click(await screen.findByRole("button", { name: "Cancel" }));

    expect(restart).not.toHaveBeenCalled();
    expect(trigger).not.toHaveBeenCalled();
  });
});

describe("ManualDeployButton — Deploy a specific commit (w1/m148, Render parity)", () => {
  const repo = {
    repo: "https://github.com/bex-co/bex",
    branch: "main",
    autoDeploy: true,
  };
  const SHA = "f3284af44e2f00fbfe2b2f10f04ae5243e1e2bdf";

  async function openCommitDialog(
    service: ServiceView,
    user = userEvent.setup(),
  ) {
    render(<ManualDeployButton service={service} pending={false} />);
    await user.click(screen.getByRole("button", { name: /Manual Deploy/i }));
    await user.click(screen.getByText("Deploy a specific commit"));
    await screen.findByRole("alertdialog");
    return user;
  }

  it("is offered only for a repo-backed service that is not a cron job", async () => {
    const user = userEvent.setup();
    const { unmount } = render(
      <ManualDeployButton service={svc()} pending={false} />,
    );
    await user.click(screen.getByRole("button", { name: /Manual Deploy/i }));
    expect(
      screen.queryByText("Deploy a specific commit"),
    ).not.toBeInTheDocument();
    unmount();

    render(
      <ManualDeployButton
        service={svc({ ...repo, type: "cron_job" })}
        pending={false}
      />,
    );
    await user.click(screen.getByRole("button", { name: /Manual Deploy/i }));
    expect(
      screen.queryByText("Deploy a specific commit"),
    ).not.toBeInTheDocument();
  });

  it("deploys a commit picked from the branch's latest and turns auto-deploy off in one mutation, then opens the deploy", async () => {
    trigger.mockResolvedValue("dep-pin-1");
    const older = commitFixture(SHA, "Older work");
    latestCommits.commits = [LISTED, older];
    const user = await openCommitDialog(svc(repo));

    const dialog = screen.getByRole("alertdialog");
    expect(dialog).toHaveTextContent(
      "Deploy your service at a specified commit from any branch.",
    );
    expect(dialog).toHaveTextContent(
      "Auto-Deploy will be disabled for this service to prevent accidental deploys.",
    );
    // Render's columns: the short SHA linking to the commit, and the
    // message's first line with the whole message on hover.
    const link = within(dialog).getByRole("link", { name: "abcdef1" });
    expect(link).toHaveAttribute("href", LISTED.url);
    expect(within(dialog).getByText("Fix the header")).toHaveAttribute(
      "title",
      "Fix the header\n\nA longer body",
    );
    const confirm = screen.getByRole("button", { name: "Deploy commit" });
    expect(confirm).toBeDisabled();
    await user.click(screen.getByRole("radio", { name: /f3284af/ }));
    await user.click(confirm);

    // One write pins the commit and turns auto-deploy off (w4/m431): no
    // follow-up setAutoDeploy a push could land in front of.
    expect(trigger).toHaveBeenCalledExactlyOnceWith("web", {
      commitId: SHA,
      disableAutoDeploy: true,
    });
    await waitFor(() =>
      expect(mockNavigate).toHaveBeenCalledWith({
        to: "/services/$serviceId/deploys/$deployId",
        params: { serviceId: "web", deployId: "dep-pin-1" },
      }),
    );
    expect(lookedUp).toEqual([]);
  });

  it.each(["", "ftp://example.com/c", "//example.com/c"])(
    "shows a commit's SHA as plain text, still selectable, when it has no web URL: %s",
    async (url) => {
      latestCommits.commits = [{ ...LISTED, url }];
      const user = await openCommitDialog(svc(repo));
      const sha = screen.getByText("abcdef1");
      expect(sha.closest("a")).toBeNull();
      await user.click(sha);
      expect(screen.getByRole("radio", { name: /abcdef1/ })).toBeChecked();
    },
  );

  it("shows no auto-deploy warning when auto-deploy is already off", async () => {
    await openCommitDialog(svc({ ...repo, autoDeploy: false }));
    expect(screen.getByRole("alertdialog")).not.toHaveTextContent(
      "will be disabled",
    );
  });

  it("scrolls inside a short window, so its title and buttons stay reachable (w3-routine/257)", async () => {
    await openCommitDialog(svc(repo));
    expect(screen.getByRole("alertdialog")).toHaveClass(
      "max-h-dvh",
      "overflow-y-auto",
    );
  });

  it("filters the list as the user types, and Enter takes a lone match", async () => {
    latestCommits.commits = [LISTED, commitFixture(SHA, "Older work")];
    const user = await openCommitDialog(svc(repo));
    await user.type(screen.getByLabelText("Commit SHA"), "older{Enter}");
    expect(screen.queryByRole("radio", { name: /abcdef1/ })).toBeNull();
    expect(screen.getByRole("radio", { name: /f3284af/ })).toBeChecked();
    expect(screen.getByTestId("commit-picker-status")).toHaveTextContent(
      "1 matching commit",
    );
    expect(lookedUp).toEqual([]);
  });

  // A SHA, URL or ref is looked up once typing rests for use-commit-picker's
  // LOOKUP_DEBOUNCE_MS. These tests freeze the clock and move it themselves,
  // so a CPU stall mid-typing cannot settle a prefix ("f3284a") into a lookup
  // of its own, and the lookup is pinned to the moment typing has rested.
  describe("once typing rests", () => {
    const LOOKUP_DEBOUNCE_MS = 500;
    let user: ReturnType<typeof userEvent.setup>;

    beforeEach(() => {
      vi.useFakeTimers();
      // Testing Library settles each user action, and each findBy*, on a 0 ms
      // timer it advances only on a clock it takes for Jest's.
      vi.stubGlobal("jest", { advanceTimersByTime: vi.advanceTimersByTime });
      user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    });
    afterEach(() => {
      vi.unstubAllGlobals();
      vi.useRealTimers();
    });

    function rest(ms: number) {
      act(() => {
        vi.advanceTimersByTime(ms);
      });
    }

    /** Types text, and checks ref is looked up only once typing has rested. */
    async function typeUntilLookedUp(
      search: HTMLElement,
      text: string,
      ref: string,
    ) {
      const before = [...lookedUp];
      await user.type(search, text);
      rest(LOOKUP_DEBOUNCE_MS - 1);
      expect(lookedUp).toEqual(before);
      rest(1);
      expect(lookedUp).toEqual([...before, ref]);
    }

    it.each([
      ["a short SHA", "f3284af", "f3284af"],
      ["a full SHA", SHA, SHA],
      [
        "a commit URL",
        `https://github.com/bex-co/bex/commit/${SHA}?diff=split`,
        SHA,
      ],
    ])(
      "looks %s up when no listed commit has it, and deploys what it finds",
      async (_kind, typed, ref) => {
        trigger.mockResolvedValue("dep-pin-2");
        lookupAnswers = { [ref]: { commit: commitFixture(SHA, "Found it") } };
        await openCommitDialog(svc(repo), user);
        await typeUntilLookedUp(
          screen.getByLabelText("Commit SHA"),
          typed,
          ref,
        );
        await user.click(screen.getByRole("radio", { name: /Found it/ }));
        await user.click(screen.getByRole("button", { name: "Deploy commit" }));
        expect(trigger).toHaveBeenCalledExactlyOnceWith("web", {
          commitId: SHA,
          disableAutoDeploy: true,
        });
      },
    );

    it("shows Render's sentence for each search that finds nothing", async () => {
      await openCommitDialog(svc(repo), user);
      const search = screen.getByLabelText("Commit SHA");

      await user.type(search, "no such words");
      expect(screen.getByTestId("commit-picker-status")).toHaveTextContent(
        "No recent commit on main matches “no such words”. Search a SHA to find an older commit.",
      );
      await user.click(screen.getByRole("button", { name: "Reset search" }));
      expect(search).toHaveValue("");
      expect(search).toHaveFocus();

      await typeUntilLookedUp(search, "deadbee", "deadbee");
      expect(screen.getByText(/No commit matches/)).toHaveTextContent(
        "No commit matches deadbee.",
      );
      await user.clear(search);

      await user.type(search, "https://github.com/bex-co/bex/pull/12");
      expect(screen.getByTestId("commit-picker-status")).toHaveTextContent(
        "That link isn't a commit. Paste a commit URL.",
      );
      await user.clear(search);

      lookupAnswers = { cafe123: { commit: null, error: new Error("down") } };
      await typeUntilLookedUp(search, "cafe123", "cafe123");
      expect(screen.getByText(/Couldn't look up/)).toHaveTextContent(
        "Couldn't look up cafe123.",
      );
      await user.click(screen.getByRole("button", { name: "Retry" }));
      expect(lookupRefetch).toHaveBeenCalledOnce();
      expect(
        screen.getByRole("button", { name: "Deploy commit" }),
      ).toBeDisabled();
      expect(trigger).not.toHaveBeenCalled();
    });
  });

  it("offers Retry when the latest commits cannot load, and says when the branch has none", async () => {
    latestCommits.commits = undefined;
    latestCommits.error = new Error("down");
    const user = await openCommitDialog(svc(repo));
    expect(screen.getByTestId("commit-picker-status")).toHaveTextContent(
      "Couldn't load the latest commits.",
    );
    await user.click(screen.getByRole("button", { name: "Retry" }));
    expect(latestCommits.refetch).toHaveBeenCalledOnce();
    await user.click(screen.getByRole("button", { name: "Cancel" }));

    latestCommits.error = undefined;
    latestCommits.commits = [];
    await user.click(screen.getByRole("button", { name: /Manual Deploy/i }));
    await user.click(screen.getByText("Deploy a specific commit"));
    expect(await screen.findByTestId("commit-picker-status")).toHaveTextContent(
      "No commits on main yet.",
    );
    expect(screen.queryByRole("button", { name: "Retry" })).toBeNull();
  });

  it("forgets the search and the choice when the dialog is cancelled", async () => {
    const user = await openCommitDialog(svc(repo));
    await user.type(screen.getByLabelText("Commit SHA"), "header");
    await user.click(screen.getByRole("radio", { name: /abcdef1/ }));
    await user.click(screen.getByRole("button", { name: "Cancel" }));

    await user.click(screen.getByRole("button", { name: /Manual Deploy/i }));
    await user.click(screen.getByText("Deploy a specific commit"));
    expect(await screen.findByLabelText("Commit SHA")).toHaveValue("");
    expect(screen.getByRole("radio", { name: /abcdef1/ })).not.toBeChecked();
    expect(trigger).not.toHaveBeenCalled();
  });

  it("drops a choice the search hides, as Render's picker does", async () => {
    const user = await openCommitDialog(svc(repo));
    await user.click(screen.getByRole("radio", { name: /abcdef1/ }));
    const confirm = screen.getByRole("button", { name: "Deploy commit" });
    expect(confirm).toBeEnabled();
    await user.type(screen.getByLabelText("Commit SHA"), "no such words");
    expect(confirm).toBeDisabled();
  });

  describe("a repository whose commits bex cannot list", () => {
    beforeEach(() => {
      latestCommits.commits = undefined;
      latestCommits.unlistable = true;
    });

    it("keeps the typed-SHA field and deploys the entered SHA", async () => {
      trigger.mockResolvedValue("dep-pin-3");
      const user = await openCommitDialog(svc(repo));
      expect(screen.queryByRole("radiogroup")).toBeNull();
      await user.type(screen.getByLabelText("Commit SHA"), ` ${SHA} `);
      await user.click(screen.getByRole("button", { name: "Deploy commit" }));
      expect(trigger).toHaveBeenCalledExactlyOnceWith("web", {
        commitId: SHA,
        disableAutoDeploy: true,
      });
    });

    it("keeps confirm disabled and explains a malformed SHA", async () => {
      const user = await openCommitDialog(svc(repo));
      const confirm = screen.getByRole("button", { name: "Deploy commit" });
      expect(confirm).toBeDisabled();

      await user.type(screen.getByLabelText("Commit SHA"), "main");
      expect(
        screen.getByText("Enter a commit SHA: 7 to 40 hexadecimal characters."),
      ).toBeInTheDocument();
      expect(confirm).toBeDisabled();
      expect(trigger).not.toHaveBeenCalled();
    });
  });

  it("does not open a deploy the server refused", async () => {
    trigger.mockResolvedValue(null);
    const user = await openCommitDialog(svc(repo));
    await user.click(screen.getByRole("radio", { name: /abcdef1/ }));
    await user.click(screen.getByRole("button", { name: "Deploy commit" }));
    await waitFor(() =>
      expect(trigger).toHaveBeenCalledExactlyOnceWith("web", {
        commitId: LISTED.id,
        disableAutoDeploy: true,
      }),
    );
    expect(mockNavigate).not.toHaveBeenCalled();
  });
});

describe("ManualDeployButton — Build-Source-linked service (w2/m612 t004)", () => {
  const linked = { buildSourceId: "bds-mono", repo: null };

  it("shows Deploy latest build and Deploy a specific build… (never Deploy latest reference or git-only items)", async () => {
    trigger.mockResolvedValue("dep-bds-latest");
    const user = userEvent.setup();
    render(<ManualDeployButton service={svc(linked)} pending={false} />);

    await user.click(screen.getByRole("button", { name: /Manual Deploy/i }));
    expect(
      screen.getByRole("menuitem", { name: "Deploy latest build" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("menuitem", { name: "Deploy a specific build…" }),
    ).toBeInTheDocument();
    expect(
      screen.queryByText("Deploy latest reference"),
    ).not.toBeInTheDocument();
    expect(screen.queryByText("Deploy latest commit")).not.toBeInTheDocument();
    expect(
      screen.queryByText("Deploy a specific commit"),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByText("Clear build cache & deploy"),
    ).not.toBeInTheDocument();

    await user.click(
      screen.getByRole("menuitem", { name: "Deploy latest build" }),
    );
    expect(trigger).toHaveBeenCalledExactlyOnceWith("web", VIEW_DEPLOYS);
    await waitFor(() =>
      expect(mockNavigate).toHaveBeenCalledWith({
        to: "/services/$serviceId/deploys/$deployId",
        params: { serviceId: "web", deployId: "dep-bds-latest" },
      }),
    );
  });

  it("lets the user pick a succeeded build, disables non-succeeded builds, triggers with buildId, and navigates", async () => {
    trigger.mockResolvedValue("dep-bds-picked");
    buildSourceBuildsState.builds = [
      {
        id: "bld-failed01",
        buildSourceId: "bds-mono",
        status: "failed",
        succeeded: false,
        commitId: "1111111aaaa",
        commitUrl: null,
        imageRef: null,
        imageSha: null,
        createdAt: "2026-11-23T12:00:00Z",
      },
      {
        id: "bld-ok00002",
        buildSourceId: "bds-mono",
        status: "succeeded",
        succeeded: true,
        commitId: "abcdef123456",
        commitUrl: null,
        imageRef: null,
        imageSha: null,
        createdAt: "2026-11-23T11:00:00Z",
      },
    ];

    const user = userEvent.setup();
    render(<ManualDeployButton service={svc(linked)} pending={false} />);
    await user.click(screen.getByRole("button", { name: /Manual Deploy/i }));
    await user.click(
      screen.getByRole("menuitem", { name: "Deploy a specific build…" }),
    );

    const dialog = await screen.findByRole("alertdialog");
    expect(dialog).toHaveTextContent("Deploy a specific build");
    const confirm = screen.getByRole("button", { name: "Deploy build" });
    expect(confirm).toBeDisabled();

    const failedRow = screen.getByRole("button", { name: /bld-failed01/ });
    expect(failedRow).toBeDisabled();
    expect(failedRow).toHaveTextContent("Failed");

    const okRow = screen.getByRole("button", { name: /bld-ok00002/ });
    expect(okRow).toBeEnabled();
    expect(okRow).toHaveTextContent("Succeeded");
    expect(okRow).toHaveTextContent("abcdef1");

    await user.click(okRow);
    expect(okRow).toHaveAttribute("aria-pressed", "true");
    expect(confirm).toBeEnabled();

    await user.click(confirm);
    expect(trigger).toHaveBeenCalledExactlyOnceWith("web", {
      buildId: "bld-ok00002",
    });
    await waitFor(() =>
      expect(mockNavigate).toHaveBeenCalledWith({
        to: "/services/$serviceId/deploys/$deployId",
        params: { serviceId: "web", deployId: "dep-bds-picked" },
      }),
    );
  });

  it("offers Deploy a specific build… to a Contributor, as a deploy (w9/m622)", async () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "CONTRIBUTOR", canCreate: false }),
    );
    const user = userEvent.setup();
    render(<ManualDeployButton service={svc(linked)} pending={false} />);
    await user.click(screen.getByRole("button", { name: /Manual Deploy/i }));
    expect(
      screen.getByRole("menuitem", { name: "Deploy latest build" }),
    ).not.toHaveAttribute("aria-disabled", "true");
    expect(
      screen.getByRole("menuitem", { name: "Deploy a specific build…" }),
    ).not.toHaveAttribute("aria-disabled", "true");
  });

  it("shows empty and error+retry states in the build picker", async () => {
    buildSourceBuildsState.error = new Error("upstream down");
    const user = userEvent.setup();
    const { rerender } = render(
      <ManualDeployButton service={svc(linked)} pending={false} />,
    );
    await user.click(screen.getByRole("button", { name: /Manual Deploy/i }));
    await user.click(
      screen.getByRole("menuitem", { name: "Deploy a specific build…" }),
    );
    expect(
      screen.getByText("Couldn't load builds for this Build Source."),
    ).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Try again" }));
    expect(buildSourceBuildsState.refetch).toHaveBeenCalledOnce();

    buildSourceBuildsState.error = undefined;
    buildSourceBuildsState.builds = [];
    rerender(<ManualDeployButton service={svc(linked)} pending={false} />);
    expect(
      screen.getByText(/This Build Source has no builds yet/),
    ).toBeInTheDocument();
  });
});

// Render's Manual Deploy (`sFe`, w3/108): while the workspace's pipeline minutes
// are spent the whole menu is disabled, Restart included, and hovering it shows
// "You’ve used up the maximum number of pipeline minutes specified by your
// spend limit. Learn more." with both links.
describe("ManualDeployButton — pipeline minutes spent (w3/108)", () => {
  const repo = { repo: "https://github.com/bex-co/bex", autoDeploy: true };

  it("disables the whole menu and explains why, with Render's links", async () => {
    vi.mocked(usePipelineMinutesExceeded).mockReturnValue(true);
    const user = userEvent.setup();
    render(<ManualDeployButton service={svc(repo)} pending={false} />);
    const button = screen.getByRole("button", { name: "Manual Deploy" });
    expect(button).toBeDisabled();
    await user.click(button);
    expect(screen.queryByRole("menuitem")).not.toBeInTheDocument();

    await user.hover(button.parentElement!);
    const notice = await screen.findByRole("tooltip");
    expect(notice).toHaveTextContent(
      "You’ve used up the maximum number of pipeline minutes specified by your spend limit.Learn more.",
    );
    expect(
      within(notice).getByRole("link", { name: "pipeline minutes" }),
    ).toHaveAttribute("href", "/workspace/settings#build-pipeline");
    expect(
      within(notice).getByRole("link", { name: "Learn more" }),
    ).toHaveAttribute(
      "href",
      "https://bex.co/docs/platform/free-and-plan-limits#usage-runs-out",
    );
    expect(trigger).not.toHaveBeenCalled();
    expect(restart).not.toHaveBeenCalled();
  });

  it("opens the menu as before while minutes remain", async () => {
    const user = userEvent.setup();
    render(<ManualDeployButton service={svc(repo)} pending={false} />);
    const button = screen.getByRole("button", { name: "Manual Deploy" });
    expect(button).toBeEnabled();
    await user.click(button);
    expect(
      screen.getByRole("menuitem", { name: "Deploy latest commit" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("menuitem", { name: "Restart service" }),
    ).toBeInTheDocument();
  });
});

// Render's `_ye` and `confirmThenDeploy` (w4/m993).
describe("ManualDeployButton — Override policy asks before canceling (w4/m993)", () => {
  const repo = { repo: "https://github.com/bex-co/bex", autoDeploy: true };

  function answerOverlap(policy: "wait" | "override", inProgress: boolean) {
    apolloQuery.mockImplementation(
      async (opts: {
        query: { definitions: { name?: { value: string } }[] };
      }) => {
        const name = opts.query.definitions[0]?.name?.value;
        if (name === "WorkspaceOverlappingDeployPolicy") {
          return {
            data: {
              workspace: { id: workspaceId, overlappingDeployPolicy: policy },
            },
          };
        }
        if (name === "Deploys") {
          return {
            data: { deploys: inProgress ? [{ id: "dep-running" }] : [] },
          };
        }
        return {
          data: { deployActions: allowedDeploy, serverActions: allowedRestart },
        };
      },
    );
  }

  async function openMenu(user: ReturnType<typeof userEvent.setup>) {
    await user.click(screen.getByRole("button", { name: "Manual Deploy" }));
  }

  it("asks first, links the running deploy, and Never mind triggers nothing", async () => {
    answerOverlap("override", true);
    const user = userEvent.setup();
    render(<ManualDeployButton service={svc(repo)} pending={false} />);
    await openMenu(user);
    await user.click(
      screen.getByRole("menuitem", { name: "Deploy latest commit" }),
    );

    const dialog = await screen.findByRole("alertdialog");
    expect(dialog).toHaveTextContent("Cancel in-progress deploy?");
    expect(dialog).toHaveTextContent(
      "Another deploy is in progress. Triggering a new deploy will cancel the in-progress deploy.",
    );
    expect(dialog).toHaveTextContent(
      "To instead wait for the in-progress deploy to complete, you can change your workspace's overlapping deploy policy.",
    );
    expect(
      within(dialog).getByRole("link", { name: "deploy" }),
    ).toHaveAttribute("href", "/services/$serviceId/deploys/$deployId");
    expect(
      within(dialog).getByRole("link", { name: "overlapping deploy policy" }),
    ).toHaveAttribute("href", "/workspace/settings#overlapping-deploy-policy");
    expect(trigger).not.toHaveBeenCalled();

    await user.click(
      within(dialog).getByRole("button", { name: "Never mind" }),
    );
    expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
    expect(trigger).not.toHaveBeenCalled();
    expect(mockNavigate).not.toHaveBeenCalled();
  });

  it("Confirm runs the deploy", async () => {
    answerOverlap("override", true);
    trigger.mockResolvedValue("dep-new-1");
    const user = userEvent.setup();
    render(<ManualDeployButton service={svc(repo)} pending={false} />);
    await openMenu(user);
    await user.click(
      screen.getByRole("menuitem", { name: "Clear build cache & deploy" }),
    );
    await user.click(
      within(await screen.findByRole("alertdialog")).getByRole("button", {
        name: "Confirm",
      }),
    );
    await waitFor(() =>
      expect(trigger).toHaveBeenCalledExactlyOnceWith("web", {
        clearCache: "clear",
        ...VIEW_DEPLOYS,
      }),
    );
  });

  it("asks before a specific commit's own dialog opens", async () => {
    answerOverlap("override", true);
    const user = userEvent.setup();
    render(<ManualDeployButton service={svc(repo)} pending={false} />);
    await openMenu(user);
    await user.click(
      screen.getByRole("menuitem", { name: "Deploy a specific commit" }),
    );
    const ask = await screen.findByRole("alertdialog");
    expect(ask).toHaveTextContent("Cancel in-progress deploy?");
    await user.click(within(ask).getByRole("button", { name: "Confirm" }));
    expect(
      await screen.findByRole("radio", { name: /abcdef1/ }),
    ).toBeInTheDocument();
    expect(trigger).not.toHaveBeenCalled();
  });

  it.each([
    ["override", false],
    ["wait", true],
  ] as const)(
    "does not ask under %s with a deploy in progress: %s",
    async (policy, inProgress) => {
      answerOverlap(policy, inProgress);
      trigger.mockResolvedValue("dep-new-1");
      const user = userEvent.setup();
      render(<ManualDeployButton service={svc(repo)} pending={false} />);
      await openMenu(user);
      await user.click(
        screen.getByRole("menuitem", { name: "Deploy latest commit" }),
      );
      await waitFor(() => expect(trigger).toHaveBeenCalledOnce());
      expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
    },
  );

  it("never asks for Restart", async () => {
    answerOverlap("override", true);
    const user = userEvent.setup();
    render(<ManualDeployButton service={svc(repo)} pending={false} />);
    await openMenu(user);
    await user.click(screen.getByRole("menuitem", { name: "Restart service" }));
    const dialog = await screen.findByRole("alertdialog");
    expect(dialog).not.toHaveTextContent("Cancel in-progress deploy?");
  });

  it("asks before deploying latest reference on an image service, and links static site deploys under /static (w35/m1082)", async () => {
    answerOverlap("override", true);
    trigger.mockResolvedValue("dep-img-1");
    const user = userEvent.setup();
    const { rerender } = render(
      <ManualDeployButton service={svc()} pending={false} />,
    );
    await openMenu(user);
    await user.click(
      screen.getByRole("menuitem", { name: "Deploy latest reference" }),
    );
    const imgAsk = await screen.findByRole("alertdialog");
    expect(imgAsk).toHaveTextContent("Cancel in-progress deploy?");
    expect(trigger).not.toHaveBeenCalled();
    await user.click(within(imgAsk).getByRole("button", { name: "Confirm" }));
    await waitFor(() =>
      expect(trigger).toHaveBeenCalledExactlyOnceWith("web", VIEW_DEPLOYS),
    );

    rerender(
      <ManualDeployButton
        service={svc({ ...repo, type: "static_site" })}
        pending={false}
      />,
    );
    await openMenu(user);
    await user.click(
      screen.getByRole("menuitem", { name: "Deploy latest commit" }),
    );
    const staticAsk = await screen.findByRole("alertdialog");
    expect(
      within(staticAsk).getByRole("link", { name: "deploy" }),
    ).toHaveAttribute("href", "/static/$serviceId/deploys/$deployId");
    await user.click(
      within(staticAsk).getByRole("button", { name: "Never mind" }),
    );
    expect(trigger).toHaveBeenCalledTimes(1);
  });

  it("asks before Deploy latest build and Deploy a specific build on a build-source-linked service (w35/m1082)", async () => {
    answerOverlap("override", true);
    buildSourceBuildsState.builds = [
      {
        id: "bld-ok00002",
        buildSourceId: "bds-mono",
        status: "succeeded",
        succeeded: true,
        commitId: "abcdef123456",
        commitUrl: null,
        imageRef: null,
        imageSha: null,
        createdAt: "2026-11-23T11:00:00Z",
      },
    ];
    const user = userEvent.setup();
    render(
      <ManualDeployButton
        service={svc({ buildSourceId: "bds-mono", repo: null })}
        pending={false}
      />,
    );

    await openMenu(user);
    await user.click(
      screen.getByRole("menuitem", { name: "Deploy latest build" }),
    );
    const latestAsk = await screen.findByRole("alertdialog");
    expect(latestAsk).toHaveTextContent("Cancel in-progress deploy?");
    await user.click(
      within(latestAsk).getByRole("button", { name: "Never mind" }),
    );
    expect(trigger).not.toHaveBeenCalled();

    await openMenu(user);
    await user.click(
      screen.getByRole("menuitem", { name: "Deploy a specific build…" }),
    );
    const buildAsk = await screen.findByRole("alertdialog");
    expect(buildAsk).toHaveTextContent("Cancel in-progress deploy?");
    await user.click(within(buildAsk).getByRole("button", { name: "Confirm" }));
    expect(
      await screen.findByRole("button", { name: /bld-ok00002/ }),
    ).toBeInTheDocument();
    expect(trigger).not.toHaveBeenCalled();
  });

  it("deploys anyway when the lookup fails", async () => {
    apolloQuery.mockRejectedValue(new Error("offline"));
    const user = userEvent.setup();
    render(<ManualDeployButton service={svc(repo)} pending={false} />);
    await openMenu(user);
    await user.click(
      screen.getByRole("menuitem", { name: "Deploy latest commit" }),
    );
    // The permission recheck reads the same failing client, so nothing is
    // dispatched, but the override dialog never held the user back.
    expect(screen.queryByText("Cancel in-progress deploy?")).toBeNull();
  });
});

describe("ManualDeployButton — Render's items per source (w4/m993)", () => {
  it("offers no Restart for a static site or a suspended service, and keeps it for a running web service", async () => {
    const user = userEvent.setup();
    const { rerender } = render(
      <ManualDeployButton
        service={svc({ type: "static_site" })}
        pending={false}
      />,
    );
    await user.click(screen.getByRole("button", { name: "Manual Deploy" }));
    expect(screen.queryByText("Restart service")).not.toBeInTheDocument();
    expect(useServerActionsSpy).toHaveBeenLastCalledWith(null);
    await user.keyboard("{Escape}");

    rerender(
      <ManualDeployButton service={svc({ suspended: true })} pending={false} />,
    );
    await user.click(screen.getByRole("button", { name: "Manual Deploy" }));
    expect(screen.queryByText("Restart service")).not.toBeInTheDocument();
    expect(useServerActionsSpy).toHaveBeenLastCalledWith(null);
    await user.keyboard("{Escape}");

    rerender(<ManualDeployButton service={svc()} pending={false} />);
    await user.click(screen.getByRole("button", { name: "Manual Deploy" }));
    expect(screen.getByText("Restart service")).toBeInTheDocument();
    expect(useServerActionsSpy).toHaveBeenLastCalledWith("web");
  });

  it("links a Build-Source-linked service to Manage builds", async () => {
    const user = userEvent.setup();
    render(
      <ManualDeployButton
        service={svc({ buildSourceId: "bds-mono", repo: null })}
        pending={false}
      />,
    );
    await user.click(screen.getByRole("button", { name: "Manual Deploy" }));
    expect(screen.getByRole("link", { name: "Manage builds" })).toHaveAttribute(
      "href",
      "/build-sources/$buildSourceId",
    );
  });

  it("with minutes spent, a linked service keeps only Deploy a specific build and Manage builds usable", async () => {
    vi.mocked(usePipelineMinutesExceeded).mockReturnValue(true);
    const user = userEvent.setup();
    render(
      <ManualDeployButton
        service={svc({ buildSourceId: "bds-mono", repo: null })}
        pending={false}
      />,
    );
    const button = screen.getByRole("button", { name: "Manual Deploy" });
    expect(button).toBeEnabled();
    await user.click(button);
    for (const name of ["Deploy latest build", "Restart service"]) {
      expect(screen.getByRole("menuitem", { name })).toHaveAttribute(
        "aria-disabled",
        "true",
      );
    }
    expect(
      screen.getByRole("menuitem", { name: "Deploy a specific build…" }),
    ).not.toHaveAttribute("aria-disabled", "true");
    expect(screen.getByRole("link", { name: "Manage builds" })).toBeVisible();
    const item = screen.getByRole("menuitem", { name: "Deploy latest build" });
    await user.hover(item);
    expect(await screen.findByRole("tooltip")).toHaveTextContent(
      "Your workspace has used up its pipeline minutes.",
    );
    await user.click(item);
    expect(trigger).not.toHaveBeenCalled();

    // Deploy a specific build… opens the build picker and deploys an existing
    // build without consuming pipeline minutes (w35/m1082).
    buildSourceBuildsState.builds = [
      {
        id: "bld-ok00002",
        buildSourceId: "bds-mono",
        status: "succeeded",
        succeeded: true,
        commitId: "abcdef123456",
        commitUrl: null,
        imageRef: null,
        imageSha: null,
        createdAt: "2026-11-23T11:00:00Z",
      },
    ];
    trigger.mockResolvedValue("dep-bds-spent");
    await user.click(
      screen.getByRole("menuitem", { name: "Deploy a specific build…" }),
    );
    await user.click(
      await screen.findByRole("button", { name: /bld-ok00002/ }),
    );
    await user.click(screen.getByRole("button", { name: "Deploy build" }));
    await waitFor(() =>
      expect(trigger).toHaveBeenCalledExactlyOnceWith("web", {
        buildId: "bld-ok00002",
      }),
    );
  });
});
