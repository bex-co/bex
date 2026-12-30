import { beforeEach, describe, expect, it, vi } from "vitest";
import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { ApolloClient, ApolloLink, InMemoryCache } from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import { Observable } from "rxjs";
import { apolloCacheConfig } from "@/common/apollo/cache";
import { mockWorkspaceContext } from "@/test/mocks/workspace";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { mockCapabilities } from "@/test/mocks/capabilities";
import { useAdminOnlyActions } from "@/features/capabilities/hooks/use-admin-only-actions";
import { ADMIN_ONLY_REASON, adminOnlyAs } from "@/test/mocks/admin-only";
import { useOidcRecommendedProviders } from "@/features/services/hooks/use-oidc-recommendation";
import { FAKE } from "@/features/services/lib/__tests__/oidc-fakes";
import { MASKED_VALUE } from "@/features/services/lib/environment-draft";
import { press } from "@/test/press";

const toastSuccess = vi.fn();
const toastError = vi.fn();
vi.mock("sonner", () => ({
  toast: {
    success: (...args: unknown[]) => toastSuccess(...args),
    error: (...args: unknown[]) => toastError(...args),
    warning: vi.fn(),
  },
}));
vi.mock("@/features/workspaces/context/hooks", () =>
  mockWorkspaceContext("tea-1"),
);
vi.mock("@/features/env-groups/hooks/use-env-group-scope-index", () => {
  const scope = {
    projects: [],
    environments: [],
    byId: new Map(),
    serviceEnvironmentById: new Map(),
    loading: false,
    ready: true,
    error: undefined,
    retry: () => undefined,
    ownerId: "tea-1",
  };
  return {
    useEnvGroupScopeIndex: () => scope,
    useWorkspaceEnvironmentIndex: () => scope,
  };
});
vi.mock("@/features/services/hooks/use-env-vars", () => ({
  useEnvVarKeys: () => ({ keys: [], loading: false, error: undefined }),
  useRevealEnvVar: () => vi.fn(),
}));
vi.mock("@/features/services/hooks/use-secret-files", () => ({
  useSecretFileNames: () => ({ names: [], loading: false, error: undefined }),
  useRevealSecretFile: () => vi.fn(),
}));
vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  useNavigate: () => vi.fn(),
  useRouter: () => ({
    state: { location: { pathname: "/services/srv-1/env" } },
    navigate: vi.fn(),
  }),
}));

import { EnvGroupsPanel } from "@/features/services/components/env-groups-panel";

interface FakeGroup {
  id: string;
  name: string;
  environmentId?: string | null;
  linked?: boolean;
  vars: Record<string, string>;
  files: Record<string, string>;
}

interface FakeBackend {
  groups: FakeGroup[];
  dockerBuild: boolean;
  varError: { message: string; code: string } | null;
  fileError: { message: string; code: string } | null;
  holdVarReads: boolean;
  heldVarReads: Array<() => void>;
  varCalls: Array<{ id: string; key: string }>;
  fileCalls: Array<{ id: string; name: string }>;
}

let backend: FakeBackend;

