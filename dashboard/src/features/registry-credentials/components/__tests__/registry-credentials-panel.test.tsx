import { describe, it, expect, vi, beforeEach } from "vitest";
import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { codedGraphQLError } from "@/test/mocks/apollo";
import { stubGravatar } from "@/test/gravatar";
import { RegistryCredentialsPanel } from "@/features/registry-credentials/components/registry-credentials-panel";
import type { RegistryCredentialView } from "@/features/registry-credentials/types";

const state: {
  credentials: RegistryCredentialView[];
  loading: boolean;
  error: Error | undefined;
} = { credentials: [], loading: false, error: undefined };
const refetch = vi.fn();
vi.mock(
  "@/features/registry-credentials/hooks/use-registry-credentials",
  () => ({
    useRegistryCredentials: () => ({ ...state, refetch }),
  }),
);

const remove = vi.fn();
const validate = vi.fn();
const createReplacement = vi.fn();
const moveBindings = vi.fn();
let boundServices: { id: string; name: string }[] = [];
vi.mock(
  "@/features/registry-credentials/hooks/use-registry-credential-replacement",
  () => ({
    useRegistryCredentialReplacement: () => ({
      services: boundServices,
      loading: false,
      validate,
      createReplacement,
      moveBindings,
    }),
  }),
);
const deleting: { id: string | null } = { id: null };
vi.mock(
  "@/features/registry-credentials/hooks/use-delete-registry-credential",
  () => ({
    useDeleteRegistryCredential: () => ({ remove, deleting: deleting.id }),
  }),
);

// The Edit dialog has its own suite; here it only says whom it opened for.
vi.mock(
  "@/features/registry-credentials/components/edit-registry-credential-dialog",
  () => ({
    EditRegistryCredentialDialog: ({
      entry,
      open,
      onOpenChange,
    }: {
      entry: { name: string };
      open: boolean;
      onOpenChange: (open: boolean) => void;
    }) =>
      open ? (
        <div role="dialog" aria-label={`Edit ${entry.name}`}>
          <button type="button" onClick={() => onOpenChange(false)}>
            Close edit
          </button>
        </div>
      ) : null,
  }),
);

vi.mock(
  "@/features/registry-credentials/components/create-registry-credential-dialog",
  () => ({
    CreateRegistryCredentialDialog: () => null,
  }),
);

// The roster's uploads by email, as the Created by cell looks them up.
const uploads: Record<string, string> = {};
vi.mock("@/features/avatars/hooks/use-member-avatar", () => ({
  useMemberAvatarURL: (email: string | null) =>
    (email && uploads[email]) || null,
}));
// Whether the workspace is the viewer's personal one, which leaves Created by
// out (w4/857), and whether the roster that says so is still loading.
const personalWorkspace = { personal: false, loading: false };
vi.mock("@/common/hooks/use-personal-workspace", () => ({
  usePersonalWorkspace: () => personalWorkspace,
}));
vi.mock("@/config/config", () => ({
  config: { apiBaseUrl: "https://api.bex.test" },
}));

function cred(
  overrides: Partial<RegistryCredentialView> = {},
): RegistryCredentialView {
  return {
    id: "rgc-1",
    name: "GHCR prod",
    registry: "GITHUB",
    host: "ghcr.io",
    username: "alice",
    expiresAt: null,
    status: "active",
    createdByEmail: null,
    createdAt: null,
    updatedAt: null,
    ...overrides,
  };
}

beforeEach(() => {
  state.credentials = [];
  state.loading = false;
  state.error = undefined;
  refetch.mockReset();
  remove.mockReset();
  validate.mockReset();
  createReplacement.mockReset();
  moveBindings.mockReset();
  boundServices = [];
  deleting.id = null;
  personalWorkspace.personal = false;
  personalWorkspace.loading = false;
  for (const email of Object.keys(uploads)) delete uploads[email];
});

const gravatar = stubGravatar();

/** The table, the list a window at least 640 px of card wide shows. */
function table() {
  return screen.getByRole("table");
}

