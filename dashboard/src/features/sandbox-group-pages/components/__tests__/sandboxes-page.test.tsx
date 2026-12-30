import type { ReactNode } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { press } from "@/test/press";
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
  Link: ({ to, children, ...rest }: { to: string; children: ReactNode }) => (
    <a href={to} {...rest}>
      {children}
    </a>
  ),
}));

const state = vi.hoisted(() => ({
  list: {} as Record<string, unknown>,
  calls: [] as Record<string, unknown>[],
  terminate: vi.fn(),
  suspendCause: {} as Record<string, unknown>,
  suspendCauseReads: [] as string[],
}));

vi.mock(
  "@/features/sandbox-group-pages/hooks/use-group-pages",
  async (importOriginal) => ({
    ...(await importOriginal<
      typeof import("@/features/sandbox-group-pages/hooks/use-group-pages")
    >()),
    useGroupSandboxes: (q: Record<string, unknown>) => {
      state.calls.push(q);
      return state.list;
    },
    useTerminateSandboxes: () => ({
      terminate: state.terminate,
      pending: false,
    }),
    useSandboxSuspendCause: (sandboxId: string) => {
      state.suspendCauseReads.push(sandboxId);
      return state.suspendCause;
    },
  }),
);

vi.mock(
  "@/features/sandbox-group-pages/components/sandbox-drawer",
  async (importOriginal) => ({
    ...(await importOriginal<
      typeof import("@/features/sandbox-group-pages/components/sandbox-drawer")
    >()),
    SandboxDrawer: ({ sandboxId }: { sandboxId: string }) => (
      <div>drawer {sandboxId}</div>
    ),
  }),
);

import { SandboxesPage } from "@/features/sandbox-group-pages/components/sandboxes-page";
import { SandboxesPageSkeleton } from "@/features/sandbox-group-pages/components/group-page-skeletons";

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

function row(id: string, status: string, name: string | null = null) {
  return {
    __typename: "Sandbox" as const,
    id,
    name,
    status,
    createdAt: "2026-11-26T10:00:00Z",
    startedAt: "2026-11-26T10:00:05Z",
    endedAt: status === "terminated" ? "2026-11-26T10:05:00Z" : null,
    errorReason: null,
    timeoutSeconds: 3600,
    timeoutAt: null,
    idleTimeoutSeconds: 900,
    dataCenter: {
      __typename: "DataCenter" as const,
      id: "fsn1",
      name: "Falkenstein, Germany",
    },
    image: null,
    plan: "1c-2g",
    planSpec: null,
    networkPolicy: null,
    sourceSnapshotId: null,
    sourceBuildId: null,
    sourceBuild: null,
    source: null,
    trigger: "DASHBOARD",
    sandboxGroupId: GROUP.id,
  };
}

function listState(over: Record<string, unknown> = {}) {
  return {
    sandboxes: [
      row("sbx-0000000000000000000a", "running", "alpha"),
      row("sbx-0000000000000000000b", "running"),
      row("sbx-0000000000000000000c", "terminated"),
    ],
    cursor: "sbx-0000000000000000000c",
    hasMore: true,
    loading: false,
    error: undefined,
    refetch: vi.fn(),
    runs: {
      total: 4,
      errored: 1,
      succeeded: 3,
      buckets: [{ time: "2026-11-26T10:00:00Z", succeeded: 3, errored: 1 }],
    },
    running: 2,
    ...over,
  };
}

// The bex-api the page's suspensions go to: the real useSuspendSandboxes runs
// against it, so a test reads the mutations that left the page.
let api = suspendApi();

function page(props: Partial<Parameters<typeof SandboxesPage>[0]> = {}) {
  return (
    <ApolloProvider client={api.client}>
      <SandboxGroupDetailProvider value={{ group: GROUP, refetch: vi.fn() }}>
        <SandboxesPage
          openSandboxId={undefined}
          openTab="events"
          onOpen={vi.fn()}
          onClose={vi.fn()}
          logs={{ search: {}, onChange: vi.fn(), onView: vi.fn() }}
          {...props}
        />
      </SandboxGroupDetailProvider>
    </ApolloProvider>
  );
}

function renderPage(props: Partial<Parameters<typeof SandboxesPage>[0]> = {}) {
  const onOpen = vi.fn();
  render(page({ onOpen, ...props }));
  return { onOpen };
}

const lastCall = () => state.calls.at(-1) ?? {};

