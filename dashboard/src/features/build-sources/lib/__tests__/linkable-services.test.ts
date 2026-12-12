import { describe, expect, it } from "vitest";
import {
  MAX_BUILD_SOURCE_LINKED_SERVICES,
  classifyLinkableServices,
  protectedEnvironmentNamesFor,
  summarizeLinkServices,
  visibleLinkableRows,
  type ClassifiedService,
  type LinkableEnvironmentInfo,
  type LinkableProjectInfo,
  type LinkableServiceInput,
} from "@/features/build-sources/lib/linkable-services";
import type { BuildSourceView } from "@/features/build-sources/types";

const FSN1 = { id: "fsn1", name: "Falkenstein, Germany" };

const GIT_NODE_SOURCE: BuildSourceView = {
  id: "bds-git-node",
  name: "node-mono",
  ownerId: "tea-1",
  projectId: "prj-1",
  kind: "git",
  dataCenter: FSN1,
  git: {
    repoUrl: "https://github.com/acme/mono",
    branch: "main",
    runtime: "node",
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
  dataCenter: null,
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
        dataCenter: FSN1,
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
        dataCenter: FSN1,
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
        dataCenter: FSN1,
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
        dataCenter: FSN1,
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
        dataCenter: FSN1,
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
        dataCenter: FSN1,
        projectId: "prj-1",
        environmentId: "env-dev",
      },
      {
        id: "srv-no-project",
        name: "ungrouped-svc",
        type: "background_worker",
        dataCenter: FSN1,
        runtime: "node",
        startCommand: "node w.js",
      },
      {
        id: "srv-diff-project",
        name: "other-project-svc",
        type: "web_service",
        dataCenter: FSN1,
        runtime: "node",
        startCommand: "node o.js",
        projectId: "prj-2",
        environmentId: "env-other",
      },
      // Created in Render's oregon: a region partitions nothing, so it links a
      // Build Source whatever region each names (ADR128 D5, w10/m1021).
      {
        id: "srv-diff-region",
        name: "oregon-web",
        type: "web_service",
        dataCenter: FSN1,
        runtime: "node",
        startCommand: "node or.js",
        projectId: "prj-1",
        environmentId: "env-dev",
      },
      {
        id: "srv-diff-runtime",
        name: "python-worker",
        type: "background_worker",
        dataCenter: FSN1,
        runtime: "python",
        startCommand: "python worker.py",
        projectId: "prj-1",
        environmentId: "env-dev",
      },
      {
        id: "srv-no-start",
        name: "missing-start",
        type: "web_service",
        dataCenter: FSN1,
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
      "srv-diff-region",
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
    expect(reasonById.has("srv-diff-region")).toBe(false);
    expect(reasonById.get("srv-diff-runtime")).toBe("differentRuntime");
    expect(reasonById.get("srv-no-start")).toBe("noStartCommand");
    expect(reasonById.get("srv-protected")).toBe("noPermission");

    expect(asMember.ineligibleCounts).toEqual([
      { reason: "alreadyLinkedThis", count: 1 },
      { reason: "alreadyLinkedOther", count: 1 },
      { reason: "differentProject", count: 1 },
      { reason: "notInProject", count: 1 },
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
      "srv-diff-region",
      "srv-protected",
    ]);
    // Each row carries the service's data center, which the modal lists.
    expect(
      asAdmin.eligible.find((s) => s.id === "srv-diff-region")?.dataCenter,
    ).toEqual(FSN1);
    const prod = asAdmin.eligible.find((s) => s.id === "srv-protected");
    expect(prod?.isProtectedEnvironment).toBe(true);
    expect(protectedEnvironmentNamesFor(asAdmin.eligible)).toEqual([
      "Core / production",
    ]);
  });

  it("allows docker/image runtimes without startCommand on an Image Build Source", () => {
    const services: LinkableServiceInput[] = [
      {
        id: "srv-img",
        name: "prebuilt",
        type: "web_service",
        dataCenter: FSN1,
        runtime: "image",
        startCommand: "",
        autoDeploy: false,
      },
      {
        id: "srv-docker",
        name: "dockerfile-svc",
        type: "background_worker",
        dataCenter: FSN1,
        runtime: "docker",
        startCommand: "",
        autoDeploy: true,
      },
      {
        id: "srv-node",
        name: "node-svc",
        type: "web_service",
        dataCenter: FSN1,
        runtime: "node",
        startCommand: "node index.js",
      },
    ];

    const res = classifyLinkableServices(IMAGE_SOURCE, services, new Map(), {
      canCreate: true,
      canManage: true,
    });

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
          dataCenter: FSN1,
          runtime: "node",
          startCommand: "node a.js",
          projectId: "prj-1",
          environmentId: "env-dev",
        },
        {
          id: "srv-bad",
          name: "alpha-python",
          type: "web_service",
          dataCenter: FSN1,
          runtime: "python",
          startCommand: "python o.py",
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

describe("summarizeLinkServices (w2/m914)", () => {
  function makeClassified(
    overrides: Partial<ClassifiedService> & { id: string; name: string },
  ): ClassifiedService {
    return {
      type: "web_service",
      dataCenter: FSN1,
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

  const services = [
    makeClassified({ id: "srv-auto", name: "auto" }),
    makeClassified({ id: "srv-queued", name: "queued" }),
    makeClassified({ id: "srv-off", name: "off", autoDeploy: false }),
    makeClassified({ id: "srv-susp", name: "susp", suspended: true }),
    makeClassified({ id: "srv-fail", name: "fail" }),
    makeClassified({ id: "srv-not-started", name: "not-started" }),
  ];

  it("reads each service's status from Render's one answer", () => {
    const summary = summarizeLinkServices(services, [
      { serviceId: "srv-auto", status: "linked", deployId: "dep-1" },
      { serviceId: "srv-queued", status: "linked_deploy_queued" },
      { serviceId: "srv-off", status: "linked" },
      {
        serviceId: "srv-susp",
        status: "linked_deploy_not_started",
        deploySkippedReason: "suspended",
        error: "service srv-susp is suspended",
      },
      {
        serviceId: "srv-fail",
        status: "not_linked",
        error: "bad request: a static_site cannot build from a build source",
      },
      {
        serviceId: "srv-not-started",
        status: "linked_deploy_not_started",
        error: "forbidden",
      },
    ]);

    expect(summary.results.map((r) => r.serviceId)).toEqual(
      services.map((svc) => svc.id),
    );
    expect(summary.linkedCount).toBe(5);
    expect(summary.deployingCount).toBe(2);
    expect(summary.autoDeployOffCount).toBe(1);
    expect(summary.suspendedCount).toBe(1);
    expect(summary.results[0]).toMatchObject({
      ok: true,
      deployRequested: true,
      deployId: "dep-1",
    });
    expect(summary.results[5]).toMatchObject({
      ok: true,
      deployRequested: false,
      error: null,
    });
    expect(summary.failed).toEqual([
      {
        serviceId: "srv-fail",
        serviceName: "fail",
        ok: false,
        deployRequested: false,
        deployId: null,
        autoDeploy: true,
        suspended: false,
        error: "A static_site cannot build from a build source",
      },
    ]);
  });

  it("fails every service with the call's own refusal when nothing linked", () => {
    const summary = summarizeLinkServices(
      services.slice(0, 2),
      [],
      "A Build Source can have at most 150 linked services.",
    );
    expect(summary.linkedCount).toBe(0);
    expect(summary.failed.map((r) => [r.serviceId, r.error])).toEqual([
      ["srv-auto", "A Build Source can have at most 150 linked services."],
      ["srv-queued", "A Build Source can have at most 150 linked services."],
    ]);
  });
});
