import {
  afterEach,
  describe,
  it,
  expect,
  vi,
  beforeAll,
  beforeEach,
} from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { ApolloClient, ApolloLink, InMemoryCache } from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import {
  RouterProvider,
  createRouter,
  createRootRoute,
  createRoute,
  createMemoryHistory,
} from "@tanstack/react-router";
import { NewKeyValuePage } from "@/features/keyvalue/pages/new-key-value-page";
import { KeyValueCreatePageSkeleton } from "@/common/components/datastore-create-skeletons";
import { expectSameSections } from "@/test/page-sections";
import { expectEnterCreatesOnce, held } from "@/test/enter-creates-once";
import { expectPressMarksFields } from "@/test/press-marks-fields";
import { useFirstResource } from "@/features/projects/hooks/use-first-resource";
import type { KeyValueInstanceTypeView } from "@/features/keyvalue/types";
import { CREATE_PLAN_ROWS } from "@/common/components/compute-plan-list";
import { KEY_VALUE_PLAN_SLOTS } from "@/common/components/datastore-plan-preview";
import {
  answerDefaultDataCenter,
  expectDataCenterRowAndNoRegion,
} from "@/test/mocks/data-center";

// The form tells Apollo's cache about its create (useFirstProject); its reads
// are mocked below.
const client = new ApolloClient({
  link: ApolloLink.empty(),
  cache: new InMemoryCache(),
});

beforeAll(() => {
  if (!Element.prototype.hasPointerCapture) {
    Element.prototype.hasPointerCapture = () => false;
  }
  if (!Element.prototype.releasePointerCapture) {
    Element.prototype.releasePointerCapture = () => {};
  }
});

const retryCatalog = vi.fn(async () => undefined);
const instanceTypesState: {
  instanceTypes: KeyValueInstanceTypeView[];
  loading: boolean;
  error: Error | undefined;
  retry: () => Promise<void>;
  retrying: boolean;
} = {
  instanceTypes: [],
  loading: false,
  error: undefined,
  retry: retryCatalog,
  retrying: false,
};

vi.mock("@/features/keyvalue/hooks/use-key-value-instance-types", () => ({
  useKeyValueInstanceTypes: () => instanceTypesState,
}));

const create = vi.fn();
vi.mock("@/features/keyvalue/hooks/use-create-key-value", () => ({
  useCreateKeyValue: () => ({ create, busy: false }),
}));

vi.mock("@/features/projects/hooks/use-projects", () => ({
  useProjects: () => ({
    projects: [{ id: "prj-1", name: "Commerce" }],
  }),
}));

vi.mock("@/features/environments/hooks/use-environments", () => ({
  useEnvironments: (projectId: string | null) => ({
    environments:
      projectId === "prj-1"
        ? [{ id: "env-1", projectId: "prj-1", name: "Production" }]
        : [],
  }),
}));

const FREE: KeyValueInstanceTypeView = {
  id: "free",
  name: "Free",
  cpu: "100m",
  memory: "25Mi",
  storageGB: 0,
  monthlyUsd: "0.00",
  connectionLimit: 50,
};
const STARTER: KeyValueInstanceTypeView = {
  id: "starter",
  name: "Starter",
  cpu: "100m",
  memory: "256Mi",
  storageGB: 1,
  monthlyUsd: "7.00",
  connectionLimit: 250,
};

/** Holds the new instance's page while it loads. */
let opening: Promise<void> | undefined;

function renderPage(props: React.ComponentProps<typeof NewKeyValuePage> = {}) {
  const rootRoute = createRootRoute();
  const newRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/keyvalue/new",
    component: () => <NewKeyValuePage {...props} />,
  });
  const detailRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/keyvalue/$keyValueId",
    loader: () => opening,
    component: () => <p>Key Value destination</p>,
  });
  const router = createRouter({
    routeTree: rootRoute.addChildren([newRoute, detailRoute]),
    history: createMemoryHistory({ initialEntries: ["/keyvalue/new"] }),
    context: { client: {} as never, session: null },
  });
  return {
    ...render(
      <ApolloProvider client={client}>
        <RouterProvider router={router} />
      </ApolloProvider>,
    ),
    router,
  };
}

