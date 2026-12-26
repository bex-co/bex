import { useEffect } from "react";
import {
  toDeployReasonTemplate,
  type DeployReasonTemplate,
} from "@/features/deploys/lib/deploy-reason";
import { useQuery } from "@apollo/client/react";
import { resourceNotFound } from "@/common/lib/resource-read-state";
import {
  RESOURCE_POLL_INTERVAL_MS,
  skipPollWhenHidden,
} from "@/common/lib/polling";
import { DeployDocument, type DeployQuery } from "@/graphql/definitions";
import { isTerminalDeployStatus } from "@/features/deploys/lib/deploy-status";

/** How often to re-poll a non-terminal deploy (build/update in flight). */
const POLL_INTERVAL_MS = 3000;

/**
 * How long after a cancellation to keep polling for the verdict of a
 * pre-deploy step that may still be running (w4/m198): the step's Job has a
 * 10-minute deadline (operator internal/predeploy), plus reconcile slack. A
 * step that was actually stopped keeps reading "canceled", so this bound — not
 * the verdict — is what ends the poll for it.
 */
const STEP_SETTLE_MS = 12 * 60 * 1000;

export interface DeployView {
  id: string;
  status: string;
  trigger: string;
  image: string;
  /**
   * The digest `image` resolved to when the deploy went live (Render's
   * image.sha, w8/m122); "" while unknown and for a Git-backed deploy.
   */
  imageSha: string;
  rollbackOf: string;
  /**
   * False when the build this deploy ran on is no longer kept, so it cannot
   * be rolled back to: the registry no longer holds it (w8/m156), or it is a
   * Free web service's build 7 days old (w41/m5). Null from an older server.
   */
  buildAvailable: boolean | null;
  /**
   * True when the deploy was built for a runtime other than the service's
   * current one, so it cannot be rolled back to (w41/m5). Null from an older
   * server.
   */
  runtimeChanged: boolean | null;
  /**
   * False when the commands, env vars and secret files the deploy ran with are
   * no longer stored, so it cannot be rolled back to (w34-routine/653). Null
   * from an older server.
   */
  settingsAvailable: boolean | null;
  /** The Build Source build (`bld-…`) this deploy ran, or "" when not from a Build Source. */
  buildId?: string;
  /** The resolved commit this deploy ran (w9/001 + w2/m42); "" when unresolved. */
  commitId: string;
  commitMessage: string;
  /** Git author timestamp of the commit (w2/m42); null when unavailable. */
  commitCreatedAt: string | null;
  createdAt: string | null;
  updatedAt: string | null;
  startedAt: string | null;
  finishedAt: string | null;
  preDeployStatus: string;
  /**
   * The Blueprint's one-time initialDeployHook, which runs after this deploy
   * went live (w33/m435): "running" | "succeeded" | "failed", or "" when it
   * did not run for this deploy. It never changes `status`.
   */
  initialDeployHookStatus: string;
  /** When that run ended; null while it runs or when there was none. */
  initialDeployHookFinishedAt: string | null;
  /** Actionable cause of a failed deploy (w9/011); "" unless it failed. */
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
  /*
   * The facts the deploy page's Notices read (w1/m659), read by the detail
   * query only: absent on a list row.
   */
  /** The deploy cleared the build cache ("Build cache cleared"). */
  clearCache?: boolean;
  /** A settings deploy that moved the service to the free plan. */
  isTransitionToFreeTier?: boolean;
  /** The Blueprint (exs-…) and sync (exe-…) that opened it; null otherwise. */
  blueprintId?: string | null;
  blueprintSyncId?: string | null;
  /** The rollout budget a failed deploy ran out of, in seconds; null otherwise. */
  timedOutSeconds?: number | null;
  /** A port bex reserves (18012, 18013, 19099) its instance serves HTTP on. */
  reservedPort?: number | null;
  /**
   * Who triggered it (Render's triggerDetails.user, w1/m756): their email and
   * uploaded avatar. Null when no person did, or the caller may not read
   * people; the Trigger fact then shows the trigger's label.
   */
  triggerUser?: DeployUser | null;
  /**
   * Render's triggerDetails.type (w1/m805): "api" for a deploy opened with an
   * API key or token, else the trigger's Render kind; "" from an older
   * server, which keeps the wording `trigger` gives.
   */
  triggerType?: string;
  /** The client an API deploy came from (Render's userAgent), else null. */
  triggerUserAgent?: string | null;
  /**
   * Who canceled it (Render's canceledBy, w1/m762), as triggerUser. Null when
   * no person did, or the caller may not read people; the Notices then have
   * no entry for a cancel with no reason of its own.
   */
  canceledBy?: DeployUser | null;
  /** An API key asked for the cancel (Render's canceledWithApiKey). */
  canceledWithApiKey?: boolean;
}

/** A person a deploy names: who triggered it, or who canceled it. */
export interface DeployUser {
  email: string;
  /** Their uploaded avatar, else null (their Gravatar or monogram shows). */
  avatarURL: string | null;
}

export interface UseDeployResult {
  deploy: DeployView | null;
  /** True only on the first load, before any deploy has been resolved. */
  loading: boolean;
  error: Error | undefined;
  /** True once bex-api resolved the query and found no such deploy. */
  notFound: boolean;
  /** Re-read the deploy, e.g. to retry after a failed refresh. */
  refetch: () => void;
}

