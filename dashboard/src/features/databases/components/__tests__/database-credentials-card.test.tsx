import { act, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import {
  DatabaseCredentialsCard,
  type DatabaseCredentialsCardProps,
} from "@/features/databases/components/database-credentials-card";
import { useAdminOnlyGates } from "@/features/capabilities/hooks/use-admin-only-actions";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import {
  ADMIN_ONLY_REASON,
  CHECKING,
  adminOnlyAs,
  adminOnlyGate,
} from "@/test/mocks/admin-only";
import { CREATE_REASON, mockCapabilities } from "@/test/mocks/capabilities";

const useDatabaseCredentialsArgs = vi.fn();
const useDatabaseAllowList = vi.fn();
const createCredential = vi.fn();
const deleteCredential = vi.fn();
let credentials: { username: string; default: boolean }[] = [];
let credentialsPending = false;
let credentialsUnread = false;
let creatingCredential = false;
let deletingCredential = false;

vi.mock("@/features/databases/hooks/use-access-control", () => ({
  useDatabaseCredentials: (...args: unknown[]) => {
    useDatabaseCredentialsArgs(...args);
    return {
      credentials,
      credentialsPending,
      credentialsUnread,
      creatingCredential,
      deletingCredential,
      createCredential,
      deleteCredential,
    };
  },
  useDatabaseAllowList: (...args: unknown[]) => useDatabaseAllowList(...args),
}));

beforeEach(() => {
  adminOnlyAs("admin");
  useDatabaseCredentialsArgs.mockReset();
  createCredential.mockReset();
  deleteCredential.mockReset().mockResolvedValue(undefined);
  vi.mocked(useCapabilities).mockReturnValue(mockCapabilities());
  credentials = [];
  credentialsPending = false;
  credentialsUnread = false;
  creatingCredential = false;
  deletingCredential = false;
});

type PanelProps = Partial<DatabaseCredentialsCardProps["database"]> & {
  onChanged?: () => void;
};

function card({ onChanged = vi.fn(), ...overrides }: PanelProps = {}) {
  const database = {
    id: "dpg-source",
    name: "My Shop",
    status: "available",
    suspended: "not_suspended",
    ...overrides,
  };
  return <DatabaseCredentialsCard database={database} onChanged={onChanged} />;
}

const renderPanel = (props?: PanelProps) => render(card(props));

const CHARACTER_RULE =
  "Use only lowercase letters, digits, and underscores; start with a letter or underscore.";

const addButton = () =>
  screen.getByRole("button", { name: "New default credential" });

// w6/m1096: Render's Info page has a credentials card of its own, titled
// Credential Rotation with Render's description; the IP allow list is the
// Networking card's, and this card reads nothing of it.
describe("DatabaseCredentialsCard", () => {
  it("is Render's Credential Rotation card, with no allow list", () => {
    credentials = [{ username: "shop_user", default: true }];
    renderPanel();

    expect(
      screen.getByRole("heading", { level: 2, name: "Credential Rotation" }),
    ).toBeInTheDocument();
    expect(
      screen.getByText(
        "Create new default credentials and delete the old ones when ready.",
      ),
    ).toBeInTheDocument();
    expect(screen.getAllByRole("heading")).toHaveLength(1);
    expect(screen.queryByText(/allowlist|Inbound IP/i)).toBeNull();
    expect(
      screen.queryByRole("textbox", { name: "New CIDR block" }),
    ).toBeNull();
    expect(useDatabaseAllowList).not.toHaveBeenCalled();
  });
});

// w5/m265: Render's credentials — a new credential becomes the default, the
// default cannot be deleted, and no password is shown here.
describe("DatabaseCredentialsCard credentials", () => {
  it("marks the default and refuses to delete it, with the reason", () => {
    credentials = [
      { username: "dpg_x_user", default: false },
      { username: "rotated", default: true },
    ];
    renderPanel();

    const locked = screen.getByRole("button", { name: "Delete rotated" });
    expect(locked).toBeDisabled();
    expect(locked).toHaveAttribute(
      "title",
      "The default credential can't be deleted. Add a new default credential first.",
    );
    expect(screen.getAllByText("Default")).toHaveLength(1);
    expect(
      screen.getByRole("button", { name: "Delete dpg_x_user" }),
    ).toBeEnabled();
  });

  // w4/551, w6/447: retiring a login breaks every client on it at once, so
  // Delete opens Render's confirmation, which asks for a sudo command.
  it("deletes a credential only once its sudo command is typed", async () => {
    credentials = [
      { username: "dpg_x_user", default: false },
      { username: "analytics", default: false },
      { username: "rotated", default: true },
    ];
    const user = userEvent.setup();
    renderPanel();

    await user.click(screen.getByRole("button", { name: "Delete dpg_x_user" }));
    const dialog = screen.getByRole("alertdialog", {
      name: "Delete dpg_x_user",
    });
    expect(dialog).toHaveAccessibleDescription(
      /^This credential will be permanently deleted\.\s*Any services using this credential may not be able to connect to your database and may experience interruptions\.$/,
    );
    expect(within(dialog).getByText("permanently deleted").tagName).toBe(
      "STRONG",
    );
    expect(dialog).toHaveTextContent(
      "Type sudo delete dpg_x_user below to confirm.",
    );
    const command = within(dialog).getByRole("textbox", {
      name: "Sudo Command",
    });
    expect(command).toHaveFocus();
    const confirm = within(dialog).getByRole("button", {
      name: "Delete dpg_x_user",
    });
    expect(confirm).toBeDisabled();
    // Another credential's command does not arm it.
    await user.type(command, "sudo delete analytics");
    expect(confirm).toBeDisabled();
    await user.clear(command);
    // Extra spaces are set aside, as Render's check does.
    await user.type(command, " sudo delete  dpg_x_user ");
    expect(confirm).toBeEnabled();
    expect(deleteCredential).not.toHaveBeenCalled();

    await user.click(confirm);
    expect(deleteCredential).toHaveBeenCalledExactlyOnceWith("dpg_x_user");
    expect(screen.queryByRole("alertdialog")).toBeNull();
  });

  it("deletes nothing when the confirmation is cancelled, and reopens blank", async () => {
    credentials = [
      { username: "dpg_x_user", default: false },
      { username: "rotated", default: true },
    ];
    const user = userEvent.setup();
    renderPanel();
    const open = () =>
      user.click(screen.getByRole("button", { name: "Delete dpg_x_user" }));
    const command = () => screen.getByRole("textbox", { name: "Sudo Command" });

    await open();
    await user.type(command(), "sudo delete dpg_x_user");
    await user.click(screen.getByRole("button", { name: "Cancel" }));
    expect(screen.queryByRole("alertdialog")).toBeNull();

    await open();
    expect(command()).toHaveValue("");
    await user.type(command(), "sudo delete dpg_x_user");
    await user.keyboard("{Escape}");
    expect(screen.queryByRole("alertdialog")).toBeNull();

    await open();
    expect(command()).toHaveValue("");
    expect(deleteCredential).not.toHaveBeenCalled();
  });

  // w6/447: as on Render, a refused delete closes the confirmation too; the
  // hook's toast says why and stays.
  it("closes the confirmation once the delete is answered, not before", async () => {
    credentials = [
      { username: "dpg_x_user", default: false },
      { username: "rotated", default: true },
    ];
    let answer: () => void = () => {};
    deleteCredential.mockReturnValue(
      new Promise<void>((resolve) => {
        answer = resolve;
      }),
    );
    const user = userEvent.setup();
    const { rerender } = renderPanel();

    await user.click(screen.getByRole("button", { name: "Delete dpg_x_user" }));
    await user.type(
      screen.getByRole("textbox", { name: "Sudo Command" }),
      "sudo delete dpg_x_user",
    );
    await user.click(
      within(screen.getByRole("alertdialog")).getByRole("button", {
        name: "Delete dpg_x_user",
      }),
    );
    deletingCredential = true;
    rerender(card());
    const dialog = screen.getByRole("alertdialog");
    const confirm = within(dialog).getByRole("button", {
      name: "Delete dpg_x_user",
    });
    expect(confirm).toBeDisabled();
    expect(confirm.querySelector(".animate-spin")).not.toBeNull();
    expect(
      within(dialog).getByRole("button", { name: "Cancel" }),
    ).toBeDisabled();
    await user.keyboard("{Escape}");
    expect(screen.getByRole("alertdialog")).toBeInTheDocument();

    deletingCredential = false;
    await act(async () => answer());
    expect(screen.queryByRole("alertdialog")).toBeNull();
    expect(deleteCredential).toHaveBeenCalledOnce();
  });

  // w6/m1093: Render's "+ New default credential" opens its creation dialog,
  // and only the dialog's Create Credential creates the credential.
  it("opens Render's New Default Credential dialog and creates nothing until Create Credential", async () => {
    createCredential.mockResolvedValue(null);
    const onChanged = vi.fn();
    const user = userEvent.setup();
    renderPanel({ onChanged });

    // No username field until the dialog opens.
    expect(screen.queryByRole("textbox", { name: "Username" })).toBeNull();
    await user.click(addButton());
    const dialog = screen.getByRole("dialog", {
      name: "New Default Credential",
    });
    expect(dialog).toHaveTextContent(
      "Blueprint-managed services that reference this database's connection string will update to use the new default credential after their Blueprint's next sync.",
    );
    expect(dialog).toHaveAccessibleDescription(
      "Give your credential a unique username, like database_user. This is optional.",
    );
    expect(within(dialog).getByText("database_user").tagName).toBe("CODE");
    const name = within(dialog).getByRole("textbox", { name: "Username" });
    expect(name).toHaveFocus();
    expect(name).toHaveAttribute(
      "placeholder",
      "randomly generated unless specified",
    );
    expect(createCredential).not.toHaveBeenCalled();

    await user.type(name, "rotated");
    expect(createCredential).not.toHaveBeenCalled();
    await user.click(
      within(dialog).getByRole("button", { name: "Create Credential" }),
    );

    expect(createCredential).toHaveBeenCalledExactlyOnceWith("rotated");
    expect(onChanged).toHaveBeenCalledOnce();
    expect(screen.queryByRole("dialog")).toBeNull();
    // Render echoes no password; it is read through the connection info.
    expect(
      screen.queryByRole("button", { name: /copy/i }),
    ).not.toBeInTheDocument();

    // Reopening starts from a blank username.
    await user.click(addButton());
    expect(screen.getByRole("textbox", { name: "Username" })).toHaveValue("");
  });

  it("creates nothing when the dialog is cancelled, and reopens blank", async () => {
    const onChanged = vi.fn();
    const user = userEvent.setup();
    renderPanel({ onChanged });

    await user.click(addButton());
    await user.type(
      screen.getByRole("textbox", { name: "Username" }),
      "abandoned",
    );
    await user.click(screen.getByRole("button", { name: "Cancel" }));
    expect(screen.queryByRole("dialog")).toBeNull();

    await user.click(addButton());
    await user.type(screen.getByRole("textbox", { name: "Username" }), "x");
    await user.keyboard("{Escape}");
    expect(screen.queryByRole("dialog")).toBeNull();

    await user.click(addButton());
    expect(screen.getByRole("textbox", { name: "Username" })).toHaveValue("");
    expect(createCredential).not.toHaveBeenCalled();
    expect(onChanged).not.toHaveBeenCalled();
  });

  it("submits on Enter in the username field, as Render's form does", async () => {
    createCredential.mockResolvedValue(null);
    const user = userEvent.setup();
    renderPanel();

    await user.click(addButton());
    await user.type(
      screen.getByRole("textbox", { name: "Username" }),
      "by_enter{Enter}",
    );
    expect(createCredential).toHaveBeenCalledExactlyOnceWith("by_enter");
  });

  // w6/197, w6/446: Render's username is optional, and left blank it is
  // generated from the database's name.
  it("generates Render's username from the database's name when the field is blank", async () => {
    createCredential.mockResolvedValue(null);
    const user = userEvent.setup();
    renderPanel();

    await user.click(addButton());
    const create = screen.getByRole("button", { name: "Create Credential" });
    expect(create).toBeEnabled();
    await user.click(create);

    expect(createCredential).toHaveBeenCalledTimes(1);
    expect(createCredential.mock.calls[0][0]).toMatch(
      /^my_shop_[a-z0-9]{4}_user$/,
    );

    // A blank of spaces is blank too.
    await user.click(addButton());
    await user.type(screen.getByRole("textbox", { name: "Username" }), "   ");
    await user.click(screen.getByRole("button", { name: "Create Credential" }));
    expect(createCredential.mock.calls[1][0]).toMatch(
      /^my_shop_[a-z0-9]{4}_user$/,
    );
  });

  // w6/446: Render's dialog says the failure under the username.
  it("keeps the dialog and the username on failure and says it there, and skips refresh", async () => {
    const refusal =
      "We weren't able to create this credential. Refresh and try again?";
    createCredential.mockResolvedValue(refusal);
    const onChanged = vi.fn();
    const user = userEvent.setup();
    renderPanel({ onChanged });

    await user.click(addButton());
    await user.type(
      screen.getByRole("textbox", { name: "Username" }),
      "analytics",
    );
    await user.click(screen.getByRole("button", { name: "Create Credential" }));
    expect(createCredential).toHaveBeenCalledExactlyOnceWith("analytics");
    expect(
      screen.getByRole("dialog", { name: "New Default Credential" }),
    ).toBeInTheDocument();
    const dialog = screen.getByRole("dialog", {
      name: "New Default Credential",
    });
    const name = within(dialog).getByRole("textbox", { name: "Username" });
    expect(name).toHaveValue("analytics");
    // The name itself is fine: the failure is the dialog's, not the field's.
    expect(name).toHaveAttribute("aria-invalid", "false");
    expect(within(dialog).getByRole("alert")).toHaveTextContent(refusal);
    expect(onChanged).not.toHaveBeenCalled();

    // The next attempt starts clean, and a reopened dialog has no old failure.
    let answer: (refused: string | null) => void = () => {};
    createCredential.mockReturnValue(
      new Promise((resolve) => {
        answer = resolve;
      }),
    );
    const create = screen.getByRole("button", { name: "Create Credential" });
    expect(create).toBeEnabled();
    await user.click(create);
    expect(screen.queryByRole("alert")).toBeNull();
    await act(async () => answer(refusal));
    expect(screen.getByRole("alert")).toHaveTextContent(refusal);
    await user.click(screen.getByRole("button", { name: "Cancel" }));
    await user.click(addButton());
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("holds the dialog open while the credential is being created", async () => {
    creatingCredential = true;
    const user = userEvent.setup();
    renderPanel();

    await user.click(addButton());
    const create = screen.getByRole("button", { name: "Create Credential" });
    expect(create).toBeDisabled();
    expect(create.querySelector(".animate-spin")).not.toBeNull();
    expect(screen.getByRole("button", { name: "Cancel" })).toBeDisabled();
    await user.keyboard("{Escape}");
    expect(
      screen.getByRole("dialog", { name: "New Default Credential" }),
    ).toBeInTheDocument();
    await user.type(
      screen.getByRole("textbox", { name: "Username" }),
      "twice{Enter}",
    );
    expect(createCredential).not.toHaveBeenCalled();
  });

  // w4/m170: adding "postgres" wedged the database; say so before the click.
  // w6/290: Render's add-user form refuses datadog, primaryuser and render,
  // and a username over 50 characters; the dialog says who reserves a name.
  // w6/m1093: and, as Render's does, a username the list already holds.
  // w6/446: and one outside `^[a-z_][a-z0-9_]*$`.
  it.each([
    ["postgres", "“postgres” is reserved by PostgreSQL. Choose another name."],
    [
      "datadog",
      "“datadog” is reserved for Datadog monitoring. Choose another name.",
    ],
    ["render", "“render” is reserved by the platform. Choose another name."],
    [
      "primaryuser",
      "“primaryuser” is reserved by the platform. Choose another name.",
    ],
    ["a".repeat(51), "Username cannot be more than 50 characters."],
    ["Analytics", CHARACTER_RULE],
    ["my-app", CHARACTER_RULE],
    ["my app", CHARACTER_RULE],
    ["1orders", CHARACTER_RULE],
    ["shop_user", "Username already exists."],
    [" rotated ", "Username already exists."],
  ])(
    "refuses %j before submit as Render's add-user form does",
    async (typed, message) => {
      credentials = [
        { username: "shop_user", default: false },
        { username: "rotated", default: true },
      ];
      const user = userEvent.setup();
      renderPanel();
      await user.click(addButton());
      const name = screen.getByRole("textbox", { name: "Username" });
      await user.type(name, typed);
      const create = screen.getByRole("button", { name: "Create Credential" });
      expect(create).toBeDisabled();
      expect(screen.getByRole("alert")).toHaveTextContent(message);
      expect(name).toHaveAttribute("aria-invalid", "true");
      expect(name).toHaveAccessibleDescription(message);
      await user.type(name, "{Enter}");
      expect(createCredential).not.toHaveBeenCalled();

      await user.clear(name);
      await user.type(name, "a".repeat(50));
      expect(create).toBeEnabled();
      expect(screen.queryByRole("alert")).toBeNull();
    },
  );
});

// w6/448: the two states in which Render titles the card Credentials, with no
// list and no New default credential.
describe("DatabaseCredentialsCard while it cannot be used", () => {
  const OLD_AND_DEFAULT = [
    { username: "dpg_x_user", default: false },
    { username: "rotated", default: true },
  ];

  function expectNoCredentials() {
    expect(screen.getAllByRole("heading")).toHaveLength(1);
    expect(
      screen.getByRole("heading", { level: 2, name: "Credentials" }),
    ).toBeInTheDocument();
    expect(screen.queryByRole("list")).toBeNull();
    expect(screen.queryByRole("button")).toBeNull();
    expect(useDatabaseCredentialsArgs).not.toHaveBeenCalled();
  }

  it.each([
    ["suspended", "suspended"],
    ["available", "suspended"],
    ["creating", "not_suspended"],
    ["config_restart", "not_suspended"],
    ["upgrading", "not_suspended"],
    ["recovery_in_progress", "not_suspended"],
    ["recovery_failed", "not_suspended"],
    ["unavailable", "not_suspended"],
    ["deleting", "not_suspended"],
  ])("is a notice alone while the database is %s (%s)", (status, suspended) => {
    credentials = OLD_AND_DEFAULT;
    renderPanel({ status, suspended });

    expectNoCredentials();
    expect(screen.getByRole("note")).toHaveTextContent(
      /^Unavailable until database is ready$/,
    );
  });

  // Render asks for the database first, then the permission.
  it("gives a Viewer the notice, not the lock, while the database is suspended", () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "VIEWER", canCreate: false }),
    );
    renderPanel({ suspended: "suspended" });

    expectNoCredentials();
    expect(screen.getByRole("note")).toBeInTheDocument();
    expect(screen.queryByRole("img")).toBeNull();
  });

  it.each([
    ["a Viewer", CREATE_REASON],
    ["a Developer in a protected environment", ADMIN_ONLY_REASON],
  ])("is a title and a lock for %s, with the reason", async (who, reason) => {
    credentials = OLD_AND_DEFAULT;
    if (who === "a Viewer") {
      vi.mocked(useCapabilities).mockReturnValue(
        mockCapabilities({ role: "VIEWER", canCreate: false }),
      );
    } else {
      adminOnlyAs("developer");
    }
    const user = userEvent.setup();
    renderPanel();

    expectNoCredentials();
    expect(screen.queryByRole("note")).toBeNull();
    const lock = screen.getByRole("img", { name: reason });
    await user.hover(lock.parentElement!);
    expect(await screen.findByRole("tooltip")).toHaveTextContent(reason);
  });

  // A refusal not settled yet must not turn the title over on load.
  it("keeps its title and list, held, while the permission is checked", async () => {
    adminOnlyGate(CHECKING);
    credentials = OLD_AND_DEFAULT;
    const user = userEvent.setup();
    renderPanel();

    expect(
      screen.getByRole("heading", { name: "Credential Rotation" }),
    ).toBeInTheDocument();
    const add = addButton();
    const remove = screen.getByRole("button", { name: "Delete dpg_x_user" });
    for (const control of [add, remove]) {
      expect(control).toBeDisabled();
      await user.hover(control.parentElement!);
      expect(await screen.findByRole("tooltip")).toHaveTextContent(
        CHECKING.reason!,
      );
      await user.unhover(control.parentElement!);
    }
    await user.click(add);
    await user.click(remove);
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(screen.queryByRole("alertdialog")).toBeNull();
    expect(createCredential).not.toHaveBeenCalled();
    expect(deleteCredential).not.toHaveBeenCalled();
  });

  it("asks for the decision on this database's credentials", () => {
    const gate = vi.fn(() => ({ reason: undefined, refused: false }));
    vi.mocked(useAdminOnlyGates).mockReturnValue(gate);
    renderPanel();
    expect(useAdminOnlyGates).toHaveBeenLastCalledWith(
      "database",
      "dpg-source",
    );
    expect(gate).toHaveBeenLastCalledWith("manage_credentials");
  });

  // A list nobody could read is unknown, not empty. Render keeps the button.
  it("says the credentials could not be read, and still offers a new one", () => {
    credentialsUnread = true;
    renderPanel();

    expect(
      screen.getByRole("heading", { name: "Credential Rotation" }),
    ).toBeInTheDocument();
    expect(screen.getByRole("alert")).toHaveTextContent(
      "We're sorry, we weren't able to load these credentials. Please refresh to try again.",
    );
    expect(screen.queryByRole("list")).toBeNull();
    expect(addButton()).toBeEnabled();
  });
});

// w4/681: every Postgres has its default credential, so the pending list
// previews that one row at the ready row's geometry instead of drawing an
// empty list that grows by a row when the read lands.
describe("DatabaseCredentialsCard credentials pending", () => {
  it("previews the default credential's row while the list loads", () => {
    credentialsPending = true;
    const { container } = renderPanel();

    const rows = container.querySelectorAll('[data-preview="credential-row"]');
    expect(rows).toHaveLength(1);
    expect(rows[0].tagName).toBe("LI");
    expect(rows[0]).toHaveClass("rounded-md", "border", "px-3", "py-2");
    expect(rows[0]).toHaveAttribute("aria-hidden");
    expect(screen.queryByRole("button", { name: /^Delete / })).toBeNull();
  });

  it("replaces the preview with the loaded credentials", () => {
    credentials = [{ username: "dpg_x_user", default: true }];
    const { container } = renderPanel();

    expect(
      container.querySelector('[data-preview="credential-row"]'),
    ).toBeNull();
    expect(
      screen.getByRole("button", { name: "Delete dpg_x_user" }),
    ).toBeDisabled();
  });
});
