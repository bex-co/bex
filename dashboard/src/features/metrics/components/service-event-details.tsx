import type { ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import {
  Check,
  ExternalLink,
  HardDrive,
  ListFilter,
  Loader2,
  RotateCcw,
  ScrollText,
  Settings,
  Tag,
  X,
} from "lucide-react";
import { CopyButton } from "@/common/components/copy-button";
import { Badge } from "@/common/components/ui/badge";
import { Button } from "@/common/components/ui/button";
import { Skeleton } from "@/common/components/ui/skeleton";
import type { Translate } from "@/common/hooks/use-translations";
import { isViewerEmail } from "@/common/hooks/use-viewer-email";
import { formatMediumDateTime } from "@/common/lib/format";
import { withNodes } from "@/common/lib/i18n-placeholder";
import { CommitSha } from "@/features/deploys/components/commit-sha";
import { DeployCancelText } from "@/features/deploys/components/deploy-cancel-text";
import { DeployFailureReason } from "@/features/deploys/components/deploy-failure-reason";
import {
  imageDeployRef,
  shortImageDigest,
} from "@/features/deploys/lib/deploy-presentation";
import {
  toDeployReasonTemplate,
  type DeployReasonTemplate,
} from "@/features/deploys/lib/deploy-reason";
import {
  deployTriggerLabel,
  isFailedDeployStatus,
  isRollbackableDeployStatus,
  isTerminalDeployStatus,
  offersDashboardRollback,
  rollbackBuildAvailable,
} from "@/features/deploys/lib/deploy-status";
import { EventDeployTrigger } from "@/features/events/components/event-deploy-trigger";
import type { ServiceEventView } from "@/features/events/hooks/use-service-events";
import {
  debuggableFailedInstance,
  instanceFailureDebugTargets,
} from "@/features/events/lib/instance-debug-links";
import {
  byMember,
  suspenderTriggerRows,
} from "@/features/metrics/components/event-detail-helpers";
import type {
  EventTimelineDetailRow,
  EventTimelineDetails,
} from "@/features/metrics/components/event-timeline-panel";
import type {
  SelectedDeployState,
  SelectedDeployView,
} from "@/features/metrics/hooks/use-selected-deploy";
import {
  AUTOSCALING_ANCHOR,
  MANUAL_SCALING_ANCHOR,
} from "@/features/services/lib/compute-page";
import {
  eventReasonKey,
  evictionReason,
  healthCheckResult,
  restartExitKey,
} from "@/features/services/lib/event-reason";
import { formatInstanceMemory } from "@/features/services/lib/instance-type";
import { repoCommitUrl } from "@/features/services/lib/repo";
import type { ServiceBase } from "@/features/services/lib/service-base";
import type { ServiceView } from "@/features/services/types";
import {
  AutoscalingDirection,
  AutoscalingResource,
} from "@/graphql/definitions";

const AUTOSCALING_DOCS_URL =
  "https://bex.co/docs/platform/scaling#enable-autoscaling";
const SKIP_PHRASE_DOCS_URL =
  "https://bex.co/docs/platform/github-integration#deploy-and-enable-automatic-updates";
const MAINTENANCE_ANCHOR = "maintenance";
const EMPTY_INSTANCES = new Set<string>();
const INLINE_CODE_CLASS = "rounded bg-muted px-1 py-0.5 font-mono text-xs";

type EventDetails = ServiceEventView["details"];

export interface ServiceEventDetailsContext {
  t: Translate;
  language: string;
  serviceId: string;
  base: ServiceBase;
  service?: Pick<ServiceView, "type" | "slug" | "plan" | "repo"> | null;
  viewerEmail: string | null;
  deployState?: SelectedDeployState;
  planName?: (id: string) => string;
}

/**
 * A service event's actions and details in its Metrics timeline, as Render's
 * `ve` (`events-loaded-tracking-*.js`, read 2026-12-13; w37/m1064), for all
 * 20 service event types bex records.
 */
export function serviceEventDetails(
  event: ServiceEventView,
  ctx: ServiceEventDetailsContext,
): EventTimelineDetails {
  const { t, language, serviceId, base, service, viewerEmail } = ctx;
  const details = event.details;

  switch (event.type) {
    case "deploy_started":
    case "deploy_ended":
      return deployEventDetails(event.type, details, ctx);

    case "server_available":
      return {
        details: [
          {
            label: t("metrics.eventDetailAbout"),
            value: t("metrics.eventDetailServerAvailableAbout"),
          },
        ],
      };

    case "server_failed":
      return serverFailedDetails(event, ctx);

    case "zero_downtime_redeploy_started":
    case "zero_downtime_redeploy_ended":
      return {
        details: [
          {
            label: t("metrics.eventDetailAbout"),
            value: t("metrics.eventDetailSystemRedeployAbout"),
          },
        ],
      };

    case "plan_changed": {
      const resolvePlan = (id: string | null | undefined) =>
        id ? (ctx.planName?.(id) ?? id) : undefined;
      const from = resolvePlan(details?.planFrom);
      const to = resolvePlan(details?.planTo);
      const rows: EventTimelineDetailRow[] = [];
      if (from) rows.push({ label: t("metrics.eventDetailFrom"), value: from });
      if (to) rows.push({ label: t("metrics.eventDetailTo"), value: to });
      return {
        actions:
          details?.planTo && details.planTo === service?.plan ? (
            <Button asChild variant="outline" size="sm">
              <Link
                to={`${base}/$serviceId/compute`}
                params={{ serviceId }}
                target="_blank"
              >
                {t("metrics.eventDetailUpdatePlan")}
              </Link>
            </Button>
          ) : undefined,
        details: rows,
      };
    }

    case "commit_ignored": {
      const rows: EventTimelineDetailRow[] = [];
      const commitId = details?.commitId;
      if (commitId) {
        const url =
          details?.commitUrl ||
          (service?.repo ? repoCommitUrl(service.repo, commitId) : null);
        rows.push({
          label: t("metrics.eventDetailSkippedCommit"),
          value: <CommitSha commitId={commitId} url={url} />,
        });
      }
      rows.push({
        label: t("metrics.eventDetailAbout"),
        value: withNodes(
          {
            link: (
              <a
                href={SKIP_PHRASE_DOCS_URL}
                target="_blank"
                rel="noreferrer"
                className="underline underline-offset-2"
              >
                {t("metrics.eventDetailCommitIgnoredSkipPhrase")}
              </a>
            ),
          },
          (values) => t("metrics.eventDetailCommitIgnoredAbout", values),
        ),
      });
      return { details: rows };
    }

    case "maintenance_mode_uri_updated": {
      const rows: EventTimelineDetailRow[] = [];
      if (details?.fromURI) {
        rows.push({
          label: t("metrics.eventDetailFrom"),
          value: externalUri(details.fromURI),
        });
      }
      if (details?.toURI) {
        rows.push({
          label: t("metrics.eventDetailTo"),
          value: externalUri(details.toURI),
        });
      }
      return {
        actions: manageSettingsButton(
          `${base}/$serviceId/settings`,
          serviceId,
          MAINTENANCE_ANCHOR,
          t,
        ),
        details: rows,
      };
    }

    case "maintenance_mode_enabled":
      return {
        actions: manageSettingsButton(
          `${base}/$serviceId/settings`,
          serviceId,
          MAINTENANCE_ANCHOR,
          t,
        ),
      };

    case "autoscaling_started":
    case "autoscaling_ended": {
      const { from, to } = instanceCounts(details);
      const rows: EventTimelineDetailRow[] = [];
      if (from != null) {
        rows.push({
          label: t("metrics.eventDetailFrom"),
          value: t("metrics.eventDetailInstances", { count: from }),
        });
      }
      if (to != null) {
        rows.push({
          label: t("metrics.eventDetailTo"),
          value: t("metrics.eventDetailInstances", { count: to }),
        });
      }
      const reason = autoscalingReason(details, from, to, t);
      if (reason) {
        rows.push({ label: t("metrics.eventDetailReason"), value: reason });
      }
      return {
        actions: manageSettingsButton(
          `${base}/$serviceId/compute`,
          serviceId,
          AUTOSCALING_ANCHOR,
          t,
        ),
        details: rows,
      };
    }

    case "autoscaling_config_changed": {
      const enabled =
        details?.autoscalingMinTo != null && details?.autoscalingMaxTo != null;
      const rows: EventTimelineDetailRow[] = [];
      if (enabled) {
        if (details.autoscalingCPUTo != null) {
          rows.push({
            label: t("metrics.eventDetailTargetCpu"),
            value: `${details.autoscalingCPUTo}%`,
          });
        }
        if (details.autoscalingMemoryTo != null) {
          rows.push({
            label: t("metrics.eventDetailTargetMemory"),
            value: `${details.autoscalingMemoryTo}%`,
          });
        }
        rows.push(
          {
            label: t("metrics.eventDetailMinInstances"),
            value: details.autoscalingMinTo,
          },
          {
            label: t("metrics.eventDetailMaxInstances"),
            value: details.autoscalingMaxTo,
          },
        );
      }
      return {
        actions: (
          <>
            {manageSettingsButton(
              `${base}/$serviceId/compute`,
              serviceId,
              AUTOSCALING_ANCHOR,
              t,
            )}
            <Button asChild variant="outline" size="sm">
              <a href={AUTOSCALING_DOCS_URL} target="_blank" rel="noreferrer">
                <ExternalLink />
                {t("metrics.eventDetailViewDocs")}
              </a>
            </Button>
          </>
        ),
        details: rows,
      };
    }

    case "branch_deleted": {
      const rows: EventTimelineDetailRow[] = [];
      const newBranch = details?.branchTo;
      const deletedBranch = details?.branchFrom;
      if (newBranch) {
        rows.push({
          label: t("metrics.eventDetailNewBranch"),
          value: <code className={INLINE_CODE_CLASS}>{newBranch}</code>,
        });
      }
      if (deletedBranch) {
        rows.push({
          label: t("metrics.eventDetailDeletedBranch"),
          value: <code className={INLINE_CODE_CLASS}>{deletedBranch}</code>,
        });
      }
      if (newBranch) {
        rows.push({
          label: t("metrics.eventDetailAbout"),
          value: withNodes(
            { branch: <code className={INLINE_CODE_CLASS}>{newBranch}</code> },
            (values) => t("metrics.eventDetailBranchDeletedAbout", values),
          ),
        });
      }
      return { details: rows };
    }

    case "instance_count_changed": {
      const { from, to } = instanceCounts(details);
      const rows: EventTimelineDetailRow[] = [];
      if (from != null) {
        rows.push({
          label: t("metrics.eventDetailFrom"),
          value: t("metrics.eventDetailInstances", { count: from }),
        });
      }
      if (to != null) {
        rows.push({
          label: t("metrics.eventDetailTo"),
          value: t("metrics.eventDetailInstances", { count: to }),
        });
      }
      return {
        actions: manageSettingsButton(
          `${base}/$serviceId/compute`,
          serviceId,
          MANUAL_SCALING_ANCHOR,
          t,
        ),
        details: rows,
      };
    }

    case "initial_deploy_hook_started":
    case "initial_deploy_hook_ended":
      return details?.deployId
        ? {
            actions: viewDeployLogsButton(base, serviceId, details.deployId, t),
          }
        : {};

    case "suspender_added":
    case "suspender_removed":
      return {
        details: suspenderTriggerRows(event.type, details, t),
      };

    case "disk_snapshot_restored": {
      const rows: EventTimelineDetailRow[] = [];
      const email = details?.user?.email;
      if (email) {
        rows.push({
          label: t("metrics.eventDetailTrigger"),
          value: isViewerEmail(email, viewerEmail)
            ? t("metrics.eventDetailRestoredByYou")
            : byMember(
                email,
                (values) => t("metrics.eventDetailRestoredBy", values),
                details.user?.avatarDownload?.url,
              ),
        });
      }
      const taken = details?.snapshotCreatedAt
        ? Date.parse(details.snapshotCreatedAt)
        : Number.NaN;
      if (Number.isFinite(taken)) {
        rows.push({
          label: t("metrics.eventDetailSnapshot"),
          value: t("metrics.eventDetailSnapshotTaken", {
            time: formatMediumDateTime(taken, language),
          }),
        });
      }
      if (details?.instanceId && details.instanceId !== serviceId) {
        rows.push({
          label: t("metrics.eventDetailInstance"),
          value: <code className={INLINE_CODE_CLASS}>{details.instanceId}</code>,
        });
      }
      return {
        actions: (
          <Button asChild variant="outline" size="sm">
            <Link
              to={`${base}/$serviceId/disk`}
              params={{ serviceId }}
              target="_blank"
            >
              <HardDrive />
              {t("metrics.eventDetailViewDisk")}
            </Link>
          </Button>
        ),
        details: rows,
      };
    }

    default:
      return details?.deployId
        ? {
            actions: viewDeployLogsButton(base, serviceId, details.deployId, t),
          }
        : {};
  }
}

function viewDeployLogsButton(
  base: ServiceBase,
  serviceId: string,
  deployId: string,
  t: Translate,
) {
  return (
    <Button asChild variant="outline" size="sm">
      <Link
        to={`${base}/$serviceId/deploys/$deployId`}
        params={{ serviceId, deployId }}
        target="_blank"
      >
        <ScrollText />
        {t("metrics.eventTimelineViewDeployLogs")}
      </Link>
    </Button>
  );
}

function manageSettingsButton(
  to: `${ServiceBase}/$serviceId/settings` | `${ServiceBase}/$serviceId/compute`,
  serviceId: string,
  hash: string,
  t: Translate,
) {
  return (
    <Button asChild variant="outline" size="sm">
      <Link to={to} params={{ serviceId }} hash={hash} target="_blank">
        <Settings />
        {t("metrics.eventDetailManageSettings")}
      </Link>
    </Button>
  );
}

function externalUri(uri: string): ReactNode {
  try {
    const parsed = new URL(uri);
    if (parsed.protocol === "http:" || parsed.protocol === "https:") {
      return (
        <a
          href={uri}
          target="_blank"
          rel="noreferrer"
          className="break-all underline underline-offset-2"
        >
          {uri}
        </a>
      );
    }
  } catch {
    // Non-URL values stay plain text rather than broken links.
  }
  return <span className="break-all">{uri}</span>;
}

function instanceCounts(details: EventDetails): {
  from: number | null;
  to: number | null;
} {
  return {
    from:
      details?.fromInstances ??
      details?.fromCount ??
      details?.instanceCountFrom ??
      null,
    to:
      details?.toInstances ??
      details?.toCount ??
      details?.instanceCountTo ??
      null,
  };
}

function autoscalingReason(
  details: EventDetails,
  from: number | null,
  to: number | null,
  t: Translate,
): string | null {
  const reason = details?.autoscalingReason;
  if (reason) {
    if (reason.direction === AutoscalingDirection.BelowTarget) {
      return t("metrics.eventDetailAutoscalingBelowTarget");
    }
    if (reason.direction === AutoscalingDirection.AboveTarget) {
      if (reason.resource === AutoscalingResource.Cpu) {
        return t("metrics.eventDetailAutoscalingCpuAboveTarget");
      }
      if (reason.resource === AutoscalingResource.Memory) {
        return t("metrics.eventDetailAutoscalingMemoryAboveTarget");
      }
    }
    return null;
  }

  const { currentCPU, targetCPU, currentMemory, targetMemory } = details ?? {};
  const hasCpu = currentCPU != null && targetCPU != null;
  const hasMemory = currentMemory != null && targetMemory != null;
  if (!hasCpu && !hasMemory) return null;

  const cpuAbove = hasCpu && currentCPU > targetCPU;
  const memoryAbove = hasMemory && currentMemory > targetMemory;

  if (from != null && to != null && to < from) {
    return !cpuAbove && !memoryAbove
      ? t("metrics.eventDetailAutoscalingBelowTarget")
      : null;
  }
  if (cpuAbove && memoryAbove) {
    const cpuScore =
      targetCPU > 0 && targetMemory > 0
        ? currentCPU * targetMemory
        : currentCPU - targetCPU;
    const memoryScore =
      targetCPU > 0 && targetMemory > 0
        ? currentMemory * targetCPU
        : currentMemory - targetMemory;
    return cpuScore >= memoryScore
      ? t("metrics.eventDetailAutoscalingCpuAboveTarget")
      : t("metrics.eventDetailAutoscalingMemoryAboveTarget");
  }
  if (cpuAbove) return t("metrics.eventDetailAutoscalingCpuAboveTarget");
  if (memoryAbove) return t("metrics.eventDetailAutoscalingMemoryAboveTarget");
  return null;
}

function serverFailedDetails(
  event: ServiceEventView,
  { t, serviceId, base, service }: ServiceEventDetailsContext,
): EventTimelineDetails {
  const details = event.details;
  const failedInstance = debuggableFailedInstance(
    event.type,
    details?.instanceId,
    serviceId,
  );
  const debugTargets = failedInstance
    ? instanceFailureDebugTargets({
        serviceId,
        serviceSlug: service?.slug,
        instanceId: failedInstance,
        timestamp: event.timestamp,
        runningInstances: EMPTY_INSTANCES,
      })
    : null;

  const reasonCode = details?.reasonCode || "";
  const memoryLimit = details?.memoryLimit || null;
  const checkResult =
    evictionReason("server_failed", reasonCode, details?.evictionReason) ??
    healthCheckResult("server_failed", reasonCode, details?.unhealthy);
  const restartExit = restartExitKey(
    "server_failed",
    reasonCode,
    details?.exitCode,
  );

  const reasonBlocks: ReactNode[] = [];
  if (reasonCode) {
    reasonBlocks.push(
      <p key="reason">
        {t(
          eventReasonKey(
            "server_failed",
            reasonCode,
            memoryLimit,
            checkResult,
          ) as Parameters<Translate>[0],
          {
            exitCode: details?.exitCode ?? "",
            memory: memoryLimit ? formatInstanceMemory(memoryLimit) : "",
            result: checkResult ?? "",
          },
        )}
      </p>,
    );
  }
  if (restartExit) {
    reasonBlocks.push(
      <p key="restart-exit">
        {t(restartExit as Parameters<Translate>[0], {
          exitCode: details?.exitCode ?? "",
        })}
      </p>,
    );
  }
  if (reasonCode === "oom_killed") {
    reasonBlocks.push(
      <div
        key="oom-sampling"
        className="rounded-md border bg-muted/40 p-3 text-xs text-muted-foreground"
      >
        {t("metrics.eventDetailOomSamplingNote")}
      </div>,
    );
  }

  return {
    actions: debugTargets ? (
      <>
        <Button asChild variant="outline" size="sm">
          <Link
            to={`${base}/$serviceId/logs`}
            params={{ serviceId }}
            search={debugTargets.logsSearch}
            target="_blank"
          >
            <ScrollText />
            {t("metrics.eventDetailViewAppLogs")}
          </Link>
        </Button>
        <Button asChild variant="outline" size="sm">
          <Link
            to={`${base}/$serviceId/metrics`}
            params={{ serviceId }}
            search={debugTargets.metricsSearch}
            target="_blank"
          >
            <ListFilter />
            {t("metrics.eventDetailFilterMetrics")}
          </Link>
        </Button>
      </>
    ) : undefined,
    details:
      reasonBlocks.length > 0
        ? [
            {
              label: null,
              value: <div className="flex flex-col gap-3">{reasonBlocks}</div>,
            },
          ]
        : [],
  };
}

function deployEventDetails(
  eventType: "deploy_started" | "deploy_ended",
  details: EventDetails,
  { t, serviceId, base, service, viewerEmail, deployState }: ServiceEventDetailsContext,
): EventTimelineDetails {
  const deployId = details?.deployId || undefined;
  const deploy = deployState?.state === "loaded" ? deployState.deploy : undefined;
  const loadingDeploy = deployState?.state === "loading";
  const effectiveStatus =
    deploy?.status || details?.fullDeployStatus || details?.deployStatus || "";
  const isLive = effectiveStatus === "live";

  const showRollback = Boolean(
    deployId && offersDashboardRollback(service?.type) && deploy && !isLive,
  );
  const canRollback = Boolean(
    deploy &&
      isRollbackableDeployStatus(deploy.status ?? "") &&
      rollbackBuildAvailable(deploy) !== false,
  );

  const actions = deployId ? (
    <>
      {viewDeployLogsButton(base, serviceId, deployId, t)}
      {showRollback ? (
        canRollback ? (
          <Button asChild variant="outline" size="sm">
            <Link
              to={`${base}/$serviceId/deploys/$deployId/rollback`}
              params={{ serviceId, deployId }}
              target="_blank"
            >
              <RotateCcw />
              {t("metrics.eventDetailRollback")}
            </Link>
          </Button>
        ) : (
          <Button variant="outline" size="sm" disabled>
            <RotateCcw />
            {t("metrics.eventDetailRollback")}
          </Button>
        )
      ) : null}
    </>
  ) : undefined;

  const rows: EventTimelineDetailRow[] = [];

  const statusNode = deployStatusBadge(
    eventType,
    deploy,
    loadingDeploy,
    effectiveStatus,
    t,
  );
  if (statusNode) {
    rows.push({ label: t("metrics.eventDetailStatus"), value: statusNode });
  }

  const commitSource = deployCommitSource(deploy, details, service, loadingDeploy);
  if (commitSource) {
    rows.push({ label: t("metrics.eventDetailSource"), value: commitSource });
  }

  if (eventType === "deploy_started") {
    const triggerNode = deployTriggerNode(
      deploy,
      details,
      serviceId,
      base,
      service,
      viewerEmail,
      loadingDeploy,
      t,
    );
    if (triggerNode) {
      rows.push({ label: t("metrics.eventDetailTrigger"), value: triggerNode });
    }
  }

  if (eventType === "deploy_ended") {
    const reasonNode = deployEndedReasonNode(
      deploy,
      details,
      serviceId,
      base,
      effectiveStatus,
      loadingDeploy,
      t,
    );
    if (reasonNode) {
      rows.push({ label: t("metrics.eventDetailReason"), value: reasonNode });
    }
  }

  const imageSource = deployImageSource(deploy, details);
  if (imageSource) {
    rows.push({ label: t("metrics.eventDetailSource"), value: imageSource });
  }

  if (deployId) {
    rows.push({
      label: t("metrics.eventDetailDeployId"),
      value: (
        <span className="inline-flex items-center gap-1">
          <code className="font-mono text-xs">{deployId}</code>
          <CopyButton
            value={deployId}
            label={t("metrics.eventDetailCopyDeployId")}
            successText={t("metrics.eventDetailDeployIdCopied")}
            errorText={t("metrics.eventDetailCopyFailed")}
          />
        </span>
      ),
    });
  }

  if (deployState?.state === "error") {
    rows.push({
      label: null,
      value: (
        <span className="text-muted-foreground">
          {t("metrics.eventDetailDeployLoadError")}
        </span>
      ),
    });
  }

  return { actions, details: rows };
}

function deployStatusBadge(
  eventType: "deploy_started" | "deploy_ended",
  deploy: SelectedDeployView | undefined,
  loadingDeploy: boolean,
  effectiveStatus: string,
  t: Translate,
): ReactNode {
  if (
    eventType === "deploy_started" &&
    deploy?.status &&
    !isTerminalDeployStatus(deploy.status)
  ) {
    return (
      <Badge variant="secondary">
        <Loader2 className="animate-spin" aria-hidden="true" />
        {t("metrics.eventDetailDeployStatusInProgress")}
      </Badge>
    );
  }
  if (
    effectiveStatus === "failed" ||
    isFailedDeployStatus(effectiveStatus)
  ) {
    return (
      <Badge variant="destructive">
        {t("metrics.eventDetailDeployStatusFailed")}
      </Badge>
    );
  }
  if (effectiveStatus === "canceled") {
    return (
      <Badge variant="secondary">
        <X aria-hidden="true" />
        {t("metrics.eventDetailDeployStatusCanceled")}
      </Badge>
    );
  }
  if (deploy?.status === "live") {
    return (
      <Badge variant="success">
        {t("metrics.eventDetailDeployStatusLive")}
      </Badge>
    );
  }
  if (deploy?.status === "deactivated") {
    return (
      <Badge variant="secondary">
        <Check aria-hidden="true" />
        {t("metrics.eventDetailDeployStatusPreviouslyLive")}
      </Badge>
    );
  }
  if (loadingDeploy) {
    return <Skeleton className="h-5 w-20" />;
  }
  if (effectiveStatus === "live" || effectiveStatus === "succeeded") {
    return (
      <Badge variant="success">
        {t("metrics.eventDetailDeployStatusLive")}
      </Badge>
    );
  }
  if (effectiveStatus === "deactivated") {
    return (
      <Badge variant="secondary">
        <Check aria-hidden="true" />
        {t("metrics.eventDetailDeployStatusPreviouslyLive")}
      </Badge>
    );
  }
  return null;
}

function deployCommitSource(
  deploy: SelectedDeployView | undefined,
  details: EventDetails,
  service: ServiceEventDetailsContext["service"],
  loadingDeploy: boolean,
): ReactNode {
  const commitId = deploy?.commitId || details?.commitId;
  const commitMessage = deploy?.commitMessage || details?.commitMessage;
  if (commitId) {
    const url =
      details?.commitUrl ||
      (service?.repo ? repoCommitUrl(service.repo, commitId) : null);
    return (
      <span className="line-clamp-3">
        <CommitSha commitId={commitId} url={url} />
        {commitMessage ? (
          <>
            {": "}
            <span title={commitMessage}>{commitMessage}</span>
          </>
        ) : null}
      </span>
    );
  }
  const hasImage = Boolean(deploy?.imageSha || deploy?.image || details?.image);
  if (loadingDeploy && !hasImage) {
    return <Skeleton className="h-4 w-56" />;
  }
  return null;
}

function deployImageSource(
  deploy: SelectedDeployView | undefined,
  details: EventDetails,
): ReactNode {
  if (deploy?.commitId || details?.commitId) return null;
  const imageSha = deploy?.imageSha;
  const image = deploy?.image || details?.image;
  const shortSha = shortImageDigest(imageSha);
  const ref = image ? imageDeployRef(image) || image : "";
  if (!shortSha && !ref) return null;
  return (
    <span className="inline-flex flex-wrap items-center gap-x-2 gap-y-1">
      {shortSha ? (
        <span className="font-mono text-xs" title={imageSha ?? undefined}>
          {shortSha}
        </span>
      ) : null}
      {ref ? (
        <span className="inline-flex items-center gap-1 text-muted-foreground">
          <Tag className="size-3.5 shrink-0" aria-hidden="true" />
          <span className="break-all">{ref}</span>
        </span>
      ) : null}
    </span>
  );
}

function deployTriggerNode(
  deploy: SelectedDeployView | undefined,
  details: EventDetails,
  serviceId: string,
  base: ServiceBase,
  service: ServiceEventDetailsContext["service"],
  viewerEmail: string | null,
  loadingDeploy: boolean,
  t: Translate,
): ReactNode {
  const trigger = details?.trigger;
  const clearCache = Boolean(trigger?.clearCache || deploy?.clearCache);
  const clearCacheNode = clearCache ? (
    <span className="ml-1 text-muted-foreground">
      {t("metrics.eventDetailBuildCacheCleared")}
    </span>
  ) : null;

  if (trigger) {
    if (trigger.firstBuild || (trigger.deployedByRender && !trigger.rollback)) {
      return (
        <span className="inline-flex flex-wrap items-center">
          <span>{t("metrics.eventDeployStarted")}</span>
          {clearCacheNode}
        </span>
      );
    }
    const serverRollback = offersDashboardRollback(service?.type);
    const hasDisplayableTrigger = Boolean(
      trigger.envUpdated ||
        trigger.updatedProperty ||
        trigger.newCommit ||
        (trigger.rollback && serverRollback) ||
        trigger.manual ||
        trigger.withApiKey ||
        trigger.deployHook,
    );
    if (!hasDisplayableTrigger) return clearCacheNode;
    const person =
      trigger.user?.email ?? deploy?.triggerDetails?.user?.email ?? null;
    const avatarURL =
      trigger.user?.avatarDownload?.url ??
      deploy?.triggerDetails?.user?.avatarDownload?.url ??
      null;
    return (
      <span className="inline-flex flex-wrap items-center">
        <EventDeployTrigger
          trigger={trigger}
          serviceId={serviceId}
          base={base}
          serverRollback={serverRollback}
          usesLinkedBuild={Boolean(details?.buildId || deploy?.buildId)}
          person={person}
          viewerEmail={viewerEmail}
          avatarURL={avatarURL}
        />
        {clearCacheNode}
      </span>
    );
  }

  if (loadingDeploy) {
    return <Skeleton className="h-4 w-40" />;
  }

  if (deploy?.trigger) {
    const label = deployTriggerLabel(
      {
        trigger: deploy.trigger,
        rollbackOf: deploy.rollbackOf ?? undefined,
        triggerType: deploy.triggerDetails?.type ?? undefined,
        triggerUserAgent: deploy.triggerDetails?.userAgent,
      },
      t as (key: string, values?: Record<string, string>) => string,
    );
    return (
      <span className="inline-flex flex-wrap items-center">
        <span>{label}</span>
        {clearCacheNode}
      </span>
    );
  }

  return null;
}

function deployEndedReasonNode(
  deploy: SelectedDeployView | undefined,
  details: EventDetails,
  serviceId: string,
  base: ServiceBase,
  effectiveStatus: string,
  loadingDeploy: boolean,
  t: Translate,
): ReactNode {
  const failed =
    effectiveStatus === "failed" || isFailedDeployStatus(effectiveStatus);
  if (failed) {
    const reason = deploy?.failureReason || details?.failureReason || "";
    const template = toDeployReasonTemplate(
      deploy?.failureReasonTemplate ?? details?.failureReasonTemplate,
    );
    if (reason || template) {
      return (
        <DeployFailureReason
          reason={reason}
          template={template}
          className="text-sm"
        />
      );
    }
    const structured = structuredDeployFailure(details?.reason, t);
    if (structured) {
      return <p className="text-sm text-destructive">{structured}</p>;
    }
    if (loadingDeploy) {
      return <Skeleton className="h-4 w-56" />;
    }
    return null;
  }

  if (effectiveStatus === "canceled") {
    const canceledBy = deploy?.canceledBy ?? details?.reason?.canceledBy ?? null;
    const viaApi = Boolean(
      deploy?.canceledWithApiKey ?? details?.reason?.canceledWithApiKey,
    );
    const reason = deploy?.cancelReason || details?.cancelReason || "";
    let template: DeployReasonTemplate | null = toDeployReasonTemplate(
      deploy?.cancelReasonTemplate ?? details?.cancelReasonTemplate,
    );
    const newDeployId = details?.reason?.newDeploy?.id;
    if (!template && !reason && newDeployId) {
      template = {
        code: "superseded_by",
        params: { deploy: newDeployId },
        remainder: "",
        parts: [],
      };
    }
    if (canceledBy || reason || template) {
      return (
        <DeployCancelText
          serviceId={serviceId}
          base={base}
          canceledBy={
            canceledBy?.email
              ? {
                  email: canceledBy.email,
                  avatarURL: canceledBy.avatarDownload?.url ?? null,
                }
              : null
          }
          viaApi={viaApi}
          reason={reason}
          template={template}
          className="text-sm text-foreground"
        />
      );
    }
    const newBuildId = details?.reason?.newBuild?.id;
    if (newBuildId) {
      return (
        <p className="text-sm">
          {withNodes(
            { build: <code className={INLINE_CODE_CLASS}>{newBuildId}</code> },
            (values) =>
              t("metrics.eventDetailCanceledWhenBuildStarted", values),
          )}
        </p>
      );
    }
    if (viaApi) {
      return <p className="text-sm">{t("metrics.eventDetailCanceledViaApi")}</p>;
    }
    if (loadingDeploy) {
      return <Skeleton className="h-4 w-56" />;
    }
  }

  return null;
}

function structuredDeployFailure(
  reason: NonNullable<EventDetails>["reason"] | undefined,
  t: Translate,
): string | null {
  const f = reason?.failure;
  // A build-failed deploy reports its build's failure (w6/396): its exit, not
  // an instance's.
  if (reason?.buildFailed?.id) {
    return f?.nonZeroExit != null
      ? t("metrics.eventDetailBuildExited", { exitCode: f.nonZeroExit })
      : t("metrics.eventDetailBuildFailedUnknown");
  }
  if (f?.oomKilled) {
    const limit = f.oomKilled.memoryLimit || null;
    return t(
      eventReasonKey("server_failed", "oom_killed", limit) as Parameters<
        Translate
      >[0],
      { memory: limit ? formatInstanceMemory(limit) : "" },
    );
  }
  if (f?.evicted) {
    return t(
      eventReasonKey(
        "server_failed",
        "evicted",
        null,
        f.evictionReason || null,
      ) as Parameters<Translate>[0],
      { result: f.evictionReason ?? "" },
    );
  }
  if (f?.earlyExit) {
    return t("services.eventsReason.early_exit");
  }
  if (f?.nonZeroExit != null) {
    return t("services.eventsReason.instance.non_zero_exit", {
      exitCode: f.nonZeroExit,
    });
  }
  if (f?.timedOutSeconds != null) {
    return t("metrics.eventDetailDeployTimedOut", {
      seconds: f.timedOutSeconds,
    });
  }
  return null;
}
