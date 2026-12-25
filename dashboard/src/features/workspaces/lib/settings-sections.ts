/** Every section of Workspace Settings, top to bottom. */
export const WORKSPACE_SETTINGS_SECTIONS = [
  "general",
  // Render's Public or Invite-only, for a workspace in an organization, set
  // by its admins (w7/m464).
  "privacy",
  // Where Render sets the monthly pipeline spend limit (w6/m309).
  "build-pipeline",
  // After Build Pipeline, as on Render: every member reads it and Admins
  // change it (w4/653).
  "overlapping-deploy-policy",
  // Render's "Enforce 2FA & Google login": every member reads both settings
  // and Admins change them (w22/m402, w7/m465).
  "two-factor",
  "google-login",
  // Members are workspace-scoped objects, and this is where Render puts them
  // (w1/m33).
  "team",
  // The policy every service on "Use workspace default" follows: Render's
  // owner notification settings (w3/m271).
  "notifications",
  // The workspace's agent environment, configured once here instead of per
  // session (w10/m17).
  "agents",
  "registry-credentials",
  "audit-logs",
  // Delete, shown to every caller and disabled with Render's reason where
  // Render's is (w10/074). Leave workspace is on the caller's own Team row,
  // where Render puts it (w10/m1107).
  "danger-zone",
] as const;

export type WorkspaceSettingsSectionId =
  (typeof WORKSPACE_SETTINGS_SECTIONS)[number];

/** The sections a caller's Workspace Settings has: the page, its navigation
 *  and its loading frame draw this one list (w27/m1141). */
export function workspaceSettingsSections(
  shown: Record<"privacy" | "build-pipeline" | "audit-logs", boolean>,
): WorkspaceSettingsSectionId[] {
  return WORKSPACE_SETTINGS_SECTIONS.filter(
    (id) => !(id in shown) || shown[id as keyof typeof shown],
  );
}