function makeClient() {
  const link = new ApolloLink(
    (op) =>
      new Observable((sub) => {
        const send = (result: Record<string, unknown>) =>
          setTimeout(() => {
            sub.next(result);
            sub.complete();
          }, 0);
        const vars = op.variables as {
          id?: string;
          key?: string;
          name?: string;
        };
        switch (op.operationName) {
          case "Server":
            send({
              data: {
                server: {
                  __typename: "Service",
                  id: vars.id ?? "srv-1",
                  name: "web",
                  immutableName: "web",
                  slug: "web",
                  displayName: "",
                  type: "web_service",
                  suspended: "not_suspended",
                  dashboardUrl: "",
                  region: "fsn1",
                  url: "",
                  publicRoutingNotice: "",
                  undeployedChanges: false,
                  undeployedChangesApplying: false,
                  internalAddress: "",
                  createdAt: "2026-12-10T00:00:00Z",
                  sshAddress: "",
                  phase: "Running",
                  replicas: 1,
                  revision: "rev-1",
                  plan: "free",
                  maintenanceMode: null,
                  repo: "https://github.com/acme/web",
                  branch: "main",
                  imagePath: "",
                  rootDir: "",
                  runtime: backend.dockerBuild ? "docker" : "node",
                  builder: "auto",
                  buildCommand: "",
                  startCommand: "",
                  dockerfilePath: backend.dockerBuild ? "Dockerfile" : "",
                  dockerContext: "",
                  registryCredentialId: "",
                  buildFilter: null,
                  autoDeploy: false,
                  autoDeployTrigger: "off",
                  environmentId: null,
                  linkedEnvGroupIds: backend.groups
                    .filter((g) => g.linked !== false)
                    .map((g) => g.id),
                  pushDeliveryMethod: "none",
                  repoAccessLost: false,
                  notifyOnFail: "default",
                  notificationsToSend: "default",
                  renderSubdomainPolicy: null,
                  port: 10000,
                  healthCheckPath: "",
                  preDeployCommand: "",
                  schedule: "",
                  command: "",
                  lastSuccessfulRunAt: "",
                  nextRunAt: "",
                  runs: [],
                  publishPath: "",
                  routes: [],
                  headers: [],
                  ipAllowList: [],
                  ipAllowListEntries: [],
                  ipAllowListProxiedDomains: [],
                  outboundIps: {
                    __typename: "OutboundIPs",
                    type: "shared",
                    ips: [],
                  },
                  disk: null,
                },
              },
            });
            return;
          case "EnvGroups":
            send({
              data: {
                envGroups: backend.groups.map((g) => ({
                  __typename: "EnvGroup",
                  id: g.id,
                  name: g.name,
                  ownerId: "tea-1",
                  environmentId: g.environmentId ?? null,
                  createdAt: null,
                  updatedAt: null,
                  revision: "1",
                  availability: null,
                  serviceLinks: g.linked === false ? [] : ["srv-1"],
                  envVars: Object.keys(g.vars).map((key) => ({
                    __typename: "EnvGroupVar",
                    key,
                  })),
                  secretFiles: Object.keys(g.files).map((name) => ({
                    __typename: "EnvGroupSecretFile",
                    name,
                  })),
                })),
              },
            });
            return;
          case "EnvGroupVarValue": {
            const id = vars.id!;
            const key = vars.key!;
            backend.varCalls.push({ id, key });
            const respond = () => {
              if (backend.varError) {
                send({
                  data: { envGroupVar: null },
                  errors: [
                    {
                      message: backend.varError.message,
                      extensions: { errorCode: backend.varError.code },
                    },
                  ],
                });
                return;
              }
              const group = backend.groups.find((g) => g.id === id);
              send({
                data: {
                  envGroupVar:
                    group && key in group.vars
                      ? {
                          __typename: "EnvGroupVar",
                          key,
                          value: group.vars[key],
                        }
                      : null,
                },
              });
            };
            if (backend.holdVarReads) backend.heldVarReads.push(respond);
            else respond();
            return;
          }
          case "EnvGroupSecretFileContent": {
            const id = vars.id!;
            const name = vars.name!;
            backend.fileCalls.push({ id, name });
            if (backend.fileError) {
              send({
                data: { envGroupSecretFile: null },
                errors: [
                  {
                    message: backend.fileError.message,
                    extensions: { errorCode: backend.fileError.code },
                  },
                ],
              });
              return;
            }
            const group = backend.groups.find((g) => g.id === id);
            send({
              data: {
                envGroupSecretFile:
                  group && name in group.files
                    ? {
                        __typename: "EnvGroupSecretFile",
                        name,
                        content: group.files[name],
                      }
                    : null,
              },
            });
            return;
          }
        }
        sub.error(new Error(`unexpected operation ${op.operationName}`));
      }),
  );
  return new ApolloClient({
    link,
    cache: new InMemoryCache(apolloCacheConfig),
  });
}

function renderPanel(client = makeClient()) {
  const result = render(
    <ApolloProvider client={client}>
      <EnvGroupsPanel serviceId="srv-1" />
    </ApolloProvider>,
  );
  return { ...result, client };
}

function groupRow(name: string) {
  return screen.getByRole("link", { name }).closest<HTMLElement>("li")!;
}

function setupUser() {
  const user = userEvent.setup();
  const writeText = vi.spyOn(navigator.clipboard, "writeText");
  return { user, writeText };
}

beforeEach(() => {
  backend = {
    groups: [
      {
        id: "evg-1",
        name: "shared-prod",
        vars: { API_KEY: "super-secret-42", DB_URL: "postgres://db/app" },
        files: { "cert.pem": "-----BEGIN CERT-----\nabc\n-----END CERT-----" },
      },
    ],
    dockerBuild: false,
    varError: null,
    fileError: null,
    holdVarReads: false,
    heldVarReads: [],
    varCalls: [],
    fileCalls: [],
  };
  toastSuccess.mockReset();
  toastError.mockReset();
  vi.mocked(useCapabilities).mockReturnValue(mockCapabilities());
  adminOnlyAs("admin");
});

