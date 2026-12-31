import type { DataCenterRef } from "@/common/lib/data-center";

export interface BlueprintResource {
  id: string;
  name: string;
  type: string;
}

export interface BlueprintView {
  id: string;
  name: string;
  /** The owning workspace (`tea-…`); the detail read selects it, the list
   * leaves it null (w4/641). */
  ownerId?: string | null;
  /**
   * The suffix this Blueprint adds to each resource name ("ab12"), which tells
   * apart several Blueprints made from one file (w8/m153). "" for a Blueprint
   * that manages the names its file gives.
   */
  resourceSuffix: string;
  repo: string;
  branch: string;
  path: string;
  autoSync: boolean;
  manifest: string;
  status: string;
  lastSync: string | null;
  resources: BlueprintResource[] | null;
  createdAt: string | null;
  updatedAt: string | null;
}

export interface BlueprintSyncView {
  id: string;
  commitId: string;
  /** The commit's message, which Render's sync card shows (w3/m678); "" when
   *  the Git host could not say. */
  commitMessage: string;
  state: string;
  startedAt: string | null;
  completedAt: string | null;
  errorMessage: string | null;
  note: string | null;
  /** Machine-readable BlueprintPreviewReason code when the sync failed reading
   *  its repository (w3/143); "" otherwise. */
  failureReason?: string;
}

/** A sync:false value approving a planned sync needs (w2/m256 t012). */
export interface BlueprintManualEnvVar {
  serviceType: string;
  serviceName: string;
  key: string;
}

/** One action a sync planned, with its state (created, running, success,
 *  error, or "" for a failed sync recorded before per-action outcomes were
 *  stored) and failure reason when it errored (w3/m678, w3/136). */
export interface BlueprintSyncAction {
  action: BlueprintPlanAction;
  state: string;
  message?: string;
}

/** One sync as its own page draws it, Render's iacExecution (w3/m678). */
export interface BlueprintSyncDetailView extends BlueprintSyncView {
  /** False for a sync recorded before every sync kept its actions. */
  actionsRecorded: boolean;
  actions: BlueprintSyncAction[];
  /** Its errors, where the Blueprint file has them. */
  errors: BlueprintValidationError[];
  /** What a planned sync's plan warned about in the file (w8-routine/601). */
  warnings?: BlueprintValidationError[];
  /** Set only while the sync waits for approval. */
  requiredManualEnvVars: BlueprintManualEnvVar[];
  /** The Render regions a planned sync's file names (w10/m1021). */
  regions?: BlueprintRegion[];
}

/**
 * A Render region a Blueprint file's resources name, and the data center
 * those resources run in (w10/m1021, docs/ADR128-regions-and-data-centers.md).
 */
export interface BlueprintRegion {
  region: string;
  dataCenter: DataCenterRef;
}

/** One validation error or warning with its source location (w8/019).
 *  line/column are 0 when the position is unknown; path is "" for a
 *  document-level one. */
export interface BlueprintValidationError {
  /** bex-api's code for the problem, "" when it has none (w5/m125). */
  code: string;
  error: string;
  line: number;
  column: number;
  path: string;
}

export interface BlueprintValidationResult {
  valid: boolean;
  errors: string[];
  errorDetails: BlueprintValidationError[];
}

export interface BlueprintPreviewPlan {
  mode: string | null;
  services: string[] | null;
  databases: string[] | null;
  keyValue: string[] | null;
  envGroups: string[] | null;
  /** sync:false env var prompt keys awaiting first-create values (legacy flat list). */
  syncFalseVars: string[] | null;
  /** Per-service sync:false prompts awaiting first-create values (w6/195).
   *  Null when the server predates this field (rolling deploy fallback). */
  requiredManualEnvVars?: BlueprintManualEnvVar[] | null;
  totalActions: number | null;
  actions: BlueprintPlanAction[] | null;
  /** The Render regions the file names, sorted (w10/m1021). */
  regions?: BlueprintRegion[];
}

/** A service's disk as a plan states it. */
export interface BlueprintDisk {
  name: string;
  mountPath: string;
  sizeGB: number;
}

export interface BlueprintFieldChange {
  path: string;
  from?: string | null;
  to?: string | null;
  envChanges?: {
    addedGroups: string[];
    created: string[];
    updated: string[];
    released: string[];
    partial: boolean;
  } | null;
  replicaChanges?: { removed: string[]; added: string[] } | null;
  maintenanceUriChange?: { from: string; to: string } | null;
  /** The whole disk before and after; `from` is null for one the sync adds.
   *  `from` and `to` above are its mount path, null when that stays
   *  (w34-routine/628). */
  diskChange?: { from: BlueprintDisk | null; to: BlueprintDisk | null } | null;
}

