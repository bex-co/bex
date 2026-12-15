import type { en } from "@/i18n";
import { blueprintResourceHref } from "@/features/blueprints/lib/resource-href";
import { isBlueprintServiceType } from "@/features/blueprints/lib/resource-tables";
import type {
  BlueprintFieldChange,
  BlueprintPlanAction,
  BlueprintResource,
  BlueprintSyncAction,
} from "@/features/blueprints/types";

type TranslationKey = keyof typeof en;

const SERVICE_TYPE_KEY: Record<string, TranslationKey> = {
  web_service: "blueprints.syncTypeWebService",
  private_service: "blueprints.syncTypePrivateService",
  background_worker: "blueprints.syncTypeBackgroundWorker",
  cron_job: "blueprints.syncTypeCronJob",
  static_site: "blueprints.syncTypeStaticSite",
};

const RESOURCE_KIND_KEY: Record<string, TranslationKey> = {
  service: "blueprints.syncTypeService",
  postgres: "blueprints.syncTypePostgres",
  key_value: "blueprints.previewKindKeyValue",
  build_source: "blueprints.syncTypeBuildSource",
  env_var_group: "blueprints.syncTypeEnvGroup",
  environment: "blueprints.syncTypeEnvironment",
};

/**
 * Render's lowercase resource/service type label key (`ez` + `Ny` in
 * `index-D5V4ZgbE.js`): `web service`, `private service`, `background worker`,
 * `cron job`, `static site`, `database`, `Key Value`, `build source`,
 * `environment group`, `environment`, fallback `service`.
 */
export function syncResourceTypeKey(
  kind: string,
  serviceType?: string | null,
): TranslationKey | undefined {
  if (kind === "service") {
    return (
      (serviceType ? SERVICE_TYPE_KEY[serviceType] : undefined) ??
      RESOURCE_KIND_KEY.service
    );
  }
  return RESOURCE_KIND_KEY[kind];
}

/** Match an action to an existing resource in `blueprint.resources`. */
export function findBlueprintResource(
  kind: string,
  name: string,
  resources: readonly BlueprintResource[] | null | undefined,
  serviceType?: string | null,
): BlueprintResource | undefined {
  if (!resources || resources.length === 0 || !name) return undefined;
  return resources.find((r) => {
    if (r.name !== name) return false;
    switch (kind) {
      case "service":
        if (!isBlueprintServiceType(r.type)) return false;
        return !serviceType || r.type === serviceType;
      case "env_var_group":
        return r.type === "environment_group" || r.type === "env_var_group";
      default:
        return r.type === kind;
    }
  });
}

/** Resolved type key, display name, and optional link target for an action. */
export function describeActionResource(
  action: BlueprintPlanAction,
  resources?: readonly BlueprintResource[] | null,
): {
  typeKey: TranslationKey | undefined;
  displayName: string;
  href: string | null;
} {
  const matched = findBlueprintResource(
    action.kind,
    action.name,
    resources,
    action.serviceType,
  );
  const effectiveServiceType =
    action.kind === "service"
      ? action.serviceType || matched?.type || null
      : null;
  const id = action.resourceId || matched?.id;
  const href = id
    ? blueprintResourceHref(
        action.kind === "service"
          ? effectiveServiceType || "web_service"
          : action.kind,
        id,
      )
    : null;
  return {
    typeKey: syncResourceTypeKey(action.kind, effectiveServiceType),
    displayName:
      action.kind === "environment" && action.project
        ? `${action.project} / ${action.name}`
        : action.name,
    href,
  };
}

/** Only the name in the sentence needs a link. An unlink names the former source. */
export function syncBuildSourceName(
  action: BlueprintPlanAction,
  field?: BlueprintFieldChange,
): string | null | undefined {
  if (action.kind !== "service") return null;
  if (action.operation === "create") return action.buildSource;
  if (action.operation !== "update") return null;
  const change =
    field ?? action.changedFields?.find((f) => f.path === "buildSource");
  return change?.path === "buildSource" ? change.to || change.from : null;
}

