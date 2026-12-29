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

package postgres

import (
	"context"
	"sync"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// ActionCapabilities projects the Postgres lifecycle verbs' decisions for ONE
// database in the acting workspace (ADR087, w6/m136): restart, suspend, and
// resume are all can_operate (the roleladder pins), and on a protected member
// suspend and resume read as the Admin check setSuspended adds there
// (core.RestrictedDecision, w4/m578); suspend carries the protected-environment
// confirmation hint for that Admin, resume carries the dunning and free-expiry
// gates, and restart carries the suspended / dunning preconditions — computed
// by the same core predicates setSuspended and Restart enforce. A failed
// recovery (ADR009) preempts all of those on every mutation row with the
// recovery_failed precondition its verbs refuse with.
// view_connection_info (can_view_sensitive) and update_ip_allow_list
// (can_create, the PATCH's own permission since w9/m619) read the same way as
// the verbs a protected environment keeps to Admins (w4/m594), so a client can
// say so before the click. manage_credentials also reads the caller class its
// verbs refuse (AuthorizeExportClass), so an app connected with OAuth sees it
// denied (w27/m1143). Delete reads the same way with DeletePostgres's own
// permission (can_create), so a Developer on a protected database sees Delete
// disabled before typing its phrase (w4/724).
// A read replica's derived id ("<primary>-ro-<key>") resolves to its
// primary, as GetPostgres and the other replica-addressed reads do
// (w5/m1055): restart and view_connection_info keep the primary's rows —
// their verbs resolve a replica id — while suspend, resume,
// manage_credentials, update_ip_allow_list and delete read denied with
// core.ReasonPrimaryOnly, exactly the POSTGRES_REPLICA_PRIMARY_ONLY their
// verbs refuse a replica id with. A permission denial still reads as the
// permission denial: the primary-only reason only replaces an allowed
// decision, as the verbs authorize before they refuse the replica.
// Read-only; the verbs re-run their own guards at dispatch. Failover is
// deliberately absent: it is not a mobile-scope action (ADR087), and an absent
// action reads as "not offered here", never as permitted.
func (s *Service) ActionCapabilities(ctx context.Context, name string) ([]core.ActionDecision, error) {
	ctx, err := s.ScopeActionTarget(ctx, name, s.DatabaseWorkspace)
	if err != nil {
		return nil, err
	}
	target, err := s.resolveLiveTarget(ctx, core.RelCanView, name)
	if err != nil {
		return nil, err
	}
	d := target.db
	if err := s.RequireResourceInActingWorkspace(ctx, d.Labels, core.NotFound("Postgres")); err != nil {
		return nil, err
	}
	// Bound to the acting workspace above — probe it directly, and compute
	// preconditions only for an allowed decision (a viewer pays no protection
	// or billing reads, and learns nothing from them).
	workspace := core.WorkspaceObject(s.WorkspaceOrDefault(ctx))
	keyGrant := s.KeyGrantIntersector(ctx)
	operate := keyGrant(s.CanDecisionOn(ctx, core.RelCanOperate, workspace), core.KeyPostgresManage)
	// Every row but restart is a restricted verb: on a protected member each
	// reads as the verb's own fresh workspace-manage check, one protection
	// read and one check shared by all (w4/m578, w4/m594).
	protected := sync.OnceValues(func() (bool, error) {
		return core.EnvironmentProtected(ctx, s.Protection, d.Labels[core.LabelEnvironment])
	})
	admin := sync.OnceValue(func() error { return s.AuthorizeDatabaseFresh(ctx, core.RelCanManage, d) })
	suspend, isProtected := core.RestrictedDecision("suspend", operate, protected, admin)
	resume, _ := core.RestrictedDecision("resume", operate, protected, admin)
	billing := func() string { return s.BillingPreconditionFor(ctx, d.Labels[core.LabelTenant]) }
	// A failed recovery is terminal until deleted (ADR009): RefuseRecoveryFailed
	// is the verbs' first refusal past authorization — before the suspended
	// state, the billing gate and free-expiry alike — so it names the
	// precondition on every mutation row below. The read and delete rows stay
	// ready: inspection and deletion are what remains open.
	recoveryFailed := RefuseRecoveryFailed(d) != nil
	restartPre := ""
	if operate.Allowed() {
		switch {
		case recoveryFailed: // Restart's guard order: recovery, state, then billing
			restartPre = core.PrecondRecoveryFailed
		case d.Spec.Suspended:
			restartPre = core.PrecondSuspended
		default:
			restartPre = billing()
		}
	}
	suspendPre, resumePre := core.LifecyclePreconditions(d.Spec.Suspended, d.Spec.Suspended, isProtected, resume, func() string {
		return core.BillingPrecondition(s.RequireResumeBilling(ctx, d.Labels[core.LabelTenant], core.PaidPlan(d.Spec.Plan)))
	})
	if recoveryFailed {
		suspendPre, resumePre = core.PrecondRecoveryFailed, core.PrecondRecoveryFailed
	}
	if resume.Allowed() && resumePre == "" && freeExpired(d) {
		// The verb refuses a resume the other guards pass (400
		// POSTGRES_FREE_EXPIRED): an expired free database stays suspended
		// until it is upgraded. Billing still wins when it blocks — the verb
		// checks dunning before expiry.
		resumePre = core.PrecondExpired
	}
	credentialsBase := keyGrant(s.CanDecisionOn(ctx, core.RelCanViewSensitive, workspace), core.KeyPostgresCredentials)
	credentials, _ := core.RestrictedDecision(core.VerbViewCredentials, credentialsBase, protected, admin)
	createBase := s.CanDecisionOn(ctx, core.RelCanCreate, workspace)
	manageCredentialsBase := keyGrant(createBase, core.KeyPostgresCredentialsManage)
	if manageCredentialsBase.Allowed() {
		// The credential verbs open with this gate: a connected app and an
		// unattributed machine client create and delete no login. The row
		// leaves out the gate's fresh introspection of the bearer: clients poll
		// it, and the verbs still ask.
		manageCredentialsBase = core.ClassifyDecision(s.AuthorizeExportClass(core.WithFreshBearerValidator(ctx, nil)))
	}
	manageCredentials, _ := core.RestrictedDecision(core.VerbManageCredentials, manageCredentialsBase, protected, admin)
	create := keyGrant(createBase, core.KeyPostgresManage)
	accessControl, _ := core.RestrictedDecision(core.VerbChangeAccessControl, create, protected, admin)
	// SetIPAllowList runs the update ladder, whose first read-only check is
	// RefuseRecoveryFailed (checkUpdateFields) — ahead of the patch's own
	// validation and protection checks.
	accessPre := ""
	if recoveryFailed {
		accessPre = core.PrecondRecoveryFailed
	}
	// The credential verbs run the same recovery refusal past authorization
	// and protection (createUser, authorizeCredentialDelete), then
	// refuseSuspendedCredentials, so the manage-credentials row names both.
	credentialsPre := ""
	switch {
	case recoveryFailed:
		credentialsPre = core.PrecondRecoveryFailed
	case d.Spec.Suspended:
		credentialsPre = core.PrecondSuspended
	}
	remove, _ := core.RestrictedDecision("delete", create, protected, admin)
	// A replica id: the primary-only verbs above refuse it at dispatch, so
	// an allowed decision here would offer what the verb then 400s.
	primaryOnly := func(decision core.Decision) core.Decision {
		if target.isReplica() && decision.Allowed() {
			return core.Decision{Outcome: core.DecisionDenied, Reason: core.ReasonPrimaryOnly}
		}
		return decision
	}
	suspend, resume = primaryOnly(suspend), primaryOnly(resume)
	manageCredentials = primaryOnly(manageCredentials)
	accessControl = primaryOnly(accessControl)
	remove = primaryOnly(remove)
	return []core.ActionDecision{
		core.DecideAction(core.ActionRestart, operate, restartPre),
		core.DecideAction(core.ActionSuspend, suspend, suspendPre),
		core.DecideAction(core.ActionResume, resume, resumePre),
		core.DecideAction(core.ActionViewConnectionInfo, credentials, ""),
		core.DecideAction(core.ActionManageCredentials, manageCredentials, credentialsPre),
		core.DecideAction(core.ActionUpdateIPAllowList, accessControl, accessPre),
		core.DecideAction(core.ActionDelete, remove, ""),
	}, nil
}
