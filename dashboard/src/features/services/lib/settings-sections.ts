import {
  isCronType,
  isDockerBuild,
  isStaticSiteType,
  isWebServiceType,
  publiclyRoutable,
  servesHttp,
} from "@/features/services/lib/service-type";
import { proFeaturesPlan } from "@/features/workspaces/types";

/** A section of a service's Settings page, named by its anchor id. */
export type ServiceSettingsSectionId =
  | "general"
  | "compute"
  | "build"
  | "source"
  | "deploy"
  | "static-site"
  | "domains"
  | "networking"
  | "edge-caching"
  | "notifications"
  | "service-log-stream"
  | "port"
  | "health-checks"
  | "maintenance"
  | "delete-or-suspend";

/**
 * Anchors from before w1/m1125 that now name a row inside a section: the
 * Source row and the Registry Credential row of Build, and the delete and
 * suspend rows of "Delete or suspend". Each row carries the old anchor as its
 * id, so a link lands on the row itself; this names the section to wait for.
 */
export const SETTINGS_ROW_ANCHORS: Readonly<
  Record<string, ServiceSettingsSectionId>
> = {
  source: "build",
  "registry-credential": "build",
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
 * Render's Runtime choice (w5/m152) for a repo-backed service: bex-api's
 * setRuntime refuses a static site (no runtime) and an image-backed one (a
 * source change, not a runtime one). Render changes a runtime from Source's
 * Edit, so the picker is a row of the Build section right under Source and
 * Branch, not a section of its own (w3-routine/241).
 */
export function hasRuntimeRow(service: SettingsSectionsService): boolean {
  return (
    Boolean(service.repo) &&
    !isStaticSiteType(service.type) &&
    service.runtime !== "image"
  );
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
  const sections: ServiceSettingsSectionId[] = [
    "general",
    sourceSection,
    "deploy",
  ];
  // bex's own: Publish Directory and the edge-rule pages' links, which Render
  // keeps in Build and on pages of their own.
  if (staticSite) sections.push("static-site");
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
  // web_service and private_service bind the port bex routes to; it sits
  // beside Health Checks until w1/m1128 removes it.
  if (servesHttp(type)) sections.push("port");
  if (web) sections.push("health-checks", "maintenance");
  // Delete then Suspend (or Resume), at the bottom as on Render.
  sections.push("delete-or-suspend");
  return sections;
}
