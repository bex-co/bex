import {
  isCronType,
  isDockerBuild,
  isStaticSiteType,
  isWebServiceType,
  publiclyRoutable,
  servesHttp,
} from "@/features/services/lib/service-type";

/** A section of a service's Settings page, named by its anchor id. */
export type ServiceSettingsSectionId =
  | "general"
  | "compute"
  | "deploy"
  | "source"
  | "build"
  | "static-site"
  | "domains"
  | "networking"
  | "registry-credential"
  | "notifications"
  | "port"
  | "health-checks"
  | "edge-caching"
  | "maintenance"
  | "deploy-hook"
  | "service-log-stream"
  | "suspend"
  | "danger-zone";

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
 * The sections of a service's Settings page, in page order. The page renders
 * exactly these, its navigation links them, and its pending skeleton draws one
 * region for each, so the three cannot drift apart (w5/m124). An undefined
 * service is one not loaded (still loading, failed or not found): the page then
 * shows General, Notifications and Health Checks, whose rows stay disabled until
 * it arrives (w6/027).
 *
 * A repo-backed service has one Build section whose first rows are Source and
 * Branch, as on Render, which titles its section Build and opens it with
 * Source (w3-routine/241); `source` is the section of an image-backed service
 * (titled Image) or one linked to a build source, which build nothing here.
 */
export function serviceSettingsSections(
  service: SettingsSectionsService | undefined,
  { logStream = false }: { logStream?: boolean } = {},
): ServiceSettingsSectionId[] {
  if (!service) return ["general", "notifications", "health-checks"];
  const { type, repo } = service;
  const cron = isCronType(type);
  const staticSite = isStaticSiteType(type);
  const sourceSection: ServiceSettingsSectionId = repo ? "build" : "source";
  const sections: ServiceSettingsSectionId[] = ["general"];
  if (cron) {
    // A cron job has no Compute page: its plan is the Compute section right
    // after General, as on Render (w3/m554). Build (or Image) holds the repo
    // or image like any other type, so an image cron's image can be seen and
    // changed (w4/498). Its Deploy section, after it as on Render, holds the
    // schedule and command.
    sections.push("compute", sourceSection, "deploy");
  } else {
    sections.push(sourceSection);
    // An Existing Image service has no build: its Deploy card stands alone.
    if (!repo && !staticSite) sections.push("deploy");
    if (staticSite) sections.push("static-site");
    // Custom domains, the platform subdomain and the inbound IP allowlist exist
    // only for a type served at a public host (w6/m46, w7/m32): bex-api refuses
    // them on any other. Render keeps no outbound IP card on any Settings
    // page: they are in the header's Connect menu (w4/m711).
    if (publiclyRoutable(type)) sections.push("domains", "networking");
  }
  if (!staticSite && repo && !service.buildSourceId && isDockerBuild(service)) {
    sections.push("registry-credential");
  }
  sections.push("notifications");
  // web_service and private_service bind the port bex routes to.
  if (servesHttp(type)) sections.push("port");
  // Health Checks, edge caching and maintenance mode are web_service only. A
  // private service gets Render's default TCP check and has no path to set
  // (w8/406); bex-api refuses a path, a cache profile and maintenance mode
  // (w1/m37) on every other type.
  if (isWebServiceType(type))
    sections.push("health-checks", "edge-caching", "maintenance");
  // Every other type holds its Deploy Hook in its Deploy card; a cron job's
  // Deploy section is its schedule, so its hook stands alone.
  if (cron) sections.push("deploy-hook");
  // Render's Log Stream, for a workspace whose plan allows an override (Pro
  // and Scale, w6/267): the plan arrives with a query of its own, so the
  // caller says whether it holds.
  if (logStream) sections.push("service-log-stream");
  // Suspend (or Resume) and delete, at the bottom as on Render.
  sections.push("suspend", "danger-zone");
  return sections;
}
