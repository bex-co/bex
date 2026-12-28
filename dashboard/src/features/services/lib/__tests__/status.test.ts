import { describe, it, expect } from "vitest";
import {
  toServiceView,
  deriveStatus,
  computeStats,
  isSuspended,
  isSleeping,
  isConvergingPhase,
  runsInstances,
  suspendedNoticeKind,
  suspendedNoticeKindFor,
} from "@/features/services/lib/status";
import type { ServicesQuery, ServerQuery } from "@/graphql/definitions";
import type { ServiceView } from "@/features/services/types";

type ServiceNode = NonNullable<NonNullable<ServicesQuery["services"]>[number]>;
type ServerNode = NonNullable<ServerQuery["server"]>;

function node(overrides: Partial<ServiceNode> = {}): ServiceNode {
  return {
    __typename: "Service",
    id: "app",
    name: "app",
    immutableName: null,
    slug: null,
    displayName: null,
    type: "web_service",
    suspended: "not_suspended",
    suspenders: [],
    billingSuspension: null,
    dashboardUrl: "https://app.onbex.co",
    url: "https://app.onbex.co",
    createdAt: "2026-01-01T00:00:00Z",
    updatedAt: null,
    lastDeployedAt: null,
    runtime: null,
    dataCenter: {
      __typename: "DataCenter" as const,
      id: "fsn1",
      name: "Falkenstein, Germany",
    },
    phase: "Running",
    replicas: 1,
    runningInstances: null,
    revision: "abc123",
    plan: "starter",
    runningPlan: null,
    undeployedChangesApplying: false,
    repo: null,
    branch: null,
    imagePath: null,
    registryCredentialId: null,
    blueprintId: null,
    projectId: null,
    autoDeploy: null,
    buildSourceId: null,
    ...overrides,
  };
}

function svc(overrides: Partial<ServiceView> = {}): ServiceView {
  return {
    id: "app",
    name: "app",
    slug: null,
    immutableName: null,
    type: "web_service",
    suspended: false,
    phase: "Running",
    url: "https://app.onbex.co",
    internalAddress: null,
    createdAt: "2026-01-01T00:00:00Z",
    sshAddress: null,
    replicas: 1,
    revision: "abc123",
    plan: "free",
    runningPlan: null,
    maintenanceMode: null,
    schedule: null,
    command: null,
    runs: [],
    repo: null,
    branch: null,
    imagePath: null,
    buildSourceId: null,
    rootDir: null,
    runtime: null,
    builder: null,
    buildCommand: null,
    startCommand: null,
    dockerfilePath: null,
    dockerContext: null,
    registryCredentialId: null,
    buildFilter: null,
    autoDeploy: null,
    autoDeployTrigger: null,
    autoDeployDisabledReason: null,
    isGithubRepoEmpty: false,
    notifyOnFail: null,
    notificationsToSend: null,
    renderSubdomainPolicy: null,
    healthCheckPath: null,
    port: 3000,
    preDeployCommand: null,
    publishPath: null,
    routes: [],
    headers: [],
    ipAllowList: null,
    ipAllowListEntries: null,
    outboundIps: null,
    ...overrides,
  };
}