/** A service can use an existing source without managing it in this Blueprint. */
export function resolveBuildSourceHref(
  name: string | null | undefined,
  resources?: readonly BlueprintResource[] | null,
  workspaceSourceIds?: ReadonlyMap<string, string>,
): string | null {
  if (!name) return null;
  const matched = findBlueprintResource("build_source", name, resources);
  return blueprintResourceHref(
    "build_source",
    matched?.id || workspaceSourceIds?.get(name),
  );
}

/**
 * Format a paid plan name for Render's `(<plan>)` suffix on create actions
 * (`uL` + `rSe` in `index-D5V4ZgbE.js`): free and static plans omit the suffix.
 */
export function formatPaidPlanLabel(
  plan: string | null | undefined,
): string | null {
  const trimmed = plan?.trim();
  if (!trimmed) return null;
  const lower = trimmed.toLowerCase();
  if (lower === "free" || lower === "static") return null;
  if (lower.includes("_")) {
    return trimmed
      .split("_")
      .map((part) => part.charAt(0).toUpperCase() + part.slice(1))
      .join(" ");
  }
  return trimmed.charAt(0).toUpperCase() + trimmed.slice(1);
}

/** Field-path to human label key for Render's per-field update sentences. */
export const SYNC_FIELD_LABEL_KEY: Record<string, TranslationKey> = {
  plan: "blueprints.syncFieldPlan",
  runtime: "blueprints.syncFieldRuntime",
  repo: "blueprints.syncFieldRepo",
  branch: "blueprints.syncFieldBranch",
  builder: "blueprints.syncFieldBuilder",
  rootDir: "blueprints.syncFieldRootDir",
  buildCommand: "blueprints.syncFieldBuildCommand",
  startCommand: "blueprints.syncFieldStartCommand",
  preDeployCommand: "blueprints.syncFieldPreDeployCommand",
  dockerCommand: "blueprints.syncFieldDockerCommand",
  dockerfilePath: "blueprints.syncFieldDockerfilePath",
  dockerContext: "blueprints.syncFieldDockerContext",
  registryCredential: "blueprints.syncFieldRegistryCredential",
  schedule: "blueprints.syncFieldSchedule",
  healthCheckPath: "blueprints.syncFieldHealthCheckPath",
  staticPublishPath: "blueprints.syncFieldStaticPublishPath",
  numInstances: "blueprints.syncFieldNumInstances",
  maxShutdownDelaySeconds: "blueprints.syncFieldMaxShutdownDelay",
  autoDeploy: "blueprints.syncFieldAutoDeploy",
  autoDeployTrigger: "blueprints.syncFieldAutoDeployTrigger",
  initialDeployHook: "blueprints.syncFieldInitialDeployHook",
  postgresMajorVersion: "blueprints.syncFieldPostgresVersion",
  maxmemoryPolicy: "blueprints.syncFieldMaxmemoryPolicy",
  persistenceMode: "blueprints.syncFieldPersistenceMode",
  diskSizeGB: "blueprints.syncFieldDiskSize",
  disk: "blueprints.syncFieldDisk",
  scaling: "blueprints.syncFieldAutoscaling",
  routes: "blueprints.syncFieldRoutes",
  headers: "blueprints.syncFieldHeaders",
  ipAllowList: "blueprints.syncFieldIpAllowList",
  domains: "blueprints.syncFieldDomains",
  domain: "blueprints.syncFieldDomains",
  readReplicas: "blueprints.syncFieldReadReplicas",
  type: "blueprints.syncFieldServiceType",
  image: "blueprints.syncFieldImage",
  buildSource: "blueprints.syncFieldBuildSource",
  environment: "blueprints.syncFieldEnvironment",
  networkIsolation: "blueprints.syncFieldNetworkIsolation",
};

