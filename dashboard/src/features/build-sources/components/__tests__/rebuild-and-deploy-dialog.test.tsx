import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { CombinedGraphQLErrors } from "@apollo/client/errors";
import type { LinkedServicesQuery } from "@/graphql/definitions";
import { RebuildAndDeployDialog } from "../rebuild-and-deploy-dialog";

// Render's "Rebuild and deploy" dialog (w3/177), opened from a failed build's
// deploy page: its rows, what starts selected, the one build it sends and what
// each service's row reads afterwards.

type Service = NonNullable<
  NonNullable<LinkedServicesQuery["services"]>[number]
>;

const api = vi.hoisted(() => ({
  linked: {
    data: undefined as unknown,
    loading: false,
    error: undefined as Error | undefined,
    refetch: vi.fn(async () => ({})),
  },
  /** Each service's live deploy's build. */
  running: {} as Record<string, string>,
  mutate: vi.fn(),
  refetchQueries: vi.fn(async (_options: { include: unknown[] }) => []),
  toastSuccess: vi.fn(),
}));

vi.mock("@apollo/client/react", () => ({
  useQuery: (
    doc: { definitions: Array<{ name?: { value?: string } }> },
    options: { variables: { serviceId?: string } },
  ) => {
    const name = doc.definitions[0]?.name?.value;
    if (name === "LinkedServices") return api.linked;
    if (name === "LinkedServiceRunningBuild") {
      const buildId = api.running[options.variables.serviceId ?? ""];
      return {
        data: { deploys: buildId ? [{ id: "dep-live", buildId }] : [] },
        loading: false,
      };
    }
    throw new Error(`unexpected query ${name}`);
  },
  useMutation: () => [api.mutate],
  useApolloClient: () => ({ refetchQueries: api.refetchQueries }),
}));
vi.mock("sonner", () => ({
  toast: { success: (...args: unknown[]) => api.toastSuccess(...args) },
}));

function service(id: string, name: string, over: Partial<Service> = {}) {
  return {
    __typename: "Service" as const,
    id,
    name,
    displayName: null,
    type: "web_service",
    plan: "starter",
    phase: "Running",
    suspended: "not_suspended",
    suspenders: [],
    autoDeploy: true,
    autoDeployTrigger: "commit",
    ...over,
  };
}

// The page's own service has Auto-Deploy off; of the others one deploys on
// commit, one after checks, one never, and one is suspended by its owner.
const LINKED: LinkedServicesQuery = {
  buildSource: {
    __typename: "BuildSource",
    id: "bds-1",
    name: "shared-api",
    serviceLinks: ["srv-web", "srv-off", "srv-me", "srv-jobs", "srv-cron"].map(
      (id) => ({ __typename: "BuildSourceServiceLink", id, name: id }),
    ),
  },
  builds: [
    {
      __typename: "Build",
      id: "bld-3",
      createdAt: "2026-12-03T03:00:00Z",
      buildRun: { __typename: "BuildRun", id: "dep-b3", status: "failed" },
    },
    {
      __typename: "Build",
      id: "bld-2",
      createdAt: "2026-12-03T02:00:00Z",
      buildRun: { __typename: "BuildRun", id: "dep-b2", status: "succeeded" },
    },
    {
      __typename: "Build",
      id: "bld-1",
      createdAt: "2026-12-03T01:00:00Z",
      buildRun: { __typename: "BuildRun", id: "dep-b1", status: "succeeded" },
    },
  ],
  services: [
    service("srv-web", "web"),
    service("srv-off", "manual", { autoDeployTrigger: "off" }),
    service("srv-me", "api", { autoDeployTrigger: "off" }),
    service("srv-jobs", "jobs", {
      type: "background_worker",
      autoDeployTrigger: "checksPass",
    }),
    service("srv-cron", "nightly", {
      type: "cron_job",
      suspended: "suspended",
      suspenders: ["user"],
    }),
  ],
};

