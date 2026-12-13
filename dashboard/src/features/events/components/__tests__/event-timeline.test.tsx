import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { EventTimeline } from "../event-timeline";
import {
  filterTimelineEvents,
  type EventTimelineFilter,
} from "../../lib/timeline";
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

describe("filterTimelineEvents", () => {
  const events = [
    event("before", "deploy_started", "2026-07-15T08:59:00Z"),
    event("deploy", "deploy_ended", "2026-07-15T09:30:00Z"),
    event("life", "server_restarted", "2026-07-15T09:40:00Z"),
    event("config", "env_vars_changed", "2026-07-15T09:50:00Z"),
  ];

  it("composes the selected metrics range with the event category", () => {
    const args = [
      events,
      "2026-07-15T09:00:00Z",
      "2026-07-15T10:00:00Z",
    ] as const;
    expect(filterTimelineEvents(...args, "all").map((item) => item.id)).toEqual(
      ["deploy", "life", "config"],
    );
    expect(
      filterTimelineEvents(...args, "deploy").map((item) => item.id),
    ).toEqual(["deploy"]);
    expect(
      filterTimelineEvents(...args, "lifecycle").map((item) => item.id),
    ).toEqual(["life"]);
    expect(
      filterTimelineEvents(...args, "config").map((item) => item.id),
    ).toEqual(["config"]);
  });
});

describe("filterTimelineEvents lifecycle category", () => {
  const range = ["2026-10-10T11:00:00Z", "2026-10-10T12:00:00Z"] as const;
  const ids = (list: ServiceEventView[], filter: EventTimelineFilter) =>
    filterTimelineEvents(list, ...range, filter).map((item) => item.id);

  // The captured w4/236 dataset: runtime suspend/resume facts landed under
  // Configuration because Lifecycle only knew the suspender intents.
  const captured = [
    event("d1", "deploy_started", "2026-10-10T11:01:00Z"),
    event("d2", "deploy_ended", "2026-10-10T11:02:00Z"),
    event("n1", "display_name_changed", "2026-10-10T11:10:00Z"),
    event("n2", "display_name_changed", "2026-10-10T11:11:00Z"),
    event("idle", "idle_timeout_changed", "2026-10-10T11:12:00Z"),
    event("sa", "suspender_added", "2026-10-10T11:20:00Z"),
    event("ss", "service_suspended", "2026-10-10T11:20:05Z"),
    event("sr", "suspender_removed", "2026-10-10T11:25:00Z"),
    event("res", "service_resumed", "2026-10-10T11:25:05Z"),
  ];

  it("files runtime suspend/resume under Lifecycle, not Configuration", () => {
    expect(ids(captured, "all")).toHaveLength(9);
    expect(ids(captured, "deploy")).toEqual(["d1", "d2"]);
    expect(ids(captured, "lifecycle")).toEqual(["sa", "ss", "sr", "res"]);
    expect(ids(captured, "config")).toEqual(["n1", "n2", "idle"]);
  });

  it.each([
    "service_suspended",
    "service_resumed",
    "service_hibernated",
    "service_woken",
    "server_failed",
    "server_available",
    "server_restarted",
    "suspender_added",
    "suspender_removed",
    "autoscaling_started",
    "autoscaling_ended",
    "instance_count_changed",
    "autoscaling_config_changed",
    "plan_changed",
  ])("%s is Lifecycle only", (type) => {
    const list = [event("x", type, "2026-10-10T11:30:00Z")];
    expect(ids(list, "lifecycle")).toEqual(["x"]);
    expect(ids(list, "config")).toEqual([]);
    expect(ids(list, "deploy")).toEqual([]);
  });

  it("keeps unknown and missing types under Configuration and drops bad timestamps", () => {
    const list = [
      event("unknown", "brand_new_fact", "2026-10-10T11:30:00Z"),
      { ...event("untyped", "", "2026-10-10T11:31:00Z"), type: null },
      event("start-edge", "service_woken", "2026-10-10T11:00:00Z"),
      event("end-edge", "service_hibernated", "2026-10-10T12:00:00Z"),
      event("late", "service_suspended", "2026-10-10T12:00:01Z"),
      event("invalid", "service_resumed", "not-a-date"),
    ] as ServiceEventView[];
    expect(ids(list, "config")).toEqual(["unknown", "untyped"]);
    expect(ids(list, "lifecycle")).toEqual(["start-edge", "end-edge"]);
    expect(ids(list, "all")).toEqual([
      "unknown",
      "untyped",
      "start-edge",
      "end-edge",
    ]);
  });
});

describe("EventTimeline", () => {
  it("reuses the shared service-events read with Render's 2,000 cap and shows a range-aware empty state", () => {
    render(
      <EventTimeline
        serviceId="srv-web"
        startTime="2026-07-15T09:00:00Z"
        endTime="2026-07-15T10:00:00Z"
        rangeId="12h"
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
    eventsState.events = [event("deploy", "deploy_ended", "2026-07-15T09:30:00Z")];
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
    eventsState.events = [event("later", "deploy_ended", "2026-07-15T11:30:00Z")];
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
    eventsState.events = [event("deploy", "deploy_ended", "2026-07-15T09:30:00Z")];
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
    await userEvent.hover(within(panel).getByRole("button", { name: /Deploy ended/ }));
    expect(onHoverTime).toHaveBeenLastCalledWith(Date.parse("2026-07-15T09:30:00Z"));
    await userEvent.unhover(panel);
    expect(onHoverTime).toHaveBeenLastCalledWith(undefined);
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
    filter,
    onSelect = () => {},
  }: {
    initial?: string;
    filter?: "deploy";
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
          filter={filter}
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
      within(
        screen.getByRole("region", { name: "Event timeline" }),
      ).getByRole("button", { name });
    expect(item(/Deploy live/)).toHaveFocus();

    await userEvent.click(item(/Server restarted/));
    await userEvent.click(
      screen.getByRole("button", { name: "Return to overview" }),
    );
    expect(item(/Server restarted/)).toHaveFocus();
  });

  it("shows a selected event the category filter hides from the list", () => {
    render(<Selectable initial={at("09:50")} filter="deploy" />);

    expect(
      screen.getByRole("heading", { level: 3, name: "Server restarted" }),
    ).toBeVisible();
    // Previous reaches the deploy events the filter lists.
    expect(screen.getByRole("button", { name: "Previous" })).toBeEnabled();
    expect(screen.getByRole("button", { name: "Next" })).toBeDisabled();
  });

  it("shows the list while the selected time names none of its events", () => {
    render(<Selectable initial={at("09:45")} />);

    expect(
      screen.getByRole("region", { name: "Event timeline" }),
    ).toBeVisible();
  });
});
