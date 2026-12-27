// ADR087 (w6/m141): the fail-closed normalizer for the per-resource action
// projections (serverActions / deployActions / databaseActions /
// keyValueActions). Same contract as capability-policy.ts: unknown action ids,
// outcomes, or blocking codes can never enable an operation, and a decision
// fetched for one resource (or workspace) answers nothing about another.
//
// Projection ids, not new verbs: each maps onto an existing execution path
// whose own guards still run at dispatch. A snapshot never substitutes for the
// verb's live check.

import { CAPABILITY_FRESHNESS_MS } from "./capability-policy";

export const RESOURCE_ACTION_IDS = [
  "restart",
  "suspend",
  "resume",
  "deploy",
  "cancel_deploy",
  "rollback",
  "cron_run_now",
  "cron_cancel_run",
] as const;

export type ResourceActionId = (typeof RESOURCE_ACTION_IDS)[number];

// The bounded precondition vocabulary (core decision.go). Empty means ready.
// Mirrors the server's full list, as the dashboard's normalizer does: the
// projections mobile consumes emit not_suspended and the allowance gates
// (free_hours_exhausted, bandwidth_exhausted, high_egress) on resume,
// no_running_instance on restart, and expired and recovery_failed on a
// database's mutations, and each must reach its own blocked copy instead of
// collapsing to unavailable.
export const RESOURCE_PRECONDITIONS = [
  "protected_confirmation_required",
  "suspended",
  "not_suspended",
  "no_active_deploy",
  "no_active_run",
  "no_eligible_rollback_target",
  "billing_blocked",
  "expired",
  "recovery_failed",
  "free_hours_exhausted",
  "bandwidth_exhausted",
  "high_egress",
  "paid_plan_required",
  "scale_plan_required",
  "no_running_instance",
  "no_successful_build",
  "build_source_not_built",
  "disk_attached",
  "multiple_instances",
  "autoscaling_enabled",
  "disk_restore_in_progress",
  "unavailable",
] as const;

export type ResourcePrecondition = (typeof RESOURCE_PRECONDITIONS)[number] | "";

const OUTCOMES = ["allowed", "denied", "unavailable"] as const;
export type ResourceOutcome = (typeof OUTCOMES)[number];

export type ResourceActionInput = {
  action: string;
  outcome: string;
  reason: string | null;
  precondition: string | null;
};

export type ResourceActionDecision = {
  action: ResourceActionId;
  outcome: ResourceOutcome;
  /** Empty when allowed. Unknown server reasons arrive as generic. */
  reason: string;
  /** Empty means ready. Unknown server codes arrive as "unavailable". */
  precondition: "" | (typeof RESOURCE_PRECONDITIONS)[number];
};

export type ResourceActionSnapshot = {
  workspaceId: string;
  resourceId: string;
  receivedAt: number;
  decisions: Partial<Record<ResourceActionId, ResourceActionDecision>>;
};

const KNOWN_ACTIONS = new Set<string>(RESOURCE_ACTION_IDS);
const KNOWN_PRECONDITIONS = new Set<string>(RESOURCE_PRECONDITIONS);
const KNOWN_REASONS = new Set([
  "missing_oauth_scope",
  "insufficient_permission",
  "authz_unavailable",
  // A verb a protected environment keeps to workspace Admins.
  "protected_environment_admin_required",
  // The verb applies to the primary Postgres only and the row addressed a
  // read replica's derived id (its verb refuses POSTGRES_REPLICA_PRIMARY_ONLY).
  "primary_only",
]);

// toResourceSnapshot normalizes one projection response. Unknown action ids
// are dropped (the app never gates on them); an unrecognized outcome reads as
// "unavailable"; an unrecognized non-empty precondition on a permitted action
// reads as "unavailable" — blocked, never waived. A not-allowed decision
// carries no precondition: readiness is meaningless (and mildly disclosive)
// for an action the caller may not perform.
export function toResourceSnapshot(
  workspaceId: string,
  resourceId: string,
  rows: readonly ResourceActionInput[],
  receivedAt = Date.now(),
): ResourceActionSnapshot {
  const decisions: ResourceActionSnapshot["decisions"] = {};
  for (const row of rows) {
    if (!KNOWN_ACTIONS.has(row.action)) continue;
    const action = row.action as ResourceActionId;
    const outcome = (OUTCOMES as readonly string[]).includes(row.outcome)
      ? (row.outcome as ResourceOutcome)
      : "unavailable";
    const rawReason = row.reason?.trim() ?? "";
    const reason =
      outcome === "allowed"
        ? ""
        : KNOWN_REASONS.has(rawReason)
          ? rawReason
          : "authz_unavailable";
    let precondition: ResourceActionDecision["precondition"] = "";
    if (outcome === "allowed") {
      const raw = row.precondition?.trim() ?? "";
      if (raw === "") precondition = "";
      else if (KNOWN_PRECONDITIONS.has(raw)) {
        precondition = raw as (typeof RESOURCE_PRECONDITIONS)[number];
      } else {
        precondition = "unavailable";
      }
    }
    decisions[action] = { action, outcome, reason, precondition };
  }
  return { workspaceId, resourceId, receivedAt, decisions };
}

