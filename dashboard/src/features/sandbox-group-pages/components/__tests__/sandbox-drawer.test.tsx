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
    useGroupSnapshots: () => state.snapshots,
    useTerminateSandboxes: () => ({
      terminate: state.terminate,
      pending: false,
    }),
  }),
);

import { SandboxDrawer } from "@/features/sandbox-group-pages/components/sandbox-drawer";
import { StartedSandboxesList } from "@/features/sandbox-group-pages/components/parts";
import type { SandboxDrawerTab } from "@/features/sandbox-group-pages/lib/drawer-tabs";

const GROUP = {
  __typename: "SandboxGroup" as const,
  id: "sbg-dc44tha9086ovmjtv6c0",
  name: "agents",
  region: "oregon",
  isDefault: false,
  environmentId: null,
  concurrencyLimit: 20,
  ownerId: "tea-a",
  createdAt: null,
  updatedAt: null,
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
  region: "oregon",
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
    trigger: "CLI",
    userEmail: "ada@example.com",
  },
];

// The bex-api the drawer's suspension goes to: the real useSuspendSandboxes
// runs against it, so a test reads the mutations that left the drawer.
let api = suspendApi();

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
    state.terminate = vi.fn().mockResolvedValue([]);
  });

  it("lists the events newest first with each kind's words, and loads earlier ones", async () => {
    renderDrawer();
    const items = within(screen.getByRole("dialog")).getAllByRole("listitem");
    expect(items.map((li) => li.textContent)).toEqual([
      expect.stringContaining("Exit code 1"),
      expect.stringContaining("This capture timed out."),
      expect.stringContaining("CLI · ada@example.com"),
    ]);
    expect(screen.getByRole("link", { name: "View snapshot" })).toHaveAttribute(
      "href",
      expect.stringContaining("snapshot=snp-0000000000000000000t"),
    );
    await userEvent.click(
      screen.getByRole("button", { name: "Load earlier events" }),
    );
    expect(state.events.loadEarlier).toHaveBeenCalled();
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
    expect(
      within(dialog).getByRole("link", { name: "Go to snapshot" }),
    ).toHaveAttribute(
      "href",
      expect.stringContaining("snapshot=snp-0000000000000000000s"),
    );
    expect(within(dialog).getByText("ada@example.com")).toBeInTheDocument();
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
  trigger: "DASHBOARD",
  userEmail: "ada@example.com",
});

// t009's production walk: each of these said "Loading" on one line, and the
// drawer grew by the list when the data landed (the Events tab from 20 to
// 506 px). Each now draws the ready rows' line boxes while it loads.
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
    const loading = rowFrames(dialog.querySelector("ol")!);
    expect(loading).toHaveLength(2);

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
    expect(rowFrames(dialog.querySelector("ol")!)).toEqual(loading);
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
      "Snapshots",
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
      frame.tabs.map(([name, cls]) => [
        name,
        cls!.replace(/\s*disabled:\S+/g, ""),
      ]),
    );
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
