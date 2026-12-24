import type { ReactNode } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { ApolloProvider } from "@apollo/client/react";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { SandboxGroupDetailProvider } from "@/features/sandbox-group-pages/lib/group-detail";
import { mockCapabilities } from "@/test/mocks/capabilities";
import { suspendApi } from "./suspend-fixtures";

const toasts = vi.hoisted(() => ({
  success: vi.fn(),
  error: vi.fn(),
  info: vi.fn(),
}));
vi.mock("sonner", () => ({ toast: toasts }));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  Link: ({
    to,
    search,
    children,
    ...rest
  }: {
    to: string;
    search?: Record<string, string>;
    children: ReactNode;
  }) => (
    <a href={`${to}?${new URLSearchParams(search ?? {}).toString()}`} {...rest}>
      {children}
    </a>
  ),
}));

const state = vi.hoisted(() => ({
  details: {} as Record<string, unknown>,
  events: {} as Record<string, unknown>,
  suspendCause: {} as Record<string, unknown>,
  snapshots: {} as Record<string, unknown>,
  terminate: vi.fn(),
}));

vi.mock(
  "@/features/sandbox-group-pages/hooks/use-group-pages",
  async (importOriginal) => ({
    ...(await importOriginal<
      typeof import("@/features/sandbox-group-pages/hooks/use-group-pages")
    >()),
    useSandboxDetails: () => state.details,
    useSandboxEvents: () => state.events,
    useSandboxSuspendCause: () => state.suspendCause,
    useGroupSnapshots: () => state.snapshots,
    useTerminateSandboxes: () => ({
      terminate: state.terminate,
      pending: false,
    }),
  }),
);

// The Logs tab's explorer has its own tests (sandbox-log-viewer.test.tsx):
// here it shows what the drawer hands it.
vi.mock("@/features/logs/components/datastore-log-viewer", () => ({
  SandboxLogViewer: (props: {
    group: string;
    sandbox: string;
    range: unknown;
    filters: unknown;
  }) => (
    <pre data-testid="sandbox-log-viewer">
      {JSON.stringify({
        group: props.group,
        sandbox: props.sandbox,
        range: props.range,
        filters: props.filters,
      })}
    </pre>
  ),
}));

import {
  SandboxDrawer,
  type SandboxLogsState,
} from "@/features/sandbox-group-pages/components/sandbox-drawer";
import { LIVE_TAIL } from "@/features/logs/lib/log-range";
import { StartedSandboxesList } from "@/features/sandbox-group-pages/components/parts";
import type { SandboxDrawerTab } from "@/features/sandbox-group-pages/lib/drawer-tabs";

const GROUP = {
  __typename: "SandboxGroup" as const,
  id: "sbg-dc44tha9086ovmjtv6c0",
  name: "agents",
  region: "oregon",
  dataCenter: {
    __typename: "DataCenter" as const,
    id: "fsn1",
    name: "Falkenstein, Germany",
  },
  isDefault: false,
  environmentId: null,
  concurrencyLimit: 20,
  ownerId: "tea-a",
  createdAt: null,
  updatedAt: null,
  credentialCount: 0,
};

const SANDBOX = {
  __typename: "Sandbox" as const,
  id: "sbx-0000000000000000000a",
  name: "alpha",
  status: "running",
  createdAt: "2026-11-26T10:00:00Z",
  startedAt: "2026-11-26T10:00:05Z",
  endedAt: null,
  errorReason: null,
  timeoutSeconds: 3600,
  timeoutAt: "2026-11-26T11:00:05Z",
  idleTimeoutSeconds: 0,
  dataCenter: {
    __typename: "DataCenter" as const,
    id: "fsn1",
    name: "Falkenstein, Germany",
  },
  image: "snp-0000000000000000000s",
  plan: "2c-4g",
  planSpec: {
    __typename: "SandboxPlanSpec" as const,
    name: "2c-4g",
    cpus: 2,
    memoryGb: 4,
  },
  networkPolicy: {
    __typename: "SandboxNetworkPolicy" as const,
    type: "allow-list",
    rules: [
      {
        __typename: "SandboxNetworkPolicyRule" as const,
        domain: "api.example.com",
      },
    ],
  },
  sourceSnapshotId: "snp-0000000000000000000s",
  sourceBuildId: null,
  sourceBuild: null,
  source: {
    __typename: "SandboxEmailSource" as const,
    email: "ada@example.com",
  },
  trigger: "CLI",
  sandboxGroupId: GROUP.id,
};

const EVENTS = [
  {
    __typename: "SandboxExecutionEvent",
    id: "exe-2",
    timestamp: "2026-11-26T10:02:00Z",
    outcome: "ERROR",
    label: "false",
    summary: "false",
    executionId: "exe-2",
    executionType: "runs",
    operation: "sync",
    fullCommand: "false",
    exitCode: 1,
    startedAt: null,
    completedAt: null,
  },
  {
    __typename: "SandboxSnapshotEvent",
    id: "snp-0000000000000000000t",
    timestamp: "2026-11-26T10:01:00Z",
    outcome: "ERROR",
    label: "Snapshot",
    snapshot: {
      __typename: "SandboxSnapshot",
      id: "snp-0000000000000000000t",
      kind: "filesystem",
      status: "failed",
      failureCode: "DEADLINE_EXCEEDED",
      requestedAt: null,
      capturedAt: null,
      sizeBytes: null,
    },
  },
  {
    __typename: "SandboxLifecycleEvent",
    id: "evt-1",
    timestamp: "2026-11-26T10:00:00Z",
    outcome: "SUCCESS",
    label: "Created",
    lifecycleType: "CREATED",
    trigger: "MANUAL",
    source: "CLI",
    userEmail: "ada@example.com",
    user: {
      __typename: "EventUser",
      id: "usr-00000000000000000001",
      email: "ada@example.com",
      avatarDownload: null,
    },
    apiKeyId: "example-key",
    creationSource: "example-image",
    durationSeconds: null,
    resumed: false,
  },
];

// The bex-api the drawer's suspension goes to: the real useSuspendSandboxes
// runs against it, so a test reads the mutations that left the drawer.
let api = suspendApi();