beforeEach(() => {
  instanceTypesState.instanceTypes = [FREE, STARTER];
  opening = undefined;
  create.mockReset();
  create.mockResolvedValue("red-returned-id");
});

describe("NewKeyValuePage", () => {
  // w10/m1021: where Render's form has a Region picker, the page states the
  // data center the instance will run in, from bex-api's DefaultDataCenter,
  // and offers no region (ADR128).
  it("states the data center the instance will run in, and offers no region", async () => {
    const forget = answerDefaultDataCenter(client);
    try {
      renderPage();
      await screen.findByRole("button", { name: "Create Key Value Instance" });
      await expectDataCenterRowAndNoRegion();
    } finally {
      forget();
    }
  });

  // w3-routine/m836: Create was off until there was a name, where Render's
  // takes the press and marks the field.
  it("marks an empty name when pressed, and refuses no other", async () => {
    create.mockResolvedValue(null);
    const user = userEvent.setup();
    renderPage();
    const submit = () =>
      screen.getByRole("button", { name: "Create Key Value Instance" });
    const input = await screen.findByLabelText("Name");
    // Emptied, it is marked only by a press, as on Render.
    await user.type(input, "x{Backspace}");
    expect(input).toHaveAttribute("aria-invalid", "false");
    await expectPressMarksFields({
      user,
      button: submit,
      create,
      fields: { Name: { says: "Required", fill: "cache" } },
    });

    // Any other name is accepted, as on Render (w6/465), even one shaped like
    // a resource ID (w5/m118 reversed w8/049).
    for (const name of [" ", "x".repeat(101), "red-abcdefghij0123456789"]) {
      await user.clear(input);
      await user.click(input);
      await user.paste(name);
      await user.click(submit());
      expect(create).toHaveBeenLastCalledWith(
        expect.objectContaining({ name }),
      );
    }
  });

  it("renders a plan-tier card per catalog instance type, defaulting to the first", async () => {
    renderPage();
    const radiogroup = await screen.findByRole("radiogroup");
    expect(screen.getByText("Free")).toBeInTheDocument();
    expect(screen.getByText("Starter")).toBeInTheDocument();
    expect(
      within(radiogroup).getByRole("radio", { name: /Free/ }),
    ).toHaveAttribute("aria-checked", "true");
  });

  // Render's form has no version field, and a new instance always runs Valkey
  // 8 (w4/743): the page offers no choice and sends none.
  it("submits with the selected plan and no version, which the page does not offer", async () => {
    const user = userEvent.setup();
    renderPage();

    await user.type(await screen.findByLabelText("Name"), "cache-1");
    expect(screen.queryByText(/Valkey Version/i)).toBeNull();
    expect(screen.queryByText(/Valkey 7/)).toBeNull();
    await user.click(screen.getByRole("radio", { name: /Starter/ }));
    await user.click(
      screen.getByRole("button", { name: "Create Key Value Instance" }),
    );

    expect(create).toHaveBeenCalledWith({
      name: "cache-1",
      plan: "starter",
      public: false,
      maxmemoryPolicy: "allkeys-lru",
      persistenceMode: "journal-snapshot",
      environmentId: undefined,
    });
  });

  it("submits the name as typed (w6/465)", async () => {
    const user = userEvent.setup();
    renderPage();

    await user.type(await screen.findByLabelText("Name"), "  Session Cache  ");
    await user.click(
      screen.getByRole("button", { name: "Create Key Value Instance" }),
    );

    expect(create).toHaveBeenCalledWith(
      expect.objectContaining({ name: "  Session Cache  " }),
    );
  });

  it("submits the selected environment so the backend auto-joins its project", async () => {
    const user = userEvent.setup();
    renderPage();

    await user.type(await screen.findByLabelText("Name"), "cache-1");
    await user.click(screen.getByRole("combobox", { name: "Project" }));
    await user.click(await screen.findByRole("option", { name: "Commerce" }));
    await user.click(screen.getByRole("combobox", { name: "Environment" }));
    await user.click(await screen.findByRole("option", { name: "Production" }));
    await user.click(
      screen.getByRole("button", { name: "Create Key Value Instance" }),
    );

    expect(create).toHaveBeenCalledWith(
      expect.objectContaining({ environmentId: "env-1" }),
    );
  });

  // Render's `/project/<id>/environment/<envId>/new/redis` (w1/m684).
  it("opens with an environment's project and environment chosen", async () => {
    const user = userEvent.setup();
    renderPage({ initialProjectId: "prj-1", initialEnvironmentId: "env-1" });
    expect(
      await screen.findByRole("combobox", { name: "Project" }),
    ).toHaveTextContent("Commerce");
    expect(
      screen.getByRole("combobox", { name: "Environment" }),
    ).toHaveTextContent("Production");
    await user.type(screen.getByLabelText("Name"), "cache-1");
    await user.click(
      screen.getByRole("button", { name: "Create Key Value Instance" }),
    );
    expect(create).toHaveBeenCalledWith(
      expect.objectContaining({ environmentId: "env-1" }),
    );
  });

  // Render's `/project/<id>/new/redis` (w3/148): project chosen, environment
  // left for the user to pick.
  it("opens with a project chosen when only initialProjectId is given", async () => {
    renderPage({ initialProjectId: "prj-1" });
    expect(
      await screen.findByRole("combobox", { name: "Project" }),
    ).toHaveTextContent("Commerce");
    expect(
      screen.getByRole("combobox", { name: "Environment" }),
    ).toHaveTextContent("No environment");
  });

  // Render's Free Key Value is in memory with no disk (w4/m726): on Free the
  // persistence control is locked at Off, as Render's form locks it, and a
  // paid plan gets the choice back. Render's plan list carries no Key Value
  // Free note (`[REDIS]: null`, read 2026-12-28, w37/067), on any plan.
  it("locks persistence at Off on Free with no Free note under the plans, and restores the choice on a paid plan", async () => {
    const user = userEvent.setup();
    const { container } = renderPage();

    await user.type(await screen.findByLabelText("Name"), "cache-free");
    // Free is the default (first) plan, so no plan click needed.
    const persistence = screen.getByRole("combobox", {
      name: "Persistence Mode",
    });
    expect(persistence).toBeDisabled();
    expect(persistence).toHaveTextContent("Off");
    expect(
      screen.getByText(
        "Free instances aren't backed by a persistent disk, so persistence is Off.",
      ),
    ).toBeInTheDocument();
    const plans = container.querySelector<HTMLElement>(
      '[data-page-section="plan-picker"]',
    )!;
    expect(within(plans).getByRole("radiogroup")).toBeVisible();
    expect(plans).not.toHaveTextContent("Free instances");

    await user.click(screen.getByRole("radio", { name: /Starter/ }));
    expect(persistence).not.toBeDisabled();
    expect(persistence).toHaveTextContent("Journal + Snapshot");

    await user.click(screen.getByRole("radio", { name: /Free/ }));
    expect(persistence).toBeDisabled();
    expect(plans).not.toHaveTextContent("Free instances");
    // Maxmemory Policy stays the user's choice on Free: Render's form
    // disables only Persistence Mode (w4/765, its dashboard bundle read
    // 2026-12-01).
    const policy = screen.getByRole("combobox", { name: "Maxmemory Policy" });
    expect(policy).toBeEnabled();
    await user.click(policy);
    await user.click(screen.getByRole("option", { name: "noeviction" }));
    await user.click(
      screen.getByRole("button", { name: "Create Key Value Instance" }),
    );
    expect(create).toHaveBeenCalledWith(
      expect.objectContaining({
        plan: "free",
        persistenceMode: "off",
        maxmemoryPolicy: "noeviction",
      }),
    );
  });

  it("lands on the immutable id returned by a successful create", async () => {
    const user = userEvent.setup();
    const { router } = renderPage();

    await user.type(await screen.findByLabelText("Name"), "friendly-cache");
    await user.click(
      screen.getByRole("button", { name: "Create Key Value Instance" }),
    );

    await waitFor(() =>
      expect(router.state.location.pathname).toBe("/keyvalue/red-returned-id"),
    );
  });

  it("does not navigate when create fails", async () => {
    create.mockResolvedValueOnce(null);
    const user = userEvent.setup();
    const { router } = renderPage();

    await user.type(await screen.findByLabelText("Name"), "friendly-cache");
    await user.click(
      screen.getByRole("button", { name: "Create Key Value Instance" }),
    );

    await waitFor(() => expect(create).toHaveBeenCalled());
    expect(router.state.location.pathname).toBe("/keyvalue/new");
    expect(screen.getByLabelText("Name")).toHaveValue("friendly-cache");
  });
});

