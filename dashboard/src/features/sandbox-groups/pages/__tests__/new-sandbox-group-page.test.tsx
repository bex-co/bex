import { beforeEach, describe, expect, it, vi, type Mock } from "vitest";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import userEvent, { type UserEvent } from "@testing-library/user-event";
import { a11yViolations } from "@/test/axe";
import { serverRendered } from "@/test/hydration";
import { expectPressMarksFields } from "@/test/press-marks-fields";
import type { SandboxGroupRefusal } from "@/features/sandbox-groups/hooks/use-create-sandbox-group";

const navigate = vi.fn();
const router = vi.hoisted(() => ({
  routesById: {
    "/sandbox-groups_/$sandboxGroupId": { id: "group-layout" },
    "/sandbox-groups_/$sandboxGroupId/": { id: "group-sandboxes" },
  },
  loadRouteChunk: vi.fn(
    async (_route: unknown): Promise<undefined> => undefined,
  ),
}));
const railPreload = vi.hoisted(() => vi.fn(async () => undefined));
vi.mock("@/common/components/dashboard-layout/contextual-rails", () => ({
  CONTEXTUAL_RAILS: { sandboxGroup: { preload: railPreload } },
}));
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
  useRouter: () => router,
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
  create: Mock;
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

const groupsState = vi.hoisted(() => ({
  groups: [] as { name: string }[],
  loading: false,
}));
vi.mock("@/features/sandbox-groups/hooks/use-sandbox-groups", () => ({
  useSandboxGroups: () => groupsState,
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

const named = (...names: string[]) => names.map((name) => ({ name }));

/** Replaces the name the page opens with. */
async function fillName(user: UserEvent, name: string) {
  await user.clear(screen.getByLabelText("Name"));
  await user.type(screen.getByLabelText("Name"), name);
}

beforeEach(() => {
  vi.clearAllMocks();
  groupsState.groups = [];
  groupsState.loading = false;
  router.loadRouteChunk.mockImplementation(async () => undefined);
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
    expect(nameInput).toHaveAttribute("aria-invalid", "false");
    expect(screen.getByRole("button", { name: "Cancel" })).toBeEnabled();

    const preview = screen.getByTestId("sandbox-group-preview");
    expect(preview).toHaveClass("hidden", "lg:block");
    expect(preview).toHaveTextContent("My Sandboxes");

    await user.clear(nameInput);
    expect(preview).toHaveTextContent("my-sandbox-group");
    await user.type(nameInput, "agent-pool");
    expect(preview).toHaveTextContent("agent-pool");

    expect(await a11yViolations(container)).toEqual([]);
  });

  // w3-routine/387: the field was empty, so the customer had to think of a
  // name. Render compares whole names in their case, as bex-api does.
  it.each([
    [[], "My Sandboxes"],
    [["My Sandboxes"], "My Sandboxes 2"],
    [["My Sandboxes", "My Sandboxes 2"], "My Sandboxes 3"],
    [["My Sandboxes 3", "Default", "My Sandboxes"], "My Sandboxes 2"],
    [["my sandboxes", "My Sandboxes 2", "My Sandboxes (old)"], "My Sandboxes"],
  ])(
    "beside groups %j it opens as %j, and one press creates it",
    async (names, offered) => {
      groupsState.groups = named(...names);
      const user = userEvent.setup();
      render(<NewSandboxGroupPage />);

      const name = screen.getByLabelText("Name");
      expect(name).toHaveValue(offered);
      expect(name).toHaveFocus();
      await user.click(
        screen.getByRole("button", { name: "Create Sandbox Group" }),
      );
      expect(createState.create).toHaveBeenCalledExactlyOnceWith(offered, null);
    },
  );

  it("fills in the name when the groups arrive after the page, the focus where it was", () => {
    groupsState.loading = true;
    const { rerender } = render(<NewSandboxGroupPage />);
    const name = screen.getByLabelText("Name");
    expect(name).toHaveValue("");

    groupsState.loading = false;
    groupsState.groups = named("My Sandboxes");
    rerender(<NewSandboxGroupPage />);
    expect(name).toHaveValue("My Sandboxes 2");
    expect(name).toHaveFocus();
    expect(name).toHaveAttribute("aria-invalid", "false");
  });

  it.each([
    ["typed", "ci-runners", "ci-runners"],
    ["typed and emptied", "c{Backspace}", ""],
  ])("keeps what was %s before the groups arrived", async (_, keys, kept) => {
    groupsState.loading = true;
    const user = userEvent.setup();
    const { rerender } = render(<NewSandboxGroupPage />);
    const name = screen.getByLabelText("Name");
    await user.type(name, keys);

    groupsState.loading = false;
    groupsState.groups = named("My Sandboxes");
    rerender(<NewSandboxGroupPage />);
    expect(name).toHaveValue(kept);
    expect(name).toHaveFocus();
  });

  it("creates nothing when pressed before the groups arrive, then offers the name", async () => {
    groupsState.loading = true;
    const user = userEvent.setup();
    const { rerender } = render(<NewSandboxGroupPage />);
    const submit = screen.getByRole("button", { name: "Create Sandbox Group" });
    await user.click(submit);
    const name = screen.getByLabelText("Name");
    expect(name).toHaveAccessibleDescription("Required");
    expect(createState.create).not.toHaveBeenCalled();

    groupsState.loading = false;
    groupsState.groups = named("My Sandboxes");
    rerender(<NewSandboxGroupPage />);
    expect(name).toHaveValue("My Sandboxes 2");
    expect(name).not.toHaveAccessibleDescription();
    expect(name).toHaveFocus();
    await user.click(submit);
    expect(createState.create).toHaveBeenCalledExactlyOnceWith(
      "My Sandboxes 2",
      null,
    );
  });

  // The server's HTML has the field before React does. A press there would
  // submit the form natively, which reloads the page.
  it("keeps what was typed before the page hydrated, and takes the press from then on", async () => {
    const user = userEvent.setup();
    const { getByLabelText, getByRole, getByTestId, hydrate } = serverRendered(
      <NewSandboxGroupPage />,
    );
    const name = getByLabelText("Name");
    const submit = getByRole("button", { name: "Create Sandbox Group" });
    expect(name).toHaveValue("My Sandboxes");
    expect(name).toBeEnabled();
    expect(submit).toBeDisabled();
    await fillName(user, "ci-runners");

    await hydrate();
    expect(getByLabelText("Name")).toBe(name);
    expect(name).toHaveValue("ci-runners");
    // Not only in the field: the page's next render keeps it.
    expect(getByTestId("sandbox-group-preview")).toHaveTextContent(
      "ci-runners",
    );
    expect(name).toHaveFocus();
    await user.click(submit);
    expect(createState.create).toHaveBeenCalledExactlyOnceWith(
      "ci-runners",
      null,
    );
  });

  // w3-routine/388: the focus a browser gives a field in the server's HTML puts
  // the caret before its text, so what was typed next went in front of the name.
  it.each([
    ["untouched", 0, "My Sandboxes!"],
    ["moved", 2, "My! Sandboxes"],
  ])(
    "typing goes on after the offered name once hydrated, the caret %s",
    async (_, caret, typed) => {
      const user = userEvent.setup();
      const { getByLabelText, hydrate } = serverRendered(
        <NewSandboxGroupPage />,
      );
      const name = getByLabelText<HTMLInputElement>("Name");
      name.focus();
      name.setSelectionRange(caret, caret);

      await hydrate();
      await user.keyboard("!");
      expect(name).toHaveValue(typed);
    },
  );

  // w3-routine/388: only the press said so, once bex-api had refused it.
  it("marks a name one of the groups has as it is typed, and a press on it sends nothing", async () => {
    groupsState.groups = named("nightly", "default");
    const user = userEvent.setup();
    const { container } = render(<NewSandboxGroupPage />);
    const name = screen.getByLabelText("Name");
    const line = "There's an error above. Please fix it to continue.";

    await fillName(user, "nightl");
    expect(name).not.toHaveAccessibleDescription();
    await user.type(name, "y");
    expect(name).toHaveAttribute("aria-invalid", "true");
    expect(name).toHaveAccessibleDescription("Name already in use");
    expect(screen.getByText(line)).toBeInTheDocument();
    expect(await a11yViolations(container)).toEqual([]);

    await expectPressMarksFields({
      user,
      button: () =>
        screen.getByRole("button", { name: "Create Sandbox Group" }),
      create: createState.create,
      fields: { Name: { says: "Name already in use", fill: "nightly-2" } },
      line,
    });
    await user.type(name, "{Enter}");
    expect(createState.create).toHaveBeenCalledExactlyOnceWith(
      "nightly-2",
      null,
    );
  });

  // As bex-api compares them: trimmed, whole and in their case.
  it.each([
    ["  nightly ", true],
    ["Nightly", false],
    ["nightly 2", false],
  ])("beside a group named nightly, %j is taken: %s", async (typed, taken) => {
    groupsState.groups = named("nightly");
    const user = userEvent.setup();
    render(<NewSandboxGroupPage />);
    await fillName(user, typed);
    expect(screen.getByLabelText("Name")).toHaveAttribute(
      "aria-invalid",
      String(taken),
    );
  });

  it("marks a taken name typed before the groups arrived once they do", async () => {
    groupsState.loading = true;
    const user = userEvent.setup();
    const { rerender } = render(<NewSandboxGroupPage />);
    const name = screen.getByLabelText("Name");
    await user.type(name, "nightly");
    expect(name).not.toHaveAccessibleDescription();

    groupsState.loading = false;
    groupsState.groups = named("nightly");
    rerender(<NewSandboxGroupPage />);
    expect(name).toHaveAccessibleDescription("Name already in use");
  });

  // The create reads the groups again, and the new one is now among them.
  it("keeps the name it created the group with, unmarked, while the page leaves", async () => {
    createState.create.mockImplementation(async (name: string) => {
      groupsState.groups = named(name);
      return { id: "sbg-new" };
    });
    const user = userEvent.setup();
    render(<NewSandboxGroupPage />);
    await user.click(
      screen.getByRole("button", { name: "Create Sandbox Group" }),
    );
    await waitFor(() => expect(navigate).toHaveBeenCalled());
    const name = screen.getByLabelText("Name");
    expect(name).toHaveValue("My Sandboxes");
    expect(name).toHaveAttribute("aria-invalid", "false");
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });

  it("marks nothing while the create is still under way", () => {
    groupsState.groups = named("My Sandboxes");
    createState.busy = true;
    const { rerender } = render(<NewSandboxGroupPage />);
    const name = screen.getByLabelText("Name");
    fireEvent.change(name, { target: { value: "My Sandboxes" } });
    expect(name).toHaveAttribute("aria-invalid", "false");

    createState.busy = false;
    rerender(<NewSandboxGroupPage />);
    expect(name).toHaveAccessibleDescription("Name already in use");
  });

  // w3-routine/m836: the button was off until there was a name, where Render's
  // takes the press and marks the field.
  it("marks an empty name when pressed, or as soon as it is emptied, then creates the group", async () => {
    const user = userEvent.setup();
    const { container } = render(<NewSandboxGroupPage />);
    await user.clear(screen.getByLabelText("Name"));
    const line = "There's an error above. Please fix it to continue.";
    await expectPressMarksFields({
      user,
      button: () =>
        screen.getByRole("button", { name: "Create Sandbox Group" }),
      create: createState.create,
      fields: { Name: { says: "Required", fill: "ci-runners" } },
      line,
    });
    const name = screen.getByLabelText("Name");
    await user.clear(name);
    expect(name).toHaveAccessibleDescription("Required");
    expect(screen.getByText(line)).toBeInTheDocument();
    expect(await a11yViolations(container)).toEqual([]);

    await user.type(name, "ci-runners{Enter}");
    expect(createState.create).toHaveBeenCalledExactlyOnceWith(
      "ci-runners",
      null,
    );
  });

  it("creates the group with trimmed name and navigates to its Sandboxes page", async () => {
    const user = userEvent.setup();
    render(<NewSandboxGroupPage />);

    await fillName(user, "  ci-runners  ");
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

  it("loads the group page's code on mount, so the landing paints its skeleton (w1/170)", async () => {
    render(<NewSandboxGroupPage />);

    await waitFor(() => expect(railPreload).toHaveBeenCalledTimes(1));
    expect(router.loadRouteChunk.mock.calls).toEqual([
      [router.routesById["/sandbox-groups_/$sandboxGroupId"]],
      [router.routesById["/sandbox-groups_/$sandboxGroupId/"]],
    ]);
    expect(navigate).not.toHaveBeenCalled();
  });

  it("lands only once the group page's code has loaded, the form busy until then (w1/170)", async () => {
    // The layout's chunk is still downloading when the create answers.
    let chunkLoaded!: () => void;
    const layoutChunk = new Promise<undefined>((resolve) => {
      chunkLoaded = () => resolve(undefined);
    });
    router.loadRouteChunk.mockImplementation((route) =>
      route === router.routesById["/sandbox-groups_/$sandboxGroupId"]
        ? layoutChunk
        : Promise.resolve(undefined),
    );
    const user = userEvent.setup();
    render(<NewSandboxGroupPage />);

    await fillName(user, "ci-runners");
    await user.click(
      screen.getByRole("button", { name: "Create Sandbox Group" }),
    );

    await waitFor(() => expect(refetchQueries).toHaveBeenCalledTimes(1));
    await user.type(screen.getByLabelText("Name"), "{Enter}");
    expect(createState.create).toHaveBeenCalledTimes(1);
    expect(navigate).not.toHaveBeenCalled();
    expect(
      screen.getByRole("button", { name: "Create Sandbox Group" }),
    ).toBeDisabled();
    expect(screen.getByRole("button", { name: "Cancel" })).toBeDisabled();

    chunkLoaded();
    await waitFor(() =>
      expect(navigate).toHaveBeenCalledWith({
        to: "/sandbox-groups/$sandboxGroupId",
        params: { sandboxGroupId: "sbg-new" },
      }),
    );
  });

  it("lands when the group page's code fails to load, leaving it to the navigation (w1/170)", async () => {
    router.loadRouteChunk.mockRejectedValue(new Error("chunk failed"));
    const user = userEvent.setup();
    render(<NewSandboxGroupPage />);

    await fillName(user, "ci-runners");
    await user.click(
      screen.getByRole("button", { name: "Create Sandbox Group" }),
    );

    await waitFor(() =>
      expect(navigate).toHaveBeenCalledWith({
        to: "/sandbox-groups/$sandboxGroupId",
        params: { sandboxGroupId: "sbg-new" },
      }),
    );
  });

  it("stays on the page when the create is refused (w1/170)", async () => {
    createState.create.mockResolvedValue(null);
    const user = userEvent.setup();
    render(<NewSandboxGroupPage />);

    await fillName(user, "ci-runners");
    await user.click(
      screen.getByRole("button", { name: "Create Sandbox Group" }),
    );

    await waitFor(() =>
      expect(createState.create).toHaveBeenCalledWith("ci-runners", null),
    );
    expect(navigate).not.toHaveBeenCalled();
    expect(refetchQueries).not.toHaveBeenCalled();
    expect(screen.getByLabelText("Name")).toHaveValue("ci-runners");
  });

  it("submits the preselected environment from an environment create URL", async () => {
    const user = userEvent.setup();
    render(
      <NewSandboxGroupPage
        initialProjectId="prj-1"
        initialEnvironmentId="evm-prod"
      />,
    );

    await fillName(user, "ci-runners");
    await user.click(
      screen.getByRole("button", { name: "Create Sandbox Group" }),
    );

    expect(createState.create).toHaveBeenCalledWith("ci-runners", "evm-prod");
    await waitFor(() =>
      expect(navigate).toHaveBeenCalledWith({
        to: "/sandbox-groups/$sandboxGroupId",
        params: { sandboxGroupId: "sbg-new" },
      }),
    );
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
    const environment = screen.getByRole("combobox", { name: "Environment" });
    expect(environment).toBeInvalid();
    expect(environment).toHaveAccessibleDescription(
      "That environment no longer exists. Choose another or none.",
    );
    expect(screen.getByRole("combobox", { name: "Project" })).toBeValid();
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
      ready.querySelector(".grid.grid-cols-1.items-start.gap-8"),
    ).not.toBeNull();
    expect(
      pending.querySelector(".grid.grid-cols-1.items-start.gap-8"),
    ).not.toBeNull();
  });

  // w1/197: the Project row's selects are as wide in the frame as on the
  // page only if the slash between them is: the frame draws the page's own.
  it("draws the page's slash between the Project row's selects, inkless", () => {
    const slash = (container: HTMLElement) =>
      container.querySelector<HTMLElement>(
        '[data-slot="project-selects-separator"]',
      )!;
    const pending = slash(render(<NewSandboxGroupPageSkeleton />).container);
    const ready = slash(render(<NewSandboxGroupPage />).container);
    expect(pending).toHaveClass("invisible");
    expect(ready).not.toHaveClass("invisible");
    pending.classList.remove("invisible");
    expect(pending.outerHTML).toBe(ready.outerHTML);
  });
});
