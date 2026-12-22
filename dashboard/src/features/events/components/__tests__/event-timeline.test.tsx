import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { EventTimeline } from "../event-timeline";
import type { ServiceEventView } from "../../hooks/use-service-events";

const eventsState: {
  events: ServiceEventView[];
  loading: boolean;
  loadedFrom: number | undefined;
  error: Error | undefined;
} = { events: [], loading: false, loadedFrom: undefined, error: undefined };
const useEventsSpy = vi.fn();

vi.mock("@tanstack/react-router", async (importOriginal) => {
  const actual =
    await importOriginal<typeof import("@tanstack/react-router")>();
  const { PlainLink } = await import("@/test/mocks/router-link");
  return { ...actual, Link: PlainLink };
});

vi.mock("../../hooks/use-service-events", () => ({
  useServiceEvents: (serviceId: string, options: Record<string, unknown>) => {
    useEventsSpy(serviceId, options);
    return { ...eventsState, refetch: vi.fn() };
  },
}));
vi.mock("@/features/metrics/hooks/use-selected-deploy", () => ({
  useSelectedDeploy: () => ({ state: "idle" }),
}));
vi.mock("@/features/services/hooks/use-instance-types", () => ({
  useInstanceTypes: () => ({
    instanceTypes: [],
    loading: false,
    error: undefined,
    byID: () => undefined,
    retry: vi.fn(),
    retrying: false,
  }),
}));

function event(
  id: string,
  type: string,
  timestamp: string,
  details: ServiceEventView["details"] = null,
): ServiceEventView {
  return {
    id,
    type,
    timestamp,
    cursor: null,
    details,
  } as ServiceEventView;
}

beforeEach(() => {
  eventsState.events = [];
  eventsState.loading = false;
  eventsState.loadedFrom = undefined;
  eventsState.error = undefined;
  useEventsSpy.mockReset();
});

