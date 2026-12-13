import { Box, Clock, Cog, FileCode, Globe, Lock } from "lucide-react";
import type { LucideIcon } from "lucide-react";
import type { en } from "@/i18n";
import type { ServiceView, ServiceTypeKey } from "@/features/services/types";

// Render's serviceType wire values → the UI's short type key. Kept next to the
// label map so a new type is added in one place (mirrors labels.ts for status).
const TYPE_KEY: Record<string, ServiceTypeKey> = {
  web_service: "web",
  private_service: "private",
  background_worker: "worker",
  cron_job: "cron",
  static_site: "static",
};

/** Resolve a wire serviceType onto its type key; unknown/legacy types map to "unknown". */
export function deriveServiceType(type: string): ServiceTypeKey {
  return TYPE_KEY[type] ?? "unknown";
}

/** Maps a resolved type key to its i18n badge label (mirrors STATUS_LABEL). */
export const SERVICE_TYPE_LABEL: Record<ServiceTypeKey, keyof typeof en> = {
  web: "services.typeWeb",
  private: "services.typePrivate",
  worker: "services.typeWorker",
  cron: "services.typeCron",
  static: "services.typeStatic",
  unknown: "services.typeUnknown",
};

/**
 * The glyph shown next to a type label — Render's service-header eyebrow pairs
 * its uppercase type name with the same icon its sidebar uses for the type.
 */
export const SERVICE_TYPE_ICON: Record<ServiceTypeKey, LucideIcon> = {
  web: Globe,
  private: Lock,
  worker: Cog,
  cron: Clock,
  static: FileCode,
  unknown: Box,
};

// Render's destructive sudo confirmations name the type in lowercase words —
// "sudo delete web service <name>", "sudo suspend static site <name>" (live
// captures: docs/render-artifacts/protected-environments.md). These are part
// of the exact phrase the user must type, so they are never translated.
const SUDO_TYPE_WORDS: Record<ServiceTypeKey, string> = {
  web: "web service",
  private: "private service",
  worker: "background worker",
  cron: "cron job",
  static: "static site",
  unknown: "service",
};

/** Lowercase type words used inside a service's sudo confirmation phrase. */
export function sudoServiceTypeWords(s: Pick<ServiceView, "type">): string {
  return SUDO_TYPE_WORDS[deriveServiceType(s.type)];
}

/**
 * Render's exact sudo confirmation phrase for a service verb: `sudo delete
 * web service api`, or `sudo subdomain web service api` for either direction
 * of the platform-subdomain switch (Render's bundle builds it from the
 * service's userFacingType, not the action; w4/m965).
 */
export function serviceSudoPhrase(
  verb: "delete" | "subdomain",
  s: Pick<ServiceView, "type" | "name">,
): string {
  return `sudo ${verb} ${sudoServiceTypeWords(s)} ${s.name}`;
}

/** True for a cron_job — the type whose detail shows a schedule + run history. */
export function isCron(s: ServiceView): boolean {
  return isCronType(s.type);
}

/** Raw-type form of isCron. */
export function isCronType(type: string): boolean {
  return type === "cron_job";
}

/** True for a static_site — the type whose settings show publishPath + edge rules. */
export function isStaticSite(s: ServiceView): boolean {
  return isStaticSiteType(s.type);
}

/** Raw-type form of isStaticSite. */
export function isStaticSiteType(type: string): boolean {
  return type === "static_site";
}

/**
 * When a service's secret files are there, as Render's Secret Files card tells
 * it (its `kind`, docs/render-artifacts/docker-build-env.md, w4/m738): only
 * during builds for a static site or a build source, only at runtime for an
 * image service or one a build source builds, and both for every other
 * service.
 */
export type SecretFilesAccess = "default" | "build-time-only" | "run-time-only";

/** The card's kind for a service read. */
export function secretFilesAccess(s: {
  type: string;
  runtime?: string | null;
  buildSourceId?: string | null;
}): SecretFilesAccess {
  if (s.runtime === "image" || s.buildSourceId) return "run-time-only";
  return isStaticSiteType(s.type) ? "build-time-only" : "default";
}

