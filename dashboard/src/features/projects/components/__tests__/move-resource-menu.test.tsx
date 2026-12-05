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

// The menu alone (w1/m764): what it lists for where the resource is, and what
// it asks the writes to do. The writes and their refresh run over a real
// client in move-resource-menu-placement.test.tsx.
const toast = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn() }));
vi.mock("sonner", () => ({ toast }));
const router = vi.hoisted(() => ({ invalidate: vi.fn(async () => undefined) }));
vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  useRouter: () => router,
}));
vi.mock("@/features/environments/components/moved-toast", () => ({
  MovedToast: () => null,
}));
vi.mock("@/features/workspaces/context/hooks", async () => {
  const { mockWorkspaceContext } = await import("@/test/mocks/workspace");
  return mockWorkspaceContext();
});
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

/** web in shop's staging; tools has an empty project and a protected env. */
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

function renderMenu(
  onMoveRequested?: (
    destination: EnvironmentView | null,
    proceed: () => void,
  ) => void,
) {
  return render(
    <DropdownMenu>
      <DropdownMenuTrigger>open</DropdownMenuTrigger>
      <DropdownMenuContent>
        <MoveResourceMenu row={web} onMoveRequested={onMoveRequested} />
      </DropdownMenuContent>
    </DropdownMenu>,
  );
}

type User = ReturnType<typeof userEvent.setup>;

// Drive the submenus by keyboard: jsdom's zero-size rects defeat Radix's
// pointer-intent grace area, so a pointer never reaches a nested item.
// ArrowRight opens a submenu; Enter selects the focused item.
async function openSub(user: User, name: string) {
  const trigger = await screen.findByRole("menuitem", { name });
  trigger.focus();
  await user.keyboard("{ArrowRight}");
  return trigger;
}

/** The items of the menu the trigger named `name` opened. */
async function submenu(user: User, name: string) {
  const trigger = await openSub(user, name);
  const id = trigger.getAttribute("aria-controls")!;
  await waitFor(() => expect(document.getElementById(id)).not.toBeNull());
  return document.getElementById(id)!;
}

const texts = (menu: HTMLElement) =>
  [
    ...menu.querySelectorAll(
      '[role="menuitem"], [data-slot="dropdown-menu-label"]',
    ),
  ]
    .filter((node) => node.closest('[role="menu"]') === menu)
    .map((node) => node.textContent);

async function choose(user: User, ...path: string[]) {
  await user.click(screen.getByText("open"));
  for (const name of path.slice(0, -1)) await openSub(user, name);
  const item = await screen.findByRole("menuitem", { name: path.at(-1) });
  item.focus();
  await user.keyboard("{Enter}");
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
  placeWebInStaging();
  vi.mocked(useCapabilities).mockReturnValue(mockCapabilities());
});

