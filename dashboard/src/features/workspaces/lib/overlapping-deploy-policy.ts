/** Render's two Overlapping Deploy Policy values. */
export const OVERLAPPING_DEPLOY_POLICIES = ["wait", "override"] as const;
export type OverlappingDeployPolicy =
  (typeof OVERLAPPING_DEPLOY_POLICIES)[number];