function build(
  deploys: Array<[string, string]>,
  skipped: Array<[string, string]> = [],
  queued: string[] = [],
) {
  return {
    data: {
      triggerBuild: {
        __typename: "Build",
        id: "bld-4",
        buildSourceId: "bds-1",
        cursor: "dep-b4",
        createdAt: "2026-12-03T04:00:00Z",
        updatedAt: "2026-12-03T04:00:00Z",
        buildRun: { id: "dep-b4", status: "created" },
        image: null,
        deploys: deploys.map(([serviceId, deployId]) => ({
          serviceId,
          deployId,
        })),
        skippedServices: skipped.map(([serviceId, reason]) => ({
          serviceId,
          reason,
        })),
        queuedServices: queued.map((serviceId) => ({ serviceId })),
      },
    },
  };
}

const onClose = vi.fn();

function renderDialog() {
  return render(
    <RebuildAndDeployDialog
      open
      buildSourceId="bds-1"
      buildSourceName="shared-api"
      ownerId="tea-1"
      currentServiceId="srv-me"
      onClose={onClose}
    />,
  );
}

const rows = () =>
  within(screen.getByRole("table", { name: "Linked Services" }))
    .getAllByRole("row")
    .slice(1);
const row = (name: string) => {
  const found = rows().find((r) =>
    within(r).queryByRole("checkbox", { name: `Deploy to ${name}` }),
  );
  if (!found) throw new Error(`no row for ${name}`);
  return found;
};
const box = (name: string) =>
  screen.getByRole("checkbox", { name: `Deploy to ${name}` });

beforeEach(() => {
  vi.clearAllMocks();
  api.linked = {
    data: LINKED,
    loading: false,
    error: undefined,
    refetch: vi.fn(async () => ({})),
  };
  api.running = {};
});