const NO_LOGS: SandboxLogsState = {
  search: {},
  onChange: vi.fn(),
  onView: vi.fn(),
};

function drawer(
  tab: SandboxDrawerTab,
  props: Partial<Parameters<typeof SandboxDrawer>[0]> = {},
) {
  return (
    <ApolloProvider client={api.client}>
      <SandboxGroupDetailProvider value={{ group: GROUP, refetch: vi.fn() }}>
        <SandboxDrawer
          sandboxId={SANDBOX.id}
          tab={tab}
          onTabChange={vi.fn()}
          onClose={vi.fn()}
          onChanged={vi.fn()}
          logs={NO_LOGS}
          {...props}
        />
      </SandboxGroupDetailProvider>
    </ApolloProvider>
  );
}

function renderDrawer(tab: SandboxDrawerTab = "events") {
  const onTabChange = vi.fn();
  const onChanged = vi.fn();
  render(drawer(tab, { onTabChange, onChanged }));
  return { onTabChange, onChanged };
}

/** Opens the drawer's menu and reads its items, in order. */
async function openMenu() {
  await userEvent.click(
    screen.getByRole("button", { name: "Sandbox actions" }),
  );
  return (await screen.findAllByRole("menuitem")).map(
    (item) => item.textContent,
  );
}

