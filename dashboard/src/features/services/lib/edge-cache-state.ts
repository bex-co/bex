/** Render's `serviceDetails.cache.profile` values for a web service. */
export const CACHE_PROFILES = [
  "no-cache",
  "origin-controlled",
  "origin-controlled-all",
] as const;

export type CacheProfile = (typeof CACHE_PROFILES)[number];

/** Render's three Cacheable File Types, with Render's descriptions. */
export const EDGE_CACHE_PROFILE_COPY: Record<
  CacheProfile,
  { labelKey: string; descKey: string }
> = {
  "no-cache": {
    labelKey: "services.edgeCachingOptionNone",
    descKey: "services.edgeCachingOptionNoneDesc",
  },
  "origin-controlled": {
    labelKey: "services.edgeCachingOptionStatic",
    descKey: "services.edgeCachingOptionStaticDesc",
  },
  "origin-controlled-all": {
    labelKey: "services.edgeCachingOptionAll",
    descKey: "services.edgeCachingOptionAllDesc",
  },
};

export function toCacheProfile(value: string | null | undefined): CacheProfile {
  return CACHE_PROFILES.find((p) => p === value) ?? "no-cache";
}

/**
 * Render opens "Enable edge caching?" only when a choice moves the picker off
 * None; moving between the two caching options opens no dialog (w1/m1127).
 */
export function opensEnableDialog(from: string, to: string): boolean {
  return from === "no-cache" && to !== "no-cache";
}

export interface EdgeCachePlanState {
  savedPaid: boolean;
  runningPaid: boolean;
  activeProfile: CacheProfile;
  savedProfile: CacheProfile;
  canPurge: boolean;
  /**
   * Render's paid-only gate (w1/m1126): the saved plan is Free and nothing the
   * running plan still caches can be purged, so every control is locked.
   */
  gated: boolean;
  pendingActivate: boolean;
  pendingStop: boolean;
}

/**
 * Derives the edge-caching eligibility, displayed profile, Purge gating, and
 * pending-deploy notices shared by `EdgeCachingSection` and its preloading
 * skeleton (`service-settings-skeleton.tsx`), so ready and pending states
 * cannot drift apart during save-only compute-plan changes (w2/m770).
 */
export function edgeCachePlanState(input: {
  plan?: string | null;
  runningPlan?: string | null;
  cacheProfile?: string | null;
  savedCacheProfile?: string | null;
}): EdgeCachePlanState {
  // bex-api's freeTier reads "" (an untiered App's omitted plan) as free:
  // checkCacheProfile refuses a profile on it and ServesEdgeCache is false
  // while it runs, so "" is not paid here either. Null/undefined (not yet
  // loaded) keep reading as paid, as before.
  const savedPaid = input.plan !== "" && input.plan !== "free";
  const runningPlan = input.runningPlan ?? input.plan;
  const runningPaid = runningPlan !== "" && runningPlan !== "free";
  const activeProfile = toCacheProfile(input.cacheProfile);
  const savedProfile = toCacheProfile(
    savedPaid
      ? (input.savedCacheProfile ?? input.cacheProfile)
      : input.cacheProfile,
  );
  const canPurge = runningPaid && activeProfile !== "no-cache";
  const pendingStop = !savedPaid && canPurge;
  return {
    savedPaid,
    runningPaid,
    activeProfile,
    savedProfile,
    canPurge,
    gated: !savedPaid && !pendingStop,
    pendingActivate: savedPaid && !runningPaid && savedProfile !== "no-cache",
    pendingStop,
  };
}

/** The member a "Last purged" row names beside the time. */
export interface LastPurgeUser {
  email: string;
  avatarURL: string | null;
}

/**
 * Render's "Last purged" (w1/m1127): `null` reads "Never"; otherwise the time
 * of the newest purge, with the member when they purged it by hand.
 */
export type LastPurge = { timestamp: string; by: LastPurgeUser | null } | null;

interface LastPurgeEventUser {
  email?: string | null;
  avatarDownload?: { url: string } | null;
}

interface LastPurgeEventTrigger {
  manual?: boolean | null;
  system?: boolean | null;
  user?: LastPurgeEventUser | null;
}

/** The newest deploy_started, edge_cache_purged or edge_cache_enabled event. */
export interface LastPurgeEvent {
  type?: string | null;
  timestamp?: string | null;
  details?: {
    trigger?: LastPurgeEventTrigger | null;
    edgeCacheTrigger?: LastPurgeEventTrigger | null;
  } | null;
}

/**
 * Reads Render's "Last purged" from the service's newest deploy start, edge
 * cache purge or edge cache enable, as Render's Edge Caching section does:
 * no event, or an enable, is "Never"; a purge or a deploy is its time, with
 * the member who triggered it when the trigger was manual (not the system's)
 * and names one. A deploy's trigger is bex's DeployTrigger, which has no
 * system flag. An unreadable timestamp is no event.
 */
export function lastPurgeOf(
  event: LastPurgeEvent | null | undefined,
): LastPurge {
  const timestamp = event?.timestamp;
  if (
    !timestamp ||
    Number.isNaN(Date.parse(timestamp)) ||
    event.type === "edge_cache_enabled"
  ) {
    return null;
  }
  const trigger =
    event.type === "deploy_started"
      ? event.details?.trigger
      : event.details?.edgeCacheTrigger;
  const email = trigger?.user?.email?.trim();
  const manual = trigger?.manual === true && trigger.system !== true;
  return {
    timestamp,
    by:
      manual && email
        ? { email, avatarURL: trigger?.user?.avatarDownload?.url ?? null }
        : null,
  };
}
