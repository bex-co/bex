import { describe, it, expect, vi, beforeEach } from "vitest";
import {
  act,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { NewSessionComposer } from "@/features/agent-sessions/components/new-session-composer";
import { AgentSessionError } from "@/features/agent-sessions/lib/errors";
import type {
  AgentSandboxTemplateView,
  AgentSessionView,
} from "@/features/agent-sessions/types";
import { agentSessionView } from "@/test/mocks/agent-session";
import { agentEnvironment } from "@/test/mocks/agent-environment";
import { mockCapabilities } from "@/test/mocks/capabilities";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { AgentModelSource } from "@/graphql/definitions";
import type { AgentEnvironmentView } from "@/features/agent-environment/lib/environment";
import type { AgentSecretView } from "@/features/agent-environment/lib/secrets";

const mockNavigate = vi.fn();
vi.mock("@tanstack/react-router", () => ({
  useNavigate: () => mockNavigate,
  Link: ({
    to,
    hash,
    children,
  }: {
    to: string;
    hash?: string;
    children: React.ReactNode;
  }) => <a href={hash ? `${to}#${hash}` : to}>{children}</a>,
}));

// The single connect entry (ADR078 §3b), in a new tab so the typed task
// survives (w1/m526).
const connectGit = vi.fn();
const connectGitOptions = vi.fn();
vi.mock("@/features/git/hooks/use-connect-git", () => ({
  useConnectGitAccount: (options: unknown) => {
    connectGitOptions(options);
    return { connect: connectGit, busy: false };
  },
}));

// The connection set the composer watches (w1/m526): a new installation means
// the account was connected in another tab, a missing one that it was
// disconnected there.
const gitConnectionsState = vi.hoisted(() => ({
  connections: [] as { installationId: number }[],
}));
const refetchGitConnections = vi.hoisted(() => vi.fn());
vi.mock("@/features/git/hooks/use-git-connection", () => ({
  useGitConnections: () => ({
    connections: gitConnectionsState.connections,
    connected: gitConnectionsState.connections.length > 0,
    loading: false,
    error: undefined,
    refetch: refetchGitConnections,
  }),
}));

vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => ({ currentWorkspaceId: "tea-1" }),
}));

const create = vi.fn();
vi.mock("@/features/agent-sessions/hooks/use-agent-session-mutations", () => ({
  useAgentSessionMutations: () => ({ create }),
}));

const defaultRepos = [
  {
    id: 1,
    fullName: "acme/widgets",
    private: false,
    defaultBranch: "main",
    htmlUrl: "https://github.com/acme/widgets",
    cloneUrl: "",
  },
  {
    id: 2,
    fullName: "acme/anvils",
    private: true,
    defaultBranch: "develop",
    htmlUrl: "https://github.com/acme/anvils",
    cloneUrl: "",
  },
];
const reposState: {
  repos: typeof defaultRepos;
  loading: boolean;
  error: undefined;
} = {
  repos: defaultRepos,
  loading: false,
  error: undefined,
};
const refetchRepos = vi.fn();
vi.mock("@/features/services/hooks/use-repos", () => ({
  useRepos: () => ({ ...reposState, refetch: refetchRepos }),
}));

// Uploads resolve only when a test settles them, so the in-flight state is
// observable; tests that never attach are unaffected.
const uploads: { resolve: (v: unknown) => void; file: File }[] = [];
vi.mock("@/features/agent-sessions/lib/attachments", async (orig) => ({
  ...(await orig<typeof import("@/features/agent-sessions/lib/attachments")>()),
  uploadAttachment: (file: File) =>
    new Promise((resolve) => uploads.push({ resolve, file })),
  deleteUnboundAttachment: () => Promise.resolve(),
}));

let priorSessions: AgentSessionView[] = [];
let mentionRows: AgentSessionView[] | undefined;
let mentionsLoading = false;
vi.mock("../../hooks/use-composer-sessions", () => ({
  useMentionSessions: () => ({
    sessions: mentionRows,
    loading: mentionsLoading,
  }),
  useComposerSessions: (hasRepos: boolean) => ({
    sessions: priorSessions,
    showExamples: hasRepos && priorSessions.length === 0,
  }),
}));

const capabilitiesState = {
  capabilities: {
    enabled: true,
    agents: ["claude", "gemini", "codex"] as string[] | undefined,
    modelKeyReadyAgents: ["claude", "gemini", "codex", "muse"],
    models: {} as Record<string, { model: string | null; models: string[] }>,
    sandbox: {
      defaultTemplate: "agent",
      templates: [] as AgentSandboxTemplateView[],
    },
    github: {
      connected: true,
    },
    attachments: { enabled: true, maxBytes: 25 * 1024 * 1024, maxPerTurn: 10 },
  },
  loading: false,
  error: undefined as Error | undefined,
};
const refetchCapabilities = vi.fn();
vi.mock(
  "@/features/agent-sessions/hooks/use-agent-session-capabilities",
  () => ({
    useAgentSessionCapabilities: () => ({
      ...capabilitiesState,
      refetch: refetchCapabilities,
    }),
  }),
);

// The workspace agent environment drives the spend banner (ADR091 D6);
// null (not loaded) shows none.
const spend = vi.hoisted(() => ({
  environment: null as AgentEnvironmentView | null,
}));
vi.mock("@/features/agent-environment/hooks/use-agent-environment", () => ({
  useAgentEnvironment: () => ({
    environment: spend.environment,
    loading: false,
    error: undefined,
    refetch: vi.fn(),
    update: vi.fn(),
    saving: false,
  }),
}));

vi.mock("@/features/agent-environment/hooks/use-agent-skills", () => ({
  useAgentSkills: () => ({
    skills: [
      {
        __typename: "AgentSkill",
        id: "skl-1",
        name: "run-tests",
        description: "Run the integration suite",
        triggers: ["user", "model"],
        enabled: true,
        version: 1,
      },
      {
        __typename: "AgentSkill",
        id: "skl-2",
        name: "release",
        description: "Cut a release",
        triggers: ["user"],
        enabled: true,
        version: 3,
      },
      {
        __typename: "AgentSkill",
        id: "skl-3",
        name: "retired",
        description: "Disabled skill",
        triggers: ["user", "model"],
        enabled: false,
        version: 1,
      },
    ],
    loading: false,
    error: undefined,
    refetch: vi.fn(),
    read: vi.fn(),
    create: vi.fn(),
    update: vi.fn(),
    remove: vi.fn(),
    saving: false,
  }),
}));

// Workspace agent secrets with their scopes (ADR098 D9): the picker offers
// the explicit ones and shows the scoped ones as included.
const workspaceSecrets = vi.hoisted(() => ({
  current: [] as AgentSecretView[],
}));
const EXPLICIT_SECRETS: AgentSecretView[] = [
  { name: "STRIPE_KEY", scope: "explicit", repo: null },
  { name: "SENTRY_DSN", scope: "explicit", repo: null },
];
vi.mock("@/features/agent-environment/hooks/use-agent-secrets", () => ({
  useAgentSecrets: () => ({
    secrets: workspaceSecrets.current,
    loading: false,
    error: undefined,
    refetch: vi.fn(),
    set: vi.fn(),
    remove: vi.fn(),
    saving: false,
  }),
}));

beforeEach(() => {
  spend.environment = null;
  workspaceSecrets.current = EXPLICIT_SECRETS;
  vi.mocked(useCapabilities).mockReturnValue(mockCapabilities());
  uploads.length = 0;
  capabilitiesState.capabilities.attachments.enabled = true;
  priorSessions = [];
  mentionRows = undefined;
  mentionsLoading = false;
  reposState.repos = defaultRepos;
  reposState.loading = false;
  capabilitiesState.capabilities.enabled = true;
  capabilitiesState.capabilities.modelKeyReadyAgents = [
    "claude",
    "gemini",
    "codex",
    "muse",
  ];
  capabilitiesState.capabilities.agents = ["claude", "gemini", "codex"];
  capabilitiesState.capabilities.models = {};
  capabilitiesState.capabilities.sandbox = {
    defaultTemplate: "agent",
    templates: [],
  };
  capabilitiesState.capabilities.github.connected = true;
  capabilitiesState.loading = false;
  capabilitiesState.error = undefined;
  mockNavigate.mockReset();
  connectGit.mockReset();
  connectGitOptions.mockReset();
  refetchRepos.mockReset();
  refetchCapabilities.mockReset();
  refetchGitConnections.mockReset();
  // GitHub is connected by default, as the readiness above says.
  gitConnectionsState.connections = [{ installationId: 1 }];
  create.mockReset();
  create.mockResolvedValue({
    session: { id: "as-new" },
    ticket: "tkt",
    url: null,
    expiresAt: null,
  });
});

/**
 * The prompt box. The Tiptap editor mounts after its chunk's dynamic import
 * resolves (lazy-mention-editor), so the first access of a test must await it.
 * The full-suite worker can take longer than Testing Library's 1s default to
 * transform that deliberately split chunk.
 */
function findTask() {
  return screen.findByLabelText("Task", undefined, { timeout: 5_000 });
}

/** Type a valid task into the prompt box. */
async function typeTask(user: ReturnType<typeof userEvent.setup>) {
  await user.type(await findTask(), "  refactor the mapper  ");
}

const ATTACHMENT_CONTROL_NAME =
  /^(Add repository(?: or session)?|Mention a repository or session|Repository .+)$/;

function attachmentControl() {
  return screen.getByRole("button", { name: ATTACHMENT_CONTROL_NAME });
}

/**
 * Insert a repo mention through the @ toolbar. The picker is universal now, so
 * the repo is offered directly at the top level — one step, no category hop.
 */
async function pickRepo(
  user: ReturnType<typeof userEvent.setup>,
  match: RegExp = /widgets/,
) {
  await user.click(attachmentControl());
  await user.click(await screen.findByRole("option", { name: match }));
}

