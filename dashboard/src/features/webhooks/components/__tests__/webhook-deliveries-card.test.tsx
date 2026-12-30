import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { press, pressLoadMore } from "@/test/press";
import { config } from "@/config/config";
import { formatDateTime } from "@/common/lib/format";
import { WebhookDeliveriesCard } from "@/features/webhooks/components/webhook-deliveries-card";
import type { WebhookDeliveryView } from "@/features/webhooks/types";
import type { ServiceView } from "@/features/services/types";
import { hydrateAcrossBoundary } from "@/test/hydration";
import { tableHeaders } from "@/test/table";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import {
  billingCapabilities,
  mockCapabilities,
  viewerCapabilities,
} from "@/test/mocks/capabilities";

const deliveries: WebhookDeliveryView[] = [
  {
    id: "whd-success",
    eventId: "evt-success",
    eventType: "deploy_started",
    serviceId: "srv-api",
    serviceName: "api",
    status: "delivered",
    attemptNumber: 1,
    statusCode: 204,
    transportError: "",
    responseBody: "accepted",
    requestBody: '{"type":"deploy_started"}',
    sentAt: "2026-08-16T12:00:00Z",
    nextAttemptAt: null,
    parentStatus: "delivered",
    cursor: "one",
  },
  {
    id: "whd-failed",
    eventId: "evt-failed",
    eventType: "build_ended",
    serviceId: "srv-worker",
    // Recorded at send time; this service has since been deleted, so it is
    // absent from the live service list below.
    serviceName: "worker",
    status: "failed",
    attemptNumber: 2,
    statusCode: 502,
    transportError: "endpoint answered 502",
    responseBody: "upstream unavailable",
    requestBody: '{"type":"build_ended"}',
    sentAt: "2026-08-15T12:00:00Z",
    nextAttemptAt: "2026-08-15T12:01:00Z",
    parentStatus: "pending",
    cursor: "two",
  },
];

// The workspace's live services: srv-api still exists, srv-worker was deleted
// after its delivery was sent.
const liveService = {
  id: "srv-api",
  name: "api",
  type: "web_service",
} as unknown as ServiceView;
let liveServices: ServiceView[] = [liveService];
let servicesLoading = false;

const loadMore = vi.fn();
const refresh = vi.fn();
const resend = vi.fn();
let hasMore = false;
let deliveriesLoading = false;
// The member's role, and the capabilities the read confirms for it.
const ROLE_CAPABILITIES = {
  admin: mockCapabilities,
  viewer: viewerCapabilities,
  // w9/m621: a Billing member's role may not view service activity.
  billing: billingCapabilities,
};
let currentRole: keyof typeof ROLE_CAPABILITIES = "admin";
let currentWorkspaceId = "tea-1";
const { useWebhookDeliveries } = vi.hoisted(() => ({
  useWebhookDeliveries: vi.fn(),
}));

vi.mock("@/features/webhooks/hooks/use-webhook-deliveries", () => ({
  useWebhookDeliveries,
}));
// Keeps the rendered href assertable — the shared Link stub in other suites
// drops `to`/`params`, which is exactly what this suite needs to check.
vi.mock("@tanstack/react-router", () => ({
  Link: ({
    to,
    params,
    children,
    ...rest
  }: {
    to: string;
    params: Record<string, string>;
    children: React.ReactNode;
  }) => (
    <a
      href={Object.entries(params).reduce(
        (path, [key, value]) => path.replace(`$${key}`, value),
        to,
      )}
      {...rest}
    >
      {children}
    </a>
  ),
}));
vi.mock("@/features/services/hooks/use-services", () => ({
  useServices: () => ({
    services: liveServices,
    loading: servicesLoading,
    error: undefined,
    refetch: vi.fn(),
  }),
}));
vi.mock("@/features/webhooks/hooks/use-resend-webhook-delivery", () => ({
  useResendWebhookDelivery: () => ({
    resend,
    resendingAttemptId: null,
  }),
}));
vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => ({
    currentWorkspace: { id: currentWorkspaceId, role: currentRole },
    currentWorkspaceId,
  }),
}));
beforeEach(() => {
  vi.mocked(useCapabilities).mockImplementation(() =>
    ROLE_CAPABILITIES[currentRole](),
  );
});

