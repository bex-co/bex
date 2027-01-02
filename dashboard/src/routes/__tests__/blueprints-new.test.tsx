import { describe, it, expect, vi, beforeEach } from "vitest";
import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent, { type UserEvent } from "@testing-library/user-event";
import {
  RouterProvider,
  createRouter,
  createRootRoute,
  createRoute,
  createMemoryHistory,
} from "@tanstack/react-router";
import { NewBlueprintPage } from "@/features/blueprints/pages/new-blueprint-page";
import type { RepoView } from "@/features/services/hooks/use-repos";
import type {
  BlueprintPreviewPlan,
  BlueprintPreviewResult,
} from "@/features/blueprints/types";
import i18n from "@/i18n/init";
import { expectEnterCreatesOnce, held } from "@/test/enter-creates-once";
import { serverRendered } from "@/test/hydration";
import { expectPressMarksFields } from "@/test/press-marks-fields";

// --- git connection mock ---
const connectionState: {
  connection: {
    connected: boolean;
    accountLogin: string | null;
    installUrl: string;
  } | null;
  loading: boolean;
} = {
  connection: { connected: true, accountLogin: "acme", installUrl: "" },
  loading: false,
};
vi.mock("@/features/git/hooks/use-git-connection", () => ({
  // ServiceSourcePicker reads the singular view for its disconnected gate.
  useGitConnection: () => connectionState,
  // GitCredentialsMenu (w8/m31) renders in the picker's GitHub tab header.
  useGitConnections: () => ({
    connections: connectionState.connection?.connected
      ? [
          {
            accountLogin: connectionState.connection.accountLogin,
            installationId: 1,
            createdAt: "",
            installUrl: connectionState.connection.installUrl,
          },
        ]
      : [],
    connected: connectionState.connection?.connected ?? false,
    loading: connectionState.loading,
    error: undefined,
    refetch: vi.fn(),
  }),
}));

vi.mock("@/features/git/hooks/use-connect-git", () => ({
  useConnectGitAccount: () => ({ connect: vi.fn(), busy: false }),
}));
vi.mock("@/features/git/hooks/use-disconnect-git", () => ({
  useDisconnectGit: () => ({ disconnect: vi.fn(), busy: false }),
}));

// --- repos mock ---
const reposState: { repos: RepoView[]; loading: boolean; error: undefined } = {
  repos: [],
  loading: false,
  error: undefined,
};
vi.mock("@/features/services/hooks/use-repos", () => ({
  useRepos: () => ({ ...reposState, refetch: vi.fn() }),
}));

// --- branches mock ---
const branchesState: { branches: string[]; loading: boolean } = {
  branches: [],
  loading: false,
};
// Render's read of a deploy link's /tree/<ref> (w2/m863): no start of the
// ref is a branch unless a test answers otherwise.
const refBranch = vi.hoisted(() =>
  vi.fn(async (_repo: string, _ref: string): Promise<string | null> => null),
);
vi.mock("@/features/git/hooks/use-branch-lookup", () => ({
  useBranchLookup: () => ({
    checkBranch: async () => ({ status: "unchecked" }),
    refBranch,
  }),
}));
vi.mock("@/features/services/hooks/use-repo-branches", () => ({
  useRepoBranches: () => branchesState,
}));

// --- preview mock ---
const previewState: {
  preview: BlueprintPreviewResult | null;
  loading: boolean;
  error: Error | undefined;
  refetch: () => Promise<unknown>;
} = {
  preview: null,
  loading: false,
  error: undefined,
  refetch: vi.fn(async () => undefined),
};
// Tests that need the hook's own timing (w4/282) switch the real one on; its
// query is then answered by `previewQuery`.
const realPreview = { on: false };
const previewQuery = vi.fn();
// The hook holds two queries (w8/m153): the first review, and the second one a
// file whose resources already exist gets, which alone names existingResources.
const reviewCalls = (second: boolean) =>
  previewQuery.mock.calls
    .map(([, options]) => options)
    .filter((options) => "existingResources" in options.variables === second);
const firstReviewCalls = () => reviewCalls(false);
const secondReviewCalls = () => reviewCalls(true);
vi.mock(
  "@/features/blueprints/hooks/use-blueprint-preview",
  async (importOriginal) => {
    const actual =
      await importOriginal<
        typeof import("@/features/blueprints/hooks/use-blueprint-preview")
      >();
    return {
      useBlueprintPreview: (
        ...args: Parameters<typeof actual.useBlueprintPreview>
      ) =>
        realPreview.on ? actual.useBlueprintPreview(...args) : previewState,
    };
  },
);
// The name check (w3-routine/398), which the page asks itself.
const nameExists = vi.hoisted(() =>
  vi.fn(async (_options: { variables: { name: string } }) => ({
    data: { blueprintNameExists: false },
  })),
);
/** The check finds these names in the workspace, in any case, as bex-api does. */
const takenNames = (...names: string[]) =>
  nameExists.mockImplementation(async ({ variables }) => ({
    data: {
      blueprintNameExists: names.includes(variables.name.toLowerCase()),
    },
  }));
vi.mock("@apollo/client/react", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@apollo/client/react")>();
  const { BlueprintPreviewDocument } = await import("@/graphql/definitions");
  return {
    ...actual,
    useLazyQuery: () => [nameExists],
    useQuery: (...args: Parameters<typeof actual.useQuery>) =>
      args[0] === BlueprintPreviewDocument
        ? previewQuery(...args)
        : actual.useQuery(...args),
  };
});

// --- create mock ---
const create = vi.fn(async () => ({
  status: "success" as const,
  blueprint: { id: "blp-new1" },
}));
vi.mock("@/features/blueprints/hooks/use-create-blueprint", () => ({
  useCreateBlueprint: () => ({ create, busy: false }),
}));

function repo(overrides: Partial<RepoView> = {}): RepoView {
  return {
    id: 1,
    fullName: "acme/hello-go",
    private: false,
    defaultBranch: "main",
    htmlUrl: "https://github.com/acme/hello-go",
    cloneUrl: "https://github.com/acme/hello-go.git",
    accountLogin: "acme",
    ...overrides,
  };
}

function validPreview(): BlueprintPreviewResult {
  return {
    found: true,
    branch: null,
    commitId: "abc1234",
    reason: null,
    retryable: false,
    error: null,
    existingResources: "adopt",
    resourceSuffix: null,
    autoSync: true,
    matchedResources: [],
    validation: {
      valid: true,
      errors: [],
      errorDetails: [],
      plan: {
        mode: null,
        services: ["api", "worker"],
        databases: ["db"],
        keyValue: [],
        envGroups: [],
        syncFalseVars: null,
        totalActions: 3,
        actions: null,
      },
      estimatedPricing: null,
    },
  };
}

/** What a preview that fetched no file carries for the w8/m153 fields. */
const notReviewed = {
  existingResources: null,
  resourceSuffix: null,
  autoSync: true,
  matchedResources: [],
};

/**
 * The review of a file whose resources already exist in the workspace
 * (w8/m153): planned as a separate set, each name carrying the suffix.
 */
function matchedPreview(): BlueprintPreviewResult {
  const preview = validPreview();
  return {
    ...preview,
    existingResources: "create_new",
    resourceSuffix: "ab12",
    // Manifest kinds, as plan actions name them.
    matchedResources: [
      { kind: "service", name: "api" },
      { kind: "postgres", name: "db" },
      { kind: "key_value", name: "cache" },
      { kind: "env_var_group", name: "shared" },
    ],
    validation: {
      ...preview.validation!,
      plan: {
        ...preview.validation!.plan!,
        services: ["api-ab12", "worker-ab12"],
        databases: ["db-ab12"],
      },
    },
  };
}

/** Holds the new Blueprint's page while it loads. */
let opening: Promise<void> | undefined;

function pageRouter(entry: string) {
  const rootRoute = createRootRoute();
  const newRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/blueprints/new",
    component: NewBlueprintPage,
  });
  const detailRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/blueprints/$blueprintId",
    loader: () => opening,
    component: () => <div>blueprint detail</div>,
  });
  return createRouter({
    routeTree: rootRoute.addChildren([newRoute, detailRoute]),
    history: createMemoryHistory({ initialEntries: [entry] }),
    context: { client: {} as never, session: null },
  });
}

function renderPage(entry = "/blueprints/new") {
  const router = pageRouter(entry);
  render(<RouterProvider router={router} />);
  return router;
}

const nameField = () => screen.getByLabelText("Blueprint Name");

/** Picks the repository, which takes the focus to Name, and types the name. */
async function pickAndName(user: UserEvent) {
  await user.click(await screen.findByText("acme/hello-go"));
  await user.keyboard("hello-go");
}

beforeEach(() => {
  opening = undefined;
  connectionState.connection = {
    connected: true,
    accountLogin: "acme",
    installUrl: "",
  };
  connectionState.loading = false;
  reposState.repos = [];
  reposState.loading = false;
  branchesState.branches = [];
  previewState.preview = null;
  previewState.loading = false;
  previewState.error = undefined;
  create.mockClear();
  nameExists.mockClear();
  takenNames();
  refBranch.mockClear();
  realPreview.on = false;
  previewQuery.mockReset();
  previewQuery.mockReturnValue({
    data: undefined,
    loading: false,
    error: undefined,
    refetch: vi.fn(),
  });
});

