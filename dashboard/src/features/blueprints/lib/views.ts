import type {
  BlueprintPreviewQuery,
  BlueprintSyncQuery,
  BlueprintSyncsQuery,
  ValidateBlueprintQuery,
} from "@/graphql/definitions";
import type {
  BlueprintDisk,
  BlueprintPlanAction,
  BlueprintPreviewReason,
  BlueprintPreviewResult,
  BlueprintPreviewValidation,
  BlueprintRegion,
  BlueprintSyncDetailView,
  BlueprintSyncView,
  BlueprintValidationError,
  BlueprintValidationResult,
  BlueprintView,
} from "@/features/blueprints/types";
import { nonNull } from "@/common/lib/non-null";

/**
 * Normalizers from the generated GraphQL result types (deeply nullable, per
 * the schema) onto the feature's non-null view models (w1/m79/t002). Every
 * operation selects a different subset of Blueprint fields, so the row input
 * is structural: fields a selection omits fall back to the view default —
 * exactly what consumers of the old hand-written (and dishonestly non-null)
 * document types observed at runtime.
 */
interface BlueprintRowLike {
  id: string | null;
  name: string | null;
  ownerId?: string | null;
  resourceSuffix?: string | null;
  repo?: string | null;
  branch?: string | null;
  path?: string | null;
  autoSync?: boolean | null;
  manifest?: string | null;
  status?: string | null;
  lastSync?: string | null;
  resources?: Array<{
    id: string | null;
    name: string | null;
    type: string | null;
  } | null> | null;
  createdAt?: string | null;
  updatedAt?: string | null;
}

type PreviewData = NonNullable<BlueprintPreviewQuery["blueprintPreview"]>;
type ValidationData = NonNullable<PreviewData["validation"]>;
type PlanData = NonNullable<ValidationData["plan"]>;
type PricingData = NonNullable<ValidationData["estimatedPricing"]>;
type SyncRow = NonNullable<
  NonNullable<BlueprintSyncsQuery["blueprintSyncs"]>[number]
>;
type ValidationResultData = NonNullable<
  ValidateBlueprintQuery["validateBlueprint"]
>;

/** Preserve the null-vs-empty distinction the view types carry. */
function strings(items: Array<string | null> | null): string[] | null {
  return items ? items.filter(nonNull) : null;
}

function toBlueprintResource(
  row: NonNullable<NonNullable<BlueprintRowLike["resources"]>[number]>,
) {
  return { id: row.id ?? "", name: row.name ?? "", type: row.type ?? "" };
}

export function toBlueprintView(row: BlueprintRowLike): BlueprintView {
  return {
    id: row.id ?? "",
    name: row.name ?? "",
    ownerId: "ownerId" in row ? row.ownerId || null : undefined,
    resourceSuffix: row.resourceSuffix ?? "",
    repo: row.repo ?? "",
    branch: row.branch ?? "",
    path: row.path ?? "",
    autoSync: row.autoSync ?? false,
    manifest: row.manifest ?? "",
    status: row.status ?? "",
    lastSync: row.lastSync ?? null,
    resources: row.resources
      ? row.resources.filter(nonNull).map(toBlueprintResource)
      : null,
    createdAt: row.createdAt ?? null,
    updatedAt: row.updatedAt ?? null,
  };
}

export function toBlueprintSyncView(
  row: Omit<SyncRow, "__typename">,
): BlueprintSyncView {
  return {
    id: row.id ?? "",
    commitId: row.commitId ?? "",
    commitMessage: row.commitMessage ?? "",
    state: row.state ?? "",
    startedAt: row.startedAt ?? null,
    completedAt: row.completedAt ?? null,
    errorMessage: row.errorMessage ?? null,
    note: row.note ?? null,
    failureReason: row.failureReason ?? "",
  };
}

type SyncDetailData = NonNullable<BlueprintSyncQuery["blueprintSync"]>;

/** toBlueprintSyncDetailView maps the sync page's read (w3/m678). Each action
 *  takes its state from the parallel actionStates. */
export function toBlueprintSyncDetailView(
  row: SyncDetailData,
): BlueprintSyncDetailView {
  const states = row.actionStates ?? [];
  return {
    ...toBlueprintSyncView(row),
    actionsRecorded: row.actionsRecorded ?? false,
    actions: (row.actions ?? []).flatMap((action, i) =>
      action
        ? [
            {
              action: toPlanAction(action),
              state: states[i]?.state ?? "",
              message: states[i]?.message ?? "",
            },
          ]
        : [],
    ),
    errors: toNotices(row.errors),
    warnings: toNotices(row.warnings),
    requiredManualEnvVars: (row.requiredManualEnvVars ?? [])
      .filter(nonNull)
      .map((v) => ({
        serviceType: v.serviceType ?? "",
        serviceName: v.serviceName ?? "",
        key: v.key ?? "",
      })),
    regions: toRegions(row.regions),
  };
}

/** A plan's or a sync's notices, as the file's errors are listed. */
export function toNotices(
  notices: ReadonlyArray<{
    message: string | null;
    path: string | null;
    line: number | null;
    column: number | null;
  } | null> | null,
): BlueprintValidationError[] {
  return (notices ?? []).filter(nonNull).map((n) => ({
    code: "",
    error: n.message ?? "",
    path: n.path ?? "",
    line: n.line ?? 0,
    column: n.column ?? 0,
  }));
}

export function toBlueprintValidationResult(
  v: ValidationResultData,
): BlueprintValidationResult {
  return {
    valid: v.valid ?? false,
    errors: strings(v.errors) ?? [],
    errorDetails: toErrorDetails(v.errorDetails),
  };
}

