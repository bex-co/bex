import { describe, expect, it } from "vitest";
import {
  LINK_BATCH_CONCURRENCY,
  MAX_BUILD_SOURCE_LINKED_SERVICES,
  classifyLinkableServices,
  protectedEnvironmentNamesFor,
  runBatchLinkServices,
  visibleLinkableRows,
  type ClassifiedService,
  type LinkableEnvironmentInfo,
  type LinkableProjectInfo,
  type LinkableServiceInput,
} from "@/features/build-sources/lib/linkable-services";
import type { BuildSourceView } from "@/features/build-sources/types";

const GIT_NODE_SOURCE: BuildSourceView = {
  id: "bds-git-node",
  name: "node-mono",
  ownerId: "tea-1",
  projectId: "prj-1",
  kind: "git",
  git: {
    repoUrl: "https://github.com/acme/mono",
    branch: "main",
    runtime: "node",
    region: "frankfurt",
    buildCommand: "npm ci && npm run build",
    rootDir: null,
    dockerfilePath: null,
    dockerContext: null,
    registryCredentialId: null,
    buildFilter: null,
  },
  image: null,
  serviceLinks: [{ id: "srv-linked-this", name: "already-here" }],
  latestBuild: null,
  createdAt: "2026-12-01T00:00:00Z",
  updatedAt: "2026-12-01T00:00:00Z",
  cursor: "bds-git-node",
};

const IMAGE_SOURCE: BuildSourceView = {
  ...GIT_NODE_SOURCE,
  id: "bds-img",
  name: "img-src",
  projectId: null,
  kind: "image",
  git: null,
  image: {
    ownerId: "tea-1",
    imageUrl: "ghcr.io/acme/app:latest",
    registryCredentialId: null,
  },
  serviceLinks: [],
};

const PROJECTS = new Map<string, LinkableProjectInfo>([
  ["prj-1", { id: "prj-1", name: "Core" }],
  ["prj-2", { id: "prj-2", name: "Other" }],
]);

const ENVS = new Map<string, LinkableEnvironmentInfo>([
  [
    "env-prod",
    {
      id: "env-prod",
      projectId: "prj-1",
      name: "production",
      protectedStatus: "protected",
      serviceIds: ["srv-protected"],
    },
  ],
  [
    "env-dev",
    {
      id: "env-dev",
      projectId: "prj-1",
      name: "staging",
      protectedStatus: "unprotected",
      serviceIds: ["srv-ok-web", "srv-ok-cron"],
    },
  ],
  [
    "env-other",
    {
      id: "env-other",
      projectId: "prj-2",
      name: "staging",
      protectedStatus: "unprotected",
      serviceIds: ["srv-diff-project"],
    },
  ],
]);

