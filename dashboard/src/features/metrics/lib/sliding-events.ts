import { isTransientReadError } from "@/common/lib/resource-read-state";

/**
 * How many events Render's Metrics event timeline loads at most (`Ae` in
 * `events-loaded-tracking-*.js`, shared by services and datastores).
 */
export const MAX_EVENT_TIMELINE_EVENTS = 2000;

/**
 * How far before its newest event a tick reads. An event can be recorded a
 * little after it happened, so a read from the newest one alone would miss it.
 */
export const EVENT_OVERLAP_MS = 5 * 60 * 1000;

/** Every this many ticks reads the whole window, for events recorded later
 *  than the overlap reaches and rows that changed or went. */
export const FULL_READ_EVERY = 10;

export interface EventWindow {
  startTime: string;
  endTime: string;
}

interface TimedEvent {
  id: string;
  timestamp?: string | null;
}

/** One page of a window's events, newest first. */
export interface EventPage<E> {
  events: E[];
  /** Where the next, older page starts; absent on the last one. */
  cursor?: string;
}

export interface EventsRead<E> {
  /** Newest first, at most MAX_EVENT_TIMELINE_EVENTS. */
  events: E[];
  /** The first page is still on its way, with nothing read yet. */
  loading: boolean;
  /**
   * Every page the read will take is in, and the last read did not fail. A
   * link's selected event that none of the events has is dropped only then.
   */
  settled: boolean;
  /**
   * Epoch ms of the oldest event loaded while older ones are left unread
   * (Render's `eventsLoadedFrom`). Undefined once the window is read to its
   * start.
   */
  loadedFrom?: number;
  /** Why the last read failed; `events` are then the ones it had. */
  error?: unknown;
}

export const NO_EVENTS_YET: EventsRead<never> = {
  events: [],
  loading: true,
  settled: false,
};

function timeOf(event: TimedEvent | undefined): number {
  return Date.parse(event?.timestamp ?? "");
}

/**
 * The events of one selection (a resource and its picked types) while its
 * window slides (w39/m2). The first window is read page by page. After it,
 * each `slide` reads from the newest event less EVENT_OVERLAP_MS, merges by id
 * and drops what left the window, so a busy service's tick costs one request
 * and not one per hundred events; every FULL_READ_EVERY-th reads the window
 * whole, behind the events shown. A read that fails keeps the events, unless
 * access is refused. The answers stay out of the Apollo cache: a past window
 * is never read again.
 */
export function slidingEvents<E extends TimedEvent>(
  readPage: (window: EventWindow, cursor?: string) => Promise<EventPage<E>>,
  publish: (read: EventsRead<E>) => void,
): { slide: (window: EventWindow) => void; stop: () => void } {
  let events: E[] = [];
  // Older events are left unread, in the window or past the cap.
  let more = false;
  // Ticks since the window was last read whole; undefined until it was.
  let ticks: number | undefined;
  let wanted: EventWindow | undefined;
  let running = false;
  let stopped = false;

  const answer = (state: Partial<EventsRead<E>>) => {
    if (stopped) return;
    const oldest = timeOf(events.at(-1));
    publish({
      events,
      loading: false,
      settled: true,
      loadedFrom: more && Number.isFinite(oldest) ? oldest : undefined,
      ...state,
    });
  };

  /** Reads a window's pages, newest first, up to the cap. */
  const readAll = async (
    window: EventWindow,
    onPage?: (read: E[]) => void,
  ): Promise<{ read: E[]; more: boolean }> => {
    const byId = new Map<string, E>();
    let cursor: string | undefined;
    for (;;) {
      const page = await readPage(window, cursor);
      const before = byId.size;
      for (const event of page.events) byId.set(event.id, event);
      const read = [...byId.values()];
      // A page that adds nothing would be asked for again forever.
      const next = byId.size > before ? page.cursor : undefined;
      if (stopped || !next || read.length >= MAX_EVENT_TIMELINE_EVENTS) {
        return {
          read: read.slice(0, MAX_EVENT_TIMELINE_EVENTS),
          more: !!next || read.length > MAX_EVENT_TIMELINE_EVENTS,
        };
      }
      cursor = next;
      onPage?.(read);
    }
  };

  const readWhole = async (window: EventWindow) => {
    const first = events.length === 0 && ticks === undefined;
    const whole = await readAll(
      window,
      // Only a first read shows its pages as they land: a later one would
      // shrink the list to its first page and grow it again.
      first
        ? (read) => {
            events = read;
            more = true;
            answer({ settled: false });
          }
        : undefined,
    );
    events = whole.read;
    more = whole.more;
    ticks = 0;
  };

  const readNewest = async (window: EventWindow) => {
    const start = Date.parse(window.startTime);
    const newest = timeOf(events[0]);
    const from = Number.isFinite(newest)
      ? Math.max(start, newest - EVENT_OVERLAP_MS)
      : start;
    const head = await readAll({
      startTime: new Date(from).toISOString(),
      endTime: window.endTime,
    });
    const byId = new Map(events.map((event) => [event.id, event]));
    for (const event of head.read) byId.set(event.id, event);
    const merged = [...byId.values()]
      .filter((event) => !(timeOf(event) < start))
      .sort((a, b) => timeOf(b) - timeOf(a));
    events = merged.slice(0, MAX_EVENT_TIMELINE_EVENTS);
    more ||= head.more || merged.length > MAX_EVENT_TIMELINE_EVENTS;
  };

  const run = async () => {
    running = true;
    let done: EventWindow | undefined;
    // A tick that lands during a read is read after it, so a slow read is
    // never thrown away for the next one.
    while (!stopped && wanted && done !== wanted) {
      done = wanted;
      try {
        if (ticks === undefined || ticks + 1 >= FULL_READ_EVERY) {
          await readWhole(done);
        } else {
          await readNewest(done);
          ticks++;
        }
        answer({});
      } catch (error) {
        if (!isTransientReadError(error)) {
          events = [];
          more = false;
          ticks = undefined;
        }
        answer({ settled: false, error });
      }
    }
    running = false;
  };

  return {
    slide(window) {
      wanted = window;
      if (!running) void run();
    },
    stop() {
      stopped = true;
    },
  };
}