function server(overrides: Partial<ServerNode> = {}): ServerNode {
  return {
    __typename: "Service",
    id: "app",
    ownerId: null,
    name: "app",
    slug: null,
    immutableName: null,
    displayName: null,
    type: "web_service",
    suspended: "not_suspended",
    suspenders: [],
    billingSuspension: null,
    dashboardUrl: null,
    region: null,
    dataCenter: {
      __typename: "DataCenter" as const,
      id: "fsn1",
      name: "Falkenstein, Germany",
    },
    url: null,
    publicRoutingNotice: null,
    undeployedChangesApplying: null,
    undeployedChanges: null,
    undeployedChangesReason: null,
    servingImage: null,
    internalAddress: null,
    createdAt: null,
    sshAddress: null,
    phase: "Running",
    replicas: 1,
    runningInstances: null,
    autoscaling: null,
    revision: null,
    plan: "starter",
    runningPlan: null,
    repo: null,
    branch: null,
    imagePath: null,
    buildSourceId: null,
    blueprintId: null,
    rootDir: null,
    runtime: null,
    builder: null,
    buildCommand: null,
    startCommand: null,
    dockerfilePath: null,
    dockerContext: null,
    registryCredentialId: null,
    autoDeploy: null,
    autoDeployTrigger: null,
    autoDeployDisabledReason: null,
    isGithubRepoEmpty: false,
    environmentId: null,
    projectId: null,
    linkedEnvGroupIds: null,
    pushDeliveryMethod: null,
    repoAccessLost: null,
    notifyOnFail: null,
    notificationsToSend: null,
    renderSubdomainPolicy: null,
    healthCheckPath: null,
    port: 3000,
    openPorts: null,
    preDeployCommand: null,
    schedule: null,
    command: null,
    lastSuccessfulRunAt: null,
    nextRunAt: null,
    publishPath: null,
    ipAllowList: null,
    maintenanceMode: { __typename: "MaintenanceMode", enabled: false, uri: "" },
    cacheProfile: "no-cache",
    savedCacheProfile: "no-cache",
    buildFilter: null,
    runs: null,
    routes: null,
    headers: null,
    ipAllowListEntries: null,
    ipAllowListProxiedDomains: null,
    outboundIps: null,
    disk: null,
    ...overrides,
  };
}

// w3/107, w3/125: Render's suspension banner (`Lr`) is chosen by who made
// the suspension, checking the platform's suspensions before the owner's,
// and for a billing one by its cause: the bandwidth (Monthly Quota Exceeded)
// before the Free instance hours (Free Tier Usage Exceeded) before a Free web
// service's high egress (Free Tier High Egress, w5/m777).
describe("suspendedNoticeKind", () => {
  it.each([
    [["user"], null, "manual"],
    [["stuck_crashlooping"], null, "crashLoop"],
    [["billing"], "free_tier_usage_exceeded", "freeUsage"],
    [["billing"], "monthly_quota_exceeded", "bandwidth"],
    [["billing"], "free_tier_high_egress", "highEgress"],
    [["billing", "user"], "free_tier_high_egress", "highEgress"],
    [["user"], "free_tier_high_egress", "manual"],
    [["billing"], null, "byPlatform"],
    [["billing"], "something_new", "byPlatform"],
    [["billing", "user"], "free_tier_usage_exceeded", "freeUsage"],
    [["billing", "stuck_crashlooping"], "monthly_quota_exceeded", "bandwidth"],
    [["stuck_crashlooping", "user"], null, "crashLoop"],
    // w5/m776: the whole set, in Render's enum order, as bex-api lists it.
    [["user", "stuck_crashlooping"], null, "crashLoop"],
    [
      ["billing", "user", "stuck_crashlooping"],
      "free_tier_usage_exceeded",
      "freeUsage",
    ],
    // An allowance names a billing suspension only.
    [["user"], "free_tier_usage_exceeded", "manual"],
    [["stuck_crashlooping"], "monthly_quota_exceeded", "crashLoop"],
    [["admin"], null, "unknown"],
    [[], null, "unknown"],
    [null, null, "unknown"],
    [undefined, undefined, "unknown"],
  ] as const)(
    "picks suspenders %j for %s as %s on Pro",
    (suspenders, billingSuspension, kind) => {
      expect(suspendedNoticeKindFor(suspenders, billingSuspension, "pro")).toBe(
        kind,
      );
    },
  );

  // w3/m643: Render's owner suspension reads "Suspended by you" in a Hobby
  // (TIER1) workspace and "Manually suspended" on every other plan; the
  // platform's banners do not depend on the plan.
  it.each([
    ["hobby", "byYou"],
    ["pro", "manual"],
    ["scale", "manual"],
    ["enterprise", "manual"],
    [null, "manual"],
    [undefined, "manual"],
  ] as const)("picks an owner's suspension on %s as %s", (plan, kind) => {
    expect(suspendedNoticeKindFor(["user"], null, plan)).toBe(kind);
  });

  it.each([
    [["billing", "user"], "free_tier_usage_exceeded", "freeUsage"],
    [["billing"], "monthly_quota_exceeded", "bandwidth"],
    [["stuck_crashlooping", "user"], null, "crashLoop"],
    [["admin"], null, "unknown"],
  ] as const)(
    "picks suspenders %j for %s as %s on Hobby",
    (suspenders, billingSuspension, kind) => {
      expect(
        suspendedNoticeKindFor(suspenders, billingSuspension, "hobby"),
      ).toBe(kind);
    },
  );

  it("picks a service view's the same way", () => {
    expect(suspendedNoticeKind({ manuallySuspended: true }, "pro")).toBe(
      "manual",
    );
    expect(suspendedNoticeKind({ manuallySuspended: true }, "hobby")).toBe(
      "byYou",
    );
    expect(
      suspendedNoticeKind(
        {
          manuallySuspended: true,
          billingSuspended: true,
          billingSuspension: "free_tier_usage_exceeded",
        },
        "hobby",
      ),
    ).toBe("freeUsage");
    expect(suspendedNoticeKind({ billingSuspended: true }, "hobby")).toBe(
      "byPlatform",
    );
    expect(suspendedNoticeKind({}, "hobby")).toBe("unknown");
  });

  it("reads the allowance off the wire service", () => {
    const view = toServiceView(
      node({
        suspended: "suspended",
        suspenders: ["billing"],
        billingSuspension: "monthly_quota_exceeded",
      }),
    );
    expect(view.billingSuspension).toBe("monthly_quota_exceeded");
    expect(suspendedNoticeKind(view, "hobby")).toBe("bandwidth");
  });
});