describe("SandboxesPage (w1/m658)", () => {
  beforeEach(() => {
    state.calls = [];
    state.list = listState();
    state.terminate = vi.fn();
    api = suspendApi();
    vi.clearAllMocks();
  });

  it("shows Total, Errored and Running over the range, on the last 7 days", () => {
    renderPage();
    expect(lastCall()).toMatchObject({
      groupId: GROUP.id,
      ownerId: "tea-a",
      range: "7d",
      live: true,
      status: null,
    });
    expect(screen.getByText("25%")).toBeInTheDocument();
    expect(screen.getByText("4")).toBeInTheDocument();
    expect(screen.getByText("2")).toBeInTheDocument();
    expect(screen.getAllByText("alpha").length).toBeGreaterThan(0);
  });

  // w3-routine/227: KPI values in RunSummary are labels, not section headings,
  // matching SandboxesPageSkeleton's <CardTitle as="div">.
  it("renders zero heading roles for the Total, Errored, and Running KPI values", () => {
    renderPage();
    const summary = document.querySelector<HTMLElement>(
      '[data-skeleton-region="run-summary"]',
    )!;
    expect(within(summary).queryAllByRole("heading")).toEqual([]);
    expect(
      [...summary.querySelectorAll('[data-slot="card-title"]')].map(
        (el) => el.tagName,
      ),
    ).toEqual(["DIV", "DIV", "DIV"]);
  });

  it("searches by name or id, and turns a status word into a status filter", async () => {
    renderPage();
    const box = screen.getByRole("searchbox", {
      name: "Search by name, sandbox ID, or status",
    });
    await userEvent.type(box, "alp");
    // The search is debounced before it is asked.
    await waitFor(() =>
      expect(lastCall()).toMatchObject({ search: "alp", status: null }),
    );
    await userEvent.clear(box);
    await userEvent.type(box, "Running");
    await waitFor(() =>
      expect(lastCall()).toMatchObject({ status: "running" }),
    );
  });

  it("pages forward with the answer's cursor and back again", async () => {
    renderPage();
    await userEvent.click(screen.getByRole("button", { name: /Next/ }));
    expect(lastCall()).toMatchObject({ cursor: "sbx-0000000000000000000c" });
    await userEvent.click(screen.getByRole("button", { name: /Previous/ }));
    expect(lastCall()).toMatchObject({ cursor: undefined });
  });

  it("holds the list still while live updates are paused", async () => {
    renderPage();
    await userEvent.click(
      screen.getByRole("button", { name: /Pause live updates/ }),
    );
    expect(lastCall()).toMatchObject({ live: false });
    await userEvent.click(
      screen.getByRole("button", { name: /Resume live updates/ }),
    );
    expect(lastCall()).toMatchObject({ live: true });
  });

  // t009's second production check: Russian's "Pause live updates" is 383
  // px wide and pushed the columns button 49 px past 390 px's column, so the
  // page scrolled sideways. The button now shrinks and its label truncates.
  it("lets the live-updates label shrink instead of overflowing the toolbar", () => {
    renderPage();
    const button = screen.getByRole("button", { name: /Pause live updates/ });
    expect(button).toHaveClass("min-w-0", "shrink");
    expect(button).not.toHaveClass("shrink-0");
    expect(button.parentElement).toHaveClass("min-w-0");
    expect(within(button).getByText("Pause live updates")).toHaveClass(
      "truncate",
    );
  });

  // w1/186: at 390 px Russian's "Выполняются" needs 102 px and its card gives
  // 88. The card's `truncate` cannot put an ellipsis on a button's text, so
  // the label was cut mid-letter. Each tooltip label now ends its own.
  it("ends a tooltip label in its own ellipsis, keeping its underline and tip", async () => {
    renderPage();
    for (const [label, tip] of [
      ["Errored", /Share of sandboxes in the time range/],
      ["Running", /These count against the concurrency limit/],
    ] as const) {
      const button = screen.getByRole("button", { name: label });
      expect(button).toHaveClass("block", "max-w-full", "truncate");
      expect(button).toHaveClass("underline", "decoration-dotted");
      await userEvent.hover(button);
      expect(await screen.findByRole("tooltip")).toHaveTextContent(tip);
      await userEvent.keyboard("{Escape}");
      await waitFor(() =>
        expect(screen.queryByRole("tooltip")).not.toBeInTheDocument(),
      );
    }
  });

  it("terminates the selected sandboxes and names the ones that failed", async () => {
    state.terminate.mockResolvedValue({ failed: 1, unknown: false });
    renderPage();
    const table = screen.getAllByRole("table")[0];
    await userEvent.click(
      within(table).getByRole("checkbox", { name: "Select alpha" }),
    );
    await userEvent.click(
      within(table).getByRole("checkbox", {
        name: "Select sbx-0000000000000000000b",
      }),
    );
    expect(
      within(table).getByRole("checkbox", {
        name: "Select sbx-0000000000000000000c",
      }),
    ).toBeDisabled();
    await userEvent.click(screen.getByRole("button", { name: "Terminate" }));
    const dialog = await screen.findByRole("alertdialog");
    await userEvent.click(
      within(dialog).getByRole("button", { name: "Terminate" }),
    );
    expect(state.terminate).toHaveBeenCalledWith([
      "sbx-0000000000000000000a",
      "sbx-0000000000000000000b",
    ]);
    expect(toasts.error).toHaveBeenCalledWith(
      "Failed to terminate 1 sandbox. Please try again.",
    );
  });

  it("opens a sandbox's drawer from its row", async () => {
    const { onOpen } = renderPage();
    await userEvent.click(screen.getAllByRole("button", { name: "alpha" })[0]);
    expect(onOpen).toHaveBeenCalledWith("sbx-0000000000000000000a");
  });

  it("starts an empty group with Render's CLI and SDK starter code", async () => {
    state.list = listState({ sandboxes: [], hasMore: false, cursor: null });
    renderPage();
    expect(screen.getByText("Create your first sandbox")).toBeInTheDocument();
    expect(
      screen.getByText(`bex sandboxes create --group ${GROUP.id} --wait`),
    ).toBeInTheDocument();
    await userEvent.click(screen.getByRole("tab", { name: "SDK" }));
    expect(
      screen.getByText(/SANDBOX_GROUP_ID = "sbg-dc44tha9086ovmjtv6c0"/),
    ).toBeInTheDocument();
  });

  it("says no sandbox matches a search, and clears it", async () => {
    state.list = listState({ sandboxes: [], hasMore: false, cursor: null });
    renderPage();
    await userEvent.type(screen.getByRole("searchbox"), "zzz");
    expect(screen.getByText("No matching sandboxes")).toBeInTheDocument();
    await press(
      userEvent.setup(),
      screen.getByRole("button", { name: "Clear filters" }),
    );
    expect(lastCall()).toMatchObject({ search: "", range: "7d" });
    expect(screen.getByRole("searchbox")).toHaveFocus();
  });

  it("offers Try again when the list cannot load", async () => {
    const refetch = vi.fn();
    state.list = listState({
      sandboxes: [],
      error: new Error("down"),
      refetch,
    });
    renderPage();
    expect(screen.getByText("Couldn't load sandboxes")).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: /Try again/ }));
    expect(refetch).toHaveBeenCalled();
  });

  it("renders the open sandbox's drawer from the URL", () => {
    renderPage({ openSandboxId: "sbx-0000000000000000000b" });
    expect(
      screen.getByText("drawer sbx-0000000000000000000b"),
    ).toBeInTheDocument();
  });
});

