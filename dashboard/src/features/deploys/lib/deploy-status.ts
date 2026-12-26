// Deploy-status → badge/label mapping shared by the Events tab (deploy history
// rows) and the deploy detail page's header (w9/m1) — one place so the two
// surfaces can't drift on what a status badge looks like.

import { isCronType } from "@/features/services/lib/service-type";

export type DeployBadgeVariant =
  "default" | "secondary" | "destructive" | "outline";

/** Terminal values in Render's eleven-state deploy vocabulary. */
const TERMINAL_STATUSES = new Set([
  "build_failed",
  "canceled",
  "deactivated",
  "live",
  "pre_deploy_failed",
  "update_failed",
]);

export function isTerminalDeployStatus(status: string): boolean {
  return TERMINAL_STATUSES.has(status);
}

const CANCELABLE_STATUSES = new Set([
  "created",
  "queued",
  "build_in_progress",
  "pre_deploy_in_progress",
  "update_in_progress",
]);

export function isCancelableDeployStatus(status: string): boolean {
  return CANCELABLE_STATUSES.has(status);
}

/** Render's one `FAILED`, which bex splits by the step that failed. */
export const FAILED_DEPLOY_STATUSES = [
  "build_failed",
  "pre_deploy_failed",
  "update_failed",
] as const;

const FAILED_STATUSES = new Set<string>(FAILED_DEPLOY_STATUSES);

export function isFailedDeployStatus(status: string): boolean {
  return FAILED_STATUSES.has(status);
}

/**
 * A UI rollback target is a PREVIOUS (`deactivated`) deploy — never the current
 * `live` one. "Rolling back" to the live deploy is a no-op that only restarts
 * the service and mints a redundant deploy, so the detail page must not offer it
 * (the deploys list already hides it; this closes the list/detail disagreement,
 * w4/051). The server is authoritative and stricter-aware: it still permits a
 * rollback to a still-live last-good deploy whose image drifted off spec.image
 * after a failed deploy (a real recovery), and performs the final
 * image-availability check — the UI just doesn't surface that edge affordance.
 */
export function isRollbackableDeployStatus(status: string): boolean {
  return status === "deactivated";
}

/**
 * Whether a deploy can still be rolled back to, as bex-api judges it: false
 * when its build is no longer kept (`buildAvailable` false: gone from the
 * registry, w8/m156, or a Free web service's build 7 days old, w41/m5) or was
 * built for a runtime other than the service's current one (`runtimeChanged`,
 * Render's ROLLBACK_UNSUPPORTED_RUNTIME_CHANGE, w41/m5), or when the settings
 * the deploy ran with are no longer stored (`settingsAvailable` false,
 * w34-routine/653); null while unknown, which leaves the deploy to its status.
 */
export function rollbackBuildAvailable(deploy: {
  buildAvailable?: boolean | null;
  runtimeChanged?: boolean | null;
  settingsAvailable?: boolean | null;
}): boolean | null {
  if (deploy.runtimeChanged === true || deploy.settingsAvailable === false) {
    return false;
  }
  return deploy.buildAvailable ?? null;
}

/**
 * Whether the dashboard offers Rollback on a service of this wire type: every
 * type but a cron job. Render's cron job has none: its Deploys rows carry no
 * action, its deploy page has no Rollback, and it has no `/rollback` route
 * (w1/157, docs/ADR018/deploys.md § Rollback). The API still rolls one back.
 * An unknown type keeps the control, as before the service is read.
 */
export function offersDashboardRollback(
  serviceType: string | null | undefined,
): boolean {
  return !(serviceType && isCronType(serviceType));
}

/**
 * Whether the dashboard offers Cancel on a service of this wire type: every
 * type but a cron job, whose deploy Render cannot cancel ("Not supported for
 * cron jobs.", w4/m994). The API refuses it with 400 as well.
 */
export function offersDashboardCancel(
  serviceType: string | null | undefined,
): boolean {
  return !(serviceType && isCronType(serviceType));
}

/** The controls a deploy's own state offers beside it: Cancel while it is
 *  open, Rollback to a previous deploy whose build the registry still holds
 *  (w8/m156) on a service that offers Rollback. */
export interface DeployStatusActions {
  cancel: boolean;
  rollback: boolean;
}

/** Which controls DeployActions draws for a deploy, by its own state; the
 *  role and the service's preconditions only disable them. The deploy
 *  page's frame reserves the same controls from the cached deploy (w1/172). */
export function deployStatusActions(
  status: string,
  buildAvailable: boolean | null | undefined,
  offerRollback: boolean,
  offerCancel = true,
): DeployStatusActions {
  return {
    cancel: offerCancel && isCancelableDeployStatus(status),
    rollback:
      offerRollback &&
      isRollbackableDeployStatus(status) &&
      buildAvailable !== false,
  };
}