describe("WebhookDeliveriesCard", () => {
  beforeEach(() => {
    currentRole = "admin";
    currentWorkspaceId = "tea-1";
    liveServices = [liveService];
    servicesLoading = false;
    hasMore = false;
    deliveriesLoading = false;
    loadMore.mockReset();
    refresh.mockReset();
    refresh.mockResolvedValue(undefined);
    resend.mockReset();
    resend.mockResolvedValue(true);
    useWebhookDeliveries.mockImplementation(
      (_endpointId: string, filter: { status?: string } = {}) => ({
        deliveries: filter.status
          ? deliveries.filter((delivery) => delivery.status === filter.status)
          : deliveries,
        loading: deliveriesLoading,
        loadingMore: false,
        error: undefined,
        hasMore,
        loadMore,
        refresh,
      }),
    );
  });

  it("renders immutable attempts with source links, exact time, and request/response evidence", async () => {
    const user = userEvent.setup();
    render(<WebhookDeliveriesCard endpointId="whk-1" endpointEnabled={true} />);

    expect(screen.getByText("Deploy Started")).toBeInTheDocument();
    expect(screen.getByText("Build Ended")).toBeInTheDocument();
    expect(
      screen.getByRole("link", { name: /open source event evt-failed$/ }),
    ).toHaveAttribute(
      "href",
      `${config.apiBaseUrl}/v1/events/evt-failed?ownerId=tea-1`,
    );
    expect(
      screen.getByText(formatDateTime("2026-08-15T12:00:00Z")!),
    ).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: /HTTP 502/ }));
    expect(screen.getByText("Request payload")).toBeInTheDocument();
    expect(screen.getByText('{"type":"build_ended"}')).toBeInTheDocument();
    expect(screen.getByText("upstream unavailable")).toBeInTheDocument();
    expect(screen.getByText(/Next automatic attempt:/)).toBeInTheDocument();
  });

  // w3-routine/319: a refusal repeated its status as a red English line, and
  // an answer without a body read as no response at all.
  it.each<{
    name: string;
    attempt: Partial<WebhookDeliveryView>;
    /** What the response section says; null for no section. */
    response: string | null;
    error?: string;
  }>([
    {
      name: "a refusal shows its body and no error",
      attempt: {},
      response: "upstream unavailable",
    },
    {
      name: "a refusal without a body has no response section",
      attempt: { responseBody: "" },
      response: null,
    },
    {
      name: "a delivered attempt without a body has no response section",
      attempt: {
        status: "delivered",
        statusCode: 204,
        transportError: "",
        responseBody: "",
      },
      response: null,
    },
    {
      name: "a 2xx whose body broke off says why it failed",
      attempt: {
        statusCode: 200,
        transportError: "read endpoint response: unexpected EOF",
        responseBody: "par",
      },
      response: "par",
      error: "read endpoint response: unexpected EOF",
    },
    {
      name: "an attempt that got no response says why",
      attempt: {
        statusCode: 0,
        transportError: "dial tcp 203.0.113.9:443: connection refused",
        responseBody: "",
      },
      response: "",
      error: "dial tcp 203.0.113.9:443: connection refused",
    },
    {
      name: "an attempt not sent yet has no response",
      attempt: {
        status: "pending",
        statusCode: 0,
        transportError: "",
        responseBody: "",
      },
      response: "No response was recorded.",
    },
  ])("opened, $name", async ({ attempt, response, error }) => {
    useWebhookDeliveries.mockReturnValue({
      deliveries: [{ ...deliveries[1], ...attempt }],
      loading: false,
      loadingMore: false,
      error: undefined,
      hasMore: false,
      loadMore,
      refresh,
    });
    const user = userEvent.setup();
    render(<WebhookDeliveriesCard endpointId="whk-1" endpointEnabled={true} />);
    await user.click(
      screen.getByRole("button", { name: /HTTP|Transport error|Pending/ }),
    );

    expect(
      screen.getByRole("region", { name: "Request payload" }),
    ).toBeInTheDocument();
    const section = screen.queryByRole("region", { name: "Endpoint response" });
    expect(section?.textContent ?? null).toBe(
      response === null ? null : `Endpoint response${response}${error ?? ""}`,
    );
    expect(screen.queryByRole("alert")?.textContent).toBe(error);
  });

  // w3-routine/318: the evidence was as wide as the table, so a phone cut its
  // lines at the screen's edge until the table was scrolled.
  it("holds an opened attempt's evidence to the card's width, not the table's", async () => {
    const user = userEvent.setup();
    render(<WebhookDeliveriesCard endpointId="whk-1" endpointEnabled={true} />);
    const toggle = screen.getByRole("button", { name: /HTTP 502/ });
    await user.click(toggle);

    const evidence = document.getElementById(
      toggle.getAttribute("aria-controls")!,
    )!;
    expect(within(evidence).getByText("Request payload")).toBeInTheDocument();
    // As wide as the container around the table, and held there on a scroll.
    expect(evidence).toHaveClass("sticky", "w-[calc(100cqi-1rem)]");
    expect(evidence.closest("table")!.closest(".\\@container")).not.toBeNull();
    // It adds nothing to the columns' widths.
    expect(evidence.parentElement).toHaveClass("contain-inline-size");
  });

  it("reads each attempt as a block in a card too narrow for the table", () => {
    render(<WebhookDeliveriesCard endpointId="whk-1" endpointEnabled={true} />);
    const row = screen.getByText("Build Ended").closest("tr")!;
    expect(row.closest("table")).toHaveClass(
      "@max-3xl:block",
      "@max-3xl:[&_tr]:flex",
    );
    const [, service, , attempt, response, when] =
      within(row).getAllByRole("cell");
    for (const [cell, label] of [
      [service, "Service"],
      [attempt, "Attempt"],
      [response, "Response"],
      [when, "When"],
    ] as const) {
      expect(cell).toHaveClass("@max-3xl:basis-full");
      expect(within(cell).getByText(label)).toHaveClass("@3xl:hidden");
    }
  });

  it("loads in the ready card's own table", () => {
    const cells = (root: ParentNode) =>
      [...root.querySelector("tbody tr")!.children].map((td) => td.className);
    const ready = render(
      <WebhookDeliveriesCard endpointId="whk-1" endpointEnabled={true} />,
    );
    const heads = tableHeaders(ready.container);
    const readyCells = cells(ready.container);
    ready.unmount();

    deliveriesLoading = true;
    const { container } = render(
      <WebhookDeliveriesCard endpointId="whk-1" endpointEnabled={true} />,
    );
    expect(tableHeaders(container)).toEqual(heads);
    expect(cells(container)).toEqual(readyCells);
  });

  // w3-routine/308: the sender skips a disabled endpoint, so its pending retry
  // keeps a time that passes without an attempt.
  it("gives the next automatic attempt's time only while the endpoint is enabled", async () => {
    const user = userEvent.setup();
    const nextAttempt = `Next automatic attempt: ${formatDateTime("2026-08-15T12:01:00Z")}`;
    const paused =
      "Automatic attempts are paused until the webhook is enabled again.";
    const { rerender } = render(
      <WebhookDeliveriesCard endpointId="whk-1" endpointEnabled={false} />,
    );
    await user.click(screen.getByRole("button", { name: /HTTP 502/ }));

    expect(screen.getByText("Notification state: Pending")).toBeInTheDocument();
    expect(screen.getByText(paused)).toBeInTheDocument();
    expect(
      screen.queryByText(/Next automatic attempt/),
    ).not.toBeInTheDocument();

    // Enabled again with the row still open: the retry's time comes back.
    rerender(
      <WebhookDeliveriesCard endpointId="whk-1" endpointEnabled={true} />,
    );
    expect(screen.getByText(nextAttempt)).toBeInTheDocument();
    expect(screen.queryByText(paused)).not.toBeInTheDocument();
  });

  // w21/046: a destination bex refuses to dial reads as that in the row, not as
  // a generic "Transport error" that is only explained behind the click.
  it("labels a blocked destination apart from a transport error", async () => {
    const user = userEvent.setup();
    const blocked: WebhookDeliveryView = {
      ...deliveries[1],
      id: "whd-blocked",
      statusCode: 0,
      transportError:
        'Post "https://localhost:3000/hook": destination resolves to a blocked address',
      responseBody: "",
    };
    const flaky: WebhookDeliveryView = {
      ...deliveries[1],
      id: "whd-flaky",
      statusCode: 0,
      transportError: "dial tcp 203.0.113.9:443: i/o timeout",
      responseBody: "",
    };
    useWebhookDeliveries.mockImplementation(() => ({
      deliveries: [blocked, flaky],
      loading: false,
      loadingMore: false,
      error: undefined,
      hasMore: false,
      loadMore,
      refresh,
    }));
    render(<WebhookDeliveriesCard endpointId="whk-1" endpointEnabled={true} />);

    expect(
      screen.getByRole("button", { name: /Destination not allowed/ }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: /Transport error/ }),
    ).toBeInTheDocument();
    // The detail still carries the guard's own sentence.
    await user.click(
      screen.getByRole("button", { name: /Destination not allowed/ }),
    );
    expect(
      screen.getByText(/destination resolves to a blocked address/),
    ).toBeInTheDocument();
  });

  // w2/m96/t004: the Service column used to be a bare truncated `srv-…`, which
  // reads as an opaque token. The recorded name is the label; the id stays on
  // screen (and selectable, so it is still copyable) as secondary text.
  it("links a delivery's recorded service name and keeps the id visible", () => {
    render(<WebhookDeliveriesCard endpointId="whk-1" endpointEnabled={true} />);

    expect(screen.getByRole("link", { name: "api" })).toHaveAttribute(
      "href",
      "/services/srv-api",
    );
    expect(screen.getByText("srv-api")).toBeInTheDocument();
  });

  it("keeps the recorded name of a since-deleted service, unlinked", () => {
    render(<WebhookDeliveriesCard endpointId="whk-1" endpointEnabled={true} />);

    // srv-worker is absent from the live service list — deleted since this
    // attempt was delivered. Its recorded name survives in the payload.
    expect(screen.getByText("worker")).toBeInTheDocument();
    expect(screen.getByText("(deleted)")).toBeInTheDocument();
    expect(
      screen.queryByRole("link", { name: /worker/ }),
    ).not.toBeInTheDocument();
    expect(screen.getByText("srv-worker")).toBeInTheDocument();
  });

  it("links live crn- cron jobs and marks deleted crn- cron jobs deleted", () => {
    const liveCron = {
      id: "crn-d0ibji4funbc73fd4h30",
      name: "nightly",
      type: "cron_job",
    } as unknown as ServiceView;
    liveServices = [liveService, liveCron];
    useWebhookDeliveries.mockReturnValue({
      deliveries: [
        {
          ...deliveries[0],
          id: "whd-cron-live",
          eventType: "cron_job_run_ended",
          serviceId: "crn-d0ibji4funbc73fd4h30",
          serviceName: "nightly",
        },
        {
          ...deliveries[1],
          id: "whd-cron-deleted",
          eventType: "cron_job_run_ended",
          serviceId: "crn-d0ibji4funbc73fd4h31",
          serviceName: "retired-cron",
        },
      ],
      loading: false,
      loadingMore: false,
      error: undefined,
      hasMore: false,
      loadMore,
      refresh,
    });
    render(<WebhookDeliveriesCard endpointId="whk-1" endpointEnabled={true} />);

    expect(screen.getByRole("link", { name: "nightly" })).toHaveAttribute(
      "href",
      "/services/crn-d0ibji4funbc73fd4h30",
    );
    expect(screen.getByText("retired-cron")).toBeInTheDocument();
    expect(screen.getByText("(deleted)")).toBeInTheDocument();
    expect(
      screen.queryByRole("link", { name: /retired-cron/ }),
    ).not.toBeInTheDocument();
  });

  // Fail-open: "absent from a list we have not loaded" is not a deletion.
  it("does not call a service deleted while the service list is still loading", () => {
    servicesLoading = true;
    liveServices = [];
    render(<WebhookDeliveriesCard endpointId="whk-1" endpointEnabled={true} />);

    expect(screen.getByText("api")).toBeInTheDocument();
    expect(screen.queryByText("(deleted)")).not.toBeInTheDocument();
  });

  it("falls back to the id when an older attempt recorded no name", () => {
    useWebhookDeliveries.mockReturnValue({
      deliveries: [{ ...deliveries[0], serviceName: "" }],
      loading: false,
      loadingMore: false,
      error: undefined,
      hasMore: false,
      loadMore,
      refresh,
    });
    render(<WebhookDeliveriesCard endpointId="whk-1" endpointEnabled={true} />);

    expect(screen.getByText("srv-api")).toBeInTheDocument();
    expect(screen.queryByText("(deleted)")).not.toBeInTheDocument();
  });

  it("shows datastore names alongside IDs and an ID-only subject once", () => {
    useWebhookDeliveries.mockReturnValue({
      deliveries: [
        {
          ...deliveries[0],
          eventType: "postgres_unavailable",
          serviceId: "dpg-orders",
          serviceName: "orders",
        },
        {
          ...deliveries[1],
          eventType: "key_value_available",
          serviceId: "red-cache",
          serviceName: "red-cache",
        },
      ],
      loading: false,
      hasMore,
      loadMore,
      refresh,
    });
    render(<WebhookDeliveriesCard endpointId="whk-1" endpointEnabled={true} />);

    expect(screen.getByText("orders")).toBeInTheDocument();
    expect(screen.getByText("dpg-orders")).toBeInTheDocument();
    expect(screen.getByText("red-cache")).toBeInTheDocument();
    expect(screen.queryByText("(deleted)")).not.toBeInTheDocument();
  });

  // w4/612: the link's aria-label replaced its visible text, so a screen reader
  // never heard the event type and a speech-input user could not say it.
  it("names each source-event link with its visible event type first", () => {
    render(<WebhookDeliveriesCard endpointId="whk-1" endpointEnabled={true} />);
    const link = screen.getByRole("link", {
      name: /open source event evt-failed$/,
    });
    const visible = (link.textContent ?? "").trim();
    expect(visible).not.toBe("");
    expect(link.getAttribute("aria-label")).toBe(
      `${visible} — open source event evt-failed`,
    );
  });

  it("encodes the selected workspace in source-event links", () => {
    currentWorkspaceId = "tea-workspace+one";
    render(<WebhookDeliveriesCard endpointId="whk-1" endpointEnabled={true} />);

    expect(
      screen.getByRole("link", { name: /open source event evt-failed$/ }),
    ).toHaveAttribute(
      "href",
      `${config.apiBaseUrl}/v1/events/evt-failed?ownerId=tea-workspace%2Bone`,
    );
  });

  // w9/m621: the source event is a service event, which bex-api refuses to a
  // Billing member, so its name is plain text rather than a link to a 403.
  it("leaves the source event unlinked for a role that may not view service activity", () => {
    currentRole = "billing";
    render(<WebhookDeliveriesCard endpointId="whk-1" endpointEnabled={true} />);

    expect(
      screen.queryByRole("link", { name: /open source event/ }),
    ).not.toBeInTheDocument();
    expect(screen.getByText("Build Ended")).toBeInTheDocument();
  });

  it("requests failed deliveries from the server", async () => {
    const user = userEvent.setup();
    render(<WebhookDeliveriesCard endpointId="whk-1" endpointEnabled={true} />);
    // The tabs own no panel, so none names one (w3-routine/322).
    for (const tab of screen.getAllByRole("tab"))
      expect(tab).not.toHaveAttribute("aria-controls");
    await user.click(screen.getByRole("tab", { name: "Failed" }));
    expect(screen.getByText("Build Ended")).toBeInTheDocument();
    expect(screen.queryByText("Deploy Started")).not.toBeInTheDocument();
    expect(useWebhookDeliveries).toHaveBeenLastCalledWith("whk-1", {
      status: "failed",
      sentAfter: undefined,
      sentBefore: undefined,
    });
  });

  // w4/146: a filter that narrows an existing history to nothing is not
  // "No deliveries yet — trigger a deploy".
  it("says the Successful tab is empty, not that nothing was ever delivered", async () => {
    useWebhookDeliveries.mockImplementation(
      (_endpointId: string, filter: { status?: string } = {}) => ({
        deliveries: filter.status === "delivered" ? [] : deliveries,
        loading: false,
        loadingMore: false,
        error: undefined,
        hasMore: false,
        loadMore,
        refresh,
      }),
    );
    const user = userEvent.setup();
    render(<WebhookDeliveriesCard endpointId="whk-1" endpointEnabled={true} />);
    await user.click(screen.getByRole("tab", { name: "Successful" }));

    expect(screen.getByText("No successful deliveries")).toBeInTheDocument();
    expect(screen.queryByText("No deliveries yet")).not.toBeInTheDocument();

    await press(user, screen.getByRole("button", { name: "Clear filters" }));
    const all = screen.getByRole("tab", { name: "All" });
    expect(all).toHaveAttribute("aria-selected", "true");
    expect(all).toHaveFocus();
    expect(screen.getByText("Build Ended")).toBeInTheDocument();
  });

  // w3-routine/343: the button goes with its own press.
  it("takes the keyboard to the first delivery that came after Load more", async () => {
    const show = (count: number, loadingMore = false) =>
      useWebhookDeliveries.mockReturnValue({
        deliveries: deliveries.slice(0, count),
        loading: false,
        loadingMore,
        error: undefined,
        hasMore: count === 1,
        loadMore,
        refresh,
      });
    const card = <WebhookDeliveriesCard endpointId="whk-1" endpointEnabled />;
    show(1);
    const { rerender } = render(card);
    const again = () =>
      rerender(<WebhookDeliveriesCard endpointId="whk-1" endpointEnabled />);
    await pressLoadMore(
      userEvent.setup(),
      screen.getByRole("button", { name: "Load more" }),
      {
        reads: () => {
          show(1, true);
          again();
        },
        arrives: () => {
          show(2);
          again();
        },
      },
    );
    expect(
      screen.getByRole("link", { name: /open source event evt-failed$/ }),
    ).toHaveFocus();
  });

  it("keeps the first-run empty state for an endpoint that has never delivered", () => {
    useWebhookDeliveries.mockReturnValue({
      deliveries: [],
      loading: false,
      loadingMore: false,
      error: undefined,
      hasMore: false,
      loadMore,
      refresh,
    });
    render(<WebhookDeliveriesCard endpointId="whk-1" endpointEnabled={true} />);
    expect(screen.getByText("No deliveries yet")).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Clear filters" }),
    ).not.toBeInTheDocument();
  });

  it("does not crawl every history page when a filter is active", async () => {
    hasMore = true;
    loadMore.mockReset();
    const user = userEvent.setup();
    render(<WebhookDeliveriesCard endpointId="whk-1" endpointEnabled={true} />);
    await user.click(screen.getByRole("tab", { name: "Failed" }));
    expect(loadMore).not.toHaveBeenCalled();
    hasMore = false;
  });

  it("confirms an admin resend and refreshes the newest page without a navigation", async () => {
    const user = userEvent.setup();
    render(<WebhookDeliveriesCard endpointId="whk-1" endpointEnabled={true} />);

    await user.click(screen.getByRole("button", { name: "Resend" }));
    const dialog = screen.getByRole("alertdialog");
    expect(
      within(dialog).getByText(/same source event and request payload/i),
    ).toBeInTheDocument();
    await user.click(within(dialog).getByRole("button", { name: "Resend" }));

    await waitFor(() =>
      expect(resend).toHaveBeenCalledWith("whk-1", "whd-failed"),
    );
    expect(refresh).toHaveBeenCalledTimes(1);
  });

  // w6/m102 regression: the live repro. A delivery that landed ~55s before the
  // page loaded crosses the "now" → "1m" bucket boundary between the blocking
  // SSR render and client hydration, so the same node renders different text on
  // each side — React error #418. RelativeAge carries the guard. (The exact
  // timestamp beside it diverges by timezone instead, a different mechanism
  // this probe can't see — same process, same TZ on both passes — and a
  // different owner: w6/m107.)
  it("hydrates a just-sent delivery across an age boundary without a React #418", () => {
    const sentAt = "2026-08-26T12:00:00.000Z";
    const serverNow = Date.parse(sentAt) + 55_000; // renders "now"
    const clientNow = Date.parse(sentAt) + 61_000; // renders "1m"
    useWebhookDeliveries.mockReturnValue({
      deliveries: [{ ...deliveries[0], sentAt }],
      loading: false,
      loadingMore: false,
      error: undefined,
      hasMore: false,
      loadMore,
      refresh,
    });

    const { html, recovered } = hydrateAcrossBoundary(
      <WebhookDeliveriesCard endpointId="whk-1" endpointEnabled />,
      { serverNow, clientNow },
    );

    // The delivery age really is rendered in the blocking SSR pass — the
    // precondition for a hydration mismatch to be possible here at all.
    expect(html).toContain(">now<");
    expect(recovered).toEqual([]);
  });

  it("does not expose Resend to a read-only workspace member", () => {
    currentRole = "viewer";
    render(<WebhookDeliveriesCard endpointId="whk-1" endpointEnabled={true} />);
    expect(
      screen.queryByRole("button", { name: "Resend" }),
    ).not.toBeInTheDocument();
  });

  it("does not expose Resend while the endpoint is disabled", () => {
    render(
      <WebhookDeliveriesCard endpointId="whk-1" endpointEnabled={false} />,
    );
    expect(
      screen.queryByRole("button", { name: "Resend" }),
    ).not.toBeInTheDocument();
  });
});