describe("RebuildAndDeployDialog", () => {
  it("says what it does, naming the Build Source", () => {
    renderDialog();
    const dialog = screen.getByRole("dialog", { name: "Rebuild and deploy" });
    expect(dialog).toHaveAccessibleDescription(
      "bex builds the latest commit of shared-api once, then deploys it to each service you select.",
    );
  });

  it("lists the page's service first, then the deployable ones by name, then the rest", () => {
    renderDialog();
    expect(
      rows().map((r) =>
        within(r).getByRole("checkbox").getAttribute("aria-label"),
      ),
    ).toEqual([
      "Deploy to api",
      "Deploy to jobs",
      "Deploy to manual",
      "Deploy to web",
      "Deploy to nightly",
    ]);
    expect(within(row("api")).getByText("This service")).toBeInTheDocument();
    expect(within(row("web")).queryByText("This service")).toBeNull();
    // Each row names its service type for a reader that cannot see the icon.
    expect(within(row("jobs")).getByText("Background Worker")).toHaveClass(
      "sr-only",
    );
    expect(within(row("nightly")).getByText("Cron Job")).toHaveClass("sr-only");
  });

  it("selects the page's service and every deployable service with Auto-Deploy on", () => {
    renderDialog();
    // The page's own, though its Auto-Deploy is off.
    expect(box("api")).toBeChecked();
    expect(box("web")).toBeChecked();
    expect(box("jobs")).toBeChecked();
    // Auto-Deploy off, and not the page's own.
    expect(box("manual")).not.toBeChecked();
    expect(box("manual")).toBeEnabled();
    // Auto-Deploy on, but suspended.
    expect(box("nightly")).not.toBeChecked();
    expect(
      screen.getByRole("button", { name: "Deploy 3 services" }),
    ).toBeEnabled();
    expect(screen.getByRole("button", { name: "Cancel" })).toBeEnabled();
  });

  it("shows each service's status, running build and Auto-Deploy", () => {
    api.running = {
      "srv-me": "bld-3",
      "srv-web": "bld-1",
      "srv-jobs": "bld-2",
    };
    renderDialog();
    const cells = (name: string) =>
      within(row(name))
        .getAllByRole("cell")
        .slice(2)
        .map((cell) => cell.textContent);
    // On the newest build: nothing to be behind.
    expect(cells("api")).toEqual(["Running", "bld-3", "Off"]);
    // Two builds are newer, one of them failed.
    expect(cells("web")).toEqual(["Running", "bld-11 behind", "On Commit"]);
    expect(cells("jobs")).toEqual(["Running", "bld-2", "After CI Checks Pass"]);
    expect(cells("manual")).toEqual(["Running", "—", "Off"]);
    expect(cells("nightly")).toEqual(["Suspended", "—", "On Commit"]);
  });

  it("does not let a suspended service be chosen, and says why", async () => {
    const user = userEvent.setup();
    renderDialog();
    expect(box("nightly")).toBeDisabled();
    await user.hover(box("nightly").parentElement!);
    expect(await screen.findByRole("tooltip")).toHaveTextContent(
      "Resume this cron job to deploy a build to it.",
    );
  });

  it.each([
    [["billing"], "bex suspended this service, so a build can't deploy to it."],
    [[], "This service is suspended, so a build can't deploy to it."],
  ])("says who suspended a service (%j)", async (suspenders, reason) => {
    api.linked.data = {
      ...LINKED,
      services: [
        service("srv-me", "api"),
        service("srv-web", "web", { suspended: "suspended", suspenders }),
      ],
    };
    const user = userEvent.setup();
    renderDialog();
    await user.hover(box("web").parentElement!);
    expect(await screen.findByRole("tooltip")).toHaveTextContent(reason);
  });

  it("builds once for the chosen services, toasts and closes when every deploy starts", async () => {
    api.mutate.mockResolvedValue(
      build([
        ["srv-me", "dep-10"],
        ["srv-jobs", "dep-11"],
        ["srv-off", "dep-12"],
      ]),
    );
    const user = userEvent.setup();
    renderDialog();
    await user.click(box("web"));
    await user.click(box("manual"));
    await user.click(screen.getByRole("button", { name: "Deploy 3 services" }));

    await waitFor(() => expect(onClose).toHaveBeenCalledTimes(1));
    expect(api.mutate).toHaveBeenCalledTimes(1);
    expect(api.mutate).toHaveBeenCalledWith({
      variables: {
        buildSourceId: "bds-1",
        deploy: {
          serviceScope: "custom",
          serviceIds: ["srv-me", "srv-jobs", "srv-off"],
        },
      },
    });
    expect(api.toastSuccess).toHaveBeenCalledWith("Started 3 deploys");
    expect(onClose).toHaveBeenCalledWith({
      "srv-me": { status: "started", deployId: "dep-10" },
      "srv-jobs": { status: "started", deployId: "dep-11" },
      "srv-off": { status: "started", deployId: "dep-12" },
    });
    // The page's own deploy started: its header and history are read again,
    // and nothing asks for the rows again.
    expect(api.refetchQueries.mock.calls.map(([arg]) => arg.include)).toEqual([
      ["Server", "Deploys", "ServiceEvents"],
    ]);
  });

  it("counts one deploy in the singular", async () => {
    api.mutate.mockResolvedValue(build([["srv-me", "dep-10"]]));
    const user = userEvent.setup();
    renderDialog();
    await user.click(box("web"));
    await user.click(box("jobs"));
    await user.click(screen.getByRole("button", { name: "Deploy 1 service" }));
    await waitFor(() =>
      expect(api.toastSuccess).toHaveBeenCalledWith("Started 1 deploy"),
    );
  });

  // A service whose deploy waits behind one in progress (the workspace's
  // Overlapping Deploy Policy is Wait) counts as started, as on Render (its
  // bundle, read 2026-12-21; w41/003).
  it("closes with Render's queued toast when the page's deploy waits behind one in progress", async () => {
    api.mutate.mockResolvedValue(build([], [], ["srv-me"]));
    const user = userEvent.setup();
    renderDialog();
    await user.click(box("web"));
    await user.click(box("jobs"));
    await user.click(screen.getByRole("button", { name: "Deploy 1 service" }));

    await waitFor(() => expect(onClose).toHaveBeenCalledTimes(1));
    expect(api.toastSuccess).toHaveBeenCalledWith(
      "Queued 1 deploy behind a deploy in progress",
    );
    expect(onClose).toHaveBeenCalledWith({ "srv-me": { status: "queued" } });
    // Its queued deploy is in the page's history: the page is read again, and
    // the rows are not.
    expect(api.refetchQueries.mock.calls.map(([arg]) => arg.include)).toEqual([
      ["Server", "Deploys", "ServiceEvents"],
    ]);
  });

  it.each([
    [
      [
        ["srv-me", "dep-10"],
        ["srv-web", "dep-11"],
      ] as Array<[string, string]>,
      ["srv-jobs"],
      "Started 2 deploys and queued 1 behind a deploy in progress",
    ],
    [
      [["srv-me", "dep-10"]] as Array<[string, string]>,
      ["srv-web", "srv-jobs"],
      "Started 1 deploy and queued 2 behind deploys in progress",
    ],
    [
      [] as Array<[string, string]>,
      ["srv-me", "srv-web", "srv-jobs"],
      "Queued 3 deploys behind deploys in progress",
    ],
  ])(
    "counts started and queued deploys in one toast (%#)",
    async (deploys, queued, toast) => {
      api.mutate.mockResolvedValue(build(deploys, [], queued));
      const user = userEvent.setup();
      renderDialog();
      await user.click(
        screen.getByRole("button", { name: "Deploy 3 services" }),
      );
      await waitFor(() => expect(onClose).toHaveBeenCalledTimes(1));
      expect(api.toastSuccess).toHaveBeenCalledWith(toast);
    },
  );

  it("keeps a queued row ticked and says why it waits while another did not start", async () => {
    api.mutate.mockResolvedValue(
      build([["srv-me", "dep-10"]], [["srv-web", "suspended"]], ["srv-jobs"]),
    );
    const user = userEvent.setup();
    renderDialog();
    await user.click(screen.getByRole("button", { name: "Deploy 3 services" }));

    const queued = await within(row("jobs")).findByText("Queued");
    expect(screen.getByRole("alert")).toHaveTextContent(
      "1 deploy didn't start.",
    );
    await user.hover(queued.parentElement!);
    expect(await screen.findByRole("tooltip")).toHaveTextContent(
      "This service has a deploy in progress. Your workspace's overlapping deploy policy is Wait, so this deploy starts when that one ends.",
    );
    // Queued is sent: it stays ticked and locked, and is not sent again.
    expect(box("jobs")).toBeChecked();
    expect(box("jobs")).toBeDisabled();
    api.mutate.mockResolvedValue(build([["srv-web", "dep-12"]]));
    await user.click(screen.getByRole("button", { name: "Deploy 1 service" }));
    await waitFor(() => expect(onClose).toHaveBeenCalledTimes(1));
    expect(api.mutate.mock.calls[1][0].variables.deploy.serviceIds).toEqual([
      "srv-web",
    ]);
    expect(api.toastSuccess).toHaveBeenCalledWith(
      "Started 2 deploys and queued 1 behind a deploy in progress",
    );
  });

  it("stays open on a skipped service, with each row's result and the reason", async () => {
    // srv-web was suspended between the read and the build.
    api.mutate.mockResolvedValue(
      build(
        [
          ["srv-me", "dep-10"],
          ["srv-jobs", "dep-11"],
        ],
        [["srv-web", "suspended"]],
      ),
    );
    const user = userEvent.setup();
    renderDialog();
    await user.click(screen.getByRole("button", { name: "Deploy 3 services" }));

    expect(
      await within(row("web")).findByText("Didn't start"),
    ).toBeInTheDocument();
    expect(within(row("api")).getByText("Deploy started")).toBeInTheDocument();
    expect(within(row("jobs")).getByText("Deploy started")).toBeInTheDocument();
    // An untouched row keeps its service status.
    expect(within(row("manual")).getByText("Running")).toBeInTheDocument();
    expect(screen.getByRole("alert")).toHaveTextContent(
      "1 deploy didn't start.",
    );
    await user.hover(
      within(row("web")).getByText("Didn't start").parentElement!,
    );
    expect(await screen.findByRole("tooltip")).toHaveTextContent(
      "This service is suspended, so it didn't deploy.",
    );

    // Nothing closed it, and no toast claimed success.
    expect(onClose).not.toHaveBeenCalled();
    expect(api.toastSuccess).not.toHaveBeenCalled();
    // The rows are read again, and the page's own deploy did start.
    const included = api.refetchQueries.mock.calls.map(([arg]) => arg.include);
    expect(included).toHaveLength(2);
    expect(included).toContainEqual(["Server", "Deploys", "ServiceEvents"]);
    expect(
      included.some(
        ([doc]) =>
          (doc as { definitions?: Array<{ name?: { value?: string } }> })
            .definitions?.[0]?.name?.value === "LinkedServices",
      ),
    ).toBe(true);

    // A started deploy stays ticked and cannot be taken back; the one that did
    // not start is the only one left to send.
    expect(box("api")).toBeChecked();
    expect(box("api")).toBeDisabled();
    expect(
      screen.getByRole("button", { name: "Deploy 1 service" }),
    ).toBeEnabled();

    // Cancel now reads Close, and closing hands the results over.
    expect(screen.queryByRole("button", { name: "Cancel" })).toBeNull();
    await user.click(
      within(screen.getByRole("dialog")).getAllByRole("button", {
        name: "Close",
      })[0],
    );
    expect(onClose).toHaveBeenCalledWith({
      "srv-me": { status: "started", deployId: "dep-10" },
      "srv-jobs": { status: "started", deployId: "dep-11" },
      "srv-web": { status: "notStarted", reason: "suspended" },
    });
  });

  it("sends only what has not started when tried again", async () => {
    api.mutate
      .mockResolvedValueOnce(
        build([["srv-me", "dep-10"]], [["srv-web", "deploys_shut_off"]]),
      )
      .mockResolvedValueOnce(build([["srv-web", "dep-13"]]));
    const user = userEvent.setup();
    renderDialog();
    await user.click(box("jobs"));
    await user.click(screen.getByRole("button", { name: "Deploy 2 services" }));
    await user.hover(
      (await within(row("web")).findByText("Didn't start")).parentElement!,
    );
    expect(await screen.findByRole("tooltip")).toHaveTextContent(
      "Deploys are shut off for this service right now, so it didn't deploy.",
    );

    await user.click(screen.getByRole("button", { name: "Deploy 1 service" }));
    await waitFor(() => expect(onClose).toHaveBeenCalledTimes(1));
    expect(api.mutate.mock.calls[1][0].variables.deploy.serviceIds).toEqual([
      "srv-web",
    ]);
    // The toast counts every deploy the dialog started.
    expect(api.toastSuccess).toHaveBeenCalledWith("Started 2 deploys");
    expect(onClose).toHaveBeenCalledWith({
      "srv-me": { status: "started", deployId: "dep-10" },
      "srv-web": { status: "started", deployId: "dep-13" },
    });
  });

  it("shows the server's refusal when the build cannot start", async () => {
    api.mutate.mockRejectedValue(
      new CombinedGraphQLErrors({
        errors: [
          {
            message: "only a git build source can be built",
            extensions: { code: "BAD_REQUEST" },
          },
        ],
      }),
    );
    const user = userEvent.setup();
    renderDialog();
    await user.click(screen.getByRole("button", { name: "Deploy 3 services" }));

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Only a git build source can be built",
    );
    for (const name of ["api", "web", "jobs"]) {
      expect(within(row(name)).getByText("Didn't start")).toBeInTheDocument();
    }
    expect(onClose).not.toHaveBeenCalled();
    expect(api.toastSuccess).not.toHaveBeenCalled();
    // Nothing started, so every one can be sent again.
    expect(
      screen.getByRole("button", { name: "Deploy 3 services" }),
    ).toBeEnabled();
  });

  it("says the build could not start when the failure has no words worth showing", async () => {
    api.mutate.mockRejectedValue(new TypeError("Failed to fetch"));
    const user = userEvent.setup();
    renderDialog();
    await user.click(screen.getByRole("button", { name: "Deploy 3 services" }));
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Couldn't start the build.",
    );
    await user.hover(
      within(row("api")).getByText("Didn't start").parentElement!,
    );
    expect(await screen.findByRole("tooltip")).toHaveTextContent(
      "Couldn't start a deploy for this service.",
    );
  });

  it("cannot be closed or changed while the build is being started", async () => {
    let finish: (value: unknown) => void = () => undefined;
    api.mutate.mockReturnValue(
      new Promise((resolve) => {
        finish = resolve;
      }),
    );
    const user = userEvent.setup();
    renderDialog();
    await user.click(screen.getByRole("button", { name: "Deploy 3 services" }));

    expect(
      await screen.findByRole("button", { name: "Starting deploys" }),
    ).toBeDisabled();
    // The footer's button already reads Close, as Render's does, and is off;
    // the corner's Close and Escape do nothing either.
    const [footer, corner] = screen.getAllByRole("button", { name: "Close" });
    expect(footer).toBeDisabled();
    expect(box("manual")).toBeDisabled();
    expect(within(row("api")).getByText("Starting")).toBeInTheDocument();
    await user.keyboard("{Escape}");
    await user.click(corner);
    expect(onClose).not.toHaveBeenCalled();
    expect(screen.getByRole("dialog")).toBeInTheDocument();
    // A second submit while one is in flight sends nothing.
    expect(api.mutate).toHaveBeenCalledTimes(1);

    finish(
      build([
        ["srv-me", "dep-10"],
        ["srv-web", "dep-11"],
        ["srv-jobs", "dep-12"],
      ]),
    );
    await waitFor(() => expect(onClose).toHaveBeenCalledTimes(1));
  });

  it("offers nothing to send with no service selected", async () => {
    const user = userEvent.setup();
    renderDialog();
    for (const name of ["api", "web", "jobs"]) await user.click(box(name));
    expect(
      screen.getByRole("button", { name: "Deploy services" }),
    ).toBeDisabled();
  });

  it("closes without a result on Cancel", async () => {
    const user = userEvent.setup();
    renderDialog();
    await user.click(screen.getByRole("button", { name: "Cancel" }));
    expect(onClose).toHaveBeenCalledWith({});
    expect(api.mutate).not.toHaveBeenCalled();
  });

  it("draws the table's frame while its rows load", () => {
    api.linked = { ...api.linked, data: undefined, loading: true };
    renderDialog();
    const table = screen.getByRole("table", {
      name: "Loading linked services",
    });
    expect(table).toHaveAttribute("aria-busy", "true");
    expect(
      within(table)
        .getAllByRole("columnheader")
        .map((th) => th.textContent),
    ).toEqual(["Name", "Status", "Build", "Auto-Deploy"]);
    // The description needs no read: the page already knows the source.
    expect(screen.getByRole("dialog")).toHaveAccessibleDescription(
      /latest commit of shared-api once/,
    );
    expect(screen.queryByRole("button", { name: /^Deploy/ })).toBeNull();
  });

  it("offers Try again when the rows cannot be read", async () => {
    api.linked = {
      ...api.linked,
      data: undefined,
      error: new Error("network"),
    };
    const user = userEvent.setup();
    renderDialog();
    expect(screen.getByRole("alert")).toHaveTextContent(
      "Couldn't load the services linked to this Build Source.",
    );
    await user.click(screen.getByRole("button", { name: "Try again" }));
    expect(api.linked.refetch).toHaveBeenCalledTimes(1);
  });

  it("says a Build Source that is gone is gone, with nothing to retry", () => {
    api.linked = {
      ...api.linked,
      data: { buildSource: null, builds: null, services: [] },
    };
    renderDialog();
    expect(screen.getByRole("alert")).toHaveTextContent(
      "This Build Source no longer exists, or you can't view it.",
    );
    expect(screen.queryByRole("button", { name: "Try again" })).toBeNull();
  });

  it("starts each opening with no results", async () => {
    api.mutate.mockResolvedValue(
      build([["srv-me", "dep-10"]], [["srv-web", "suspended"]]),
    );
    const user = userEvent.setup();
    const { rerender } = renderDialog();
    await user.click(box("jobs"));
    await user.click(screen.getByRole("button", { name: "Deploy 2 services" }));
    await within(row("web")).findByText("Didn't start");

    const props = {
      buildSourceId: "bds-1",
      buildSourceName: "shared-api",
      ownerId: "tea-1",
      currentServiceId: "srv-me",
      onClose,
    };
    rerender(<RebuildAndDeployDialog open={false} {...props} />);
    rerender(<RebuildAndDeployDialog open {...props} />);
    expect(screen.queryByText("Didn't start")).toBeNull();
    expect(screen.queryByText("Deploy started")).toBeNull();
    expect(box("jobs")).toBeChecked();
    expect(
      screen.getByRole("button", { name: "Deploy 3 services" }),
    ).toBeEnabled();
  });
});
