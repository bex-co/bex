import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { DatabaseDangerActions } from "@/features/databases/components/database-danger-actions";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { useAdminOnlyActions } from "@/features/capabilities/hooks/use-admin-only-actions";
import { mockCapabilities } from "@/test/mocks/capabilities";
import {
  ADMIN_ONLY_REASON,
  ROLE_REASON,
  adminOnlyAs,
} from "@/test/mocks/admin-only";
import { lifecycleRows, lifecycleState } from "@/test/mocks/resource-actions";
import type { UseDatabaseLifecycleResult } from "@/features/databases/hooks/use-database-lifecycle";
import type { DatabaseView } from "@/features/databases/types";

const remove = vi.fn();
vi.mock("@/features/databases/hooks/use-delete-database", () => ({
  useDeleteDatabase: () => ({ remove, deleting: null }),
}));

// Suspend and Resume read the database's own projection, and a fresh read of
// it right before dispatch (w4/m578).
const projection = vi.hoisted(() => ({ state: null as unknown }));
vi.mock("@/features/capabilities/hooks/use-resource-actions", () => ({
  useDatastoreActions: () => projection.state,
}));
const apolloQuery = vi.hoisted(() => vi.fn());
vi.mock("@apollo/client/react", () => ({
  useApolloClient: () => ({ query: apolloQuery }),
}));
vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => ({ currentWorkspaceId: "tea-test" }),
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

const SUSPEND_PHRASE = "sudo suspend database shop-db";

/** Opens Suspend Database, types its command and presses its button. */
async function confirmSuspend(user: ReturnType<typeof userEvent.setup>) {
  await user.click(screen.getByRole("button", { name: "Suspend Database" }));
  const dialog = await screen.findByRole("alertdialog");
  await user.type(within(dialog).getByRole("textbox"), SUSPEND_PHRASE);
  await user.click(
    within(dialog).getByRole("button", { name: "Suspend Database" }),
  );
}

function lifecycleStub(
  run = vi.fn().mockResolvedValue({ status: "success" }),
): UseDatabaseLifecycleResult {
  return { pending: null, run };
}

beforeEach(() => {
  vi.mocked(useCapabilities).mockReturnValue(mockCapabilities());
  adminOnlyAs("admin");
  remove.mockReset();
  remove.mockResolvedValue({ status: "success" });
  projection.state = lifecycleState(DB.id, "allowed");
  apolloQuery.mockReset();
  apolloQuery.mockResolvedValue({
    data: { databaseActions: lifecycleRows("allowed") },
  });
});

