import { describe, expect, it } from "vitest";
import {
  deployAppliesSavedPlan,
  undeployedChangesHintKey,
} from "@/features/services/lib/status";

// The undeployed-changes notice names the next step that can actually run:
// nothing while a rolling deploy already carries the saves (w4/m184), and
// Resume before any deploy on a suspended service (w4/m234).
describe("undeployedChangesHintKey", () => {
  it.each([
    [
      { undeployedChangesApplying: false, suspended: false },
      "services.undeployedChangesHint",
    ],
    [
      { undeployedChangesApplying: false, suspended: true },
      "services.undeployedChangesSuspendedHint",
    ],
    [
      { undeployedChangesApplying: true, suspended: false },
      "services.undeployedChangesApplyingHint",
    ],
    // w4/414: an image override saved nothing, so it gets its own notice;
    // a genuine saved change alongside it still reads as saved.
    [
      {
        undeployedChangesApplying: false,
        suspended: false,
        undeployedChangesReason: "image_override",
      },
      "services.undeployedChangesOverrideHint",
    ],
    [
      {
        undeployedChangesApplying: false,
        suspended: false,
        undeployedChangesReason: "saved",
      },
      "services.undeployedChangesHint",
    ],
    [
      {
        undeployedChangesApplying: false,
        suspended: false,
        undeployedChangesReason: "historical_release",
      },
      "services.undeployedChangesHint",
    ],
  ])("%o reads %s", (service, key) => {
    expect(undeployedChangesHintKey(service)).toBe(key);
  });
});

// w3-routine/276: which text a saved plan gets while the instances run another.
describe("deployAppliesSavedPlan", () => {
  const served = { phase: "Running", revision: "rev-1", suspended: false };
  const unflagged = {
    undeployedChanges: false,
    undeployedChangesApplying: false,
  };
  const waiting = { undeployedChanges: true, undeployedChangesApplying: false };
  const applying = { undeployedChanges: true, undeployedChangesApplying: true };

  it.each([
    ["the operator says a deploy applies it", { ...served, ...applying }, true],
    ["the operator says it waits", { ...served, ...waiting }, false],
    ["a save the operator has not reported", { ...served, ...unflagged }, true],
    [
      "the same after a failed deploy",
      { ...served, ...unflagged, phase: "Failed" },
      true,
    ],
    [
      "a suspended service, which deploys nothing",
      { ...served, ...unflagged, suspended: true },
      false,
    ],
    [
      "a first deploy that builds",
      { ...unflagged, phase: "Building", revision: null },
      true,
    ],
    [
      "a first deploy that failed",
      { ...unflagged, phase: "Failed", revision: null },
      false,
    ],
    [
      "a first deploy that was canceled",
      { ...unflagged, phase: "Canceled", revision: null },
      false,
    ],
  ])("%s", (_name, service, applies) => {
    expect(deployAppliesSavedPlan(service)).toBe(applies);
  });
});