/** Render's stacked list, which a phone shows instead. */
function stacked() {
  return screen.getByTestId("registry-credentials-stacked");
}

function columnHeaders() {
  return within(table())
    .getAllByRole("columnheader")
    .map((h) => h.textContent);
}

function names() {
  return within(table())
    .getAllByRole("row")
    .slice(1)
    .map((row) => within(row).getAllByRole("cell")[0].textContent);
}

describe("RegistryCredentialsPanel", () => {
  it("lists the workspace's credentials", () => {
    state.credentials = [
      cred({ id: "rgc-1", name: "GHCR prod" }),
      cred({
        id: "rgc-2",
        name: "docker.io",
        registry: "DOCKER",
        host: "docker.io",
      }),
    ];
    render(<RegistryCredentialsPanel />);

    expect(within(table()).getByText("GHCR prod")).toBeInTheDocument();
    expect(within(table()).getByText("docker.io")).toBeInTheDocument();
  });

  it("shows an empty state with no credentials", () => {
    render(<RegistryCredentialsPanel />);
    expect(screen.getByText("No registry credentials")).toBeInTheDocument();
  });

  // w3/m305: production's Workspace Settings grew 132 px (152 at 390) when the
  // list settled from two bars into the empty state; the frame is now that
  // state's own box, its copy reserved invisibly so it wraps the same way.
  it("keeps the empty state's frame while its first read loads", () => {
    const empty = render(<RegistryCredentialsPanel />);
    const settled = empty.getByText("No registry credentials").parentElement!;
    const settledShape = {
      className: settled.className,
      children: [...settled.children].map((child) => child.tagName),
    };
    // w1/222: the body's own size, larger on a phone, so the reserved copy
    // wraps onto as many lines as the ready copy at 390 px.
    const sizeOf = (p: Element) =>
      [...p.classList].filter(
        (c) => c !== "text-muted-foreground" && c !== "relative",
      );
    const settledBody = sizeOf(settled.children[2]);
    empty.unmount();

    state.loading = true;
    render(<RegistryCredentialsPanel />);
    const frame = screen.getByTestId("registry-credentials-loading-frame");
    expect({
      className: frame.className,
      children: [...frame.children].map((child) => child.tagName),
    }).toEqual({ ...settledShape, children: ["DIV", "P", "P"] });
    expect(settledShape.children).toEqual(["DIV", "P", "P"]);
    expect(frame).toHaveTextContent("No registry credentials");
    expect(sizeOf(frame.children[2])).toEqual(settledBody);
    expect(settledBody).toContain("max-md:text-base");
    expect(screen.queryByRole("table")).not.toBeInTheDocument();
  });

  it("shows a forbidden state and not the table when the query 403s", () => {
    state.error = codedGraphQLError("FORBIDDEN");
    render(<RegistryCredentialsPanel />);
    expect(screen.getByText("Not authorized")).toBeInTheDocument();
    expect(screen.queryByRole("table")).not.toBeInTheDocument();
  });

  it("shows a generic error state for any other failure", () => {
    state.error = new Error("boom");
    render(<RegistryCredentialsPanel />);
    expect(
      screen.getByText("Couldn't load registry credentials"),
    ).toBeInTheDocument();
  });
});