describe("EnvGroupsPanel linked-group read-only tables (w35/m1084)", () => {
  it("renders read-only variable and secret-file tables masked by default, and reveals, hides and copies on demand", async () => {
    const { user, writeText } = setupUser();
    renderPanel();

    const row = await waitFor(() => groupRow("shared-prod"));
    expect(within(row).getByText("Key")).toBeInTheDocument();
    expect(within(row).getByText("Value")).toBeInTheDocument();
    expect(within(row).getByText("File name")).toBeInTheDocument();
    expect(within(row).getByText("Contents")).toBeInTheDocument();
    expect(within(row).getAllByText(MASKED_VALUE)).toHaveLength(2);
    // Nothing is fetched before the user asks.
    expect(backend.varCalls).toEqual([]);
    expect(backend.fileCalls).toEqual([]);

    // Show secret loads and displays the value, then Hide secret re-masks it.
    await user.click(
      within(row).getByRole("button", { name: "Show secret for API_KEY" }),
    );
    expect(await within(row).findByText("super-secret-42")).toBeInTheDocument();
    expect(backend.varCalls).toEqual([{ id: "evg-1", key: "API_KEY" }]);
    // DB_URL stays masked.
    expect(within(row).getAllByText(MASKED_VALUE)).toHaveLength(1);

    // Copying an already-revealed value uses it without a second network call.
    await user.click(
      within(row).getByRole("button", { name: "Copy value for API_KEY" }),
    );
    await waitFor(() =>
      expect(writeText).toHaveBeenCalledWith("super-secret-42"),
    );
    expect(toastSuccess).toHaveBeenCalledWith("API_KEY copied");
    expect(backend.varCalls).toHaveLength(1);

    await user.click(
      within(row).getByRole("button", { name: "Hide secret for API_KEY" }),
    );
    expect(within(row).queryByText("super-secret-42")).toBeNull();
    expect(within(row).getAllByText(MASKED_VALUE)).toHaveLength(2);

    // Copy value on a masked row loads on demand, copies, and keeps the row masked.
    await user.click(
      within(row).getByRole("button", { name: "Copy value for DB_URL" }),
    );
    await waitFor(() =>
      expect(writeText).toHaveBeenCalledWith("postgres://db/app"),
    );
    expect(toastSuccess).toHaveBeenCalledWith("DB_URL copied");
    expect(backend.varCalls).toEqual([
      { id: "evg-1", key: "API_KEY" },
      { id: "evg-1", key: "DB_URL" },
    ]);
    expect(within(row).queryByText("postgres://db/app")).toBeNull();
    expect(within(row).getAllByText(MASKED_VALUE)).toHaveLength(2);
  });

  it("Show secret and Copy value keep the keyboard while the value loads (w3-routine/331)", async () => {
    backend.holdVarReads = true;
    const { user } = setupUser();
    renderPanel();
    const row = within(await waitFor(() => groupRow("shared-prod")));
    const button = (name: string) => row.getByRole("button", { name });

    for (const [name, then] of [
      ["Show secret for API_KEY", "Hide secret for API_KEY"],
      ["Copy value for DB_URL", "Copy value for DB_URL"],
    ]) {
      await press(user, button(name));
      await waitFor(() => expect(backend.heldVarReads).toHaveLength(1));
      backend.heldVarReads.splice(0).forEach((respond) => respond());
      await waitFor(() => expect(button(then)).toHaveFocus());
    }
  });

  it("reveals only the clicked linked group when two groups share a key name", async () => {
    backend.groups = [
      { id: "evg-a", name: "group-a", vars: { SHARED: "from-a" }, files: {} },
      { id: "evg-b", name: "group-b", vars: { SHARED: "from-b" }, files: {} },
    ];
    const user = userEvent.setup();
    renderPanel();

    const rowA = await waitFor(() => groupRow("group-a"));
    const rowB = groupRow("group-b");
    await user.click(
      within(rowA).getByRole("button", { name: "Show secret for SHARED" }),
    );
    expect(await within(rowA).findByText("from-a")).toBeInTheDocument();
    expect(within(rowB).queryByText("from-b")).toBeNull();
    expect(within(rowB).getByText(MASKED_VALUE)).toBeInTheDocument();
    expect(backend.varCalls).toEqual([{ id: "evg-a", key: "SHARED" }]);
  });

  it("opens a read-only secret-file viewer via View secret file, with no edit or save controls", async () => {
    backend.dockerBuild = true;
    const user = userEvent.setup();
    renderPanel();

    const row = await waitFor(() => groupRow("shared-prod"));
    await user.click(
      within(row).getByRole("button", { name: "View secret file cert.pem" }),
    );

    const dialog = screen.getByRole("dialog");
    expect(dialog).toHaveTextContent("Contents of cert.pem");
    expect(dialog).toHaveTextContent(".dockerignore");
    const textbox = await within(dialog).findByRole("textbox", {
      name: "Contents",
    });
    expect(textbox).toHaveValue(
      "-----BEGIN CERT-----\nabc\n-----END CERT-----",
    );
    expect(textbox).toHaveAttribute("readonly");
    expect(backend.fileCalls).toEqual([{ id: "evg-1", name: "cert.pem" }]);

    // Read-only: typing cannot alter contents, and only Done closes the dialog.
    await user.type(textbox, "tamper");
    expect(textbox).toHaveValue(
      "-----BEGIN CERT-----\nabc\n-----END CERT-----",
    );
    expect(within(dialog).queryByRole("button", { name: "Cancel" })).toBeNull();
    await user.click(within(dialog).getByRole("button", { name: "Done" }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  });

  it("renders nothing editable in the linked-group tables", async () => {
    renderPanel();
    const row = await waitFor(() => groupRow("shared-prod"));
    expect(row.querySelectorAll("input, textarea")).toHaveLength(0);
    expect(within(row).queryByRole("button", { name: /^Edit/i })).toBeNull();
    expect(within(row).queryByRole("button", { name: /^Save/i })).toBeNull();
    expect(within(row).queryByRole("button", { name: /^Delete/i })).toBeNull();
    expect(
      within(row).queryByRole("button", { name: /Add variable|Add secret/i }),
    ).toBeNull();
  });

  it("collapses variables and secret files behind Show more from 10 rows and expands independently", async () => {
    const nineVars = Object.fromEntries(
      Array.from({ length: 9 }, (_, i) => [`K_${i}`, `v-${i}`]),
    );
    const tenVars = { ...nineVars, K_9: "v-9" };
    const nineFiles = Object.fromEntries(
      Array.from({ length: 9 }, (_, i) => [`f${i}.txt`, `c-${i}`]),
    );
    const tenFiles = { ...nineFiles, "f9.txt": "c-9" };

    // 9 rows: neither list collapses.
    backend.groups = [
      { id: "evg-9", name: "nine", vars: nineVars, files: nineFiles },
    ];
    const first = renderPanel();
    const nineRow = await waitFor(() => groupRow("nine"));
    expect(
      within(nineRow).queryByRole("button", { name: "Show more" }),
    ).toBeNull();
    expect(nineRow.querySelector(".max-h-\\[490px\\]")).toBeNull();
    first.unmount();

    // 10 rows: both lists start collapsed inside the 490px box with Show more.
    backend.groups = [
      { id: "evg-10", name: "ten", vars: tenVars, files: tenFiles },
    ];
    const user = userEvent.setup();
    renderPanel();
    const tenRow = await waitFor(() => groupRow("ten"));
    const showMoreButtons = within(tenRow).getAllByRole("button", {
      name: "Show more",
    });
    expect(showMoreButtons).toHaveLength(2);
    expect(showMoreButtons[0]).toHaveAttribute("aria-expanded", "false");
    expect(tenRow.querySelectorAll(".max-h-\\[490px\\]")).toHaveLength(2);

    // Expanding variables opens only the variables list.
    await user.click(showMoreButtons[0]);
    expect(
      within(tenRow).getByRole("button", { name: "Show less" }),
    ).toHaveAttribute("aria-expanded", "true");
    expect(
      within(tenRow).getAllByRole("button", { name: "Show more" }),
    ).toHaveLength(1);
    expect(tenRow.querySelectorAll(".max-h-\\[490px\\]")).toHaveLength(1);

    // Clicking Show less collapses it again.
    await user.click(within(tenRow).getByRole("button", { name: "Show less" }));
    expect(
      within(tenRow).getAllByRole("button", { name: "Show more" }),
    ).toHaveLength(2);
    expect(tenRow.querySelectorAll(".max-h-\\[490px\\]")).toHaveLength(2);
  });

  it("gates a Developer on a protected group with the server's reason while keeping an unprotected group revealable", async () => {
    backend.groups = [
      {
        id: "evg-prot",
        name: "protected-group",
        environmentId: "evm-prod",
        vars: { PROD_KEY: "top-secret" },
        files: { "prod.pem": "prod-cert" },
      },
      {
        id: "evg-ws",
        name: "workspace-group",
        environmentId: null,
        vars: { WS_KEY: "ws-secret" },
        files: {},
      },
    ];
    vi.mocked(useAdminOnlyActions).mockImplementation((_kind, id) => {
      return () => (id === "evg-prot" ? ADMIN_ONLY_REASON : undefined);
    });
    const user = userEvent.setup();
    renderPanel();

    const protRow = await waitFor(() => groupRow("protected-group"));
    const wsRow = groupRow("workspace-group");
    expect(useAdminOnlyActions).toHaveBeenCalledWith("envGroup", "evg-prot");
    expect(useAdminOnlyActions).toHaveBeenCalledWith("envGroup", "evg-ws");

    // Protected group: masked values, visible server reason, disabled controls with tooltip.
    expect(protRow).toHaveTextContent(ADMIN_ONLY_REASON);
    expect(within(protRow).getAllByText(MASKED_VALUE)).toHaveLength(2);
    const showProt = within(protRow).getByRole("button", {
      name: "Show secret for PROD_KEY",
    });
    const copyProt = within(protRow).getByRole("button", {
      name: "Copy value for PROD_KEY",
    });
    const viewProt = within(protRow).getByRole("button", {
      name: "View secret file prod.pem",
    });
    expect(showProt).toBeDisabled();
    expect(copyProt).toBeDisabled();
    expect(viewProt).toBeDisabled();
    await user.hover(showProt.parentElement!);
    expect(await screen.findByRole("tooltip")).toHaveTextContent(
      ADMIN_ONLY_REASON,
    );
    await user.click(showProt);
    await user.click(copyProt);
    await user.click(viewProt);
    expect(backend.varCalls).toEqual([]);
    expect(backend.fileCalls).toEqual([]);

    // Unprotected workspace group stays revealable on the same service page.
    await user.click(
      within(wsRow).getByRole("button", { name: "Show secret for WS_KEY" }),
    );
    expect(await within(wsRow).findByText("ws-secret")).toBeInTheDocument();
  });

  it("keeps values masked with the role reason for a Viewer without can_view_sensitive", async () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "VIEWER", canViewSensitive: false }),
    );
    renderPanel();

    const row = await waitFor(() => groupRow("shared-prod"));
    expect(row).toHaveTextContent(
      "Your role can’t reveal secret values. Ask a workspace admin.",
    );
    expect(
      within(row).getByRole("button", { name: "Show secret for API_KEY" }),
    ).toBeDisabled();
    expect(
      within(row).getByRole("button", { name: "Copy value for API_KEY" }),
    ).toBeDisabled();
    expect(
      within(row).getByRole("button", { name: "View secret file cert.pem" }),
    ).toBeDisabled();
    expect(within(row).getAllByText(MASKED_VALUE)).toHaveLength(3);
    expect(backend.varCalls).toEqual([]);
    expect(backend.fileCalls).toEqual([]);
  });

  it("shows the server's refusal and keeps the value masked when a reveal, copy or file read is refused", async () => {
    backend.varError = {
      message: "environment group values require admin permission",
      code: "PROTECTED_ENVIRONMENT_ADMIN_REQUIRED",
    };
    backend.fileError = {
      message: "API key lacks envgroups.values.view permission",
      code: "api_key_permission_denied",
    };
    const { user, writeText } = setupUser();
    renderPanel();

    const row = await waitFor(() => groupRow("shared-prod"));

    // Raced refusal on Show secret
    await user.click(
      within(row).getByRole("button", { name: "Show secret for API_KEY" }),
    );
    await waitFor(() =>
      expect(toastError).toHaveBeenCalledWith(ADMIN_ONLY_REASON),
    );
    expect(within(row).getByRole("alert")).toHaveTextContent(ADMIN_ONLY_REASON);
    expect(within(row).queryByText("super-secret-42")).toBeNull();
    expect(within(row).getAllByText(MASKED_VALUE)).toHaveLength(2);

    // Raced refusal on Copy value copies nothing and keeps value masked
    toastError.mockReset();
    backend.varError = {
      message: "API key lacks envgroups.values.view permission",
      code: "api_key_permission_denied",
    };
    await user.click(
      within(row).getByRole("button", { name: "Copy value for DB_URL" }),
    );
    await waitFor(() =>
      expect(toastError).toHaveBeenCalledWith(
        "API key lacks envgroups.values.view permission",
      ),
    );
    expect(within(row).getByRole("alert")).toHaveTextContent(
      "API key lacks envgroups.values.view permission",
    );
    expect(writeText).not.toHaveBeenCalled();
    expect(within(row).getAllByText(MASKED_VALUE)).toHaveLength(2);

    // Raced refusal on View secret file shows server message in dialog, no textbox
    await user.click(
      within(row).getByRole("button", { name: "View secret file cert.pem" }),
    );
    const dialog = screen.getByRole("dialog");
    expect(await within(dialog).findByRole("alert")).toHaveTextContent(
      "API key lacks envgroups.values.view permission",
    );
    expect(within(dialog).queryByRole("textbox")).toBeNull();
    await user.click(within(dialog).getByRole("button", { name: "Done" }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  });

  it("drops an in-flight Copy reveal when capabilities revoke before it resolves", async () => {
    backend.holdVarReads = true;
    const { user, writeText } = setupUser();
    const { rerender, client } = renderPanel();

    const row = await waitFor(() => groupRow("shared-prod"));
    await user.click(
      within(row).getByRole("button", { name: "Copy value for API_KEY" }),
    );
    await waitFor(() => expect(backend.heldVarReads).toHaveLength(1));

    // Capabilities downgrade while the reveal is still in flight.
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({
        role: "VIEWER",
        canViewSensitive: false,
        generation: 2,
      }),
    );
    rerender(
      <ApolloProvider client={client}>
        <EnvGroupsPanel serviceId="srv-1" />
      </ApolloProvider>,
    );

    await act(async () => {
      backend.heldVarReads.splice(0).forEach((respond) => respond());
    });
    await new Promise((r) => setTimeout(r, 20));
    expect(writeText).not.toHaveBeenCalled();
    expect(toastSuccess).not.toHaveBeenCalled();
  });

  it("evaluates the OIDC recommendation on revealed variable values as Render does", async () => {
    backend.groups = [
      {
        id: "evg-1",
        name: "custom-vars",
        vars: { CUSTOM_TOKEN: FAKE.openai },
        files: {},
      },
    ];
    vi.mocked(useOidcRecommendedProviders).mockReturnValue({
      providers: ["openai"],
      loading: false,
    });
    const user = userEvent.setup();
    renderPanel();

    const row = await waitFor(() => groupRow("custom-vars"));
    // Neutral key name triggers nothing before reveal.
    expect(within(row).queryByRole("status")).toBeNull();

    await user.click(
      within(row).getByRole("button", { name: "Show secret for CUSTOM_TOKEN" }),
    );
    expect(await within(row).findByRole("status")).toHaveTextContent(
      /long-lived OpenAI API keys\./,
    );

    await user.click(
      within(row).getByRole("button", { name: "Hide secret for CUSTOM_TOKEN" }),
    );
    expect(within(row).queryByRole("status")).toBeNull();
  });

  // w35/003: linked-group tables sort variables and secret files naturally.
  it("lists linked-group variables and secret files in natural order", async () => {
    backend.groups = [
      {
        id: "evg-1",
        name: "ordered-group",
        vars: {
          DBX: "1",
          DB_URL: "2",
          KEY_10: "3",
          KEY_2: "4",
        },
        files: {
          "DBX.pem": "a",
          "DB_URL.pem": "b",
          "KEY_10.pem": "c",
          "KEY_2.pem": "d",
        },
      },
    ];
    renderPanel();

    const row = await waitFor(() => groupRow("ordered-group"));
    expect(
      within(row)
        .getAllByRole("button", { name: /^Show secret for / })
        .map((button) => button.getAttribute("aria-label")),
    ).toEqual([
      "Show secret for DB_URL",
      "Show secret for DBX",
      "Show secret for KEY_2",
      "Show secret for KEY_10",
    ]);
    expect(
      within(row)
        .getAllByRole("button", { name: /^View secret file / })
        .map((button) => button.getAttribute("aria-label")),
    ).toEqual([
      "View secret file DB_URL.pem",
      "View secret file DBX.pem",
      "View secret file KEY_2.pem",
      "View secret file KEY_10.pem",
    ]);
  });
});
