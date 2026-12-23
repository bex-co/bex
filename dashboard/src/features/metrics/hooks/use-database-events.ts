import { useApolloClient } from "@apollo/client/react";
import {
  DatabaseEventsDocument,
  type DatabaseEventsQuery,
} from "@/graphql/definitions";
import { useSlidingEvents } from "@/features/metrics/hooks/use-sliding-events";
import type { EventsRead } from "@/features/metrics/lib/sliding-events";

export type DatabaseEventView =
  DatabaseEventsQuery["databaseEvents"]["events"][number] & { id: string };

/** bex-api's page size, its cap: Render's dashboard asks 500 at a time. */
const PAGE_SIZE = 100;

/**
 * A Postgres's events in a window, for its Metrics charts' markers
 * (w37/m969) and its event timeline (w37/m1007), read as Render's page reads
 * databaseEvents: newest first, of the types `include` names (every type
 * while it is undefined), each page after the first passing the last one's
 * cursor as `before`, until nothing is left or MAX_EVENT_TIMELINE_EVENTS are
 * loaded, and from its newest event on each refresh of a live range
 * (`slidingEvents`). A cursor repeats the events of its instant. A changed
 * range or `include` is a new read.
 */
export function useDatabaseEvents(
  databaseId: string,
  {
    startTime,
    endTime,
    windowKey,
    include,
    skip = false,
  }: {
    startTime: string;
    endTime: string;
    /** `useLiveRange`'s: what the window is, whichever moment it slid to. */
    windowKey: string;
    include?: readonly string[];
    skip?: boolean;
  },
): EventsRead<DatabaseEventView> {
  const client = useApolloClient();
  return useSlidingEvents(
    skip ? undefined : JSON.stringify([databaseId, windowKey, include]),
    { startTime, endTime },
    async (window, cursor) => {
      const { data } = await client.query({
        query: DatabaseEventsDocument,
        variables: {
          databaseId,
          after: window.startTime,
          before: cursor ?? window.endTime,
          limit: PAGE_SIZE,
          include: include ? [...include] : undefined,
        },
        fetchPolicy: "no-cache",
        errorPolicy: "none",
      });
      const page = data?.databaseEvents;
      return {
        events: (page?.events ?? []).filter(
          (event): event is DatabaseEventView => !!event.id,
        ),
        cursor: page?.hasMore ? (page.cursor ?? undefined) : undefined,
      };
    },
  );
}
