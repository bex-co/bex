import { describe, expect, it } from "vitest";
import type { LinkedServicesQuery } from "@/graphql/definitions";
import {
  buildsBehind,
  defaultSelectedIds,
  deployResults,
  isStartedOrQueued,
  linkedServiceRows,
  linkedSourceBuilds,
  notStartedCount,
  refusedResults,
  type LinkedSourceBuild,
} from "../linked-services";

// The Rebuild and deploy dialog's rules (w3/177), as Render's bundle computes
// them: the order of its rows, which start selected, which cannot be chosen,
// how far behind a service's running build is, and what a run reports.

type Service = NonNullable<
  NonNullable<LinkedServicesQuery["services"]>[number]
>;

function service(id: string, over: Partial<Service> = {}): Service {
  return {
    __typename: "Service",
    id,
    name: id,
    displayName: null,
    type: "web_service",
    plan: "starter",
    phase: "Running",
    suspended: "not_suspended",
    suspenders: [],
    autoDeploy: true,
    autoDeployTrigger: "commit",
    ...over,
  };
}

function read(
  linked: string[],
  services: Service[],
  builds: NonNullable<LinkedServicesQuery["builds"]> = [],
): LinkedServicesQuery {
  return {
    buildSource: {
      __typename: "BuildSource",
      id: "bds-1",
      name: "shared-api",
      serviceLinks: linked.map((id) => ({
        __typename: "BuildSourceServiceLink",
        id,
        name: `link-${id}`,
      })),
    },
    builds,
    services,
  };
}

describe("linkedServiceRows", () => {
  it("lists the page's service first, then the deployable ones, then by name", () => {
    const rows = linkedServiceRows(
      read(
        ["srv-b", "srv-susp", "srv-a", "srv-me"],
        [
          service("srv-b", { name: "bravo" }),
          service("srv-susp", {
            name: "aardvark",
            suspended: "suspended",
            suspenders: ["user"],
          }),
          service("srv-a", { name: "alpha" }),
          service("srv-me", { name: "zulu" }),
          // Not linked to this source: no row.
          service("srv-other", { name: "other" }),
        ],
      ),
      "srv-me",
    );
    expect(rows.map((row) => row.name)).toEqual([
      "zulu",
      "alpha",
      "bravo",
      "aardvark",
    ]);
  });

  it("shows a service under the name its pages use", () => {
    const [row] = linkedServiceRows(
      read(
        ["srv-1"],
        [service("srv-1", { name: "api", displayName: " API " })],
      ),
      "srv-x",
    );
    expect(row.name).toBe(" API ");
  });

  it("says who suspended a service, its owner before the platform", () => {
    const reason = (suspenders: string[]) =>
      linkedServiceRows(
        read(
          ["srv-1"],
          [service("srv-1", { suspended: "suspended", suspenders })],
        ),
        "srv-x",
      )[0].deployBlockedReason;
    expect(reason(["user"])).toBe("resume");
    expect(reason(["user", "billing"])).toBe("resume");
    expect(reason(["billing"])).toBe("byPlatform");
    expect(reason(["stuck_crashlooping"])).toBe("byPlatform");
    expect(reason([])).toBe("suspended");
    // Suspenders left over on a running service block nothing.
    expect(
      linkedServiceRows(
        read(["srv-1"], [service("srv-1", { suspenders: ["user"] })]),
        "srv-x",
      )[0].deployBlockedReason,
    ).toBeNull();
  });

  it("reads Auto-Deploy from the trigger, and from the older switch without one", () => {
    const row = (over: Partial<Service>) =>
      linkedServiceRows(read(["srv-1"], [service("srv-1", over)]), "srv-x")[0];
    expect(row({ autoDeployTrigger: "checksPass" })).toMatchObject({
      autoDeployTrigger: "checksPass",
      isAutoDeployOn: true,
    });
    expect(row({ autoDeployTrigger: "off", autoDeploy: true })).toMatchObject({
      autoDeployTrigger: "off",
      isAutoDeployOn: false,
    });
    expect(row({ autoDeployTrigger: null, autoDeploy: true })).toMatchObject({
      autoDeployTrigger: "commit",
      isAutoDeployOn: true,
    });
    expect(row({ autoDeployTrigger: null, autoDeploy: false })).toMatchObject({
      autoDeployTrigger: "off",
      isAutoDeployOn: false,
    });
  });

  it("keeps a linked service the workspace's list does not hold, as unknown", () => {
    const [row] = linkedServiceRows(read(["srv-gone"], []), "srv-x");
    expect(row).toMatchObject({
      id: "srv-gone",
      name: "link-srv-gone",
      known: false,
      autoDeployTrigger: null,
      isAutoDeployOn: false,
      deployBlockedReason: null,
    });
  });

  it("has no rows before the read answers", () => {
    expect(linkedServiceRows(undefined, "srv-1")).toEqual([]);
  });
});