function toErrorDetails(
  details: ValidationData["errorDetails"],
): BlueprintValidationError[] {
  return (details ?? []).filter(nonNull).map((d) => ({
    code: d.code ?? "",
    error: d.error ?? "",
    line: d.line ?? 0,
    column: d.column ?? 0,
    path: d.path ?? "",
  }));
}

function toPreviewValidation(v: ValidationData): BlueprintPreviewValidation {
  return {
    valid: v.valid,
    errors: strings(v.errors),
    errorDetails: toErrorDetails(v.errorDetails),
    plan: v.plan ? toPreviewPlan(v.plan) : null,
    estimatedPricing: v.estimatedPricing
      ? toEstimatedPricing(v.estimatedPricing)
      : null,
  };
}

function toPreviewPlan(plan: PlanData) {
  return {
    mode: plan.mode,
    services: strings(plan.services),
    databases: strings(plan.databases),
    keyValue: strings(plan.keyValue),
    envGroups: strings(plan.envGroups),
    syncFalseVars: strings(plan.syncFalseVars),
    requiredManualEnvVars: plan.requiredManualEnvVars
      ? plan.requiredManualEnvVars.filter(nonNull).map((v) => ({
          serviceType: v.serviceType ?? "",
          serviceName: v.serviceName ?? "",
          key: v.key ?? "",
        }))
      : null,
    totalActions: plan.totalActions,
    actions: plan.actions ? toPlanActions(plan.actions) : null,
    regions: toRegions(plan.regions),
  };
}

/** The regions a plan's file names, each with its data center (w10/m1021). */
function toRegions(
  regions: ReadonlyArray<BlueprintRegion> | null | undefined,
): BlueprintRegion[] {
  return (regions ?? []).map(({ region, dataCenter }) => ({
    region,
    dataCenter: { id: dataCenter.id, name: dataCenter.name },
  }));
}

type PlanActionData = NonNullable<PlanData["actions"]>[number];
type PlanActionLike = Omit<NonNullable<PlanActionData>, "displayName"> & {
  displayName?: string | null;
};

/** toPlanActions maps GraphQL BlueprintPlanAction rows (preview and planned
 *  sync alike) to the dashboard's plan action shape. */
export function toPlanActions(
  actions: ReadonlyArray<PlanActionLike | null> | null | undefined,
): BlueprintPlanAction[] {
  return (actions ?? []).filter(nonNull).map(toPlanAction);
}

type FieldChangeData = NonNullable<
  NonNullable<PlanActionLike["changedFields"]>[number]
>;

function toPlanDisk(
  disk: NonNullable<FieldChangeData["diskChange"]>["from"],
): BlueprintDisk | null {
  return disk
    ? {
        name: disk.name ?? "",
        mountPath: disk.mountPath ?? "",
        sizeGB: disk.sizeGB ?? 0,
      }
    : null;
}

function toPlanAction(a: PlanActionLike): BlueprintPlanAction {
  return {
    operation: a.operation ?? "",
    kind: a.kind ?? "",
    name: a.name ?? "",
    displayName: a.displayName || null,
    sourcePath: a.sourcePath ?? "",
    resourceId: a.resourceId,
    serviceType: a.serviceType || null,
    plan: a.plan || null,
    buildSource: a.buildSource || null,
    project: a.project || null,
    changedFields: a.changedFields
      ? a.changedFields.filter(nonNull).map((c) => ({
          path: c.path ?? "",
          from: c.from || null,
          to: c.to || null,
          maintenanceUriChange: c.maintenanceUriChange ?? null,
          diskChange: c.diskChange
            ? {
                from: toPlanDisk(c.diskChange.from),
                to: toPlanDisk(c.diskChange.to),
              }
            : null,
          envChanges: c.envChanges
            ? {
                addedGroups: strings(c.envChanges.addedGroups) ?? [],
                created: strings(c.envChanges.created) ?? [],
                updated: strings(c.envChanges.updated) ?? [],
                released: strings(c.envChanges.released) ?? [],
                partial: c.envChanges.partial === true,
              }
            : null,
          replicaChanges: c.replicaChanges
            ? {
                removed: strings(c.replicaChanges.removed) ?? [],
                added: strings(c.replicaChanges.added) ?? [],
              }
            : null,
        }))
      : null,
    message: a.message,
    associate: a.associate === true,
  };
}

function toEstimatedPricing(pricing: PricingData) {
  return {
    totalUsd: pricing.totalUsd,
    lines: pricing.lines
      ? pricing.lines.filter(nonNull).map((line) => ({
          name: line.name ?? "",
          tierLabel: line.tierLabel ?? "",
          monthlyUsd: line.monthlyUsd ?? "",
          instanceUsd: line.instanceUsd,
          storageUsd: line.storageUsd,
          storageGb: line.storageGb,
        }))
      : null,
    variable: pricing.variable
      ? pricing.variable.filter(nonNull).map((v) => ({
          name: v.name ?? "",
          reason: v.reason ?? "",
        }))
      : null,
  };
}

export function toBlueprintPreviewResult(
  preview: PreviewData,
): BlueprintPreviewResult {
  return {
    found: preview.found,
    branch: preview.branch || null,
    commitId: preview.commitId,
    error: preview.error,
    reason: (preview.reason || null) as BlueprintPreviewReason | null,
    retryable: preview.retryable ?? false,
    existingResources: (preview.existingResources ||
      null) as BlueprintPreviewResult["existingResources"],
    resourceSuffix: preview.resourceSuffix || null,
    suggestedName: preview.suggestedName || null,
    autoSync: preview.autoSync ?? null,
    matchedResources: (preview.matchedResources ?? []).map(
      ({ kind, name }) => ({ kind, name }),
    ),
    warnings: toNotices(preview.notices),
    validation: preview.validation
      ? toPreviewValidation(preview.validation)
      : null,
  };
}
