import {
  useCallback,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import { useQuery } from "@apollo/client/react";
import {
  RESOURCE_POLL_INTERVAL_MS,
  skipPollWhenHidden,
} from "@/common/lib/polling";
import {
  ServiceEventsDocument,
  type ServiceEventsQuery,
} from "@/graphql/definitions";

export type ServiceEventView = NonNullable<
  NonNullable<ServiceEventsQuery["serviceEvents"]>[number]
> & { id: string };

export interface UseServiceEventsResult {
  events: ServiceEventView[];
  loading: boolean;
  loadingMore: boolean;
  hasMore: boolean;
  /**
   * True once every page this read will take is in (exhausted or capped at
   * `maxEvents`) and the read did not fail.
   */
  settled: boolean;
  /**
   * Epoch ms of the oldest loaded event while older events inside the window
   * remain unread (Render's `eventsLoadedFrom`). Undefined once the window is
   * read to its start.
   */
  loadedFrom?: number;
  error: Error | undefined;
  refetch: () => Promise<unknown>;
  loadMore: () => Promise<void>;
}

export interface UseServiceEventsOptions {
  limit: number;
  startTime: string;
  endTime: string;
  /** Comma-separated bex event types to request (GraphQL `type` filter). */
  type?: string;
  /** Skip the read altogether (e.g. when no event type is picked). */
  skip?: boolean;
  /**
   * Continue into fixed-width windows before startTime after cursor pages in
   * the current window are exhausted. The lower bound is normally the
   * service's creation time.
   */
  historyStartTime?: string;
  windowHours?: number;
  /** Fetch every cursor page in the selected window (used by chart markers). */
  autoPaginate?: boolean;
  /** Cap auto-pagination at this many newest events (Metrics uses 2,000). */
  maxEvents?: number;
  /** Refresh the bounded current head, retaining loaded historical pages. */
  live?: boolean;
}

interface PageState {
  startTime: string;
  endTime: string;
  cursor?: string;
  exhausted: boolean;
}

const DEFAULT_WINDOW_HOURS = 720;

function eventViews(
  events: ServiceEventsQuery["serviceEvents"] | undefined,
): ServiceEventView[] {
  return (events ?? []).filter(
    (event): event is ServiceEventView => event != null && !!event.id,
  );
}

function mergeEvents(
  current: ServiceEventsQuery["serviceEvents"],
  next: ServiceEventsQuery["serviceEvents"],
): ServiceEventsQuery["serviceEvents"] {
  const byId = new Map<string, ServiceEventView>();
  for (const event of eventViews(current)) byId.set(event.id, event);
  for (const event of eventViews(next)) byId.set(event.id, event);
  return [...byId.values()].sort(
    (a, b) =>
      (validTime(b.timestamp ?? undefined) ?? 0) -
      (validTime(a.timestamp ?? undefined) ?? 0),
  );
}

function validTime(value: string | undefined): number | null {
  const parsed = Date.parse(value ?? "");
  return Number.isFinite(parsed) ? parsed : null;
}

/** Shared explicit-range service-event read for Events and Metrics. */
export function useServiceEvents(
  serviceId: string,
  options: UseServiceEventsOptions,
): UseServiceEventsResult {
  const {
    limit,
    startTime,
    endTime,
    type,
    skip = false,
    historyStartTime,
    windowHours = DEFAULT_WINDOW_HOURS,
    autoPaginate = false,
    maxEvents,
    live = false,
  } = options;
  const variables = useMemo(
    () => ({
      serviceId,
      ...(type ? { type } : {}),
      startTime,
      endTime,
      limit,
    }),
    [serviceId, type, startTime, endTime, limit],
  );
  const { data, loading, error, refetch, fetchMore } = useQuery(
    ServiceEventsDocument,
    {
      variables,
      skip,
      fetchPolicy: "cache-and-network",
      notifyOnNetworkStatusChange: true,
      errorPolicy: "all",
    },
  );
  const pageRef = useRef<PageState | null>(null);
  const requestKey = `${live}\u0000${skip}\u0000${serviceId}\u0000${type ?? ""}\u0000${startTime}\u0000${endTime}\u0000${limit}\u0000${maxEvents ?? ""}`;
  const requestKeyRef = useRef(requestKey);
  const generationRef = useRef(0);
  const historyStartRef = useRef(historyStartTime);
  const mountedRef = useRef(true);
  const loadingMoreRef = useRef(false);
  const refreshingRef = useRef(false);
  const eventsRef = useRef(data?.serviceEvents);
  const [readError, setReadError] = useState<Error>();

  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
    };
  }, []);
  const [loadingMore, setLoadingMore] = useState(false);
  const [hasMore, setHasMore] = useState(false);
  const [initializedKey, setInitializedKey] = useState("");

  // A new request starts with no error, no older-page affordance and nothing
  // loading; reset while rendering so the old request's state never paints.
  const [stateKey, setStateKey] = useState(requestKey);
  if (stateKey !== requestKey) {
    setStateKey(requestKey);
    setLoadingMore(false);
    setHasMore(false);
    setInitializedKey("");
    setReadError(undefined);
  }

  // Layout effects so every passive effect, timer tick and handler after this
  // commit reads the committed request — and pages or heads still in flight
  // for a previous one are orphaned before anything can act on them.
  useLayoutEffect(() => {
    eventsRef.current = data?.serviceEvents;
    historyStartRef.current = historyStartTime;
  }, [data, historyStartTime]);
  useLayoutEffect(() => {
    if (requestKeyRef.current === requestKey) return;
    requestKeyRef.current = requestKey;
    generationRef.current++;
    pageRef.current = null;
    loadingMoreRef.current = false;
    refreshingRef.current = false;
  }, [requestKey]);

  const canEnterEarlierWindow = useCallback((page: PageState): boolean => {
    const floor = validTime(historyStartRef.current);
    const currentStart = validTime(page.startTime);
    return floor !== null && currentStart !== null && currentStart > floor;
  }, []);

  useEffect(() => {
    if (skip || !data || pageRef.current) return;
    const page = eventViews(data.serviceEvents);
    const state = {
      startTime,
      endTime,
      cursor: page.at(-1)?.cursor ?? undefined,
      exhausted: page.length < limit,
    };
    pageRef.current = state;
    setHasMore(!state.exhausted || canEnterEarlierWindow(state));
    setInitializedKey(requestKey);
  }, [
    canEnterEarlierWindow,
    data,
    endTime,
    limit,
    requestKey,
    skip,
    startTime,
  ]);

  useEffect(() => {
    const page = pageRef.current;
    if (skip || !page) return;
    setHasMore(!page.exhausted || canEnterEarlierWindow(page));
  }, [canEnterEarlierWindow, historyStartTime, skip]);

  const loadMore = useCallback(async () => {
    if (skip || loadingMoreRef.current) return;
    let page = pageRef.current;
    if (!page) return;

    if (page.exhausted) {
      const floor = validTime(historyStartRef.current);
      const priorEnd = validTime(page.startTime);
      if (floor === null || priorEnd === null || priorEnd <= floor) {
        setHasMore(false);
        return;
      }
      const priorStart = Math.max(
        floor,
        priorEnd - windowHours * 60 * 60 * 1000,
      );
      page = {
        startTime: new Date(priorStart).toISOString(),
        endTime: new Date(priorEnd).toISOString(),
        exhausted: false,
      };
      pageRef.current = page;
    }

    const generation = generationRef.current;
    const isCurrent = () =>
      mountedRef.current &&
      requestKeyRef.current === requestKey &&
      generationRef.current === generation;
    loadingMoreRef.current = true;
    setLoadingMore(true);
    setReadError(undefined);
    try {
      const result = await fetchMore({
        variables: {
          serviceId,
          ...(type ? { type } : {}),
          startTime: page.startTime,
          endTime: page.endTime,
          cursor: page.cursor,
          limit,
        },
        updateQuery(previous, { fetchMoreResult }) {
          if (!isCurrent()) return previous;
          return {
            ...previous,
            serviceEvents: mergeEvents(
              previous.serviceEvents,
              fetchMoreResult.serviceEvents,
            ),
          };
        },
      });
      if (!isCurrent()) return;
      if (result.error) throw result.error;
      const next = eventViews(result.data?.serviceEvents);
      const current = pageRef.current;
      if (!current) return;
      current.cursor = next.at(-1)?.cursor ?? current.cursor;
      current.exhausted = next.length < limit;
      setHasMore(!current.exhausted || canEnterEarlierWindow(current));
    } catch (cause) {
      if (isCurrent())
        setReadError(cause instanceof Error ? cause : new Error(String(cause)));
    } finally {
      if (isCurrent()) {
        loadingMoreRef.current = false;
        setLoadingMore(false);
      }
    }
  }, [
    canEnterEarlierWindow,
    fetchMore,
    limit,
    requestKey,
    serviceId,
    skip,
    type,
    windowHours,
  ]);

  const rawEvents = useMemo(
    () => (skip ? [] : eventViews(data?.serviceEvents)),
    [data?.serviceEvents, skip],
  );
  const atCap = maxEvents !== undefined && rawEvents.length >= maxEvents;
  const trimmed = maxEvents !== undefined && rawEvents.length > maxEvents;
  const events = useMemo(
    () => (trimmed ? rawEvents.slice(0, maxEvents) : rawEvents),
    [maxEvents, rawEvents, trimmed],
  );

  useEffect(() => {
    if (
      skip ||
      !autoPaginate ||
      loading ||
      loadingMore ||
      !hasMore ||
      readError ||
      atCap
    )
      return;
    void loadMore();
  }, [
    atCap,
    autoPaginate,
    data,
    hasMore,
    loadMore,
    loading,
    loadingMore,
    readError,
    skip,
  ]);

  const refreshHead = useCallback(async () => {
    if (skip || refreshingRef.current) return;
    const generation = generationRef.current;
    const isCurrent = () =>
      mountedRef.current &&
      requestKeyRef.current === requestKey &&
      generationRef.current === generation;
    refreshingRef.current = true;
    setReadError(undefined);
    const now = Date.now();
    const headStart =
      now - Math.min(windowHours, DEFAULT_WINDOW_HOURS) * 60 * 60 * 1000;
    // Scan through the loaded portion, not merely to the first overlapping ID:
    // a fact can arrive late with an older occurrence time.
    const oldest = eventViews(eventsRef.current).at(-1)?.timestamp;
    const through = Math.max(
      headStart,
      validTime(oldest ?? undefined) ?? headStart,
    );
    let cursor: string | undefined;
    try {
      do {
        const result = await fetchMore({
          variables: {
            serviceId,
            ...(type ? { type } : {}),
            startTime: new Date(headStart).toISOString(),
            endTime: new Date(now).toISOString(),
            limit,
            cursor,
          },
          updateQuery(previous, { fetchMoreResult }) {
            if (!isCurrent()) return previous;
            return {
              ...previous,
              serviceEvents: mergeEvents(
                previous?.serviceEvents,
                fetchMoreResult.serviceEvents,
              ),
            };
          },
        });
        if (!isCurrent()) return;
        if (result.error) throw result.error;
        const page = eventViews(result.data?.serviceEvents);
        const last = page.at(-1);
        const nextCursor = last?.cursor ?? undefined;
        if (
          page.length < limit ||
          (validTime(last?.timestamp ?? undefined) ?? 0) < through ||
          !nextCursor ||
          nextCursor === cursor
        )
          break;
        cursor = nextCursor;
      } while (isCurrent());
    } catch (cause) {
      if (isCurrent())
        setReadError(cause instanceof Error ? cause : new Error(String(cause)));
    } finally {
      if (isCurrent()) refreshingRef.current = false;
    }
  }, [fetchMore, limit, requestKey, serviceId, skip, type, windowHours]);

  useEffect(() => {
    if (!live || skip) return;
    const timer = setInterval(() => {
      if (!skipPollWhenHidden()) void refreshHead();
    }, RESOURCE_POLL_INTERVAL_MS);
    return () => clearInterval(timer);
  }, [live, refreshHead, skip]);

  const resetAndRefetch = useCallback(async () => {
    if (skip) return undefined;
    setReadError(undefined);
    pageRef.current = null;
    setHasMore(false);
    return refetch(variables);
  }, [refetch, skip, variables]);

  const effectiveError = skip ? undefined : (readError ?? error);
  const initialPagePending =
    !skip && Boolean(data) && initializedKey !== requestKey;
  const moreUnread =
    !skip &&
    (hasMore || trimmed || (initialPagePending && rawEvents.length >= limit));
  const oldest = validTime(events.at(-1)?.timestamp ?? undefined);
  const windowStart = validTime(startTime);
  const loadedFrom =
    moreUnread &&
    oldest !== null &&
    (windowStart === null || oldest > windowStart)
      ? oldest
      : undefined;
  const settled =
    skip ||
    (!loading &&
      !loadingMore &&
      !initialPagePending &&
      Boolean(data) &&
      !effectiveError &&
      (!hasMore || atCap));

  return {
    events,
    loading: !skip && loading,
    loadingMore: !skip && loadingMore,
    hasMore: !skip && hasMore,
    settled,
    loadedFrom,
    error: effectiveError,
    refetch: live ? refreshHead : resetAndRefetch,
    loadMore,
  };
}
