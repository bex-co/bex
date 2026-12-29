import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import { serverRendered } from "@/test/hydration";
import userEvent from "@testing-library/user-event";
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { WebhooksPageHeader } from "@/features/webhooks/components/webhooks-page-header";
import { WebhooksPanel } from "@/features/webhooks/components/webhooks-panel";
import type { WebhookEndpointView } from "@/features/webhooks/types";

const setEnabled = vi.fn();
let canManage = true;
let endpoints: WebhookEndpointView[] = [];
let loading = false;

vi.mock("@/features/webhooks/hooks/use-webhooks", () => ({
  useWebhooks: () => ({
    endpoints,
    loading,
    error: undefined,
    refetch: vi.fn(),
  }),
}));
vi.mock("@/features/webhooks/hooks/use-set-webhook-enabled", () => ({
  useSetWebhookEnabled: () => ({ setEnabled, toggling: null }),
}));
vi.mock("@/features/capabilities/hooks/use-capabilities", () => ({
  useCapabilities: () => ({ canManage, loaded: true }),
}));

let workspacePlan = "pro";
vi.mock("@/features/workspaces/context", () => ({
  useWorkspace: () => ({
    currentWorkspace: { id: "tea-1", plan: workspacePlan },
  }),
}));

function endpoint(
  id: string,
  name: string,
  overrides: Partial<WebhookEndpointView> = {},
): WebhookEndpointView {
  return {
    id,
    name,
    url: `https://${name}.example.test/hook`,
    eventTypes: [
      "deploy_started",
      "deploy_ended",
      "build_started",
      "maintenance_mode_enabled",
    ],
    enabled: true,
    disabledReason: "",
    createdAt: "2026-08-17T00:00:00Z",
    createdBy: "",
    latestStatus: "",
    latestSentAt: null,
    latestParentStatus: "",
    ...overrides,
  };
}

function panelRouter() {
  const root = createRootRoute();
  const index = createRoute({
    getParentRoute: () => root,
    path: "/",
    // The /webhooks page: the shared page header over the panel.
    component: () => (
      <>
        <WebhooksPageHeader />
        <WebhooksPanel />
      </>
    ),
  });
  const detail = createRoute({
    getParentRoute: () => root,
    path: "/webhook/$webhookId",
    component: () => <div />,
  });
  const create = createRoute({
    getParentRoute: () => root,
    path: "/webhooks/new",
    component: () => <div />,
  });
  const router = createRouter({
    routeTree: root.addChildren([index, detail, create]),
    history: createMemoryHistory({ initialEntries: ["/"] }),
    context: { client: {} as never, session: null },
  });
  return router;
}

function renderPanel() {
  return render(<RouterProvider router={panelRouter()} />);
}

beforeEach(() => {
  canManage = true;
  loading = false;
  workspacePlan = "pro";
  endpoints = [
    endpoint("whk-success", "payments", {
      latestStatus: "delivered",
      latestParentStatus: "delivered",
      latestSentAt: "2026-08-17T12:00:00Z",
    }),
    endpoint("whk-retry", "deploy-alerts", {
      eventTypes: ["service_suspended"],
      latestStatus: "failed",
      latestParentStatus: "pending",
      latestSentAt: "2026-08-17T11:00:00Z",
    }),
    endpoint("whk-failed", "pager", {
      eventTypes: ["build_ended"],
      latestStatus: "failed",
      latestParentStatus: "failed",
      latestSentAt: "2026-08-17T10:00:00Z",
    }),
    endpoint("whk-never", "unused", { eventTypes: [] }),
  ];
  setEnabled.mockReset();
});