// w4/330 (a771): while the catalog first loaded, the plan region was an empty
// 0px radiogroup, then three 70px cards pushed the version control 70px down
// (234px on a phone). It now previews three inert tier slots — the ready
// grid's shape — and swaps to the real cards with the draft intact.
describe("NewKeyValuePage plan region while the catalog loads (w4/330)", () => {
  afterEach(() => {
    instanceTypesState.loading = false;
  });

  it("previews the collapsed list's inert rows, then the real rows with the draft kept", async () => {
    const user = userEvent.setup();
    instanceTypesState.instanceTypes = [];
    instanceTypesState.loading = true;
    const { container } = renderPage();
    await screen.findByText("Compute Plan");
    const preview = container.querySelector('[aria-hidden="true"].rounded-lg');
    // The route skeleton's rows: the four a create list shows before "Show
    // all plans" (of the catalog's nine), each with the ready row's radio,
    // name, specs (connection limit included, w6/m459) and price, and the
    // button's slot.
    expect(KEY_VALUE_PLAN_SLOTS).toBeGreaterThan(CREATE_PLAN_ROWS + 1);
    const rows = Array.from(preview!.children).filter((child) =>
      child.className.includes("rounded-md border"),
    );
    expect(rows).toHaveLength(CREATE_PLAN_ROWS);
    for (const row of rows) {
      expect(row.children).toHaveLength(3);
      expect(row.querySelectorAll('[data-slot="skeleton"]')).toHaveLength(5);
    }
    expect(screen.queryByRole("radiogroup")).toBeNull();
    await user.type(screen.getByLabelText("Name"), "qa-a771-previe");
    const submit = screen.getByRole("button", {
      name: "Create Key Value Instance",
    });
    expect(submit).toBeDisabled();
    expect(submit).toHaveAccessibleDescription("Loading plans…");

    instanceTypesState.instanceTypes = [FREE, STARTER];
    instanceTypesState.loading = false;
    await user.type(screen.getByLabelText("Name"), "w"); // any render
    expect(screen.getByLabelText("Name")).toHaveValue("qa-a771-preview");
    expect(screen.getByRole("radio", { name: /Free/ })).toHaveAttribute(
      "aria-checked",
      "true",
    );
    // Each card states its plan's connection limit beside its RAM, as on
    // Render's /new/redis cards, read from the catalog (w6/m459).
    expect(screen.getByRole("radio", { name: /Free/ })).toHaveTextContent(
      "50 connections",
    );
    expect(screen.getByRole("radio", { name: /Starter/ })).toHaveTextContent(
      "250 connections",
    );
    expect(submit).toBeEnabled();
  });

  it("explains a settled failed catalog and retries it in place (w4/m218)", async () => {
    const user = userEvent.setup();
    instanceTypesState.instanceTypes = [];
    instanceTypesState.loading = false;
    instanceTypesState.error = new Error("catalog unavailable");
    retryCatalog.mockClear();
    renderPage();
    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent("Plans couldn't load");
    expect(screen.queryByRole("radiogroup")).toBeNull();
    await user.type(screen.getByLabelText("Name"), "qa-a785-kv");
    await user.click(within(alert).getByRole("button", { name: "Try again" }));
    expect(retryCatalog).toHaveBeenCalledOnce();
    expect(screen.getByLabelText("Name")).toHaveValue("qa-a785-kv");
    instanceTypesState.error = undefined;
  });
});