describe("isSuspended", () => {
  it("reads Render's string enum, not a boolean", () => {
    expect(isSuspended("suspended")).toBe(true);
    expect(isSuspended("not_suspended")).toBe(false);
    expect(isSuspended(null)).toBe(false);
    // guards against a boolean-shaped value sneaking in
    expect(isSuspended("true")).toBe(false);
  });
});

describe("toServiceView", () => {
  it("normalizes the wire Service, decoding the suspended enum to a bool", () => {
    expect(
      toServiceView(
        node({
          suspended: "suspended",
          phase: "Hibernated",
          projectId: "prj-shop",
        }),
      ),
    ).toEqual({
      id: "app",
      name: "app",
      slug: null,
      immutableName: null,
      displayName: null,
      type: "web_service",
      suspended: true,
      crashLoopSuspended: false,
      manuallySuspended: false,
      billingSuspended: false,
      billingSuspension: null,
      phase: "Hibernated",
      url: "https://app.onbex.co",
      internalAddress: null,
      createdAt: "2026-01-01T00:00:00Z",
      updatedAt: null,
      lastDeployedAt: null,
      region: null,
      dataCenter: { id: "fsn1", name: "Falkenstein, Germany" },
      sshAddress: null,
      undeployedChangesReason: undefined,
      servingImage: null,
      replicas: 1,
      runningInstances: null,
      revision: "abc123",
      plan: "starter",
      runningPlan: null,
      undeployedChangesApplying: false,
      schedule: null,
      command: null,
      lastSuccessfulRunAt: null,
      nextRunAt: null,
      runs: [],
      repo: null,
      branch: null,
      imagePath: null,
      buildSourceId: null,
      rootDir: null,
      runtime: null,
      builder: null,
      buildCommand: null,
      startCommand: null,
      dockerfilePath: null,
      dockerContext: null,
      registryCredentialId: null,
      blueprintId: null,
      projectId: "prj-shop",
      buildFilter: null,
      autoDeploy: null,
      autoDeployTrigger: null,
      autoDeployDisabledReason: null,
      isGithubRepoEmpty: false,
      linkedEnvGroupIds: null,
      // The list node doesn't select push deliverability, so the mapper reports
      // null rather than guessing a delivery mechanism (w6/m99).
      pushDeliveryMethod: null,
      repoAccessLost: null,
      notifyOnFail: null,
      renderSubdomainPolicy: null,
      notificationsToSend: null,
      healthCheckPath: null,
      // The list node does not select the port, so the mapper reports null
      // rather than inventing the platform default (w4/m121/t003).
      port: null,
      // Nor the open ports: null (unknown), never [] (discovery pending).
      openPorts: null,
      preDeployCommand: null,
      publishPath: null,
      routes: [],
      headers: [],
      ipAllowList: null,
      ipAllowListEntries: null,
      // Not selected by the list node (only server(id) computes it, w1/m171).
      ipAllowListProxiedDomains: null,
      outboundIps: null,
      maintenanceMode: null,
      cacheProfile: null,
      savedCacheProfile: null,
    });
  });

  it("carries the plan through when the wire Service has one", () => {
    expect(toServiceView(node({ plan: "pro_plus" })).plan).toBe("pro_plus");
  });

  it("carries runningInstances through from server(id), including 0 (w10/m802)", () => {
    expect(
      toServiceView(server({ replicas: 1, runningInstances: 4 }))
        .runningInstances,
    ).toBe(4);
    expect(
      toServiceView(server({ replicas: 2, runningInstances: 0 }))
        .runningInstances,
    ).toBe(0);
    expect(
      toServiceView(server({ replicas: 1, runningInstances: null }))
        .runningInstances,
    ).toBeNull();
  });

  it("keeps server runtime/region/data center/update facts and normalizes an omitted region", () => {
    const populated = toServiceView(
      server({
        runtime: "node",
        region: "oregon",
        dataCenter: {
          __typename: "DataCenter",
          id: "xyz9",
          name: "Elsewhere, Mars",
        },
      }),
    );
    expect(populated.runtime).toBe("node");
    // The Render region stays compatibility metadata; the data center, as the
    // API names it, is where it runs (w10/m1021).
    expect(populated.region).toBe("oregon");
    expect(populated.dataCenter).toStrictEqual({
      id: "xyz9",
      name: "Elsewhere, Mars",
    });
    expect(
      toServiceView(node({ updatedAt: "2026-07-02T00:00:00Z" })).updatedAt,
    ).toBe("2026-07-02T00:00:00Z");
    expect(toServiceView(server({ region: "" })).region).toBeNull();
  });

  // w2/m253, w3/m555, w3/107: each of the suspenders bex reports sets its
  // own flag, from the detail read and from a list row alike.
  it.each([
    [["stuck_crashlooping"], "crashLoopSuspended"],
    [["user"], "manuallySuspended"],
    [["billing"], "billingSuspended"],
  ] as const)("reads suspenders %j as %s", (suspenders, flag) => {
    const flags = (view: ServiceView) => ({
      crashLoopSuspended: view.crashLoopSuspended,
      manuallySuspended: view.manuallySuspended,
      billingSuspended: view.billingSuspended,
    });
    const expected = {
      crashLoopSuspended: false,
      manuallySuspended: false,
      billingSuspended: false,
      [flag]: true,
    };
    expect(
      flags(
        toServiceView(
          server({ suspended: "suspended", suspenders: [...suspenders] }),
        ),
      ),
    ).toEqual(expected);
    expect(
      flags(
        toServiceView(
          node({ suspended: "suspended", suspenders: [...suspenders] }),
        ),
      ),
    ).toEqual(expected);
  });

  it("reads no suspender from a missing or empty list", () => {
    for (const suspenders of [null, []]) {
      const view = toServiceView(node({ suspended: "suspended", suspenders }));
      expect([
        view.crashLoopSuspended,
        view.manuallySuspended,
        view.billingSuspended,
      ]).toEqual([false, false, false]);
    }
  });

  it("carries a copy-ready SSH address only when the detail query selected it", () => {
    expect(
      toServiceView(server({ sshAddress: "srv-example@ssh.bex.co" }))
        .sshAddress,
    ).toBe("srv-example@ssh.bex.co");
  });

  // w6/m99: only the detail query computes push deliverability. A list row must
  // report null — "not computed on this projection" — rather than let the
  // Auto-Deploy hint read an absent field as a mechanism it can name.
  // w4/220: three readings that must never collapse — not selected (list
  // node) stays undefined/unresolved, explicit null is known Workspace, and a
  // string is that Environment.
  it("keeps the service's environment unresolved, Workspace, or known", () => {
    const listView = toServiceView(node());
    expect("environmentId" in listView).toBe(true);
    expect(listView.environmentId).toBeUndefined();
    expect(toServiceView(server({ environmentId: null })).environmentId).toBe(
      null,
    );
    expect(
      toServiceView(server({ environmentId: "evm-staging" })).environmentId,
    ).toBe("evm-staging");
  });

  it("carries the edge cache profile, reading a non-web type's empty one as null", () => {
    expect(
      toServiceView(server({ cacheProfile: "origin-controlled" })).cacheProfile,
    ).toBe("origin-controlled");
    expect(toServiceView(server({ cacheProfile: "" })).cacheProfile).toBeNull();
    expect(toServiceView(node()).cacheProfile).toBeNull();
    expect(
      toServiceView(
        server({
          plan: "standard",
          runningPlan: "free",
          cacheProfile: "no-cache",
          savedCacheProfile: "origin-controlled-all",
        }),
      ),
    ).toMatchObject({
      plan: "standard",
      runningPlan: "free",
      cacheProfile: "no-cache",
      savedCacheProfile: "origin-controlled-all",
    });
    expect(
      toServiceView(server({ runningPlan: "", savedCacheProfile: "" })),
    ).toMatchObject({
      runningPlan: null,
      savedCacheProfile: null,
    });
    expect(toServiceView(node()).runningPlan).toBeNull();
    expect(toServiceView(node()).savedCacheProfile).toBeNull();
  });

  it("carries push deliverability only from the detail query", () => {
    expect(
      toServiceView(server({ pushDeliveryMethod: "manual_webhook" }))
        .pushDeliveryMethod,
    ).toBe("manual_webhook");
    expect(toServiceView(node()).pushDeliveryMethod).toBeNull();
  });

  it("carries lost repository access only from the detail query (w10/m490)", () => {
    expect(toServiceView(server({ repoAccessLost: true })).repoAccessLost).toBe(
      true,
    );
    expect(toServiceView(node()).repoAccessLost).toBeNull();
  });

  it("falls back to id for a missing name and null for a missing url", () => {
    const v = toServiceView(node({ name: null, url: null, id: "svc-1" }));
    expect(v.name).toBe("svc-1");
    expect(v.url).toBeNull();
  });

  it("uses displayName for humans while preserving the immutable id", () => {
    const v = toServiceView(
      node({ id: "stable-id", name: "stable-id", displayName: "Customer API" }),
    );
    expect(v.id).toBe("stable-id");
    expect(v.name).toBe("Customer API");
    expect(v.displayName).toBe("Customer API");
  });

  it("leaves schedule/command null / runs empty for a list node (no cron fields selected)", () => {
    const v = toServiceView(node({ type: "web_service" }));
    expect(v.type).toBe("web_service");
    expect(v.schedule).toBeNull();
    expect(v.command).toBeNull();
    expect(v.runs).toEqual([]);
  });

  // w6/m548: a service with a disk keeps the default shutdown delay, so
  // Settings reads whether it has one, and its Metrics page its size
  // (w6/m870); a list node does not select it.
  it("reads whether a server node has a disk, and its size", () => {
    expect(toServiceView(server())).toMatchObject({
      hasDisk: false,
      diskSizeGB: null,
    });
    expect(
      toServiceView(
        server({
          disk: {
            __typename: "ServiceDisk",
            mountPath: "/var/data",
            sizeGB: 10,
          },
        }),
      ),
    ).toMatchObject({ hasDisk: true, diskSizeGB: 10 });
    expect(toServiceView(node()).hasDisk).toBeUndefined();
    expect(toServiceView(node()).diskSizeGB).toBeUndefined();
  });

  it("maps a build-from-git server node's source and build settings", () => {
    const serverNode: ServerNode = server({
      id: "mono",
      name: "mono",
      repo: "https://github.com/x/mono",
      branch: "main",
      rootDir: "backend",
      runtime: "docker",
      builder: "dockerfile",
      startCommand: "bin/server",
      dockerfilePath: "docker/Dockerfile.prod",
      dockerContext: ".",
      registryCredentialId: "rgc-private",
    });
    const v = toServiceView(serverNode);
    expect(v.repo).toBe("https://github.com/x/mono");
    expect(v.branch).toBe("main");
    expect(v.rootDir).toBe("backend");
    expect(v.runtime).toBe("docker");
    expect(v.builder).toBe("dockerfile");
    expect(v.startCommand).toBe("bin/server");
    expect(v.dockerfilePath).toBe("docker/Dockerfile.prod");
    expect(v.dockerContext).toBe(".");
    expect(v.registryCredentialId).toBe("rgc-private");
  });

  it("leaves build settings null for a list node (not selected)", () => {
    const v = toServiceView(node());
    expect(v.repo).toBeNull();
    expect(v.branch).toBeNull();
    expect(v.rootDir).toBeNull();
    expect(v.runtime).toBeNull();
    expect(v.builder).toBeNull();
    expect(v.startCommand).toBeNull();
    expect(v.dockerfilePath).toBeNull();
    expect(v.registryCredentialId).toBeNull();
  });

  it("reads the immutable Blueprint name without inferring it from the public slug", () => {
    const view = toServiceView(
      server({
        name: "Friendly label",
        displayName: "Friendly label",
        immutableName: "original-api",
        slug: "original-api-x123",
      }),
    );
    expect(view.name).toBe("Friendly label");
    expect(view.immutableName).toBe("original-api");
    expect(view.slug).toBe("original-api-x123");
    expect(toServiceView(node()).immutableName).toBeNull();
  });

  it("reads slug from a detail server node, incl. the random-suffix case", () => {
    const serverNode: ServerNode = server({
      id: "web",
      name: "web",
      slug: "web-a1b2",
    });
    expect(toServiceView(serverNode).slug).toBe("web-a1b2");
  });

  // w6/m148: null (no network address) and [] (image-port discovery pending)
  // are different answers, so the projection must not collapse them.
  it("keeps a server node's open ports, null and pending apart", () => {
    const ports = (port: number | null) => ({
      __typename: "ServerPort" as const,
      port,
      protocol: "TCP",
    });
    expect(
      toServiceView(
        server({
          type: "private_service",
          port: 8123,
          openPorts: [ports(8123), ports(9000), ports(9009)],
        }),
      ).openPorts,
    ).toEqual([
      { port: 8123, protocol: "TCP" },
      { port: 9000, protocol: "TCP" },
      { port: 9009, protocol: "TCP" },
    ]);
    expect(
      toServiceView(server({ type: "private_service", openPorts: [] }))
        .openPorts,
    ).toEqual([]);
    expect(
      toServiceView(server({ type: "background_worker", openPorts: null }))
        .openPorts,
    ).toBeNull();
    // A hole is never shown as a port nothing listens on.
    expect(
      toServiceView(
        server({
          type: "private_service",
          openPorts: [ports(null), ports(9000), ports(0)],
        }),
      ).openPorts,
    ).toEqual([{ port: 9000, protocol: "TCP" }]);
  });

  it("leaves slug null for a list node (not selected by the services query)", () => {
    expect(toServiceView(node()).slug).toBeNull();
  });

  it("maps a cron server node's schedule and run history", () => {
    const serverNode: ServerNode = server({
      id: "nightly",
      name: "nightly",
      type: "cron_job",
      replicas: null,
      schedule: "*/5 * * * *",
      command: "npm run report",
      runs: [
        {
          __typename: "CronRun",
          id: "crr-d2g9h41kc86ots6qg9s0",
          name: "nightly-run-1",
          startedAt: "2026-07-09T10:00:00Z",
          finishedAt: "2026-07-09T10:00:05Z",
          status: "Succeeded",
        },
      ],
    });
    const v = toServiceView(serverNode);
    expect(v.type).toBe("cron_job");
    expect(v.schedule).toBe("*/5 * * * *");
    expect(v.command).toBe("npm run report");
    expect(v.runs).toHaveLength(1);
    expect(v.runs[0]).toEqual({
      id: "crr-d2g9h41kc86ots6qg9s0",
      startedAt: "2026-07-09T10:00:00Z",
      finishedAt: "2026-07-09T10:00:05Z",
      status: "Succeeded",
    });
  });
});

