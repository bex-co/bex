import { describe, it, expect, vi, beforeAll, beforeEach } from "vitest";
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
import { NewDatabasePage } from "@/features/databases/pages/new-database-page";
import { DatabaseCreatePageSkeleton } from "@/common/components/datastore-create-skeletons";
import { expectSameSections } from "@/test/page-sections";
import { expectEnterCreatesOnce, held } from "@/test/enter-creates-once";
import { expectPressMarksFields } from "@/test/press-marks-fields";
import { useFirstResource } from "@/features/projects/hooks/use-first-resource";
import type { DatabaseInstanceTypeView } from "@/features/databases/types";
import type { UseCreateDatabaseResult } from "@/features/databases/hooks/use-create-database";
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
  instanceTypes: DatabaseInstanceTypeView[];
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

vi.mock("@/features/databases/hooks/use-database-instance-types", () => ({
  useDatabaseInstanceTypes: () => instanceTypesState,
}));

const create = vi.fn();
const createState: Pick<
  UseCreateDatabaseResult,
  "capLimit" | "capLimitUpgrade"
> = { capLimit: null, capLimitUpgrade: true };
vi.mock("@/features/databases/hooks/use-create-database", () => ({
  useCreateDatabase: (): UseCreateDatabaseResult => ({
    create,
    dryRun: vi.fn(),
    busy: false,
    ...createState,
  }),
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

const FREE: DatabaseInstanceTypeView = {
  id: "free",
  name: "Free",
  cpu: "100m",
  memory: "256Mi",
  storageGB: 1,
  maxStorageGB: 1,
  supportsDiskAutoscaling: false,
  supportsConnectionPooling: false,
  maxReadReplicas: 0,
  readReplicaMinStorageGB: 10,
  supportsHighAvailability: false,
  monthlyUsd: "0.00",
  storageMonthlyUsdPerGB: "0.00",
};
const BASIC: DatabaseInstanceTypeView = {
  id: "basic-1gb",
  name: "Basic 1GB",
  cpu: "500m",
  memory: "1Gi",
  storageGB: 5,
  maxStorageGB: 16384,
  supportsDiskAutoscaling: true,
  supportsConnectionPooling: true,
  maxReadReplicas: 5,
  readReplicaMinStorageGB: 10,
  supportsHighAvailability: false,
  monthlyUsd: "14.00",
  storageMonthlyUsdPerGB: "0.21",
};

/** Holds the new database's page while it loads. */
let opening: Promise<void> | undefined;

function renderPage(props: React.ComponentProps<typeof NewDatabasePage> = {}) {
  const rootRoute = createRootRoute();
  const newRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/new/database",
    component: () => <NewDatabasePage {...props} />,
  });
  const detailRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/databases/$databaseId",
    loader: () => opening,
    component: () => <p>Database destination</p>,
  });
  const overviewRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/",
    component: () => <p>Overview</p>,
  });
  const planRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/billing/update-plan",
    component: () => <p>Change plan</p>,
  });
  const router = createRouter({
    routeTree: rootRoute.addChildren([
      newRoute,
      detailRoute,
      overviewRoute,
      planRoute,
    ]),
    history: createMemoryHistory({ initialEntries: ["/new/database"] }),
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

const submitButton = () =>
  screen.getByRole("button", { name: "Create database" });
const pickPlan = (user: ReturnType<typeof userEvent.setup>, name: RegExp) =>
  user.click(screen.getByRole("radio", { name }));

beforeEach(() => {
  opening = undefined;
  instanceTypesState.instanceTypes = [FREE, BASIC];
  instanceTypesState.loading = false;
  instanceTypesState.error = undefined;
  createState.capLimit = null;
  createState.capLimitUpgrade = true;
  create.mockReset();
  create.mockResolvedValue("dpg-returned-id");
});

describe("NewDatabasePage", () => {
  // Render's New Postgres is a full page on the shared create template, the
  // submit in the pinned action bar (live capture 2026-11-21).
  it("is a full create page titled New Postgres, with no dialog", async () => {
    const { container } = renderPage();
    expect(
      await screen.findByRole("heading", { level: 1, name: "New Postgres" }),
    ).toBeInTheDocument();
    expect(screen.queryByRole("dialog")).toBeNull();
    const footer = container.querySelector("[data-page-footer]");
    expect(footer).toHaveClass("sticky");
    expect(
      within(footer as HTMLElement).getByRole("button", {
        name: "Create database",
      }),
    ).toBeInTheDocument();
    // Database and User are optional, as on Render.
    expect(screen.getAllByText("Optional").length).toBeGreaterThanOrEqual(2);
  });

  // w10/m1021: where Render's form has a Region picker, the page states the
  // data center the database will run in, as bex-api's DefaultDataCenter
  // names it, and offers no region (ADR128).
  it("states the data center the database will run in, and offers no region", async () => {
    let forget = answerDefaultDataCenter(client);
    try {
      const { unmount } = renderPage();
      await screen.findByRole("heading", { level: 1, name: "New Postgres" });
      await expectDataCenterRowAndNoRegion("Falkenstein, Germany");
      unmount();
      forget();

      // A data center this dashboard does not know reads as the API names it.
      forget = answerDefaultDataCenter(client, {
        __typename: "DataCenter",
        id: "xyz9",
        name: "Elsewhere, Mars",
      });
      renderPage();
      await expectDataCenterRowAndNoRegion("Elsewhere, Mars");
    } finally {
      forget();
    }
  });

  it("refuses no name but an empty one", async () => {
    create.mockResolvedValue(null);
    const user = userEvent.setup();
    renderPage();
    const input = await screen.findByLabelText("Name");
    expect(input).toHaveAttribute("aria-invalid", "false");

    // Any other name is accepted, as on Render (w6/465), even one shaped like
    // a resource ID (w5/m118 reversed w8/049).
    for (const name of [" ", "x".repeat(101), "dpg-abcdefghij0123456789"]) {
      await user.click(input);
      await user.paste(name);
      expect(input).toHaveAttribute("aria-invalid", "false");
      await user.click(submitButton());
      expect(create).toHaveBeenLastCalledWith(
        expect.objectContaining({ name }),
      );
      // Render's form marks it as soon as it is emptied.
      await user.clear(input);
      expect(input).toHaveAccessibleDescription(/Required/);
    }
    expect(create).toHaveBeenCalledTimes(3);
  });

  // w3-routine/m836: Create was off until the form was complete, where Render's
  // takes the press and marks what is missing.
  it("marks an empty name and a refused user and database when pressed, then creates", async () => {
    const user = userEvent.setup();
    renderPage();
    await user.type(await screen.findByLabelText("User"), "postgres");
    await user.type(screen.getByLabelText("Database"), "Orders-Data");
    await expectPressMarksFields({
      user,
      button: submitButton,
      create,
      fields: {
        Name: { says: "Required", fill: "shop-db" },
        Database: { says: "lowercase", fill: "orders" },
        User: { says: "reserved by PostgreSQL", fill: "orders_owner" },
      },
    });
    await user.click(submitButton());
    expect(create).toHaveBeenCalledExactlyOnceWith(
      expect.objectContaining({
        name: "shop-db",
        databaseName: "orders",
        databaseUser: "orders_owner",
      }),
    );
  });

  // w4/m170: names PostgreSQL owns are refused with their own message.
  it("refuses a reserved database user or name", async () => {
    const user = userEvent.setup();
    renderPage();
    await user.type(await screen.findByLabelText("Name"), "shop-db");
    const refused = async (label: string) => {
      await user.click(submitButton());
      expect(create).not.toHaveBeenCalled();
      expect(screen.getByLabelText(label)).toHaveFocus();
    };

    await user.type(screen.getByLabelText("User"), "postgres");
    expect(
      screen.getByText(
        "“postgres” is reserved by PostgreSQL. Choose another name.",
      ),
    ).toBeInTheDocument();
    await refused("User");

    // w6/290: datadog is Datadog monitoring's, and Render's own usernames,
    // refused for a new credential, are a database user Render's create
    // form accepts.
    await user.clear(screen.getByLabelText("User"));
    await user.type(screen.getByLabelText("User"), "datadog");
    expect(
      screen.getByText(
        "“datadog” is reserved for Datadog monitoring. Choose another name.",
      ),
    ).toBeInTheDocument();
    await refused("User");
    for (const owner of ["render", "primaryuser"]) {
      await user.clear(screen.getByLabelText("User"));
      await user.type(screen.getByLabelText("User"), owner);
      expect(screen.queryByText(/is reserved/)).toBeNull();
      expect(screen.getByLabelText("User")).toHaveAttribute(
        "aria-invalid",
        "false",
      );
    }

    await user.clear(screen.getByLabelText("User"));
    await user.type(screen.getByLabelText("Database"), "template1");
    expect(
      screen.getByText(
        "“template1” is reserved by PostgreSQL. Choose another name.",
      ),
    ).toBeInTheDocument();
    await refused("Database");

    await user.clear(screen.getByLabelText("Database"));
    await user.type(screen.getByLabelText("Database"), "orders_data");
    await user.click(submitButton());
    expect(create).toHaveBeenCalledTimes(1);
  });

  it("submits with the default plan and the default version, 18, and lands on the new database", async () => {
    const user = userEvent.setup();
    const { router } = renderPage();
    await user.type(await screen.findByLabelText("Name"), "shop-db");
    await user.click(submitButton());

    // plan defaults to the catalog's first tier; the version is the one the
    // form shows, PostgreSQL 18, though 19 is offered; an empty disk field
    // becomes 0 (bex-api stores the plan's default).
    expect(create).toHaveBeenCalledWith({
      name: "shop-db",
      databaseName: "",
      databaseUser: "",
      plan: "free",
      version: "18",
      diskSizeGB: 0,
      diskAutoscaling: false,
      public: true,
      highAvailability: false,
      environmentId: undefined,
    });
    await waitFor(() =>
      expect(router.state.location.pathname).toBe("/databases/dpg-returned-id"),
    );
  });

  // w3/m748: PostgreSQL 19 for new databases, as Render's form offers it:
  // every version listed newest first, the default one (18) preselected, and
  // no separate "default" entry.
  it("lists PostgreSQL 19 above 18 with 18 selected, and creates on 19 when it is chosen", async () => {
    const user = userEvent.setup();
    renderPage();
    await user.type(await screen.findByLabelText("Name"), "shop-db");
    const picker = screen.getByRole("combobox", { name: "PostgreSQL Version" });
    expect(picker).toHaveTextContent("PostgreSQL 18");

    await user.click(picker);
    const options = (await screen.findAllByRole("option")).map(
      (option) => option.textContent,
    );
    expect(options).toEqual([
      "PostgreSQL 19",
      "PostgreSQL 18",
      "PostgreSQL 17",
      "PostgreSQL 16",
      "PostgreSQL 15",
      "PostgreSQL 14",
      "PostgreSQL 13",
    ]);
    expect(
      screen.getByRole("option", { name: "PostgreSQL 18" }),
    ).toHaveAttribute("aria-selected", "true");

    await user.click(screen.getByRole("option", { name: "PostgreSQL 19" }));
    expect(picker).toHaveTextContent("PostgreSQL 19");
    await user.click(submitButton());
    expect(create).toHaveBeenCalledWith(
      expect.objectContaining({ name: "shop-db", version: "19" }),
    );
  });

  it("keeps the form in place when create fails", async () => {
    create.mockResolvedValueOnce(null);
    const user = userEvent.setup();
    const { router } = renderPage();
    await user.type(await screen.findByLabelText("Name"), "friendly-name");
    await user.click(submitButton());

    await waitFor(() => expect(create).toHaveBeenCalled());
    expect(router.state.location.pathname).toBe("/new/database");
    expect(screen.getByLabelText("Name")).toHaveValue("friendly-name");
  });

  it("returns to the overview on Cancel", async () => {
    const user = userEvent.setup();
    const { router } = renderPage();
    await user.click(await screen.findByRole("button", { name: "Cancel" }));
    await waitFor(() => expect(router.state.location.pathname).toBe("/"));
  });

  // w6/m1098: Render's optional Datadog API Key and Datadog Region follow the
  // version, with its help texts and site list; the region goes only with a
  // key.
  it("offers Render's Datadog fields after the version and sends the region only with a key", async () => {
    const user = userEvent.setup();
    renderPage();
    await user.type(await screen.findByLabelText("Name"), "shop-db");
    const key = screen.getByLabelText("Datadog API Key");
    const region = screen.getByRole("combobox", { name: "Datadog Region" });
    // A plain text field, as Render's is.
    expect((key as HTMLInputElement).type).toBe("text");
    expect(key).toHaveAccessibleDescription(
      "The API key to use for sending metrics to Datadog. Setting this will enable Datadog monitoring.",
    );
    expect(
      screen.getByText("The region key to use for sending metrics to Datadog."),
    ).toBeInTheDocument();
    expect(region).toHaveTextContent("US1 (default)");
    const version = screen.getByRole("combobox", {
      name: "PostgreSQL Version",
    });
    const plans = screen.getByRole("radiogroup");
    expect(
      version.compareDocumentPosition(key) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    expect(
      region.compareDocumentPosition(plans) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();

    // A region alone sends nothing. (The create fails, so the form stays.)
    create.mockResolvedValueOnce(null);
    await user.click(region);
    expect(
      screen.getAllByRole("option").map((option) => option.textContent),
    ).toEqual(["US1 (default)", "US3", "US5", "EU"]);
    await user.click(screen.getByRole("option", { name: "US5" }));
    await user.click(submitButton());
    const keyless = create.mock.calls[0]?.[0] as Record<string, unknown>;
    expect("datadogApiKey" in keyless).toBe(false);
    expect("datadogSite" in keyless).toBe(false);

    await user.type(key, " dd-key ");
    await user.click(submitButton());
    expect(create).toHaveBeenLastCalledWith(
      expect.objectContaining({ datadogApiKey: "dd-key", datadogSite: "US5" }),
    );
  });

  // w4/553: as on Render, a new database is reachable from any address until
  // restricted; switching Public access off creates it private.
  it("creates a public database unless Public access is switched off", async () => {
    const user = userEvent.setup();
    const { container } = renderPage();
    const toggle = await screen.findByRole("switch", { name: "Public Access" });
    expect(toggle).toBeChecked();
    expect(container).toHaveTextContent("from any IP address");
    await user.click(toggle);
    expect(container).toHaveTextContent("External connections are blocked.");
    expect(toggle).toHaveAccessibleDescription(
      /External connections are blocked/,
    );
    await user.type(screen.getByLabelText("Name"), "private-db");
    await user.click(submitButton());
    expect(create).toHaveBeenCalledWith(
      expect.objectContaining({ name: "private-db", public: false }),
    );
  });

  // w3-routine/305: Render's form offers storage autoscaling between Storage
  // and High Availability, off, with what it does beside the switch.
  it("creates with disk autoscaling only when it is switched on", async () => {
    const user = userEvent.setup();
    renderPage();
    await user.type(await screen.findByLabelText("Name"), "shop-db");
    await pickPlan(user, /Basic 1GB/);
    const autoscaling = screen.getByRole("switch", {
      name: "Disk autoscaling",
    });
    expect(autoscaling).not.toBeChecked();
    expect(autoscaling).toHaveAccessibleDescription(
      "At 90% full, storage grows by 50%, rounded up to 5 GB. Increases are permanent and limited to once every 6 hours.",
    );
    expect(screen.getByRole("link", { name: "Learn more" })).toHaveAttribute(
      "href",
      "https://bex.co/docs/platform/postgres#storage",
    );
    expect(
      screen
        .getByRole("spinbutton", { name: "Storage" })
        .compareDocumentPosition(autoscaling) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    expect(
      autoscaling.compareDocumentPosition(
        screen.getByRole("switch", { name: "High Availability" }),
      ) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();

    // Off, it is not asked for. (The create fails, so the form stays.)
    create.mockResolvedValueOnce(null);
    await user.click(submitButton());
    expect(create).toHaveBeenLastCalledWith(
      expect.objectContaining({ plan: "basic-1gb", diskAutoscaling: false }),
    );
    await user.click(autoscaling);
    expect(autoscaling).toBeChecked();
    await user.click(submitButton());
    expect(create).toHaveBeenLastCalledWith(
      expect.objectContaining({ plan: "basic-1gb", diskAutoscaling: true }),
    );
  });

  it("drops disk autoscaling on Free, whose storage is fixed, and says why", async () => {
    const user = userEvent.setup();
    renderPage();
    await user.type(await screen.findByLabelText("Name"), "shop-db");
    const autoscaling = () =>
      screen.getByRole("switch", { name: "Disk autoscaling" });
    // Free is preselected.
    expect(autoscaling()).toBeDisabled();
    expect(autoscaling()).toHaveAccessibleDescription(
      /Free does not support disk autoscaling\. Choose a paid plan\.$/,
    );

    await pickPlan(user, /Basic 1GB/);
    expect(screen.queryByText(/does not support disk autoscaling/)).toBeNull();
    await user.click(autoscaling());
    await pickPlan(user, /^Free/);
    expect(autoscaling()).not.toBeChecked();
    expect(autoscaling()).toBeDisabled();
    await user.click(submitButton());
    expect(create).toHaveBeenCalledWith(
      expect.objectContaining({ plan: "free", diskAutoscaling: false }),
    );
  });

  // w2/m171: the ≥1-CPU plans offer high availability at create, as on
  // Render; a plan below 1 CPU shows the switch off, disabled and explained,
  // and never sends it — bex-api's own rule, read from the catalog.
  it("offers high availability only on a plan that supports it", async () => {
    const ONE_CPU: DatabaseInstanceTypeView = {
      ...BASIC,
      id: "1c-2g",
      name: "1c-2g",
      cpu: "1",
      memory: "2Gi",
      storageGB: 10,
      supportsHighAvailability: true,
      monthlyUsd: "28.00",
    };
    instanceTypesState.instanceTypes = [FREE, BASIC, ONE_CPU];
    const user = userEvent.setup();
    renderPage();
    await user.type(await screen.findByLabelText("Name"), "shop-db");

    const ha = () => screen.getByRole("switch", { name: "High Availability" });
    expect(ha()).toBeDisabled();
    expect(ha()).toHaveAccessibleDescription(
      /Free does not offer high availability\. Choose a plan with at least 1 CPU\./,
    );

    await pickPlan(user, /^1c-2g/);
    expect(ha()).toBeEnabled();
    await user.click(ha());
    expect(ha()).toBeChecked();

    // Back to a plan below 1 CPU: off, disabled, not sent.
    await pickPlan(user, /Basic 1GB/);
    expect(ha()).not.toBeChecked();
    expect(ha()).toBeDisabled();

    await pickPlan(user, /^1c-2g/);
    expect(ha()).toBeChecked();
    await user.click(submitButton());
    expect(create).toHaveBeenCalledWith(
      expect.objectContaining({ plan: "1c-2g", highAvailability: true }),
    );
  });

  // The switch remembers the choice across plans, but a create on a plan
  // below 1 CPU must never carry it: bex-api would refuse the whole create.
  it("does not send HA switched on for a 1-CPU plan when the create is on a smaller one", async () => {
    instanceTypesState.instanceTypes = [
      FREE,
      BASIC,
      {
        ...BASIC,
        id: "pro-4gb",
        name: "Pro 4GB",
        cpu: "1",
        memory: "4Gi",
        storageGB: 10,
        supportsHighAvailability: true,
      },
    ];
    const user = userEvent.setup();
    renderPage();
    await user.type(await screen.findByLabelText("Name"), "shop-db");

    await pickPlan(user, /Pro 4GB/);
    await user.click(screen.getByRole("switch", { name: "High Availability" }));
    await pickPlan(user, /Basic 1GB/);
    await user.click(submitButton());
    expect(create).toHaveBeenCalledWith(
      expect.objectContaining({ plan: "basic-1gb", highAvailability: false }),
    );
  });

  it("submits the name as typed (w6/465)", async () => {
    const user = userEvent.setup();
    renderPage();
    await user.type(await screen.findByLabelText("Name"), " Shop DB ");
    await user.click(submitButton());

    expect(create).toHaveBeenCalledWith(
      expect.objectContaining({ name: " Shop DB " }),
    );
  });

  // w4/376: Free's disk is fixed at 1 GB. The row states it in words rather
  // than showing an input that looks editable but ignores typing, and a
  // "between 1 and 1 GB" range message never appears.
  it("states Free's fixed disk as text and never a one-value range error", async () => {
    const user = userEvent.setup();
    renderPage();
    await user.type(await screen.findByLabelText("Name"), "shop-db");

    expect(screen.queryByRole("spinbutton")).toBeNull();
    expect(
      screen.getByText(
        "This plan includes a fixed 1 GB disk. Choose a larger plan to set storage yourself.",
      ),
    ).toBeInTheDocument();
    expect(screen.queryByText(/between 1 and 1 GB/i)).toBeNull();
    expect(submitButton()).toBeEnabled();
    await user.click(submitButton());
    expect(create).toHaveBeenCalledWith(
      expect.objectContaining({ plan: "free", diskSizeGB: 0 }),
    );
  });

  it("uses the selected tier's disk bounds and retains the entered size across plan changes", async () => {
    instanceTypesState.instanceTypes = [FREE, { ...BASIC, maxStorageGB: 25 }];
    const user = userEvent.setup();
    renderPage();
    await user.type(await screen.findByLabelText("Name"), "shop-db");
    await pickPlan(user, /Basic 1GB/);
    const disk = () => screen.getByRole("spinbutton", { name: "Storage" });
    expect(disk()).toHaveAttribute("min", "1");
    expect(disk()).toHaveAttribute("max", "25");
    await user.type(disk(), "26");
    expect(screen.getByText(/between 1 and 25 GB/i)).toBeVisible();
    expect(disk()).toHaveAttribute("aria-invalid", "true");
    await user.clear(disk());
    await user.type(disk(), "25");
    expect(disk()).toHaveAttribute("aria-invalid", "false");
    // Free's disk is fixed (w4/376): it reads 1 GB and creates, while the
    // entered size is kept for when a paid plan is chosen again.
    await pickPlan(user, /^Free/);
    expect(screen.queryByRole("spinbutton")).toBeNull();
    expect(
      screen.getByText(
        "This plan includes a fixed 1 GB disk. Choose a larger plan to set storage yourself.",
      ),
    ).toBeInTheDocument();
    expect(submitButton()).toBeEnabled();
    await pickPlan(user, /Basic 1GB/);
    expect(disk()).toHaveValue(25);
    expect(create).not.toHaveBeenCalled();
  });

  it("waits for the selected tier's storage limit before allowing creation", async () => {
    instanceTypesState.instanceTypes = [{ ...BASIC, maxStorageGB: null }];
    const user = userEvent.setup();
    renderPage();
    await user.type(await screen.findByLabelText("Name"), "shop-db");
    expect(screen.getByRole("spinbutton", { name: "Storage" })).toBeDisabled();
    expect(submitButton()).toBeDisabled();
    expect(submitButton()).toHaveAccessibleDescription(
      "Plans aren't available right now.",
    );
    expect(create).not.toHaveBeenCalled();
  });

  it("submits the selected environment so the backend auto-joins its project", async () => {
    const user = userEvent.setup();
    renderPage();
    await user.type(await screen.findByLabelText("Name"), "shop-db");
    await user.click(screen.getByRole("combobox", { name: "Project" }));
    await user.click(await screen.findByRole("option", { name: "Commerce" }));
    await user.click(screen.getByRole("combobox", { name: "Environment" }));
    await user.click(await screen.findByRole("option", { name: "Production" }));
    await user.click(submitButton());

    expect(create).toHaveBeenCalledWith(
      expect.objectContaining({ environmentId: "env-1" }),
    );
  });

  // Render's `/project/<id>/environment/<envId>/new/database` (w1/m684).
  it("opens with an environment's project and environment chosen", async () => {
    const user = userEvent.setup();
    renderPage({ initialProjectId: "prj-1", initialEnvironmentId: "env-1" });
    expect(
      await screen.findByRole("combobox", { name: "Project" }),
    ).toHaveTextContent("Commerce");
    expect(
      screen.getByRole("combobox", { name: "Environment" }),
    ).toHaveTextContent("Production");
    await user.type(screen.getByLabelText("Name"), "shop-db");
    await user.click(submitButton());
    expect(create).toHaveBeenCalledWith(
      expect.objectContaining({ environmentId: "env-1" }),
    );
  });

  // Render's `/project/<id>/new/database` (w3/148): project chosen, environment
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

  // w4/156: the plans state their price at the point of choice, and the action
  // bar repeats the selected plan's figures, as on Render.
  it("prices each plan and summarizes the selected one in the action bar", async () => {
    const user = userEvent.setup();
    const { container } = renderPage();
    expect(
      await screen.findByRole("radio", { name: /Basic 1GB.*\$14\.00\/month/ }),
    ).toBeInTheDocument();
    const footer = container.querySelector<HTMLElement>("[data-page-footer]")!;
    expect(footer).toHaveTextContent("$0.00/month");
    await pickPlan(user, /Basic 1GB/);
    expect(footer).toHaveTextContent("1 GB RAM");
  });

  it("shows the workspace cap inline with its upgrade", async () => {
    createState.capLimit = "Your workspace has reached its Postgres limit.";
    const user = userEvent.setup();
    const { router } = renderPage();
    const alert = await screen.findByText(
      "Your workspace has reached its Postgres limit.",
    );
    await user.click(
      within(alert.closest('[role="alert"]') as HTMLElement).getByRole(
        "button",
      ),
    );
    // Render's plan page on Pro, coming back here (w3/m708).
    await waitFor(() =>
      expect(router.state.location.pathname).toBe("/billing/update-plan"),
    );
    expect(router.state.location.search).toEqual({
      plan: "professional",
      next: "/",
    });
  });
});

// w3-routine/286: the price an owner agrees to is the bill. bex bills storage
// and a standby like the primary (ADR030), so the action bar, the Monthly
// Total and the price beside each control follow every choice, in the
// arithmetic of the Plan page (plan-review.ts).
describe("NewDatabasePage's price (w3-routine/286)", () => {
  const ONE_CPU: DatabaseInstanceTypeView = {
    ...BASIC,
    id: "1c-2g",
    name: "1c-2g",
    cpu: "1",
    memory: "2Gi",
    storageGB: 10,
    supportsHighAvailability: true,
    monthlyUsd: "28.00",
  };

  async function openForm(...plans: DatabaseInstanceTypeView[]) {
    instanceTypesState.instanceTypes = plans;
    const user = userEvent.setup();
    const { container } = renderPage();
    await user.type(await screen.findByLabelText("Name"), "shop-db");
    const footer = container.querySelector<HTMLElement>("[data-page-footer]")!;
    return {
      user,
      footer,
      disk: () => screen.getByRole("spinbutton", { name: "Storage" }),
      ha: () => screen.getByRole("switch", { name: "High Availability" }),
      /** The bar's price, first among what the choice costs. */
      barPrice: () => footer.querySelector(".tabular-nums")?.textContent,
      total: () =>
        within(screen.getByRole("list", { name: "Monthly Total" }))
          .getAllByRole("listitem")
          .map((line) =>
            [...line.children].map((part) => part.textContent).join(" | "),
          ),
    };
  }

  it("adds the plan's own storage to a plan alone", async () => {
    const form = await openForm(BASIC);
    // $14.00 and the 5 GB it starts with at $0.21.
    expect(form.barPrice()).toBe("$15.05/month");
    expect(form.footer).toHaveTextContent("0.5 CPU1 GB RAM5 GB Storage");
    expect(form.total()).toEqual([
      "Compute Basic 1GB | $14.00/month",
      "Storage 5 GB | $1.05/month",
      "Total | $15.05/month",
    ]);
    expect(form.disk()).toHaveAccessibleDescription(/\$1\.05\/month$/);
  });

  it("follows the storage field", async () => {
    const form = await openForm(BASIC);
    await form.user.type(form.disk(), "15");
    expect(form.barPrice()).toBe("$17.15/month");
    expect(form.footer).toHaveTextContent("15 GB Storage");
    expect(form.disk()).toHaveAccessibleDescription(/\$3\.15\/month$/);
    await form.user.clear(form.disk());
    expect(form.barPrice()).toBe("$15.05/month");
  });

  // w3-routine/298: a plan's size is its default, not a minimum.
  it("creates 1 GB on a plan that starts with 10", async () => {
    const form = await openForm(ONE_CPU);
    await form.user.type(form.disk(), "1");
    expect(form.barPrice()).toBe("$28.21/month");
    await form.user.click(submitButton());
    expect(create).toHaveBeenCalledWith(
      expect.objectContaining({ plan: "1c-2g", diskSizeGB: 1 }),
    );
  });

  it("bills the standby its plan and its own copy of the storage", async () => {
    const form = await openForm(ONE_CPU);
    expect(form.barPrice()).toBe("$30.10/month");
    // The switch names its price before it is on, as Render's does.
    expect(form.ha()).toHaveAccessibleDescription(/\$28\.00\/month$/);

    await form.user.click(form.ha());
    expect(form.barPrice()).toBe("$60.20/month");

    await form.user.type(form.disk(), "500");
    expect(form.barPrice()).toBe("$266.00/month");
    expect(form.total()).toEqual([
      "Compute 1c-2g | $28.00/month",
      "Storage 500 GB (x2) | $210.00/month",
      "High Availability Enabled | $28.00/month",
      "Total | $266.00/month",
    ]);
    // Each control prices itself alone, as on Render: one instance's storage.
    expect(form.disk()).toHaveAccessibleDescription(/\$105\.00\/month$/);
    expect(form.ha()).toHaveAccessibleDescription(/\$28\.00\/month$/);

    await form.user.click(form.ha());
    expect(form.barPrice()).toBe("$133.00/month");
    expect(form.total()).toEqual([
      "Compute 1c-2g | $28.00/month",
      "Storage 500 GB | $105.00/month",
      "Total | $133.00/month",
    ]);
  });

  it("drops the standby on a plan that cannot run one", async () => {
    const form = await openForm(BASIC, ONE_CPU);
    await pickPlan(form.user, /^1c-2g/);
    await form.user.click(form.ha());
    await pickPlan(form.user, /Basic 1GB/);
    expect(form.barPrice()).toBe("$15.05/month");
    expect(form.ha()).not.toHaveAccessibleDescription(/\/month/);
  });

  it("bills nothing on Free, whose storage is included", async () => {
    const form = await openForm(FREE, BASIC);
    expect(form.barPrice()).toBe("$0.00/month");
    expect(form.footer).not.toHaveTextContent("Storage");
    expect(form.total()).toEqual([
      "Compute Free | $0.00/month",
      "Total | $0.00/month",
    ]);
  });

  it("shows no price while the storage value is invalid", async () => {
    const form = await openForm({ ...ONE_CPU, maxStorageGB: 25 });
    await form.user.type(form.disk(), "26");
    expect(form.barPrice()).toBe("—");
    // The bar says what was typed, not a size the plan would take.
    expect(form.footer).toHaveTextContent("26 GB Storage");
    expect(form.total()).toEqual([
      "Compute 1c-2g | $28.00/month",
      "Storage — | —",
      "Total | —",
    ]);
    await form.user.clear(form.disk());
    await form.user.type(form.disk(), "25");
    expect(form.barPrice()).toBe("$33.25/month");
  });

  it("does not pass the plan's price off as the total without a storage rate", async () => {
    const form = await openForm({ ...BASIC, storageMonthlyUsdPerGB: "" });
    expect(form.barPrice()).toBe("—");
    expect(form.total()).toEqual([
      "Compute Basic 1GB | $14.00/month",
      "Storage 5 GB | —",
      "Total | —",
    ]);
  });

  it("shows no price in the bar for a plan the sheet does not list", async () => {
    const form = await openForm({ ...BASIC, monthlyUsd: "" });
    expect(form.barPrice()).toBeUndefined();
    expect(form.footer).toHaveTextContent("1 GB RAM");
    expect(form.footer).not.toHaveTextContent("—");
    expect(form.total().at(-1)).toBe("Total | —");
  });

  it("goes to the storage field from the bar's storage", async () => {
    const form = await openForm(BASIC);
    await form.user.click(
      within(form.footer).getByRole("button", { name: "5 GB Storage" }),
    );
    expect(form.disk()).toHaveFocus();
  });

  it("holds the total's place while the catalog loads, and drops it when the catalog fails", async () => {
    instanceTypesState.loading = true;
    const loading = await openForm();
    expect(loading.total()).toEqual(["Compute  | ", "Total | "]);
    instanceTypesState.loading = false;
    await loading.user.type(screen.getByLabelText("Name"), "2"); // any render
    expect(screen.queryByRole("list", { name: "Monthly Total" })).toBeNull();
  });
});

// w4/m218 (a785): a failed catalog left an empty plan selector with no
// explanation. It now says so and re-reads in place, keeping the typed name.
describe("NewDatabasePage with a failed plan catalog (w4/m218)", () => {
  it("explains the failure, retries in place and keeps the name", async () => {
    instanceTypesState.instanceTypes = [];
    instanceTypesState.error = new Error("catalog unavailable");
    retryCatalog.mockClear();
    const user = userEvent.setup();
    renderPage();
    await user.type(await screen.findByLabelText("Name"), "shop-db");
    const alert = screen.getByRole("alert");
    expect(alert).toHaveTextContent("Plans couldn't load");
    expect(submitButton()).toBeDisabled();
    await user.click(within(alert).getByRole("button", { name: "Try again" }));
    expect(retryCatalog).toHaveBeenCalledOnce();

    instanceTypesState.instanceTypes = [FREE, BASIC];
    instanceTypesState.error = undefined;
    await user.type(screen.getByLabelText("Name"), "2"); // any render
    expect(screen.getByLabelText("Name")).toHaveValue("shop-db2");
    expect(screen.queryByText("Plans couldn't load")).toBeNull();
    expect(submitButton()).toBeEnabled();
  });

  it("previews the collapsed list's inert rows while the catalog first loads", async () => {
    instanceTypesState.instanceTypes = [];
    instanceTypesState.loading = true;
    renderPage();
    await screen.findByLabelText("Name");
    expect(screen.queryByRole("radiogroup")).toBeNull();
    expect(screen.queryByText("Plans couldn't load")).toBeNull();
    await userEvent.keyboard("{Enter}");
    expect(submitButton()).toBeDisabled();
    expect(submitButton()).toHaveAccessibleDescription("Loading plans…");
    expect(screen.queryByText(/^There are errors above/)).toBeNull();
  });
});

// w4/m727: Render's Postgres plan picker notes what Free means while Free is
// the selected plan; Free is preselected, so the note is there while the
// catalog first loads too, and a paid plan takes it away.
describe("NewDatabasePage's Free note (w4/m727)", () => {
  const NOTE =
    "Free databases expire after 30 days and are intended for testing and prototyping.";

  it("shows before the plan rows while Free is selected", async () => {
    const user = userEvent.setup();
    renderPage();
    const note = await screen.findByText(NOTE);
    const free = await screen.findByRole("radio", { name: /^Free/i });
    expect(
      note.compareDocumentPosition(free) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBe(Node.DOCUMENT_POSITION_FOLLOWING);

    await pickPlan(user, /Basic 1GB/);
    expect(screen.queryByText(NOTE)).toBeNull();
    await pickPlan(user, /^Free/);
    expect(screen.getByText(NOTE)).toBeInTheDocument();
  });

  it("is there while the catalog first loads, and absent with no Free plan", async () => {
    instanceTypesState.instanceTypes = [];
    instanceTypesState.loading = true;
    const loading = renderPage();
    await screen.findByLabelText("Name");
    expect(screen.getByText(NOTE)).toBeInTheDocument();
    loading.unmount();

    instanceTypesState.instanceTypes = [BASIC];
    instanceTypesState.loading = false;
    renderPage();
    await screen.findByRole("radiogroup");
    expect(screen.queryByText(NOTE)).toBeNull();
  });
});

// w27/m1141: the page and its frame draw one list of fields, at `/new/…` and
// at an environment's URL.
describe("the New Postgres page and its loading frame", () => {
  const FIELDS = [
    "name",
    "project-environment",
    "database-name",
    "database-user",
    "data-center",
    "version",
    "datadog-key",
    "datadog-region",
    "plan-picker",
    "storage",
    "disk-autoscaling",
    "high-availability",
    "public-access",
    "monthly-total",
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
        <DatabaseCreatePageSkeleton environmentChosen={inEnvironment} />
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

  // Render's New Postgres has View docs in its title bar (`titleRight` in
  // `NewDatabase-*.js`, read 2026-12-28, w37/067).
  it("open bex's Postgres docs from the title bar", async () => {
    const page = renderPage();
    await screen.findByRole("heading", { level: 1 });
    const frame = render(
      <ApolloProvider client={client}>
        <DatabaseCreatePageSkeleton />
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
        "https://bex.co/docs/platform/postgres",
      );
      expect(docs).toHaveAttribute("target", "_blank");
    }
  });
});

// w3-routine/351: Enter did nothing here, where Render's form submits.
describe("NewDatabasePage's Enter", () => {
  it("creates one database from Name, and none without a name", async () => {
    const next = held<void>();
    opening = next.promise;
    const user = userEvent.setup();
    renderPage();
    const name = await screen.findByLabelText("Name");
    await user.type(name, "{Enter}");
    expect(create).not.toHaveBeenCalled();

    await user.type(name, "orders");
    await expectEnterCreatesOnce({
      user,
      field: name,
      create,
      created: "dpg-1",
    });
    next.release();
    expect(await screen.findByText("Database destination")).toBeVisible();
  });

  it("creates none from Storage while its size is refused", async () => {
    const user = userEvent.setup();
    renderPage();
    await user.type(await screen.findByLabelText("Name"), "orders");
    await pickPlan(user, /Basic 1GB/);
    const storage = screen.getByRole("spinbutton");
    await user.type(storage, "99999{Enter}");
    expect(storage).toHaveAttribute("aria-invalid", "true");
    expect(storage).toHaveFocus();
    expect(create).not.toHaveBeenCalled();
    await user.clear(storage);
    await user.type(storage, "20{Enter}");
    expect(create).toHaveBeenCalledTimes(1);
  });
});