describe("WebhooksPanel", () => {
  // w4/425: a Hobby workspace's empty list says webhooks start at Pro, and
  // offers no Create.
  it("shows a Hobby workspace the plan notice and no Create", async () => {
    workspacePlan = "hobby";
    endpoints = [];
    renderPanel();
    expect(
      await screen.findByText(/Upgrade this workspace to add an endpoint/),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("link", { name: /Create webhook|New webhook|Add/ }),
    ).not.toBeInTheDocument();
  });

  it("renders latest immutable outcomes and bounds event chips", async () => {
    const user = userEvent.setup();
    renderPanel();

    expect(await screen.findByText("Successful")).toBeInTheDocument();
    expect(screen.getByText("Retrying")).toBeInTheDocument();
    expect(screen.getByText("Failed")).toBeInTheDocument();
    expect(screen.getByText("Never sent")).toBeInTheDocument();
    expect(
      screen.getAllByRole("button", { name: "Show 1 more" }).length,
    ).toBeGreaterThan(0);

    const payments = screen.getByText("payments").closest("tr")!;
    expect(payments).not.toHaveTextContent("Maintenance Mode Enabled");
    await user.click(screen.getAllByRole("button", { name: "Show 1 more" })[0]);
    expect(payments).toHaveTextContent("Maintenance Mode Enabled");
  });

  // w3-routine/301: the sender skips a disabled endpoint, so its pending retry
  // is not being tried.
  it("says Retrying for a pending retry only while the webhook is enabled", async () => {
    const pendingRetry = {
      latestStatus: "failed",
      latestParentStatus: "pending",
      latestSentAt: "2026-08-17T11:00:00Z",
    } as const;
    endpoints = [
      endpoint("whk-on", "switched-on", pendingRetry),
      endpoint("whk-off", "switched-off", { ...pendingRetry, enabled: false }),
    ];
    renderPanel();

    const on = (await screen.findByText("switched-on")).closest("tr")!;
    expect(on).toHaveTextContent("Retrying");
    expect(on).not.toHaveTextContent("Failed");
    const off = screen.getByText("switched-off").closest("tr")!;
    expect(off).toHaveTextContent("Failed");
    expect(off).not.toHaveTextContent("Retrying");
  });

  it("searches names, destinations, and translated event labels", async () => {
    const user = userEvent.setup();
    renderPanel();
    const search = await screen.findByRole("searchbox", {
      name: "Search webhooks",
    });

    await user.type(search, "Suspended");
    expect(screen.getByText("deploy-alerts")).toBeInTheDocument();
    expect(screen.queryByText("payments")).not.toBeInTheDocument();

    await user.clear(search);
    await user.type(search, "pager.example.test");
    expect(screen.getByText("pager")).toBeInTheDocument();
    expect(screen.queryByText("unused")).not.toBeInTheDocument();

    await user.clear(search);
    await user.type(search, "no-such-hook");
    expect(
      screen.getByText("No webhooks match your search."),
    ).toBeInTheDocument();
  });

  it("keeps member reads but removes every active management affordance", async () => {
    canManage = false;
    renderPanel();
    expect(await screen.findByText("payments")).toBeInTheDocument();
    expect(
      screen.queryByRole("link", { name: "Add webhook" }),
    ).not.toBeInTheDocument();
    expect(screen.queryAllByRole("switch")).toHaveLength(0);
    expect(screen.getAllByText("Enabled").length).toBeGreaterThan(0);
  });
});

// w3-routine/318: at a phone's width the five columns ran off the screen, so
// the last delivery and the Enabled switch were out of sight. The fit itself
// is a browser measurement; this pins what stacks, and that nothing is cut.
describe("WebhooksPanel in a card too narrow for its table", () => {
  it("reads each webhook as a block, with its latest delivery and switch named", async () => {
    renderPanel();
    const row = (await screen.findByText("payments")).closest("tr")!;
    const table = row.closest("table")!;
    expect(table).toHaveClass("@max-2xl:block", "@max-2xl:[&_tr]:flex");
    expect(table.closest(".\\@container")).not.toBeNull();

    const [endpointCell, , latest, enabled] = within(row).getAllByRole("cell");
    expect(endpointCell).toHaveClass("@max-2xl:max-w-none");
    expect(
      within(row).getByText("https://payments.example.test/hook"),
    ).toHaveClass("@max-2xl:break-all", "@max-2xl:whitespace-normal");
    for (const [cell, label] of [
      [latest, "Latest delivery"],
      [enabled, "Enabled"],
    ] as const) {
      expect(cell).toHaveClass("@max-2xl:basis-full");
      expect(within(cell).getByText(label)).toHaveClass("@2xl:hidden");
    }
    expect(within(enabled).getByRole("switch")).toBeInTheDocument();
    // The longest event labels are wider than a phone's card.
    expect(within(row).getByText("Deploy Started")).toHaveClass(
      "max-sm:max-w-full",
      "max-sm:whitespace-normal",
    );
  });

  it("loads in the ready list's own table", async () => {
    const ready = renderPanel();
    const table = (await screen.findByText("payments")).closest("table")!;
    const cells = (root: ParentNode) =>
      [...root.querySelector("tbody tr")!.children].map((td) => td.className);
    const [readyTable, readyCells] = [table.className, cells(table)];
    ready.unmount();

    endpoints = [];
    loading = true;
    const { container } = renderPanel();
    await waitFor(() =>
      expect(container.querySelector("table")).not.toBeNull(),
    );
    expect(container.querySelector("table")!.className).toBe(readyTable);
    expect(cells(container)).toEqual(readyCells);
  });
});

