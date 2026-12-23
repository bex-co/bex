import { useMemo } from "react";
import { Link } from "@tanstack/react-router";
import { ChevronLeft } from "lucide-react";
import { EmptyState } from "@/common/components/empty-state";
import { Button } from "@/common/components/ui/button";
import {
  AccessDenied,
  NotFoundForParentBody,
  ResourceNotFound,
} from "@/common/components/resource-not-found";
import { useResourceNotFoundLinks } from "@/common/hooks/use-resource-state-links";
import { useTranslations } from "@/common/hooks/use-translations";
import type { RouteResource } from "@/common/lib/document-head";
import { relayableReason } from "@/common/lib/graphql-error";
import {
  resourceJoinHint,
  resourceReadState,
} from "@/common/lib/resource-read-state";
import { ResourceLoadError } from "@/common/components/resource-load-error";
import { useServiceBase } from "@/features/services/lib/service-base";
import { displaysLogInstanceId } from "@/features/services/lib/service-type";
import { useBuildSource } from "@/features/services/hooks/use-build-sources";
import { useServer } from "@/features/services/hooks/use-server";
import { ActivityGate } from "@/features/capabilities/components/activity-gate";
import { LogsGate } from "@/features/capabilities/components/logs-gate";
import { useDeploy, type DeployView } from "../hooks/use-deploy";
import { useDeployScaling } from "../hooks/use-deploy-scaling";
import { useCanceledStepEnd } from "../hooks/use-canceled-step-end";
import { deployBuildWindowEnd, deployWindowEnd } from "../lib/deploy-window";
import { deployTitle } from "../lib/deploy-presentation";
import {
  offersDashboardCancel,
  offersDashboardRollback,
  rollbackBuildAvailable,
} from "../lib/deploy-status";
import {
  rangeStart,
  type DeployLogRange,
  type LogRange,
} from "../lib/log-range";
import { deployLogDownload } from "../lib/deploy-log-download";
import { deployLogTypes, type DeployLogType } from "../lib/deploy-log-types";
import { DeployHeader } from "./deploy-header";
import { DeployHeaderFrame } from "./deploy-page-skeletons";
import { DeployLogPanel } from "./deploy-log-panel";
import { DeployTimeline } from "./deploy-timeline";
import { DeployActions } from "./deploy-actions";
import { DeployRollback } from "./deploy-rollback";
import { DeployNotices } from "./deploy-notices";
import { DEPLOY_BODY_CLASS, DEPLOY_PAGE_TOP_CLASS } from "./deploy-page-layout";

export interface DeployDetailPageProps {
  serviceId: string;
  deployId: string;
  /** Relative preset or fixed context. Absent selects the deploy window. */
  range?: DeployLogRange;
  /** Writes the range back to the URL (undefined clears `?r=`). */
  onRangeChange?: (range: LogRange | undefined) => void;
  /**
   * The deploy's `/rollback` route (w1/m646): Render's Confirm Rollback
   * section stands in place of the log, and the header offers no Rollback.
   */
  rollback?: boolean;
  /** The route loader's verdict on the deploy (w3/171), so the server render
   *  draws the state directly instead of painting the skeleton first. */
  routeState?: RouteResource<unknown>["state"];
  /** The org workspace id carried by a refused loader read. */
  routeJoinHintWorkspaceId?: string | null;
}

/**
 * The per-deploy page (w9/m1/t003): bex's twin of Render's
 * `/web/srv-…/deploys/dep-…` — a status header above a log viewer scoped to
 * the deploy's own time window, or to the URL's relative or fixed range
 * when one is set (w9/003). Rendered inside the `services.$serviceId` layout
 * route's `<Outlet/>`, so the service chrome (header + tab nav) is already in
 * place; this owns only the deploy-specific content.
 * It sits behind the role's service-activity gate (w9/m621).
 */
export function DeployDetailPage(props: DeployDetailPageProps) {
  return (
    <ActivityGate>
      <DeployDetail {...props} />
    </ActivityGate>
  );
}