describe("the row menu's Move (w1/m764)", () => {
  it("offers the workspace, then each project with its environments in the project's order", async () => {
    const user = userEvent.setup();
    renderMenu();
    await user.click(screen.getByText("open"));
    const move = await submenu(user, "Move");
    expect(texts(move)).toEqual(["Test", "Projects", "shop", "tools", "empty"]);

    const shop = await submenu(user, "shop");
    expect(texts(shop)).toEqual(["Environments", "staging", "production"]);
    // Where it is now is shown, and cannot be chosen.
    expect(
      within(shop).getByRole("menuitem", { name: "staging" }),
    ).toHaveAttribute("data-disabled");
    expect(
      within(shop).getByRole("menuitem", { name: "production" }),
    ).not.toHaveAttribute("data-disabled");
  });

  // w1/m764 t006: on production at 390 px the projects list opened to the
  // row menu's left 51 px past the screen's edge. jsdom has no layout, so this
  // pins the bound that keeps each submenu inside the room Radix reports on
  // the side it opens to (checked in a browser at 390 and 1440 px).
  it("keeps each submenu within the room on the side it opens to", async () => {
    const user = userEvent.setup();
    renderMenu();
    await user.click(screen.getByText("open"));
    const bound =
      "max-w-[min(18rem,var(--radix-dropdown-menu-content-available-width))]";
    expect(await submenu(user, "Move")).toHaveClass(bound);
    expect(await submenu(user, "shop")).toHaveClass(bound);
  });

  it("says a project has no environment to move into", async () => {
    const user = userEvent.setup();
    renderMenu();
    await user.click(screen.getByText("open"));
    await openSub(user, "Move");
    const empty = await submenu(user, "empty");
    expect(texts(empty)).toEqual(["Environments", "No environments"]);
    expect(
      within(empty).getByRole("menuitem", { name: "No environments" }),
    ).toHaveAttribute("data-disabled");
  });

  it("has no workspace item for a resource in no project", async () => {
    read.placement = {
      projects: [project("tools")],
      environments: [environment("ops", "tools")],
    };
    const user = userEvent.setup();
    renderMenu();
    await user.click(screen.getByText("open"));
    expect(texts(await submenu(user, "Move"))).toEqual(["Projects", "tools"]);
  });

  it("moves the resource into the environment chosen, and says so", async () => {
    writes.move.mockResolvedValue({
      moved: [{ key: "service:web", row: web }],
      refused: new Map(),
    });
    const user = userEvent.setup();
    renderMenu();
    await choose(user, "Move", "tools", "ops");

    await waitFor(() => expect(toast.success).toHaveBeenCalledOnce());
    expect(writes.move).toHaveBeenCalledExactlyOnceWith("ops", [
      { key: "service:web", row: web },
    ]);
    expect(writes.ungroup).not.toHaveBeenCalled();
    expect(router.invalidate).toHaveBeenCalled();
    expect(toast.error).not.toHaveBeenCalled();
  });

  it("ungroups it from the workspace item", async () => {
    const user = userEvent.setup();
    renderMenu();
    await choose(user, "Move", "Test");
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
    await choose(user, "Move", "shop", "production");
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
    await choose(user, "Move", "shop", "production");
    await waitFor(() =>
      expect(toast.error).toHaveBeenCalledExactlyOnceWith(
        "Couldn't move service. Please try again in a bit. Sorry!",
      ),
    );
    expect(toast.success).not.toHaveBeenCalled();
  });

  it("hands the host each move with its destination before it writes (w4/m238)", async () => {
    const asked: Array<string | null> = [];
    let proceed: (() => void) | undefined;
    const user = userEvent.setup();
    renderMenu((destination, go) => {
      asked.push(destination?.id ?? null);
      proceed = go;
    });
    await choose(user, "Move", "tools", "ops");
    expect(asked).toEqual(["ops"]);
    expect(writes.move).not.toHaveBeenCalled();
    proceed?.();
    expect(writes.move).toHaveBeenCalledOnce();

    await choose(user, "Move", "Test");
    expect(asked).toEqual(["ops", null]);
    expect(writes.ungroup).not.toHaveBeenCalled();
    proceed?.();
    expect(writes.ungroup).toHaveBeenCalledOnce();
  });
});

describe("the row menu's Move while it reads", () => {
  it("says it is loading", async () => {
    read.placement = null;
    const user = userEvent.setup();
    renderMenu();
    await user.click(screen.getByText("open"));
    expect(texts(await submenu(user, "Move"))).toEqual(["Loading projects…"]);
  });

  it("offers to read again when the read failed", async () => {
    read.placement = null;
    read.error = new Error("down");
    const user = userEvent.setup();
    renderMenu();
    await user.click(screen.getByText("open"));
    const move = await submenu(user, "Move");
    expect(texts(move)).toEqual(["Couldn't load projects.", "Try again"]);
    const retry = within(move).getByRole("menuitem", { name: "Try again" });
    retry.focus();
    await user.keyboard("{Enter}");
    expect(read.refetch).toHaveBeenCalledOnce();
    // The menu stays open for the answer.
    expect(retry).toBeInTheDocument();
  });

  it("is left out while the workspace has no project, and on a Blueprint's Resources", async () => {
    read.placement = { projects: [], environments: [] };
    const user = userEvent.setup();
    const { unmount } = renderMenu();
    await user.click(screen.getByText("open"));
    await screen.findByRole("menu");
    expect(screen.queryByRole("menuitem", { name: "Move" })).toBeNull();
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
    await user.click(screen.getByText("open"));
    await openSub(user, "Move");
    const tools = await submenu(user, "tools");
    const vault = within(tools).getByRole("menuitem", { name: "vault" });
    expect(vault).toHaveAttribute("aria-disabled", "true");
    vault.focus();
    expect(await screen.findByRole("tooltip")).toHaveTextContent(ADMIN_ONLY);
    await user.keyboard("{Enter}");
    expect(writes.move).not.toHaveBeenCalled();
    // The rest of the project stays open to them.
    expect(
      within(tools).getByRole("menuitem", { name: "ops" }),
    ).not.toHaveAttribute("aria-disabled");
  });

  it("lets an Admin move into a protected environment", async () => {
    const user = userEvent.setup();
    renderMenu();
    await choose(user, "Move", "tools", "vault");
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
