import { useApolloClient } from "@apollo/client/react";
import { ServiceEventsDocument } from "@/graphql/definitions";
import {
  eventViews,
  type ServiceEventView,
} from "@/features/events/hooks/use-service-events";
import { useSlidingEvents } from "@/features/metrics/hooks/use-sliding-events";
import type { EventsRead } from "@/features/metrics/lib/sliding-events";

/** bex-api's page size, its cap. */
const PAGE_SIZE = 100;

/**
 * A service's events in a Metrics window, up to MAX_EVENT_TIMELINE_EVENTS, for
 * its charts' markers and its event timeline: kept while a live window slides,
 * each tick reading only the recent ones (`slidingEvents`, w39/m2). The Events
 * tab reads `useServiceEvents`.
 */
export function useServiceWindowEvents(
  serviceId: string,
  {
    startTime,
    endTime,
    windowKey,
    type,
    skip = false,
  }: {
    startTime: string;
    endTime: string;
    /** `useLiveRange`'s: what the window is, whichever moment it slid to. */
    windowKey: string;
    /** Comma-separated bex event types to request (GraphQL `type` filter). */
    type?: string;
    /** Read nothing (no event type is picked). */
    skip?: boolean;
  },
): EventsRead<ServiceEventView> {
  const client = useApolloClient();
  return useSlidingEvents(
    skip ? undefined : JSON.stringify([serviceId, windowKey, type]),
    { startTime, endTime },
    async (window, cursor) => {
      const { data } = await client.query({
        query: ServiceEventsDocument,
        variables: {
          serviceId,
          ...(type ? { type } : {}),
          ...window,
          limit: PAGE_SIZE,
          cursor,
        },
        fetchPolicy: "no-cache",
        errorPolicy: "none",
      });
      const events = eventViews(data?.serviceEvents);
      return {
        events,
        cursor:
          events.length < PAGE_SIZE
            ? undefined
            : (events.at(-1)?.cursor ?? undefined),
      };
    },
  );
}
