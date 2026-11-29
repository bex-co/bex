import { describe, it, expect, vi, beforeAll, beforeEach } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { CombinedGraphQLErrors } from "@apollo/client/errors";
import { EnvironmentSection } from "@/features/environments/components/environment-section";
import { ProjectEnvironmentSectionSkeleton } from "@/common/components/route-skeletons";
import { SECTION_FILTER_STORAGE_KEY } from "@/features/environments/lib/section-filter";
import { memoryStorage } from "@/test/mocks/storage";
import type { EnvironmentView } from "@/features/environments/hooks/use-environments";
import type { EnvGroupView } from "@/features/env-groups/types";
import type { ServiceView } from "@/features/services/types";

// The create links, as the router would write them, and Generate
// Blueprint's navigation (w3/m681).
const navigate = vi.hoisted(() => vi.fn());
vi.mock("@tanstack/react-router", () => ({
  useNavigate: () => navigate,
  Link: ({
    children,
    to,
    search,
    params,
    ...rest
  }: React.ComponentProps<"a"> & {
    to: string;
    search?: Record<string, string>;
    params?: Record<string, string>;
  }) => {
    const path = Object.entries(params ?? {}).reduce(
      (built, [key, value]) => built.replace(`$${key}`, value),
      to,
    );
    return (
      <a
        href={search ? `${path}?${new URLSearchParams(search)}` : path}
        {...rest}
      >
        {children}
      </a>
    );
  },
}));

// The caller's role (w3/m281): unset, every action is open, as the fallback
// capabilities answer; a test sets a Developer or a Viewer.
const role = vi.hoisted(() => ({
  current: null as null | { canManage: boolean; createReason?: string },
}));
vi.mock(
  "@/features/capabilities/hooks/use-capabilities",
  async (importOriginal) => {
    const actual =
      await importOriginal<
        typeof import("@/features/capabilities/hooks/use-capabilities")
      >();
    return {
      ...actual,
      useCapabilities: () => ({
        loaded: role.current !== null,
        canManage: role.current?.canManage ?? false,
        denied: (action: string) =>
          action === "can_manage" &&
          role.current !== null &&
          !role.current.canManage,
        reasonKey: (action: string) =>
          action === "can_create" ? role.current?.createReason : undefined,
      }),
    };
  },
);

beforeAll(() => {
  if (!Element.prototype.hasPointerCapture) {
    Element.prototype.hasPointerCapture = () => false;
  }
  if (!Element.prototype.releasePointerCapture) {
    Element.prototype.releasePointerCapture = () => {};
  }
});
// The ••• menu's isolation toggle saves through Render's updateEnvironment
// patch (w1/m683).
const update = vi.fn();
vi.mock("@/features/environments/hooks/use-update-environment", () => ({
  useUpdateEnvironment: () => ({ update, saving: false }),
}));

const toast = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn() }));
vi.mock("sonner", () => ({ toast }));

// The workspace plan the menu's plan gate reads (Pro unless a test says).
const workspace = vi.hoisted(() => ({ plan: "pro" }));
vi.mock("@/features/workspaces/context", () => ({
  useWorkspace: () => ({
    currentWorkspace: { name: "acme", plan: workspace.plan },
  }),
}));

const setServices = vi.fn();
const setDatabases = vi.fn();
const setKeyValues = vi.fn();
const setEnvGroups = vi.fn();
vi.mock("@/features/environments/hooks/use-set-environment-services", () => ({
  useSetEnvironmentServices: () => ({ setServices, busyId: null }),
}));
vi.mock("@/features/environments/hooks/use-set-environment-databases", () => ({
  useSetEnvironmentDatabases: () => ({ setDatabases, busyId: null }),
}));
vi.mock("@/features/environments/hooks/use-set-environment-keyvalues", () => ({
  useSetEnvironmentKeyValues: () => ({ setKeyValues, busyId: null }),
}));
vi.mock("@/features/environments/hooks/use-set-environment-env-groups", () => ({
  useSetEnvironmentEnvGroups: () => ({ setEnvGroups, busyId: null }),
}));
// w22/m603: a selected sandbox group moves through its own writer.
const setGroupsEnvironment = vi.fn(async () => new Set<string>());
vi.mock(
  "@/features/sandbox-groups/hooks/use-set-sandbox-group-environment",
  () => ({
    useSetSandboxGroupEnvironment: () => ({
      setGroupsEnvironment,
      busyId: null,
    }),
  }),
);

// Move to the workspace ungroups through its own writer (w1/m685).
const ungroup = vi.fn(async (_project: unknown, rows: unknown[]) => rows);
vi.mock("@/features/projects/hooks/use-ungroup-resources", () => ({
  useUngroupResources: () => ({ ungroup, ungrouping: false }),
}));

// w4/m238: the card consults the stranded-link guard before a bulk move.
// Default: reads resolved, nothing stranded — individual tests override
// strandedFor to exercise the confirmation.
const strandedFor = vi.fn(() => [] as unknown[]);
const guardReady = { current: true };
vi.mock("@/features/env-groups/hooks/use-stranded-link-guard", () => ({
  useStrandedLinkGuard: () => ({
    groups: [],
    ready: guardReady.current,
    loading: false,
    error: undefined,
    retry: () => undefined,
    strandedFor,
    scopeNameFor: () => "Project / Production",
  }),
}));