const ALPHA = "sbx-0000000000000000000a";
const BRAVO = "sbx-0000000000000000000b";
const ENDED = "sbx-0000000000000000000c";
const PAUSED = "sbx-0000000000000000000d";

const SUSPEND_BODY =
  "Running commands and shells will disconnect. Each sandbox's files are kept and its running commands end; its next connection resumes it.";

const table = () => screen.getAllByRole("table")[0];
const tableRow = (name: string) =>
  within(table()).getByRole("button", { name }).closest("tr")!;
const selectionBar = () => screen.getByText(/ selected$/).parentElement!;
const barButtons = () =>
  within(selectionBar())
    .getAllByRole("button")
    .map((button) => button.textContent);

async function select(name: string) {
  await userEvent.click(
    within(table()).getByRole("checkbox", { name: `Select ${name}` }),
  );
}

/** Opens the menu of a sandbox's table row and reads its items, in order. */
async function openRowMenu(name: string) {
  await userEvent.click(
    within(tableRow(name)).getByRole("button", { name: "Sandbox actions" }),
  );
  return (await screen.findAllByRole("menuitem")).map(
    (item) => item.textContent,
  );
}

// Render's dashboard bundle (index-cUtRrPdm.js, read 2026-12-02): Suspend
// beside Terminate on the selection bar and above it in a row's menu, only
// the running sandboxes of a selection, one suspendSandbox each, and the
// ones that failed kept in the dialog under the first error.
describe("Suspend on the Sandboxes page (w3/m749)", () => {
  beforeEach(() => {
    state.calls = [];
    state.list = listState({
      sandboxes: [
        row(ALPHA, "running", "alpha"),
        row(BRAVO, "running"),
        row(PAUSED, "suspended", "beta"),
        row(ENDED, "terminated"),
      ],
    });
    state.terminate = vi.fn().mockResolvedValue({ failed: 0, unknown: false });
    api = suspendApi();
    vi.clearAllMocks();
  });

  it("offers Suspend beside Terminate on the selection bar and above it in a running row's menu", async () => {
    const { onOpen } = renderPage();
    await select("alpha");
    expect(barButtons()).toEqual(["Suspend", "Terminate"]);

    expect(await openRowMenu("alpha")).toEqual([
      "Suspend sandbox",
      "Terminate sandbox",
    ]);
    await userEvent.keyboard("{Escape}");
    // A suspended sandbox resumes on its next connection and can still be
    // terminated; one that has ended has no menu.
    expect(await openRowMenu("beta")).toEqual(["Terminate sandbox"]);
    await userEvent.keyboard("{Escape}");
    expect(
      within(tableRow(ENDED)).queryByRole("button", {
        name: "Sandbox actions",
      }),
    ).toBeNull();
    // The table's three menus and the stacked rows' three.
    expect(
      screen.getAllByRole("button", { name: "Sandbox actions" }),
    ).toHaveLength(6);
    // A menu's clicks are not its row's: the drawer stayed shut.
    expect(onOpen).not.toHaveBeenCalled();
  });

  it("offers no Suspend to a caller bex-api would not let suspend", async () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "VIEWER", canOperate: false }),
    );
    renderPage();
    await select("alpha");
    expect(barButtons()).toEqual(["Terminate"]);
    expect(await openRowMenu("alpha")).toEqual(["Terminate sandbox"]);
  });

  it("suspends only the running sandboxes of a selection, one suspendSandbox each", async () => {
    renderPage();
    await select("alpha");
    await select("beta");
    expect(screen.getByText("2 sandboxes selected")).toBeInTheDocument();
    await userEvent.click(
      within(selectionBar()).getByRole("button", { name: "Suspend" }),
    );
    const dialog = await screen.findByRole("alertdialog", {
      name: "Suspend 1 sandbox",
    });
    expect(dialog).toHaveTextContent(`Suspend alpha? ${SUSPEND_BODY}`);
    expect(dialog).not.toHaveTextContent("beta");
    expect(dialog).not.toHaveTextContent(PAUSED);

    await userEvent.click(
      within(dialog).getByRole("button", { name: "Suspend 1 sandbox" }),
    );
    await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull());
    expect(api.sent).toEqual([
      {
        name: "SuspendGroupSandbox",
        variables: { id: ALPHA, ownerId: "tea-a" },
      },
    ]);
    expect(toasts.success).toHaveBeenCalledWith(
      "Suspension requested for 1 sandbox.",
    );
    // The list re-reads, and the selection the request came from is cleared.
    expect(state.list.refetch).toHaveBeenCalled();
    expect(screen.queryByText(/ selected$/)).toBeNull();
  });

  it("has nothing to suspend in a selection that holds no running sandbox", async () => {
    renderPage();
    await select("beta");
    expect(
      within(selectionBar()).getByRole("button", { name: "Suspend" }),
    ).toBeDisabled();
    expect(
      within(selectionBar()).getByRole("button", { name: "Terminate" }),
    ).toBeEnabled();
  });

  it("keeps a failed suspension in the dialog under bex-api's reason, and counts only the accepted ones", async () => {
    api.refusals.set(BRAVO, {
      message: "conflict: sandbox is still starting",
      code: "CONFLICT",
    });
    renderPage();
    await select("alpha");
    await select(BRAVO);
    await userEvent.click(
      within(selectionBar()).getByRole("button", { name: "Suspend" }),
    );
    const dialog = await screen.findByRole("alertdialog", {
      name: "Suspend 2 sandboxes",
    });
    expect(dialog).toHaveTextContent(`Suspend 2 sandboxes? ${SUSPEND_BODY}`);
    expect(
      within(dialog)
        .getAllByRole("listitem")
        .map((item) => item.textContent),
    ).toEqual([`alpha (${ALPHA})`, BRAVO]);

    await userEvent.click(
      within(dialog).getByRole("button", { name: "Suspend 2 sandboxes" }),
    );
    expect(await within(dialog).findByRole("alert")).toHaveTextContent(
      "1 sandbox couldn't be suspended. Sandbox is still starting",
    );
    // The accepted one left the dialog; the refused one is what it names now.
    expect(dialog).toHaveAccessibleName("Suspend 1 sandbox");
    expect(dialog).toHaveTextContent(`Suspend ${BRAVO}?`);
    expect(dialog).not.toHaveTextContent("alpha");
    expect(toasts.success).toHaveBeenCalledTimes(1);
    expect(toasts.success).toHaveBeenCalledWith(
      "Suspension requested for 1 sandbox.",
    );
    expect(toasts.error).not.toHaveBeenCalled();

    // Trying again sends the one that is left, and closes once it is accepted.
    api.refusals.clear();
    await userEvent.click(
      within(dialog).getByRole("button", { name: "Suspend 1 sandbox" }),
    );
    await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull());
    expect(api.sent.map((sent) => sent.variables["id"])).toEqual([
      ALPHA,
      BRAVO,
      BRAVO,
    ]);
    expect(toasts.success).toHaveBeenCalledTimes(2);
  });

  // bex keeps a suspended sandbox's files, not its memory or its processes
  // (ADR018, w2/m322), so Render's "Each sandbox's state is saved" is not
  // said here, for one sandbox or for several.
  it("says a suspended sandbox keeps its files, and promises nothing else", async () => {
    renderPage();
    const promisesMore = /state is saved|memory|process/i;

    expect(await openRowMenu("alpha")).toContain("Suspend sandbox");
    await userEvent.click(
      screen.getByRole("menuitem", { name: "Suspend sandbox" }),
    );
    const one = await screen.findByRole("alertdialog");
    expect(one).toHaveTextContent("Each sandbox's files are kept");
    expect(one.textContent).not.toMatch(promisesMore);
    // Its confirm button is the primary one, not the destructive one.
    expect(
      within(one).getByRole("button", { name: "Suspend 1 sandbox" }),
    ).not.toHaveClass("bg-destructive");
    await userEvent.click(within(one).getByRole("button", { name: "Cancel" }));
    expect(api.sent).toEqual([]);

    await select("alpha");
    await select(BRAVO);
    await userEvent.click(
      within(selectionBar()).getByRole("button", { name: "Suspend" }),
    );
    const several = await screen.findByRole("alertdialog");
    expect(several).toHaveTextContent("Each sandbox's files are kept");
    expect(several.textContent).not.toMatch(promisesMore);
  });

  it("suspends one sandbox from its row's menu and leaves the selection alone", async () => {
    const { onOpen } = renderPage();
    await select(BRAVO);
    await openRowMenu("alpha");
    await userEvent.click(
      screen.getByRole("menuitem", { name: "Suspend sandbox" }),
    );
    const dialog = await screen.findByRole("alertdialog", {
      name: "Suspend 1 sandbox",
    });
    await userEvent.click(
      within(dialog).getByRole("button", { name: "Suspend 1 sandbox" }),
    );
    await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull());
    expect(api.sent.map((sent) => sent.variables["id"])).toEqual([ALPHA]);
    expect(state.list.refetch).toHaveBeenCalled();
    expect(screen.getByText("1 sandbox selected")).toBeInTheDocument();
    expect(onOpen).not.toHaveBeenCalled();
  });

  it("terminates one sandbox from its row's menu, through the same confirmation", async () => {
    renderPage();
    await select(BRAVO);
    await openRowMenu("alpha");
    await userEvent.click(
      screen.getByRole("menuitem", { name: "Terminate sandbox" }),
    );
    const dialog = await screen.findByRole("alertdialog", {
      name: "Terminate 1 sandbox?",
    });
    await userEvent.click(
      within(dialog).getByRole("button", { name: "Terminate" }),
    );
    expect(state.terminate).toHaveBeenCalledWith([ALPHA]);
    await waitFor(() =>
      expect(toasts.success).toHaveBeenCalledWith("Terminating 1 sandbox"),
    );
    // The row that was selected stays selected.
    expect(screen.getByText("1 sandbox selected")).toBeInTheDocument();
  });
});