describe("SandboxDrawer (w1/m658)", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    api = suspendApi();
    state.details = {
      sandbox: SANDBOX,
      loading: false,
      notFound: false,
      error: undefined,
      refetch: vi.fn(),
    };
    state.events = {
      events: EVENTS,
      hasMore: true,
      loading: false,
      error: undefined,
      loadEarlier: vi.fn(),
      loadingEarlier: false,
      earlierError: false,
    };
    state.snapshots = { snapshots: [], loading: false, error: undefined };
    state.suspendCause = { events: [], loading: false, error: undefined };
    state.terminate = vi.fn().mockResolvedValue([]);
  });

  it("lists the events newest first with each kind's words, and loads earlier ones", async () => {
    renderDrawer();
    const items = within(screen.getByRole("dialog")).getAllByRole("listitem");
    expect(items.map((li) => li.textContent)).toEqual([
      expect.stringContaining("00:02:00"),
      expect.stringContaining("00:01:00"),
      expect.stringContaining("00:00:00"),
    ]);
    expect(
      within(items[0]).getByRole("button", { name: "Ran false" }),
    ).toHaveAttribute("aria-expanded", "false");
    const snapshot = within(items[1]).getByRole("button", { name: /Snapshot/ });
    const created = within(items[2]).getByRole("button", { name: "Created" });
    expect(screen.queryByRole("link", { name: "View snapshot" })).toBeNull();
    snapshot.focus();
    await userEvent.keyboard("{Enter}");
    const snapshotCard = screen.getByRole("region", { name: /Snapshot/ });
    expect(within(snapshotCard).getByRole("alert")).toHaveTextContent(
      "This capture timed out.",
    );
    expect(
      within(snapshotCard).getByRole("link", { name: "View snapshot" }),
    ).toHaveAttribute(
      "href",
      expect.stringContaining("snapshot=snp-0000000000000000000t"),
    );
    expect(
      within(snapshotCard).getByRole("button", { name: "Copy snapshot ID" }),
    ).toBeInTheDocument();
    await userEvent.click(created);
    const creationCard = screen.getByRole("region", { name: "Created" });
    expect(creationCard).toHaveTextContent(
      /Source.*example-image.*Trigger.*Manual.*By.*ada@example.com.*via CLI.*API key.*example-key/,
    );
    await userEvent.click(
      screen.getByRole("button", { name: "Load earlier events" }),
    );
    expect(state.events.loadEarlier).toHaveBeenCalled();
  });

  it("groups the earlier events by day and shows the exact time on keyboard focus", async () => {
    const resumed = {
      ...LIFECYCLE("evt-resumed", "READY"),
      timestamp: "2026-11-27T11:15:00Z",
      durationSeconds: 4,
      resumed: true,
    };
    state.events.events = [resumed, ...EVENTS];
    renderDrawer();
    const panel = screen.getByRole("tabpanel");
    expect(within(panel).getAllByRole("listitem")).toHaveLength(4);
    expect(panel.querySelectorAll('li[role="presentation"]')).toHaveLength(2);
    const user = userEvent.setup();
    const toggle = within(panel).getByRole("button", { name: "Resumed" });
    toggle.focus();
    await user.tab();
    expect(within(panel).getByText("25:15:00")).toHaveFocus();
    expect(await screen.findByRole("tooltip")).toHaveTextContent(
      /November 27, 2026/,
    );
    await user.click(toggle);
    expect(
      within(panel).getByRole("region", { name: "Resumed" }),
    ).toHaveTextContent(/Duration.*4s/);
  });

  it("puts the tab in the URL", async () => {
    const { onTabChange } = renderDrawer();
    await userEvent.click(screen.getByRole("tab", { name: "Details" }));
    expect(onTabChange).toHaveBeenCalledWith("details");
  });

  it("shows Render's details: plan, timeouts, network, where it started from and who started it", () => {
    renderDrawer("details");
    const dialog = screen.getByRole("dialog");
    expect(within(dialog).getByText("2c-4g (2 CPU, 4 GB)")).toBeInTheDocument();
    expect(within(dialog).getByText("1h")).toBeInTheDocument();
    expect(within(dialog).getByText("Off")).toBeInTheDocument();
    expect(within(dialog).getByText("Allow list")).toBeInTheDocument();
    expect(within(dialog).getByText("api.example.com")).toBeInTheDocument();
    // Where it runs: its data center, where Render's has Region (w10/m1021).
    expect(
      within(dialog).getByText("Data center", { selector: "dt" })
        .nextElementSibling,
    ).toHaveTextContent("Falkenstein, Germany");
    expect(detailLabels(dialog)).not.toContain("Region");
    expect(
      within(dialog).getByRole("link", { name: "Go to snapshot" }),
    ).toHaveAttribute(
      "href",
      expect.stringContaining("snapshot=snp-0000000000000000000s"),
    );
    expect(within(dialog).getByText("ada@example.com")).toBeInTheDocument();
  });

  // w2/m1124: an errored sandbox with no known reason says to contact support
  // with the sandbox ID, the words "contact support" a link.
  it("links support from an errored sandbox's unknown reason", () => {
    state.details = {
      ...(state.details as object),
      sandbox: { ...SANDBOX, status: "error", errorReason: "UNKNOWN" },
    };
    renderDrawer("details");
    const dialog = screen.getByRole("dialog");
    expect(dialog).toHaveTextContent(
      "Try again, or contact support with the sandbox ID.",
    );
    expect(
      within(dialog).getByRole("link", { name: "contact support" }),
    ).toHaveAttribute("href", "mailto:support@bex.co");
  });

  it("says a running sandbox has no snapshots yet", () => {
    renderDrawer("snapshots");
    expect(
      screen.getByText(/No snapshots of this sandbox yet/),
    ).toBeInTheDocument();
  });

  it("terminates the sandbox from its menu", async () => {
    const { onChanged } = renderDrawer();
    await userEvent.click(
      screen.getByRole("button", { name: "Sandbox actions" }),
    );
    await userEvent.click(
      await screen.findByRole("menuitem", { name: "Terminate sandbox" }),
    );
    const dialog = await screen.findByRole("alertdialog");
    await userEvent.click(
      within(dialog).getByRole("button", { name: "Terminate" }),
    );
    expect(state.terminate).toHaveBeenCalledWith([SANDBOX.id]);
    expect(onChanged).toHaveBeenCalled();
  });

  // Render's drawer (index-cUtRrPdm.js, read 2026-12-02): Suspend sandbox
  // above Terminate sandbox while the sandbox runs, for a caller who may
  // suspend (w3/m749).
  it("offers Suspend sandbox above Terminate sandbox while the sandbox runs", async () => {
    renderDrawer();
    expect(await openMenu()).toEqual(["Suspend sandbox", "Terminate sandbox"]);
  });

  it("offers no Suspend sandbox to a caller bex-api would not let suspend", async () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "VIEWER", canOperate: false }),
    );
    renderDrawer();
    expect(await openMenu()).toEqual(["Terminate sandbox"]);
  });

  it.each(["creating", "resuming", "suspending", "suspended"])(
    "offers no Suspend sandbox for a sandbox that is %s",
    async (status) => {
      state.details = { ...state.details, sandbox: { ...SANDBOX, status } };
      renderDrawer();
      expect(await openMenu()).toEqual(["Terminate sandbox"]);
    },
  );

  it("suspends the sandbox from its menu, then re-reads it and the list", async () => {
    const { onChanged } = renderDrawer();
    await openMenu();
    await userEvent.click(
      screen.getByRole("menuitem", { name: "Suspend sandbox" }),
    );
    const dialog = await screen.findByRole("alertdialog", {
      name: "Suspend 1 sandbox",
    });
    // bex keeps a suspended sandbox's files, not its memory or processes.
    expect(dialog).toHaveTextContent(
      "Suspend alpha? Running commands and shells will disconnect. Each sandbox's files are kept and its running commands end; its next connection resumes it.",
    );
    expect(dialog.textContent).not.toMatch(/state is saved|memory|process/i);
    await userEvent.click(
      within(dialog).getByRole("button", { name: "Suspend 1 sandbox" }),
    );
    await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull());
    expect(api.sent).toEqual([
      {
        name: "SuspendGroupSandbox",
        variables: { id: SANDBOX.id, ownerId: "tea-a" },
      },
    ]);
    expect(toasts.success).toHaveBeenCalledWith(
      "Suspension requested for 1 sandbox.",
    );
    expect(state.details.refetch).toHaveBeenCalled();
    expect(onChanged).toHaveBeenCalled();
  });

  it("keeps a suspension that never reached bex-api in the dialog, in its own words", async () => {
    api.refusals.set(SANDBOX.id, "network");
    renderDrawer();
    await openMenu();
    await userEvent.click(
      screen.getByRole("menuitem", { name: "Suspend sandbox" }),
    );
    const dialog = await screen.findByRole("alertdialog");
    await userEvent.click(
      within(dialog).getByRole("button", { name: "Suspend 1 sandbox" }),
    );
    // "Failed to fetch" is the browser's English, not a reason to show.
    expect(await within(dialog).findByRole("alert")).toHaveTextContent(
      "1 sandbox couldn't be suspended. Couldn't suspend the sandbox. Try again shortly.",
    );
    expect(dialog).toHaveTextContent("Suspend alpha?");
    expect(toasts.success).not.toHaveBeenCalled();
  });

  it("says a sandbox that is gone, or of another group, is not found", () => {
    state.details = {
      sandbox: null,
      loading: false,
      notFound: true,
      error: undefined,
      refetch: vi.fn(),
    };
    renderDrawer();
    expect(screen.getByText("Sandbox not found")).toBeInTheDocument();
  });
});

/** The classes that set a line's height: its box kind and its type size.
 *  Badges are counted on their own (rowFrames). */
function lineBoxes(parent: Element) {
  return [...parent.children]
    .filter(
      (el) =>
        !el.classList.contains("sr-only") &&
        !el.matches("[data-slot=badge]") &&
        !el.querySelector("[data-slot=badge]"),
    )
    .map((el) => ({
      block:
        ["P", "DIV"].includes(el.tagName) || el.classList.contains("block"),
      size: [...el.classList].find((c) => /^text-(xs|sm|base)$/.test(c)),
    }));
}

/** A list's rows as their heights see them: the row, its lines, its badges. */
function rowFrames(list: Element) {
  return [...list.children].map((row) => ({
    row: row.className,
    lines: lineBoxes(row.querySelector(":scope > div") ?? row),
    badges: row.querySelectorAll("[data-slot=badge]").length,
  }));
}

