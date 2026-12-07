import { protectedEnvironment } from "@/features/environments/lib/placement";
import { isNativeRuntime } from "@/features/services/lib/runtime";
import { isSuspended } from "@/features/services/lib/status";
import { isCronType } from "@/features/services/lib/service-type";
import { isLinkableServiceType } from "@/features/build-sources/lib/create-build-source-input";
import type { BuildSourceView } from "@/features/build-sources/types";
import type { LinkableServicesQuery } from "@/graphql/definitions";

/** Render's per-Build-Source linked service ceiling (index-C1TLYQNg.js, w36/m838). */
export const MAX_BUILD_SOURCE_LINKED_SERVICES = 150;

/** Bounded concurrency for Render's Link services batch submission. */
export const LINK_BATCH_CONCURRENCY = 6;

const AUTO_DEPLOY_ON = new Set(["commit", "checksPass"]);
const CONTAINER_RUNTIMES = new Set(["docker", "image"]);

/**
 * Render's per-service ineligibility reasons in canonical display order
 * (omitting Pull request previews, which is a signed-off non-goal in
 * `.pm/DO_NOT_DO.md`).
 */
export const INELIGIBLE_REASON_ORDER = [
  "alreadyLinkedThis",
  "alreadyLinkedOther",
  "differentProject",
  "notInProject",
  "differentRegion",
  "differentRuntime",
  "noStartCommand",
  "staticSite",
  "noPermission",
] as const;

export type IneligibleReason = (typeof INELIGIBLE_REASON_ORDER)[number];

/** i18n key for each Render ineligibility reason string. */
export const INELIGIBLE_REASON_KEY: Record<IneligibleReason, string> = {
  alreadyLinkedThis: "buildSources.ineligibleAlreadyLinkedThis",
  alreadyLinkedOther: "buildSources.ineligibleAlreadyLinkedOther",
  differentProject: "buildSources.ineligibleDifferentProject",
  notInProject: "buildSources.ineligibleNotInProject",
  differentRegion: "buildSources.ineligibleDifferentRegion",
  differentRuntime: "buildSources.ineligibleDifferentRuntime",
  noStartCommand: "buildSources.ineligibleNoStartCommand",
  staticSite: "buildSources.ineligibleStaticSite",
  noPermission: "buildSources.ineligibleNoPermission",
};

export interface LinkableServiceInput {
  id: string;
  name: string;
  displayName?: string | null;
  type: string;
  region?: string | null;
  runtime?: string | null;
  builder?: string | null;
  startCommand?: string | null;
  command?: string | null;
  autoDeploy?: boolean | null;
  autoDeployTrigger?: string | null;
  suspended?: boolean | string | null;
  buildSourceId?: string | null;
  projectId?: string | null;
  environmentId?: string | null;
}

export interface LinkableEnvironmentInfo {
  id: string;
  projectId: string;
  name: string;
  protectedStatus: string;
  serviceIds?: readonly string[];
}

export interface LinkableProjectInfo {
  id: string;
  name: string;
}

export interface LinkablePermissions {
  canCreate: boolean;
  canManage: boolean;
}

export interface ClassifiedService {
  id: string;
  name: string;
  type: string;
  region: string | null;
  runtime: string | null;
  /** Start command (or cron command) passed when linking to a native Git Build Source. */
  effectiveStartCommand: string | null;
  autoDeploy: boolean;
  suspended: boolean;
  projectId: string | null;
  projectName: string | null;
  environmentId: string | null;
  environmentName: string | null;
  isProtectedEnvironment: boolean;
  eligible: boolean;
  ineligibleReason: IneligibleReason | null;
}

export interface IneligibleBucket {
  reason: IneligibleReason;
  count: number;
}

export interface LinkableServicesClassification {
  all: ClassifiedService[];
  eligible: ClassifiedService[];
  ineligible: ClassifiedService[];
  ineligibleCounts: IneligibleBucket[];
  remainingCapacity: number;
  atCapacity: boolean;
}

function isNativeGitBuildSource(
  buildSource: Pick<BuildSourceView, "kind" | "git">,
): boolean {
  return (
    buildSource.kind === "git" &&
    Boolean(buildSource.git?.runtime) &&
    isNativeRuntime(buildSource.git?.runtime ?? "")
  );
}

function normalizeServiceRuntime(
  runtime: string | null | undefined,
  builder: string | null | undefined,
): string {
  const normalized = (runtime ?? "").trim().toLowerCase();
  if (normalized) return normalized;
  if ((builder ?? "").trim().toLowerCase() === "dockerfile") return "docker";
  return "";
}