/** The summary's boxes as their classes size them: each card's header, label
 *  and value, and the chart's legend line. */
function summaryShape(root: Element) {
  const summary = root.querySelector("[data-skeleton-region=run-summary]")!;
  return {
    cards: [...summary.querySelectorAll("[data-slot=card]")].map((card) =>
      [
        card,
        card.querySelector("[data-slot=card-header]"),
        card.querySelector("[data-slot=card-description]"),
        card.querySelector("[data-slot=card-title]"),
      ].map((el) => el?.className),
    ),
    chart: summary.querySelector(".h-\\[72px\\]") !== null,
    legend: summary.querySelector(".mt-2")?.className,
  };
}

/** The first table row and the first stacked row, as their lines size them,
 *  and the row menu's column: its head's width and its 32 px box in the table
 *  row and at the stacked row's end (w3/m749). */
function rowShape(root: Element) {
  const cells = [...root.querySelector("tbody tr")!.children];
  const stacked = root.querySelector(".md\\:hidden > *")!;
  return {
    cells: cells.length,
    nameLines: cells[1].children.length,
    stackedLines: stacked.querySelector(".space-y-1")!.children.length,
    menuHead: root.querySelector("thead tr")!.lastElementChild!.className,
    menuBoxes: [cells.at(-1)!.firstElementChild, stacked.lastElementChild].map(
      (box) =>
        ["size-8", "-mt-1", "-mr-1"].filter((c) => box?.classList.contains(c)),
    ),
  };
}

