import type {
  DeployUser,
  DeployView,
} from "@/features/deploys/hooks/use-deploy";
import { isFailedDeployStatus } from "./deploy-status";

/**
 * One entry of a deploy page's Notices (w1/m659): Render's list under the
 * deploy header that says why the deploy looks the way it does.
 * docs/render-artifacts/deploy-detail-page.md § Notices records each entry's
 * words, condition and link as Render's bundle has them.
 */
export type DeployNotice =
  | { kind: "failure"; troubleshoot: boolean }
  | { kind: "rebuildLinked"; source: RebuildSource }
  | { kind: "buildCacheCleared" }
  | { kind: "freePlan" }
  | { kind: "maintenance" }
  | { kind: "rolledBackTo"; deployId: string }
  | { kind: "buildGone" }
  | { kind: "settingsGone" }
  | { kind: "syncedFrom"; blueprintId: string }
  | { kind: "canceledBy"; user: DeployUser; viaApi: boolean }
  | { kind: "cancel"; supersede: boolean; policyLink: boolean }
  | { kind: "queued"; deployId: string; policyLink: boolean }
  | { kind: "healthCheck"; timedOut: boolean; address: string | null }
  | { kind: "stall" };

/** A workspace's Overlapping Deploy Policy, or null while unread. */
export type OverlapPolicy = "wait" | "override" | null;

/** The Build Source a failed build's deploy offers to rebuild (w3/177). */
export interface RebuildSource {
  id: string;
  name: string;
}

export interface DeployNoticeFacts {
  /** The service's Health Check Path, "" or null for none. */
  healthCheckPath?: string | null;
  /** The port its health check reaches, when known. */
  port?: number | null;
  /** A queued deploy's in-progress deploy, from the service's deploys. */
  inProgressDeployId?: string | null;
  policy: OverlapPolicy;
  /** The Build Source whose failed build this latest deploy ran, when the
   *  service still builds from it (rebuildLinkedSource). */
  rebuildSource?: RebuildSource | null;
}

/** Render's in-progress deploy statuses, the queued deploy's blocker. */
const IN_PROGRESS_DEPLOY_STATUSES = [
  "created",
  "build_in_progress",
  "pre_deploy_in_progress",
  "update_in_progress",
];

/** The cancel reasons a newer deploy's start left: Render's newDeploy. */
const SUPERSEDE_CODES = new Set([
  "superseded_by",
  "superseded_by_newer_release",
]);

/** The facts deciding which reads a deploy's Notices make beyond it. */
type NoticeReadFacts = {
  status?: string | null;
  cancelReasonTemplate?: { code?: string | null } | null;
  buildId?: string | null;
};

/** A deploy a newer deploy's start canceled. */
function isSupersededDeploy(deploy: NoticeReadFacts): boolean {
  return SUPERSEDE_CODES.has(deploy.cancelReasonTemplate?.code ?? "");
}

/**
 * The reads a deploy's Notices make beyond the deploy itself: a queued
 * deploy's in-progress blocker, for it or a superseded deploy the
 * workspace's Overlapping Deploy Policy, and for a failed deploy of a Build
 * Source's build (`rebuild`, w3/177) that build, the Build Source and the
 * service's latest deploy. The page's hook and its route loader
 * (deploy-page-prefetch.ts) both decide by this, so the loader warms exactly
 * what the page reads.
 */
export function noticeReads(
  deploy: NoticeReadFacts,
  /** The Build Source the service builds from now, if any. */
  serviceBuildSourceId?: string | null,
): {
  blocker: boolean;
  policy: boolean;
  rebuild: boolean;
} {
  const blocker = deploy.status === "queued";
  return {
    blocker,
    policy: blocker || isSupersededDeploy(deploy),
    rebuild:
      isFailedDeployStatus(deploy.status ?? "") &&
      !!deploy.buildId &&
      !!serviceBuildSourceId,
  };
}

/** The service's in-progress deploys, where a queued deploy's blocker is. */
export function inProgressDeploysVariables(serviceId: string) {
  return { serviceId, status: IN_PROGRESS_DEPLOY_STATUSES, limit: 5 };
}

/** The service's newest deploy, the read its header's deploy badge makes
 *  (useLatestDeploy), so the two share one cache entry. */
export function latestDeployVariables(serviceId: string) {
  return { serviceId, limit: 1 };
}

/**
 * The Build Source a deploy's page offers to rebuild (w3/177), Render's
 * `retryLinkedServices`: the deploy failed, it is the service's latest, and
 * the build it ran is a failed build of the Build Source the service still
 * builds from. Null otherwise, and until every fact has been read. Render
 * also asks for its `artifact_reuse` flag; bex shows Build Sources to every
 * workspace.
 */
