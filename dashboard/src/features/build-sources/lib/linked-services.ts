import type { LinkedServicesQuery } from "@/graphql/definitions";
import type { Translate } from "@/common/hooks/use-translations";
import { shownName } from "@/common/lib/utils/shown-name";
import type { en } from "@/i18n";
import { isCronType } from "@/features/services/lib/service-type";
import { isSuspended } from "@/features/services/lib/status";

/*
 * The rows and results of Render's "Rebuild and deploy" dialog (w3/177), as
 * its dashboard bundle computes them (entry `index-0k7AM4em.js`, read
 * 2026-12-03): which linked services a build can deploy to, which start
 * selected, and what each one's deploy did.
 */

/** Render's Auto-Deploy triggers under which a new build deploys by itself
 *  (its Push and CommitGreen). */
const AUTO_DEPLOY_ON = new Set(["commit", "checksPass"]);

/**
 * Why a build cannot deploy to a linked service, by who suspended it, in the
 * order Render checks: its owner (`resume`), the platform (`byPlatform`), or
 * nobody the answer names (`suspended`).
 */
export type DeployBlockedReason = "resume" | "byPlatform" | "suspended";

export interface LinkedServiceRow {
  id: string;
  name: string;
  /** False when the workspace's services did not hold it: its status and
   *  Auto-Deploy are unknown, and the server decides whether it deploys. */
  known: boolean;
  /** Render's service type; "" when unknown. */
  type: string;
  plan: string | null;
  phase: string;
  suspended: boolean;
  /** off | commit | checksPass; null when unknown. */
  autoDeployTrigger: string | null;
  isAutoDeployOn: boolean;
  /** Null when a build can deploy to it. */
  deployBlockedReason: DeployBlockedReason | null;
}

/** One build of the source, as the Build column counts it. */
export interface LinkedSourceBuild {
  id: string;
  createdAt: string | null;
  /** Render's buildRun status; "" when the build has none. */
  status: string;
}

type ServiceNode = NonNullable<
  NonNullable<LinkedServicesQuery["services"]>[number]
>;

function blockedReason(service: ServiceNode): DeployBlockedReason | null {
  if (!isSuspended(service.suspended)) return null;
  const by = service.suspenders ?? [];
  if (by.includes("user")) return "resume";
  if (by.includes("billing") || by.includes("stuck_crashlooping")) {
    return "byPlatform";
  }
  return "suspended";
}

/**
 * Why a build cannot deploy to a suspended ServiceView, in the same order
 * `blockedReason` checks Render's suspenders (`user`, platform hold, fallback).
 */
export function serviceDeployBlockedReason(service: {
  suspended: boolean;
  manuallySuspended?: boolean;
  billingSuspended?: boolean;
  crashLoopSuspended?: boolean;
}): DeployBlockedReason | null {
  if (!service.suspended) return null;
  if (service.manuallySuspended) return "resume";
  if (service.billingSuspended || service.crashLoopSuspended) {
    return "byPlatform";
  }
  return "suspended";
}

const DEPLOY_BLOCKED_KEY: Record<
  DeployBlockedReason,
  { service: keyof typeof en; cronJob: keyof typeof en }
> = {
  resume: {
    service: "buildSources.deployBlockedResumeService",
    cronJob: "buildSources.deployBlockedResumeCronJob",
  },
  byPlatform: {
    service: "buildSources.deployBlockedByPlatformService",
    cronJob: "buildSources.deployBlockedByPlatformCronJob",
  },
  suspended: {
    service: "buildSources.deployBlockedSuspendedService",
    cronJob: "buildSources.deployBlockedSuspendedCronJob",
  },
};

/** Locale key naming why a suspended service or cron job cannot deploy a build. */
export function deployBlockedMessageKey(
  reason: DeployBlockedReason,
  serviceType: string,
): keyof typeof en {
  return DEPLOY_BLOCKED_KEY[reason][
    isCronType(serviceType) ? "cronJob" : "service"
  ];
}

/** A build can deploy to the row's service. */
export function isDeployable(row: LinkedServiceRow): boolean {
  return row.deployBlockedReason === null;
}

/**
 * The dialog's rows: the source's linked services with the workspace's facts
 * about each, the page's own service first, then the ones a build can deploy
 * to, then by name.
 */
export function linkedServiceRows(
  data: LinkedServicesQuery | undefined,
  currentServiceId: string,
): LinkedServiceRow[] {
  const services = new Map(
    (data?.services ?? []).flatMap((s) => (s?.id ? [[s.id, s] as const] : [])),
  );
  const rows = (data?.buildSource?.serviceLinks ?? []).flatMap((link) => {
    if (!link?.id) return [];
    const service = services.get(link.id);
    const trigger = service
      ? (service.autoDeployTrigger ?? (service.autoDeploy ? "commit" : "off"))
      : null;
    const row: LinkedServiceRow = {
      id: link.id,
      name: shownName(
        service?.displayName || service?.name || link.name,
        link.id,
      ),
      known: service !== undefined,
      type: service?.type ?? "",
      plan: service?.plan ?? null,
      phase: service?.phase ?? "",
      suspended: service ? isSuspended(service.suspended) : false,
      autoDeployTrigger: trigger,
      isAutoDeployOn: trigger !== null && AUTO_DEPLOY_ON.has(trigger),
      deployBlockedReason: service ? blockedReason(service) : null,
    };
    return [row];
  });
  return rows.sort((a, b) => {
    if (a.id === currentServiceId) return -1;
    if (b.id === currentServiceId) return 1;
    const deployable = Number(isDeployable(b)) - Number(isDeployable(a));
    return deployable === 0 ? a.name.localeCompare(b.name) : deployable;
  });
}

