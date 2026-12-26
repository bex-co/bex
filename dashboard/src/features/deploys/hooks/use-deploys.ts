import { useMemo, useState } from "react";
import {
  toDeployReasonTemplate,
  type DeployReasonTemplate,
} from "@/features/deploys/lib/deploy-reason";
import { useApolloClient, useQuery } from "@apollo/client/react";
import { useKeptAnswer } from "@/common/hooks/use-last-answer";
import { toast } from "sonner";
import { DeploysDocument, type DeploysQuery } from "@/graphql/definitions";
import { useTranslations } from "@/common/hooks/use-translations";
import { skipPollWhenHidden, useConvergingPoll } from "@/common/lib/polling";
import { isTerminalDeployStatus } from "@/features/deploys/lib/deploy-status";
import {
  toDeployUser,
  toTriggerOrigin,
  type DeployUser,
} from "@/features/deploys/hooks/use-deploy";
import {
  NO_APPENDED,
  appendPage,
  joinAppendedPages,
  type AppendRequest,
  type AppendedPages,
} from "@/common/lib/appended-pages";
import { DEPLOYS_PAGE_SIZE } from "@/features/deploys/lib/deploy-list-search";

/** Unit separator — keeps filterKey unambiguous without a null byte. */
const FILTER_SEP = "\u001f";

export interface DeployRow {
  id: string;
  status: string;
  trigger: string;
  image: string;
  /** Render's image.sha (w8/m122); "" while unknown and for a Git-backed deploy. */
  imageSha: string;
  rollbackOf: string;
  /** False when this deploy's build is no longer kept (w8/m156, w41/m5). */
  buildAvailable: boolean | null;
  /** True when it was built for another runtime than the service's (w41/m5). */
  runtimeChanged: boolean | null;
  /** False when the settings it ran with are no longer stored (w34-routine/653). */
  settingsAvailable: boolean | null;
  commitId: string;
  commitMessage: string;
  commitCreatedAt: string | null;
  createdAt: string | null;
  updatedAt: string | null;
  startedAt: string | null;
  finishedAt: string | null;
  preDeployStatus: string;
  /** Actionable cause of a failed deploy (w1/m138); "" unless it failed. */
  failureReason: string;
  /** Neutral cause of a non-user cancel (w4/089); "" unless superseded. */
  cancelReason: string;
  /**
   * Why an OPEN deploy is not progressing (w4/m112) — the operator's live
   * diagnosis of the current revision's pods, e.g. a failing health check
   * naming its path. "" while a rollout is healthy, and cleared by the server
   * the moment the deploy goes terminal. An observation, not a verdict.
   */
  stallReason: string;
  /** The three reasons by code, for the dashboard's wording (w4/566, w4/591). */
  failureReasonTemplate: DeployReasonTemplate | null;
  stallReasonTemplate: DeployReasonTemplate | null;
  cancelReasonTemplate: DeployReasonTemplate | null;
  /**
   * Who triggered it (Render's triggerDetails.user, w1/m756): the row reads
   * "Deployed … by <avatar email>" or "by you", and the search finds their
   * email (w1/220). Null when no person did.
   */
  triggerUser: DeployUser | null;
  /**
   * Who canceled it (Render's canceledBy, w1/m762, w4/m994): the row reads
   * "Canceled by you" or their avatar and email, and "via API" for a key.
   */
  canceledBy: DeployUser | null;
  canceledWithApiKey: boolean;
  /** Render's triggerDetails.type and userAgent (w1/m805), as on DeployView. */
  triggerType: string;
  triggerUserAgent: string | null;
}

type RawDeploy = NonNullable<DeploysQuery["deploys"]>[number];

function toRows(raw: DeploysQuery["deploys"] | undefined): DeployRow[] {
  return (raw ?? [])
    .filter((d): d is NonNullable<RawDeploy> & { id: string } => !!d?.id)
    .map((d) => ({
      id: d.id,
      status: d.status ?? "",
      trigger: d.trigger ?? "",
      image: d.image ?? "",
      imageSha: d.imageSha ?? "",
      rollbackOf: d.rollbackOf ?? "",
      buildAvailable: d.buildAvailable ?? null,
      runtimeChanged: d.runtimeChanged ?? null,
      settingsAvailable: d.settingsAvailable ?? null,
      commitId: d.commitId ?? "",
      commitMessage: d.commitMessage ?? "",
      commitCreatedAt: d.commitCreatedAt || null,
      createdAt: d.createdAt ?? null,
      updatedAt: d.updatedAt ?? null,
      startedAt: d.startedAt || null,
      finishedAt: d.finishedAt || null,
      preDeployStatus: d.preDeployStatus ?? "",
      failureReason: d.failureReason ?? "",
      cancelReason: d.cancelReason ?? "",
      stallReason: d.stallReason ?? "",
      failureReasonTemplate: toDeployReasonTemplate(d.failureReasonTemplate),
      stallReasonTemplate: toDeployReasonTemplate(d.stallReasonTemplate),
      cancelReasonTemplate: toDeployReasonTemplate(d.cancelReasonTemplate),
      triggerUser: toDeployUser(d.triggerDetails?.user),
      canceledBy: toDeployUser(d.canceledBy),
      canceledWithApiKey: d.canceledWithApiKey === true,
      ...toTriggerOrigin(d.triggerDetails),
    }));
}

