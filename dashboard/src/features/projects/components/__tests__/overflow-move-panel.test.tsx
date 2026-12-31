import type { ReactNode } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRouter,
} from "@tanstack/react-router";
import { OverflowMovePanel } from "@/features/projects/components/overflow-move-panel";
import { MovedToast } from "@/features/environments/components/moved-toast";
import { useResourceMoveController } from "@/features/projects/hooks/use-resource-move-controller";
import type { EnvironmentView } from "@/features/environments/hooks/use-environments";
import type { WorkspacePlacement } from "@/features/environments/lib/workspace-placement";
import type { ResourceRow } from "@/features/projects/types";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { mockCapabilities } from "@/test/mocks/capabilities";

const toast = vi.hoisted(() => ({
  success: vi.fn(),
  error: vi.fn(),
  warning: vi.fn(),
}));
vi.mock("sonner", () => ({ toast }));

const router = vi.hoisted(() => ({
  invalidate: vi.fn(async () => undefined),
}));
const navigate = vi.hoisted(() => vi.fn());
vi.mock("@tanstack/react-router", async (importOriginal) => {
  return {
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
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
    useNavigate: () => navigate,
    useRouter: () => router,
  };
});

const workspace = vi.hoisted(() => ({
  id: "tea-test",
  name: "Acme" as string | undefined,
  plan: "pro",
}));
vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => ({
    currentWorkspaceId: workspace.id,
    currentWorkspace: {
      id: workspace.id,
      name: workspace.name ?? "",
      plan: workspace.plan,
    },
  }),
}));

const apollo = vi.hoisted(() => ({
  query: vi.fn(),
  mutate: vi.fn(),
  refetchQueries: vi.fn(async () => []),
}));
vi.mock("@apollo/client/react", () => ({
  useApolloClient: () => apollo,
  useMutation: () => [apollo.mutate, { loading: false }],
}));

const createProject = vi.hoisted(() => vi.fn());
vi.mock("@/features/projects/hooks/use-create-project", () => ({
  useCreateProject: () => ({ create: createProject, busy: false }),
}));

const createEnvironment = vi.hoisted(() => vi.fn());
vi.mock("@/features/environments/hooks/use-create-environment", () => ({
  useCreateEnvironment: () => ({ create: createEnvironment, busy: false }),
}));

const readPlacementMock = vi.hoisted(() => vi.fn());
vi.mock("@/features/environments/lib/workspace-placement", async (orig) => ({
  ...(await orig<
    typeof import("@/features/environments/lib/workspace-placement")
  >()),
  readPlacement: (...args: unknown[]) => readPlacementMock(...args),
}));

const moveServices = vi.hoisted(() => vi.fn());
vi.mock("@/features/environments/hooks/use-move-services", () => ({
  useMoveServices: () => moveServices,
}));

const ungroupResources = vi.hoisted(() => vi.fn());
vi.mock("@/features/projects/hooks/use-ungroup-resources", () => ({
  useUngroupResources: () => ({ ungroup: ungroupResources, ungrouping: false }),
}));

function env(
  id: string,
  projectId: string,
  overrides: Partial<EnvironmentView> = {},
): EnvironmentView {
  return {
    id,
    name: id,
    projectId,
    ownerId: "tea-test",
    createdAt: null,
    serviceIds: [],
    databaseIds: [],
    keyValueIds: [],
    envGroupIds: [],
    protectedStatus: "unprotected",
    networkIsolationEnabled: false,
    ipAllowListEntries: [],
    ...overrides,
  } as unknown as EnvironmentView;
}

const project = (id: string, name = id) => ({
  id,
  name,
  ownerId: "tea-test",
  serviceIds: [],
  databaseIds: [],
  keyValueIds: [],
});

const web: ResourceRow = {
  kind: "service",
  id: "srv-web",
  name: "web",
  createdAt: null,
  updatedAt: null,
  runtime: "Node",
  dataCenter: { id: "fsn1", name: "Falkenstein, Germany" },
};

const linkedService: ResourceRow = {
  ...web,
  id: "srv-bs",
  name: "api-bs",
  buildSourceId: "bds-123",
};