describe("NewBlueprintPage", () => {
  it("shows the install-GitHub-App CTA when the workspace is not connected", async () => {
    connectionState.connection = {
      connected: false,
      accountLogin: null,
      installUrl: "",
    };
    renderPage();

    // ADR075: the connect CTA is now a button that fires the stateful connectGit
    // mutation (via useConnectGit) rather than an anchor to a bare install URL —
    // the stateless URL that used to guarantee a missing_state callback failure.
    const cta = await screen.findByRole("button", { name: /connect github/i });
    expect(cta).toBeInTheDocument();
  });

  it("lists connected repos, filters by search, and fills in the branch on select", async () => {
    reposState.repos = [
      repo(),
      repo({ id: 2, fullName: "acme/other", private: true }),
    ];
    const user = userEvent.setup();
    renderPage();

    expect(await screen.findByText("acme/hello-go")).toBeInTheDocument();
    expect(screen.getByText("acme/other")).toBeInTheDocument();
    expect(screen.getByText("Private")).toBeInTheDocument();

    await user.type(
      screen.getByRole("textbox", { name: /search repositories/i }),
      "hello",
    );
    expect(screen.queryByText("acme/other")).not.toBeInTheDocument();

    await user.click(screen.getByText("acme/hello-go"));
    expect(screen.getByRole("combobox", { name: /branch/i })).toHaveValue(
      "main",
    );
  });

  // w3-routine/323: Branch filled only while empty, so the first repository's
  // stayed for the second and the review said its file did not exist.
  it("starts another repository afresh: its default branch, and a Name that is empty and not marked", async () => {
    reposState.repos = [
      repo({ defaultBranch: "master" }),
      repo({
        id: 2,
        fullName: "acme/other",
        htmlUrl: "https://github.com/acme/other",
        cloneUrl: "https://github.com/acme/other.git",
      }),
    ];
    previewState.preview = validPreview();
    const user = userEvent.setup();
    renderPage();
    const branch = () => screen.getByRole("combobox", { name: /branch/i });

    await user.click(await screen.findByText("acme/hello-go"));
    expect(branch()).toHaveValue("master");
    await user.keyboard("api");

    await user.click(screen.getByText("acme/other"));
    expect(branch()).toHaveValue("main");
    expect(nameField()).toHaveValue("");
    expect(nameField()).toHaveFocus();

    // Marked by a press, and by leaving the field, for this repository alone.
    await user.keyboard("{Enter}");
    expect(nameField()).toHaveAccessibleDescription(/Required/);
    await user.click(screen.getByText("acme/hello-go"));
    expect(nameField()).toHaveAttribute("aria-invalid", "false");
    await user.tab();
    expect(nameField()).toHaveAttribute("aria-invalid", "true");
    await user.click(screen.getByText("acme/other"));
    expect(nameField()).toHaveAttribute("aria-invalid", "false");
    expect(screen.queryByText(/^There are some errors above/)).toBeNull();
    expect(create).not.toHaveBeenCalled();

    await user.keyboard("other{Enter}");
    expect(create).toHaveBeenCalledWith(
      "https://github.com/acme/other.git",
      "main",
      "render.yaml",
      "other",
      undefined,
      [],
      undefined,
    );
  });

  // w2/m97 t002: every fetch failure used to render as "Blueprint file not
  // found" with the backend's raw sentence underneath, so a wrong branch, a
  // revoked GitHub app and a rate limit were indistinguishable. The page now
  // picks its own copy from `reason` and never renders `error` verbatim.
  it.each([
    {
      reason: "branch_not_found" as const,
      retryable: false,
      title: "Branch not found",
      bodyMatch: /Branch main does not exist/,
    },
    {
      reason: "repo_not_found_or_no_access" as const,
      retryable: false,
      title: "Repository not found",
      bodyMatch: /GitHub app cannot access it/,
    },
    {
      reason: "access_denied" as const,
      retryable: false,
      title: "Access denied",
      bodyMatch: /not authorized to read this repository/,
    },
    {
      reason: "rate_limited" as const,
      retryable: true,
      title: "GitHub is rate-limiting bex",
      bodyMatch: /Try again in a few minutes/,
    },
    {
      reason: "ambiguous_filename" as const,
      retryable: false,
      title: "Two Blueprint files",
      bodyMatch: /both render\.yaml and bex\.yml/,
    },
    {
      reason: "unavailable" as const,
      retryable: true,
      title: "Could not reach GitHub",
      bodyMatch: /could not read the Blueprint file/,
    },
    {
      reason: "file_not_found" as const,
      retryable: false,
      title: "Blueprint file not found",
      bodyMatch: /does not exist on branch main/,
    },
    {
      reason: "file_too_large" as const,
      retryable: false,
      title: "Blueprint file too large",
      bodyMatch: /1 MiB Blueprint size limit/,
    },
  ])(
    "renders its own title and body for $reason, with Retry only when retryable",
    async ({ reason, retryable, title, bodyMatch }) => {
      reposState.repos = [repo()];
      previewState.preview = {
        found: false,
        commitId: null,
        branch: null,
        reason,
        retryable,
        error: "github: unexpected status 404",
        ...notReviewed,
        validation: null,
      };
      const user = userEvent.setup();
      renderPage();
      await user.click(await screen.findByText("acme/hello-go"));

      expect(await screen.findByText(title)).toBeInTheDocument();
      expect(screen.getByText(bodyMatch)).toBeInTheDocument();
      // The backend sentence is for API clients, never for the page.
      expect(
        screen.queryByText(/github: unexpected status/),
      ).not.toBeInTheDocument();

      const retry = screen.queryByRole("button", { name: /retry/i });
      if (retryable) {
        expect(retry).toBeInTheDocument();
      } else {
        expect(retry).not.toBeInTheDocument();
      }
      expect(
        screen.getByRole("button", { name: /deploy blueprint/i }),
      ).toBeDisabled();
    },
  );

  // w8/346: bex-api reads a Blueprint from gitlab.com and bitbucket.org
  // anonymously and refuses any other host by name (w8/344), but the page
  // answered every one in GitHub's words: a codeberg preview, refused for its
  // host, read "bex's GitHub app cannot access it". The copy now names the
  // repository's host, and the host refusal has its own panel.
  it.each([
    {
      repoUrl: "https://codeberg.org/forgejo/forgejo",
      reason: "repo_not_found_or_no_access" as const,
      retryable: false,
      error:
        "repo must be a public repository on github.com, gitlab.com or bitbucket.org, as on Render",
      title: "Git host not supported",
      body: "bex reads a Blueprint from a public repository on github.com, gitlab.com or bitbucket.org, as Render does. codeberg.org is not one of them.",
    },
    {
      repoUrl: "https://gitlab.com/acme/missing",
      branch: "main",
      reason: "repo_not_found_or_no_access" as const,
      retryable: false,
      error:
        "Repository not found on gitlab.com, or it is not public. bex reads a Blueprint there from a public repository.",
      title: "Repository not found",
      body: "This repository does not exist on gitlab.com, or it is not public. bex reads a Blueprint there from a public repository.",
    },
    {
      repoUrl: "https://bitbucket.org/acme/app",
      reason: "access_denied" as const,
      retryable: false,
      error: "bitbucket.org did not let bex read this repository.",
      title: "Access denied",
      body: "bitbucket.org did not let bex read this repository. bex reads a Blueprint there from a public repository.",
    },
    {
      repoUrl: "https://gitlab.com/acme/app",
      branch: "main",
      reason: "unavailable" as const,
      retryable: true,
      error: "Could not reach gitlab.com to read the Blueprint file.",
      title: "Could not reach gitlab.com",
      body: "bex could not read the Blueprint file from gitlab.com. Try again in a few minutes.",
    },
    {
      repoUrl: "https://bitbucket.org/acme/app",
      reason: "rate_limited" as const,
      retryable: true,
      error: "bitbucket.org is rate-limiting bex right now.",
      title: "bitbucket.org is rate-limiting bex",
      body: "Too many requests to bitbucket.org right now. Try again in a few minutes.",
    },
  ])(
    "names $repoUrl's host for $reason and no GitHub app",
    async ({ repoUrl, branch, reason, retryable, error, title, body }) => {
      previewState.preview = {
        found: false,
        commitId: null,
        branch: null,
        reason,
        retryable,
        error,
        ...notReviewed,
        validation: null,
      };
      const user = userEvent.setup();
      renderPage();
      await user.click(await screen.findByRole("tab", { name: /public git/i }));
      await user.type(screen.getByLabelText("Repository URL"), repoUrl);
      // With no branch typed, the review of the default branch says why it
      // failed instead of asking for a branch.
      if (branch) {
        await user.type(
          screen.getByRole("combobox", { name: /branch/i }),
          branch,
        );
      }

      const panel = (await screen.findByText(title)).closest(
        '[role="alert"]',
      ) as HTMLElement;
      expect(within(panel).getByText(body)).toBeInTheDocument();
      expect(panel).not.toHaveTextContent(/GitHub/);
      expect(
        within(panel).queryByRole("button", { name: /retry/i }) !== null,
      ).toBe(retryable);
      expect(
        screen.getByRole("button", { name: /deploy blueprint/i }),
      ).toBeDisabled();
    },
  );

  // An invalid path is the path field's problem, not a "not found" panel.
  it("reports invalid_path beside the path field and shows no failure panel", async () => {
    reposState.repos = [repo()];
    previewState.preview = {
      found: false,
      commitId: null,
      branch: null,
      reason: "invalid_path",
      retryable: false,
      error: "Blueprint path must be a .yaml or .yml file",
      ...notReviewed,
      validation: null,
    };
    const user = userEvent.setup();
    renderPage();
    await user.click(await screen.findByText("acme/hello-go"));

    const path = await screen.findByLabelText(/path/i);
    await user.clear(path);
    await user.type(path, "notes.txt");

    expect(
      await screen.findByText(/must be a \.yaml or \.yml file/),
    ).toBeInTheDocument();
    expect(path).toHaveAttribute("aria-invalid", "true");
    expect(
      screen.queryByText("Blueprint file not found"),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: /retry/i }),
    ).not.toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: /deploy blueprint/i }),
    ).toBeDisabled();
  });

  // A rolling deploy can serve an older bex-api with no reason field.
  it("falls back to the generic panel when the backend sends no reason", async () => {
    reposState.repos = [repo()];
    previewState.preview = {
      found: false,
      commitId: null,
      branch: null,
      reason: null,
      retryable: false,
      error: "anything",
      ...notReviewed,
      validation: null,
    };
    const user = userEvent.setup();
    renderPage();
    await user.click(await screen.findByText("acme/hello-go"));

    expect(
      await screen.findByText("Blueprint file not found"),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: /deploy blueprint/i }),
    ).toBeDisabled();
  });

  it("shows the parsed resource plan, then creates and navigates on Deploy", async () => {
    reposState.repos = [repo()];
    previewState.preview = validPreview();
    const user = userEvent.setup();
    const router = renderPage();

    await pickAndName(user);

    expect(await screen.findByText(/parsed successfully/i)).toBeInTheDocument();
    expect(screen.getByText("api")).toBeInTheDocument();
    expect(screen.getByText("worker")).toBeInTheDocument();
    expect(screen.getByText("db")).toBeInTheDocument();
    // Nothing in the workspace has these names: no notice (w8/m153)…
    expect(
      screen.queryByText("Matches existing resources"),
    ).not.toBeInTheDocument();

    const deploy = screen.getByRole("button", { name: /deploy blueprint/i });
    expect(deploy).toBeEnabled();
    await user.click(deploy);

    // …and the create names neither existingResources nor a suffix.
    expect(create).toHaveBeenCalledWith(
      "https://github.com/acme/hello-go.git",
      "main",
      "render.yaml",
      "hello-go",
      undefined,
      [],
      undefined,
    );
    expect(await screen.findByText("blueprint detail")).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/blueprints/blp-new1");
  });

  // w1/184: the file is reviewed again on every branch or path edit, and at
  // 390 px the reviewing reason wraps onto a line of its own, so the bar
  // keeps that line once a review passes and Deploy does not move.
  it("keeps the reviewing reason's line in the bar once the review passes", async () => {
    reposState.repos = [repo()];
    previewState.preview = validPreview();
    const user = userEvent.setup();
    renderPage();
    await user.click(await screen.findByText("acme/hello-go"));
    expect(await screen.findByText(/parsed successfully/i)).toBeInTheDocument();

    const deploy = screen.getByRole("button", { name: /deploy blueprint/i });
    expect(deploy).toBeEnabled();
    expect(deploy).not.toHaveAccessibleDescription();
    const reserved = screen.getByText("Reviewing the Blueprint file…");
    expect(reserved).toHaveAttribute("aria-hidden", "true");
    expect(reserved).toHaveClass("invisible");
  });

  // w21/036: a typed Blueprint name is held to the server's label rule.
  // w10/m375: auto-sync runs only on pushes bex receives, so a repo whose
  // pushes can't reach bex is reviewed with the manual-sync note.
  // w10/m375: auto-sync runs only on pushes bex receives, so the review of a
  // repo whose pushes can't reach bex says the Blueprint will not auto-sync.
  it.each([
    [true, /will be synced automatically/],
    [false, /won't sync automatically/],
  ])(
    "with autoSync %s, the review's sync note matches",
    async (autoSync, note) => {
      reposState.repos = [repo()];
      previewState.preview = { ...validPreview(), autoSync };
      const user = userEvent.setup();
      renderPage();
      await user.click(await screen.findByText("acme/hello-go"));
      expect(await screen.findByText(note)).toBeInTheDocument();
    },
  );

  it("blocks Deploy for a 101-character name with an inline message", async () => {
    reposState.repos = [repo()];
    previewState.preview = validPreview();
    const user = userEvent.setup();
    renderPage();

    await user.click(await screen.findByText("acme/hello-go"));
    expect(await screen.findByText(/parsed successfully/i)).toBeInTheDocument();
    const deploy = screen.getByRole("button", { name: /deploy blueprint/i });
    expect(deploy).toBeEnabled();

    await user.click(nameField());
    await user.paste("a".repeat(101));
    expect(screen.getByRole("alert")).toHaveTextContent("up to 100 characters");
    // w3-routine/m836: as on Render, the press is taken, and sends nothing.
    await expectPressMarksFields({
      user,
      button: () => deploy,
      create,
      fields: {
        "Blueprint Name": { says: "up to 100 characters", fill: "web" },
      },
      line: "There are some errors above. Please fix them and try again.",
    });
  });

  // w3-routine/394: as on Render, which proposes no name. It held the
  // repository's before, and a Blueprint could be made under a name the
  // customer never looked at.
  it("opens an empty Name with the focus in it as a repository is picked, and asks for one on Deploy", async () => {
    reposState.repos = [repo()];
    previewState.preview = validPreview();
    const user = userEvent.setup();
    renderPage();

    // Left before there was a source: nothing to mark yet, nor once there is.
    await user.click(await screen.findByLabelText("Blueprint Name"));
    await user.tab();
    expect(nameField()).toHaveAttribute("aria-invalid", "false");

    await user.click(await screen.findByText("acme/hello-go"));
    expect(nameField()).toHaveValue("");
    expect(nameField()).not.toHaveAttribute("placeholder");
    expect(nameField()).toHaveFocus();
    expect(nameField()).toHaveAttribute("aria-invalid", "false");

    // Marked as the field is left, as on Render, with no line before a press.
    await user.tab();
    expect(nameField()).toHaveAccessibleDescription(/Required/);
    expect(screen.queryByText(/^There are some errors above/)).toBeNull();
    await expectPressMarksFields({
      user,
      button: () => screen.getByRole("button", { name: /deploy blueprint/i }),
      create,
      fields: { "Blueprint Name": { says: "Required", fill: "web" } },
      line: "There are some errors above. Please fix them and try again.",
    });
    await user.keyboard("{Enter}");
    expect(create).toHaveBeenCalledExactlyOnceWith(
      "https://github.com/acme/hello-go.git",
      "main",
      "render.yaml",
      "web",
      undefined,
      [],
      undefined,
    );
  });

  it("goes to Name from the keyboard, and keeps a name typed before there was a source", async () => {
    reposState.repos = [repo()];
    const user = userEvent.setup();
    renderPage();
    await user.type(await screen.findByLabelText("Blueprint Name"), "api");
    act(() => screen.getByText("acme/hello-go").closest("button")!.focus());
    await user.keyboard("{Enter}");
    expect(nameField()).toHaveFocus();
    expect(nameField()).toHaveValue("api");
  });

  // w4/m125 + w5/m125: a preview whose only problems are resources another
  // Blueprint manages keeps Deploy reachable (the phrase arrives in the
  // create's refusal), told apart by code; any other problem blocks it.
  it.each([
    {
      name: "a takeover conflict keeps Deploy enabled",
      code: "BLUEPRINT_RESOURCE_CONFLICT",
      enabled: true,
    },
    {
      name: "an ordinary validation error disables Deploy",
      code: "",
      enabled: false,
    },
    {
      name: "a coded problem no takeover resolves disables Deploy",
      code: "BLUEPRINT_DUPLICATE_RESOURCE",
      enabled: false,
    },
  ])("$name", async ({ code, enabled }) => {
    reposState.repos = [repo()];
    const error =
      'service "web" is managed by blueprint blp-db136288mmqc73d4hpug; retry with confirm="takeover blueprint blp-db136288mmqc73d4hpug" to transfer ownership to this blueprint';
    const preview = validPreview();
    preview.validation = {
      ...preview.validation!,
      valid: false,
      errors: [error],
      errorDetails: [{ code, error, line: 0, column: 0, path: "" }],
    };
    previewState.preview = preview;
    const user = userEvent.setup();
    renderPage();

    await user.click(await screen.findByText("acme/hello-go"));

    const deploy = await screen.findByRole("button", {
      name: /deploy blueprint/i,
    });
    if (enabled) expect(deploy).toBeEnabled();
    else expect(deploy).toBeDisabled();
  });

  // w8/m153, Render's creation flow: a file whose resources already exist in
  // the workspace is created as a separate set, with no takeover dialog.
  describe("a Blueprint that matches existing resources (w8/m153)", () => {
    it("says so, lists them, and deploys a separate set under the reviewed suffix", async () => {
      reposState.repos = [repo()];
      previewState.preview = matchedPreview();
      const user = userEvent.setup();
      const router = renderPage();

      await pickAndName(user);

      const notice = await screen.findByRole("status");
      expect(notice).toHaveTextContent("Matches existing resources");
      expect(notice).toHaveTextContent(
        "This Blueprint matches resources that already exist in your workspace. New resources will be created with the suffix “-ab12” added to each name. The existing resources are not changed.",
      );
      // The existing resources, each with its kind.
      const items = within(notice).getAllByRole("listitem");
      expect(items.map((item) => item.textContent)).toEqual([
        "api Service",
        "db Postgres",
        "cache Key Value",
        "shared Environment group",
      ]);
      // The plan under it is the suffixed one.
      expect(screen.getByText("api-ab12")).toBeInTheDocument();
      expect(screen.getByText("db-ab12")).toBeInTheDocument();

      const deploy = screen.getByRole("button", { name: /deploy blueprint/i });
      expect(deploy).toBeEnabled();
      await user.click(deploy);

      expect(create).toHaveBeenCalledWith(
        "https://github.com/acme/hello-go.git",
        "main",
        "render.yaml",
        "hello-go",
        undefined,
        [],
        { existingResources: "create_new", resourceSuffix: "ab12" },
      );
      // Created outright: no confirmation stands between Deploy and the page.
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
      expect(await screen.findByText("blueprint detail")).toBeInTheDocument();
      expect(router.state.location.pathname).toBe("/blueprints/blp-new1");
    });

    // w8-routine/601: the review showed none of them.
    it.each([
      [
        [
          {
            message: `"prefix" does nothing here; the variable gets the service's host`,
            path: "services[1].envVars[0].fromService.prefix",
            line: 13,
            column: 11,
          },
        ],
        [
          `line 13, column 11 · services[1].envVars[0].fromService.prefix"prefix" does nothing here; the variable gets the service's host`,
        ],
      ],
      [[], []],
    ])(
      "lists what the plan warns about, each at its line, and still deploys: %j",
      async (notices, want) => {
        realPreview.on = true;
        reposState.repos = [repo()];
        const preview = validPreview();
        previewQuery.mockImplementation((_document, { skip }) => ({
          data: skip
            ? undefined
            : {
                blueprintPreview: { ...preview, notices },
              },
          loading: false,
          error: undefined,
          refetch: vi.fn(),
        }));
        const user = userEvent.setup();
        renderPage();
        await user.click(await screen.findByText("acme/hello-go"));

        expect(
          await screen.findByText(/Blueprint file parsed successfully/),
        ).toBeInTheDocument();
        const title = screen.queryByText("Blueprint file has warnings");
        expect(title !== null).toBe(want.length > 0);
        expect(
          want.length > 0
            ? within(screen.getByRole("status"))
                .getAllByRole("listitem")
                .map((item) => item.textContent)
            : [],
        ).toEqual(want);
        expect(
          screen.getByRole("button", { name: /deploy blueprint/i }),
        ).toBeEnabled();
      },
    );

    it("keeps the notice above the errors of a suffixed file that does not validate", async () => {
      reposState.repos = [repo()];
      const preview = matchedPreview();
      const error = "services[0].name: api-ab12 is too long";
      preview.validation = {
        ...preview.validation!,
        valid: false,
        errors: [error],
        errorDetails: [{ code: "", error, line: 0, column: 0, path: "" }],
      };
      previewState.preview = preview;
      const user = userEvent.setup();
      renderPage();

      await user.click(await screen.findByText("acme/hello-go"));

      expect(await screen.findByRole("status")).toHaveTextContent("“-ab12”");
      expect(screen.getByText("Blueprint file has errors")).toBeInTheDocument();
      expect(
        screen.getByRole("button", { name: /deploy blueprint/i }),
      ).toBeDisabled();
    });

    it("reads in zh without English sentences", async () => {
      reposState.repos = [repo()];
      previewState.preview = matchedPreview();
      const user = userEvent.setup();
      renderPage();
      await user.click(await screen.findByText("acme/hello-go"));
      const notice = await screen.findByRole("status");

      try {
        await act(() => i18n.changeLanguage("zh"));
        expect(notice).toHaveTextContent("工作区中已有同名资源");
        expect(notice).toHaveTextContent(
          "此蓝图中的部分资源与工作区中已有的资源同名。部署时会新建资源，并在每个名称后加上后缀“-ab12”，已有的资源不会改动。",
        );
        expect(
          within(notice)
            .getAllByRole("listitem")
            .map((item) => item.textContent),
        ).toEqual([
          "api 服务",
          "db Postgres",
          "cache Key Value",
          "shared 环境组",
        ]);
        expect(notice.textContent).not.toMatch(
          /matches|existing|suffix|workspace/i,
        );
      } finally {
        await act(() => i18n.changeLanguage("en"));
      }
    });
  });

  // Render keeps Blueprint names unique among approved Blueprints (w8/250), and
  // says so as the field is left (w3-routine/398).
  describe("a Blueprint name another Blueprint has", () => {
    const deploy = () =>
      screen.getByRole("button", { name: /deploy blueprint/i });
    const line = () => screen.queryByText(/^There are some errors above/);
    /** Name's own help, then why it is wrong. */
    const TAKEN =
      "A unique name for this Blueprint instance. Name already in use";

    beforeEach(() => {
      reposState.repos = [repo()];
      previewState.preview = validPreview();
    });

    it("is marked once the field is left, holds the press, and is checked as it is typed from then on", async () => {
      takenNames("hello-go", "hello-go-2");
      const user = userEvent.setup();
      renderPage();

      await user.click(await screen.findByText("acme/hello-go"));
      await user.keyboard(" Hello-Go ");
      await new Promise((over) => setTimeout(over, 300));
      expect(nameExists).not.toHaveBeenCalled();
      await user.tab();
      await waitFor(() =>
        expect(nameField()).toHaveAttribute("aria-invalid", "true"),
      );
      expect(nameField()).toHaveAccessibleDescription(TAKEN);
      expect(screen.getByRole("alert")).toHaveTextContent(
        "Name already in use",
      );
      expect(nameExists).toHaveBeenCalledExactlyOnceWith({
        variables: {
          name: "Hello-Go",
          ownerId: undefined,
          blueprintId: undefined,
        },
      });

      for (const press of [
        () => user.click(deploy()),
        () => user.keyboard("{Enter}"),
      ]) {
        await press();
        expect(nameField()).toHaveFocus();
        expect(line()).toBeInTheDocument();
      }
      expect(create).not.toHaveBeenCalled();

      await user.clear(nameField());
      await user.keyboard("hello-go-");
      expect(nameField()).toHaveAttribute("aria-invalid", "false");
      expect(screen.queryByRole("alert")).not.toBeInTheDocument();
      await user.keyboard("2");
      await waitFor(() =>
        expect(nameField()).toHaveAccessibleDescription(TAKEN),
      );
      await user.keyboard("3{Enter}");
      await waitFor(() => expect(create).toHaveBeenCalledOnce());
      expect(create.mock.calls[0]).toContain("hello-go-23");
    });

    it("holds a press that is quicker than the check until the answer is there", async () => {
      const answer = held<void>();
      nameExists.mockImplementation(async () => {
        await answer.promise;
        return { data: { blueprintNameExists: true } };
      });
      const user = userEvent.setup();
      renderPage();

      await pickAndName(user);
      await user.keyboard("{Enter}");
      expect(deploy()).toBeDisabled();
      expect(nameField()).toHaveAttribute("aria-invalid", "false");

      await act(async () => answer.release());
      expect(nameField()).toHaveAccessibleDescription(TAKEN);
      expect(nameField()).toHaveFocus();
      expect(line()).toBeInTheDocument();
      expect(deploy()).toBeEnabled();
      expect(nameExists).toHaveBeenCalledOnce();
      expect(create).not.toHaveBeenCalled();
    });

    it("deploys when the check cannot be made, and marks a name taken in between", async () => {
      nameExists.mockRejectedValue(new Error("network down"));
      create.mockResolvedValueOnce({ status: "name_taken" } as never);
      const user = userEvent.setup();
      const router = renderPage();

      await pickAndName(user);
      await user.click(deploy());
      await waitFor(() => expect(create).toHaveBeenCalledOnce());
      await waitFor(() =>
        expect(nameField()).toHaveAccessibleDescription(TAKEN),
      );
      // The field is far above Deploy, so the refusal takes the focus there.
      expect(nameField()).toHaveFocus();
      // The same name is not sent again.
      await user.click(deploy());
      expect(create).toHaveBeenCalledOnce();
      expect(nameField()).toHaveFocus();
      expect(router.state.location.pathname).toBe("/blueprints/new");

      await user.type(nameField(), "-2");
      expect(screen.queryByRole("alert")).not.toBeInTheDocument();
      await user.click(deploy());
      await waitFor(() =>
        expect(router.state.location.pathname).toBe("/blueprints/blp-new1"),
      );
    });

    // The Blueprint a create makes has the name from then on: a failed one
    // leaves it for the next press to continue, and a good one is in the list
    // while its page opens.
    it("is not the one that its own create made", async () => {
      create.mockImplementationOnce(async () => {
        takenNames("hello-go");
        return { status: "error" } as never;
      });
      const page = held<void>();
      opening = page.promise;
      const user = userEvent.setup();
      const router = renderPage();

      await pickAndName(user);
      for (const creates of [1, 2]) {
        await user.click(deploy());
        await waitFor(() => expect(create).toHaveBeenCalledTimes(creates));
        await new Promise((over) => setTimeout(over, 300));
        expect(nameField()).toHaveAttribute("aria-invalid", "false");
      }
      expect(nameExists).toHaveBeenCalledOnce();
      page.release();
      await waitFor(() =>
        expect(router.state.location.pathname).toBe("/blueprints/blp-new1"),
      );
    });
  });

  // w8-routine/m1000: the form would invite a second create.
  it("opens the failed sync of a Blueprint that was partly applied", async () => {
    reposState.repos = [repo()];
    previewState.preview = validPreview();
    create.mockResolvedValueOnce({
      status: "partly_applied",
      blueprintId: "exs-new1",
      syncId: "exe-1",
    } as never);
    const user = userEvent.setup();
    const router = renderPage();

    await pickAndName(user);
    await user.click(screen.getByRole("button", { name: /deploy blueprint/i }));

    await waitFor(() =>
      expect(router.state.location.pathname).toBe(
        "/blueprints/exs-new1/sync/exe-1",
      ),
    );
  });

  it("prompts for sync:false values and sends them as envVarValues", async () => {
    reposState.repos = [repo()];
    const preview = validPreview();
    preview.validation!.plan!.syncFalseVars = ["SMTP_PASSWORD", "API_TOKEN"];
    previewState.preview = preview;
    const user = userEvent.setup();
    renderPage();

    await pickAndName(user);

    expect(await screen.findByText(/secret values/i)).toBeInTheDocument();
    const smtp = screen.getByLabelText("SMTP_PASSWORD");
    expect(smtp).toHaveAttribute("type", "password");
    await user.type(smtp, "s3cret");
    // API_TOKEN left blank: warned, allowed, omitted from the mutation.
    expect(
      screen.getByText(/blank values deploy as unset/i),
    ).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: /deploy blueprint/i }));
    expect(create).toHaveBeenCalledWith(
      "https://github.com/acme/hello-go.git",
      "main",
      "render.yaml",
      "hello-go",
      undefined,
      [{ key: "SMTP_PASSWORD", value: "s3cret" }],
      undefined,
    );
  });

  // w6/195: per-service requiredManualEnvVars nest directly under each
  // service's Create plan row and submit service-qualified envVarValues so
  // shared keys across services keep distinct values.
  it("nests per-service sync:false inputs under each create row and submits distinct values for shared keys", async () => {
    reposState.repos = [repo()];
    const preview = validPreview();
    preview.validation!.plan = {
      mode: "current_state",
      services: [
        "ccg-demo-neo4j",
        "ccg-demo-backend",
        "ccg-demo-seed",
        "ccg-demo-frontend",
      ],
      databases: [],
      keyValue: [],
      envGroups: [],
      syncFalseVars: ["NEO4J_PASSWORD", "ANTHROPIC_API_KEY", "NEO4J_AUTH"],
      requiredManualEnvVars: [
        {
          serviceType: "pserv",
          serviceName: "ccg-demo-neo4j",
          key: "NEO4J_AUTH",
        },
        {
          serviceType: "web",
          serviceName: "ccg-demo-backend",
          key: "NEO4J_PASSWORD",
        },
        {
          serviceType: "web",
          serviceName: "ccg-demo-backend",
          key: "ANTHROPIC_API_KEY",
        },
        {
          serviceType: "worker",
          serviceName: "ccg-demo-seed",
          key: "NEO4J_PASSWORD",
        },
        {
          serviceType: "worker",
          serviceName: "ccg-demo-seed",
          key: "ANTHROPIC_API_KEY",
        },
      ],
      totalActions: 4,
      actions: [
        {
          operation: "create",
          kind: "service",
          name: "ccg-demo-neo4j",
          sourcePath: "services[0]",
          resourceId: null,
          changedFields: [],
          message: null,
        },
        {
          operation: "create",
          kind: "service",
          name: "ccg-demo-backend",
          sourcePath: "services[1]",
          resourceId: null,
          changedFields: [],
          message: null,
        },
        {
          operation: "create",
          kind: "service",
          name: "ccg-demo-seed",
          sourcePath: "services[2]",
          resourceId: null,
          changedFields: [],
          message: null,
        },
        {
          operation: "create",
          kind: "service",
          name: "ccg-demo-frontend",
          sourcePath: "services[3]",
          resourceId: null,
          changedFields: [],
          message: null,
        },
      ],
    };
    previewState.preview = preview;
    const user = userEvent.setup();
    renderPage();

    await pickAndName(user);

    // All 4 services appear as plan rows, with each service's prompts nested
    // inside its own Create row rather than collapsed into a separate flat list.
    const rows = await screen.findAllByRole("listitem");
    const rowFor = (serviceName: string) => {
      const match = rows.find((row) => row.textContent?.includes(serviceName));
      expect(match, `row for ${serviceName}`).toBeDefined();
      return match!;
    };

    const neoRow = rowFor("ccg-demo-neo4j");
    const backendRow = rowFor("ccg-demo-backend");
    const seedRow = rowFor("ccg-demo-seed");
    const frontendRow = rowFor("ccg-demo-frontend");

    expect(within(frontendRow).queryAllByRole("group")).toHaveLength(0);

    const neoAuth = within(neoRow).getByLabelText("NEO4J_AUTH");
    const backendPw = within(backendRow).getByLabelText("NEO4J_PASSWORD");
    const backendKey = within(backendRow).getByLabelText("ANTHROPIC_API_KEY");
    const seedPw = within(seedRow).getByLabelText("NEO4J_PASSWORD");
    const seedKey = within(seedRow).getByLabelText("ANTHROPIC_API_KEY");

    // Distinct inputs with distinct HTML IDs for the shared keys.
    expect(backendPw).not.toBe(seedPw);
    expect(backendPw.id).not.toBe(seedPw.id);
    expect(backendKey).not.toBe(seedKey);
    expect(backendKey.id).not.toBe(seedKey.id);

    await user.type(neoAuth, "neo4j/auth");
    await user.type(backendPw, "backend-pw");
    await user.type(backendKey, "backend-anthropic");
    await user.type(seedPw, "seed-pw");
    // Leave seed's ANTHROPIC_API_KEY blank to verify warning + omission.
    expect(
      screen.getByText(/blank values deploy as unset/i),
    ).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: /deploy blueprint/i }));
    expect(create).toHaveBeenCalledWith(
      "https://github.com/acme/hello-go.git",
      "main",
      "render.yaml",
      "hello-go",
      undefined,
      [
        {
          serviceType: "pserv",
          serviceName: "ccg-demo-neo4j",
          key: "NEO4J_AUTH",
          value: "neo4j/auth",
        },
        {
          serviceType: "web",
          serviceName: "ccg-demo-backend",
          key: "NEO4J_PASSWORD",
          value: "backend-pw",
        },
        {
          serviceType: "web",
          serviceName: "ccg-demo-backend",
          key: "ANTHROPIC_API_KEY",
          value: "backend-anthropic",
        },
        {
          serviceType: "worker",
          serviceName: "ccg-demo-seed",
          key: "NEO4J_PASSWORD",
          value: "seed-pw",
        },
      ],
      undefined,
    );
  });

  it("matches mixed-case displayName create rows to requiredManualEnvVars and falls back when actions are absent", async () => {
    reposState.repos = [repo()];
    const preview = validPreview();
    preview.validation!.plan = {
      mode: "current_state",
      services: ["pgadmin"],
      databases: [],
      keyValue: [],
      envGroups: [],
      syncFalseVars: ["PGADMIN_DEFAULT_PASSWORD"],
      requiredManualEnvVars: [
        {
          serviceType: "web",
          serviceName: "pgAdmin",
          key: "PGADMIN_DEFAULT_PASSWORD",
        },
      ],
      totalActions: 1,
      actions: [
        {
          operation: "create",
          kind: "service",
          name: "pgadmin",
          displayName: "pgAdmin",
          sourcePath: "services[0]",
          resourceId: null,
          changedFields: [],
          message: null,
        },
      ],
    };
    previewState.preview = preview;
    const user = userEvent.setup();
    renderPage();

    await pickAndName(user);

    const rows = await screen.findAllByRole("listitem");
    const pgRow = rows.find((r) => r.textContent?.includes("pgAdmin"));
    expect(pgRow).toBeDefined();
    await user.type(
      within(pgRow!).getByLabelText("PGADMIN_DEFAULT_PASSWORD"),
      "pg-secret",
    );
    expect(
      screen.queryByText(/blank values deploy as unset/i),
    ).not.toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: /deploy blueprint/i }));
    expect(create).toHaveBeenCalledWith(
      "https://github.com/acme/hello-go.git",
      "main",
      "render.yaml",
      "hello-go",
      undefined,
      [
        {
          serviceType: "web",
          serviceName: "pgAdmin",
          key: "PGADMIN_DEFAULT_PASSWORD",
          value: "pg-secret",
        },
      ],
      undefined,
    );
  });

  it("groups requiredManualEnvVars by service when a structural preview omits actions", async () => {
    reposState.repos = [repo()];
    const preview = validPreview();
    preview.validation!.plan = {
      mode: "structural",
      services: ["svc-a", "svc-b"],
      databases: [],
      keyValue: [],
      envGroups: [],
      syncFalseVars: ["TOKEN"],
      requiredManualEnvVars: [
        { serviceType: "web", serviceName: "svc-a", key: "TOKEN" },
        { serviceType: "worker", serviceName: "svc-b", key: "TOKEN" },
      ],
      totalActions: 2,
      actions: null,
    };
    previewState.preview = preview;
    const user = userEvent.setup();
    renderPage();

    await pickAndName(user);

    const groupA = await screen.findByRole("group", {
      name: "svc-a secret values",
    });
    const groupB = screen.getByRole("group", { name: "svc-b secret values" });
    await user.type(within(groupA).getByLabelText("TOKEN"), "val-a");
    await user.type(within(groupB).getByLabelText("TOKEN"), "val-b");

    await user.click(screen.getByRole("button", { name: /deploy blueprint/i }));
    expect(create).toHaveBeenCalledWith(
      "https://github.com/acme/hello-go.git",
      "main",
      "render.yaml",
      "hello-go",
      undefined,
      [
        {
          serviceType: "web",
          serviceName: "svc-a",
          key: "TOKEN",
          value: "val-a",
        },
        {
          serviceType: "worker",
          serviceName: "svc-b",
          key: "TOKEN",
          value: "val-b",
        },
      ],
      undefined,
    );
  });

  describe("sync:false values in the review (w8-routine/607)", () => {
    const planRow = (kind: string) => ({
      operation: "create",
      kind,
      name: "shared",
      sourcePath: `${kind}[0]`,
      resourceId: null,
      changedFields: [],
      message: null,
    });
    const asksFor = (serviceType: string) => ({
      serviceType,
      serviceName: "shared",
      key: "TOKEN",
    });

    async function review(plan: Partial<BlueprintPreviewPlan>) {
      reposState.repos = [repo()];
      const preview = validPreview();
      Object.assign(preview.validation!.plan!, plan);
      previewState.preview = preview;
      const user = userEvent.setup();
      renderPage();
      await pickAndName(user);
      return {
        user,
        blankWarning: () => screen.queryByText(/blank values deploy as unset/i),
        async deploy(values: unknown[]) {
          await user.click(
            screen.getByRole("button", { name: /deploy blueprint/i }),
          );
          expect(create).toHaveBeenCalledWith(
            "https://github.com/acme/hello-go.git",
            "main",
            "render.yaml",
            "hello-go",
            undefined,
            values,
            undefined,
          );
        },
      };
    }

    // A file can give a build source and a service one name.
    it.each([
      {
        plan: "under each one's plan row",
        actions: [planRow("service"), planRow("build_source")],
        inSourceRow: { source: true, service: false },
      },
      {
        plan: "with no plan rows",
        actions: null,
        inSourceRow: { source: undefined, service: undefined },
      },
    ])(
      "asks a build source and a service of one name each for a value, $plan",
      async ({ actions, inSourceRow }) => {
        const { user, blankWarning, deploy } = await review({
          requiredManualEnvVars: [asksFor("buildSource"), asksFor("web")],
          actions,
        });

        const field = (group: string) =>
          within(screen.getByRole("group", { name: group })).getByLabelText(
            "TOKEN",
          );
        const ofSource = field("build source shared secret values");
        const ofService = field("shared secret values");
        const isInSourceRow = (input: HTMLElement) =>
          input.closest("li")?.textContent?.includes("Build source");
        expect({
          source: isInSourceRow(ofSource),
          service: isInSourceRow(ofService),
        }).toEqual(inSourceRow);

        await user.type(ofSource, "for the build");
        expect(ofService).toHaveValue("");
        expect(blankWarning()).toBeInTheDocument();
        await user.type(ofService, "for the service");
        expect(ofSource).toHaveValue("for the build");
        expect(blankWarning()).not.toBeInTheDocument();

        await deploy([
          { ...asksFor("buildSource"), value: "for the build" },
          { ...asksFor("web"), value: "for the service" },
        ]);
      },
    );

    it.each([
      {
        plan: "under its plan row",
        required: [asksFor("web")],
        actions: [planRow("service")],
        sent: asksFor("web"),
      },
      {
        plan: "with no plan row",
        required: [asksFor("web")],
        actions: null,
        sent: asksFor("web"),
      },
      {
        plan: "from an older bex-api",
        required: null,
        actions: null,
        sent: { key: "TOKEN" },
      },
    ])(
      "warns of a blank value only while the field is empty, $plan",
      async ({ required, actions, sent }) => {
        const { user, blankWarning, deploy } = await review({
          syncFalseVars: ["TOKEN"],
          requiredManualEnvVars: required,
          actions,
        });
        const field = await screen.findByLabelText("TOKEN");

        expect(blankWarning()).toBeInTheDocument();
        await user.type(field, "  ");
        expect(blankWarning()).not.toBeInTheDocument();
        await user.clear(field);
        expect(blankWarning()).toBeInTheDocument();
        await user.type(field, "  ");
        await deploy([{ ...sent, value: "  " }]);
      },
    );
  });

  // w6/196: sync:false inputs reveal on focus/hover, mask on blur, toggle
  // via explicit button for touch/keyboard, and offer Generate while empty.
  it("reveals sync:false inputs on focus/hover, toggles via keyboard/click, and supports Generate", async () => {
    reposState.repos = [repo()];
    const preview = validPreview();
    preview.validation!.plan = {
      mode: "current_state",
      services: ["fastapi-backend"],
      databases: [],
      keyValue: [],
      envGroups: [],
      syncFalseVars: ["FRONTEND_HOST", "SECRET_KEY"],
      requiredManualEnvVars: [
        {
          serviceType: "web",
          serviceName: "fastapi-backend",
          key: "FRONTEND_HOST",
        },
        {
          serviceType: "web",
          serviceName: "fastapi-backend",
          key: "SECRET_KEY",
        },
      ],
      totalActions: 1,
      actions: [
        {
          operation: "create",
          kind: "service",
          name: "fastapi-backend",
          sourcePath: "services[0]",
          resourceId: null,
          changedFields: [],
          message: null,
        },
      ],
    };
    previewState.preview = preview;
    const user = userEvent.setup();
    const router = renderPage();

    await pickAndName(user);

    const hostInput = (await screen.findByLabelText(
      "FRONTEND_HOST",
    )) as HTMLInputElement;
    const secretInput = screen.getByLabelText("SECRET_KEY") as HTMLInputElement;

    expect(hostInput).toHaveAttribute("type", "password");
    await user.type(hostInput, "https://app.example.com");
    expect(hostInput).toHaveAttribute("type", "text");
    expect(
      screen.queryByRole("button", {
        name: "Generate value for FRONTEND_HOST",
      }),
    ).not.toBeInTheDocument();

    // Blur masks again, and Tab moves focus straight onto the Show toggle.
    await user.tab();
    expect(hostInput).toHaveAttribute("type", "password");
    const showHost = screen.getByRole("button", { name: "Show FRONTEND_HOST" });
    expect(showHost).toHaveFocus();
    await user.keyboard("{Enter}");
    expect(hostInput).toHaveAttribute("type", "text");
    await user.click(
      screen.getByRole("button", { name: "Hide FRONTEND_HOST" }),
    );
    expect(hostInput).toHaveAttribute("type", "password");

    // Hovering reveals and unhovering masks.
    await user.hover(hostInput);
    expect(hostInput).toHaveAttribute("type", "text");
    await user.unhover(hostInput);
    expect(hostInput).toHaveAttribute("type", "password");

    // Clicking Generate fills a random value and hides Generate.
    await user.click(
      screen.getByRole("button", { name: "Generate value for SECRET_KEY" }),
    );
    const generated = secretInput.value;
    expect(generated.length).toBeGreaterThanOrEqual(32);
    expect(
      screen.queryByRole("button", { name: "Generate value for SECRET_KEY" }),
    ).not.toBeInTheDocument();

    // Values remain in component memory only, never in URL or router state.
    expect(router.state.location.href).not.toContain("app.example.com");
    expect(router.state.location.href).not.toContain(generated);
    expect(JSON.stringify(router.state.location.state)).not.toContain(
      "app.example.com",
    );
    expect(JSON.stringify(router.state.location.state)).not.toContain(
      generated,
    );

    await user.click(screen.getByRole("button", { name: /deploy blueprint/i }));
    expect(create).toHaveBeenCalledWith(
      "https://github.com/acme/hello-go.git",
      "main",
      "render.yaml",
      "hello-go",
      undefined,
      [
        {
          serviceType: "web",
          serviceName: "fastapi-backend",
          key: "FRONTEND_HOST",
          value: "https://app.example.com",
        },
        {
          serviceType: "web",
          serviceName: "fastapi-backend",
          key: "SECRET_KEY",
          value: generated,
        },
      ],
      undefined,
    );
  });

  it("renders the Estimated pricing panel from the preview payload", async () => {
    reposState.repos = [repo()];
    const preview = validPreview();
    // The exact payload shape the live dev-8 API returned for the beancount
    // fixture (standard web + basic-1gb postgres + standard keyvalue).
    preview.validation!.estimatedPricing = {
      totalUsd: "54.60",
      lines: [
        {
          name: "beancount-forum",
          tierLabel: "Standard",
          monthlyUsd: "17.50",
          instanceUsd: "17.50",
          storageUsd: null,
          storageGb: null,
        },
        {
          name: "beancount-forum-db",
          tierLabel: "Basic 1gb",
          monthlyUsd: "15.05",
          instanceUsd: "14.00",
          storageUsd: "1.05",
          storageGb: 5,
        },
        {
          name: "beancount-forum-redis",
          tierLabel: "Standard",
          monthlyUsd: "22.05",
          instanceUsd: "21.00",
          storageUsd: "1.05",
          storageGb: 5,
        },
      ],
      variable: [],
    };
    previewState.preview = preview;
    const user = userEvent.setup();
    renderPage();

    await user.click(await screen.findByText("acme/hello-go"));

    expect(await screen.findByText("Estimated pricing")).toBeInTheDocument();
    expect(screen.getByText("(Standard) $17.50 / month")).toBeInTheDocument();
    expect(screen.getByText("(Basic 1gb) $15.05 / month")).toBeInTheDocument();
    expect(
      screen.getByText("Instance $14.00 + Disk (5 GB) $1.05"),
    ).toBeInTheDocument();
    expect(screen.getByText("$54.60 per month")).toBeInTheDocument();
  });

  it("hides the Estimated pricing panel for an all-free blueprint", async () => {
    reposState.repos = [repo()];
    const preview = validPreview();
    preview.validation!.estimatedPricing = {
      totalUsd: "0.00",
      lines: [],
      variable: [],
    };
    previewState.preview = preview;
    const user = userEvent.setup();
    renderPage();

    await user.click(await screen.findByText("acme/hello-go"));

    expect(await screen.findByText(/parsed successfully/i)).toBeInTheDocument();
    expect(screen.queryByText("Estimated pricing")).not.toBeInTheDocument();
  });

  // Render's New Blueprint opens on Name once Enter or Continue takes the URL.
  it("accepts a public Git URL on the Public Git tab, and goes to Name on Enter", async () => {
    previewState.preview = validPreview();
    const user = userEvent.setup();
    renderPage();

    await user.click(await screen.findByRole("tab", { name: /public git/i }));
    const url = screen.getByLabelText("Repository URL");
    await user.type(url, "https://{Enter}");
    expect(url).toHaveFocus();
    await user.type(url, "github.com/acme/public-app");
    expect(url).toHaveFocus();
    await user.keyboard("{Enter}");
    expect(nameField()).toHaveFocus();
    expect(nameField()).toHaveValue("");
    expect(nameField()).toHaveAttribute("aria-invalid", "false");
    await user.keyboard("public-app");
    await user.type(screen.getByRole("combobox", { name: /branch/i }), "main");

    const deploy = screen.getByRole("button", { name: /deploy blueprint/i });
    expect(deploy).toBeEnabled();
    await user.click(deploy);
    expect(create).toHaveBeenCalledWith(
      "https://github.com/acme/public-app",
      "main",
      "render.yaml",
      "public-app",
      undefined,
      [],
      undefined,
    );
  });

  // w4/532: a Public Git URL with no branch typed left an empty picker and
  // no preview; the review now reads the repository's default branch and the
  // field shows it.
  it("previews and deploys a Public Git URL's default branch", async () => {
    previewState.preview = { ...validPreview(), branch: "master" };
    const user = userEvent.setup();
    renderPage();

    await user.click(await screen.findByRole("tab", { name: /public git/i }));
    await user.type(
      screen.getByLabelText("Repository URL"),
      "https://github.com/acme/public-app{Enter}",
    );
    await user.keyboard("public-app");
    expect(
      await screen.findByRole("combobox", { name: /branch/i }),
    ).toHaveValue("master");
    const deploy = screen.getByRole("button", { name: /deploy blueprint/i });
    expect(deploy).toBeEnabled();
    await user.click(deploy);
    expect(create).toHaveBeenCalledWith(
      "https://github.com/acme/public-app",
      "master",
      "render.yaml",
      "public-app",
      undefined,
      [],
      undefined,
    );
  });

  // w3-routine/323, through the real preview hook: the second URL kept the
  // first one's default, and the review of it found no file there.
  it("reviews a second Public Git URL on its own default branch", async () => {
    realPreview.on = true;
    const defaults: Record<string, string> = {
      "https://github.com/octocat/Hello-World": "master",
      "https://github.com/acme/public-app": "main",
    };
    const idle = { loading: false, error: undefined, refetch: vi.fn() };
    previewQuery.mockImplementation((_document, options) =>
      options.skip
        ? { ...idle, data: undefined }
        : {
            ...idle,
            data: {
              blueprintPreview: {
                ...validPreview(),
                branch:
                  options.variables.branch ?? defaults[options.variables.repo],
              },
            },
          },
    );
    const user = userEvent.setup();
    renderPage();
    await user.click(await screen.findByRole("tab", { name: /public git/i }));
    const url = screen.getByLabelText("Repository URL");
    const branch = () => screen.getByRole("combobox", { name: /branch/i });
    await user.click(url);
    await user.paste("https://github.com/octocat/Hello-World");
    await waitFor(() => expect(branch()).toHaveValue("master"));

    await user.clear(url);
    await user.paste("https://github.com/acme/public-app");
    await waitFor(() => expect(branch()).toHaveValue("main"));
    expect(
      previewQuery.mock.calls.some(
        ([, { variables }]) =>
          variables.repo === "https://github.com/acme/public-app" &&
          variables.branch === "master",
      ),
    ).toBe(false);

    // A branch typed for this repository is not answered back to its default.
    await user.clear(branch());
    await user.type(branch(), "dev");
    await user.type(url, ".git");
    await waitFor(() =>
      expect(firstReviewCalls().at(-1).variables).toMatchObject({
        repo: "https://github.com/acme/public-app.git",
        branch: "dev",
      }),
    );
    expect(branch()).toHaveValue("dev");
  });

  // w4/331 (a773): GitHub → Public Git URL with the URL untouched cleared the
  // entered Branch, turning a reviewed draft back into "select a branch".
  it("restores a Public Git branch when returning to the same URL", async () => {
    previewState.preview = validPreview();
    const user = userEvent.setup();
    renderPage();

    await user.click(await screen.findByRole("tab", { name: /public git/i }));
    await user.type(
      screen.getByLabelText("Repository URL"),
      "https://github.com/acme/public-app{Enter}",
    );
    await user.keyboard("public-app");
    await user.type(screen.getByRole("combobox", { name: /branch/i }), "main");
    await user.click(screen.getByRole("tab", { name: /github/i }));
    await user.click(screen.getByRole("tab", { name: /public git/i }));

    expect(screen.getByLabelText("Repository URL")).toHaveValue(
      "https://github.com/acme/public-app",
    );
    expect(screen.getByRole("combobox", { name: /branch/i })).toHaveValue(
      "main",
    );
    const deploy = screen.getByRole("button", { name: /deploy blueprint/i });
    expect(deploy).toBeEnabled();
    await user.click(deploy);
    expect(create).toHaveBeenCalledWith(
      "https://github.com/acme/public-app",
      "main",
      "render.yaml",
      "public-app",
      undefined,
      [],
      undefined,
    );
  });

  it("does not copy a GitHub repository's branch into the Public Git draft", async () => {
    reposState.repos = [repo()];
    const user = userEvent.setup();
    renderPage();

    // A GitHub selection fills its own default branch…
    await user.click(await screen.findByText("acme/hello-go"));
    expect(screen.getByRole("combobox", { name: /branch/i })).toHaveValue(
      "main",
    );
    // …which Public Git, with no draft of its own, does not inherit.
    await user.click(screen.getByRole("tab", { name: /public git/i }));
    expect(screen.getByRole("combobox", { name: /branch/i })).toHaveValue("");
  });

  it("rejects an invalid public Git URL", async () => {
    const user = userEvent.setup();
    renderPage();

    await user.click(await screen.findByRole("tab", { name: /public git/i }));
    await user.type(screen.getByLabelText("Repository URL"), "not-a-url");

    expect(
      screen.getByText(/enter an https:\/\/ url, or a github ssh url/i),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: /deploy blueprint/i }),
    ).toBeDisabled();
  });
});

