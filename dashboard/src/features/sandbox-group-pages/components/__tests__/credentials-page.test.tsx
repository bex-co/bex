import { beforeEach, describe, expect, it, vi } from "vitest";
import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import i18n from "@/i18n/init";
import { mockCapabilities } from "@/test/mocks/capabilities";
import { ROUTE_SKELETON_MANIFEST } from "@/common/lib/route-skeleton-manifest";
import {
  CREDENTIAL_PRESETS,
  isValidCredentialPaths,
} from "@/features/sandbox-groups/lib/credential-presets";

// w6/m865, w6/m1161: a sandbox group's Credentials page as Render's bundle of
// 2026-12-22 draws it (docs/render-artifacts/sandbox-groups.md § Credentials).

const toasts = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn() }));
vi.mock("sonner", () => ({ toast: toasts }));

const caps = vi.hoisted(() => ({
  value: {} as ReturnType<typeof mockCapabilities>,
}));
vi.mock("@/features/capabilities/hooks/use-capabilities", () => ({
  useCapabilities: () => caps.value,
}));

const list = vi.hoisted(() => ({
  credentials: [] as unknown[],
  loading: false,
  error: undefined as Error | undefined,
  unavailable: false,
  refetch: vi.fn(),
}));
const versions = vi.hoisted(() => ({
  versions: [] as unknown[],
  loading: false,
  error: undefined as Error | undefined,
  refetch: vi.fn(),
}));
const writes = vi.hoisted(() => ({
  createCredential: vi.fn(),
  updateCredential: vi.fn(),
  deleteCredential: vi.fn(),
  restoreCredential: vi.fn(),
}));
vi.mock(
  "@/features/sandbox-groups/hooks/use-sandbox-group-credentials",
  () => ({
    useSandboxGroupCredentials: () => list,
    useSandboxGroupCredentialVersions: () => versions,
    useSandboxGroupCredentialMutations: () => writes,
  }),
);

// The member list that names a version's author.
const roster = vi.hoisted(() => ({
  members: [] as { userId: string; email: string }[],
  loading: false,
}));
vi.mock("@/common/hooks/use-workspace-roster", () => ({
  useWorkspaceRoster: () => roster,
}));

import { SandboxGroupCredentialsPage } from "@/features/sandbox-group-pages/components/credentials-page";
import { SandboxGroupCredentialsPageSkeleton } from "@/features/sandbox-group-pages/components/group-page-skeletons";
import {
  SandboxGroupDetailProvider,
  type SandboxGroupView,
} from "@/features/sandbox-group-pages/lib/group-detail";

const GROUP = {
  id: "sbg-1",
  name: "agents",
  ownerId: "tea-1",
  credentialCount: 1,
} as SandboxGroupView;

function rule(id: string, overrides: Record<string, unknown> = {}) {
  return {
    id,
    domain: "api.anthropic.com",
    enabled: true,
    methods: ["POST"],
    paths: ["/v1/messages"],
    injection: { type: "header", name: "x-api-key", template: "${SECRET}" },
    version: {
      id: 2,
      updatedAt: "2026-12-08T12:00:00Z",
      updatedBy: "usr-admin",
      fingerprint: "ab".repeat(32),
      restoredFromVersionId: null,
    },
    ...overrides,
  };
}

const VERSIONS = [
  {
    id: 2,
    updatedAt: "2026-12-08T12:00:00Z",
    updatedBy: "usr-admin",
    fingerprint: "ab".repeat(32),
    restoredFromVersionId: 1,
  },
  {
    id: 1,
    updatedAt: "2026-12-07T12:00:00Z",
    updatedBy: "usr-admin",
    fingerprint: "cd".repeat(32),
    restoredFromVersionId: null,
  },
];

const ADMIN = { role: "ADMIN", canManage: true, canCreate: true } as const;
const DEVELOPER = {
  role: "DEVELOPER",
  canManage: false,
  canCreate: true,
} as const;
const VIEWER = { role: "VIEWER", canManage: false, canCreate: false } as const;

function renderPage(group: SandboxGroupView = GROUP) {
  return render(
    <SandboxGroupDetailProvider value={{ group, refetch: vi.fn() }}>
      <SandboxGroupCredentialsPage />
    </SandboxGroupDetailProvider>,
  );
}

async function openMenu(user: ReturnType<typeof userEvent.setup>, id: string) {
  await user.click(screen.getByRole("button", { name: `Actions for ${id}` }));
  return screen.getAllByRole("menuitem").map((item) => item.textContent);
}

beforeEach(() => {
  toasts.success.mockReset();
  toasts.error.mockReset();
  caps.value = mockCapabilities(ADMIN);
  list.credentials = [rule("anthropic")];
  list.loading = false;
  list.error = undefined;
  list.unavailable = false;
  list.refetch = vi.fn();
  versions.versions = VERSIONS;
  versions.loading = false;
  versions.error = undefined;
  roster.members = [{ userId: "usr-admin", email: "ada@example.com" }];
  roster.loading = false;
  writes.createCredential = vi.fn().mockResolvedValue(null);
  writes.updateCredential = vi.fn().mockResolvedValue(null);
  writes.deleteCredential = vi.fn().mockResolvedValue(null);
  writes.restoreCredential = vi.fn().mockResolvedValue(null);
});