describe("deriveStatus", () => {
  it("maps each operator phase (capitalized) to a status + variant", () => {
    expect(deriveStatus(svc({ phase: "Running" }))).toEqual({
      key: "running",
      variant: "default",
    });
    expect(deriveStatus(svc({ phase: "Failed" })).key).toBe("failed");
    expect(deriveStatus(svc({ phase: "Deploying" })).key).toBe("deploying");
    expect(deriveStatus(svc({ phase: "Pending" })).key).toBe("pending");
  });

  // w6/m52: canceling a service's very first deploy used to report phase Failed
  // — a red error badge for something the user did on purpose, contradicting the
  // deploy's own "canceled" status. It is its own non-destructive state now.
  it("shows a canceled first-ever deploy as Canceled, not the red Failed badge", () => {
    expect(deriveStatus(svc({ phase: "Canceled" }))).toEqual({
      key: "canceled",
      variant: "secondary",
    });
  });

  it("keeps a genuine failure on the destructive Failed badge", () => {
    expect(deriveStatus(svc({ phase: "Failed" }))).toEqual({
      key: "failed",
      variant: "destructive",
    });
  });

  it("is case-insensitive so an operator casing change won't fall through", () => {
    expect(deriveStatus(svc({ phase: "running" })).key).toBe("running");
  });

  it("lets suspension win over phase (manually suspended App => Suspended, not Sleeping)", () => {
    const s = svc({ suspended: true, phase: "Hibernated" });
    expect(deriveStatus(s)).toEqual({ key: "suspended", variant: "secondary" });
  });

  it("shows a Hibernated-but-not-suspended App as Sleeping (auto-slept free tier)", () => {
    const s = svc({ suspended: false, phase: "Hibernated" });
    expect(deriveStatus(s)).toEqual({ key: "sleeping", variant: "secondary" });
    expect(isSleeping(s)).toBe(true);
  });

  // w5/m928: only instances that run Free sleep, whatever plan waits for the
  // next deploy.
  it("reads a Hibernated App as Sleeping on the plan its instances run", () => {
    expect(
      deriveStatus(
        svc({ phase: "Hibernated", plan: "starter", runningPlan: "free" }),
      ).key,
    ).toBe("sleeping");
    expect(
      deriveStatus(
        svc({ phase: "Hibernated", plan: "free", runningPlan: "starter" }),
      ).key,
    ).not.toBe("sleeping");
  });

  // w3-routine/283: the phase still reads Hibernated for a moment after a save
  // whose deploy starts the instances, so no request has to wake them.
  it("reads a Hibernated App whose saved changes a deploy carries as pending", () => {
    const saved = svc({
      phase: "Hibernated",
      plan: "starter",
      runningPlan: "free",
      undeployedChanges: true,
    });
    expect(deriveStatus({ ...saved, undeployedChangesApplying: true })).toEqual(
      { key: "pending", variant: "outline" },
    );
    expect(isSleeping({ ...saved, undeployedChangesApplying: false })).toBe(
      true,
    );
  });

  it("does not treat a suspended or running App as sleeping", () => {
    expect(isSleeping(svc({ suspended: true, phase: "Hibernated" }))).toBe(
      false,
    );
    expect(isSleeping(svc({ phase: "Running" }))).toBe(false);
  });

  // w5/m125: a parked App has no pod, so a read of its current pods is empty.
  it("runs instances unless suspended or Hibernated, whatever the type", () => {
    expect(runsInstances(svc({ phase: "Running" }))).toBe(true);
    expect(runsInstances(svc({ phase: "Failed" }))).toBe(true);
    expect(runsInstances(svc({ suspended: true, phase: "Running" }))).toBe(
      false,
    );
    expect(runsInstances(svc({ phase: "hibernated" }))).toBe(false);
    // Not Sleeping (no wake promise for a worker), yet still parked.
    expect(
      runsInstances(svc({ type: "background_worker", phase: "Hibernated" })),
    ).toBe(false);
  });

  // w4/530: a just-created service read "Unknown" (and its project "needs
  // attention") until the first reconcile wrote a phase.
  it("reads a service with no phase yet as pending", () => {
    expect(deriveStatus(svc({ phase: "" }))).toEqual({
      key: "pending",
      variant: "outline",
    });
  });

  it("falls back to unknown for an unrecognized phase", () => {
    expect(deriveStatus(svc({ phase: "WeirdNewPhase" })).key).toBe("unknown");
  });

  // w3/m81: a service observed mid-teardown must read as a muted "Deleting", not
  // fall through to the generic "Unknown" the m81 fixture showed for 2+ hours.
  it("shows a deleting service as Deleting, never Unknown", () => {
    expect(deriveStatus(svc({ phase: "Deleting" }))).toEqual({
      key: "deleting",
      variant: "secondary",
    });
    expect(deriveStatus(svc({ phase: "deleting" })).key).toBe("deleting");
  });

  // Only a free web service has the public activator route that makes Sleeping
  // and its wake-on-request promise true. Other Hibernated services are either
  // resuming from manual suspension or stale data from before that eligibility
  // rule was enforced.
  describe("Hibernated resolves by service type, not by phase alone", () => {
    it("keeps Sleeping for a free web service", () => {
      const s = svc({
        type: "web_service",
        plan: "free",
        suspended: false,
        phase: "Hibernated",
      });
      expect(deriveStatus(s)).toEqual({
        key: "sleeping",
        variant: "secondary",
      });
      expect(isSleeping(s)).toBe(true);
    });

    it("reports every non-web type as pending, never Sleeping", () => {
      for (const type of [
        "private_service",
        "background_worker",
        "cron_job",
        "static_site",
      ]) {
        const s = svc({ type, suspended: false, phase: "Hibernated" });
        expect(deriveStatus(s)).toEqual({ key: "pending", variant: "outline" });
        expect(isSleeping(s)).toBe(false);
      }
    });

    it("does not call a paid web service an auto-sleeper", () => {
      const s = svc({
        type: "web_service",
        plan: "starter",
        suspended: false,
        phase: "Hibernated",
      });
      expect(deriveStatus(s)).toEqual({ key: "pending", variant: "outline" });
      expect(isSleeping(s)).toBe(false);
    });

    it("still lets manual suspension win for a worker", () => {
      const s = svc({
        type: "background_worker",
        suspended: true,
        phase: "Hibernated",
      });
      expect(deriveStatus(s).key).toBe("suspended");
      expect(isSleeping(s)).toBe(false);
    });

    it("leaves every other phase type-independent", () => {
      for (const type of ["web_service", "background_worker", "cron_job"]) {
        expect(deriveStatus(svc({ type, phase: "Running" })).key).toBe(
          "running",
        );
        expect(deriveStatus(svc({ type, phase: "Failed" })).key).toBe("failed");
        expect(deriveStatus(svc({ type, phase: "Building" })).key).toBe(
          "building",
        );
      }
    });
  });
});

