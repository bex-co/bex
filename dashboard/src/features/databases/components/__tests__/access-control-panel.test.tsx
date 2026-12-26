import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import {
  AccessControlPanel,
  type AccessControlPanelProps,
} from "@/features/databases/components/access-control-panel";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { mockCapabilities } from "@/test/mocks/capabilities";

const useAccessControlArgs = vi.fn();
const createCredential = vi.fn();
const deleteCredential = vi.fn();
let credentials: { username: string; default: boolean }[] = [];
let allowList: { cidrBlock: string; description: string }[] = [];
let allowListPending = false;
let credentialsPending = false;
let creatingCredential = false;

vi.mock("@/features/databases/hooks/use-access-control", () => ({
  useAccessControl: (...args: unknown[]) => {
    useAccessControlArgs(...args);
    return {
      allowList,
      allowListPending,
      credentials,
      credentialsPending,
      loading: false,
      savingAllowList: false,
      creatingCredential,
      deletingCredential: false,
      saveAllowList: vi.fn(),
      createCredential,
      deleteCredential,
    };
  },
}));

beforeEach(() => {
  createCredential.mockReset();
  deleteCredential.mockReset();
  vi.mocked(useCapabilities).mockReturnValue(mockCapabilities());
  credentials = [];
  allowList = [];
  allowListPending = false;
  credentialsPending = false;
  creatingCredential = false;
});

function renderPanel({
  onChanged = vi.fn(),
  ...overrides
}: Partial<AccessControlPanelProps["database"]> & {
  onChanged?: () => void;
} = {}) {
  const database = {
    id: "dpg-source",
    databaseUser: "shop_user",
    suspended: "not_suspended",
    ...overrides,
  };
  return render(
    <AccessControlPanel database={database} onChanged={onChanged} />,
  );
}

const addButton = () =>
  screen.getByRole("button", { name: "New default credential" });