const LIFECYCLE = (id: string, type: string) => ({
  __typename: "SandboxLifecycleEvent",
  id,
  timestamp: "2026-11-26T10:00:00Z",
  outcome: "SUCCESS",
  label: type,
  lifecycleType: type,
  trigger: "MANUAL",
  source: "DASHBOARD",
  userEmail: "ada@example.com",
  user: null,
  apiKeyId: null,
  creationSource: null,
  durationSeconds: null,
  resumed: false,
});

// t009's production walk: each of these said "Loading" on one line, and the
// drawer grew by the list when the data landed (the Events tab from 20 to
// 506 px). Each now draws the ready rows' line boxes while it loads.
// w1/m757: Render's Logs tab and an execution event's View in logs.
describe("SandboxDrawer's Logs tab (w1/m757)", () => {
  const ended = {
    ...SANDBOX,
    status: "terminated",
    endedAt: "2026-11-26T10:30:05Z",
  };
  const command = {
    __typename: "SandboxExecutionEvent",
    id: "exe-9",
    timestamp: "2026-11-26T10:05:00Z",
    outcome: "SUCCESS",
    label: "npm test",
    summary: "npm test",
    executionId: "exe-9",
    executionType: "runs",
    operation: "stream",
    fullCommand: "npm test",
    exitCode: 0,
    startedAt: "2026-11-26T10:05:00Z",
    completedAt: "2026-11-26T10:06:00Z",
  };
  const running = {
    ...command,
    id: "exe-10",
    executionId: "exe-10",
    outcome: "IN_PROGRESS",
    exitCode: null,
    completedAt: null,
  };
  const upload = {
    ...command,
    id: "exe-11",
    executionId: "exe-11",
    executionType: "files",
    operation: "upload",
    fullCommand: "/home/render/app.tar",
  };

  beforeEach(() => {
    vi.clearAllMocks();
    api = suspendApi();
    state.details = {
      sandbox: SANDBOX,
      loading: false,
      notFound: false,
      error: undefined,
      refetch: vi.fn(),
    };
    state.events = {
      events: [running, command, upload],
      hasMore: false,
      loading: false,
      error: undefined,
      loadEarlier: vi.fn(),
      loadingEarlier: false,
      earlierError: false,
    };
    state.snapshots = { snapshots: [], loading: false, error: undefined };
  });

  const viewer = () =>
    JSON.parse(screen.getByTestId("sandbox-log-viewer").textContent ?? "{}");

  /** Opens every execution event in the Events tab, as a click on each. */
  const expandEvents = async () => {
    const panel = screen.getByRole("tabpanel");
    for (const row of within(panel).getAllByRole("button", {
      expanded: false,
    })) {
      await userEvent.click(row);
    }
  };

  it("comes in its order: Events, Details, Snapshots, Logs, then Shell right after Logs, as on Render", () => {
    renderDrawer();
    expect(screen.getAllByRole("tab").map((tab) => tab.textContent)).toEqual([
      "Events",
      "Details",
      "Snapshots",
      "Logs",
      "Shell",
    ]);
  });

  // w8-routine/m991: Render's drawer shows no Shell for an ended sandbox, and
  // a Shell link opens its Events.
  it("shows an ended sandbox no Shell tab, and opens Events for a Shell link", () => {
    state.details = {
      ...(state.details as object),
      sandbox: { ...SANDBOX, status: "terminated" },
    };
    renderDrawer("shell");
    expect(screen.getAllByRole("tab").map((tab) => tab.textContent)).toEqual([
      "Events",
      "Details",
      "Snapshots",
      "Logs",
    ]);
    expect(screen.getByRole("tab", { name: "Events" })).toHaveAttribute(
      "aria-selected",
      "true",
    );
  });

  it("reads the group's logs for the sandbox, live while it runs", () => {
    renderDrawer("logs");
    expect(viewer()).toEqual({
      group: GROUP.id,
      sandbox: SANDBOX.id,
      range: LIVE_TAIL,
      filters: { text: "", instance: "", level: "" },
    });
  });

  it("opens an ended sandbox on its run, 15 seconds wider each side, unless the URL names a range", () => {
    state.details = { ...state.details, sandbox: ended };
    const { unmount } = render(drawer("logs"));
    expect(viewer().range).toMatchObject({
      id: "custom",
      startTime: "2026-11-26T09:59:50.000Z",
      endTime: "2026-11-26T10:30:20.000Z",
    });
    unmount();
    render(
      drawer("logs", {
        logs: { ...NO_LOGS, search: { range: "live", level: "error" } },
      }),
    );
    expect(viewer()).toMatchObject({
      range: LIVE_TAIL,
      filters: { level: "error", instance: "" },
    });
  });

  it("offers View in logs on a command, on its run or live while it runs, and never on a file transfer", async () => {
    const onView = vi.fn();
    render(drawer("events", { logs: { ...NO_LOGS, onView } }));
    // Render's rows start closed: View in logs is in an opened one's card.
    expect(screen.queryByRole("button", { name: "View in logs" })).toBeNull();
    await expandEvents();
    const views = screen.getAllByRole("button", { name: "View in logs" });
    expect(views).toHaveLength(2);
    await userEvent.click(views[0]);
    expect(onView).toHaveBeenLastCalledWith(LIVE_TAIL);
    await userEvent.click(views[1]);
    expect(onView).toHaveBeenLastCalledWith(
      expect.objectContaining({
        id: "custom",
        startTime: "2026-11-26T10:04:45.000Z",
        endTime: "2026-11-26T10:06:15.000Z",
      }),
    );
  });

  it("shows a member without logs access the Logs tab disabled, and Events for a Logs link, with no View in logs", async () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ canViewLogs: false }),
    );
    renderDrawer("logs");
    expect(screen.getByRole("tab", { name: "Logs" })).toBeDisabled();
    expect(screen.getByRole("tab", { name: "Events" })).toHaveAttribute(
      "aria-selected",
      "true",
    );
    expect(screen.queryByTestId("sandbox-log-viewer")).toBeNull();
    await expandEvents();
    expect(screen.getAllByRole("region")).toHaveLength(3);
    expect(screen.queryByRole("button", { name: "View in logs" })).toBeNull();
  });
});