// w1/222: Render's Container Registry Credentials table (WorkspaceSettings
// chunk): Name, Registry, Created by, Created, Updated, then an overflow menu;
// sorted by Updated, newest first.
describe("RegistryCredentialsPanel — Render's columns (w1/222)", () => {
  it("reads Name, Registry, Created by, Created, Updated, then the actions", () => {
    state.credentials = [cred()];
    render(<RegistryCredentialsPanel />);
    expect(columnHeaders()).toEqual([
      expect.stringMatching(/^Name/),
      "Registry",
      "Created by",
      "Created",
      "Updated",
      "Actions",
    ]);
    const cols = table().querySelectorAll("col");
    expect([...cols].map((col) => col.className)).toEqual([
      "",
      "w-30",
      "w-[180px]",
      "w-24",
      "w-24",
      "w-12",
    ]);
    expect(table()).toHaveClass("table-fixed");
  });

  it("names the registry, or a self-hosted registry's host, and shows no username or expiry", () => {
    state.credentials = [
      cred({
        id: "rgc-1",
        name: "GAR",
        registry: "GOOGLE_ARTIFACT",
        host: "us-docker.pkg.dev",
        username: "_json_key",
        status: "expired",
        expiresAt: "2020-01-01T00:00:00Z",
      }),
      cred({
        id: "rgc-2",
        name: "On premises",
        registry: null,
        host: "registry.example.com:5000",
      }),
    ];
    render(<RegistryCredentialsPanel />);
    const rows = within(table()).getAllByRole("row").slice(1);
    const registryOf = (name: string) => {
      const row = rows.find((r) => r.textContent?.includes(name))!;
      return within(row).getAllByRole("cell")[1].textContent;
    };
    expect(registryOf("GAR")).toBe("Google Artifact");
    expect(registryOf("On premises")).toBe("registry.example.com:5000");
    expect(screen.queryByText("_json_key")).not.toBeInTheDocument();
    expect(screen.queryByText("us-docker.pkg.dev")).not.toBeInTheDocument();
    expect(screen.queryByText(/expire/i)).not.toBeInTheDocument();
  });

  it("cuts a long name short on one line, with the whole name as its title", () => {
    const name = "ghcr-production-pull-credential-for-the-platform-team";
    state.credentials = [cred({ name })];
    render(<RegistryCredentialsPanel />);
    const cell = within(table()).getAllByRole("cell")[0];
    expect(cell).toHaveClass("truncate");
    expect(cell).toHaveAttribute("title", name);
  });

  it("shows when each credential was created and last updated", () => {
    vi.useFakeTimers({ now: new Date("2026-12-06T12:00:00Z") });
    try {
      state.credentials = [
        cred({
          createdAt: "2026-11-26T12:00:00Z",
          updatedAt: "2026-12-06T09:00:00Z",
        }),
        cred({ id: "rgc-2", name: "Never updated", updatedAt: null }),
      ];
      render(<RegistryCredentialsPanel />);
      const [first, second] = within(table()).getAllByRole("row").slice(1);
      const cells = within(first).getAllByRole("cell");
      expect(cells[3]).toHaveTextContent("10d");
      expect(cells[4]).toHaveTextContent("3h");
      expect(within(second).getAllByRole("cell")[4]).toHaveTextContent("—");
    } finally {
      vi.useRealTimers();
    }
  });

  it("sorts by Updated, newest first, then by the header chosen", async () => {
    state.credentials = [
      cred({ id: "rgc-1", name: "b-old", updatedAt: "2026-01-01T00:00:00Z" }),
      cred({ id: "rgc-2", name: "c-new", updatedAt: "2026-03-01T00:00:00Z" }),
      cred({ id: "rgc-3", name: "a-mid", updatedAt: "2026-02-01T00:00:00Z" }),
    ];
    const user = userEvent.setup();
    render(<RegistryCredentialsPanel />);
    expect(names()).toEqual(["c-new", "a-mid", "b-old"]);
    const updated = within(table()).getByRole("columnheader", {
      name: "Updated",
    });
    expect(updated).toHaveAttribute("aria-sort", "descending");

    await user.click(within(table()).getByRole("button", { name: /^Name/ }));
    expect(names()).toEqual(["a-mid", "b-old", "c-new"]);
    expect(
      within(table()).getByRole("columnheader", { name: /^Name/ }),
    ).toHaveAttribute("aria-sort", "ascending");
    expect(updated).toHaveAttribute("aria-sort", "none");

    await user.click(within(table()).getByRole("button", { name: /^Name/ }));
    expect(names()).toEqual(["c-new", "b-old", "a-mid"]);
  });
});

