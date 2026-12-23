import { useEffect, useRef, useState } from "react";
import {
  NO_EVENTS_YET,
  slidingEvents,
  type EventPage,
  type EventWindow,
  type EventsRead,
} from "@/features/metrics/lib/sliding-events";

const NOTHING_READ: EventsRead<never> = {
  events: [],
  loading: false,
  settled: true,
};

/**
 * `slidingEvents` for a component: one feed per `selection`, which names the
 * resource and the picked types, sliding as the window's bounds move. Another
 * selection starts with nothing. A window that is a new range rather than a
 * tick belongs in `selection` too (`useLiveRange`'s `windowKey`). An undefined
 * `selection` reads nothing.
 */
export function useSlidingEvents<
  E extends { id: string; timestamp?: string | null },
>(
  selection: string | undefined,
  { startTime, endTime }: EventWindow,
  readPage: (window: EventWindow, cursor?: string) => Promise<EventPage<E>>,
): EventsRead<E> {
  const [state, setState] = useState<{
    selection: string;
    read: EventsRead<E>;
  }>();
  const feed = useRef<ReturnType<typeof slidingEvents>>(undefined);
  // The selection names everything the reader closes over.
  const readPageRef = useRef(readPage);
  useEffect(() => {
    readPageRef.current = readPage;
  });

  useEffect(() => {
    if (selection === undefined) return;
    const started = slidingEvents<E>(readPageRef.current, (read) =>
      setState({ selection, read }),
    );
    feed.current = started;
    return () => {
      started.stop();
      feed.current = undefined;
    };
  }, [selection]);
  useEffect(() => {
    feed.current?.slide({ startTime, endTime });
  }, [selection, startTime, endTime]);

  if (selection === undefined) return NOTHING_READ;
  return state?.selection === selection ? state.read : NO_EVENTS_YET;
}
