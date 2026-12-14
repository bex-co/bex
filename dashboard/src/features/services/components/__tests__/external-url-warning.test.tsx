import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { loadSavedValue, replaceSavedValue } from "@/test/env-draft";
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { mockCapabilities } from "@/test/mocks/capabilities";
import {
  ExternalUrlDatabasesDocument,
  ExternalUrlKeyValuesDocument,
} from "@/graphql/definitions";
import type { ExternalUrlScope } from "@/features/services/lib/external-url";

// w1/m699: Render's External URL warning in the service's Environment editor.
// Every credential and host here is fake.

const save = vi.fn();
const revealEnv = vi.fn();
const toastError = vi.fn();
let envKeys: Array<{ id: string; key: string; managedBy?: string | null }> = [];
let fileNames: Array<{ id: string; name: string }> = [];

vi.mock("sonner", () => ({
  toast: {
    success: vi.fn(),
    error: (...a: unknown[]) => toastError(...a),
    warning: vi.fn(),
  },
}));
vi.mock("@/features/services/hooks/use-env-vars", () => ({
  useEnvVarKeys: () => ({
    keys: envKeys,
    loading: false,
    error: undefined,
    refetch: vi.fn(),
  }),
  useRevealEnvVar: () => revealEnv,
}));
vi.mock("@/features/services/hooks/use-secret-files", () => ({
  useSecretFileNames: () => ({
    names: fileNames,
    loading: false,
    error: undefined,
    refetch: vi.fn(),
  }),
  useRevealSecretFile: () => vi.fn(),
}));
vi.mock("@/features/services/hooks/use-environment-draft-save", () => ({
  useEnvironmentDraftSave: () => ({ save, saving: false }),
}));

// The datastore lists bex-api answers the workspace's member: what each test
// puts here, or a refusal.
type ListAnswer = { data?: unknown; error?: Error };
let databasesAnswer: ListAnswer = {};
let keyValuesAnswer: ListAnswer = {};
const useQuery = vi.fn(
  (document: unknown, options: { skip?: boolean; variables?: unknown }) => {
    if (options.skip) return { data: undefined, loading: false };
    const answer =
      document === ExternalUrlDatabasesDocument
        ? databasesAnswer
        : document === ExternalUrlKeyValuesDocument
          ? keyValuesAnswer
          : {};
    return { loading: false, ...answer };
  },
);
vi.mock("@apollo/client/react", () => ({
  useQuery: (document: unknown, options: { skip?: boolean }) =>
    useQuery(document, options),
}));

import { ServiceEnvironmentEditor } from "../service-environment-editor";

const DB = "dpg-d0aaaaaaaaaaaaaaaaaa";
const KV = "red-d0bbbbbbbbbbbbbbbbbb";
const SCOPE: ExternalUrlScope = { ownerId: "tea-own", region: "oregon" };
const PG_EXTERNAL = `postgresql://app_user:pw@${DB}.db.bex.test:5432/app?sslmode=verify-full`;
const PG_INTERNAL = `postgresql://app_user:pw@${DB}-rw.ns-own.svc:5432/app`;
const KV_EXTERNAL = `rediss://${KV}:pw@${KV}.kv.bex.test:6379`;

const database = {
  __typename: "Database",
  id: DB,
  ownerId: "tea-own",
  region: "oregon",
  externalUrlHost: `${DB}.db.bex.test`,
  externalPoolHost: null,
  internalHost: `${DB}-rw.ns-own.svc`,
  internalPoolHost: null,
  readReplicas: [],
};
const keyValue = {
  __typename: "KeyValue",
  id: KV,
  ownerId: "tea-own",
  region: "oregon",
  externalUrlHost: `${KV}.kv.bex.test`,
  internalAuth: true,
  // The operator clears the cutover bit while internal auth is on.
  internalAuthOptional: false,
};

function renderEditor(scope: ExternalUrlScope | null = SCOPE) {
  const root = createRootRoute();
  const route = createRoute({
    getParentRoute: () => root,
    path: "/",
    component: () => (
      <ServiceEnvironmentEditor
        serviceId="web"
        // An image-backed web service: "Save and deploy" leads (w1/m700).
        service={{
          type: "web_service",
          repo: null,
          imagePath: "docker.io/acme/web:1",
          buildSourceId: null,
          autoDeploy: null,
          suspended: false,
        }}
        externalUrlScope={scope ?? undefined}
      />
    ),
  });
  const router = createRouter({
    routeTree: root.addChildren([route]),
    history: createMemoryHistory({ initialEntries: ["/"] }),
    context: { client: {} as never, session: null },
  });
  return render(<RouterProvider router={router} />);
}

const WARNING = /This variable references an External URL/;