// w1/222: the row's actions sit in Render's overflow menu: bex's Edit, then
// Render's Remove, which asks in Render's Remove Credential dialog.
describe("RegistryCredentialsPanel — overflow menu (w1/222)", () => {
  async function openMenu(name = "GHCR prod") {
    const user = userEvent.setup();
    render(<RegistryCredentialsPanel />);
    await user.click(
      within(table()).getByRole("button", { name: `Actions for ${name}` }),
    );
    return user;
  }

  it("offers Edit, then Remove", async () => {
    state.credentials = [cred()];
    await openMenu();
    expect(
      screen.getAllByRole("menuitem").map((item) => item.textContent),
    ).toEqual(["Edit", "Remove"]);
  });

  it("opens the Edit dialog for the row's credential", async () => {
    state.credentials = [cred()];
    const user = await openMenu();
    await user.click(screen.getByRole("menuitem", { name: "Edit" }));
    const dialog = screen.getByRole("dialog", { name: "Edit GHCR prod" });
    await user.click(
      within(dialog).getByRole("button", { name: "Close edit" }),
    );
    expect(
      screen.queryByRole("dialog", { name: "Edit GHCR prod" }),
    ).not.toBeInTheDocument();
  });

  it("asks in Render's words before removing", async () => {
    state.credentials = [cred()];
    const user = await openMenu();
    await user.click(screen.getByRole("menuitem", { name: "Remove" }));
    const dialog = await screen.findByRole("alertdialog", {
      name: "Remove Credential",
    });
    expect(dialog).toHaveTextContent(
      "Are you sure you want to remove GHCR prod from your registry credentials?",
    );
    expect(within(dialog).getByText("GHCR prod").tagName).toBe("CODE");
    expect(dialog).toHaveTextContent(
      "You will no longer be able to use it to access private images. This action cannot be undone.",
    );
    expect(
      within(dialog)
        .getAllByRole("button")
        .map((b) => b.textContent),
    ).toEqual(["Cancel", "Remove Credential"]);
    expect(remove).not.toHaveBeenCalled();
  });

  // The menu item that opened the dialog is gone when it closes, so the focus
  // goes back to the row's menu button instead of the page.
  it("gives the focus back to the row's menu button when the dialog is cancelled", async () => {
    state.credentials = [cred()];
    const user = await openMenu();
    await user.click(screen.getByRole("menuitem", { name: "Remove" }));
    const dialog = await screen.findByRole("alertdialog");
    await user.click(within(dialog).getByRole("button", { name: "Cancel" }));
    await waitFor(() =>
      expect(
        within(table()).getByRole("button", { name: "Actions for GHCR prod" }),
      ).toHaveFocus(),
    );
  });

  it("removes the credential, refetches the list and closes", async () => {
    state.credentials = [cred()];
    remove.mockResolvedValue(null);
    const user = await openMenu();
    await user.click(screen.getByRole("menuitem", { name: "Remove" }));
    const dialog = await screen.findByRole("alertdialog");
    await user.click(
      within(dialog).getByRole("button", { name: "Remove Credential" }),
    );
    expect(remove).toHaveBeenCalledWith("rgc-1", "GHCR prod");
    expect(refetch).toHaveBeenCalled();
    expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
  });

  it("keeps a refused removal in its dialog, with the reason, and does not refetch", async () => {
    state.credentials = [cred()];
    remove.mockResolvedValue(
      'registry credential "rgc-1" is still used by service "web"; remove it from the service first',
    );
    const user = await openMenu();
    await user.click(screen.getByRole("menuitem", { name: "Remove" }));
    const dialog = await screen.findByRole("alertdialog");
    await user.click(
      within(dialog).getByRole("button", { name: "Remove Credential" }),
    );
    expect(await within(dialog).findByRole("alert")).toHaveTextContent(
      "is still used by service",
    );
    expect(screen.getByRole("alertdialog")).toBe(dialog);
    expect(refetch).not.toHaveBeenCalled();
  });

  it("validates and moves existing bindings before removing the credential", async () => {
    state.credentials = [cred(), cred({ id: "rgc-2", name: "Replacement" })];
    boundServices = [
      { id: "srv-1", name: "web" },
      { id: "srv-2", name: "worker" },
    ];
    validate.mockResolvedValue({ valid: true });
    moveBindings.mockResolvedValue(true);
    remove.mockResolvedValue(null);
    const user = await openMenu();
    await user.click(screen.getByRole("menuitem", { name: "Remove" }));
    const dialog = within(await screen.findByRole("alertdialog"));
    await user.selectOptions(
      dialog.getByLabelText("Replacement credential"),
      "rgc-2",
    );
    await user.click(
      dialog.getByRole("button", { name: "Validate replacement" }),
    );
    expect(validate).toHaveBeenCalledWith("rgc-2");
    expect(remove).not.toHaveBeenCalled();
    await user.click(
      dialog.getByRole("button", { name: "Replace and remove" }),
    );
    expect(moveBindings).toHaveBeenCalledWith("rgc-2");
    expect(moveBindings.mock.invocationCallOrder[0]).toBeLessThan(
      remove.mock.invocationCallOrder[0],
    );
    expect(remove).toHaveBeenCalledWith("rgc-1", "GHCR prod", 2);
  });

  // w27/m1136: two credentials without a host are not each other's
  // replacement unless they are for one registry, as bex-api checks.
  it("offers a credential without a host only its own registry's others", async () => {
    const ecr = { registry: "AWS_ECR" as const, host: "" };
    state.credentials = [
      cred({ ...ecr, name: "ECR" }),
      cred({ ...ecr, id: "rgc-2", name: "ECR next" }),
      cred({
        ...ecr,
        id: "rgc-3",
        name: "ECR east",
        host: "123456789012.dkr.ecr.us-east-1.amazonaws.com",
      }),
      cred({
        id: "rgc-4",
        name: "Google",
        registry: "GOOGLE_ARTIFACT",
        host: "",
      }),
      cred({ id: "rgc-5", name: "GitHub" }),
    ];
    boundServices = [{ id: "srv-1", name: "web" }];
    validate.mockResolvedValue({ valid: true });
    const user = await openMenu("ECR");
    await user.click(screen.getByRole("menuitem", { name: "Remove" }));
    const dialog = within(await screen.findByRole("alertdialog"));
    const choice = dialog.getByLabelText("Replacement credential");
    expect(
      within(choice)
        .getAllByRole("option")
        .map((option) => option.textContent),
    ).toEqual([
      "Select a credential",
      "ECR next",
      "ECR east",
      "Add a new credential",
    ]);

    await user.selectOptions(choice, "Add a new credential");
    await user.type(dialog.getByLabelText("Username"), "123456789012");
    await user.type(
      dialog.getByLabelText("Personal Access Token"),
      "test-token",
    );
    await user.click(
      dialog.getByRole("button", { name: "Validate replacement" }),
    );
    expect(validate).toHaveBeenCalledWith(
      expect.objectContaining({ registryType: "AWS_ECR", host: "" }),
    );
    // Unnamed, it is called what bex-api will call it.
    expect(dialog.getByText("AWS ECR")).toBeInTheDocument();
  });

  it("reuses a newly saved replacement when moving the bindings must be retried", async () => {
    state.credentials = [cred()];
    boundServices = [{ id: "srv-1", name: "web" }];
    validate.mockResolvedValueOnce({
      valid: false,
      invalidServices: boundServices,
    });
    validate.mockResolvedValueOnce({ valid: true });
    createReplacement.mockResolvedValue("rgc-2");
    moveBindings.mockRejectedValueOnce(new Error("Interrupted"));
    moveBindings.mockResolvedValueOnce(true);
    remove.mockResolvedValue(null);
    const user = await openMenu();
    await user.click(screen.getByRole("menuitem", { name: "Remove" }));
    const dialog = within(await screen.findByRole("alertdialog"));
    await user.type(dialog.getByLabelText("Username"), "replacement");
    await user.type(
      dialog.getByLabelText("Personal Access Token"),
      "test-token",
    );
    await user.click(
      dialog.getByRole("button", { name: "Validate replacement" }),
    );
    expect(await dialog.findByRole("alert")).toHaveTextContent("web");
    expect(createReplacement).not.toHaveBeenCalled();
    await user.click(
      dialog.getByRole("button", { name: "Validate replacement" }),
    );
    await user.click(
      dialog.getByRole("button", { name: "Replace and remove" }),
    );
    expect(remove).not.toHaveBeenCalled();
    await user.click(
      dialog.getByRole("button", { name: "Replace and remove" }),
    );
    expect(createReplacement).toHaveBeenCalledTimes(1);
    expect(moveBindings.mock.calls).toEqual([["rgc-2"], ["rgc-2"]]);
    expect(remove).toHaveBeenCalledWith("rgc-1", "GHCR prod", 1);
  });
});