export function deployStatusVariant(status: string): DeployBadgeVariant {
  switch (status) {
    case "live":
    case "succeeded":
      return "default";
    case "update_in_progress":
      return "secondary";
    case "update_failed":
    case "build_failed":
    case "pre_deploy_failed":
      return "destructive";
    case "canceled":
    case "deactivated":
      return "outline";
    default:
      return "secondary";
  }
}

/**
 * Render's words for a deploy's state (DeployDetailsHeader, w4/m994): a
 * failure of any step reads "Deploy failed", and a deploy that was live and
 * has been replaced "Deploy succeeded". The wire values and the status
 * filter's choices (deployFilterStatusKey) keep telling the states apart.
 */
export function deployStatusKey(status: string): string {
  switch (status) {
    case "build_failed":
    case "pre_deploy_failed":
    case "update_failed":
      return "deploys.statusDeployFailed";
    default:
      return deployFilterStatusKey(status);
  }
}

/** The status filter's label for a status value: one per value, so the
 *  failures stay distinct. */
export function deployFilterStatusKey(status: string): string {
  switch (status) {
    case "created":
      return "deploys.statusCreated";
    case "queued":
      return "deploys.statusQueued";
    case "build_in_progress":
      return "deploys.statusBuildInProgress";
    case "build_failed":
      return "deploys.statusBuildFailed";
    case "pre_deploy_in_progress":
      return "deploys.statusPreDeployInProgress";
    case "pre_deploy_failed":
      return "deploys.statusPreDeployFailed";
    case "live":
      return "deploys.statusLive";
    case "update_in_progress":
      return "deploys.statusUpdateInProgress";
    case "update_failed":
      return "deploys.statusUpdateFailed";
    case "canceled":
      return "deploys.statusCanceled";
    case "deactivated":
      return "deploys.statusDeactivated";
    default:
      return "deploys.statusUnknown";
  }
}

// Badge status for a deploy_ended event (w1/m138): the backend names the
// deploy object's own status on failures (fullDeployStatus) — badge that
// directly, so a build failure reads build_failed, not update_failed. Older
// events carry only Render's 3-value deployStatus, mapped as before.
export function deployEndedStatus(
  details:
    | {
        fullDeployStatus?: string | null;
        deployStatus?: string | null;
      }
    | null
    | undefined,
): string {
  if (details?.fullDeployStatus) return details.fullDeployStatus;
  if (details?.deployStatus === "succeeded") return "live";
  if (details?.deployStatus === "failed") return "update_failed";
  return details?.deployStatus ?? "";
}

/**
 * Where a deploy is in its life, the one classification every drawing of a
 * status starts from — its icon (DeployStatusIcon) and the deploy page's
 * Status tint — so the two cannot disagree. A deactivated deploy went live
 * once, so it counts as succeeded.
 */
export type DeployStatusKind =
  "live" | "succeeded" | "failed" | "canceled" | "in_progress" | "pending";

export function deployStatusKind(status: string): DeployStatusKind {
  if (status === "live") return "live";
  if (status === "deactivated" || status === "succeeded") return "succeeded";
  if (deployStatusVariant(status) === "destructive") return "failed";
  if (status === "canceled") return "canceled";
  if (status.endsWith("_in_progress")) return "in_progress";
  return "pending";
}

// The pre-deploy step's own status sentence (w1/m33) on a Deploys list row, so
// a migration failure reads distinctly from a health-check failure. Only a
// known step status carries a label; "" (no pre-deploy step) shows nothing.
export function preDeployStatusKey(status: string): string | null {
  switch (status) {
    case "running":
      return "services.eventsPreDeployRunning";
    case "succeeded":
      return "services.eventsPreDeploySucceeded";
    case "failed":
      return "services.eventsPreDeployFailed";
    case "canceled":
      return "services.eventsPreDeployCanceled";
    default:
      return null;
  }
}

// The same outcome as one word, the deploy page's Pre-deploy fact value.
export function preDeployValueKey(status: string): string | null {
  switch (status) {
    case "running":
      return "deploys.preDeployRunning";
    case "succeeded":
      return "deploys.preDeploySucceeded";
    case "failed":
      return "deploys.preDeployFailed";
    case "canceled":
      return "deploys.preDeployCanceled";
    default:
      return null;
  }
}

// Deploy.trigger's plain-string values (store.Trigger* — "create"|"api"|
// "manual"|"deploy_hook"|"blueprint"|"rollback"). "rollback" is deliberately absent
// here: deployTriggerLabel interpolates rollbackOf so the restored deploy id
// stays literal (w4/m108/t005 — no CSS capitalize over the id). An
// unrecognized value returns null so the caller can fall back to rendering it
// verbatim.
export function deployTriggerKey(trigger: string): string | null {
  switch (trigger) {
    case "create":
      return "deploys.triggerCreate";
    case "api":
      return "deploys.triggerApi";
    case "manual":
      return "deploys.triggerManual";
    case "deploy_hook":
      return "deploys.triggerDeployHook";
    case "blueprint":
      return "deploys.triggerBlueprint";
    case "new_commit":
      return "deploys.triggerNewCommit";
    case "config_change":
      return "deploys.triggerConfigChange";
    case "settings_change":
      return "deploys.triggerSettingsChange";
    case "restart":
      return "deploys.triggerRestart";
    case "service_resumed":
      return "deploys.triggerServiceResumed";
    case "deployed_by_render":
      return "deploys.triggerDeployedByRender";
    default:
      return null;
  }
}