describe("EventTimeline", () => {
  it("reuses the shared service-events read with Render's 2,000 cap and shows a range-aware empty state and emptyStateEnd", async () => {
    const onReset = vi.fn();
    render(
      <EventTimeline
        serviceId="srv-web"
        startTime="2026-07-15T09:00:00Z"
        endTime="2026-07-15T10:00:00Z"
        rangeId="12h"
        emptyStateEnd={
          <button type="button" onClick={onReset}>
            Reset filters
          </button>
        }
        onSelectEvent={vi.fn()}
      />,
    );

    expect(useEventsSpy).toHaveBeenCalledWith("srv-web", {
      limit: 100,
      startTime: "2026-07-15T09:00:00Z",
      endTime: "2026-07-15T10:00:00Z",
      autoPaginate: true,
      maxEvents: 2000,
    });
    expect(screen.getByRole("status")).toHaveTextContent("No events");
    expect(screen.getByRole("status")).toHaveTextContent(
      "It’s been quiet for last 12 hours.",
    );
    await userEvent.click(
      screen.getByRole("button", { name: "Reset filters" }),
    );
    expect(onReset).toHaveBeenCalledOnce();
  });

  it("groups events newest first under sticky day headings and shows status icons for success/failure", () => {
    eventsState.events = [
      event("older", "server_failed", "2026-07-14T22:00:00Z"),
      event("newer", "deploy_ended", "2026-07-15T09:30:00Z", {
        deployStatus: "succeeded",
      } as ServiceEventView["details"]),
      event("neutral", "deploy_started", "2026-07-15T09:20:00Z"),
      event("outside", "server_restarted", "2026-07-15T10:30:00Z"),
    ];
    render(
      <EventTimeline
        serviceId="srv-web"
        startTime="2026-07-14T00:00:00Z"
        endTime="2026-07-15T10:00:00Z"
        onSelectEvent={vi.fn()}
      />,
    );

    const panel = screen.getByRole("region", { name: "Event timeline" });
    const days = within(panel).getAllByRole("heading", { level: 4 });
    expect(days).toHaveLength(2);
    const rows = within(panel).getAllByRole("button");
    expect(rows.map((r) => r.textContent)).toEqual([
      expect.stringContaining("Deploy live"),
      expect.stringContaining("Deploy started"),
      expect.stringContaining("Instance failed"),
    ]);
    // Success and failure rows draw status icons; neutral rows do not.
    expect(rows[0].querySelector("svg")).not.toBeNull();
    expect(rows[1].querySelector("svg")).toBeNull();
    expect(rows[2].querySelector("svg")).not.toBeNull();
    expect(screen.queryByText("Server restarted")).not.toBeInTheDocument();
  });

  it("shows loading skeleton, error state, and Render's 2,000-event cap notices", () => {
    eventsState.loading = true;
    const { rerender } = render(
      <EventTimeline
        serviceId="srv-web"
        startTime="2026-07-15T09:00:00Z"
        endTime="2026-07-15T10:00:00Z"
        onSelectEvent={vi.fn()}
      />,
    );
    expect(
      screen.getByRole("status", { name: "Loading events…" }),
    ).toBeInTheDocument();

    eventsState.loading = false;
    eventsState.error = new Error("boom");
    rerender(
      <EventTimeline
        serviceId="srv-web"
        startTime="2026-07-15T09:00:00Z"
        endTime="2026-07-15T10:00:00Z"
        onSelectEvent={vi.fn()}
      />,
    );
    expect(screen.getByRole("alert")).toHaveTextContent(
      "Couldn't load events.",
    );

    eventsState.error = undefined;
    eventsState.events = [
      event("deploy", "deploy_ended", "2026-07-15T09:30:00Z"),
    ];
    eventsState.loadedFrom = Date.parse("2026-07-15T09:30:00Z");
    rerender(
      <EventTimeline
        serviceId="srv-web"
        startTime="2026-07-15T09:00:00Z"
        endTime="2026-07-15T10:00:00Z"
        onSelectEvent={vi.fn()}
      />,
    );
    expect(
      screen.getByText(/^Events before .+ aren’t loaded\.$/),
    ).toBeVisible();

    // When loaded events are all outside/filtered out and older events weren't loaded.
    eventsState.events = [
      event("later", "deploy_ended", "2026-07-15T11:30:00Z"),
    ];
    eventsState.loadedFrom = Date.parse("2026-07-15T11:30:00Z");
    rerender(
      <EventTimeline
        serviceId="srv-web"
        startTime="2026-07-15T09:00:00Z"
        endTime="2026-07-15T10:00:00Z"
        onSelectEvent={vi.fn()}
      />,
    );
    expect(screen.getByText("Older events not loaded")).toBeVisible();
    expect(screen.getByText(/^Loaded events start at .+\.$/)).toBeVisible();
  });

  it("reports row hover timestamps and clears on mouse leave", async () => {
    eventsState.events = [
      event("deploy", "deploy_ended", "2026-07-15T09:30:00Z"),
    ];
    const onHoverTime = vi.fn();
    render(
      <EventTimeline
        serviceId="srv-web"
        startTime="2026-07-15T09:00:00Z"
        endTime="2026-07-15T10:00:00Z"
        onSelectEvent={vi.fn()}
        onHoverTime={onHoverTime}
      />,
    );

    const panel = screen.getByRole("region", { name: "Event timeline" });
    await userEvent.hover(
      within(panel).getByRole("button", { name: /Deploy ended/ }),
    );
    expect(onHoverTime).toHaveBeenLastCalledWith(
      Date.parse("2026-07-15T09:30:00Z"),
    );
    await userEvent.unhover(panel);
    expect(onHoverTime).toHaveBeenLastCalledWith(undefined);
  });

  it("titles suspend and resume rows by actor and viewerEmail (w37/032)", () => {
    eventsState.events = [
      event("you-suspend", "suspender_added", "2026-07-15T09:50:00Z", {
        actor: "user",
        suspendedByUser: { email: "me@example.com" },
      } as ServiceEventView["details"]),
      event("teammate-suspend", "suspender_added", "2026-07-15T09:40:00Z", {
        actor: "user",
        suspendedByUser: { email: "other@example.com" },
      } as ServiceEventView["details"]),
      event("platform-suspend", "suspender_added", "2026-07-15T09:30:00Z", {
        actor: "stuck_crashlooping",
      } as ServiceEventView["details"]),
      event("you-resume", "suspender_removed", "2026-07-15T09:20:00Z", {
        actor: "user",
        resumedByUser: { email: "me@example.com" },
      } as ServiceEventView["details"]),
      event("billing-resume", "suspender_removed", "2026-07-15T09:10:00Z", {
        actor: "billing",
      } as ServiceEventView["details"]),
    ];
    render(
      <EventTimeline
        serviceId="srv-web"
        viewerEmail="me@example.com"
        startTime="2026-07-15T09:00:00Z"
        endTime="2026-07-15T10:00:00Z"
        onSelectEvent={vi.fn()}
      />,
    );

    const panel = screen.getByRole("region", { name: "Event timeline" });
    const rows = within(panel).getAllByRole("button");
    expect(rows.map((r) => r.textContent)).toEqual([
      expect.stringContaining("Suspended by you"),
      expect.stringContaining("Suspended by team member"),
      expect.stringContaining("Suspended by bex"),
      expect.stringContaining("Resumed by you"),
      expect.stringContaining("Resumed by bex"),
    ]);
  });

  it("renders Render's dynamic titles for service events in timeline rows (w37/033)", () => {
    eventsState.events = [
      event("server-fail", "server_failed", "2026-07-15T09:55:00Z", {
        instanceId: "srv-web-abcde",
      } as ServiceEventView["details"]),
      event("commit-skip", "commit_ignored", "2026-07-15T09:50:00Z", {
        commitId: "deadbeef123456",
      } as ServiceEventView["details"]),
      event("maint-on", "maintenance_mode_enabled", "2026-07-15T09:45:00Z", {
        maintenanceEnabled: true,
      } as ServiceEventView["details"]),
      event(
        "autoscale-off",
        "autoscaling_config_changed",
        "2026-07-15T09:40:00Z",
        {
          autoscalingMinFrom: 1,
          autoscalingMaxFrom: 3,
          autoscalingMinTo: null,
          autoscalingMaxTo: null,
        } as ServiceEventView["details"],
      ),
      event("autoscale-up", "autoscaling_started", "2026-07-15T09:35:00Z", {
        fromInstances: 1,
        toInstances: 2,
      } as ServiceEventView["details"]),
      event("autoscale-down", "autoscaling_ended", "2026-07-15T09:30:00Z", {
        fromInstances: 2,
        toInstances: 1,
      } as ServiceEventView["details"]),
      event("manual-scale", "instance_count_changed", "2026-07-15T09:25:00Z"),
      event("hook-ok", "initial_deploy_hook_ended", "2026-07-15T09:20:00Z", {
        status: "succeeded",
      } as ServiceEventView["details"]),
      event("deploy-fail", "deploy_ended", "2026-07-15T09:15:00Z", {
        deployStatus: "failed",
        commitId: "a1318dbcafe0123",
      } as ServiceEventView["details"]),
      event("deploy-start", "deploy_started", "2026-07-15T09:10:00Z", {
        commitId: "a1318dbcafe0123",
      } as ServiceEventView["details"]),
    ];
    render(
      <EventTimeline
        serviceId="srv-web"
        startTime="2026-07-15T09:00:00Z"
        endTime="2026-07-15T10:00:00Z"
        onSelectEvent={vi.fn()}
      />,
    );

    const panel = screen.getByRole("region", { name: "Event timeline" });
    const rows = within(panel).getAllByRole("button");
    expect(rows.map((r) => r.textContent)).toEqual([
      expect.stringContaining("Instance failed: abcde"),
      expect.stringContaining("Deploy skipped for deadbee"),
      expect.stringContaining("Maintenance mode enabled"),
      expect.stringContaining("Autoscaling disabled"),
      expect.stringContaining("Autoscaler starting to scale up"),
      expect.stringContaining("Autoscaler scaled down"),
      expect.stringContaining("Manually scaled instances"),
      expect.stringContaining("Initial deploy hook succeeded"),
      expect.stringContaining("Deploy failed for a1318db"),
      expect.stringContaining("Deploy started for a1318db"),
    ]);
  });

  it("titles tag-only image deploy rows with their resolved imageSha (w37/m1121)", () => {
    const tagOnly = (deployStatus: string | null) =>
      ({
        deployStatus,
        image: "nginx:latest",
        imageSha: "sha256:9f86d081884c7d659a2feaa0c55ad015",
        commitId: null,
      }) as ServiceEventView["details"];
    eventsState.events = [
      event(
        "tag-canceled",
        "deploy_ended",
        "2026-07-15T09:40:00Z",
        tagOnly("canceled"),
      ),
      event(
        "tag-failed",
        "deploy_ended",
        "2026-07-15T09:30:00Z",
        tagOnly("failed"),
      ),
      event(
        "tag-live",
        "deploy_ended",
        "2026-07-15T09:20:00Z",
        tagOnly("live"),
      ),
      event(
        "tag-start",
        "deploy_started",
        "2026-07-15T09:10:00Z",
        tagOnly(null),
      ),
      event("tag-unresolved", "deploy_started", "2026-07-15T09:05:00Z", {
        image: "nginx:latest",
        imageSha: null,
      } as ServiceEventView["details"]),
    ];
    render(
      <EventTimeline
        serviceId="srv-web"
        startTime="2026-07-15T09:00:00Z"
        endTime="2026-07-15T10:00:00Z"
        onSelectEvent={vi.fn()}
      />,
    );

    const panel = screen.getByRole("region", { name: "Event timeline" });
    const rows = within(panel).getAllByRole("button");
    expect(rows.map((r) => r.textContent)).toEqual([
      expect.stringContaining("Deploy canceled for 9f86d08"),
      expect.stringContaining("Deploy failed for 9f86d08"),
      expect.stringContaining("Deploy live for 9f86d08"),
      expect.stringContaining("Deploy started for 9f86d08"),
      expect.not.stringContaining(" for "),
    ]);
    expect(rows[4].textContent).toContain("Deploy started");
  });
});

