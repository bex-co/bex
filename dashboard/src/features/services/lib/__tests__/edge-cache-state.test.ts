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

// bex-api refuses a cache profile on a free tier, and its freeTier reads
// "" as free (edge_cache.go); an untiered App's plan arrives as "" (or
// null), never "free", so the gate must read those spellings as not paid.
describe("edgeCachePlanState paid gate", () => {
  it("gates an untiered plan (\"\" or null) as free", () => {
    for (const plan of ["", null]) {
      const state = edgeCachePlanState({ plan, runningPlan: plan });
      expect(state.savedPaid).toBe(false);
      expect(state.gated).toBe(true);
    }
  });

  it("gates an explicitly free plan", () => {
    expect(edgeCachePlanState({ plan: "free" }).savedPaid).toBe(false);
  });

  it("reads a saved untiered plan over a paid running cache as pending stop", () => {
    const state = edgeCachePlanState({
      plan: "",
      runningPlan: "starter",
      cacheProfile: "origin-controlled",
    });
    expect(state.savedPaid).toBe(false);
    expect(state.runningPaid).toBe(true);
    expect(state.canPurge).toBe(true);
    expect(state.pendingStop).toBe(true);
    expect(state.gated).toBe(false);
  });

  it("is paid on a paid saved plan", () => {
    const state = edgeCachePlanState({ plan: "starter" });
    expect(state.savedPaid).toBe(true);
    expect(state.gated).toBe(false);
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