/** An opened event's card: its code block's title and text, and its rows. */
function eventCard(region: HTMLElement) {
  return {
    title: within(region).getByRole("heading").textContent,
    text: region.querySelector("pre")?.textContent,
    rows: [...region.querySelectorAll("dl")].map((dl) => [
      dl.querySelector("dt")?.textContent,
      dl.querySelector("dd")?.textContent,
    ]),
  };
}

// w1/225: Render's timeline (index-C1TLYQNg.js, read 2026-12-06) opens an
// execution event with a full command into its drawer card: the code block
// ("Full command", or a transfer's "Path") with View in logs as an icon
// button in its header, then Exit code, Duration and Execution ID.
describe("SandboxDrawer's execution events (w1/225)", () => {
  const command = {
    __typename: "SandboxExecutionEvent",
    id: "exe-9",
    timestamp: "2026-11-26T10:05:00Z",
    outcome: "SUCCESS",
    label: "npm test",
    summary: "npm test",
    executionId: "exe-9",
    executionType: "runs",
    operation: "sync",
    fullCommand: "npm test -- --coverage",
    exitCode: 0,
    startedAt: "2026-11-26T10:05:00Z",
    completedAt: "2026-11-26T10:06:05Z",
  };
  const upload = {
    ...command,
    id: "exe-11",
    executionId: "exe-11",
    executionType: "files",
    operation: "upload",
    summary: "app.tar",
    fullCommand: "/home/render/app.tar",
    exitCode: null,
  };
  const noCommand = {
    ...command,
    id: "exe-12",
    executionId: "exe-12",
    summary: "Ran a command",
    fullCommand: null,
  };

  beforeEach(() => {
    vi.clearAllMocks();
    api = suspendApi();
    state.details = {
      sandbox: SANDBOX,
      loading: false,
      notFound: false,
      error: undefined,
      refetch: vi.fn(),
    };
    state.events = {
      events: [command, upload, noCommand],
      hasMore: false,
      loading: false,
      error: undefined,
      loadEarlier: vi.fn(),
      loadingEarlier: false,
      earlierError: false,
    };
    state.snapshots = { snapshots: [], loading: false, error: undefined };
  });

  const row = (name: RegExp) => screen.getByRole("button", { name });

  it("opens a command into its Full command, exit code, duration and execution id, and closes it again", async () => {
    render(drawer("events"));
    const toggle = row(/^Ran npm test/);
    expect(toggle).toHaveAttribute("aria-expanded", "false");
    expect(screen.queryByRole("region")).toBeNull();
    await userEvent.click(toggle);
    expect(toggle).toHaveAttribute("aria-expanded", "true");
    const region = screen.getByRole("region", { name: /^Ran npm test/ });
    expect(toggle).toHaveAttribute("aria-controls", region.id);
    expect(eventCard(region)).toEqual({
      title: "Full command",
      text: "npm test -- --coverage",
      rows: [
        ["Exit code", "0"],
        ["Duration", "1m 5s"],
        ["Execution ID", "exe-9"],
      ],
    });
    expect(
      within(region).getByRole("button", { name: "Copy full command" }),
    ).toBeInTheDocument();
    expect(
      within(region).getByRole("button", { name: "Copy execution ID" }),
    ).toBeInTheDocument();
    await userEvent.click(toggle);
    expect(toggle).toHaveAttribute("aria-expanded", "false");
    expect(screen.queryByRole("region")).toBeNull();
  });

  it("opens a file transfer into its Path, with no exit code and no View in logs", async () => {
    render(drawer("events"));
    await userEvent.click(row(/^File transfer.*app\.tar/));
    const region = screen.getByRole("region");
    expect(eventCard(region)).toEqual({
      title: "Path",
      text: "/home/render/app.tar",
      rows: [["Execution ID", "exe-11"]],
    });
    expect(
      within(region).getByRole("button", { name: "Copy path" }),
    ).toBeInTheDocument();
    expect(
      within(region).queryByRole("button", { name: "View in logs" }),
    ).toBeNull();
  });

  it("highlights Bash as text and copies the exact command", async () => {
    const text = "printf '%s' '<img src=x>' | head -n 1";
    state.events.events = [
      { ...command, summary: "printf", fullCommand: text },
    ];
    render(drawer("events"));
    const user = userEvent.setup();
    await user.click(row(/^Ran printf/));
    const card = screen.getByRole("region", { name: /^Ran printf/ });
    const token = await within(card).findByText("'<img src=x>'");
    expect(token).toHaveClass("text-emerald-700");
    expect(card.querySelector("pre code")?.textContent).toBe(text);
    expect(card.querySelector("pre img")).toBeNull();
    await user.click(
      within(card).getByRole("button", { name: "Copy full command" }),
    );
    await expect(navigator.clipboard.readText()).resolves.toBe(text);
  });

  it("leaves an execution with no full command closed, as Render has nothing to open", () => {
    render(drawer("events"));
    const items = within(screen.getByRole("tabpanel")).getAllByRole("listitem");
    expect(items[2]).toHaveTextContent("Ran a command");
    expect(within(items[2]).queryByRole("button")).toBeNull();
  });

  it("names View in logs in a tooltip, and opens the command's run", async () => {
    const onView = vi.fn();
    render(drawer("events", { logs: { ...NO_LOGS, onView } }));
    await userEvent.click(row(/^Ran npm test/));
    const view = screen.getByRole("button", { name: "View in logs" });
    await userEvent.hover(view);
    expect(await screen.findByRole("tooltip")).toHaveTextContent(
      "View in logs",
    );
    await userEvent.click(view);
    expect(onView).toHaveBeenCalledWith(
      expect.objectContaining({
        id: "custom",
        startTime: "2026-11-26T10:04:45.000Z",
        endTime: "2026-11-26T10:06:20.000Z",
      }),
    );
  });

  it("keeps an opened event open while another tab shows", async () => {
    const { rerender } = render(drawer("events"));
    await userEvent.click(row(/^Ran npm test/));
    rerender(drawer("details"));
    expect(screen.queryByRole("region")).toBeNull();
    rerender(drawer("events"));
    expect(row(/^Ran npm test/)).toHaveAttribute("aria-expanded", "true");
    expect(screen.getByRole("region")).toBeInTheDocument();
  });

  it("cuts a long command with Show more, and shows it whole until Show less", async () => {
    // jsdom lays nothing out: the code block reads as 120 px of 300.
    const pre = HTMLPreElement.prototype;
    const restore = (["clientHeight", "scrollHeight"] as const).map((key) => {
      const own = Object.getOwnPropertyDescriptor(pre, key);
      Object.defineProperty(pre, key, {
        configurable: true,
        get: () => (key === "clientHeight" ? 120 : 300),
      });
      return () =>
        own
          ? Object.defineProperty(pre, key, own)
          : delete (pre as unknown as Record<string, unknown>)[key];
    });
    try {
      render(drawer("events"));
      await userEvent.click(row(/^Ran npm test/));
      const region = screen.getByRole("region");
      const code = region.querySelector("pre")!;
      expect(code).toHaveClass("max-h-[7.5rem]");
      await userEvent.click(
        within(region).getByRole("button", { name: "Show more" }),
      );
      expect(code).not.toHaveClass("max-h-[7.5rem]");
      await userEvent.click(
        within(region).getByRole("button", { name: "Show less" }),
      );
      expect(code).toHaveClass("max-h-[7.5rem]");
    } finally {
      restore.forEach((undo) => undo());
    }
  });
});