// Render's Move Services modal has its own tests; here it only says whether
// the section opened it.
const moveServices = vi.fn();
vi.mock("@/features/environments/components/move-services-dialog", () => ({
  MoveServicesDialog: (props: { open: boolean }) => {
    moveServices(props);
    return null;
  },
}));
vi.mock("@/features/projects/components/resource-table", () => ({
  resourceSelectionKey: (row: { kind: string; id: string }) =>
    `${row.kind}:${row.id}`,
  // The section draws two tables (w1/m682): its resources, and its env
  // groups. Each adds to the one selection, as the real table's checkboxes do.
  ResourceTable: ({
    rows,
    envGroupColumns,
    selectedKeys,
    onSelectedKeysChange,
  }: {
    rows: Array<{ kind: string; id: string; name: string }>;
    envGroupColumns?: boolean;
    selectedKeys?: ReadonlySet<string>;
    onSelectedKeysChange?: (keys: Set<string>) => void;
  }) => {
    const table = envGroupColumns ? "groups" : "rows";
    const add = (picked: typeof rows) =>
      onSelectedKeysChange?.(
        new Set([
          ...(selectedKeys ?? []),
          ...picked.map((row) => `${row.kind}:${row.id}`),
        ]),
      );
    return (
      <div data-testid={envGroupColumns ? "env-group-table" : "resource-table"}>
        {rows.map((row) => row.name).join(",")}
        {onSelectedKeysChange && rows[0] ? (
          <>
            <button onClick={() => add([rows[0]])}>
              select first {table.slice(0, -1)}
            </button>
            <button onClick={() => add(rows)}>select all {table}</button>
          </>
        ) : null}
      </div>
    );
  },
}));

// An environment with no resolvable resources renders the empty state instead
// of the shared ResourceTable (which pulls in service row-actions + Apollo).
const env: EnvironmentView = {
  id: "env-1",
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
};

// A complete ServiceView row for the environment's resource table. The tests
// only read id/name/phase, but the prop is a full ServiceView.
const apiService: ServiceView = {
  id: "srv-api",
  name: "Public API",
  slug: null,
  type: "web_service",
  suspended: false,
  phase: "Running",
  url: "",
  internalAddress: null,
  createdAt: null,
  sshAddress: null,
  replicas: 1,
  revision: "r1",
  plan: null,
  idleTTLSeconds: null,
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
  maxShutdownDelaySeconds: null,
  preDeployCommand: null,
  renderSubdomainPolicy: null,
  publishPath: null,
  routes: [],
  headers: [],
  ipAllowList: null,
  ipAllowListEntries: null,
  maintenanceMode: null,
  outboundIps: null,
};

function renderSection(
  props: Partial<React.ComponentProps<typeof EnvironmentSection>> = {},
) {
  return render(
    <EnvironmentSection
      projectName="shop"
      environment={env}
      services={[]}
      databases={[]}
      keyValues={[]}
      servicePending={null}
      onRunServiceAction={vi.fn()}
      onDatabaseDeleted={vi.fn()}
      onKeyValueDeleted={vi.fn()}
      {...props}
    />,
  );
}

beforeEach(() => {
  // The section keeps its switcher choice in localStorage (w1/m682).
  vi.stubGlobal("localStorage", memoryStorage());
  role.current = null;
  workspace.plan = "pro";
  update.mockReset();
  update.mockResolvedValue({ ok: true });
  toast.success.mockReset();
  toast.error.mockReset();
  for (const mutate of [
    setServices,
    setDatabases,
    setKeyValues,
    setEnvGroups,
  ]) {
    mutate.mockReset();
    mutate.mockResolvedValue(true);
  }
});

const sharedGroup: EnvGroupView = {
  id: "evg-shared",
  name: "shared",
  ownerId: "tea-1",
  environmentId: env.id,
  createdAt: null,
  updatedAt: null,
  revision: "1",
  availability: null,
  serviceLinks: [],
  envVarKeys: [],
  secretFileNames: [],
};

const switcherButton = (name: RegExp) =>
  within(screen.getByRole("group", { name: "Resource type" })).getByRole(
    "button",
    { name },
  );