async function editAndPaste(
  user: ReturnType<typeof userEvent.setup>,
  value: string,
  index = 0,
) {
  await user.click(await screen.findByRole("button", { name: "Edit" }));
  const input = screen.getAllByRole("textbox", { name: /Value for / })[index];
  await loadSavedValue(user, input);
  await user.clear(input);
  await user.paste(value);
  return input;
}

beforeEach(() => {
  vi.mocked(useCapabilities).mockReturnValue(mockCapabilities());
  envKeys = [
    { id: "DATABASE_URL", key: "DATABASE_URL", managedBy: "" },
    { id: "OTHER", key: "OTHER", managedBy: "" },
  ];
  fileNames = [];
  databasesAnswer = { data: { databases: [database] } };
  keyValuesAnswer = { data: { keyValues: [keyValue] } };
  useQuery.mockClear();
  revealEnv.mockReset().mockImplementation(async (key: string) => `${key}-v1`);
  save.mockReset().mockResolvedValue({
    envVarKeys: [],
    secretFileNames: [],
    rolledOut: false,
  });
  toastError.mockReset();
});

describe("External URL warning", () => {
  it("warns under a row holding the External URL of a Postgres of the service's workspace, and Update puts the Internal URL in that row's draft only", async () => {
    const user = userEvent.setup();
    renderEditor();
    const input = await editAndPaste(user, PG_EXTERNAL);
    const other = screen.getAllByRole("textbox", { name: /Value for / })[1];
    await replaceSavedValue(user, other, "unchanged");

    expect(await screen.findByText(WARNING)).toBeInTheDocument();
    expect(
      screen.getByRole("link", { name: "services outside" }),
    ).toHaveAttribute(
      "href",
      "https://bex.co/docs/platform/postgres#restrict-access-and-manage-capacity",
    );
    // The workspace's own list, and only the Postgres one.
    expect(useQuery).toHaveBeenCalledWith(
      ExternalUrlDatabasesDocument,
      expect.objectContaining({
        variables: { ownerId: "tea-own" },
        skip: false,
      }),
    );
    expect(
      useQuery.mock.calls.some(
        ([doc, options]) =>
          doc === ExternalUrlKeyValuesDocument && !options.skip,
      ),
    ).toBe(false);

    await user.click(screen.getByRole("button", { name: "Use Internal URL" }));
    const dialog = await screen.findByRole("dialog", { name: "Review fix" });
    const change = within(dialog).getByRole("group", {
      name: "Configuration change",
    });
    expect(within(change).getByText(PG_EXTERNAL)).toBeInTheDocument();
    expect(within(change).getByText(PG_INTERNAL)).toBeInTheDocument();
    expect(within(change).getAllByText("DATABASE_URL")).toHaveLength(2);

    await user.click(within(dialog).getByRole("button", { name: "Update" }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(input).toHaveValue(PG_INTERNAL);
    expect(other).toHaveValue("unchanged");
    // The value now holds no External URL.
    expect(screen.queryByText(WARNING)).toBeNull();

    // Nothing is written until the editor's own Save.
    expect(save).not.toHaveBeenCalled();
    await user.click(screen.getByRole("button", { name: "Save and deploy" }));
    await waitFor(() =>
      expect(save).toHaveBeenCalledWith(
        "web",
        {
          envVars: [
            { key: "DATABASE_URL", value: PG_INTERNAL },
            { key: "OTHER", value: "unchanged" },
          ],
          secretFiles: [],
        },
        "deploy",
      ),
    );
  });

  it("changes nothing on Cancel", async () => {
    const user = userEvent.setup();
    renderEditor();
    const input = await editAndPaste(user, PG_EXTERNAL);
    await user.click(
      await screen.findByRole("button", { name: "Use Internal URL" }),
    );
    const dialog = await screen.findByRole("dialog", { name: "Review fix" });
    await user.click(within(dialog).getByRole("button", { name: "Cancel" }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(input).toHaveValue(PG_EXTERNAL);
    expect(screen.getByText(WARNING)).toBeInTheDocument();
    expect(save).not.toHaveBeenCalled();
  });

  it("keeps a Key Value's credentials while its internal auth is on", async () => {
    const user = userEvent.setup();
    renderEditor();
    const input = await editAndPaste(user, KV_EXTERNAL);
    expect(
      await screen.findByRole("link", { name: "services outside" }),
    ).toHaveAttribute(
      "href",
      "https://bex.co/docs/platform/key-value#access-storage-and-lifecycle",
    );
    await user.click(screen.getByRole("button", { name: "Use Internal URL" }));
    const dialog = await screen.findByRole("dialog", { name: "Review fix" });
    await user.click(within(dialog).getByRole("button", { name: "Update" }));
    expect(input).toHaveValue(`redis://${KV}:pw@${KV}:6379`);
  });

  it("shows nothing for a datastore the member's workspace list does not carry, or a refused read", async () => {
    const user = userEvent.setup();
    // Another workspace's, or one the member may not read: bex-api's list
    // of the service's workspace leaves it out.
    databasesAnswer = { data: { databases: [] } };
    renderEditor();
    await editAndPaste(user, PG_EXTERNAL);
    await waitFor(() =>
      expect(useQuery).toHaveBeenCalledWith(
        ExternalUrlDatabasesDocument,
        expect.objectContaining({ skip: false }),
      ),
    );
    expect(screen.queryByText(WARNING)).toBeNull();
    expect(
      screen.queryByRole("button", { name: "Use Internal URL" }),
    ).toBeNull();

    // A refused read shows nothing either, and says nothing.
    databasesAnswer = { error: new Error("forbidden") };
    await user.type(
      screen.getAllByRole("textbox", { name: /Value for / })[0],
      " ",
    );
    await waitFor(() => expect(useQuery).toHaveBeenCalled());
    expect(screen.queryByText(WARNING)).toBeNull();
    expect(toastError).not.toHaveBeenCalled();
    // The hosts it might have named appear nowhere.
    expect(document.body.textContent).not.toContain("ns-own.svc");
  });

  it("warns for a datastore of the workspace whatever region it and the service name (w10/066)", async () => {
    // A service created since w10/m1020 reads back frankfurt, a Postgres
    // created before reads back oregon, and one private network joins them
    // (ADR128 D5).
    const user = userEvent.setup();
    renderEditor({ ownerId: "tea-own", region: "frankfurt" });
    await editAndPaste(user, PG_EXTERNAL);
    expect(await screen.findByText(WARNING)).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Use Internal URL" }));
    const dialog = await screen.findByRole("dialog", { name: "Review fix" });
    expect(within(dialog).getByText(PG_INTERNAL)).toBeInTheDocument();
  });

  it("reads nothing and shows nothing in an editor with no service scope, as an environment group's or a static site's", async () => {
    const user = userEvent.setup();
    renderEditor(null);
    await editAndPaste(user, PG_EXTERNAL);
    expect(screen.queryByText(WARNING)).toBeNull();
    expect(useQuery).not.toHaveBeenCalled();
  });

  it("shows nothing in the read view, on a row being deleted, on a row with no key, or on a secret file", async () => {
    const user = userEvent.setup();
    renderEditor();
    // The read view holds no value to check.
    expect(await screen.findByRole("button", { name: "Edit" })).toBeVisible();
    expect(screen.queryByText(WARNING)).toBeNull();

    const input = await editAndPaste(user, PG_EXTERNAL);
    expect(await screen.findByText(WARNING)).toBeInTheDocument();
    // Staged for deletion: the row is struck through, with no warning.
    await user.click(
      screen.getByRole("button", { name: "Delete DATABASE_URL" }),
    );
    expect(screen.queryByText(WARNING)).toBeNull();
    await user.click(screen.getByRole("button", { name: "Undo" }));
    expect(await screen.findByText(WARNING)).toBeInTheDocument();
    expect(input).not.toBeInTheDocument();

    // A row with no key.
    await user.click(screen.getByRole("button", { name: "Add variable" }));
    const values = screen.getAllByRole("textbox", { name: /Value/ });
    await user.click(values[values.length - 1]);
    await user.paste(PG_EXTERNAL);
    expect(screen.getAllByText(WARNING)).toHaveLength(1);

    // A secret file whose contents are the URL.
    await user.click(screen.getByRole("button", { name: "Add secret file" }));
    const name = screen.getAllByRole("textbox", { name: "File name" }).at(-1)!;
    await user.type(name, "db.txt");
    await user.click(
      screen.getByRole("button", { name: "Edit contents of db.txt" }),
    );
    const contentDialog = await screen.findByRole("dialog");
    await user.click(within(contentDialog).getByRole("textbox"));
    await user.paste(PG_EXTERNAL);
    expect(screen.getAllByText(WARNING)).toHaveLength(1);
  });

  it("withdraws the warning from a draft frozen when the member may no longer change the variables", async () => {
    const user = userEvent.setup();
    renderEditor();
    const input = await editAndPaste(user, PG_EXTERNAL);
    expect(await screen.findByText(WARNING)).toBeInTheDocument();

    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "CONTRIBUTOR", canCreate: false }),
    );
    // The input event schedules the render that sees the refusal.
    await user.type(input, "x");
    expect(input).toBeDisabled();
    expect(screen.queryByText(WARNING)).toBeNull();
    expect(
      screen.queryByRole("button", { name: "Use Internal URL" }),
    ).toBeNull();
  });
});

// w1/207: Render's editor loads a saved value into its row on Show, or on
// focusing the row's key or its masked value, and then checks it. bex loads it
// through the same audited reveal as the read view's, once per row.
describe("External URL warning on a saved value", () => {
  beforeEach(() => {
    revealEnv.mockImplementation(async (key: string) =>
      key === "DATABASE_URL" ? PG_EXTERNAL : `${key}-v1`,
    );
  });

  it("warns once Show loads the value, which stays in the row when hidden and is loaded once", async () => {
    const user = userEvent.setup();
    renderEditor();
    await user.click(await screen.findByRole("button", { name: "Edit" }));
    const input = screen.getByRole("textbox", {
      name: "Value for DATABASE_URL",
    });
    // Masked and not yet read: nothing to check.
    expect(input).toHaveValue("");
    expect(input).toHaveAttribute("readonly");
    expect(input).toHaveAttribute("placeholder", "••••••••••••");
    expect(screen.queryByText(WARNING)).toBeNull();
    expect(revealEnv).not.toHaveBeenCalled();

    await user.click(
      screen.getByRole("button", { name: "Reveal DATABASE_URL" }),
    );
    await waitFor(() => expect(input).toHaveValue(PG_EXTERNAL));
    expect(input).not.toHaveAttribute("readonly");
    expect(revealEnv).toHaveBeenCalledExactlyOnceWith("DATABASE_URL");
    expect(await screen.findByText(WARNING)).toBeInTheDocument();

    // Hide masks it and keeps it, so the warning stays; Show again reads
    // nothing more.
    await user.click(screen.getByRole("button", { name: "Hide DATABASE_URL" }));
    expect(input).toHaveValue("");
    expect(screen.getByText(WARNING)).toBeInTheDocument();
    await user.click(
      screen.getByRole("button", { name: "Reveal DATABASE_URL" }),
    );
    expect(input).toHaveValue(PG_EXTERNAL);
    expect(revealEnv).toHaveBeenCalledTimes(1);

    // Update puts the Internal URL in the row; Save sends it.
    await user.click(screen.getByRole("button", { name: "Use Internal URL" }));
    const dialog = await screen.findByRole("dialog", { name: "Review fix" });
    await user.click(within(dialog).getByRole("button", { name: "Update" }));
    expect(input).toHaveValue(PG_INTERNAL);
    expect(screen.queryByText(WARNING)).toBeNull();
    await user.click(screen.getByRole("button", { name: "Save and deploy" }));
    await waitFor(() =>
      expect(save).toHaveBeenCalledWith(
        "web",
        {
          envVars: [{ key: "DATABASE_URL", value: PG_INTERNAL }],
          secretFiles: [],
        },
        "deploy",
      ),
    );
    expect(revealEnv).toHaveBeenCalledTimes(1);
  });

  it("loads the value on focusing its key and warns while it stays masked", async () => {
    const user = userEvent.setup();
    renderEditor();
    await user.click(await screen.findByRole("button", { name: "Edit" }));
    await user.click(screen.getByDisplayValue("DATABASE_URL"));
    expect(await screen.findByText(WARNING)).toBeInTheDocument();
    expect(revealEnv).toHaveBeenCalledExactlyOnceWith("DATABASE_URL");
    const input = screen.getByRole("textbox", {
      name: "Value for DATABASE_URL",
    });
    expect(input).toHaveValue("");
    expect(input).toHaveAttribute("readonly");

    // A click on the mask shows the value already loaded.
    await user.click(input);
    expect(input).toHaveValue(PG_EXTERNAL);
    expect(revealEnv).toHaveBeenCalledTimes(1);
    // Loaded but unchanged, it is nothing to save.
    expect(
      screen.getByRole("button", { name: "Save and deploy" }),
    ).toBeDisabled();
  });

  it("loads nothing for a member who may not read values", async () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ canViewSensitive: false }),
    );
    const user = userEvent.setup();
    renderEditor();
    await user.click(await screen.findByRole("button", { name: "Edit" }));
    await user.click(screen.getByDisplayValue("DATABASE_URL"));
    const reveal = screen.getByRole("button", { name: "Reveal DATABASE_URL" });
    expect(reveal).toBeDisabled();
    // The row stays a blank to replace, as before.
    const input = screen.getByRole("textbox", {
      name: "Value for DATABASE_URL",
    });
    expect(input).not.toHaveAttribute("readonly");
    expect(input).toHaveAttribute("placeholder", "Unchanged (masked)");
    expect(revealEnv).not.toHaveBeenCalled();
    expect(screen.queryByText(WARNING)).toBeNull();
  });
});
