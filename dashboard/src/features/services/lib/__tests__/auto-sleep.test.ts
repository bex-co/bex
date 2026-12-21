import { describe, it, expect } from "vitest";
import {
  autoSleepEligible,
  autoSleepEligibleType,
  planSleeps,
  showsFreeSpinDownNotice,
} from "@/features/services/lib/auto-sleep";

describe("auto-sleep eligibility", () => {
  it("only gives public web services an activator wake path", () => {
    expect(autoSleepEligibleType("web_service")).toBe(true);
    for (const type of [
      "private_service",
      "background_worker",
      "cron_job",
      "static_site",
    ]) {
      expect(autoSleepEligibleType(type)).toBe(false);
    }
  });

  it("also requires a free or untiered plan", () => {
    expect(autoSleepEligible("web_service", null)).toBe(true);
    // bex-api omits the plan of an untiered App as "" on the wire (its view
    // omits Plan for an empty tier), and the operator sleeps that App.
    expect(autoSleepEligible("web_service", "")).toBe(true);
    expect(autoSleepEligible("web_service", "free")).toBe(true);
    expect(autoSleepEligible("web_service", "starter")).toBe(false);
    expect(autoSleepEligible("private_service", "free")).toBe(false);
  });
});

describe("planSleeps", () => {
  it("is true only for free/untiered plans (paid tiers stay always-on)", () => {
    expect(planSleeps(null)).toBe(true); // untiered bare CR defaults to free
    expect(planSleeps("")).toBe(true); // the wire's spelling of that omission
    expect(planSleeps("free")).toBe(true);
    expect(planSleeps("starter")).toBe(false);
    expect(planSleeps("pro_plus")).toBe(false);
  });
});

// w4/m727: Render's `qN` shows for a Free plan with no suspender; bex's Free
// sleeps only on a public web service, the one type it shows for.
describe("showsFreeSpinDownNotice", () => {
  const free = { type: "web_service", plan: "free", suspended: false };

  it("holds for a Free web service that is not suspended", () => {
    expect(showsFreeSpinDownNotice(free)).toBe(true);
  });

  it.each([
    ["a paid plan", { plan: "starter" }],
    ["an untiered App", { plan: null }],
    ["a suspended service", { suspended: true }],
    ["a static site", { type: "static_site" }],
    ["a private service", { type: "private_service" }],
    ["a worker still on Free", { type: "background_worker" }],
  ])("does not hold for %s", (_, over) => {
    expect(showsFreeSpinDownNotice({ ...free, ...over })).toBe(false);
  });

  it("does not hold before the service is known", () => {
    expect(showsFreeSpinDownNotice(null)).toBe(false);
    expect(showsFreeSpinDownNotice(undefined)).toBe(false);
  });

  // w5/m928: the instances spin down on the plan they run, until the deploy
  // that applies a saved plan.
  it("follows the plan the instances run during a saved plan change", () => {
    expect(
      showsFreeSpinDownNotice({
        ...free,
        plan: "starter",
        runningPlan: "free",
      }),
    ).toBe(true);
    expect(
      showsFreeSpinDownNotice({
        ...free,
        plan: "free",
        runningPlan: "starter",
      }),
    ).toBe(false);
  });
});