describe("EnvironmentSection", () => {
  it("is a section named by its h2, with Render's empty state", () => {
    renderSection();
    const section = screen.getByRole("region", { name: "staging" });
    expect(
      within(section).getByRole("heading", { level: 2, name: "staging" }),
    ).toBeVisible();
    expect(
      within(section).getByRole("heading", {
        level: 3,
        name: "staging is empty",
      }),
    ).toBeVisible();
    // Nothing in the workspace to move: Render offers only creating.
    expect(
      screen.getByText("Kickstart your environment by creating a new service."),
    ).toBeVisible();
    // Render's service-type chooser in this environment (w1/m684).
    expect(
      screen.getByRole("link", { name: "Create new service" }),
    ).toHaveAttribute("href", "/project/prj-1/environment/env-1/new");
    expect(
      screen.queryByRole("button", { name: "Move existing services" }),
    ).toBeNull();
    expect(screen.queryByText("Protected environment")).toBeNull();
  });

  it("offers moving into an empty environment when the workspace has resources", async () => {
    const user = userEvent.setup();
    renderSection({ services: [apiService] });
    expect(
      screen.getByText(
        "Kickstart your environment by creating a new service or by moving an existing one.",
      ),
    ).toBeVisible();
    await user.click(
      screen.getByRole("button", { name: "Move existing services" }),
    );
    expect(moveServices).toHaveBeenLastCalledWith(
      expect.objectContaining({ open: true }),
    );
  });

  // Render disables both with the permission's message; bex's reasons are
  // the protected-placement rule (w3/m281) and the role's.
  it.each([
    {
      who: "a Developer in a protected environment",
      caller: { canManage: false },
      protectedStatus: "protected",
      reason:
        "Only an admin can create resources in a protected environment or move them into or out of it.",
    },
    {
      who: "a Viewer",
      caller: {
        canManage: false,
        createReason: "capabilities.reasonCanCreate",
      },
      protectedStatus: "unprotected",
      reason: null,
    },
  ])(
    "disables the empty state's actions for $who",
    async ({ caller, protectedStatus, reason }) => {
      role.current = caller;
      const user = userEvent.setup();
      renderSection({
        services: [apiService],
        environment: { ...env, protectedStatus },
      });
      const create = screen.getByRole("button", { name: "Create new service" });
      const move = screen.getByRole("button", {
        name: "Move existing services",
      });
      expect(create).toBeDisabled();
      expect(move).toBeDisabled();
      expect(
        screen.queryByRole("link", { name: "Create new service" }),
      ).toBeNull();
      if (reason) {
        await user.hover(create.parentElement!);
        expect(await screen.findByRole("tooltip")).toHaveTextContent(reason);
      }
    },
  );

  it("keeps the empty state's actions for a Developer in an unprotected environment", () => {
    role.current = { canManage: false };
    renderSection({ services: [apiService] });
    expect(
      screen.getByRole("link", { name: "Create new service" }),
    ).toBeVisible();
    expect(
      screen.getByRole("button", { name: "Move existing services" }),
    ).toBeEnabled();
  });

  it("names a protected environment as Render does", () => {
    renderSection({ environment: { ...env, protectedStatus: "protected" } });
    expect(screen.getByText("Protected environment")).toBeVisible();
    expect(
      screen.getByRole("heading", { level: 2, name: "staging" }),
    ).toBeVisible();
  });

  // Render counts services, Postgres, Key Value and sandbox groups under
  // Services, and keeps env groups in a table of their own.
  it("counts Render's three categories and draws env groups in their own table", () => {
    renderSection({
      services: [apiService],
      envGroups: [sharedGroup],
      environment: {
        ...env,
        serviceIds: ["srv-api"],
        envGroupIds: ["evg-shared"],
      },
    });
    expect(switcherButton(/^All/)).toHaveTextContent("All (2)");
    expect(switcherButton(/^Services/)).toHaveTextContent("Services (1)");
    expect(switcherButton(/^Env Groups/)).toHaveTextContent("Env Groups (1)");
    expect(screen.getByTestId("resource-table")).toHaveTextContent(
      "Public API",
    );
    expect(screen.getByTestId("env-group-table")).toHaveTextContent("shared");
  });

  it("searches only its own rows, by name or id", async () => {
    const user = userEvent.setup();
    renderSection({
      services: [apiService],
      envGroups: [sharedGroup],
      environment: {
        ...env,
        serviceIds: ["srv-api"],
        envGroupIds: ["evg-shared"],
      },
    });
    await user.type(
      screen.getByRole("searchbox", { name: "Search resources in staging" }),
      "evg-",
    );
    expect(screen.queryByTestId("resource-table")).toBeNull();
    expect(screen.getByTestId("env-group-table")).toHaveTextContent("shared");
    // Counts are the section's, before search.
    expect(switcherButton(/^All/)).toHaveTextContent("All (2)");

    await user.clear(
      screen.getByRole("searchbox", { name: "Search resources in staging" }),
    );
    await user.type(
      screen.getByRole("searchbox", { name: "Search resources in staging" }),
      "missing",
    );
    expect(screen.getByRole("status")).toHaveTextContent(
      "No matching resources",
    );
  });

  it("shows only the chosen category, and Render's sentence for no env groups", async () => {
    const user = userEvent.setup();
    renderSection({
      services: [apiService],
      environment: { ...env, serviceIds: ["srv-api"] },
    });
    await user.click(switcherButton(/^Env Groups/));
    expect(switcherButton(/^Env Groups/)).toHaveAttribute(
      "aria-pressed",
      "true",
    );
    expect(screen.queryByTestId("resource-table")).toBeNull();
    expect(
      screen.getByText("This environment has no env groups."),
    ).toBeVisible();

    await user.click(switcherButton(/^Services/));
    expect(screen.getByTestId("resource-table")).toBeVisible();
    expect(
      screen.queryByText("This environment has no env groups."),
    ).toBeNull();
  });

  it("bulk-moves selected rows while preserving unrelated target members", async () => {
    const user = userEvent.setup();
    const production: EnvironmentView = {
      ...env,
      id: "env-2",
      name: "production",
      serviceIds: ["srv-existing"],
    };
    renderSection({
      services: [apiService],
      environment: { ...env, serviceIds: ["srv-api"] },
      allEnvironments: [{ ...env, serviceIds: ["srv-api"] }, production],
    });

    await user.click(screen.getByRole("button", { name: "select first row" }));
    await user.click(
      screen.getByRole("combobox", {
        name: "Move selected resources to environment",
      }),
    );
    await user.click(screen.getByRole("option", { name: "production" }));
    await user.click(screen.getByRole("button", { name: "Move" }));

    expect(setServices).toHaveBeenCalledWith("env-2", "production", [
      "srv-existing",
      "srv-api",
    ]);
    expect(screen.getByText("Selected: 0")).toBeInTheDocument();
  });

  // w1/m685: Render's Move offers the workspace on a project's page, also when
  // the project has no other environment to move to.
  it("moves the selection to the workspace, out of its project", async () => {
    const user = userEvent.setup();
    ungroup.mockClear();
    strandedFor.mockReset();
    strandedFor.mockReturnValue([]);
    renderSection({
      services: [apiService],
      environment: { ...env, serviceIds: ["srv-api"] },
    });
    await user.click(screen.getByRole("button", { name: "select first row" }));
    await user.click(
      screen.getByRole("combobox", {
        name: "Move selected resources to environment",
      }),
    );
    expect(
      screen.getAllByRole("option").map((option) => option.textContent),
    ).toEqual(["acme"]);
    await user.click(screen.getByRole("option", { name: "acme" }));
    await user.click(screen.getByRole("button", { name: "Move" }));

    expect(ungroup).toHaveBeenCalledWith({ id: "prj-1", name: "shop" }, [
      expect.objectContaining({ kind: "service", id: "srv-api" }),
    ]);
    expect(strandedFor).toHaveBeenCalledWith(["srv-api"], null, {
      groupIds: [],
      destinationServiceIds: [],
    });
    expect(setServices).not.toHaveBeenCalled();
    expect(screen.getByText("Selected: 0")).toBeInTheDocument();
  });

  it("asks before a move to the workspace that strands a linked group, then runs it", async () => {
    const user = userEvent.setup();
    ungroup.mockClear();
    ungroup.mockResolvedValueOnce([]);
    strandedFor.mockReset();
    strandedFor.mockReturnValue([
      { id: "evg-1", name: "prod-group", environmentId: "env-1" },
    ]);
    renderSection({
      services: [apiService],
      environment: { ...env, serviceIds: ["srv-api"] },
    });
    await user.click(screen.getByRole("button", { name: "select first row" }));
    await user.click(
      screen.getByRole("combobox", {
        name: "Move selected resources to environment",
      }),
    );
    await user.click(screen.getByRole("option", { name: "acme" }));
    await user.click(screen.getByRole("button", { name: "Move" }));
    expect(await screen.findByText("prod-group")).toBeInTheDocument();
    expect(ungroup).not.toHaveBeenCalled();
    await user.click(screen.getByRole("button", { name: "Move anyway" }));
    expect(ungroup).toHaveBeenCalledOnce();
    // It did not leave, so it stays selected for a retry.
    expect(screen.getByText("Selected: 1")).toBeInTheDocument();
  });

  it("confirms before a bulk move that strands a linked group (w4/m238)", async () => {
    strandedFor.mockReset();
    strandedFor.mockReturnValue([
      { id: "evg-1", name: "prod-group", environmentId: "env-1" },
    ]);
    const user = userEvent.setup();
    const production: EnvironmentView = {
      ...env,
      id: "env-2",
      name: "production",
      serviceIds: ["srv-existing"],
    };
    renderSection({
      services: [apiService],
      environment: { ...env, serviceIds: ["srv-api"] },
      allEnvironments: [{ ...env, serviceIds: ["srv-api"] }, production],
    });

    await user.click(screen.getByRole("button", { name: "select first row" }));
    await user.click(
      screen.getByRole("combobox", {
        name: "Move selected resources to environment",
      }),
    );
    await user.click(screen.getByRole("option", { name: "production" }));
    await user.click(screen.getByRole("button", { name: "Move" }));

    // The confirmation names the stranded group and writes nothing yet.
    expect(
      await screen.findByText("This move leaves linked groups behind"),
    ).toBeInTheDocument();
    expect(screen.getByText("prod-group")).toBeInTheDocument();
    expect(setServices).not.toHaveBeenCalled();

    // Cancel: still no write.
    await user.click(screen.getByRole("button", { name: "Cancel" }));
    expect(setServices).not.toHaveBeenCalled();

    // Again, and confirm: exactly one write, to the chosen target.
    await user.click(screen.getByRole("button", { name: "Move" }));
    await user.click(
      await screen.findByRole("button", { name: "Move anyway" }),
    );
    expect(setServices).toHaveBeenCalledTimes(1);
    expect(setServices).toHaveBeenCalledWith("env-2", "production", [
      "srv-existing",
      "srv-api",
    ]);
  });

  it("moves immediately when no linked group is stranded (w4/m238)", async () => {
    strandedFor.mockReset();
    strandedFor.mockReturnValue([]);
    const user = userEvent.setup();
    const production: EnvironmentView = {
      ...env,
      id: "env-2",
      name: "production",
      serviceIds: ["srv-existing"],
    };
    renderSection({
      services: [apiService],
      environment: { ...env, serviceIds: ["srv-api"] },
      allEnvironments: [{ ...env, serviceIds: ["srv-api"] }, production],
    });
    await user.click(screen.getByRole("button", { name: "select first row" }));
    await user.click(
      screen.getByRole("combobox", {
        name: "Move selected resources to environment",
      }),
    );
    await user.click(screen.getByRole("option", { name: "production" }));
    await user.click(screen.getByRole("button", { name: "Move" }));
    expect(setServices).toHaveBeenCalledTimes(1);
    expect(
      screen.queryByText("This move leaves linked groups behind"),
    ).toBeNull();
  });

  it("retains only failed kinds after a truthful partial bulk Move", async () => {
    setDatabases.mockResolvedValue(false);
    const user = userEvent.setup();
    const production: EnvironmentView = {
      ...env,
      id: "env-2",
      name: "production",
    };
    renderSection({
      services: [apiService],
      databases: [
        {
          id: "dpg-main",
          name: "Main DB",
          status: "available",
          plan: null,
          version: "16",
          diskSizeGB: 1,
          createdAt: null,
          public: false,
          suspended: "not_suspended",
        },
      ],
      environment: {
        ...env,
        serviceIds: ["srv-api"],
        databaseIds: ["dpg-main"],
      },
      allEnvironments: [
        { ...env, serviceIds: ["srv-api"], databaseIds: ["dpg-main"] },
        production,
      ],
    });

    await user.click(screen.getByRole("button", { name: "select all rows" }));
    await user.click(
      screen.getByRole("combobox", {
        name: "Move selected resources to environment",
      }),
    );
    await user.click(screen.getByRole("option", { name: "production" }));
    await user.click(screen.getByRole("button", { name: "Move" }));

    expect(setServices).toHaveBeenCalled();
    expect(setDatabases).toHaveBeenCalled();
    expect(screen.getByText("Selected: 1")).toBeInTheDocument();
  });

  // w4/564: a group selected with its services moves with them — the guard
  // is told so — and its write waits for theirs, since bex-api refuses a
  // group whose linked services are still elsewhere.
  it("moves a service with its group, the group after the service", async () => {
    strandedFor.mockReset();
    strandedFor.mockReturnValue([]);
    let serviceSettled = false;
    setServices.mockImplementation(async () => {
      await new Promise((resolve) => setTimeout(resolve, 0));
      serviceSettled = true;
      return true;
    });
    let groupStartedAfterService: boolean | null = null;
    setEnvGroups.mockImplementation(async () => {
      groupStartedAfterService = serviceSettled;
      return true;
    });
    const user = userEvent.setup();
    const linked: EnvGroupView = {
      id: "evg-shared",
      name: "shared",
      ownerId: "tea-1",
      environmentId: env.id,
      createdAt: null,
      updatedAt: null,
      revision: "1",
      availability: null,
      serviceLinks: ["srv-api"],
      envVarKeys: [],
      secretFileNames: [],
    };
    const source: EnvironmentView = {
      ...env,
      serviceIds: ["srv-api"],
      envGroupIds: ["evg-shared"],
    };
    const production: EnvironmentView = {
      ...env,
      id: "env-2",
      name: "production",
    };
    renderSection({
      services: [apiService],
      envGroups: [linked],
      environment: source,
      allEnvironments: [source, production],
    });

    await user.click(screen.getByRole("button", { name: "select all rows" }));
    await user.click(screen.getByRole("button", { name: "select all groups" }));
    await user.click(
      screen.getByRole("combobox", {
        name: "Move selected resources to environment",
      }),
    );
    await user.click(screen.getByRole("option", { name: "production" }));
    await user.click(screen.getByRole("button", { name: "Move" }));

    await waitFor(() => expect(setEnvGroups).toHaveBeenCalled());
    expect(strandedFor).toHaveBeenCalledWith(["srv-api"], "env-2", {
      groupIds: ["evg-shared"],
      destinationServiceIds: [],
    });
    expect(groupStartedAfterService).toBe(true);
    expect(
      screen.queryByText("This move leaves linked groups behind"),
    ).not.toBeInTheDocument();
  });

  // w4/m206: a two-group move timed out after moving one group. The next
  // read removed that group from this environment, but its selection key
  // survived: one row on screen, "Selected: 2", Move enabled.
  it("counts only selections still in this environment once a failed move has partly applied", async () => {
    setEnvGroups.mockResolvedValue(false);
    const user = userEvent.setup();
    const group = (id: string, name: string): EnvGroupView => ({
      id,
      name,
      ownerId: "tea-1",
      environmentId: env.id,
      createdAt: null,
      updatedAt: null,
      revision: "1",
      availability: null,
      serviceLinks: [],
      envVarKeys: [],
      secretFileNames: [],
    });
    const envGroups = [
      group("evg-first", "first"),
      group("evg-second", "second"),
    ];
    const right: EnvironmentView = { ...env, id: "env-2", name: "right" };
    const left = (envGroupIds: string[]): EnvironmentView => ({
      ...env,
      envGroupIds,
    });
    const card = (source: EnvironmentView) => (
      <EnvironmentSection
        projectName="shop"
        environment={source}
        services={[]}
        databases={[]}
        keyValues={[]}
        envGroups={envGroups}
        allEnvironments={[source, right]}
        servicePending={null}
        onRunServiceAction={vi.fn()}
        onDatabaseDeleted={vi.fn()}
        onKeyValueDeleted={vi.fn()}
      />
    );
    const { rerender } = render(card(left(["evg-first", "evg-second"])));

    await user.click(screen.getByRole("button", { name: "select all groups" }));
    expect(screen.getByText("Selected: 2")).toBeInTheDocument();
    // A row hidden only by the search stays selected.
    const search = screen.getByRole("searchbox", {
      name: "Search resources in staging",
    });
    await user.type(search, "second");
    expect(screen.getByText("Selected: 2")).toBeInTheDocument();
    await user.clear(search);

    await user.click(
      screen.getByRole("combobox", {
        name: "Move selected resources to environment",
      }),
    );
    await user.click(screen.getByRole("option", { name: "right" }));
    await user.click(screen.getByRole("button", { name: "Move" }));
    expect(setEnvGroups).toHaveBeenCalledWith("env-2", "right", [
      "evg-first",
      "evg-second",
    ]);
    // The write failed as far as the client knows: both stay selected…
    expect(screen.getByText("Selected: 2")).toBeInTheDocument();

    // …until the placement read shows the first group has left.
    rerender(card(left(["evg-second"])));
    expect(screen.getByText("Selected: 1")).toBeInTheDocument();
    setEnvGroups.mockClear();
    await user.click(screen.getByRole("button", { name: "Move" }));
    expect(setEnvGroups).toHaveBeenCalledWith("env-2", "right", ["evg-second"]);

    // The acknowledgment-lost case: both arrived, nothing is left to move.
    rerender(card(left([])));
    expect(screen.queryByText(/Selected: [12]/)).not.toBeInTheDocument();
  });

  // w3/m681: Render's environment menu exports the environment's services and
  // datastores, titled for the project and environment; bex offers it in the
  // ••• menu until w1/m684 brings the New menu.
  it("opens the Create Blueprint page with the environment's services and datastores", async () => {
    navigate.mockReset();
    const user = userEvent.setup();
    renderSection({
      projectName: "shop",
      services: [apiService],
      databases: [
        {
          id: "dpg-main",
          name: "Main DB",
          status: "available",
          plan: null,
          version: "16",
          diskSizeGB: 1,
          createdAt: null,
          public: false,
          suspended: "not_suspended",
        },
      ],
      envGroups: [sharedGroup],
      environment: {
        ...env,
        serviceIds: ["srv-api"],
        databaseIds: ["dpg-main"],
        envGroupIds: ["evg-shared"],
      },
    });

    await user.click(screen.getByRole("button", { name: "New" }));
    await user.click(
      await screen.findByRole("menuitem", { name: "Generate Blueprint" }),
    );
    expect(navigate).toHaveBeenCalledWith({
      to: "/blueprint/generate",
      state: {
        blueprintExport: {
          resources: [
            { kind: "service", id: "srv-api", name: "Public API" },
            { kind: "database", id: "dpg-main", name: "Main DB" },
          ],
          source: "project environment menu",
          projectName: "shop",
          environmentName: "staging",
        },
      },
    });
  });

  it("offers no Generate Blueprint for an environment with nothing to export", async () => {
    const user = userEvent.setup();
    // A sandbox group is a resource, so the New row is there, but no export.
    renderSection({
      sandboxGroups: [
        { id: "sbg-1", name: "agents", environmentId: env.id },
      ] as React.ComponentProps<typeof EnvironmentSection>["sandboxGroups"],
    });
    await user.click(screen.getByRole("button", { name: "New" }));
    await screen.findByRole("menuitem", { name: "Move existing services" });
    expect(
      screen.queryByRole("menuitem", { name: "Generate Blueprint" }),
    ).toBeNull();
  });

  it("offers a Viewer Generate Blueprint in neither menu, as Render hides the New row", async () => {
    role.current = {
      canManage: false,
      createReason: "capabilities.reasonCanCreate",
    };
    const user = userEvent.setup();
    renderSection({
      services: [apiService],
      environment: { ...env, serviceIds: ["srv-api"] },
    });
    expect(screen.queryByRole("button", { name: "New" })).toBeNull();
    await user.click(screen.getByRole("button", { name: "More actions" }));
    await screen.findByRole("menuitem", { name: "All settings" });
    expect(
      screen.queryByRole("menuitem", { name: "Generate Blueprint" }),
    ).toBeNull();
  });

  // Render's ••• menu (w1/m683): the isolation toggle and All settings.
  it("offers Render's ••• menu: the connections toggle and All settings", async () => {
    const user = userEvent.setup();
    renderSection({ projectName: "shop" });

    await user.click(screen.getByRole("button", { name: "More actions" }));
    const toggle = await screen.findByRole("menuitemcheckbox", {
      name: /Block cross-environment connections/,
    });
    expect(toggle).toHaveAttribute("aria-checked", "false");
    expect(toggle).toHaveTextContent(
      "Prevent private network traffic from crossing the environment boundary.",
    );
    expect(
      screen.getByRole("menuitem", { name: "All settings" }),
    ).toHaveAttribute("href", "/project/prj-1/environment/env-1/settings");
    // The section's old Rename / Settings / Delete are gone.
    expect(screen.queryByRole("menuitem", { name: "Rename" })).toBeNull();
    expect(screen.queryByRole("menuitem", { name: "Delete" })).toBeNull();
  });

  it("blocks cross-environment connections after Render's confirmation, and toasts", async () => {
    const user = userEvent.setup();
    renderSection({ projectName: "shop" });

    await user.click(screen.getByRole("button", { name: "More actions" }));
    await user.click(
      await screen.findByRole("menuitemcheckbox", {
        name: /Block cross-environment connections/,
      }),
    );
    const dialog = await screen.findByRole("alertdialog");
    expect(
      within(dialog).getByRole("heading", { name: "Restrict connections" }),
    ).toBeInTheDocument();
    expect(dialog).toHaveTextContent(
      "Confirm you want to isolate connections for shop / staging",
    );
    expect(dialog).toHaveTextContent(
      "Restart services in this environment to ensure all existing connections are closed.",
    );
    expect(update).not.toHaveBeenCalled();
    await user.click(
      within(dialog).getByRole("button", { name: "Restrict connections" }),
    );

    expect(update).toHaveBeenCalledWith("env-1", {
      networkIsolationEnabled: true,
    });
    await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull());
    expect(toast.success).toHaveBeenCalledWith(
      "Cross-environment connections blocked for staging.",
    );
  });

  it("allows an isolated environment's connections again with Yes, remove restrictions", async () => {
    const user = userEvent.setup();
    // On Hobby too: bex always lets isolation be turned off (ADR030).
    workspace.plan = "hobby";
    renderSection({
      environment: { ...env, networkIsolationEnabled: true },
      projectName: "shop",
    });

    await user.click(screen.getByRole("button", { name: "More actions" }));
    const toggle = await screen.findByRole("menuitemcheckbox", {
      name: /Block cross-environment connections/,
    });
    expect(toggle).toHaveAttribute("aria-checked", "true");
    await user.click(toggle);
    const dialog = await screen.findByRole("alertdialog");
    expect(dialog).toHaveTextContent(
      "Private network traffic to and from your bex services outside this environment will no longer be blocked.",
    );
    await user.click(
      within(dialog).getByRole("button", { name: "Yes, remove restrictions" }),
    );

    expect(update).toHaveBeenCalledWith("env-1", {
      networkIsolationEnabled: false,
    });
    await waitFor(() =>
      expect(toast.success).toHaveBeenCalledWith(
        "Cross-environment connections allowed for staging.",
      ),
    );
  });

  it("keeps a refused toggle's reason in the dialog, and toasts nothing", async () => {
    const user = userEvent.setup();
    update.mockResolvedValue({
      ok: false,
      error: new CombinedGraphQLErrors({
        errors: [
          {
            message: "forbidden: only an admin may change this",
            extensions: { code: "FORBIDDEN" },
          },
        ],
      }),
    });
    renderSection();

    await user.click(screen.getByRole("button", { name: "More actions" }));
    await user.click(
      await screen.findByRole("menuitemcheckbox", {
        name: /Block cross-environment connections/,
      }),
    );
    const dialog = await screen.findByRole("alertdialog");
    await user.click(
      within(dialog).getByRole("button", { name: "Restrict connections" }),
    );

    expect(await within(dialog).findByRole("alert")).toHaveTextContent(
      "only an admin may change this",
    );
    expect(toast.success).not.toHaveBeenCalled();
  });

  it("disables the toggle below Pro with Render's Upgrade to unlock this feature", async () => {
    const user = userEvent.setup();
    workspace.plan = "hobby";
    renderSection();

    await user.click(screen.getByRole("button", { name: "More actions" }));
    const toggle = await screen.findByRole("menuitemcheckbox", {
      name: /Block cross-environment connections/,
    });
    expect(toggle).toHaveAttribute("aria-disabled", "true");
    expect(
      screen.getByRole("menuitem", { name: "Upgrade to unlock this feature" }),
    ).toHaveAttribute("href", "/billing/update-plan?plan=professional");
  });

  it("shows a non-Admin only All settings, as Render hides a toggle the member may not use", async () => {
    const user = userEvent.setup();
    role.current = { canManage: false };
    renderSection();

    await user.click(screen.getByRole("button", { name: "More actions" }));
    expect(
      await screen.findByRole("menuitem", { name: "All settings" }),
    ).toBeInTheDocument();
    expect(screen.queryByRole("menuitemcheckbox")).toBeNull();
  });
});