// w4/282, through the real preview hook: selecting a repository completes the
// repository and branch in one click, and Deploy must not be offered while the
// first preview is still waiting out its debounce.
describe("NewBlueprintPage first preview (w4/282)", () => {
  it("keeps Deploy disabled from the click that completes the source until a preview settles", async () => {
    realPreview.on = true;
    reposState.repos = [repo()];
    const user = userEvent.setup();
    renderPage();
    const deploy = () =>
      screen.getByRole("button", { name: /deploy blueprint/i });

    await user.click(await screen.findByText("acme/hello-go"));
    expect(screen.getByRole("combobox", { name: /branch/i })).toHaveValue(
      "main",
    );
    // No preview has been requested yet: every query so far was skipped.
    expect(previewQuery.mock.calls.every(([, options]) => options.skip)).toBe(
      true,
    );
    expect(deploy()).toBeDisabled();

    previewQuery.mockReturnValue({
      data: undefined,
      loading: true,
      error: undefined,
      refetch: vi.fn(),
    });
    await waitFor(() =>
      expect(firstReviewCalls().at(-1)).toMatchObject({ skip: false }),
    );
    expect(deploy()).toBeDisabled();
  });
});

// w8/m153, through the real preview hook: the first review reports that the
// file's resources already exist, and the page then asks for, waits for, and
// deploys the second review, the one planned under a name suffix.
describe("NewBlueprintPage second review (w8/m153)", () => {
  const review = (overrides: Record<string, unknown>) => ({
    blueprintPreview: {
      found: true,
      branch: "main",
      commitId: "abc1234",
      error: null,
      reason: null,
      retryable: false,
      existingResources: "adopt",
      resourceSuffix: null,
      matchedResources: [{ kind: "service", name: "api" }],
      validation: {
        valid: true,
        errors: [],
        errorDetails: [],
        plan: {
          mode: null,
          services: ["api"],
          databases: [],
          keyValue: [],
          envGroups: [],
          syncFalseVars: null,
          totalActions: 1,
          actions: null,
        },
        estimatedPricing: null,
      },
      ...overrides,
    },
  });
  const idle = {
    data: undefined as unknown,
    loading: false,
    error: undefined,
    refetch: vi.fn(),
  };

  it("requests it with create_new, waits for it, then shows and deploys it", async () => {
    realPreview.on = true;
    reposState.repos = [repo()];
    let second = { ...idle, loading: true };
    previewQuery.mockImplementation((_document, options) =>
      options.skip
        ? idle
        : options.variables.existingResources === "create_new"
          ? second
          : { ...idle, data: review({}) },
    );
    const user = userEvent.setup();
    renderPage();
    const deploy = () =>
      screen.getByRole("button", { name: /deploy blueprint/i });

    await pickAndName(user);
    await waitFor(() =>
      expect(secondReviewCalls().at(-1)).toMatchObject({
        skip: false,
        variables: {
          repo: "https://github.com/acme/hello-go.git",
          branch: "main",
          existingResources: "create_new",
        },
      }),
    );
    // The first review is on hand, and it is not what the page shows: its
    // plan is the one that would change the existing resources.
    expect(screen.getByText(/fetching render\.yaml/i)).toBeInTheDocument();
    expect(screen.queryByRole("status")).not.toBeInTheDocument();
    expect(screen.queryByText(/parsed successfully/i)).not.toBeInTheDocument();
    expect(deploy()).toBeDisabled();

    const firstReview = review({}).blueprintPreview;
    second = {
      ...idle,
      data: review({
        existingResources: "create_new",
        resourceSuffix: "ab12",
        validation: {
          ...firstReview.validation,
          plan: { ...firstReview.validation.plan, services: ["api-ab12"] },
        },
      }),
    };
    // Any re-render picks the answer up; the name is not a preview input.
    await user.type(screen.getByLabelText("Blueprint Name"), "2");

    expect(await screen.findByRole("status")).toHaveTextContent("“-ab12”");
    expect(screen.getByText("api-ab12")).toBeInTheDocument();
    // The second review lists the same match, and asks for no third review.
    expect(firstReviewCalls().length).toBe(secondReviewCalls().length);
    expect(
      secondReviewCalls().every(
        (options) => options.variables.existingResources === "create_new",
      ),
    ).toBe(true);

    await user.click(deploy());
    expect(create).toHaveBeenCalledWith(
      "https://github.com/acme/hello-go.git",
      "main",
      "render.yaml",
      "hello-go2",
      undefined,
      [],
      { existingResources: "create_new", resourceSuffix: "ab12" },
    );
  });

  // The first review found matches and the second could not be loaded. Deploy
  // stays available, as after any preview transport failure, and must still
  // make a separate set: a plain create would manage the existing resources
  // the page never got to warn about.
  it("still creates a separate set when the second review cannot be loaded", async () => {
    realPreview.on = true;
    reposState.repos = [repo()];
    previewQuery.mockImplementation((_document, options) =>
      options.skip
        ? idle
        : options.variables.existingResources === "create_new"
          ? { ...idle, error: new Error("network down") }
          : { ...idle, data: review({}) },
    );
    const user = userEvent.setup();
    renderPage();

    await pickAndName(user);
    await waitFor(() => expect(secondReviewCalls().length).toBeGreaterThan(0));
    const deploy = screen.getByRole("button", { name: /deploy blueprint/i });
    await waitFor(() => expect(deploy).toBeEnabled());
    // Nothing was reviewed as a copy, so no suffix is shown or sent.
    expect(screen.queryByRole("status")).not.toBeInTheDocument();

    await user.click(deploy);
    expect(create).toHaveBeenCalledWith(
      "https://github.com/acme/hello-go.git",
      "main",
      "render.yaml",
      "hello-go",
      undefined,
      [],
      { existingResources: "create_new", resourceSuffix: null },
    );
  });
});