describe("SandboxDrawer's loading frames (w1/m658 t009)", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    api = suspendApi();
    state.details = {
      sandbox: SANDBOX,
      loading: false,
      notFound: false,
      error: undefined,
      refetch: vi.fn(),
    };
    state.snapshots = { snapshots: [], loading: false, error: undefined };
  });

  it("holds a new sandbox's two events while they load", () => {
    state.events = { events: [], loading: true, hasMore: false };
    const { rerender } = render(drawer("events"));
    const dialog = screen.getByRole("dialog");
    expect(within(dialog).getByRole("status")).toHaveTextContent(
      "Loading events",
    );
    const timelineLayout = () =>
      [...dialog.querySelector("ol")!.children].map((row) => ({
        row: row.className,
        summaryHeight: row.firstElementChild?.classList.contains("min-h-9"),
        timeColumns: row.children[1]?.classList.contains("tabular-nums"),
      }));
    const loading = timelineLayout();
    expect(loading).toHaveLength(3);

    state.events = {
      events: [LIFECYCLE("evt-2", "READY"), LIFECYCLE("evt-1", "CREATED")],
      loading: false,
      hasMore: false,
      loadEarlier: vi.fn(),
      loadingEarlier: false,
      earlierError: false,
    };
    rerender(drawer("events"));
    expect(within(dialog).queryByRole("status")).toBeNull();
    expect(timelineLayout()).toEqual(loading);
  });

  it("holds a snapshot row while the sandbox's snapshots load", () => {
    state.events = { events: [], loading: false, hasMore: false };
    state.snapshots = { snapshots: [], loading: true, error: undefined };
    const { rerender } = render(drawer("snapshots"));
    const dialog = screen.getByRole("dialog");
    expect(within(dialog).getByRole("status")).toHaveTextContent("Loading");
    const loading = rowFrames(dialog.querySelector("ul")!);
    expect(loading).toEqual([expect.objectContaining({ badges: 1 })]);

    state.snapshots = {
      snapshots: [
        {
          id: "snp-0000000000000000000t",
          name: "nightly",
          status: "available",
          requestedAt: "2026-11-26T10:01:00Z",
          sizeBytes: 1024,
        },
      ],
      loading: false,
      error: undefined,
    };
    rerender(drawer("snapshots"));
    expect(rowFrames(dialog.querySelector("ul")!)).toEqual(loading);
  });

  // t009's second production check: beside the badge, the date and size
  // wrapped in Spanish and Portuguese at 390 px, so the row grew 24 px past
  // its one-line frame. Both now put the badge on the name's line and keep
  // the date and size to one line under it.
  it("keeps a snapshot's date and size to one line under its name and badge", () => {
    const layout = (list: Element) => {
      const lines = [...list.querySelector("li")!.children];
      return {
        lines: lines.length,
        badgeOnNameLine:
          lines[0].querySelector("[data-slot=badge]") !== null &&
          lines[0].classList.contains("flex"),
        metaOneLine:
          lines[1].classList.contains("block") &&
          lines[1].classList.contains("truncate"),
      };
    };
    const expected = { lines: 2, badgeOnNameLine: true, metaOneLine: true };
    state.events = { events: [], loading: false, hasMore: false };
    state.snapshots = { snapshots: [], loading: true, error: undefined };
    const { rerender } = render(drawer("snapshots"));
    const dialog = screen.getByRole("dialog");
    expect(layout(dialog.querySelector("ul")!)).toEqual(expected);

    state.snapshots = {
      snapshots: [
        {
          id: "snp-0000000000000000000t",
          name: "nightly",
          status: "available",
          requestedAt: "2026-11-26T10:01:00Z",
          sizeBytes: 1024,
        },
      ],
      loading: false,
      error: undefined,
    };
    rerender(drawer("snapshots"));
    const ready = dialog.querySelector("ul")!;
    expect(layout(ready)).toEqual(expected);
    expect(ready.querySelector("li > :last-child")).toHaveTextContent(
      "1.0 KiB",
    );
  });

  it("draws the ready header and tab bar while the sandbox loads", () => {
    state.events = { events: [], loading: false, hasMore: false };
    state.details = { sandbox: null, loading: true, refetch: vi.fn() };
    const { rerender } = render(drawer("events"));
    const dialog = screen.getByRole("dialog");
    const frame = {
      titleRow: dialog.querySelector("[data-slot=sheet-header] > div")!
        .className,
      tabs: within(dialog)
        .getAllByRole("tab", { hidden: true })
        .map((tab) => [tab.textContent, tab.className]),
    };
    expect(frame.tabs.map(([name]) => name)).toEqual([
      "Events",
      "Details",
      "Snapshots",
      "Logs",
      "Shell",
    ]);

    state.details = {
      sandbox: { ...SANDBOX, status: "terminated" },
      loading: false,
      notFound: false,
      refetch: vi.fn(),
    };
    rerender(drawer("events"));
    // An ended sandbox has no menu, and its title row keeps the menu's 32 px.
    expect(
      screen.queryByRole("button", { name: "Sandbox actions" }),
    ).toBeNull();
    expect(
      dialog.querySelector("[data-slot=sheet-header] > div")!.className,
    ).toBe(frame.titleRow);
    expect(frame.titleRow).toContain("min-h-8");
    expect(
      within(dialog)
        .getAllByRole("tab")
        .map((tab) => [
          tab.textContent,
          tab.className.replace(/\s*disabled:\S+/g, ""),
        ]),
    ).toEqual(
      // An ended sandbox has no Shell tab (w8-routine/m991).
      frame.tabs
        .filter(([name]) => name !== "Shell")
        .map(([name, cls]) => [name, cls!.replace(/\s*disabled:\S+/g, "")]),
    );
  });
});

