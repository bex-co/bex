import type { ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  act,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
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

/**
 * jsdom lays nothing out (w8-routine/m996): the Events panel, the tab
 * panel, reads as `clientHeight` tall over `rowHeight` per list row (a card
 * or a day divider), each row `rowHeight` tall and below the one before it,
 * and scrolls as a browser's does, clamped to its content. Returns the undo.
 */
function layOutPanel(view = { clientHeight: 200, rowHeight: 40 }) {
  const tops = new WeakMap<Element, number>();
  const isPanel = (el: Element) => el.getAttribute("role") === "tabpanel";
  const contentHeight = (el: Element) =>
    Math.max(
      view.clientHeight,
      el.querySelectorAll("li").length * view.rowHeight,
    );
  Object.defineProperties(HTMLElement.prototype, {
    scrollHeight: {
      configurable: true,
      get(this: HTMLElement) {
        return isPanel(this) ? contentHeight(this) : 0;
      },
    },
    clientHeight: {
      configurable: true,
      get(this: HTMLElement) {
        return isPanel(this) ? view.clientHeight : 0;
      },
    },
    scrollTop: {
      configurable: true,
      get(this: HTMLElement) {
        return tops.get(this) ?? 0;
      },
      set(this: HTMLElement, value: number) {
        const most = isPanel(this)
          ? contentHeight(this) - view.clientHeight
          : 0;
        tops.set(this, Math.min(Math.max(0, value), most));
      },
    },
    offsetTop: {
      configurable: true,
      get(this: HTMLElement) {
        const panel = this.closest("[role=tabpanel]");
        if (this.tagName !== "LI" || !panel) return 0;
        const rows = [...panel.querySelectorAll("li")];
        return rows.indexOf(this as HTMLLIElement) * view.rowHeight;
      },
    },
    offsetHeight: {
      configurable: true,
      get(this: HTMLElement) {
        return this.tagName === "LI" && this.closest("[role=tabpanel]")
          ? view.rowHeight
          : 0;
      },
    },
  });
  return () => {
    for (const key of [
      "scrollHeight",
      "clientHeight",
      "scrollTop",
      "offsetTop",
      "offsetHeight",
    ])
      delete (HTMLElement.prototype as unknown as Record<string, unknown>)[key];
  };
}

/** The reader scrolls the Events panel to `top`. */
function scrollPanel(top: number) {
  const panel = screen.getByRole("tabpanel");
  panel.scrollTop = top;
  fireEvent.scroll(panel);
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
      earlierFailed: false,
    };
    state.suspendCause = { events: [], loading: false, error: undefined };
    state.terminate = vi.fn().mockResolvedValue({ failed: 0, unknown: false });
  });

  it("lists the events oldest first, as Render's drawer does, with each kind's words", async () => {
    renderDrawer();
    const items = within(screen.getByRole("dialog")).getAllByRole("listitem");
    expect(items.map((li) => li.textContent)).toEqual([
      expect.stringContaining("00:00:00"),
      expect.stringContaining("00:01:00"),
      expect.stringContaining("00:02:00"),
    ]);
    expect(
      within(items[2]).getByRole("button", { name: "Ran false" }),
    ).toHaveAttribute("aria-expanded", "false");
    const snapshot = within(items[1]).getByRole("button", { name: /Snapshot/ });
    const created = within(items[0]).getByRole("button", { name: "Created" });
    expect(screen.queryByRole("link", { name: "View snapshot" })).toBeNull();
    snapshot.focus();
    await userEvent.keyboard("{Enter}");
    const snapshotCard = screen.getByRole("region", { name: /Snapshot/ });
    expect(within(snapshotCard).getByRole("alert")).toHaveTextContent(
      "This capture timed out.",
    );
    // Render offers View snapshot only for a capture that did not fail.
    expect(
      within(snapshotCard).queryByRole("link", { name: "View snapshot" }),
    ).toBeNull();
    expect(
      within(snapshotCard).getByRole("button", { name: "Copy snapshot ID" }),
    ).toBeInTheDocument();
    // Render ends every card with its Time, a snapshot's too.
    expect(
      [...snapshotCard.querySelectorAll("dt")].map((dt) => dt.textContent),
    ).toEqual(["Type", "Snapshot ID", "Time"]);
    expect([...snapshotCard.querySelectorAll("dd")].at(-1)).toHaveTextContent(
      "Nov 26 10:01:00 AM UTC",
    );
    await userEvent.click(created);
    const creationCard = screen.getByRole("region", { name: "Created" });
    expect(creationCard).toHaveTextContent(
      /Source.*example-image.*Trigger.*Manual.*By.*ada@example.com.*via CLI.*API key.*example-key.*Time.*Nov 26 10:00:00 AM UTC$/,
    );
  });

  it("draws no day divider while every card is from one day, and no Load earlier events", () => {
    renderDrawer();
    const panel = screen.getByRole("tabpanel");
    expect(within(panel).getAllByRole("listitem")).toHaveLength(3);
    expect(panel.querySelectorAll('li[role="presentation"]')).toHaveLength(0);
    expect(
      screen.queryByRole("button", { name: "Load earlier events" }),
    ).toBeNull();
  });

  it("groups the cards by day once they span two, and shows the exact time on keyboard focus", async () => {
    const resuming = {
      ...LIFECYCLE("evt-resuming", "RESUMING"),
      timestamp: "2026-11-27T11:14:56Z",
    };
    const resumed = {
      ...LIFECYCLE("evt-resumed", "READY"),
      timestamp: "2026-11-27T11:15:00Z",
      resumed: true,
    };
    state.events.events = [resumed, resuming, ...EVENTS];
    renderDrawer();
    const panel = screen.getByRole("tabpanel");
    expect(within(panel).getAllByRole("listitem")).toHaveLength(4);
    // One divider before each day's first card, as Render's `$B` draws them.
    const rows = [...panel.querySelectorAll("li")].map((li) =>
      li.getAttribute("role") === "presentation"
        ? `day ${li.textContent}`
        : (li.querySelector("time")?.textContent ?? ""),
    );
    expect(rows).toEqual([
      "day Nov 26",
      "00:00:00",
      "00:01:00",
      "00:02:00",
      "day Nov 27",
      "25:14:56",
    ]);
    const user = userEvent.setup();
    const toggle = within(panel).getByRole("button", { name: "Resumed" });
    toggle.focus();
    await user.tab();
    expect(within(panel).getByText("25:14:56")).toHaveFocus();
    // Render's timestamp card, with the time since the card above.
    expect(await screen.findByRole("tooltip")).toHaveTextContent(
      /UTC:Nov 27 11:14:56 AM.*From previous:1d 1h$/,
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

  // w8-routine/523: beside a long value a detail's label keeps its width and
  // the value wraps, as w3-routine/235 gave MetadataList, and the tab's frame
  // draws the same label box.
  it("keeps each detail's label whole beside a long value, in the tab and its frame", () => {
    const labels = () => [
      ...screen.getByRole("dialog").querySelectorAll("dl dt"),
    ];
    state.details = { sandbox: null, loading: true, refetch: vi.fn() };
    const { rerender } = render(drawer("details"));
    const frame = labels();
    expect(frame.length).toBeGreaterThan(0);
    for (const dt of frame) expect(dt).toHaveClass("shrink-0");
    state.details = {
      sandbox: SANDBOX,
      loading: false,
      notFound: false,
      error: undefined,
      refetch: vi.fn(),
    };
    rerender(drawer("details"));
    expect(detailLabels(screen.getByRole("dialog"))).toContain("Started from");
    for (const dt of labels()) expect(dt).toHaveClass("shrink-0");
  });

  // w8-routine/523: Render's card body (`kV`, bundle index-D8BgFBVb.js, read
  // 2026-12-25) draws each row of every card kind as one grid line: the
  // label in an `auto` column, so a long Source never squeezes it to a letter
  // a line, and the value cut with an ellipsis.
  it("keeps each card row's label whole beside a long value, the value on one line, on every card kind", async () => {
    const image = `registry.example.com/${"team/".repeat(12)}app@sha256:${"0".repeat(64)}`;
    state.events = {
      ...state.events,
      events: EVENTS.map((event) =>
        event.__typename === "SandboxLifecycleEvent"
          ? { ...event, creationSource: image }
          : event,
      ),
    };
    renderDrawer();
    const panel = screen.getByRole("tabpanel");
    for (const name of ["Created", /Snapshot/, "Ran false"])
      await userEvent.click(within(panel).getByRole("button", { name }));
    const rows = within(panel)
      .getAllByRole("region")
      .flatMap((card) => [...card.querySelectorAll("dt")])
      .map((dt) => ({
        label: dt.textContent,
        row: dt.parentElement!.className,
        dt: dt.className,
        dd: dt.nextElementSibling!.className,
      }));
    const source = rows.find((row) => row.label === "Source")!;
    expect(source.row.split(" ")).toEqual(
      expect.arrayContaining(["grid", "grid-cols-[auto_minmax(0,1fr)]"]),
    );
    expect(source.dd.split(" ")).toEqual(
      expect.arrayContaining(["min-w-0", "truncate"]),
    );
    expect(within(panel).getByText(image).closest("dd")).not.toBeNull();
    // A lifecycle card's, a snapshot's and a command's rows are one kind.
    expect(rows.map((row) => row.label)).toEqual(
      expect.arrayContaining(["Source", "Snapshot ID", "Exit code"]),
    );
    expect(
      new Set(rows.map(({ row, dt, dd }) => `${row}|${dt}|${dd}`)).size,
    ).toBe(1);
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

  // w8-routine/503: Render's drawer has no Snapshots tab; a snapshot opens
  // from the event that took it, on the group's Snapshots page.
  it("opens a captured snapshot from its event on the Snapshots page", async () => {
    state.events = {
      ...state.events,
      events: [
        {
          ...EVENTS[1],
          outcome: "SUCCESS",
          snapshot: {
            ...EVENTS[1].snapshot,
            status: "available",
            failureCode: null,
            sizeBytes: 1024,
          },
        },
      ],
    };
    renderDrawer();
    await userEvent.click(screen.getByRole("button", { name: /Snapshot/ }));
    const card = screen.getByRole("region", { name: /Snapshot/ });
    expect(within(card).queryByRole("alert")).toBeNull();
    expect(
      within(card).getByRole("link", { name: "View snapshot" }),
    ).toHaveAttribute(
      "href",
      "/sandbox-groups/$sandboxGroupId/snapshots?snapshot=snp-0000000000000000000t",
    );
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

const ADA = {
  __typename: "EventUser",
  id: "usr-00000000000000000001",
  email: "ada@example.com",
  avatarDownload: null,
};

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
      earlierFailed: false,
    };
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

  // w8-routine/503: Render's bundle of 2026-12-24 (`index-D8BgFBVb.js`)
  // orders them `events`, `logs`, `shell`, `configurations`.
  it("comes in Render's order: Events, Logs, Shell, Details, with no Snapshots tab", () => {
    renderDrawer();
    expect(screen.getAllByRole("tab").map((tab) => tab.textContent)).toEqual([
      "Events",
      "Logs",
      "Shell",
      "Details",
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
      "Logs",
      "Details",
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
    // Oldest first: the finished command, then the one still running.
    const views = screen.getAllByRole("button", { name: "View in logs" });
    expect(views).toHaveLength(2);
    await userEvent.click(views[0]);
    expect(onView).toHaveBeenLastCalledWith(
      expect.objectContaining({
        id: "custom",
        startTime: "2026-11-26T10:04:45.000Z",
        endTime: "2026-11-26T10:06:15.000Z",
      }),
    );
    await userEvent.click(views[1]);
    expect(onView).toHaveBeenLastCalledWith(LIVE_TAIL);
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
      earlierFailed: false,
    };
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
        ["Time", "Nov 26 10:05:00 AM UTC"],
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
      rows: [
        ["Execution ID", "exe-11"],
        ["Time", "Nov 26 10:05:00 AM UTC"],
      ],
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

  it("opens an execution with no full command on its summary and Time, as Render's does", async () => {
    render(drawer("events"));
    await userEvent.click(row(/^Ran Ran a command/));
    expect(eventCard(screen.getByRole("region"))).toEqual({
      title: "Full command",
      text: "Ran a command",
      rows: [
        ["Exit code", "0"],
        ["Duration", "1m 5s"],
        ["Execution ID", "exe-12"],
        ["Time", "Nov 26 10:05:00 AM UTC"],
      ],
    });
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
  });

  // w8-routine/515: Render's `qB` (bundle index-D8BgFBVb.js, 2026-12-25), a
  // busy list named "Loading events" of three rows: a marker, a w-20 bar and
  // a w-16 bar. bex draws each at its own card's height.
  it("draws Render's three skeleton rows while its events load", () => {
    state.events = { events: [], loading: true, hasMore: false };
    const { rerender } = render(drawer("events"));
    const dialog = screen.getByRole("dialog");
    const frame = within(dialog).getByRole("list", { name: "Loading events" });
    expect(frame).toHaveAttribute("aria-busy", "true");
    const rowLayout = (row: Element) => ({
      row: row.className,
      summaryHeight: row.firstElementChild?.classList.contains("min-h-9"),
      timeColumns: row.children[1]?.classList.contains("tabular-nums"),
    });
    const rows = [...frame.children];
    expect(rows).toHaveLength(3);
    for (const row of rows) {
      expect(
        [...row.querySelectorAll("[data-slot=skeleton]")].map(
          (bar) => bar.className.match(/\b(size-2|w-20|w-16)\b/)?.[1],
        ),
      ).toEqual(["size-2", "w-20", "w-16"]);
      expect(row.textContent).toBe("");
    }
    const loading = rows.map(rowLayout);

    state.events = {
      events: [LIFECYCLE("evt-2", "READY"), LIFECYCLE("evt-1", "CREATED")],
      loading: false,
      hasMore: false,
      loadEarlier: vi.fn(),
      loadingEarlier: false,
      earlierFailed: false,
    };
    rerender(drawer("events"));
    expect(
      within(dialog).queryByRole("list", { name: "Loading events" }),
    ).toBeNull();
    const cards = [...dialog.querySelector("ol")!.children];
    expect(cards).toHaveLength(1);
    // Each skeleton row has a loaded card's box: its row, its 36 px summary
    // and its time column.
    expect(loading).toEqual(
      Array.from({ length: 3 }, () => rowLayout(cards[0])),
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
      "Logs",
      "Shell",
      "Details",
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
    // Search and range at the ready tab's heights, and Maximize with Options.
    const [search, range, ...rest] = toolbar.children;
    expect(rest).toHaveLength(1);
    for (const el of [search, range]) {
      expect(el).toHaveClass("h-8", "max-lg:h-11", "pointer-coarse:h-11");
    }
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
        earlierFailed: false,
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
        earlierFailed: false,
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

// w8-routine/m994: Render's drawer folds a transition's start and end into
// one card (its `wpe` and `xpe`, docs/render-artifacts/sandbox-groups.md
// § Lifecycle events: the fold), over every event the drawer has loaded.
describe("SandboxDrawer's folded timeline (w8-routine/m994)", () => {
  const at = (id: string, type: string, timestamp: string, fields = {}) => ({
    ...LIFECYCLE(id, type),
    timestamp,
    userEmail: null,
    source: null,
    ...fields,
  });
  const byAda = { trigger: "MANUAL", source: "CLI", user: ADA };
  const CREATED = at("evt-1", "CREATED", "2026-11-26T10:00:00Z", {
    ...byAda,
    creationSource: "example-image",
  });
  const READY = at("evt-2", "READY", "2026-11-26T10:00:02.1Z", {
    trigger: "MANUAL",
    source: "CLI",
  });
  const SUSPENDING = at("evt-3", "SUSPENDING", "2026-11-26T10:03:00Z", byAda);
  const SUSPENDED = at("evt-4", "SUSPENDED", "2026-11-26T10:03:01.2Z", byAda);
  const RESUMING = at("evt-5", "RESUMING", "2026-11-26T10:06:00Z", {
    ...byAda,
    trigger: "CONNECTION",
  });
  const COMMAND = {
    __typename: "SandboxExecutionEvent",
    id: "exe-1",
    timestamp: "2026-11-26T10:06:01Z",
    outcome: "SUCCESS",
    label: "echo hi",
    summary: "echo hi",
    executionId: "exe-1",
    executionType: "runs",
    operation: "sync",
    fullCommand: "echo hi",
    exitCode: 0,
    startedAt: "2026-11-26T10:06:01Z",
    completedAt: "2026-11-26T10:06:01Z",
  };
  const RESUMED = at("evt-6", "READY", "2026-11-26T10:06:02.5Z", {
    ...byAda,
    trigger: "CONNECTION",
    resumed: true,
  });
  const TERMINATED = at("evt-7", "TERMINATED", "2026-11-26T10:10:00Z", {
    trigger: "MANUAL",
    source: "DASHBOARD",
    user: ADA,
  });
  const failed = (event: ReturnType<typeof at>) => ({
    ...event,
    outcome: "ERROR",
  });

  const showEvents = (events: unknown[], hasMore = false) => {
    state.events = {
      events,
      hasMore,
      loading: false,
      error: undefined,
      loadEarlier: vi.fn(),
      loadingEarlier: false,
      earlierFailed: false,
    };
  };
  /** The lifecycle cards, oldest first, by the words of their titles. */
  const LIFECYCLE_TITLE =
    /^(Created|Ready|Suspending|Suspended|Resuming|Resumed|Terminated|Errored|Resume failed|Failed to start|Errored · terminated)$/;
  const cards = () =>
    within(screen.getByRole("tabpanel"))
      .getAllByRole("button", { name: LIFECYCLE_TITLE })
      .map((card) => card.textContent);
  /** An element's words, as read aloud: an avatar's initial is hidden. */
  const spoken = (element: Element | null) => {
    const words: string[] = [];
    const walk = document.createTreeWalker(element!, NodeFilter.SHOW_TEXT);
    for (let node = walk.nextNode(); node; node = walk.nextNode())
      if (!node.parentElement?.closest("[aria-hidden=true]"))
        words.push(node.textContent ?? "");
    return words.join(" ").replace(/\s+/g, " ").trim();
  };
  /** Opens a card and reads its rows, label then value. */
  const openCard = async (name: string) => {
    const panel = screen.getByRole("tabpanel");
    const card = within(panel).getByRole("button", { name });
    await userEvent.click(card);
    const region = within(panel).getByRole("region", { name });
    return {
      card,
      rows: [...region.querySelectorAll("dt")].map(
        (dt) => `${dt.textContent}: ${spoken(dt.nextElementSibling)}`,
      ),
    };
  };
  const badge = (card: HTMLElement) =>
    card.querySelector("[aria-hidden] > span")?.className ?? "";

  beforeEach(() => {
    vi.clearAllMocks();
    api = suspendApi();
    state.details = {
      sandbox: {
        ...SANDBOX,
        status: "terminated",
        endedAt: TERMINATED.timestamp,
      },
      loading: false,
      notFound: false,
      error: undefined,
      refetch: vi.fn(),
    };
    state.suspendCause = { events: [], loading: false, error: undefined };
  });

  it("draws a created, suspended, resumed and terminated sandbox as four cards, each with Render's Duration or Ran for", async () => {
    showEvents([
      TERMINATED,
      RESUMED,
      COMMAND,
      RESUMING,
      SUSPENDED,
      SUSPENDING,
      READY,
      CREATED,
    ]);
    renderDrawer();
    expect(cards()).toEqual(["Created", "Suspended", "Resumed", "Terminated"]);
    // The command between the resume and its end stays its own card.
    expect(
      screen.getByRole("button", { name: "Ran echo hi" }),
    ).toBeInTheDocument();
    // A folded card sits at its start's time.
    const times = within(screen.getByRole("tabpanel"))
      .getAllByRole("listitem")
      .map((item) => item.querySelector("time")?.textContent);
    expect(times).toEqual([
      "00:00:00",
      "00:03:00",
      "00:06:00",
      "00:06:01",
      "00:10:00",
    ]);

    expect((await openCard("Created")).rows).toEqual([
      "Duration: 2.1s",
      "Source: example-image",
      "Trigger: Manual",
      "By: ada@example.com via CLI",
      "Time: Nov 26 10:00:00 AM UTC",
    ]);
    expect((await openCard("Suspended")).rows).toEqual([
      "Trigger: Manual",
      "By: ada@example.com via CLI",
      "Duration: 1.2s",
      "Time: Nov 26 10:03:00 AM UTC",
    ]);
    expect((await openCard("Resumed")).rows).toEqual([
      "Trigger: New command or file transfer",
      "By: ada@example.com via CLI",
      "Duration: 2.5s",
      "Time: Nov 26 10:06:00 AM UTC",
    ]);
    expect((await openCard("Terminated")).rows).toEqual([
      "Trigger: Manual",
      "By: ada@example.com via Dashboard",
      "Ran for: 10m",
      "Time: Nov 26 10:10:00 AM UTC",
    ]);
  });

  it("reads a lone Suspending as Suspending, and a create not yet ready as Created with no Duration", async () => {
    state.details = {
      ...(state.details as object),
      sandbox: { ...SANDBOX, status: "suspending" },
    };
    showEvents([SUSPENDING, CREATED]);
    renderDrawer();
    expect(cards()).toEqual(["Created", "Suspending"]);
    expect((await openCard("Created")).rows).toEqual([
      "Source: example-image",
      "Trigger: Manual",
      "By: ada@example.com via CLI",
      "Time: Nov 26 10:00:00 AM UTC",
    ]);
    expect((await openCard("Suspending")).rows).not.toContainEqual(
      expect.stringMatching(/^Duration/),
    );
  });

  it("folds a start that a scroll to the top brings into the end already shown", async () => {
    // One card's height: the two cards scroll, and the panel opens on the
    // newer one.
    const restore = layOutPanel({ clientHeight: 40, rowHeight: 40 });
    try {
      showEvents([TERMINATED, SUSPENDED], true);
      const { rerender } = render(drawer("events"));
      expect(cards()).toEqual(["Suspended", "Terminated"]);
      // Its start is on the next page: no pair, so no Duration yet.
      expect((await openCard("Suspended")).rows).toEqual([
        "Trigger: Manual",
        "By: ada@example.com via CLI",
        "Time: Nov 26 10:03:01 AM UTC",
      ]);
      scrollPanel(0);
      expect(state.events.loadEarlier).toHaveBeenCalledTimes(1);

      showEvents([TERMINATED, SUSPENDED, SUSPENDING, READY, CREATED]);
      rerender(drawer("events"));
      expect(cards()).toEqual(["Created", "Suspended", "Terminated"]);
      // The card the reader was at is now its start's, of another id: the
      // view stays where it was, as Render's list, which keeps the card at
      // the reader's top by its id, keeps it (w8-routine/519).
      expect(screen.getByRole("tabpanel").scrollTop).toBe(0);
      expect((await openCard("Suspended")).rows).toContain("Duration: 1.2s");
    } finally {
      restore();
    }
  });

  it("turns an open Suspending card into Suspended when its end arrives, and keeps it open", async () => {
    state.details = {
      ...(state.details as object),
      sandbox: { ...SANDBOX, status: "suspending" },
    };
    showEvents([SUSPENDING, READY, CREATED]);
    const { rerender } = render(drawer("events"));
    await openCard("Suspending");

    showEvents([SUSPENDED, SUSPENDING, READY, CREATED]);
    rerender(drawer("events"));
    expect(cards()).toEqual(["Created", "Suspended"]);
    expect(
      within(screen.getByRole("tabpanel")).getByRole("region", {
        name: "Suspended",
      }),
    ).toHaveTextContent(/Duration.*1\.2s/);
  });

  it("reads a transition that completed at its request's instant as one card", () => {
    // bex-api sorts a tie by id, newest first: here the end comes first.
    const start = at("evt-b", "SUSPENDING", "2026-11-26T10:03:00Z", byAda);
    const end = at("evt-a", "SUSPENDED", "2026-11-26T10:03:00Z", byAda);
    showEvents([start, end, READY, CREATED]);
    renderDrawer();
    expect(cards()).toEqual(["Created", "Suspended"]);
  });

  it.each([
    {
      name: "a failed suspend run, with its failed attempts",
      events: [
        failed({
          ...SUSPENDING,
          id: "evt-3c",
          timestamp: "2026-11-26T10:03:02Z",
        }),
        failed({
          ...SUSPENDING,
          id: "evt-3b",
          timestamp: "2026-11-26T10:03:01Z",
        }),
        failed(SUSPENDING),
        READY,
        CREATED,
      ],
      cards: ["Created", "Suspending"],
      open: "Suspending",
      rows: [
        "Trigger: Manual",
        "By: ada@example.com via CLI",
        "Failed attempts: 3",
        "Time: Nov 26 10:03:00 AM UTC",
      ],
    },
    {
      name: "a suspend that failed once, with no count",
      events: [failed(SUSPENDING), READY, CREATED],
      cards: ["Created", "Suspending"],
      open: "Suspending",
      rows: [
        "Trigger: Manual",
        "By: ada@example.com via CLI",
        "Time: Nov 26 10:03:00 AM UTC",
      ],
    },
    {
      name: "a failed resume and the suspension it left",
      events: [
        at("evt-8", "SUSPENDED", "2026-11-26T10:06:05Z"),
        failed(RESUMING),
        SUSPENDED,
        SUSPENDING,
        READY,
        CREATED,
      ],
      cards: ["Created", "Suspended", "Resume failed"],
      open: "Resume failed",
      rows: [
        "Trigger: New command or file transfer",
        "By: ada@example.com via CLI",
        "Time: Nov 26 10:06:00 AM UTC",
      ],
    },
    {
      name: "an errored create and its terminate",
      events: [
        TERMINATED,
        at("evt-9", "ERRORED", "2026-11-26T10:00:30Z", { trigger: "SYSTEM" }),
        CREATED,
      ],
      cards: ["Failed to start"],
      open: "Failed to start",
      rows: [
        "Error: Errored",
        "Trigger: bex",
        "Source: example-image",
        "Trigger: Manual",
        "By: ada@example.com via CLI",
        "Time: Nov 26 10:00:00 AM UTC",
      ],
    },
    {
      name: "a sandbox that errored after it started, then terminated",
      events: [
        TERMINATED,
        at("evt-9", "ERRORED", "2026-11-26T10:04:00Z", { trigger: "SYSTEM" }),
        READY,
        CREATED,
      ],
      cards: ["Created", "Errored · terminated"],
      open: "Errored · terminated",
      rows: ["Trigger: bex", "Time: Nov 26 10:04:00 AM UTC"],
    },
  ])("reads $name as Render's one failure card", async (form) => {
    showEvents(form.events);
    renderDrawer();
    expect(cards()).toEqual(form.cards);
    const { card, rows } = await openCard(form.open);
    expect(rows).toEqual(form.rows);
    expect(badge(card)).toContain("bg-destructive");
  });
});

// w8-routine/m996: Render's Events panel (`Ufe` and the hook `Ape`, bundle of
// 2026-12-25) opens at its end, keeps a reader there as newer events come,
// and loads the page before the oldest card within 20 px of its top, with a
// spinner and no button, keeping the cards in view where they were.
describe("SandboxDrawer's Events panel (w8-routine/m996)", () => {
  /** `n` commands a second apart from `from`, newest first as bex-api
   *  answers them. */
  const commands = (n: number, from = 0) =>
    Array.from({ length: n }, (_, i) => {
      const at = from + n - 1 - i;
      return {
        __typename: "SandboxExecutionEvent",
        id: `exe-${at}`,
        timestamp: new Date(
          Date.parse("2026-11-26T10:00:00Z") + at * 1000,
        ).toISOString(),
        outcome: "SUCCESS",
        label: `echo ${at}`,
        summary: `echo ${at}`,
        executionId: `exe-${at}`,
        executionType: "runs",
        operation: "sync",
        fullCommand: `echo ${at}`,
        exitCode: 0,
        startedAt: null,
        completedAt: null,
      };
    });
  const load = vi.fn();
  const showEvents = (events: unknown[], fields = {}) => {
    state.events = {
      events,
      hasMore: true,
      loading: false,
      error: undefined,
      loadEarlier: load,
      loadingEarlier: false,
      ...fields,
    };
  };
  const panel = () => screen.getByRole("tabpanel", { name: "Events" });
  const rowText = (index: number) =>
    panel().querySelectorAll("li")[index]?.textContent;
  const returnButton = () =>
    screen.queryByRole("button", { name: "Return to Bottom" });
  /** The page sizes the panel asked for, in order. */
  const asked = () => load.mock.calls.map(([size]) => size as number);
  // The panel reads the reader's speed from performance.now(): the tests
  // move this clock by hand.
  let clock = 0;
  /** The reader scrolls the panel to `top`, `ms` after their last move. */
  const scrollAt = (top: number, ms: number) => {
    clock += ms;
    scrollPanel(top);
  };
  /** Lets a page the panel asked for resolve. */
  const settle = () => act(async () => {});
  let restore = () => {};

  beforeEach(() => {
    vi.clearAllMocks();
    load.mockReset();
    api = suspendApi();
    state.details = {
      sandbox: SANDBOX,
      loading: false,
      notFound: false,
      error: undefined,
      refetch: vi.fn(),
    };
    state.suspendCause = { events: [], loading: false, error: undefined };
    clock = 100_000;
    vi.spyOn(performance, "now").mockImplementation(() => clock);
    // 200 px tall, 40 px a card: ten cards scroll 200 px.
    restore = layOutPanel();
  });
  afterEach(() => {
    restore();
    vi.mocked(performance.now).mockRestore();
  });

  it("opens at its end, the newest card at the bottom, and keeps a reader there as a newer card arrives", () => {
    showEvents(commands(10, 5));
    const { rerender } = render(drawer("events"));
    expect(rowText(0)).toContain("echo 5");
    expect(rowText(9)).toContain("echo 14");
    expect(panel().scrollTop).toBe(200);
    expect(returnButton()).toBeNull();

    showEvents(commands(11, 5));
    rerender(drawer("events"));
    expect(rowText(10)).toContain("echo 15");
    expect(panel().scrollTop).toBe(240);
    // The panel is a keyboard stop of its own, named by its tab.
    expect(panel()).toHaveAttribute("tabindex", "0");
  });

  it("leaves a reader who scrolled up where they are as a newer card arrives, an open card open, and Return to Bottom takes them back", async () => {
    showEvents(commands(10, 5));
    const { rerender } = render(drawer("events"));
    await userEvent.click(screen.getByRole("button", { name: "Ran echo 9" }));
    scrollPanel(100);
    expect(returnButton()).toBeInTheDocument();

    showEvents(commands(11, 5));
    rerender(drawer("events"));
    expect(panel().scrollTop).toBe(100);
    expect(screen.getByRole("button", { name: "Ran echo 9" })).toHaveAttribute(
      "aria-expanded",
      "true",
    );

    await userEvent.click(returnButton()!);
    expect(panel().scrollTop).toBe(240);
    expect(returnButton()).toBeNull();
  });

  // w8-routine/514: Render's panel reads ahead of the reader (`Qv`).
  it("loads earlier events within one panel height of the top at rest and two while the reader moves toward it, once while a page loads, and not further down", async () => {
    // Twenty cards: the end is 600 px from the top.
    showEvents(commands(20, 5));
    const { rerender } = render(drawer("events"));
    expect(load).not.toHaveBeenCalled();
    scrollAt(201, 1000);
    expect(load).not.toHaveBeenCalled();
    scrollAt(380, 1000);
    expect(load).not.toHaveBeenCalled();
    // 20 px up in 100 ms: within two panel heights.
    scrollAt(360, 100);
    expect(asked()).toEqual([50]);
    // The page is still being asked for.
    scrollAt(340, 10);
    expect(load).toHaveBeenCalledTimes(1);
    await settle();

    state.events = { ...state.events, loadingEarlier: true };
    rerender(drawer("events"));
    scrollAt(5, 100);
    expect(load).toHaveBeenCalledTimes(1);
    expect(
      screen.queryByRole("button", { name: "Load earlier events" }),
    ).toBeNull();
  });

  it("loads earlier events as far ahead as a reader scrolling toward the top goes in twice the last page's latency", async () => {
    // A hundred cards: the end is 3,800 px from the top.
    showEvents(commands(100));
    load.mockImplementation(async () => {
      clock += 1500;
      return true;
    });
    render(drawer("events"));
    scrollAt(3700, 1000);
    // 4 px a ms, smoothed: 1.6, 2.56, then 3.136 px a ms, which reaches the
    // top in twice 500 ms from 3,136 px.
    scrollAt(3300, 100);
    scrollAt(2900, 100);
    expect(load).not.toHaveBeenCalled();
    scrollAt(2500, 100);
    expect(load).toHaveBeenCalledTimes(1);
    await settle();

    // That page took 1.5 s: the same speed now reads ahead from 4,800 px.
    fireEvent.wheel(panel());
    scrollAt(3800, 1000);
    scrollAt(3700, 1000);
    scrollAt(3300, 100);
    expect(load).toHaveBeenCalledTimes(2);
  });

  it.each([
    { reader: "still moves toward the top", pageMs: 0, pages: 2 },
    { reader: "stopped 600 ms ago", pageMs: 600, pages: 1 },
  ])(
    "reads ahead again as a page lands while the reader $reader: $pages page(s)",
    async ({ pageMs, pages }) => {
      showEvents(commands(20, 5));
      load.mockImplementation(async () => {
        clock += pageMs;
        return true;
      });
      const { rerender } = render(drawer("events"));
      scrollAt(500, 1000);
      // 2 px a ms, smoothed to 0.8: within 800 px.
      scrollAt(300, 100);
      expect(load).toHaveBeenCalledTimes(1);
      await settle();

      // Five cards land above: 500 px from the top, within the reach of a
      // reader who has not slowed down, and not of one at rest.
      showEvents(commands(25, 0));
      rerender(drawer("events"));
      expect(panel().scrollTop).toBe(500);
      expect(load).toHaveBeenCalledTimes(pages);
    },
  );

  it("counts no move of the reader's in a page that lands above the cards in view", async () => {
    showEvents(commands(20, 5));
    load.mockResolvedValue(true);
    const { rerender } = render(drawer("events"));
    scrollAt(500, 1000);
    scrollAt(300, 100);
    await settle();
    fireEvent.wheel(panel());

    // The page moves the view 200 px down, which the reader did not do:
    // 50 px up in 50 ms more still reads ahead.
    showEvents(commands(25, 0));
    rerender(drawer("events"));
    expect(load).toHaveBeenCalledTimes(1);
    scrollAt(450, 50);
    expect(load).toHaveBeenCalledTimes(2);
  });

  it("asks at most four pages away from the top between two presses, and any number at the top", async () => {
    showEvents(commands(100));
    load.mockResolvedValue(true);
    render(drawer("events"));
    for (const top of [150, 160, 150, 160]) {
      scrollAt(top, 1000);
      await settle();
    }
    expect(load).toHaveBeenCalledTimes(4);
    scrollAt(150, 1000);
    expect(load).toHaveBeenCalledTimes(4);
    scrollAt(10, 1000);
    expect(load).toHaveBeenCalledTimes(5);
    await settle();

    fireEvent.pointerDown(panel());
    scrollAt(150, 1000);
    expect(load).toHaveBeenCalledTimes(6);
  });

  it("asks larger pages of a reader who keeps scrolling toward the top, and 50 events again after a turn", async () => {
    // Thirty cards of 400 px: the end is 11,800 px from the top.
    restore();
    restore = layOutPanel({ clientHeight: 200, rowHeight: 400 });
    showEvents(commands(30));
    load.mockResolvedValue(true);
    render(drawer("events"));
    // Render reckons 44 px a row: 41 rows up in 100 ms grow the page to 100.
    scrollAt(11000, 1000);
    scrollAt(10000, 100);
    scrollAt(9000, 100);
    scrollAt(8000, 100);
    scrollAt(7000, 100);
    expect(load).not.toHaveBeenCalled();
    // 80 more rows grow it to 150, asked only within 100 rows of the top.
    scrollAt(6500, 50);
    await settle();
    scrollAt(5500, 100);
    await settle();
    scrollAt(4000, 100);
    await settle();
    expect(asked()).toEqual([100, 100, 150]);

    scrollAt(4100, 100);
    scrollAt(150, 1000);
    expect(asked()).toEqual([100, 100, 150, 50]);
  });

  it("keeps the cards in view where they were as an earlier page lands above them, an open card open", async () => {
    showEvents(commands(10, 5));
    const { rerender } = render(drawer("events"));
    await userEvent.click(screen.getByRole("button", { name: "Ran echo 7" }));
    scrollPanel(0);
    expect(load).toHaveBeenCalledTimes(1);
    expect(rowText(0)).toContain("echo 5");

    showEvents(commands(15, 0), { hasMore: false });
    rerender(drawer("events"));
    // Five cards, 200 px, landed above: echo 5 is still at the view's top.
    expect(rowText(0)).toContain("echo 0");
    expect(panel().scrollTop).toBe(200);
    expect(rowText(200 / 40)).toContain("echo 5");
    expect(screen.getByRole("button", { name: "Ran echo 7" })).toHaveAttribute(
      "aria-expanded",
      "true",
    );
  });

  it("shows Loading earlier events at the top while a page loads, and not far from it", async () => {
    showEvents(commands(10, 5), { loadingEarlier: true });
    const { rerender } = render(drawer("events"));
    // At the end, 200 px from the top: no spinner.
    await new Promise((resolve) => setTimeout(resolve, 300));
    expect(screen.queryByRole("status")).toBeNull();

    showEvents(commands(10, 5));
    rerender(drawer("events"));
    scrollPanel(0);
    state.events = { ...state.events, loadingEarlier: true };
    rerender(drawer("events"));
    expect(
      await screen.findByRole("status", { name: "Loading earlier events" }),
    ).toBeInTheDocument();

    state.events = { ...state.events, loadingEarlier: false };
    rerender(drawer("events"));
    await waitFor(() => expect(screen.queryByRole("status")).toBeNull());
  });

  // w8-routine/519: Render's list keeps as many events as it loaded, so a
  // newer card at the end comes with the oldest card leaving the top.
  it("keeps the cards in view where they were as the oldest card leaves the top and a newer one lands at the end", () => {
    showEvents(commands(10, 5));
    const { rerender } = render(drawer("events"));
    // echo 7's card, 20 px into it, is at the view's top.
    scrollPanel(100);

    showEvents(commands(10, 6));
    rerender(drawer("events"));
    expect(rowText(0)).toContain("echo 6");
    expect(rowText(9)).toContain("echo 15");
    expect(panel().scrollTop).toBe(60);
    expect(rowText(1)).toContain("echo 7");

    // A reader at the end stays there.
    scrollPanel(200);
    showEvents(commands(10, 7));
    rerender(drawer("events"));
    expect(rowText(9)).toContain("echo 16");
    expect(panel().scrollTop).toBe(200);
  });

  it("leaves the panel where it is when the card at the reader's top leaves", () => {
    showEvents(commands(10, 5));
    const { rerender } = render(drawer("events"));
    scrollPanel(30);

    showEvents(commands(10, 6));
    rerender(drawer("events"));
    expect(panel().scrollTop).toBe(30);
  });

  it("loads the next page at once while the cards do not fill the panel, and after a failed page only on a scroll to the top", async () => {
    showEvents(commands(3));
    load.mockResolvedValue(false);
    const { rerender } = render(drawer("events"));
    expect(asked()).toEqual([50]);
    await settle();

    // The page failed: the cards are the same, and Render's panel shows no
    // line and waits for the reader.
    state.events = { ...state.events, loadingEarlier: true };
    rerender(drawer("events"));
    state.events = { ...state.events, loadingEarlier: false };
    rerender(drawer("events"));
    expect(load).toHaveBeenCalledTimes(1);
    expect(screen.queryByText(/Couldn't load events/)).toBeNull();
    scrollPanel(0);
    expect(load).toHaveBeenCalledTimes(2);
  });

  it("loads the next page at once as a page lands and the cards still do not fill the panel", async () => {
    showEvents(commands(3, 2));
    load.mockResolvedValue(true);
    const { rerender } = render(drawer("events"));
    expect(load).toHaveBeenCalledTimes(1);
    await settle();

    showEvents(commands(5));
    rerender(drawer("events"));
    expect(load).toHaveBeenCalledTimes(2);
  });

  // w8-routine/520: Render's `?event=`, which a failed snapshot's View in
  // timeline links to.
  it("opens on the event a link focuses, its card open in the panel's middle", () => {
    showEvents(commands(10, 5));
    render(drawer("events", { focusedEventId: "exe-8" }));
    // echo 8's card is the fourth, 120 px down: 80 px above it, the panel's
    // 200 px centre its 40.
    expect(panel().scrollTop).toBe(40);
    expect(screen.getByRole("button", { name: "Ran echo 8" })).toHaveAttribute(
      "aria-expanded",
      "true",
    );
    expect(returnButton()).toBeInTheDocument();
    expect(load).not.toHaveBeenCalled();
  });

  it("pages back 100 events at a time for a focused event not yet loaded, then scrolls to it", async () => {
    showEvents(commands(10, 50));
    load.mockResolvedValue(true);
    const { rerender } = render(drawer("events", { focusedEventId: "exe-8" }));
    // Not loaded: the panel stays at its end and asks for the page before.
    expect(panel().scrollTop).toBe(200);
    expect(asked()).toEqual([100]);
    await settle();

    showEvents(commands(20, 40));
    rerender(drawer("events", { focusedEventId: "exe-8" }));
    expect(asked()).toEqual([100, 100]);
    await settle();

    showEvents(commands(60), { hasMore: false });
    rerender(drawer("events", { focusedEventId: "exe-8" }));
    expect(asked()).toEqual([100, 100]);
    // echo 8's card is the ninth, 320 px down, centred at 240.
    expect(panel().scrollTop).toBe(240);
    expect(screen.getByRole("button", { name: "Ran echo 8" })).toHaveAttribute(
      "aria-expanded",
      "true",
    );
  });

  it("asks at most ten pages for a focused event it does not find", async () => {
    showEvents(commands(10, 50));
    load.mockResolvedValue(true);
    const { rerender } = render(drawer("events", { focusedEventId: "exe-0" }));
    for (let page = 0; page < 12; page++) {
      await settle();
      state.events = { ...state.events, loadingEarlier: true };
      rerender(drawer("events", { focusedEventId: "exe-0" }));
      state.events = { ...state.events, loadingEarlier: false };
      rerender(drawer("events", { focusedEventId: "exe-0" }));
    }
    expect(asked()).toEqual(Array(10).fill(100));
  });

  it("focuses the card an event folds into", () => {
    showEvents([
      ...commands(10, 5),
      {
        ...EVENTS[2],
        id: "ready",
        lifecycleType: "READY",
        label: "Ready",
        timestamp: "2026-11-26T10:00:02Z",
      },
      { ...EVENTS[2], timestamp: "2026-11-26T10:00:01Z" },
    ]);
    render(drawer("events", { focusedEventId: "ready" }));
    // The Created card, the first, holds the Ready: the panel's top.
    expect(rowText(0)).toContain("Created");
    expect(panel().scrollTop).toBe(0);
  });

  it("reads a focused event on the Events tab alone", () => {
    showEvents(commands(10, 5));
    const { rerender } = render(drawer("details", { focusedEventId: "exe-8" }));
    rerender(drawer("events"));
    expect(panel().scrollTop).toBe(200);
    expect(screen.getByRole("button", { name: "Ran echo 8" })).toHaveAttribute(
      "aria-expanded",
      "false",
    );
  });

  it("keeps the reader's place while another tab shows, and the end for a reader who was there", () => {
    showEvents(commands(10, 5));
    const { rerender } = render(drawer("events"));
    scrollPanel(100);
    rerender(drawer("details"));
    rerender(drawer("events"));
    expect(panel().scrollTop).toBe(100);

    scrollPanel(200);
    rerender(drawer("details"));
    showEvents(commands(11, 5));
    rerender(drawer("events"));
    expect(panel().scrollTop).toBe(240);
  });
});