// Render's New row under the resource table and the menu it opens (w1/m684).
describe("EnvironmentSection's New menu", () => {
  const withApi = { ...env, serviceIds: ["srv-api"] };
  const newRow = () => screen.getByRole("button", { name: /^New/ });

  it("opens Render's menu: every create in this environment, then Move and Generate Blueprint", async () => {
    const user = userEvent.setup();
    renderSection({ environment: withApi, services: [apiService] });

    // Full width and 48px: the trigger's own props must not drop the classes.
    expect(newRow()).toHaveClass("h-12", "w-full", "justify-start");
    await user.click(newRow());
    expect(await screen.findByText("Create new")).toBeVisible();
    expect(
      screen
        .getAllByRole("menuitem")
        .map((item) => [item.textContent, item.getAttribute("href")]),
    ).toEqual([
      ["Static Site", "/project/prj-1/environment/env-1/static/new"],
      ["Web Service", "/project/prj-1/environment/env-1/web/new"],
      ["Private Service", "/project/prj-1/environment/env-1/pserv/new"],
      [
        "Sandbox GroupBeta",
        "/project/prj-1/environment/env-1/sandbox-group/new",
      ],
      ["Background Worker", "/project/prj-1/environment/env-1/worker/new"],
      ["Cron Job", "/project/prj-1/environment/env-1/cron/new"],
      ["Postgres", "/project/prj-1/environment/env-1/new/database"],
      ["Key Value", "/project/prj-1/environment/env-1/new/redis"],
      ["Env Group", "/project/prj-1/environment/env-1/new/env-group"],
      ["Move existing services", null],
      ["Generate Blueprint", null],
    ]);

    await user.click(
      screen.getByRole("menuitem", { name: "Move existing services" }),
    );
    expect(moveServices).toHaveBeenLastCalledWith(
      expect.objectContaining({ open: true }),
    );
  });

  it("disables creating and moving with the reason for a Developer in a protected environment", async () => {
    role.current = { canManage: false };
    const user = userEvent.setup();
    renderSection({
      environment: { ...withApi, protectedStatus: "protected" },
      services: [apiService],
    });

    await user.click(newRow());
    expect(
      await screen.findByText(
        "Only an admin can create resources in a protected environment or move them into or out of it.",
      ),
    ).toBeVisible();
    const items = screen.getAllByRole("menuitem");
    expect(items).toHaveLength(11);
    // Generate Blueprint changes nothing here: Render gates it on its own.
    expect(items.at(-1)).toHaveTextContent("Generate Blueprint");
    expect(items.at(-1)).not.toHaveAttribute("aria-disabled", "true");
    for (const item of items.slice(0, -1)) {
      expect(item).toHaveAttribute("aria-disabled", "true");
      expect(item).not.toHaveAttribute("href");
      expect(item.querySelector(".lucide-lock-keyhole")).not.toBeNull();
    }
  });

  it("is not there for a Viewer, or under an empty environment", () => {
    role.current = {
      canManage: false,
      createReason: "capabilities.reasonCanCreate",
    };
    const viewer = renderSection({
      environment: withApi,
      services: [apiService],
    });
    expect(screen.queryByRole("button", { name: /^New/ })).toBeNull();
    viewer.unmount();

    role.current = null;
    renderSection({ services: [apiService] });
    expect(screen.queryByRole("button", { name: /^New/ })).toBeNull();
  });

  it("stays under the table while a search hides every row", async () => {
    const user = userEvent.setup();
    renderSection({ environment: withApi, services: [apiService] });
    await user.type(screen.getByRole("searchbox"), "no-such-service");
    expect(newRow()).toBeVisible();
  });

  it.each([
    { plan: "hobby", count: 24, paywall: false },
    { plan: "hobby", count: 25, paywall: true },
    { plan: "pro", count: 25, paywall: false },
  ])(
    "on $plan with $count services: paywall=$paywall",
    async ({ plan, count, paywall }) => {
      workspace.plan = plan;
      const user = userEvent.setup();
      renderSection({
        environment: withApi,
        services: [
          apiService,
          ...Array.from({ length: count - 1 }, (_, index) => ({
            ...apiService,
            id: `srv-other-${index}`,
          })),
        ],
      });

      await user.click(newRow());
      if (paywall) {
        expect(newRow()).toHaveTextContent("25/25");
        expect(newRow()).toHaveClass("h-12", "w-full", "justify-start");
        expect(
          await screen.findByRole("dialog", {
            name: "Create more services with a Pro plan",
          }),
        ).toHaveTextContent(
          "Upgrade to create unlimited services and all Pro plan features.",
        );
        expect(screen.getByRole("link", { name: "Upgrade" })).toHaveAttribute(
          "href",
          "/billing/update-plan?plan=professional",
        );
        expect(screen.queryByRole("menu")).toBeNull();
      } else {
        expect(
          await screen.findByRole("menuitem", { name: "Web Service" }),
        ).toBeVisible();
      }
    },
  );

  it("offers New Environment Group where the environment has no env groups", async () => {
    const user = userEvent.setup();
    renderSection({ environment: withApi, services: [apiService] });
    await user.click(switcherButton(/Env Groups/));
    expect(
      screen.getByRole("heading", {
        name: "This environment has no env groups.",
      }),
    ).toBeVisible();
    expect(
      screen.getByText(
        (_, element) =>
          element?.tagName === "P" &&
          element.textContent ===
            "Environment groups are collections of environment variables and secret files that you can share across multiple services within staging.",
      ),
    ).toBeVisible();
    expect(
      screen.getByRole("link", { name: "New Environment Group" }),
    ).toHaveAttribute("href", "/project/prj-1/environment/env-1/new/env-group");
    expect(screen.queryByRole("button", { name: /^New$/ })).toBeNull();
  });
});

