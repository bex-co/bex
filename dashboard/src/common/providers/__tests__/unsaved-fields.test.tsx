import type { ReactNode } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { screen, waitFor, within } from "@testing-library/react";
import type userEvent from "@testing-library/user-event";
import { renderGuarded, server, useStored } from "@/test/unsaved-changes";
import { WebhookSettingsCard } from "@/features/webhooks/components/webhook-settings-card";
import type { WebhookEndpointView } from "@/features/webhooks/types";
import { BuildSourceDetailContext } from "@/features/build-sources/components/build-source-detail-context";
import { BuildSourceSettingsTab } from "@/features/build-sources/components/build-source-settings-tab";
import type { BuildSourceView } from "@/features/build-sources/types";
import { RegistryCredentialRow } from "@/features/services/components/registry-credential-section";
import { BuildSection } from "@/features/services/components/build-deploy-section";
import { ManualScalingSection } from "@/features/services/components/manual-scaling-section";
import { WorkspaceDetailsCard } from "@/features/workspaces/components/workspace-details-card";
import { WorkspaceEmailField } from "@/features/workspaces/components/workspace-email-field";
import type { WorkspaceView } from "@/features/workspaces/types";
import { OrganizationNameCard } from "@/features/organizations/components/organization-name-card";
import { BillingEmailCardView } from "@/features/usage/components/billing-email-card";
import { BillingInfoCardView } from "@/features/usage/components/billing-info-card";
import { EnvironmentNameCard } from "@/features/environments/components/environment-settings-cards";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { mockCapabilities } from "@/test/mocks/capabilities";

// Which settings ask before they are left is Render's list, field by field
// (docs/render-artifacts/account-appearance.md, "Which fields ask", w39/m4).

type User = ReturnType<typeof userEvent.setup>;

function Stored<T>({
  initial,
  children,
}: {
  initial: T;
  children: (value: T) => ReactNode;
}) {
  return children(useStored(initial));
}

vi.mock("@/features/webhooks/hooks/use-update-webhook", async () => {
  const { useFakeSave } = await import("@/test/unsaved-changes");
  return {
    useUpdateWebhook: () => {
      const { busy, save } = useFakeSave();
      return {
        update: (_id: string, patch: object) => save({ ...WEBHOOK, ...patch }),
        busy,
        error: null,
        clearError: vi.fn(),
      };
    },
  };
});
vi.mock("@/features/webhooks/hooks/use-set-webhook-enabled", () => ({
  useSetWebhookEnabled: () => ({ setEnabled: vi.fn(), toggling: null }),
}));
vi.mock("@/features/webhooks/hooks/use-delete-webhook", () => ({
  useDeleteWebhook: () => ({ remove: async () => true, deleting: null }),
}));
vi.mock("@/features/webhooks/hooks/use-webhook-event-types", () => ({
  useWebhookEventTypes: () => ({
    eventTypes: ["deploy_started", "deploy_ended"],
    loading: false,
    error: undefined,
    retry: vi.fn(),
  }),
}));
vi.mock("@/features/webhooks/hooks/use-webhook-signing-secret", () => ({
  useWebhookSigningSecret: () => ({
    secret: "",
    error: undefined,
    retry: vi.fn(),
  }),
}));
vi.mock("@/features/webhooks/hooks/use-webhooks", () => ({
  useWebhooks: () => ({ endpoints: [], loading: false }),
}));

vi.mock("@/features/build-sources/hooks/use-update-build-source", async () => {
  const { useFakeSave } = await import("@/test/unsaved-changes");
  return {
    useUpdateBuildSource: () => {
      const { busy, save } = useFakeSave();
      return {
        update: ({ git, ...rest }: { git: object }) =>
          save({
            ...buildSource,
            ...rest,
            git: { ...buildSource.git, ...git },
          }),
        busy,
        nameTaken: false,
        clearNameTaken: vi.fn(),
      };
    },
  };
});
vi.mock("@/features/build-sources/hooks/use-delete-build-source", () => ({
  useDeleteBuildSource: () => ({ remove: async () => true, busy: false }),
}));
vi.mock("@/features/projects/hooks/use-projects", () => ({
  useProjects: () => ({ projects: [], loading: false }),
}));
vi.mock("@/features/git/hooks/use-branch-check", () => ({
  useBranchCheck: (target: { branch: string } | null) => ({
    error: null,
    held: false,
    checking: false,
    check: async () => target?.branch ?? null,
  }),
}));

