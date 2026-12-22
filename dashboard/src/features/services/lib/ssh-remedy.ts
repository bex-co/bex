import type { en } from "@/i18n";
import type { ServiceView } from "@/features/services/types";
import { isSuspended } from "@/features/services/lib/status";
import { opensShellUpgradeDialog } from "@/features/services/lib/free-upgrade";
import {
  isPaidComputePlan,
  runningPlanOf,
} from "@/features/services/lib/instance-type";

/**
 * Why a service has no SSH address, and what would change that. The gate is
 * server-side (a running, paid web/private/background service with the SSH
 * gateway configured). Of its inputs, a suspension and a Free instance type
 * are the two a user can act on themselves, so those get their own reason and
 * a link to the remedy. Anything else keeps the general explanation (w4/143:
 * the Connect menu said only "SSH isn't available", with the reason in a
 * hover-only title, and the Shell tab offered SSH key management, which cannot
 * help a Free service).
 *
 * The plan is the one the instances run (`runningPlanOf`), as bex-api's gate
 * reads it (w5/m928). A Free-running service with a paid plan saved for its
 * next deploy is told to deploy it, not to change a plan it already changed,
 * or to wait when the deploy in flight already carries that plan.
 */
export interface SshRemedy {
  reason: keyof typeof en;
  action: { label: keyof typeof en; path: "settings" | "plan" } | null;
}

// Only these types can ever carry an SSH address. A static site or cron job
// keeps the general explanation, since no plan change or resume would add SSH.
// All three live under /services, so the remedy links need no /static base.
const SSH_TYPES = new Set([
  "web_service",
  "private_service",
  "background_worker",
]);

/**
 * A cron job's Shell opens a temporary instance of it (w6/m1001,
 * render.com/docs/ssh), so it needs no SSH address: a paid, running cron job
 * has one, on the plan its instances run (w5/m928). SSH to a cron job stays
 * unsupported.
 */
export function isCronShellEligible(
  service:
    | {
        type?: string | null;
        plan?: string | null;
        runningPlan?: string | null;
        suspended?: boolean;
      }
    | null
    | undefined,
): boolean {
  return (
    service?.type === "cron_job" &&
    !service.suspended &&
    isPaidComputePlan(runningPlanOf(service))
  );
}

export function sshRemedy(
  service: Pick<
    ServiceView,
    "suspended" | "plan" | "type" | "runningPlan" | "undeployedChangesApplying"
  >,
): SshRemedy {
  if (!SSH_TYPES.has(service.type)) {
    return { reason: "services.sshUnavailableHint", action: null };
  }
  const running = runningPlanOf(service);
  // A suspended Free service has both blockers. Resuming restores traffic
  // only, so the copy must not promise SSH after a resume (w4/m183).
  if (service.suspended && running === "free") {
    return {
      reason: "services.sshUnavailableSuspendedFree",
      action: { label: "services.sshRemedyResume", path: "settings" },
    };
  }
  // An untiered service has both blockers too: its plan reaches here as ""
  // (the raw cache spelling) or null (the loaded view's), and bex-api's
  // sshPaidPlan refuses both exactly as Free's, so the resume copy above
  // must not promise SSH after a resume either. The copy names no plan:
  // ""/null is not a plan named Free.
  const untiered = running === "" || running == null;
  if (service.suspended && untiered) {
    return {
      reason: "services.sshUnavailableSuspendedUnpaid",
      action: { label: "services.sshRemedyResume", path: "settings" },
    };
  }
  if (service.suspended) {
    return {
      reason: "services.sshUnavailableSuspended",
      action: { label: "services.sshRemedyResume", path: "settings" },
    };
  }
  if (running === "free" && isPaidComputePlan(service.plan)) {
    // The deploy in flight, or else the header's Manual Deploy, applies the
    // saved plan; no link would.
    return {
      reason: service.undeployedChangesApplying
        ? "services.sshUnavailableApplyingPaidPlan"
        : "services.sshUnavailablePendingPaidPlan",
      action: null,
    };
  }
  if (running === "free") {
    return {
      reason: "services.sshUnavailableFree",
      action: { label: "services.sshRemedyChangePlan", path: "plan" },
    };
  }
  // Untiered and unsuspended: the general explanation already says SSH
  // requires a paid service, and the remedy a resume cannot give is the
  // plan change, as Free's names.
  if (untiered) {
    return {
      reason: "services.sshUnavailableHint",
      action: { label: "services.sshRemedyChangePlan", path: "plan" },
    };
  }
  return { reason: "services.sshUnavailableHint", action: null };
}