describe("EnvironmentSection header and loading preview (w4/715)", () => {
  function headerRows(container: HTMLElement) {
    const header = container.querySelector<HTMLElement>(
      "section > div:first-child, [data-skeleton-item] > div:first-child",
    )!;
    const [titleBlock, row] = Array.from(header.children) as HTMLElement[];
    const [switcher, actions] = Array.from(row.children) as HTMLElement[];
    const title = titleBlock.firstElementChild as HTMLElement;
    return { header, titleBlock, title, row, switcher, actions };
  }

  it("keeps the name whole on one line and lets the actions wrap under the switcher", () => {
    renderSection({ environment: { ...env, name: "production" } });
    const heading = screen.getByRole("heading", {
      level: 2,
      name: "production",
    });
    const name = within(heading).getByText("production");
    expect(name).toHaveClass("min-w-0", "truncate");
    expect(name).toHaveAttribute("title", "production");
    expect(heading).toHaveClass("h-7");
    expect(heading.parentElement?.nextElementSibling).toHaveClass(
      "flex-wrap",
      "justify-between",
    );
  });

  it("previews the ready section's header, switcher row and search row", () => {
    const ready = renderSection().container;
    const pending = render(<ProjectEnvironmentSectionSkeleton />).container;

    const readyHeader = headerRows(ready);
    const pendingHeader = headerRows(pending);
    expect(pendingHeader.header.className).toBe(readyHeader.header.className);
    expect(pendingHeader.titleBlock.className).toBe(
      readyHeader.titleBlock.className,
    );
    expect(pendingHeader.title.className).toBe(readyHeader.title.className);
    expect(pendingHeader.row.className).toBe(readyHeader.row.className);
    expect(pendingHeader.actions.className).toBe(readyHeader.actions.className);
    // The three switcher pills, each label at its ready box.
    const labels = (switcher: HTMLElement) =>
      Array.from(switcher.children).map((pill) =>
        (pill.textContent ?? "").replace(/\s*\(.*\)$/, ""),
      );
    expect(labels(pendingHeader.switcher)).toEqual(
      labels(readyHeader.switcher),
    );
    expect(labels(pendingHeader.switcher)).toEqual([
      "All",
      "Services",
      "Env Groups",
    ]);
    // Render's ••• menu alone, at its ready box (w1/m684 moved creating to
    // the New row under the table).
    expect(readyHeader.actions.children).toHaveLength(1);
    expect(pendingHeader.actions.children).toHaveLength(1);
    expect(pendingHeader.actions.children[0]).toHaveClass("size-8");
    // One full-width search box under the header.
    const pendingSearch = pendingHeader.header.nextElementSibling!;
    expect(pendingSearch).toHaveClass("h-9", "w-full");
    expect(readyHeader.header.nextElementSibling).toContainElement(
      screen.getAllByRole("searchbox")[0],
    );
  });
});