// w1/222: below 640 px of card (a phone), Render's DataTable stacks: the name
// over the menu, then each other column as a label and its value. Both lists
// are in the markup and a container query shows one, so nothing moves after
// the page mounts.
describe("RegistryCredentialsPanel — stacked list (w1/222)", () => {
  it("is the table's alternative, chosen by the card's width", () => {
    state.credentials = [cred()];
    render(<RegistryCredentialsPanel />);
    expect(table().closest(".hidden")).toHaveClass("@min-[640px]:block");
    expect(stacked()).toHaveClass("@min-[640px]:hidden");
    expect(stacked().parentElement).toHaveClass("@container");
  });

  it("lists each credential's name, menu and fields, in the table's order", () => {
    state.credentials = [
      cred({
        id: "rgc-1",
        name: "older",
        updatedAt: "2026-01-01T00:00:00Z",
        createdByEmail: "ada@example.com",
      }),
      cred({ id: "rgc-2", name: "newer", updatedAt: "2026-02-01T00:00:00Z" }),
    ];
    render(<RegistryCredentialsPanel />);
    const items = within(stacked()).getAllByRole("listitem");
    expect(items.map((item) => item.querySelector("p")?.textContent)).toEqual([
      "newer",
      "older",
    ]);
    const older = items[1];
    expect(
      within(older).getByRole("button", { name: "Actions for older" }),
    ).toBeInTheDocument();
    expect(
      [...older.querySelectorAll("dt")].map((dt) => dt.textContent),
    ).toEqual(["Registry", "Created by", "Created", "Updated"]);
    expect(
      [...older.querySelectorAll("dd")].map((dd) => dd.textContent),
    ).toEqual([
      "GitHub",
      // The monogram's letter, then the email.
      expect.stringContaining("ada@example.com"),
      "—",
      expect.any(String),
    ]);
  });

  it("sorts by name from its header", async () => {
    state.credentials = [
      cred({ id: "rgc-1", name: "b", updatedAt: "2026-02-01T00:00:00Z" }),
      cred({ id: "rgc-2", name: "a", updatedAt: "2026-01-01T00:00:00Z" }),
    ];
    const user = userEvent.setup();
    render(<RegistryCredentialsPanel />);
    const order = () =>
      within(stacked())
        .getAllByRole("listitem")
        .map((item) => item.querySelector("p")?.textContent);
    expect(order()).toEqual(["b", "a"]);
    await user.click(within(stacked()).getByRole("button", { name: /^Name/ }));
    expect(order()).toEqual(["a", "b"]);
  });
});

