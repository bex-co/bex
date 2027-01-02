import { afterEach, describe, expect, it, vi } from "vitest";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import {
  EnvGroupActions,
  EnvGroupFooterActions,
  type EnvGroupEnvironmentTarget,
} from "@/features/env-groups/components/env-group-actions";
import type { EnvGroupView } from "@/features/env-groups/types";
import type { EnvGroupTransferContext } from "@/features/env-groups/hooks/use-env-group-mutations";
import type { ProjectView } from "@/features/projects/hooks/use-projects";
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

const DEFAULT_PROJECTS: ProjectView[] = [
  { id: "prj-1", name: "storefront" } as ProjectView,
];

function renderActions(
  group: EnvGroupView,
  moveGroup: (
    id: string,
    environmentId: string | null,
    context?: EnvGroupTransferContext,
  ) => Promise<boolean> = vi.fn(),
  options: {
    projects?: ProjectView[];
    projectsLoading?: boolean;
    projectsError?: boolean;
    renameGroup?: (id: string, name: string) => Promise<boolean>;
    cloneGroup?: (
      id: string,
      name: string,
      ownerId: string,
      environmentId: string | null,
      context?: unknown,
    ) => Promise<string | null>;
    deleteGroup?: (id: string, name?: string) => Promise<boolean>;
    onDeleted?: () => void;
    onMoved?: (target: EnvGroupEnvironmentTarget | null) => void;
    onCloned?: (id: string, target?: EnvGroupEnvironmentTarget | null) => void;
    onCloneToCreatePage?: () => Promise<void> | void;
  } = {},
) {
  return render(
    <EnvGroupActions
      group={group}
      environments={[
        { id: "env-1", name: "prod", projectId: "prj-1" } as never,
        { id: "env-2", name: "staging", projectId: "prj-1" } as never,
      ]}
      projects={options.projects ?? DEFAULT_PROJECTS}
      projectsLoading={options.projectsLoading}
      projectsError={options.projectsError}
      renameGroup={options.renameGroup ?? vi.fn()}
      moveGroup={moveGroup}
      cloneGroup={options.cloneGroup ?? vi.fn()}
      deleteGroup={options.deleteGroup ?? vi.fn()}
      busy={false}
      takenName={null}
      onDeleted={options.onDeleted ?? vi.fn()}
      onMoved={options.onMoved}
      onCloned={options.onCloned ?? vi.fn()}
      onCloneToCreatePage={options.onCloneToCreatePage}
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
    // An empty name is marked too, and only the field says why.
    expect(input).toBeInvalid();
    expect(input).toHaveAccessibleDescription("Enter a name.");
    await user.click(input);
    await user.paste("a".repeat(101));
    expect(input).toHaveAccessibleDescription(/up to 100 characters/);

    expect(
      within(dialog).getByRole("button", { name: "Save name" }),
    ).toBeDisabled();
    expect(within(dialog).getByRole("alert")).toHaveTextContent(
      "up to 100 characters",
    );
  });
});