export function rebuildLinkedSource(
  deploy: Pick<DeployView, "id" | "status" | "buildId">,
  facts: {
    serviceBuildSourceId: string | null | undefined;
    /** The deploy's build, read from that Build Source. */
    build: { buildSourceId: string; status: string } | null | undefined;
    latestDeployId: string | null | undefined;
    /** The Build Source the page's header already reads. */
    source: RebuildSource | null | undefined;
  },
): RebuildSource | null {
  const { serviceBuildSourceId, build, latestDeployId, source } = facts;
  if (!noticeReads(deploy, serviceBuildSourceId).rebuild) return null;
  if (build?.status !== "failed") return null;
  if (build.buildSourceId !== serviceBuildSourceId) return null;
  if (latestDeployId !== deploy.id) return null;
  if (source?.id !== serviceBuildSourceId) return null;
  return { id: source.id, name: source.name };
}

/** The reasons that are bex's own failure, Render's `INTERNAL` step. */
const INTERNAL_FAILURES = ["platform_error", "image_pull_internal_failed"];

/**
 * The Notices for deploy, in Render's order. Each entry stands only when its
 * fact does; an empty list is a page with no Notices section.
 */
export function deployNotices(
  deploy: DeployView,
  facts: DeployNoticeFacts,
): DeployNotice[] {
  const notices: DeployNotice[] = [];
  if (deploy.failureReason) {
    // Render leaves its troubleshooting docs off an internal failure.
    notices.push({
      kind: "failure",
      troubleshoot: !INTERNAL_FAILURES.includes(
        deploy.failureReasonTemplate?.code ?? "",
      ),
    });
  }
  if (facts.rebuildSource) {
    notices.push({ kind: "rebuildLinked", source: facts.rebuildSource });
  }
  if (deploy.clearCache) notices.push({ kind: "buildCacheCleared" });
  if (deploy.isTransitionToFreeTier) notices.push({ kind: "freePlan" });
  if (deploy.trigger === "deployed_by_render") {
    notices.push({ kind: "maintenance" });
  }
  if (deploy.rollbackOf) {
    notices.push({ kind: "rolledBackTo", deployId: deploy.rollbackOf });
  }
  if (deploy.status === "deactivated" && deploy.buildAvailable === false) {
    notices.push({ kind: "buildGone" });
  } else if (
    deploy.status === "deactivated" &&
    deploy.settingsAvailable === false
  ) {
    // bex's own entry (w34-routine/653), as Render's says why it offers none.
    notices.push({ kind: "settingsGone" });
  }
  if (deploy.trigger === "blueprint" && deploy.blueprintId) {
    notices.push({ kind: "syncedFrom", blueprintId: deploy.blueprintId });
  }
  // Render's cancel entry names the person who canceled the deploy before
  // any other cause (w1/m762), and a cancel that names neither a person nor
  // a reason has no entry, as Render's `unknown` cancel has none.
  if (deploy.canceledBy) {
    notices.push({
      kind: "canceledBy",
      user: deploy.canceledBy,
      viaApi: deploy.canceledWithApiKey === true,
    });
  } else if (deploy.cancelReason) {
    const supersede = isSupersededDeploy(deploy);
    notices.push({
      kind: "cancel",
      supersede,
      policyLink: supersede && facts.policy === "override",
    });
  }
  if (deploy.status === "queued" && facts.inProgressDeployId) {
    notices.push({
      kind: "queued",
      deployId: facts.inProgressDeployId,
      policyLink: facts.policy === "wait",
    });
  }
  if (facts.healthCheckPath) {
    const address = facts.port
      ? `0.0.0.0:${facts.port}${facts.healthCheckPath}`
      : null;
    if (deploy.status === "update_in_progress") {
      notices.push({ kind: "healthCheck", timedOut: false, address });
    } else if (isFailedDeployStatus(deploy.status) && deploy.timedOutSeconds) {
      notices.push({ kind: "healthCheck", timedOut: true, address });
    }
  }
  if (deploy.stallReason) notices.push({ kind: "stall" });
  return notices;
}

/** The ports bex reserves, as Render's warning lists them. */
export const RESERVED_PORTS = [18012, 18013, 19099] as const;

/**
 * The reserved port Render's warning names (w1/m659): a deploy in progress or
 * failed, on a free plan, whose instance serves HTTP on a reserved port; null
 * otherwise.
 */
export function reservedPortWarning(
  deploy: DeployView,
  plan: string | null | undefined,
): number | null {
  if (plan !== "free" || !deploy.reservedPort) return null;
  if (
    deploy.status !== "update_in_progress" &&
    !isFailedDeployStatus(deploy.status)
  ) {
    return null;
  }
  return deploy.reservedPort;
}
