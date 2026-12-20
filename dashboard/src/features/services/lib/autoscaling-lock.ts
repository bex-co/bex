import { proFeaturesPlan } from "@/features/workspaces/types";

export interface ScalingPlanState {
  /** True only when both saved and running plans are paid (w6/m795). */
  canScale: boolean;
  /** Free-running service with a saved paid compute plan awaiting deploy. */
  pendingPaidDeploy: boolean;
  /** Paid-running service with a saved Free downgrade awaiting deploy. */
  pendingFreeDeploy: boolean;
}

/**
 * Derives scaling and autoscaling eligibility from a service's saved `plan`
 * (`spec.tier`) and `runningPlan` (`App.RunningTier`, w6/m609 / w6/m795),
 * mirroring `edgeCachePlanState`: both the running and saved plans must be
 * paid before manual scaling past 1 instance or autoscaling can be enabled.
 */
export function scalingPlanState(
  plan: string | null | undefined,
  runningPlan?: string | null,
): ScalingPlanState {
  const savedPaid = plan !== "free";
  const runningPaid = (runningPlan ?? plan) !== "free";
  return {
    canScale: savedPaid && runningPaid,
    pendingPaidDeploy: savedPaid && !runningPaid,
    pendingFreeDeploy: !savedPaid && runningPaid,
  };
}

/**
 * Whether autoscaling is held off for a service's plan, and why: it is
 * paid-only (w4/365, judged on both saved and running plan per w6/m795), and a
 * Hobby workspace cannot turn it on (w7/m429; Render: Pro and higher).
 */
export function autoscalingLock(
  plan: string | null | undefined,
  workspacePlan: string | null | undefined,
  runningPlan?: string | null,
): {
  eligible: boolean;
  planGated: boolean;
  locked: boolean;
  pendingPaidDeploy: boolean;
  pendingFreeDeploy: boolean;
} {
  // Autoscaling is stricter than manual scaling about an untiered plan:
  // bex-api's autoscalingSpec refuses tier "" exactly as "free", while its
  // InstanceCap never caps an untiered App by plan, so scalingPlanState's
  // canScale (manual scaling) keeps reading "" as paid and this lock does
  // not. Null/undefined (not yet loaded) keep reading as paid.
  const savedPaid = plan !== "" && plan !== "free";
  const runningPaid =
    (runningPlan ?? plan) !== "" && (runningPlan ?? plan) !== "free";
  const eligible = savedPaid && runningPaid;
  const pendingPaidDeploy = savedPaid && !runningPaid;
  const pendingFreeDeploy = !savedPaid && runningPaid;
  const planGated = eligible && !proFeaturesPlan(workspacePlan);
  return {
    eligible,
    planGated,
    locked: !eligible || planGated,
    pendingPaidDeploy,
    pendingFreeDeploy,
  };
}