/**
 * The trigger facts a deploy read carries (w1/m805): bex's stored trigger,
 * the deploy it rolled back to, and Render's `triggerDetails.type` and
 * `userAgent`. The type is "" from a server older than it, which keeps the
 * wording bex's trigger gives.
 */
export interface DeployTriggerFacts {
  trigger: string;
  rollbackOf: string | undefined;
  triggerType?: string;
  /** The client an API deploy came from (Render's `userAgent`), or null. */
  triggerUserAgent?: string | null;
}

/**
 * What a person did, for the deploy page's Trigger fact when one triggered
 * the deploy (w1/m756), as Render's deploy page words it: the action and, for
 * a dashboard or API trigger, the channel ("Manually deployed via
 * Dashboard"), for someone else (`other`, the tooltip beside their avatar) or
 * for the viewer (`you`, "Manually deployed by you via Dashboard"). Null for a
 * trigger Render names nobody for, which keeps its label. A deploy opened
 * with an API key or token (type `api`, w1/m805) says which client sent it,
 * "Deployed via <client>", or "via API" when none was recorded, and a
 * rollback it opened reads "Rolled back via …": Render's `via ${userAgent ??
 * "API"}`. Any other rollback reads "via Dashboard".
 */
export function deployTriggerActions(
  deploy: DeployTriggerFacts,
  t: (key: string, values?: Record<string, string>) => string,
): { other: string; you: string } | null {
  if (deploy.triggerType === "api") {
    const client = apiTriggerClient(deploy);
    const [other, you] =
      API_ACTION_KEYS[deploy.rollbackOf ? "rollback" : "deploy"][
        client ? "client" : "api"
      ];
    // The client is the User-Agent as sent: literal, never translated.
    const values = client ? { client } : undefined;
    return { other: t(other, values), you: t(you, values) };
  }
  const keys =
    TRIGGER_ACTION_KEYS[deploy.rollbackOf ? "rollback" : deploy.trigger] ??
    null;
  return keys ? { other: t(keys[0]), you: t(keys[1]) } : null;
}

/** The client an API deploy came from (type `api` with a recorded
 *  User-Agent, w1/m805), else null: the one deploy whose words name it. */
export function apiTriggerClient(deploy: DeployTriggerFacts): string | null {
  return deploy.triggerType === "api" ? deploy.triggerUserAgent || null : null;
}

// An API deploy's words, by whether it rolled back and whether its client
// was recorded (w1/m805).
const API_ACTION_KEYS = {
  deploy: {
    api: ["deploys.triggerApiBy", "deploys.triggerApiByYou"],
    client: [
      "deploys.triggerApiViaClientBy",
      "deploys.triggerApiViaClientByYou",
    ],
  },
  rollback: {
    api: ["deploys.triggerRollbackApiBy", "deploys.triggerRollbackApiByYou"],
    client: [
      "deploys.triggerRollbackViaClientBy",
      "deploys.triggerRollbackViaClientByYou",
    ],
  },
} as const satisfies Record<string, Record<string, [string, string]>>;

// Someone else's and the viewer's words for each trigger a person causes.
const TRIGGER_ACTION_KEYS: Record<
  string,
  readonly [string, string] | undefined
> = {
  manual: ["deploys.triggerManualBy", "deploys.triggerManualByYou"],
  api: API_ACTION_KEYS.deploy.api,
  rollback: ["deploys.triggerRollbackBy", "deploys.triggerRollbackByYou"],
  config_change: [
    "deploys.triggerConfigChangeBy",
    "deploys.triggerConfigChangeByYou",
  ],
};

/**
 * Locale-backed trigger line shared by list + header (w4/m108/t007). An API
 * deploy with a recorded client reads as the client, as Render's trigger
 * label reads `userAgent ?? "API"` (w1/m805 D5); without one it keeps bex's
 * label ("API Deploy", "Rollback to <deploy>").
 */
export function deployTriggerLabel(
  deploy: DeployTriggerFacts,
  t: (key: string, values?: Record<string, string>) => string,
): string {
  const { trigger, rollbackOf } = deploy;
  const client = apiTriggerClient(deploy);
  if (client) return client;
  if (rollbackOf) return t("deploys.triggerRollback", { deployId: rollbackOf });
  const key = deployTriggerKey(trigger);
  return key ? t(key) : trigger;
}
