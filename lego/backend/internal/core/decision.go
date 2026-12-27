/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package core

import (
	"context"
	"errors"
	"sync"
)

// The bounded tri-state outcome vocabulary for a capability probe (ADR087,
// w6/m136). A boolean Can collapses "the caller may not" and "the check could
// not run" into one false; the capability projection clients gate whole
// screens on needs the difference — a checker outage must read as a neutral
// "couldn't check", never as "your role forbids this". Both non-allowed
// outcomes gate identically (fail closed); only the explanation differs.
const (
	DecisionAllowed     = "allowed"
	DecisionDenied      = "denied"
	DecisionUnavailable = "unavailable"
)

// The bounded, non-sensitive reason codes a Decision may carry. Empty when
// allowed. Clients must treat an unknown reason exactly like an unknown
// outcome: not-allowed, generic copy.
const (
	ReasonMissingOAuthScope      = "missing_oauth_scope"     // the token's granted scopes lack the relation's capability
	ReasonInsufficientPermission = "insufficient_permission" // an affirmative refusal: membership/role/grant is insufficient
	ReasonAuthzUnavailable       = "authz_unavailable"       // the question could not be answered; not a permission verdict
	// A restricted verb on a member of a protected environment, refused
	// because the caller is not a workspace Admin (RestrictedDecision,
	// w4/m578). Render's dashboard says "This action is limited to admins."
	ReasonProtectedEnvironmentAdmin = "protected_environment_admin_required"
	// The verb applies to the primary instance only, and the caller
	// addressed a read replica's derived id: the verb refuses it with
	// POSTGRES_REPLICA_PRIMARY_ONLY (postgres), whatever the caller's
	// permission on the primary would have allowed.
	ReasonPrimaryOnly = "primary_only"
)

// Decision is one capability probe's tri-state result.
type Decision struct {
	Outcome string
	Reason  string // empty when allowed
}

// Allowed reports the single affirmative outcome; every other outcome —
// denied, unavailable, or anything unrecognized — is not-allowed.
func (d Decision) Allowed() bool { return d.Outcome == DecisionAllowed }

// ClassifyDecision maps a shared-seam authorization error onto the bounded
// vocabulary. Precedence matters: the insufficient-scope CodedError WRAPS
// ErrForbidden (so transports stay on 403), which is why the scope test runs
// before the plain-forbidden one. An unrecognized error reads as unavailable —
// fail closed without inventing a permission verdict the checker never
// produced. The legacy boolean surfaces stay restrictive-but-reason-unknown;
// this is the seam that preserves the reason for callers that ask.
func ClassifyDecision(err error) Decision {
	var coded *CodedError
	switch {
	case err == nil:
		return Decision{Outcome: DecisionAllowed}
	case errors.As(err, &coded) && coded.Code == InsufficientScopeCode:
		return Decision{Outcome: DecisionDenied, Reason: ReasonMissingOAuthScope}
	case errors.Is(err, ErrAuthzUnavailable):
		return Decision{Outcome: DecisionUnavailable, Reason: ReasonAuthzUnavailable}
	case errors.Is(err, ErrForbidden):
		return Decision{Outcome: DecisionDenied, Reason: ReasonInsufficientPermission}
	default:
		return Decision{Outcome: DecisionUnavailable, Reason: ReasonAuthzUnavailable}
	}
}

// CanDecision is Can with the outcome preserved: the same non-auditing,
// response-shaping probe of relation on the caller's acting workspace, but
// distinguishing an affirmative refusal (denied + why) from an unanswerable
// check (unavailable). Never a verb gate — a verb still opens with
// Authorize/AuthorizeApp — and never permissive: every non-nil path is
// not-allowed, exactly like Can.
func (b *Base) CanDecision(ctx context.Context, relation string) Decision {
	object, err := b.callerWorkspace(ctx)
	if err != nil {
		return ClassifyDecision(err)
	}
	return ClassifyDecision(b.checkAuthz(ctx, relation, object))
}

// A fresh (cache-bypassing) probe is spelled
// ClassifyDecision(AuthorizeFreshOn(ctx, relation, object)) — the members
// Capabilities verb's recovery path — rather than a dedicated seam: the fresh
// answer is authoritative only for THIS replica; other replicas retain their
// positives until expiry, and membership→OpenFGA reconciliation adds its own
// boundary (see the Capabilities contract doc, ADR087).

