import { describe, expect, it } from "vitest";
import type { DeployView } from "@/features/deploys/hooks/use-deploy";
import {
  deployNotices,
  latestDeployVariables,
  noticeReads,
  rebuildLinkedSource,
  reservedPortWarning,
  type DeployNoticeFacts,
} from "../deploy-notices";

// The deploy page's Notices (w1/m659), as Render's DeployContainer lists
// them: docs/render-artifacts/deploy-detail-page.md § Notices.

function deploy(over: Partial<DeployView> = {}): DeployView {
  return {
    id: "dep-1",
    status: "live",
    trigger: "manual",
    image: "",
    imageSha: "",
    rollbackOf: "",
    buildAvailable: null,
    runtimeChanged: null,
    settingsAvailable: null,
    commitId: "",
    commitMessage: "",
    commitCreatedAt: null,
    createdAt: "2026-11-26T00:00:00Z",
    updatedAt: "2026-11-26T00:02:00Z",
    startedAt: null,
    finishedAt: "2026-11-26T00:02:00Z",
    preDeployStatus: "",
    initialDeployHookStatus: "",
    initialDeployHookFinishedAt: null,
    failureReason: "",
    cancelReason: "",
    stallReason: "",
    failureReasonTemplate: null,
    stallReasonTemplate: null,
    cancelReasonTemplate: null,
    ...over,
  };
}

const none: DeployNoticeFacts = { policy: null };
const kinds = (d: DeployView, facts: DeployNoticeFacts = none) =>
  deployNotices(d, facts).map((n) => n.kind);
const supersede = {
  code: "superseded_by",
  params: { deploy: "dep-newer" },
  parts: [],
  remainder: "",
};