it("keeps the Blueprint form, path included, inside the hydration fieldset (w4/m219)", async () => {
  renderPage();
  const fieldset = (await screen.findByLabelText(/Blueprint Name/i)).closest(
    "fieldset",
  );
  expect(fieldset).not.toBeNull();
  expect(fieldset).toContainElement(screen.getByLabelText(/Blueprint Path/i));
});

// w8/163: the Deploy-to-bex button's prefill.
describe("deploy link prefill", () => {
  it("opens the public-URL source with the repo and /tree branch", async () => {
    renderPage(
      "/blueprints/new?repo=https://github.com/acme/hello-go&branch=dev&path=infra/render.yaml",
    );
    expect(await screen.findByLabelText("Repository URL")).toHaveValue(
      "https://github.com/acme/hello-go",
    );
    expect(screen.getByRole("combobox", { name: /branch/i })).toHaveValue(
      "dev",
    );
    expect(screen.getByLabelText("Blueprint Path")).toHaveValue(
      "infra/render.yaml",
    );
  });

  // w3-routine/394: as on Render, where such a link is the same page.
  it("opens on an empty Name with the focus in it", async () => {
    previewState.preview = validPreview();
    const user = userEvent.setup();
    renderPage(
      "/blueprints/new?repo=https://github.com/acme/hello-go&branch=main",
    );
    await waitFor(() => expect(nameField()).toHaveFocus());
    expect(nameField()).toHaveValue("");
    await user.click(screen.getByRole("button", { name: /deploy blueprint/i }));
    expect(nameField()).toHaveAccessibleDescription(/Required/);
    expect(nameField()).toHaveFocus();
    expect(create).not.toHaveBeenCalled();
  });

  // A link is followed from another site, so the server draws the page.
  it.each([
    ["?repo=https://github.com/acme/hello-go", true],
    ["", false],
  ])(
    "once hydrated, the page at /blueprints/new%s has the focus in Name: %s",
    async (search, focused) => {
      const router = pageRouter(`/blueprints/new${search}`);
      await router.load();
      const page = serverRendered(<RouterProvider router={router} />);
      const name = () => page.getByLabelText("Blueprint Name");
      expect(name()).toBeDisabled();
      await page.hydrate();
      expect(name()).toBeEnabled();
      expect(document.activeElement === name()).toBe(focused);
    },
  );

  // w4/560: as on Render, a link naming no branch deploys the repository's
  // default, which the review resolves — never a guess. A public repository
  // outside the GitHub App lists no branches at all.
  it.each([
    [[], "master"],
    [["develop", "master"], "develop"],
  ])(
    "deploys the default branch the review resolves when the link names none (branches %j)",
    async (branches, resolved) => {
      branchesState.branches = branches;
      previewState.preview = { ...validPreview(), branch: resolved };
      renderPage("/blueprints/new?repo=https://github.com/acme/hello-go");
      await waitFor(() =>
        expect(screen.getByRole("combobox", { name: /branch/i })).toHaveValue(
          resolved,
        ),
      );
    },
  );

  // The link's resolved default belongs to the link's repository: switching to
  // the GitHub tab and picking another starts from that one's default.
  it("does not carry the link's default branch into the GitHub tab", async () => {
    reposState.repos = [repo()];
    previewState.preview = { ...validPreview(), branch: "master" };
    const user = userEvent.setup();
    renderPage("/blueprints/new?repo=https://github.com/acme/other-app");
    await waitFor(() =>
      expect(screen.getByRole("combobox", { name: /branch/i })).toHaveValue(
        "master",
      ),
    );
    await user.click(screen.getByRole("tab", { name: /github/i }));
    await user.click(await screen.findByText("acme/hello-go"));
    expect(
      await screen.findByRole("combobox", { name: /branch/i }),
    ).toHaveValue("main");
  });

  // w2/m863: as on Render, a /tree/<ref> link deploys the longest start of
  // <ref> that is a branch, and the whole ref when none is.
  it("deploys the longest start of a /tree/ link's ref that is a branch", async () => {
    refBranch.mockResolvedValueOnce("feature/x");
    renderPage(
      "/blueprints/new?repo=https://github.com/acme/hello-go/tree/feature/x/infra",
    );
    await waitFor(() =>
      expect(screen.getByRole("combobox", { name: /branch/i })).toHaveValue(
        "feature/x",
      ),
    );
    expect(refBranch).toHaveBeenCalledWith(
      "https://github.com/acme/hello-go",
      "feature/x/infra",
    );
  });

  // The answer is about the link's repository, whatever the field holds now.
  it("drops the link's branch once the URL names another repository", async () => {
    let answer: (branch: string) => void = () => {};
    refBranch.mockReturnValueOnce(
      new Promise((resolve) => {
        answer = resolve;
      }),
    );
    const user = userEvent.setup();
    renderPage(
      "/blueprints/new?repo=https://github.com/acme/hello-go/tree/feature/x/infra",
    );
    const url = await screen.findByLabelText("Repository URL");
    await user.clear(url);
    await user.paste("https://github.com/acme/other-app");
    const branch = screen.getByRole("combobox", { name: /branch/i });
    expect(branch).toHaveValue("");
    await user.type(branch, "dev");
    await act(async () => answer("feature/x"));
    expect(branch).toHaveValue("dev");
  });

  it("keeps a /tree/ link's whole ref when no start of it is a branch", async () => {
    renderPage(
      "/blueprints/new?repo=https://github.com/acme/hello-go/tree/feature/x",
    );
    await waitFor(() => expect(refBranch).toHaveBeenCalled());
    expect(screen.getByRole("combobox", { name: /branch/i })).toHaveValue(
      "feature/x",
    );
  });

  it("ignores a repo that is not a clone URL", async () => {
    renderPage("/blueprints/new?repo=javascript:alert(1)");
    await screen.findByRole("heading", { level: 1, name: /blueprint/i });
    expect(screen.queryByLabelText("Repository URL")).not.toBeInTheDocument();
  });

  // w6/194: while resolving the default branch of a Deploy-to-bex link or a
  // pasted Public Git URL, show the reviewing state instead of asking for a
  // repository or branch.
  it("shows the reviewing state while resolving the default branch of a deploy link", async () => {
    realPreview.on = true;
    previewQuery.mockReturnValue({
      data: undefined,
      loading: true,
      error: undefined,
      refetch: vi.fn(),
    });
    renderPage(
      "/blueprints/new?repo=https://github.com/render-examples/express-hello-world",
    );

    expect(
      await screen.findByText("Fetching render.yaml from your repository…"),
    ).toBeInTheDocument();
    expect(
      screen.getByText("Reviewing the Blueprint file…"),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: /deploy blueprint/i }),
    ).toBeDisabled();
    expect(
      screen.queryByText(/select a repository and branch/i),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByText("Enter a branch to continue."),
    ).not.toBeInTheDocument();
  });

  it("shows the reviewing state while resolving the default branch of a pasted Public Git URL", async () => {
    realPreview.on = true;
    previewQuery.mockReturnValue({
      data: undefined,
      loading: true,
      error: undefined,
      refetch: vi.fn(),
    });
    const user = userEvent.setup();
    renderPage();

    await user.click(await screen.findByRole("tab", { name: /public git/i }));
    await user.type(
      screen.getByLabelText("Repository URL"),
      "https://github.com/render-examples/express-hello-world",
    );

    expect(
      screen.getByText("Fetching render.yaml from your repository…"),
    ).toBeInTheDocument();
    expect(
      screen.getByText("Reviewing the Blueprint file…"),
    ).toBeInTheDocument();
    expect(
      screen.queryByText(/select a repository and branch/i),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByText("Enter a branch to continue."),
    ).not.toBeInTheDocument();
  });

  it("shows the empty-branch prompt when the user manually clears Branch after resolution", async () => {
    previewState.preview = { ...validPreview(), branch: "main" };
    const user = userEvent.setup();
    renderPage(
      "/blueprints/new?repo=https://github.com/render-examples/express-hello-world",
    );

    const branch = await screen.findByRole("combobox", { name: /branch/i });
    await waitFor(() => expect(branch).toHaveValue("main"));
    expect(
      screen.getByRole("button", { name: /deploy blueprint/i }),
    ).toBeEnabled();

    await user.clear(branch);

    expect(branch).toHaveValue("");
    expect(screen.getByText("Enter a branch to continue.")).toBeInTheDocument();
    expect(
      screen.getByText(/select a repository and branch/i),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: /deploy blueprint/i }),
    ).toBeDisabled();
  });
});