// Older plans and single edits use the field's display value. An empty
// URI means the default page, while an absent URI means no page change.
export function maintenanceModeChanges(field: BlueprintFieldChange): {
  enabled?: boolean;
  uri?: string;
} | null {
  if (field.path !== "maintenanceMode") return null;
  if (field.to?.startsWith("uri:")) return { uri: field.to.slice(4) };
  if (field.to === "enabled" || field.to === "disabled") {
    return {
      enabled: field.to === "enabled",
      uri: field.maintenanceUriChange?.to,
    };
  }
  return null;
}

export type ServiceEnvChange =
  | { kind: "addedGroups" | "created" | "updated" | "released"; name: string }
  | { kind: "partial" };

export function serviceEnvRows(
  action: BlueprintPlanAction,
  field: BlueprintFieldChange,
): ServiceEnvChange[] {
  if (
    action.kind !== "service" ||
    action.operation !== "update" ||
    field.path !== "envVars" ||
    !field.envChanges
  )
    return [];
  const rows: ServiceEnvChange[] = [];
  for (const kind of [
    "addedGroups",
    "created",
    "updated",
    "released",
  ] as const) {
    for (const name of field.envChanges[kind])
      if (name) rows.push({ kind, name });
  }
  if (field.envChanges.partial) rows.push({ kind: "partial" });
  return rows;
}

/** One rendered row on a sync's page (after splitting multi-field updates). */
export interface SyncActionDisplayRow {
  key: string;
  syncAction: BlueprintSyncAction;
  resource: ReturnType<typeof describeActionResource>;
  fieldChange?: BlueprintFieldChange;
  envChange?: ServiceEnvChange;
  /** Shown once per action (on its last split row). */
  showErrorReason: boolean;
}

/**
 * Expand planned actions into Render's one-row-per-changed-field list (`sSe`
 * `aSe` splitting): multi-field updates become one row per changed field,
 * dropping redundant `project` when `environment` already names `project / env`.
 * An update that also associates the resource with the Blueprint reads
 * Render's Associate sentence first, as Render plans the capture beside the
 * update (w36/m950).
 */
export function expandSyncActionRows(
  actions: readonly BlueprintSyncAction[],
  resources?: readonly BlueprintResource[] | null,
): SyncActionDisplayRow[] {
  const rows: SyncActionDisplayRow[] = [];
  actions.forEach((syncAction, actionIndex) => {
    const { action } = syncAction;
    const resource = describeActionResource(action, resources);
    if (action.operation === "update" && action.associate) {
      rows.push({
        resource,
        key: `${action.kind}:${action.name}:${actionIndex}:associate`,
        syncAction: {
          ...syncAction,
          action: { ...action, operation: "associate" },
        },
        showErrorReason: false,
      });
    }
    if (action.operation !== "update") {
      rows.push({
        resource,
        key: `${action.kind}:${action.name}:${actionIndex}`,
        syncAction,
        showErrorReason: true,
      });
      return;
    }
    const rawFields = (action.changedFields ?? []).filter((f) =>
      Boolean(f.path),
    );
    const hasEnvironment = rawFields.some((f) => f.path === "environment");
    const fields = hasEnvironment
      ? rawFields.filter((f) => f.path !== "project")
      : rawFields;
    if (fields.length === 0) {
      rows.push({
        resource,
        key: `${action.kind}:${action.name}:${actionIndex}`,
        syncAction,
        showErrorReason: true,
      });
      return;
    }
    fields.forEach((fieldChange, fieldIndex) => {
      const key = `${action.kind}:${action.name}:${actionIndex}:${fieldChange.path}:${fieldIndex}`;
      const changes = serviceEnvRows(action, fieldChange);
      if (!changes.length) {
        rows.push({
          resource,
          key,
          syncAction,
          fieldChange,
          showErrorReason: false,
        });
        return;
      }
      changes.forEach((envChange, index) => {
        rows.push({
          resource,
          key: `${key}:${index}`,
          syncAction,
          fieldChange,
          envChange,
          showErrorReason: false,
        });
      });
    });
    rows[rows.length - 1].showErrorReason = true;
  });
  return rows;
}
