import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuTrigger,
} from "@/common/components/ui/dropdown-menu";
import { MoveResourceMenu } from "@/features/projects/components/move-resource-menu";
import { MoveDisabledContext } from "@/features/projects/lib/move-disabled";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import type { EnvironmentView } from "@/features/environments/hooks/use-environments";
import type { WorkspacePlacement } from "@/features/environments/lib/workspace-placement";
import type { ResourceRow } from "@/features/projects/types";
import { CREATE_REASON, mockCapabilities } from "@/test/mocks/capabilities";

// The row menu's Move (`OverflowMove`, w2/m814): two-step Projects →
// Environments panel with explicit Close / Move service footer, omitting the
// current environment, and inline Create new project / Create new environment.
const toast = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn() }));
vi.mock("sonner", () => ({ toast }));
const router = vi.hoisted(() => ({ invalidate: vi.fn(async () => undefined) }));
vi.mock("@tanstack/react-router", async (importOriginal) => {
  const { PlainLink } = await import("@/test/mocks/router-link");
  return {
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    Link: PlainLink,
    useNavigate: () => vi.fn(),
    useRouter: () => router,
  };
});
vi.mock("@apollo/client/react", () => ({
  useApolloClient: () => ({
    query: vi.fn(),
    mutate: vi.fn(),
    refetchQueries: vi.fn(async () => []),
  }),
  useMutation: () => [vi.fn(), { loading: false }],
}));
vi.mock("@/features/environments/components/moved-toast", () => ({
  MovedToast: () => null,
}));
const workspace = vi.hoisted(() => ({
  name: "Test" as string | undefined,
  plan: "pro",
}));
vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => ({
    currentWorkspaceId: "tea-test",
    currentWorkspace:
      workspace.name === undefined
        ? { id: "tea-test", name: "", plan: workspace.plan }
        : { id: "tea-test", name: workspace.name, plan: workspace.plan },
  }),
}));
const writes = vi.hoisted(() => ({
  move: vi.fn(),
  ungroup: vi.fn(async () => []),
}));
vi.mock("@/features/environments/hooks/use-move-services", () => ({
  useMoveServices: () => writes.move,
}));
vi.mock("@/features/projects/hooks/use-ungroup-resources", () => ({
  useUngroupResources: () => ({ ungroup: writes.ungroup, ungrouping: false }),
}));
const read = vi.hoisted(() => ({
  placement: null as WorkspacePlacement | null,
  error: undefined as Error | undefined,
  refetch: vi.fn(async () => undefined),
}));
vi.mock("@/features/environments/hooks/use-workspace-placement", () => ({
  useWorkspacePlacement: () => read,
}));

function environment(
  id: string,
  projectId: string,
  own: Partial<EnvironmentView> = {},
): EnvironmentView {
  return {
    id,
    name: id,
    projectId,
    serviceIds: [],
    databaseIds: [],
    keyValueIds: [],
    envGroupIds: [],
    protectedStatus: "unprotected",
    networkIsolationEnabled: false,
    ipAllowListEntries: [],
    ...own,
  } as unknown as EnvironmentView;
}

const project = (id: string, serviceIds: string[] = []) => ({
  id,
  name: id,
  ownerId: "tea-test",
  serviceIds,
  databaseIds: [],
  keyValueIds: [],
});

const web: ResourceRow = {
  kind: "service",
  id: "web",
  name: "web",
  createdAt: null,
  updatedAt: null,
  runtime: null,
  region: null,
};

/** web in shop's staging; tools has ops and protected vault; empty has none. */
function placeWebInStaging() {
  read.placement = {
    projects: [project("shop", ["web"]), project("tools"), project("empty")],
    environments: [
      environment("staging", "shop", { serviceIds: ["web"] }),
      environment("production", "shop"),
      environment("ops", "tools"),
      environment("vault", "tools", { protectedStatus: "protected" }),
    ],
  };
}

function renderMenu(row: ResourceRow = web) {
  return render(
    <DropdownMenu>
      <DropdownMenuTrigger>open</DropdownMenuTrigger>
      <DropdownMenuContent>
        <MoveResourceMenu row={row} />
      </DropdownMenuContent>
    </DropdownMenu>,
  );
}

type User = ReturnType<typeof userEvent.setup>;

