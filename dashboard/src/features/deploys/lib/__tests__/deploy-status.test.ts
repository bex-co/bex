import { describe, expect, it } from "vitest";

import {
  deployEndedStatus,
  deployFilterStatusKey,
  deployStatusActions,
  deployStatusKey,
  deployStatusVariant,
  deployTriggerActions,
  deployTriggerKey,
  deployTriggerLabel,
  type DeployTriggerFacts,
  isCancelableDeployStatus,
  isRollbackableDeployStatus,
  isTerminalDeployStatus,
  offersDashboardCancel,
  rollbackBuildAvailable,
} from "../deploy-status";

describe("deployEndedStatus (w1/m138)", () => {
  it("prefers the backend's exact failure kind over the lossy mapping", () => {
    expect(
      deployEndedStatus({
        deployStatus: "failed",
        fullDeployStatus: "build_failed",
      }),
    ).toBe("build_failed");
    expect(
      deployEndedStatus({
        deployStatus: "failed",
        fullDeployStatus: "pre_deploy_failed",
      }),
    ).toBe("pre_deploy_failed");
  });

  it("maps Render's 3-value status when the extra is absent (older events)", () => {
    expect(deployEndedStatus({ deployStatus: "succeeded" })).toBe("live");
    expect(deployEndedStatus({ deployStatus: "failed" })).toBe("update_failed");
    expect(deployEndedStatus({ deployStatus: "canceled" })).toBe("canceled");
    expect(deployEndedStatus(null)).toBe("");
    expect(deployEndedStatus(undefined)).toBe("");
  });
});

describe("deployStatusKey", () => {
  it.each([
    ["created", "deploys.statusCreated", false],
    ["queued", "deploys.statusQueued", false],
    ["build_in_progress", "deploys.statusBuildInProgress", false],
    ["build_failed", "deploys.statusDeployFailed", true],
    ["pre_deploy_in_progress", "deploys.statusPreDeployInProgress", false],
    ["pre_deploy_failed", "deploys.statusDeployFailed", true],
    ["update_in_progress", "deploys.statusUpdateInProgress", false],
    ["update_failed", "deploys.statusDeployFailed", true],
    ["live", "deploys.statusLive", true],
    ["deactivated", "deploys.statusDeactivated", true],
    ["canceled", "deploys.statusCanceled", true],
  ] as const)("maps %s to %s and terminal=%s", (status, key, terminal) => {
    expect(deployStatusKey(status)).toBe(key);
    expect(isTerminalDeployStatus(status)).toBe(terminal);
    expect(isCancelableDeployStatus(status)).toBe(!terminal);
  });

  it("classifies terminal failures consistently", () => {
    expect(deployStatusVariant("build_failed")).toBe("destructive");
    expect(deployStatusVariant("pre_deploy_failed")).toBe("destructive");
    expect(isTerminalDeployStatus("build_failed")).toBe(true);
    expect(isTerminalDeployStatus("pre_deploy_failed")).toBe(true);
  });

  it("never returns an empty or unscoped translation key", () => {
    expect(deployStatusKey("")).toBe("deploys.statusUnknown");
    expect(deployStatusKey("surprise")).toBe("deploys.statusUnknown");
  });

  it("offers rollback only to a previous (deactivated) deploy, never the current live one", () => {
    // w4/051: the current live deploy is not a rollback target — rolling back to
    // it is a no-op restart, and the deploys list already excludes it.
    expect(isRollbackableDeployStatus("live")).toBe(false);
    expect(isRollbackableDeployStatus("deactivated")).toBe(true);
    expect(isRollbackableDeployStatus("build_failed")).toBe(false);
    expect(isRollbackableDeployStatus("update_in_progress")).toBe(false);
  });
});

// w41/m5: a build no longer kept and one built for another runtime are both
// no rollback target, nor is a deploy whose settings are no longer stored
// (w34-routine/653); an older server's answer, null, leaves the deploy to its
// status.
describe("rollbackBuildAvailable", () => {
  it("is false for a build gone or built for another runtime, or settings gone", () => {
    for (const buildAvailable of [true, null]) {
      expect(
        rollbackBuildAvailable({ buildAvailable, settingsAvailable: false }),
      ).toBe(false);
    }
    expect(
      rollbackBuildAvailable({ buildAvailable: true, settingsAvailable: true }),
    ).toBe(true);
    expect(rollbackBuildAvailable({ buildAvailable: false })).toBe(false);
    expect(
      rollbackBuildAvailable({ buildAvailable: true, runtimeChanged: true }),
    ).toBe(false);
    expect(
      rollbackBuildAvailable({ buildAvailable: null, runtimeChanged: true }),
    ).toBe(false);
    expect(
      rollbackBuildAvailable({ buildAvailable: true, runtimeChanged: false }),
    ).toBe(true);
    expect(
      rollbackBuildAvailable({ buildAvailable: null, runtimeChanged: null }),
    ).toBeNull();
    expect(rollbackBuildAvailable({})).toBeNull();
  });

  it("decides the Rollback control as a gone build does", () => {
    expect(
      deployStatusActions(
        "deactivated",
        rollbackBuildAvailable({ buildAvailable: true, runtimeChanged: true }),
        true,
      ).rollback,
    ).toBe(false);
  });
});