describe("defaultSelectedIds", () => {
  it("selects the page's service and every deployable one with Auto-Deploy on", () => {
    const rows = linkedServiceRows(
      read(
        ["srv-me", "srv-auto", "srv-checks", "srv-off", "srv-susp"],
        [
          service("srv-me", { autoDeployTrigger: "off" }),
          service("srv-auto"),
          service("srv-checks", { autoDeployTrigger: "checksPass" }),
          service("srv-off", { autoDeployTrigger: "off" }),
          // Auto-Deploy on, but suspended: a build cannot deploy to it.
          service("srv-susp", { suspended: "suspended", suspenders: ["user"] }),
        ],
      ),
      "srv-me",
    );
    expect(defaultSelectedIds(rows, "srv-me").sort()).toEqual([
      "srv-auto",
      "srv-checks",
      "srv-me",
    ]);
  });

  it("leaves the page's own service out when it is suspended", () => {
    const rows = linkedServiceRows(
      read(
        ["srv-me"],
        [
          service("srv-me", {
            suspended: "suspended",
            suspenders: ["billing"],
          }),
        ],
      ),
      "srv-me",
    );
    expect(defaultSelectedIds(rows, "srv-me")).toEqual([]);
  });
});

describe("buildsBehind", () => {
  const builds: LinkedSourceBuild[] = [
    { id: "bld-5", createdAt: "2026-12-03T05:00:00Z", status: "failed" },
    { id: "bld-4", createdAt: "2026-12-03T04:00:00Z", status: "succeeded" },
    { id: "bld-3", createdAt: "2026-12-03T03:00:00Z", status: "canceled" },
    { id: "bld-2", createdAt: "2026-12-03T02:00:00Z", status: "succeeded" },
    { id: "bld-1", createdAt: "2026-12-03T01:00:00Z", status: "succeeded" },
  ];

  it("counts only the succeeded builds newer than the running one", () => {
    expect(buildsBehind("bld-1", builds)).toBe(2);
    expect(buildsBehind("bld-2", builds)).toBe(1);
    // Only a failed build is newer: nothing to deploy.
    expect(buildsBehind("bld-4", builds)).toBe(0);
  });

  it("is zero on the newest build, with no running build, or one off the page", () => {
    expect(buildsBehind("bld-5", builds)).toBe(0);
    expect(buildsBehind(null, builds)).toBe(0);
    expect(buildsBehind("bld-0", builds)).toBe(0);
    expect(buildsBehind("bld-1", [])).toBe(0);
  });

  it("reads the builds from the dialog's read", () => {
    expect(
      linkedSourceBuilds(
        read(
          [],
          [],
          [
            {
              __typename: "Build",
              id: "bld-2",
              createdAt: "2026-12-03T02:00:00Z",
              buildRun: {
                __typename: "BuildRun",
                id: "dep-2",
                status: "failed",
              },
            },
            // An image source's build has no run.
            {
              __typename: "Build",
              id: "bld-1",
              createdAt: null,
              buildRun: null,
            },
            null,
          ],
        ),
      ),
    ).toEqual([
      { id: "bld-2", createdAt: "2026-12-03T02:00:00Z", status: "failed" },
      { id: "bld-1", createdAt: null, status: "" },
    ]);
  });
});

describe("deployResults", () => {
  it("reports each requested service's deploy, skip or silence", () => {
    const results = deployResults(
      ["srv-1", "srv-2", "srv-3", "srv-4", "srv-5"],
      {
        deploys: [{ serviceId: "srv-1", deployId: "dep-9" }],
        queuedServices: [],
        skippedServices: [
          { serviceId: "srv-2", reason: "suspended" },
          { serviceId: "srv-3", reason: "DEPLOYS_SHUT_OFF" },
          { serviceId: "srv-4", reason: "something_new" },
        ],
      },
    );
    expect(results).toEqual({
      "srv-1": { status: "started", deployId: "dep-9" },
      "srv-2": { status: "notStarted", reason: "suspended" },
      "srv-3": { status: "notStarted", reason: "deploysShutOff" },
      "srv-4": { status: "notStarted", reason: "unknown" },
      // Neither deployed nor skipped: its deploy did not start.
      "srv-5": { status: "notStarted", reason: "unknown" },
    });
    expect(notStartedCount(results)).toBe(4);
  });

  it("counts a deploy queued behind one in progress as sent, not as one that didn't start", () => {
    const results = deployResults(["srv-1", "srv-2", "srv-3"], {
      deploys: [{ serviceId: "srv-1", deployId: "dep-9" }],
      queuedServices: [{ serviceId: "srv-2" }],
      skippedServices: [],
    });
    expect(results).toEqual({
      "srv-1": { status: "started", deployId: "dep-9" },
      "srv-2": { status: "queued" },
      "srv-3": { status: "notStarted", reason: "unknown" },
    });
    expect(notStartedCount(results)).toBe(1);
    expect(Object.values(results).map(isStartedOrQueued)).toEqual([
      true,
      true,
      false,
    ]);
    expect(isStartedOrQueued(undefined)).toBe(false);
    expect(isStartedOrQueued({ status: "starting" })).toBe(false);
  });

  it("marks every requested service when the build itself was refused", () => {
    expect(refusedResults(["srv-1", "srv-2"], "billing is past due")).toEqual({
      "srv-1": {
        status: "notStarted",
        reason: "unknown",
        message: "billing is past due",
      },
      "srv-2": {
        status: "notStarted",
        reason: "unknown",
        message: "billing is past due",
      },
    });
    expect(refusedResults(["srv-1"], "")).toEqual({
      "srv-1": { status: "notStarted", reason: "unknown" },
    });
  });
});