/** A snapshot counts only inside the grants' freshness window
 * (CAPABILITY_FRESHNESS_MS, as the dashboard's twin read holds): past it the
 * answer is stale however it reached the screen, and fails closed. */
export function resourceSnapshotIsFresh(
  snapshot: ResourceActionSnapshot,
  now = Date.now(),
): boolean {
  return (
    now >= snapshot.receivedAt &&
    now - snapshot.receivedAt < CAPABILITY_FRESHNESS_MS
  );
}

// resourceDecision is the ONLY read: a decision for this exact
// workspace+resource+action, or null. A snapshot from another workspace, for
// another resource, stale, or without this action answers nothing — fail
// closed.
export function resourceDecision(
  snapshot: ResourceActionSnapshot | null,
  workspaceId: string | null,
  resourceId: string,
  action: ResourceActionId,
  now = Date.now(),
): ResourceActionDecision | null {
  if (!snapshot || workspaceId === null) return null;
  if (snapshot.workspaceId !== workspaceId) return null;
  if (snapshot.resourceId !== resourceId) return null;
  if (!resourceSnapshotIsFresh(snapshot, now)) return null;
  return snapshot.decisions[action] ?? null;
}

/**
 * The decision a button is drawn from. The projection hook says until when an
 * answer is shown, and a blocked one is shown past its window, so its age does
 * not count here. Never a gate: actions run on resourceDecision.
 */
export function shownDecision(
  snapshot: ResourceActionSnapshot | null,
  workspaceId: string | null,
  resourceId: string,
  action: ResourceActionId,
): ResourceActionDecision | null {
  return resourceDecision(
    snapshot,
    workspaceId,
    resourceId,
    action,
    snapshot?.receivedAt,
  );
}

// decisionReady is the single affirmative: permitted AND nothing blocking.
export function decisionReady(
  decision: ResourceActionDecision | null,
): boolean {
  return (
    decision !== null &&
    decision.outcome === "allowed" &&
    decision.precondition === ""
  );
}

// isExecutable binds the read and the readiness check: only a decision for
// this exact workspace+resource+action that is allowed with no precondition
// executes. Everything else — null snapshot, foreign workspace/resource,
// absent or unknown action, denied, unavailable, blocked — is false.
export function isExecutable(
  snapshot: ResourceActionSnapshot | null,
  workspaceId: string | null,
  resourceId: string | null,
  action: string,
  now = Date.now(),
): boolean {
  if (snapshot === null || workspaceId === null || resourceId === null) {
    return false;
  }
  if (!KNOWN_ACTIONS.has(action)) return false;
  return decisionReady(
    resourceDecision(
      snapshot,
      workspaceId,
      resourceId,
      action as ResourceActionId,
      now,
    ),
  );
}

// blockedPrecondition reports the blocking precondition for a bound ALLOWED
// decision, or "" when the action is ready, refused, absent, or bound to
// another workspace/resource. Denied actions are absent, never "blocked", so
// they report "" here — readiness is meaningless for them.
export function blockedPrecondition(
  snapshot: ResourceActionSnapshot | null,
  workspaceId: string | null,
  resourceId: string | null,
  action: string,
  now = Date.now(),
): "" | (typeof RESOURCE_PRECONDITIONS)[number] {
  if (snapshot === null || workspaceId === null || resourceId === null) {
    return "";
  }
  if (!KNOWN_ACTIONS.has(action)) return "";
  const decision = resourceDecision(
    snapshot,
    workspaceId,
    resourceId,
    action as ResourceActionId,
    now,
  );
  return decision !== null && decision.outcome === "allowed"
    ? decision.precondition
    : "";
}

// decisionDenied reports an affirmative refusal — the action must be absent,
// not explained as temporarily blocked.
export function decisionDenied(
  decision: ResourceActionDecision | null,
): boolean {
  return decision !== null && decision.outcome === "denied";
}