/**
 * Reads bex-api's `deploy(serviceId, deployId)` (w9/m1/t001) — the deploy
 * detail page's header data. Polls every 3s while the deploy is non-terminal
 * so the header/log window follows each observed phase, and stops once it is
 * terminal — except a canceled deploy whose pre-deploy step may still settle
 * its verdict, which is read for that step's bounded lifetime (w4/m198), a
 * Live deploy, which a later deploy will replace (w4/262), and a deploy whose
 * initial deploy hook is still running, which a later deploy does not stop
 * (w33/m435).
 */
export function useDeploy(
  serviceId: string,
  deployId: string,
): UseDeployResult {
  const {
    data,
    loading,
    error,
    previousData,
    startPolling,
    stopPolling,
    refetch,
  } = useQuery(DeployDocument, {
    variables: { serviceId, deployId },
    fetchPolicy: "cache-and-network",
    errorPolicy: "all",
    pollInterval: POLL_INTERVAL_MS,
    skipPollAttempt: skipPollWhenHidden,
  });

  const deploy = toDeployView(data?.deploy ?? previousData?.deploy ?? null);
  const notFound = resourceNotFound(deploy, loading, error);

  const status = deploy?.status ?? "";
  const preDeployStatus = deploy?.preDeployStatus ?? "";
  const hookRunning = deploy?.initialDeployHookStatus === "running";
  const finishedAt = deploy?.finishedAt ?? null;
  useEffect(() => {
    if (!isTerminalDeployStatus(status)) return;
    // Live ends the rollout, not the record: the next deploy turns it
    // Deactivated (and so rollbackable), so keep reading at the baseline. A
    // deploy replaced while its initial deploy hook runs is read on until the
    // hook ends: the log window stays open exactly that long.
    if (status === "live" || hookRunning) {
      startPolling(RESOURCE_POLL_INTERVAL_MS);
      return;
    }
    // Keep reading it even when this deploy is no longer the service's latest.
    if (status === "canceled" && preDeployStatus === "canceled" && finishedAt) {
      const remaining = Date.parse(finishedAt) + STEP_SETTLE_MS - Date.now();
      if (remaining > 0) {
        const timer = setTimeout(stopPolling, remaining);
        return () => clearTimeout(timer);
      }
    }
    stopPolling();
  }, [
    status,
    preDeployStatus,
    hookRunning,
    finishedAt,
    startPolling,
    stopPolling,
  ]);

  return {
    deploy,
    loading: loading && !deploy,
    error: notFound ? undefined : error,
    notFound,
    refetch: () => void refetch(),
  };
}

function toDeployView(
  d: DeployQuery["deploy"] | null | undefined,
): DeployView | null {
  if (!d || !d.id) return null;
  return {
    id: d.id,
    status: d.status ?? "",
    trigger: d.trigger ?? "",
    image: d.image ?? "",
    imageSha: d.imageSha ?? "",
    rollbackOf: d.rollbackOf ?? "",
    buildAvailable: d.buildAvailable ?? null,
    runtimeChanged: d.runtimeChanged ?? null,
    settingsAvailable: d.settingsAvailable ?? null,
    buildId: d.buildId ?? "",
    commitId: d.commitId ?? "",
    commitMessage: d.commitMessage ?? "",
    commitCreatedAt: d.commitCreatedAt || null,
    createdAt: d.createdAt ?? null,
    updatedAt: d.updatedAt ?? null,
    startedAt: d.startedAt || null,
    finishedAt: d.finishedAt || null,
    preDeployStatus: d.preDeployStatus ?? "",
    initialDeployHookStatus: d.initialDeployHookStatus ?? "",
    initialDeployHookFinishedAt: d.initialDeployHookFinishedAt || null,
    failureReason: d.failureReason ?? "",
    cancelReason: d.cancelReason ?? "",
    stallReason: d.stallReason ?? "",
    failureReasonTemplate: toDeployReasonTemplate(d.failureReasonTemplate),
    stallReasonTemplate: toDeployReasonTemplate(d.stallReasonTemplate),
    cancelReasonTemplate: toDeployReasonTemplate(d.cancelReasonTemplate),
    clearCache: d.clearCache,
    isTransitionToFreeTier: d.isTransitionToFreeTier,
    blueprintId: d.blueprintId ?? null,
    blueprintSyncId: d.blueprintSyncId ?? null,
    timedOutSeconds: d.timedOutSeconds ?? null,
    reservedPort: d.reservedPort ?? null,
    triggerUser: toDeployUser(d.triggerDetails?.user),
    ...toTriggerOrigin(d.triggerDetails),
    canceledBy: toDeployUser(d.canceledBy),
    canceledWithApiKey: d.canceledWithApiKey,
  };
}

/** Render's triggerDetails.type and userAgent from a deploy read (w1/m805):
 *  "" and null from a server older than them. */
export function toTriggerOrigin(
  details: { type: string; userAgent: string | null } | null | undefined,
): { triggerType: string; triggerUserAgent: string | null } {
  return {
    triggerType: details?.type ?? "",
    triggerUserAgent: details?.userAgent || null,
  };
}

/** A person a deploy read names (`triggerDetails.user`, `canceledBy`), or
 *  null when it names none or has no email. */
export function toDeployUser(
  user:
    | {
        email: string | null;
        avatarDownload: { url: string | null } | null;
      }
    | null
    | undefined,
): DeployUser | null {
  return user?.email
    ? { email: user.email, avatarURL: user.avatarDownload?.url ?? null }
    : null;
}