const db: ResourceRow = {
  kind: "database",
  id: "dpg-1",
  name: "orders-db",
  createdAt: null,
  updatedAt: null,
  runtime: "PostgreSQL 16",
  dataCenter: { id: "fsn1", name: "Falkenstein, Germany" },
};

function renderToastNode(index = 0) {
  const node = toast.success.mock.calls[index][0] as ReactNode;
  const r = createRouter({
    routeTree: createRootRoute({ component: () => node }),
    history: createMemoryHistory({ initialEntries: ["/"] }),
  });
  return render(<RouterProvider router={r} />).container;
}

function ControllerHarness({
  rows,
  placement,
  ungroupFrom,
  projectLimit,
  environmentLimit,
  onMoved,
  onClose,
}: {
  rows: ResourceRow[];
  placement: WorkspacePlacement | null;
  ungroupFrom?: { id: string; name: string };
  projectLimit?: number | null;
  environmentLimit?: number | null;
  onMoved?: (moved: readonly ResourceRow[]) => void;
  onClose?: () => void;
}) {
  const controller = useResourceMoveController({
    onClosePanel: onClose,
    onMoved,
  });
  return (
    <>
      <OverflowMovePanel
        rows={rows}
        ungroupFrom={ungroupFrom}
        projectLimit={projectLimit}
        environmentLimit={environmentLimit}
        placementState={{
          placement,
          error: undefined,
          refetch: vi.fn(async () => undefined),
        }}
        busy={controller.busy}
        onClose={() => onClose?.()}
        onMoveToEnvironment={(environment, proj) =>
          controller.moveToEnvironment(environment, proj, rows)
        }
        onUngroup={(proj) => controller.ungroup(proj, rows)}
        onCreateProject={() => controller.openCreateProject(rows)}
        onCreateEnvironment={(proj) =>
          controller.openCreateEnvironment(proj, rows)
        }
      />
      {controller.modals}
    </>
  );
}

beforeEach(() => {
  toast.success.mockReset();
  toast.error.mockReset();
  toast.warning.mockReset();
  router.invalidate.mockClear();
  navigate.mockReset();
  apollo.refetchQueries.mockClear();
  createProject.mockReset();
  createEnvironment.mockReset();
  readPlacementMock.mockReset();
  moveServices.mockReset();
  ungroupResources.mockReset();
  workspace.name = "Acme";
  workspace.plan = "pro";
  vi.mocked(useCapabilities).mockReturnValue(mockCapabilities());
});

describe("OverflowMovePanel two-step flow and plan caps (w2/m814)", () => {
  const placement: WorkspacePlacement = {
    projects: [project("prj-shop", "Shop"), project("prj-ops", "Ops")],
    environments: [
      env("evm-stage", "prj-shop", {
        name: "Staging",
        serviceIds: ["srv-web"],
      }),
      env("evm-prod", "prj-shop", {
        name: "Production",
        protectedStatus: "protected",
      }),
      env("evm-ops", "prj-ops", { name: "Ops Main" }),
    ],
  };

  it("supports Projects → Environments → ArrowLeft back navigation and omits current environment", async () => {
    const user = userEvent.setup();
    render(<ControllerHarness rows={[web]} placement={placement} />);

    await user.click(screen.getByRole("button", { name: "Shop" }));
    expect(screen.getByText("Environments")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Staging" })).toBeNull();
    const prod = screen.getByRole("button", { name: /Production/ });
    expect(prod).toBeInTheDocument();

    // ArrowLeft steps back to Projects, and keeps the keyboard in the panel.
    prod.focus();
    await user.keyboard("{ArrowLeft}");
    expect(screen.getByText("Projects")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Acme" })).toHaveFocus();
  });

  it("disables Create new project with Render's limit copy and Upgrade link when at project cap", () => {
    render(
      <ControllerHarness rows={[web]} placement={placement} projectLimit={2} />,
    );
    expect(
      screen.getByRole("button", { name: "Project limit reached" }),
    ).toBeDisabled();
    expect(
      screen.getByText(
        /Your current plan is limited to 2 projects\. Upgrade to create more\./,
      ),
    ).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Upgrade" })).toHaveAttribute(
      "href",
      "/billing/update-plan?plan=professional",
    );
  });

  it("disables Create new environment with Render's limit copy on Hobby when project has 2 environments", async () => {
    workspace.plan = "hobby";
    const user = userEvent.setup();
    render(<ControllerHarness rows={[web]} placement={placement} />);

    // Shop has 2 environments (Staging + Production), even though Staging is omitted.
    await user.click(screen.getByRole("button", { name: "Shop" }));
    expect(
      screen.getByRole("button", { name: "Environment limit reached" }),
    ).toBeDisabled();
    expect(
      screen.getByText(
        /Your current plan is limited to 2 environments\. Upgrade to create more\./,
      ),
    ).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Upgrade" })).toHaveAttribute(
      "href",
      "/billing/update-plan?plan=professional",
    );
  });
});

