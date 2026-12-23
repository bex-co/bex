import { describe, expect, it } from "vitest";
import {
  EVENT_OVERLAP_MS,
  FULL_READ_EVERY,
  MAX_EVENT_TIMELINE_EVENTS,
  slidingEvents,
  type EventWindow,
  type EventsRead,
} from "../sliding-events";
import { codedGraphQLError } from "@/test/mocks/apollo";

interface Event {
  id: string;
  timestamp: string;
}

const NOW = Date.parse("2026-12-22T12:00:00Z");
const SECOND = 1000;
const MINUTE = 60 * SECOND;
const TICK = 15 * SECOND;
const HOUR = 60 * MINUTE;
const PAGE = 100;

const event = (id: string, at: number): Event => ({
  id,
  timestamp: new Date(at).toISOString(),
});
const windowAt = (end: number): EventWindow => ({
  startTime: new Date(end - HOUR).toISOString(),
  endTime: new Date(end).toISOString(),
});
const ids = (read: EventsRead<Event>) => read.events.map((e) => e.id);
const settle = () => new Promise((resolve) => setTimeout(resolve));

/** A feed over `rows`, a server that pages them newest first. */
function feed(rows: Event[]) {
  const requests: { window: EventWindow; cursor?: string }[] = [];
  const reads: EventsRead<Event>[] = [];
  const server = { failure: undefined as Error | undefined };
  const { slide, stop } = slidingEvents<Event>(
    async (window, cursor) => {
      requests.push({ window, cursor });
      if (server.failure) throw server.failure;
      const matching = rows
        .filter(
          (row) =>
            Date.parse(row.timestamp) >= Date.parse(window.startTime) &&
            Date.parse(row.timestamp) <= Date.parse(window.endTime),
        )
        .sort((a, b) => Date.parse(b.timestamp) - Date.parse(a.timestamp));
      const from = cursor
        ? matching.findIndex((row) => row.id === cursor) + 1
        : 0;
      const events = matching.slice(from, from + PAGE);
      return {
        events,
        cursor: events.length < PAGE ? undefined : events.at(-1)!.id,
      };
    },
    (read) => reads.push(read),
  );
  let end = NOW;
  return {
    requests,
    reads,
    server,
    stop,
    slide,
    last: () => reads.at(-1)!,
    async open() {
      slide(windowAt(end));
      await settle();
    },
    /** One tick; answers the requests it sent. */
    async tick(by = TICK) {
      const sent = requests.length;
      end += by;
      slide(windowAt(end));
      await settle();
      return requests.slice(sent);
    },
  };
}

/** `count` events, `apart` from each other, the newest a minute before NOW. */
const events = (count: number, apart = SECOND) =>
  Array.from({ length: count }, (_, i) =>
    event(`evt-${i}`, NOW - MINUTE - i * apart),
  );