describe("DatabaseDangerActions — detail-page bottom action row", () => {
  it("keeps can_operate lifecycle actions but disables can_create delete for a contributor", async () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "CONTRIBUTOR", canCreate: false }),
    );
    // Delete opens with can_create, so its decision is the role's refusal.
    adminOnlyAs("viewer");
    const lifecycle = lifecycleStub();
    const user = userEvent.setup();
    render(
      <DatabaseDangerActions
        database={DB}
        onDeleted={vi.fn()}
        lifecycle={lifecycle}
      />,
    );

    const removeButton = screen.getByRole("button", {
      name: "Delete Database",
    });
    expect(removeButton).toBeDisabled();
    expect(
      screen.getByRole("button", { name: "Suspend Database" }),
    ).toBeEnabled();
    expect(
      screen.getByRole("button", { name: "Restart Database" }),
    ).toBeEnabled();

    await user.hover(removeButton.parentElement!);
    expect(await screen.findByRole("tooltip")).toHaveTextContent(ROLE_REASON);
    await user.click(removeButton);
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(remove).not.toHaveBeenCalled();
  });

  // w4/724: Render lets only an Admin delete a protected environment's
  // database. A Developer used to be offered Delete, type the phrase and read
  // "Forbidden"; now the button says why before the dialog opens.
  it("disables Delete for a Developer in a protected environment with Render's reason", async () => {
    adminOnlyAs("developer");
    const user = userEvent.setup();
    render(
      <DatabaseDangerActions
        database={DB}
        onDeleted={vi.fn()}
        lifecycle={lifecycleStub()}
      />,
    );
    expect(useAdminOnlyActions).toHaveBeenCalledWith("database", DB.id);

    const removeButton = screen.getByRole("button", {
      name: "Delete Database",
    });
    expect(removeButton).toBeDisabled();
    await user.hover(removeButton.parentElement!);
    expect(await screen.findByRole("tooltip")).toHaveTextContent(
      ADMIN_ONLY_REASON,
    );
    await user.click(removeButton);
    expect(screen.queryByRole("alertdialog")).toBeNull();
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(remove).not.toHaveBeenCalled();
    // Restart stays theirs: Render leaves it open in a protected environment.
    expect(
      screen.getByRole("button", { name: "Restart Database" }),
    ).toBeEnabled();
  });

  it("disables lifecycle actions with the role's reason for a viewer", async () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({
        role: "VIEWER",
        canCreate: false,
        canOperate: false,
      }),
    );
    projection.state = lifecycleState(DB.id, "viewer");
    const lifecycle = lifecycleStub();
    const user = userEvent.setup();
    render(
      <DatabaseDangerActions
        database={DB}
        onDeleted={vi.fn()}
        lifecycle={lifecycle}
      />,
    );

    const suspend = screen.getByRole("button", { name: "Suspend Database" });
    expect(suspend).toBeDisabled();
    await user.hover(suspend.parentElement!);
    expect(await screen.findByRole("tooltip")).toHaveTextContent(
      "Your role can’t perform this action.",
    );
    await user.click(suspend);
    expect(
      screen.getByRole("button", { name: "Restart Database" }),
    ).toBeDisabled();
    expect(lifecycle.run).not.toHaveBeenCalled();
  });

  // w4/m578: in a protected environment only an Admin may suspend or resume,
  // so a Developer reads Render's reason before the click and sends nothing.
  // Restart, which Render leaves open there, stays on can_operate.
  it.each([
    ["Suspend Database", DB],
    ["Resume Database", { ...DB, suspended: "suspended" }],
  ])(
    "disables %s with Render's admin-only reason in a protected environment",
    async (name, database) => {
      projection.state = lifecycleState(DB.id, "adminOnly");
      const lifecycle = lifecycleStub();
      const user = userEvent.setup();
      render(
        <DatabaseDangerActions
          database={database}
          onDeleted={vi.fn()}
          lifecycle={lifecycle}
        />,
      );

      const control = screen.getByRole("button", { name });
      expect(control).toBeDisabled();
      await user.hover(control.parentElement!);
      expect(await screen.findByRole("tooltip")).toHaveTextContent(
        "This action is limited to admins.",
      );
      await user.click(control);
      expect(screen.queryByRole("dialog")).toBeNull();
      expect(lifecycle.run).not.toHaveBeenCalled();
      expect(apolloQuery).not.toHaveBeenCalled();
      if (database === DB) {
        expect(
          screen.getByRole("button", { name: "Restart Database" }),
        ).toBeEnabled();
      }
    },
  );

  it("disables Suspend while its decision is still being checked", async () => {
    projection.state = { status: "checking", refresh: async () => undefined };
    const user = userEvent.setup();
    render(
      <DatabaseDangerActions
        database={DB}
        onDeleted={vi.fn()}
        lifecycle={lifecycleStub()}
      />,
    );

    const suspend = screen.getByRole("button", { name: "Suspend Database" });
    expect(suspend).toBeDisabled();
    await user.hover(suspend.parentElement!);
    expect(await screen.findByRole("tooltip")).toHaveTextContent(
      "Checking whether you can perform this action…",
    );
  });

  it("sends nothing when the fresh check before dispatch refuses", async () => {
    apolloQuery.mockResolvedValue({
      data: { databaseActions: lifecycleRows("adminOnly") },
    });
    const lifecycle = lifecycleStub();
    const user = userEvent.setup();
    render(
      <DatabaseDangerActions
        database={DB}
        onDeleted={vi.fn()}
        lifecycle={lifecycle}
      />,
    );

    await confirmSuspend(user);
    await waitFor(() => expect(apolloQuery).toHaveBeenCalledTimes(1));
    expect(apolloQuery.mock.calls[0][0]).toMatchObject({
      variables: { id: DB.id, ownerId: "tea-test" },
      fetchPolicy: "network-only",
    });
    expect(lifecycle.run).not.toHaveBeenCalled();
  });

  it("renders Delete / Restart / Suspend Database buttons", () => {
    render(
      <DatabaseDangerActions
        database={DB}
        onDeleted={vi.fn()}
        lifecycle={lifecycleStub()}
      />,
    );
    expect(
      screen.getByRole("button", { name: "Delete Database" }),
    ).toBeEnabled();
    expect(
      screen.getByRole("button", { name: "Restart Database" }),
    ).toBeEnabled();
    expect(
      screen.getByRole("button", { name: "Suspend Database" }),
    ).toBeEnabled();
  });

  // w6/522: the command, the title and the words are Render's.
  it("deletes once, and only after Render's command is typed", async () => {
    const onDeleted = vi.fn();
    const user = userEvent.setup();
    render(
      <DatabaseDangerActions
        database={DB}
        onDeleted={onDeleted}
        lifecycle={lifecycleStub()}
      />,
    );

    await user.click(screen.getByRole("button", { name: "Delete Database" }));
    const dialog = await screen.findByRole("alertdialog", {
      name: "Delete Database",
    });
    expect(dialog).toHaveTextContent(
      "This action cannot be undone. Are you sure you want to delete this database?We do not retain backups or snapshots for deleted databases.",
    );
    const confirm = within(dialog).getByRole("button", {
      name: "Delete Database",
    });
    expect(confirm).toBeDisabled();

    const input = within(dialog).getByLabelText("Sudo Command");
    // Neither the bare name nor the command bex asked for before.
    for (const typed of ["shop-db", "sudo delete postgres shop-db"]) {
      await user.clear(input);
      await user.type(input, `${typed}{Enter}`);
      expect(confirm).toBeDisabled();
    }
    expect(remove).not.toHaveBeenCalled();
    await user.clear(input);
    await user.type(input, "sudo delete database shop-db");
    expect(confirm).toBeEnabled();

    await user.click(confirm);
    expect(remove).toHaveBeenCalledExactlyOnceWith("shop-db", "shop-db");
    expect(onDeleted).toHaveBeenCalledWith("shop-db");
  });

  // w6/491: Render's Suspend Database asks for its command.
  it("suspends once, and only after Render's command is typed", async () => {
    const lifecycle = lifecycleStub();
    const user = userEvent.setup();
    render(
      <DatabaseDangerActions
        database={DB}
        onDeleted={vi.fn()}
        lifecycle={lifecycle}
      />,
    );

    await user.click(screen.getByRole("button", { name: "Suspend Database" }));
    const dialog = await screen.findByRole("alertdialog", {
      name: "Suspend Database",
    });
    expect(dialog).toHaveTextContent(
      "Are you sure you want to suspend this database?Please confirm you would like to suspend shop-db. Compute stops and the database becomes unreachable, but its data is preserved.",
    );
    expect(dialog).not.toHaveTextContent("read replica");
    expect(dialog).toHaveTextContent(
      `Type ${SUSPEND_PHRASE} below to confirm.`,
    );

    const field = within(dialog).getByLabelText("Sudo Command");
    const confirm = within(dialog).getByRole("button", {
      name: "Suspend Database",
    });
    await user.type(field, "sudo suspend database{Enter}");
    expect(confirm).toBeDisabled();
    await user.click(confirm);
    expect(apolloQuery).not.toHaveBeenCalled();
    expect(lifecycle.run).not.toHaveBeenCalled();

    await user.type(field, " shop-db{Enter}");
    await waitFor(() =>
      expect(lifecycle.run).toHaveBeenCalledWith("suspend", DB),
    );
    expect(lifecycle.run).toHaveBeenCalledOnce();
    expect(screen.queryByRole("alertdialog")).toBeNull();

    // It opens empty again.
    await user.click(screen.getByRole("button", { name: "Suspend Database" }));
    expect(await screen.findByLabelText("Sudo Command")).toHaveValue("");
  });

  it.each([
    [1, "This action will also suspend the associated read replica."],
    [2, "This action will also suspend the associated read replicas."],
  ])("says that %i read replicas suspend too", async (count, sentence) => {
    const user = userEvent.setup();
    render(
      <DatabaseDangerActions
        database={{
          ...DB,
          readReplicas: Array.from({ length: count }, (_, i) => ({
            name: `replica-${i}`,
            connectionInfo: null,
          })),
        }}
        onDeleted={vi.fn()}
        lifecycle={lifecycleStub()}
      />,
    );
    await user.click(screen.getByRole("button", { name: "Suspend Database" }));
    expect(await screen.findByText(sentence)).toBeInTheDocument();
  });

  // Render's Restart Database asks nothing, so bex's asks for no command.
  it("restarts on one confirming click", async () => {
    const lifecycle = lifecycleStub();
    const user = userEvent.setup();
    render(
      <DatabaseDangerActions
        database={DB}
        onDeleted={vi.fn()}
        lifecycle={lifecycle}
      />,
    );

    await user.click(screen.getByRole("button", { name: "Restart Database" }));
    const dialog = await screen.findByRole("dialog", {
      name: "Restart shop-db?",
    });
    expect(within(dialog).queryByRole("textbox")).toBeNull();
    expect(lifecycle.run).not.toHaveBeenCalled();
    await user.click(within(dialog).getByRole("button", { name: "Restart" }));
    expect(lifecycle.run).toHaveBeenCalledExactlyOnceWith("restart", DB);
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("swaps Suspend for Resume (immediate, no confirm) while suspended", async () => {
    const lifecycle = lifecycleStub();
    const suspended = { ...DB, suspended: "suspended" };
    const user = userEvent.setup();
    render(
      <DatabaseDangerActions
        database={suspended}
        onDeleted={vi.fn()}
        lifecycle={lifecycle}
      />,
    );

    expect(
      screen.queryByRole("button", { name: "Suspend Database" }),
    ).toBeNull();
    expect(
      screen.getByRole("button", { name: "Restart Database" }),
    ).toBeDisabled();

    await user.click(screen.getByRole("button", { name: "Resume Database" }));
    await waitFor(() =>
      expect(lifecycle.run).toHaveBeenCalledWith("resume", suspended),
    );
  });

  it("prompts with the server-issued phrase when a protected suspend is blocked", async () => {
    const run = vi
      .fn()
      .mockResolvedValueOnce({
        status: "confirmation_required",
        confirmation: SUSPEND_PHRASE,
      })
      .mockResolvedValueOnce({ status: "success" });
    const user = userEvent.setup();
    render(
      <DatabaseDangerActions
        database={DB}
        onDeleted={vi.fn()}
        lifecycle={lifecycleStub(run)}
      />,
    );

    await confirmSuspend(user);

    const protectedDialog = await screen.findByRole("dialog");
    expect(
      within(protectedDialog).getByText(SUSPEND_PHRASE),
    ).toBeInTheDocument();
    await user.type(
      within(protectedDialog).getByRole("textbox"),
      SUSPEND_PHRASE,
    );
    await user.click(
      within(protectedDialog).getByRole("button", { name: "Suspend" }),
    );
    await waitFor(() =>
      expect(run).toHaveBeenLastCalledWith("suspend", DB, SUSPEND_PHRASE),
    );
  });

  it("disables Delete for a contributor without can_create", () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "CONTRIBUTOR", canCreate: false }),
    );
    adminOnlyAs("viewer");
    render(
      <DatabaseDangerActions
        database={DB}
        onDeleted={vi.fn()}
        lifecycle={lifecycleStub()}
      />,
    );
    expect(
      screen.getByRole("button", { name: "Delete Database" }),
    ).toBeDisabled();
    // Restart/suspend are can_operate — a contributor keeps them.
    expect(
      screen.getByRole("button", { name: "Restart Database" }),
    ).toBeEnabled();
    expect(
      screen.getByRole("button", { name: "Suspend Database" }),
    ).toBeEnabled();
  });

  it("keeps Delete enabled for an admin", () => {
    render(
      <DatabaseDangerActions
        database={DB}
        onDeleted={vi.fn()}
        lifecycle={lifecycleStub()}
      />,
    );
    expect(
      screen.getByRole("button", { name: "Delete Database" }),
    ).toBeEnabled();
  });

  // w1/305: Render draws neither Suspend nor Resume while the platform holds
  // the database; its Restart stays, disabled as in any suspension.
  it("draws neither Suspend nor Resume while billing holds the database", () => {
    render(
      <DatabaseDangerActions
        database={{ ...DB, suspended: "suspended", billingSuspended: true }}
        onDeleted={vi.fn()}
        lifecycle={lifecycleStub()}
      />,
    );
    expect(
      screen.getAllByRole("button").map((button) => button.textContent),
    ).toEqual(["Delete Database", "Restart Database"]);
    expect(
      screen.getByRole("button", { name: "Delete Database" }),
    ).toBeEnabled();
    expect(
      screen.getByRole("button", { name: "Restart Database" }),
    ).toBeDisabled();
  });
});
