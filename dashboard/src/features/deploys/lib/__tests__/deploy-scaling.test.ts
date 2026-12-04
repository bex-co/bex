import { describe, expect, it } from "vitest";
import {
  isCancelableDeployStatus,
  isFailedDeployStatus,
} from "../deploy-status";
import {
  deployScaling,
  isInProgressDeployStatus,
  scalesOut,
  scalingBarShows,
  scalingShows,
  type ScalingInstance,
} from "../deploy-scaling";

// Render's Scaling count (index's P$, docs/render-artifacts/
// deploy-detail-page.md § Scaling): only this deploy's running or succeeded
// instances count, out of the autoscaling minimum or the instance count.
const instance = (
  deployId: string | null,
  status: string | null,
): ScalingInstance => ({
  deployId,
  status,
});

describe("deployScaling", () => {
  it.each([
    [
      "no new instance yet",
      [instance("dep-old", "running"), instance("dep-old", "running")],
      0,
    ],
    [
      "the first new instance running",
      [instance("dep-new", "running"), instance("dep-old", "running")],
      1,
    ],
    [
      "both new instances running",
      [instance("dep-new", "running"), instance("dep-new", "running")],
      2,
    ],
  ])(
    "counts %s of a 2-instance service's rollout",
    (_, instances, deployed) => {
      expect(
        deployScaling({
          deployId: "dep-new",
          replicas: 2,
          autoscaling: null,
          instances,
        }),
      ).toEqual({ deployed, total: 2 });
    },
  );

  it("counts only running and succeeded instances of this deploy", () => {
    const instances = [
      instance("dep-new", "running"),
      instance("dep-new", "succeeded"),
      instance("dep-new", "pending"),
      instance("dep-new", "failed"),
      instance("dep-new", "unknown"),
      instance("dep-old", "running"),
      instance(null, "running"),
      instance("dep-new", null),
    ];
    expect(
      deployScaling({
        deployId: "dep-new",
        replicas: 4,
        autoscaling: null,
        instances,
      }),
    ).toEqual({ deployed: 2, total: 4 });
  });

  it("counts an autoscaled service against its minimum, never fewer than run", () => {
    const autoscaling = { enabled: true, minInstances: 3 };
    const three = [instance("dep-1", "running"), instance("dep-1", "running")];
    expect(
      deployScaling({
        deployId: "dep-1",
        replicas: 1,
        autoscaling,
        instances: three,
      }),
    ).toEqual({ deployed: 2, total: 3 });
    const scaledUp = Array.from({ length: 5 }, () =>
      instance("dep-1", "running"),
    );
    expect(
      deployScaling({
        deployId: "dep-1",
        replicas: 1,
        autoscaling,
        instances: scaledUp,
      }),
    ).toEqual({ deployed: 5, total: 5 });
    // Render's minimum defaults to one.
    expect(
      deployScaling({
        deployId: "dep-1",
        replicas: 4,
        autoscaling: { enabled: true, minInstances: null },
        instances: [],
      }),
    ).toEqual({ deployed: 0, total: 1 });
  });

  it("is null for a service that does not scale out, or before its instances load", () => {
    const instances = [instance("dep-1", "running")];
    expect(
      deployScaling({
        deployId: "dep-1",
        replicas: 1,
        autoscaling: null,
        instances,
      }),
    ).toBeNull();
    expect(
      deployScaling({
        deployId: "dep-1",
        replicas: 1,
        autoscaling: { enabled: false, minInstances: 3 },
        instances,
      }),
    ).toBeNull();
    expect(
      deployScaling({
        deployId: "dep-1",
        replicas: 2,
        autoscaling: null,
        instances: null,
      }),
    ).toBeNull();
  });
});

describe("scalesOut", () => {
  it.each([
    [1, null, false],
    [null, null, false],
    [2, null, true],
    [1, { enabled: true, minInstances: 1 }, true],
    [1, { enabled: false, minInstances: 2 }, false],
  ] as const)(
    "replicas %s, autoscaling %j: %s",
    (replicas, autoscaling, want) => {
      expect(scalesOut(replicas, autoscaling)).toBe(want);
    },
  );
});