// CanDecisionOn is CanDecision against an explicit OpenFGA object — the form a
// resource-scoped capability projection uses after it has fetched and bound
// the exact target, probing each action's relation against the RESOURCE'S own
// workspace rather than the caller's default (the w6/m17 lesson applied to
// probes). Same non-auditing, fail-closed contract as CanDecision.
func (b *Base) CanDecisionOn(ctx context.Context, relation, object string) Decision {
	return ClassifyDecision(b.checkAuthz(ctx, relation, object))
}

func intersectDecisionWithKeyGrant(d Decision, read func() (KeyGrant, error), allows func(KeyGrant) bool) Decision {
	if !d.Allowed() {
		return d
	}
	g, err := read()
	if err != nil {
		return Decision{Outcome: DecisionUnavailable, Reason: ReasonAuthzUnavailable}
	}
	if !allows(g) {
		return Decision{Outcome: DecisionDenied, Reason: ReasonInsufficientPermission}
	}
	return d
}

// KeyGrantIntersector returns a memoized function that narrows an allowed
// capability decision by the caller's scoped API key grant for the given
// catalog actions (w34-routine/038). The uncached KeyGrant lookup runs at most
// once per intersector and is skipped when no allowed decision is checked (or
// for non-API-key callers). Non-allowed decisions pass through unchanged; an
// unreadable grant fails closed as unavailable/authz_unavailable; a missing
// grant action fails closed as denied/insufficient_permission.
func (b *Base) KeyGrantIntersector(ctx context.Context) func(d Decision, actions ...KeyAction) Decision {
	read := sync.OnceValues(func() (KeyGrant, error) { return b.KeyGrant(ctx) })
	return func(d Decision, actions ...KeyAction) Decision {
		return intersectDecisionWithKeyGrant(d, read, func(g KeyGrant) bool { return g.Allows(actions...) })
	}
}

// KeyGrantRelationIntersector returns a memoized function that narrows an
// allowed workspace-relation capability decision by the caller's scoped API
// key grant via KeyGrant.CoversRelation (w34-routine/038).
func (b *Base) KeyGrantRelationIntersector(ctx context.Context) func(d Decision, relation string) Decision {
	read := sync.OnceValues(func() (KeyGrant, error) { return b.KeyGrant(ctx) })
	return func(d Decision, relation string) Decision {
		return intersectDecisionWithKeyGrant(d, read, func(g KeyGrant) bool { return g.CoversRelation(relation) })
	}
}

// The bounded action-id vocabulary for resource-scoped capability projections
// (ADR087, w6/m136/t004) — the verbs the mobile matrix gates. A projection
// omits an action that does not exist for the resource's type at all (a
// non-cron service has no cron_run_now row); clients treat an unknown action
// id as absent. These are projection ids, not new verbs: each maps onto an
// existing execution path whose own guards still run at dispatch.
const (
	ActionRestart       = "restart"
	ActionSuspend       = "suspend"
	ActionResume        = "resume"
	ActionDeploy        = "deploy" // bare redeploy — no executable selection
	ActionCancelDeploy  = "cancel_deploy"
	ActionRollback      = "rollback"
	ActionCronRunNow    = "cron_run_now"
	ActionCronCancelRun = "cron_cancel_run"
	// The verbs a protected environment keeps to Admins (w4/m594, w6/m815),
	// projected so a client can say so before the click: a datastore's
	// connection-info reveal, a web service's, static site's or datastore's
	// inbound IP rules, and an environment group's values (envGroupActions),
	// their changes and its delete. Delete is also a service's, a Postgres's
	// and a Key Value's row (w4/724).
	ActionViewConnectionInfo = "view_connection_info"
	ActionManageCredentials  = "manage_credentials"
	ActionUpdateIPAllowList  = "update_ip_allow_list"
	// Enabling a Key Value store's internal authentication: its own row,
	// split from update_ip_allow_list (#633), because the two verbs meet
	// different gates under dunning enforcement.
	ActionEnableInternalAuth = "enable_internal_auth"
	ActionViewEnvVars        = "view_env_vars"
	ActionUpdateEnvVars      = "update_env_vars"
	// The single-item and replace-all writes of an environment group's
	// contents (authorizeItemWrite), which always roll its linked services
	// and so ask for deploys.run while a link exists. Its own row, split
	// from update_env_vars (#665), because save_only saves and NO_DEPLOY
	// links need no deploys.run. It does not decide a deploying or
	// rebuilding PatchEnvironment, which asks for deploys.run with or
	// without a link.
	ActionUpdateEnvVarsDeploy = "update_env_vars_deploy"
	ActionDelete              = "delete"
	// Opening a service's shell, in the browser or over SSH (serverActions,
	// w4/726): Admin-only in a protected environment, as on Render.
	ActionShell = "shell"
	// Turning a web service's maintenance mode on or off (serverActions,
	// w4/725): Admin-only in a protected environment, as on Render.
	ActionToggleMaintenanceMode = "toggle_maintenance_mode"
	// Persistent disk operations on a service (serverActions, w35/m823):
	// attach, delete and snapshot restore are Admin-only in a protected
	// environment, while update (rename, mount path, grow) stays open to any
	// member with can_create.
	ActionAddDisk             = "add_disk"
	ActionUpdateDisk          = "update_disk"
	ActionDeleteDisk          = "delete_disk"
	ActionRestoreDiskSnapshot = "restore_disk_snapshot"
)