/**
 * Binding, stamping and expiry for one projection hook, as a pure reducer:
 * the hook is a thin shell that issues fetches and dispatches their
 * landings, and every bind/stamp/expire/renew decision lives here so an
 * injected clock pins the timing without a hook harness. A snapshot is
 * stamped only by an `answer` carrying the binding its fetch was issued
 * under, and only while that binding is still current — rows already cached
 * for a previous binding can never be stamped fresh under a new one.
 * Renewal is seamless: while a renewal is in flight the last fresh answer
 * stays ready, and a failed renewal reads unavailable only once the kept
 * answer passes the freshness window.
 */
export type ResourceSnapshotBinding = {
  workspaceId: string;
  resourceId: string;
  generation: number;
};

export type ResourceSnapshotState = {
  binding: ResourceSnapshotBinding | null;
  snapshot: ResourceActionSnapshot | null;
  inFlight: boolean;
  /**
   * An invalidating re-read (evidence change, post-action refresh, or a
   * generation bump) is in flight: the kept answer stays on screen so its
   * buttons and any action result do not vanish, but nothing may run on it
   * until the re-read lands. A plain poll renewal never sets this.
   */
  blocked: boolean;
  failed: boolean;
};

export type ResourceSnapshotEvent =
  | { type: "rebind"; binding: ResourceSnapshotBinding | null }
  | { type: "begin"; binding: ResourceSnapshotBinding }
  | {
      type: "answer";
      binding: ResourceSnapshotBinding;
      snapshot: ResourceActionSnapshot;
    }
  | { type: "fail"; binding: ResourceSnapshotBinding }
  | { type: "invalidate"; binding: ResourceSnapshotBinding }
  | { type: "tick" };

export const initialResourceSnapshotState: ResourceSnapshotState = {
  binding: null,
  snapshot: null,
  inFlight: false,
  blocked: false,
  failed: false,
};

export function sameBinding(
  a: ResourceSnapshotBinding | null,
  b: ResourceSnapshotBinding | null,
): boolean {
  if (a === null || b === null) return a === b;
  return (
    a.workspaceId === b.workspaceId &&
    a.resourceId === b.resourceId &&
    a.generation === b.generation
  );
}

function boundTo(
  state: ResourceSnapshotState,
  binding: ResourceSnapshotBinding,
): boolean {
  return sameBinding(state.binding, binding);
}

export function resourceSnapshotReducer(
  state: ResourceSnapshotState,
  event: ResourceSnapshotEvent,
): ResourceSnapshotState {
  switch (event.type) {
    case "rebind": {
      if (sameBinding(state.binding, event.binding)) return state;
      const drops =
        state.binding === null ||
        event.binding === null ||
        state.binding.workspaceId !== event.binding.workspaceId ||
        state.binding.resourceId !== event.binding.resourceId;
      // A workspace/resource change drops the answer at once (it was another
      // target's). A generation-only bump keeps it on screen, blocked, until
      // the re-read it triggers lands under the new generation.
      return drops
        ? {
            binding: event.binding,
            snapshot: null,
            inFlight: false,
            blocked: false,
            failed: false,
          }
        : {
            ...state,
            binding: event.binding,
            blocked: state.snapshot !== null,
            inFlight: true,
            failed: false,
          };
    }
    case "begin":
      return boundTo(state, event.binding)
        ? { ...state, inFlight: true }
        : state;
    case "answer":
      return boundTo(state, event.binding) &&
        event.snapshot.workspaceId === event.binding.workspaceId &&
        event.snapshot.resourceId === event.binding.resourceId
        ? {
            binding: state.binding,
            snapshot: event.snapshot,
            inFlight: false,
            blocked: false,
            failed: false,
          }
        : state;
    case "fail":
      if (!boundTo(state, event.binding)) return state;
      // A failed invalidating re-read drops the kept answer at once: nobody
      // could check, so nothing is offered. A failed poll renewal keeps the
      // still-fresh answer executable until its window ends.
      return state.blocked
        ? {
            ...state,
            snapshot: null,
            inFlight: false,
            blocked: false,
            failed: true,
          }
        : { ...state, inFlight: false, failed: true };
    case "invalidate":
      return boundTo(state, event.binding)
        ? {
            ...state,
            blocked: state.snapshot !== null,
            inFlight: true,
            failed: false,
          }
        : state;
    case "tick":
      return state;
  }
}

export type ProjectedResourceSnapshot =
  | { status: "checking" }
  | { status: "unavailable" }
  | {
      status: "ready";
      snapshot: ResourceActionSnapshot;
      refreshing: boolean;
      blocked: boolean;
    };

