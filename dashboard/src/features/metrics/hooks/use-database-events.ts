import { useEffect, useMemo, useRef } from "react";
import { useQuery } from "@apollo/client/react";
import {
  DatabaseEventsDocument,
  type DatabaseEventsQuery,
} from "@/graphql/definitions";
import { MAX_EVENT_TIMELINE_EVENTS } from "@/features/metrics/components/event-timeline-panel";

export type DatabaseEventView =
  DatabaseEventsQuery["databaseEvents"]["events"][number] & { id: string };

/** bex-api's page size, its cap: Render's dashboard asks 500 at a time. */
const PAGE_SIZE = 100;

/** useDatabaseEvents' answer. */
export interface DatabaseEventsRead {
  events: DatabaseEventView[];
  /** The first page is still on its way, with nothing read yet. */
  loading: boolean;
  /**
   * Every page the read will take is in: no page is on its way or left to
   * ask for, and the read did not fail. A link's selected event that none of
   * the events has is dropped only then.
   */
  settled: boolean;
  /**
   * Epoch ms of the oldest event loaded while older ones are left unread
   * (Render's `eventsLoadedFrom`): the 2,000-event cap stopped the read, or a
   * page is still on its way. Undefined once the window is read to its start.
   */
  loadedFrom?: number;
}

/**
 * A Postgres's events in a window, for its Metrics charts' markers
 * (w37/m969) and its event timeline (w37/m1007), read as Render's page reads
 * databaseEvents: newest first, of the types `include` names (every type
 * while it is undefined), each page after the first passing the last one's
 * cursor as `before`, until nothing is left or MAX_EVENT_TIMELINE_EVENTS are
 * loaded. A cursor repeats the events of its instant, so each page keeps only
 * the ids it adds, and one that adds none ends the read. A changed window or
 * `include` is a new read.
 */
export function useDatabaseEvents(
  databaseId: string,
  {
    startTime,
    endTime,
    include,
    skip = false,
  }: {
    startTime: string;
    endTime: string;
    include?: readonly string[];
    skip?: boolean;
  },
): DatabaseEventsRead {
  const { data, loading, error, fetchMore } = useQuery(DatabaseEventsDocument, {
    variables: {
      databaseId,
      after: startTime,
      before: endTime,
      limit: PAGE_SIZE,
      include: include ? [...include] : undefined,
    },
    skip,
    fetchPolicy: "cache-and-network",
    errorPolicy: "all",
  });
  const page = skip ? undefined : data?.databaseEvents;
  const events = useMemo(
    () =>
      (page?.events ?? []).filter(
        (event): event is DatabaseEventView => !!event.id,
      ),
    [page],
  );

  // A page in flight for a window or pick the panel has left is dropped.
  const request = [databaseId, startTime, endTime, ...(include ?? ["*"])].join(
    "\u0000",
  );
  const requestRef = useRef(request);
  useEffect(() => {
    requestRef.current = request;
  }, [request]);

  const more = !skip && !!page?.hasMore && !!page.cursor;
  const cursor =
    !loading && more && events.length < MAX_EVENT_TIMELINE_EVENTS
      ? (page?.cursor ?? undefined)
      : undefined;
  useEffect(() => {
    if (!cursor) return;
    const asked = request;
    void fetchMore({
      variables: { before: cursor },
      updateQuery(previous, { fetchMoreResult }) {
        if (requestRef.current !== asked) return previous;
        const seen = new Set(previous.databaseEvents.events.map((e) => e.id));
        const added = fetchMoreResult.databaseEvents.events.filter(
          (e) => !seen.has(e.id),
        );
        return {
          databaseEvents: {
            ...fetchMoreResult.databaseEvents,
            events: [...previous.databaseEvents.events, ...added],
            hasMore: added.length > 0 && fetchMoreResult.databaseEvents.hasMore,
          },
        };
      },
    }).catch(() => {
      // The markers keep the pages already read; the next window reads anew.
    });
  }, [cursor, fetchMore, request]);

  const oldest = Date.parse(events.at(-1)?.timestamp ?? "");
  return {
    events,
    loading: !skip && loading && !page,
    settled: skip || (!loading && !cursor && !error && !!page),
    loadedFrom: more && Number.isFinite(oldest) ? oldest : undefined,
  };
}