vi.mock(
  "@/features/registry-credentials/hooks/use-registry-credentials",
  () => ({
    useRegistryCredentials: () => ({
      credentials: [{ id: "rgc-1", name: "GHCR", host: "ghcr.io" }],
      loading: false,
      error: undefined,
      refetch: vi.fn(),
    }),
  }),
);
vi.mock("@/features/services/hooks/use-registry-credential", async () => {
  const { useFakeSave } = await import("@/test/unsaved-changes");
  return {
    useRegistryCredential: () => {
      const { busy, save } = useFakeSave();
      return {
        setRegistryCredential: async (_id: string, value: string) => {
          await save(value);
          return true;
        },
        busy,
      };
    },
  };
});
vi.mock("@/features/services/hooks/use-build-filter", async () => {
  const { useFakeSave } = await import("@/test/unsaved-changes");
  return {
    useBuildFilter: () => {
      const { busy, save } = useFakeSave();
      return {
        setBuildFilter: async (
          _id: string,
          paths: string[],
          ignoredPaths: string[],
        ) => {
          await save({ paths, ignoredPaths });
          return true;
        },
        busy,
      };
    },
  };
});
vi.mock("@/features/workspaces/hooks/use-rename-workspace", async () => {
  const { useFakeSave } = await import("@/test/unsaved-changes");
  return {
    useRenameWorkspace: () => {
      const { busy, save } = useFakeSave();
      return {
        rename: async (_id: string, name: string) => {
          await save({ ...WORKSPACE, name });
          return true;
        },
        busy,
        error: null,
      };
    },
  };
});
const workspaceEmail = vi.hoisted(() => ({ email: "owner@example.com" }));
vi.mock("@/features/workspaces/hooks/use-workspace-email", async () => {
  const { useFakeSave } = await import("@/test/unsaved-changes");
  return {
    useWorkspaceEmail: () => {
      const { busy, save } = useFakeSave();
      return {
        email: workspaceEmail.email,
        loading: false,
        busy,
        error: null,
        clearError: () => {},
        save: async (email: string) => {
          await save(email);
          workspaceEmail.email = email;
          return true;
        },
      };
    },
  };
});
vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => ({
    refetch: vi.fn(),
    workspaces: [],
    currentWorkspaceId: "tea-1",
  }),
}));
vi.mock("@/features/organizations/hooks/use-rename-organization", async () => {
  const { useFakeSave } = await import("@/test/unsaved-changes");
  return {
    useRenameOrganization: () => {
      const { busy, save } = useFakeSave();
      return {
        rename: async (name: string) => {
          await save(name);
          return true;
        },
        saving: busy,
      };
    },
  };
});
const billing = vi.hoisted(() => ({ email: "owner@example.com" }));
vi.mock("@/features/usage/hooks/use-billing-email", async () => {
  const { useFakeSave } = await import("@/test/unsaved-changes");
  return {
    useBillingEmail: () => {
      const { busy, save } = useFakeSave();
      return {
        billingEmail: { email: billing.email, configurable: true },
        loading: false,
        error: undefined,
        saving: busy,
        save: async (email: string) => {
          await save(email);
          billing.email = email;
          return true;
        },
      };
    },
  };
});
vi.mock("@/features/usage/hooks/use-billing-info", () => ({
  useBillingInfo: () => ({
    billingInfo: {
      workspaceId: "tea-1",
      customerReady: true,
      billTo: "acme",
      companyName: "",
      address: null,
      taxId: null,
    },
    loading: false,
    error: undefined,
    saving: false,
    save: vi.fn(),
  }),
}));
vi.mock("@/features/environments/hooks/use-update-environment", () => ({
  useUpdateEnvironment: () => ({ update: vi.fn(), saving: false }),
}));
vi.mock("@/features/environments/hooks/use-delete-environment", () => ({
  useDeleteEnvironment: () => ({ remove: vi.fn(), deleting: null }),
}));

