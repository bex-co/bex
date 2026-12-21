// Shared auto-sleep eligibility policy. As on Render, a Free web service spins
// down after a fixed 15 minutes without inbound traffic (render.com/docs/free);
// the window is not a setting (w1/m1124).

import { isWebServiceType } from "@/features/services/lib/service-type";
import { runningPlanOf } from "@/features/services/lib/instance-type";

/**
 * Whether an App on this plan auto-sleeps at all. Only the free tier sleeps
 * (paid tiers are always-on — w1/m4); an untiered bare-CR App defaults to
 * free in the operator, so it sleeps too. Its plan reaches here as null
 * (absent) or "" (bex-api's spelling of an omitted plan), never "free".
 */
export function planSleeps(plan: string | null): boolean {
  return plan === null || plan === "" || plan === "free";
}

/**
 * Whether this service type has a wake path after auto-sleep: a public web
 * route through the activator that can wake it again. Private services serve
 * HTTP only in-cluster, where no activator observes traffic, so they never
 * sleep.
 */
export function autoSleepEligibleType(type: string): boolean {
  return isWebServiceType(type);
}

/** Whether both the service type and plan participate in auto-sleep. */
export function autoSleepEligible(type: string, plan: string | null): boolean {
  return autoSleepEligibleType(type) && planSleeps(plan);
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
    autoSleepEligibleType(service.type) &&
    runningPlanOf(service) === "free" &&
    !service.suspended
  );
}
