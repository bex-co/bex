/**
 * How a service event's `reasonCode` is worded (w8/m158).
 *
 * `non_zero_exit`, `oom_killed` and `evicted` were written for a cron run
 * ("The run exited with status 1."). A running service reports the same codes
 * on `server_failed`: its process crashed or was killed for memory and the
 * instance was restarted, or the instance was evicted and replaced (w10/m780).
 * Those get their own sentences. `early_exit` (the process ended on its own)
 * and `health_check_restart` (the platform restarted an instance whose health
 * check kept failing, w5/m816) happen only to a running service, so each one's
 * sentence sits at the plain key every reason code must have.
 */
const INSTANCE_EXIT_REASONS = ["non_zero_exit", "oom_killed", "evicted"];

/**
 * bex-api's `unhealthy` for a failed health check that recorded no result
 * (`unhealthyMessage` in lego/backend/internal/events/rest.go): the event's
 * own sentence already says as much.
 */
export const UNHEALTHY_WITHOUT_RESULT = "The instance failed its health check";

/**
 * The reason codes of a `server_failed` whose `unhealthy` says what the failing
 * health check got back: the service's outage (w6/m634) and an instance the
 * platform restarted for it (w5/m816).
 */
const HEALTH_CHECK_REASONS = ["readiness_failed", "health_check_restart"];

/**
 * Failure reason codes a failed `job_run_ended` carries (w38/m1052): each gets
 * job-specific wording (including the 30-day deadline, never cron's 12-hour
 * limit, and OOM memory limit / eviction reason when recorded).
 */
const JOB_FAILURE_REASONS = [
  "non_zero_exit",
  "oom_killed",
  "evicted",
  "timed_out",
];

/**
 * What a `server_failed` instance's failing health check got back, in
 * Render's words ("HTTP health check failed with status code 503"), or null
 * when the event records none (w6/m634). Render shows it in English, so it is
 * shown verbatim in every language.
 */
export function healthCheckResult(
  type: string,
  reasonCode: string | null,
  unhealthy: string | null | undefined,
): string | null {
  if (
    type !== "server_failed" ||
    !HEALTH_CHECK_REASONS.includes(reasonCode ?? "") ||
    !unhealthy ||
    unhealthy === UNHEALTHY_WITHOUT_RESULT
  ) {
    return null;
  }
  return unhealthy;
}

/**
 * The translation key for how an instance restarted for its failing health
 * check answered the restart (w5/m816), or null when it exited with 0 or the
 * event is no such restart. 137 gets Render's own reading of it
 * (render.com/docs/troubleshooting-deploys): the process did not shut down
 * gracefully when it was restarted.
 */
export function restartExitKey(
  type: string,
  reasonCode: string | null,
  exitCode: number | null | undefined,
): string | null {
  if (
    type !== "server_failed" ||
    reasonCode !== "health_check_restart" ||
    !exitCode
  ) {
    return null;
  }
  return exitCode === 137
    ? "services.eventsReason.instance.health_check_restart_137"
    : "services.eventsReason.instance.health_check_restart_exit";
}

/**
 * Why a `server_failed` instance (w10/m780) or failed `job_run_ended` pod
 * (w38/m1052) was evicted, in Render's words ("Size of ephemeral filesystem
 * exceeded the limit of 1GB."), or null when the event is no eviction or
 * records no reason. Like a health check's result, it is shown verbatim in
 * every language.
 */
export function evictionReason(
  type: string,
  reasonCode: string | null,
  reason: string | null | undefined,
): string | null {
  return (type === "server_failed" || type === "job_run_ended") &&
    reasonCode === "evicted" &&
    reason
    ? reason
    : null;
}

function eventReasonScope(
  type: string,
  reasonCode: string,
  hasResult: boolean,
): "build" | "job" | "instance" | null {
  if (type === "build_ended" && reasonCode === "oom_killed") {
    return "build";
  }
  if (type === "job_run_ended" && JOB_FAILURE_REASONS.includes(reasonCode)) {
    return "job";
  }
  if (
    type === "server_failed" &&
    (INSTANCE_EXIT_REASONS.includes(reasonCode) ||
      (hasResult && HEALTH_CHECK_REASONS.includes(reasonCode)))
  ) {
    return "instance";
  }
  return null;
}

/**
 * The translation key for `reasonCode` on an event of `type`; a failed health
 * check with a recorded `result` (healthCheckResult) or an eviction with its
 * reason (evictionReason) gets the sentence that names it, a build that ran
 * out of memory says so with its limit (w33/m590), and a failed one-off job
 * names its exit status, memory limit, eviction, or 30-day timeout (w38/m1052).
 */
export function eventReasonKey(
  type: string,
  reasonCode: string,
  memoryLimit?: string | null,
  result?: string | null,
): string {
  const scope = eventReasonScope(type, reasonCode, Boolean(result));
  if (!scope) {
    return `services.eventsReason.${reasonCode}`;
  }
  let key = reasonCode;
  if (reasonCode === "oom_killed" && !memoryLimit) {
    key = "oom_killed_no_limit";
  } else if (result && reasonCode === "evicted") {
    key = "evicted_reason";
  } else if (result && HEALTH_CHECK_REASONS.includes(reasonCode)) {
    key = `${reasonCode}_result`;
  }
  return `services.eventsReason.${scope}.${key}`;
}

/**
 * Render's AutoDeployDisabled reasons the API sends (w3/m317, w4/m431): a
 * settings change, a dashboard rollback, or a deploy of a specific commit
 * from the dashboard or a deploy hook's `ref`.
 */
export const AUTO_DEPLOY_DISABLED_REASONS = [
  "setting_change",
  "rollback",
  "manual_deploy",
] as const;

/**
 * The translation key for an auto_deploy_disabled event's reason, or null for
 * a reason this dashboard has no sentence for (the row keeps its title).
 */
export function autoDeployDisabledReasonKey(
  reason: string | null | undefined,
): string | null {
  return reason &&
    (AUTO_DEPLOY_DISABLED_REASONS as readonly string[]).includes(reason)
    ? `services.eventsAutoDeployDisabledReason.${reason}`
    : null;
}

/**
 * Triggers for a drain-guard zero-downtime redeploy (w4/m504).
 */
export const REDEPLOY_TRIGGERS = [
  "node_replacement",
  "node_consolidation",
] as const;

/**
 * The translation key for zero_downtime_redeploy_started's trigger, or null
 * when unrecognized (the row keeps its title).
 */
export function redeployTriggerKey(
  trigger: string | null | undefined,
): string | null {
  return trigger && (REDEPLOY_TRIGGERS as readonly string[]).includes(trigger)
    ? `services.eventsRedeployTrigger.${trigger}`
    : null;
}
