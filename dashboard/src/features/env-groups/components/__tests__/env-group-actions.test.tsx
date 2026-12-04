import { afterEach, describe, expect, it, vi } from "vitest";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { EnvGroupActions } from "@/features/env-groups/components/env-group-actions";
import type { EnvGroupView } from "@/features/env-groups/types";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { mockCapabilities } from "@/test/mocks/capabilities";
import { useAdminOnlyActions } from "@/features/capabilities/hooks/use-admin-only-actions";
import {
  ADMIN_ONLY_REASON,
  ROLE_REASON,
  adminOnlyAs,
} from "@/test/mocks/admin-only";

vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => ({
    workspaces: [{ id: "tea-1", name: "tea-1" }],
    currentWorkspaceId: "tea-1",
    setCurrentWorkspaceId: vi.fn(),
  }),
}));
vi.mock("@/features/env-groups/hooks/use-env-group-scope-index", () => ({
  useWorkspaceEnvironmentIndex: () => ({
    projects: [],
    environments: [],
    loading: false,
  }),
}));

const WORKSPACE_GROUP: EnvGroupView = {
  id: "eg-1",
  name: "shared",
  ownerId: "tea-1",
  environmentId: null,
  createdAt: null,
  updatedAt: null,
  revision: "1",
  availability: null,
  serviceLinks: [],
  envVarKeys: [],
  secretFileNames: [],
};

function renderActions(
  group: EnvGroupView,
  moveGroup: (
    id: string,
    environmentId: string | null,
  ) => Promise<boolean> = vi.fn(),
) {
  return render(
    <EnvGroupActions
      group={group}
      environments={[
        { id: "env-1", name: "prod" } as never,
        { id: "env-2", name: "staging" } as never,
      ]}
      projects={[]}
      renameGroup={vi.fn()}
      moveGroup={moveGroup}
      cloneGroup={vi.fn()}
      deleteGroup={vi.fn()}
      busy={false}
      onDeleted={vi.fn()}
      onCloned={vi.fn()}
    />,
  );
}

// w21/036: the rename field applies the server's label rule before submit.
describe("EnvGroupActions — Rename dialog (w21/036)", () => {
  it("refuses a 101-character name inline and disables Save", async () => {
    const user = userEvent.setup();
    renderActions(WORKSPACE_GROUP);

    await user.click(screen.getByRole("button", { name: /manage/i }));
    await user.click(screen.getByRole("menuitem", { name: /rename/i }));
    const dialog = await screen.findByRole("dialog");
    const input = within(dialog).getByLabelText("Group name");
    await user.clear(input);
    await user.click(input);
    await user.paste("a".repeat(101));

    expect(
      within(dialog).getByRole("button", { name: "Save name" }),
    ).toBeDisabled();
    expect(within(dialog).getByRole("alert")).toHaveTextContent(
      "up to 100 characters",
    );
  });
});

describe("EnvGroupActions — Move dialog (w6/m48)", () => {
  it("pre-selects Workspace (no Environment) for a workspace-scoped group", async () => {
    const user = userEvent.setup();
    renderActions(WORKSPACE_GROUP);

    await user.click(screen.getByRole("button", { name: /manage/i }));
    await user.click(screen.getByRole("menuitem", { name: /move/i }));

    expect(
      await screen.findByRole("combobox", { name: /environment/i }),
    ).toHaveTextContent("Workspace (no Environment)");
  });

  it("still pre-selects the real Environment for an environment-scoped group", async () => {
    const user = userEvent.setup();
    renderActions({ ...WORKSPACE_GROUP, environmentId: "env-1" });

    await user.click(screen.getByRole("button", { name: /manage/i }));
    await user.click(screen.getByRole("menuitem", { name: /move/i }));

    expect(
      await screen.findByRole("combobox", { name: /environment/i }),
    ).toHaveTextContent("prod");
  });
});

// w1/177: Render moves an env group between environments only from its own
// page (Manage, then Move group), so this is where bex moves one too: to
// another environment, or out of every environment to the workspace.
describe("EnvGroupActions — Move group is where an env group moves (w1/177)", () => {
  it.each([
    ["another environment", "staging", "env-2"],
    ["the workspace", "Workspace (no Environment)", null],
  ])("moves an environment's group to %s", async (_, option, target) => {
    const user = userEvent.setup();
    const moveGroup = vi.fn(async () => true);
    renderActions({ ...WORKSPACE_GROUP, environmentId: "env-1" }, moveGroup);

    await user.click(screen.getByRole("button", { name: /manage/i }));
    await user.click(screen.getByRole("menuitem", { name: "Move group" }));
    const dialog = await screen.findByRole("dialog");
    const submit = within(dialog).getByRole("button", { name: "Move group" });
    // Its own environment is no move.
    expect(submit).toBeDisabled();
    await user.click(
      within(dialog).getByRole("combobox", { name: /environment/i }),
    );
    await user.click(await screen.findByRole("option", { name: option }));
    await user.click(submit);

    expect(moveGroup).toHaveBeenCalledExactlyOnceWith("eg-1", target);
    expect(screen.queryByRole("dialog")).toBeNull();
  });
});

// w4/270: without a bounded column the dialog's implicit grid track grew to
// the long scope label's width, pushing title, fields and actions off screen.
describe("EnvGroupActions — bounded Move/Clone dialogs (w4/270)", () => {
  it.each([/move/i, /clone/i])(
    "%s keeps its content inside the dialog's column",
    async (item) => {
      const user = userEvent.setup();
      renderActions(WORKSPACE_GROUP);

      await user.click(screen.getByRole("button", { name: /manage/i }));
      await user.click(screen.getByRole("menuitem", { name: item }));

      expect(await screen.findByRole("dialog")).toHaveClass(
        "grid-cols-[minmax(0,1fr)]",
      );
    },
  );
});

