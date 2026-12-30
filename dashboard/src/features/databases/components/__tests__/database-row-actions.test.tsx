import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { DatabaseRowActions } from "@/features/databases/components/database-row-actions";
import type { DatabaseView } from "@/features/databases/types";
import { MoveDisabledContext } from "@/features/projects/lib/move-disabled";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { mockCapabilities } from "@/test/mocks/capabilities";
import { lifecycleRows, lifecycleState } from "@/test/mocks/resource-actions";

const navigate = vi.hoisted(() => vi.fn());
vi.mock("@tanstack/react-router", async (importOriginal) => {
  const { PlainLink } = await import("@/test/mocks/router-link");
  return {
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    Link: PlainLink,
    useNavigate: () => navigate,
  };
});

const projection = vi.hoisted(() => ({
  state: null as unknown,
  asked: [] as (string | null)[],
}));
vi.mock("@/features/capabilities/hooks/use-resource-actions", () => ({
  useDatastoreActions: (_kind: string, id: string | null) => {
    projection.asked.push(id);
    return projection.state;
  },
}));
const apolloQuery = vi.hoisted(() => vi.fn());
const apolloMutate = vi.hoisted(() => vi.fn());
vi.mock("@apollo/client/react", () => ({
  useApolloClient: () => ({ query: apolloQuery }),
  useMutation: () => [apolloMutate],
}));
vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => ({ currentWorkspaceId: "tea-test" }),
}));
// The row's Move (w1/m764) lists the workspace's projects and environments.
vi.mock("@/features/environments/hooks/use-workspace-placement", () => ({
  useWorkspacePlacement: () => ({
    placement: {
      projects: [
        {
          id: "prj-1",
          name: "Shop",
          ownerId: "tea-test",
          serviceIds: [],
          databaseIds: [],
          keyValueIds: [],
        },
      ],
      environments: [],
    },
    error: undefined,
    refetch: async () => undefined,
  }),
}));
vi.mock("@/features/environments/hooks/use-protected-placement", () => ({
  useProtectedPlacement: () => ({
    restricts: () => false,
    reason: undefined,
  }),
}));

const DB: DatabaseView = {
  id: "shop-db",
  name: "shop-db",
  status: "available",
  plan: "free",
  version: "18",
  diskSizeGB: 1,
  createdAt: null,
  public: false,
  suspended: "not_suspended",
};

beforeEach(() => {
  vi.mocked(useCapabilities).mockReturnValue(mockCapabilities());
  projection.state = lifecycleState(DB.id, "allowed");
  projection.asked = [];
  apolloQuery.mockReset();
  apolloQuery.mockResolvedValue({
    data: { databaseActions: lifecycleRows("allowed") },
  });
  apolloMutate.mockReset();
  apolloMutate.mockResolvedValue({ data: {} });
  navigate.mockReset();
});