describe("SandboxGroupCredentialsPage: the page (w6/m1161 t002)", () => {
  it("draws Render's header, Rules and each rule's row, with no Manage secrets", () => {
    list.credentials = [
      rule("anthropic"),
      rule("internal", {
        domain: "api.example.com",
        enabled: false,
        methods: [],
        paths: [],
      }),
      rule("gh", { domain: "api.github.com" }),
      rule("bex", { domain: "api.bex.co" }),
    ];
    renderPage();
    const heading = screen.getByRole("heading", {
      level: 2,
      name: "Credential Brokering",
    });
    const header = heading.closest("[data-skeleton-region]") as HTMLElement;
    expect(header).toHaveTextContent(
      "Keep secrets safe. Credential brokering adds credentials to matching outbound requests from every sandbox in this group, so your sandbox code never sees them.",
    );
    // Add rule sits in the page header, beside the title and the sentence.
    expect(
      within(header).getByRole("button", { name: "Add rule" }),
    ).toBeEnabled();
    expect(screen.getByRole("heading", { name: "Rules" })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Manage secrets" })).toBeNull();
    expect(screen.queryByText("Manage secrets")).toBeNull();

    // The id, the host and Disabled on one line, methods · paths under them.
    const first = screen.getByRole("button", { name: /^anthropic/ });
    const [line, rules] = [
      ...first.querySelectorAll(":scope > span:last-child > span"),
    ];
    expect(line).toHaveTextContent(/^anthropicapi\.anthropic\.com$/);
    expect(rules).toHaveTextContent("POST · /v1/messages");
    expect(rules).not.toHaveClass("font-mono");
    expect(within(first).queryByText("Disabled")).toBeNull();
    const second = screen.getByRole("button", { name: /^internal/ });
    expect(second).toHaveTextContent("All methods · All paths");
    expect(
      within(second).getByText("Disabled").closest("span:not([data-slot])"),
    ).toHaveTextContent(/^internalapi\.example\.comDisabled$/);
    // The provider tile: Anthropic's initial, Custom's shield, GH for GitHub
    // (not Google's G) and bex's own mark for its API.
    expect(first.querySelector("span[aria-hidden]")).toHaveTextContent("A");
    expect(second.querySelector("span[aria-hidden] svg")).not.toBeNull();
    expect(
      screen
        .getByRole("button", { name: /^gh/ })
        .querySelector("span[aria-hidden]"),
    ).toHaveTextContent(/^GH$/);
    expect(
      screen
        .getByRole("button", { name: /^bex/ })
        .querySelector("span[aria-hidden] img"),
    ).toHaveAttribute("src", "/logo.webp");
  });

  it("offers Render's three actions in Render's order to an Admin", async () => {
    const user = userEvent.setup();
    renderPage();
    expect(await openMenu(user, "anthropic")).toEqual([
      "Version history",
      "Edit credential",
      "Delete credential",
    ]);
  });

  it("disables Add rule at 25 rules with Render's reason, and not at 24", () => {
    list.credentials = Array.from({ length: 24 }, (_, i) => rule(`r${i}`));
    const { unmount } = renderPage();
    expect(screen.getByRole("button", { name: "Add rule" })).toBeEnabled();
    expect(
      screen.queryByText("This group has reached the limit of 25 rules."),
    ).toBeNull();
    unmount();

    list.credentials = Array.from({ length: 25 }, (_, i) => rule(`r${i}`));
    renderPage();
    expect(screen.getByRole("button", { name: "Add rule" })).toBeDisabled();
    expect(
      screen.getByText("This group has reached the limit of 25 rules."),
    ).toBeInTheDocument();
  });

  it("gives a Developer Add rule and Edit but no Delete, and a Viewer history only", async () => {
    const user = userEvent.setup();
    caps.value = mockCapabilities(DEVELOPER);
    const { unmount } = renderPage();
    // Render's create needs no Admin since 2026-12-22 (w6/332).
    expect(screen.getByRole("button", { name: "Add rule" })).toBeEnabled();
    expect(await openMenu(user, "anthropic")).toEqual([
      "Version history",
      "Edit credential",
    ]);
    await user.keyboard("{Escape}");
    // The row opens Edit, titled with its first step, for a caller who may
    // edit the configuration.
    await user.click(screen.getByRole("button", { name: /^anthropic/ }));
    expect(screen.getByRole("dialog", { name: "Basics" })).toBeInTheDocument();
    unmount();

    caps.value = mockCapabilities(VIEWER);
    renderPage();
    expect(screen.queryByRole("button", { name: "Add rule" })).toBeNull();
    expect(await openMenu(user, "anthropic")).toEqual(["Version history"]);
    await user.keyboard("{Escape}");
    // ...and its version history for anyone else.
    await user.click(screen.getByRole("button", { name: /^anthropic/ }));
    expect(
      screen.getByRole("dialog", { name: "History for anthropic" }),
    ).toBeInTheDocument();
  });

  it("shows Render's empty state for each kind of caller", () => {
    list.credentials = [];
    const { unmount } = renderPage();
    expect(screen.getByText("No rules yet")).toBeInTheDocument();
    expect(
      screen.getByText(
        "Add a rule to choose which outbound requests receive a credential.",
      ),
    ).toBeInTheDocument();
    unmount();
    caps.value = mockCapabilities(DEVELOPER);
    const developer = renderPage();
    expect(
      screen.getByText(
        "Add a rule to choose which outbound requests receive a credential.",
      ),
    ).toBeInTheDocument();
    developer.unmount();
    caps.value = mockCapabilities(VIEWER);
    renderPage();
    expect(
      screen.getByText(
        "Ask a workspace admin to add a rule for this sandbox group.",
      ),
    ).toBeInTheDocument();
  });

  it("shows a failed read with Try again, and no rules to someone who may not read them", async () => {
    const user = userEvent.setup();
    list.credentials = [];
    list.error = new Error("boom");
    const { unmount } = renderPage();
    expect(screen.getByRole("alert")).toHaveTextContent(
      "Could not load credentials.",
    );
    await user.click(screen.getByRole("button", { name: "Try again" }));
    expect(list.refetch).toHaveBeenCalled();
    unmount();

    caps.value = mockCapabilities({ ...VIEWER, canView: false });
    renderPage();
    expect(
      screen.getByText(
        "You do not have permission to view credentials for this sandbox group.",
      ),
    ).toBeInTheDocument();
    expect(screen.queryByRole("heading", { name: "Rules" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Add rule" })).toBeNull();
  });

  it("deletes a rule once its id is typed, then toasts it and reads the list again", async () => {
    const user = userEvent.setup();
    renderPage();
    await openMenu(user, "anthropic");
    await user.click(
      screen.getByRole("menuitem", { name: "Delete credential" }),
    );
    const confirm = screen.getByRole("alertdialog", {
      name: "Delete credential?",
    });
    expect(confirm).toHaveTextContent(
      "Matching requests will no longer receive this credential. Its retained versions will also be deleted.",
    );
    // Confirmed by the credential id, as Render's sudoCommand is.
    const field = within(confirm).getByLabelText("To continue, type anthropic");
    const button = within(confirm).getByRole("button", {
      name: "Delete credential",
    });
    expect(button).toBeDisabled();
    await user.type(field, "anthropi");
    expect(button).toBeDisabled();
    await user.type(field, "c");
    await user.click(button);
    expect(writes.deleteCredential).toHaveBeenCalledWith("anthropic");
    await waitFor(() =>
      expect(toasts.success).toHaveBeenCalledWith("Credential deleted."),
    );
    expect(list.refetch).toHaveBeenCalled();
    expect(screen.queryByRole("alertdialog")).toBeNull();
    // Nothing is said in the page.
    expect(screen.queryByRole("status")).toBeNull();
  });

  it("toasts a failed delete and keeps its confirmation open", async () => {
    const user = userEvent.setup();
    writes.deleteCredential = vi
      .fn()
      .mockResolvedValue("Could not delete the credential. Try again.");
    renderPage();
    await openMenu(user, "anthropic");
    await user.click(
      screen.getByRole("menuitem", { name: "Delete credential" }),
    );
    const confirm = screen.getByRole("alertdialog");
    await user.type(within(confirm).getByRole("textbox"), "anthropic");
    await user.click(
      within(confirm).getByRole("button", { name: "Delete credential" }),
    );
    await waitFor(() =>
      expect(toasts.error).toHaveBeenCalledWith(
        "Could not delete the credential. Try again.",
      ),
    );
    expect(toasts.success).not.toHaveBeenCalled();
    expect(
      screen.getByRole("alertdialog", { name: "Delete credential?" }),
    ).toBeInTheDocument();
    expect(list.refetch).not.toHaveBeenCalled();
  });
});

describe("SandboxGroupCredentialsPage: the rule dialog (w6/m1161 t003)", () => {
  it("holds Render's six presets in its order, bex's own API first", () => {
    expect(
      CREDENTIAL_PRESETS.map((p) => [
        p.label,
        p.id === "custom" ? "" : p.id,
        p.domain,
        p.header,
        p.template,
        p.keys?.url,
      ]),
    ).toEqual([
      [
        "bex API",
        "bex",
        "api.bex.co",
        "Authorization",
        "Bearer ${SECRET}",
        "/settings#api-keys",
      ],
      [
        "ChatGPT",
        "openai",
        "api.openai.com",
        "Authorization",
        "Bearer ${SECRET}",
        "https://platform.openai.com/api-keys",
      ],
      [
        "Google",
        "google",
        "generativelanguage.googleapis.com",
        "x-goog-api-key",
        "${SECRET}",
        "https://aistudio.google.com/app/apikey",
      ],
      [
        "Anthropic",
        "anthropic",
        "api.anthropic.com",
        "x-api-key",
        "${SECRET}",
        "https://platform.claude.com/settings/keys",
      ],
      [
        "GitHub",
        "github",
        "api.github.com",
        "Authorization",
        "Bearer ${SECRET}",
        "https://github.com/settings/tokens",
      ],
      ["Custom", "", "", "Authorization", "${SECRET}", undefined],
    ]);
  });

  it.each([
    ["/users/*/repos", true],
    ["/v1/**", true],
    ["/", true],
    ["/users/**/repos", true],
    ["/users/a*", false],
    ["/v1/*x", false],
    ["//v1", false],
    ["/v1?x=1", false],
    ["/v1/%2F", false],
    ["v1", false],
  ])("checks the path %s as Render does (%s)", (path, ok) => {
    expect(isValidCredentialPaths(path)).toBe(ok);
  });

  it("creates a rule from the Anthropic preset through each step's header, with wildcard paths", async () => {
    const user = userEvent.setup();
    list.credentials = [];
    renderPage();
    await user.click(screen.getByRole("button", { name: "Add rule" }));
    const dialog = screen.getByRole("dialog", { name: "New rule" });
    expect(dialog).toHaveTextContent("What kind of credential is this?");
    const presets = [
      "bex API",
      "ChatGPT",
      "Google",
      "Anthropic",
      "GitHub",
      "Custom",
    ].map((name) => within(dialog).getByRole("button", { name }));
    for (let i = 1; i < presets.length; i++) {
      expect(
        presets[i - 1].compareDocumentPosition(presets[i]) &
          Node.DOCUMENT_POSITION_FOLLOWING,
      ).toBeTruthy();
    }
    await user.click(within(dialog).getByRole("button", { name: "Anthropic" }));

    // The dialog's header is the step's: Set up <preset>, with the link to
    // where the provider's keys are made.
    expect(screen.getByRole("dialog", { name: "Set up Anthropic" })).toBe(
      dialog,
    );
    expect(dialog).toHaveTextContent(
      "Go to the Claude Console and create an API key. Share it here.",
    );
    expect(
      within(dialog).getByRole("link", { name: "Claude Console" }),
    ).toHaveAttribute("href", "https://platform.claude.com/settings/keys");
    expect(within(dialog).getByLabelText("Credential ID")).toHaveValue(
      "anthropic",
    );
    // Basics has no Enabled checkbox: a new rule is created enabled.
    expect(within(dialog).queryByRole("checkbox")).toBeNull();
    const secret = within(dialog).getByLabelText("Secret value");
    expect(secret).toHaveAttribute("type", "password");
    await user.type(secret, "sk-ant-secret");
    await user.click(within(dialog).getByRole("button", { name: "Continue" }));

    expect(screen.getByRole("dialog", { name: "Traffic Matching" })).toBe(
      dialog,
    );
    expect(dialog).toHaveTextContent(
      "Choose the requests that should receive credentials.",
    );
    expect(within(dialog).getByLabelText("Host name")).toHaveValue(
      "api.anthropic.com",
    );
    expect(
      within(dialog).getByRole("heading", { name: "Additional conditions" }),
    ).toBeInTheDocument();
    expect(
      within(dialog).getByRole("checkbox", { name: "All methods" }),
    ).toBeChecked();
    await user.click(within(dialog).getByRole("checkbox", { name: "POST" }));
    await user.click(within(dialog).getByRole("checkbox", { name: "GET" }));
    expect(dialog).toHaveTextContent(
      "One path per line. Leave blank to allow all paths.",
    );
    await user.type(
      within(dialog).getByLabelText("Paths"),
      "/users/*/repos{Enter}/v1/**",
    );
    await user.click(within(dialog).getByRole("button", { name: "Continue" }));

    expect(screen.getByRole("dialog", { name: "Credential Injection" })).toBe(
      dialog,
    );
    const values = within(dialog).getByRole("group", { name: "Values" });
    expect(values).toHaveTextContent(
      "Use ${SECRET} where the secret goes, for example Bearer ${SECRET}.",
    );
    // Type, name and template on one row, with hidden labels; no Advanced.
    expect(
      within(values).getByRole("combobox", { name: "Injection type" }),
    ).toBeInTheDocument();
    expect(within(values).getByLabelText("Header name")).toHaveAttribute(
      "placeholder",
      "Header name",
    );
    expect(within(values).getByLabelText("Header name")).toHaveValue(
      "x-api-key",
    );
    expect(within(values).getByLabelText("Value template")).toHaveValue(
      "${SECRET}",
    );
    expect(
      within(dialog).queryByRole("button", { name: "Advanced" }),
    ).toBeNull();
    await user.click(within(dialog).getByRole("button", { name: "Continue" }));

    expect(screen.getByRole("dialog", { name: "Summary" })).toBe(dialog);
    const sections = within(dialog)
      .getAllByRole("heading", { level: 3 })
      .map((h) => h.textContent);
    expect(sections).toEqual([
      "Requests matching",
      "Additional conditions",
      "Values",
    ]);
    expect(
      within(dialog)
        .getAllByRole("term")
        .map((term) => term.textContent),
    ).toEqual(["Host name", "Methods", "Paths", "Header"]);
    // Methods keep Render's order, whatever order they were ticked in.
    expect(
      within(dialog)
        .getAllByRole("definition")
        .map((d) => d.textContent),
    ).toEqual([
      "api.anthropic.com",
      "GET, POST",
      "/users/*/repos, /v1/**",
      "x-api-key: ${SECRET}",
    ]);
    expect(dialog).not.toHaveTextContent("sk-ant-secret");
    await user.click(
      within(dialog).getByRole("button", {
        name: "Edit additional conditions",
      }),
    );
    expect(screen.getByRole("dialog", { name: "Traffic Matching" })).toBe(
      dialog,
    );
    await user.click(within(dialog).getByRole("button", { name: "Continue" }));
    await user.click(within(dialog).getByRole("button", { name: "Continue" }));
    expect(
      within(dialog).getByRole("button", { name: "Edit requests matching" }),
    ).toHaveTextContent("Edit");
    expect(
      within(dialog).getByRole("button", { name: "Edit values" }),
    ).toHaveTextContent("Edit");
    await user.click(
      within(dialog).getByRole("button", { name: "Create rule" }),
    );

    expect(writes.createCredential).toHaveBeenCalledWith({
      id: "anthropic",
      domain: "api.anthropic.com",
      value: "sk-ant-secret",
      enabled: true,
      methods: ["GET", "POST"],
      paths: ["/users/*/repos", "/v1/**"],
      injection: { type: "header", name: "x-api-key", template: "${SECRET}" },
    });
    await waitFor(() =>
      expect(toasts.success).toHaveBeenCalledWith("Credential saved."),
    );
    expect(list.refetch).toHaveBeenCalled();
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(screen.queryByRole("status")).toBeNull();
  });

  it("links bex's own API keys from the bex API preset", async () => {
    const user = userEvent.setup();
    renderPage();
    await user.click(screen.getByRole("button", { name: "Add rule" }));
    await user.click(screen.getByRole("button", { name: "bex API" }));
    const dialog = screen.getByRole("dialog", { name: "Set up bex API" });
    expect(dialog).toHaveTextContent(
      "Go to the bex account settings and create an API key. Share it here.",
    );
    expect(
      within(dialog).getByRole("link", { name: "bex account settings" }),
    ).toHaveAttribute("href", "/settings#api-keys");
    expect(within(dialog).getByLabelText("Credential ID")).toHaveValue("bex");
  });

  it("explains wildcard paths in Path examples", async () => {
    const user = userEvent.setup();
    renderPage();
    await user.click(screen.getByRole("button", { name: "Add rule" }));
    await user.click(screen.getByRole("button", { name: "Custom" }));
    await user.type(screen.getByLabelText("Credential ID"), "stripe");
    await user.click(screen.getByRole("button", { name: "Continue" }));
    await user.click(screen.getByRole("button", { name: "Path examples" }));
    const examples = await screen.findByRole("dialog", {
      name: "Path examples",
    });
    expect(examples).toHaveTextContent(
      "A path can use wildcards to match one or more segments of the request path.",
    );
    expect(
      within(examples)
        .getAllByRole("row")
        .map((row) => row.textContent),
    ).toEqual([
      "PathDescription",
      "/userMatches requests to exactly the path /user.",
      "/users/*/reposMatches requests with exactly one segment between /users and /repos (e.g., /users/example/repos).",
      "/users/**/reposMatches requests with one or more segments between /users and /repos.",
    ]);
  });

  it("starts Custom empty and holds each step on Render's checks", async () => {
    const user = userEvent.setup();
    renderPage();
    await user.click(screen.getByRole("button", { name: "Add rule" }));
    const dialog = screen.getByRole("dialog");
    await user.click(within(dialog).getByRole("button", { name: "Custom" }));
    expect(screen.getByRole("dialog", { name: "Set up credential" })).toBe(
      dialog,
    );
    // Custom has no keys link: Basics' own sentence.
    expect(dialog).toHaveTextContent(
      "Name your credential and add its secret value.",
    );
    expect(within(dialog).queryByRole("link")).toBeNull();
    expect(within(dialog).getByLabelText("Credential ID")).toHaveValue("");

    // Continue goes to the first wrong field, which alone says why: an alert
    // would say it a second time (w3-routine/392).
    const expectWrong = (label: string, says: string) => {
      const field = within(dialog).getByLabelText(label);
      expect(field).toBeInvalid();
      expect(field).toHaveAccessibleDescription(says);
    };
    const expectNoAlert = () =>
      expect(within(dialog).queryByRole("alert")).toBeNull();
    await user.click(within(dialog).getByRole("button", { name: "Continue" }));
    expectWrong("Credential ID", "Required");
    expectNoAlert();
    expect(within(dialog).getByLabelText("Credential ID")).toHaveFocus();
    await user.type(
      within(dialog).getByLabelText("Credential ID"),
      "rnd-key{Enter}",
    );
    expectWrong(
      "Credential ID",
      "Use URL-safe characters; IDs cannot start with rnd-.",
    );
    // Enter in that very field moves no focus, so the message is an alert.
    expect(within(dialog).getByRole("alert")).toHaveTextContent(
      "Use URL-safe characters; IDs cannot start with rnd-.",
    );
    expect(within(dialog).getByLabelText("Credential ID")).toHaveFocus();
    await user.clear(within(dialog).getByLabelText("Credential ID"));
    await user.type(within(dialog).getByLabelText("Credential ID"), "stripe");
    await user.click(within(dialog).getByRole("button", { name: "Continue" }));

    const host = within(dialog).getByLabelText("Host name");
    expect(host).toHaveValue("");
    await user.type(host, "https://api.stripe.com");
    // A wildcard is a whole segment: Render's check refuses a partial one.
    await user.type(
      within(dialog).getByLabelText("Paths"),
      "/v1/**{Enter}/users/a*",
    );
    await user.click(within(dialog).getByRole("button", { name: "Continue" }));
    expectWrong(
      "Host name",
      "Enter a hostname without a scheme, port, or wildcard.",
    );
    expectWrong(
      "Paths",
      "Use paths starting with /, with wildcards to match one or more segments of the request path",
    );
    expectNoAlert();
    expect(host).toHaveFocus();
    expect(screen.getByRole("dialog", { name: "Traffic Matching" })).toBe(
      dialog,
    );

    await user.clear(host);
    await user.type(host, "api.stripe.com");
    expect(host).toBeValid();
    expect(host).not.toHaveAccessibleDescription();
    await user.clear(within(dialog).getByLabelText("Paths"));
    await user.click(within(dialog).getByRole("button", { name: "Continue" }));

    // The template sits in the Values row: a second substitution is refused.
    const template = within(dialog).getByLabelText("Value template");
    await user.clear(template);
    // user-event reads "{{" as a literal "{".
    await user.type(template, "Bearer ${{SECRET} ${{OTHER}");
    await user.clear(within(dialog).getByLabelText("Header name"));
    await user.click(within(dialog).getByRole("button", { name: "Continue" }));
    expectWrong("Header name", "Required");
    expectWrong(
      "Value template",
      "Include ${SECRET} at most five times, without other substitutions.",
    );
    expectNoAlert();
    expect(within(dialog).getByLabelText("Header name")).toHaveFocus();
    expect(writes.createCredential).not.toHaveBeenCalled();

    // Back walks the steps to the presets.
    await user.click(within(dialog).getByRole("button", { name: "Back" }));
    expect(screen.getByRole("dialog", { name: "Traffic Matching" })).toBe(
      dialog,
    );
  });

  it("creates a rule with an empty secret value, as Render allows (w6/253)", async () => {
    const user = userEvent.setup();
    renderPage();
    await user.click(screen.getByRole("button", { name: "Add rule" }));
    const dialog = screen.getByRole("dialog");
    await user.click(within(dialog).getByRole("button", { name: "Custom" }));
    expect(dialog).toHaveTextContent(
      "Values are write-only and cannot be retrieved. An empty value is allowed.",
    );
    await user.type(within(dialog).getByLabelText("Credential ID"), "no-key");
    expect(within(dialog).getByLabelText("Secret value")).toHaveValue("");
    await user.click(within(dialog).getByRole("button", { name: "Continue" }));
    await user.type(
      within(dialog).getByLabelText("Host name"),
      "api.example.com",
    );
    await user.click(within(dialog).getByRole("button", { name: "Continue" }));
    await user.click(within(dialog).getByRole("button", { name: "Continue" }));
    await user.click(
      within(dialog).getByRole("button", { name: "Create rule" }),
    );
    expect(writes.createCredential).toHaveBeenCalledWith(
      expect.objectContaining({ id: "no-key", value: "" }),
    );
  });

  it("sends Basic auth without a name, and shows the server's refusal in the dialog", async () => {
    const user = userEvent.setup();
    writes.createCredential = vi
      .fn()
      .mockResolvedValue(
        "For basic injection, the value must have the form username:password",
      );
    renderPage();
    await user.click(screen.getByRole("button", { name: "Add rule" }));
    const dialog = screen.getByRole("dialog");
    await user.click(within(dialog).getByRole("button", { name: "Custom" }));
    await user.type(within(dialog).getByLabelText("Credential ID"), "registry");
    await user.type(within(dialog).getByLabelText("Secret value"), "nocolon");
    await user.click(within(dialog).getByRole("button", { name: "Continue" }));
    await user.type(
      within(dialog).getByLabelText("Host name"),
      "registry.example.com",
    );
    await user.click(within(dialog).getByRole("button", { name: "Continue" }));
    await user.click(
      within(dialog).getByRole("combobox", { name: "Injection type" }),
    );
    await user.click(await screen.findByRole("option", { name: "Basic auth" }));
    expect(within(dialog).queryByLabelText("Header name")).toBeNull();
    // The template takes the name's column too.
    expect(
      within(dialog).getByLabelText("Value template").parentElement,
    ).toHaveClass("col-span-2");
    await user.click(within(dialog).getByRole("button", { name: "Continue" }));
    expect(
      within(dialog)
        .getAllByRole("term")
        .map((term) => term.textContent)
        .at(-1),
    ).toBe("Basic auth");
    expect(
      within(dialog)
        .getAllByRole("definition")
        .map((d) => d.textContent)
        .at(-1),
    ).toBe("${SECRET}");
    await user.click(
      within(dialog).getByRole("button", { name: "Create rule" }),
    );

    expect(writes.createCredential).toHaveBeenCalledWith(
      expect.objectContaining({
        id: "registry",
        injection: { type: "basic", template: "${SECRET}" },
      }),
    );
    expect(await within(dialog).findByRole("alert")).toHaveTextContent(
      "For basic injection, the value must have the form username:password",
    );
    expect(toasts.success).not.toHaveBeenCalled();
  });

  it("asks before discarding a changed rule", async () => {
    const user = userEvent.setup();
    renderPage();
    await user.click(screen.getByRole("button", { name: "Add rule" }));
    await user.click(screen.getByRole("button", { name: "ChatGPT" }));
    await user.keyboard("{Escape}");
    const ask = screen.getByRole("alertdialog", {
      name: "Discard unsaved changes?",
    });
    await user.click(within(ask).getByRole("button", { name: "Keep editing" }));
    expect(
      screen.getByRole("dialog", { name: "Set up ChatGPT" }),
    ).toBeInTheDocument();
    await user.keyboard("{Escape}");
    await user.click(
      within(screen.getByRole("alertdialog")).getByRole("button", {
        name: "Discard",
      }),
    );
    expect(screen.queryByRole("dialog")).toBeNull();
  });
});

describe("SandboxGroupCredentialsPage: Edit credential (w6/m1161 t003)", () => {
  async function openEdit(user: ReturnType<typeof userEvent.setup>) {
    await openMenu(user, "anthropic");
    await user.click(screen.getByRole("menuitem", { name: "Edit credential" }));
    // Editing has no "Edit <id>" title: the header is the step's.
    return screen.getByRole("dialog", { name: "Basics" });
  }

  it("shows the rule's host in the side panel and each step's name in the header", async () => {
    const user = userEvent.setup();
    renderPage();
    const dialog = await openEdit(user);
    expect(dialog).toHaveTextContent(
      "Name your credential and add its secret value.",
    );
    expect(dialog.querySelector("aside")).toHaveTextContent(
      /^Aapi\.anthropic\.com/,
    );
    await user.click(
      within(dialog).getByRole("button", { name: "Credential Injection" }),
    );
    expect(screen.getByRole("dialog", { name: "Credential Injection" })).toBe(
      dialog,
    );
  });

  it("sends only the methods when only the methods changed", async () => {
    const user = userEvent.setup();
    renderPage();
    const dialog = await openEdit(user);
    await user.click(
      within(dialog).getByRole("button", { name: "Traffic Matching" }),
    );
    await user.click(within(dialog).getByRole("checkbox", { name: "GET" }));
    await user.click(within(dialog).getByRole("button", { name: "Save" }));
    expect(writes.updateCredential).toHaveBeenCalledWith("anthropic", {
      methods: ["GET", "POST"],
    });
    await waitFor(() =>
      expect(toasts.success).toHaveBeenCalledWith("Credential saved."),
    );
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("closes without a request when the changes come to nothing", async () => {
    const user = userEvent.setup();
    renderPage();
    const dialog = await openEdit(user);
    await user.click(
      within(dialog).getByRole("button", { name: "Traffic Matching" }),
    );
    // A blank line is dropped, so the paths sent would be the same.
    await user.type(within(dialog).getByLabelText("Paths"), "{Enter}");
    await user.click(within(dialog).getByRole("button", { name: "Save" }));
    expect(writes.updateCredential).not.toHaveBeenCalled();
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(toasts.success).not.toHaveBeenCalled();
  });

  it("lets a Developer change only the configuration, never the domain or secret", async () => {
    const user = userEvent.setup();
    caps.value = mockCapabilities(DEVELOPER);
    renderPage();
    const dialog = await openEdit(user);
    expect(within(dialog).getByLabelText("Credential ID")).toHaveAttribute(
      "readonly",
    );
    expect(within(dialog).queryByLabelText("Secret value")).toBeNull();
    expect(
      within(dialog).queryByRole("checkbox", { name: "Replace secret value" }),
    ).toBeNull();
    expect(within(dialog).getByRole("button", { name: "Save" })).toBeDisabled();

    await user.click(
      within(dialog).getByRole("button", { name: "Traffic Matching" }),
    );
    expect(within(dialog).getByLabelText("Host name")).toHaveAttribute(
      "readonly",
    );
    expect(dialog).toHaveTextContent(
      "Changing the domain requires permission to manage secrets.",
    );
    await user.click(within(dialog).getByRole("checkbox", { name: "GET" }));
    await user.click(within(dialog).getByRole("switch", { name: "Enabled" }));
    await user.click(
      within(dialog).getByRole("button", { name: "Credential Injection" }),
    );
    expect(dialog).toHaveTextContent("Current secret value");
    const name = within(dialog).getByLabelText("Header name");
    await user.clear(name);
    await user.type(name, "x-goog-api-key");
    await user.click(within(dialog).getByRole("button", { name: "Save" }));

    expect(writes.updateCredential).toHaveBeenCalledWith("anthropic", {
      enabled: false,
      methods: ["GET", "POST"],
      injection: {
        type: "header",
        name: "x-goog-api-key",
        template: "${SECRET}",
      },
    });
  });

  it("lets a Developer create a rule with its own host and secret", async () => {
    const user = userEvent.setup();
    caps.value = mockCapabilities(DEVELOPER);
    list.credentials = [];
    renderPage();
    await user.click(screen.getByRole("button", { name: "Add rule" }));
    const dialog = screen.getByRole("dialog", { name: "New rule" });
    await user.click(within(dialog).getByRole("button", { name: "Custom" }));
    await user.type(within(dialog).getByLabelText("Credential ID"), "stripe");
    await user.type(within(dialog).getByLabelText("Secret value"), "sk-dev");
    await user.click(within(dialog).getByRole("button", { name: "Continue" }));
    const host = within(dialog).getByLabelText("Host name");
    expect(host).not.toHaveAttribute("readonly");
    expect(dialog).toHaveTextContent(
      "Exact public hostname, without a scheme, port, or wildcard.",
    );
    await user.type(host, "api.stripe.com");
    await user.click(within(dialog).getByRole("button", { name: "Continue" }));
    await user.click(within(dialog).getByRole("button", { name: "Continue" }));
    await user.click(
      within(dialog).getByRole("button", { name: "Create rule" }),
    );

    expect(writes.createCredential).toHaveBeenCalledWith({
      id: "stripe",
      domain: "api.stripe.com",
      value: "sk-dev",
      enabled: true,
      methods: [],
      paths: [],
      injection: {
        type: "header",
        name: "Authorization",
        template: "${SECRET}",
      },
    });
  });

  it("lets an Admin change the domain and replace the secret, sending only those", async () => {
    const user = userEvent.setup();
    renderPage();
    const dialog = await openEdit(user);
    expect(within(dialog).queryByLabelText("Secret value")).toBeNull();
    await user.click(
      within(dialog).getByRole("checkbox", { name: "Replace secret value" }),
    );
    await user.type(within(dialog).getByLabelText("Secret value"), "sk-new");
    await user.click(
      within(dialog).getByRole("button", { name: "Traffic Matching" }),
    );
    const host = within(dialog).getByLabelText("Host name");
    expect(host).not.toHaveAttribute("readonly");
    await user.clear(host);
    await user.type(host, "api2.anthropic.com");
    await user.click(within(dialog).getByRole("button", { name: "Save" }));
    expect(writes.updateCredential).toHaveBeenCalledWith("anthropic", {
      domain: "api2.anthropic.com",
      value: "sk-new",
    });
  });

  it("lets an Admin replace the secret with an empty value", async () => {
    const user = userEvent.setup();
    renderPage();
    const dialog = await openEdit(user);
    await user.click(
      within(dialog).getByRole("checkbox", { name: "Replace secret value" }),
    );
    expect(within(dialog).getByLabelText("Secret value")).toHaveValue("");
    await user.click(within(dialog).getByRole("button", { name: "Save" }));
    expect(writes.updateCredential).toHaveBeenCalledWith("anthropic", {
      value: "",
    });
  });

  it("passes paths it would refuse when the edit leaves them as they were", async () => {
    const user = userEvent.setup();
    // A rule written on REST or MCP with a path the dashboard's check refuses.
    list.credentials = [rule("anthropic", { paths: ["/v1/%2A"] })];
    renderPage();
    const dialog = await openEdit(user);
    await user.click(
      within(dialog).getByRole("button", { name: "Traffic Matching" }),
    );
    await user.click(within(dialog).getByRole("checkbox", { name: "GET" }));
    await user.click(within(dialog).getByRole("button", { name: "Save" }));
    expect(writes.updateCredential).toHaveBeenCalledWith("anthropic", {
      methods: ["GET", "POST"],
    });
  });

  it("opens the step of the first field that fails on Save", async () => {
    const user = userEvent.setup();
    renderPage();
    const dialog = await openEdit(user);
    await user.click(
      within(dialog).getByRole("button", { name: "Traffic Matching" }),
    );
    await user.type(within(dialog).getByLabelText("Paths"), "{Enter}/v1/a*");
    await user.click(
      within(dialog).getByRole("button", { name: "Credential Injection" }),
    );
    await user.click(within(dialog).getByRole("button", { name: "Save" }));
    const paths = within(dialog).getByLabelText("Paths");
    expect(paths).toHaveFocus();
    expect(paths).toHaveAccessibleDescription(
      "Use paths starting with /, with wildcards to match one or more segments of the request path",
    );
    expect(writes.updateCredential).not.toHaveBeenCalled();
  });
});

describe("SandboxGroupCredentialsPage: version history and restore (w6/m1161 t004)", () => {
  async function openHistory(user: ReturnType<typeof userEvent.setup>) {
    await openMenu(user, "anthropic");
    await user.click(screen.getByRole("menuitem", { name: "Version history" }));
    return screen.getByRole("dialog", { name: "History for anthropic" });
  }

  const authoredBy = (...authors: string[]) =>
    authors.map((updatedBy, i) => ({ ...VERSIONS[1], id: i + 1, updatedBy }));
  const lineOf = (sheet: HTMLElement, version: number) =>
    sheet.querySelector(`[data-version="${version}"] p`);

  it("lists the versions with Render's words and restores one after Restore version N?", async () => {
    const user = userEvent.setup();
    list.credentials = [rule("anthropic", { paths: ["/v1/**", "/v2"] })];
    renderPage();
    const sheet = await openHistory(user);
    expect(sheet).toHaveTextContent(
      "Credential configuration and version history. Secret values are never displayed.",
    );
    // Render's rows since 2026-12-22, in its order and words.
    expect(
      within(sheet)
        .getAllByRole("term")
        .map((term) => term.textContent),
    ).toEqual(["Host name", "Methods", "Paths", "Injection", "Value template"]);
    const values = within(sheet).getAllByRole("definition");
    expect(values.map((d) => d.textContent)).toEqual([
      "api.anthropic.com",
      "POST",
      "/v1/**, /v2",
      "Header · x-api-key",
      "${SECRET}",
    ]);
    expect(values[4]).toHaveClass("font-mono");
    expect(sheet).toHaveTextContent("Version 2 (current)");
    expect(sheet).toHaveTextContent("Restored from version 1");
    expect(sheet).toHaveTextContent(`Fingerprint: ${"cd".repeat(32)}`);
    // The current version has no Restore.
    expect(
      within(sheet).queryByRole("button", { name: "Restore version 2" }),
    ).toBeNull();
    await user.click(
      within(sheet).getByRole("button", { name: "Restore version 1" }),
    );

    const confirm = screen.getByRole("alertdialog", {
      name: "Restore version 1?",
    });
    expect(confirm).toHaveTextContent(
      "This replaces the current configuration and secret for anthropic. Matching requests will use the restored credential.",
    );
    expect(within(confirm).queryByRole("textbox")).toBeNull();
    await user.click(
      within(confirm).getByRole("button", { name: "Restore version" }),
    );

    expect(writes.restoreCredential).toHaveBeenCalledWith("anthropic", 1);
    await waitFor(() =>
      expect(toasts.success).toHaveBeenCalledWith(
        "Credential version restored.",
      ),
    );
    expect(list.refetch).toHaveBeenCalled();
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("names a version's author by email, and one who has left by id (w3-routine/374)", async () => {
    versions.versions = authoredBy("usr-admin", "usr-gone");
    renderPage();
    const sheet = await openHistory(userEvent.setup());
    expect(lineOf(sheet, 1)).toHaveTextContent(/2026.* · ada@example\.com$/);
    expect(lineOf(sheet, 2)).toHaveTextContent(/2026.* · usr-gone$/);
    expect(sheet).not.toHaveTextContent("usr-admin");
  });

  it("holds the author's place while the member list loads", async () => {
    roster.members = [];
    roster.loading = true;
    renderPage();
    const sheet = await openHistory(userEvent.setup());
    expect(lineOf(sheet, 1)).toHaveTextContent(/2026.* · …$/);
  });

  it("says in the reader's language that the author is not known", async () => {
    versions.versions = authoredBy("unknown");
    // Not a question for the member list: it reads so from first paint.
    roster.loading = true;
    renderPage();
    const sheet = await openHistory(userEvent.setup());
    expect(lineOf(sheet, 1)).toHaveTextContent(/2026.* · Unknown$/);
    await act(() => i18n.changeLanguage("zh"));
    try {
      expect(lineOf(sheet, 1)).toHaveTextContent(/2026.* · 未知$/);
    } finally {
      await act(() => i18n.changeLanguage("en"));
    }
  });

  it("reads All methods and All paths for a rule with neither", async () => {
    const user = userEvent.setup();
    list.credentials = [rule("anthropic", { methods: [], paths: [] })];
    renderPage();
    const sheet = await openHistory(user);
    expect(
      within(sheet)
        .getAllByRole("definition")
        .slice(1, 3)
        .map((d) => d.textContent),
    ).toEqual(["All methods", "All paths"]);
  });

  it("keeps a failed restore in its confirmation", async () => {
    const user = userEvent.setup();
    writes.restoreCredential = vi
      .fn()
      .mockResolvedValue("That credential version is no longer retained.");
    renderPage();
    const sheet = await openHistory(user);
    await user.click(
      within(sheet).getByRole("button", { name: "Restore version 1" }),
    );
    const confirm = screen.getByRole("alertdialog");
    await user.click(
      within(confirm).getByRole("button", { name: "Restore version" }),
    );
    expect(await within(confirm).findByRole("alert")).toHaveTextContent(
      "That credential version is no longer retained.",
    );
    expect(toasts.success).not.toHaveBeenCalled();
  });

  it("offers no restore to a Developer", async () => {
    const user = userEvent.setup();
    caps.value = mockCapabilities(DEVELOPER);
    renderPage();
    const sheet = await openHistory(user);
    expect(sheet).toHaveTextContent("Version 1");
    expect(
      within(sheet).queryByRole("button", { name: /Restore version/ }),
    ).toBeNull();
  });
});

describe("SandboxGroupCredentialsPage: the loading frame (w6/m1161 t002)", () => {
  const regions = (root: HTMLElement) =>
    [...root.querySelectorAll("[data-skeleton-region]")].map((n) =>
      n.getAttribute("data-skeleton-region"),
    );

  it("declares the manifest's regions, in the ready page's order", () => {
    const entry =
      ROUTE_SKELETON_MANIFEST["/sandbox-groups/$sandboxGroupId/credentials"];
    expect(entry.kind).toBe("render");
    if (entry.kind !== "render") return;
    const frame = render(<SandboxGroupCredentialsPageSkeleton group={GROUP} />);
    expect(regions(frame.container)).toEqual(entry.regions);
    expect(frame.container.querySelectorAll("button, input")).toHaveLength(0);
    frame.unmount();
    const ready = renderPage();
    expect(regions(ready.container)).toEqual(entry.regions);
  });

  it("reserves Add rule in the header for whoever may add rules", () => {
    const addRule = (container: HTMLElement) =>
      within(
        container.querySelector(
          '[data-skeleton-region="credentials-header"]',
        ) as HTMLElement,
      ).queryByText("Add rule");
    caps.value = mockCapabilities(DEVELOPER);
    const developer = render(
      <SandboxGroupCredentialsPageSkeleton group={GROUP} />,
    );
    expect(addRule(developer.container)).not.toBeNull();
    developer.unmount();
    caps.value = mockCapabilities(VIEWER);
    const viewer = render(
      <SandboxGroupCredentialsPageSkeleton
        group={{ ...GROUP, credentialCount: 0 }}
      />,
    );
    expect(addRule(viewer.container)).toBeNull();
    expect(viewer.container).toHaveTextContent(
      "Ask a workspace admin to add a rule for this sandbox group.",
    );
  });

  it("draws as many rows as the group's read counts, or the empty card", () => {
    const frame = (credentialCount: number) =>
      render(
        <SandboxGroupCredentialsPageSkeleton
          group={{ ...GROUP, credentialCount }}
        />,
      );
    const three = frame(3);
    expect(three.container.querySelectorAll("li")).toHaveLength(3);
    three.unmount();
    const none = frame(0);
    expect(none.container.querySelectorAll("li")).toHaveLength(0);
    expect(none.container).toHaveTextContent("No rules yet");
  });

  it("draws the frame while the caller's permissions or the rules load", () => {
    caps.value = mockCapabilities({ ...ADMIN, loading: true });
    const { container, unmount } = renderPage();
    expect(container.querySelectorAll("li")).toHaveLength(1);
    expect(screen.queryByRole("button", { name: "Add rule" })).toBeNull();
    unmount();
    caps.value = mockCapabilities(ADMIN);
    list.credentials = [];
    list.loading = true;
    renderPage({ ...GROUP, credentialCount: 2 });
    expect(
      screen.getByRole("button", { name: "Add rule" }),
    ).toBeInTheDocument();
    expect(
      document.querySelectorAll('[data-skeleton-region="credentials-list"] li'),
    ).toHaveLength(2);
  });
});
