import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { CombinedGraphQLErrors } from "@apollo/client/errors";
import { EditViewDialog, type EditViewTarget } from "../edit-view-dialog";
import { FocusKeeper } from "@/common/components/focus-keeper";
import { press } from "@/test/press";
import type { SavedSearch } from "@/features/projects/hooks/use-saved-searches";
import { SavedSearchType } from "@/graphql/definitions";

// Render's Edit view modal (w3/m507): Name, Filters rows (Field, Operator,
// Values, trash) with an add button, the shared-view notice, Close and Done.
// Done writes the view through bex-api; Close writes nothing.

const mutations = {
  create: vi.fn(),
  update: vi.fn(),
  duplicate: vi.fn(),
  remove: vi.fn(),
  busy: null,
};
vi.mock("@/features/projects/hooks/use-saved-search-mutations", () => ({
  useSavedSearchMutations: () => mutations,
}));
// The project's environments as the modal reads them; a test may hold them
// loading or failed.
const ENVIRONMENTS = [
  { id: "evm-prod", name: "production" },
  { id: "evm-stage", name: "staging" },
];
const environmentsRead = vi.hoisted(() => ({
  current: {
    environments: [] as { id: string; name: string }[],
    loading: false,
    error: undefined as Error | undefined,
  },
}));
vi.mock("@/features/environments/hooks/use-environments", () => ({
  useEnvironments: () => ({ ...environmentsRead.current, refetch: vi.fn() }),
}));
vi.mock("@/features/projects/hooks/use-projects", () => ({
  useProjects: () => ({
    projects: [
      {
        id: "prj-1",
        name: "observed",
        ownerId: "tea-1",
        serviceIds: ["srv-web", "srv-cron", "srv-site"],
        databaseIds: ["dpg-db"],
        keyValueIds: [],
      },
    ],
    loading: false,
    error: undefined,
    refetch: vi.fn(),
  }),
}));
// The modal reads the workspace's lists once, without polling.
const listReads: unknown[] = [];
vi.mock("@/features/services/hooks/use-services", () => ({
  useServices: (options: unknown) => {
    listReads.push(options);
    return {
      services: [
        { id: "srv-web", name: "storefront", type: "web_service" },
        { id: "srv-cron", name: "nightly", type: "cron_job" },
        { id: "srv-site", name: "docs", type: "static_site" },
        { id: "srv-other", name: "elsewhere", type: "web_service" },
      ],
    };
  },
}));
vi.mock("@/features/databases/hooks/use-databases", () => ({
  useDatabases: (options: unknown) => {
    listReads.push(options);
    return { databases: [{ id: "dpg-db", name: "orders-db" }] };
  },
}));
vi.mock("@/features/keyvalue/hooks/use-key-values", () => ({
  useKeyValues: (options: unknown) => {
    listReads.push(options);
    return { keyValues: [] };
  },
}));

// The line fields' project-wide read (w3/079, w3/084): what the project's
// logs hold, by the call's project, label and log type. `answer` is every
// label's unless `byLabel` names it.
type DiscoveryAnswer = {
  values: string[];
  status: "loading" | "ready" | "failed";
};
const discovery = vi.hoisted(() => ({
  calls: [] as string[][],
  answer: { values: [], status: "ready" } as DiscoveryAnswer,
  byLabel: {} as Record<string, DiscoveryAnswer>,
}));
vi.mock("@/features/logs/hooks/use-log-label-values", () => ({
  useProjectLogLabelDiscovery: (
    project: string,
    label: string,
    logType: string,
  ) => {
    discovery.calls.push([project, label, logType]);
    return discovery.byLabel[label] ?? discovery.answer;
  },
}));

const WEB_A = "srv-web-0123456789abcdefghij";
const WEB_B = "srv-web-klmnopqrstuv01234567";
const DB_A = "dpg-db-89abcdefghijklmnopqr";

const view = (
  filters: Record<string, unknown> = { filters: [], version: 1 },
): SavedSearch => ({
  __typename: "SavedSearch",
  id: "svs-app",
  name: "Application Logs",
  type: SavedSearchType.ApplicationLogs,
  filters,
});

function open(target: EditViewTarget) {
  const onOpenChange = vi.fn();
  const onSaved = vi.fn();
  render(
    <EditViewDialog
      projectId="prj-1"
      target={target}
      onOpenChange={onOpenChange}
      onSaved={onSaved}
    />,
  );
  return { onOpenChange, onSaved, dialog: screen.getByRole("dialog") };
}

beforeEach(() => {
  for (const fn of [mutations.create, mutations.update]) fn.mockReset();
  environmentsRead.current = {
    environments: ENVIRONMENTS,
    loading: false,
    error: undefined,
  };
  discovery.calls = [];
  discovery.answer = { values: [WEB_A, WEB_B, DB_A], status: "ready" };
  discovery.byLabel = {};
});

/** A view's one row (the empty row it opens on, or one added), moved to
 *  Instance. */
async function instanceRow(
  user: ReturnType<typeof userEvent.setup>,
  dialog: HTMLElement,
) {
  if (!within(dialog).queryByRole("combobox", { name: "Field" })) {
    await user.click(
      within(dialog).getByRole("button", { name: "Add filter" }),
    );
  }
  await user.click(within(dialog).getByRole("combobox", { name: "Field" }));
  await user.click(screen.getByRole("option", { name: "Instance" }));
  return within(dialog).getByRole("button", { name: "Values for Instance" });
}