// w5/m265: Render's Credentials section — a new credential becomes the
// default, the default cannot be deleted, and no password is shown here.
describe("AccessControlPanel credentials", () => {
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

  // w34-routine/598: the toast after a create depends on it.
  it.each([
    ["suspended", true],
    ["not_suspended", false],
  ])("tells the hook a %s database is suspended: %s", (suspended, expected) => {
    renderPanel({ suspended });
    expect(useAccessControlArgs).toHaveBeenLastCalledWith(
      "dpg-source",
      expected,
    );
  });

  // w4/551: retiring a login breaks every client on it at once, so Delete
  // asks first, naming it; Cancel sends nothing.
  it("deletes a credential only once the confirmation is accepted", async () => {
    credentials = [
      { username: "dpg_x_user", default: false },
      { username: "rotated", default: true },
    ];
    deleteCredential.mockResolvedValue(true);
    const user = userEvent.setup();
    renderPanel();

    await user.click(screen.getByRole("button", { name: "Delete dpg_x_user" }));
    let dialog = await screen.findByRole("alertdialog");
    expect(
      within(dialog).getByText("Delete credential dpg_x_user?"),
    ).toBeInTheDocument();
    expect(dialog).toHaveTextContent(
      "Every connection that uses dpg_x_user fails immediately",
    );
    expect(deleteCredential).not.toHaveBeenCalled();
    await user.click(within(dialog).getByRole("button", { name: "Cancel" }));
    expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
    expect(deleteCredential).not.toHaveBeenCalled();

    await user.click(screen.getByRole("button", { name: "Delete dpg_x_user" }));
    dialog = await screen.findByRole("alertdialog");
    await user.click(
      within(dialog).getByRole("button", { name: "Delete credential" }),
    );
    expect(deleteCredential).toHaveBeenCalledWith("dpg_x_user");
    await vi.waitFor(() =>
      expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument(),
    );
  });

  // A refused delete is toasted by the hook; the dialog stays, as the Connection Pool's
  // does, so the user can retry or cancel.
  it("keeps the confirmation open when the delete fails", async () => {
    credentials = [
      { username: "dpg_x_user", default: false },
      { username: "rotated", default: true },
    ];
    deleteCredential.mockResolvedValue(false);
    const user = userEvent.setup();
    renderPanel();

    await user.click(screen.getByRole("button", { name: "Delete dpg_x_user" }));
    const dialog = await screen.findByRole("alertdialog");
    await user.click(
      within(dialog).getByRole("button", { name: "Delete credential" }),
    );
    expect(deleteCredential).toHaveBeenCalledWith("dpg_x_user");
    expect(screen.getByRole("alertdialog")).toHaveTextContent(
      "Delete credential dpg_x_user?",
    );
  });

  // w6/m1093: Render's "+ New default credential" opens its creation dialog,
  // and only the dialog's Create Credential creates the credential.
  it("opens Render's New Default Credential dialog and creates nothing until Create Credential", async () => {
    createCredential.mockResolvedValue(true);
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
    createCredential.mockResolvedValue(true);
    const user = userEvent.setup();
    renderPanel();

    await user.click(addButton());
    await user.type(
      screen.getByRole("textbox", { name: "Username" }),
      "by_enter{Enter}",
    );
    expect(createCredential).toHaveBeenCalledExactlyOnceWith("by_enter");
  });

  // w6/197: Render's username is optional and generated when left blank.
  it("generates a username from the owner role when the field is blank", async () => {
    createCredential.mockResolvedValue(true);
    const user = userEvent.setup();
    renderPanel();

    await user.click(addButton());
    const create = screen.getByRole("button", { name: "Create Credential" });
    expect(create).toBeEnabled();
    await user.click(create);

    expect(createCredential).toHaveBeenCalledTimes(1);
    expect(createCredential.mock.calls[0][0]).toMatch(
      /^shop_user_[0-9a-f]{6}$/,
    );

    // A blank of spaces is blank too.
    await user.click(addButton());
    await user.type(screen.getByRole("textbox", { name: "Username" }), "   ");
    await user.click(screen.getByRole("button", { name: "Create Credential" }));
    expect(createCredential.mock.calls[1][0]).toMatch(
      /^shop_user_[0-9a-f]{6}$/,
    );
  });

  it("generates a username when the database's owner role is unknown", async () => {
    createCredential.mockResolvedValue(true);
    const user = userEvent.setup();
    renderPanel({ databaseUser: null });

    await user.click(addButton());
    await user.click(screen.getByRole("button", { name: "Create Credential" }));
    expect(createCredential.mock.calls[0][0]).toMatch(/^user_[0-9a-f]{6}$/);
  });

  it("keeps the dialog and the username on failure, and skips refresh", async () => {
    createCredential.mockResolvedValue(false);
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
    expect(screen.getByRole("textbox", { name: "Username" })).toHaveValue(
      "analytics",
    );
    expect(onChanged).not.toHaveBeenCalled();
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

  // w5/m1056: a Viewer (canCreate: false) sees Add and non-default Delete
  // controls disabled with a localized permission tooltip and sends nothing.
  it("disables Add and non-default Delete credential controls for a Viewer with a tooltip", async () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "VIEWER", canCreate: false }),
    );
    credentials = [
      { username: "dpg_x_user", default: false },
      { username: "rotated", default: true },
    ];
    const user = userEvent.setup();
    renderPanel();

    const add = addButton();
    const delOld = screen.getByRole("button", { name: "Delete dpg_x_user" });
    expect(add).toBeDisabled();
    expect(delOld).toBeDisabled();

    await user.hover(add.parentElement!);
    expect(await screen.findByRole("tooltip")).toHaveTextContent(
      "Your role can’t make this change. Ask a workspace admin.",
    );
    await user.unhover(add.parentElement!);
    await user.hover(delOld.parentElement!);
    expect(await screen.findByRole("tooltip")).toHaveTextContent(
      "Your role can’t make this change. Ask a workspace admin.",
    );
    await user.click(add);
    await user.click(delOld);
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(screen.queryByRole("alertdialog")).toBeNull();
    expect(createCredential).not.toHaveBeenCalled();
    expect(deleteCredential).not.toHaveBeenCalled();
  });

  // w4/m170: adding "postgres" wedged the database; say so before the click.
  // w6/290: Render's add-user form refuses datadog, primaryuser and render,
  // and a username over 50 characters; the dialog says who reserves a name.
  // w6/m1093: and, as Render's does, a username the list already holds.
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

  it("names the allowlist inputs", () => {
    renderPanel();
    expect(
      screen.getByRole("textbox", { name: "New CIDR block" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("textbox", { name: "New rule description" }),
    ).toBeInTheDocument();
  });
});

// w4/681: every Postgres has its default credential, so the pending list
// previews that one row at the ready row's geometry instead of drawing an
// empty list that grows by a row when the read lands.
describe("AccessControlPanel credentials pending", () => {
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

// w4/m315: the allowlist read lands after the page's database read. Until it
// does, the list is unknown: the panel must not say a public database has no
// rules (Render reads an empty list as external access blocked).
describe("AccessControlPanel IP allowlist", () => {
  it("previews rule rows instead of the empty text while the list loads", () => {
    allowListPending = true;
    const { container } = renderPanel();

    expect(screen.queryByText(/No IP rules/)).toBeNull();
    const rows = container.querySelector('[data-preview="ip-rule-rows"]');
    expect(rows?.children).toHaveLength(2);
    expect(
      screen.getByRole("textbox", { name: "New CIDR block" }),
    ).toBeDisabled();
    expect(
      screen.getByRole("button", { name: "Save allowlist" }),
    ).toBeDisabled();
  });

  it("lists the effective rules once they arrive", () => {
    allowList = [
      { cidrBlock: "0.0.0.0/0", description: "" },
      { cidrBlock: "::/0", description: "" },
    ];
    const { container } = renderPanel();

    expect(
      screen.getByRole("textbox", { name: "CIDR block for rule 1" }),
    ).toHaveValue("0.0.0.0/0");
    expect(
      screen.getByRole("textbox", { name: "CIDR block for rule 2" }),
    ).toHaveValue("::/0");
    expect(container.querySelector('[data-preview="ip-rule-rows"]')).toBeNull();
    expect(
      screen.getByRole("textbox", { name: "New CIDR block" }),
    ).toBeEnabled();
  });

  it("says a loaded empty list has no rules", () => {
    renderPanel();

    expect(screen.getByText(/No IP rules/)).toBeInTheDocument();
  });
});