describe("DatabaseRowActions", () => {
  it("lists Metrics, Settings, Move, Generate Blueprint, and Suspend/Resume in Render's exact order", async () => {
    const user = userEvent.setup();
    render(<DatabaseRowActions database={DB} />);

    await user.click(
      screen.getByRole("button", { name: "Actions for shop-db" }),
    );
    const items = await screen.findAllByRole("menuitem");
    expect(items.map((el) => el.textContent?.trim())).toEqual([
      "Metrics",
      "Settings",
      "Move",
      "Generate Blueprint",
      "Suspend",
    ]);
    expect(items[0]).toHaveAttribute("href", "/databases/shop-db/metrics");
    expect(items[1]).toHaveAttribute("href", "/databases/shop-db");
    // Render's row menu omits Delete and Restart.
    expect(screen.queryByRole("menuitem", { name: "Delete" })).toBeNull();
    expect(screen.queryByRole("menuitem", { name: "Restart" })).toBeNull();
  });

  it("omits Move under MoveDisabledContext (Blueprint Resources)", async () => {
    const user = userEvent.setup();
    render(
      <MoveDisabledContext.Provider value>
        <DatabaseRowActions database={DB} />
      </MoveDisabledContext.Provider>,
    );

    await user.click(
      screen.getByRole("button", { name: "Actions for shop-db" }),
    );
    const items = await screen.findAllByRole("menuitem");
    expect(items.map((el) => el.textContent?.trim())).toEqual([
      "Metrics",
      "Settings",
      "Generate Blueprint",
      "Suspend",
    ]);
  });

  it("gates Suspend on its decision and suppresses viewer selection", async () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({
        role: "VIEWER",
        canCreate: false,
        canOperate: false,
      }),
    );
    projection.state = lifecycleState(DB.id, "viewer");
    const run = vi.fn().mockResolvedValue({ status: "success" });
    const user = userEvent.setup();
    render(
      <DatabaseRowActions database={DB} lifecycle={{ pending: null, run }} />,
    );

    await user.click(screen.getByRole("button", { name: /^Actions for / }));
    const suspend = await screen.findByRole("menuitem", { name: "Suspend" });
    expect(suspend).toHaveAttribute("aria-disabled", "true");
    await user.click(suspend);
    expect(run).not.toHaveBeenCalled();
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  // w4/m578: a Developer in a protected environment reads Render's reason on
  // Suspend and Resume and sends nothing.
  it.each([
    ["Suspend", DB],
    ["Resume", { ...DB, suspended: "suspended" }],
  ])(
    "disables %s with Render's admin-only reason in a protected environment",
    async (name, database) => {
      projection.state = lifecycleState(DB.id, "adminOnly");
      const run = vi.fn().mockResolvedValue({ status: "success" });
      const user = userEvent.setup();
      render(
        <DatabaseRowActions
          database={database}
          lifecycle={{ pending: null, run }}
        />,
      );

      await user.click(screen.getByRole("button", { name: /^Actions for / }));
      const item = await screen.findByRole("menuitem", { name });
      expect(item).toHaveAttribute("aria-disabled", "true");
      await user.hover(item);
      expect(await screen.findByRole("tooltip")).toHaveTextContent(
        "This action is limited to admins.",
      );
      await user.click(item);
      expect(screen.queryByRole("dialog")).toBeNull();
      expect(run).not.toHaveBeenCalled();
      expect(apolloQuery).not.toHaveBeenCalled();
    },
  );

  // w6/491: the row's Suspend asks for the same command as Info's.
  it("suspends after Render's command once a fresh check still allows it and retries protected confirmation", async () => {
    const run = vi
      .fn()
      .mockResolvedValueOnce({
        status: "confirmation_required",
        confirmation: "sudo suspend database shop-db",
      })
      .mockResolvedValueOnce({ status: "success" });
    const user = userEvent.setup();
    render(
      <DatabaseRowActions database={DB} lifecycle={{ pending: null, run }} />,
    );

    await user.click(screen.getByRole("button", { name: /^Actions for / }));
    await user.click(await screen.findByRole("menuitem", { name: "Suspend" }));
    const dialog = await screen.findByRole("alertdialog", {
      name: "Suspend Database",
    });
    const confirm = within(dialog).getByRole("button", {
      name: "Suspend Database",
    });
    expect(confirm).toBeDisabled();
    await user.click(confirm);
    expect(apolloQuery).not.toHaveBeenCalled();
    await user.type(
      within(dialog).getByRole("textbox"),
      "sudo suspend database shop-db",
    );
    await user.click(confirm);
    await waitFor(() => expect(run).toHaveBeenCalledWith("suspend", DB));
    expect(run).toHaveBeenCalledOnce();

    const protectedDialog = await screen.findByRole("dialog");
    await user.type(
      within(protectedDialog).getByRole("textbox"),
      "sudo suspend database shop-db",
    );
    await user.click(
      within(protectedDialog).getByRole("button", { name: "Suspend" }),
    );
    await waitFor(() =>
      expect(run).toHaveBeenLastCalledWith(
        "suspend",
        DB,
        "sudo suspend database shop-db",
      ),
    );
  });

  it("resumes a suspended database directly once allowed", async () => {
    const suspendedDb = { ...DB, suspended: "suspended" };
    const run = vi.fn().mockResolvedValue({ status: "success" });
    const user = userEvent.setup();
    render(
      <DatabaseRowActions
        database={suspendedDb}
        lifecycle={{ pending: null, run }}
      />,
    );

    await user.click(screen.getByRole("button", { name: /^Actions for / }));
    await user.click(await screen.findByRole("menuitem", { name: "Resume" }));
    await waitFor(() =>
      expect(run).toHaveBeenCalledWith("resume", suspendedDb),
    );
  });
});

describe("DatabaseRowActions Generate Blueprint (w3/m681)", () => {
  it("opens the Create Blueprint page with this database", async () => {
    const user = userEvent.setup();
    render(<DatabaseRowActions database={DB} />);
    await user.click(
      screen.getByRole("button", { name: "Actions for shop-db" }),
    );
    await user.click(
      await screen.findByRole("menuitem", { name: "Generate Blueprint" }),
    );
    expect(navigate).toHaveBeenCalledWith({
      to: "/blueprint/generate",
      state: {
        blueprintExport: {
          account: "usr-test",
          resources: [{ kind: "database", id: "shop-db", name: "shop-db" }],
          source: "table row menu",
        },
      },
    });
  });

  it("is disabled with the role's reason for a Viewer", async () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "VIEWER", canCreate: false, canOperate: false }),
    );
    const user = userEvent.setup();
    render(<DatabaseRowActions database={DB} />);
    await user.click(
      screen.getByRole("button", { name: "Actions for shop-db" }),
    );
    const item = await screen.findByRole("menuitem", {
      name: "Generate Blueprint",
    });
    expect(item).toHaveAttribute("aria-disabled", "true");
    await user.click(item);
    expect(navigate).not.toHaveBeenCalled();
  });
});