describe("OverflowMovePanel inline Create new project & Create new environment (t002)", () => {
  const placement: WorkspacePlacement = {
    projects: [project("prj-shop", "Shop")],
    environments: [
      env("evm-stage", "prj-shop", {
        name: "Staging",
        serviceIds: ["srv-web"],
      }),
    ],
  };

  it("chains Create new project → move into first environment and shows Render's new-project toast", async () => {
    const onClose = vi.fn();
    createProject.mockResolvedValue("prj-new");
    const newEnv = env("evm-new-prod", "prj-new", { name: "Production" });
    readPlacementMock.mockResolvedValue({
      projects: [...placement.projects, project("prj-new", "Billing")],
      environments: [...placement.environments, newEnv],
    });
    moveServices.mockResolvedValue({
      moved: [{ key: "service:srv-web", row: web }],
      refused: new Map(),
    });

    const user = userEvent.setup();
    render(
      <ControllerHarness
        rows={[web]}
        placement={placement}
        onClose={onClose}
      />,
    );

    await user.click(
      screen.getByRole("button", { name: "Create new project" }),
    );
    expect(onClose).toHaveBeenCalledOnce();

    const dialog = await screen.findByRole("dialog");
    await user.type(within(dialog).getByLabelText("Name"), "Billing");
    await user.click(
      within(dialog).getByRole("button", { name: "Create Project" }),
    );

    await waitFor(() =>
      expect(moveServices).toHaveBeenCalledWith(
        "evm-new-prod",
        [{ key: "service:srv-web", row: web }],
        "created",
      ),
    );
    expect(toast.success).toHaveBeenCalledOnce();
    const said = renderToastNode();
    await waitFor(() =>
      expect(said).toHaveTextContent("Moved web into a new project, Billing."),
    );
    expect(toast.error).not.toHaveBeenCalled();
  });

  it("chains Create new environment → move into it and shows Render's new-environment toast", async () => {
    const onClose = vi.fn();
    createEnvironment.mockResolvedValue("evm-qa");
    moveServices.mockResolvedValue({
      moved: [{ key: "service:srv-web", row: web }],
      refused: new Map(),
    });

    const user = userEvent.setup();
    render(
      <ControllerHarness
        rows={[web]}
        placement={placement}
        onClose={onClose}
      />,
    );

    await user.click(screen.getByRole("button", { name: "Shop" }));
    await user.click(
      screen.getByRole("button", { name: "Create new environment" }),
    );
    expect(onClose).toHaveBeenCalledOnce();

    const dialog = await screen.findByRole("dialog");
    await user.type(within(dialog).getByLabelText("Name"), "QA");
    await user.click(
      within(dialog).getByRole("button", { name: "Create Environment" }),
    );

    await waitFor(() =>
      expect(moveServices).toHaveBeenCalledWith(
        "evm-qa",
        [{ key: "service:srv-web", row: web }],
        "created",
      ),
    );
    expect(toast.success).toHaveBeenCalledOnce();
    const said = renderToastNode();
    await waitFor(() =>
      expect(said).toHaveTextContent("Moved web into a new environment, QA."),
    );
  });

  it("surfaces linked env-group refusal toast when follow-up move after Create new project fails, while refreshing cache", async () => {
    const linkedRefusal =
      "Cannot move service with linked environment groups. Consider creating a new service instead.";
    createProject.mockResolvedValue("prj-new");
    readPlacementMock.mockResolvedValue({
      projects: [...placement.projects, project("prj-new", "Billing")],
      environments: [
        ...placement.environments,
        env("evm-new-prod", "prj-new", { name: "Production" }),
      ],
    });
    moveServices.mockResolvedValue({
      moved: [],
      refused: new Map([["service:srv-web", linkedRefusal]]),
    });

    const user = userEvent.setup();
    render(<ControllerHarness rows={[web]} placement={placement} />);

    await user.click(
      screen.getByRole("button", { name: "Create new project" }),
    );
    const dialog = await screen.findByRole("dialog");
    await user.type(within(dialog).getByLabelText("Name"), "Billing");
    await user.click(
      within(dialog).getByRole("button", { name: "Create Project" }),
    );

    await waitFor(() =>
      expect(toast.error).toHaveBeenCalledExactlyOnceWith(linkedRefusal),
    );
    expect(readPlacementMock).toHaveBeenCalled();
    expect(apollo.refetchQueries).toHaveBeenCalled();
    expect(toast.success).not.toHaveBeenCalled();
  });
});

