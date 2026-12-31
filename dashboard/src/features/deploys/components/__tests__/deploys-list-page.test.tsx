import { formatInstantDetails } from "@/common/lib/format";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  act,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { press, pressLoadMore } from "@/test/press";
import i18n from "i18next";
import { useReducer } from "react";
import { ensureLanguage } from "@/i18n/init";
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { DeploysListPage } from "../deploys-list-page";
import { DeployHistorySkeleton } from "../deploy-history-skeleton";
import { DeploysListSkeleton } from "@/common/components/route-skeletons";
import { hydrateAcrossBoundary, serverRendered } from "@/test/hydration";
import { mockAllowedResourceActions } from "@/test/mocks/resource-actions";
import type { DeployRow, UseDeploysResult } from "../../hooks/use-deploys";
import { usePipelineMinutesExceeded } from "@/features/usage/hooks/use-pipeline-minutes-exceeded";
import { stubGravatar } from "@/test/gravatar";
import {
  ServiceBaseProvider,
  type ServiceBase,
} from "@/features/services/lib/service-base";

vi.mock("@/config/config", async (importOriginal) => ({
  config: {
    ...(await importOriginal<typeof import("@/config/config")>()).config,
    apiBaseUrl: "https://api.bex.test",
  },
}));

const state: UseDeploysResult = {
  deploys: [],
  loading: false,
  loadingMore: false,
  error: undefined,
  hasMore: false,
  loadMore: vi.fn(),
  retry: vi.fn(),
};
const statusCalls: string[][] = [];