const WEBHOOK: WebhookEndpointView = {
  id: "whk-1",
  name: "slack-bot",
  url: "https://example.com/hook",
  eventTypes: ["deploy_started"],
  enabled: true,
  disabledReason: "",
  createdAt: "2026-07-17T00:00:00Z",
  createdBy: "user@example.com",
};
const WORKSPACE: WorkspaceView = {
  id: "tea-1",
  name: "acme",
  slug: "acme",
  plan: "hobby",
  role: "admin",
  createdAt: null,
  requireTwoFactor: false,
  requireGoogleLogin: false,
  organization: null,
  primary: false,
  privacy: null,
};
const NODE_SOURCE = {
  id: "bds-1",
  name: "shared-api",
  kind: "git",
  projectId: null,
  dataCenter: null,
  serviceLinks: [],
  git: {
    repoUrl: "https://github.com/acme/shared-api",
    branch: "main",
    runtime: "node",
    buildCommand: "yarn",
    rootDir: "",
    dockerfilePath: "",
    dockerContext: "",
    registryCredentialId: "",
    buildFilter: { paths: ["src/**"], ignoredPaths: [] },
  },
  image: null,
} as unknown as BuildSourceView;
const DOCKER_SOURCE = {
  ...NODE_SOURCE,
  git: { ...NODE_SOURCE.git, runtime: "docker" },
} as BuildSourceView;
let buildSource = NODE_SOURCE;

const webhook = () => (
  <Stored initial={WEBHOOK}>
    {(endpoint) => <WebhookSettingsCard endpoint={endpoint} />}
  </Stored>
);
const settings = (source: BuildSourceView) => () => {
  buildSource = source;
  return (
    <Stored initial={source}>
      {(value) => (
        <BuildSourceDetailContext.Provider
          value={{
            buildSource: value,
            refetch: vi.fn(),
            buildLatestCommit: vi.fn(),
            buildingLatestCommit: false,
          }}
        >
          <BuildSourceSettingsTab />
        </BuildSourceDetailContext.Provider>
      )}
    </Stored>
  );
};
const node = settings(NODE_SOURCE);
const docker = settings(DOCKER_SOURCE);

/** Types `text` into the control called `name`, replacing what it held. */
const type = (name: string, text: string) => async (user: User) => {
  const input = screen.getAllByRole("textbox", { name })[0];
  await user.clear(input);
  if (text) await user.type(input, text);
};
const choose =
  (combobox: string | RegExp, option: string | RegExp) =>
  async (user: User) => {
    await user.click(screen.getByRole("combobox", { name: combobox }));
    await user.click(await screen.findByRole("option", { name: option }));
  };
const press = (name: string) => (user: User) =>
  user.click(screen.getByRole("button", { name }));
/** Opens an editable row with its pencil, then types into it (w22/162). */
const editRow =
  (pencil: string, name: string, text: string) => async (user: User) => {
    await press(pencil)(user);
    await type(name, text)(user);
  };
/** An open row's Save changes, before any other card's of that name. */
const saveRow = (user: User) =>
  user.click(screen.getAllByRole("button", { name: "Save changes" })[0]!);

interface Row {
  row: string;
  ui: () => ReactNode;
  /** The dialog's name for the field. */
  label: string;
  edit: (user: User) => Promise<unknown>;
  revert: (user: User) => Promise<unknown>;
  save: (user: User) => Promise<unknown>;
}

