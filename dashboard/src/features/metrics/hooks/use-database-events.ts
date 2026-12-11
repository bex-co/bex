import { useEffect, useMemo, useRef } from "react";
import { useQuery } from "@apollo/client/react";
import {
  DatabaseEventsDocument,
  type DatabaseEventsQuery,
} from "@/graphql/definitions";

export type DatabaseEventView =
  DatabaseEventsQuery["databaseEvents"]["events"][number] & { id: string };

/** bex-api's page size, its cap: Render's dashboard asks 500 at a time. */
const PAGE_SIZE = 100;

/** How many events Render's database Metrics page loads at most. */
const MAX_DATABASE_EVENTS = 2000;

/**
 * A Postgres's events in a window, for its Metrics charts' markers
 * (w37/m969), read as Render's page reads databaseEvents: newest first, each
 * page after the first passing the last one's cursor as `before`, until
 * nothing is left or MAX_DATABASE_EVENTS are loaded. A cursor repeats the
 * events of its instant, so each page keeps only the ids it adds, and one that
 * adds none ends the read.
 */
export function useDatabaseEvents(
  databaseId: string,
  {
    startTime,
    endTime,
    skip = false,
  }: { startTime: string; endTime: string; skip?: boolean },
): { events: DatabaseEventView[] } {
  const { data, loading, fetchMore } = useQuery(DatabaseEventsDocument, {
    variables: {
      databaseId,
      after: startTime,
      before: endTime,
      limit: PAGE_SIZE,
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

  // A page in flight for a window the panel has left is dropped.
  const request = `${databaseId}\u0000${startTime}\u0000${endTime}`;
  const requestRef = useRef(request);
  useEffect(() => {
    requestRef.current = request;
  }, [request]);

  const cursor =
    !loading && page?.hasMore && events.length < MAX_DATABASE_EVENTS
      ? (page.cursor ?? undefined)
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

  return { events };
}
