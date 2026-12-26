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

package apps

import (
	"context"
	"errors"
	"sync"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/rollout"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// restartReleasePrecondition names the wired restart's no-release refusal:
// with no live deploy row the verb answers 409 "has no live deploy to
// restart; deploy it first" (deploys.deferRestart/liveCommit), so the row
// reads no_running_instance. The read mirrors the verb's own — the newest
// live row, if any. A list failure, or a store that cannot list, answers
// unavailable: blocked, never silently waived. Transient unresolved-serving
// refusals (retryable by design: a live row the verb cannot select yet) stay
// unprojected — a projection snapshot never substitutes for the verb's live
// check.
func (s *Service) restartReleasePrecondition(ctx context.Context, a *appv1alpha1.App) string {
	lister, ok := s.Store.(rollout.DeployLister)
	if !ok {
		return core.PrecondUnavailable
	}
	live, err := lister.ListDeploys(ctx, a.Labels[core.LabelAppID], store.DeployFilter{Statuses: []string{store.DeployLive}, Limit: 1})
	if err != nil {
		return core.PrecondUnavailable
	}
	if len(live) == 0 {
		return core.PrecondNoRunningInstance
	}
	return ""
}

// ActionCapabilities projects the apps-owned lifecycle verbs' decisions for
// ONE service in the acting workspace (ADR087, w6/m136): per action, the
// tri-state permission (core.CanDecision — the exact relation the verb gates
// on, pinned by api/roleladder_test.go) plus the bounded precondition its
// execute path would enforce, computed by the same predicate the verb calls
// (appProtected, RequireBillingMutation, requireFreeHoursAvailable,
// requireBandwidthAvailable, requireHighEgressLifted, pendingCronRun). Suspend
// and resume are restricted verbs, so on a protected member they read as
// requireUnprotected's own fresh workspace-manage check (core.RestrictedDecision,
// w4/m578). So does shell, the permission CreateShellSession and native SSH
// open with (can_view_sensitive), so a client can say only an Admin may before
// it mints a ticket (w4/726); the row additionally names the runtime blocker
// the verbs would refuse with (suspended, paid plan, a release that went
// live), since sshAddress advertises the dial string even before the first
// release is live. Toggling maintenance mode reads the
// same way on a web service, with SetMaintenanceMode's permission (can_create,
// a service setting since w9/m619), so a Contributor sees the switch disabled
// and a Developer on a protected member sees it disabled for the reason the
// verb would refuse it (w4/725); the row also names the verb's plan gate
// (paid_plan_required) for the toggle's direction, computed by the verb's own
// predicates, so a Free or untiered service — or a paid plan still awaiting
// its deploy — does not offer a switch the click then refuses. update_ip_allow_list reads the same way on
// a web service or static site (can_create, VerbChangeAccessControl, w6/m815),
// so a Contributor reads the role reason and a Developer on a protected member
// reads the admin-only reason before saving; the row also names the verb's
// Scale-plan gate (scale_plan_required) while the saved list does not
// restrict, computed by the verb's own predicates. Persistent disk actions
// (add_disk, update_disk, delete_disk, restore_disk_snapshot; w35/m823) appear
// on disk-eligible service types (web, private, background worker) with
// can_create, and add/delete/restore carry the protected-environment Admin
// gate while update stays open to Developers; their rows also name the plan
// and billing gates the verbs enforce (validateDisk's paid-plan refusal
// before AddDisk's payment gate, the dunning gate UpdateDisk, a restore and
// DeleteDisk's rolling detach meet), so a Free or dunning-held workspace
// reads them disabled instead of ready. Restart reads with the wired verb's guards:
// a cron job has no restart so the row is absent there, a suspended service
// reports suspended (a saved paid plan included, w5/m929), an unmanaged
// service reports unavailable, and otherwise the billing gate; store-off
// (RestartDeploy nil) the verb runs no guards, so the row stays
// unconditioned. Delete reads the same way, with
// Delete's own permission (can_create), on every type, so a Developer on a
// protected member sees Delete disabled before typing its phrase (w4/724).
// Read-only and non-auditing: can_view gates the projection itself; a
// snapshot is never a bearer grant — the verb still runs its own guards at
// dispatch.
//
// The target binds to the ACTING workspace (RequireResourceInActingWorkspace):
// under a named workspace, a service owned elsewhere reads as absent even when
// the caller could reach it there, so a client cannot render workspace A's
// screen from workspace B's resource. A caller who names none gets the
// service's own workspace (core.Base.ScopeActionTarget). Cron actions appear only on a cron_job, and shell
// only on a type that runs instances — an absent action means "does not exist
// for this type", never "forbidden"; so do the maintenance toggle on any type
// but a web service and update_ip_allow_list on any type without a public
// endpoint.
func (s *Service) ActionCapabilities(ctx context.Context, name string) ([]core.ActionDecision, error) {
	ctx, err := s.ScopeActionTarget(ctx, name, s.ServiceWorkspace)
	if err != nil {
		return nil, err
	}
	a, err := s.AuthorizeApp(ctx, core.RelCanView, name)
	if err != nil {
		return nil, err
	}
	if err := s.RequireResourceInActingWorkspace(ctx, a.Labels, core.ErrServiceNotFound); err != nil {
		return nil, err
	}
	// The binding above proved the resource lives in the acting workspace, so
	// its own workspace object IS the acting one — probe it directly rather
	// than re-resolving per relation. Preconditions are computed only for an
	// allowed decision (DecideAction drops them otherwise, and a denied
	// caller's projection must not pay store reads — or leak protection
	// state — for buttons it will never enable), and the billing gate, the
	// protection read and the admin check each run at most once per request
	// however many actions consult them.
	workspace := core.WorkspaceObject(s.WorkspaceOrDefault(ctx))
	keyGrant := s.KeyGrantIntersector(ctx)
	operate := s.CanDecisionOn(ctx, core.RelCanOperate, workspace)
	manageOperate := keyGrant(operate, core.KeyServicesManage)
	billing := sync.OnceValue(func() string { return s.BillingPreconditionFor(ctx, a.Labels[core.LabelTenant]) })
	protected := sync.OnceValues(func() (bool, error) { return s.appProtected(ctx, a) })
	admin := sync.OnceValue(func() error { return s.AuthorizeAppFresh(ctx, core.RelCanManage, a) })
	suspend, isProtected := core.RestrictedDecision("suspend", manageOperate, protected, admin)
	resume, _ := core.RestrictedDecision("resume", manageOperate, protected, admin)
	suspendPre, resumePre := core.LifecyclePreconditions(a.Spec.Suspended, a.UserSuspended(), isProtected, resume, billing)
	if resume.Allowed() && resumePre == "" {
		// The billing holds Resume enforces after dunning, in the same
		// order Resume refuses them (billingSuspension's: Monthly Quota
		// Exceeded first): a service the included bandwidth, the monthly
		// Free instance hours or its high egress suspended reports why, so
		// the button is disabled with the reason instead of failing after
		// the click. So does a Free web service the meter says would spend
		// hours that are already gone (w5/m929), and a meter that cannot be
		// read reads unavailable, as Resume refuses then too.
		if berr := s.requireBandwidthAvailable(ctx, a); berr != nil {
			resumePre = core.PrecondBandwidthExhausted
			if !errors.Is(berr, core.ErrBadRequest) {
				resumePre = core.PrecondUnavailable
			}
		} else if ferr := s.requireFreeHoursAvailable(ctx, a); ferr != nil {
			resumePre = core.PrecondFreeHoursExhausted
			if !errors.Is(ferr, core.ErrBadRequest) {
				resumePre = core.PrecondUnavailable
			}
		} else if s.requireHighEgressLifted(a) != nil {
			resumePre = core.PrecondHighEgress
		} else if core.PaidService(a) {
			resumePre = core.BillingPrecondition(s.RequirePaymentMethod(ctx, a.Labels[core.LabelTenant]))
		}
	}
	create := keyGrant(s.CanDecisionOn(ctx, core.RelCanCreate, workspace), core.KeyServicesManage)
	remove, _ := core.RestrictedDecision("delete", create, protected, admin)
	restartPre := ""
	if manageOperate.Allowed() && s.RestartDeploy != nil {
		// The wired restart (deploys.Restart — what GraphQL restartServer,
		// REST and MCP run) refuses a suspended service, an unmanaged one,
		// a billing-blocked workspace, and a service with no live release;
		// the projection names the first stable block in the usual
		// state-then-dunning order. A saved paid plan exempts no restart: a
		// restart runs the Free release again, and only the deploy that
		// applies the plan lifts a Free plan's hold (w5/m929). The verb
		// reads billing before its live lookup, and so does this switch. A
		// first deploy still in flight has no live row yet (deferRestart
		// also requires one), so both the projection and the verb treat it
		// as no running instance; only a deploy in flight over an existing
		// live release defers the restart behind it. The store-off verb runs no guards, so its row
		// stays unconditioned.
		switch {
		case a.Spec.Suspended:
			restartPre = core.PrecondSuspended
		case a.Labels[core.LabelAppID] == "":
			restartPre = core.PrecondUnavailable
		default:
			if pre := billing(); pre != "" {
				restartPre = pre
			} else {
				restartPre = s.restartReleasePrecondition(ctx, a)
			}
		}
	}
	out := []core.ActionDecision{}
	if a.Spec.Type != appv1alpha1.TypeCronJob {
		// No restart exists for a cron job — the verb refuses it 400 in both
		// modes — so there is no row: absent means "not offered here", as for
		// the shell and the maintenance toggle on the types they do not serve.
		out = append(out, core.DecideAction(core.ActionRestart, manageOperate, restartPre))
	}
	out = append(out,
		core.DecideAction(core.ActionSuspend, suspend, suspendPre),
		core.DecideAction(core.ActionResume, resume, resumePre),
		core.DecideAction(core.ActionDelete, remove, ""),
	)
	typ := effectiveType(a.Spec.Type)
	// A cron job's Shell opens a temporary instance (w6/m1001), so its row
	// follows the same gates; it has no disk.
	if sshTypeHasInstances(typ) || typ == appv1alpha1.TypeCronJob {
		shellBase := keyGrant(s.CanDecisionOn(ctx, core.RelCanViewSensitive, workspace), ShellKeyActions...)
		shell, _ := core.RestrictedDecision("shell", shellBase, protected, admin)
		// The runtime gates CreateShellSession and ResolveSSHSession enforce
		// on top of sshEligible (sshSessionReady), in the same order: a
		// suspended service, a Free or unknown running plan (App.RunningTier,
		// whatever plan is saved for the next deploy), for a cron job the
		// billing gate its temporary instance runs (startCronShell,
		// w38/m1051), and a service whose release never went live each name
		// their blocker, so the shell reads disabled with the reason instead
		// of opening a terminal whose ticket mint then fails. sshAddress keeps
		// advertising the dial string before the first release is live (it
		// names where to connect, not whether one can yet), so the no-release
		// cell is this row's to name.
		shellPre := ""
		if shell.Allowed() {
			switch {
			case a.Spec.Suspended:
				shellPre = core.PrecondSuspended
			case !sshPaidPlan(renderPlanName(a.RunningTier())):
				shellPre = core.PrecondPaidPlanRequired
			default:
				if typ == appv1alpha1.TypeCronJob {
					shellPre = billing()
				}
				if shellPre == "" && (a.Status.ActiveRevision == "" || store.PublicImageRef(a.Status.Image) == "") {
					shellPre = core.PrecondNoRunningInstance
				}
			}
		}
		out = append(out, core.DecideAction(core.ActionShell, shell, shellPre))
	}
	if sshTypeHasInstances(typ) {
		addDisk, _ := core.RestrictedDecision("create", create, protected, admin)
		// The disk verbs' plan and billing gates, in the verbs' order:
		// validateDisk refuses a free saved tier — or a paid plan saved over
		// a release still running free — before AddDisk's payment gate;
		// UpdateDisk's change and a valid restore meet the dunning gate
		// (a grow additionally meets the payment gate, which no row can
		// name without also blocking the rename the verb allows); a
		// detach meets it only where it rolls a release (diskDetachRolls,
		// the rollout gate's own exemptions).
		addPre := ""
		if addDisk.Allowed() {
			switch {
			case !core.PaidPlan(a.Spec.Tier) ||
				(a.RunningTier() != a.Spec.Tier && !core.PaidPlan(a.RunningTier())):
				addPre = core.PrecondPaidPlanRequired
			default:
				addPre = core.BillingPrecondition(s.RequirePlanBilling(ctx, a.Labels[core.LabelTenant], a.Spec.Tier))
			}
		}
		updatePre := ""
		if create.Allowed() {
			updatePre = billing()
		}
		restorePre := ""
		if remove.Allowed() {
			restorePre = billing()
		}
		deletePre := ""
		if remove.Allowed() && diskDetachRolls(a) {
			deletePre = billing()
		}
		out = append(out,
			core.DecideAction(core.ActionAddDisk, addDisk, addPre),
			core.DecideAction(core.ActionUpdateDisk, create, updatePre),
			core.DecideAction(core.ActionDeleteDisk, remove, deletePre),
			core.DecideAction(core.ActionRestoreDiskSnapshot, remove, restorePre),
		)
	}
	if typ == appv1alpha1.TypeWebService {
		toggle, _ := core.RestrictedDecision(core.VerbToggleMaintenanceMode, create, protected, admin)
		togglePre := ""
		if toggle.Allowed() {
			// The verb's plan half, for the payload a toggling client sends
			// (flipped enabled, current URI kept): turning on needs a paid
			// saved plan (validateMaintenanceEligibility) and no paid plan
			// still awaiting its deploy (maintenancePendingPlanError);
			// turning off is never plan-refused. The URI's own validity is
			// the settings form's to judge, not a precondition's.
			current := maintenanceModeView(a.Spec.MaintenanceMode)
			flipped := MaintenanceModeView{Enabled: !current.Enabled, URI: current.URI}
			if maintenancePendingPlanError(a, flipped) != nil ||
				validateMaintenanceEligibility(typ, a.Spec.Tier, &flipped) != nil {
				togglePre = core.PrecondPaidPlanRequired
			}
		}
		out = append(out, core.DecideAction(core.ActionToggleMaintenanceMode, toggle, togglePre))
	}
	if appv1alpha1.TypePubliclyRoutable(typ) {
		accessControl, _ := core.RestrictedDecision(core.VerbChangeAccessControl, create, protected, admin)
		accessPre := ""
		if accessControl.Allowed() && !core.RestrictsServiceInbound(serviceAllowList(a.Spec)) {
			// The verb's plan half, for the restricting save this
			// affordance exists to make: below the Scale workspace plan
			// RequireServiceInboundIPRules refuses it, so the row names
			// scale_plan_required instead of offering a save the click
			// then refuses. A saved list that already restricts stays
			// ready: opening it (the allow-all rule) is accepted on
			// every plan. No plan applying reads ready, as the verb
			// degrades open; a plan that cannot be read names
			// unavailable, as the verb refuses then too.
			plan, ok, err := s.WorkspacePlanOf(ctx, a.Labels[core.LabelTenant])
			switch {
			case err != nil:
				accessPre = core.PrecondUnavailable
			case ok && !core.InboundIPRulesPlan(plan):
				accessPre = core.PrecondScalePlanRequired
			}
		}
		out = append(out, core.DecideAction(core.ActionUpdateIPAllowList, accessControl, accessPre))
	}
	if a.Spec.Type == appv1alpha1.TypeCronJob {
		jobsOperate := keyGrant(operate, core.KeyServicesJobs)
		cronPrecond := func(compute func() string) string {
			if !jobsOperate.Allowed() {
				return ""
			}
			return compute()
		}
		out = append(out,
			core.DecideAction(core.ActionCronRunNow, jobsOperate, cronPrecond(func() string {
				if a.Spec.Suspended { // TriggerCronRun's guard order: suspended, billing, then served release
					return core.PrecondSuspended
				}
				if bill := billing(); bill != "" {
					return bill
				}
				if !releaseServed(a) {
					return core.PrecondNoSuccessfulBuild
				}
				return ""
			})),
			core.DecideAction(core.ActionCronCancelRun, jobsOperate, cronPrecond(func() string {
				if _, ok := pendingCronRun(a, s.Now()); !ok { // CancelCurrentCronRun's scan
					return core.PrecondNoActiveRun
				}
				return ""
			})),
		)
	}
	return out, nil
}