// w1/m756: Render's "Created by" column, before Created: the creator's avatar
// at 20 px and their email, cut short in a 180 px column; the image is the
// member's upload, else their Gravatar, else their monogram; no person known
// reads "—".
describe("RegistryCredentialsPanel — Created by (w1/m756)", () => {
  function createdByCell() {
    const header = within(table()).getByRole("columnheader", {
      name: "Created by",
    });
    const headers = within(header.closest("tr")!).getAllByRole("columnheader");
    const column = headers.indexOf(header);
    const row = within(table()).getAllByRole("row")[1];
    return { cell: within(row).getAllByRole("cell")[column] };
  }

  it("shows the creator's upload and email", () => {
    uploads["ada@example.com"] = "/v1/avatars/a1";
    state.credentials = [cred({ createdByEmail: "ada@example.com" })];
    render(<RegistryCredentialsPanel />);
    const { cell } = createdByCell();
    expect(cell).toHaveTextContent("ada@example.com");
    expect(
      within(cell).getByRole("img", {
        name: "User-uploaded Avatar for ada@example.com",
      }),
    ).toHaveClass("size-5");
    expect(within(cell).getByTitle("ada@example.com")).toHaveClass("truncate");
    expect(gravatar.probes).toEqual([]);
  });

  it("shows a former member's Gravatar: no upload from the roster", async () => {
    gravatar.answer(true);
    state.credentials = [cred({ createdByEmail: "bob@example.com" })];
    render(<RegistryCredentialsPanel />);
    const { cell } = createdByCell();
    expect(
      await within(cell).findByRole("img", {
        name: "Gravatar for bob@example.com",
      }),
    ).toBeInTheDocument();
  });

  it("shows the monogram when the creator has neither", async () => {
    state.credentials = [cred({ createdByEmail: "bob@example.com" })];
    render(<RegistryCredentialsPanel />);
    const { cell } = createdByCell();
    await act(async () => {});
    expect(cell.querySelector('[data-slot="monogram"]')).toHaveTextContent("B");
  });

  it("reads an em dash, with no avatar and no Gravatar request, when no person is known", async () => {
    state.credentials = [cred({ createdByEmail: null })];
    render(<RegistryCredentialsPanel />);
    const { cell } = createdByCell();
    await act(async () => {});
    expect(cell).toHaveTextContent("—");
    expect(cell.querySelector("img, [data-slot='monogram']")).toBeNull();
    expect(gravatar.probes).toEqual([]);
  });
});