/** The Secret Files card's description for each kind, in Render's words. */
export const SECRET_FILES_DESCRIPTION: Record<
  SecretFilesAccess,
  keyof typeof en
> = {
  default: "services.secretFilesDescription",
  "build-time-only": "services.secretFilesDescriptionBuild",
  "run-time-only": "services.secretFilesDescriptionRuntime",
};

/** Raw-type form for callers that have not built a ServiceView. */
export function isWebServiceType(type: string): boolean {
  return type === "web_service";
}

/**
 * True for a private_service — reachable only on the private network, so its
 * header shows a copyable Service Address (internalAddress) instead of a
 * public-URL link (ADR041 D4, w9/m58).
 */
export function isPrivateService(s: Pick<ServiceView, "type">): boolean {
  return s.type === "private_service";
}

/**
 * True when this type binds an HTTP port of its own, so port/URL vocabulary
 * applies to it. This deliberately includes private services; public routing
 * and auto-sleep have narrower predicates.
 *
 * Takes the raw wire value, like `deriveServiceType`, so callers holding an
 * untyped `ServiceView.type` need no cast.
 */
export function servesHttp(type: string): boolean {
  return type === "web_service" || type === "private_service";
}

/**
 * True when this type is served at a public host — so custom domains and the
 * platform `.onbex.co` subdomain are things it can actually have. Mirrors the
 * CRD contract's `AppSpec.PubliclyRoutable` (`lego/types/v1alpha1`), which is
 * what decides whether the operator builds an Ingress at all. Note this is
 * narrower than `servesHttp`: a private_service serves HTTP, but only inside
 * the platform network.
 *
 * Takes the raw wire value, like `servesHttp` and `deriveServiceType`.
 */
export function publiclyRoutable(type: string): boolean {
  return (
    type !== "private_service" &&
    type !== "background_worker" &&
    type !== "cron_job"
  );
}

/**
 * True when the service's Logs offers request logs. Render's explorer gives a
 * web service Application and Request logs and every other type its
 * application logs alone, a static site included (`log-filters` in its
 * dashboard bundle; w4/613, w4/828).
 */
export function servesRequestLogs(type: string): boolean {
  return publiclyRoutable(type) && !isStaticSiteType(type);
}

/**
 * True when the service's Logs and deploy log panes show `[instance]` tags and
 * offer the `instance:` filter. Render's `CronJobLogs` and
 * `CronJobDeployContainer` pass `shouldDisplayInstanceId: false`, so a cron
 * job's log views show no instance tag and offer `level:` alone (w35/m935).
 */
export function displaysLogInstanceId(type: string): boolean {
  return !isCronType(type);
}

/** True when the service owns a long-running pod with a SIGTERM grace window. */
export function supportsMaxShutdownDelay(
  s: Pick<ServiceView, "type">,
): boolean {
  return servesHttp(s.type) || s.type === "background_worker";
}

/**
 * A Dockerfile build: the docker runtime, or the legacy dockerfile builder of
 * an App created before runtime existed. It shows Dockerfile Path where a
 * native build shows Build Command, and runs a Docker Command.
 */
export function isDockerBuild(s: {
  runtime?: string | null;
  builder?: string | null;
}): boolean {
  return s.runtime === "docker" || (!s.runtime && s.builder === "dockerfile");
}

/**
 * A build that runs a Build Command: a native runtime, or a static site's own
 * build. A Dockerfile or buildpack build runs none, and bex-api refuses one
 * there (w33/m972), so Settings shows no Build Command for it.
 */
export function runsBuildCommand(s: {
  runtime?: string | null;
  builder?: string | null;
}): boolean {
  if (isDockerBuild(s)) return false;
  return Boolean(s.runtime) || s.builder !== "buildpack";
}

/**
 * True when horizontal scaling (manual + autoscaling) applies — web, private,
 * and background_worker (m101/t001+t002). Cron has no long-running pods;
 * static sites serve from the object store.
 */
export function supportsScaling(s: ServiceView): boolean {
  return supportsScalingType(deriveServiceType(s.type));
}

/** Type-key form for nav gating (mirrors `diskEligible` in service-nav). */
export function supportsScalingType(type: ServiceTypeKey | null): boolean {
  return type === "web" || type === "private" || type === "worker";
}
