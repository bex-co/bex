import { translator } from "../../../translations/__tests__/translator";
import { hasInstanceMetrics, hasInstances, instancesFact } from "../instances";

const service = (
  changes: Partial<Parameters<typeof instancesFact>[0]> = {},
) => ({
  type: "web_service",
  phase: "Running",
  suspended: "not_suspended",
  replicas: 2,
  runningInstances: 2,
  runningPlan: "starter",
  revision: "rev-1",
  ...changes,
});
const fact = (changes: Parameters<typeof service>[0]) =>
  instancesFact(service(changes), translator("en"));

describe("the instances of a service", () => {
  it("counts what runs, not the number that was set", () => {
    expect(fact({})).toBe("2");
    expect(fact({ runningInstances: 5 })).toBe("5");
    expect(fact({ phase: "Deploying", runningInstances: 0 })).toBe("0");
    expect(fact({ runningInstances: null })).toBe("2");
  });

  it("says how many come back after a sleep or a suspension", () => {
    const asleep = { phase: "Hibernated", runningInstances: 0 };
    expect(fact({ ...asleep, runningPlan: "free" })).toBe("0 (2 when awake)");
    // A suspended service hibernates too, and no request wakes it.
    expect(
      fact({ ...asleep, runningPlan: "free", suspended: "suspended" }),
    ).toBe("0 (2 when resumed)");
    expect(fact({ suspended: "suspended" })).toBe("0 (2 when resumed)");
    // Nothing wakes a paid service or one without a public address.
    expect(fact(asleep)).toBe("0");
    expect(
      fact({ ...asleep, runningPlan: "free", type: "private_service" }),
    ).toBe("0");
  });

  it("is zero before a first release is live", () => {
    const never = { revision: "", runningInstances: 0 };
    expect(fact({ ...never, phase: "Canceled" })).toBe("0");
    expect(fact({ ...never, phase: "Building" })).toBe("0");
    expect(fact({ ...never, suspended: "suspended" })).toBe("0");
  });

  it("does not guess a number the server left out", () => {
    expect(fact({ replicas: null })).toBe("—");
  });

  it("exist for the types that run all the time, with metrics above Free", () => {
    for (const [type, instances] of [
      ["web_service", true],
      ["private_service", true],
      ["background_worker", true],
      ["static_site", false],
      ["cron_job", false],
      [null, false],
    ] as const) {
      expect(hasInstances(type)).toBe(instances);
      expect(hasInstanceMetrics(service({ type }))).toBe(instances);
      expect(hasInstanceMetrics(service({ type, runningPlan: "free" }))).toBe(
        false,
      );
    }
    expect(hasInstanceMetrics(undefined)).toBe(false);
  });
});