describe("classifyLinkableServices (w36/m838)", () => {
  it("classifies every Render eligibility reason accurately for a project-scoped native Git Build Source", () => {
    const services: LinkableServiceInput[] = [
      {
        id: "srv-ok-web",
        name: "api-web",
        type: "web_service",
        region: "frankfurt",
        runtime: "node",
        startCommand: "node server.js",
        autoDeploy: true,
        suspended: "not_suspended",
        projectId: "prj-1",
        environmentId: "env-dev",
      },
      {
        id: "srv-ok-cron",
        name: "nightly-cron",
        type: "cron_job",
        region: "frankfurt",
        runtime: "node",
        command: "node cron.js",
        autoDeploy: false,
        suspended: "not_suspended",
        projectId: "prj-1",
        environmentId: "env-dev",
      },
      {
        id: "srv-protected",
        name: "prod-api",
        type: "web_service",
        region: "frankfurt",
        runtime: "node",
        startCommand: "node prod.js",
        autoDeploy: true,
        suspended: "not_suspended",
        projectId: "prj-1",
        environmentId: "env-prod",
      },
      {
        id: "srv-linked-this",
        name: "already-here",
        type: "web_service",
        region: "frankfurt",
        runtime: "node",
        startCommand: "node a.js",
        buildSourceId: "bds-git-node",
        projectId: "prj-1",
        environmentId: "env-dev",
      },
      {
        id: "srv-linked-other",
        name: "elsewhere",
        type: "web_service",
        region: "frankfurt",
        runtime: "node",
        startCommand: "node b.js",
        buildSourceId: "bds-other",
        projectId: "prj-1",
        environmentId: "env-dev",
      },
      {
        id: "srv-static",
        name: "docs-site",
        type: "static_site",
        region: "frankfurt",
        projectId: "prj-1",
        environmentId: "env-dev",
      },
      {
        id: "srv-no-project",
        name: "ungrouped-svc",
        type: "background_worker",
        region: "frankfurt",
        runtime: "node",
        startCommand: "node w.js",
      },
      {
        id: "srv-diff-project",
        name: "other-project-svc",
        type: "web_service",
        region: "frankfurt",
        runtime: "node",
        startCommand: "node o.js",
        projectId: "prj-2",
        environmentId: "env-other",
      },
      {
        id: "srv-diff-region",
        name: "oregon-web",
        type: "web_service",
        region: "oregon",
        runtime: "node",
        startCommand: "node or.js",
        projectId: "prj-1",
        environmentId: "env-dev",
      },
      {
        id: "srv-diff-runtime",
        name: "python-worker",
        type: "background_worker",
        region: "frankfurt",
        runtime: "python",
        startCommand: "python worker.py",
        projectId: "prj-1",
        environmentId: "env-dev",
      },
      {
        id: "srv-no-start",
        name: "missing-start",
        type: "web_service",
        region: "frankfurt",
        runtime: "node",
        startCommand: "   ",
        projectId: "prj-1",
        environmentId: "env-dev",
      },
    ];

    // Non-admin member: cannot change Protected Environment service.
    const asMember = classifyLinkableServices(
      GIT_NODE_SOURCE,
      services,
      ENVS,
      { canCreate: true, canManage: false },
      PROJECTS,
    );

    expect(asMember.eligible.map((s) => s.id)).toEqual([
      "srv-ok-web",
      "srv-ok-cron",
    ]);
    expect(asMember.remainingCapacity).toBe(
      MAX_BUILD_SOURCE_LINKED_SERVICES - 1,
    );

    const reasonById = new Map(
      asMember.ineligible.map((s) => [s.id, s.ineligibleReason]),
    );
    expect(reasonById.get("srv-linked-this")).toBe("alreadyLinkedThis");
    expect(reasonById.get("srv-linked-other")).toBe("alreadyLinkedOther");
    expect(reasonById.get("srv-static")).toBe("staticSite");
    expect(reasonById.get("srv-no-project")).toBe("notInProject");
    expect(reasonById.get("srv-diff-project")).toBe("differentProject");
    expect(reasonById.get("srv-diff-region")).toBe("differentRegion");
    expect(reasonById.get("srv-diff-runtime")).toBe("differentRuntime");
    expect(reasonById.get("srv-no-start")).toBe("noStartCommand");
    expect(reasonById.get("srv-protected")).toBe("noPermission");

    expect(asMember.ineligibleCounts).toEqual([
      { reason: "alreadyLinkedThis", count: 1 },
      { reason: "alreadyLinkedOther", count: 1 },
      { reason: "differentProject", count: 1 },
      { reason: "notInProject", count: 1 },
      { reason: "differentRegion", count: 1 },
      { reason: "differentRuntime", count: 1 },
      { reason: "noStartCommand", count: 1 },
      { reason: "staticSite", count: 1 },
      { reason: "noPermission", count: 1 },
    ]);

    // Admin (canManage: true): Protected Environment service becomes eligible.
    const asAdmin = classifyLinkableServices(
      GIT_NODE_SOURCE,
      services,
      ENVS,
      { canCreate: true, canManage: true },
      PROJECTS,
    );
    expect(asAdmin.eligible.map((s) => s.id)).toEqual([
      "srv-ok-web",
      "srv-ok-cron",
      "srv-protected",
    ]);
    const prod = asAdmin.eligible.find((s) => s.id === "srv-protected");
    expect(prod?.isProtectedEnvironment).toBe(true);
    expect(protectedEnvironmentNamesFor(asAdmin.eligible)).toEqual([
      "Core / production",
    ]);
  });

  it("allows any region and docker/image runtimes without startCommand on an Image Build Source", () => {
    const services: LinkableServiceInput[] = [
      {
        id: "srv-img",
        name: "prebuilt",
        type: "web_service",
        region: "singapore",
        runtime: "image",
        startCommand: "",
        autoDeploy: false,
      },
      {
        id: "srv-docker",
        name: "dockerfile-svc",
        type: "background_worker",
        region: "oregon",
        runtime: "docker",
        startCommand: "",
        autoDeploy: true,
      },
      {
        id: "srv-node",
        name: "node-svc",
        type: "web_service",
        region: "frankfurt",
        runtime: "node",
        startCommand: "node index.js",
      },
    ];

    const res = classifyLinkableServices(
      IMAGE_SOURCE,
      services,
      new Map(),
      { canCreate: true, canManage: true },
    );

    expect(res.eligible.map((s) => s.id)).toEqual(["srv-docker", "srv-img"]);
    expect(res.ineligible).toHaveLength(1);
    expect(res.ineligible[0]?.id).toBe("srv-node");
    expect(res.ineligible[0]?.ineligibleReason).toBe("differentRuntime");
  });

  it("filters unsearched vs searched visible rows cleanly", () => {
    const classification = classifyLinkableServices(
      GIT_NODE_SOURCE,
      [
        {
          id: "srv-ok",
          name: "alpha-api",
          type: "web_service",
          region: "frankfurt",
          runtime: "node",
          startCommand: "node a.js",
          projectId: "prj-1",
          environmentId: "env-dev",
        },
        {
          id: "srv-bad",
          name: "alpha-oregon",
          type: "web_service",
          region: "oregon",
          runtime: "node",
          startCommand: "node o.js",
          projectId: "prj-1",
          environmentId: "env-dev",
        },
      ],
      ENVS,
      { canCreate: true, canManage: true },
      PROJECTS,
    );

    expect(visibleLinkableRows(classification, "").map((r) => r.id)).toEqual([
      "srv-ok",
    ]);
    expect(
      visibleLinkableRows(classification, "alpha").map((r) => ({
        id: r.id,
        eligible: r.eligible,
      })),
    ).toEqual([
      { id: "srv-ok", eligible: true },
      { id: "srv-bad", eligible: false },
    ]);
  });
});