export interface UseDeploysResult {
  deploys: DeployRow[];
  loading: boolean;
  loadingMore: boolean;
  error: Error | undefined;
  hasMore: boolean;
  loadMore: () => void;
  /** Reads the first page again after it failed. */
  retry: () => void;
}

/**
 * Reads a service's deploy history (`deploys(serviceId, status[], cursor,
 * limit)`) newest-first for the dedicated Deploys tab (w9/002). `deploys` is
 * a bare list with no Apollo pagination field policy — the use-audit-log
 * precedent — so `loadMore` re-queries imperatively past the last-loaded
 * deploy's id (the surface's keyset cursor, internal/store's pageNewestFirst)
 * and appends the pages itself. Appended pages carry the status filter they
 * were read for and the first-page boundary they hang off
 * (common/lib/appended-pages), so a filter change or a new deploy shifting
 * page 1 drops them — and the next Load more reads from the current head —
 * instead of stacking a stale tail under it with a row missing between
 * (w4/232).
 *
 * Polls on the same converging cadence as `useLatestDeploy` (w4/073 / the
 * mirror of w6/m46 t005): arrivals while watching the tab must appear without
 * a reload. Status updates on rows already in the list can ride the header's
 * limit:1 entity rewrite; new ids cannot — only this poll refreshes the
 * limit:20 array.
 */
export function useDeploys(
  serviceId: string,
  statuses: string[],
): UseDeploysResult {
  const { t } = useTranslations();
  const client = useApolloClient();
  const status = statuses.length > 0 ? statuses : undefined;
  const filterKey = `${serviceId}${FILTER_SEP}${statuses.join(",")}`;

  const { data, loading, error, startPolling, stopPolling, refetch } =
    useKeptAnswer(
      useQuery(DeploysDocument, {
        variables: { serviceId, status, limit: DEPLOYS_PAGE_SIZE },
        fetchPolicy: "cache-and-network",
        errorPolicy: "none",
        skipPollAttempt: skipPollWhenHidden,
      }),
    );
  const firstPage = useMemo(() => toRows(data?.deploys), [data]);

  const [appended, setAppended] =
    useState<AppendedPages<DeployRow>>(NO_APPENDED);
  const [loadingMore, setLoadingMore] = useState(false);

  const {
    rows: deploys,
    hasMore,
    next,
  } = useMemo(
    () => joinAppendedPages(firstPage, appended, filterKey, DEPLOYS_PAGE_SIZE),
    [appended, filterKey, firstPage],
  );
  // Not yet loaded counts as converging, matching useLatestDeploy.
  useConvergingPoll(
    startPolling,
    stopPolling,
    deploys.length === 0 ||
      deploys.some((d) => !isTerminalDeployStatus(d.status)),
  );

  async function loadMore() {
    if (loadingMore || !next) return;
    const request: AppendRequest = next;
    setLoadingMore(true);
    try {
      const result = await client.query({
        query: DeploysDocument,
        variables: {
          serviceId,
          status,
          cursor: request.cursor,
          limit: DEPLOYS_PAGE_SIZE,
        },
        fetchPolicy: "network-only",
        errorPolicy: "all",
      });
      // A partial page is still kept; an unreadable one is a failure, never a
      // successful empty page that would claim the history is exhausted.
      if (result.data?.deploys) {
        const page = toRows(result.data.deploys);
        setAppended((prev) => appendPage(prev, request, page));
      }
      if (result.error || !result.data?.deploys) throw result.error;
    } catch {
      // The page's own error state covers only an empty list, so an older-page
      // failure is announced here.
      toast.error(t("deploys.listLoadMoreError"));
    } finally {
      setLoadingMore(false);
    }
  }

  return {
    deploys,
    loading: loading && deploys.length === 0,
    loadingMore,
    error,
    hasMore,
    loadMore: () => void loadMore(),
    // The error stays in `error` (errorPolicy "all"), so a failed retry needs
    // no handling here.
    retry: () => void refetch().catch(() => undefined),
  };
}