// The bounded precondition vocabulary: why a PERMITTED action cannot execute
// right now. Empty means ready. Preconditions explain readiness — they never
// manufacture authorization, and an unknown one reads as blocked on every
// client (fail closed).
const (
	// The target belongs to a protected Environment. Since w8/187 no verb asks
	// for a phrase: for the Admin who may run a restricted verb there, this is
	// the hint to confirm with the user first (a non-Admin reads the verb as
	// denied, RestrictedDecision).
	PrecondProtectedConfirmation = "protected_confirmation_required"
	// The resource's current state does not admit the verb (e.g. suspended).
	PrecondSuspended = "suspended"
	// The mirror of PrecondSuspended, for a verb that only means something on a
	// suspended resource: `resume` on something already running has nothing to
	// do. It is a separate term rather than a reuse of PrecondSuspended, whose
	// meaning is the opposite — a client rendering "this is suspended" as the
	// reason Resume is unavailable would be exactly backwards (w4/132).
	PrecondNotSuspended = "not_suspended"
	// Nothing for the verb to act on right now.
	PrecondNoActiveDeploy           = "no_active_deploy"
	PrecondNoActiveRun              = "no_active_run"
	PrecondNoEligibleRollbackTarget = "no_eligible_rollback_target"
	// Billing enforcement (dunning) currently refuses billable mutations.
	PrecondBillingBlocked = "billing_blocked"
	// The free plan expired on the resource: it stays suspended until it is
	// upgraded (postgres free-expiry, ADR009). A billing-blocked resume names
	// dunning instead — the verb checks billing before expiry.
	PrecondExpired = "expired"
	// The Postgres recovery's restore failed: the database is terminal until
	// deleted, and every lifecycle and config verb refuses it with 409
	// POSTGRES_RECOVERY_FAILED before its state, billing and expiry checks
	// (ADR009). Inspection and delete stay open.
	PrecondRecoveryFailed = "recovery_failed"
	// The verb needs a paid plan: shell sessions attach to running instances,
	// which Render serves on paid compute only (apps shell, w4/726).
	PrecondPaidPlanRequired = "paid_plan_required"
	// The verb needs the Scale workspace plan: inbound IP rules on a web
	// service or static site are a Scale feature (RequireServiceInboundIPRules,
	// w8/m137), so the row names the plan instead of offering a save the
	// click then refuses.
	PrecondScalePlanRequired = "scale_plan_required"
	// The service has no running instance yet: nothing has gone live to attach
	// to, whether a first deploy is running or has failed. The verb refuses
	// with a sentence true of both; the projection names it so the control is
	// disabled instead of failing after the click (apps shell).
	PrecondNoRunningInstance = "no_running_instance"
	// The cron job has never had a release go live: TriggerCronRun refuses
	// with CronErrorNoSuccessfulBuild until the first deploy succeeds (w22/m845).
	PrecondNoSuccessfulBuild = "no_successful_build"
	// The workspace used its monthly Free instance hours: a suspended free
	// service stays suspended until the next month, a paid plan, or the deploy
	// that applies a saved one (apps free-hours, ADR030 §10). A
	// billing-blocked resume names dunning instead — the verb checks billing
	// before the allowance.
	PrecondFreeHoursExhausted = "free_hours_exhausted"
	// The workspace used the outbound bandwidth its plan includes and has no
	// payment method: a suspended service stays suspended until the next month
	// or a bound payment method (apps bandwidth, ADR030 §14). A
	// billing-blocked resume names dunning instead — the verb checks billing
	// before the allowance.
	PrecondBandwidthExhausted = "bandwidth_exhausted"
	// A Free web service sent an uncommonly high volume of traffic to the
	// public internet: it stays suspended until it runs a paid plan, at once
	// or through the deploy that applies a saved one (apps high egress,
	// w5/m777). A billing-blocked resume names dunning instead.
	PrecondHighEgress = "high_egress"
	// The service is linked to a build source that has never built, so there is
	// no image to deploy: the deploy verb refuses with "has not built yet"
	// (deploys linkedBuild, w27/m1143).
	PrecondBuildSourceNotBuilt = "build_source_not_built"
	// What keeps a disk off a service (apps diskServiceRefusal and
	// diskSlotRefusal, w27/m1143): it already has the one it may have, it is
	// set to more than one instance, or it autoscales.
	PrecondDiskAttached       = "disk_attached"
	PrecondMultipleInstances  = "multiple_instances"
	PrecondAutoscalingEnabled = "autoscaling_enabled"
	// A disk snapshot is being restored: the disk takes one restore at a time,
	// and the verb refuses another with 409 DISK_RESTORE_IN_PROGRESS.
	PrecondDiskRestoreInProgress = "disk_restore_in_progress"
	// The precondition itself could not be computed — blocked, not waived.
	PrecondUnavailable = "unavailable"
)