// w4/857: Render's DataTable puts the row count beside its first header, in a
// small badge a screen reader reads as "N total rows".
describe("RegistryCredentialsPanel — row count (w4/857)", () => {
  it("counts the rows beside Name, in the table and the stacked list", () => {
    state.credentials = [
      cred({ id: "rgc-1", name: "a" }),
      cred({ id: "rgc-2", name: "b" }),
      cred({ id: "rgc-3", name: "c" }),
    ];
    render(<RegistryCredentialsPanel />);
    for (const list of [table(), stacked()]) {
      expect(
        within(list).getByTestId("registry-credentials-row-count"),
      ).toHaveTextContent(/^3$/);
      expect(
        within(list).getByRole("button", { name: "Name 3 total rows" }),
      ).toBeInTheDocument();
    }
    expect(
      within(table()).getByRole("columnheader", { name: "Name 3 total rows" }),
    ).toHaveAttribute("aria-sort", "none");
  });

  it("says one row in the singular", () => {
    state.credentials = [cred()];
    render(<RegistryCredentialsPanel />);
    expect(
      within(table()).getByRole("button", { name: "Name 1 total row" }),
    ).toBeInTheDocument();
  });
});

// w4/857: Render's Registry cell draws the registry's icon before its label
// (its GitRepoURL and RegistryIcon chunks), and its generic registry box for a
// registry its enum cannot name.
describe("RegistryCredentialsPanel — registry icons (w4/857)", () => {
  it("draws each registry's mark before its label", () => {
    state.credentials = [
      cred({ id: "rgc-1", name: "gh", registry: "GITHUB", host: "ghcr.io" }),
      cred({
        id: "rgc-2",
        name: "gl",
        registry: "GITLAB",
        host: "registry.gitlab.com",
      }),
      cred({ id: "rgc-3", name: "hub", registry: "DOCKER", host: "docker.io" }),
      cred({
        id: "rgc-4",
        name: "gar",
        registry: "GOOGLE_ARTIFACT",
        host: "us-docker.pkg.dev",
      }),
      cred({
        id: "rgc-5",
        name: "ecr",
        registry: "AWS_ECR",
        host: "123456789012.dkr.ecr.us-east-1.amazonaws.com",
      }),
      cred({
        id: "rgc-6",
        name: "own",
        registry: null,
        host: "registry.example.com:5000",
      }),
    ];
    render(<RegistryCredentialsPanel />);
    const registryCell = (name: string) => {
      const row = within(table())
        .getAllByRole("row")
        .find(
          (r) => within(r).queryAllByRole("cell")[0]?.textContent === name,
        )!;
      return within(row).getAllByRole("cell")[1];
    };
    const cells = {
      gh: ["GITHUB", "GitHub"],
      gl: ["GITLAB", "GitLab"],
      hub: ["DOCKER", "Docker"],
      gar: ["GOOGLE_ARTIFACT", "Google Artifact"],
      ecr: ["AWS_ECR", "AWS ECR"],
      own: ["generic", "registry.example.com:5000"],
    };
    for (const [name, [icon, label]] of Object.entries(cells)) {
      const cell = registryCell(name);
      const mark = cell.querySelector("[data-registry-icon]");
      expect(mark).toHaveAttribute("data-registry-icon", icon);
      expect(mark).toHaveAttribute("aria-hidden", "true");
      expect(cell).toHaveTextContent(label);
      // The mark comes first, then the label cut short with its whole text.
      expect(
        mark!.compareDocumentPosition(within(cell).getByTitle(label)) &
          Node.DOCUMENT_POSITION_FOLLOWING,
      ).toBeTruthy();
    }
  });

  it("gives each AWS ECR mark its own gradient", () => {
    state.credentials = [
      cred({ id: "rgc-1", name: "one", registry: "AWS_ECR" }),
      cred({ id: "rgc-2", name: "two", registry: "AWS_ECR" }),
    ];
    render(<RegistryCredentialsPanel />);
    const ids = [...document.querySelectorAll("linearGradient")].map(
      (gradient) => gradient.id,
    );
    expect(ids.length).toBe(4);
    expect(new Set(ids).size).toBe(4);
  });
});