describe("deployNotices", () => {
  it("says nothing about a plain live deploy", () => {
    expect(deployNotices(deploy(), none)).toEqual([]);
  });

  it("lists every fact that holds, in Render's order", () => {
    const d = deploy({
      status: "update_failed",
      trigger: "blueprint",
      failureReason: "the build failed",
      clearCache: true,
      isTransitionToFreeTier: true,
      rollbackOf: "dep-target",
      blueprintId: "exs-abc",
      stallReason: "waiting",
      timedOutSeconds: 900,
    });
    expect(
      kinds(d, { healthCheckPath: "/healthz", port: 10000, policy: null }),
    ).toEqual([
      "failure",
      "buildCacheCleared",
      "freePlan",
      "rolledBackTo",
      "syncedFrom",
      "healthCheck",
      "stall",
    ]);
  });

  // w1/m762: Render's cancel entry names the person before any other cause,
  // after "Synced from", and a cancel that names nobody and no reason has
  // none (Render's `unknown`).
  it("names who canceled a deploy, after the sync it came from", () => {
    const bob = { email: "bob@example.com", avatarURL: null };
    const canceled = (over: Partial<DeployView> = {}) =>
      deploy({ status: "canceled", ...over });
    expect(
      deployNotices(
        canceled({ canceledBy: bob, canceledWithApiKey: false }),
        none,
      ),
    ).toEqual([{ kind: "canceledBy", user: bob, viaApi: false }]);
    expect(
      deployNotices(
        canceled({ canceledBy: bob, canceledWithApiKey: true }),
        none,
      ),
    ).toEqual([{ kind: "canceledBy", user: bob, viaApi: true }]);
    expect(
      kinds(
        canceled({
          trigger: "blueprint",
          blueprintId: "exs-a",
          stallReason: "waiting",
          canceledBy: bob,
        }),
      ),
    ).toEqual(["syncedFrom", "canceledBy", "stall"]);
    // An API key's cancel names nobody: no entry, flag or not.
    expect(
      kinds(canceled({ canceledBy: null, canceledWithApiKey: true })),
    ).toEqual([]);
    expect(kinds(canceled())).toEqual([]);
    // A person is named before any reason, as Render's mapper does.
    expect(
      kinds(
        canceled({
          canceledBy: bob,
          cancelReason: "Superseded by dep-newer",
          cancelReasonTemplate: supersede,
        }),
      ),
    ).toEqual(["canceledBy"]);
    // A supersede keeps its own entry.
    expect(
      deployNotices(
        canceled({
          cancelReason: "Superseded by dep-newer",
          cancelReasonTemplate: supersede,
        }),
        none,
      ),
    ).toEqual([{ kind: "cancel", supersede: true, policyLink: false }]);
  });

  it("names a platform rebuild as maintenance", () => {
    expect(kinds(deploy({ trigger: "deployed_by_render" }))).toEqual([
      "maintenance",
    ]);
  });

  it("leaves the troubleshooting docs off the platform's own failures", () => {
    const failure = (code: string) =>
      deployNotices(
        deploy({
          status: "update_failed",
          failureReason: "x",
          failureReasonTemplate: { code, params: {}, parts: [], remainder: "" },
        }),
        none,
      )[0];
    for (const code of ["platform_error", "image_pull_internal_failed"]) {
      expect(failure(code), code).toEqual({
        kind: "failure",
        troubleshoot: false,
      });
    }
    expect(failure("image_registry_unavailable")).toEqual({
      kind: "failure",
      troubleshoot: true,
    });
    expect(failure("health_timed_out")).toEqual({
      kind: "failure",
      troubleshoot: true,
    });
  });

  it("names a gone build only on a past deploy", () => {
    expect(
      kinds(deploy({ status: "deactivated", buildAvailable: false })),
    ).toEqual(["buildGone"]);
    expect(
      kinds(deploy({ status: "deactivated", buildAvailable: true })),
    ).toEqual([]);
    expect(
      kinds(deploy({ status: "deactivated", buildAvailable: null })),
    ).toEqual([]);
    expect(kinds(deploy({ status: "live", buildAvailable: false }))).toEqual(
      [],
    );
    // A build of another runtime is still stored: Render's
    // ROLLBACK_UNSUPPORTED_RUNTIME_CHANGE has no notice (w41/m5).
    expect(
      kinds(
        deploy({
          status: "deactivated",
          buildAvailable: true,
          runtimeChanged: true,
        }),
      ),
    ).toEqual([]);
  });

  // w34-routine/653: one reason is enough, and a gone build comes first.
  it("names settings no longer stored only on a past deploy whose build is", () => {
    for (const [fields, want] of [
      [{ status: "deactivated", settingsAvailable: false }, ["settingsGone"]],
      [{ status: "deactivated", settingsAvailable: true }, []],
      [{ status: "deactivated", settingsAvailable: null }, []],
      [{ status: "live", settingsAvailable: false }, []],
      [
        {
          status: "deactivated",
          buildAvailable: false,
          settingsAvailable: false,
        },
        ["buildGone"],
      ],
    ] as const) {
      expect(kinds(deploy(fields))).toEqual(want);
    }
  });

  it("names a sync only on a sync's deploy that recorded its Blueprint", () => {
    expect(kinds(deploy({ trigger: "blueprint" }))).toEqual([]);
    expect(kinds(deploy({ trigger: "manual", blueprintId: "exs-a" }))).toEqual(
      [],
    );
    expect(
      deployNotices(
        deploy({ trigger: "blueprint", blueprintId: "exs-a" }),
        none,
      ),
    ).toEqual([{ kind: "syncedFrom", blueprintId: "exs-a" }]);
  });

  it("links the overlapping deploy policy only under the policy that caused it", () => {
    const canceled = deploy({
      status: "canceled",
      cancelReason: "Superseded by dep-newer",
      cancelReasonTemplate: supersede,
    });
    expect(deployNotices(canceled, { policy: "override" })).toEqual([
      { kind: "cancel", supersede: true, policyLink: true },
    ]);
    expect(deployNotices(canceled, { policy: "wait" })).toEqual([
      { kind: "cancel", supersede: true, policyLink: false },
    ]);
    const suspended = deploy({
      status: "canceled",
      cancelReason: "Canceled when the service was suspended",
      cancelReasonTemplate: { ...supersede, code: "canceled_suspended" },
    });
    expect(deployNotices(suspended, { policy: "override" })).toEqual([
      { kind: "cancel", supersede: false, policyLink: false },
    ]);

    const queued = deploy({ status: "queued" });
    expect(
      deployNotices(queued, {
        inProgressDeployId: "dep-ahead",
        policy: "wait",
      }),
    ).toEqual([{ kind: "queued", deployId: "dep-ahead", policyLink: true }]);
    expect(
      deployNotices(queued, {
        inProgressDeployId: "dep-ahead",
        policy: "override",
      }),
    ).toEqual([{ kind: "queued", deployId: "dep-ahead", policyLink: false }]);
    // No deploy in progress found: Render shows nothing either.
    expect(deployNotices(queued, { policy: "wait" })).toEqual([]);
    // A deploy no longer queued no longer waits.
    expect(
      kinds(deploy({ status: "build_in_progress" }), {
        inProgressDeployId: "dep-ahead",
        policy: "wait",
      }),
    ).toEqual([]);
  });

  it("names the health check while rolling out and once it timed out, only with a path", () => {
    const facts = { healthCheckPath: "/healthz", port: 8080, policy: null };
    expect(
      deployNotices(deploy({ status: "update_in_progress" }), facts),
    ).toEqual([
      { kind: "healthCheck", timedOut: false, address: "0.0.0.0:8080/healthz" },
    ]);
    expect(
      deployNotices(deploy({ status: "update_failed", timedOutSeconds: 900 }), {
        ...facts,
        port: null,
      }),
    ).toEqual([{ kind: "healthCheck", timedOut: true, address: null }]);
    expect(kinds(deploy({ status: "update_failed" }), facts)).toEqual([]);
    expect(kinds(deploy({ status: "build_in_progress" }), facts)).toEqual([]);
    expect(
      kinds(deploy({ status: "update_in_progress" }), {
        ...facts,
        healthCheckPath: "",
      }),
    ).toEqual([]);
  });
});