describe("deployTriggerKey", () => {
  it.each([
    ["create", "deploys.triggerCreate"],
    ["api", "deploys.triggerApi"],
    ["manual", "deploys.triggerManual"],
    ["deploy_hook", "deploys.triggerDeployHook"],
    ["blueprint", "deploys.triggerBlueprint"],
    ["new_commit", "deploys.triggerNewCommit"],
    ["config_change", "deploys.triggerConfigChange"],
    ["settings_change", "deploys.triggerSettingsChange"],
    ["restart", "deploys.triggerRestart"],
    ["service_resumed", "deploys.triggerServiceResumed"],
    ["deployed_by_render", "deploys.triggerDeployedByRender"],
  ] as const)("maps trigger=%s to %s", (trigger, key) => {
    expect(deployTriggerKey(trigger)).toBe(key);
  });

  it("returns null for an unrecognized trigger so the caller can fall back", () => {
    expect(deployTriggerKey("surprise")).toBeNull();
  });
});

// w1/m805: the words an API deploy reads with, from Render's
// triggerDetails.type and userAgent. The fake t shows the key and values.
describe("deployTriggerActions and deployTriggerLabel for an API deploy", () => {
  const t = (key: string, values?: Record<string, string>) =>
    values ? `${key}(${Object.values(values).join(",")})` : key;
  const facts = (over: Partial<DeployTriggerFacts>): DeployTriggerFacts => ({
    trigger: "api",
    rollbackOf: "",
    ...over,
  });

  it.each<[string, Partial<DeployTriggerFacts>, string | null]>([
    [
      "an API deploy naming its client",
      { triggerType: "api", triggerUserAgent: "curl/8.7.1" },
      "deploys.triggerApiViaClientBy(curl/8.7.1)",
    ],
    [
      "an API deploy with no client",
      { triggerType: "api", triggerUserAgent: null },
      "deploys.triggerApiBy",
    ],
    [
      "a key's GraphQL deploy",
      { trigger: "manual", triggerType: "api", triggerUserAgent: "curl/8.7.1" },
      "deploys.triggerApiViaClientBy(curl/8.7.1)",
    ],
    [
      "a key's rollback naming its client",
      {
        trigger: "rollback",
        rollbackOf: "dep-0",
        triggerType: "api",
        triggerUserAgent: "curl/8.7.1",
      },
      "deploys.triggerRollbackViaClientBy(curl/8.7.1)",
    ],
    [
      "a key's rollback with no client",
      { trigger: "rollback", rollbackOf: "dep-0", triggerType: "api" },
      "deploys.triggerRollbackApiBy",
    ],
    [
      "a dashboard rollback",
      { trigger: "rollback", rollbackOf: "dep-0", triggerType: "rollback" },
      "deploys.triggerRollbackBy",
    ],
    [
      "a dashboard deploy",
      { trigger: "manual", triggerType: "manual" },
      "deploys.triggerManualBy",
    ],
    [
      "a key's environment change",
      {
        trigger: "config_change",
        triggerType: "env_updated",
        triggerUserAgent: null,
      },
      "deploys.triggerConfigChangeBy",
    ],
    // A server older than triggerDetails.type keeps bex's trigger.
    [
      "an older server's API deploy",
      { triggerType: "" },
      "deploys.triggerApiBy",
    ],
    ["a restart", { trigger: "restart", triggerType: "other" }, null],
  ])("words %s", (_, over, other) => {
    expect(deployTriggerActions(facts(over), t)?.other ?? null).toBe(other);
  });

  it("words the viewer's own with the same client", () => {
    expect(
      deployTriggerActions(
        facts({ triggerType: "api", triggerUserAgent: "curl/8.7.1" }),
        t,
      )?.you,
    ).toBe("deploys.triggerApiViaClientByYou(curl/8.7.1)");
    expect(
      deployTriggerActions(
        facts({ trigger: "rollback", rollbackOf: "dep-0", triggerType: "api" }),
        t,
      )?.you,
    ).toBe("deploys.triggerRollbackApiByYou");
  });

  it.each<[string, Partial<DeployTriggerFacts>, string]>([
    [
      "an API deploy's client",
      { triggerType: "api", triggerUserAgent: "curl/8.7.1" },
      "curl/8.7.1",
    ],
    [
      "an API rollback's client",
      {
        trigger: "rollback",
        rollbackOf: "dep-0",
        triggerType: "api",
        triggerUserAgent: "curl/8.7.1",
      },
      "curl/8.7.1",
    ],
    [
      "an API deploy with no client",
      { triggerType: "api" },
      "deploys.triggerApi",
    ],
    [
      "an API rollback with no client",
      { trigger: "rollback", rollbackOf: "dep-0", triggerType: "api" },
      "deploys.triggerRollback(dep-0)",
    ],
    // Only an API deploy carries a client; another type's is never shown.
    [
      "a manual deploy",
      {
        trigger: "manual",
        triggerType: "manual",
        triggerUserAgent: "curl/8.7.1",
      },
      "deploys.triggerManual",
    ],
  ])("labels %s", (_, over, label) => {
    expect(deployTriggerLabel(facts(over), t)).toBe(label);
  });
});

describe("Cancel on a cron job (w4/m994)", () => {
  it("is not offered for a cron job's open deploy, and is for any other type", () => {
    expect(offersDashboardCancel("cron_job")).toBe(false);
    expect(offersDashboardCancel("web_service")).toBe(true);
    expect(offersDashboardCancel(undefined)).toBe(true);
    expect(
      deployStatusActions("build_in_progress", true, false, false).cancel,
    ).toBe(false);
    expect(
      deployStatusActions("build_in_progress", true, true, true).cancel,
    ).toBe(true);
    expect(deployStatusActions("build_in_progress", true, true).cancel).toBe(
      true,
    );
  });
});

describe("the status filter keeps one label per state (w4/m994)", () => {
  it("tells the three failures apart though a row reads Deploy failed", () => {
    const keys = ["build_failed", "pre_deploy_failed", "update_failed"].map(
      deployFilterStatusKey,
    );
    expect(new Set(keys).size).toBe(3);
    expect(keys).not.toContain(deployStatusKey("build_failed"));
  });
});