describe("slidingEvents", () => {
  it("reads a first window page by page, showing each page as it lands", async () => {
    const f = feed(events(250));
    await f.open();
    expect(f.requests).toHaveLength(3);
    expect(f.reads.map((r) => [r.events.length, r.settled])).toEqual([
      [100, false],
      [200, false],
      [250, true],
    ]);
    expect(f.reads[0].loadedFrom).toBe(NOW - MINUTE - 99 * SECOND);
    expect(f.last().loadedFrom).toBeUndefined();
  });

  it("sends one request a tick with 450 events loaded, from the newest less the overlap", async () => {
    // Four seconds apart, so the overlap holds less than a page.
    const f = feed(events(450, 4 * SECOND));
    await f.open();
    expect(f.requests).toHaveLength(5);
    const sent = await f.tick();
    expect(sent).toHaveLength(1);
    expect(sent[0].window).toEqual({
      startTime: new Date(NOW - MINUTE - EVENT_OVERLAP_MS).toISOString(),
      endTime: new Date(NOW + TICK).toISOString(),
    });
    expect(f.last().events).toHaveLength(450);
    expect(f.last().settled).toBe(true);
  });

  it("adds new and slightly late events at once, and an older late one by the next full read", async () => {
    const rows = [event("base", NOW - 10 * MINUTE)];
    const f = feed(rows);
    await f.open();
    rows.push(
      event("new", NOW + SECOND),
      event("late", NOW - 14 * MINUTE),
      event("very-late", NOW - 40 * MINUTE),
    );
    await f.tick();
    expect(ids(f.last())).toEqual(["new", "base", "late"]);
    for (let i = 2; i < FULL_READ_EVERY; i++) await f.tick();
    expect(ids(f.last())).not.toContain("very-late");
    await f.tick();
    expect(ids(f.last())).toEqual(["new", "base", "late", "very-late"]);
  });

  it("drops the events that left the window, and an event a full read no longer has", async () => {
    const rows = [
      event("kept", NOW - MINUTE),
      event("deleted", NOW - 30 * MINUTE),
      event("expiring", NOW - HOUR + 5 * SECOND),
    ];
    const f = feed(rows);
    await f.open();
    expect(ids(f.last())).toEqual(["kept", "deleted", "expiring"]);
    rows.splice(1, 1);
    await f.tick();
    expect(ids(f.last())).toEqual(["kept", "deleted"]);
    for (let i = 1; i < FULL_READ_EVERY; i++) await f.tick();
    expect(ids(f.last())).toEqual(["kept"]);
  });

  it("never shows a full read behind the events until it is whole", async () => {
    const f = feed(events(250));
    await f.open();
    f.reads.length = 0;
    for (let i = 0; i < FULL_READ_EVERY; i++) await f.tick();
    expect(f.reads).toHaveLength(FULL_READ_EVERY);
    expect(f.reads.every((r) => r.events.length === 250 && r.settled)).toBe(
      true,
    );
  });

  it("stops at Render's 2,000 events and says where they start, on ticks too", async () => {
    const rows = Array.from({ length: 2100 }, (_, i) =>
      event(`evt-${i}`, NOW - i * SECOND),
    );
    const f = feed(rows);
    await f.open();
    expect(f.requests).toHaveLength(20);
    expect(f.last().events).toHaveLength(MAX_EVENT_TIMELINE_EVENTS);
    expect(f.last().loadedFrom).toBe(NOW - 1999 * SECOND);
    expect(f.last().settled).toBe(true);
    rows.push(event("new", NOW + SECOND));
    await f.tick();
    expect(f.last().events).toHaveLength(MAX_EVENT_TIMELINE_EVENTS);
    expect(f.last().events[0].id).toBe("new");
    expect(f.last().loadedFrom).toBe(NOW - 1998 * SECOND);
  });

  it("keeps the events through a failed tick and catches up from the newest it has", async () => {
    const rows = [event("base", NOW - MINUTE)];
    const f = feed(rows);
    await f.open();
    f.server.failure = new Error("offline");
    rows.push(event("missed", NOW + SECOND));
    await f.tick();
    expect(f.last()).toMatchObject({
      error: f.server.failure,
      settled: false,
      loading: false,
    });
    expect(ids(f.last())).toEqual(["base"]);
    f.server.failure = undefined;
    await f.tick(20 * MINUTE);
    expect(ids(f.last())).toEqual(["missed", "base"]);
    expect(f.last().error).toBeUndefined();
  });

  it("drops the events once access is refused", async () => {
    const f = feed([event("base", NOW - MINUTE)]);
    await f.open();
    f.server.failure = codedGraphQLError("FORBIDDEN");
    await f.tick();
    expect(f.last().events).toEqual([]);
    expect(f.last().error).toBe(f.server.failure);
  });

  it("reads a tick that lands mid-read after it, once, for the latest window", async () => {
    const f = feed(events(150, 4 * SECOND));
    f.slide(windowAt(NOW));
    f.slide(windowAt(NOW + TICK));
    f.slide(windowAt(NOW + 2 * TICK));
    await settle();
    // Two pages of the first window, then one of the latest.
    expect(f.requests.map((r) => r.window.endTime)).toEqual([
      new Date(NOW).toISOString(),
      new Date(NOW).toISOString(),
      new Date(NOW + 2 * TICK).toISOString(),
    ]);
  });

  it("ends a read on a page that adds no event, and says nothing once stopped", async () => {
    const repeated = event("evt-1", NOW - MINUTE);
    const reads: EventsRead<Event>[] = [];
    let requests = 0;
    const { slide, stop } = slidingEvents<Event>(
      async () => {
        requests++;
        return { events: [repeated], cursor: "same" };
      },
      (read) => reads.push(read),
    );
    slide(windowAt(NOW));
    await settle();
    expect(requests).toBe(2);
    expect(ids(reads.at(-1)!)).toEqual(["evt-1"]);
    const shown = reads.length;
    slide(windowAt(NOW + TICK));
    stop();
    await settle();
    expect(reads).toHaveLength(shown);
  });
});
