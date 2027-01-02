import { beforeEach, describe, expect, it, vi } from "vitest";
import {
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { toast } from "sonner";
import { FocusKeeper } from "@/common/components/focus-keeper";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { mockCapabilities } from "@/test/mocks/capabilities";
import { codedGraphQLError } from "@/test/mocks/apollo";
import { press } from "@/test/press";
import { AgentRepoEnvironmentsCard } from "@/features/agent-environment/components/agent-repo-environments-card";
import type { UseAgentRepoEnvironmentsResult } from "@/features/agent-environment/hooks/use-agent-repo-environments";
import {
  MAX_REPO_ENVIRONMENTS,
  type RepoEnvironmentView,
} from "@/features/agent-environment/lib/repo-environments";
import type { RepoEnvironmentBuildView } from "@/features/agent-environment/lib/repo-environment-builds";
import type {
  UseAgentRepoEnvironmentBuildResult,
  UseAgentRepoEnvironmentBuildsResult,
} from "@/features/agent-environment/hooks/use-agent-repo-environment-builds";

const hook = vi.hoisted(() => ({
  current: null as unknown as UseAgentRepoEnvironmentsResult,
  buildNow: null as unknown as () => Promise<unknown>,
}));

vi.mock(
  "@/features/agent-environment/hooks/use-agent-repo-environments",
  () => ({ useAgentRepoEnvironments: () => hook.current }),
);

vi.mock("sonner", () => ({ toast: { success: vi.fn(), error: vi.fn() } }));

// The build log view reads the repository's builds on its own (ADR111).
vi.mock(
  "@/features/agent-environment/hooks/use-agent-repo-environment-builds",
  () => ({
    useAgentRepoEnvironmentBuilds: (): UseAgentRepoEnvironmentBuildsResult => ({
      builds: [],
      loading: false,
      error: undefined,
      retry: vi.fn(),
      buildNow:
        hook.buildNow as UseAgentRepoEnvironmentBuildsResult["buildNow"],
      starting: false,
    }),
    useAgentRepoEnvironmentBuild: (): UseAgentRepoEnvironmentBuildResult => ({
      build: null,
      loading: false,
      error: undefined,
      retry: vi.fn(),
    }),
  }),
);

// The add dialog's repository picker offers the workspace's connected
// repositories, as the secrets card's repo scope does.
vi.mock("@/features/services/hooks/use-repos", () => ({
  useRepos: () => ({
    repos: [{ fullName: "acme/api" }, { fullName: "acme/web" }],
    loading: false,
    error: undefined,
    refetch: vi.fn(),
  }),
}));

const API: RepoEnvironmentView = {
  repo: "acme/api",
  version: "v-api",
  setup: [
    { name: "deps", run: "npm ci" },
    { name: "build", run: "npm run build" },
  ],
  checks: [
    { name: "lint", run: "npm run lint" },
    { name: "test", run: "npm test" },
  ],
  latestBuild: null,
  updatedAt: "2026-11-14T09:00:00Z",
};

/** A checks-only environment: it builds a clone alone (ADR111 D12). */
const WEB: RepoEnvironmentView = {
  repo: "acme/web",
  version: "v-clone",
  setup: [],
  checks: [{ name: "test", run: "npm test" }],
  latestBuild: null,
  updatedAt: "2026-11-14T09:00:00Z",
};

/**
 * A repository a session used with no environment saved: listed with no
 * steps and no updatedAt, booting from a clone of it (ADR111 D12).
 */
const WORKER: RepoEnvironmentView = {
  repo: "acme/worker",
  version: "v-clone",
  setup: [],
  checks: [],
  latestBuild: null,
  updatedAt: null,
};

const hoursAgo = (n: number) =>
  new Date(Date.now() - n * 3_600_000).toISOString();

function build(
  status: string,
  over: Partial<RepoEnvironmentBuildView> = {},
): RepoEnvironmentBuildView {
  return {
    __typename: "AgentRepoEnvironmentBuild",
    id: `arb-${status}`,
    ownerId: "tea-1",
    repo: "acme/api",
    version: "v-api",
    trigger: "manual",
    status,
    failureCode: null,
    failureReason: null,
    headSha: null,
    sizeBytes: null,
    imageAvailable: status === "success",
    createdAt: hoursAgo(3),
    startedAt: null,
    finishedAt: null,
    ...over,
  };
}

function setup(
  environments: RepoEnvironmentView[] = [API],
  over: Partial<UseAgentRepoEnvironmentsResult> = {},
) {
  const set = vi.fn(async () => undefined);
  const remove = vi.fn(async () => undefined);
  const buildNow = vi.fn(async () => build("queued"));
  hook.buildNow = buildNow;
  hook.current = {
    environments,
    loading: false,
    error: undefined,
    refetch: vi.fn(async () => undefined),
    set,
    remove,
    saving: false,
    ...over,
  };
  render(
    <>
      <FocusKeeper />
      <AgentRepoEnvironmentsCard ownerId="tea-1" />
    </>,
  );
  return { set, remove, buildNow, user: userEvent.setup() };
}

const dialog = () => screen.getByTestId("agent-repo-environment-dialog");
const field = (label: string) => within(dialog()).getByLabelText(label);
const saveButton = () => within(dialog()).getByRole("button", { name: "Save" });

async function openAdd(user: ReturnType<typeof userEvent.setup>) {
  await user.click(screen.getByRole("button", { name: "Add environment" }));
}

describe("AgentRepoEnvironmentsCard (ADR109)", () => {
  beforeEach(() => {
    vi.mocked(useCapabilities).mockReturnValue(mockCapabilities());
    vi.mocked(toast.success).mockClear();
  });

  it("renders the skeleton, with the static header, while loading", () => {
    setup([], { loading: true });
    const skeleton = screen.getByTestId("agent-repo-environments-skeleton");
    expect(skeleton).toHaveTextContent("Repository environments");
    expect(skeleton.querySelector("[data-slot=card-title]")).not.toBeNull();
    expect(
      skeleton.querySelector("[data-slot=card-description]"),
    ).not.toBeNull();
  });

  // The skeleton previews the ready card region for region: one 3.5rem
  // repository row (the empty line has the same height), then the Add button
  // and the help line reserved at its taller variant.
  it("draws the ready card's regions at their heights", () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ loading: true, loaded: false, canManage: false }),
    );
    setup([], { loading: true });
    const skeleton = screen.getByTestId("agent-repo-environments-skeleton");
    const [skeletonRow, skeletonActions] = Array.from(
      skeleton.querySelector("[data-slot=card-content]")!.children,
    );
    // 3.5rem inside a 1px border: the list's box around one row.
    const rowBox = ["box-content", "h-14", "border", "border-transparent"];
    expect(skeletonRow).toHaveClass(...rowBox);
    expect(skeletonActions).toHaveClass("space-y-2", "border-t", "pt-4");
    // The Add bar is the button's own box: its height, padding, icon and
    // label, so it is the button's width in every language.
    const addBar = screen.getByTestId("repo-envs-add-skeleton");
    expect(addBar).toHaveClass(
      "h-9",
      "border",
      "px-3",
      "text-sm",
      "font-medium",
    );
    expect(addBar).toHaveTextContent("Add environment");
    expect(addBar.querySelector(".size-4")).not.toBeNull();
    const help = screen.getByTestId("repo-envs-help-skeleton");
    expect(help).toHaveClass("grid", "text-xs");
    const [admin, member] = Array.from(help.children);
    expect(admin).toHaveClass("col-start-1", "row-start-1");
    expect(member).toHaveClass("invisible", "col-start-1", "row-start-1");
    expect(admin.textContent).not.toBe("");
    expect(member.textContent).not.toBe("");
    cleanup();

    setup([]);
    const empty = screen.getByText("No repository environments yet.");
    expect(empty).toHaveClass(...rowBox);
    const addButton = screen.getByRole("button", { name: "Add environment" });
    expect(addButton).toHaveClass("h-9", "border", "has-[>svg]:px-3");
    expect(addButton.closest(".border-t")).toHaveClass("space-y-2", "pt-4");
    cleanup();

    setup([API]);
    const list = screen.getByTestId("agent-repo-environments");
    expect(list).toHaveClass("border");
    expect(list.firstChild).toHaveClass("h-14");
    cleanup();

    // A row's newest build sits on its first line: the row keeps its
    // 3.5rem, so the skeleton's one row still previews it (ADR111).
    setup([{ ...API, latestBuild: build("failed") }]);
    const row = screen.getByTestId("agent-repo-environments").firstChild;
    expect(row).toHaveClass("h-14");
    const latest = screen.getByTestId("repo-environment-latest-build");
    expect(latest.parentElement).toHaveTextContent("acme/api");
    expect(latest.parentElement).toHaveClass("flex", "items-center");
  });

  it.each([
    ["queued", "Queued"],
    ["building", "Building"],
    ["success", "Ready"],
    ["failed", "Failed"],
    ["cancelled", "Cancelled"],
  ])(
    "shows a repository's newest build when it is %s, with its age",
    (status, label) => {
      setup([
        {
          ...API,
          latestBuild: build(status, {
            createdAt: hoursAgo(5),
            finishedAt: ["success", "failed", "cancelled"].includes(status)
              ? hoursAgo(3)
              : null,
            startedAt: status === "queued" ? null : hoursAgo(4),
          }),
        },
      ]);
      const latest = screen.getByTestId("repo-environment-latest-build");
      const badge = within(latest).getByTestId("repo-environment-build-status");
      expect(badge).toHaveTextContent(label);
      expect(badge).toHaveAttribute("data-status", status);
      // A settled build's age is since it finished; a running one's since it
      // started; a queued one's since it was queued.
      const age =
        status === "queued" ? "5h" : status === "building" ? "4h" : "3h";
      expect(latest.querySelector("time")).toHaveTextContent(age);
      expect(screen.queryByTestId("repo-environment-not-built")).toBeNull();
    },
  );

  // Every listed repository builds, a checks-only one or one with no
  // environment as a clone alone (ADR111 D12).
  it.each([
    ["with setup steps", API],
    ["checks-only", WEB],
    ["with no environment", WORKER],
  ])("says when a repository %s has not built yet", (_, environment) => {
    setup([environment]);
    expect(screen.getByTestId("repo-environment-not-built")).toHaveTextContent(
      "Not built yet",
    );
    expect(
      screen.getByRole("button", { name: `Builds of ${environment.repo}` }),
    ).toBeInTheDocument();
  });

  it("shows a checks-only environment's build, and admins build it now", async () => {
    const { user, buildNow } = setup([
      { ...WEB, latestBuild: build("success", { repo: "acme/web" }) },
    ]);
    const latest = screen.getByTestId("repo-environment-latest-build");
    expect(
      within(latest).getByTestId("repo-environment-build-status"),
    ).toHaveTextContent("Ready");
    await user.click(
      screen.getByRole("button", { name: "Builds of acme/web" }),
    );
    const builds = screen.getByTestId("agent-repo-environment-builds-dialog");
    const buildNowButton = within(builds).getByRole("button", {
      name: "Build now",
    });
    expect(buildNowButton).toBeEnabled();
    await user.click(buildNowButton);
    expect(buildNow).toHaveBeenCalledTimes(1);
    expect(toast.success).toHaveBeenCalledWith("Queued a build of acme/web");
  });

  // A repository a session uses with no environment (ADR111 D12): its
  // build, that it has none, and no delete; admins add one from the row.
  it("lists a repository in use with no environment, its build and no delete", async () => {
    const { user, set, buildNow } = setup([
      API,
      { ...WORKER, latestBuild: build("building", { repo: "acme/worker" }) },
    ]);
    const rows = within(screen.getByTestId("agent-repo-environments"))
      .getAllByRole("listitem")
      .map((row) => within(row));
    expect(rows[1]!.getByText("acme/worker")).toBeInTheDocument();
    expect(
      rows[1]!.getByTestId("repo-environment-build-status"),
    ).toHaveTextContent("Building");
    expect(
      rows[1]!.getByTestId("agent-repo-environment-summary"),
    ).toHaveTextContent("No environment · sessions start from a clone of it");
    expect(
      screen.queryByRole("button", {
        name: "Delete the environment for acme/worker",
      }),
    ).toBeNull();
    expect(
      screen.getByRole("button", {
        name: "Delete the environment for acme/api",
      }),
    ).toBeInTheDocument();

    await user.click(
      screen.getByRole("button", { name: "Builds of acme/worker" }),
    );
    const builds = screen.getByTestId("agent-repo-environment-builds-dialog");
    await user.click(within(builds).getByRole("button", { name: "Build now" }));
    expect(buildNow).toHaveBeenCalledTimes(1);
    await user.click(
      within(builds).getAllByRole("button", { name: "Close" })[0]!,
    );

    // Edit opens the editor on that repository, as a new environment.
    await user.click(screen.getByRole("button", { name: "Edit acme/worker" }));
    expect(
      within(dialog()).getByRole("heading", { name: "Edit acme/worker" }),
    ).toBeInTheDocument();
    expect(
      within(dialog()).queryByRole("combobox", { name: "Repository" }),
    ).toBeNull();
    expect(within(dialog()).queryByRole("alert")).toBeNull();
    await user.type(field("Setup step 1 name"), "deps");
    await user.type(field("Setup step 1 command"), "go mod download");
    await user.click(saveButton());
    expect(set).toHaveBeenCalledWith("acme/worker", {
      setup: [{ name: "deps", run: "go mod download" }],
      checks: [],
    });
    expect(toast.success).toHaveBeenCalledWith(
      "Saved the environment for acme/worker",
    );
  });

  // Saving one adds an environment, so the workspace's limit applies.
  it("refuses to add an environment to a repository in use past the limit", async () => {
    const full = Array.from({ length: MAX_REPO_ENVIRONMENTS }, (_, i) => ({
      ...API,
      repo: `acme/repo-${i}`,
    }));
    const { user, set } = setup([...full, WORKER]);
    await user.click(screen.getByRole("button", { name: "Edit acme/worker" }));
    expect(within(dialog()).getByRole("alert")).toHaveTextContent(
      "reached its limit of 50 repository environments",
    );
    await user.type(field("Check 1 name"), "test");
    await user.type(field("Check 1 command"), "go test ./...");
    await user.click(saveButton());
    expect(set).not.toHaveBeenCalled();
  });

  // No other repository would be taken either, so the field is not marked.
  it("says the limit without marking the repository", async () => {
    const full = Array.from({ length: MAX_REPO_ENVIRONMENTS }, (_, i) => ({
      ...API,
      repo: `acme/repo-${i}`,
    }));
    const { user } = setup(full);
    await openAdd(user);
    const repo = within(dialog()).getByRole("combobox", { name: "Repository" });
    await user.type(repo, "acme/web");
    expect(within(dialog()).getByRole("alert")).toHaveTextContent(
      "reached its limit of 50 repository environments",
    );
    expect(repo).toBeValid();
    expect(repo).not.toHaveAccessibleDescription();
  });

  it("lets a member read a repository in use with no environment", async () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "DEVELOPER", canManage: false }),
    );
    const { user } = setup([WORKER]);
    await user.click(screen.getByRole("button", { name: "View acme/worker" }));
    expect(within(dialog()).getByText("No setup steps")).toBeInTheDocument();
    expect(within(dialog()).getByText("No checks")).toBeInTheDocument();
    expect(within(dialog()).queryByRole("alert")).toBeNull();
    expect(within(dialog()).queryByRole("textbox")).toBeNull();
  });

  // Members read builds as they read environments (ADR111 D10).
  it("opens a repository's build log from its row, for members too", async () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "DEVELOPER", canManage: false }),
    );
    const { user } = setup([{ ...API, latestBuild: build("success") }]);
    await user.click(
      screen.getByRole("button", { name: "Builds of acme/api" }),
    );
    const builds = screen.getByTestId("agent-repo-environment-builds-dialog");
    expect(
      within(builds).getByRole("heading", { name: "Builds of acme/api" }),
    ).toBeInTheDocument();
    expect(
      within(builds).getByRole("button", { name: "Build now" }),
    ).toBeDisabled();
    await user.click(
      within(builds).getAllByRole("button", { name: "Close" })[0]!,
    );
    expect(
      screen.queryByTestId("agent-repo-environment-builds-dialog"),
    ).toBeNull();
  });

  it("lists each repository with its setup steps and checks", async () => {
    const { user } = setup([
      API,
      {
        ...WEB,
        setup: [{ name: "deps", run: "pnpm i" }],
        checks: [],
      },
    ]);
    const summaries = screen
      .getAllByTestId("agent-repo-environment-summary")
      .map((line) => line.textContent);
    expect(summaries).toEqual([
      "Setup: deps, build · Checks: lint, test",
      "Setup: deps · No checks",
    ]);
    expect(screen.getByText("acme/api")).toBeInTheDocument();
    // The editor shows each command, in order.
    await user.click(screen.getByRole("button", { name: "Edit acme/api" }));
    expect(field("Setup step 1 name")).toHaveValue("deps");
    expect(field("Setup step 2 command")).toHaveValue("npm run build");
    expect(field("Check 2 command")).toHaveValue("npm test");
  });

  it("adds an environment and sends it whole", async () => {
    const { user, set } = setup([]);
    await openAdd(user);
    await user.type(
      within(dialog()).getByRole("combobox", { name: "Repository" }),
      "Acme/Worker",
    );
    await user.type(field("Setup step 1 name"), "deps");
    await user.type(field("Setup step 1 command"), "npm ci");
    await user.click(
      within(dialog()).getByRole("button", { name: "Add setup step" }),
    );
    await user.type(field("Setup step 2 name"), "build");
    await user.type(field("Setup step 2 command"), "npm run build");
    await user.type(field("Check 1 name"), "test");
    await user.type(field("Check 1 command"), "npm test");
    await user.click(saveButton());
    expect(set).toHaveBeenCalledWith("acme/worker", {
      setup: [
        { name: "deps", run: "npm ci" },
        { name: "build", run: "npm run build" },
      ],
      checks: [{ name: "test", run: "npm test" }],
    });
    expect(toast.success).toHaveBeenCalledWith(
      "Saved the environment for acme/worker",
    );
    expect(
      screen.queryByTestId("agent-repo-environment-dialog"),
    ).not.toBeInTheDocument();
  });

  // A save replaces the stored environment, so every step goes out, the
  // untouched ones included, in the order the admin left them.
  it("saves an edit as the whole reordered environment", async () => {
    const { user, set } = setup();
    await user.click(screen.getByRole("button", { name: "Edit acme/api" }));
    expect(
      within(dialog()).queryByRole("combobox", { name: "Repository" }),
    ).toBeNull();
    await user.click(
      within(dialog()).getByRole("button", { name: "Move setup step 2 up" }),
    );
    await user.click(
      within(dialog()).getByRole("button", { name: "Remove check 1" }),
    );
    await user.clear(field("Check 1 command"));
    await user.type(field("Check 1 command"), "npm test -- --ci");
    await user.click(saveButton());
    expect(set).toHaveBeenCalledWith("acme/api", {
      setup: [
        { name: "build", run: "npm run build" },
        { name: "deps", run: "npm ci" },
      ],
      checks: [{ name: "test", run: "npm test -- --ci" }],
    });
  });

  it.each(["setup step", "check"])(
    "goes on to a moved %s's other arrow at each end of the list (w3-routine/361)",
    async (step) => {
      const { user } = setup();
      await user.click(screen.getByRole("button", { name: "Edit acme/api" }));
      const button = (name: string) =>
        within(dialog()).getByRole("button", { name });

      await press(user, button(`Move ${step} 2 up`));
      await waitFor(() => expect(button(`Move ${step} 1 down`)).toHaveFocus());
      await press(user, button(`Move ${step} 1 down`));
      await waitFor(() => expect(button(`Move ${step} 2 up`)).toHaveFocus());
    },
  );

  // The empty rows a new environment opens with are dropped, not refused.
  it("drops blank rows", async () => {
    const { user, set } = setup([]);
    await openAdd(user);
    await user.type(
      within(dialog()).getByRole("combobox", { name: "Repository" }),
      "acme/web",
    );
    await user.type(field("Check 1 name"), "lint");
    await user.type(field("Check 1 command"), "  npm run lint  ");
    await user.click(saveButton());
    expect(set).toHaveBeenCalledWith("acme/web", {
      setup: [],
      checks: [{ name: "lint", run: "npm run lint" }],
    });
  });

  it("deletes after confirmation", async () => {
    const { user, remove } = setup();
    await user.click(
      screen.getByRole("button", {
        name: "Delete the environment for acme/api",
      }),
    );
    await user.click(
      screen.getByRole("button", { name: "Delete environment" }),
    );
    expect(remove).toHaveBeenCalledWith("acme/api");
    expect(toast.success).toHaveBeenCalledWith(
      "Deleted the environment for acme/api",
    );
  });

  it("refuses malformed and repeated names before saving", async () => {
    const { user, set } = setup([]);
    await openAdd(user);
    await user.type(
      within(dialog()).getByRole("combobox", { name: "Repository" }),
      "acme/web",
    );
    await user.type(field("Setup step 1 name"), "-deps");
    expect(field("Setup step 1 name")).toHaveAttribute("aria-invalid", "true");
    expect(within(dialog()).getByRole("alert")).toHaveTextContent(
      "A name starts with a letter or digit",
    );
    expect(field("Setup step 1 name")).toHaveAccessibleDescription(
      /^A name starts with a letter or digit/,
    );
    await user.clear(field("Setup step 1 name"));
    await user.type(field("Setup step 1 name"), "deps");
    await user.type(field("Setup step 1 command"), "npm ci");
    await user.type(field("Check 1 name"), "test");
    await user.type(field("Check 1 command"), "npm test");
    await user.click(
      within(dialog()).getByRole("button", { name: "Add check" }),
    );
    await user.type(field("Check 2 name"), "test");
    expect(within(dialog()).getByRole("alert")).toHaveTextContent(
      "Another row in this list already uses this name.",
    );
    await user.click(saveButton());
    expect(set).not.toHaveBeenCalled();
  });

  it("refuses a check command over 2 KiB", async () => {
    const { user, set } = setup([]);
    await openAdd(user);
    await user.type(
      within(dialog()).getByRole("combobox", { name: "Repository" }),
      "acme/web",
    );
    await user.type(field("Check 1 name"), "test");
    await user.click(field("Check 1 command"));
    await user.paste("x".repeat(2 * 1024 + 1));
    expect(within(dialog()).getByRole("alert")).toHaveTextContent(
      "A check command can be at most 2 KiB.",
    );
    await user.click(saveButton());
    expect(set).not.toHaveBeenCalled();
  });

  // A blank required field is flagged only once Save is tried.
  it("flags a missing command on save", async () => {
    const { user, set } = setup([]);
    await openAdd(user);
    await user.type(
      within(dialog()).getByRole("combobox", { name: "Repository" }),
      "acme/web",
    );
    await user.type(field("Setup step 1 name"), "deps");
    expect(within(dialog()).queryByText("Enter a command.")).toBeNull();
    await user.click(saveButton());
    expect(within(dialog()).getByText("Enter a command.")).toBeInTheDocument();
    const command = field("Setup step 1 command");
    expect(command).toHaveAttribute("aria-invalid", "true");
    expect(command).toHaveAccessibleDescription("Enter a command.");

    // Both wrong: the row's one line has both reasons, and each field its own
    // (w3-routine/392).
    await user.clear(field("Setup step 1 name"));
    await user.type(field("Setup step 1 name"), "-deps");
    expect(command).toHaveAccessibleDescription("Enter a command.");
    expect(field("Setup step 1 name")).toHaveAccessibleDescription(
      /^A name starts with a letter or digit/,
    );
    expect(within(dialog()).getByRole("alert")).toHaveTextContent(
      /^A name starts with a letter or digit.+ Enter a command\.$/,
    );
    expect(set).not.toHaveBeenCalled();
  });

  it("refuses to save an environment with no steps", async () => {
    const { user, set } = setup([]);
    await openAdd(user);
    await user.type(
      within(dialog()).getByRole("combobox", { name: "Repository" }),
      "acme/web",
    );
    await user.click(saveButton());
    expect(within(dialog()).getByRole("alert")).toHaveTextContent(
      "Add at least one setup step or check.",
    );
    expect(set).not.toHaveBeenCalled();
  });

  // A repository listed only because sessions use it has no environment yet.
  it("adds an environment for a repository listed only because it is in use", async () => {
    const { user, set } = setup([API, WORKER]);
    await openAdd(user);
    await user.type(
      within(dialog()).getByRole("combobox", { name: "Repository" }),
      "acme/worker",
    );
    expect(within(dialog()).queryByRole("alert")).toBeNull();
    await user.type(field("Check 1 name"), "test");
    await user.type(field("Check 1 command"), "go test ./...");
    await user.click(saveButton());
    expect(set).toHaveBeenCalledWith("acme/worker", {
      setup: [],
      checks: [{ name: "test", run: "go test ./..." }],
    });
  });

  it("refuses a repository that is not owner/name or already has one", async () => {
    const { user, set } = setup();
    await openAdd(user);
    const repo = within(dialog()).getByRole("combobox", { name: "Repository" });
    expect(repo).toBeValid();
    // Left empty: marked by Save.
    await user.click(saveButton());
    expect(repo).toBeInvalid();
    expect(repo).toHaveAccessibleDescription(
      "Enter the repository as owner/name.",
    );
    await user.type(repo, "acme");
    expect(within(dialog()).getByRole("alert")).toHaveTextContent(
      "Enter the repository as owner/name.",
    );
    await user.type(repo, "/API");
    expect(within(dialog()).getByRole("alert")).toHaveTextContent(
      "This repository already has an environment.",
    );
    expect(repo).toBeInvalid();
    expect(repo).toHaveAccessibleDescription(
      /^This repository already has an environment\./,
    );
    await user.type(field("Check 1 name"), "test");
    await user.type(field("Check 1 command"), "npm test");
    await user.click(saveButton());
    expect(set).not.toHaveBeenCalled();
    await user.type(repo, "-2");
    expect(repo).toBeValid();
    expect(repo).not.toHaveAccessibleDescription();
  });

  it("stops adding rows at a list's limit", async () => {
    const { user } = setup([
      {
        ...API,
        setup: Array.from({ length: 10 }, (_, i) => ({
          name: `step${i}`,
          run: "true",
        })),
        checks: [],
      },
    ]);
    await user.click(screen.getByRole("button", { name: "Edit acme/api" }));
    expect(
      within(dialog()).getByRole("button", { name: "Add setup step" }),
    ).toBeDisabled();
    expect(
      within(dialog()).getByRole("button", { name: "Add check" }),
    ).toBeEnabled();
  });

  it.each([
    [
      codedGraphQLError("AGENT_REPO_ENVIRONMENT_INVALID", { field: "checks" }),
      "A check was refused.",
    ],
    [
      codedGraphQLError("AGENT_REPO_ENVIRONMENT_INVALID", { field: "setup" }),
      "A setup step was refused.",
    ],
    [
      codedGraphQLError("AGENT_REPO_ENVIRONMENT_LIMIT_EXCEEDED"),
      "reached its limit of 50 repository environments",
    ],
    [
      codedGraphQLError("AGENT_REPO_ENVIRONMENTS_UNAVAILABLE"),
      "aren't available on this deployment",
    ],
  ])("maps a server refusal %#", async (error, copy) => {
    const { user, set } = setup();
    set.mockRejectedValueOnce(error);
    await user.click(screen.getByRole("button", { name: "Edit acme/api" }));
    await user.click(saveButton());
    expect(within(dialog()).getByRole("alert")).toHaveTextContent(copy);
    // The dialog stays open on the admin's edits.
    expect(field("Setup step 1 name")).toHaveValue("deps");
  });

  it("maps a refused delete", async () => {
    const { user, remove } = setup();
    remove.mockRejectedValueOnce(
      codedGraphQLError("AGENT_REPO_ENVIRONMENT_NOT_FOUND"),
    );
    await user.click(
      screen.getByRole("button", {
        name: "Delete the environment for acme/api",
      }),
    );
    await user.click(
      screen.getByRole("button", { name: "Delete environment" }),
    );
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "This repository no longer has an environment",
    );
  });

  it("says when the deployment has no repository environments", () => {
    setup([], {
      error: codedGraphQLError("AGENT_REPO_ENVIRONMENTS_UNAVAILABLE"),
    });
    expect(
      screen.getByText(
        "Repository environments aren't available on this deployment.",
      ),
    ).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Retry" })).toBeInTheDocument();
  });

  it("is read-only for a member without can_manage", async () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "DEVELOPER", canManage: false }),
    );
    const { user } = setup();
    expect(screen.getByText("acme/api")).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Add environment" }),
    ).toBeDisabled();
    expect(
      screen.queryByRole("button", {
        name: "Delete the environment for acme/api",
      }),
    ).toBeNull();
    expect(screen.queryByRole("button", { name: "Edit acme/api" })).toBeNull();
    expect(
      screen.getByText(
        "Only workspace admins can add, change or delete repository environments.",
      ),
    ).toBeInTheDocument();
    // A member can still read every command.
    await user.click(screen.getByRole("button", { name: "View acme/api" }));
    const steps = within(dialog()).getByTestId("repo-environment-setup");
    expect(steps).toHaveTextContent("deps");
    expect(steps).toHaveTextContent("npm run build");
    expect(within(dialog()).queryByRole("textbox")).toBeNull();
    expect(within(dialog()).queryByRole("button", { name: "Save" })).toBeNull();
    expect(
      within(dialog()).getAllByRole("button", { name: "Close" }).length,
    ).toBeGreaterThan(0);
  });
});