let deployActions: unknown = { status: "checking", refresh: vi.fn() };
let serverActions: unknown = { status: "checking", refresh: vi.fn() };
vi.mock("@/features/capabilities/hooks/use-resource-actions", () => ({
  useDeployActions: () => deployActions,
  useServerActions: () => serverActions,
}));
const apolloQuery = vi.fn(async () => ({
  data: {
    deployActions: [
      {
        action: "deploy",
        outcome: "allowed",
        reason: null,
        precondition: null,
      },
    ],
  },
}));
vi.mock("@apollo/client/react", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@apollo/client/react")>()),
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
vi.mock("@/features/services/hooks/use-cached-service-type", () => ({
  useCachedFreeSpinDown: () => false,
}));
vi.mock("@/features/workspaces/context/hooks", async () => {
  const { mockWorkspaceContext } = await import("@/test/mocks/workspace");
  return mockWorkspaceContext();
});
// Manual Build's trigger (w3/m555): the deploy verb, answering the new
// deploy's id.
const triggerDeploy = vi.fn(
  async (
    _serviceId: string,
    _opts?: { toastOnlyFailure?: boolean; buildId?: string },
  ) => "dep-new",
);
vi.mock("@/features/services/hooks/use-trigger-deploy", () => ({
  useTriggerDeploy: () => ({
    deploying: false,
    trigger: triggerDeploy,
    restart: vi.fn(),
  }),
}));

let redrawDeploys: () => void;
vi.mock("../../hooks/use-deploys", () => ({
  useDeploys: (_serviceId: string, statuses: string[]) => {
    [, redrawDeploys] = useReducer((draws: number) => draws + 1, 0);
    statusCalls.push(statuses);
    return state;
  },
}));
// The service read that turns each row's SHA into a commit link; the repo is
// per-test state so both the linked and the plain-text shapes are covered.
const serverState: {
  repo: string | null;
  type: string;
  buildSourceId: string | null;
} = {
  repo: null,
  type: "web_service",
  buildSourceId: null,
};
vi.mock("@/features/services/hooks/use-server", () => ({
  useServer: () => ({
    service: {
      id: "web",
      name: "web",
      repo: serverState.repo,
      type: serverState.type,
      buildSourceId: serverState.buildSourceId,
    },
    loading: false,
    error: undefined,
    refetch: vi.fn(),
  }),
}));
vi.mock("../deploy-actions", () => ({
  DeployActions: ({
    deployId,
    status,
    offerCancel = true,
    rollbackPlaceholder = false,
  }: {
    deployId: string;
    status: string;
    offerCancel?: boolean;
    rollbackPlaceholder?: boolean;
  }) =>
    rollbackPlaceholder ? (
      <button type="button" disabled>
        Disabled Rollback {deployId}
      </button>
    ) : status === "live" || status === "deactivated" ? (
      <button type="button">Rollback {deployId}</button>
    ) : offerCancel &&
      (status === "queued" || status === "build_in_progress") ? (
      <button type="button">Cancel {deployId}</button>
    ) : null,
}));

function row(overrides: Partial<DeployRow> = {}): DeployRow {
  return {
    id: "dep-live",
    status: "deactivated",
    trigger: "api",
    image: "registry.example.com/web:1",
    imageSha: "",
    rollbackOf: "",
    buildAvailable: null,
    runtimeChanged: null,
    settingsAvailable: null,
    commitId: "abc1234def5678",
    commitMessage: "Ship searchable deploy history",
    commitCreatedAt: "2026-07-15T23:59:00Z",
    createdAt: "2026-07-16T00:00:00Z",
    updatedAt: "2026-07-16T00:01:30Z",
    startedAt: "2026-07-16T00:00:00Z",
    finishedAt: "2026-07-16T00:01:30Z",
    preDeployStatus: "succeeded",
    failureReason: "",
    cancelReason: "",
    stallReason: "",
    failureReasonTemplate: null,
    stallReasonTemplate: null,
    cancelReasonTemplate: null,
    triggerUser: null,
    canceledBy: null,
    canceledWithApiKey: false,
    triggerType: "",
    triggerUserAgent: null,
    ...overrides,
  };
}

// The signed-in viewer (w1/220): a row they triggered reads "by you".
const VIEWER = "me@example.com";

/** The list under the tree its service renders in: `/static` is a static
 *  site's, provided by ServiceDetailLayout as in the app. */
function pageRouter(base: ServiceBase = "/services") {
  const root = createRootRoute();
  const list = createRoute({
    getParentRoute: () => root,
    path: `${base}/$serviceId/deploys`,
    component: () => (
      <ServiceBaseProvider value={base}>
        <DeploysListPage serviceId="web" />
      </ServiceBaseProvider>
    ),
  });
  const detail = createRoute({
    getParentRoute: () => root,
    path: `${base}/$serviceId/deploys/$deployId`,
    component: () => <p>deploy detail</p>,
  });
  const router = createRouter({
    routeTree: root.addChildren([list, detail]),
    history: createMemoryHistory({
      initialEntries: [`${base}/web/deploys`],
    }),
    context: {
      client: {} as never,
      session: { identity: { traits: { email: VIEWER } } } as never,
    },
  });
  return router;
}

function renderPage() {
  return render(<RouterProvider router={pageRouter()} />);
}

function headers(root: ParentNode) {
  return [...root.querySelectorAll("thead th")].map((th) => [
    th.textContent,
    th.className,
  ]);
}

// Row times are elapsed ("Deployed 3 hours ago"), so every test pins the
// clock: the row() defaults finish at 00:01:30, three hours before NOW.
const NOW = Date.parse("2026-07-16T03:00:00Z");

beforeEach(() => {
  vi.spyOn(Date, "now").mockReturnValue(NOW);
  serverState.repo = "https://github.com/acme/web.git";
  serverState.type = "web_service";
  serverState.buildSourceId = null;
  deployActions = { status: "checking", refresh: vi.fn() };
  serverActions = { status: "checking", refresh: vi.fn() };
  buildSourceBuildsState.builds = [];
  buildSourceBuildsState.loading = false;
  buildSourceBuildsState.error = undefined;
  buildSourceBuildsState.refetch.mockClear();
  apolloQuery.mockClear();
  triggerDeploy.mockClear();
  state.deploys = [];
  state.loading = false;
  state.loadingMore = false;
  state.error = undefined;
  state.hasMore = false;
  state.loadMore = vi.fn();
  state.retry = vi.fn();
  statusCalls.length = 0;
});

afterEach(() => {
  vi.restoreAllMocks();
});

describe("DeploysListPage", () => {
  it("advances a fixed deploy timestamp without new query data", async () => {
    vi.restoreAllMocks();
    vi.useFakeTimers();
    vi.setSystemTime(NOW);
    state.deploys = [
      row({ status: "live", finishedAt: "2026-07-16T02:55:00Z" }),
    ];
    const view = renderPage();
    try {
      await act(async () => {
        await vi.advanceTimersByTimeAsync(1);
      });
      const time = screen.getByText("Deployed 5 minutes ago");
      const rows = state.deploys;
      const originalRow = time.closest("tr");
      expect(time).toHaveAttribute("dateTime", "2026-07-16T02:55:00Z");
      act(() => time.focus());
      const tooltip = screen.getByRole("tooltip");
      const exactText = tooltip.textContent;
      const details = formatInstantDetails("2026-07-16T02:55:00Z")!;
      expect(tooltip).toHaveTextContent(`${details.zone}:${details.local}`);
      expect(tooltip).toHaveTextContent(`Timestamp:${details.unix}`);
      await act(async () => {
        await vi.advanceTimersByTimeAsync(120_000);
      });
      expect(screen.getByText("Deployed 7 minutes ago")).toBe(time);
      expect(time).toHaveAttribute("dateTime", "2026-07-16T02:55:00Z");
      expect(time.closest("tr")).toBe(originalRow);
      expect(screen.getByRole("tooltip").textContent).toBe(exactText);
      expect(time).toHaveFocus();
      expect(state.deploys).toBe(rows);
    } finally {
      view.unmount();
      vi.useRealTimers();
    }
  });

  it("renders the Deploy/Trigger/Duration/action column headers", async () => {
    state.deploys = [row()];

    renderPage();

    expect(
      await screen.findByRole("columnheader", { name: "Deploy" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("columnheader", { name: "Trigger" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("columnheader", { name: "Duration" }),
    ).toBeInTheDocument();
    // The action column header is present for assistive tech but visually hidden.
    expect(
      screen.getByRole("columnheader", { name: "Actions" }),
    ).toBeInTheDocument();
  });

  it("renders rich metadata, honest count, and rollback only for successful history", async () => {
    state.deploys = [
      row(),
      row({
        id: "dep-failed",
        status: "build_failed",
        commitId: "fedcba987654321",
        commitMessage: "Broken startup",
        startedAt: "2026-07-16T00:02:00Z",
        finishedAt: "2026-07-16T00:02:09Z",
        preDeployStatus: "",
      }),
      row({
        id: "dep-current",
        status: "live",
        commitId: "0123456789abcde",
        commitMessage: "Current live deploy",
      }),
    ];
    state.hasMore = true;

    renderPage();

    expect(await screen.findByText("3 deploys loaded")).toBeInTheDocument();
    // Terminal durations render as the bare value under the Duration column (the
    // header supplies the label). Each finished deploy shows it in the desktop
    // cell and the mobile fold, so both settled 1m 30s deploys appear >= 2 times.
    expect(screen.getAllByText("1m 30s").length).toBeGreaterThanOrEqual(2);
    expect(screen.getAllByText("9s").length).toBeGreaterThanOrEqual(1);
    expect(
      screen.getByText(/Ship searchable deploy history/),
    ).toBeInTheDocument();
    // Rollback is offered on a historical deactivated row, never the current
    // live row or a failed row (the list's hasListAction gate, not the button).
    expect(
      screen.getByRole("button", { name: "Rollback dep-live" }),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Rollback dep-failed" }),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Rollback dep-current" }),
    ).not.toBeInTheDocument();
  });

  it("humanizes every stored trigger, and names the restored deploy for a rollback", async () => {
    state.deploys = [
      row({ id: "dep-a", trigger: "create" }),
      row({ id: "dep-b", trigger: "api" }),
      row({ id: "dep-c", trigger: "deploy_hook" }),
      row({ id: "dep-d", trigger: "blueprint" }),
      row({ id: "dep-e", trigger: "rollback", rollbackOf: "dep-a" }),
      row({ id: "dep-f", trigger: "new_commit" }),
      row({ id: "dep-g", trigger: "config_change" }),
      row({ id: "dep-h", trigger: "manual" }),
    ];

    renderPage();

    expect((await screen.findAllByText("First Deploy")).length).toBeGreaterThan(
      0,
    );
    expect(screen.getAllByText("Manual Deploy").length).toBeGreaterThan(0);
    expect(screen.getAllByText("API Deploy").length).toBeGreaterThan(0);
    expect(screen.getAllByText("Deploy Hook").length).toBeGreaterThan(0);
    expect(screen.getAllByText("Blueprint Sync").length).toBeGreaterThan(0);
    const rollbackLabels = screen.getAllByText("Rollback to dep-a");
    expect(rollbackLabels.length).toBeGreaterThan(0);
    for (const el of rollbackLabels) {
      expect(el).not.toHaveClass("capitalize");
      expect(el.closest(".capitalize")).toBeNull();
    }
    expect(screen.getAllByText("New Commit").length).toBeGreaterThan(0);
    expect(screen.getAllByText("Config Change").length).toBeGreaterThan(0);
    expect(screen.queryByText("new_commit")).not.toBeInTheDocument();
  });

  it("shows a running-elapsed marker for an active deploy and an em-dash before it starts", async () => {
    state.deploys = [
      row({
        id: "dep-running",
        status: "build_in_progress",
        finishedAt: null,
        preDeployStatus: "",
      }),
      row({
        id: "dep-created",
        status: "created",
        startedAt: null,
        finishedAt: null,
        preDeployStatus: "",
      }),
    ];

    renderPage();

    expect((await screen.findAllByText("In progress")).length).toBeGreaterThan(
      0,
    );
    // The created deploy never started, so its Duration reads as an em-dash.
    expect(screen.getAllByText("—").length).toBeGreaterThan(0);
  });

  // w4/m156: an image rollout first observed already live has no recorded
  // start. GraphQL keeps its empty-string encoding for that, and the row must
  // read as an unknown duration — never a fabricated 0s, never "In progress".
  it("shows an unknown duration for a live deploy whose start was never observed", async () => {
    state.deploys = [
      row({
        id: "dep-restart",
        status: "live",
        startedAt: "",
        preDeployStatus: "",
      }),
    ];

    renderPage();

    expect(await screen.findByText("Deployed 3 hours ago")).toBeInTheDocument();
    expect(screen.getAllByText("—").length).toBeGreaterThan(0);
    expect(screen.queryByText("0s")).not.toBeInTheDocument();
    expect(screen.queryByText("In progress")).not.toBeInTheDocument();
  });

  it("labels rows by terminal state with elapsed time — Canceled/Failed rows never read 'Deployed' (w6/051)", async () => {
    state.deploys = [
      // createdAt 00:00, finishedAt 00:01:30 from the row() defaults.
      row({ id: "dep-shipped", status: "live" }),
      row({
        id: "dep-canceled",
        status: "canceled",
        finishedAt: "2026-07-16T02:30:00Z",
        preDeployStatus: "",
      }),
      row({
        id: "dep-broken",
        status: "build_failed",
        finishedAt: "2026-07-15T00:00:00Z",
        preDeployStatus: "",
      }),
      row({
        id: "dep-waiting",
        status: "queued",
        createdAt: "2026-07-16T02:59:50Z",
        startedAt: null,
        finishedAt: null,
        preDeployStatus: "",
      }),
    ];

    renderPage();

    // The live deploy is stamped with its finish time (3h before NOW), not
    // createdAt — and as elapsed text, Render's "Deployed 3 hours ago".
    const deployed = await screen.findByText("Deployed 3 hours ago");
    expect(deployed.tagName).toBe("TIME");
    expect(deployed).toHaveAttribute("dateTime", "2026-07-16T00:01:30Z");
    expect(screen.getByText("Canceled 30 minutes ago")).toBeInTheDocument();
    expect(screen.getByText("Failed 1 day ago")).toBeInTheDocument();
    // The queued deploy hasn't finished — it shows when it was created, and
    // under a minute reads "just now" rather than "10 seconds ago".
    expect(screen.getByText("Created just now")).toBeInTheDocument();
    // Exactly one row earned the "Deployed" verb.
    expect(screen.getAllByText(/^Deployed /)).toHaveLength(1);
  });

  // Render's time card is the one behind its "Deployed … ago" too (w4/716):
  // under vitest the viewer's zone is UTC, so there is no second UTC row.
  // w1/220: Render's row reads "Deployed <time> by <avatar email>", or "by
  // you" for the viewer; a deploy no person triggered names nobody.
  describe("who triggered each deploy", () => {
    const gravatar = stubGravatar();

    function byline(deployId: string) {
      const tr = screen.getByTitle(deployId).closest("tr")!;
      return tr.querySelector<HTMLElement>('[data-testid="deploy-row-by"]');
    }

    it("names the person after the row's time, with their avatar, or says by you", async () => {
      state.deploys = [
        row({
          id: "dep-bob",
          triggerUser: {
            email: "bob@example.com",
            avatarURL: "/v1/avatars/b1",
          },
        }),
        row({
          id: "dep-carol",
          status: "build_failed",
          triggerUser: { email: "carol@example.com", avatarURL: null },
        }),
        row({
          id: "dep-mine",
          trigger: "manual",
          triggerUser: { email: "Me@Example.com", avatarURL: null },
        }),
        row({ id: "dep-auto", trigger: "new_commit" }),
      ];

      renderPage();
      await screen.findByTitle("dep-bob");

      // Someone else: "by", their upload, and their email, right after the
      // time on the meta line, with no separator between.
      const bob = byline("dep-bob")!;
      expect(bob).toHaveTextContent("by bob@example.com");
      expect(bob.previousElementSibling).toHaveTextContent(
        /^Deployed 3 hours ago$/,
      );
      expect(
        within(bob).getByRole("img", {
          name: "User-uploaded Avatar for bob@example.com",
        }),
      ).toHaveAttribute("src", "https://api.bex.test/v1/avatars/b1");
      expect(bob).toHaveAttribute("data-meta-join");

      // No upload: the monogram until a Gravatar answers; any verb.
      const carol = byline("dep-carol")!;
      expect(carol.querySelector('[data-slot="monogram"]')).toHaveTextContent(
        "C",
      );
      expect(carol.lastElementChild).toHaveTextContent(/^carol@example\.com$/);
      expect(screen.getByTitle("dep-carol").closest("tr")!).toHaveTextContent(
        "Failed 3 hours ago",
      );

      // The viewer, whatever the case of the address: "by you", no avatar.
      const mine = byline("dep-mine")!;
      expect(mine).toHaveTextContent(/^by you$/);
      expect(mine.querySelector("img, [data-slot='monogram']")).toBeNull();

      // Nobody: no byline, and no Gravatar asked about anyone else. Carol's
      // probe waits on an async SHA-256, so it can land after the rows do.
      expect(byline("dep-auto")).toBeNull();
      await waitFor(() => expect(gravatar.probes).toHaveLength(1));
      expect(gravatar.probes[0]).toContain("s=20");
    });

    // w4/854: where the time's line has no room for it (a phone row beside
    // its Rollback), the byline wraps whole onto a line of its own, as
    // Render's flex-wrap row does, where it used to be clipped away.
    it("wraps the byline whole onto a line of its own, never leaving it out (w4/854)", async () => {
      state.deploys = [
        row({
          id: "dep-bob",
          triggerUser: { email: "bob@example.com", avatarURL: null },
        }),
        row({
          id: "dep-mine",
          triggerUser: { email: "me@example.com", avatarURL: null },
        }),
        row({ id: "dep-auto", trigger: "new_commit" }),
      ];

      renderPage();
      await screen.findByTitle("dep-bob");

      const bob = byline("dep-bob")!;
      const mine = byline("dep-mine")!;
      for (const by of [bob, mine]) {
        // One item of the meta line's flex-wrap, sized by its content, so it
        // moves to the next line whole when it does not fit beside the time.
        expect(by.parentElement).toHaveClass("flex", "flex-wrap");
        expect(by).toHaveClass("flex", "min-w-0", "-my-0.5", "min-h-5");
        // Nothing clips it: no fixed height, no hidden overflow, and no zero
        // basis that kept it on the time's line with no room.
        expect(by.className).not.toMatch(
          /(^|\s)(h-\d|overflow-hidden|basis-0|max-h-)/,
        );
        // Beside Trigger and Duration (2xl to 3xl) the meta line is one
        // line, as the loading frame is: the byline takes the room the time
        // leaves, up to its own width; nowhere else does it.
        expect(by).toHaveClass(
          "@2xl/deploys:@max-3xl/deploys:basis-0",
          "@2xl/deploys:@max-3xl/deploys:grow",
          "@2xl/deploys:@max-3xl/deploys:max-w-max",
        );
        expect(by.className).not.toMatch(/(^|\s)@2xl\/deploys:(basis|grow)/);
        // Joined to the time by a word space, flush where it starts a line:
        // a blank separator box, which the time gives back but 4 px, on a
        // line that ends that much short so the time is never cut off.
        expect(by).toHaveAttribute("data-meta-join");
        expect(by.previousElementSibling?.tagName).toBe("TIME");
        expect(by.parentElement).toHaveClass(
          "[&>[data-meta-join]]:before:content-['']",
          "[&>:has(+[data-meta-join])]:-mr-3",
          "has-[>[data-meta-join]]:mr-3",
        );
      }
      const [lead, email] = [...bob.children] as HTMLElement[];
      expect(lead.firstChild?.textContent).toBe("by ");
      expect(lead.querySelector('[data-slot="monogram"]')).not.toBeNull();
      // On its own line only the email gives way, truncated.
      expect(email).toHaveTextContent(/^bob@example\.com$/);
      expect(email).toHaveClass("min-w-0", "truncate");
      expect(lead).not.toHaveClass("min-w-0");

      // From 2xl a line with a byline may shrink, and beside Trigger and
      // Duration gives back the end it holds for a byline that wraps; a line
      // without one keeps its full width.
      const meta = (deployId: string) =>
        screen.getByTitle(deployId).nextElementSibling!.children[0];
      expect(meta("dep-bob")).not.toHaveClass("@2xl/deploys:shrink-0");
      expect(meta("dep-bob")).toHaveClass(
        "@2xl/deploys:@max-3xl/deploys:-mr-3",
      );
      expect(meta("dep-auto")).toHaveClass("@2xl/deploys:shrink-0");
      expect(meta("dep-auto").className).not.toContain("-mr-3");
    });
  });

  it("reveals Render's time card on hover, each value with its copy button", async () => {
    state.deploys = [row({ id: "dep-shipped", status: "live" })];
    const user = userEvent.setup();

    renderPage();
    await user.hover(await screen.findByText("Deployed 3 hours ago"));

    const tooltip = await screen.findByRole("tooltip");
    expect(tooltip).toHaveTextContent("UTC:Jul 16 12:01:30 AM");
    expect(tooltip).toHaveTextContent("Timestamp:1784160090000");
    expect(tooltip).not.toHaveTextContent("From previous");
    await user.click(
      within(tooltip).getByRole("button", { name: "Copy Timestamp" }),
    );
    expect(await navigator.clipboard.readText()).toBe("1784160090000");
  });

  it("links each commit SHA to its diff on the repo, outside the deploy link", async () => {
    state.deploys = [row()];

    renderPage();

    const commit = await screen.findByRole("link", { name: "abc1234" });
    expect(commit).toHaveAttribute(
      "href",
      "https://github.com/acme/web/commit/abc1234def5678",
    );
    expect(commit).toHaveAttribute("target", "_blank");
    expect(commit).toHaveAttribute("title", "abc1234def5678");
    // The deploy-detail link and the commit link are separate targets: an
    // anchor can't nest in an anchor, so the SHA sits beside the detail link.
    const detail = screen.getByRole("link", { name: /dep-live/ });
    expect(detail).toHaveAttribute("href", "/services/web/deploys/dep-live");
    expect(detail).not.toContainElement(commit);
    expect(commit).not.toContainElement(detail);
  });

  it("renders the SHA as plain text when the service has no browsable repo", async () => {
    serverState.repo = null;
    state.deploys = [row()];

    renderPage();

    expect(await screen.findByText("abc1234")).toBeInTheDocument();
    expect(
      screen.queryByRole("link", { name: "abc1234" }),
    ).not.toBeInTheDocument();
  });

  it("shows a failed deploy's reason on its row and nothing extra on live rows (w1/m138)", async () => {
    state.deploys = [
      row({
        id: "dep-broken",
        status: "build_failed",
        finishedAt: "2026-07-16T00:02:09Z",
        preDeployStatus: "",
        failureReason: "image pull failed: not found",
      }),
      row({ id: "dep-shipped", status: "live" }),
    ];

    renderPage();

    // The failed row shows the same reason text the detail header shows.
    expect(
      await screen.findByText("image pull failed: not found"),
    ).toBeInTheDocument();
    // Exactly one reason line: the live row renders nothing extra, so its
    // height is unchanged.
    expect(screen.getAllByText("image pull failed: not found")).toHaveLength(1);
  });

  it("falls back to createdAt for a live deploy without a stored finish time", async () => {
    state.deploys = [
      row({ id: "dep-legacy", status: "live", finishedAt: null }),
    ];

    renderPage();

    // createdAt 00:00 is three hours before NOW.
    expect(await screen.findByText("Deployed 3 hours ago")).toHaveAttribute(
      "dateTime",
      "2026-07-16T00:00:00Z",
    );
  });

  it("keeps the row action button outside the deploy-detail link (action-click isolation)", async () => {
    state.deploys = [row()];

    renderPage();

    const link = await screen.findByRole("link", { name: /dep-live/ });
    expect(link).toHaveAttribute("href", "/services/web/deploys/dep-live");
    const rollback = screen.getByRole("button", { name: "Rollback dep-live" });
    // Navigation and the sibling action are separate targets: clicking Rollback
    // must not trigger the row's link.
    expect(link).not.toContainElement(rollback);
  });

  it("searches loaded ids, full commit SHAs, and messages case-insensitively", async () => {
    state.deploys = [
      row(),
      row({ id: "dep-failed", commitMessage: "Broken startup" }),
    ];
    const user = userEvent.setup();

    renderPage();
    const search = await screen.findByRole("textbox", {
      name: "Search loaded deploys and commits",
    });
    await user.type(search, "BROKEN");

    // While a search is typed the count says how many loaded deploys match.
    expect(screen.getByText("1 of 2 loaded deploys match")).toBeInTheDocument();
    expect(screen.getByText("dep-failed")).toBeInTheDocument();
    expect(screen.queryByText("dep-live")).not.toBeInTheDocument();

    await user.clear(search);
    await user.type(search, "def5678");
    expect(screen.getByText("dep-live")).toBeInTheDocument();
  });

  it("finds a deploy by the email of the person who triggered it (w1/220)", async () => {
    state.deploys = [
      row({ triggerUser: { email: "Carol@Example.com", avatarURL: null } }),
      row({ id: "dep-auto", trigger: "new_commit" }),
    ];
    const user = userEvent.setup();

    renderPage();
    await user.type(
      await screen.findByRole("textbox", {
        name: "Search loaded deploys and commits",
      }),
      "carol@example",
    );

    // Render's __search__triggerUserEmail, case-insensitive like the rest.
    expect(screen.getByText("1 of 2 loaded deploys match")).toBeInTheDocument();
    expect(screen.getByText("dep-live")).toBeInTheDocument();
    expect(screen.queryByText("dep-auto")).not.toBeInTheDocument();
  });

  it("searches the API client and the localized rollback label shown in Trigger", async () => {
    state.deploys = [
      row({
        id: "dep-api",
        triggerType: "api",
        triggerUserAgent: "RunnerAgent",
      }),
      row({ id: "dep-rollback", trigger: "rollback", rollbackOf: "dep-old" }),
    ];
    const user = userEvent.setup();
    renderPage();
    const search = await screen.findByRole("textbox", {
      name: "Search loaded deploys and commits",
    });
    await user.type(search, "RUNNER");
    expect(screen.getByText("dep-api")).toBeInTheDocument();
    expect(screen.queryByText("dep-rollback")).not.toBeInTheDocument();
    await user.clear(search);
    await user.type(search, "AUF");
    expect(
      screen.getByText("No loaded deploys match your search."),
    ).toBeInTheDocument();

    try {
      await ensureLanguage("de");
      await act(() => i18n.changeLanguage("de"));
      expect(screen.getByText("dep-rollback").closest("tr")).toHaveTextContent(
        "Rollback auf dep-old",
      );
      expect(screen.queryByText("dep-api")).not.toBeInTheDocument();
    } finally {
      await act(() => i18n.changeLanguage("en"));
    }
  });

  it("offers a way out of a search with no match", async () => {
    state.deploys = [row()];
    const user = userEvent.setup();

    renderPage();
    const search = await screen.findByRole<HTMLInputElement>("textbox", {
      name: "Search loaded deploys and commits",
    });
    await user.type(search, "no-such-deploy");

    expect(screen.getByText("0 of 1 loaded deploys match")).toBeInTheDocument();
    expect(
      screen.getByText("No loaded deploys match your search."),
    ).toBeInTheDocument();
    await press(user, screen.getByRole("button", { name: "Clear search" }));

    expect(search.value).toBe("");
    expect(search).toHaveFocus();
    expect(screen.getByText("dep-live")).toBeInTheDocument();
  });

  // w3-routine/343: the button is off while it reads, and goes with the last
  // page or with the note that nothing matches.
  it.each([
    ["the first deploy that came", "", "dep-older"],
    ["the match that came", "older", "dep-older"],
  ])("takes the keyboard to %s after Load more", async (_, typed, id) => {
    const user = userEvent.setup();
    state.deploys = [row()];
    state.hasMore = true;
    renderPage();
    const search = await screen.findByRole("textbox", {
      name: "Search loaded deploys and commits",
    });
    if (typed) await user.type(search, typed);
    await pressLoadMore(
      user,
      screen.getByRole("button", { name: "Load more" }),
      {
        reads: () => {
          state.loadingMore = true;
          act(() => redrawDeploys());
        },
        arrives: () => {
          state.loadingMore = false;
          state.hasMore = false;
          state.deploys = [
            row(),
            row({ id, commitMessage: "An older deploy" }),
          ];
          act(() => redrawDeploys());
        },
      },
    );
    expect(screen.getByText(id).closest("tr")).toContainElement(
      document.activeElement as HTMLElement,
    );
  });

  it("names a failed load, offers a retry, and claims no count", async () => {
    state.error = new Error("network down");
    const user = userEvent.setup();

    renderPage();
    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent("Couldn't load deploys");
    expect(screen.queryByText("0 deploys")).not.toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Try again" }));

    expect(state.retry).toHaveBeenCalledTimes(1);
  });

  it("combines the client search with the server status filter", async () => {
    state.deploys = [
      row({ status: "build_failed", commitMessage: "Broken startup" }),
    ];
    const user = userEvent.setup();

    renderPage();
    await user.type(
      await screen.findByRole("textbox", {
        name: "Search loaded deploys and commits",
      }),
      "startup",
    );
    fireEvent.keyDown(
      screen.getByRole("combobox", { name: "Filter by status" }),
      { key: "ArrowDown" },
    );
    await user.click(
      await screen.findByRole("option", { name: "Build Failed" }),
    );

    await waitFor(() => {
      expect(statusCalls.at(-1)).toEqual(["build_failed"]);
    });
    expect(screen.getByText(/Broken startup/)).toBeInTheDocument();
  });

  // w4/702: while the first page loads, the card draws the ready table's
  // frame — its column headers, a full page of rows at a ready row's line
  // heights, the Load more slot and the count line's slot — and the route
  // skeleton draws the same card, so neither swap moves the page below.
  it("frames a full first page while it loads, as the route skeleton does (w4/702)", async () => {
    state.deploys = Array.from({ length: 20 }, (_, i) =>
      row({ id: `dep-${i}` }),
    );
    state.hasMore = true;
    const ready = renderPage();
    await screen.findByText("20 deploys loaded");
    const readyHeaders = headers(ready.container);
    expect(ready.container.querySelectorAll("tbody tr")).toHaveLength(20);
    const readyRow = ready.container.querySelector("tbody tr")!;
    const responsiveColumns = [...readyRow.classList].filter((name) =>
      name.includes("grid-cols-"),
    );
    expect(responsiveColumns.length).toBeGreaterThan(1);
    const cellClasses = readyRow.querySelector("td")!.className;
    const readyLoadMore = screen.getByRole("button", { name: "Load more" });
    expect(readyLoadMore.parentElement).toHaveClass("mt-4");
    ready.unmount();

    state.deploys = [];
    state.hasMore = false;
    state.loading = true;
    const pending = renderPage();
    const frame = await waitFor(() => {
      const found = pending.container.querySelector(
        "[data-testid='deploys-table-frame']",
      );
      expect(found).not.toBeNull();
      return found!;
    });
    expect(headers(pending.container)).toEqual(readyHeaders);
    const placeholders = frame.querySelectorAll(
      "tbody tr[data-testid='deploy-row-placeholder']",
    );
    expect(placeholders).toHaveLength(20);
    for (const placeholder of placeholders) {
      expect(placeholder).toHaveClass(...responsiveColumns);
      expect(placeholder.querySelector("td")!.className).toBe(cellClasses);
      expect(placeholder.children).toHaveLength(4);
      // w4/854: below 2xl the meta reserves the byline's own line, 2 px
      // under the time's as the meta line's wrapped lines sit, then the
      // trigger line; from 2xl the meta is one line again.
      const [time, by, trigger] = [
        ...placeholder.querySelector("td")!.children[2].children,
      ];
      expect(time).toHaveClass("h-4");
      expect(by).toHaveClass("h-4", "-mt-0.5", "@2xl/deploys:hidden");
      expect(trigger).toHaveClass("h-4", "@3xl/deploys:hidden");
    }
    // The Load more slot sits where the ready button does, at its size.
    const loadMoreSlot = frame.lastElementChild!;
    expect(loadMoreSlot).toHaveClass("mt-4");
    expect(loadMoreSlot).toHaveTextContent("Load more");
    expect(loadMoreSlot.querySelector("[data-slot='skeleton']")).not.toBeNull();
    // The count line keeps its text-xs line in the title row.
    expect(screen.getByTestId("deploys-count-slot")).toHaveClass("text-xs");
    // The search and filter stay usable while the list loads.
    expect(
      screen.getByRole("textbox", {
        name: "Search loaded deploys and commits",
      }),
    ).toBeInTheDocument();
    pending.unmount();

    const skeleton = render(<DeploysListSkeleton />);
    expect(headers(skeleton.container)).toEqual(readyHeaders);
    expect(
      skeleton.container.querySelectorAll(
        "tbody tr[data-testid='deploy-row-placeholder']",
      ),
    ).toHaveLength(20);
    expect(
      skeleton.container.querySelector("[data-testid='deploys-count-slot']"),
    ).not.toBeNull();
    // The tab's name is the detail layout's heading, not the list's.
    expect(skeleton.container.querySelector("h2")).toBeNull();
  });

  it("frames an image-backed service's rows without a commit line (w4/702)", async () => {
    serverState.repo = null;
    state.loading = true;
    const { container } = renderPage();
    const placeholder = await waitFor(() => {
      const found = container.querySelector(
        "[data-testid='deploy-row-placeholder'] td",
      );
      expect(found).not.toBeNull();
      return found!;
    });
    // Image-backed rows reserve a single headline for the deploy ID at all widths.
    expect(placeholder.children[1]).toHaveClass("min-h-5");
    expect(placeholder.children[1]).not.toHaveClass("@max-md/deploys:min-h-10");
    expect(placeholder.children[1].children).toHaveLength(1);
  });

  // w1/m805: an API deploy's Trigger column names the client that sent it, as
  // Render's label reads userAgent ?? "API", and its byline names the key's
  // creator the server answered.
  it("names an API deploy's client in the Trigger column, and its creator in the byline", async () => {
    const cli = "render-cli/2.1.0 (darwin; arm64)";
    state.deploys = [
      row({
        id: "dep-key",
        trigger: "api",
        triggerType: "api",
        triggerUserAgent: cli,
        triggerUser: {
          email: "carol@example.com",
          avatarURL: "/v1/avatars/c1",
        },
      }),
      row({
        id: "dep-key-rollback",
        trigger: "rollback",
        rollbackOf: "dep-key",
        triggerType: "api",
        triggerUserAgent: "curl/8.7.1",
      }),
      row({ id: "dep-no-client", trigger: "api", triggerType: "api" }),
      row({
        id: "dep-dashboard",
        trigger: "rollback",
        rollbackOf: "dep-key",
        triggerType: "rollback",
      }),
    ];
    renderPage();
    const cell = async (deployId: string) =>
      (await screen.findByTitle(deployId)).closest("tr")!;

    const key = await cell("dep-key");
    const client = within(key).getAllByText(cli)[0];
    expect(client).toHaveClass("truncate");
    expect(client).toHaveAttribute("title", cli);
    expect(
      key.querySelector('[data-testid="deploy-row-by"]'),
    ).toHaveTextContent("by carol@example.com");

    expect(
      within(await cell("dep-key-rollback")).getAllByText("curl/8.7.1").length,
    ).toBeGreaterThan(0);
    expect(
      within(await cell("dep-no-client")).getAllByText("API Deploy").length,
    ).toBeGreaterThan(0);
    expect(
      within(await cell("dep-dashboard")).getAllByText("Rollback to dep-key")
        .length,
    ).toBeGreaterThan(0);
  });

  it("keeps a long rollback trigger from crowding out its duration on narrow screens", async () => {
    state.deploys = [
      row({
        id: "dep-d4fk2l0gjchc73a1b2c0",
        trigger: "rollback",
        rollbackOf: "dep-d4fk2l0gjchc73a1b2c9",
        preDeployStatus: "failed",
      }),
    ];
    renderPage();
    const id = await screen.findByTitle("dep-d4fk2l0gjchc73a1b2c0");
    const cell = id.closest("td")!;
    const trigger = within(cell).getByText(
      "Rollback to dep-d4fk2l0gjchc73a1b2c9",
    );
    expect(trigger).toHaveClass("truncate");
    expect(trigger).toHaveAttribute("title", trigger.textContent);
    expect(trigger.parentElement).toHaveClass("min-w-0", "whitespace-nowrap");
    expect(within(cell).getByText("1m 30s")).toHaveClass("shrink-0");
    expect(
      within(cell).getByText("Pre-deploy command failed"),
    ).toBeInTheDocument();
  });

  // w3/111: below the full table the row's Cancel or Rollback is 44 px tall
  // and centred on the row's last line (2 px past the row's bottom), so it
  // reaches the lower half of the line above too: Cancel covered "Created 1
  // minute ago" at 390. Every line it can reach leaves the action's 7rem lane
  // free; a reason becomes the row's last line, and the lines above it keep
  // their width.
  it("keeps every line the row's action reaches clear of it below the full table (w3/111)", async () => {
    state.deploys = [
      row({
        id: "dep-building",
        status: "build_in_progress",
        finishedAt: null,
        preDeployStatus: "running",
      }),
      row({
        id: "dep-stalled",
        status: "update_in_progress",
        finishedAt: null,
        stallReason: "The health check has not passed for 5 minutes",
      }),
      row({ id: "dep-current", status: "live" }),
      row({ id: "dep-expired", status: "deactivated", buildAvailable: false }),
    ];
    renderPage();
    const lines = async (deployId: string) => {
      const headline = await screen.findByTitle(deployId);
      const tr = headline.closest("tr")!;
      const metaAndTrigger = headline.nextElementSibling!;
      return {
        headline,
        meta: metaAndTrigger.children[0],
        trigger: metaAndTrigger.children[1],
        action: tr.lastElementChild!,
      };
    };

    const building = await lines("dep-building");
    // The geometry the lane is measured against: a touch-height action,
    // centred on the last line.
    expect(building.action).toHaveClass(
      "absolute",
      "-bottom-0.5",
      "h-11",
      "[&_button]:min-h-11",
      "@3xl/deploys:static",
    );
    expect(building.trigger).toHaveClass("@max-3xl/deploys:pr-28");
    // A margin, so the meta line clips at the lane rather than under it.
    expect(building.meta).toHaveClass("@max-2xl/deploys:mr-28");
    expect(building.headline).toHaveClass(
      "@2xl/deploys:@max-3xl/deploys:pr-28",
    );
    // An item too long for the narrowed line ends in an ellipsis.
    expect(
      within(building.meta as HTMLElement).getByText(
        "Pre-deploy command running",
      ),
    ).toHaveClass("min-w-0", "truncate");

    const stalled = await lines("dep-stalled");
    expect(
      screen.getByText("The health check has not passed for 5 minutes"),
    ).toHaveClass("@max-3xl/deploys:pr-28");
    expect(stalled.trigger).toHaveClass("@max-3xl/deploys:pr-28");
    expect(stalled.meta).not.toHaveClass("@max-2xl/deploys:mr-28");
    expect(stalled.headline).not.toHaveClass(
      "@2xl/deploys:@max-3xl/deploys:pr-28",
    );

    // The Live badge is a line tall and stays beside its own line.
    const current = await lines("dep-current");
    expect(current.trigger).toHaveClass("@max-3xl/deploys:pr-28");
    expect(current.meta).not.toHaveClass("@max-2xl/deploys:mr-28");
    expect(current.headline).not.toHaveClass(
      "@2xl/deploys:@max-3xl/deploys:pr-28",
    );

    // No action, no lane.
    const expired = await lines("dep-expired");
    expect(expired.trigger).not.toHaveClass("@max-3xl/deploys:pr-28");
    expect(expired.meta).not.toHaveClass("@max-2xl/deploys:mr-28");
    expect(expired.headline).not.toHaveClass(
      "@2xl/deploys:@max-3xl/deploys:pr-28",
    );
  });

  it("uses a complete count only after pagination is exhausted", async () => {
    state.deploys = [row()];
    state.hasMore = false;

    renderPage();

    expect(await screen.findByText("1 deploy")).toBeInTheDocument();
    expect(screen.queryByText(/loaded/)).not.toBeInTheDocument();
  });
});

// w4/702 (as w4/686): the loading frame's reserved text sits in a <p>, so
// every bar there must be phrasing content or a direct load fails hydration.
it("hydrates the route's loading frame without a mismatch (w4/702)", () => {
  const probe = hydrateAcrossBoundary(<DeploysListSkeleton />, {
    serverNow: NOW,
    clientNow: NOW,
  });
  expect(probe.html).toContain("deploys-table-frame");
  expect(probe.recovered).toEqual([]);
});

// w4/m219 (a841): a query typed into the server-rendered history search before
// handlers attach is wiped by hydration.
it("keeps the history search uneditable until hydration (w4/m219)", async () => {
  state.deploys = [
    row(),
    row({ id: "dep-failed", commitMessage: "Broken startup" }),
  ];
  const router = pageRouter();
  await router.load();
  const { container, hydrate, getByRole } = serverRendered(
    <RouterProvider router={router} />,
  );
  const search = () =>
    getByRole<HTMLInputElement>("textbox", {
      name: "Search loaded deploys and commits",
    });
  expect(search().disabled).toBe(true);
  await hydrate();
  expect(search().disabled).toBe(false);
  await userEvent.type(search(), "broken");
  expect(search().value).toBe("broken");
  expect(container).toHaveTextContent("dep-failed");
  expect(container).not.toHaveTextContent("dep-live");
});

// w1/157: Render's cron Deploys rows carry no action, so a cron job's previous
// deploy has no Rollback, and its row keeps no room for one.
describe("DeploysListPage on a cron job", () => {
  it("offers no Rollback on a previous deploy", async () => {
    serverState.type = "cron_job";
    deployActions = mockAllowedResourceActions("web").useDeployActions();
    state.deploys = [
      row({ id: "dep-current", status: "live" }),
      row({ id: "dep-previous", status: "deactivated" }),
    ];
    renderPage();

    const headline = await screen.findByTitle("dep-previous");
    expect(screen.queryByRole("button", { name: /^Rollback/ })).toBeNull();
    const tr = headline.closest("tr")!;
    expect(tr.lastElementChild).toBeEmptyDOMElement();
    expect(headline.nextElementSibling!.children[1]).not.toHaveClass(
      "@max-3xl/deploys:pr-28",
    );
  });

  it("still offers it on another type's previous deploy", async () => {
    deployActions = mockAllowedResourceActions("web").useDeployActions();
    state.deploys = [row({ id: "dep-previous", status: "deactivated" })];
    renderPage();
    expect(
      await screen.findByRole("button", { name: "Rollback dep-previous" }),
    ).toBeInTheDocument();
  });
});

// w1/240: a static site's rows open its deploy under /static, as its Rollback
// does. Through /services the loader redirected the open to /static, so the
// address changed twice and the hover's warm-up went to the wrong route.
describe("DeploysListPage on a static site", () => {
  it("opens each row's deploy in the service's own tree", async () => {
    serverState.type = "static_site";
    state.deploys = [row({ id: "dep-live", status: "live" })];
    const router = pageRouter("/static");
    const user = userEvent.setup();
    render(<RouterProvider router={router} />);

    const link = await screen.findByRole("link", { name: /dep-live/ });
    expect(link).toHaveAttribute("href", "/static/web/deploys/dep-live");
    await user.click(link);
    expect(await screen.findByText("deploy detail")).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/static/web/deploys/dep-live");
  });
});

// w3/m555: Render's Deploys page reads "Search deploys and commits" for every
// type, and a repo-backed cron job builds from it with Manual Build.
describe("DeploysListPage search and Manual Build", () => {
  it("reads Render's search placeholder on every Deploys page", async () => {
    state.deploys = [row()];
    renderPage();
    expect(
      await screen.findByRole("textbox", {
        name: "Search loaded deploys and commits",
      }),
    ).toHaveAttribute("placeholder", "Search deploys and commits");
  });

  it("builds a repo-backed cron job from Manual Build and opens the new build", async () => {
    serverState.type = "cron_job";
    deployActions = mockAllowedResourceActions("web").useDeployActions();
    state.deploys = [row()];
    const user = userEvent.setup();
    renderPage();

    const button = await screen.findByRole("button", { name: "Manual Build" });
    expect(button).toBeEnabled();
    await user.click(button);

    // Render toasts no success, only a failure, kept until dismissed
    // (w3/m643).
    expect(triggerDeploy).toHaveBeenCalledExactlyOnceWith("web", {
      toastOnlyFailure: true,
    });
    // No confirm or menu: the build's page opens at once.
    expect(await screen.findByText("deploy detail")).toBeInTheDocument();
    expect(screen.queryByRole("alertdialog")).toBeNull();
    expect(screen.queryByRole("menu")).toBeNull();
  });

  it("stays on the list when the build is refused", async () => {
    serverState.type = "cron_job";
    deployActions = mockAllowedResourceActions("web").useDeployActions();
    triggerDeploy.mockResolvedValueOnce(null as never);
    state.deploys = [row()];
    const user = userEvent.setup();
    renderPage();

    await user.click(
      await screen.findByRole("button", { name: "Manual Build" }),
    );
    expect(triggerDeploy).toHaveBeenCalledOnce();
    expect(screen.queryByText("deploy detail")).toBeNull();
    expect(screen.getByRole("button", { name: "Manual Build" })).toBeEnabled();
  });

  it("disables Manual Build with the permission's reason", async () => {
    serverState.type = "cron_job";
    deployActions = mockAllowedResourceActions("web", {
      deploy: { outcome: "denied" },
    }).useDeployActions();
    state.deploys = [row()];
    const user = userEvent.setup();
    renderPage();

    const button = await screen.findByRole("button", { name: "Manual Build" });
    expect(button).toBeDisabled();
    await user.hover(button.parentElement!);
    expect(await screen.findByRole("tooltip")).toHaveTextContent(
      "Your role can’t perform this action. Ask a workspace admin.",
    );
    expect(triggerDeploy).not.toHaveBeenCalled();
  });

  // Render's `h_e` (w3/108): with the workspace's pipeline minutes spent the
  // button is disabled with that notice, ahead of any other reason.
  it("disables Manual Build with Render's notice while pipeline minutes are spent", async () => {
    serverState.type = "cron_job";
    deployActions = mockAllowedResourceActions("web", {
      deploy: { outcome: "denied" },
    }).useDeployActions();
    vi.mocked(usePipelineMinutesExceeded).mockReturnValue(true);
    state.deploys = [row()];
    const user = userEvent.setup();
    renderPage();

    const button = await screen.findByRole("button", { name: "Manual Build" });
    expect(button).toBeDisabled();
    await user.hover(button.parentElement!);
    const notice = await screen.findByRole("tooltip");
    expect(notice).toHaveTextContent(
      "You’ve used up the maximum number of pipeline minutes specified by your spend limit.Learn more.",
    );
    expect(notice).not.toHaveTextContent("Your role");
    expect(
      within(notice).getByRole("link", { name: "pipeline minutes" }),
    ).toHaveAttribute("href", "/workspace/settings#build-pipeline");
    expect(
      within(notice).getByRole("link", { name: "Learn more" }),
    ).toHaveAttribute(
      "href",
      "https://bex.co/docs/platform/free-and-plan-limits#usage-runs-out",
    );
    await user.click(button);
    expect(triggerDeploy).not.toHaveBeenCalled();
  });

  it.each([
    ["an image-backed cron job", "cron_job", null],
    ["a web service", "web_service", "https://github.com/acme/web.git"],
    ["a background worker", "background_worker", "https://github.com/acme/w"],
  ])("offers no Manual Build on %s", async (_, type, repo) => {
    serverState.type = type;
    serverState.repo = repo;
    state.deploys = [row()];
    renderPage();
    await screen.findByRole("textbox", {
      name: "Search loaded deploys and commits",
    });
    expect(screen.queryByRole("button", { name: "Manual Build" })).toBeNull();
  });

  it("reserves Manual Build where the ready page draws it", async () => {
    serverState.type = "cron_job";
    deployActions = mockAllowedResourceActions("web").useDeployActions();
    state.deploys = [row()];
    const ready = renderPage();
    const button = await screen.findByRole("button", { name: "Manual Build" });
    const slot = button.closest("[data-deploys-action]")!;

    const skeleton = render(<DeploysListSkeleton manualBuild />);
    const reserved = skeleton.container.querySelector("[data-deploys-action]")!;
    expect(reserved).not.toBeNull();
    expect(reserved.className).toBe(slot.className);
    // The same button box: its variant, size and touch height.
    const box = reserved.querySelector(".invisible")!;
    for (const name of ["h-8", "max-lg:h-11", "border"]) {
      expect(box).toHaveClass(name);
      expect(button).toHaveClass(name);
    }
    expect(box).toHaveTextContent("Manual Build");
    expect(
      render(<DeploysListSkeleton />).container.querySelector(
        "[data-deploys-action]",
      ),
    ).toBeNull();
    ready.unmount();
  });

  // w22/m849: a Build-Source-linked cron job keeps Trigger Run alone in the
  // header and deploys latest or a specific bld-… build from its Deploys page.
  describe("Build-Source-linked cron job (w22/m849)", () => {
    beforeEach(() => {
      serverState.type = "cron_job";
      serverState.repo = null;
      serverState.buildSourceId = "bds-mono";
      deployActions = mockAllowedResourceActions("web").useDeployActions();
      state.deploys = [row()];
    });

    it("deploys the latest build from Manual Deploy without git-only or Restart items", async () => {
      const user = userEvent.setup();
      renderPage();

      const button = await screen.findByRole("button", {
        name: "Manual Deploy",
      });
      expect(screen.queryByRole("button", { name: "Manual Build" })).toBeNull();
      await user.click(button);

      expect(
        screen.getByRole("menuitem", { name: "Deploy latest build" }),
      ).toBeInTheDocument();
      expect(
        screen.getByRole("menuitem", { name: "Deploy a specific build…" }),
      ).toBeInTheDocument();
      expect(screen.queryByText("Deploy a specific commit")).toBeNull();
      expect(screen.queryByText("Clear build cache & deploy")).toBeNull();
      expect(screen.queryByText("Restart service")).toBeNull();

      await user.click(
        screen.getByRole("menuitem", { name: "Deploy latest build" }),
      );
      await waitFor(() =>
        expect(triggerDeploy).toHaveBeenCalledExactlyOnceWith("web", {
          onViewDeploys: expect.any(Function),
        }),
      );
      expect(await screen.findByText("deploy detail")).toBeInTheDocument();
    });

    it("deploys a specific succeeded bld-… build and opens the deploy detail", async () => {
      buildSourceBuildsState.builds = [
        {
          id: "bld-failed1",
          buildSourceId: "bds-mono",
          status: "failed",
          succeeded: false,
          commitId: "1111111aaaa",
          commitUrl: null,
          imageRef: null,
          imageSha: null,
          createdAt: "2026-07-16T02:00:00Z",
        },
        {
          id: "bld-good002",
          buildSourceId: "bds-mono",
          status: "succeeded",
          succeeded: true,
          commitId: "abcdef123456",
          commitUrl: null,
          imageRef: null,
          imageSha: null,
          createdAt: "2026-07-16T01:00:00Z",
        },
      ];
      const user = userEvent.setup();
      renderPage();

      await user.click(
        await screen.findByRole("button", { name: "Manual Deploy" }),
      );
      await user.click(
        screen.getByRole("menuitem", { name: "Deploy a specific build…" }),
      );

      await screen.findByRole("alertdialog");
      expect(
        screen.getByRole("button", { name: /bld-failed1/ }),
      ).toBeDisabled();
      await user.click(screen.getByRole("button", { name: /bld-good002/ }));
      await user.click(screen.getByRole("button", { name: "Deploy build" }));

      await waitFor(() =>
        expect(triggerDeploy).toHaveBeenCalledExactlyOnceWith("web", {
          buildId: "bld-good002",
        }),
      );
      expect(await screen.findByText("deploy detail")).toBeInTheDocument();
    });

    it("disables Build-Source cron Manual Deploy items when deploy is denied, and all but the specific build when pipeline minutes are spent", async () => {
      deployActions = mockAllowedResourceActions("web", {
        deploy: { outcome: "denied" },
      }).useDeployActions();
      const user = userEvent.setup();
      const view = renderPage();

      await user.click(
        await screen.findByRole("button", { name: "Manual Deploy" }),
      );
      expect(
        screen.getByRole("menuitem", { name: "Deploy latest build" }),
      ).toHaveAttribute("aria-disabled", "true");
      expect(
        screen.getByRole("menuitem", { name: "Deploy a specific build…" }),
      ).toHaveAttribute("aria-disabled", "true");
      view.unmount();

      // A Build-Source-linked service is not wrapped: its items are disabled
      // one by one, all but the specific build (w4/m993).
      vi.mocked(usePipelineMinutesExceeded).mockReturnValue(true);
      deployActions = mockAllowedResourceActions("web").useDeployActions();
      try {
        renderPage();
        await user.click(
          await screen.findByRole("button", { name: "Manual Deploy" }),
        );
        expect(
          screen.getByRole("menuitem", { name: "Deploy latest build" }),
        ).toHaveAttribute("aria-disabled", "true");
        expect(
          screen.getByRole("menuitem", { name: "Deploy a specific build…" }),
        ).not.toHaveAttribute("aria-disabled", "true");
      } finally {
        vi.mocked(usePipelineMinutesExceeded).mockReturnValue(false);
      }
    });

    it("reserves Manual Deploy in DeploysListSkeleton and DeployHistorySkeleton with matching geometry", async () => {
      const ready = renderPage();
      const button = await screen.findByRole("button", {
        name: "Manual Deploy",
      });
      const slot = button.closest("[data-deploys-action]")!;

      const skeleton = render(<DeploysListSkeleton manualDeploy />);
      const reserved = skeleton.container.querySelector(
        "[data-deploys-action]",
      )!;
      expect(reserved).not.toBeNull();
      expect(reserved.className).toBe(slot.className);
      const box = reserved.querySelector(".invisible")!;
      for (const name of ["h-8", "max-lg:h-11", "border"]) {
        expect(box).toHaveClass(name);
        expect(button).toHaveClass(name);
      }
      expect(box).toHaveTextContent("Manual Deploy");
      skeleton.unmount();

      // DeployHistorySkeleton wires manualDeploy for a Build-Source cron job.
      const root = createRootRoute();
      const route = createRoute({
        getParentRoute: () => root,
        path: "/services/$serviceId/deploys",
        component: () => <DeployHistorySkeleton />,
      });
      const router = createRouter({
        routeTree: root.addChildren([route]),
        history: createMemoryHistory({
          initialEntries: ["/services/web/deploys"],
        }),
        context: { client: {} as never, session: null },
      });
      const pending = render(<RouterProvider router={router} />);
      await waitFor(() =>
        expect(
          pending.container.querySelector("[data-deploys-action]"),
        ).not.toBeNull(),
      );
      expect(
        pending.container.querySelector("[data-deploys-action]"),
      ).toHaveTextContent("Manual Deploy");
      pending.unmount();
      ready.unmount();
    });
  });
});

// w4/m994: Render's CancelReasonText under a canceled row, an image deploy's
// ExternalImageSHA, and the disabled Rollback of an older row.
describe("DeploysListPage deploy history as Render's (w4/m994)", () => {
  const canceled = (overrides: Partial<DeployRow>) =>
    row({
      status: "canceled",
      finishedAt: "2026-07-16T00:01:00Z",
      preDeployStatus: "",
      ...overrides,
    });

  it("says who canceled a deploy: 'Canceled by you', another person, and via API", async () => {
    state.deploys = [
      canceled({
        id: "dep-mine",
        canceledBy: { email: VIEWER, avatarURL: null },
      }),
      canceled({
        id: "dep-key",
        canceledBy: { email: VIEWER, avatarURL: null },
        canceledWithApiKey: true,
      }),
      canceled({
        id: "dep-theirs",
        canceledBy: { email: "sam@example.com", avatarURL: null },
      }),
    ];
    renderPage();

    expect(await screen.findByText("Canceled by you")).toBeInTheDocument();
    expect(screen.getByText("Canceled by you via API")).toBeInTheDocument();
    const theirs = screen.getByTestId("deploy-canceled-by-user");
    expect(theirs).toHaveTextContent("sam@example.com");
    expect(theirs.closest("p")).toHaveTextContent(
      /^Canceled by .*sam@example.com$/,
    );
  });

  it("links the deploy that superseded a canceled one, and words a suspend", async () => {
    state.deploys = [
      canceled({
        id: "dep-old",
        cancelReason: "Superseded by dep-new",
        cancelReasonTemplate: {
          code: "superseded_by",
          params: { deploy: "dep-new" },
          parts: [],
          remainder: "",
        },
      }),
      canceled({
        id: "dep-paused",
        cancelReason: "Canceled when the service was suspended",
        cancelReasonTemplate: {
          code: "canceled_suspended",
          params: {},
          parts: [],
          remainder: "",
        },
      }),
    ];
    renderPage();

    const link = await screen.findByRole("link", { name: "dep-new" });
    expect(link).toHaveAttribute("href", "/services/web/deploys/dep-new");
    expect(link.closest("p")).toHaveTextContent(
      "Canceled when dep-new started",
    );
    expect(
      screen.getByText("Canceled when the service was suspended"),
    ).toBeInTheDocument();
  });

  it("titles an image deploy's row by its digest and tag, and by the tag alone before the digest is known", async () => {
    const digest = `sha256:${"ab12cd3".padEnd(64, "e")}`;
    state.deploys = [
      row({
        id: "dep-img",
        status: "live",
        commitId: "",
        commitMessage: "",
        image: "registry.example.com/web:1.2.3",
        imageSha: digest,
      }),
      row({
        id: "dep-img-new",
        status: "queued",
        commitId: "",
        commitMessage: "",
        image: "registry.example.com/web:1.2.4",
        imageSha: "",
      }),
    ];
    renderPage();

    const first = await screen.findByTitle("dep-img");
    expect(first).toHaveTextContent("ab12cd31.2.3");
    expect(within(first).getByTitle(digest)).toHaveTextContent("ab12cd3");
    expect(
      within(first).getByTitle("registry.example.com/web:1.2.3"),
    ).toHaveTextContent("1.2.3");
    const second = screen.getByTitle("dep-img-new");
    expect(second).toHaveTextContent("1.2.4");
    expect(second.querySelector("[title^='sha256']")).toBeNull();
  });

  it("shows a disabled Rollback on an older deploy that cannot be rolled back, and nothing on a newer one", async () => {
    state.deploys = [
      row({
        id: "dep-newer-failed",
        status: "build_failed",
        createdAt: "2026-07-17T00:00:00Z",
      }),
      row({
        id: "dep-current",
        status: "live",
        createdAt: "2026-07-16T00:00:00Z",
      }),
      row({
        id: "dep-old-failed",
        status: "build_failed",
        createdAt: "2026-07-15T00:00:00Z",
      }),
      row({
        id: "dep-old-canceled",
        status: "canceled",
        createdAt: "2026-07-14T00:00:00Z",
      }),
      row({
        id: "dep-old-gone",
        status: "deactivated",
        buildAvailable: false,
        createdAt: "2026-07-13T00:00:00Z",
      }),
    ];
    renderPage();

    expect(
      await screen.findByRole("button", {
        name: "Disabled Rollback dep-old-failed",
      }),
    ).toBeDisabled();
    expect(
      screen.getByRole("button", {
        name: "Disabled Rollback dep-old-canceled",
      }),
    ).toBeDisabled();
    expect(
      screen.getByRole("button", { name: "Disabled Rollback dep-old-gone" }),
    ).toBeDisabled();
    expect(screen.queryByText(/Disabled Rollback dep-newer-failed/)).toBeNull();
    expect(screen.queryByText(/Disabled Rollback dep-current/)).toBeNull();
  });

  // w41/m5: a deploy built for a runtime other than the service's current one
  // cannot be rolled back to, as Render's ROLLBACK_UNSUPPORTED_RUNTIME_CHANGE
  // row draws it: the disabled Rollback. So does one whose settings are no
  // longer stored (w34-routine/653). One with the current runtime keeps its
  // Rollback.
  it("shows a disabled Rollback on a deploy built for another runtime or with its settings gone", async () => {
    state.deploys = [
      row({
        id: "dep-current",
        status: "live",
        createdAt: "2026-07-16T00:00:00Z",
      }),
      row({
        id: "dep-docker",
        status: "deactivated",
        buildAvailable: true,
        runtimeChanged: false,
        settingsAvailable: true,
        createdAt: "2026-07-15T00:00:00Z",
      }),
      row({
        id: "dep-node",
        status: "deactivated",
        buildAvailable: true,
        runtimeChanged: true,
        createdAt: "2026-07-14T00:00:00Z",
      }),
      row({
        id: "dep-unset",
        status: "deactivated",
        buildAvailable: true,
        settingsAvailable: false,
        createdAt: "2026-07-13T00:00:00Z",
      }),
    ];
    renderPage();

    expect(
      await screen.findByRole("button", { name: "Disabled Rollback dep-node" }),
    ).toBeDisabled();
    expect(
      screen.getByRole("button", { name: "Disabled Rollback dep-unset" }),
    ).toBeDisabled();
    expect(
      screen.queryByRole("button", { name: "Rollback dep-node" }),
    ).toBeNull();
    expect(
      screen.getByRole("button", { name: "Rollback dep-docker" }),
    ).toBeEnabled();
  });

  it("offers a cron job's rows neither Cancel nor a disabled Rollback", async () => {
    serverState.type = "cron_job";
    state.deploys = [
      row({
        id: "dep-open",
        status: "build_in_progress",
        createdAt: "2026-07-17T00:00:00Z",
      }),
      row({
        id: "dep-current",
        status: "live",
        createdAt: "2026-07-16T00:00:00Z",
      }),
      row({
        id: "dep-old-failed",
        status: "build_failed",
        createdAt: "2026-07-15T00:00:00Z",
      }),
    ];
    renderPage();

    await screen.findByTitle("dep-old-failed");
    expect(
      screen.queryByRole("button", { name: /Cancel|Rollback/ }),
    ).toBeNull();
  });

  it("offers Cancel on another type's open deploy", async () => {
    deployActions = mockAllowedResourceActions("web").useDeployActions();
    state.deploys = [row({ id: "dep-open", status: "build_in_progress" })];
    renderPage();
    expect(
      await screen.findByRole("button", { name: "Cancel dep-open" }),
    ).toBeInTheDocument();
  });
});
