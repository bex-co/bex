import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { mockCapabilities } from "@/test/mocks/capabilities";
import { menuItemIcons } from "@/test/menu-icons";
import {
  DatabaseConnectionInfoDocument,
  DatastoreUrlOptionsDocument,
  KeyValueConnectionInfoDocument,
} from "@/graphql/definitions";
import type { DatastoreUrlScope } from "@/features/services/lib/datastore-url";

// w4/m1190: Render's Add variable › Datastore URL in a service's Environment
// editor. Every id, name, credential and host here is made up.

const save = vi.fn();
const toastError = vi.fn();

vi.mock("sonner", () => ({
  toast: {
    success: vi.fn(),
    error: (...a: unknown[]) => toastError(...a),
    warning: vi.fn(),
  },
}));
vi.mock("@/features/services/hooks/use-env-vars", () => ({
  useEnvVarKeys: () => ({
    keys: [],
    loading: false,
    error: undefined,
    refetch: vi.fn(),
  }),
  useRevealEnvVar: () => vi.fn(),
}));
vi.mock("@/features/services/hooks/use-secret-files", () => ({
  useSecretFileNames: () => ({
    names: [],
    loading: false,
    error: undefined,
    refetch: vi.fn(),
  }),
  useRevealSecretFile: () => vi.fn(),
}));
vi.mock("@/features/services/hooks/use-environment-draft-save", () => ({
  useEnvironmentDraftSave: () => ({ save, saving: false }),
}));

// The picker's one list read, and the audited connection-info read a choice
// makes.
let optionsAnswer: { data?: unknown; loading?: boolean } = {};
const useQuery = vi.fn((document: unknown, _options?: unknown) =>
  document === DatastoreUrlOptionsDocument
    ? { loading: false, ...optionsAnswer }
    : { data: undefined, loading: false },
);
const clientQuery = vi.fn();
vi.mock("@apollo/client/react", () => ({
  useQuery: (document: unknown, options: unknown) =>
    useQuery(document, options),
  useApolloClient: () => ({ query: clientQuery }),
}));

import { ServiceEnvironmentEditor } from "../service-environment-editor";

const SCOPE: DatastoreUrlScope = {
  ownerId: "tea-own",
  environmentId: null,
  dataCenterId: "fsn1",
};
const PG_INTERNAL = "postgresql://app:pw@dpg-orders-a:5432/orders";
const PG_EXTERNAL = "postgresql://app:pw@dpg-orders-a.db.bex.test/orders";
const REPLICA_INTERNAL = "postgresql://app:pw@dpg-orders-r1:5432/orders";
const KV_INTERNAL = "redis://red-cache:pw@red-cache:6379";
const FAR_EXTERNAL = "postgresql://app:pw@dpg-far.db.bex.test/far";

const lists = {
  databases: [
    {
      __typename: "Database",
      id: "dpg-orders",
      name: "orders",
      environmentId: "evm-stage",
      suspended: "not_suspended",
      dataCenter: { __typename: "DataCenter", id: "fsn1" },
      readReplicas: [
        {
          __typename: "ReadReplicaView",
          id: "dpg-orders-r1",
          name: "orders-r1",
        },
      ],
    },
    {
      __typename: "Database",
      id: "dpg-far",
      name: "far",
      environmentId: null,
      suspended: "not_suspended",
      dataCenter: { __typename: "DataCenter", id: "ash" },
      readReplicas: [],
    },
  ],
  keyValues: [
    {
      __typename: "KeyValue",
      id: "red-cache",
      name: "cache",
      environmentId: null,
      suspended: "not_suspended",
      dataCenter: { __typename: "DataCenter", id: "fsn1" },
    },
  ],
  projects: [{ __typename: "Project", id: "prj-shop", name: "Shop" }],
  workspaceEnvironments: [
    {
      __typename: "Environment",
      id: "evm-stage",
      projectId: "prj-shop",
      name: "Staging",
      protectedStatus: "unprotected",
      networkIsolationEnabled: false,
    },
  ],
};