describe("runBatchLinkServices (w36/m838)", () => {
  function makeClassified(
    overrides: Partial<ClassifiedService> & { id: string; name: string },
  ): ClassifiedService {
    return {
      type: "web_service",
      region: "frankfurt",
      runtime: "node",
      effectiveStartCommand: "node server.js",
      autoDeploy: true,
      suspended: false,
      projectId: "prj-1",
      projectName: "Core",
      environmentId: "env-dev",
      environmentName: "staging",
      isProtectedEnvironment: false,
      eligible: true,
      ineligibleReason: null,
      ...overrides,
    };
  }

  it("leads with one auto-deploying service on a Git Build Source before fanning out up to concurrency 6", async () => {
    const services: ClassifiedService[] = [
      makeClassified({ id: "srv-off", name: "off-svc", autoDeploy: false }),
      ...Array.from({ length: 9 }, (_, i) =>
        makeClassified({
          id: `srv-auto-${i}`,
          name: `auto-${i}`,
          type: i === 2 ? "cron_job" : "web_service",
          effectiveStartCommand: `node svc-${i}.js`,
          autoDeploy: true,
          suspended: i === 8,
        }),
      ),
    ];

    const startedOrder: string[] = [];
    let leadFinishedBeforeOthersStarted = false;
    let leadCompleted = false;
    let inFlight = 0;
    let peakInFlight = 0;
    const calls: Array<{
      id: string;
      startCommand: string | undefined;
      deploy: boolean;
    }> = [];

    const summary = await runBatchLinkServices(
      GIT_NODE_SOURCE,
      services,
      async (svc, startCommand, deploy) => {
        startedOrder.push(svc.id);
        calls.push({ id: svc.id, startCommand, deploy });
        if (svc.id !== "srv-auto-0" && leadCompleted) {
          leadFinishedBeforeOthersStarted = true;
        }
        inFlight++;
        peakInFlight = Math.max(peakInFlight, inFlight);
        await new Promise((r) => setTimeout(r, 5));
        inFlight--;
        if (svc.id === "srv-auto-0") {
          leadCompleted = true;
        }
        return { ok: true, deployId: deploy ? `dep-${svc.id}` : null };
      },
      LINK_BATCH_CONCURRENCY,
    );

    // First call must be the first auto-deploying non-suspended service ("srv-auto-0").
    expect(startedOrder[0]).toBe("srv-auto-0");
    expect(leadFinishedBeforeOthersStarted).toBe(true);
    expect(peakInFlight).toBeLessThanOrEqual(LINK_BATCH_CONCURRENCY);
    expect(peakInFlight).toBeGreaterThan(1);

    // Verify deploy flags and startCommands.
    const byId = new Map(calls.map((c) => [c.id, c]));
    expect(byId.get("srv-off")).toEqual({
      id: "srv-off",
      startCommand: "node server.js",
      deploy: false,
    });
    expect(byId.get("srv-auto-0")).toEqual({
      id: "srv-auto-0",
      startCommand: "node svc-0.js",
      deploy: true,
    });
    expect(byId.get("srv-auto-8")).toEqual({
      id: "srv-auto-8",
      startCommand: "node svc-8.js",
      deploy: false, // suspended
    });

    expect(summary.linkedCount).toBe(10);
    expect(summary.deployingCount).toBe(8);
    expect(summary.autoDeployOffCount).toBe(1);
    expect(summary.suspendedCount).toBe(1);
    expect(summary.failed).toEqual([]);
  });

  it("omits startCommand for Image Build Sources and reports partial failures cleanly", async () => {
    const services = [
      makeClassified({ id: "srv-1", name: "ok-svc", autoDeploy: true }),
      makeClassified({ id: "srv-2", name: "fail-svc", autoDeploy: true }),
    ];

    const observedCommands: Array<string | undefined> = [];
    const summary = await runBatchLinkServices(
      IMAGE_SOURCE,
      services,
      async (svc, startCommand) => {
        observedCommands.push(startCommand);
        if (svc.id === "srv-2") {
          return { ok: false, error: "Protected environment requires Admin" };
        }
        return { ok: true, deployId: "dep-1" };
      },
    );

    expect(observedCommands).toEqual([undefined, undefined]);
    expect(summary.linkedCount).toBe(1);
    expect(summary.deployingCount).toBe(1);
    expect(summary.failed).toEqual([
      {
        serviceId: "srv-2",
        serviceName: "fail-svc",
        ok: false,
        deployRequested: true,
        deployId: null,
        autoDeploy: true,
        suspended: false,
        error: "Protected environment requires Admin",
      },
    ]);
  });
});