// w3/m281: moving a group into or out of a protected environment is an
// Admin's move, as on Render.
describe("EnvGroupActions — protected placement (w3/m281)", () => {
  const environments = [
    { id: "env-prod", name: "production", protectedStatus: "protected" },
    { id: "env-dev", name: "dev", protectedStatus: "unprotected" },
  ] as never;
  const REASON =
    "Only an admin can create resources in a protected environment or move them into or out of it.";

  function renderWith(group: EnvGroupView, moveGroup = vi.fn()) {
    render(
      <EnvGroupActions
        group={group}
        environments={environments}
        projects={[]}
        renameGroup={vi.fn()}
        moveGroup={moveGroup}
        cloneGroup={vi.fn()}
        deleteGroup={vi.fn()}
        busy={false}
        onDeleted={vi.fn()}
        onCloned={vi.fn()}
      />,
    );
    return moveGroup;
  }

  afterEach(() => {
    vi.mocked(useCapabilities).mockReturnValue(mockCapabilities());
  });

  it("keeps a non-admin's Move out of a protected environment focusable with the reason", async () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "DEVELOPER", canManage: false }),
    );
    const user = userEvent.setup();
    renderWith({ ...WORKSPACE_GROUP, environmentId: "env-prod" });
    await user.click(screen.getByRole("button", { name: /manage/i }));
    const move = screen.getByRole("menuitem", { name: /move/i });
    expect(move).toHaveAttribute("aria-disabled", "true");
    await user.click(move);
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("disables a protected destination for a non-admin and says why", async () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "DEVELOPER", canManage: false }),
    );
    const user = userEvent.setup();
    renderWith(WORKSPACE_GROUP);
    await user.click(screen.getByRole("button", { name: /manage/i }));
    await user.click(screen.getByRole("menuitem", { name: /move/i }));
    const picker = await screen.findByRole("combobox", {
      name: /environment/i,
    });
    expect(picker).toHaveAccessibleDescription(REASON);
  });

  it("lets an admin move out of a protected environment", async () => {
    const user = userEvent.setup();
    renderWith({ ...WORKSPACE_GROUP, environmentId: "env-prod" });
    await user.click(screen.getByRole("button", { name: /manage/i }));
    const move = screen.getByRole("menuitem", { name: /move/i });
    expect(move).not.toHaveAttribute("aria-disabled");
    await user.click(move);
    expect(await screen.findByRole("dialog")).toBeInTheDocument();
  });
});

// w4/m594: Render keeps deleting a protected environment's group to Admins, and
// its values, which a clone copies.
describe("EnvGroupActions — a protected group's Delete and Clone", () => {
  afterEach(() => adminOnlyAs("admin"));

  it("keeps a Developer's Delete and Clone focusable with Render's reason, opening nothing", async () => {
    adminOnlyAs("developer");
    const user = userEvent.setup();
    renderActions({ ...WORKSPACE_GROUP, environmentId: "env-prod" });
    expect(useAdminOnlyActions).toHaveBeenCalledWith("envGroup", "eg-1");
    await user.click(screen.getByRole("button", { name: /manage/i }));
    for (const name of [/delete/i, /clone/i]) {
      const item = screen.getByRole("menuitem", { name });
      expect(item).toHaveAttribute("aria-disabled", "true");
      await user.hover(item);
      expect(await screen.findByRole("tooltip")).toHaveTextContent(
        ADMIN_ONLY_REASON,
      );
      await user.click(item);
      expect(screen.queryByRole("dialog")).toBeNull();
      expect(screen.queryByRole("alertdialog")).toBeNull();
    }
  });

  it("gives a Viewer the role reason", async () => {
    adminOnlyAs("viewer");
    const user = userEvent.setup();
    renderActions(WORKSPACE_GROUP);
    await user.click(screen.getByRole("button", { name: /manage/i }));
    const remove = screen.getByRole("menuitem", { name: /delete/i });
    expect(remove).toHaveAttribute("aria-disabled", "true");
    await user.hover(remove);
    expect(await screen.findByRole("tooltip")).toHaveTextContent(ROLE_REASON);
  });

  it("lets an Admin open Delete", async () => {
    const user = userEvent.setup();
    renderActions({ ...WORKSPACE_GROUP, environmentId: "env-prod" });
    await user.click(screen.getByRole("button", { name: /manage/i }));
    const remove = screen.getByRole("menuitem", { name: /delete/i });
    expect(remove).not.toHaveAttribute("aria-disabled");
    await user.click(remove);
    expect(await screen.findByRole("alertdialog")).toBeInTheDocument();
  });
});

// Render's delete dialog warns about linked services only when there are
// some: they lose the group, and those with auto-deploy on deploy (w4/m740).
describe("EnvGroupActions — the delete warning", () => {
  it.each([
    { links: ["srv-web"], warns: true },
    { links: [], warns: false },
  ])("with links $links, warns: $warns", async ({ links, warns }) => {
    const user = userEvent.setup();
    renderActions({ ...WORKSPACE_GROUP, serviceLinks: links });
    await user.click(screen.getByRole("button", { name: /manage/i }));
    await user.click(screen.getByRole("menuitem", { name: /delete/i }));
    const dialog = await screen.findByRole("alertdialog");
    expect(dialog).toHaveTextContent("This action cannot be undone.");
    expect(dialog).toHaveTextContent(
      "Are you sure you want to delete this environment group?",
    );
    const warning =
      "Deleting this group will result in all linked services losing access to this group. This will also trigger a deploy for linked services, if auto-deploy is enabled for those services.";
    if (warns) expect(dialog).toHaveTextContent(warning);
    else expect(dialog).not.toHaveTextContent(/linked services/);
  });
});