describe("NewSessionComposer", () => {
  it("submits createAgentSession with the mentioned repo, derived branch, and trimmed task, then navigates", async () => {
    const user = userEvent.setup();
    render(<NewSessionComposer />);
    await typeTask(user);
    await pickRepo(user);

    await user.click(screen.getByRole("button", { name: "Start session" }));

    await waitFor(() => expect(create).toHaveBeenCalledTimes(1));
    expect(create).toHaveBeenCalledWith(
      expect.objectContaining({
        ownerId: "tea-1",
        repo: "acme/widgets",
        branch: "bex-agent/refactor-the-mapper",
        agent: "claude",
        task: "refactor the mapper",
      }),
    );
    // The sandbox network comes from the workspace's agent environment
    // (w10/m17), and so does the model unless the person picks one (w10/m516).
    const input = create.mock.calls[0][0];
    // w21/002: every submit carries a retry-safe idempotency key.
    expect(input.idempotencyKey).toEqual(expect.any(String));
    expect(input.idempotencyKey).not.toBe("");
    expect(input).not.toHaveProperty("model");
    expect(input).not.toHaveProperty("egressAllowlist");
    await waitFor(() =>
      expect(mockNavigate).toHaveBeenCalledWith({
        to: "/agents/$agentSessionId",
        params: { agentSessionId: "as-new" },
      }),
    );
  });

  // w3-routine/372: nothing bound Shift+Enter, and a second copy of
  // prosemirror-model made the split throw once something did.
  it("starts a new line on Shift+Enter, and submits it on Enter", async () => {
    const user = userEvent.setup();
    render(<NewSessionComposer />);
    await user.type(await findTask(), "Fix the page in ");
    await pickRepo(user);

    await user.keyboard("{Shift>}{Enter}{/Shift}");
    await user.keyboard("Add a test.");
    expect(create).not.toHaveBeenCalled();

    await user.keyboard("{Enter}");
    await waitFor(() => expect(create).toHaveBeenCalledTimes(1));
    expect(create).toHaveBeenCalledWith(
      expect.objectContaining({
        repo: "acme/widgets",
        task: "Fix the page in\nAdd a test.",
      }),
    );
  });

  it("starts the new line where the caret is in a line", async () => {
    const user = userEvent.setup();
    render(<NewSessionComposer />);
    const task = await findTask();
    await user.type(task, "Fix the page.Add a test.");
    getSelection()!.collapse(
      within(task).getByText(/Fix/).firstChild,
      "Fix the page.".length,
    );
    fireEvent(document, new Event("selectionchange"));

    await user.keyboard("{Shift>}{Enter}{/Shift}");
    await user.keyboard("{Enter}");
    await waitFor(() => expect(create).toHaveBeenCalledTimes(1));
    expect(create.mock.calls[0][0].task).toBe("Fix the page.\nAdd a test.");
  });

  it("starts a new line on Shift+Enter in place of everything selected", async () => {
    const user = userEvent.setup();
    render(<NewSessionComposer />);
    const task = await findTask();
    await user.type(task, "Fix the page.");
    fireEvent.keyDown(task, { key: "a", ctrlKey: true });

    await user.keyboard("{Shift>}{Enter}{/Shift}");
    expect(task.querySelectorAll("p")).toHaveLength(2);
    expect(task).toHaveTextContent("");
  });

  it("starts a new line on Shift+Enter with the picker open, and closes it", async () => {
    const user = userEvent.setup();
    render(<NewSessionComposer />);
    await user.type(await findTask(), "Ask @wid");
    await screen.findByRole("option", { name: /widgets/ });

    await user.keyboard("{Shift>}{Enter}{/Shift}");
    await waitFor(() =>
      expect(screen.queryByRole("option")).not.toBeInTheDocument(),
    );

    await user.keyboard("today");
    await user.keyboard("{Enter}");
    await waitFor(() => expect(create).toHaveBeenCalledTimes(1));
    expect(create).toHaveBeenCalledWith(
      expect.objectContaining({ repo: "", task: "Ask @wid\ntoday" }),
    );
  });

  it.each([
    ["plain text", ""],
    ["a web page", "<pre>beta\n\ngamma</pre>"],
  ])("keeps every line of a paste from %s", async (_source, html) => {
    const user = userEvent.setup();
    render(<NewSessionComposer />);
    const task = await findTask();
    await user.type(task, "alpha ");
    const data: Record<string, string> = {
      "text/plain": "beta\r\n\r\ngamma",
      "text/html": html,
    };
    fireEvent.paste(task, {
      clipboardData: {
        files: [],
        types: Object.keys(data),
        getData: (type: string) => data[type] ?? "",
      },
    });

    await user.keyboard("{Enter}");
    await waitFor(() => expect(create).toHaveBeenCalledTimes(1));
    expect(create.mock.calls[0][0].task).toBe("alpha beta\n\ngamma");
  });

  it("copies the task with the line breaks it has", async () => {
    const user = userEvent.setup();
    render(<NewSessionComposer />);
    const task = await findTask();
    await user.type(task, "one");
    await user.keyboard("{Shift>}{Enter}{/Shift}");
    await user.keyboard("two");
    fireEvent.keyDown(task, { key: "a", ctrlKey: true });
    const setData = vi.fn();
    fireEvent.copy(task, { clipboardData: { clearData: vi.fn(), setData } });

    expect(setData).toHaveBeenCalledWith("text/plain", "one\ntwo");
  });

  // w4/524: an invalid ceiling disabled Send with an unannounced, unlinked
  // message; the message line is a live region and describes both controls.
  it("describes and announces an invalid spend limit", async () => {
    const user = userEvent.setup();
    render(<NewSessionComposer />);
    await user.type(await screen.findByLabelText("Task"), "do a thing");
    const limit = screen.getByLabelText("Spend limit (USD)");
    const send = screen.getByRole("button", { name: "Start session" });
    const invalid =
      "Enter an amount more than $0 and at most $100,000, or leave it blank.";

    await user.type(limit, "-5");
    expect(limit).toHaveAccessibleDescription(invalid);
    expect(send).toBeDisabled();
    expect(send).toHaveAccessibleDescription(invalid);
    expect(screen.getByRole("status")).toHaveTextContent(invalid);

    await user.clear(limit);
    await user.type(limit, "5");
    expect(limit).not.toHaveAccessibleDescription(invalid);
    expect(send).toBeEnabled();
    expect(send).not.toHaveAccessibleDescription();
  });

  it("keeps Send disabled until the task text is non-empty", async () => {
    const user = userEvent.setup();
    render(<NewSessionComposer />);

    const send = screen.getByRole("button", { name: "Start session" });
    expect(send).toBeDisabled();

    await user.type(await screen.findByLabelText("Task"), "do a thing");
    expect(send).toBeEnabled();
  });

  it.each([false, true])(
    "starts chat-only without a repo mention (repos loading %s)",
    async (loading) => {
      reposState.loading = loading;
      const user = userEvent.setup();
      render(<NewSessionComposer />);
      await typeTask(user);

      await user.click(screen.getByRole("button", { name: "Start session" }));

      // Repo-less sessions are allowed (chat-only): create fires with an empty
      // repo and no derived branch — the agent just runs the prompt and delivers
      // no PR — then navigates like any other session.
      await waitFor(() => expect(create).toHaveBeenCalledTimes(1));
      expect(create).toHaveBeenCalledWith(
        expect.objectContaining({ repo: "", branch: "" }),
      );
    },
  );

  it("opens the toolbar mention after text without requiring manual whitespace", async () => {
    const user = userEvent.setup();
    render(<NewSessionComposer />);
    await user.type(await screen.findByLabelText("Task"), "fix this");

    await user.click(attachmentControl());

    expect(
      await screen.findByRole("option", { name: /Repositories/ }),
    ).toBeInTheDocument();
    expect(screen.getByLabelText("Task")).toHaveTextContent("fix this @");
  });

  it("opens categories on a typed @, filters, and inserts an atomic inline mention", async () => {
    const user = userEvent.setup();
    render(<NewSessionComposer />);
    const task = await screen.findByLabelText("Task");

    // A typed `@` at a word boundary opens the category level.
    await user.type(task, "fix the bug @");
    expect(
      await screen.findByRole("option", { name: /Repositories/ }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("option", { name: /Sessions/ }),
    ).toBeInTheDocument();

    // Enter selects the highlighted category and swaps `@` for the token.
    await user.keyboard("{Enter}");
    expect(task).toHaveTextContent("fix the bug @repos:");

    // Typing after the token fuzzy-filters the repo list.
    await user.keyboard("anvils");
    expect(
      await screen.findByRole("option", { name: /anvils/ }),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("option", { name: /widgets/ }),
    ).not.toBeInTheDocument();

    // The highlighted repo shows the readiness preview footer.
    expect(screen.getByText("acme/anvils")).toBeInTheDocument();
    expect(screen.getByText("Connected via GitHub App")).toBeInTheDocument();
    expect(screen.getByText("Default branch: develop")).toBeInTheDocument();

    // Enter replaces the typed token with a mention node at the same caret.
    await user.keyboard("{Enter}");
    expect(task).toHaveTextContent("fix the bug @acme/anvils");
    expect(
      task.querySelector('[data-type="mention"][data-id="repo:acme/anvils"]'),
    ).toBeInTheDocument();

    // The inline mention's repo is what the create receives.
    await user.click(screen.getByRole("button", { name: "Start session" }));
    await waitFor(() => expect(create).toHaveBeenCalledTimes(1));
    expect(create.mock.calls[0][0].repo).toBe("acme/anvils");
  });

  it("surfaces a repo directly on a typed @query and inserts it in one step", async () => {
    const user = userEvent.setup();
    render(<NewSessionComposer />);
    const task = await screen.findByLabelText("Task");

    // A typed name after @ filters straight to the repo — no @repos: hop.
    await user.type(task, "fix the bug @anv");
    expect(
      await screen.findByRole("option", { name: /anvils/ }),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("option", { name: /widgets/ }),
    ).not.toBeInTheDocument();
    // The category rows dropped out ("anv" matches neither); the "Repositories"
    // section header (decoration, not an option) groups the match.
    expect(
      screen.queryByRole("option", { name: /^Repositories/ }),
    ).not.toBeInTheDocument();
    expect(screen.getByText("Repositories")).toBeInTheDocument();

    // Enter inserts the atomic mention directly from the universal level.
    await user.keyboard("{Enter}");
    expect(task).toHaveTextContent("fix the bug @acme/anvils");
    expect(
      task.querySelector('[data-type="mention"][data-id="repo:acme/anvils"]'),
    ).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Start session" }));
    await waitFor(() => expect(create).toHaveBeenCalledTimes(1));
    expect(create.mock.calls[0][0].repo).toBe("acme/anvils");
  });

  it("keeps the repo picker ready during the workspace lookup and uses all rows for empty copy", async () => {
    mentionsLoading = true;
    const user = userEvent.setup();
    render(<NewSessionComposer />);
    const task = await screen.findByLabelText("Task");
    await user.type(task, "scope this @");
    expect(
      await screen.findByRole("option", { name: /widgets/ }),
    ).toBeInTheDocument();
    mentionsLoading = false;
    mentionRows = [agentSession("as-other", "Workspace task")];
    await user.type(task, "sessions:missing", { skipClick: true });
    expect(await screen.findByText("No matches")).toBeInTheDocument();
  });

  it("previews categories and entities under headers on a bare @", async () => {
    priorSessions = [agentSession("as-prior", "Investigate flaky tests")];
    const user = userEvent.setup();
    render(<NewSessionComposer />);

    await user.type(await screen.findByLabelText("Task"), "scope this @");

    // The category drill-down rows survive for the @repos: shortcut…
    expect(
      await screen.findByRole("option", { name: /^Repositories/ }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("option", { name: /^Sessions/ }),
    ).toBeInTheDocument();
    // …and the entities are previewed directly beneath them.
    expect(screen.getByRole("option", { name: /widgets/ })).toBeInTheDocument();
    expect(
      screen.getByRole("option", { name: /Investigate flaky tests/ }),
    ).toBeInTheDocument();
  });

  it("surfaces a prior session directly at the universal level", async () => {
    priorSessions = [agentSession("as-prior", "Investigate flaky tests")];
    const user = userEvent.setup();
    render(<NewSessionComposer />);
    const task = await screen.findByLabelText("Task");

    // One step: type a title fragment, pick the session — no @sessions: hop.
    await user.type(task, "look into @flaky");
    await user.click(
      await screen.findByRole("option", { name: /Investigate flaky tests/ }),
    );
    expect(
      task.querySelector('[data-id="session:as-prior"]'),
    ).toBeInTheDocument();

    await pickRepo(user);
    await user.click(screen.getByRole("button", { name: "Start session" }));
    await waitFor(() => expect(create).toHaveBeenCalledTimes(1));
    expect(create.mock.calls[0][0].task).toContain(
      "Context: agent session as-prior",
    );
  });

  it("does not re-offer an already-mentioned session at the universal level", async () => {
    priorSessions = [agentSession("as-prior", "Investigate flaky tests")];
    const user = userEvent.setup();
    render(<NewSessionComposer />);
    const task = await screen.findByLabelText("Task");

    await user.type(task, "note @flaky");
    await user.click(
      await screen.findByRole("option", { name: /Investigate flaky tests/ }),
    );

    // Reopen the picker — the selected session must not appear again.
    await user.type(task, " @flaky");
    await waitFor(() =>
      expect(
        screen.queryByRole("option", { name: /Investigate flaky tests/ }),
      ).not.toBeInTheDocument(),
    );
  });

  it("replaces the prior inline repo because a session has one checkout", async () => {
    const user = userEvent.setup();
    render(<NewSessionComposer />);
    await typeTask(user);
    await pickRepo(user);

    const task = await screen.findByLabelText("Task");
    await pickRepo(user, /anvils/);

    expect(
      task.querySelector('[data-id="repo:acme/widgets"]'),
    ).not.toBeInTheDocument();
    expect(
      task.querySelector('[data-id="repo:acme/anvils"]'),
    ).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Start session" }));
    await waitFor(() => expect(create).toHaveBeenCalledTimes(1));
    expect(create).toHaveBeenCalledWith(
      expect.objectContaining({ repo: "acme/anvils" }),
    );
  });

  it("keeps session context inline and serializes its id into the prompt", async () => {
    priorSessions = [agentSession("as-prior", "Investigate flaky tests")];
    const user = userEvent.setup();
    render(<NewSessionComposer />);
    await typeTask(user);
    await pickRepo(user);

    await user.click(attachmentControl());
    await user.click(await screen.findByRole("option", { name: /Sessions/ }));
    await user.click(
      await screen.findByRole("option", { name: /Investigate flaky tests/ }),
    );

    expect(
      screen
        .getByLabelText("Task")
        .querySelector('[data-id="session:as-prior"]'),
    ).toHaveTextContent("@Investigate flaky tests");

    await user.click(screen.getByRole("button", { name: "Start session" }));
    await waitFor(() => expect(create).toHaveBeenCalledTimes(1));
    expect(create).toHaveBeenCalledWith(
      expect.objectContaining({
        task: "refactor the mapper\n\nContext: agent session as-prior",
      }),
    );
  });

  it("renders only the task box, the attachment control and the agent select", async () => {
    const { container } = render(<NewSessionComposer />);
    await screen.findByLabelText("Task");

    // No Advanced panel: no branch, model or hostname fields anywhere.
    expect(
      screen.queryByRole("button", { name: "Advanced" }),
    ).not.toBeInTheDocument();
    expect(screen.queryByRole("textbox", { name: /branch/i })).toBeNull();
    expect(screen.queryByRole("textbox", { name: /model/i })).toBeNull();
    expect(screen.queryByRole("textbox", { name: /egress|host/i })).toBeNull();
    // The task box is the rich editor; the only plain input is the optional
    // spend limit (w21/005) and no textarea remains (the hidden file input
    // behind the paperclip is not a text field).
    expect(container.querySelectorAll("textarea")).toHaveLength(0);
    expect(
      Array.from(container.querySelectorAll('input:not([type="file"])')).map(
        (el) => el.getAttribute("aria-label"),
      ),
    ).toEqual(["Spend limit (USD)"]);
    expect(screen.getByLabelText("Agent")).toBeInTheDocument();
    expect(attachmentControl()).toBeInTheDocument();
  });

  it("derives a valid bex-agent/* branch even when the task has no ASCII slug", async () => {
    const user = userEvent.setup();
    render(<NewSessionComposer />);
    await user.type(
      await screen.findByLabelText("Task", undefined, { timeout: 5_000 }),
      "修复测试",
    );
    await pickRepo(user);

    await user.click(screen.getByRole("button", { name: "Start session" }));

    await waitFor(() => expect(create).toHaveBeenCalledTimes(1));
    expect(create.mock.calls[0][0].branch).toMatch(
      /^bex-agent\/session-[0-9a-z]+$/,
    );
  });

  it("sends maxSpendUSD only when a spend limit was typed (w21/005)", async () => {
    const user = userEvent.setup();
    const { unmount } = render(<NewSessionComposer />);
    await typeTask(user);
    await user.click(screen.getByRole("button", { name: "Start session" }));
    await waitFor(() => expect(create).toHaveBeenCalledTimes(1));
    expect(create.mock.calls[0][0].maxSpendUSD).toBeNull();
    unmount();

    create.mockClear();
    render(<NewSessionComposer />);
    await typeTask(user);
    await user.type(screen.getByLabelText("Spend limit (USD)"), "2.5");
    await user.click(screen.getByRole("button", { name: "Start session" }));
    await waitFor(() => expect(create).toHaveBeenCalledTimes(1));
    expect(create.mock.calls[0][0].maxSpendUSD).toBe(2.5);
  });

  // w3-routine/392: one line says one reason at a time, and each field its own.
  it("says in a secret's name and value, and in a skill's arguments, what is wrong", async () => {
    const user = userEvent.setup();
    render(<NewSessionComposer />);
    await typeTask(user);
    await user.click(screen.getByRole("button", { name: "Secrets" }));
    const name = await screen.findByLabelText("Secret name");
    const value = screen.getByLabelText("Secret value");
    fireEvent.change(value, { target: { value: "x".repeat(33 * 1024) } });
    expect(value).toBeInvalid();
    expect(value).toHaveAccessibleDescription("A value can be at most 32 KiB.");
    await user.type(name, "has-dash");
    expect(screen.getByRole("alert")).toHaveTextContent(
      "Use letters, digits and _",
    );
    expect(name).toBeInvalid();
    expect(name).toHaveAccessibleDescription(/^Use letters, digits and _/);
    expect(value).toHaveAccessibleDescription("A value can be at most 32 KiB.");
    await user.keyboard("{Escape}");

    await user.click(screen.getByRole("button", { name: "Skills" }));
    await user.click(await screen.findByLabelText(/^release/));
    const args = screen.getByLabelText("Arguments for release");
    expect(args).not.toHaveAccessibleDescription();
    fireEvent.change(args, { target: { value: "x".repeat(64 * 1024) } });
    expect(args).toBeInvalid();
    expect(args).toHaveAccessibleDescription(
      screen.getByRole("alert").textContent!,
    );
  });

  it("sends picked workspace secrets and inline secrets, then forgets them (ADR098)", async () => {
    const user = userEvent.setup();
    render(<NewSessionComposer />);
    await typeTask(user);
    await user.click(screen.getByRole("button", { name: "Secrets" }));
    await user.click(await screen.findByLabelText("STRIPE_KEY"));
    await user.type(screen.getByLabelText("Secret name"), "TEST_TOKEN");
    const value = screen.getByLabelText("Secret value");
    expect(value).toHaveAttribute("type", "password");
    expect(value).not.toHaveAccessibleDescription();
    await user.type(value, "tok-123{enter}");
    expect(
      screen.getByTestId("agent-composer-inline-secrets"),
    ).toHaveTextContent("TEST_TOKEN");
    expect(screen.queryByDisplayValue("tok-123")).toBeNull();
    await user.keyboard("{Escape}");
    expect(
      screen.getByRole("button", { name: "Secrets (2 attached)" }),
    ).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Start session" }));
    await waitFor(() => expect(create).toHaveBeenCalledTimes(1));
    expect(create.mock.calls[0][0].secretNames).toEqual(["STRIPE_KEY"]);
    expect(create.mock.calls[0][0].secrets).toEqual([
      { name: "TEST_TOKEN", value: "tok-123" },
    ]);
  });

  // ADR098 D9: the server applies scoped secrets itself, so the picker shows
  // them as included, can't untick them, and never sends them by name.
  it("includes workspace- and repo-scoped secrets without sending them (ADR098 D9)", async () => {
    workspaceSecrets.current = [
      { name: "ORG_TOKEN", scope: "workspace", repo: null },
      { name: "WIDGETS_KEY", scope: "repo", repo: "acme/widgets" },
      { name: "ANVILS_KEY", scope: "repo", repo: "acme/anvils" },
      ...EXPLICIT_SECRETS,
    ];
    const user = userEvent.setup();
    render(<NewSessionComposer />);
    await typeTask(user);
    await pickRepo(user, /widgets/);
    await user.click(screen.getByRole("button", { name: "Secrets" }));

    const org = await screen.findByRole("checkbox", { name: "ORG_TOKEN" });
    expect(org).toBeChecked();
    expect(org).toBeDisabled();
    // The chosen repository is acme/widgets: its secret is included, the
    // other repository's is not and can't be picked.
    const widgets = screen.getByRole("checkbox", { name: "WIDGETS_KEY" });
    expect(widgets).toBeChecked();
    expect(widgets).toBeDisabled();
    const anvils = screen.getByRole("checkbox", { name: "ANVILS_KEY" });
    expect(anvils).not.toBeChecked();
    expect(anvils).toBeDisabled();
    const hints = screen
      .getAllByTestId("agent-composer-secret-scope")
      .map((hint) => hint.textContent);
    expect(hints).toEqual([
      "All sessions",
      "This repository",
      "Only on acme/anvils",
    ]);
    await user.click(org);
    expect(org).toBeChecked();

    await user.click(screen.getByRole("checkbox", { name: "STRIPE_KEY" }));
    await user.keyboard("{Escape}");
    expect(
      screen.getByRole("button", { name: "Secrets (1 attached)" }),
    ).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Start session" }));
    await waitFor(() => expect(create).toHaveBeenCalledTimes(1));
    expect(create.mock.calls[0][0].secretNames).toEqual(["STRIPE_KEY"]);
  });

  it("matches a repo-scoped secret to the chosen repository case-insensitively", async () => {
    workspaceSecrets.current = [
      { name: "ANVILS_KEY", scope: "repo", repo: "acme/anvils" },
    ];
    const user = userEvent.setup();
    render(<NewSessionComposer />);
    await typeTask(user);
    await user.click(screen.getByRole("button", { name: "Secrets" }));
    // No repository yet (a chat-only session): not included.
    const before = await screen.findByRole("checkbox", { name: "ANVILS_KEY" });
    expect(before).not.toBeChecked();
    expect(before).toBeDisabled();
    await user.keyboard("{Escape}");
    await pickRepo(user, /anvils/);
    await user.click(screen.getByRole("button", { name: "Secrets" }));
    const after = await screen.findByRole("checkbox", { name: "ANVILS_KEY" });
    expect(after).toBeChecked();
    expect(after).toBeDisabled();
    expect(screen.getByTestId("agent-composer-secret-scope")).toHaveTextContent(
      "This repository",
    );
  });

  it("sends the chosen skills with their arguments and lists only enabled ones (ADR099)", async () => {
    const user = userEvent.setup();
    render(<NewSessionComposer />);
    await typeTask(user);
    await user.click(screen.getByRole("button", { name: "Skills" }));
    const list = await screen.findByTestId("agent-composer-skill-list");
    expect(list).toHaveTextContent("run-tests");
    expect(list).toHaveTextContent("Only when asked");
    expect(list).not.toHaveTextContent("retired");
    await user.click(screen.getByLabelText(/^release/));
    await user.type(
      screen.getByLabelText("Arguments for release"),
      "v2.0{enter}",
    );
    await user.click(screen.getByLabelText(/^run-tests/));
    await user.keyboard("{Escape}");
    expect(
      screen.getByRole("button", { name: "Skills (2 chosen)" }),
    ).toBeInTheDocument();
    expect(screen.getByTestId("agent-composer-skill-chips")).toHaveTextContent(
      "release v2.0",
    );
    expect(create).not.toHaveBeenCalled();
    await user.click(screen.getByRole("button", { name: "Start session" }));
    await waitFor(() => expect(create).toHaveBeenCalledTimes(1));
    expect(create.mock.calls[0][0].skills).toEqual([
      { name: "release", arguments: "v2.0" },
      { name: "run-tests" },
    ]);
    // Sent once: the chips clear with the create.
    expect(screen.queryByTestId("agent-composer-skill-chips")).toBeNull();
  });

  it("keeps the idempotency key on a retry and mints a new one when the skills change", async () => {
    create.mockRejectedValueOnce(new Error("network down"));
    create.mockRejectedValueOnce(new Error("network down"));
    const user = userEvent.setup();
    render(<NewSessionComposer />);
    await typeTask(user);
    await user.click(screen.getByRole("button", { name: "Skills" }));
    await user.click(await screen.findByLabelText(/^release/));
    await user.keyboard("{Escape}");
    const start = screen.getByRole("button", { name: "Start session" });
    await user.click(start);
    await waitFor(() => expect(create).toHaveBeenCalledTimes(1));
    await user.click(start);
    await waitFor(() => expect(create).toHaveBeenCalledTimes(2));
    const first = create.mock.calls[0][0].idempotencyKey;
    expect(create.mock.calls[1][0].idempotencyKey).toBe(first);
    await user.click(screen.getByRole("button", { name: "Skills (1 chosen)" }));
    await user.type(screen.getByLabelText("Arguments for release"), "v3");
    await user.keyboard("{Escape}");
    await user.click(start);
    await waitFor(() => expect(create).toHaveBeenCalledTimes(3));
    expect(create.mock.calls[2][0].idempotencyKey).not.toBe(first);
  });

  it("retries a task without Latin letters under the same key and branch, and mints both anew once the task changes", async () => {
    create.mockRejectedValueOnce(new Error("network down"));
    create.mockRejectedValueOnce(new Error("network down"));
    vi.useFakeTimers({ toFake: ["Date"] });
    try {
      const user = userEvent.setup();
      render(<NewSessionComposer />);
      const task = await screen.findByLabelText("Task", undefined, {
        timeout: 5_000,
      });
      await user.type(task, "修复测试");
      await pickRepo(user);
      const start = screen.getByRole("button", { name: "Start session" });
      const send = async (nth: number) => {
        await user.click(start);
        await waitFor(() => expect(create).toHaveBeenCalledTimes(nth));
        // The branch of such a task is named after the time.
        vi.setSystemTime(Date.now() + 60_000);
        return create.mock.calls[nth - 1][0];
      };

      const first = await send(1);
      expect(await send(2)).toEqual(first);

      await user.type(task, "吧");
      const edited = await send(3);
      expect(edited.idempotencyKey).not.toBe(first.idempotencyKey);
      expect(edited.branch).not.toBe(first.branch);
    } finally {
      vi.useRealTimers();
    }
  });

  it("blocks submit on an out-of-range spend limit", async () => {
    const user = userEvent.setup();
    render(<NewSessionComposer />);
    await typeTask(user);
    await user.type(screen.getByLabelText("Spend limit (USD)"), "0");
    expect(
      screen.getByRole("button", { name: "Start session" }),
    ).toBeDisabled();
    expect(screen.getByText(/more than \$0 and at most/)).toBeInTheDocument();
    expect(create).not.toHaveBeenCalled();
  });

  it("shows the server's message when the workspace cannot meter a spend limit", async () => {
    create.mockRejectedValue(
      new AgentSessionError(
        "AGENT_SESSION_SPEND_LIMIT_UNAVAILABLE",
        "unavailable",
        {},
      ),
    );
    const user = userEvent.setup();
    render(<NewSessionComposer />);
    await typeTask(user);
    await user.type(screen.getByLabelText("Spend limit (USD)"), "5");
    await user.click(screen.getByRole("button", { name: "Start session" }));
    expect(
      await screen.findByText(
        /only applies to sessions on the bex-provided model/,
      ),
    ).toBeInTheDocument();
  });

  it("renders the house callout when the backend reports the feature unavailable (503)", async () => {
    create.mockRejectedValue(
      new AgentSessionError(
        "AGENT_SESSION_NOT_CONFIGURED",
        "agent sessions are not configured",
        {},
      ),
    );
    const user = userEvent.setup();
    render(<NewSessionComposer />);
    await typeTask(user);
    await pickRepo(user);

    await user.click(screen.getByRole("button", { name: "Start session" }));

    expect(
      await screen.findByText("Agent sessions aren't configured"),
    ).toBeInTheDocument();
    expect(mockNavigate).not.toHaveBeenCalled();
  });

  it("renders retry copy that is distinct from not-configured for a dependency outage", async () => {
    create.mockRejectedValue(
      new AgentSessionError(
        "AGENT_SESSION_DEPENDENCY_UNAVAILABLE",
        "safe server copy",
        {},
      ),
    );
    const user = userEvent.setup();
    render(<NewSessionComposer />);
    await typeTask(user);

    await user.click(screen.getByRole("button", { name: "Start session" }));

    expect(
      await screen.findByText("Agent sessions are temporarily unavailable"),
    ).toBeInTheDocument();
    expect(
      screen.getByText(/wait a moment and try again/i),
    ).toBeInTheDocument();
    expect(screen.queryByText(/ask your operator/i)).not.toBeInTheDocument();
  });

  it("reports a missing model key before submit and blocks every session shape", async () => {
    capabilitiesState.capabilities.modelKeyReadyAgents = [];
    const user = userEvent.setup();
    render(<NewSessionComposer />);

    expect(
      screen.getByText("Add a model provider key first"),
    ).toBeInTheDocument();
    // The copy names the field that exists: Settings → Agents (ADR091 D7).
    expect(screen.getByText(/under Settings → Agents/)).toBeInTheDocument();
    expect(
      screen.getByRole("link", { name: "Open Settings → Agents" }),
    ).toHaveAttribute("href", "/workspace/settings#agents");
    await typeTask(user);
    expect(
      screen.getByRole("button", { name: "Start session" }),
    ).toBeDisabled();
    expect(create).not.toHaveBeenCalled();
  });

  // The platform route serves claude in every workspace (w10/m14 t007), so
  // the workspace is "ready" for claude while codex still needs its own key:
  // the gate follows the selected agent, not the workspace.
  it("gates the model key per selected agent", async () => {
    capabilitiesState.capabilities.modelKeyReadyAgents = ["claude"];
    const user = userEvent.setup();
    render(<NewSessionComposer />);
    await typeTask(user);

    expect(screen.queryByText("Add a model provider key first")).toBeNull();
    expect(screen.getByRole("button", { name: "Start session" })).toBeEnabled();

    await user.click(screen.getByLabelText("Agent"));
    await user.click(await screen.findByRole("option", { name: "Codex" }));
    expect(
      await screen.findByText("Add a model provider key first"),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Start session" }),
    ).toBeDisabled();
    expect(create).not.toHaveBeenCalled();
  });

  it("allows chat-only without GitHub but explains and blocks a repo-backed session", async () => {
    capabilitiesState.capabilities.github.connected = false;
    gitConnectionsState.connections = [];
    const user = userEvent.setup();
    render(<NewSessionComposer />);
    await typeTask(user);

    // GitHub is irrelevant until a repository is attached.
    expect(
      screen.queryByTestId("agent-composer-github-empty"),
    ).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Start session" })).toBeEnabled();

    await pickRepo(user);
    expect(
      screen.getByTestId("agent-composer-github-empty"),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Start session" }),
    ).toBeDisabled();
    expect(create).not.toHaveBeenCalled();
  });

  // w1/m526 (ADR078 §3b): the callout offers the single connect entry in a
  // new tab, so the typed task survives, and its settings link opens the page
  // that holds the GitHub card.
  it("connects GitHub from the callout in a new tab and links the GitHub card", async () => {
    capabilitiesState.capabilities.github.connected = false;
    gitConnectionsState.connections = [];
    const user = userEvent.setup();
    render(<NewSessionComposer />);
    await typeTask(user);
    await pickRepo(user);

    const callout = screen.getByTestId("agent-composer-github-empty");
    await user.click(
      within(callout).getByRole("button", { name: "Connect GitHub account" }),
    );
    expect(connectGit).toHaveBeenCalledTimes(1);
    expect(connectGitOptions).toHaveBeenCalledWith({ newTab: true });
    expect(
      within(callout).getByRole("link", { name: "GitHub settings" }),
    ).toHaveAttribute("href", "/settings#integrations");
  });

  // w1/m526 (DoD 3): an account connected in the other tab reaches the
  // composer without a reload or a focus event.
  it("refreshes readiness and repos once an account is connected elsewhere", async () => {
    capabilitiesState.capabilities.github.connected = false;
    gitConnectionsState.connections = [];
    const user = userEvent.setup();
    const { rerender } = render(<NewSessionComposer />);
    await typeTask(user);
    await pickRepo(user);
    expect(refetchCapabilities).not.toHaveBeenCalled();
    expect(refetchRepos).not.toHaveBeenCalled();

    gitConnectionsState.connections = [{ installationId: 154851602 }];
    rerender(<NewSessionComposer />);

    expect(refetchCapabilities).toHaveBeenCalledTimes(1);
    expect(refetchRepos).toHaveBeenCalledTimes(1);
  });

  // w1/m526 t013: with GitHub connected the callout is not mounted, and a
  // disconnect made in Settings in another tab must still drop that account's
  // repos (the t010 walk-2 failure: 27 stale repos stayed listed).
  it("re-reads the repos once an account is disconnected elsewhere, and readiness once none is left", async () => {
    gitConnectionsState.connections = [
      { installationId: 154851602 },
      { installationId: 183918549 },
    ];
    const user = userEvent.setup();
    const { rerender } = render(<NewSessionComposer />);
    await typeTask(user);
    expect(
      screen.queryByTestId("agent-composer-github-empty"),
    ).not.toBeInTheDocument();
    expect(refetchRepos).not.toHaveBeenCalled();

    // One account goes: its repos must go, and GitHub is still connected.
    gitConnectionsState.connections = [{ installationId: 154851602 }];
    rerender(<NewSessionComposer />);
    expect(refetchRepos).toHaveBeenCalledTimes(1);
    expect(refetchCapabilities).not.toHaveBeenCalled();

    // The last one goes: the cached "connected" no longer holds.
    gitConnectionsState.connections = [];
    rerender(<NewSessionComposer />);
    expect(refetchRepos).toHaveBeenCalledTimes(2);
    expect(refetchCapabilities).toHaveBeenCalledTimes(1);
  });

  // w1/m526 t013: the readiness answer is cached. After the last account was
  // disconnected while the composer was closed, the composer opens on a stale
  // "connected" and must read it again, or the empty repository list offers
  // no way to connect (the t010 walk-2 failure).
  it("re-reads a cached readiness that disagrees with the connection set", async () => {
    gitConnectionsState.connections = [];
    render(<NewSessionComposer />);

    await waitFor(() => expect(refetchCapabilities).toHaveBeenCalledTimes(1));
    expect(refetchRepos).not.toHaveBeenCalled();
  });

  it("leaves a readiness that agrees with the connection set alone", async () => {
    const user = userEvent.setup();
    render(<NewSessionComposer />);
    await typeTask(user);

    expect(refetchCapabilities).not.toHaveBeenCalled();
  });

  it("re-reads the connection set when the tab regains focus", async () => {
    const user = userEvent.setup();
    render(<NewSessionComposer />);
    await typeTask(user);
    expect(refetchGitConnections).not.toHaveBeenCalled();

    act(() => {
      window.dispatchEvent(new Event("focus"));
    });

    expect(refetchGitConnections).toHaveBeenCalledTimes(1);
  });

  it("surfaces an egress-allowlist code as a form-level error", async () => {
    create.mockRejectedValue(
      new AgentSessionError(
        "AGENT_SESSION_EGRESS_ALLOWLIST_INVALID",
        "server copy",
        { reason: "too_many_entries" },
      ),
    );
    const user = userEvent.setup();
    render(<NewSessionComposer />);
    await typeTask(user);
    await pickRepo(user);

    await user.click(screen.getByRole("button", { name: "Start session" }));

    // There is no egress field to anchor to any more; the i18n-resolved,
    // param-interpolated message lands in the form-level alert. The composer
    // sends no allowlist, so the refusal names no entry (w22/m1215).
    expect(
      await screen.findByText("Couldn't start the session"),
    ).toBeInTheDocument();
    expect(
      screen.getByText(
        "An egress allowlist entry is invalid: too_many_entries",
      ),
    ).toBeInTheDocument();
  });

  it("surfaces a model-endpoint code as a form-level error (no endpoint field)", async () => {
    create.mockRejectedValue(
      new AgentSessionError(
        "AGENT_SESSION_MODEL_ENDPOINT_INVALID",
        "server copy",
        {},
      ),
    );
    const user = userEvent.setup();
    render(<NewSessionComposer />);
    await typeTask(user);
    await pickRepo(user);

    await user.click(screen.getByRole("button", { name: "Start session" }));

    // The endpoint is pinned server-side to the selected agent's registered
    // provider, so the composer renders no endpoint field (.pm/w1/079.md);
    // the i18n-resolved message surfaces as the form-level error alert.
    expect(
      await screen.findByText("Couldn't start the session"),
    ).toBeInTheDocument();
    expect(
      screen.getByText("The model endpoint must be a valid HTTPS URL."),
    ).toBeInTheDocument();
    expect(screen.queryByLabelText("Model endpoint")).not.toBeInTheDocument();
  });

  it("surfaces a non-field-anchored code as a form-level error alert", async () => {
    create.mockRejectedValue(
      new AgentSessionError("AGENT_SESSION_INPUT_INVALID", "server copy", {}),
    );
    const user = userEvent.setup();
    render(<NewSessionComposer />);
    await typeTask(user);
    await pickRepo(user);

    await user.click(screen.getByRole("button", { name: "Start session" }));

    expect(
      await screen.findByText("Couldn't start the session"),
    ).toBeInTheDocument();
    expect(screen.getByText(/That input isn't valid/)).toBeInTheDocument();
  });

  it("lets the toolbar agent select change the create payload", async () => {
    const user = userEvent.setup();
    render(<NewSessionComposer />);
    await typeTask(user);
    await pickRepo(user);

    await user.click(screen.getByLabelText("Agent"));
    await user.click(await screen.findByRole("option", { name: "Gemini" }));
    await user.click(screen.getByRole("button", { name: "Start session" }));

    await waitFor(() => expect(create).toHaveBeenCalledTimes(1));
    expect(create.mock.calls[0][0].agent).toBe("gemini");
  });

  it("offers Muse Code only when the workspace's capabilities list it", async () => {
    const user = userEvent.setup();
    const { unmount } = render(<NewSessionComposer />);
    await user.click(await screen.findByLabelText("Agent"));
    expect(
      await screen.findByRole("option", { name: "Gemini" }),
    ).toBeInTheDocument();
    expect(screen.queryByRole("option", { name: "Muse Code" })).toBeNull();
    unmount();

    capabilitiesState.capabilities.agents = ["claude", "codex", "muse"];
    render(<NewSessionComposer />);
    await typeTask(user);
    await pickRepo(user);
    await user.click(screen.getByLabelText("Agent"));
    expect(screen.queryByRole("option", { name: "Gemini" })).toBeNull();
    await user.click(await screen.findByRole("option", { name: "Muse Code" }));
    await user.click(screen.getByRole("button", { name: "Start session" }));
    await waitFor(() => expect(create).toHaveBeenCalledTimes(1));
    expect(create.mock.calls[0][0].agent).toBe("muse");
  });

  it("shows the selected repo on the toolbar chip", async () => {
    const user = userEvent.setup();
    render(<NewSessionComposer />);
    await screen.findByLabelText("Task");
    expect(
      screen.getByRole("button", { name: "Add repository or session" }),
    ).toBeInTheDocument();
    await pickRepo(user);
    expect(
      screen.getByRole("button", { name: "Repository acme/widgets" }),
    ).toBeInTheDocument();
  });

  // w4/525: the picker's keys arrive through the editor, so once Tab moved
  // focus on, the list stayed open over the next controls and Escape did not
  // close it.
  it("closes the picker when focus leaves the Task box, and on Escape anywhere", async () => {
    const user = userEvent.setup();
    render(<NewSessionComposer />);
    await screen.findByLabelText("Task");

    await user.click(attachmentControl());
    expect(await screen.findByRole("listbox")).toBeInTheDocument();
    await user.click(screen.getByLabelText("Task"));
    await user.tab();
    await waitFor(() =>
      expect(screen.queryByRole("listbox")).not.toBeInTheDocument(),
    );
    expect(screen.getByLabelText("Task")).not.toHaveFocus();

    // Opened again, then Escape while focus is held elsewhere.
    await user.click(attachmentControl());
    expect(await screen.findByRole("listbox")).toBeInTheDocument();
    const outside = document.createElement("div");
    document.body.appendChild(outside);
    outside.dispatchEvent(
      new KeyboardEvent("keydown", { key: "Escape", bubbles: true }),
    );
    await waitFor(() =>
      expect(screen.queryByRole("listbox")).not.toBeInTheDocument(),
    );
    outside.remove();

    // Selecting with the mouse still works: an option click moves no focus.
    await pickRepo(user);
    expect(
      screen.getByRole("button", { name: "Repository acme/widgets" }),
    ).toBeInTheDocument();
  });

  it("renders exactly one repository/session attachment control", async () => {
    render(<NewSessionComposer />);
    await screen.findByLabelText("Task");

    expect(
      screen.getAllByRole("button", {
        name: ATTACHMENT_CONTROL_NAME,
      }),
    ).toHaveLength(1);
  });

  // w1/m526 t012: with no GitHub connection no repo can ever be picked, so
  // the empty repository list is where the person meets the connection.
  it("offers Connect GitHub once the person opens an empty repository list without GitHub", async () => {
    reposState.repos = [];
    capabilitiesState.capabilities.github.connected = false;
    gitConnectionsState.connections = [];
    const user = userEvent.setup();
    render(<NewSessionComposer />);
    await typeTask(user);
    expect(
      screen.queryByTestId("agent-composer-github-empty"),
    ).not.toBeInTheDocument();

    await user.click(attachmentControl());
    await user.click(
      await screen.findByRole("option", { name: /Repositories/ }),
    );
    expect(
      await screen.findByText(
        "No repositories yet. Connect a GitHub account, or give the bex GitHub App access to a repository.",
      ),
    ).toBeInTheDocument();

    const callout = await screen.findByTestId("agent-composer-github-empty");
    expect(
      within(callout).getByRole("link", { name: "GitHub settings" }),
    ).toHaveAttribute("href", "/settings#integrations");
    await user.click(
      within(callout).getByRole("button", { name: "Connect GitHub account" }),
    );
    expect(connectGit).toHaveBeenCalledTimes(1);
    expect(connectGitOptions).toHaveBeenCalledWith({ newTab: true });
    // Reaching for a repo never blocks a chat-only start.
    expect(screen.getByRole("button", { name: "Start session" })).toBeEnabled();
  });

  it("keeps the GitHub callout away from an empty repository list when GitHub is connected", async () => {
    reposState.repos = [];
    const user = userEvent.setup();
    render(<NewSessionComposer />);
    await typeTask(user);

    await user.click(attachmentControl());
    await user.click(
      await screen.findByRole("option", { name: /Repositories/ }),
    );
    expect(
      await screen.findByText(/^No repositories yet\./),
    ).toBeInTheDocument();
    expect(
      screen.queryByTestId("agent-composer-github-empty"),
    ).not.toBeInTheDocument();
  });

  it("lets chat-only sessions start without a GitHub banner when there are no repos", async () => {
    reposState.repos = [];
    const user = userEvent.setup();
    render(<NewSessionComposer />);

    expect(
      screen.queryByTestId("agent-composer-github-empty"),
    ).not.toBeInTheDocument();
    expect(
      screen.getByText("Enter to start · Shift+Enter for a new line"),
    ).toBeInTheDocument();

    await typeTask(user);
    await user.click(screen.getByRole("button", { name: "Start session" }));
    await waitFor(() => expect(create).toHaveBeenCalledTimes(1));
    expect(create.mock.calls[0][0].repo).toBe("");
  });

  it("inserts a first-run example and opens the mention picker", async () => {
    const user = userEvent.setup();
    render(<NewSessionComposer />);
    await screen.findByLabelText("Task");
    await user.click(
      screen.getByRole("button", {
        name: "Fix the failing tests and open a draft PR",
      }),
    );
    expect(await screen.findByLabelText("Task")).toHaveTextContent(
      "Fix the failing tests and open a draft PR",
    );
    expect(
      await screen.findByRole("option", { name: /Repositories/ }),
    ).toBeInTheDocument();
  });

  it("hides first-run examples once a session exists", () => {
    priorSessions = [agentSession("as-prior", "Investigate flaky tests")];
    render(<NewSessionComposer />);
    expect(
      screen.queryByRole("button", {
        name: "Fix the failing tests and open a draft PR",
      }),
    ).not.toBeInTheDocument();
  });
});

function agentSession(id: string, task: string): AgentSessionView {
  return agentSessionView({ id, task, phase: "completed" });
}

describe("NewSessionComposer attachments (ADR095)", () => {
  it("uploads a picked file and sends its id with the first turn", async () => {
    const user = userEvent.setup();
    render(<NewSessionComposer />);
    await typeTask(user);
    await user.upload(
      screen.getByTestId("attachment-input"),
      new File(["boom"], "crash.log", { type: "text/plain" }),
    );

    const send = screen.getByRole("button", { name: "Start session" });
    // The chip is uploading: sending now would drop the file.
    expect(screen.getByTestId("attachment-chip")).toHaveAttribute(
      "data-status",
      "uploading",
    );
    expect(send).toBeDisabled();

    await act(async () =>
      uploads[0].resolve({
        id: "att-1",
        name: "crash.log",
        mediaType: "text/plain",
        size: 4,
      }),
    );
    expect(send).toBeEnabled();
    await user.click(send);

    await waitFor(() => expect(create).toHaveBeenCalledTimes(1));
    expect(create).toHaveBeenCalledWith(
      expect.objectContaining({ attachmentIds: ["att-1"] }),
    );
    // Sent chips leave the composer; the upload is now bound to the turn.
    await waitFor(() =>
      expect(screen.queryByTestId("attachment-chip")).toBeNull(),
    );
  });

  it("attaches a pasted screenshot instead of pasting it as text", async () => {
    render(<NewSessionComposer />);
    const task = await screen.findByLabelText("Task", undefined, {
      timeout: 5_000,
    });
    const screenshot = new File(["png"], "image.png", { type: "image/png" });
    fireEvent.paste(task, {
      clipboardData: { files: [screenshot], types: ["Files"] },
    });
    await waitFor(() => expect(uploads).toHaveLength(1));
    expect(uploads[0].file).toBe(screenshot);
  });

  it("hides the paperclip until the platform has attachment storage", async () => {
    capabilitiesState.capabilities.attachments.enabled = false;
    render(<NewSessionComposer />);
    await screen.findByLabelText("Task", undefined, { timeout: 5_000 });
    expect(
      screen.queryByRole("button", { name: "Attach files" }),
    ).not.toBeInTheDocument();
  });
});

describe("NewSessionComposer agent model spend (ADR091 D6)", () => {
  function spending(used: number, over: Partial<AgentEnvironmentView> = {}) {
    spend.environment = agentEnvironment({
      agentModelSpendMonthToDateUsd: used,
      agentModelMonthlySpendCapUsd: 20,
      agentModelPlanSpendCapUsd: 20,
      agentModelMaxSpendCapUsd: 200,
      agentModelSpendCapTierLimited: false,
      trustTierLocked: false,
      billingBalanceDue: false,
      ...over,
    });
  }
  const banner = () => screen.queryByTestId("composer-spend-banner");
  const start = () => screen.getByRole("button", { name: "Start session" });

  it("shows no banner below 80% of the cap and lets a session start", async () => {
    spending(15.99);
    const user = userEvent.setup();
    render(<NewSessionComposer />);
    await typeTask(user);
    expect(banner()).toBeNull();
    expect(start()).toBeEnabled();
  });

  it("warns at 80% of the cap without blocking", async () => {
    spending(16);
    const user = userEvent.setup();
    render(<NewSessionComposer />);
    await typeTask(user);
    expect(banner()).toHaveTextContent(
      "Agent model spend is at 80% of this month's cap",
    );
    expect(banner()).toHaveTextContent("$16.00 of $20.00 used");
    expect(start()).toBeEnabled();
  });

  it("blocks at the cap and offers admins an Increase cap action", async () => {
    spending(20);
    const user = userEvent.setup();
    render(<NewSessionComposer />);
    await typeTask(user);
    expect(banner()).toHaveTextContent("Monthly agent model spend cap reached");
    expect(start()).toBeDisabled();
    expect(screen.getByRole("link", { name: "Increase cap" })).toHaveAttribute(
      "href",
      "/workspace/settings#agents",
    );
    await user.keyboard("{Enter}");
    expect(create).not.toHaveBeenCalled();
  });

  it("blocks at the cap without the admin action for non-admins", async () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "DEVELOPER", canManage: false }),
    );
    spending(25);
    render(<NewSessionComposer />);
    expect(banner()).toHaveTextContent("Monthly agent model spend cap reached");
    expect(screen.queryByRole("link", { name: "Increase cap" })).toBeNull();
  });

  it("drops the admin action once the cap is at its maximum", () => {
    spending(200, {
      agentModelMonthlySpendCapUsd: 200,
      agentModelSpendCapOverrideUsd: 200,
    });
    render(<NewSessionComposer />);
    expect(banner()).toHaveTextContent("Monthly agent model spend cap reached");
    expect(banner()).toHaveTextContent("the most it can be set to");
    expect(screen.queryByRole("link", { name: "Increase cap" })).toBeNull();
    expect(start()).toBeDisabled();
  });

  it("names the new-workspace limit when the trust tier sets the cap", () => {
    spending(10, {
      agentModelMonthlySpendCapUsd: 10,
      agentModelSpendCapTierLimited: true,
      trustTier: "T0",
    });
    render(<NewSessionComposer />);
    expect(banner()).toHaveTextContent("New-workspace spend limit reached");
    expect(banner()).toHaveTextContent("up to $10.00");
    expect(screen.queryByRole("link", { name: "Increase cap" })).toBeNull();
  });

  it("lets a new workspace at its charge point start, saying the card is charged (ADR091 D10.2a)", async () => {
    spending(10.5, {
      agentModelMonthlySpendCapUsd: 10,
      agentModelSpendCapTierLimited: true,
      agentModelSpendCapReached: false,
      agentModelChargesAtThreshold: true,
      trustTier: "T0",
    });
    const user = userEvent.setup();
    render(<NewSessionComposer />);
    await typeTask(user);
    expect(banner()).toHaveTextContent(
      "Billing credits pay first; once spend beyond them reaches $10.00, the card on file is charged and sessions keep running",
    );
    expect(start()).toBeEnabled();
  });

  // w6/131: bex-canary on production, T0 and billing-excluded, its credits
  // far above its spend.
  const excludedT0 = (
    used: number,
    unbilled: number,
    over: Partial<AgentEnvironmentView> = {},
  ) =>
    spending(used, {
      agentModelMonthlySpendCapUsd: 10,
      agentModelSpendCapTierLimited: true,
      agentModelSpendCapReached: false,
      agentModelChargesAtThreshold: false,
      agentModelCreditUsd: 1_000_000,
      agentModelUnbilledUsd: unbilled,
      trustTier: "T0",
      ...over,
    });

  it("does not warn a credited workspace bex cannot charge at 80% of its ceiling's month-to-date", async () => {
    excludedT0(9, 0);
    const user = userEvent.setup();
    render(<NewSessionComposer />);
    await typeTask(user);
    expect(banner()).toBeNull();
    expect(start()).toBeEnabled();
  });

  it("warns that workspace as its unbilled spend nears the ceiling, with the mint's figures", async () => {
    excludedT0(15, 8);
    const user = userEvent.setup();
    render(<NewSessionComposer />);
    await typeTask(user);
    expect(banner()).toHaveTextContent(
      "Agent model spend is at 80% of this month's cap",
    );
    expect(banner()).toHaveTextContent(
      "$8.00 of $10.00 used beyond billing credits. Billing credits pay first; new model requests stop once spend beyond them reaches $10.00.",
    );
    expect(start()).toBeEnabled();
  });

  it("warns that workspace on its own cap as month-to-date nears it", async () => {
    excludedT0(16, 0);
    const user = userEvent.setup();
    render(<NewSessionComposer />);
    await typeTask(user);
    expect(banner()).toHaveTextContent(
      "Agent model spend is at 80% of this month's cap",
    );
    expect(banner()).toHaveTextContent(
      "$16.00 of $20.00 used. New model requests stop at the cap.",
    );
  });

  it("names that workspace's own cap, not the new-workspace limit, once month-to-date reaches it", () => {
    excludedT0(20, 0, { agentModelSpendCapReached: true });
    render(<NewSessionComposer />);
    expect(banner()).toHaveTextContent("Monthly agent model spend cap reached");
    expect(banner()).toHaveTextContent("used $20.00 of its $20.00 monthly cap");
    expect(screen.getByRole("link", { name: "Increase cap" })).toBeVisible();
  });

  it("blocks with a Billing link while a payment is due", async () => {
    spending(1, { billingBalanceDue: true });
    const user = userEvent.setup();
    render(<NewSessionComposer />);
    await typeTask(user);
    expect(banner()).toHaveTextContent("A payment failed");
    expect(screen.getByRole("link", { name: "Go to Billing" })).toHaveAttribute(
      "href",
      "/billing",
    );
    expect(start()).toBeDisabled();
  });

  // w9/144: a Contributor or a Viewer gets no spend figure from bex-api, only
  // the verdicts that refuse a session; the composer blocks with them and
  // shows no dollar amount, no Increase cap and no Billing link.
  describe("for a member who cannot view billing details", () => {
    function withoutFigures(over: Partial<AgentEnvironmentView> = {}) {
      vi.mocked(useCapabilities).mockReturnValue(
        mockCapabilities({
          role: "CONTRIBUTOR",
          canManage: false,
          canCreate: false,
          canViewBilling: false,
          canManageBilling: false,
        }),
      );
      spending(0, {
        agentModelSpendMonthToDateUsd: null,
        agentModelMonthlySpendCapUsd: null,
        agentModelPlanSpendCapUsd: null,
        agentModelMaxSpendCapUsd: null,
        agentModelSpendCapTierLimited: null,
        trustTierLocked: null,
        agentModelSpendCapReached: false,
        ...over,
      });
    }

    it("lets a session start below the cap with no banner", async () => {
      withoutFigures();
      const user = userEvent.setup();
      render(<NewSessionComposer />);
      await typeTask(user);
      expect(banner()).toBeNull();
      expect(start()).toBeEnabled();
    });

    it("blocks at the cap without a figure", async () => {
      withoutFigures({ agentModelSpendCapReached: true });
      const user = userEvent.setup();
      render(<NewSessionComposer />);
      await typeTask(user);
      expect(banner()).toHaveTextContent("Agent model spend limit reached");
      expect(banner()).toHaveTextContent(
        "new sessions on the bex-provided model can't start. Ask a workspace admin.",
      );
      expect(banner()?.textContent).not.toMatch(/\$/);
      expect(screen.queryByRole("link", { name: "Increase cap" })).toBeNull();
      expect(start()).toBeDisabled();
      await user.keyboard("{Enter}");
      expect(create).not.toHaveBeenCalled();
    });

    it("blocks while a payment is due without the Billing link", async () => {
      withoutFigures({ billingBalanceDue: true });
      const user = userEvent.setup();
      render(<NewSessionComposer />);
      await typeTask(user);
      expect(banner()).toHaveTextContent("A payment failed");
      expect(screen.queryByRole("link", { name: "Go to Billing" })).toBeNull();
      expect(start()).toBeDisabled();
    });
  });

  it("shows no spend UI for a workspace on its own model key", async () => {
    spending(500, {
      modelSource: AgentModelSource.Byo,
      modelKeySet: true,
      billingBalanceDue: true,
    });
    const user = userEvent.setup();
    render(<NewSessionComposer />);
    await typeTask(user);
    expect(banner()).toBeNull();
    expect(start()).toBeEnabled();
  });

  it("explains the trust tier's concurrent-session limit on create", async () => {
    create.mockRejectedValue(
      new AgentSessionError("AGENT_SESSION_TRUST_LIMIT", "server copy", {
        live: 2,
        limit: 2,
        trustTier: "T0",
        locked: false,
      }),
    );
    const user = userEvent.setup();
    render(<NewSessionComposer />);
    await typeTask(user);
    await user.click(start());
    expect(
      await screen.findByText(
        /New workspaces can run 2 agent sessions on the bex-provided model at once/,
      ),
    ).toBeInTheDocument();
  });

  // w9-routine/175: the repository was disconnected while the page was open.
  it("says where to connect a repository the workspace has not connected", async () => {
    create.mockRejectedValue(
      new AgentSessionError("AGENT_SESSION_REPO_NOT_CONNECTED", "server copy", {
        field: "repo",
      }),
    );
    const user = userEvent.setup();
    render(<NewSessionComposer />);
    await typeTask(user);
    await user.click(start());
    expect(
      await screen.findByText(
        /isn't connected to this workspace.*Account Settings → Integrations/,
      ),
    ).toBeInTheDocument();
    expect(mockNavigate).not.toHaveBeenCalled();
  });

  it("points a payment-held workspace's session limit at Billing", async () => {
    create.mockRejectedValue(
      new AgentSessionError("AGENT_SESSION_TRUST_LIMIT", "server copy", {
        limit: 2,
        locked: true,
      }),
    );
    const user = userEvent.setup();
    render(<NewSessionComposer />);
    await typeTask(user);
    await user.click(start());
    expect(
      await screen.findByText(/Settle the outstanding payment in Billing/),
    ).toBeInTheDocument();
  });

  // w10/m516: the composer shows the model the agent runs and its catalog;
  // a session starts on the picked model, and on the agent's default (no model
  // sent) otherwise. Another agent starts back at its own default.
  describe("model", () => {
    const catalog = [
      "deepseek/deepseek-v4.1-flash-1017",
      "anthropic/claude-sonnet-5.5",
      "anthropic/claude-opus-5.5",
    ];
    beforeEach(() => {
      capabilitiesState.capabilities.agents = ["claude", "deepseek", "codex"];
      capabilitiesState.capabilities.modelKeyReadyAgents = [
        "claude",
        "deepseek",
        "codex",
      ];
      capabilitiesState.capabilities.models = {
        claude: { model: catalog[1], models: catalog },
        deepseek: {
          model: "~deepseek/deepseek-flash-latest",
          models: ["~deepseek/deepseek-flash-latest"],
        },
        codex: { model: null, models: [] },
      };
    });

    it("starts a session on the picked catalog model", async () => {
      const user = userEvent.setup();
      render(<NewSessionComposer />);
      const picker = screen.getByRole("combobox", { name: "Model" });
      expect(picker).toHaveTextContent("claude-sonnet-5.5");
      await user.click(picker);
      expect(
        screen.getAllByRole("option").map((option) => option.textContent),
      ).toEqual([
        "deepseek/deepseek-v4.1-flash-1017",
        "anthropic/claude-sonnet-5.5 (default)",
        "anthropic/claude-opus-5.5",
      ]);
      await user.click(
        screen.getByRole("option", { name: "anthropic/claude-opus-5.5" }),
      );
      await typeTask(user);
      await user.click(screen.getByRole("button", { name: "Start session" }));
      await waitFor(() => expect(create).toHaveBeenCalledTimes(1));
      expect(create.mock.calls[0][0]).toMatchObject({
        agent: "claude",
        model: "anthropic/claude-opus-5.5",
      });
    });

    it("shows a fixed model without a choice and resets on another agent", async () => {
      const user = userEvent.setup();
      render(<NewSessionComposer />);
      await user.click(screen.getByRole("combobox", { name: "Model" }));
      await user.click(
        screen.getByRole("option", { name: "anthropic/claude-opus-5.5" }),
      );
      await user.click(screen.getByLabelText("Agent"));
      await user.click(await screen.findByRole("option", { name: /DeepSeek/ }));
      expect(screen.queryByRole("combobox", { name: "Model" })).toBeNull();
      expect(screen.getByTestId("model-picker-fixed")).toHaveTextContent(
        "deepseek-flash-latest",
      );
      await user.click(screen.getByLabelText("Agent"));
      await user.click(await screen.findByRole("option", { name: "Codex" }));
      expect(screen.queryByTestId("model-picker-fixed")).toBeNull();
      expect(screen.queryByRole("combobox", { name: "Model" })).toBeNull();
      await user.click(screen.getByLabelText("Agent"));
      await user.click(await screen.findByRole("option", { name: /Claude/ }));
      expect(screen.getByRole("combobox", { name: "Model" })).toHaveTextContent(
        "claude-sonnet-5.5",
      );
      await typeTask(user);
      await user.click(screen.getByRole("button", { name: "Start session" }));
      await waitFor(() => expect(create).toHaveBeenCalledTimes(1));
      expect(create.mock.calls[0][0]).not.toHaveProperty("model");
    });
  });

  // w10/m519: the composer offers the workspace's sandbox templates with their
  // sizes, the workspace default preselected, and the session starts on the
  // one picked. The list is the server's: a third, made-up template proves no
  // name or size is built in.
  describe("sandbox", () => {
    const templates: AgentSandboxTemplateView[] = [
      { name: "agent", cpu: 2, memoryGb: 4 },
      { name: "agent-4c-8g", cpu: 4, memoryGb: 8 },
      { name: "agent-8c-16g", cpu: 8, memoryGb: 16 },
    ];
    beforeEach(() => {
      capabilitiesState.capabilities.sandbox = {
        defaultTemplate: "agent-4c-8g",
        templates,
      };
    });
    const picker = () => screen.getByRole("combobox", { name: "Sandbox" });

    it("lists the server's templates with their sizes and preselects the workspace default", async () => {
      const user = userEvent.setup();
      render(<NewSessionComposer />);
      expect(picker()).toHaveTextContent("agent-4c-8g");
      // The width the /agents skeleton holds for it (detail-skeletons.tsx).
      expect(picker()).toHaveClass("h-8", "w-[9.5rem]");
      await user.click(picker());
      expect(
        screen.getAllByRole("option").map((option) => option.textContent),
      ).toEqual([
        "agent · 2 CPU, 4 GB",
        "agent-4c-8g · 4 CPU, 8 GB (default)",
        "agent-8c-16g · 8 CPU, 16 GB",
      ]);
    });

    it("starts the session on the picked template", async () => {
      const user = userEvent.setup();
      render(<NewSessionComposer />);
      await user.click(picker());
      await user.click(
        screen.getByRole("option", { name: "agent-8c-16g · 8 CPU, 16 GB" }),
      );
      expect(picker()).toHaveTextContent("agent-8c-16g");
      await typeTask(user);
      await user.click(screen.getByRole("button", { name: "Start session" }));
      await waitFor(() => expect(create).toHaveBeenCalledTimes(1));
      expect(create.mock.calls[0][0]).toMatchObject({
        agent: "claude",
        template: "agent-8c-16g",
      });
    });

    it("leaves the template to the server while the default stays picked", async () => {
      const user = userEvent.setup();
      render(<NewSessionComposer />);
      await user.click(picker());
      await user.click(screen.getByRole("option", { name: /^agent · 2 CPU/ }));
      await user.click(picker());
      await user.click(screen.getByRole("option", { name: /\(default\)$/ }));
      expect(picker()).toHaveTextContent("agent-4c-8g");
      await typeTask(user);
      await user.click(screen.getByRole("button", { name: "Start session" }));
      await waitFor(() => expect(create).toHaveBeenCalledTimes(1));
      expect(create.mock.calls[0][0]).not.toHaveProperty("template");
    });

    it("draws no control when the server lists no templates", () => {
      capabilitiesState.capabilities.sandbox = {
        defaultTemplate: "agent",
        templates: [],
      };
      render(<NewSessionComposer />);
      expect(screen.queryByRole("combobox", { name: "Sandbox" })).toBeNull();
    });
  });

  // w10/m561: a session binds its own gh in the start box's options, as
  // Devin's security profile is chosen there. Inherit names the workspace's
  // switch and sends nothing, off sends false, on is refused under a
  // mandatory off, and only an admin chooses at all (w10/044).
  describe("GitHub CLI", () => {
    const picker = () =>
      screen.getByRole("combobox", { name: "GitHub CLI (gh)" });
    const option = (name: RegExp) => screen.getByRole("option", { name });
    const start = async (user: ReturnType<typeof userEvent.setup>) => {
      await typeTask(user);
      await user.click(screen.getByRole("button", { name: "Start session" }));
    };

    it.each([
      [true, "Inherit (on)"],
      [false, "Inherit (off)"],
    ])(
      "inherits the workspace's switch (%s) and sends no binding",
      async (githubCliEnabled, text) => {
        spend.environment = agentEnvironment({ githubCliEnabled });
        const user = userEvent.setup();
        render(<NewSessionComposer />);
        expect(picker()).toHaveTextContent(text);
        expect(picker()).toHaveAttribute(
          "title",
          `GitHub CLI for this session: ${text}`,
        );
        // The width the /agents skeleton holds for it (detail-skeletons.tsx).
        expect(picker()).toHaveClass("h-8", "w-[9.5rem]");
        await user.click(picker());
        expect(screen.getAllByRole("option").map((o) => o.textContent)).toEqual(
          [text, "On", "Off"],
        );
        await user.keyboard("{Escape}");
        await start(user);
        await waitFor(() => expect(create).toHaveBeenCalledTimes(1));
        expect(create.mock.calls[0][0]).not.toHaveProperty("githubCli");
      },
    );

    it("reads Inherit while the environment loads", () => {
      render(<NewSessionComposer />);
      expect(picker()).toHaveTextContent(/^Inherit$/);
    });

    it("starts the session with gh off", async () => {
      spend.environment = agentEnvironment();
      const user = userEvent.setup();
      render(<NewSessionComposer />);
      await user.click(picker());
      await user.click(option(/^Off$/));
      expect(picker()).toHaveTextContent(/^Off$/);
      await start(user);
      await waitFor(() => expect(create).toHaveBeenCalledTimes(1));
      expect(create.mock.calls[0][0]).toMatchObject({
        agent: "claude",
        githubCli: false,
      });
    });

    it("lets an admin turn gh on against the workspace's off", async () => {
      spend.environment = agentEnvironment({ githubCliEnabled: false });
      const user = userEvent.setup();
      render(<NewSessionComposer />);
      await user.click(picker());
      await user.click(option(/^On$/));
      await start(user);
      await waitFor(() => expect(create).toHaveBeenCalledTimes(1));
      expect(create.mock.calls[0][0]).toMatchObject({ githubCli: true });
    });

    it("disables On with the reason under the workspace's mandatory off", async () => {
      spend.environment = agentEnvironment({
        githubCliEnabled: false,
        githubCliMandatory: true,
      });
      const user = userEvent.setup();
      render(<NewSessionComposer />);
      expect(picker()).toHaveTextContent("Inherit (off)");
      await user.click(picker());
      const on = option(/^On/);
      expect(on).toHaveAttribute("aria-disabled", "true");
      expect(on).toHaveTextContent(
        "Unavailable while this workspace's GitHub CLI off is mandatory.",
      );
      expect(option(/^Off$/)).not.toHaveAttribute("aria-disabled");
    });

    // Devin: "Members without the permission can't enumerate, select, or
    // change profiles — their sessions simply follow the resolved default".
    it("lets a member read what the session inherits but choose neither on nor off", async () => {
      vi.mocked(useCapabilities).mockReturnValue(
        mockCapabilities({ role: "DEVELOPER", canManage: false }),
      );
      spend.environment = agentEnvironment({ githubCliEnabled: false });
      const user = userEvent.setup();
      render(<NewSessionComposer />);
      expect(picker()).toHaveTextContent("Inherit (off)");
      // The control stays open, so the reason is reachable.
      expect(picker()).toBeEnabled();
      await user.click(picker());
      expect(option(/^Inherit \(off\)$/)).not.toHaveAttribute("aria-disabled");
      for (const choice of [/^On/, /^Off/]) {
        expect(option(choice)).toHaveAttribute("aria-disabled", "true");
        expect(option(choice)).toHaveTextContent(
          "Only a workspace admin can change this.",
        );
      }
      await user.keyboard("{Escape}");
      await start(user);
      await waitFor(() => expect(create).toHaveBeenCalledTimes(1));
      expect(create.mock.calls[0][0]).not.toHaveProperty("githubCli");
    });

    it.each([
      [
        "mandatory",
        "This workspace's GitHub CLI off is mandatory, so a session can't turn gh on. Choose Off or Inherit.",
      ],
      [
        "admin_required",
        "Only a workspace admin can choose GitHub CLI for a session. Choose Inherit.",
      ],
    ])(
      "shows a %s refusal on the control until the choice changes",
      async (reason, text) => {
        spend.environment = agentEnvironment();
        create.mockRejectedValueOnce(
          new AgentSessionError(
            "AGENT_SESSION_GITHUB_CLI_LOCKED",
            "server copy",
            { field: "agentConfig.githubCli", reason },
          ),
        );
        const user = userEvent.setup();
        render(<NewSessionComposer />);
        await user.click(picker());
        await user.click(option(/^On$/));
        await start(user);
        expect(await screen.findByRole("alert")).toHaveTextContent(text);
        expect(picker()).toHaveAttribute("aria-invalid", "true");
        expect(picker()).toHaveAccessibleDescription(
          expect.stringContaining(text),
        );
        expect(mockNavigate).not.toHaveBeenCalled();
        await user.click(picker());
        await user.click(option(/^Off$/));
        expect(picker()).not.toHaveAttribute("aria-invalid");
        expect(screen.queryByRole("alert")).toBeNull();
      },
    );
  });
});