function renderEditor(scope: DatastoreUrlScope | null = SCOPE) {
  const root = createRootRoute();
  const route = createRoute({
    getParentRoute: () => root,
    path: "/",
    component: () => (
      <ServiceEnvironmentEditor
        serviceId="web"
        service={{
          type: "web_service",
          repo: null,
          imagePath: "docker.io/acme/web:1",
          buildSourceId: null,
          autoDeploy: null,
          suspended: false,
        }}
        datastoreUrlScope={scope ?? undefined}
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

async function openMenu(user: ReturnType<typeof userEvent.setup>) {
  await user.click(
    await screen.findByRole("button", { name: "More ways to add a variable" }),
  );
}

async function openPicker(user: ReturnType<typeof userEvent.setup>) {
  await openMenu(user);
  await user.click(
    await screen.findByRole("menuitem", { name: "Datastore URL" }),
  );
  return screen.findByRole("dialog", { name: "Select a datastore" });
}

/** The value a draft row with this key holds. */
function rowValue(key: string) {
  return (
    screen.getByRole("textbox", { name: `Value for ${key}` }) as HTMLElement & {
      value: string;
    }
  ).value;
}

beforeEach(() => {
  vi.mocked(useCapabilities).mockReturnValue(mockCapabilities());
  optionsAnswer = { data: lists };
  useQuery.mockClear();
  clientQuery.mockReset().mockImplementation(async ({ query, variables }) => {
    if (query === KeyValueConnectionInfoDocument) {
      return {
        data: {
          keyValueConnectionInfo: {
            internalConnectionString: KV_INTERNAL,
            externalConnectionString: "rediss://red-cache:pw@kv.bex.test:6379",
          },
        },
      };
    }
    const byId: Record<string, unknown> = {
      "dpg-orders": {
        internalConnectionString: PG_INTERNAL,
        externalConnectionString: PG_EXTERNAL,
        readReplicaConnectionStrings: [
          {
            name: "orders-r1",
            internalConnectionString: REPLICA_INTERNAL,
            externalConnectionString: "postgresql://unused",
          },
        ],
      },
      "dpg-far": {
        internalConnectionString: "postgresql://app:pw@dpg-far-a:5432/far",
        externalConnectionString: FAR_EXTERNAL,
        readReplicaConnectionStrings: [],
      },
    };
    return { data: { databaseConnectionInfo: byId[variables.id] } };
  });
  save.mockReset();
  toastError.mockReset();
});

describe("Add variable › Datastore URL", () => {
  it("leads the menu on a service's editor, as Render's does", async () => {
    const user = userEvent.setup();
    renderEditor();
    await openMenu(user);
    await screen.findByRole("menuitem", { name: "Datastore URL" });
    expect(
      menuItemIcons().map(([words, icon]) => [words?.trim(), icon]),
    ).toEqual([
      ["Datastore URL", "lucide-database"],
      ["Generated secret", "lucide-sparkles"],
      ["Import from .env", "lucide-file-up"],
    ]);
  });

  // On production the picker closed again as it opened (t004, 2026-12-20):
  // opened over the still-open menu, it covered the item under the pointer,
  // whose pointer leave handed the focus back to the menu, and the picker
  // closed on losing it. jsdom does no hit testing, so the test holds the
  // order that prevents it: the menu is gone before the picker appears.
  it.each([
    [
      "a click",
      async (user: ReturnType<typeof userEvent.setup>) => {
        await openMenu(user);
        await user.click(
          await screen.findByRole("menuitem", { name: "Datastore URL" }),
        );
      },
    ],
    [
      "the keyboard",
      async (user: ReturnType<typeof userEvent.setup>) => {
        screen
          .getByRole("button", { name: "More ways to add a variable" })
          .focus();
        await user.keyboard("{Enter}");
        await waitFor(() =>
          expect(
            screen.getByRole("menuitem", { name: "Datastore URL" }),
          ).toHaveFocus(),
        );
        await user.keyboard("{Enter}");
      },
    ],
  ])(
    "opens the picker once the menu is gone when chosen with %s, and gives it the focus",
    async (_how, choose) => {
      const user = userEvent.setup();
      renderEditor();
      await screen.findByRole("button", {
        name: "More ways to add a variable",
      });
      const order: string[] = [];
      const has = (node: Node, selector: string) =>
        node instanceof Element &&
        (node.matches(selector) || node.querySelector(selector) !== null);
      const note = (records: MutationRecord[]) => {
        for (const record of records) {
          for (const node of record.removedNodes) {
            if (has(node, '[role="menu"]')) order.push("menu gone");
          }
          for (const node of record.addedNodes) {
            if (has(node, '[role="dialog"]')) order.push("picker");
          }
        }
      };
      const observer = new MutationObserver(note);
      observer.observe(document.body, { childList: true, subtree: true });
      await choose(user);
      const picker = await screen.findByRole("dialog", {
        name: "Select a datastore",
      });
      note(observer.takeRecords());
      observer.disconnect();
      expect(order).toEqual(["menu gone", "picker"]);
      await waitFor(() =>
        expect(picker).toContainElement(document.activeElement as HTMLElement),
      );
    },
  );

  it("is not offered without a service scope: a static site, an environment group, a build source", async () => {
    const user = userEvent.setup();
    renderEditor(null);
    await openMenu(user);
    await screen.findByRole("menuitem", { name: "Generated secret" });
    expect(
      screen.queryByRole("menuitem", { name: "Datastore URL" }),
    ).toBeNull();
    // Nothing is read for a picker that is not offered.
    expect(
      useQuery.mock.calls.some(([doc]) => doc === DatastoreUrlOptionsDocument),
    ).toBe(false);
  });

  it("lists the datastores under Render's two groups, each with its project and environment", async () => {
    const user = userEvent.setup();
    renderEditor();
    const picker = await openPicker(user);
    expect(useQuery).toHaveBeenCalledWith(
      DatastoreUrlOptionsDocument,
      expect.objectContaining({ variables: { ownerId: "tea-own" } }),
    );
    expect(
      within(picker).getByRole("combobox", { name: "Datastore search" }),
    ).toHaveAttribute("placeholder", "Search");
    const same = within(picker).getByRole("group", {
      name: "Same data center (internal URL)",
    });
    expect(
      within(same)
        .getAllByRole("option")
        .map((option) => option.textContent),
    ).toEqual([
      "ordersShop/Staging",
      "orders-r1Shop/Staging",
      "cacheUngrouped services",
    ]);
    const other = within(picker).getByRole("group", {
      name: "Other data center (external URL)",
    });
    expect(
      within(other)
        .getAllByRole("option")
        .map((option) => option.textContent),
    ).toEqual(["farUngrouped services"]);
    // Nothing secret is read until one is chosen.
    expect(clientQuery).not.toHaveBeenCalled();
  });

  it("says it is searching while the lists load", async () => {
    optionsAnswer = { data: undefined, loading: true };
    const user = userEvent.setup();
    renderEditor();
    const picker = await openPicker(user);
    expect(within(picker).getByRole("status")).toHaveTextContent(
      "Searching datastores...",
    );
    expect(within(picker).queryByRole("option")).toBeNull();
  });

  it("shows Render's empty state when nothing matches, and when nothing is listed", async () => {
    const user = userEvent.setup();
    renderEditor();
    const picker = await openPicker(user);
    await user.type(
      within(picker).getByRole("combobox", { name: "Datastore search" }),
      "zzz",
    );
    expect(within(picker).getByText("No results for “zzz”")).toBeVisible();
    expect(within(picker).getByText("Your datastore might be:")).toBeVisible();
    expect(within(picker).getByText("Suspended")).toBeVisible();
    for (const word of ["isolated", "protected"]) {
      expect(within(picker).getByRole("link", { name: word })).toHaveAttribute(
        "href",
        "https://bex.co/docs/platform/projects-environments",
      );
    }
    expect(within(picker).queryByRole("option")).toBeNull();

    // A query of spaces alone lists nothing and is named, as Render's is.
    await user.clear(
      within(picker).getByRole("combobox", { name: "Datastore search" }),
    );
    await user.type(
      within(picker).getByRole("combobox", { name: "Datastore search" }),
      " ",
    );
    expect(within(picker).getByText("No results for “ ”")).toBeVisible();
    expect(within(picker).queryByRole("option")).toBeNull();

    // A search that matches one narrows the groups to it.
    await user.clear(
      within(picker).getByRole("combobox", { name: "Datastore search" }),
    );
    await user.type(
      within(picker).getByRole("combobox", { name: "Datastore search" }),
      "staging r1",
    );
    expect(
      within(picker)
        .getAllByRole("option")
        .map((option) => option.textContent),
    ).toEqual(["orders-r1Shop/Staging"]);
  });

  it("adds a Postgres's Internal URL as DATABASE_URL, read once through the audited read", async () => {
    const user = userEvent.setup();
    renderEditor();
    const picker = await openPicker(user);
    await user.click(
      within(picker).getByRole("option", { name: /^orders(?!-)/ }),
    );
    await waitFor(() =>
      expect(
        screen.queryByRole("dialog", { name: "Select a datastore" }),
      ).toBeNull(),
    );
    expect(clientQuery).toHaveBeenCalledTimes(1);
    expect(clientQuery).toHaveBeenCalledWith(
      expect.objectContaining({
        query: DatabaseConnectionInfoDocument,
        variables: { id: "dpg-orders" },
        fetchPolicy: "no-cache",
      }),
    );
    expect(screen.getByDisplayValue("DATABASE_URL")).toBeInTheDocument();
    expect(rowValue("DATABASE_URL")).toBe(PG_INTERNAL);
    // The editor's own Save writes it; choosing saves nothing.
    expect(save).not.toHaveBeenCalled();
  });

  it("adds a read replica's own URL, read through its primary", async () => {
    const user = userEvent.setup();
    renderEditor();
    const picker = await openPicker(user);
    await user.click(
      within(picker).getByRole("option", { name: /^orders-r1/ }),
    );
    await waitFor(() =>
      expect(screen.getByDisplayValue("DATABASE_URL")).toBeInTheDocument(),
    );
    expect(clientQuery).toHaveBeenCalledWith(
      expect.objectContaining({ variables: { id: "dpg-orders" } }),
    );
    expect(rowValue("DATABASE_URL")).toBe(REPLICA_INTERNAL);
  });

  it("adds a Key Value's Internal URL as REDIS_URL", async () => {
    const user = userEvent.setup();
    renderEditor();
    const picker = await openPicker(user);
    await user.click(within(picker).getByRole("option", { name: /^cache/ }));
    await waitFor(() =>
      expect(screen.getByDisplayValue("REDIS_URL")).toBeInTheDocument(),
    );
    expect(clientQuery).toHaveBeenCalledTimes(1);
    expect(clientQuery).toHaveBeenCalledWith(
      expect.objectContaining({
        query: KeyValueConnectionInfoDocument,
        variables: { id: "red-cache" },
      }),
    );
    expect(rowValue("REDIS_URL")).toBe(KV_INTERNAL);
  });

  it("adds a datastore in another data center by its External URL", async () => {
    const user = userEvent.setup();
    renderEditor();
    const picker = await openPicker(user);
    await user.click(within(picker).getByRole("option", { name: /^far/ }));
    await waitFor(() =>
      expect(screen.getByDisplayValue("DATABASE_URL")).toBeInTheDocument(),
    );
    expect(rowValue("DATABASE_URL")).toBe(FAR_EXTERNAL);
  });

  it("adds a second row for a key the draft holds, which the duplicate rule marks", async () => {
    const user = userEvent.setup();
    renderEditor();
    for (const name of [/^orders(?!-)/, /^far/]) {
      const picker = await openPicker(user);
      await user.click(within(picker).getByRole("option", { name }));
      await waitFor(() =>
        expect(
          screen.queryByRole("dialog", { name: "Select a datastore" }),
        ).toBeNull(),
      );
    }
    expect(screen.getAllByDisplayValue("DATABASE_URL")).toHaveLength(2);
    expect(clientQuery).toHaveBeenCalledTimes(2);
  });

  it("adds the row without a value, as Render's does, and says so when the URL cannot be read", async () => {
    clientQuery.mockReset().mockRejectedValue(new Error("boom"));
    const user = userEvent.setup();
    renderEditor();
    const picker = await openPicker(user);
    await user.click(within(picker).getByRole("option", { name: /^cache/ }));
    await waitFor(() =>
      expect(toastError).toHaveBeenCalledWith(
        "This datastore’s URL could not be read, so its variable was added without a value.",
      ),
    );
    expect(screen.getByDisplayValue("REDIS_URL")).toBeInTheDocument();
    expect(rowValue("REDIS_URL")).toBe("");
    expect(
      screen.queryByRole("dialog", { name: "Select a datastore" }),
    ).toBeNull();
  });

  it("goes back to the menu, and closes", async () => {
    const user = userEvent.setup();
    renderEditor();
    let picker = await openPicker(user);
    await user.click(within(picker).getByRole("button", { name: "Back" }));
    expect(
      await screen.findByRole("menuitem", { name: "Datastore URL" }),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("dialog", { name: "Select a datastore" }),
    ).toBeNull();
    await user.click(screen.getByRole("menuitem", { name: "Datastore URL" }));
    picker = await screen.findByRole("dialog", { name: "Select a datastore" });
    await user.click(within(picker).getByRole("button", { name: "Close" }));
    await waitFor(() =>
      expect(
        screen.queryByRole("dialog", { name: "Select a datastore" }),
      ).toBeNull(),
    );
    expect(screen.queryByRole("menuitem")).toBeNull();
  });
});
