import {
  deployActionEligibility,
  isCancelableDeployStatus,
  isRollbackTarget,
} from "../deploy-action-eligibility";
import type { DeployServerGate } from "../deploy-action-types";

const ready: DeployServerGate = { outcome: "allowed", precondition: "" };

describe("deploy action eligibility", () => {
  it("keeps the status sets as target selectors for history rows", () => {
    for (const status of [
      "created",
      "queued",
      "build_in_progress",
      "pre_deploy_in_progress",
      "update_in_progress",
    ]) {
      expect(isCancelableDeployStatus(status)).toBe(true);
    }
    for (const status of [
      "build_failed",
      "canceled",
      "deactivated",
      "live",
      "pre_deploy_failed",
      "update_failed",
    ]) {
      expect(isCancelableDeployStatus(status)).toBe(false);
    }
    // The server refuses the live deploy ("already live"), a purged or
    // expired build, one built for another runtime (w41/m5), and one whose
    // settings are no longer stored (w34-routine/653).
    for (const [
      status,
      buildAvailable,
      runtimeChanged,
      settingsAvailable,
      expected,
    ] of [
      ["deactivated", true, false, true, true],
      ["deactivated", null, null, null, true],
      ["deactivated", false, false, true, false],
      ["deactivated", true, true, true, false],
      ["deactivated", true, false, false, false],
      ["live", true, false, true, false],
      ["update_failed", true, false, true, false],
    ] as const) {
      expect(
        isRollbackTarget({
          status,
          buildAvailable,
          runtimeChanged,
          settingsAvailable,
        }),
      ).toBe(expected);
    }
  });

  it("follows the server decision instead of client status sets", () => {
    // A ready decision allows the send even for a row the old client sets
    // would have rejected — target status no longer gates the verb.
    expect(
      deployActionEligibility({
        requestId: "confirm-cancel",
        action: "cancel",
        serviceId: "srv-one",
        server: ready,
        target: { id: "dep-one", status: "live" },
      }).allowed,
    ).toBe(true);
    expect(
      deployActionEligibility({
        requestId: "confirm-rollback",
        action: "rollback",
        serviceId: "srv-one",
        server: ready,
        target: { id: "dep-one", status: "build_failed" },
      }).allowed,
    ).toBe(true);
    expect(
      deployActionEligibility({
        requestId: "confirm-trigger",
        action: "trigger",
        serviceId: "srv-one",
        server: ready,
      }).allowed,
    ).toBe(true);
    expect(
      deployActionEligibility({
        requestId: "confirm-trigger-cron",
        action: "trigger",
        serviceId: "crn-d0ibji4funbc73fd4h30",
        server: ready,
      }).allowed,
    ).toBe(true);
  });

  it("says that a linked service waits for its build source", () => {
    const eligibility = deployActionEligibility({
      requestId: "confirm-trigger",
      action: "trigger",
      serviceId: "srv-one",
      server: { outcome: "allowed", precondition: "build_source_not_built" },
    });
    expect(!eligibility.allowed && eligibility.error.message).toBe(
      "The service's build source has not built yet.",
    );
  });

  it("fails closed on denied, blocked, and missing decisions", () => {
    const trigger = (server: DeployServerGate) =>
      deployActionEligibility({
        requestId: "confirm-trigger",
        action: "trigger",
        serviceId: "srv-one",
        server,
      });
    expect(trigger(null).allowed).toBe(false);
    expect(trigger({ outcome: "unavailable", precondition: "" }).allowed).toBe(
      false,
    );
    const denied = trigger({ outcome: "denied", precondition: "" });
    expect(denied.allowed).toBe(false);
    if (!denied.allowed) {
      expect(denied.error.code).toBe("forbidden");
      expect(denied.error.refreshRequired).toBe(false);
    }
    for (const precondition of [
      "suspended",
      "no_active_deploy",
      "no_eligible_rollback_target",
      "billing_blocked",
      "unavailable",
    ] as const) {
      const blocked = trigger({ outcome: "allowed", precondition });
      expect(blocked.allowed).toBe(false);
      if (!blocked.allowed) {
        expect(blocked.error.code).toBe("conflict");
        expect(blocked.error.refreshRequired).toBe(true);
      }
    }
  });

  it("still rejects malformed identifiers without sending", () => {
    expect(
      deployActionEligibility({
        requestId: "confirm bad id",
        action: "trigger",
        serviceId: "srv-one",
        server: ready,
      }).allowed,
    ).toBe(false);
    expect(
      deployActionEligibility({
        requestId: "confirm-service",
        action: "trigger",
        serviceId: "not-a-service",
        server: ready,
      }).allowed,
    ).toBe(false);
    expect(
      deployActionEligibility({
        requestId: "confirm-bad-id",
        action: "rollback",
        serviceId: "srv-one",
        server: ready,
        target: { id: "../dep-one", status: "live" },
      }).allowed,
    ).toBe(false);
  });
});