export interface BlueprintPlanAction {
  operation: string;
  kind: string;
  name: string;
  /** Declared render.yaml name when it differs from the normalized slug (w6/195). */
  displayName?: string | null;
  sourcePath: string;
  resourceId: string | null;
  serviceType?: string | null;
  plan?: string | null;
  buildSource?: string | null;
  project?: string | null;
  changedFields: BlueprintFieldChange[] | null;
  message: string | null;
  /** An update of a resource no Blueprint manages yet, which the sync also
   *  associates with this one (w36/m950). */
  associate?: boolean;
}

/** One priced row of the estimated-pricing projection (w8/m18). */
export interface BlueprintPricingLine {
  name: string;
  tierLabel: string;
  monthlyUsd: string;
  instanceUsd: string | null;
  storageUsd: string | null;
  storageGb: number | null;
}

/** The known reasons a resource's cost is runtime-dependent — mirrors the backend's VariableCost reasons. */
export type BlueprintVariableReason = "autoscaling" | "multi_instance" | "cron";

/**
 * A resource listed but excluded from the estimated total (runtime-dependent
 * cost). `reason` is the backend's reason string — normally one of
 * BlueprintVariableReason, but kept open (the wire type is a plain string) so
 * an unrecognized reason still renders with the generic "Variable" badge.
 */
export interface BlueprintVariableCost {
  name: string;
  reason: string;
}

/** Always-on monthly cost projection attached to a valid dry-run. */
export interface BlueprintEstimatedPricing {
  totalUsd: string | null;
  lines: BlueprintPricingLine[] | null;
  variable: BlueprintVariableCost[] | null;
}

export interface BlueprintPreviewValidation {
  valid: boolean | null;
  errors: string[] | null;
  errorDetails: BlueprintValidationError[];
  plan: BlueprintPreviewPlan | null;
  estimatedPricing: BlueprintEstimatedPricing | null;
}

/**
 * The closed set of reasons a Blueprint fetch failed (w2/m97), mirroring
 * `apps.BlueprintPreviewReason`. An unknown or absent value is possible during
 * a rolling deploy against an older bex-api, and falls back to the generic
 * "not found" panel.
 */
export type BlueprintPreviewReason =
  | "file_not_found"
  | "branch_not_found"
  | "repo_not_found_or_no_access"
  | "access_denied"
  | "rate_limited"
  | "invalid_path"
  | "ambiguous_filename"
  | "file_too_large"
  | "unavailable";

/**
 * A resource a Blueprint file declares whose name already exists in the
 * workspace (w8/m153). `kind` is the manifest kind, as plan actions name it:
 * service, postgres, key_value or env_var_group.
 */
export interface BlueprintMatchedResource {
  kind: string;
  name: string;
}

export interface BlueprintPreviewResult {
  found: boolean | null;
  /** The branch reviewed: the repository's default when none was given. */
  branch: string | null;
  commitId: string | null;
  /** Human sentence for API clients; the dashboard renders its own copy instead. */
  error: string | null;
  reason: BlueprintPreviewReason | null;
  /** Whether retrying the same request could plausibly succeed unchanged. */
  retryable: boolean;
  /**
   * How a Blueprint not yet created was reviewed (w8/m153): "adopt" manages
   * the names its file gives, "create_new" a separate set whose names carry
   * resourceSuffix. null for an existing Blueprint's preview.
   */
  existingResources: "adopt" | "create_new" | null;
  /** The suffix a create_new review planned under ("ab12"); null otherwise. */
  resourceSuffix: string | null;
  /**
   * A free name to propose when an approved Blueprint already has the name
   * the create would use (w8/250); null otherwise.
   */
  suggestedName: string | null;
  /**
   * Whether a Blueprint created from this review auto-syncs: false for a repo
   * whose pushes can't reach bex, which bex creates paused; null for an
   * existing Blueprint's preview.
   */
  autoSync: boolean | null;
  /** Declared resources whose names already exist in the workspace. */
  matchedResources: BlueprintMatchedResource[];
  /** What a plan of the file would warn about (w8-routine/601). */
  warnings?: BlueprintValidationError[];
  validation: BlueprintPreviewValidation | null;
}