// w4/m220 (a832): the list's loading preview must be the ready card itself,
// or the header and table jump on load. Pixel parity is a browser measurement;
// this pins the shared copy, action and columns.
it("previews the ready header, search help and columns (w4/m220)", async () => {
  const ready = renderPanel();
  await screen.findByText("payments");
  const text = (el: Element | null) => el?.textContent?.trim();
  const readyHeader = text(ready.container.querySelector("[data-page-header]"));
  const readyLabels = [...ready.container.querySelectorAll("th")].map(text);
  ready.unmount();

  const { WebhooksListPageSkeleton } =
    await import("@/common/components/route-skeletons");
  const { container } = render(<WebhooksListPageSkeleton />);
  // The pending frame renders the ready page's own header: title,
  // plan-aware description and Create action.
  expect(readyHeader).toContain("Webhooks");
  expect(text(container.querySelector("[data-page-header]"))).toBe(readyHeader);
  expect([...container.querySelectorAll("th")].map(text)).toEqual(readyLabels);
  // Every reserved bar sits in a positioned box, never a <p> it would escape.
  expect(container.querySelector("p [data-slot='skeleton']")).toBeNull();
});

// w4/432: a Hobby workspace always settles to the plan-gate card, so its
// loading preview is that card — no Create action, search or table to drop.
it("previews a Hobby workspace's plan-gate card, not the Pro list (w4/432)", async () => {
  workspacePlan = "hobby";
  endpoints = [];
  const ready = renderPanel();
  await screen.findByText(/Upgrade this workspace to add an endpoint/);
  const text = (el: Element | null) => el?.textContent?.trim();
  const readyHeader = text(ready.container.querySelector("[data-page-header]"));
  // The gate offers the way out: Render's plan page on Pro (w3/m708).
  expect(screen.getByRole("link", { name: "Change plan" })).toHaveAttribute(
    "href",
    "/billing/update-plan?plan=professional",
  );
  ready.unmount();

  const { WebhooksListPageSkeleton } =
    await import("@/common/components/route-skeletons");
  const { container } = render(<WebhooksListPageSkeleton />);
  expect(container.querySelector("th")).toBeNull();
  expect(container.querySelector("input, [type=search]")).toBeNull();
  expect(text(container.querySelector("[data-page-header]"))).toBe(readyHeader);
  expect(container).toHaveTextContent(
    /Upgrade this workspace to add an endpoint/,
  );
});

// w4/m219 (a837): a query typed into the server HTML before handlers attach
// is wiped by hydration.
it("keeps the search uneditable until hydration, then filters (w4/m219)", async () => {
  const router = panelRouter();
  await router.load();
  const { container, hydrate, getByRole } = serverRendered(
    <RouterProvider router={router} />,
  );
  const search = () =>
    getByRole<HTMLInputElement>("searchbox", { name: "Search webhooks" });
  expect(search().disabled).toBe(true);
  await hydrate();
  expect(search().disabled).toBe(false);
  await userEvent.type(search(), "pager");
  expect(search().value).toBe("pager");
  expect(container).toHaveTextContent("pager");
  expect(container).not.toHaveTextContent("payments");
});

// w4/410: the page's visible title is its one h1.
describe("WebhooksPanel heading", () => {
  it("renders the title as the page's h1", async () => {
    renderPanel();
    expect(
      await screen.findByRole("heading", { level: 1, name: "Webhooks" }),
    ).toBeInTheDocument();
  });
});