// w3-routine/351: Enter did nothing here, where Render's form submits.
describe("NewBlueprintPage's Enter", () => {
  const deploy = () =>
    screen.getByRole("button", { name: /deploy blueprint/i });

  async function pickedRepository(preview = validPreview()) {
    reposState.repos = [repo()];
    previewState.preview = preview;
    const user = userEvent.setup();
    renderPage();
    await pickAndName(user);
    return user;
  }

  it("deploys one Blueprint from its name", async () => {
    const next = held<void>();
    opening = next.promise;
    const user = await pickedRepository();
    await expectEnterCreatesOnce({
      user,
      field: screen.getByLabelText("Blueprint Name"),
      create,
      created: { status: "success", blueprint: { id: "blp-new1" } },
    });
    next.release();
    expect(await screen.findByText("blueprint detail")).toBeVisible();
  });

  it("deploys nothing while the file is reviewed, nor from the source or a secret value", async () => {
    const preview = validPreview();
    preview.validation!.plan!.syncFalseVars = ["SMTP_PASSWORD"];
    previewState.loading = true;
    const user = await pickedRepository(preview);
    await user.type(screen.getByLabelText("Blueprint Name"), "{Enter}");
    expect(deploy()).toBeDisabled();
    expect(deploy()).toHaveAccessibleDescription(
      "Reviewing the Blueprint file…",
    );

    previewState.loading = false;
    await user.type(screen.getByLabelText("Blueprint Name"), "-2");
    await user.type(
      screen.getByRole("textbox", { name: /search repositories/i }),
      "hello{Enter}",
    );
    await user.type(await screen.findByLabelText("SMTP_PASSWORD"), "x{Enter}");
    expect(deploy()).toBeEnabled();
    expect(create).not.toHaveBeenCalled();
  });

  it("asks for the phrase a protected environment needs, as Deploy does", async () => {
    const user = await pickedRepository();
    create.mockResolvedValueOnce({
      status: "confirmation_required",
      resourceName: "production",
      confirmation: "sudo change environment production",
      takeover: null,
    } as never);
    await user.type(screen.getByLabelText("Blueprint Name"), "{Enter}");
    expect(await screen.findByRole("dialog")).toHaveTextContent(
      "sudo change environment production",
    );
    await user.keyboard("{Enter}");
    expect(create).toHaveBeenCalledTimes(1);
  });
});
