import { beforeAll, beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { EnvironmentSection } from "@/features/environments/components/environment-section";
import type { EnvironmentView } from "@/features/environments/hooks/use-environments";
import type { SandboxGroupItem } from "@/features/sandbox-groups/hooks/use-sandbox-groups";
import type { ServiceView } from "@/features/services/types";
import {
  WorkspaceContext,
  type WorkspaceContextValue,
} from "@/features/workspaces/context/context";

/**
 * w22/m603: Render's project page lists an environment's sandbox groups in
 * the same resource table as its services, and moves selected groups with the
 * same bulk Move. The card and its real table; the writers are stubbed.
 */
beforeAll(() => {
  if (!Element.prototype.hasPointerCapture) {
    Element.prototype.hasPointerCapture = () => false;
  }
  if (!Element.prototype.releasePointerCapture) {
    Element.prototype.releasePointerCapture = () => {};
  }
});

vi.mock("@tanstack/react-router", async () => {
  const { PlainLink } = await import("@/test/mocks/router-link");
  return {
    Link: PlainLink,
    useNavigate: () => vi.fn(),
    useRouter: () => ({ invalidate: vi.fn(async () => undefined) }),
  };
});
vi.mock("@/features/environments/hooks/use-update-environment", () => ({
  useUpdateEnvironment: () => ({ update: vi.fn(), saving: false }),
}));
vi.mock("@apollo/client/react", () => ({
  useApolloClient: () => ({
    query: vi.fn(),
    mutate: vi.fn(),
    refetchQueries: vi.fn(async () => []),
  }),
  useMutation: () => [vi.fn(), { loading: false }],
}));
const moveServices = vi.fn();
vi.mock("@/features/environments/hooks/use-move-services", () => ({
  useMoveServices: () => moveServices,
}));
vi.mock("@/features/environments/components/moved-toast", () => ({
  MovedToast: () => null,
}));
const placementState = vi.hoisted(() => ({
  placement: null as {
    projects: Array<{
      id: string;
      name: string;
      ownerId: string;
      serviceIds: string[];
      databaseIds: string[];
      keyValueIds: string[];
    }>;
    environments: EnvironmentView[];
  } | null,
}));
vi.mock("@/features/environments/hooks/use-workspace-placement", () => ({
  useWorkspacePlacement: () => ({
    placement: placementState.placement,
    error: undefined,
    refetch: vi.fn(async () => undefined),
  }),
}));
// Move to the workspace takes the rows out through their own writer, which
// clears a group's environment (w1/m685, use-ungroup-resources' own tests).
const ungroup = vi.fn();
vi.mock("@/features/projects/hooks/use-ungroup-resources", () => ({
  useUngroupResources: () => ({ ungroup, ungrouping: false }),
}));
// The dialog has its own tests; here it only has to receive the groups.
const dialogGroups = vi.hoisted(() => ({ current: null as unknown }));
vi.mock("@/features/environments/components/move-services-dialog", () => ({
  MoveServicesDialog: ({ sandboxGroups }: { sandboxGroups: unknown }) => {
    dialogGroups.current = sandboxGroups;
    return null;
  },
}));
vi.mock("@/features/services/components/service-status-badge", () => ({
  ServiceStatusBadge: () => <span>Running</span>,
}));
vi.mock("@/features/services/components/service-row-actions", () => ({
  ServiceRowActions: () => <button>service options</button>,
}));

const staging: EnvironmentView = {
  id: "evm-staging",
  projectId: "prj-1",
  name: "staging",
  ownerId: "tea-1",
  createdAt: null,
  serviceIds: ["srv-api"],
  databaseIds: [],
  keyValueIds: [],
  envGroupIds: [],
  protectedStatus: "unprotected",
  networkIsolationEnabled: false,
  ipAllowListEntries: [],
};
const production: EnvironmentView = {
  ...staging,
  id: "evm-production",
  name: "production",
  serviceIds: [],
};

const api = {
  id: "srv-api",
  name: "api",
  type: "web_service",
  suspended: false,
  createdAt: null,
  runtime: "node",
  dataCenter: { id: "fsn1", name: "Falkenstein, Germany" },
} as unknown as ServiceView;

function group(
  id: string,
  name: string,
  environmentId: string | null,
  isDefault = false,
): SandboxGroupItem {
  return {
    __typename: "SandboxGroup",
    id,
    name,
    ownerId: "tea-1",
    dataCenter: {
      __typename: "DataCenter" as const,
      id: "fsn1",
      name: "Falkenstein, Germany",
    },
    isDefault,
    environmentId,
    concurrencyLimit: 1000,
    createdAt: null,
    updatedAt: null,
  };
}

const groups = [
  group("sbg-agents", "agents", "evm-staging", true),
  group("sbg-batch", "batch", "evm-staging"),
  group("sbg-prod", "prod-runners", "evm-production"),
  group("sbg-loose", "loose", null),
];

function renderCard(
  sandboxGroups?: SandboxGroupItem[],
  workspace?: WorkspaceContextValue,
) {
  return render(
    <EnvironmentSection
      projectName="shop"
      environment={staging}
      services={[api]}
      databases={[]}
      keyValues={[]}
      sandboxGroups={sandboxGroups}
      servicePending={null}
      onRunServiceAction={vi.fn()}
    />,
    workspace
      ? {
          wrapper: ({ children }) => (
            <WorkspaceContext.Provider value={workspace}>
              {children}
            </WorkspaceContext.Provider>
          ),
        }
      : undefined,
  );
}

const bodyRowNames = () =>
  screen
    .getAllByRole("row")
    .slice(1)
    .map((row) => within(row).getAllByRole("link")[0].textContent);

async function moveSelectionToEnvironment(
  user: ReturnType<typeof userEvent.setup>,
  projectName: string,
  envName: string,
  count: number,
) {
  await user.click(screen.getByRole("button", { name: "Move" }));
  await user.click(screen.getByRole("button", { name: projectName }));
  await user.click(screen.getByRole("button", { name: envName }));
  await user.click(
    screen.getByRole("button", {
      name: count === 1 ? "Move service" : `Move ${count} services`,
    }),
  );
}

async function moveSelectionToWorkspace(
  user: ReturnType<typeof userEvent.setup>,
  workspaceName: string,
  count: number,
) {
  await user.click(screen.getByRole("button", { name: "Move" }));
  await user.click(screen.getByRole("button", { name: workspaceName }));
  await user.click(
    screen.getByRole("button", {
      name: count === 1 ? "Move service" : `Move ${count} services`,
    }),
  );
}

beforeEach(() => {
  placementState.placement = {
    projects: [
      {
        id: "prj-1",
        name: "shop",
        ownerId: "tea-1",
        serviceIds: ["srv-api"],
        databaseIds: [],
        keyValueIds: [],
      },
    ],
    environments: [staging, production],
  };
  moveServices.mockReset();
  moveServices.mockImplementation(
    async (
      _envId: string,
      candidates: Array<{ key: string; row: unknown }>,
    ) => ({
      moved: candidates,
      refused: new Map(),
    }),
  );
  dialogGroups.current = null;
  ungroup.mockReset();
  ungroup.mockImplementation(
    async (_project: unknown, rows: unknown[]) => rows,
  );
});

describe("EnvironmentSection sandbox groups", () => {
  it("lists only this environment's groups alongside its services, in its count", () => {
    renderCard(groups);

    expect(bodyRowNames()).toEqual(["agents", "api", "batch"]);
    // "All" counts them, and so does Render's Services category (w1/m682);
    // they have no category of their own.
    expect(screen.getByRole("button", { name: "All (3)" })).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Services (3)" }),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: /Sandbox Groups/ }),
    ).not.toBeInTheDocument();
    // Move Services gets every group of the workspace.
    expect(dialogGroups.current).toBe(groups);
  });

  it("matches a group placed under the environment's historical id", () => {
    renderCard([group("sbg-legacy", "legacy", "env-davm6imde41s73canq0g")]);
    expect(bodyRowNames()).toEqual(["api"]);

    const legacy: EnvironmentView = {
      ...staging,
      id: "evm-davm6imde41s73canq0g",
    };
    render(
      <EnvironmentSection
        projectName="shop"
        environment={legacy}
        services={[]}
        databases={[]}
        keyValues={[]}
        sandboxGroups={[
          group("sbg-legacy", "legacy", "env-davm6imde41s73canq0g"),
        ]}
        servicePending={null}
        onRunServiceAction={vi.fn()}
      />,
    );
    expect(screen.getByRole("link", { name: "legacy" })).toBeInTheDocument();
  });

  it("shows a group row as Render does, with no row actions", () => {
    renderCard(groups);

    const agents = screen.getByRole("row", { name: /agents/ });
    expect(
      within(agents).getByRole("link", { name: "agents" }),
    ).toHaveAttribute("href", "/sandbox-groups/sbg-agents");
    expect(
      within(agents).getByRole("img", { name: "Sandbox Group" }),
    ).toBeInTheDocument();
    expect(within(agents).getByText("Default")).toBeInTheDocument();
    expect(within(agents).getByText("Ready")).toBeInTheDocument();
    expect(
      within(agents).getByText("Falkenstein, Germany"),
    ).toBeInTheDocument();
    expect(within(agents).getByLabelText("Not applicable")).toBeInTheDocument();
    expect(
      within(agents).getByRole("checkbox", { name: "Select agents" }),
    ).toBeInTheDocument();
    expect(within(agents).queryAllByRole("button")).toEqual([]);
    // The service row keeps its menu.
    expect(
      within(screen.getByRole("row", { name: /api/ })).getByRole("button", {
        name: "service options",
      }),
    ).toBeInTheDocument();

    expect(
      within(screen.getByRole("row", { name: /batch/ })).queryByText("Default"),
    ).toBeNull();
  });

  it("moves a selected group into the chosen environment and deselects it", async () => {
    const user = userEvent.setup();
    renderCard(groups);

    await user.click(screen.getByRole("checkbox", { name: "Select batch" }));
    expect(screen.getByText("Selected: 1")).toBeInTheDocument();
    await moveSelectionToEnvironment(user, "shop", "production", 1);

    expect(moveServices).toHaveBeenCalledTimes(1);
    expect(moveServices).toHaveBeenCalledWith("evm-production", [
      expect.objectContaining({
        key: "sandboxgroup:sbg-batch",
        row: expect.objectContaining({ id: "sbg-batch", name: "batch" }),
      }),
    ]);
    expect(screen.getByText("Selected: 0")).toBeInTheDocument();
  });

  it("moves groups with services, and keeps a refused group selected", async () => {
    moveServices.mockImplementation(
      async (
        _envId: string,
        candidates: Array<{ key: string; row: { id: string } }>,
      ) => ({
        moved: candidates.filter((c) => c.row.id !== "sbg-batch"),
        refused: new Map([["sandboxgroup:sbg-batch", "refused"]]),
      }),
    );
    const user = userEvent.setup();
    renderCard(groups);

    await user.click(
      screen.getByRole("checkbox", { name: "Select all visible resources" }),
    );
    expect(screen.getByText("Selected: 3")).toBeInTheDocument();
    await moveSelectionToEnvironment(user, "shop", "production", 3);

    expect(moveServices).toHaveBeenCalledWith(
      "evm-production",
      expect.arrayContaining([
        expect.objectContaining({ key: "service:srv-api" }),
        expect.objectContaining({ key: "sandboxgroup:sbg-agents" }),
        expect.objectContaining({ key: "sandboxgroup:sbg-batch" }),
      ]),
    );
    // The service and the group that moved leave the selection; the refused
    // group stays for a retry.
    expect(screen.getByText("Selected: 1")).toBeInTheDocument();
    expect(
      screen.getByRole("checkbox", { name: "Select batch" }),
    ).toBeChecked();
  });

  // w22/031: Render's Move offers the workspace on a project's page, which
  // ungroups the selection, a sandbox group with the rest.
  it("takes selected groups and services out to the workspace", async () => {
    const user = userEvent.setup();
    renderCard(groups, {
      workspaces: [],
      currentWorkspaceId: "tea-1",
      currentWorkspace: { id: "tea-1", name: "acme" } as never,
      setCurrentWorkspaceId: () => undefined,
      loading: false,
      error: undefined,
      refetch: () => Promise.resolve(),
    });

    await user.click(screen.getByRole("checkbox", { name: "Select api" }));
    await user.click(screen.getByRole("checkbox", { name: "Select batch" }));
    await moveSelectionToWorkspace(user, "acme", 2);

    expect(ungroup).toHaveBeenCalledTimes(1);
    expect(ungroup).toHaveBeenCalledWith({ id: "prj-1", name: "shop" }, [
      expect.objectContaining({ kind: "service", id: "srv-api" }),
      expect.objectContaining({ kind: "sandboxgroup", id: "sbg-batch" }),
    ]);
    // Out of the environment is not another environment's move.
    expect(moveServices).not.toHaveBeenCalled();
    expect(screen.getByText("Selected: 0")).toBeInTheDocument();
  });

  it("reads as it does without groups when the workspace has none to show", () => {
    // React's generated ids differ per mount; everything else must not.
    const markup = (container: HTMLElement) =>
      container.innerHTML.replace(/_r_[0-9a-z]+_/g, "_r_");
    const { container: without } = renderCard();
    const before = markup(without);
    without.remove();

    // A failed or missing groups read hands the card no groups (the panel's
    // useSandboxGroups answers []), and groups placed elsewhere add nothing.
    for (const sandboxGroups of [
      [],
      [group("sbg-prod", "prod-runners", "evm-production")],
    ]) {
      const { container } = renderCard(sandboxGroups);
      expect(markup(container)).toBe(before);
      container.remove();
    }
  });
});
