import {
  isCronType,
  isDockerBuild,
  isStaticSiteType,
  isWebServiceType,
  publiclyRoutable,
} from "@/features/services/lib/service-type";
import { isImageSettingsSource } from "@/features/services/lib/settings-source";
import type { ResourceActionId } from "@/features/capabilities/lib/resource-actions";
import { proFeaturesPlan } from "@/features/workspaces/types";

/** A section of a service's Settings page, named by its anchor id. */
export type ServiceSettingsSectionId =
  | "general"
  | "compute"
  | "build"
  | "source"
  | "deploy"
  | "domains"
  | "networking"
  | "edge-caching"
  | "notifications"
  | "service-log-stream"
  | "health-checks"
  | "maintenance"
  | "delete-or-suspend";

/**
 * Anchors from before w1/m1125 and w1/m1200 that now name a row inside a
 * section: the Source, Registry Credential and Publish Directory rows of
 * Build (`#static-site`, once a section of its own), and the delete and
 * suspend buttons of "Delete or suspend". Each carries the old anchor as its
 * id, so a link lands on it; this names the section to wait for, and the one
 * to land on when the row is not drawn.
 */
export const SETTINGS_ROW_ANCHORS: Readonly<
  Record<string, ServiceSettingsSectionId>
> = {
  source: "build",
  "registry-credential": "build",
  "static-site": "build",
  "danger-zone": "delete-or-suspend",
  suspend: "delete-or-suspend",
};

/** What the section list reads from a service. */
export interface SettingsSectionsService {
  type: string;
  repo?: string | null;
  /** A build source the service builds from: it holds the registry binding. */
  buildSourceId?: string | null;
  runtime?: string | null;
  builder?: string | null;
}

/**
 * Render's Registry Credential row, which its Build section draws for a Docker
 * build between Root Directory and Dockerfile Path
 * (docs/render-artifacts/service-settings-page.md). A service linked to a
 * build source holds no binding of its own: the source does.
 */
export function hasRegistryCredentialRow(
  service: SettingsSectionsService,
): boolean {
  return (
    Boolean(service.repo) &&
    !service.buildSourceId &&
    !isStaticSiteType(service.type) &&
    isDockerBuild(service)
  );
}

/**
 * Whether a workspace on `plan` has Render's Log Stream section on a service's
 * Settings (Pro and up, w6/267), before bex-api's eligibility is read: the
 * pending frame draws it, and the page keeps its place while the read is in
 * flight, so the sections below it do not move when it answers (w1/m1125).
 * bex-api's `ownerLogStreamEligability` agrees, since a drop override's
 * minimum plan is Pro. An unknown plan has none, as before the read.
 */
export function logStreamPlan(plan: string | null | undefined): boolean {
  return plan != null && plan !== "" && proFeaturesPlan(plan);
}

/**
 * The sections of a service's Settings page, in page order. The page renders
 * exactly these, its navigation links them, and its pending skeleton draws one
 * region for each, so the three cannot drift apart (w5/m124). An undefined
 * service is one not loaded (still loading, failed or not found): the page then
 * shows General, Notifications and Health Checks, whose rows stay disabled until
 * it arrives (w6/027).
 *
 * The order is Render's (docs/render-artifacts/service-settings-page.md,
 * w1/m1125). A repo-backed service's Build section opens with Source and
 * Branch, as Render's does (w3-routine/241); `source` is the section of an
 * image-backed service (titled Image) or one linked to a build source, which
 * build nothing here. Deploy follows it as a section of its own for every type.
 */
export function serviceSettingsSections(
  service: SettingsSectionsService | undefined,
  { logStream = false }: { logStream?: boolean } = {},
): ServiceSettingsSectionId[] {
  if (!service) return ["general", "notifications", "health-checks"];
  const { type, repo } = service;
  const sourceSection: ServiceSettingsSectionId = repo ? "build" : "source";
  if (isCronType(type)) {
    // Render's cron job array: a cron job has no Compute page, so its plan is
    // the Compute section after General (w3/m554); Log Stream comes before
    // Notifications, and there is no Deploy Hook.
    return [
      "general",
      "compute",
      sourceSection,
      "deploy",
      ...(logStream ? (["service-log-stream"] as const) : []),
      "notifications",
      "delete-or-suspend",
    ];
  }
  const staticSite = isStaticSiteType(type);
  // A static site's Publish Directory is a row of Build, as on Render
  // (w1/m1200); its Redirects/Rewrites and Headers are pages of its own.
  const sections: ServiceSettingsSectionId[] = [
    "general",
    sourceSection,
    "deploy",
  ];
  // Custom domains, the platform subdomain and the inbound IP allowlist exist
  // only for a type served at a public host (w6/m46, w7/m32): bex-api refuses
  // them on any other. Render keeps no outbound IP card on any Settings
  // page: they are in the header's Connect menu (w4/m711).
  if (publiclyRoutable(type)) sections.push("domains", "networking");
  // Edge caching, health checks and maintenance mode are web_service only. A
  // private service gets Render's default TCP check and has no path to set
  // (w8/406); bex-api refuses a path, a cache profile and maintenance mode
  // (w1/m37) on every other type.
  const web = isWebServiceType(type);
  if (web) sections.push("edge-caching");
  sections.push("notifications");
  // Render's Log Stream, for a workspace whose plan allows an override (Pro
  // and Scale, w6/267), on every type but a static site: the plan arrives
  // with a query of its own, so the caller says whether it holds.
  if (logStream && !staticSite) sections.push("service-log-stream");
  if (web) sections.push("health-checks", "maintenance");
  // Delete then Suspend (or Resume), at the bottom as on Render.
  sections.push("delete-or-suspend");
  return sections;
}

/**
 * The title of the card Render draws in place of a section for a member who
 * may not change the service's settings (w1/m1200, w1/293), or null for a
 * section that keeps its rows. Build and Deploy share one title, "Build &
 * Deploy" ("Deploy" for an image-backed service); the others carry their own.
 * A Free service's Maintenance Mode stays the paid-only section: Render asks
 * for the plan before the permission.
 */
export function noPermissionCardTitleKey(
  section: ServiceSettingsSectionId,
  service: SettingsSectionsService & { plan?: string | null },
): string | null {
  switch (section) {
    case "build":
    case "source":
    case "deploy":
      return isImageSettingsSource(service, service.type)
        ? "services.deployTitle"
        : "services.buildAndDeployTitle";
    case "domains":
      return "services.domainsTitle";
    case "networking":
      return "services.networkingTitle";
    case "maintenance":
      return maintenanceModeEligible(service.plan)
        ? "services.maintenanceModeTitle"
        : null;
    default:
      return null;
  }
}

/**
 * The action that decides a section's no-permission card for this one service,
 * beside the member's role: Render reads each from the service's own
 * permission, and a protected environment keeps both to Admins (w1/302).
 */
export const NO_PERMISSION_CARD_ACTIONS: Readonly<
  Partial<Record<ServiceSettingsSectionId, ResourceActionId>>
> = {
  networking: "update_ip_allow_list",
  maintenance: "toggle_maintenance_mode",
};

/**
 * Whether a saved plan allows maintenance mode: bex-api refuses it for tier ""
 * (untiered) and "free" alike (validateMaintenanceEligibility).
 */
export function maintenanceModeEligible(
  plan: string | null | undefined,
): boolean {
  return plan !== "free" && plan !== "";
}
