import { describe, expect, it } from "vitest";
import {
  joinEarlierEvents,
  NO_EARLIER_EVENTS,
  withEarlierPage,
} from "@/features/sandbox-group-pages/lib/event-pages";

/** Events `from` down to `to`, newest first as bex-api answers them. */
const events = (from: number, to: number) =>
  Array.from({ length: from - to + 1 }, (_, i) => ({ id: `e${from - i}` }));
const ids = (rows: { id: string }[]) => rows.map((row) => row.id);

describe("the drawer's earlier events (w8-routine/m996)", () => {
  const head = { events: events(9, 5), hasMore: true };
  const earlier = withEarlierPage(
    head.events,
    { events: events(4, 1), hasMore: false },
    "sbx-a",
  );

  it("joins the earlier pages under the newest page they were read under", () => {
    expect(joinEarlierEvents(head, NO_EARLIER_EVENTS, "sbx-a")).toEqual({
      rows: head.events,
      hasMore: true,
    });
    const joined = joinEarlierEvents(head, earlier, "sbx-a");
    expect(ids(joined.rows)).toEqual(ids(events(9, 1)));
    expect(joined.hasMore).toBe(false);
  });

  it("keeps them under a newer event, which moves the newest page's oldest row up", () => {
    // A poll after e10 arrived: the newest page now ends at e6, and e5 is
    // on no page bex-api answered since.
    const joined = joinEarlierEvents(
      { events: events(10, 6), hasMore: true },
      earlier,
      "sbx-a",
    );
    expect(ids(joined.rows)).toEqual(ids(events(10, 1)));
    expect(joined.hasMore).toBe(false);
  });

  it("drops them when the newest page no longer reaches them, or is another sandbox's", () => {
    // More than a page arrived: e15 to e11 hold nothing the earlier pages do.
    const moved = { events: events(15, 11), hasMore: true };
    expect(joinEarlierEvents(moved, earlier, "sbx-a")).toEqual({
      rows: moved.events,
      hasMore: true,
    });
    expect(joinEarlierEvents(head, earlier, "sbx-b")).toEqual({
      rows: head.events,
      hasMore: true,
    });
  });

  it("adds a page past the last row once, whatever it repeats", () => {
    const next = withEarlierPage(
      events(9, 4),
      { events: events(4, 2), hasMore: true },
      "sbx-a",
    );
    expect(ids(next.rows)).toEqual(ids(events(9, 2)));
    expect(next.hasMore).toBe(true);
  });
});