async function openMovePanel(user: User) {
  await user.click(screen.getByText("open"));
  const trigger = await screen.findByRole("menuitem", { name: "Move" });
  trigger.focus();
  await user.keyboard("{ArrowRight}");
  await waitFor(() =>
    expect(
      document.querySelector('[data-slot="overflow-move-panel"]'),
    ).not.toBeNull(),
  );
  return document.querySelector<HTMLElement>(
    '[data-slot="overflow-move-panel"]',
  )!;
}

beforeEach(() => {
  for (const mock of [...Object.values(toast), router.invalidate]) {
    mock.mockClear();
  }
  writes.move.mockReset();
  writes.move.mockResolvedValue({ moved: [], refused: new Map() });
  writes.ungroup.mockClear();
  read.error = undefined;
  read.refetch.mockClear();
  workspace.name = "Test";
  workspace.plan = "pro";
  placeWebInStaging();
  vi.mocked(useCapabilities).mockReturnValue(mockCapabilities());
});

describe("the row menu's Move (`OverflowMove`, w2/m814)", () => {
  it("opens the two-step Projects → Environments panel, omits current environment, and waits for Move service", async () => {
    const user = userEvent.setup();
    renderMenu();
    const panel = await openMovePanel(user);

    // Step 1: workspace ungroup item, Projects heading, Create new project, projects.
    expect(
      within(panel).getByRole("button", { name: "Test" }),
    ).toBeInTheDocument();
    expect(within(panel).getByText("Projects")).toBeInTheDocument();
    expect(
      within(panel).getByRole("button", { name: "Create new project" }),
    ).toBeInTheDocument();
    expect(
      within(panel).getByRole("button", { name: "shop" }),
    ).toBeInTheDocument();
    expect(
      within(panel).getByRole("button", { name: "tools" }),
    ).toBeInTheDocument();
    expect(
      within(panel).getByRole("button", { name: "empty" }),
    ).toBeInTheDocument();
    expect(
      within(panel).getByRole("button", { name: "Move service" }),
    ).toBeDisabled();

    // Step 2: clicking shop transitions in place; current environment (staging) is omitted.
    await user.click(within(panel).getByRole("button", { name: "shop" }));
    expect(within(panel).getByText("Environments")).toBeInTheDocument();
    expect(within(panel).queryByRole("button", { name: "staging" })).toBeNull();
    const prod = within(panel).getByRole("button", { name: "production" });
    await user.click(prod);
    expect(prod).toHaveAttribute("aria-pressed", "true");
    // Still zero mutations until Move service is clicked!
    expect(writes.move).not.toHaveBeenCalled();
    expect(
      within(panel).getByRole("button", { name: "Move service" }),
    ).toBeEnabled();

    // Back button returns to Step 1 and clears the selection.
    await user.click(within(panel).getByRole("button", { name: "shop" }));
    expect(within(panel).getByText("Projects")).toBeInTheDocument();
    expect(
      within(panel).getByRole("button", { name: "Move service" }),
    ).toBeDisabled();
  });

  it("bounds the sub-content within Radix's available width for 390 px and 1440 px viewports", async () => {
    const user = userEvent.setup();
    renderMenu();
    const panel = await openMovePanel(user);
    const subContent = panel.closest('[data-slot="dropdown-menu-sub-content"]');
    expect(subContent).toHaveClass(
      "max-w-[min(18rem,var(--radix-dropdown-menu-content-available-width))]",
    );
    expect(panel).toHaveClass("w-[min(18rem,calc(100vw-2rem))]");
  });

  it("falls back to 'No project' when the workspace name is unknown", async () => {
    workspace.name = undefined;
    const user = userEvent.setup();
    renderMenu();
    const panel = await openMovePanel(user);
    expect(
      within(panel).getByRole("button", { name: "No project" }),
    ).toBeInTheDocument();
    expect(
      within(panel).queryByRole("button", { name: "Remove from project" }),
    ).toBeNull();
  });

  it("says a project has no environment to move into while keeping Create new environment available", async () => {
    const user = userEvent.setup();
    renderMenu();
    const panel = await openMovePanel(user);
    await user.click(within(panel).getByRole("button", { name: "empty" }));
    expect(within(panel).getByText("Environments")).toBeInTheDocument();
    expect(
      within(panel).getByRole("button", { name: "Create new environment" }),
    ).toBeEnabled();
    expect(within(panel).getByText("No environments")).toBeInTheDocument();
  });

  it("has no workspace item for a resource in no project", async () => {
    read.placement = {
      projects: [project("tools")],
      environments: [environment("ops", "tools")],
    };
    const user = userEvent.setup();
    renderMenu();
    const panel = await openMovePanel(user);
    expect(within(panel).queryByRole("button", { name: "Test" })).toBeNull();
    expect(
      within(panel).getByRole("button", { name: "tools" }),
    ).toBeInTheDocument();
  });

  it("moves the resource into the selected environment when Move service is clicked", async () => {
    writes.move.mockResolvedValue({
      moved: [{ key: "service:web", row: web }],
      refused: new Map(),
    });
    const user = userEvent.setup();
    renderMenu();
    const panel = await openMovePanel(user);
    await user.click(within(panel).getByRole("button", { name: "tools" }));
    await user.click(within(panel).getByRole("button", { name: "ops" }));
    expect(writes.move).not.toHaveBeenCalled();

    await user.click(
      within(panel).getByRole("button", { name: "Move service" }),
    );
    await waitFor(() => expect(toast.success).toHaveBeenCalledOnce());
    expect(writes.move).toHaveBeenCalledExactlyOnceWith("ops", [
      { key: "service:web", row: web },
    ]);
    expect(writes.ungroup).not.toHaveBeenCalled();
    expect(router.invalidate).toHaveBeenCalled();
    expect(toast.error).not.toHaveBeenCalled();
  });

  it("ungroups the resource when workspace is selected and Move service is clicked", async () => {
    const user = userEvent.setup();
    renderMenu();
    const panel = await openMovePanel(user);
    await user.click(within(panel).getByRole("button", { name: "Test" }));
    expect(writes.ungroup).not.toHaveBeenCalled();

    await user.click(
      within(panel).getByRole("button", { name: "Move service" }),
    );
    await waitFor(() => expect(writes.ungroup).toHaveBeenCalledOnce());
    expect(writes.ungroup).toHaveBeenCalledWith(
      expect.objectContaining({ id: "shop", name: "shop" }),
      [web],
    );
    expect(writes.move).not.toHaveBeenCalled();
  });

  it("shows a refusal's reason, and no success", async () => {
    writes.move.mockResolvedValue({
      moved: [],
      refused: new Map([["service:web", "Only an admin can move it."]]),
    });
    const user = userEvent.setup();
    renderMenu();
    const panel = await openMovePanel(user);
    await user.click(within(panel).getByRole("button", { name: "shop" }));
    await user.click(
      within(panel).getByRole("button", { name: "production" }),
    );
    await user.click(
      within(panel).getByRole("button", { name: "Move service" }),
    );
    await waitFor(() =>
      expect(toast.error).toHaveBeenCalledExactlyOnceWith(
        "Only an admin can move it.",
      ),
    );
    expect(toast.success).not.toHaveBeenCalled();
  });

  it("says nothing moved when it cannot read where everything is", async () => {
    writes.move.mockRejectedValue(new Error("read failed"));
    const user = userEvent.setup();
    renderMenu();
    const panel = await openMovePanel(user);
    await user.click(within(panel).getByRole("button", { name: "shop" }));
    await user.click(
      within(panel).getByRole("button", { name: "production" }),
    );
    await user.click(
      within(panel).getByRole("button", { name: "Move service" }),
    );
    await waitFor(() =>
      expect(toast.error).toHaveBeenCalledExactlyOnceWith(
        "Couldn't move service. Please try again in a bit. Sorry!",
      ),
    );
    expect(toast.success).not.toHaveBeenCalled();
  });
});