function DeployDetail({
  serviceId,
  deployId,
  range,
  onRangeChange,
  rollback = false,
  routeState,
  routeJoinHintWorkspaceId,
}: DeployDetailPageProps) {
  const { t } = useTranslations();
  const base = useServiceBase();
  const { deploy, loading, error, notFound, refetch } = useDeploy(
    serviceId,
    deployId,
  );
  // The service chrome above already reads it; this shares the cached read.
  const { service, ownerId } = useServer(serviceId, { poll: false });
  const { source: buildSource } = useBuildSource(
    service?.buildSourceId ?? null,
  );
  const scaling = useDeployScaling(serviceId, service, deploy);

  // A dead deploy id under a live service keeps its URL and draws Render's
  // "Deploy not found" for the service, with View deploys (w3/m706). A dead
  // SERVICE id never reaches here: the services.$serviceId layout draws its
  // own state before mounting its Outlet. The route loader reads the deploy
  // before SSR (w3/171), so `readState` settles on the server without painting
  // the deploy skeleton first.
  const deploysTab = useMemo(
    () => ({
      to: `${base}/$serviceId/deploys` as const,
      params: { serviceId },
    }),
    [serviceId, base],
  );
  const notFoundLinks = useResourceNotFoundLinks(null, [
    {
      label: t("common.viewDeploys"),
      to: deploysTab.to,
      params: deploysTab.params,
    },
  ]);

  // The way back to the list this deploy was opened from — on a phone the
  // sidebar that names it is a drawer away. A block, as its frame's bar is
  // (DeployBackLinkSkeleton): inline, it sat in a line box a pixel taller
  // than its 20 px, so the page landed a pixel below its frame (w1/238).
  const backLink = (
    <Link
      to={deploysTab.to}
      params={deploysTab.params}
      className="relative flex h-5 w-fit items-center gap-1 text-xs text-muted-foreground hover:text-foreground max-lg:after:absolute max-lg:after:-inset-x-2 max-lg:after:-inset-y-3 max-lg:after:content-['']"
    >
      <ChevronLeft className="size-3.5" aria-hidden />
      {t("services.navDeploys")}
    </Link>
  );

  const readState = resourceReadState(
    deploy,
    loading,
    notFound ? undefined : error,
    routeState,
  );

  if (readState === "not-found") {
    return (
      <ResourceNotFound
        kind="deploy"
        id={deployId}
        links={notFoundLinks}
        body={(id) => (
          <NotFoundForParentBody id={id} parent={service?.name ?? serviceId} />
        )}
      />
    );
  }
  if (readState === "forbidden") {
    return (
      <AccessDenied
        id={deployId}
        joinHintWorkspaceId={resourceJoinHint(error, routeJoinHintWorkspaceId)}
      />
    );
  }

  // A Live deploy keeps refreshing (w4/262), so a failed refresh must not
  // unmount the detail it already shows: only a first-load failure is
  // whole-page; afterwards the last good detail stays with an inline retry.
  // An expired session gets the detail pages' Sign in (w3/m80 t002), never
  // an outage's Try again.
  if (readState === "unauthenticated") {
    return (
      <div className={DEPLOY_PAGE_TOP_CLASS}>
        {backLink}
        <ResourceLoadError variant="unauthenticated" />
      </div>
    );
  }
  if (readState === "error") {
    // Under the plain explanation goes the server's own words, for support,
    // when it gave any; a read that never got an answer has none worth
    // showing (w5/167).
    const errorDetail = error ? relayableReason(error) : null;
    return (
      <div className={DEPLOY_PAGE_TOP_CLASS}>
        {backLink}
        <EmptyState
          role="alert"
          iconName="AlertCircle"
          title={t("deploys.loadErrorTitle")}
          description={
            <>
              {t("deploys.loadErrorBody")}
              {errorDetail ? (
                <span className="mt-1 block font-mono text-xs">
                  {errorDetail}
                </span>
              ) : null}
            </>
          }
          action={
            <Button variant="outline" size="sm" onClick={refetch}>
              {t("common.tryAgain")}
            </Button>
          }
        />
      </div>
    );
  }

  // Each region renders (and skeletons) on its own instead of the whole page
  // blank-waiting on the header `deploy` query (w9/m62 t002): the header,
  // timeline, and log panel mount in parallel; the timeline/log queries stay
  // skipped until the deploy's window arrives (a `?r=` range lets the log panel
  // query immediately), so nothing serializes behind the header round trip.
  return (
    <div className="space-y-6">
      {error ? (
        <div
          role="alert"
          className="flex flex-wrap items-center gap-2 rounded-md border border-dashed px-3 py-2 text-sm text-muted-foreground"
        >
          <span>{t("deploys.detailRefreshError")}</span>
          <Button variant="outline" size="sm" onClick={refetch}>
            {t("common.tryAgain")}
          </Button>
        </div>
      ) : null}
      <div className={DEPLOY_PAGE_TOP_CLASS}>
        {backLink}
        <DeployHeader
          deploy={deploy}
          repo={
            service?.repo ||
            (buildSource?.kind === "git" ? buildSource.source : null)
          }
          buildSourceId={service?.buildSourceId}
          buildSourceName={buildSource?.name}
          scaling={scaling}
          frame={
            <DeployHeaderFrame
              deployId={deployId}
              serviceType={service?.type}
              rollback={rollback}
            />
          }
          actions={
            deploy && !rollback ? (
              <DeployActions
                serviceId={serviceId}
                deployId={deploy.id}
                status={deploy.status}
                commitId={deploy.commitId}
                trigger={deploy.trigger}
                buildAvailable={rollbackBuildAvailable(deploy)}
                offerRollback={offersDashboardRollback(service?.type)}
                offerCancel={offersDashboardCancel(service?.type)}
              />
            ) : undefined
          }
        />
      </div>
      <DeployNotices
        serviceId={serviceId}
        deploy={deploy}
        service={service}
        ownerId={ownerId}
        buildSource={buildSource}
      />
      {rollback ? (
        <DeployRollback
          serviceId={serviceId}
          deployId={deployId}
          status={deploy?.status}
          buildAvailable={deploy && rollbackBuildAvailable(deploy)}
          autoDeployOn={service?.autoDeploy === true}
        />
      ) : (
        <DeployBody
          serviceId={serviceId}
          serviceName={service?.name}
          deployId={deployId}
          deploy={deploy}
          logTypes={deployLogTypes(service)}
          displayInstanceId={
            service == null || displaysLogInstanceId(service.type)
          }
          range={range}
          onRangeChange={onRangeChange}
        />
      )}
    </div>
  );
}