function isRuntimeCompatible(
  buildSource: BuildSourceView,
  serviceRuntime: string,
): boolean {
  if (!serviceRuntime) return true;
  if (buildSource.kind === "image") {
    return CONTAINER_RUNTIMES.has(serviceRuntime);
  }
  const sourceRuntime = (buildSource.git?.runtime ?? "").trim().toLowerCase();
  if (!sourceRuntime) return true;
  if (sourceRuntime === "docker") {
    return CONTAINER_RUNTIMES.has(serviceRuntime);
  }
  return serviceRuntime === sourceRuntime;
}

function effectiveStartCommandOf(svc: LinkableServiceInput): string | null {
  const raw = isCronType(svc.type)
    ? svc.command || svc.startCommand
    : svc.startCommand;
  const trimmed = (raw ?? "").trim();
  return trimmed || null;
}

function isServiceAutoDeployOn(svc: LinkableServiceInput): boolean {
  if (svc.autoDeployTrigger) {
    return AUTO_DEPLOY_ON.has(svc.autoDeployTrigger);
  }
  return svc.autoDeploy === true;
}

function isServiceSuspended(suspended: boolean | string | null | undefined): boolean {
  if (typeof suspended === "boolean") return suspended;
  return isSuspended(suspended ?? null);
}

/**
 * Classifies every workspace service for Render's Build Source "Link services"
 * modal (`w36/m838`). Pure helper: deterministic across GraphQL query data and
 * unit tests.
 */
export function classifyLinkableServices(
  buildSource: BuildSourceView,
  services: readonly LinkableServiceInput[],
  environmentsById: ReadonlyMap<string, LinkableEnvironmentInfo>,
  permissions: LinkablePermissions,
  projectsById: ReadonlyMap<string, LinkableProjectInfo> = new Map(),
): LinkableServicesClassification {
  const linkedIds = new Set(buildSource.serviceLinks.map((link) => link.id));

  // Reverse index environment membership by serviceId as fallback when
  // service.environmentId was not stamped on a CR-only fixture.
  const envByServiceId = new Map<string, LinkableEnvironmentInfo>();
  for (const env of environmentsById.values()) {
    for (const serviceId of env.serviceIds ?? []) {
      envByServiceId.set(serviceId, env);
    }
  }

  const nativeGit = isNativeGitBuildSource(buildSource);

  const counts = new Map<IneligibleReason, number>();
  const eligible: ClassifiedService[] = [];
  const ineligible: ClassifiedService[] = [];

  for (const svc of services) {
    const env =
      (svc.environmentId ? environmentsById.get(svc.environmentId) : undefined) ??
      envByServiceId.get(svc.id);
    const environmentId = env?.id ?? svc.environmentId ?? null;
    const projectId = svc.projectId || env?.projectId || null;
    const projectName = projectId
      ? (projectsById.get(projectId)?.name ?? null)
      : null;
    const environmentName = env?.name ?? null;
    const isProtectedEnvironment = protectedEnvironment(env);
    const serviceRuntime = normalizeServiceRuntime(svc.runtime, svc.builder);
    const startCommand = effectiveStartCommandOf(svc);

    let reason: IneligibleReason | null = null;
    if (svc.buildSourceId === buildSource.id || linkedIds.has(svc.id)) {
      reason = "alreadyLinkedThis";
    } else if (svc.buildSourceId && svc.buildSourceId !== buildSource.id) {
      reason = "alreadyLinkedOther";
    } else if (svc.type === "static_site" || !isLinkableServiceType(svc.type)) {
      reason = "staticSite";
    } else if (buildSource.projectId) {
      if (!projectId) {
        reason = "notInProject";
      } else if (projectId !== buildSource.projectId) {
        reason = "differentProject";
      }
    }

    if (
      reason === null &&
      buildSource.kind === "git" &&
      buildSource.git?.region &&
      svc.region &&
      svc.region !== buildSource.git.region
    ) {
      reason = "differentRegion";
    }

    if (reason === null && !isRuntimeCompatible(buildSource, serviceRuntime)) {
      reason = "differentRuntime";
    }

    if (reason === null && nativeGit && !startCommand) {
      reason = "noStartCommand";
    }

    if (
      reason === null &&
      (!permissions.canCreate ||
        (isProtectedEnvironment && !permissions.canManage))
    ) {
      reason = "noPermission";
    }

    const row: ClassifiedService = {
      id: svc.id,
      name: svc.displayName?.trim() || svc.name || svc.id,
      type: svc.type,
      region: svc.region || null,
      runtime: serviceRuntime || null,
      effectiveStartCommand: startCommand,
      autoDeploy: isServiceAutoDeployOn(svc),
      suspended: isServiceSuspended(svc.suspended),
      projectId,
      projectName,
      environmentId,
      environmentName,
      isProtectedEnvironment,
      eligible: reason === null,
      ineligibleReason: reason,
    };

    if (reason === null) {
      eligible.push(row);
    } else {
      ineligible.push(row);
      counts.set(reason, (counts.get(reason) ?? 0) + 1);
    }
  }

  eligible.sort((a, b) => a.name.localeCompare(b.name));
  ineligible.sort((a, b) => a.name.localeCompare(b.name));

  const ineligibleCounts: IneligibleBucket[] = INELIGIBLE_REASON_ORDER.flatMap(
    (reason) => {
      const count = counts.get(reason) ?? 0;
      return count > 0 ? [{ reason, count }] : [];
    },
  );

  const remainingCapacity = Math.max(
    0,
    MAX_BUILD_SOURCE_LINKED_SERVICES - buildSource.serviceLinks.length,
  );

  return {
    all: [...eligible, ...ineligible],
    eligible,
    ineligible,
    ineligibleCounts,
    remainingCapacity,
    atCapacity: remainingCapacity === 0,
  };
}

