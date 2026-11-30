import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { a11yViolations } from "@/test/axe";
import type { SandboxGroupRefusal } from "@/features/sandbox-groups/hooks/use-create-sandbox-group";

const navigate = vi.fn();
vi.mock("@tanstack/react-router", () => ({
  Link: ({
    to,
    children,
    ...rest
  }: {
    to: string;
    children: React.ReactNode;
  }) => (
    <a href={to} {...rest}>
      {children}
    </a>
  ),
  useNavigate: () => navigate,
}));

const refetchQueries = vi.fn(async () => []);
vi.mock("@apollo/client/react", () => ({
  useApolloClient: () => ({ refetchQueries }),
}));

vi.mock("@/common/components/dashboard-layout", () => ({
  DashboardLayout: ({ children }: { children: React.ReactNode }) => (
    <div data-testid="layout">{children}</div>
  ),
}));

const createState: {
  create: ReturnType<typeof vi.fn>;
  busy: boolean;
  refusal: SandboxGroupRefusal | null;
  clearRefusal: ReturnType<typeof vi.fn>;
} = {
  create: vi.fn(),
  busy: false,
  refusal: null,
  clearRefusal: vi.fn(),
};
vi.mock("@/features/sandbox-groups/hooks/use-create-sandbox-group", () => ({
  SANDBOX_GROUP_NAME_MAX: 100,
  useCreateSandboxGroup: () => createState,
}));

const projectsData = vi.hoisted(() => ({
  projects: [
    {
      id: "prj-1",
      name: "Storefront",
      ownerId: "tea-1",
      serviceIds: [],
      databaseIds: [],
      keyValueIds: [],
    },
  ],
  loading: false,
  error: undefined as Error | undefined,
  refetch: vi.fn(async () => undefined),
}));
vi.mock("@/features/projects/hooks/use-projects", () => ({
  useProjects: () => projectsData,
}));

const environmentsData = vi.hoisted(() => ({
  environments: [
    {
      id: "evm-prod",
      projectId: "prj-1",
      name: "Production",
      protectedStatus: "unprotected" as const,
      networkIsolationEnabled: false,
      serviceIds: [],
      databaseIds: [],
      keyValueIds: [],
    },
  ],
  loading: false,
  error: undefined as Error | undefined,
  refetch: vi.fn(async () => undefined),
}));
vi.mock("@/features/environments/hooks/use-environments", () => ({
  useEnvironments: (projectId: string | null) =>
    projectId === "prj-1"
      ? environmentsData
      : {
          environments: [],
          loading: false,
          error: undefined,
          refetch: vi.fn(async () => undefined),
        },
}));

vi.mock("@/features/environments/hooks/use-protected-placement", () => ({
  useProtectedPlacement: () => ({
    restricts: () => false,
    reason:
      "Only an admin can create resources in a protected environment or move them into or out of it.",
  }),
}));

import { NewSandboxGroupPage } from "@/features/sandbox-groups/pages/new-sandbox-group-page";
import { NewSandboxGroupPageSkeleton } from "@/features/sandbox-groups/components/sandbox-group-skeletons";

beforeEach(() => {
  vi.clearAllMocks();
  createState.busy = false;
  createState.refusal = null;
  createState.create.mockResolvedValue({
    __typename: "SandboxGroup",
    id: "sbg-new",
    name: "ci-runners",
    region: "oregon",
    isDefault: true,
    environmentId: null,
    concurrencyLimit: 1000,
  });
});