// w4/m219: the form's fields sit inside the hydration fieldset, so the server
// HTML cannot take a name its hydration would wipe.
it("keeps the Key Value form inside the hydration fieldset (w4/m219)", async () => {
  renderPage();
  const fieldset = (await screen.findByLabelText("Name")).closest("fieldset");
  expect(fieldset).not.toBeNull();
  expect(fieldset).not.toBeDisabled(); // a client render is hydrated
});

// w27/m1141: the page and its frame draw one list of fields, at `/new/…` and
// at an environment's URL.
describe("the New Key Value page and its loading frame", () => {
  const FIELDS = [
    "name",
    "project-environment",
    "data-center",
    "memory-policy",
    "persistence",
    "plan-picker",
    "public-access",
  ];

  const drawBoth = async (inEnvironment: boolean) => {
    const page = renderPage(
      inEnvironment
        ? { initialProjectId: "prj-1", initialEnvironmentId: "env-1" }
        : {},
    );
    await screen.findByRole("heading", { level: 1 });
    const frame = render(
      <ApolloProvider client={client}>
        <KeyValueCreatePageSkeleton environmentChosen={inEnvironment} />
      </ApolloProvider>,
    );
    // The page, without the app shell around it.
    const own = page.container.querySelector("[data-page-scroll]")!;
    return expectSameSections(own, frame.container);
  };

  it.each([
    ["at its own URL", false, false, FIELDS],
    [
      "for a workspace's first resource",
      false,
      true,
      FIELDS.filter((field) => field !== "project-environment"),
    ],
    ["at an environment's URL", true, false, FIELDS],
    ["for the first resource at an environment's URL", true, true, FIELDS],
  ])("draw the same fields %s", async (_, inEnvironment, first, fields) => {
    vi.mocked(useFirstResource).mockReturnValue(first);
    expect(await drawBoth(inEnvironment)).toEqual([
      "page-header",
      ...fields,
      "page-footer",
    ]);
  });

  // Render's New Key Value has View docs in its title bar (`titleRight` in
  // `NewRedis-*.js`, read 2026-12-28), where a Free store's limits are a
  // click away now that the plan list carries no Free note (w37/067). The
  // frame, with Free preselected, draws the same header and no note.
  it("open bex's Key Value docs from the title bar, with no Free note in the frame", async () => {
    const page = renderPage();
    await screen.findByRole("heading", { level: 1 });
    const frame = render(
      <ApolloProvider client={client}>
        <KeyValueCreatePageSkeleton />
      </ApolloProvider>,
    );
    for (const root of [page.container, frame.container]) {
      const header = root.querySelector<HTMLElement>("[data-page-header]")!;
      const docs = within(header).getByRole("link", {
        name: "View docs",
        hidden: true,
      });
      expect(docs).toHaveAttribute(
        "href",
        "https://bex.co/docs/platform/key-value",
      );
      expect(docs).toHaveAttribute("target", "_blank");
    }
    const framePlans = frame.container.querySelector(
      '[data-skeleton-region="plan-picker"]',
    );
    expect(framePlans).not.toBeNull();
    expect(framePlans).not.toHaveTextContent("Free instances");
  });
});

// w3-routine/351: Enter did nothing here, where Render's form submits.
describe("NewKeyValuePage's Enter", () => {
  it("creates one instance from Name, and none without a name", async () => {
    const next = held<void>();
    opening = next.promise;
    const user = userEvent.setup();
    renderPage();
    const name = await screen.findByLabelText("Name");
    await user.type(name, "{Enter}");
    expect(create).not.toHaveBeenCalled();

    await user.type(name, "cache");
    await expectEnterCreatesOnce({
      user,
      field: name,
      create,
      created: "red-1",
    });
    next.release();
    expect(await screen.findByText("Key Value destination")).toBeVisible();
  });

  it("creates again after a create that failed", async () => {
    create.mockResolvedValueOnce(null);
    const user = userEvent.setup();
    renderPage();
    await user.type(await screen.findByLabelText("Name"), "cache{Enter}");
    expect(await screen.findByLabelText("Name")).toHaveFocus();
    await user.keyboard("{Enter}");
    expect(create).toHaveBeenCalledTimes(2);
  });
});
