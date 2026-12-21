import { describe, expect, it } from "vitest";
import {
  edgeCachePlanState,
  type LastPurgeEvent,
  lastPurgeOf,
  opensEnableDialog,
} from "@/features/services/lib/edge-cache-state";

const AT = "2026-12-14T09:30:00Z";
const ALICE = {
  email: "alice@example.com",
  avatarDownload: { url: "https://avatars.example/alice.png" },
};

describe("lastPurgeOf (Render's Last purged, w1/m1127)", () => {
  it.each<[string, LastPurgeEvent | null | undefined]>([
    ["no event at all", undefined],
    ["an empty answer", null],
    [
      "caching turned on since the last purge",
      {
        type: "edge_cache_enabled",
        timestamp: AT,
        details: {
          edgeCacheTrigger: { manual: true, system: false, user: ALICE },
        },
      },
    ],
    [
      "an unreadable timestamp",
      {
        type: "edge_cache_purged",
        timestamp: "not a time",
        details: {
          edgeCacheTrigger: { manual: true, system: false, user: ALICE },
        },
      },
    ],
  ])("reads Never for %s", (_, event) => {
    expect(lastPurgeOf(event)).toBeNull();
  });

  it("names the member who purged by hand, with their avatar", () => {
    expect(
      lastPurgeOf({
        type: "edge_cache_purged",
        timestamp: AT,
        details: {
          edgeCacheTrigger: { manual: true, system: false, user: ALICE },
        },
      }),
    ).toEqual({
      timestamp: AT,
      by: {
        email: "alice@example.com",
        avatarURL: "https://avatars.example/alice.png",
      },
    });
  });

  it("names a member without an uploaded avatar, whose default the avatar draws", () => {
    expect(
      lastPurgeOf({
        type: "edge_cache_purged",
        timestamp: AT,
        details: {
          edgeCacheTrigger: {
            manual: true,
            user: { email: " bob@example.com ", avatarDownload: null },
          },
        },
      })?.by,
    ).toEqual({ email: "bob@example.com", avatarURL: null });
  });

  it.each<[string, LastPurgeEvent]>([
    [
      "a purge the system made",
      {
        type: "edge_cache_purged",
        timestamp: AT,
        details: {
          edgeCacheTrigger: { manual: false, system: true, user: ALICE },
        },
      },
    ],
    [
      "a manual purge that names nobody",
      {
        type: "edge_cache_purged",
        timestamp: AT,
        details: {
          edgeCacheTrigger: { manual: true, system: false, user: null },
        },
      },
    ],
    [
      "a deploy a git push started",
      {
        type: "deploy_started",
        timestamp: AT,
        details: { trigger: { manual: false, user: null } },
      },
    ],
    [
      "a deploy a member opened through the API",
      {
        type: "deploy_started",
        timestamp: AT,
        details: { trigger: { manual: false, user: ALICE } },
      },
    ],
    [
      // A deploy's purge is never read off the edge-cache trigger.
      "a deploy whose details carry only an edge-cache trigger",
      {
        type: "deploy_started",
        timestamp: AT,
        details: {
          trigger: null,
          edgeCacheTrigger: { manual: true, system: false, user: ALICE },
        },
      },
    ],
  ])("reads the time alone after %s", (_, event) => {
    expect(lastPurgeOf(event)).toEqual({ timestamp: AT, by: null });
  });

  it("names the member whose Manual Deploy purged the cache", () => {
    expect(
      lastPurgeOf({
        type: "deploy_started",
        timestamp: AT,
        details: { trigger: { manual: true, user: ALICE } },
      }),
    ).toEqual({
      timestamp: AT,
      by: {
        email: "alice@example.com",
        avatarURL: "https://avatars.example/alice.png",
      },
    });
  });
});

// An untiered App's plan arrives as "" (bex-api omits the plan of an empty
// tier). bex-api's freeTier reads "" as free: checkCacheProfile refuses a
// cache profile on it and ServesEdgeCache is false while it runs, so the
// dashboard locks it as Free's rather than offering a save the server
// refuses.
describe("edgeCachePlanState with an untiered plan", () => {
  it("gates an untiered service as it gates a Free one", () => {
    expect(
      edgeCachePlanState({
        plan: "",
        runningPlan: "",
        cacheProfile: "no-cache",
        savedCacheProfile: "origin-controlled",
      }),
    ).toMatchObject({
      savedPaid: false,
      runningPaid: false,
      canPurge: false,
      gated: true,
      pendingActivate: false,
      pendingStop: false,
    });
  });

  it("reads a paid saved plan over an untiered running plan as pending activation", () => {
    expect(
      edgeCachePlanState({
        plan: "starter",
        runningPlan: "",
        cacheProfile: "no-cache",
        savedCacheProfile: "origin-controlled",
      }),
    ).toMatchObject({
      savedPaid: true,
      runningPaid: false,
      canPurge: false,
      pendingActivate: true,
      pendingStop: false,
    });
  });

  it("reads an untiered saved plan over a paid running plan as pending stop", () => {
    expect(
      edgeCachePlanState({
        plan: "",
        runningPlan: "starter",
        cacheProfile: "origin-controlled",
        savedCacheProfile: "no-cache",
      }),
    ).toMatchObject({
      savedPaid: false,
      runningPaid: true,
      canPurge: true,
      gated: false,
      pendingActivate: false,
      pendingStop: true,
    });
  });
});

describe("opensEnableDialog (Render's Enable edge caching?, w1/m1127)", () => {
  it.each([
    ["no-cache", "origin-controlled", true],
    ["no-cache", "origin-controlled-all", true],
    ["origin-controlled", "origin-controlled-all", false],
    ["origin-controlled-all", "origin-controlled", false],
    ["origin-controlled", "no-cache", false],
    ["no-cache", "no-cache", false],
  ])("from %s to %s: %s", (from, to, opens) => {
    expect(opensEnableDialog(from, to)).toBe(opens);
  });
});