describe("reservedPortWarning", () => {
  it("warns on a free plan while the deploy rolls out or once it failed", () => {
    const d = (status: string) => deploy({ status, reservedPort: 18012 });
    expect(reservedPortWarning(d("update_in_progress"), "free")).toBe(18012);
    expect(reservedPortWarning(d("update_failed"), "free")).toBe(18012);
    expect(reservedPortWarning(d("build_failed"), "free")).toBe(18012);
    expect(reservedPortWarning(d("live"), "free")).toBeNull();
    expect(reservedPortWarning(d("update_in_progress"), "starter")).toBeNull();
    expect(reservedPortWarning(d("update_in_progress"), null)).toBeNull();
    // Render's banner names "free compute plans": an untiered service ("" on
    // the wire, null in older fixtures) is not a plan named Free.
    expect(reservedPortWarning(d("update_in_progress"), "")).toBeNull();
    expect(
      reservedPortWarning(deploy({ status: "update_failed" }), "free"),
    ).toBeNull();
  });
});

// w3/177: Render's "Rebuild and deploy" entry, its `retryLinkedServices`.
describe("the Rebuild and deploy entry", () => {
  const failed = deploy({
    id: "dep-9",
    status: "build_failed",
    buildId: "bld-9",
    failureReason: "build bld-9 failed",
  });
  const facts = {
    serviceBuildSourceId: "bds-1",
    build: { buildSourceId: "bds-1", status: "failed" },
    latestDeployId: "dep-9",
    source: { id: "bds-1", name: "shared-api" },
  };

  it("offers the Build Source of a failed build's latest deploy", () => {
    expect(rebuildLinkedSource(failed, facts)).toEqual({
      id: "bds-1",
      name: "shared-api",
    });
  });

  it.each([
    ["the deploy did not fail", { ...failed, status: "live" }, facts],
    ["the deploy was canceled", { ...failed, status: "canceled" }, facts],
    ["the deploy ran no Build Source build", { ...failed, buildId: "" }, facts],
    [
      "the service builds from no Build Source now",
      failed,
      { ...facts, serviceBuildSourceId: null },
    ],
    [
      "the service was moved to another Build Source",
      failed,
      {
        ...facts,
        serviceBuildSourceId: "bds-2",
        source: { id: "bds-2", name: "other" },
      },
    ],
    [
      "the build succeeded and the rollout failed",
      { ...failed, status: "update_failed" },
      { ...facts, build: { buildSourceId: "bds-1", status: "succeeded" } },
    ],
    [
      "the build was canceled",
      failed,
      {
        ...facts,
        build: { buildSourceId: "bds-1", status: "canceled" },
      },
    ],
    ["the build has not been read", failed, { ...facts, build: null }],
    ["a newer deploy exists", failed, { ...facts, latestDeployId: "dep-10" }],
    [
      "the latest deploy has not been read",
      failed,
      { ...facts, latestDeployId: null },
    ],
    ["the Build Source has not been read", failed, { ...facts, source: null }],
  ])("offers nothing when %s", (_why, d, given) => {
    expect(rebuildLinkedSource(d, given)).toBeNull();
  });

  it("stands right under the failure reason, ahead of every other entry", () => {
    expect(
      kinds(deploy({ ...failed, clearCache: true, stallReason: "waiting" }), {
        policy: null,
        rebuildSource: { id: "bds-1", name: "shared-api" },
      }),
    ).toEqual(["failure", "rebuildLinked", "buildCacheCleared", "stall"]);
    expect(kinds(failed)).toEqual(["failure"]);
  });

  it("reads its facts only for a failed deploy of a linked service's build", () => {
    expect(noticeReads(failed, "bds-1").rebuild).toBe(true);
    expect(
      noticeReads({ ...failed, status: "pre_deploy_failed" }, "bds-1").rebuild,
    ).toBe(true);
    expect(noticeReads(failed, null).rebuild).toBe(false);
    expect(noticeReads(failed).rebuild).toBe(false);
    expect(noticeReads({ ...failed, buildId: "" }, "bds-1").rebuild).toBe(
      false,
    );
    expect(noticeReads({ ...failed, status: "live" }, "bds-1").rebuild).toBe(
      false,
    );
    expect(noticeReads({}, "bds-1").rebuild).toBe(false);
  });

  it("finds the latest deploy in the read the service header polls", () => {
    expect(latestDeployVariables("srv-1")).toEqual({
      serviceId: "srv-1",
      limit: 1,
    });
  });
});