// w4/857: Render leaves Created by out where the signed-in user owns the
// workspace (its WorkspaceSettings chunk: hideCreatedByColumn), and its table
// then stacks at a narrower width.
describe("RegistryCredentialsPanel — personal workspace (w4/857)", () => {
  it("leaves Created by out of the viewer's personal workspace", () => {
    personalWorkspace.personal = true;
    state.credentials = [cred({ createdByEmail: "ada@example.com" })];
    render(<RegistryCredentialsPanel />);
    expect(columnHeaders()).toEqual([
      expect.stringMatching(/^Name/),
      "Registry",
      "Created",
      "Updated",
      "Actions",
    ]);
    expect(
      [...table().querySelectorAll("col")].map((col) => col.className),
    ).toEqual(["", "w-30", "w-24", "w-24", "w-12"]);
    expect(within(table()).getAllByRole("cell")).toHaveLength(5);
    const item = within(stacked()).getByRole("listitem");
    expect(
      [...item.querySelectorAll("dt")].map((dt) => dt.textContent),
    ).toEqual(["Registry", "Created", "Updated"]);
    expect(screen.queryByText("ada@example.com")).not.toBeInTheDocument();
    expect(table().closest(".hidden")).toHaveClass("@min-[460px]:block");
    expect(stacked()).toHaveClass("@min-[460px]:hidden");
  });

  it("shows Created by in every other workspace", () => {
    state.credentials = [cred({ createdByEmail: "ada@example.com" })];
    render(<RegistryCredentialsPanel />);
    expect(columnHeaders()).toContain("Created by");
    expect(within(table()).getByText("ada@example.com")).toBeInTheDocument();
    expect(table().closest(".hidden")).toHaveClass("@min-[640px]:block");
  });

  it("keeps the loading frame until the roster says whether Created by is drawn", () => {
    personalWorkspace.loading = true;
    state.credentials = [cred()];
    render(<RegistryCredentialsPanel />);
    expect(
      screen.getByTestId("registry-credentials-loading-frame"),
    ).toBeInTheDocument();
    expect(screen.queryByRole("table")).not.toBeInTheDocument();
  });

  it("shows the empty state without waiting for the roster", () => {
    personalWorkspace.loading = true;
    render(<RegistryCredentialsPanel />);
    expect(screen.getByText("No registry credentials")).toBeInTheDocument();
  });
});
