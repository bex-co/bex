// Shared auto-sleep eligibility policy. As on Render, a Free web service spins
// down after a fixed 15 minutes without inbound traffic (render.com/docs/free);
// the window is not a setting (w1/m1124).

import { isWebServiceType } from "@/features/services/lib/service-type";
import { runningPlanOf } from "@/features/services/lib/instance-type";

/**
 * Whether this service type has a wake path after auto-sleep: a public web
 * route through the activator that can wake it again. Private services serve
 * HTTP only in-cluster, where no activator observes traffic, so they never
 * sleep.
 */
export function autoSleepEligibleType(type: string): boolean {
  return isWebServiceType(type);
}

/**
 * Whether both the service type and plan participate in auto-sleep: only Free
 * sleeps, paid plans are always-on (w1/m4).
 */
export function autoSleepEligible(type: string, plan: string | null): boolean {
  return autoSleepEligibleType(type) && plan === "free";
}

/**
 * Whether a service's Events and Deploys pages open on Render's spin-down
 * notice (w4/m727): a web service on Free that is not suspended, as Render's
 * `qN` shows it for a Free plan with no suspender. Hibernating is not a
 * suspension, so a sleeping Free service keeps it. Free is the plan the
 * instances run (`runningPlanOf`, w5/m928): they spin down until the deploy
 * that applies a saved paid plan, and stay up until the one that applies Free.
 */
export function showsFreeSpinDownNotice(
  service:
    | {
        type: string;
        plan?: string | null;
        runningPlan?: string | null;
        suspended?: boolean;
      }
    | null
    | undefined,
): boolean {
  return (
    service != null &&
    autoSleepEligible(service.type, runningPlanOf(service)) &&
    !service.suspended
  );
}
