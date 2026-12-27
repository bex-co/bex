import { describe, expect, it } from "vitest";

import {
  autoscalingLock,
  scalingPlanState,
} from "@/features/services/lib/autoscaling-lock";

// Both read the saved and the running plan (w6/m795), so autoscaling and
// manual scaling never disagree about which of the two holds a service back.
describe("scaling eligibility", () => {
  it.each([
    ["starter", "starter", { can: true, paid: false, free: false }],
    ["free", "free", { can: false, paid: false, free: false }],
    ["free", undefined, { can: false, paid: false, free: false }],
    ["starter", "free", { can: false, paid: true, free: false }],
    ["free", "starter", { can: false, paid: false, free: true }],
    // Not loaded yet: nothing is locked.
    [undefined, undefined, { can: true, paid: false, free: false }],
  ] as const)(
    "with %s saved and %s running",
    (plan, runningPlan, { can, paid, free }) => {
      const pending = { pendingPaidDeploy: paid, pendingFreeDeploy: free };
      expect(scalingPlanState(plan, runningPlan)).toEqual({
        canScale: can,
        ...pending,
      });
      expect(autoscalingLock(plan, "pro", runningPlan)).toEqual({
        eligible: can,
        planGated: false,
        locked: !can,
        ...pending,
      });
    },
  );

  it("holds autoscaling, not manual scaling, off for a Hobby workspace", () => {
    expect(autoscalingLock("starter", "hobby")).toMatchObject({
      eligible: true,
      planGated: true,
      locked: true,
    });
    // On Free the compute plan is the reason, whatever the workspace's.
    expect(autoscalingLock("free", "hobby")).toMatchObject({
      eligible: false,
      planGated: false,
      locked: true,
    });
  });
});