const saveSource = press("Save changes");
const GUARDED: Row[] = [
  {
    row: "webhook Name",
    ui: webhook,
    label: "Name",
    edit: editRow("Edit webhook name", "Name", "pager"),
    revert: type("Name", WEBHOOK.name),
    save: saveRow,
  },
  {
    // Render calls it Endpoint URL; the dialog says what the page does.
    row: "webhook Endpoint URL",
    ui: webhook,
    label: "Endpoint URL",
    edit: editRow(
      "Edit endpoint URL",
      "Endpoint URL",
      "https://example.com/new",
    ),
    revert: type("Endpoint URL", WEBHOOK.url),
    save: saveRow,
  },
  {
    row: "build source Name",
    ui: node,
    label: "Name",
    edit: type("Name", "renamed"),
    revert: press("Cancel"),
    save: saveSource,
  },
  {
    row: "build source Branch",
    ui: node,
    label: "Branch",
    edit: type("Branch", "next"),
    revert: type("Branch", "main"),
    save: saveSource,
  },
  {
    row: "build source Build Command",
    ui: node,
    label: "Build Command",
    edit: type("Build Command", "yarn build"),
    revert: type("Build Command", "yarn"),
    save: saveSource,
  },
  {
    row: "build source Build Filters",
    ui: node,
    label: "Build Filters",
    edit: type("Included Paths", "lib/**"),
    revert: type("Included Paths", "src/**"),
    save: saveSource,
  },
  {
    row: "build source Dockerfile Path",
    ui: docker,
    label: "Dockerfile Path",
    edit: type("Dockerfile Path", "api/Dockerfile"),
    revert: type("Dockerfile Path", ""),
    save: saveSource,
  },
  {
    row: "build source Docker context",
    ui: docker,
    label: "Docker Build Context Directory",
    edit: type("Docker Build Context Directory", "api"),
    revert: type("Docker Build Context Directory", ""),
    save: saveSource,
  },
  {
    row: "build source Registry Credential",
    ui: docker,
    label: "Registry Credential",
    edit: choose("Registry Credential", /GHCR/),
    revert: choose("Registry Credential", /^No credential|^None/),
    save: saveSource,
  },
  {
    row: "service Registry Credential",
    ui: () => (
      <Stored initial="">
        {(id) => (
          <RegistryCredentialRow serviceId="web" registryCredentialId={id} />
        )}
      </Stored>
    ),
    label: "Registry Credential",
    edit: choose("Registry Credential", /GHCR/),
    revert: choose("Registry Credential", /^No credential|^None/),
    save: press("Save credential"),
  },
  {
    row: "service Build Filters",
    ui: () => (
      <Stored initial={{ paths: ["src/**"], ignoredPaths: [] as string[] }}>
        {(buildFilter) => (
          <BuildSection
            {...({
              serviceId: "web",
              repo: "https://github.com/acme/web",
              branch: "main",
              rootDir: "",
              runtime: "node",
              buildFilter,
            } as unknown as Parameters<typeof BuildSection>[0])}
          />
        )}
      </Stored>
    ),
    label: "Build Filters",
    edit: type("Included Paths", "lib/**"),
    revert: press("Cancel"),
    save: press("Save Build Filters"),
  },
  {
    row: "workspace name",
    ui: () => (
      <Stored initial={WORKSPACE}>
        {(workspace) => <WorkspaceDetailsCard workspace={workspace} />}
      </Stored>
    ),
    label: "Name",
    edit: editRow("Edit workspace name", "Name", "globex"),
    revert: press("Cancel"),
    save: saveRow,
  },
  {
    row: "workspace email",
    ui: () => (
      <Stored initial="">
        {() => <WorkspaceEmailField workspaceId="tea-1" canEdit />}
      </Stored>
    ),
    label: "Email",
    edit: editRow("Edit workspace email", "Email", "team@example.com"),
    revert: type("Email", "owner@example.com"),
    save: saveRow,
  },
  {
    row: "organization name",
    ui: () => (
      <Stored initial="Acme">
        {(name) => (
          <OrganizationNameCard organizationId="org-1" name={name} canRename />
        )}
      </Stored>
    ),
    label: "Name",
    edit: editRow("Edit organization name", "Name", "Globex"),
    revert: type("Name", "Acme"),
    save: saveRow,
  },
  {
    row: "billing email",
    ui: () => (
      <Stored initial="">
        {() => <BillingEmailCardView workspaceId="tea-1" />}
      </Stored>
    ),
    label: "Billing email",
    edit: async (user) => {
      await press("Edit")(user);
      await type("Email address", "finance@example.com")(user);
    },
    revert: press("Cancel"),
    save: press("Save"),
  },
];

beforeEach(() => {
  server.answer = Promise.resolve();
  billing.email = "owner@example.com";
  workspaceEmail.email = "owner@example.com";
  vi.mocked(useCapabilities).mockReturnValue(mockCapabilities());
});

describe.each(GUARDED)("$row", ({ ui, label, edit, revert, save }) => {
  it("asks by name before it is left, until it is changed back", async () => {
    const page = await renderGuarded(ui());
    await edit(page.user);
    await page.expectHeld(`the ${label} field`);
    await revert(page.user);
    await page.expectNotHeld();
  });

  it("does not ask while it saves", async () => {
    server.answer = new Promise(() => {});
    const page = await renderGuarded(ui());
    await edit(page.user);
    await save(page.user);
    await page.expectNotHeld();
  });

  it("does not ask once saved", async () => {
    const page = await renderGuarded(ui());
    const store = vi.spyOn(server, "store");
    await edit(page.user);
    await save(page.user);
    await waitFor(() => expect(store).toHaveBeenCalledOnce());
    await page.expectNotHeld();
  });
});