describe("NewSandboxGroupPage (w3/156)", () => {
  it("renders Render's fields, autofocuses Name, updates the live preview, and passes axe", async () => {
    const user = userEvent.setup();
    const { container } = render(<NewSandboxGroupPage />);

    expect(
      screen.getByRole("heading", { level: 1, name: "New Sandbox Group" }),
    ).toBeInTheDocument();
    expect(screen.getByText("Beta")).toBeInTheDocument();

    const nameInput = screen.getByLabelText("Name");
    expect(nameInput).toHaveAttribute(
      "placeholder",
      "A unique name for your sandbox group",
    );
    expect(nameInput).toHaveFocus();

    expect(
      screen.getByText(
        "Add this sandbox group to a project and environment once it's created.",
      ),
    ).toBeInTheDocument();
    expect(screen.getByLabelText("Project")).toBeInTheDocument();
    expect(screen.getByLabelText("Environment")).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Create Sandbox Group" }),
    ).toBeDisabled();
    expect(screen.getByRole("button", { name: "Cancel" })).toBeEnabled();

    const preview = screen.getByTestId("sandbox-group-preview");
    expect(preview).toHaveClass("hidden", "lg:block");
    expect(preview).toHaveTextContent("my-sandbox-group");

    await user.type(nameInput, "agent-pool");
    expect(preview).toHaveTextContent("agent-pool");
    expect(
      screen.getByRole("button", { name: "Create Sandbox Group" }),
    ).toBeEnabled();

    expect(await a11yViolations(container)).toEqual([]);
  });

  it("creates the group with trimmed name and navigates to its Sandboxes page", async () => {
    const user = userEvent.setup();
    render(<NewSandboxGroupPage />);

    await user.type(screen.getByLabelText("Name"), "  ci-runners  ");
    await user.click(
      screen.getByRole("button", { name: "Create Sandbox Group" }),
    );

    expect(createState.create).toHaveBeenCalledWith("ci-runners", null);
    await waitFor(() =>
      expect(navigate).toHaveBeenCalledWith({
        to: "/sandbox-groups/$sandboxGroupId",
        params: { sandboxGroupId: "sbg-new" },
      }),
    );
    expect(refetchQueries).toHaveBeenCalledTimes(1);
  });

  it("submits the preselected environment from an environment create URL", async () => {
    const user = userEvent.setup();
    render(
      <NewSandboxGroupPage
        initialProjectId="prj-1"
        initialEnvironmentId="evm-prod"
      />,
    );

    await user.type(screen.getByLabelText("Name"), "ci-runners");
    await user.click(
      screen.getByRole("button", { name: "Create Sandbox Group" }),
    );

    expect(createState.create).toHaveBeenCalledWith("ci-runners", "evm-prod");
  });

  it("shows Render's inline error for a duplicate name", () => {
    createState.refusal = { kind: "name", message: "Name already in use" };
    render(<NewSandboxGroupPage />);

    expect(screen.getByLabelText("Name")).toHaveAttribute(
      "aria-invalid",
      "true",
    );
    expect(screen.getByRole("alert")).toHaveTextContent("Name already in use");
  });

  it("shows Render's inline error for the workspace group limit", () => {
    createState.refusal = {
      kind: "limit",
      message: "This workspace has reached its sandbox group limit.",
    };
    render(<NewSandboxGroupPage />);

    expect(
      screen.getByText("This workspace has reached its sandbox group limit."),
    ).toBeInTheDocument();
  });

  it("shows Render's payment method error with a link to Billing", () => {
    createState.refusal = {
      kind: "payment",
      message: "Add a payment method to this workspace to create sandboxes.",
    };
    render(<NewSandboxGroupPage />);

    expect(
      screen.getByText(
        "Add a payment method to this workspace to create sandboxes.",
      ),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("link", { name: "Add payment method" }),
    ).toHaveAttribute("href", "/billing");
  });

  it("shows Render's generic create error inline", () => {
    createState.refusal = {
      kind: "generic",
      message: "Unable to create sandbox group. Try again?",
    };
    render(<NewSandboxGroupPage />);

    expect(
      screen.getByText("Unable to create sandbox group. Try again?"),
    ).toBeInTheDocument();
  });

  it("shows an environment refusal inline under the Project/Environment picker", () => {
    createState.refusal = {
      kind: "environment",
      message: "That environment no longer exists. Choose another or none.",
    };
    render(<NewSandboxGroupPage />);

    expect(screen.getByRole("alert")).toHaveTextContent(
      "That environment no longer exists. Choose another or none.",
    );
  });

  it("navigates to the origin scope on Cancel", async () => {
    const user = userEvent.setup();

    const { unmount } = render(<NewSandboxGroupPage />);
    await user.click(screen.getByRole("button", { name: "Cancel" }));
    expect(navigate).toHaveBeenLastCalledWith({ to: "/sandbox-groups" });
    unmount();

    const { unmount: unmountProject } = render(
      <NewSandboxGroupPage initialProjectId="prj-1" />,
    );
    await user.click(screen.getByRole("button", { name: "Cancel" }));
    expect(navigate).toHaveBeenLastCalledWith({
      to: "/project/$projectId",
      params: { projectId: "prj-1" },
    });
    unmountProject();

    render(
      <NewSandboxGroupPage
        initialProjectId="prj-1"
        initialEnvironmentId="evm-prod"
      />,
    );
    await user.click(screen.getByRole("button", { name: "Cancel" }));
    expect(navigate).toHaveBeenLastCalledWith({
      to: "/project/$projectId/environment/$environmentId",
      params: { projectId: "prj-1", environmentId: "evm-prod" },
    });
  });

  it("matches NewSandboxGroupPageSkeleton's structure, regions, and header copy", () => {
    const { container: pending } = render(<NewSandboxGroupPageSkeleton />);
    const { container: ready } = render(<NewSandboxGroupPage />);

    expect(
      pending.querySelector('[data-route-skeleton="sandbox-group-create"]'),
    ).not.toBeNull();
    for (const region of [
      "page-header",
      "name",
      "project",
      "actions",
      "preview",
    ]) {
      expect(
        pending.querySelector(`[data-skeleton-region="${region}"]`),
      ).not.toBeNull();
    }
    expect(
      pending.querySelector('[data-skeleton-region="page-header"]'),
    ).toHaveTextContent("New Sandbox Group");
    expect(
      pending.querySelector('[data-skeleton-region="page-header"]'),
    ).toHaveTextContent("Beta");
    expect(
      pending.querySelector('[data-skeleton-region="preview"]'),
    ).toHaveClass("hidden", "lg:block");
    expect(
      ready.querySelector(
        ".grid.grid-cols-1.items-start.gap-8",
      ),
    ).not.toBeNull();
    expect(
      pending.querySelector(
        ".grid.grid-cols-1.items-start.gap-8",
      ),
    ).not.toBeNull();
  });
});