/** The open picker's listed values, as they read. */
const pickerOptions = (field = "Instance") =>
  within(screen.getByRole("listbox", { name: `Values for ${field}` }))
    .getAllByRole("option")
    .map((option) => option.textContent);

describe("EditViewDialog", () => {
  it("shows Render's editor for a view and saves its name and filters on Done", async () => {
    const user = userEvent.setup();
    const saved = { ...view(), name: "Errors" };
    mutations.update.mockResolvedValue(saved);
    const { onOpenChange, onSaved, dialog } = open({
      kind: "edit",
      view: view({
        filters: [
          { field: "ENVIRONMENT", operator: "IS", values: ["evm-prod"] },
        ],
        version: 1,
      }),
    });

    expect(
      within(dialog).getByRole("heading", { name: "Edit view" }),
    ).toBeInTheDocument();
    expect(
      within(dialog).getByText(
        "Editing filters will update the view for everyone on the project.",
      ),
    ).toBeInTheDocument();
    expect(
      within(dialog).getByRole("combobox", { name: "Values for Environment" }),
    ).toHaveTextContent("production");

    const name = within(dialog).getByLabelText("Name");
    await user.clear(name);
    await user.type(name, "Errors");
    await user.click(
      within(dialog).getByRole("button", { name: "Add filter" }),
    );
    // The next unused field, Resource; its values are the project's own
    // resources a log view reads (no static site, nothing outside it).
    await user.click(
      within(dialog).getByRole("button", { name: "Values for Resource" }),
    );
    const menu = screen.getByRole("menu");
    expect(
      within(menu)
        .getAllByRole("menuitemcheckbox")
        .map((item) => item.textContent),
    ).toEqual(["storefront", "nightly", "orders-db"]);
    await user.click(
      within(menu).getByRole("menuitemcheckbox", { name: "nightly" }),
    );
    await user.keyboard("{Escape}");
    const [environmentOperator, resourceOperator] = within(dialog).getAllByRole(
      "combobox",
      { name: "Operator" },
    );
    // Environment takes `is` only, as Render's editor does.
    expect(environmentOperator).toBeDisabled();
    await user.click(resourceOperator);
    await user.click(screen.getByRole("option", { name: "is not one of" }));

    await user.click(within(dialog).getByRole("button", { name: "Done" }));
    expect(mutations.update).toHaveBeenCalledWith("svs-app", "Errors", {
      filters: [
        { field: "ENVIRONMENT", operator: "IS", values: ["evm-prod"] },
        { field: "RESOURCE", operator: "IS_NOT", values: ["srv-cron"] },
      ],
      version: 1,
    });
    expect(onSaved).toHaveBeenCalledWith(saved);
    expect(onOpenChange).toHaveBeenCalledWith(false);
    expect(listReads).not.toHaveLength(0);
    expect(listReads.every((o) => JSON.stringify(o) === '{"poll":false}')).toBe(
      true,
    );
  });

  it("reopens a stored is-not-one-of row on a line field and saves it as IS_NOT", async () => {
    const user = userEvent.setup();
    mutations.update.mockResolvedValue(view());
    const { dialog } = open({
      kind: "edit",
      view: view({
        filters: [
          { field: "LEVEL", operator: "IS_NOT", values: ["info"] },
          { field: "INSTANCE", operator: "IS", values: ["srv-web-abcde"] },
        ],
        version: 1,
      }),
    });
    const [levelOperator, instanceOperator] = within(dialog).getAllByRole(
      "combobox",
      { name: "Operator" },
    );
    // Render's editor offers `is not one of` on the line fields (w3/m523).
    expect(levelOperator).toHaveTextContent("is not one of");
    expect(levelOperator).toBeEnabled();
    expect(instanceOperator).toHaveTextContent("is one of");
    await user.click(instanceOperator);
    expect(
      screen.getAllByRole("option").map((option) => option.textContent),
    ).toEqual(["is one of", "is not one of"]);
    await user.click(screen.getByRole("option", { name: "is not one of" }));

    await user.click(within(dialog).getByRole("button", { name: "Done" }));
    expect(mutations.update).toHaveBeenCalledWith(
      "svs-app",
      "Application Logs",
      {
        filters: [
          { field: "LEVEL", operator: "IS_NOT", values: ["info"] },
          { field: "INSTANCE", operator: "IS_NOT", values: ["srv-web-abcde"] },
        ],
        version: 1,
      },
    );
  });

  it("labels Text Search's operator contains, and saves a view in bex's earlier spellings in Render's shape (w3/083)", async () => {
    const user = userEvent.setup();
    mutations.update.mockResolvedValue(view());
    const { dialog } = open({
      kind: "edit",
      view: view({
        filters: [
          { field: "TEXT", operator: "IS", values: ["timeout"] },
          { field: "TIME_RANGE", operator: "IS", values: ["4h"] },
        ],
        version: 1,
      }),
    });
    const [textOperator, rangeOperator] = within(dialog).getAllByRole(
      "combobox",
      { name: "Operator" },
    );
    expect(textOperator).toHaveTextContent("contains");
    expect(textOperator).toBeDisabled();
    expect(rangeOperator).toHaveTextContent("is");
    expect(
      within(dialog).getByRole("textbox", { name: "Values for Text Search" }),
    ).toHaveValue("timeout");

    await user.click(within(dialog).getByRole("button", { name: "Done" }));
    expect(mutations.update).toHaveBeenCalledWith(
      "svs-app",
      "Application Logs",
      {
        filters: [
          { field: "TEXT_SEARCH", operator: "CONTAINS", values: ["timeout"] },
        ],
        version: 1,
        timeRange: { relative: "4h" },
      },
    );
  });

  it("keeps a Render view's range and display options when it saves", async () => {
    const user = userEvent.setup();
    mutations.update.mockResolvedValue(view());
    const stored = {
      version: 1,
      filters: [
        { field: "TEXT_SEARCH", operator: "CONTAINS", values: ["timeout"] },
      ],
      timeRange: { relative: "24h" },
      display: { requestGroupBy: "STATUS_CODE" },
    };
    const { dialog } = open({ kind: "edit", view: view(stored) });
    expect(
      within(dialog).getAllByRole("combobox", { name: "Operator" })[0],
    ).toHaveTextContent("contains");
    await user.click(within(dialog).getByRole("button", { name: "Done" }));
    expect(mutations.update).toHaveBeenCalledWith(
      "svs-app",
      "Application Logs",
      stored,
    );
  });

  // Render's Edit view lists a log view the log ranges with no plan gate,
  // Last hour to Last 7 days (w2/097); a Service Metrics view keeps Metrics'
  // ladder. A stored range the list does not hold is left out, as Render's
  // editor leaves out a one-value row whose value its field does not list
  // (w2/090).
  it.each(["14d", "30d", "12h"])(
    "offers a log view Render's five ranges, and leaves out a stored %s they do not list",
    async (stored) => {
      const user = userEvent.setup();
      mutations.update.mockResolvedValue(view());
      const { dialog } = open({
        kind: "edit",
        view: view({
          version: 1,
          filters: [],
          timeRange: { relative: stored },
        }),
      });
      // No row is left, so the view opens on its first field's empty row.
      expect(
        within(dialog)
          .getAllByRole("combobox", { name: "Field" })
          .map((field) => field.textContent),
      ).toEqual(["Environment"]);
      await user.click(within(dialog).getByRole("combobox", { name: "Field" }));
      await user.click(screen.getByRole("option", { name: "Time Range" }));
      await user.click(
        within(dialog).getByRole("combobox", { name: "Values for Time Range" }),
      );
      expect(
        screen.getAllByRole("option").map((option) => option.textContent),
      ).toEqual([
        "Last hour",
        "Last 4 hours",
        "Last 24 hours",
        "Last 2 days",
        "Last 7 days",
      ]);
      await user.keyboard("{Escape}");
      // Done with the row left empty saves the view with no range.
      await user.click(within(dialog).getByRole("button", { name: "Done" }));
      expect(mutations.update).toHaveBeenCalledWith(
        "svs-app",
        "Application Logs",
        { filters: [], version: 1 },
      );
    },
  );

  it("gives a Service Metrics view's Time Range Metrics' ladder", async () => {
    const user = userEvent.setup();
    const { dialog } = open({
      kind: "edit",
      view: {
        ...view({ version: 1, filters: [], timeRange: { relative: "30m" } }),
        type: SavedSearchType.Metrics,
      },
    });
    await user.click(
      within(dialog).getByRole("combobox", { name: "Values for Time Range" }),
    );
    expect(
      screen.getAllByRole("option").map((option) => option.textContent),
    ).toEqual([
      "Last 30 minutes",
      "Last hour",
      "Last 4 hours",
      "Last 12 hours",
      "Last 24 hours",
      "Last 2 days",
      "Last 7 days",
      "Last 14 days",
      "Last 30 days",
    ]);
  });

  it("lists the instances the project's logs hold, each named with its resource, and adds one that has gone as typed (w3/079)", async () => {
    const user = userEvent.setup();
    mutations.update.mockResolvedValue(view());
    const { dialog } = open({ kind: "edit", view: view() });
    const trigger = await instanceRow(user, dialog);
    expect(discovery.calls).toContainEqual(["prj-1", "instance", "app"]);

    await user.click(trigger);
    expect(pickerOptions()).toEqual([
      "storefront · 01234",
      "storefront · klmno",
      "orders-db · 89abc",
    ]);
    await user.click(screen.getByRole("option", { name: "orders-db · 89abc" }));
    expect(
      screen.getByRole("option", { name: "orders-db · 89abc" }),
    ).toHaveAttribute("aria-checked", "true");

    // The search narrows the list by resource name or id ...
    const search = screen.getByPlaceholderText("Search, or type a value");
    await user.type(search, "storefront");
    expect(pickerOptions()).toEqual([
      "storefront · 01234",
      "storefront · klmno",
      "Add “storefront”",
    ]);
    // ... and a value the logs no longer hold is added as typed.
    const gone = "srv-web-vvvvvvvvvvvvvvvvvvvv";
    await user.clear(search);
    await user.type(search, gone);
    await user.click(screen.getByRole("option", { name: `Add “${gone}”` }));
    expect(search).toHaveValue("");
    expect(pickerOptions()).toContain("storefront · vvvvv");
    await user.keyboard("{Escape}");
    expect(trigger).toHaveTextContent("orders-db · 89abc, storefront · vvvvv");

    await user.click(within(dialog).getByRole("button", { name: "Done" }));
    expect(mutations.update).toHaveBeenCalledWith(
      "svs-app",
      "Application Logs",
      {
        filters: [{ field: "INSTANCE", operator: "IS", values: [DB_A, gone] }],
        version: 1,
      },
    );
  });

  it("keeps a stored instance the logs no longer hold, unchecks it, and reads a Request Logs view's instances", async () => {
    const user = userEvent.setup();
    mutations.update.mockResolvedValue(view());
    // Request Logs reads the web services alone.
    discovery.answer = { values: [WEB_A, WEB_B], status: "ready" };
    const gone = "srv-web-vvvvvvvvvvvvvvvvvvvv";
    const { dialog } = open({
      kind: "edit",
      view: {
        ...view({
          filters: [{ field: "INSTANCE", operator: "IS_NOT", values: [gone] }],
          version: 1,
        }),
        type: SavedSearchType.RequestLogs,
      },
    });
    expect(discovery.calls).toContainEqual(["prj-1", "instance", "request"]);
    const trigger = within(dialog).getByRole("button", {
      name: "Values for Instance",
    });
    expect(trigger).toHaveTextContent("storefront · vvvvv");
    await user.click(trigger);
    expect(pickerOptions()).toEqual([
      "storefront · 01234",
      "storefront · klmno",
      "storefront · vvvvv",
    ]);
    await user.click(
      screen.getByRole("option", { name: "storefront · vvvvv" }),
    );
    await user.click(
      screen.getByRole("option", { name: "storefront · 01234" }),
    );
    await user.keyboard("{Escape}");
    await user.click(within(dialog).getByRole("button", { name: "Done" }));
    expect(mutations.update).toHaveBeenCalledWith(
      "svs-app",
      "Application Logs",
      {
        filters: [{ field: "INSTANCE", operator: "IS_NOT", values: [WEB_A] }],
        version: 1,
      },
    );
  });

  it("says when the project's logs cannot be read or hold no instance, and still takes a typed one", async () => {
    const user = userEvent.setup();
    discovery.answer = { values: [], status: "failed" };
    const { dialog } = open({ kind: "edit", view: view() });
    await user.click(await instanceRow(user, dialog));
    expect(screen.getByRole("status")).toHaveTextContent(
      "Couldn't read the project's logs. Type a value to add it.",
    );
    await user.type(
      screen.getByPlaceholderText("Search, or type a value"),
      `${WEB_A}{Enter}`,
    );
    expect(pickerOptions()).toEqual(["storefront · 01234"]);
    await user.keyboard("{Escape}");

    discovery.answer = { values: [], status: "ready" };
    await user.click(
      within(dialog).getByRole("button", { name: "Values for Instance" }),
    );
    expect(screen.getByRole("status")).toHaveTextContent(
      "None in the project's logs from the last 7 days. Type a value to add it.",
    );
  });

  it("lists what a Request Logs view's logs hold for Level, Method, Status Code, Host and Path, and still takes a typed value (w3/084)", async () => {
    const user = userEvent.setup();
    mutations.update.mockResolvedValue(view());
    discovery.byLabel = {
      level: { values: ["error", "info", "warning"], status: "ready" },
      method: { values: ["GET", "POST"], status: "ready" },
      statusCode: { values: ["200", "404", "500"], status: "ready" },
      host: {
        values: ["shop.example.com", "storefront.onbex.co"],
        status: "ready",
      },
      path: { values: ["/", "/healthz", "/orders"], status: "ready" },
    };
    const { dialog } = open({
      kind: "edit",
      view: {
        ...view({
          filters: [
            { field: "LEVEL", operator: "IS", values: ["error"] },
            { field: "METHOD", operator: "IS", values: ["GET"] },
            { field: "STATUS_CODE", operator: "IS", values: ["500"] },
            { field: "HOST", operator: "IS", values: ["shop.example.com"] },
            { field: "PATH", operator: "IS_NOT", values: ["/healthz"] },
          ],
          version: 1,
        }),
        type: SavedSearchType.RequestLogs,
      },
    });
    for (const label of ["level", "method", "statusCode", "host", "path"]) {
      expect(discovery.calls).toContainEqual(["prj-1", label, "request"]);
    }
    // Each field's values are a picker, none a text box.
    expect(
      within(dialog).queryByRole("textbox", { name: /^Values for/ }),
    ).toBeNull();

    const pick = async (field: string, listed: string[], choose: string) => {
      await user.click(
        within(dialog).getByRole("button", { name: `Values for ${field}` }),
      );
      expect(pickerOptions(field)).toEqual(listed);
      await user.click(screen.getByRole("option", { name: choose }));
      await user.keyboard("{Escape}");
    };
    await pick("Level", ["error", "info", "warning"], "warning");
    await pick("Method", ["GET", "POST"], "POST");
    await pick(
      "Request host",
      ["shop.example.com", "storefront.onbex.co"],
      "storefront.onbex.co",
    );
    await pick("Request path", ["/", "/healthz", "/orders"], "/orders");
    expect(
      within(dialog).getByRole("button", { name: "Values for Request path" }),
    ).toHaveTextContent("/healthz, /orders");

    // A status class the logs cannot list is typed.
    await user.click(
      within(dialog).getByRole("button", { name: "Values for Status code" }),
    );
    expect(pickerOptions("Status code")).toEqual(["200", "404", "500"]);
    await user.type(
      screen.getByPlaceholderText("Search, or type a value"),
      "4xx",
    );
    await user.click(screen.getByRole("option", { name: "Add “4xx”" }));
    await user.keyboard("{Escape}");

    await user.click(within(dialog).getByRole("button", { name: "Done" }));
    expect(mutations.update).toHaveBeenCalledWith(
      "svs-app",
      "Application Logs",
      {
        filters: [
          { field: "LEVEL", operator: "IS", values: ["error", "warning"] },
          { field: "METHOD", operator: "IS", values: ["GET", "POST"] },
          { field: "STATUS_CODE", operator: "IS", values: ["500", "4xx"] },
          {
            field: "HOST",
            operator: "IS",
            values: ["shop.example.com", "storefront.onbex.co"],
          },
          {
            field: "PATH",
            operator: "IS_NOT",
            values: ["/healthz", "/orders"],
          },
        ],
        version: 1,
      },
    );
  });

  // Render's modal is a form whose Done is its submit button
  // (`SavedViewFiltersModal-*.js`), so Enter in a text box saves (w2/102).
  it("saves on Enter in Name and in Text Search, as Done does, and on none of the row buttons", async () => {
    const user = userEvent.setup();
    const saved = { ...view(), name: "Errors" };
    mutations.update.mockResolvedValue(saved);
    const { onOpenChange, onSaved, dialog } = open({
      kind: "edit",
      view: view({
        version: 1,
        filters: [
          { field: "TEXT_SEARCH", operator: "CONTAINS", values: ["timeout"] },
        ],
      }),
    });
    // Adding a row and removing it again saves nothing.
    await user.click(
      within(dialog).getByRole("button", { name: "Add filter" }),
    );
    const trash = within(dialog).getAllByRole("button", { name: /^Remove/ });
    expect(trash).toHaveLength(2);
    await user.click(trash[1]);
    expect(mutations.update).not.toHaveBeenCalled();

    const name = within(dialog).getByLabelText("Name");
    await user.clear(name);
    await user.type(name, "Errors{Enter}");
    expect(mutations.update).toHaveBeenCalledExactlyOnceWith(
      "svs-app",
      "Errors",
      {
        filters: [
          { field: "TEXT_SEARCH", operator: "CONTAINS", values: ["timeout"] },
        ],
        version: 1,
      },
    );
    await waitFor(() => expect(onSaved).toHaveBeenCalledWith(saved));
    expect(onOpenChange).toHaveBeenCalledWith(false);

    const text = within(dialog).getByRole("textbox", {
      name: "Values for Text Search",
    });
    await user.type(text, "s{Enter}");
    expect(mutations.update).toHaveBeenCalledTimes(2);
    expect(mutations.update).toHaveBeenLastCalledWith("svs-app", "Errors", {
      filters: [
        { field: "TEXT_SEARCH", operator: "CONTAINS", values: ["timeouts"] },
      ],
      version: 1,
    });
  });

  it("refuses a blank name on Enter as on Done", async () => {
    const user = userEvent.setup();
    const { dialog } = open({
      kind: "create",
      type: SavedSearchType.ApplicationLogs,
      name: "",
    });
    await user.type(within(dialog).getByLabelText("Name"), "{Enter}");
    expect(within(dialog).getByText("Name the view.")).toBeInTheDocument();
    expect(within(dialog).getByLabelText("Name")).toHaveAccessibleDescription(
      "Name the view.",
    );
    expect(mutations.create).not.toHaveBeenCalled();
  });

  it("writes nothing on Close", async () => {
    const user = userEvent.setup();
    const { onOpenChange, dialog } = open({ kind: "edit", view: view() });
    await user.type(within(dialog).getByLabelText("Name"), " changed");
    await user.click(within(dialog).getByRole("button", { name: "Close" }));
    expect(onOpenChange).toHaveBeenCalledWith(false);
    expect(mutations.update).not.toHaveBeenCalled();
    expect(mutations.create).not.toHaveBeenCalled();
  });

  it("opens a view with no filters on one empty row, reading Render's Select… of one value or many (w2/086, w2/090)", async () => {
    const user = userEvent.setup();
    const { dialog } = open({ kind: "edit", view: view() });
    // The first row is the type's first field, Environment, which takes one
    // value; Render's empty text shows only once no row is left.
    expect(
      within(dialog).getByRole("combobox", { name: "Values for Environment" }),
    ).toHaveTextContent("Select…");
    expect(within(dialog).queryByText(/^No filters/)).toBeNull();
    await user.click(
      within(dialog).getByRole("button", { name: "Remove Environment filter" }),
    );
    expect(
      within(dialog).getByText("No filters. Showing all logs."),
    ).toBeInTheDocument();
    // Instance takes many.
    expect(await instanceRow(user, dialog)).toHaveTextContent("Select…");
  });

  it("saves the rows that hold a value on Done, dropping the rows left empty (w2/090)", async () => {
    const user = userEvent.setup();
    mutations.update.mockResolvedValue(view());
    const { dialog } = open({ kind: "edit", view: view() });
    // The opening Environment row and five more, Text Search the sixth.
    for (let i = 0; i < 5; i++) {
      await user.click(
        within(dialog).getByRole("button", { name: "Add filter" }),
      );
    }

    // Text Search is one text box, as Render's: its value is the text as
    // typed, spaces and all (w2/097).
    const text = within(dialog).getByRole("textbox", {
      name: "Values for Text Search",
    });
    await user.type(text, "connection refused ");
    expect(text).toHaveValue("connection refused ");

    await user.click(within(dialog).getByRole("button", { name: "Done" }));
    expect(mutations.update).toHaveBeenCalledWith(
      "svs-app",
      "Application Logs",
      {
        filters: [
          {
            field: "TEXT_SEARCH",
            operator: "CONTAINS",
            values: ["connection refused "],
          },
        ],
        version: 1,
      },
    );
  });

  // Render's editor keeps every stored value of its text field (`Z`), shows
  // the first in the box (`values[0]`), and an edit writes the one text
  // typed, none while it is blank (w2/097).
  it("opens a Text Search row stored with several terms on its first, and keeps them all on Done while the box is untouched", async () => {
    const user = userEvent.setup();
    mutations.update.mockResolvedValue(view());
    const stored = {
      version: 1,
      filters: [
        {
          field: "TEXT_SEARCH",
          operator: "CONTAINS",
          values: ["timeout", "refused"],
        },
      ],
    };
    const { dialog } = open({ kind: "edit", view: view(stored) });
    const text = within(dialog).getByRole("textbox", {
      name: "Values for Text Search",
    });
    expect(text).toHaveValue("timeout");
    await user.click(within(dialog).getByRole("button", { name: "Done" }));
    expect(mutations.update).toHaveBeenLastCalledWith(
      "svs-app",
      "Application Logs",
      stored,
    );
  });

  it("saves one edited Text Search term in place of the stored ones, and none for a blank box", async () => {
    const user = userEvent.setup();
    mutations.update.mockResolvedValue(view());
    const { dialog } = open({
      kind: "edit",
      view: view({
        version: 1,
        filters: [
          {
            field: "TEXT_SEARCH",
            operator: "CONTAINS",
            values: ["timeout", "refused"],
          },
          { field: "LEVEL", operator: "IS", values: ["error"] },
        ],
      }),
    });
    const text = within(dialog).getByRole("textbox", {
      name: "Values for Text Search",
    });
    await user.type(text, "s");
    expect(text).toHaveValue("timeouts");
    await user.click(within(dialog).getByRole("button", { name: "Done" }));
    expect(mutations.update).toHaveBeenLastCalledWith(
      "svs-app",
      "Application Logs",
      {
        filters: [
          { field: "LEVEL", operator: "IS", values: ["error"] },
          { field: "TEXT_SEARCH", operator: "CONTAINS", values: ["timeouts"] },
        ],
        version: 1,
      },
    );

    // Spaces alone are blank: the row holds no value and Done drops it.
    await user.clear(text);
    await user.type(text, "  ");
    expect(text).toHaveValue("");
    await user.click(within(dialog).getByRole("button", { name: "Done" }));
    expect(mutations.update).toHaveBeenLastCalledWith(
      "svs-app",
      "Application Logs",
      {
        filters: [{ field: "LEVEL", operator: "IS", values: ["error"] }],
        version: 1,
      },
    );
  });

  it("creates a new view of its type on Done, and shows a refusal in the modal", async () => {
    const user = userEvent.setup();
    mutations.create.mockRejectedValueOnce(
      new CombinedGraphQLErrors({
        errors: [
          {
            message:
              'a view named "Request Logs" already exists in this project',
            extensions: { code: "duplicate_saved_search_name" },
          },
        ],
      }),
    );
    const { onSaved, dialog } = open({
      kind: "create",
      type: SavedSearchType.RequestLogs,
      name: "Request Logs",
    });
    expect(
      within(dialog).getByRole("heading", { name: "New view" }),
    ).toBeInTheDocument();
    expect(within(dialog).getByLabelText("Name")).toHaveValue("Request Logs");
    // A new view opens on the type's first field's empty row too.
    expect(
      within(dialog).getByRole("combobox", { name: "Values for Environment" }),
    ).toHaveTextContent("Select…");

    await user.click(within(dialog).getByRole("button", { name: "Done" }));
    expect(mutations.create).toHaveBeenCalledWith(
      SavedSearchType.RequestLogs,
      "Request Logs",
      {
        filters: [],
        version: 1,
      },
    );
    // At the name, in the page's own words (w3-routine/402).
    await waitFor(() =>
      expect(within(dialog).getByLabelText("Name")).toHaveAccessibleDescription(
        "Another view in this project already has this name.",
      ),
    );
    expect(within(dialog).getAllByRole("alert")).toHaveLength(1);
    expect(onSaved).not.toHaveBeenCalled();

    // Request Logs reads web services only.
    await user.click(
      within(dialog).getByRole("button", { name: "Add filter" }),
    );
    await user.click(
      within(dialog).getByRole("button", { name: "Values for Resource" }),
    );
    expect(
      within(screen.getByRole("menu"))
        .getAllByRole("menuitemcheckbox")
        .map((item) => item.textContent),
    ).toEqual(["storefront"]);
  });

  it("creates a Service Metrics view with Render's five fields, its display choices in display (w2/m854)", async () => {
    const user = userEvent.setup();
    mutations.create.mockResolvedValueOnce({
      ...view(),
      id: "svs-met",
      name: "Service Metrics 2",
      type: SavedSearchType.Metrics,
    });
    const { dialog, onSaved } = open({
      kind: "create",
      type: SavedSearchType.Metrics,
      name: "Service Metrics 2",
    });
    // It opens on its first field, Resource Type, with no value; with that
    // row removed it reads Render's empty text.
    expect(
      within(dialog).getByRole("combobox", { name: "Field" }),
    ).toHaveTextContent("Resource Type");
    await user.click(
      within(dialog).getByRole("button", {
        name: "Remove Resource Type filter",
      }),
    );
    expect(
      within(dialog).getByText(
        "No filters. Showing all metrics with default settings.",
      ),
    ).toBeInTheDocument();
    await user.click(
      within(dialog).getByRole("button", { name: "Add filter" }),
    );
    // A metrics view narrows by type and environment, and keeps its range,
    // Aggregation and Request Grouping; it has no Resource and no line to
    // filter.
    await user.click(within(dialog).getByRole("combobox", { name: "Field" }));
    expect(
      screen.getAllByRole("option").map((option) => option.textContent),
    ).toEqual([
      "Resource Type",
      "Environment",
      "Time Range",
      "Aggregation",
      "Request Grouping",
    ]);
    await user.click(screen.getByRole("option", { name: "Request Grouping" }));
    expect(
      within(dialog).getByRole("combobox", { name: "Operator" }),
    ).toHaveTextContent("is");
    await user.click(
      within(dialog).getByRole("combobox", {
        name: "Values for Request Grouping",
      }),
    );
    expect(
      screen.getAllByRole("option").map((option) => option.textContent),
    ).toEqual(["Resource", "Status code"]);
    await user.click(screen.getByRole("option", { name: "Status code" }));

    await user.click(
      within(dialog).getByRole("button", { name: "Add filter" }),
    );
    const fields = within(dialog).getAllByRole("combobox", { name: "Field" });
    await user.click(fields[1]);
    await user.click(screen.getByRole("option", { name: "Aggregation" }));
    await user.click(
      within(dialog).getByRole("combobox", { name: "Values for Aggregation" }),
    );
    expect(
      screen.getAllByRole("option").map((option) => option.textContent),
    ).toEqual(["None", "Min", "Average", "Max"]);
    await user.click(screen.getByRole("option", { name: "Max" }));

    await user.click(
      within(dialog).getByRole("button", { name: "Add filter" }),
    );
    // The first field left is Resource Type, `is one of` alone.
    const types = within(dialog).getAllByRole("combobox", {
      name: "Operator",
    })[2];
    expect(types).toHaveTextContent("is one of");
    expect(types).toBeDisabled();
    await user.click(
      within(dialog).getByRole("button", { name: "Values for Resource Type" }),
    );
    await user.click(
      within(screen.getByRole("menu")).getByRole("menuitemcheckbox", {
        name: "Postgres",
      }),
    );
    await user.keyboard("{Escape}");

    await user.click(within(dialog).getByRole("button", { name: "Done" }));
    expect(mutations.create).toHaveBeenCalledWith(
      SavedSearchType.Metrics,
      "Service Metrics 2",
      {
        filters: [
          { field: "RESOURCE_TYPE", operator: "IS", values: ["postgres"] },
        ],
        version: 1,
        display: { requestGroupBy: "STATUS_CODE", aggregationMethod: "MAX" },
      },
    );
    await waitFor(() => expect(onSaved).toHaveBeenCalled());
  });

  it("shows a stored Service Metrics view's five fields with its values, and keeps them when it saves", async () => {
    const user = userEvent.setup();
    mutations.update.mockResolvedValue(view());
    const stored = {
      version: 1,
      filters: [
        { field: "ENVIRONMENT", operator: "IS", values: ["evm-stage"] },
        { field: "RESOURCE_TYPE", operator: "IS", values: ["postgres"] },
      ],
      timeRange: { relative: "7d" },
      display: {
        aggregationMethod: "MAX",
        requestGroupBy: "STATUS_CODE",
        rootTasksOnly: false,
      },
    };
    const { dialog } = open({
      kind: "edit",
      view: { ...view(stored), type: SavedSearchType.Metrics },
    });
    expect(
      within(dialog)
        .getAllByRole("combobox", { name: "Field" })
        .map((field) => field.textContent),
    ).toEqual([
      "Resource Type",
      "Environment",
      "Time Range",
      "Aggregation",
      "Request Grouping",
    ]);
    expect(
      within(dialog).getByRole("button", { name: "Values for Resource Type" }),
    ).toHaveTextContent("Postgres");
    for (const [field, value] of [
      ["Environment", "staging"],
      ["Time Range", "Last 7 days"],
      ["Aggregation", "Max"],
      ["Request Grouping", "Status code"],
    ]) {
      expect(
        within(dialog).getByRole("combobox", { name: `Values for ${field}` }),
      ).toHaveTextContent(value);
    }
    // Every field has its row, so Render's add button is gone.
    expect(
      within(dialog).queryByRole("button", { name: "Add filter" }),
    ).toBeNull();
    await user.click(within(dialog).getByRole("button", { name: "Done" }));
    expect(mutations.update).toHaveBeenCalledWith(
      "svs-app",
      "Application Logs",
      {
        version: 1,
        filters: [
          { field: "RESOURCE_TYPE", operator: "IS", values: ["postgres"] },
          { field: "ENVIRONMENT", operator: "IS", values: ["evm-stage"] },
        ],
        timeRange: { relative: "7d" },
        display: {
          aggregationMethod: "MAX",
          requestGroupBy: "STATUS_CODE",
          rootTasksOnly: false,
        },
      },
    );
  });

  it("names a Service Metrics view's environment the project no longer has Unknown environment, and keeps it on Done (w2/090)", async () => {
    const user = userEvent.setup();
    mutations.update.mockResolvedValue(view());
    const stored = {
      version: 1,
      filters: [{ field: "ENVIRONMENT", operator: "IS", values: ["evm-gone"] }],
    };
    const { dialog } = open({
      kind: "edit",
      view: { ...view(stored), type: SavedSearchType.Metrics },
    });
    const environment = within(dialog).getByRole("combobox", {
      name: "Values for Environment",
    });
    expect(environment).toHaveTextContent("Unknown environment");
    await user.click(environment);
    expect(
      screen.getAllByRole("option").map((option) => option.textContent),
    ).toEqual(["production", "staging", "Unknown environment"]);
    await user.keyboard("{Escape}");
    await user.click(within(dialog).getByRole("button", { name: "Done" }));
    expect(mutations.update).toHaveBeenCalledWith(
      "svs-app",
      "Application Logs",
      stored,
    );
  });

  it("leaves a log view's environment the project no longer has out of the rows it opens on, as Render's does (w2/090)", async () => {
    const user = userEvent.setup();
    mutations.update.mockResolvedValue(view());
    const { dialog } = open({
      kind: "edit",
      view: view({
        version: 1,
        filters: [
          { field: "ENVIRONMENT", operator: "IS", values: ["evm-gone"] },
          { field: "LEVEL", operator: "IS", values: ["error"] },
        ],
      }),
    });
    expect(
      within(dialog)
        .getAllByRole("combobox", { name: "Field" })
        .map((field) => field.textContent),
    ).toEqual(["Level"]);
    await user.click(within(dialog).getByRole("button", { name: "Done" }));
    expect(mutations.update).toHaveBeenCalledWith(
      "svs-app",
      "Application Logs",
      {
        filters: [{ field: "LEVEL", operator: "IS", values: ["error"] }],
        version: 1,
      },
    );
  });

  it("opens its rows once the project's environments are read, and keeps a stored one when they cannot be", async () => {
    const stored = view({
      version: 1,
      filters: [
        { field: "ENVIRONMENT", operator: "IS", values: ["evm-stage"] },
      ],
    });
    environmentsRead.current = {
      environments: [],
      loading: true,
      error: undefined,
    };
    const props = {
      projectId: "prj-1",
      target: { kind: "edit", view: stored } as const,
      onOpenChange: vi.fn(),
    };
    const { rerender, unmount } = render(<EditViewDialog {...props} />);
    // Still reading: no row yet, so the stored environment is not left out
    // as unknown.
    expect(screen.getByRole("status")).toHaveAccessibleName("Loading…");
    expect(screen.queryByRole("combobox", { name: "Field" })).toBeNull();
    environmentsRead.current = {
      environments: ENVIRONMENTS,
      loading: false,
      error: undefined,
    };
    rerender(<EditViewDialog {...props} />);
    expect(
      screen.getByRole("combobox", { name: "Values for Environment" }),
    ).toHaveTextContent("staging");
    unmount();

    // The read failed: the row stays, by the id it names.
    environmentsRead.current = {
      environments: [],
      loading: false,
      error: new Error("unavailable"),
    };
    render(<EditViewDialog {...props} />);
    expect(
      screen.getByRole("combobox", { name: "Values for Environment" }),
    ).toHaveTextContent("evm-stage");
  });

  it("opens a view stored in bex's earlier Resource Types with them picked, and saves Render's (w2/088)", async () => {
    const user = userEvent.setup();
    mutations.update.mockResolvedValue(view());
    const { dialog } = open({
      kind: "edit",
      view: view({
        version: 1,
        filters: [
          {
            field: "RESOURCE_TYPE",
            operator: "IS_NOT",
            values: ["POSTGRES", "KEY_VALUE"],
          },
        ],
      }),
    });
    const values = within(dialog).getByRole("button", {
      name: "Values for Resource Type",
    });
    expect(values).toHaveTextContent("Postgres, Key Value");
    await user.click(values);
    // Render's four, and no fifth for a stored value the menu does not list.
    expect(
      within(screen.getByRole("menu"))
        .getAllByRole("menuitemcheckbox")
        .map((item) => [
          item.textContent,
          item.getAttribute("aria-checked") === "true",
        ]),
    ).toEqual([
      ["Services", false],
      ["Cron jobs", false],
      ["Postgres", true],
      ["Key Value", true],
    ]);
    await user.click(
      within(screen.getByRole("menu")).getByRole("menuitemcheckbox", {
        name: "Cron jobs",
      }),
    );
    await user.keyboard("{Escape}");

    await user.click(within(dialog).getByRole("button", { name: "Done" }));
    expect(mutations.update).toHaveBeenCalledWith(
      "svs-app",
      "Application Logs",
      {
        version: 1,
        filters: [
          {
            field: "RESOURCE_TYPE",
            operator: "IS_NOT",
            values: ["postgres", "redis", "cron_job"],
          },
        ],
      },
    );
  });

  // Render's Add filter moves no focus (SavedViewGate-CjwvAZbW.js, read
  // 2027-01-01). It is above its rows, so Tab goes on into them. Once every
  // field has a row it has gone, and the keyboard is where that Tab would be.
  it("keeps the keyboard on Add filter, and on the first filter once Add filter has gone (w3-routine/375)", async () => {
    const user = userEvent.setup();
    render(<FocusKeeper />);
    const { dialog } = open({ kind: "edit", view: view() });
    const add = within(dialog).getByRole("button", { name: "Add filter" });
    const fields = () =>
      within(dialog).getAllByRole("combobox", { name: "Field" });
    for (let rows = 2; add.isConnected; rows++) {
      expect(rows).toBeLessThan(20);
      await press(user, add);
      expect(fields()).toHaveLength(rows);
      if (add.isConnected) expect(add).toHaveFocus();
    }
    await waitFor(() => expect(fields()[0]).toHaveFocus());
  });

  it("refuses a blank name before writing", async () => {
    const user = userEvent.setup();
    const { dialog } = open({
      kind: "create",
      type: SavedSearchType.ApplicationLogs,
      name: "",
    });
    await user.click(within(dialog).getByRole("button", { name: "Done" }));
    expect(within(dialog).getByText("Name the view.")).toBeInTheDocument();
    expect(within(dialog).getByLabelText("Name")).toHaveAccessibleDescription(
      "Name the view.",
    );
    expect(mutations.create).not.toHaveBeenCalled();
  });
});