describe("scalingShows", () => {
  it.each([
    ["live", true],
    ["queued", true],
    ["created", true],
    ["build_in_progress", true],
    ["pre_deploy_in_progress", true],
    ["update_in_progress", true],
    ["deactivated", false],
    ["update_failed", false],
    ["build_failed", false],
    ["pre_deploy_failed", false],
    ["canceled", false],
  ])("on a %s deploy opened afresh: %s", (status, want) => {
    expect(scalingShows(status, false)).toBe(want);
  });

  it("keeps showing on a deploy the page watched in progress", () => {
    expect(scalingShows("update_failed", true)).toBe(true);
    expect(scalingShows("canceled", true)).toBe(true);
  });

  it("watches every open status but the queue", () => {
    expect(isInProgressDeployStatus("queued")).toBe(false);
    expect(isInProgressDeployStatus("update_in_progress")).toBe(true);
    expect(isInProgressDeployStatus("created")).toBe(true);
    expect(isInProgressDeployStatus("live")).toBe(false);
  });
});

// The deploy page's Scaling fact (scalingShows, w1/m661) and the service
// header's Instances fact (scalingBarShows, w1/168) must open on the same
// deploys: an open deploy shows on both, a failed one only in the header, a
// live one only on the page, and anything else on neither. The header's
// loading skeleton (useCachedLatestDeploy) predicts the bar's fresh answer,
// so the three gates partition the vocabulary three ways and a status added
// to one set but not the other splits the surfaces. The whole vocabulary is
// pinned here, not per gate.
describe("scaling show agreement (page fact vs header bar)", () => {
  const page = (status: string) => scalingShows(status, false);
  const bar = (status: string) => scalingBarShows(status, false);
  it.each([
    ["created", true, true],
    ["queued", true, true],
    ["build_in_progress", true, true],
    ["pre_deploy_in_progress", true, true],
    ["update_in_progress", true, true],
    ["live", true, false],
    ["build_failed", false, true],
    ["pre_deploy_failed", false, true],
    ["update_failed", false, true],
    ["canceled", false, false],
    ["deactivated", false, false],
    ["succeeded", false, false],
    ["", false, false],
    ["bogus", false, false],
  ] as const)("%s opens the page fact %s and the header bar %s", (status, onPage, onBar) => {
    expect(page(status)).toBe(onPage);
    expect(bar(status)).toBe(onBar);
  });

  it("keeps showing on every status once it has shown", () => {
    for (const status of [
      "created",
      "queued",
      "build_in_progress",
      "pre_deploy_in_progress",
      "update_in_progress",
      "live",
      "build_failed",
      "pre_deploy_failed",
      "update_failed",
      "canceled",
      "deactivated",
      "succeeded",
    ]) {
      expect(scalingShows(status, true)).toBe(true);
      expect(scalingBarShows(status, true)).toBe(true);
    }
  });

  it("partitions the status sets: failed is not cancelable and live is neither", () => {
    for (const status of [
      "build_failed",
      "pre_deploy_failed",
      "update_failed",
      "live",
    ]) {
      expect(isCancelableDeployStatus(status)).toBe(false);
    }
    for (const status of [
      "created",
      "queued",
      "build_in_progress",
      "pre_deploy_in_progress",
      "update_in_progress",
    ]) {
      expect(isFailedDeployStatus(status)).toBe(false);
    }
  });
});

// Render's most-recent-deploy bar (index's cUe, w1/168): its deploy is
// QUEUED, CREATED, BUILDING, PREDEPLOY, IN_PROGRESS or FAILED, or the bar has
// shown since the service's pages opened.
describe("scalingBarShows", () => {
  it.each([
    ["queued", true],
    ["created", true],
    ["build_in_progress", true],
    ["pre_deploy_in_progress", true],
    ["update_in_progress", true],
    ["build_failed", true],
    ["pre_deploy_failed", true],
    ["update_failed", true],
    ["live", false],
    ["canceled", false],
    ["deactivated", false],
  ])("on a %s deploy opened afresh: %s", (status, want) => {
    expect(scalingBarShows(status, false)).toBe(want);
  });

  it("keeps showing once it has shown", () => {
    expect(scalingBarShows("live", true)).toBe(true);
    expect(scalingBarShows("canceled", true)).toBe(true);
  });
});