// w3-routine/344: Enter in a dialog's name is a press of its button.
describe("EnvGroupActions — Enter in a name", () => {
  async function openName(item: string, options: object) {
    const user = userEvent.setup();
    renderActions(WORKSPACE_GROUP, vi.fn(), options);
    await user.click(screen.getByRole("button", { name: /manage/i }));
    await user.click(screen.getByRole("menuitem", { name: item }));
    const dialog = await screen.findByRole("dialog");
    return { user, name: within(dialog).getByLabelText("Group name") };
  }

  it("renames once, and nothing for a blank name", async () => {
    const renameGroup = vi.fn(async () => true);
    const { user, name } = await openName("Rename", { renameGroup });
    await user.clear(name);
    await user.type(name, "{Enter}");
    expect(renameGroup).not.toHaveBeenCalled();
    await user.type(name, "common{Enter}");
    expect(renameGroup).toHaveBeenCalledExactlyOnceWith("eg-1", "common");
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });

  it("clones once", async () => {
    const cloneGroup = vi.fn(async () => "eg-clone");
    const { user, name } = await openName("Clone group", { cloneGroup });
    await user.type(name, "-2{Enter}");
    expect(cloneGroup).toHaveBeenCalledExactlyOnceWith(
      "eg-1",
      "shared-copy-2",
      "tea-1",
      null,
      expect.anything(),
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
    [
      "another environment",
      "storefront / staging",
      "env-2",
      {
        groupName: "shared",
        destination: {
          kind: "environment",
          environmentName: "staging",
          projectName: "storefront",
        },
      },
      { projectId: "prj-1", environmentId: "env-2" },
    ],
    [
      "the workspace",
      "Workspace (no Environment)",
      null,
      {
        groupName: "shared",
        destination: { kind: "workspace", workspaceName: "tea-1" },
      },
      null,
    ],
  ])(
    "moves an environment's group to %s",
    async (_, option, target, expectedContext, expectedTarget) => {
      const user = userEvent.setup();
      const moveGroup = vi.fn(async () => true);
      const onMoved = vi.fn();
      renderActions({ ...WORKSPACE_GROUP, environmentId: "env-1" }, moveGroup, {
        onMoved,
      });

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

      expect(moveGroup).toHaveBeenCalledExactlyOnceWith(
        "eg-1",
        target,
        expectedContext,
      );
      expect(onMoved).toHaveBeenCalledExactlyOnceWith(expectedTarget);
      expect(screen.queryByRole("dialog")).toBeNull();
    },
  );
});

// w35/m1086: Render hides Manage → Move group when the workspace has no
// projects and the group is workspace-level.
describe("EnvGroupActions — Move group visibility without projects (w35/m1086)", () => {
  it("hides Move group for a workspace-level group when the workspace has no projects", async () => {
    const user = userEvent.setup();
    renderActions(WORKSPACE_GROUP, vi.fn(), { projects: [] });

    await user.click(screen.getByRole("button", { name: /manage/i }));
    expect(screen.queryByRole("menuitem", { name: "Move group" })).toBeNull();
    expect(
      screen.getByRole("menuitem", { name: "Rename" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("menuitem", { name: "Clone group" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("menuitem", { name: "Delete group" }),
    ).toBeInTheDocument();
  });

  it("shows Move group for a workspace-level group when the workspace has a project", async () => {
    const user = userEvent.setup();
    renderActions(WORKSPACE_GROUP, vi.fn(), { projects: DEFAULT_PROJECTS });

    await user.click(screen.getByRole("button", { name: /manage/i }));
    expect(
      screen.getByRole("menuitem", { name: "Move group" }),
    ).toBeInTheDocument();
  });

  it("keeps Move group for an environment-scoped group even if projects list is empty", async () => {
    const user = userEvent.setup();
    renderActions({ ...WORKSPACE_GROUP, environmentId: "env-1" }, vi.fn(), {
      projects: [],
    });

    await user.click(screen.getByRole("button", { name: /manage/i }));
    expect(
      screen.getByRole("menuitem", { name: "Move group" }),
    ).toBeInTheDocument();
  });
});

// w35/m1086, w35/007: Clone passes the resolved destination environment/project
// or workspace, reports the destination environment target for landing, and
// routes straight to New Environment Group when the workspace has no projects.
describe("EnvGroupActions — Clone destination context and no-project route (w35/m1086, w35/007)", () => {
  it("passes environment and project names and reports the environment target when cloning into an environment", async () => {
    const user = userEvent.setup();
    const cloneGroup = vi.fn(async () => "eg-clone");
    const onCloned = vi.fn();
    renderActions(WORKSPACE_GROUP, vi.fn(), { cloneGroup, onCloned });

    await user.click(screen.getByRole("button", { name: /manage/i }));
    await user.click(screen.getByRole("menuitem", { name: "Clone group" }));
    const dialog = await screen.findByRole("dialog");
    await user.click(
      within(dialog).getByRole("combobox", { name: /environment/i }),
    );
    await user.click(
      await screen.findByRole("option", { name: "storefront / staging" }),
    );
    await user.click(
      within(dialog).getByRole("button", { name: "Clone group" }),
    );

    expect(cloneGroup).toHaveBeenCalledExactlyOnceWith(
      "eg-1",
      "shared-copy",
      "tea-1",
      "env-2",
      {
        groupName: "shared",
        destination: {
          kind: "environment",
          environmentName: "staging",
          projectName: "storefront",
        },
      },
    );
    expect(onCloned).toHaveBeenCalledExactlyOnceWith("eg-clone", {
      projectId: "prj-1",
      environmentId: "env-2",
    });
  });

  it("delegates Clone to New Environment Group when the workspace has no projects", async () => {
    const user = userEvent.setup();
    const onCloneToCreatePage = vi.fn();
    renderActions(WORKSPACE_GROUP, vi.fn(), {
      projects: [],
      onCloneToCreatePage,
    });

    await user.click(screen.getByRole("button", { name: /manage/i }));
    await user.click(screen.getByRole("menuitem", { name: "Clone group" }));

    expect(onCloneToCreatePage).toHaveBeenCalledTimes(1);
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("keeps the Clone dialog when projects are still loading or failed to load", async () => {
    const user = userEvent.setup();
    const onCloneToCreatePage = vi.fn();
    const view = renderActions(WORKSPACE_GROUP, vi.fn(), {
      projects: [],
      projectsLoading: true,
      onCloneToCreatePage,
    });

    await user.click(screen.getByRole("button", { name: /manage/i }));
    await user.click(screen.getByRole("menuitem", { name: "Clone group" }));
    expect(onCloneToCreatePage).not.toHaveBeenCalled();
    expect(await screen.findByRole("dialog")).toBeInTheDocument();

    view.unmount();
    renderActions(WORKSPACE_GROUP, vi.fn(), {
      projects: [],
      projectsError: true,
      onCloneToCreatePage,
    });

    await user.click(screen.getByRole("button", { name: /manage/i }));
    await user.click(screen.getByRole("menuitem", { name: "Clone group" }));
    expect(onCloneToCreatePage).not.toHaveBeenCalled();
    expect(await screen.findByRole("dialog")).toBeInTheDocument();
  });
});

// w35/007: Render renders bottom-of-page Delete Env Group (critical) and
// Clone Env Group (secondary) buttons with the same permission gates as Manage.
describe("EnvGroupFooterActions (w35/007)", () => {
  afterEach(() => adminOnlyAs("admin"));

  it("renders Delete Env Group before Clone Env Group and triggers their handlers", async () => {
    const user = userEvent.setup();
    const onDelete = vi.fn();
    const onClone = vi.fn();
    render(
      <EnvGroupFooterActions
        groupId="eg-1"
        busy={false}
        onDelete={onDelete}
        onClone={onClone}
      />,
    );

    const buttons = screen.getAllByRole("button");
    expect(buttons.map((b) => b.textContent?.trim())).toEqual([
      "Delete Env Group",
      "Clone Env Group",
    ]);

    await user.click(buttons[0]);
    await user.click(buttons[1]);
    expect(onDelete).toHaveBeenCalledTimes(1);
    expect(onClone).toHaveBeenCalledTimes(1);
  });

  it("disables both buttons with Render's admin-only tooltip for a Developer in a protected environment", async () => {
    adminOnlyAs("developer");
    const user = userEvent.setup();
    const onDelete = vi.fn();
    const onClone = vi.fn();
    render(
      <EnvGroupFooterActions
        groupId="eg-1"
        busy={false}
        onDelete={onDelete}
        onClone={onClone}
      />,
    );

    for (const name of ["Delete Env Group", "Clone Env Group"]) {
      const button = screen.getByRole("button", { name });
      expect(button).toBeDisabled();
      await user.hover(button.parentElement!);
      expect(await screen.findByRole("tooltip")).toHaveTextContent(
        ADMIN_ONLY_REASON,
      );
      await user.unhover(button.parentElement!);
    }
    expect(onDelete).not.toHaveBeenCalled();
    expect(onClone).not.toHaveBeenCalled();
  });

  it("shows the role reason for a Viewer on both footer buttons", async () => {
    adminOnlyAs("viewer");
    const user = userEvent.setup();
    render(
      <EnvGroupFooterActions
        groupId="eg-1"
        busy={false}
        onDelete={vi.fn()}
        onClone={vi.fn()}
      />,
    );

    const remove = screen.getByRole("button", { name: "Delete Env Group" });
    expect(remove).toBeDisabled();
    await user.hover(remove.parentElement!);
    expect(await screen.findByRole("tooltip")).toHaveTextContent(ROLE_REASON);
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
    {
      id: "env-prod",
      name: "production",
      projectId: "prj-1",
      protectedStatus: "protected",
    },
    {
      id: "env-dev",
      name: "dev",
      projectId: "prj-1",
      protectedStatus: "unprotected",
    },
  ] as never;
  const REASON =
    "Only an admin can create resources in a protected environment or move them into or out of it.";

  function renderWith(group: EnvGroupView, moveGroup = vi.fn()) {
    render(
      <EnvGroupActions
        group={group}
        environments={environments}
        projects={DEFAULT_PROJECTS}
        renameGroup={vi.fn()}
        moveGroup={moveGroup}
        cloneGroup={vi.fn()}
        deleteGroup={vi.fn()}
        busy={false}
        takenName={null}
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

// Render's delete dialog uses title "Delete Environment Group", button
// "Delete Env Group", and sudo phrase "sudo delete <name>" (w35/m1086), and
// warns about linked services only when there are some (w4/m740).
describe("EnvGroupActions — the delete dialog (w4/m740, w35/m1086)", () => {
  it.each([
    { links: ["srv-web"], warns: true },
    { links: [], warns: false },
  ])("with links $links, warns: $warns", async ({ links, warns }) => {
    const user = userEvent.setup();
    renderActions({ ...WORKSPACE_GROUP, serviceLinks: links });
    await user.click(screen.getByRole("button", { name: /manage/i }));
    await user.click(screen.getByRole("menuitem", { name: /delete/i }));
    const dialog = await screen.findByRole("alertdialog");
    expect(
      within(dialog).getByRole("heading", { name: "Delete Environment Group" }),
    ).toBeInTheDocument();
    expect(
      within(dialog).getByRole("button", { name: "Delete Env Group" }),
    ).toBeDisabled();
    expect(dialog).toHaveTextContent("sudo delete shared");
    expect(dialog).not.toHaveTextContent("sudo delete env group shared");
    expect(dialog).toHaveTextContent("This action cannot be undone.");
    expect(dialog).toHaveTextContent(
      "Are you sure you want to delete this environment group?",
    );
    const warning =
      "Deleting this group will result in all linked services losing access to this group. This will also trigger a deploy for linked services, if auto-deploy is enabled for those services.";
    if (warns) expect(dialog).toHaveTextContent(warning);
    else expect(dialog).not.toHaveTextContent(/linked services/);
  });

  it("refuses the legacy phrase and confirms with Render's `sudo delete <name>`", async () => {
    const user = userEvent.setup();
    const deleteGroup = vi.fn(async () => true);
    const onDeleted = vi.fn();
    renderActions(WORKSPACE_GROUP, vi.fn(), { deleteGroup, onDeleted });

    await user.click(screen.getByRole("button", { name: /manage/i }));
    await user.click(screen.getByRole("menuitem", { name: /delete/i }));
    const dialog = await screen.findByRole("alertdialog");
    const input = within(dialog).getByLabelText("Sudo Command");
    const confirm = within(dialog).getByRole("button", {
      name: "Delete Env Group",
    });

    await user.click(input);
    await user.paste("sudo delete env group shared");
    expect(confirm).toBeDisabled();

    await user.clear(input);
    await user.paste("  sudo delete shared  ");
    expect(confirm).toBeEnabled();
    await user.click(confirm);

    expect(deleteGroup).toHaveBeenCalledExactlyOnceWith("eg-1", "shared");
    expect(onDeleted).toHaveBeenCalledTimes(1);
  });
});
