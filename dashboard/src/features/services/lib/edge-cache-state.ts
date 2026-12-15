/** Render's `serviceDetails.cache.profile` values for a web service. */
export const CACHE_PROFILES = [
  "no-cache",
  "origin-controlled",
  "origin-controlled-all",
] as const;

export type CacheProfile = (typeof CACHE_PROFILES)[number];

const PROFILE_SCOPE_RANK: Record<CacheProfile, number> = {
  "no-cache": 0,
  "origin-controlled": 1,
  "origin-controlled-all": 2,
};

export function toCacheProfile(value: string | null | undefined): CacheProfile {
  return CACHE_PROFILES.find((p) => p === value) ?? "no-cache";
}

export function needsEnableConfirmation(
  current: CacheProfile,
  next: CacheProfile,
): boolean {
  return PROFILE_SCOPE_RANK[next] > PROFILE_SCOPE_RANK[current];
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
  const savedPaid = input.plan !== "free";
  const runningPaid = (input.runningPlan ?? input.plan) !== "free";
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