/** Maps a `LinkableServicesQuery` payload into classifier inputs. */
export function extractLinkableQueryInputs(
  data: LinkableServicesQuery | undefined,
): {
  services: LinkableServiceInput[];
  environmentsById: Map<string, LinkableEnvironmentInfo>;
  projectsById: Map<string, LinkableProjectInfo>;
} {
  const projectsById = new Map<string, LinkableProjectInfo>();
  for (const project of data?.projects ?? []) {
    if (project?.id) {
      projectsById.set(project.id, {
        id: project.id,
        name: project.name ?? project.id,
      });
    }
  }

  const environmentsById = new Map<string, LinkableEnvironmentInfo>();
  for (const env of data?.workspaceEnvironments ?? []) {
    if (env?.id) {
      environmentsById.set(env.id, {
        id: env.id,
        projectId: env.projectId ?? "",
        name: env.name ?? env.id,
        protectedStatus: env.protectedStatus ?? "unprotected",
        serviceIds: (env.serviceIds ?? []).filter(
          (id): id is string => typeof id === "string" && id !== "",
        ),
      });
    }
  }

  const services: LinkableServiceInput[] = [];
  for (const svc of data?.services ?? []) {
    if (!svc?.id) continue;
    services.push({
      id: svc.id,
      name: svc.name ?? svc.id,
      displayName: svc.displayName,
      type: svc.type ?? "web_service",
      region: svc.region,
      runtime: svc.runtime,
      builder: svc.builder,
      startCommand: svc.startCommand,
      command: svc.command,
      autoDeploy: svc.autoDeploy,
      autoDeployTrigger: svc.autoDeployTrigger,
      suspended: svc.suspended,
      buildSourceId: svc.buildSourceId,
      projectId: svc.projectId,
      environmentId: svc.environmentId,
    });
  }

  return { services, environmentsById, projectsById };
}

/** Filters classified rows for Render's unsearched vs searched modal view. */
export function visibleLinkableRows(
  classification: LinkableServicesClassification,
  query: string,
): ClassifiedService[] {
  const trimmed = query.trim().toLowerCase();
  if (!trimmed) {
    return classification.eligible;
  }
  const matches = (svc: ClassifiedService): boolean =>
    svc.name.toLowerCase().includes(trimmed) ||
    svc.id.toLowerCase().includes(trimmed) ||
    (svc.environmentName?.toLowerCase().includes(trimmed) ?? false) ||
    (svc.projectName?.toLowerCase().includes(trimmed) ?? false);
  return [
    ...classification.eligible.filter(matches),
    ...classification.ineligible.filter(matches),
  ];
}