/** The Details tab's labels, in order. */
function detailLabels(dialog: HTMLElement) {
  return [...dialog.querySelectorAll("dl dt")].map((dt) => dt.textContent);
}

// w1/m759: Render's drawer reads Plan, Cost, Duration (index-BssDr5Fb.js);
// bex puts Cost directly above Duration, after its Created and Ended rows,
// and only when bex-api answers one: it withholds it from a caller who
// cannot read billing.
describe("SandboxDrawer's Cost (w1/m759)", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    api = suspendApi();
    state.events = { events: [], loading: false, hasMore: false };
    state.snapshots = { snapshots: [], loading: false, error: undefined };
  });

  const showing = (sandbox: Record<string, unknown>) => {
    state.details = {
      sandbox: { ...SANDBOX, ...sandbox },
      loading: false,
      notFound: false,
      error: undefined,
      refetch: vi.fn(),
    };
  };

  it.each([
    ["a running sandbox", {}, "0.2001", "$0.20", "Created"],
    [
      "an ended sandbox",
      { status: "terminated", endedAt: "2026-11-26T10:30:05Z" },
      "1.005",
      "$1.01",
      "Ended",
    ],
  ])(
    "shows %s's Cost directly above Duration",
    (_, sandbox, amountUsd, shown, before) => {
      showing({ ...sandbox, cost: { amountUsd, currency: "USD" } });
      render(drawer("details"));
      const dialog = screen.getByRole("dialog");
      const labels = detailLabels(dialog);
      const cost = labels.indexOf("Cost");
      expect(labels.slice(cost - 1, cost + 2)).toEqual([
        before,
        "Cost",
        "Duration",
      ]);
      expect(dialog.querySelectorAll("dl dd")[cost].textContent).toBe(shown);
    },
  );

  it("shows no Cost when bex-api answers none", () => {
    showing({ cost: null });
    render(drawer("details"));
    expect(detailLabels(screen.getByRole("dialog"))).not.toContain("Cost");
  });

  it.each([
    ["reads billing", true, { amountUsd: "0.2001", currency: "USD" }],
    ["does not read billing", false, null],
  ])(
    "holds the Details rows the ready tab draws for a caller who %s",
    (_, canViewBilling, cost) => {
      vi.mocked(useCapabilities).mockReturnValue(
        mockCapabilities({ canViewBilling }),
      );
      state.details = { sandbox: null, loading: true, refetch: vi.fn() };
      const { rerender } = render(drawer("details"));
      const dialog = screen.getByRole("dialog");
      const frame = detailLabels(dialog);
      expect(frame.includes("Cost")).toBe(canViewBilling);

      showing({ cost });
      rerender(drawer("details"));
      expect(detailLabels(dialog)).toEqual(frame);
    },
  );

  it("keeps the Cost row in the frame while the caller's grants are still loading", () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ canViewBilling: false, loading: true, loaded: false }),
    );
    state.details = { sandbox: null, loading: true, refetch: vi.fn() };
    render(drawer("details"));
    expect(detailLabels(screen.getByRole("dialog"))).toContain("Cost");
  });
});

// w1/m757: the Logs tab's frame is its toolbar and its 520 px panel with the
// status line under it (measured against the ready tab in a browser at 1440
// and 390 px, in eight languages).
describe("SandboxDrawer's Logs frame (w1/m757)", () => {
  it("holds the Logs tab's toolbar and panel while the sandbox loads", () => {
    state.details = { sandbox: null, loading: true, refetch: vi.fn() };
    render(drawer("logs"));
    const dialog = screen.getByRole("dialog");
    const panel = within(dialog).getByRole("status", { name: "Loading logs…" });
    expect(panel.firstElementChild).toHaveStyle({ height: "520px" });
    const toolbar = panel.previousElementSibling!;
    // Range and level, search, and Maximize with Options.
    expect(toolbar.children).toHaveLength(4);
    expect(
      within(dialog)
        .getAllByRole("tab", { hidden: true })
        .find((tab) => tab.getAttribute("aria-selected") === "true")
        ?.textContent,
    ).toBe("Logs");
  });
});

describe("StartedSandboxesList's loading frame (w1/m658 t009)", () => {
  it("holds one row while the sandboxes started from it load", () => {
    const { rerender, container } = render(
      <StartedSandboxesList
        groupId={GROUP.id}
        sandboxes={[]}
        loading
        empty="None yet."
      />,
    );
    expect(screen.getByRole("status")).toHaveTextContent("Loading");
    const loading = rowFrames(container.querySelector("ul")!);
    expect(loading).toHaveLength(1);

    rerender(
      <StartedSandboxesList
        groupId={GROUP.id}
        sandboxes={[{ id: SANDBOX.id, name: "alpha", status: "running" }]}
        loading={false}
        empty="None yet."
      />,
    );
    expect(rowFrames(container.querySelector("ul")!)).toEqual(loading);
  });
});

