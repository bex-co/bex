import { act, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import {
  DatabaseCredentialsCard,
  type DatabaseCredentialsCardProps,
} from "@/features/databases/components/database-credentials-card";
import type { DatabaseCredentialView } from "@/features/databases/types";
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
let credentials: DatabaseCredentialView[] = [];
let credentialsPending = false;
let credentialsUnread = false;
let credentialsUntilReady = false;
let creatingCredential = false;
let deletingCredential = false;

vi.mock("@/features/databases/hooks/use-access-control", () => ({
  useDatabaseCredentials: (...args: unknown[]) => {
    useDatabaseCredentialsArgs(...args);
    return {
      credentials,
      credentialsPending,
      credentialsUnread,
      credentialsUntilReady,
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
  credentialsUntilReady = false;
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

function cred(
  username: string,
  isDefault: boolean,
  overrides: Partial<DatabaseCredentialView> = {},
): DatabaseCredentialView {
  return {
    username,
    default: isDefault,
    createdAt: "2026-12-01T00:00:00Z",
    openConnections: 0,
    ...overrides,
  };
}

/** The table, which a card at least 700 px wide shows. */
const table = () => screen.getByRole("table");

/** Render's stacked list, which a phone shows instead. */
const stacked = () => screen.getByTestId("credentials-stacked");

const deleteButton = (username: string) =>
  within(table()).getByRole("button", { name: `Delete ${username}` });

const CHARACTER_RULE =
  "Use only lowercase letters, digits, and underscores; start with a letter or underscore.";

const addButton = () =>
  screen.getByRole("button", { name: "New default credential" });

// w6/m1096: Render's Info page has a credentials card of its own, titled
// Credential Rotation with Render's description; the IP allow list is the
// Networking card's, and this card reads nothing of it.
describe("DatabaseCredentialsCard", () => {
  // w6/488: at 320 px the Russian label is wider than the card.
  it("wraps New default credential inside its card", () => {
    renderPanel();
    expect(addButton()).toHaveClass("whitespace-normal");
  });

  it("is Render's Credential Rotation card, with no allow list", () => {
    credentials = [cred("shop_user", true)];
    renderPanel();

    expect(
      screen.getByRole("heading", { level: 2, name: "Credential Rotation" }),
    ).toBeInTheDocument();
    // w6/449: Render's description links its credentials docs.
    const docs = screen.getByRole("link", { name: "default credentials" });
    expect(docs).toHaveAttribute(
      "href",
      "https://bex.co/docs/platform/postgres#credentials",
    );
    expect(docs).toHaveAttribute("target", "_blank");
    expect(docs.parentElement).toHaveTextContent(
      /^Create new default credentials and delete the old ones when ready\.$/,
    );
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
  // w6/470: Render's default has no delete button; it cannot be deleted.
  it("marks the default, which alone has no delete button", () => {
    credentials = [cred("dpg_x_user", false), cred("rotated", true)];
    renderPanel();

    for (const list of [table(), stacked()]) {
      expect(within(list).getAllByText("Default")).toHaveLength(1);
      expect(
        within(list)
          .getAllByRole("button", { name: /^Delete / })
          .map((button) => button.getAttribute("aria-label")),
      ).toEqual(["Delete dpg_x_user"]);
    }
    expect(deleteButton("dpg_x_user")).toBeEnabled();
  });

  // w4/551, w6/447: retiring a login breaks every client on it at once, so
  // Delete opens Render's confirmation, which asks for a sudo command.
  it("deletes a credential only once its sudo command is typed", async () => {
    credentials = [
      cred("dpg_x_user", false),
      cred("analytics", false),
      cred("rotated", true),
    ];
    const user = userEvent.setup();
    renderPanel();

    await user.click(deleteButton("dpg_x_user"));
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
    credentials = [cred("dpg_x_user", false), cred("rotated", true)];
    const user = userEvent.setup();
    renderPanel();
    const open = () => user.click(deleteButton("dpg_x_user"));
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
    credentials = [cred("dpg_x_user", false), cred("rotated", true)];
    let answer: () => void = () => {};
    deleteCredential.mockReturnValue(
      new Promise<void>((resolve) => {
        answer = resolve;
      }),
    );
    const user = userEvent.setup();
    const { rerender } = renderPanel();

    await user.click(deleteButton("dpg_x_user"));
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
      credentials = [cred("shop_user", false), cred("rotated", true)];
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

// w6/470: Render's credentials table says which old login is safe to delete.
describe("DatabaseCredentialsCard table", () => {
  const THREE = () => [
    cred("dpg_x_user", false, {
      createdAt: "2026-06-01T00:00:00Z",
      openConnections: 3,
    }),
    cred("rotated", true, {
      createdAt: "2026-12-20T00:00:00Z",
      openConnections: 1200,
    }),
    cred("analytics", false, {
      createdAt: "2026-11-01T00:00:00Z",
      openConnections: 0,
    }),
  ];
  const DOTS = "•".repeat(12);

  const usernames = () =>
    within(table())
      .getAllByRole("row")
      .slice(1)
      .map((row) => within(row).getAllByRole("cell")[0].firstChild!.firstChild)
      .map((name) => name!.textContent);
  const cellsOf = (username: string) =>
    within(
      within(table()).getByText(username, { selector: "span" }).closest("tr")!,
    ).getAllByRole("cell");

  it("has Render's columns, a new default first", () => {
    credentials = THREE();
    renderPanel();

    expect(
      within(table())
        .getAllByRole("columnheader")
        .map((head) => [head.textContent, head.getAttribute("aria-sort")]),
    ).toEqual([
      ["Username3 3 total rows", "none"],
      ["Password", null],
      ["Open Connections", "none"],
      ["Created", "descending"],
      ["Actions", null],
    ]);
    expect(usernames()).toEqual(["rotated", "analytics", "dpg_x_user"]);
    expect(cellsOf("rotated")[1]).toHaveTextContent(DOTS);
    expect(cellsOf("rotated")[2]).toHaveTextContent(/^1,200$/);
    expect(cellsOf("analytics")[2]).toHaveTextContent(/^0$/);
    expect(cellsOf("dpg_x_user")[3].querySelector("time")).toHaveAttribute(
      "datetime",
      "2026-06-01T00:00:00Z",
    );
  });

  it("lists the same rows stacked, each column by its title", () => {
    credentials = THREE();
    renderPanel();

    const items = within(stacked()).getAllByRole("listitem");
    expect(items).toHaveLength(3);
    const first = items[0];
    expect(within(first).getByText("rotated")).toBeInTheDocument();
    expect(
      within(first)
        .getAllByRole("term")
        .map((term) => term.textContent),
    ).toEqual(["Password", "Open Connections", "Created"]);
    expect(within(first).getAllByRole("definition")[1]).toHaveTextContent(
      /^1,200$/,
    );
  });

  it("sorts by the header that is clicked, in both layouts", async () => {
    credentials = THREE();
    const user = userEvent.setup();
    renderPanel();

    const byConnections = within(table()).getByRole("button", {
      name: "Open Connections",
    });
    await user.click(byConnections);
    expect(usernames()).toEqual(["analytics", "dpg_x_user", "rotated"]);
    await user.click(byConnections);
    expect(usernames()).toEqual(["rotated", "dpg_x_user", "analytics"]);

    await user.click(
      within(stacked()).getByRole("button", { name: /^Username/ }),
    );
    expect(usernames()).toEqual(["analytics", "dpg_x_user", "rotated"]);
  });

  // A count nobody has must not read as "nothing uses it".
  it("shows a dash for an unknown count and a placeholder for one being read, never 0", () => {
    credentials = [
      cred("dpg_x_user", false, { openConnections: null, createdAt: null }),
      cred("rotated", true, { openConnections: undefined }),
    ];
    renderPanel();

    expect(cellsOf("dpg_x_user")[2]).toHaveTextContent(/^—$/);
    expect(cellsOf("dpg_x_user")[3]).toHaveTextContent(/^—$/);
    const counting = cellsOf("rotated")[2];
    expect(counting).toHaveTextContent(/^$/);
    expect(counting.querySelector('[data-slot="skeleton"]')).not.toBeNull();
  });

  // bex keeps an earlier credential's password, so it does not say, as Render
  // does, that it is not stored.
  it.each([
    ["rotated", "You can find this password in the Connections section."],
    ["dpg_x_user", "This password can't be shown."],
  ])(
    "says where %s's password is, on a hover and on a tap",
    async (name, hint) => {
      credentials = [cred("dpg_x_user", false), cred("rotated", true)];
      const user = userEvent.setup();
      renderPanel();

      const dots = within(cellsOf(name)[1]).getByRole("button", { name: hint });
      expect(dots).toHaveTextContent(DOTS);
      await user.hover(dots);
      expect(await screen.findByRole("tooltip")).toHaveTextContent(hint);
      await user.unhover(dots);
      await user.keyboard("{Escape}");
      expect(screen.queryByRole("tooltip")).toBeNull();

      await user.pointer({ keys: "[TouchA]", target: dots });
      expect(await screen.findByRole("tooltip")).toHaveTextContent(hint);
    },
  );
});

// w6/448: the two states in which Render titles the card Credentials, with no
// list and no New default credential.
describe("DatabaseCredentialsCard while it cannot be used", () => {
  const OLD_AND_DEFAULT = [cred("dpg_x_user", false), cred("rotated", true)];

  function expectNoCredentials() {
    expect(screen.getAllByRole("heading")).toHaveLength(1);
    expect(
      screen.getByRole("heading", { level: 2, name: "Credentials" }),
    ).toBeInTheDocument();
    expect(screen.queryByRole("list")).toBeNull();
    expect(screen.queryByRole("table")).toBeNull();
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
    const remove = deleteButton("dpg_x_user");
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

  // The decision names a suspension (w6/472), so a resume asks for it again.
  it("asks for the decision on this database's credentials, by its suspension", () => {
    const gate = vi.fn(() => ({ reason: undefined, refused: false }));
    vi.mocked(useAdminOnlyGates).mockReturnValue(gate);
    const { rerender } = renderPanel({ suspended: "suspended" });
    expect(useAdminOnlyGates).toHaveBeenLastCalledWith(
      "database",
      "dpg-source",
      true,
    );
    rerender(card());
    expect(useAdminOnlyGates).toHaveBeenLastCalledWith(
      "database",
      "dpg-source",
      false,
    );
    expect(gate).toHaveBeenLastCalledWith("manage_credentials");
  });

  // w6/472: the list is not found once the database is suspended, which the
  // page's own read of the database can say up to a poll later.
  it("is the notice, not a failed read, once the list says the database is suspended", () => {
    credentialsUnread = true;
    credentialsUntilReady = true;
    renderPanel();

    expect(
      screen.getByRole("heading", { level: 2, name: "Credentials" }),
    ).toBeInTheDocument();
    expect(screen.getByRole("note")).toHaveTextContent(
      /^Unavailable until database is ready$/,
    );
    expect(screen.queryByRole("alert")).toBeNull();
    expect(screen.queryByRole("button")).toBeNull();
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
    expect(screen.queryByRole("table")).toBeNull();
    expect(addButton()).toBeEnabled();
  });
});

// w4/681: every Postgres has its default credential, so the pending list
// previews that one row at the ready row's geometry instead of drawing an
// empty list that grows by a row when the read lands.
describe("DatabaseCredentialsCard credentials pending", () => {
  it("previews the default credential's row while the list loads", () => {
    credentialsPending = true;
    renderPanel();

    for (const list of [table(), stacked()]) {
      const rows = list.querySelectorAll('[data-preview="credential-row"]');
      expect(rows).toHaveLength(1);
      expect(rows[0]).toHaveAttribute("aria-hidden", "true");
      // No count of a list nobody has read yet.
      expect(within(list).queryByTestId("row-count")).toBeNull();
    }
    expect(within(table()).getAllByRole("columnheader")).toHaveLength(5);
    expect(screen.queryByRole("button", { name: /^Delete / })).toBeNull();
  });

  it("gives the preview the ready row's height and columns", () => {
    const shapeOf = () => {
      const row = table().querySelector("tbody tr")!;
      const item = stacked().querySelector("li")!;
      return {
        row: row.className,
        cells: row.children.length,
        head: [...item.firstElementChild!.classList].filter((name) =>
          name.startsWith("min-h-"),
        ),
        fields: item.querySelectorAll("dt").length,
      };
    };
    credentials = [cred("dpg_x_user", true)];
    const ready = renderPanel();
    const readyShape = shapeOf();
    expect(readyShape).toMatchObject({ cells: 5, head: ["min-h-12"] });
    expect(readyShape.fields).toBe(3);
    ready.unmount();

    credentials = [];
    credentialsPending = true;
    renderPanel();
    expect(shapeOf()).toEqual(readyShape);
  });

  it("replaces the preview with the loaded credentials", () => {
    credentials = [cred("dpg_x_user", true)];
    const { container } = renderPanel();

    expect(
      container.querySelector('[data-preview="credential-row"]'),
    ).toBeNull();
    expect(within(table()).getByText("dpg_x_user")).toBeInTheDocument();
  });
});
