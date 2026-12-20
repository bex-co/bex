import { describe, expect, it } from "vitest";
import {
  autoscalingLock,
  scalingPlanState,
} from "@/features/services/lib/autoscaling-lock";

// bex-api refuses autoscaling unless the saved tier is paid, and an empty
// tier reads as free there (autoscalingSpec: tier "" or "free"); manual
// scaling instead has no instance cap for "" (InstanceCap finds no rung),
// so scalingPlanState keeps reading "" as scaleable while autoscalingLock
// locks an untiered service.
describe("scalingPlanState (manual scaling)", () => {
  it("reads an untiered service as scaleable, as Scale's uncapped \"\" is", () => {
    expect(scalingPlanState("", "")).toEqual({
      canScale: true,
      pendingPaidDeploy: false,
      pendingFreeDeploy: false,
    });
    expect(scalingPlanState(null)).toEqual({
      canScale: true,
      pendingPaidDeploy: false,
      pendingFreeDeploy: false,
    });
  });

  it("still locks an explicitly free plan", () => {
    expect(scalingPlanState("free", "free").canScale).toBe(false);
  });
});

describe("autoscalingLock (paid-only, w4/365)", () => {
  it("locks an untiered service, whose \"\" plan bex-api refuses as free", () => {
    for (const plan of ["", null]) {
      const lock = autoscalingLock(plan, "pro", plan);
      expect(lock.eligible).toBe(false);
      expect(lock.locked).toBe(true);
      expect(lock.planGated).toBe(false);
    }
  });

  it("locks a saved untiered plan over a paid running plan as pending-free", () => {
    const lock = autoscalingLock("", "pro", "starter");
    expect(lock.eligible).toBe(false);
    expect(lock.pendingFreeDeploy).toBe(true);
    expect(lock.pendingPaidDeploy).toBe(false);
  });

  it("locks an explicitly free saved plan", () => {
    const lock = autoscalingLock("free", "pro", "free");
    expect(lock.eligible).toBe(false);
    expect(lock.locked).toBe(true);
  });

  it("holds a saved paid plan behind its deploy while running free", () => {
    const lock = autoscalingLock("starter", "pro", "free");
    expect(lock.eligible).toBe(false);
    expect(lock.pendingPaidDeploy).toBe(true);
  });

  it("is eligible on a paid plan in a Pro workspace", () => {
    const lock = autoscalingLock("starter", "pro", "starter");
    expect(lock.eligible).toBe(true);
    expect(lock.locked).toBe(false);
    expect(lock.planGated).toBe(false);
  });

  it("plan-gates a paid plan in a Hobby workspace", () => {
    const lock = autoscalingLock("starter", "hobby", "starter");
    expect(lock.eligible).toBe(true);
    expect(lock.planGated).toBe(true);
    expect(lock.locked).toBe(true);
  });

  // undefined is the not-yet-loaded spelling (route skeletons pass an
  // optional currentPlan); both plans are known before a ready card reads,
  // so the loading frames keep the eligible path.
  it("does not lock an unknown (undefined) plan", () => {
    expect(autoscalingLock(undefined, "pro", undefined).eligible).toBe(true);
  });
});
