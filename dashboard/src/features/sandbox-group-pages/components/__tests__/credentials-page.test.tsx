import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { mockCapabilities } from "@/test/mocks/capabilities";
import { ROUTE_SKELETON_MANIFEST } from "@/common/lib/route-skeleton-manifest";
import { CREDENTIAL_PRESETS } from "@/features/sandbox-groups/lib/credential-presets";

// w6/m865: a sandbox group's Credentials page as Render's
// (docs/render-artifacts/sandbox-groups.md § Credentials).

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
  caps.value = mockCapabilities(ADMIN);
  list.credentials = [rule("anthropic")];
  list.loading = false;
  list.error = undefined;
  list.unavailable = false;
  list.refetch = vi.fn();
  versions.versions = VERSIONS;
  versions.loading = false;
  versions.error = undefined;
  writes.createCredential = vi.fn().mockResolvedValue(null);
  writes.updateCredential = vi.fn().mockResolvedValue(null);
  writes.deleteCredential = vi.fn().mockResolvedValue(null);
  writes.restoreCredential = vi.fn().mockResolvedValue(null);
});

describe("SandboxGroupCredentialsPage: the page (t003)", () => {
  it("draws Render's sentence, Rules, Manage secrets, Add rule and each rule's row", () => {
    list.credentials = [
      rule("anthropic"),
      rule("internal", {
        domain: "api.example.com",
        enabled: false,
        methods: [],
        paths: [],
      }),
    ];
    renderPage();
    expect(
      screen.getByText(
        "Add credentials to matching outbound requests without exposing secrets to your sandbox code.",
      ),
    ).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "Rules" })).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Manage secrets" }),
    ).toBeEnabled();
    expect(screen.getByRole("button", { name: "Add rule" })).toBeEnabled();

    const first = screen.getByRole("button", { name: /^anthropic/ });
    expect(first).toHaveTextContent("api.anthropic.com");
    expect(first).toHaveTextContent("POST · /v1/messages");
    expect(within(first).queryByText("Disabled")).toBeNull();
    const second = screen.getByRole("button", { name: /^internal/ });
    expect(second).toHaveTextContent("All methods · All paths");
    expect(within(second).getByText("Disabled")).toBeInTheDocument();
    // The provider tile: Anthropic's for its host, Custom's shield otherwise.
    expect(first.querySelector("span[aria-hidden]")).toHaveTextContent("A");
    expect(second.querySelector("span[aria-hidden] svg")).not.toBeNull();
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
      screen.queryByText("This group has reached the limit of 25 credentials."),
    ).toBeNull();
    unmount();

    list.credentials = Array.from({ length: 25 }, (_, i) => rule(`r${i}`));
    renderPage();
    expect(screen.getByRole("button", { name: "Add rule" })).toBeDisabled();
    expect(
      screen.getByText("This group has reached the limit of 25 credentials."),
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
    // The row opens Edit for a caller who may edit the configuration.
    await user.click(screen.getByRole("button", { name: /^anthropic/ }));
    expect(
      screen.getByRole("dialog", { name: "Edit anthropic" }),
    ).toBeInTheDocument();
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
  });

  it("deletes a rule once its id is typed, then says so and reads the list again", async () => {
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
    const button = within(confirm).getByRole("button", {
      name: "Delete credential",
    });
    expect(button).toBeDisabled();
    await user.type(within(confirm).getByRole("textbox"), "anthropic");
    await user.click(button);
    expect(writes.deleteCredential).toHaveBeenCalledWith("anthropic");
    expect(await screen.findByRole("status")).toHaveTextContent(
      "Credential deleted.",
    );
    expect(list.refetch).toHaveBeenCalled();
  });

  it("keeps a failed delete in its dialog", async () => {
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
    expect(await within(confirm).findByRole("alert")).toHaveTextContent(
      "Could not delete the credential. Try again.",
    );
    expect(screen.queryByRole("status")).toBeNull();
  });

  it("lists the secrets masked in Manage secrets, with Add Credential for an Admin", async () => {
    const user = userEvent.setup();
    renderPage();
    await user.click(screen.getByRole("button", { name: "Manage secrets" }));
    const dialog = screen.getByRole("dialog", { name: "Credentials" });
    expect(dialog).toHaveTextContent("anthropic");
    expect(
      within(dialog).getByLabelText("Secret value hidden"),
    ).toHaveTextContent("••••••••••••••••••••");
    await user.click(
      within(dialog).getByRole("button", { name: "Add Credential" }),
    );
    expect(
      screen.getByRole("dialog", { name: "New Traffic Rule" }),
    ).toBeInTheDocument();
  });
});