describe("a build source's fields together", () => {
  it("names each edited field, and Root Directory by its own label", async () => {
    const page = await renderGuarded(node());
    await type("Name", "renamed")(page.user);
    await type("Root Directory", "api")(page.user);
    await page.expectHeld("the Name and Root Directory fields");
    await waitFor(() =>
      expect(screen.getByRole("textbox", { name: "Name" })).toHaveFocus(),
    );
  });
});

it("Keep editing goes back to the first of Build Filters' paths", async () => {
  const page = await renderGuarded(node());
  await type("Included Paths", "lib/**")(page.user);
  await page.expectHeld("the Build Filters field");
  await waitFor(() =>
    expect(
      screen.getByRole("textbox", { name: "Included Paths" }),
    ).toHaveFocus(),
  );
});

describe("what Render leaves without asking", () => {
  it.each<[string, () => ReactNode, (user: User) => Promise<unknown>]>([
    [
      "a webhook's Subscribed Events",
      webhook,
      (user) =>
        user.click(screen.getByRole("checkbox", { name: "Deploy Ended" })),
    ],
    [
      "a build source's repository",
      node,
      type("Repository URL", "https://github.com/acme/other"),
    ],
    ["a build source's runtime", node, choose("Runtime", /Go/)],
    [
      "a service's instance count",
      () => <ManualScalingSection serviceId="web" replicas={2} plan="pro" />,
      async (user) => {
        const count = screen.getByRole("spinbutton", { name: "Instances" });
        await user.clear(count);
        await user.type(count, "3");
      },
    ],
    [
      "an environment's name",
      () => (
        <EnvironmentNameCard
          environment={{
            id: "evm-1",
            projectId: "prj-1",
            name: "staging",
            ownerId: "tea-1",
            createdAt: null,
            serviceIds: [],
            databaseIds: [],
            keyValueIds: [],
            envGroupIds: [],
            protectedStatus: "unprotected",
            networkIsolationEnabled: false,
            ipAllowListEntries: [],
          }}
        />
      ),
      async (user) => {
        await press("Edit")(user);
        await type("Environment name", "qa")(user);
      },
    ],
    [
      "the billing info dialog",
      () => <BillingInfoCardView workspaceId="tea-1" />,
      async (user) => {
        await press("Add billing info")(user);
        const dialog = await screen.findByRole("dialog");
        await user.type(within(dialog).getAllByRole("textbox")[0], "Acme");
      },
    ],
  ])("%s", async (_name, ui, edit) => {
    const page = await renderGuarded(ui());
    await edit(page.user);
    await page.expectNotHeld();
  });
});

// Whole pages, too large to edit here: none may register a field.
const UNGUARDED_FORMS = import.meta.glob<string>(
  [
    "/src/features/services/pages/new-service-page.tsx",
    "/src/features/services/components/autoscaling-section.tsx",
    "/src/features/blueprints/pages/new-blueprint-page.tsx",
    "/src/features/agent-automations/components/automation-form.tsx",
    "/src/features/environments/components/environment-networking-card.tsx",
  ],
  { eager: true, query: "?raw", import: "default" },
);

it("no form Render leaves unguarded registers a field", () => {
  expect(Object.keys(UNGUARDED_FORMS)).toHaveLength(5);
  for (const [path, source] of Object.entries(UNGUARDED_FORMS)) {
    expect(source, path).not.toMatch(
      /useUnsaved(Changes|Field)Warning|<EditableFieldRow/,
    );
  }
});

describe("deleting what an edited field belongs to", () => {
  it.each([
    [
      "webhook",
      webhook,
      editRow("Edit webhook name", "Name", "renamed"),
      "Delete Webhook",
      "delete webhook slack-bot",
    ],
    [
      "build source",
      node,
      type("Name", "renamed"),
      "Delete Build Source",
      "sudo delete build source shared-api",
    ],
  ])(
    "leaves a deleted %s without asking",
    async (_, ui, edit, button, phrase) => {
      const page = await renderGuarded(ui());
      await edit(page.user);
      await page.user.click(screen.getByRole("button", { name: button }));
      const dialog = await screen.findByRole("alertdialog");
      await page.user.type(within(dialog).getByRole("textbox"), phrase);
      await page.user.click(
        within(dialog).getByRole("button", { name: button }),
      );
      expect(
        await screen.findByRole("heading", { name: "Elsewhere" }),
      ).toBeInTheDocument();
      expect(screen.queryByText("Discard unsaved changes?")).toBeNull();
    },
  );
});