describe("Build Source protected-environment confirmation dialog (t003)", () => {
  const placement: WorkspacePlacement = {
    projects: [project("prj-shop", "Shop")],
    environments: [
      env("evm-stage", "prj-shop", { name: "Staging" }),
      env("evm-prod", "prj-shop", {
        name: "Production",
        protectedStatus: "protected",
      }),
    ],
  };

  it("prompts before moving a Build-Source-linked service into a protected environment; cancel writes nothing, confirm moves", async () => {
    moveServices.mockResolvedValue({
      moved: [{ key: "service:srv-bs", row: linkedService }],
      refused: new Map(),
    });
    const user = userEvent.setup();
    render(<ControllerHarness rows={[linkedService]} placement={placement} />);

    // First attempt: cancel keeps resource untouched.
    await user.click(screen.getByRole("button", { name: "Shop" }));
    await user.click(screen.getByRole("button", { name: /Production/ }));
    await user.click(screen.getByRole("button", { name: "Move service" }));

    const dialog = await screen.findByRole("alertdialog");
    expect(dialog).toHaveTextContent(
      "The following service will be moved to the Production protected environment.",
    );
    expect(dialog).toHaveTextContent("api-bs");
    expect(dialog).toHaveTextContent(
      "This service can’t be fully protected because it’s using a Build Source.",
    );
    expect(moveServices).not.toHaveBeenCalled();

    await user.click(within(dialog).getByRole("button", { name: "Cancel" }));
    expect(screen.queryByRole("alertdialog")).toBeNull();
    expect(moveServices).not.toHaveBeenCalled();

    // Second attempt: confirm executes the move.
    await user.click(screen.getByRole("button", { name: "Move service" }));
    const confirmDialog = await screen.findByRole("alertdialog");
    await user.click(
      within(confirmDialog).getByRole("button", { name: "Move service" }),
    );
    await waitFor(() =>
      expect(moveServices).toHaveBeenCalledWith("evm-prod", [
        { key: "service:srv-bs", row: linkedService },
      ]),
    );
  });

  it("skips the confirmation dialog for non-Build-Source services, datastores, and unprotected environments", async () => {
    moveServices.mockResolvedValue({
      moved: [{ key: "service:srv-web", row: web }],
      refused: new Map(),
    });
    const user = userEvent.setup();

    // Ordinary service into protected environment → no dialog.
    const first = render(
      <ControllerHarness rows={[web]} placement={placement} />,
    );
    await user.click(screen.getByRole("button", { name: "Shop" }));
    await user.click(screen.getByRole("button", { name: /Production/ }));
    await user.click(screen.getByRole("button", { name: "Move service" }));
    expect(screen.queryByRole("alertdialog")).toBeNull();
    await waitFor(() => expect(moveServices).toHaveBeenCalledOnce());
    first.unmount();

    // Datastore into protected environment → no dialog.
    moveServices.mockClear();
    const second = render(
      <ControllerHarness rows={[db]} placement={placement} />,
    );
    await user.click(screen.getByRole("button", { name: "Shop" }));
    await user.click(screen.getByRole("button", { name: /Production/ }));
    await user.click(screen.getByRole("button", { name: "Move service" }));
    expect(screen.queryByRole("alertdialog")).toBeNull();
    await waitFor(() => expect(moveServices).toHaveBeenCalledOnce());
    second.unmount();

    // Build-Source-linked service into unprotected environment → no dialog.
    moveServices.mockClear();
    render(<ControllerHarness rows={[linkedService]} placement={placement} />);
    await user.click(screen.getByRole("button", { name: "Shop" }));
    await user.click(screen.getByRole("button", { name: "Staging" }));
    await user.click(screen.getByRole("button", { name: "Move service" }));
    expect(screen.queryByRole("alertdialog")).toBeNull();
    await waitFor(() => expect(moveServices).toHaveBeenCalledOnce());
  });

  it("prompts once with plural copy for bulk selections containing multiple Build-Source-linked services", async () => {
    const secondLinked: ResourceRow = {
      ...linkedService,
      id: "srv-bs-2",
      name: "worker-bs",
    };
    moveServices.mockResolvedValue({
      moved: [
        { key: "service:srv-bs", row: linkedService },
        { key: "service:srv-bs-2", row: secondLinked },
        { key: "database:dpg-1", row: db },
      ],
      refused: new Map(),
    });
    const user = userEvent.setup();
    render(
      <ControllerHarness
        rows={[linkedService, secondLinked, db]}
        placement={placement}
      />,
    );
    await user.click(screen.getByRole("button", { name: "Shop" }));
    await user.click(screen.getByRole("button", { name: /Production/ }));
    await user.click(screen.getByRole("button", { name: "Move 3 services" }));

    const dialog = await screen.findByRole("alertdialog");
    expect(dialog).toHaveTextContent(
      "The following services will be moved to the Production protected environment.",
    );
    expect(dialog).toHaveTextContent("api-bs");
    expect(dialog).toHaveTextContent("worker-bs");
    expect(dialog).toHaveTextContent(
      "These services can’t be fully protected because they’re using a Build Source.",
    );
    await user.click(
      within(dialog).getByRole("button", { name: "Move 3 services" }),
    );
    await waitFor(() => expect(moveServices).toHaveBeenCalledOnce());
  });
});