interface DeployBodyProps {
  serviceId: string;
  /** Names the downloaded log file; undefined until the service is read. */
  serviceName?: string;
  deployId: string;
  deploy: DeployView | null;
  /** The deploy's log types: a static site's Build logs alone, a prebuilt
   *  image's Application logs alone (w4/826). */
  logTypes: readonly DeployLogType[];
  displayInstanceId: boolean;
  range?: DeployLogRange;
  onRangeChange?: (range: LogRange | undefined) => void;
}

/** The deploy's log beside its status timeline, the page's body off its
 *  `/rollback` route. */
function DeployBody({
  serviceId,
  serviceName,
  deployId,
  deploy,
  logTypes,
  displayInstanceId,
  range,
  onRangeChange,
}: DeployBodyProps) {
  // Anchor relative ranges at selection time. Context has two fixed
  // bounds even when the deploy is still running.
  const context = typeof range === "object" ? range : undefined;
  const window = useMemo(() => {
    if (typeof range === "string")
      return { startTime: rangeStart(range), endTime: undefined };
    return range;
  }, [range]);

  // A canceled deploy's continued pre-deploy step widens its own window to
  // the step's end fact; while that resolves the window stays unknown (the
  // panel's loading state), never the known-truncated cancellation bound.
  const stepEnd = useCanceledStepEnd(serviceId, deploy);
  const deployStart =
    stepEnd.status === "checking"
      ? undefined
      : (deploy?.createdAt ?? undefined);
  // A live deploy's primary URL block (w32/m567) and the Blueprint's
  // one-time initialDeployHook (w33/m435) come after the deploy is live, so
  // its log runs past `finishedAt`: the window stays open while the hook
  // runs and closes where the log ends.
  const deployEnd =
    stepEnd.status === "found" ? stepEnd.end : deployWindowEnd(deploy);
  // A build canceled while it ran can print after the cancel, and its
  // `==> Deploy canceled` follows that line (w32/123): the build leg, which
  // reads this deploy's build alone, reads past the cancel to take both in.
  const deployBuildEnd =
    stepEnd.status === "found" ? stepEnd.end : deployBuildWindowEnd(deploy);

  const hasPreDeploy =
    !!deploy?.preDeployStatus || !!deploy?.initialDeployHookStatus;
  // Options ▸ Download logs saves the deploy's own window whatever range the
  // log shows, as Render's deploy page does (w4/m885).
  const download = useMemo(
    () =>
      deployLogDownload({
        serviceId,
        serviceName,
        deploy,
        end: deployEnd,
        buildEnd: deployBuildEnd,
        hasPreDeploy,
      }),
    [serviceId, serviceName, deploy, deployEnd, deployBuildEnd, hasPreDeploy],
  );

  const limitedWindow =
    stepEnd.status === "error"
      ? { onRetry: stepEnd.retry }
      : stepEnd.status === "missing"
        ? {}
        : undefined;

  // Render's deploy page goes from its facts straight to the log; the
  // step-by-step timeline is the supporting record, beside it on a wide
  // screen and under it otherwise.
  return (
    <div className={DEPLOY_BODY_CLASS}>
      {/* Keyed per deploy: the live build tail keeps its rows through a pause
          (w4/m192), so a same-service deploy switch must start a fresh reader
          rather than carry the previous build's streamed lines. A Viewer
          reads the deploy but not its logs (w9/145): the role's reason
          stands in for the panel, and neither its reads nor its build
          tail start. */}
      <LogsGate>
        <DeployLogPanel
          key={JSON.stringify([deployId, context])}
          resource={serviceId}
          title={deployTitle(deploy?.commitMessage, deployId, deploy?.image)}
          deployId={deployId}
          startTime={window ? window.startTime : deployStart}
          endTime={window ? window.endTime : deployEnd}
          buildEndTime={window ? window.endTime : deployBuildEnd}
          // Render's deploy page passes the deploy's creation whatever the
          // range: its log lines' From start (w4/716).
          startedAt={deploy?.createdAt ?? undefined}
          hasPreDeploy={hasPreDeploy}
          followBuild={!context && deploy?.status === "build_in_progress"}
          range={range}
          onRangeChange={onRangeChange}
          limitedWindow={limitedWindow}
          download={download}
          logTypes={logTypes}
          displayInstanceId={displayInstanceId}
        />
      </LogsGate>
      <DeployTimeline serviceId={serviceId} deploy={deploy} />
    </div>
  );
}