describe("isConvergingPhase", () => {
  it("keeps polling through the moving phases, including deleting", () => {
    for (const phase of ["", "pending", "building", "deploying", "deleting"]) {
      expect(isConvergingPhase({ phase })).toBe(true);
    }
  });

  // w3/m81: "deleting" is converging so a service seen mid-teardown keeps
  // polling until the by-id read resolves to not-found (which redirects), rather
  // than freezing on the stale cached row the fixture did for 2+ hours.
  it("treats a settled phase as done so the poll can stop", () => {
    for (const phase of ["running", "failed", "canceled", "hibernated"]) {
      expect(isConvergingPhase({ phase })).toBe(false);
    }
  });
});

describe("computeStats", () => {
  it("counts total / running / suspended from the live list", () => {
    const list = [
      svc({ id: "a", phase: "Running" }),
      svc({ id: "b", phase: "Running" }),
      svc({ id: "c", phase: "Failed" }),
      svc({ id: "d", suspended: true, phase: "Hibernated" }),
    ];
    expect(computeStats(list)).toEqual({ total: 4, running: 2, suspended: 1 });
  });

  it("counts a suspended-but-Running-phase App as suspended, not running", () => {
    const list = [svc({ suspended: true, phase: "Running" })];
    expect(computeStats(list)).toEqual({ total: 1, running: 0, suspended: 1 });
  });
});

// w1/m152 t003: the operator's undeployedChanges passes through the detail read,
// and a list row — which never selects it — reads undefined rather than a
// confident false.
describe("toServiceView undeployedChanges", () => {
  it("carries true from the detail read", () => {
    expect(
      toServiceView(server({ undeployedChanges: true })).undeployedChanges,
    ).toBe(true);
  });
  it("reads a null wire value as false", () => {
    expect(
      toServiceView(server({ undeployedChanges: null })).undeployedChanges,
    ).toBe(false);
  });
});