// w8-routine/m992: Render's lifecycle event of 2026-12-24 carries what made
// the transition (trigger) and the surface its request came through (source);
// its drawer labels both on the card, and words why a suspended sandbox is
// suspended in its status badge's tooltip.
describe("SandboxDrawer's lifecycle triggers and sources (w8-routine/m992)", () => {
  const ADA = {
    __typename: "EventUser",
    id: "usr-00000000000000000001",
    email: "ada@example.com",
    avatarDownload: null,
  };
  const event = (
    id: string,
    type: string,
    fields: Record<string, unknown>,
  ) => ({
    ...LIFECYCLE(id, type),
    userEmail: null,
    source: null,
    ...fields,
  });
  const CASES = [
    {
      name: "a CLI suspend",
      event: event("evt-cli", "SUSPENDING", {
        trigger: "MANUAL",
        source: "CLI",
        user: ADA,
      }),
      card: /Trigger.*Manual.*By.*ada@example.com.*via CLI/,
      absent: ["API key"],
    },
    {
      name: "an API key's suspend",
      event: event("evt-key", "SUSPENDING", {
        trigger: "MANUAL",
        source: "API",
        user: ADA,
        apiKeyId: "rnd_example-key",
      }),
      card: /Trigger.*Manual.*By.*ada@example.com.*via API.*API key.*rnd_example-key/,
      absent: [],
    },
    {
      name: "an idle suspend",
      event: event("evt-idle", "SUSPENDING", { trigger: "IDLE_TIMEOUT" }),
      card: /Trigger.*Idle timeout/,
      absent: ["By", "API key"],
    },
    {
      name: "an exec's wake",
      event: event("evt-exec", "RESUMING", {
        trigger: "CONNECTION",
        source: "CLI",
        user: ADA,
      }),
      card: /Trigger.*New command or file transfer.*By.*ada@example.com.*via CLI/,
      absent: ["API key"],
    },
    {
      name: "a URL wake",
      event: event("evt-url", "RESUMING", { trigger: "CONNECTION" }),
      card: /Trigger.*New command or file transfer/,
      absent: ["By", "API key"],
    },
    {
      name: "a request whose person is withheld",
      event: event("evt-anon", "SUSPENDING", {
        trigger: "MANUAL",
        source: "SDK",
      }),
      card: /Trigger.*Manual.*By.*SDK/,
      absent: ["API key"],
    },
  ];

  beforeEach(() => {
    vi.clearAllMocks();
    api = suspendApi();
    state.details = {
      sandbox: SANDBOX,
      loading: false,
      notFound: false,
      error: undefined,
      refetch: vi.fn(),
    };
    state.snapshots = { snapshots: [], loading: false, error: undefined };
    state.suspendCause = { events: [], loading: false, error: undefined };
  });

  it.each(CASES)(
    "labels $name's trigger and source as Render's card does",
    async ({ event, card, absent }) => {
      state.events = {
        events: [event],
        hasMore: false,
        loading: false,
        error: undefined,
        loadEarlier: vi.fn(),
        loadingEarlier: false,
        earlierError: false,
      };
      renderDrawer();
      const panel = screen.getByRole("tabpanel");
      await userEvent.click(within(panel).getAllByRole("button")[0]);
      const region = within(panel).getByRole("region");
      expect(region).toHaveTextContent(card);
      const labels = [...region.querySelectorAll("dt")].map(
        (dt) => dt.textContent,
      );
      for (const label of absent) expect(labels).not.toContain(label);
    },
  );

  // Render's Details label their Trigger row with the surface that started
  // the sandbox (Sandbox.trigger), SYSTEM as the platform.
  it.each([
    ["CLI", "CLI"],
    ["DASHBOARD", "Dashboard"],
    ["SYSTEM", "bex"],
  ])("reads a sandbox started by %s as %s in Details", (trigger, label) => {
    state.details = {
      ...(state.details as object),
      sandbox: { ...SANDBOX, trigger },
    };
    renderDrawer("details");
    expect(
      within(screen.getByRole("dialog")).getByText("Trigger", {
        selector: "dt",
      }).nextElementSibling,
    ).toHaveTextContent(new RegExp(`^${label}$`));
  });

  const suspended = {
    ...SANDBOX,
    status: "suspended",
    idleTimeoutSeconds: 300,
  };
  it.each([
    [
      "the idle timeout",
      [event("evt-s", "SUSPENDED", { trigger: "IDLE_TIMEOUT" })],
      "Reached configured idle timeout (5m)",
    ],
    [
      "a person through the CLI",
      [
        event("evt-s", "SUSPENDED", {
          trigger: "MANUAL",
          source: "CLI",
          user: ADA,
        }),
      ],
      "ada@example.com via CLI",
    ],
    [
      "a request with no person shown",
      [event("evt-s", "SUSPENDING", { trigger: "MANUAL", source: "API" })],
      "Requested via API",
    ],
    [
      "nothing, when the newest lifecycle event is not a suspend",
      [event("evt-r", "RESUMING", { trigger: "CONNECTION" })],
      "No cause recorded",
    ],
  ])(
    "says in the header's Suspended tooltip that %s suspended it",
    async (_, events, line) => {
      state.details = { ...(state.details as object), sandbox: suspended };
      state.events = {
        events: [],
        hasMore: false,
        loading: false,
        error: undefined,
        loadEarlier: vi.fn(),
        loadingEarlier: false,
        earlierError: false,
      };
      state.suspendCause = { events, loading: false, error: undefined };
      const user = userEvent.setup();
      renderDrawer();
      await user.hover(
        within(screen.getByRole("dialog")).getByText("Suspended", {
          selector: "[data-slot=badge]",
        }),
      );
      expect((await screen.findByRole("tooltip")).textContent).toBe(line);
    },
  );

  it("says the details are unavailable when the events cannot be read", async () => {
    state.details = { ...(state.details as object), sandbox: suspended };
    state.events = { events: [], loading: false, hasMore: false };
    state.suspendCause = {
      events: undefined,
      loading: false,
      error: new Error("down"),
    };
    const user = userEvent.setup();
    renderDrawer();
    await user.hover(
      within(screen.getByRole("dialog")).getByText("Suspended", {
        selector: "[data-slot=badge]",
      }),
    );
    expect((await screen.findByRole("tooltip")).textContent).toBe(
      "Details unavailable",
    );
  });
});