/**
 * The services the dialog opens with selected: every one a build can deploy
 * to that has Auto-Deploy on, and the page's own.
 */
export function defaultSelectedIds(
  rows: readonly LinkedServiceRow[],
  currentServiceId: string,
): string[] {
  return rows
    .filter(
      (row) =>
        isDeployable(row) &&
        (row.isAutoDeployOn || row.id === currentServiceId),
    )
    .map((row) => row.id);
}

/** The source's builds from the dialog's read, newest first. */
export function linkedSourceBuilds(
  data: LinkedServicesQuery | undefined,
): LinkedSourceBuild[] {
  return (data?.builds ?? []).flatMap((build) =>
    build?.id
      ? [
          {
            id: build.id,
            createdAt: build.createdAt ?? null,
            status: build.buildRun?.status ?? "",
          },
        ]
      : [],
  );
}

/**
 * How many of the source's succeeded builds are newer than the one a service
 * runs; 0 when it runs the newest build, or one the read's page of builds
 * does not hold.
 */
export function buildsBehind(
  runningBuildId: string | null,
  builds: readonly LinkedSourceBuild[],
): number {
  if (!runningBuildId || builds.length === 0) return 0;
  if (builds[0].id === runningBuildId) return 0;
  const running = builds.find((build) => build.id === runningBuildId);
  const since = Date.parse(running?.createdAt ?? "");
  if (Number.isNaN(since)) return 0;
  return builds.filter(
    (build) =>
      build.id !== runningBuildId &&
      build.status === "succeeded" &&
      Date.parse(build.createdAt ?? "") > since,
  ).length;
}

/** Why a selected service's deploy did not start. */
export type NotStartedReason = "suspended" | "deploysShutOff" | "unknown";

export type DeployResult =
  | { status: "starting" }
  | { status: "started"; deployId: string }
  /** Its deploy waits behind one in progress (the workspace's Overlapping
   *  Deploy Policy is Wait) and starts when that one ends. */
  | { status: "queued" }
  | {
      status: "notStarted";
      reason: NotStartedReason;
      /** The server's own words, when it refused the whole build. */
      message?: string;
    };

export type DeployResults = Record<string, DeployResult>;

const SKIP_REASONS: Record<string, NotStartedReason> = {
  suspended: "suspended",
  deploys_shut_off: "deploysShutOff",
};

/**
 * What a build did with each service it was asked to deploy to: the deploy it
 * started, the deploy it queued behind one in progress, the reason it skipped
 * the service, or none of these, which reads as a deploy that could not start
 * (Render's, in its bundle `index-CYsHuhmY.js`, read 2026-12-21).
 */
export function deployResults(
  requested: readonly string[],
  build: {
    deploys: readonly { serviceId: string; deployId: string }[];
    queuedServices: readonly { serviceId: string }[];
    skippedServices: readonly { serviceId: string; reason: string }[];
  },
): DeployResults {
  const results: DeployResults = {};
  for (const { serviceId, deployId } of build.deploys) {
    results[serviceId] = { status: "started", deployId };
  }
  for (const { serviceId } of build.queuedServices) {
    results[serviceId] = { status: "queued" };
  }
  for (const { serviceId, reason } of build.skippedServices) {
    results[serviceId] = {
      status: "notStarted",
      reason: SKIP_REASONS[reason.toLowerCase()] ?? "unknown",
    };
  }
  for (const id of requested) {
    results[id] ??= { status: "notStarted", reason: "unknown" };
  }
  return results;
}

/** Every requested service's deploy failed to start, with the server's
 *  reason when it gave one. */
export function refusedResults(
  requested: readonly string[],
  message: string,
): DeployResults {
  return Object.fromEntries(
    requested.map((id) => [
      id,
      {
        status: "notStarted",
        reason: "unknown",
        ...(message ? { message } : {}),
      } satisfies DeployResult,
    ]),
  );
}

export function isStarted(
  result: DeployResult | undefined,
): result is Extract<DeployResult, { status: "started" }> {
  return result?.status === "started";
}

/** The service's deploy started or waits its turn: either way it will run,
 *  so the dialog counts it as sent (Render's). */
export function isStartedOrQueued(result: DeployResult | undefined): boolean {
  return result?.status === "started" || result?.status === "queued";
}

/**
 * Render's toast once a run's deploys are all started or queued: "Started N
 * deploys", "Queued N deploys behind a deploy in progress", or both.
 */
export function deploysStartedMessage(
  t: Translate,
  results: DeployResults,
): string {
  const all = Object.values(results);
  const started = all.filter(isStarted).length;
  const queued = all.filter((result) => result.status === "queued").length;
  if (queued === 0) return t("buildSources.rebuildStarted", { count: started });
  if (started === 0) return t("buildSources.rebuildQueued", { count: queued });
  return t("buildSources.rebuildStartedAndQueued", {
    count: queued,
    started: t("buildSources.rebuildStartedCount", { count: started }),
  });
}

export function notStartedCount(results: DeployResults): number {
  return Object.values(results).filter(
    (result) => result.status === "notStarted",
  ).length;
}