describe("MovedToast Render variants (w2/m814)", () => {
  function renderMovedToast(node: ReactNode) {
    const r = createRouter({
      routeTree: createRootRoute({ component: () => node }),
      history: createMemoryHistory({ initialEntries: ["/"] }),
    });
    return render(<RouterProvider router={r} />).container;
  }

  it("renders ungrouped fallback when project is unknown and plural new-project/new-environment copy", async () => {
    const first = renderMovedToast(<MovedToast rows={[web]} />);
    await waitFor(() =>
      expect(first).toHaveTextContent("Moved web to be ungrouped."),
    );

    const second = renderMovedToast(<MovedToast rows={[web, db]} />);
    await waitFor(() =>
      expect(second).toHaveTextContent("Moved 2 services to be ungrouped."),
    );

    const third = renderMovedToast(
      <MovedToast
        rows={[web, db]}
        project={{ id: "prj-new", name: "Billing" }}
        environment={{ name: "Production" }}
        created="project"
      />,
    );
    await waitFor(() =>
      expect(third).toHaveTextContent(
        "Moved 2 services into a new project, Billing.",
      ),
    );

    const fourth = renderMovedToast(
      <MovedToast
        rows={[web, db]}
        project={{ id: "prj-shop", name: "Shop" }}
        environment={{ name: "QA" }}
        created="environment"
      />,
    );
    await waitFor(() =>
      expect(fourth).toHaveTextContent(
        "Moved 2 services into a new environment, QA.",
      ),
    );
  });
});