// t009 measured the first frame 14 px short in the summary on production (a
// 14 px label bar and a 20 px value bar under 20 and 24 px lines) and each
// table row 12 px short (one bar where the row shows a name over its id).
describe("SandboxesPageSkeleton matches the ready page (w1/m658 t009)", () => {
  beforeEach(() => {
    state.calls = [];
    state.list = listState();
    api = suspendApi();
  });

  it("draws the summary's cards and legend and the rows' lines as the page does", () => {
    const pending = render(<SandboxesPageSkeleton />);
    const frame = {
      summary: summaryShape(pending.container),
      rows: rowShape(pending.container),
    };
    pending.unmount();

    const ready = render(page());
    expect(summaryShape(ready.container)).toEqual(frame.summary);
    expect(rowShape(ready.container)).toEqual(frame.rows);
    // The select column, Sandbox, Status, the four optional columns and the
    // row menu's column.
    expect(frame.rows).toEqual({
      cells: 8,
      nameLines: 2,
      stackedLines: 3,
      menuHead: expect.stringContaining("w-12"),
      menuBoxes: [["size-8"], ["size-8", "-mt-1", "-mr-1"]],
    });
  });
});

// w8-routine/m992: Render's list opens a tooltip on a suspended row's status
// that says why it is suspended, reading the row's events only then.
describe("SandboxesPage's suspend line (w8-routine/m992)", () => {
  beforeEach(() => {
    state.calls = [];
    state.suspendCauseReads = [];
    state.list = listState({
      sandboxes: [
        row("sbx-0000000000000000000a", "running", "alpha"),
        row("sbx-0000000000000000000d", "suspended", "delta"),
      ],
    });
    api = suspendApi();
    vi.clearAllMocks();
  });

  it("says a suspended row reached its idle timeout, reading its events when the tooltip opens", async () => {
    state.suspendCause = {
      events: [
        {
          __typename: "SandboxLifecycleEvent",
          id: "evt-s",
          lifecycleType: "SUSPENDED",
          trigger: "IDLE_TIMEOUT",
          source: null,
          user: null,
        },
      ],
      loading: false,
      error: undefined,
    };
    const user = userEvent.setup();
    renderPage();
    const table = screen.getByRole("table");
    expect(state.suspendCauseReads).toEqual([]);
    // A running row's status has no tooltip.
    await user.hover(
      within(table).getByText("Running", { selector: "[data-slot=badge]" }),
    );
    expect(screen.queryByRole("tooltip")).toBeNull();
    await user.hover(
      within(table).getByText("Suspended", { selector: "[data-slot=badge]" }),
    );
    expect((await screen.findByRole("tooltip")).textContent).toBe(
      "Reached configured idle timeout (15m)",
    );
    expect(new Set(state.suspendCauseReads)).toEqual(
      new Set(["sbx-0000000000000000000d"]),
    );
  });
});
