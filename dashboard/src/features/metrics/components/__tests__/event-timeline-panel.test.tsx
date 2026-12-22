import { describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import {
  EVENT_TIMELINE_ROWS,
  EventTimelinePanel,
  MAX_EVENT_TIMELINE_EVENTS,
} from "../event-timeline-panel";
import type { ChartEventMarker } from "@/features/metrics/lib/chart-events";

// w36/m1150: a Metrics page's timeline holds up to 2,000 events but mounts
// them a hundred rows at a time, as the reader nears the list's end.

const T0 = Date.parse("2026-07-06T23:59:00Z");
// Newest first, a minute apart, across two days; each names its index.
const MARKERS: ChartEventMarker[] = Array.from(
  { length: MAX_EVENT_TIMELINE_EVENTS },
  (_, i) => ({
    id: `evt-${i}`,
    time: T0 - i * 60_000,
    kind: "info",
    labelKey: "metrics.eventDeployLive",
    fallbackLabel: `Event ${i}`,
  }),
);

function Timeline({
  initial,
  onHover,
}: {
  initial?: number;
  onHover?: (marker: ChartEventMarker | undefined) => void;
}) {
  const [selected, setSelected] = useState(initial);
  return (
    <EventTimelinePanel
      markers={MARKERS}
      loading={false}
      loadedFrom={T0 - MAX_EVENT_TIMELINE_EVENTS * 60_000}
      quiet=""
      selectedTime={selected}
      onSelect={(marker) => setSelected(marker?.time)}
      onHover={onHover}
    />
  );
}

const panel = () => screen.getByRole("region", { name: "Event timeline" });
const rows = () => within(panel()).queryAllByRole("button");
/** The list's scroll box, scrolled so that `fromEnd` pixels remain below. */
function scrollList(fromEnd: number) {
  const list = panel().querySelector(".overflow-y-auto")!;
  Object.defineProperties(list, {
    scrollHeight: { configurable: true, value: 10_000 },
    clientHeight: { configurable: true, value: 500 },
    scrollTop: { configurable: true, value: 10_000 - 500 - fromEnd },
  });
  fireEvent.scroll(list);
}

describe("EventTimelinePanel with 2,000 events", () => {
  it("mounts the first hundred rows under their day headings", () => {
    render(<Timeline />);
    expect(rows()).toHaveLength(EVENT_TIMELINE_ROWS);
    expect(rows()[0]).toHaveTextContent("Event 0");
    expect(rows().at(-1)).toHaveTextContent(`Event ${EVENT_TIMELINE_ROWS - 1}`);
    // Sticky day headings still head each day's rows.
    const headings = within(panel()).getAllByRole("heading", { level: 4 });
    expect(headings.length).toBeGreaterThanOrEqual(1);
    expect(headings[0]).toHaveClass("sticky");
    // The not-loaded note waits for the list's end.
    expect(within(panel()).queryByText(/^Events before/)).toBeNull();
  });

  it("mounts the next hundred as a scroll nears the end, and the note at the very end", () => {
    render(<Timeline />);
    scrollList(5_000);
    expect(rows()).toHaveLength(EVENT_TIMELINE_ROWS);
    scrollList(400);
    expect(rows()).toHaveLength(2 * EVENT_TIMELINE_ROWS);
    for (let i = 0; i < 30; i++) scrollList(100);
    expect(rows()).toHaveLength(MAX_EVENT_TIMELINE_EVENTS);
    expect(rows().at(-1)).toHaveTextContent(
      `Event ${MAX_EVENT_TIMELINE_EVENTS - 1}`,
    );
    expect(panel().querySelector("p")).toBeInTheDocument();
  });

  it("mounts the next rows before a keyboard reader tabs to the end", () => {
    render(<Timeline />);
    fireEvent.focus(rows()[EVENT_TIMELINE_ROWS - 10]);
    expect(rows()).toHaveLength(2 * EVENT_TIMELINE_ROWS);
  });

  it("returns Back to an event past the mounted rows, focused", async () => {
    render(<Timeline initial={MARKERS[1_234].time} />);
    expect(
      within(panel()).getByRole("heading", { level: 3, name: "Event 1234" }),
    ).toBeVisible();

    await userEvent.keyboard("{Escape}");

    // Asked of the focused row alone: naming every mounted row would cost
    // over a thousand accessible-name computations.
    const row = document.activeElement;
    expect(panel()).toContainElement(row as HTMLElement);
    expect(row).toHaveRole("button");
    expect(row).toHaveAccessibleName(/Event 1234$/);
    const mounted = rows().length;
    expect(mounted).toBeLessThan(MAX_EVENT_TIMELINE_EVENTS);
    expect(mounted).toBeGreaterThan(1_234);
  });

  it("names a hovered row's event and clears it on leaving the panel", async () => {
    const onHover = vi.fn();
    render(<Timeline onHover={onHover} />);
    await userEvent.hover(rows()[3]);
    expect(onHover).toHaveBeenLastCalledWith(MARKERS[3]);
    await userEvent.unhover(panel());
    expect(onHover).toHaveBeenLastCalledWith(undefined);
  });
});