// w37/006: an event selected from its badge or from the list opens in the
// timeline, as on Render's ServiceMetrics.
describe("EventTimeline's selected event", () => {
  const at = (hhmm: string) => `2026-07-15T${hhmm}:00Z`;
  const EVENTS = [
    event("restart", "server_restarted", at("09:50")),
    event("live", "deploy_ended", at("09:30"), {
      deployId: "dep-1",
      deployStatus: "succeeded",
    } as ServiceEventView["details"]),
    event("start", "deploy_started", at("09:20"), {
      deployId: "dep-1",
    } as ServiceEventView["details"]),
  ];

  /** The timeline with the page's selection, kept here as the page keeps it. */
  function Selectable({
    initial,
    onSelect = () => {},
  }: {
    initial?: string;
    onSelect?: (event: ServiceEventView | undefined) => void;
  }) {
    const [selected, setSelected] = useState(initial);
    return (
      <>
        <input aria-label="Search" />
        <EventTimeline
          serviceId="srv-web"
          startTime={at("09:00")}
          endTime={at("10:00")}
          selectedTime={selected ? Date.parse(selected) : undefined}
          onSelectEvent={(next) => {
            onSelect(next);
            setSelected(next?.timestamp ?? undefined);
          }}
        />
      </>
    );
  }

  beforeEach(() => {
    eventsState.events = EVENTS;
  });

  it("opens an event the list's click selects, with its title, time and deploy's logs", async () => {
    const onSelect = vi.fn();
    render(<Selectable onSelect={onSelect} />);

    await userEvent.click(screen.getByRole("button", { name: /Deploy live/ }));

    expect(onSelect).toHaveBeenCalledWith(EVENTS[1]);
    expect(screen.queryByRole("list")).toBeNull();
    expect(
      screen.getByRole("heading", { level: 3, name: "Deploy live" }),
    ).toBeVisible();
    expect(screen.getByRole("time")).toHaveAttribute(
      "dateTime",
      "2026-07-15T09:30:00.000Z",
    );
    expect(
      screen.getByRole("button", { name: "Return to overview" }),
    ).toHaveFocus();
    const logs = screen.getByRole("link", { name: "View deploy logs" });
    expect(logs).toHaveAttribute("href", "/services/srv-web/deploys/dep-1");
    expect(logs).toHaveAttribute("target", "_blank");
  });

  it("steps to the older event with Previous and the newer with Next, disabled at either end", async () => {
    render(<Selectable initial={at("09:30")} />);
    const previous = screen.getByRole("button", { name: "Previous" });
    const next = screen.getByRole("button", { name: "Next" });

    await userEvent.click(previous);
    expect(
      screen.getByRole("heading", { level: 3, name: "Deploy started" }),
    ).toBeVisible();
    expect(previous).toBeDisabled();

    await userEvent.click(next);
    await userEvent.click(next);
    expect(
      screen.getByRole("heading", { level: 3, name: "Server restarted" }),
    ).toBeVisible();
    expect(next).toBeDisabled();
    // An event without a deploy has no deploy logs to open.
    expect(screen.queryByRole("link", { name: "View deploy logs" })).toBeNull();
  });

  it("steps with Render's keys, and leaves the keys typed into a field alone", async () => {
    render(<Selectable initial={at("09:30")} />);
    const heading = () => screen.getByRole("heading", { level: 3 });

    await userEvent.keyboard("{ArrowLeft}");
    expect(heading()).toHaveTextContent("Deploy started");
    await userEvent.keyboard("n");
    expect(heading()).toHaveTextContent("Deploy live");
    await userEvent.keyboard("{Home}");
    expect(heading()).toHaveTextContent("Server restarted");
    await userEvent.keyboard("{End}");
    expect(heading()).toHaveTextContent("Deploy started");

    await userEvent.click(screen.getByRole("textbox", { name: "Search" }));
    await userEvent.keyboard("n{ArrowRight}");
    expect(heading()).toHaveTextContent("Deploy started");
  });

  it("goes back to the list on Back or Escape, on the event it showed", async () => {
    const onSelect = vi.fn();
    render(<Selectable initial={at("09:30")} onSelect={onSelect} />);

    await userEvent.keyboard("{Escape}");

    expect(onSelect).toHaveBeenCalledWith(undefined);
    const item = (name: RegExp) =>
      within(screen.getByRole("region", { name: "Event timeline" })).getByRole(
        "button",
        { name },
      );
    expect(item(/Deploy live/)).toHaveFocus();

    await userEvent.click(item(/Server restarted/));
    await userEvent.click(
      screen.getByRole("button", { name: "Return to overview" }),
    );
    expect(item(/Server restarted/)).toHaveFocus();
  });

  it("shows the list while the selected time names none of its events", () => {
    render(<Selectable initial={at("09:45")} />);

    expect(
      screen.getByRole("region", { name: "Event timeline" }),
    ).toBeVisible();
  });
});
