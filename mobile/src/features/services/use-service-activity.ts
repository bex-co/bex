import { useMemo, useState } from "react";
import { useQuery } from "@apollo/client/react";
import { refetchUnlessSkipped } from "@/common/apollo/refetch-unless-skipped";
import { useLastAnswer } from "@/common/apollo/use-last-answer";
import {
  MobileDeployHistoryDocument,
  MobileServiceEventsDocument,
  type MobileDeployHistoryQuery,
  type MobileServiceEventsQuery,
} from "@/generated-graphql";
import {
  completeFrom,
  pageLimit,
  type FeedShape,
} from "@/features/events/paged-feed";
import {
  deployTime,
  deployVersion,
  mergeTimeline,
} from "@/features/events/timeline";
import { usePagedFeed } from "@/features/events/use-paged-feed";
import { useAccessReturn } from "@/features/capabilities/use-access-return";
import type { HeldAccess } from "@/features/capabilities/use-held-access";
import type { MobileDeployActionTarget } from "./service-actions-card";

const PAGE_SIZE = 20;
const noDeploys: readonly DeployNode[] = [];
type DeployNode = NonNullable<
  NonNullable<MobileDeployHistoryQuery["deploys"]>[number]
>;
type EventNode = NonNullable<
  NonNullable<MobileServiceEventsQuery["serviceEvents"]>[number]
>;

const deployShape: FeedShape<DeployNode> = {
  pageSize: PAGE_SIZE,
  id: (deploy) => deploy.id,
  time: deployTime,
};
const eventShape: FeedShape<EventNode> = {
  pageSize: PAGE_SIZE,
  id: (event) => event.id,
  time: (event) => event.timestamp,
};

const LIMIT = pageLimit(PAGE_SIZE);

function present<T>(rows: readonly (T | null)[]): T[] {
  return rows.filter((row): row is T => row !== null);
}

/** A page that could not be read is an error, never the end of the list. */
function pageRows<T>(rows: readonly (T | null)[] | null | undefined): T[] {
  if (!rows) throw new Error("activity page unavailable");
  return present(rows);
}

// A service's deploy history and events, paged together into one timeline.
// Not open (no can_view_activity: Render's "View service events", w9/m621),
// both reads are skipped and the timeline is empty, idle and error-free. Open
// but not active, the timeline stays and nothing is asked.
// Apollo's standby emits nothing, so a skipped query can keep its last data
// or error; the gating below is what keeps them off the screen.
export function useServiceActivity({
  serviceId,
  access,
  pollInterval,
}: {
  serviceId: string;
  access: HeldAccess;
  pollInterval: number;
}) {
  const enabled = access.open;
  const paused = !enabled || !access.active;
  const options = {
    variables: { serviceId, limit: LIMIT },
    skip: !enabled,
    fetchPolicy: "cache-and-network" as const,
    errorPolicy: "all" as const,
    notifyOnNetworkStatusChange: true,
    pollInterval: paused ? 0 : pollInterval,
  };
  const deployQuery = useQuery(MobileDeployHistoryDocument, options);
  const eventQuery = useQuery(MobileServiceEventsDocument, options);
  const { error: deployError } = useLastAnswer(deployQuery);
  const { error: eventError } = useLastAnswer(eventQuery);
  const [loadingMore, setLoadingMore] = useState(false);

  const deployPage = deployQuery.data?.deploys;
  const eventPage = eventQuery.data?.serviceEvents;
  const deploys = usePagedFeed({
    shape: deployShape,
    listId: serviceId,
    firstPage: useMemo(
      () => (deployPage ? present(deployPage) : null),
      [deployPage],
    ),
    readAfter: async (deploy) => {
      const { data } = await deployQuery.fetchMore({
        variables: { cursor: deploy.id, limit: LIMIT },
      });
      return pageRows(data?.deploys);
    },
  });
  const events = usePagedFeed({
    shape: eventShape,
    listId: serviceId,
    firstPage: useMemo(
      () => (eventPage ? present(eventPage) : null),
      [eventPage],
    ),
    readAfter: async (event) => {
      const { data } = await eventQuery.fetchMore({
        variables: { cursor: event.cursor, limit: LIMIT },
      });
      return pageRows(data?.serviceEvents);
    },
  });
  const deploysFrom = completeFrom(deployShape, deploys.feed);
  const eventsFrom = completeFrom(eventShape, events.feed);
  const from = Math.max(deploysFrom, eventsFrom);
  const timeline = useMemo(
    () =>
      enabled ? mergeTimeline(deploys.feed.rows, events.feed.rows, from) : [],
    [deploys.feed, enabled, events.feed, from],
  );
  const deployRows = enabled ? deploys.feed.rows : noDeploys;
  const deployTargets = useMemo(() => actionTargets(deployRows), [deployRows]);

  // Only the list that ends the timeline: the other one already reaches
  // further back, and its rows appear as this one catches up.
  async function loadMore() {
    if (loadingMore || paused) return;
    setLoadingMore(true);
    try {
      await Promise.all([
        deploysFrom === from ? deploys.loadMore() : undefined,
        eventsFrom === from ? events.loadMore() : undefined,
      ]);
    } finally {
      setLoadingMore(false);
    }
  }

  const refetch = () =>
    Promise.all([
      refetchUnlessSkipped(paused, () => deployQuery.refetch()),
      refetchUnlessSkipped(paused, () => eventQuery.refetch()),
    ]);
  useAccessReturn(access, pollInterval > 0, refetch);

  return {
    timeline,
    deployTargets,
    // Newest first. A service read answers no deploy id; only history does.
    latestDeployId: deployRows[0]?.id ?? null,
    loading: enabled && (deployQuery.loading || eventQuery.loading),
    error: enabled ? deployError || eventError : undefined,
    hasMore: enabled && (deploys.feed.hasMore || events.feed.hasMore),
    loadingMore,
    loadMore,
    refetch,
    // The first page, re-read for the deploy actions' confirm-time targets.
    refetchDeploys: async () => {
      const result = await refetchUnlessSkipped(paused, () =>
        deployQuery.refetch(),
      );
      return actionTargets(result?.data?.deploys ?? []);
    },
  };
}

function actionTargets(
  deploys: readonly (DeployNode | null)[],
): MobileDeployActionTarget[] {
  return deploys.flatMap((deploy) =>
    deploy?.id
      ? [
          {
            id: deploy.id,
            status: deploy.status ?? "unknown",
            rollbackOf: deploy.rollbackOf,
            buildAvailable: deploy.buildAvailable,
            runtimeChanged: deploy.runtimeChanged,
            settingsAvailable: deploy.settingsAvailable,
            time: deployTime(deploy),
            version: deployVersion(deploy),
          },
        ]
      : [],
  );
}