/**
 * Whether no release of the service has gone live: the operator sets the
 * active revision only when a release serves and never clears it, so a
 * known-empty one means the first deploy failed or still runs. An unknown
 * (unselected) revision says nothing. The shell verbs refuse such a service
 * (no_running_instance) though its SSH address is already advertised.
 */
export function awaitsFirstRelease(
  service: { revision?: string | null } | null | undefined,
): boolean {
  return service?.revision === "";
}

/** The released service has failed or its running release has lost every ready instance. */
export function isReleasedServiceOffline(
  service:
    | {
        revision?: string | null;
        phase?: string | null;
        runningInstances?: number | null;
      }
    | null
    | undefined,
): boolean {
  if (!service?.revision) return false;
  const phase = service.phase?.toLowerCase();
  return (
    phase === "failed" ||
    (phase === "running" && service.runningInstances === 0)
  );
}

/**
 * What a service's Shell page draws (w3/124): the Web Shell and the SSH
 * command when the service has an SSH address, refused while no release of
 * it has gone live (`unreleased`, w1/201); on Free, Render's sample terminal
 * under the upgrade dialog (`upgrade`, w1/m693); else the "Shell access
 * isn't available" card with its remedy. Its loading frame draws the same,
 * from the service's fields as a cache or the layout's loader holds them.
 */
export type ShellAccess =
  | { eligible: true; cron?: true; unreleased?: true; offline?: true }
  | { eligible: false; upgrade: true }
  | { eligible: false; upgrade: false; remedy: SshRemedy };

/**
 * The Shell page's shape from a service's raw fields: its `sshAddress` when
 * read (`server`), else bex-api's rule for one (`sshEligible`: a running, paid
 * web, private or background service, on the plan its instances run), as the
 * services list does not select the address. A known-empty `revision` keeps
 * the Web Shell, refused, as the page draws it (w1/201). Null until the type
 * is known.
 */
export function shellAccess(
  service:
    | {
        type?: string | null;
        plan?: string | null;
        runningPlan?: string | null;
        suspended?: string | null;
        sshAddress?: string | null;
        revision?: string | null;
        phase?: string | null;
        runningInstances?: number | null;
      }
    | null
    | undefined,
): ShellAccess | null {
  if (!service?.type) return null;
  const suspended = isSuspended(service.suspended ?? null);
  const plan = service.plan ?? null;
  const running = runningPlanOf(service);
  // Render checks the plan before whether the service runs: a Free service,
  // suspended or not, opens the upgrade dialog (w1/m693).
  if (opensShellUpgradeDialog(service)) {
    return { eligible: false, upgrade: true };
  }
  const eligible =
    service.type === "cron_job"
      ? isCronShellEligible({
          type: service.type,
          plan,
          runningPlan: service.runningPlan,
          suspended,
        })
      : service.sshAddress !== undefined
        ? Boolean(service.sshAddress)
        : SSH_TYPES.has(service.type) &&
          !suspended &&
          isPaidComputePlan(running);
  if (eligible) {
    const cron = service.type === "cron_job";
    if (awaitsFirstRelease(service))
      return cron
        ? { eligible: true, cron: true, unreleased: true }
        : { eligible: true, unreleased: true };
    // A cron job runs no instance between runs, so it is never offline.
    if (!cron && isReleasedServiceOffline(service))
      return { eligible: true, offline: true };
    return { eligible: true };
  }
  return {
    eligible: false,
    upgrade: false,
    remedy: sshRemedy({
      type: service.type,
      plan,
      runningPlan: service.runningPlan,
      suspended,
    }),
  };
}
