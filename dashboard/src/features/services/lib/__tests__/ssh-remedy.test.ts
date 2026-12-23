import { describe, expect, it } from "vitest";
import en from "@/i18n/resources-en";
import {
  awaitsFirstRelease,
  isCronShellEligible,
  shellAccess,
  sshRemedy,
} from "@/features/services/lib/ssh-remedy";

// A suspended service's header has no Connect since w3/107, so its Shell
// page is where these remedies show; the copy is what they say there.
describe("sshRemedy", () => {
  const copy = (key: keyof typeof en) => en[key];

  it("points a suspended service at Resume", () => {
    const remedy = sshRemedy({
      type: "web_service",
      suspended: true,
      plan: "starter",
    });
    expect(copy(remedy.reason)).toBe(
      "This service is suspended. Resume it to connect over SSH.",
    );
    expect(remedy.action).toEqual({
      label: "services.sshRemedyResume",
      path: "settings",
    });
    expect(copy(remedy.action!.label)).toBe("Resume service");
  });

  // w4/m183: a suspended Free service has both blockers, and resuming one
  // does not grant SSH, so the copy must not say it does.
  it("names both blockers on a suspended Free service without promising SSH after Resume", () => {
    const remedy = sshRemedy({
      type: "web_service",
      suspended: true,
      plan: "free",
    });
    expect(copy(remedy.reason)).toBe(
      "This service is suspended, and SSH needs a paid compute plan. Resuming restores traffic; Free services still don't include shell access.",
    );
    expect(remedy.action?.path).toBe("settings");
  });

  // An untiered App's plan reaches sshRemedy as "" (the raw cache spelling)
  // or null (the loaded ServiceView's). bex-api's sshPaidPlan refuses both
  // exactly as Free's, so a suspended untiered service has both blockers:
  // resuming it must not promise SSH, as w4/m183 pinned for Free.
  it.each(["", null] as const)(
    "names both blockers on a suspended untiered service (plan %j) without promising SSH after Resume",
    (plan) => {
      const remedy = sshRemedy({
        type: "web_service",
        suspended: true,
        plan,
      });
      expect(remedy.reason).toBe("services.sshUnavailableSuspendedUnpaid");
      expect(copy(remedy.reason)).toBe(
        "This service is suspended, and SSH needs a paid compute plan. Resuming restores traffic; shell access still needs a paid plan.",
      );
      expect(remedy.action).toEqual({
        label: "services.sshRemedyResume",
        path: "settings",
      });
    },
  );

  // The unsuspended untiered service's remedy is the plan change Free's
  // names, under the general explanation (which already says SSH requires
  // a paid service) rather than Free's named-Free copy.
  it.each(["", null] as const)(
    "points an unsuspended untiered service (plan %j) at its compute plan",
    (plan) => {
      expect(
        sshRemedy({ type: "web_service", suspended: false, plan }),
      ).toEqual({
        reason: "services.sshUnavailableHint",
        action: { label: "services.sshRemedyChangePlan", path: "plan" },
      });
    },
  );

  // w5/m928: SSH follows the plan the instances run. A Free-running service
  // with a paid plan saved is told to deploy it, not to change its plan; a
  // paid-running service with Free saved still has SSH until that deploy.
  it("points a Free-running service with a paid plan saved at deploying it", () => {
    const remedy = sshRemedy({
      type: "web_service",
      suspended: false,
      plan: "starter",
      runningPlan: "free",
    });
    expect(remedy).toEqual({
      reason: "services.sshUnavailablePendingPaidPlan",
      action: null,
    });
    expect(copy(remedy.reason)).toBe(
      "SSH needs a paid compute plan, and this service still runs Free. Deploy it to apply its saved compute plan.",
    );
  });

  it("does not send a paid-running service with Free saved to change its plan", () => {
    expect(
      sshRemedy({
        type: "web_service",
        suspended: false,
        plan: "free",
        runningPlan: "starter",
      }),
    ).toEqual({ reason: "services.sshUnavailableHint", action: null });
  });

  // An untiered saved plan ("") is not paid, so no deploy would give SSH:
  // the Free-running service keeps Free's remedy, as bex-api answers it.
  it("does not send a Free-running service with an untiered plan saved to deploy it", () => {
    expect(
      sshRemedy({
        type: "web_service",
        suspended: false,
        plan: "",
        runningPlan: "free",
      }),
    ).toEqual({
      reason: "services.sshUnavailableFree",
      action: { label: "services.sshRemedyChangePlan", path: "plan" },
    });
  });

  it("keeps the general explanation for a type no resume gives SSH", () => {
    for (const type of ["static_site", "cron_job"]) {
      expect(sshRemedy({ type, suspended: true, plan: "starter" })).toEqual({
        reason: "services.sshUnavailableHint",
        action: null,
      });
    }
  });
});