// ActionDecision is one resource verb's projected decision: the tri-state
// permission plus, when permitted, the bounded precondition that currently
// blocks execution. The execute path still runs its own guards — a projection
// snapshot is never a bearer grant.
type ActionDecision struct {
	Action       string `json:"action"`
	Outcome      string `json:"outcome"`
	Reason       string `json:"reason,omitempty"`
	Precondition string `json:"precondition,omitempty"`
}

// DecideAction composes a permission decision with its precondition. A
// not-allowed decision carries no precondition: readiness is meaningless (and
// mildly disclosive) for an action the caller may not perform.
func DecideAction(action string, d Decision, precondition string) ActionDecision {
	ad := ActionDecision{Action: action, Outcome: d.Outcome, Reason: d.Reason}
	if d.Allowed() {
		ad.Precondition = precondition
	}
	return ad
}

// BillingPrecondition classifies a RequireBillingMutation or
// RequireResumeBilling outcome for a capability projection: nil is ready, the
// dunning and missing-payment-method refusals are billing_blocked, and
// anything else is unavailable — blocked, never silently waived.
func BillingPrecondition(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, ErrBillingEnforced), errors.Is(err, ErrPaymentRequired):
		return PrecondBillingBlocked
	default:
		return PrecondUnavailable
	}
}

// LifecyclePreconditions is what still blocks an allowed Suspend and Resume,
// in the order the verbs check: the resource's own state first (a running
// resource has nothing to resume, and one a user already holds suspended
// nothing to suspend, w4/132), then for suspend on a protected member the
// confirmation hint, and for resume the dunning gate, read only when resume
// is allowed. userHeld is whether a user is among the suspension's holders:
// a service only the platform holds (billing, a crash loop) still takes a
// user's Suspend, which adds their hold beside the platform's (w5/m776), as
// Render's service row menu offers it (w5/206). A resource with no platform
// hold passes userHeld = suspended.
func LifecyclePreconditions(suspended, userHeld, protected bool, resume Decision, billing func() string) (suspendPre, resumePre string) {
	switch {
	case userHeld:
		suspendPre = PrecondSuspended
	case protected:
		suspendPre = PrecondProtectedConfirmation
	}
	if !suspended {
		return suspendPre, PrecondNotSuspended
	}
	if resume.Allowed() {
		resumePre = billing()
	}
	return suspendPre, resumePre
}

// BillingPreconditionFor is the composed form every projection uses: the
// billing gate for tenantID, classified as a precondition.
func (b *Base) BillingPreconditionFor(ctx context.Context, tenantID string) string {
	return BillingPrecondition(b.RequireBillingMutation(ctx, tenantID))
}

// RequireResourceInActingWorkspace binds a fetched resource to the workspace
// this request is ACTING in (ADR087 explicit context, w6/m136/t003): a
// capability decision is asked about "this resource in this workspace", so a
// target belonging to another workspace — even one the caller could reach
// there through the verbs' own cross-workspace fallback — reads as absent
// here, never as an answer about the other workspace. ScopeActionTarget has
// already picked the acting workspace for a request that named none. That stops a client
// from rendering workspace A's screen with workspace B's resource, and stops
// the response from distinguishing a foreign target from a nonexistent one.
// absent is what the resource's own lookup answers when it finds none.
// An unlabeled CR (hand-applied, store-off) belongs to the default workspace.
func (b *Base) RequireResourceInActingWorkspace(ctx context.Context, labels map[string]string, absent error) error {
	owner := labels[LabelTenant]
	if owner == "" {
		owner = DefaultTenant
	}
	if owner != b.WorkspaceOrDefault(ctx) {
		return absent
	}
	return nil
}