describe("the row menu's Move while it reads", () => {
  it("shows a loading spinner while placement loads", async () => {
    read.placement = null;
    const user = userEvent.setup();
    renderMenu();
    const panel = await openMovePanel(user);
    expect(within(panel).getByRole("status")).toHaveTextContent(
      "Loading projects…",
    );
    expect(
      within(panel).getByRole("button", { name: "Move service" }),
    ).toBeDisabled();
  });

  it("offers to read again when the read failed", async () => {
    read.placement = null;
    read.error = new Error("down");
    const user = userEvent.setup();
    renderMenu();
    const panel = await openMovePanel(user);
    expect(
      within(panel).getByText("Couldn't load projects."),
    ).toBeInTheDocument();
    const retry = within(panel).getByRole("button", { name: "Try again" });
    await user.click(retry);
    expect(read.refetch).toHaveBeenCalledOnce();
    expect(retry).toBeInTheDocument();
  });

  it("stays available with Create new project when the workspace has no project, and is omitted on Blueprint Resources", async () => {
    read.placement = { projects: [], environments: [] };
    const user = userEvent.setup();
    const { unmount } = renderMenu();
    const panel = await openMovePanel(user);
    expect(
      within(panel).getByRole("button", { name: "Create new project" }),
    ).toBeEnabled();
    unmount();

    placeWebInStaging();
    render(
      <MoveDisabledContext.Provider value>
        <DropdownMenu>
          <DropdownMenuTrigger>open</DropdownMenuTrigger>
          <DropdownMenuContent>
            <MoveResourceMenu row={web} />
          </DropdownMenuContent>
        </DropdownMenu>
      </MoveDisabledContext.Provider>,
    );
    await user.click(screen.getByText("open"));
    await screen.findByRole("menu");
    expect(screen.queryByRole("menuitem", { name: "Move" })).toBeNull();
  });
});

