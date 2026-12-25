import { describe, expect, it } from "vitest";
import {
  joinLoadedEvents,
  NO_LOADED_EVENTS,
  openedOn,
  withEarlierPage,
} from "@/features/sandbox-group-pages/lib/event-pages";

// One object an event, as Apollo answers an unchanged row.
const rows = new Map<number, { id: string }>();
const event = (n: number) => {
  if (!rows.has(n)) rows.set(n, { id: `e${n}` });
  return rows.get(n)!;
};
/** Events `from` down to `to`, newest first as bex-api answers them. */
const events = (from: number, to: number) =>
  Array.from({ length: from - to + 1 }, (_, i) => event(from - i));
const ids = (list: { id: string }[]) => list.map((row) => row.id);
const page = (from: number, to: number, hasMore: boolean) => ({
  events: events(from, to),
  hasMore,
});

describe("the drawer's earlier events (w8-routine/m996)", () => {
  const head = page(9, 5, true);
  const opened = openedOn(head, "sbx-a");
  const earlier = withEarlierPage(
    joinLoadedEvents(head, opened, "sbx-a"),
    opened,
    page(4, 1, false),
    "sbx-a",
  );

  it("joins the earlier pages under the newest page they were read under", () => {
    expect(joinLoadedEvents(head, NO_LOADED_EVENTS, "sbx-a")).toEqual({
      rows: head.events,
      hasMore: true,
      cut: false,
    });
    expect(joinLoadedEvents(head, opened, "sbx-a")).toEqual({
      rows: head.events,
      hasMore: true,
      cut: false,
    });
    const joined = joinLoadedEvents(head, earlier, "sbx-a");
    expect(ids(joined.rows)).toEqual(ids(events(9, 1)));
    expect(joined.hasMore).toBe(false);
  });

  it("keeps them under a newer event, which moves the newest page's oldest row up", () => {
    // A poll after e10 arrived: the newest page now ends at e6, and e5 is
    // on no page bex-api answered since.
    const joined = joinLoadedEvents(page(10, 6, true), earlier, "sbx-a");
    expect(ids(joined.rows)).toEqual(ids(events(10, 1)));
    expect(joined.hasMore).toBe(false);
  });

  it("drops them when the newest page no longer reaches them, or is another sandbox's", () => {
    // More than a page arrived: e15 to e11 hold nothing the earlier pages do.
    const moved = page(15, 11, true);
    expect(joinLoadedEvents(moved, earlier, "sbx-a")).toEqual({
      rows: moved.events,
      hasMore: true,
      cut: true,
    });
    expect(joinLoadedEvents(head, earlier, "sbx-b")).toEqual({
      rows: head.events,
      hasMore: true,
      cut: false,
    });
  });

  it("adds a page past the last row once, whatever it repeats", () => {
    const loaded = openedOn(page(9, 4, true), "sbx-a");
    const next = withEarlierPage(
      joinLoadedEvents(page(9, 4, true), loaded, "sbx-a"),
      loaded,
      page(4, 2, true),
      "sbx-a",
    );
    expect(ids(next.rows)).toEqual(ids(events(9, 2)));
    expect(next.hasMore).toBe(true);
  });
});

// Render's `lC(50)`: each page that lands raises the list's count to its
// length, and each live event cuts a longer list to it, dropping the oldest
// and setting hasMore, unless no live event came since the page landed; the
// page that lands next after a cut leaves the count where it is.
describe("the drawer's list cap (w8-routine/519)", () => {
  const first = page(100, 51, true);
  const opened = openedOn(first, "sbx-a");
  const twoPages = withEarlierPage(
    joinLoadedEvents(first, opened, "sbx-a"),
    opened,
    page(50, 1, false),
    "sbx-a",
  );

  it("keeps as many events as it loaded as newer ones arrive, the oldest dropped", () => {
    expect(twoPages.most).toBe(100);
    const loaded = joinLoadedEvents(first, twoPages, "sbx-a");
    expect(ids(loaded.rows)).toEqual(ids(events(100, 1)));
    expect(loaded).toMatchObject({ hasMore: false, cut: false });

    const newer = joinLoadedEvents(page(102, 53, true), twoPages, "sbx-a");
    expect(ids(newer.rows)).toEqual(ids(events(102, 3)));
    expect(newer).toMatchObject({ hasMore: true, cut: true });
  });

  it("raises no count with the page that lands next after a cut, and raises it with the one after", () => {
    const newest = page(102, 53, true);
    const cut = joinLoadedEvents(newest, twoPages, "sbx-a");
    const refilled = withEarlierPage(cut, twoPages, page(2, 1, false), "sbx-a");
    expect(refilled.most).toBe(100);
    // No live event since: the list keeps all 102 rows.
    const kept = joinLoadedEvents(newest, refilled, "sbx-a");
    expect(ids(kept.rows)).toEqual(ids(events(102, 1)));
    expect(kept).toMatchObject({ hasMore: false, cut: false });
    // A changed event is a live event too: a command that finished.
    const changed = {
      ...newest,
      events: [{ ...event(102) }, ...newest.events.slice(1)],
    };
    const recut = joinLoadedEvents(changed, refilled, "sbx-a");
    expect(ids(recut.rows)).toEqual(ids(events(102, 3)));
    expect(recut).toMatchObject({ hasMore: true, cut: true });

    // A page that lands with no cut since the last one raises the count.
    const third = withEarlierPage(kept, refilled, page(0, -49, true), "sbx-a");
    expect(third.most).toBe(152);
  });

  it("keeps the newest 50 of the page it opened on, and the page after a cut leaves that count", () => {
    // A newer event before any earlier page landed cuts the first page.
    const newest = page(101, 52, true);
    const cut = joinLoadedEvents(newest, opened, "sbx-a");
    expect(ids(cut.rows)).toEqual(ids(events(101, 52)));
    expect(cut).toMatchObject({ hasMore: true, cut: true });
    const loaded = withEarlierPage(cut, opened, page(51, 2, true), "sbx-a");
    expect(loaded.most).toBe(50);
    expect(joinLoadedEvents(newest, loaded, "sbx-a").rows).toHaveLength(100);
    const next = joinLoadedEvents(page(102, 53, true), loaded, "sbx-a");
    expect(ids(next.rows)).toEqual(ids(events(102, 53)));
    expect(next).toMatchObject({ hasMore: true, cut: true });
  });

  it("lets a short list grow to 50 events before it cuts, and cuts none of an empty one", () => {
    const short = openedOn(page(30, 1, false), "sbx-a");
    const full = joinLoadedEvents(page(50, 1, false), short, "sbx-a");
    expect(full.rows).toHaveLength(50);
    expect(full).toMatchObject({ hasMore: false, cut: false });
    const over = joinLoadedEvents(page(51, 2, true), short, "sbx-a");
    expect(ids(over.rows)).toEqual(ids(events(51, 2)));
    expect(over).toMatchObject({ hasMore: true, cut: true });

    const empty = openedOn({ events: [], hasMore: false }, "sbx-a");
    expect(joinLoadedEvents(page(3, 1, false), empty, "sbx-a")).toEqual({
      rows: events(3, 1),
      hasMore: false,
      cut: false,
    });
  });
});
