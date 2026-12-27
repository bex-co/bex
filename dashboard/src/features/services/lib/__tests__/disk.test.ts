import { describe, expect, it } from "vitest";
import {
  diskAttachIneligibleReason,
  diskMountPathError,
  opensDiskUpgradeDialog,
} from "@/features/services/lib/disk";

describe("diskMountPathError", () => {
  it.each([
    ["", "services.diskMountPathRequired"],
    ["data", "services.diskMountPathAbsolute"],
    [`/${"a".repeat(255)}`, "services.diskMountPathTooLong"],
    ["/", "services.diskMountPathNotRoot"],
    ["/var/data/", "services.diskMountPathNotRoot"],
    ["/data:bad", "services.diskMountPathInvalidChars"],
    ["/data\nfoo", "services.diskMountPathInvalidChars"],
    ["/data\x00foo", "services.diskMountPathInvalidChars"],
    ["/data\x7ffoo", "services.diskMountPathInvalidChars"],
    ["/bex-health/..", "services.diskMountPathNotRoot"],
    ["/..", "services.diskMountPathNotRoot"],
    ["/.", "services.diskMountPathNotRoot"],
    ["/etc/secrets", "services.diskMountPathReserved"],
    ["/etc//secrets", "services.diskMountPathReserved"],
    ["/etc/./secrets", "services.diskMountPathReserved"],
    ["/data/../etc/secrets", "services.diskMountPathReserved"],
    ["/bex-health/.", "services.diskMountPathReserved"],
    ["/var//data", "services.diskMountPathNotCanonical"],
    ["/var/./data", "services.diskMountPathNotCanonical"],
    ["/var/a/../data", "services.diskMountPathNotCanonical"],
  ] as const)("rejects %j with %s", (mountPath, reason) => {
    expect(diskMountPathError(mountPath)).toBe(reason);
  });

  it.each([
    "/var/data",
    "/etc/secrets/sub",
    "/opt/render/project/src/uploads",
    "/var/.hidden",
    "/var/a..b",
  ])("accepts valid canonical path %j", (mountPath) => {
    expect(diskMountPathError(mountPath)).toBeNull();
  });
});

describe("diskAttachIneligibleReason", () => {
  it("reports type before plan, plan before scaling, and autoscaling before instance count", () => {
    expect(
      diskAttachIneligibleReason({
        serviceType: "cron_job",
        plan: "free",
        runningPlan: "free",
        numInstances: 3,
        autoscalingEnabled: true,
      }),
    ).toBe("services.diskUnsupportedType");
    expect(
      diskAttachIneligibleReason({
        serviceType: "web_service",
        plan: "starter",
        runningPlan: "free",
        numInstances: 2,
        autoscalingEnabled: true,
      }),
    ).toBe("services.diskPendingPaidDeploy");
    expect(
      diskAttachIneligibleReason({
        serviceType: "web_service",
        plan: "free",
        runningPlan: "starter",
      }),
    ).toBe("services.diskPendingFreeDeploy");
    expect(
      diskAttachIneligibleReason({
        serviceType: "web_service",
        plan: "starter",
        runningPlan: "starter",
        numInstances: 2,
        autoscalingEnabled: true,
      }),
    ).toBe("capabilities.blockedAutoscalingEnabled");
    expect(
      diskAttachIneligibleReason({
        serviceType: "web_service",
        plan: "starter",
        runningPlan: "starter",
        numInstances: 2,
        autoscalingEnabled: false,
      }),
    ).toBe("capabilities.blockedMultipleInstances");
    expect(
      diskAttachIneligibleReason({
        serviceType: "web_service",
        plan: "starter",
        runningPlan: "starter",
        numInstances: 1,
        autoscalingEnabled: false,
      }),
    ).toBeNull();
  });

  // An untiered service's plan arrives as "" (bex-api omits the plan of an
  // empty tier), and bex-api's PaidPlan (""/"free" are not paid) refuses its
  // disk: the dashboard must not offer the attach form the server refuses.
  it("reads an untiered (empty-plan) service as not paid, like bex-api", () => {
    expect(
      diskAttachIneligibleReason({
        serviceType: "web_service",
        plan: "",
        runningPlan: "",
      }),
    ).toBe("services.diskPaidOnly");
    expect(
      diskAttachIneligibleReason({
        serviceType: "web_service",
        plan: "starter",
        runningPlan: "",
      }),
    ).toBe("services.diskPendingPaidDeploy");
    expect(
      diskAttachIneligibleReason({
        serviceType: "web_service",
        plan: "",
        runningPlan: "starter",
      }),
    ).toBe("services.diskPendingFreeDeploy");
  });
});

describe("opensDiskUpgradeDialog", () => {
  it("opens only when both saved and running plans are free on a disk-eligible type", () => {
    expect(
      opensDiskUpgradeDialog({
        type: "web_service",
        plan: "free",
        runningPlan: "free",
      }),
    ).toBe(true);
    expect(
      opensDiskUpgradeDialog({
        type: "web_service",
        plan: "free",
        runningPlan: null,
      }),
    ).toBe(true);
    expect(
      opensDiskUpgradeDialog({
        type: "web_service",
        plan: "starter",
        runningPlan: "free",
      }),
    ).toBe(false);
    expect(
      opensDiskUpgradeDialog({
        type: "web_service",
        plan: "free",
        runningPlan: "starter",
      }),
    ).toBe(false);
    expect(
      opensDiskUpgradeDialog({
        type: "cron_job",
        plan: "free",
        runningPlan: "free",
      }),
    ).toBe(false);
    // Untiered (plan "" on the wire) keeps the disk card, as the sidebar
    // badge and the layout's Disk frame read it; its Add Disk is refused by
    // diskAttachIneligibleReason instead.
    expect(
      opensDiskUpgradeDialog({
        type: "web_service",
        plan: "",
        runningPlan: "",
      }),
    ).toBe(false);
  });
});