describe("the row menu's Move and who may move (w3/m281)", () => {
  const ADMIN_ONLY =
    "Only an admin can create resources in a protected environment or move them into or out of it.";

  it("keeps a protected environment focusable with its reason for a non-Admin, and moves nothing", async () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "DEVELOPER", canManage: false }),
    );
    const user = userEvent.setup();
    renderMenu();
    const panel = await openMovePanel(user);
    await user.click(within(panel).getByRole("button", { name: "tools" }));
    const vault = within(panel).getByRole("button", { name: /vault/ });
    expect(vault).toHaveAttribute("aria-disabled", "true");
    vault.focus();
    expect(await screen.findByRole("tooltip")).toHaveTextContent(ADMIN_ONLY);
    await user.click(vault);
    expect(
      within(panel).getByRole("button", { name: "Move service" }),
    ).toBeDisabled();
    expect(writes.move).not.toHaveBeenCalled();
    // Unprotected sibling stays selectable.
    expect(
      within(panel).getByRole("button", { name: "ops" }),
    ).not.toHaveAttribute("aria-disabled");
  });

  it("lets an Admin move into a protected environment", async () => {
    const user = userEvent.setup();
    renderMenu();
    const panel = await openMovePanel(user);
    await user.click(within(panel).getByRole("button", { name: "tools" }));
    await user.click(within(panel).getByRole("button", { name: /vault/ }));
    await user.click(
      within(panel).getByRole("button", { name: "Move service" }),
    );
    await waitFor(() => expect(writes.move).toHaveBeenCalledOnce());
    expect(writes.move).toHaveBeenCalledWith("vault", expect.any(Array));
  });

  it("keeps a non-Admin's Move out of a protected environment focusable with the reason", async () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "DEVELOPER", canManage: false }),
    );
    read.placement!.environments[0].protectedStatus = "protected";
    const user = userEvent.setup();
    renderMenu();
    await user.click(screen.getByText("open"));
    const item = await screen.findByRole("menuitem", { name: "Move" });
    expect(item).toHaveAttribute("aria-disabled", "true");
    item.focus();
    expect(await screen.findByRole("tooltip")).toHaveTextContent(ADMIN_ONLY);
    await user.keyboard("{ArrowRight}{Enter}");
    expect(writes.move).not.toHaveBeenCalled();
    expect(writes.ungroup).not.toHaveBeenCalled();
  });

  it("gives a Viewer the role's reason instead of a refusal after a click", async () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "VIEWER", canCreate: false }),
    );
    const user = userEvent.setup();
    renderMenu();
    await user.click(screen.getByText("open"));
    const item = await screen.findByRole("menuitem", { name: "Move" });
    expect(item).toHaveAttribute("aria-disabled", "true");
    item.focus();
    expect(await screen.findByRole("tooltip")).toHaveTextContent(CREATE_REASON);
  });
});