// Render remembers each environment's choice in localStorage (w1/m682).
describe("EnvironmentSection's remembered switcher", () => {
  beforeEach(() => {
    vi.stubGlobal("localStorage", memoryStorage());
  });

  it("keeps each environment's own choice across a reload", async () => {
    const user = userEvent.setup();
    const production: EnvironmentView = {
      ...env,
      id: "env-2",
      name: "production",
    };
    const page = () => (
      <>
        <EnvironmentSection
          projectName="shop"
          environment={env}
          services={[]}
          databases={[]}
          keyValues={[]}
          servicePending={null}
          onRunServiceAction={vi.fn()}
          onDatabaseDeleted={vi.fn()}
          onKeyValueDeleted={vi.fn()}
        />
        <EnvironmentSection
          projectName="shop"
          environment={production}
          services={[]}
          databases={[]}
          keyValues={[]}
          servicePending={null}
          onRunServiceAction={vi.fn()}
          onDatabaseDeleted={vi.fn()}
          onKeyValueDeleted={vi.fn()}
        />
      </>
    );
    const first = render(page());
    const staging = () => screen.getByRole("region", { name: "staging" });
    const prod = () => screen.getByRole("region", { name: "production" });
    const pressed = (section: HTMLElement) =>
      within(section)
        .getAllByRole("button", { pressed: true })
        .map((button) => button.textContent);
    await user.click(
      within(staging()).getByRole("button", { name: /^Env Groups/ }),
    );
    await user.click(within(prod()).getByRole("button", { name: /^Services/ }));
    first.unmount();

    render(page());
    expect(pressed(staging())).toEqual(["Env Groups (0)"]);
    expect(pressed(prod())).toEqual(["Services (0)"]);
  });

  it("falls back to All when the stored value is malformed", () => {
    for (const raw of ["{not json", '["envgroups"]', '{"env-1":"databases"}']) {
      localStorage.setItem(SECTION_FILTER_STORAGE_KEY, raw);
      const view = renderSection();
      expect(
        within(screen.getByRole("group", { name: "Resource type" }))
          .getAllByRole("button", { pressed: true })
          .map((button) => button.textContent),
      ).toEqual(["All (0)"]);
      view.unmount();
    }
  });
});
