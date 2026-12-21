import { describe, expect, it } from "vitest";

import {
  autoscalingLock,
  scalingPlanState,
} from "@/features/services/lib/autoscaling-lock";

// An untiered App's plan arrives as "" (bex-api omits the plan of an empty
// tier). bex-api's autoscalingSpec refuses tier "" exactly as "free"
// ("autoscaling requires a paid compute plan"), while its InstanceCap
// never caps an untiered App by plan — so the autoscaling lock reads ""
// as not paid but manual scaling keeps scaling an untiered service.
describe("autoscalingLock with an untiered plan", () => {
  it("locks an untiered service as it locks a Free one", () => {
    expect(autoscalingLock("", "pro", "")).toMatchObject({
      eligible: false,
      locked: true,
      pendingPaidDeploy: false,
      pendingFreeDeploy: false,
    });
    expect(autoscalingLock("free", "pro", "free")).toMatchObject({
      eligible: false,
      locked: true,
    });
  });

  it("reads a paid saved plan over an untiered running plan as pending deploy", () => {
    expect(autoscalingLock("starter", "pro", "")).toMatchObject({
      eligible: false,
      pendingPaidDeploy: true,
      pendingFreeDeploy: false,
    });
  });

  it("reads an untiered saved plan over a paid running plan as pending free deploy", () => {
    expect(autoscalingLock("", "pro", "starter")).toMatchObject({
      eligible: false,
      pendingPaidDeploy: false,
      pendingFreeDeploy: true,
    });
  });

  it("leaves manual scaling of an untiered service unlocked, as the server caps it never", () => {
    expect(scalingPlanState("", "")).toMatchObject({
      canScale: true,
      pendingPaidDeploy: false,
      pendingFreeDeploy: false,
    });
  });
});