/** What the screen may show at `now`: a fresh kept answer stays ready while
 * its renewal is in flight; past the window it — and a failed first read —
 * read unavailable; anything else is still checking. A blocked answer stays
 * whatever its age, as nothing can run on it. */
export function projectResourceSnapshot(
  state: ResourceSnapshotState,
  binding: ResourceSnapshotBinding | null,
  now = Date.now(),
): ProjectedResourceSnapshot {
  if (binding === null || !sameBinding(state.binding, binding))
    return { status: "checking" };
  const { snapshot } = state;
  if (
    snapshot !== null &&
    snapshot.workspaceId === binding.workspaceId &&
    snapshot.resourceId === binding.resourceId
  ) {
    return state.blocked || resourceSnapshotIsFresh(snapshot, now)
      ? {
          status: "ready",
          snapshot,
          refreshing: state.inFlight || state.blocked,
          blocked: state.blocked,
        }
      : { status: "unavailable" };
  }
  return state.failed ? { status: "unavailable" } : { status: "checking" };
}

// ActionPresentation is the shared consumer semantics every action surface
// uses: denied, unavailable, and unbound decisions are HIDDEN (absent, never
// disabled-with-reason); a ready decision is enabled; a permitted-but-blocked
// decision stays visible with its reason. The protected-environment
// precondition presents as ready — the safe-action dialog carries the server
// phrase as the explicit second confirmation step, so the extra confirmation
// is a step, not a block.
export type ActionPresentation =
  | { kind: "hidden" }
  | { kind: "ready" }
  | {
      kind: "blocked";
      precondition: Exclude<
        (typeof RESOURCE_PRECONDITIONS)[number],
        "protected_confirmation_required"
      >;
    };

export function presentAction(
  decision: Pick<ResourceActionDecision, "outcome" | "precondition"> | null,
): ActionPresentation {
  if (decision === null || decision.outcome !== "allowed") {
    return { kind: "hidden" };
  }
  if (
    decision.precondition === "" ||
    decision.precondition === "protected_confirmation_required"
  ) {
    return { kind: "ready" };
  }
  return { kind: "blocked", precondition: decision.precondition };
}

// blockedReasonKey maps what blocks an action to its copy key. "suspended"
// reads differently on suspend itself: there is nothing to resume first.
// Unknown codes can never reach here (normalized to "unavailable"), so the
// default is unreachable-but-closed rather than load-bearing.
export function blockedReasonKey(
  precondition: ResourceActionDecision["precondition"],
  action: ResourceActionId,
): string {
  switch (precondition) {
    case "protected_confirmation_required":
      return "resourceActions.blocked.protectedConfirmation";
    case "suspended":
      return action === "suspend"
        ? "resourceActions.blocked.alreadySuspended"
        : "resourceActions.blocked.suspended";
    case "not_suspended":
      return "resourceActions.blocked.notSuspended";
    case "no_active_deploy":
      return "resourceActions.blocked.noActiveDeploy";
    case "no_active_run":
      return "resourceActions.blocked.noActiveRun";
    case "no_eligible_rollback_target":
      return "resourceActions.blocked.noEligibleRollbackTarget";
    case "billing_blocked":
      return "resourceActions.blocked.billingBlocked";
    case "expired":
      return "resourceActions.blocked.expired";
    case "recovery_failed":
      return "resourceActions.blocked.recoveryFailed";
    case "free_hours_exhausted":
      return "resourceActions.blocked.freeHoursExhausted";
    case "bandwidth_exhausted":
      return "resourceActions.blocked.bandwidthExhausted";
    case "high_egress":
      return "resourceActions.blocked.highEgress";
    case "paid_plan_required":
      return "resourceActions.blocked.paidPlanRequired";
    case "scale_plan_required":
      return "resourceActions.blocked.scalePlanRequired";
    case "no_running_instance":
      return "resourceActions.blocked.noRunningInstance";
    case "no_successful_build":
      return "resourceActions.blocked.noSuccessfulBuild";
    case "build_source_not_built":
      return "resourceActions.blocked.buildSourceNotBuilt";
    case "disk_attached":
      return "resourceActions.blocked.diskAttached";
    case "multiple_instances":
      return "resourceActions.blocked.multipleInstances";
    case "autoscaling_enabled":
      return "resourceActions.blocked.autoscalingEnabled";
    case "disk_restore_in_progress":
      return "resourceActions.blocked.diskRestoreInProgress";
    case "unavailable":
      return "resourceActions.blocked.unavailable";
    case "":
      return "resourceActions.blocked.generic";
    default:
      return "resourceActions.blocked.generic";
  }
}