/** Unique sorted display names of Protected Environments among selected services. */
export function protectedEnvironmentNamesFor(
  services: readonly ClassifiedService[],
): string[] {
  const seen = new Set<string>();
  const names: string[] = [];
  for (const svc of services) {
    if (!svc.isProtectedEnvironment || !svc.environmentName) continue;
    const label = svc.projectName
      ? `${svc.projectName} / ${svc.environmentName}`
      : svc.environmentName;
    if (!seen.has(label)) {
      seen.add(label);
      names.push(label);
    }
  }
  return names.sort((a, b) => a.localeCompare(b));
}

export interface BatchLinkCallResult {
  ok: boolean;
  deployId?: string | null;
  error?: string | null;
}

export interface BatchLinkItemResult {
  serviceId: string;
  serviceName: string;
  ok: boolean;
  deployRequested: boolean;
  deployId: string | null;
  autoDeploy: boolean;
  suspended: boolean;
  error: string | null;
}

export interface BatchLinkSummary {
  results: BatchLinkItemResult[];
  linkedCount: number;
  deployingCount: number;
  autoDeployOffCount: number;
  suspendedCount: number;
  failed: BatchLinkItemResult[];
}

/**
 * Submits selected services to `linkBuildSource` in batch matching Render's
 * orchestration (`w3-routine/200`, `w36/m838`):
 * - Passes `deploy: svc.autoDeploy && !svc.suspended` and the service's own
 *   effective start command for native Git Build Sources.
 * - On a Git Build Source with at least one auto-deploying non-suspended
 *   service, links one such service first so one shared build/deploy starts
 *   before fanning out the remaining services up to `concurrency` (default 6).
 */
export async function runBatchLinkServices(
  buildSource: Pick<BuildSourceView, "kind" | "git">,
  services: readonly ClassifiedService[],
  linkOne: (
    service: ClassifiedService,
    startCommand: string | undefined,
    deploy: boolean,
  ) => Promise<BatchLinkCallResult>,
  concurrency = LINK_BATCH_CONCURRENCY,
): Promise<BatchLinkSummary> {
  const nativeGit = isNativeGitBuildSource(buildSource);

  const invoke = async (
    svc: ClassifiedService,
  ): Promise<BatchLinkItemResult> => {
    const deployRequested = svc.autoDeploy && !svc.suspended;
    const startCommand = nativeGit
      ? (svc.effectiveStartCommand ?? undefined)
      : undefined;
    try {
      const res = await linkOne(svc, startCommand, deployRequested);
      return {
        serviceId: svc.id,
        serviceName: svc.name,
        ok: res.ok,
        deployRequested,
        deployId: res.ok ? (res.deployId ?? null) : null,
        autoDeploy: svc.autoDeploy,
        suspended: svc.suspended,
        error: res.ok ? null : (res.error ?? null),
      };
    } catch (err) {
      return {
        serviceId: svc.id,
        serviceName: svc.name,
        ok: false,
        deployRequested,
        deployId: null,
        autoDeploy: svc.autoDeploy,
        suspended: svc.suspended,
        error: err instanceof Error ? err.message : String(err),
      };
    }
  };

  const results = new Array<BatchLinkItemResult>(services.length);
  let leadIndex = -1;
  if (buildSource.kind === "git") {
    leadIndex = services.findIndex((svc) => svc.autoDeploy && !svc.suspended);
  }

  if (leadIndex >= 0) {
    results[leadIndex] = await invoke(services[leadIndex]);
  }

  const remainingIndices: number[] = [];
  for (let i = 0; i < services.length; i++) {
    if (i !== leadIndex) remainingIndices.push(i);
  }

  const maxWorkers = Math.max(1, Math.min(concurrency, remainingIndices.length));
  let cursor = 0;
  const worker = async () => {
    while (cursor < remainingIndices.length) {
      const idx = remainingIndices[cursor++];
      results[idx] = await invoke(services[idx]);
    }
  };

  if (remainingIndices.length > 0) {
    await Promise.all(Array.from({ length: maxWorkers }, () => worker()));
  }

  let linkedCount = 0;
  let deployingCount = 0;
  let autoDeployOffCount = 0;
  let suspendedCount = 0;
  const failed: BatchLinkItemResult[] = [];

  for (const item of results) {
    if (!item.ok) {
      failed.push(item);
      continue;
    }
    linkedCount++;
    if (item.suspended) {
      suspendedCount++;
    } else if (!item.autoDeploy) {
      autoDeployOffCount++;
    } else if (item.deployRequested) {
      deployingCount++;
    }
  }

  return {
    results,
    linkedCount,
    deployingCount,
    autoDeployOffCount,
    suspendedCount,
    failed,
  };
}