describe("SandboxGroupCredentialsPage: New Traffic Rule (t004)", () => {
  it.each([
    [
      "ChatGPT",
      "openai",
      "api.openai.com",
      "Authorization",
      "Bearer ${SECRET}",
    ],
    [
      "Google",
      "google",
      "generativelanguage.googleapis.com",
      "x-goog-api-key",
      "${SECRET}",
    ],
    ["Anthropic", "anthropic", "api.anthropic.com", "x-api-key", "${SECRET}"],
    ["Custom", "", "", "Authorization", "${SECRET}"],
  ])(
    "the %s preset fills Render's values",
    (label, id, domain, header, template) => {
      expect(CREDENTIAL_PRESETS.map((p) => p.label)).toEqual([
        "ChatGPT",
        "Google",
        "Anthropic",
        "Custom",
      ]);
      const preset = CREDENTIAL_PRESETS.find((p) => p.label === label)!;
      expect([
        preset.id === "custom" ? "" : preset.id,
        preset.domain,
        preset.header,
        preset.template,
      ]).toEqual([id, domain, header, template]);
    },
  );

  it("creates a rule from the Anthropic preset through Basics, Traffic Matching, Credential Injection and Summary", async () => {
    const user = userEvent.setup();
    list.credentials = [];
    renderPage();
    await user.click(screen.getByRole("button", { name: "Add rule" }));
    const dialog = screen.getByRole("dialog", { name: "New Traffic Rule" });
    expect(dialog).toHaveTextContent("What kind of credential is this?");
    const presets = ["ChatGPT", "Google", "Anthropic", "Custom"].map((name) =>
      within(dialog).getByRole("button", { name }),
    );
    for (let i = 1; i < presets.length; i++) {
      expect(
        presets[i - 1].compareDocumentPosition(presets[i]) &
          Node.DOCUMENT_POSITION_FOLLOWING,
      ).toBeTruthy();
    }
    await user.click(within(dialog).getByRole("button", { name: "Anthropic" }));

    expect(
      within(dialog).getByRole("heading", { name: "Set up Anthropic" }),
    ).toBeInTheDocument();
    expect(within(dialog).getByLabelText("Credential ID")).toHaveValue(
      "anthropic",
    );
    const secret = within(dialog).getByLabelText("Secret value");
    expect(secret).toHaveAttribute("type", "password");
    expect(
      within(dialog).getByRole("checkbox", { name: "Enabled" }),
    ).toBeChecked();
    await user.type(secret, "sk-ant-secret");
    await user.click(within(dialog).getByRole("button", { name: "Continue" }));

    expect(
      within(dialog).getByRole("heading", { name: "Traffic Matching" }),
    ).toBeInTheDocument();
    expect(within(dialog).getByLabelText("Host Name")).toHaveValue(
      "api.anthropic.com",
    );
    expect(
      within(dialog).getByRole("checkbox", { name: "All methods" }),
    ).toBeChecked();
    await user.click(within(dialog).getByRole("checkbox", { name: "POST" }));
    await user.click(within(dialog).getByRole("checkbox", { name: "GET" }));
    expect(
      within(dialog).getByRole("checkbox", { name: "All methods" }),
    ).not.toBeChecked();
    await user.type(within(dialog).getByLabelText("Paths"), "/v1/messages");
    await user.click(within(dialog).getByRole("button", { name: "Continue" }));

    expect(
      within(dialog).getByRole("heading", { name: "Credential Injection" }),
    ).toBeInTheDocument();
    expect(within(dialog).getByLabelText("Header name")).toHaveValue(
      "x-api-key",
    );
    await user.click(within(dialog).getByRole("button", { name: "Continue" }));

    expect(
      within(dialog).getByRole("heading", { name: "Summary" }),
    ).toBeInTheDocument();
    expect(dialog).toHaveTextContent("Enabled · Secret value hidden");
    // Methods keep Render's order, whatever order they were ticked in.
    expect(dialog).toHaveTextContent("GET, POST · /v1/messages");
    expect(dialog).toHaveTextContent("Header · x-api-key");
    expect(dialog).not.toHaveTextContent("sk-ant-secret");
    await user.click(
      within(dialog).getByRole("button", { name: "Create Rule" }),
    );

    expect(writes.createCredential).toHaveBeenCalledWith({
      id: "anthropic",
      domain: "api.anthropic.com",
      value: "sk-ant-secret",
      enabled: true,
      methods: ["GET", "POST"],
      paths: ["/v1/messages"],
      injection: { type: "header", name: "x-api-key", template: "${SECRET}" },
    });
    expect(await screen.findByRole("status")).toHaveTextContent(
      "Credential saved.",
    );
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("starts Custom empty and holds each step on Render's checks", async () => {
    const user = userEvent.setup();
    renderPage();
    await user.click(screen.getByRole("button", { name: "Add rule" }));
    const dialog = screen.getByRole("dialog");
    await user.click(within(dialog).getByRole("button", { name: "Custom" }));
    expect(
      within(dialog).getByRole("heading", { name: "Set up credential" }),
    ).toBeInTheDocument();
    expect(within(dialog).getByLabelText("Credential ID")).toHaveValue("");

    await user.click(within(dialog).getByRole("button", { name: "Continue" }));
    expect(within(dialog).getByRole("alert")).toHaveTextContent("Required");
    await user.type(within(dialog).getByLabelText("Credential ID"), "rnd-key");
    await user.click(within(dialog).getByRole("button", { name: "Continue" }));
    expect(within(dialog).getByRole("alert")).toHaveTextContent(
      "Use URL-safe characters; IDs cannot start with rnd-.",
    );
    await user.clear(within(dialog).getByLabelText("Credential ID"));
    await user.type(within(dialog).getByLabelText("Credential ID"), "stripe");
    await user.click(within(dialog).getByRole("button", { name: "Continue" }));

    const host = within(dialog).getByLabelText("Host Name");
    expect(host).toHaveValue("");
    await user.type(host, "https://api.stripe.com");
    await user.type(within(dialog).getByLabelText("Paths"), "/v1/**");
    await user.click(within(dialog).getByRole("button", { name: "Continue" }));
    const alerts = within(dialog)
      .getAllByRole("alert")
      .map((a) => a.textContent);
    expect(alerts).toEqual([
      "Enter a hostname without a scheme, port, or wildcard.",
      "Use exact paths starting with /, without patterns or query strings.",
    ]);
    expect(
      within(dialog).getByRole("heading", { name: "Traffic Matching" }),
    ).toBeInTheDocument();

    await user.clear(host);
    await user.type(host, "api.stripe.com");
    await user.clear(within(dialog).getByLabelText("Paths"));
    await user.click(within(dialog).getByRole("button", { name: "Continue" }));

    // A template with a second substitution opens Advanced on its message.
    await user.click(within(dialog).getByRole("button", { name: "Advanced" }));
    const template = within(dialog).getByLabelText("Value template");
    await user.clear(template);
    // user-event reads "{{" as a literal "{".
    await user.type(template, "Bearer ${{SECRET} ${{OTHER}");
    await user.click(within(dialog).getByRole("button", { name: "Continue" }));
    expect(within(dialog).getByRole("alert")).toHaveTextContent(
      "Include ${SECRET} at most five times, without other substitutions.",
    );
    expect(writes.createCredential).not.toHaveBeenCalled();

    // Back walks the steps to the presets.
    await user.click(within(dialog).getByRole("button", { name: "Back" }));
    expect(
      within(dialog).getByRole("heading", { name: "Traffic Matching" }),
    ).toBeInTheDocument();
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
      within(dialog).getByLabelText("Host Name"),
      "api.example.com",
    );
    await user.click(within(dialog).getByRole("button", { name: "Continue" }));
    await user.click(within(dialog).getByRole("button", { name: "Continue" }));
    await user.click(
      within(dialog).getByRole("button", { name: "Create Rule" }),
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
      within(dialog).getByLabelText("Host Name"),
      "registry.example.com",
    );
    await user.click(within(dialog).getByRole("button", { name: "Continue" }));
    await user.click(
      within(dialog).getByRole("combobox", { name: "Injection type" }),
    );
    await user.click(await screen.findByRole("option", { name: "Basic auth" }));
    expect(within(dialog).queryByLabelText("Header name")).toBeNull();
    await user.click(within(dialog).getByRole("button", { name: "Continue" }));
    expect(dialog).toHaveTextContent("Basic auth");
    await user.click(
      within(dialog).getByRole("button", { name: "Create Rule" }),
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
    expect(screen.queryByRole("status")).toBeNull();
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
      screen.getByRole("dialog", { name: "New Traffic Rule" }),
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

describe("SandboxGroupCredentialsPage: Edit credential (t004)", () => {
  async function openEdit(user: ReturnType<typeof userEvent.setup>) {
    await openMenu(user, "anthropic");
    await user.click(screen.getByRole("menuitem", { name: "Edit credential" }));
    return screen.getByRole("dialog", { name: "Edit anthropic" });
  }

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
    expect(within(dialog).getByLabelText("Host Name")).toHaveAttribute(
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
    await user.click(within(dialog).getByRole("button", { name: "Save" }));

    expect(writes.updateCredential).toHaveBeenCalledWith("anthropic", {
      enabled: false,
      methods: ["GET", "POST"],
      paths: ["/v1/messages"],
      injection: { type: "header", name: "x-api-key", template: "${SECRET}" },
    });
    expect(await screen.findByRole("status")).toHaveTextContent(
      "Credential saved.",
    );
  });

  it("lets a Developer create a rule with its own host and secret", async () => {
    const user = userEvent.setup();
    caps.value = mockCapabilities(DEVELOPER);
    list.credentials = [];
    renderPage();
    await user.click(screen.getByRole("button", { name: "Add rule" }));
    const dialog = screen.getByRole("dialog", { name: "New Traffic Rule" });
    await user.click(within(dialog).getByRole("button", { name: "Custom" }));
    await user.type(within(dialog).getByLabelText("Credential ID"), "stripe");
    await user.type(within(dialog).getByLabelText("Secret value"), "sk-dev");
    await user.click(within(dialog).getByRole("button", { name: "Continue" }));
    const host = within(dialog).getByLabelText("Host Name");
    expect(host).not.toHaveAttribute("readonly");
    expect(dialog).toHaveTextContent(
      "Exact public hostname, without a scheme, port, or wildcard.",
    );
    await user.type(host, "api.stripe.com");
    await user.click(within(dialog).getByRole("button", { name: "Continue" }));
    await user.click(within(dialog).getByRole("button", { name: "Continue" }));
    await user.click(
      within(dialog).getByRole("button", { name: "Create Rule" }),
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
    expect(await screen.findByRole("status")).toHaveTextContent(
      "Credential saved.",
    );
  });

  it("lets an Admin change the domain and replace the secret", async () => {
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
    const host = within(dialog).getByLabelText("Host Name");
    expect(host).not.toHaveAttribute("readonly");
    await user.clear(host);
    await user.type(host, "api2.anthropic.com");
    await user.click(within(dialog).getByRole("button", { name: "Save" }));
    expect(writes.updateCredential).toHaveBeenCalledWith(
      "anthropic",
      expect.objectContaining({
        domain: "api2.anthropic.com",
        value: "sk-new",
      }),
    );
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
    expect(writes.updateCredential).toHaveBeenCalledWith(
      "anthropic",
      expect.objectContaining({ value: "" }),
    );
  });

  it("opens the step of the first field that fails on Save", async () => {
    const user = userEvent.setup();
    renderPage();
    const dialog = await openEdit(user);
    await user.click(
      within(dialog).getByRole("button", { name: "Traffic Matching" }),
    );
    await user.type(within(dialog).getByLabelText("Paths"), "{Enter}/v1/*");
    await user.click(
      within(dialog).getByRole("button", { name: "Credential Injection" }),
    );
    await user.click(within(dialog).getByRole("button", { name: "Save" }));
    expect(within(dialog).getByLabelText("Paths")).toBeInTheDocument();
    expect(within(dialog).getByRole("alert")).toHaveTextContent(
      "Use exact paths starting with /",
    );
    expect(writes.updateCredential).not.toHaveBeenCalled();
  });
});

describe("SandboxGroupCredentialsPage: version history and restore (t005)", () => {
  async function openHistory(user: ReturnType<typeof userEvent.setup>) {
    await openMenu(user, "anthropic");
    await user.click(screen.getByRole("menuitem", { name: "Version history" }));
    return screen.getByRole("dialog", { name: "History for anthropic" });
  }

  it("lists the versions with Render's words and restores one after Restore version N?", async () => {
    const user = userEvent.setup();
    renderPage();
    const sheet = await openHistory(user);
    expect(sheet).toHaveTextContent(
      "Credential configuration and version history. Secret values are never displayed.",
    );
    // Render's sheet names its rows Domain, Request rules, Injection and
    // Template, where the rule dialog's field is "Value template".
    expect(
      within(sheet)
        .getAllByRole("term")
        .map((term) => term.textContent),
    ).toEqual(["Domain", "Request rules", "Injection", "Template"]);
    expect(sheet).toHaveTextContent("POST · /v1/messages");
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
    expect(await screen.findByRole("status")).toHaveTextContent(
      "Credential version restored.",
    );
    expect(list.refetch).toHaveBeenCalled();
    expect(screen.queryByRole("dialog")).toBeNull();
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

describe("SandboxGroupCredentialsPage: the loading frame (t006)", () => {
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
