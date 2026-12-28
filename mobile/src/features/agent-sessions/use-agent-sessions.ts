import { useMemo, useState } from "react";
import { useQuery } from "@apollo/client/react";
import { refetchUnlessSkipped } from "@/common/apollo/refetch-unless-skipped";
import { useLastAnswer } from "@/common/apollo/use-last-answer";
import { useForegroundPollInterval } from "@/common/hooks/use-recovery";
import { pageLimit, type FeedShape } from "@/features/events/paged-feed";
import { usePagedFeed } from "@/features/events/use-paged-feed";
import {
  MobileAgentSessionsDocument,
  type MobileAgentSessionsQuery,
} from "@/generated-graphql";
import { orderSessions } from "./lifecycle";

type SessionRow = MobileAgentSessionsQuery["agentSessions"][number];

const PAGE_SIZE = 50;
const shape: FeedShape<SessionRow> = {
  pageSize: PAGE_SIZE,
  id: (session) => session.id,
  time: (session) => session.createdAt,
};

/** A workspace's sessions: the newest page, and what "Load more" added. */
export function useAgentSessions(ownerId: string | undefined) {
  const options = {
    errorPolicy: "all" as const,
    notifyOnNetworkStatusChange: true,
    pollInterval: useForegroundPollInterval(),
  };
  const query = useQuery(MobileAgentSessionsDocument, {
    ...options,
    variables: { ownerId: ownerId ?? "", limit: pageLimit(PAGE_SIZE) },
    skip: !ownerId,
    fetchPolicy: "cache-and-network",
  });
  const newest = useLastAnswer(query);
  const { feed, loadMore } = usePagedFeed({
    shape,
    listId: ownerId ?? "",
    firstPage: newest.data?.agentSessions ?? null,
    readAfter: async (session) => {
      const { data } = await query.fetchMore({
        variables: { cursor: session.id },
      });
      // A page that could not be read has thrown by now.
      return data!.agentSessions;
    },
  });

  // An older session can still run, and its pull request can be merged, so the
  // rows below the newest page are read again as well: the first 200 of them,
  // which is the most that the server returns at once.
  const below = feed.rows.length - PAGE_SIZE;
  const olderQuery = useQuery(MobileAgentSessionsDocument, {
    ...options,
    variables: {
      ownerId: ownerId ?? "",
      cursor: feed.rows[PAGE_SIZE - 1]?.id,
      limit: pageLimit(below),
    },
    skip: below <= 0,
    // Load more has just read the same rows.
    fetchPolicy: "cache-first",
  });
  const older = useLastAnswer(olderQuery);
  const reread = (older.data ?? olderQuery.previousData)?.agentSessions;
  const sessions = useMemo(() => {
    const current = new Map(reread?.map((session) => [session.id, session]));
    return orderSessions(
      feed.rows.map((session, index) =>
        index < PAGE_SIZE ? session : (current.get(session.id) ?? session),
      ),
    );
  }, [feed.rows, reread]);

  const [loadingMore, setLoadingMore] = useState(false);
  return {
    sessions,
    loaded: newest.data !== undefined,
    // Load more has a spinner of its own.
    loading: query.loading && !loadingMore,
    error: newest.error ?? older.error,
    hasMore: feed.hasMore,
    loadingMore,
    loadMore: async () => {
      setLoadingMore(true);
      try {
        await loadMore();
      } finally {
        setLoadingMore(false);
      }
    },
    refetch: () =>
      Promise.all([
        query.refetch(),
        refetchUnlessSkipped(below <= 0, () => olderQuery.refetch()),
      ]),
  };
}