// w3/124: the Shell page's loading frame draws the cards the page will, from
// the service's raw fields.
describe("shellAccess", () => {
  it("follows the service's SSH address when it has been read", () => {
    expect(
      shellAccess({
        type: "web_service",
        plan: "starter",
        suspended: "not_suspended",
        sshAddress: "srv-a@ssh.oregon.bex.co",
      }),
    ).toEqual({ eligible: true });
    // No gateway: a paid, running service still has none, so the page says
    // shell access isn't available.
    expect(
      shellAccess({
        type: "web_service",
        plan: "starter",
        suspended: "not_suspended",
        sshAddress: null,
      }),
    ).toEqual({
      eligible: false,
      upgrade: false,
      remedy: { reason: "services.sshUnavailableHint", action: null },
    });
  });

  it.each([
    ["web_service", "starter", "not_suspended", true],
    ["private_service", "pro", "not_suspended", true],
    ["background_worker", "standard", null, true],
    ["web_service", "free", "not_suspended", false],
    ["web_service", "starter", "suspended", false],
    ["web_service", null, "not_suspended", false],
    // An untiered App reaches the dashboard as "" (bex-api's omitted-plan
    // spelling of an empty tier). bex-api's sshPaidPlan knows no tier for
    // it and the shell verb refuses it like Free's, so it is not eligible.
    ["web_service", "", "not_suspended", false],
    ["cron_job", "starter", "not_suspended", true],
    ["cron_job", "starter", "suspended", false],
    ["cron_job", "free", "not_suspended", false],
    ["cron_job", "", "not_suspended", false],
  ])(
    "predicts %s on %s (%s) as eligible: %s, without a read address",
    (type, plan, suspended, eligible) => {
      expect(shellAccess({ type, plan, suspended })?.eligible).toBe(eligible);
    },
  );

  // w1/201: before the first release goes live, the page still draws the
  // Web Shell card, refused, so its frame must too: it drew the unavailable
  // card, 570 to 590 px shorter at 1440.
  it("keeps the Web Shell, refused, for a known-empty revision", () => {
    for (const sshAddress of ["srv-a@ssh.oregon.bex.co", undefined]) {
      expect(
        shellAccess({
          type: "web_service",
          plan: "starter",
          suspended: "not_suspended",
          sshAddress,
          revision: "",
        }),
      ).toEqual({ eligible: true, unreleased: true });
    }
    // A service with no shell keeps its own card, released or not.
    expect(
      shellAccess({
        type: "web_service",
        plan: "starter",
        suspended: "suspended",
        revision: "",
      }),
    ).toEqual({
      eligible: false,
      upgrade: false,
      remedy: {
        reason: "services.sshUnavailableSuspended",
        action: { label: "services.sshRemedyResume", path: "settings" },
      },
    });
    expect(
      shellAccess({
        type: "web_service",
        plan: "starter",
        sshAddress: null,
        revision: "",
      }),
    ).toEqual({
      eligible: false,
      upgrade: false,
      remedy: { reason: "services.sshUnavailableHint", action: null },
    });
  });

  it("reads only a known-empty revision as no release live yet", () => {
    expect(awaitsFirstRelease({ revision: "" })).toBe(true);
    for (const revision of ["rev-3", null, undefined]) {
      expect(awaitsFirstRelease({ revision })).toBe(false);
    }
    expect(awaitsFirstRelease(null)).toBe(false);
  });

  it("keeps the address read when the release is known or unknown", () => {
    for (const revision of ["rev-3", undefined]) {
      expect(
        shellAccess({
          type: "web_service",
          plan: "starter",
          suspended: "not_suspended",
          sshAddress: "srv-a@ssh.oregon.bex.co",
          revision,
        }),
      ).toEqual({ eligible: true });
    }
  });

  it.each([
    ["Failed", null, { eligible: true, offline: true }],
    ["Running", 0, { eligible: true, offline: true }],
    ["Running", 1, { eligible: true }],
    ["Deploying", 0, { eligible: true }],
  ])(
    "reserves the matching header for a released %s service",
    (phase, runningInstances, expected) => {
      expect(
        shellAccess({
          type: "web_service",
          plan: "starter",
          suspended: "not_suspended",
          revision: "rev-1",
          phase,
          runningInstances,
        }),
      ).toEqual(expected);
    },
  );

  // w5/m928: the Shell tab follows the plan the instances run, as bex-api's
  // shell and SSH gates do.
  it("opens the upgrade dialog while the instances run Free, whatever plan is saved", () => {
    expect(
      shellAccess({
        type: "web_service",
        plan: "starter",
        runningPlan: "free",
        suspended: "not_suspended",
        sshAddress: null,
      }),
    ).toEqual({ eligible: false, upgrade: true });
  });

  it("keeps the shell while the instances run a paid plan with Free saved", () => {
    expect(
      shellAccess({
        type: "web_service",
        plan: "free",
        runningPlan: "starter",
        suspended: "not_suspended",
        sshAddress: "srv-a@ssh.oregon.bex.co",
      }),
    ).toEqual({ eligible: true });
    // Predicted from the cached list, which names no address.
    expect(
      shellAccess({
        type: "web_service",
        plan: "free",
        runningPlan: "starter",
        suspended: "not_suspended",
      }),
    ).toEqual({ eligible: true });
  });

  it("names a suspended service's remedy", () => {
    expect(
      shellAccess({
        type: "background_worker",
        plan: "starter",
        suspended: "suspended",
      }),
    ).toEqual({
      eligible: false,
      upgrade: false,
      remedy: {
        reason: "services.sshUnavailableSuspended",
        action: { label: "services.sshRemedyResume", path: "settings" },
      },
    });
  });

  // w1/m693: Render checks the plan before whether the service runs, so a
  // Free service's page is the upgrade dialog, suspended, unreleased or not.
  it.each([
    ["web_service", "not_suspended", undefined],
    ["web_service", "suspended", undefined],
    ["web_service", "not_suspended", ""],
    ["private_service", "not_suspended", undefined],
    ["background_worker", "suspended", undefined],
  ])(
    "opens the upgrade dialog on a Free %s (%s, revision %s)",
    (type, suspended, revision) => {
      expect(shellAccess({ type, plan: "free", suspended, revision })).toEqual({
        eligible: false,
        upgrade: true,
      });
    },
  );

  it("leaves a static site or cron job its own explanation, whatever the plan", () => {
    for (const type of ["static_site", "cron_job"]) {
      expect(shellAccess({ type, plan: "free" })).toEqual({
        eligible: false,
        upgrade: false,
        remedy: { reason: "services.sshUnavailableHint", action: null },
      });
    }
  });

  // w6/m1001: a cron job's Shell opens a temporary instance, so it needs no
  // SSH address, and is never offline between runs.
  it("opens a paid cron job's Shell with no SSH address, offline or not", () => {
    expect(
      shellAccess({
        type: "cron_job",
        plan: "starter",
        suspended: "not_suspended",
        sshAddress: null,
        revision: "rev-1",
        phase: "running",
        runningInstances: 0,
      }),
    ).toEqual({ eligible: true });
    expect(
      shellAccess({
        type: "cron_job",
        plan: "starter",
        suspended: "not_suspended",
        revision: "",
      }),
    ).toEqual({ eligible: true, cron: true, unreleased: true });
  });

  // w6/m1001's cron Shell reads the loaded service, whose untiered plan
  // arrives as "": the same not-paid spelling the fallback above reads.
  it('does not open a cron Shell on an untiered ("") plan', () => {
    expect(isCronShellEligible({ type: "cron_job", plan: "" })).toBe(false);
    expect(isCronShellEligible({ type: "cron_job", plan: "starter" })).toBe(
      true,
    );
  });

  it("is undecided until the type is known", () => {
    expect(shellAccess(null)).toBeNull();
    expect(shellAccess({ plan: "starter" })).toBeNull();
  });
});
