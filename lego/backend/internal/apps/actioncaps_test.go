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
	"fmt"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func actionByID(t *testing.T, acts []core.ActionDecision, id string) core.ActionDecision {
	t.Helper()
	for _, a := range acts {
		if a.Action == id {
			return a
		}
	}
	t.Fatalf("no %q action in %+v", id, acts)
	return core.ActionDecision{}
}

func hasAction(acts []core.ActionDecision, id string) bool {
	for _, a := range acts {
		if a.Action == id {
			return true
		}
	}
	return false
}

// TestActionCapabilities_SuspendResumeAgreeWithTheVerb (w4/m578): for an Admin
// and a Developer, on a member of a protected and of an unprotected
// environment, the projection's suspend and resume decisions are the verbs'
// own answers. Before w4/m578 the projection decided both on can_operate alone,
// so a Developer on a protected member was offered a Suspend and a Resume the
// verb then refused with 403 (requireUnprotected asks for the Admin role
// there). An Admin keeps the confirmation hint on suspend, and the Developer's
// refusal is named so a client can say only an Admin may.
func TestActionCapabilities_SuspendResumeAgreeWithTheVerb(t *testing.T) {
	roles := []struct {
		name  string
		as    func(*Service)
		admin bool
	}{{"admin", asAdmin, true}, {"developer", asNonAdmin, false}}
	for _, role := range roles {
		for _, protected := range []bool{true, false} {
			for _, action := range []string{core.ActionSuspend, core.ActionResume} {
				t.Run(fmt.Sprintf("%s/%s/protected=%t", role.name, action, protected), func(t *testing.T) {
					status := core.ProtectedStatusUnprotected
					if protected {
						status = core.ProtectedStatusProtected
					}
					rec := &recordingStore{protectedStatus: map[string]string{"srv-1": status}}
					a := managedApp("web", "srv-1")
					a.Spec.Suspended = action == core.ActionResume // the state the verb acts on
					svc, cl := newService(rec, a)
					role.as(svc)
					ctx := ctxAs("user-a")

					acts, err := svc.ActionCapabilities(ctx, "web")
					if err != nil {
						t.Fatalf("ActionCapabilities: %v", err)
					}
					if rec.protectedCalls != 1 {
						t.Errorf("projection read protection %d times, want once for both verbs", rec.protectedCalls)
					}
					got := actionByID(t, acts, action)
					if restart := actionByID(t, acts, core.ActionRestart); restart.Outcome != core.DecisionAllowed {
						t.Errorf("restart is not a restricted verb, got %+v", restart)
					}
					verb := svc.Suspend
					if action == core.ActionResume {
						verb = svc.Resume
					}
					_, verbErr := verb(ctx, "web")

					allowed := got.Outcome == core.DecisionAllowed
					if want := role.admin || !protected; allowed != want || (verbErr == nil) != want {
						t.Fatalf("projection %+v and verb error %v disagree, want allowed=%t for both", got, verbErr, want)
					}
					switch {
					case !allowed:
						if got.Reason != core.ReasonProtectedEnvironmentAdmin || got.Precondition != "" || !errors.Is(verbErr, core.ErrForbidden) {
							t.Errorf("refused %s = %+v (verb %v), want denied/%s with no precondition and ErrForbidden",
								action, got, verbErr, core.ReasonProtectedEnvironmentAdmin)
						}
						if getApp(t, cl, "web").Spec.Suspended != a.Spec.Suspended {
							t.Error("a refused verb must not change the service")
						}
					case action == core.ActionSuspend && protected:
						if got.Precondition != core.PrecondProtectedConfirmation {
							t.Errorf("an Admin's protected suspend = %+v, want the confirmation hint", got)
						}
					default:
						if got.Precondition != "" {
							t.Errorf("%s = %+v, want ready", action, got)
						}
					}
				})
			}
		}
	}
}

// TestActionCapabilities_ShellAgreesWithTheVerb (w4/726): for an Admin and a
// Developer, on a member of a protected and of an unprotected environment, the
// projection's shell decision is CreateShellSession's own answer, so the
// dashboard can show a Developer on a protected member Render's "This action
// is limited to admins." instead of minting a ticket the verb refuses. Before
// w4/726 serverActions had no shell row, and the Shell tab connected first.
func TestActionCapabilities_ShellAgreesWithTheVerb(t *testing.T) {
	roles := []struct {
		name  string
		as    func(*Service)
		admin bool
	}{{"admin", asAdmin, true}, {"developer", asNonAdmin, false}}
	for _, role := range roles {
		for _, protected := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s/protected=%t", role.name, protected), func(t *testing.T) {
				status := core.ProtectedStatusUnprotected
				if protected {
					status = core.ProtectedStatusProtected
				}
				rec := &recordingStore{protectedStatus: map[string]string{"srv-1": status}}
				svc, _ := newService(rec, inProtectedEnvironment(managedApp("web", "srv-1")))
				role.as(svc)
				ctx := ctxAs("user-a")

				acts, err := svc.ActionCapabilities(ctx, "web")
				if err != nil {
					t.Fatalf("ActionCapabilities: %v", err)
				}
				if rec.protectedCalls != 1 {
					t.Errorf("projection read protection %d times, want once for every restricted row", rec.protectedCalls)
				}
				got := actionByID(t, acts, core.ActionShell)
				// The mint stops at the protection guard or, past it, at the
				// gateway this test service does not configure.
				_, verbErr := svc.CreateShellSession(ctx, "web", "")

				want := role.admin || !protected
				if allowed := got.Outcome == core.DecisionAllowed; allowed != want || errors.Is(verbErr, core.ErrForbidden) == want {
					t.Fatalf("projection %+v and verb error %v disagree, want allowed=%t for both", got, verbErr, want)
				}
				if !want && (got.Reason != core.ReasonProtectedEnvironmentAdmin || !adminOnlyRefusal(verbErr)) {
					t.Errorf("refused shell = %+v (verb %v), want denied/%s and PROTECTED_ENVIRONMENT_ADMIN_REQUIRED",
						got, verbErr, core.ReasonProtectedEnvironmentAdmin)
				}
				// A denied caller carries no precondition (leak-free by
				// DecideAction). A permitted caller on this paid but
				// unreleased fixture reads the release gate: sshAddress
				// advertises the dial string before the first release is
				// live, and the capability names the gate the verb would
				// refuse with.
				if want {
					if got.Precondition != core.PrecondNoRunningInstance {
						t.Errorf("shell = %+v, want no_running_instance: the unreleased fixture's mint would 409", got)
					}
				} else if got.Precondition != "" {
					t.Errorf("shell = %+v, want no precondition on a denied row", got)
				}
			})
		}
	}
}

// TestActionCapabilities_MaintenanceToggleAgreesWithTheVerb (w4/725): for an
// Admin and a Developer, on a member of a protected and of an unprotected
// environment, turning maintenance mode on and turning it off, the
// projection's toggle decision is SetMaintenanceMode's own answer. Before
// w4/725 serverActions had no such row, so the Settings switch offered a
// Developer on a protected member a toggle the verb refused with 403 after the
// confirmation.
func TestActionCapabilities_MaintenanceToggleAgreesWithTheVerb(t *testing.T) {
	roles := []struct {
		name  string
		as    func(*Service)
		admin bool
	}{{"admin", asAdmin, true}, {"developer", asNonAdmin, false}}
	for _, role := range roles {
		for _, protected := range []bool{true, false} {
			for _, on := range []bool{true, false} {
				t.Run(fmt.Sprintf("%s/protected=%t/turn on=%t", role.name, protected, on), func(t *testing.T) {
					status := core.ProtectedStatusUnprotected
					if protected {
						status = core.ProtectedStatusProtected
					}
					rec := &recordingStore{protectedStatus: map[string]string{"srv-1": status}}
					a := inProtectedEnvironment(managedApp("web", "srv-1"))
					a.Spec.Type, a.Spec.Tier = appv1alpha1.TypeWebService, "standard"
					if !on {
						a.Spec.MaintenanceMode = &appv1alpha1.MaintenanceModeSpec{Enabled: true}
					}
					svc, _ := newService(rec, a)
					role.as(svc)
					ctx := ctxAs("user-a")

					acts, err := svc.ActionCapabilities(ctx, "web")
					if err != nil {
						t.Fatalf("ActionCapabilities: %v", err)
					}
					if rec.protectedCalls != 1 {
						t.Errorf("projection read protection %d times, want once for every restricted row", rec.protectedCalls)
					}
					got := actionByID(t, acts, core.ActionToggleMaintenanceMode)
					_, verbErr := svc.SetMaintenanceMode(ctx, "web", MaintenanceModeView{Enabled: on})

					want := role.admin || !protected
					if allowed := got.Outcome == core.DecisionAllowed; allowed != want || (verbErr == nil) != want {
						t.Fatalf("projection %+v and verb error %v disagree, want allowed=%t for both", got, verbErr, want)
					}
					if !want && (got.Reason != core.ReasonProtectedEnvironmentAdmin || !adminOnlyRefusal(verbErr)) {
						t.Errorf("refused toggle = %+v (verb %v), want denied/%s and PROTECTED_ENVIRONMENT_ADMIN_REQUIRED",
							got, verbErr, core.ReasonProtectedEnvironmentAdmin)
					}
					if got.Precondition != "" {
						t.Errorf("toggle = %+v, want no precondition: eligibility is the service's plan", got)
					}
				})
			}
		}
	}
}

// TestActionCapabilities_DeleteAgreesWithTheVerb (w4/724): for an Admin and a
// Developer, on a member of a protected and of an unprotected environment, the
// projection's delete decision is Delete's own answer, so the Settings danger
// zone can show a Developer on a protected member Render's "This action is
// limited to admins." before the phrase is typed. Before w4/724 serverActions
// had no delete row, and the dashboard offered a Delete the verb refused with
// 403 after the confirmation.
func TestActionCapabilities_DeleteAgreesWithTheVerb(t *testing.T) {
	roles := []struct {
		name  string
		as    func(*Service)
		admin bool
	}{{"admin", asAdmin, true}, {"developer", asNonAdmin, false}}
	for _, role := range roles {
		for _, protected := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s/protected=%t", role.name, protected), func(t *testing.T) {
				status := core.ProtectedStatusUnprotected
				if protected {
					status = core.ProtectedStatusProtected
				}
				rec := &recordingStore{protectedStatus: map[string]string{"srv-1": status}}
				svc, cl := newService(rec, inProtectedEnvironment(managedApp("web", "srv-1")))
				role.as(svc)
				ctx := ctxAs("user-a")

				acts, err := svc.ActionCapabilities(ctx, "web")
				if err != nil {
					t.Fatalf("ActionCapabilities: %v", err)
				}
				if rec.protectedCalls != 1 {
					t.Errorf("projection read protection %d times, want once for every restricted row", rec.protectedCalls)
				}
				got := actionByID(t, acts, core.ActionDelete)
				verbErr := svc.Delete(ctx, "web")

				want := role.admin || !protected
				if allowed := got.Outcome == core.DecisionAllowed; allowed != want || (verbErr == nil) != want {
					t.Fatalf("projection %+v and verb error %v disagree, want allowed=%t for both", got, verbErr, want)
				}
				if !want {
					if got.Reason != core.ReasonProtectedEnvironmentAdmin || !adminOnlyRefusal(verbErr) {
						t.Errorf("refused delete = %+v (verb %v), want denied/%s and PROTECTED_ENVIRONMENT_ADMIN_REQUIRED",
							got, verbErr, core.ReasonProtectedEnvironmentAdmin)
					}
					getApp(t, cl, "web") // a refused delete leaves the service
				}
				if got.Precondition != "" {
					t.Errorf("delete = %+v, want no precondition", got)
				}
			})
		}
	}
}

// TestActionCapabilities_DeleteOnEveryType: every service type can be
// deleted, so every type projects a delete row.
func TestActionCapabilities_DeleteOnEveryType(t *testing.T) {
	for _, typ := range []string{
		"", appv1alpha1.TypeWebService, appv1alpha1.TypePrivateService, appv1alpha1.TypeBackgroundWorker,
		appv1alpha1.TypeCronJob, appv1alpha1.TypeStaticSite,
	} {
		a := managedApp("svc", "srv-1")
		a.Spec.Type = typ
		svc, _ := newService(&recordingStore{}, a)
		acts, err := svc.ActionCapabilities(context.Background(), "svc")
		if err != nil {
			t.Fatalf("ActionCapabilities(%s): %v", typ, err)
		}
		if !hasAction(acts, core.ActionDelete) {
			t.Errorf("%s projects no delete row: %+v", typ, acts)
		}
	}
}

// TestActionCapabilities_IPAllowListAgreesWithTheVerb (w6/m815): for an Admin
// and a Developer, on a protected and an unprotected web service or static
// site, update_ip_allow_list reads allowed exactly when SetIPAllowList allows
// changing the rules, and denied/protected_environment_admin_required when the
// verb refuses with PROTECTED_ENVIRONMENT_ADMIN_REQUIRED.
func TestActionCapabilities_IPAllowListAgreesWithTheVerb(t *testing.T) {
	roles := []struct {
		name  string
		as    func(*Service)
		admin bool
	}{{"admin", asAdmin, true}, {"developer", asNonAdmin, false}}
	for _, svcType := range []string{appv1alpha1.TypeWebService, appv1alpha1.TypeStaticSite} {
		for _, role := range roles {
			for _, protected := range []bool{true, false} {
				t.Run(fmt.Sprintf("%s/%s/protected=%t", svcType, role.name, protected), func(t *testing.T) {
					status := core.ProtectedStatusUnprotected
					if protected {
						status = core.ProtectedStatusProtected
					}
					rec := &recordingStore{protectedStatus: map[string]string{"srv-1": status}}
					a := inProtectedEnvironment(managedApp("web", "srv-1"))
					a.Spec.Type = svcType
					svc, _ := newService(rec, a)
					role.as(svc)
					ctx := ctxAs("user-a")

					acts, err := svc.ActionCapabilities(ctx, "web")
					if err != nil {
						t.Fatalf("ActionCapabilities: %v", err)
					}
					if rec.protectedCalls != 1 {
						t.Errorf("projection read protection %d times, want once for every restricted row", rec.protectedCalls)
					}
					got := actionByID(t, acts, core.ActionUpdateIPAllowList)
					_, verbErr := svc.SetIPAllowList(ctx, "web", []core.IPAllowListEntry{{CIDRBlock: "198.51.100.0/24", Description: "vpn"}})

					want := role.admin || !protected
					if allowed := got.Outcome == core.DecisionAllowed; allowed != want || (verbErr == nil) != want {
						t.Fatalf("projection %+v and verb error %v disagree, want allowed=%t for both", got, verbErr, want)
					}
					if !want && (got.Reason != core.ReasonProtectedEnvironmentAdmin || !adminOnlyRefusal(verbErr)) {
						t.Errorf("refused update_ip_allow_list = %+v (verb %v), want denied/%s and PROTECTED_ENVIRONMENT_ADMIN_REQUIRED",
							got, verbErr, core.ReasonProtectedEnvironmentAdmin)
					}
					if got.Precondition != "" {
						t.Errorf("update_ip_allow_list = %+v, want no precondition", got)
					}
				})
			}
		}
	}
}

// TestActionCapabilities_IPAllowListOnlyForPubliclyRoutableTypes: the
// update_ip_allow_list row exists exactly for web services and static sites
// (the types with public endpoints); other types omit it.
func TestActionCapabilities_IPAllowListOnlyForPubliclyRoutableTypes(t *testing.T) {
	for _, typ := range []string{
		"", appv1alpha1.TypeWebService, appv1alpha1.TypePrivateService, appv1alpha1.TypeBackgroundWorker,
		appv1alpha1.TypeCronJob, appv1alpha1.TypeStaticSite,
	} {
		a := managedApp("svc", "srv-1")
		a.Spec.Type = typ
		svc, _ := newService(&recordingStore{}, a)
		acts, err := svc.ActionCapabilities(context.Background(), "svc")
		if err != nil {
			t.Fatalf("ActionCapabilities(%s): %v", typ, err)
		}
		if got, want := hasAction(acts, core.ActionUpdateIPAllowList), appv1alpha1.TypePubliclyRoutable(typ); got != want {
			t.Errorf("%s projects update_ip_allow_list = %t, want %t", typ, got, want)
		}
	}
}

// TestActionCapabilities_MaintenanceToggleOnlyOnWebServices: a toggle row
// exists exactly for the type SetMaintenanceMode serves (a web service, and an
// untyped service, which is one); any other type has none, which reads as "not
// offered here".
func TestActionCapabilities_MaintenanceToggleOnlyOnWebServices(t *testing.T) {
	for _, typ := range []string{
		"", appv1alpha1.TypeWebService, appv1alpha1.TypePrivateService, appv1alpha1.TypeBackgroundWorker,
		appv1alpha1.TypeCronJob, appv1alpha1.TypeStaticSite,
	} {
		a := managedApp("svc", "srv-1")
		a.Spec.Type = typ
		svc, _ := newService(&recordingStore{}, a)
		acts, err := svc.ActionCapabilities(context.Background(), "svc")
		if err != nil {
			t.Fatalf("ActionCapabilities(%s): %v", typ, err)
		}
		if got, want := hasAction(acts, core.ActionToggleMaintenanceMode), typ == "" || typ == appv1alpha1.TypeWebService; got != want {
			t.Errorf("%s projects the maintenance toggle = %t, want %t", typ, got, want)
		}
	}
}

// TestActionCapabilities_ShellOnlyForTypesWithInstances: a shell row exists
// exactly for the types CreateShellSession serves (web, private, worker, an
// untyped service, which is a web service, and a cron job, whose Shell opens
// a temporary instance, w6/m1001); a static site has none, which reads as
// "not offered here".
func TestActionCapabilities_ShellOnlyForTypesWithInstances(t *testing.T) {
	for _, typ := range []string{
		"", appv1alpha1.TypeWebService, appv1alpha1.TypePrivateService, appv1alpha1.TypeBackgroundWorker,
		appv1alpha1.TypeCronJob, appv1alpha1.TypeStaticSite,
	} {
		a := managedApp("svc", "srv-1")
		a.Spec.Type = typ
		svc, _ := newService(&recordingStore{}, a)
		acts, err := svc.ActionCapabilities(context.Background(), "svc")
		if err != nil {
			t.Fatalf("ActionCapabilities(%s): %v", typ, err)
		}
		if got, want := hasAction(acts, core.ActionShell), typ != appv1alpha1.TypeStaticSite; got != want {
			t.Errorf("%s projects shell = %t, want %t", typ, got, want)
		}
	}
}

// TestActionCapabilities_ProtectionReadFailureIsUnavailable: when the
// protection lookup fails, suspend, resume, shell, the maintenance toggle and
// delete read as unavailable, never as a role refusal and never as allowed, as
// the verbs fail closed on the same read. Restart does not consult it.
func TestActionCapabilities_ProtectionReadFailureIsUnavailable(t *testing.T) {
	rec := &recordingStore{protectedErr: errors.New("db down")}
	svc, _ := newService(rec, managedApp("web", "srv-1"))
	asNonAdmin(svc)

	acts, err := svc.ActionCapabilities(ctxAs("user-a"), "web")
	if err != nil {
		t.Fatalf("ActionCapabilities: %v", err)
	}
	for _, id := range []string{
		core.ActionSuspend, core.ActionResume, core.ActionShell,
		core.ActionToggleMaintenanceMode, core.ActionUpdateIPAllowList, core.ActionDelete,
		core.ActionAddDisk, core.ActionDeleteDisk, core.ActionRestoreDiskSnapshot,
	} {
		if a := actionByID(t, acts, id); a.Outcome != core.DecisionUnavailable || a.Reason != core.ReasonAuthzUnavailable {
			t.Errorf("%s with a failed protection read = %+v, want unavailable/authz_unavailable", id, a)
		}
	}
	if upd := actionByID(t, acts, core.ActionUpdateDisk); upd.Outcome != core.DecisionAllowed {
		t.Errorf("update_disk = %+v, want allowed (does not depend on protection)", upd)
	}
	if restart := actionByID(t, acts, core.ActionRestart); restart.Outcome != core.DecisionAllowed {
		t.Errorf("restart = %+v, want allowed", restart)
	}
	if _, err := svc.Suspend(ctxAs("user-a"), "web"); err == nil {
		t.Error("Suspend with a failed protection read succeeded; the verb must fail closed")
	}
}

// TestActionCapabilities_CronRowsOnlyForCronJobs: cron actions exist exactly
// for cron_job services (an absent action means "does not exist for this
// type"), a suspended cron reports the suspended precondition for run-now,
// and cancel reports no_active_run when nothing is pending — the same
// predicates TriggerCronRun / CancelCurrentCronRun enforce.
func TestActionCapabilities_CronRowsOnlyForCronJobs(t *testing.T) {
	cron := managedApp("nightly", "srv-2")
	cron.Spec.Type = appv1alpha1.TypeCronJob
	cron.Status.ActiveRevision = "rev-1"
	svc, _ := newService(&recordingStore{}, cron, managedApp("web", "srv-1"))

	acts, err := svc.ActionCapabilities(context.Background(), "nightly")
	if err != nil {
		t.Fatalf("ActionCapabilities(cron): %v", err)
	}
	if run := actionByID(t, acts, core.ActionCronRunNow); run.Precondition != "" {
		t.Fatalf("idle cron run-now precondition = %q, want none", run.Precondition)
	}
	if cancel := actionByID(t, acts, core.ActionCronCancelRun); cancel.Precondition != core.PrecondNoActiveRun {
		t.Fatalf("cancel with no pending run = %+v, want no_active_run", cancel)
	}

	webActs, err := svc.ActionCapabilities(context.Background(), "web")
	if err != nil {
		t.Fatalf("ActionCapabilities(web): %v", err)
	}
	if hasAction(webActs, core.ActionCronRunNow) || hasAction(webActs, core.ActionCronCancelRun) {
		t.Fatalf("a web service must project no cron actions: %+v", webActs)
	}

	// Suspended cron: run-now blocks on state, exactly like TriggerCronRun.
	suspended := managedApp("asleep", "srv-3")
	suspended.Spec.Type = appv1alpha1.TypeCronJob
	suspended.Spec.Suspended = true
	svc2, _ := newService(&recordingStore{}, suspended)
	acts2, err := svc2.ActionCapabilities(context.Background(), "asleep")
	if err != nil {
		t.Fatalf("ActionCapabilities(suspended cron): %v", err)
	}
	if run := actionByID(t, acts2, core.ActionCronRunNow); run.Precondition != core.PrecondSuspended {
		t.Fatalf("suspended cron run-now = %+v, want suspended precondition", run)
	}
}

// TestActionCapabilities_CronRunNowRequiresServedRelease (w22/m845): before a
// cron job's first release has served, cron_run_now projects
// no_successful_build across repo, Build-Source, and image cron jobs, keeping
// permission -> suspended -> billing -> no_successful_build precedence and
// clearing once ActiveRevision is populated.
func TestActionCapabilities_CronRunNowRequiresServedRelease(t *testing.T) {
	sources := []struct {
		name string
		edit func(*appv1alpha1.App)
	}{
		{"repo", func(a *appv1alpha1.App) { a.Spec.Image = ""; a.Spec.Repo = "https://github.com/example/cron" }},
		{"build_source", func(a *appv1alpha1.App) {
			a.Spec.Image = ""
			a.Spec.BuildSource = &appv1alpha1.BuildSourceLink{Name: "carrier"}
		}},
		{"image", func(a *appv1alpha1.App) { a.Spec.Image = "docker.io/library/busybox:1.36" }},
	}

	for _, tc := range sources {
		t.Run(tc.name, func(t *testing.T) {
			app := managedApp("nightly", "srv-2")
			app.Labels[core.LabelTenant] = "tea-billing"
			app.Spec.Type = appv1alpha1.TypeCronJob
			app.Spec.Schedule = "*/5 * * * *"
			tc.edit(app)
			svc, cl := newService(&recordingStore{}, app)
			svc.Workspace = fakeWorkspace{"developer-1": "tea-billing", "viewer": "tea-billing"}
			ctx := ctxAs("developer-1")

			acts, err := svc.ActionCapabilities(ctx, "nightly")
			if err != nil {
				t.Fatalf("ActionCapabilities: %v", err)
			}
			if run := actionByID(t, acts, core.ActionCronRunNow); run.Outcome != core.DecisionAllowed || run.Precondition != core.PrecondNoSuccessfulBuild {
				t.Fatalf("unserved %s cron_run_now = %+v, want allowed/%s", tc.name, run, core.PrecondNoSuccessfulBuild)
			}

			// Billing beats no_successful_build, matching TriggerCronRun.
			svc.Billing = &cronBillingGate{err: core.ErrBillingEnforced}
			acts, err = svc.ActionCapabilities(ctx, "nightly")
			if err != nil {
				t.Fatalf("ActionCapabilities(billing): %v", err)
			}
			if run := actionByID(t, acts, core.ActionCronRunNow); run.Precondition != core.PrecondBillingBlocked {
				t.Fatalf("billing+unserved cron_run_now = %+v, want %s", run, core.PrecondBillingBlocked)
			}
			svc.Billing = nil

			// Denied caller receives no precondition (no state leak).
			svc.Base.Authz = &relationChecker{allow: map[string]bool{core.RelCanView: true}}
			acts, err = svc.ActionCapabilities(ctxAs("viewer"), "nightly")
			if err != nil {
				t.Fatalf("ActionCapabilities(viewer): %v", err)
			}
			if run := actionByID(t, acts, core.ActionCronRunNow); run.Outcome != core.DecisionDenied || run.Precondition != "" {
				t.Fatalf("viewer cron_run_now = %+v, want denied with empty precondition", run)
			}
			svc.Base.Authz = nil

			// Once served, precondition clears.
			served := getApp(t, cl, "nightly")
			served.Status.ActiveRevision = "rev-1"
			if err := cl.Update(context.Background(), served); err != nil {
				t.Fatal(err)
			}
			acts, err = svc.ActionCapabilities(ctx, "nightly")
			if err != nil {
				t.Fatalf("ActionCapabilities(served): %v", err)
			}
			if run := actionByID(t, acts, core.ActionCronRunNow); run.Outcome != core.DecisionAllowed || run.Precondition != "" {
				t.Fatalf("served %s cron_run_now = %+v, want allowed/ready", tc.name, run)
			}
		})
	}
}

// TestActionCapabilities_ViewerDeniedWithoutPreconditionLeak: a viewer gets
// denied/insufficient_permission for every operate action — with NO
// precondition attached, since readiness detail on a forbidden action is
// mildly disclosive (the protected status here would otherwise leak).
func TestActionCapabilities_ViewerDeniedWithoutPreconditionLeak(t *testing.T) {
	rec := &recordingStore{protectedStatus: map[string]string{"srv-1": "protected"}}
	svc, _ := newService(rec, managedApp("web", "srv-1"))
	checker := &relationChecker{allow: map[string]bool{core.RelCanView: true}}
	svc.Base.Authz = checker
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "viewer-1", Method: "session"})

	acts, err := svc.ActionCapabilities(ctx, "web")
	if err != nil {
		t.Fatalf("ActionCapabilities: %v", err)
	}
	// Shell opens with can_view_sensitive and delete with can_create, which a
	// Viewer lacks too.
	for _, id := range []string{
		core.ActionRestart, core.ActionSuspend, core.ActionResume, core.ActionShell,
		core.ActionToggleMaintenanceMode, core.ActionUpdateIPAllowList, core.ActionDelete,
		core.ActionAddDisk, core.ActionUpdateDisk, core.ActionDeleteDisk, core.ActionRestoreDiskSnapshot,
	} {
		a := actionByID(t, acts, id)
		if a.Outcome != core.DecisionDenied || a.Reason != core.ReasonInsufficientPermission {
			t.Errorf("viewer %s = %+v, want denied/insufficient_permission", id, a)
		}
		if a.Precondition != "" {
			t.Errorf("denied %s leaked precondition %q", id, a.Precondition)
		}
	}
	// Nor does it read protection or ask the admin check: a viewer pays no
	// guard read for buttons it will never enable (w4/m578).
	if rec.protectedCalls != 0 {
		t.Errorf("viewer projection read protection %d times, want none", rec.protectedCalls)
	}
	for _, relation := range checker.asked {
		if relation == core.RelCanManage {
			t.Errorf("viewer projection asked can_manage: %v", checker.asked)
		}
	}
}

// TestActionCapabilities_IssuesNoWrites: the projection is a pure read — no
// CR patch, no store mutation, no confirmation arming.
func TestActionCapabilities_IssuesNoWrites(t *testing.T) {
	rec := &recordingStore{protectedStatus: map[string]string{"srv-1": "protected"}}
	svc, cl := newService(rec, managedApp("web", "srv-1"))
	before := getApp(t, cl, "web").ResourceVersion
	if _, err := svc.ActionCapabilities(context.Background(), "web"); err != nil {
		t.Fatalf("ActionCapabilities: %v", err)
	}
	if after := getApp(t, cl, "web").ResourceVersion; after != before {
		t.Fatalf("projection mutated the CR (resourceVersion %s -> %s)", before, after)
	}
}

// TestActionCapabilities_ForeignWorkspaceResourceReadsAbsent (w6/m136/t003):
// a resource owned by another workspace reads as absent in the acting one —
// the projection answers about "this resource HERE", never about elsewhere.
// This caller has no identity, so no membership can route it; the member who
// names no workspace is TestActionCapabilitiesGraphQLWorkspaceSelection's.
func TestActionCapabilities_ForeignWorkspaceResourceReadsAbsent(t *testing.T) {
	a := managedApp("web", "srv-1")
	a.Labels[core.LabelTenant] = "tea-elsewhere"
	svc, _ := newService(&recordingStore{}, a)

	if _, err := svc.ActionCapabilities(context.Background(), "web"); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("foreign-workspace resource = %v, want ErrNotFound", err)
	}
}

// TestActionCapabilities_SuspendResumeReadTheResourceState is w4/132: the two
// lifecycle decisions used to compute protection and billing only, so they read
// `allowed` in every state — live, three readings across three distinct states
// produced byte-identical output, while `resumeService` on a running service
// and `suspendService` on a suspended one were both accepted no-ops. A
// projection whose whole job is to say which buttons do something must not
// enable one that does nothing.
func TestActionCapabilities_SuspendResumeReadTheResourceState(t *testing.T) {
	t.Run("running", func(t *testing.T) {
		svc, _ := newService(&recordingStore{}, managedApp("web", "srv-1"))
		acts, err := svc.ActionCapabilities(context.Background(), "web")
		if err != nil {
			t.Fatalf("ActionCapabilities: %v", err)
		}
		// Suspend is the verb that does something here, so it stays ready.
		if s := actionByID(t, acts, core.ActionSuspend); s.Precondition != "" {
			t.Errorf("running suspend precondition = %q, want none", s.Precondition)
		}
		if r := actionByID(t, acts, core.ActionResume); r.Precondition != core.PrecondNotSuspended {
			t.Errorf("running resume = %+v, want the not_suspended precondition", r)
		}
	})

	t.Run("suspended", func(t *testing.T) {
		asleep := managedApp("web", "srv-1")
		asleep.Spec.Suspended = true
		svc, _ := newService(&recordingStore{}, asleep)
		acts, err := svc.ActionCapabilities(context.Background(), "web")
		if err != nil {
			t.Fatalf("ActionCapabilities: %v", err)
		}
		if s := actionByID(t, acts, core.ActionSuspend); s.Precondition != core.PrecondSuspended {
			t.Errorf("suspended suspend = %+v, want the suspended precondition", s)
		}
		if r := actionByID(t, acts, core.ActionResume); r.Precondition != "" {
			t.Errorf("suspended resume precondition = %q, want none", r.Precondition)
		}
	})

	// State is checked before protection, the order the cron branch documents
	// and the verbs themselves take: a service its user suspended cannot be
	// suspended again whatever protection answers, so reporting a confirmation
	// phrase for it would demand a phrase for a call that would no-op anyway.
	t.Run("suspended and protected reports state, not the phrase", func(t *testing.T) {
		asleep := managedApp("web", "srv-1")
		asleep.Spec.Suspended = true
		rec := &recordingStore{protectedStatus: map[string]string{"srv-1": "protected"}}
		svc, _ := newService(rec, asleep)
		acts, err := svc.ActionCapabilities(context.Background(), "web")
		if err != nil {
			t.Fatalf("ActionCapabilities: %v", err)
		}
		if s := actionByID(t, acts, core.ActionSuspend); s.Precondition != core.PrecondSuspended {
			t.Errorf("suspended+protected suspend = %+v, want the suspended precondition", s)
		}
	})
}

// TestActionCapabilities_AContributorTogglesNoMaintenanceMode (w9/m619):
// maintenance mode is a service setting, which Render's Contributor cannot
// modify, so a Contributor's projection reads toggle_maintenance_mode denied,
// as the verb refuses it, while the runtime actions (restart, suspend, resume
// and a cron job's run and cancel) stay allowed.
func TestActionCapabilities_AContributorTogglesNoMaintenanceMode(t *testing.T) {
	contributor := map[string]bool{core.RelCanView: true, core.RelCanViewLogs: true, core.RelCanOperate: true}
	web := managedApp("web", "srv-1")
	web.Spec.Type, web.Spec.Tier = appv1alpha1.TypeWebService, "standard"
	cron := managedApp("job", "srv-2")
	cron.Spec.Type, cron.Spec.Tier, cron.Spec.Schedule = appv1alpha1.TypeCronJob, "starter", "0 * * * *"
	svc, _ := newService(&recordingStore{}, web, cron)
	svc.Base.Authz = &relationChecker{allow: contributor}
	ctx := ctxAs("contributor-1")

	acts, err := svc.ActionCapabilities(ctx, "web")
	if err != nil {
		t.Fatalf("ActionCapabilities: %v", err)
	}
	if a := actionByID(t, acts, core.ActionToggleMaintenanceMode); a.Outcome != core.DecisionDenied || a.Reason != core.ReasonInsufficientPermission {
		t.Errorf("a Contributor's toggle_maintenance_mode = %+v, want denied/insufficient_permission", a)
	}
	if _, err := svc.SetMaintenanceMode(ctx, "web", MaintenanceModeView{Enabled: true}); !errors.Is(err, core.ErrForbidden) {
		t.Errorf("a Contributor's SetMaintenanceMode = %v, want ErrForbidden as the projection says", err)
	}
	for _, id := range []string{core.ActionRestart, core.ActionSuspend, core.ActionResume} {
		if a := actionByID(t, acts, id); a.Outcome != core.DecisionAllowed {
			t.Errorf("a Contributor's %s = %+v, want allowed", id, a)
		}
	}
	cronActs, err := svc.ActionCapabilities(ctx, "job")
	if err != nil {
		t.Fatalf("ActionCapabilities(cron): %v", err)
	}
	for _, id := range []string{core.ActionCronRunNow, core.ActionCronCancelRun} {
		if a := actionByID(t, cronActs, id); a.Outcome != core.DecisionAllowed {
			t.Errorf("a Contributor's %s = %+v, want allowed", id, a)
		}
	}
}

// TestActionCapabilities_ResumeNamesAllowanceSuspension: a suspended service
// the monthly Free instance hours or the included bandwidth holds projects the
// allowance gate Resume enforces, in the verb's order, so the button is
// disabled with the reason instead of failing after the click. The projection
// and the verb agree in every cell below.
func TestActionCapabilities_ResumeNamesAllowanceSuspension(t *testing.T) {
	month := FreeHoursMonth(time.Now())
	ctx := ctxAs("developer-1")

	suspended := func(annotate map[string]string, servedTier string) *appv1alpha1.App {
		a := managedApp("web", "srv-1")
		a.Spec.Type, a.Spec.Tier = appv1alpha1.TypeWebService, "free"
		a.Spec.Suspended = true
		a.Annotations = annotate
		a.Status.ServedTier = servedTier
		return a
	}

	resumeDecision := func(t *testing.T, svc *Service) core.ActionDecision {
		t.Helper()
		acts, err := svc.ActionCapabilities(ctx, "web")
		if err != nil {
			t.Fatalf("ActionCapabilities: %v", err)
		}
		return actionByID(t, acts, core.ActionResume)
	}

	t.Run("free hours this month", func(t *testing.T) {
		svc, _ := newService(&recordingStore{}, suspended(map[string]string{core.AnnotFreeHoursSuspended: month}, ""))
		asNonAdmin(svc)
		if got := resumeDecision(t, svc); got.Outcome != core.DecisionAllowed || got.Precondition != core.PrecondFreeHoursExhausted {
			t.Fatalf("resume = %+v, want allowed/free_hours_exhausted", got)
		}
		var coded *core.CodedError
		if _, err := svc.Resume(ctx, "web"); !errors.As(err, &coded) || coded.Code != FreeHoursErrorCode {
			t.Fatalf("Resume = %v, want %s as the projection says", err, FreeHoursErrorCode)
		}
	})

	t.Run("bandwidth without a payment method", func(t *testing.T) {
		svc, _ := newService(&recordingStore{}, suspended(map[string]string{core.AnnotBandwidthSuspended: month}, ""))
		asNonAdmin(svc)
		svc.Payment = &rejectingPaymentGate{}
		if got := resumeDecision(t, svc); got.Outcome != core.DecisionAllowed || got.Precondition != core.PrecondBandwidthExhausted {
			t.Fatalf("resume = %+v, want allowed/bandwidth_exhausted", got)
		}
		var coded *core.CodedError
		if _, err := svc.Resume(ctx, "web"); !errors.As(err, &coded) || coded.Code != BandwidthErrorCode {
			t.Fatalf("Resume = %v, want %s as the projection says", err, BandwidthErrorCode)
		}
	})

	// Both allowances spent this month: every surface names the same first
	// cause — Render's banner order (billingSuspension: Monthly Quota
	// Exceeded first), so the banner, this projection and the verb's refusal
	// agree on what blocks the resume.
	t.Run("bandwidth and free hours this month", func(t *testing.T) {
		svc, _ := newService(&recordingStore{}, suspended(map[string]string{
			core.AnnotBandwidthSuspended: month,
			core.AnnotFreeHoursSuspended: month,
		}, ""))
		asNonAdmin(svc)
		svc.Payment = &rejectingPaymentGate{}
		v, err := svc.Get(ctx, "web")
		if err != nil || v.BillingSuspension != BillingSuspensionBandwidth {
			t.Fatalf("view = %+v err=%v, want billingSuspension %s", v, err, BillingSuspensionBandwidth)
		}
		if got := resumeDecision(t, svc); got.Outcome != core.DecisionAllowed || got.Precondition != core.PrecondBandwidthExhausted {
			t.Fatalf("resume = %+v, want allowed/bandwidth_exhausted", got)
		}
		var coded *core.CodedError
		if _, err := svc.Resume(ctx, "web"); !errors.As(err, &coded) || coded.Code != BandwidthErrorCode {
			t.Fatalf("Resume = %v, want %s as the projection says", err, BandwidthErrorCode)
		}
	})

	t.Run("bandwidth with a payment method", func(t *testing.T) {
		svc, _ := newService(&recordingStore{}, suspended(map[string]string{core.AnnotBandwidthSuspended: month}, ""))
		asNonAdmin(svc)
		svc.Payment = &acceptingPaymentGate{}
		if got := resumeDecision(t, svc); got.Outcome != core.DecisionAllowed || got.Precondition != "" {
			t.Fatalf("resume = %+v, want ready", got)
		}
		if _, err := svc.Resume(ctx, "web"); err != nil {
			t.Fatalf("Resume with a card = %v, want success as the projection says", err)
		}
	})

	t.Run("paid running tier", func(t *testing.T) {
		svc, _ := newService(&recordingStore{}, suspended(map[string]string{core.AnnotFreeHoursSuspended: month}, "starter"))
		asNonAdmin(svc)
		if got := resumeDecision(t, svc); got.Outcome != core.DecisionAllowed || got.Precondition != "" {
			t.Fatalf("resume = %+v, want ready", got)
		}
		if _, err := svc.Resume(ctx, "web"); err != nil {
			t.Fatalf("Resume on a paid tier = %v, want success as the projection says", err)
		}
	})

	t.Run("stale month", func(t *testing.T) {
		svc, _ := newService(&recordingStore{}, suspended(map[string]string{
			core.AnnotFreeHoursSuspended: "2020-01",
			core.AnnotBandwidthSuspended: "2020-01",
		}, ""))
		asNonAdmin(svc)
		svc.Payment = &rejectingPaymentGate{}
		if got := resumeDecision(t, svc); got.Outcome != core.DecisionAllowed || got.Precondition != "" {
			t.Fatalf("resume = %+v, want ready", got)
		}
		if _, err := svc.Resume(ctx, "web"); err != nil {
			t.Fatalf("Resume of a stale suspension = %v, want success as the projection says", err)
		}
	})

	// w5/m777: a Free web service's high egress holds until it runs a paid
	// plan, whatever the month.
	t.Run("high egress on Free", func(t *testing.T) {
		svc, _ := newService(&recordingStore{}, suspended(map[string]string{core.AnnotHighEgressSuspended: "2020-01-01T00:00:00Z"}, ""))
		asNonAdmin(svc)
		if got := resumeDecision(t, svc); got.Outcome != core.DecisionAllowed || got.Precondition != core.PrecondHighEgress {
			t.Fatalf("resume = %+v, want allowed/high_egress", got)
		}
		var coded *core.CodedError
		if _, err := svc.Resume(ctx, "web"); !errors.As(err, &coded) || coded.Code != HighEgressErrorCode {
			t.Fatalf("Resume = %v, want %s as the projection says", err, HighEgressErrorCode)
		}
	})

	t.Run("high egress on a paid running tier", func(t *testing.T) {
		svc, _ := newService(&recordingStore{}, suspended(map[string]string{core.AnnotHighEgressSuspended: "2026-12-05T00:00:00Z"}, "starter"))
		asNonAdmin(svc)
		if got := resumeDecision(t, svc); got.Outcome != core.DecisionAllowed || got.Precondition != "" {
			t.Fatalf("resume = %+v, want ready", got)
		}
		if _, err := svc.Resume(ctx, "web"); err != nil {
			t.Fatalf("Resume on a paid tier = %v, want success as the projection says", err)
		}
	})

	t.Run("failed billing read", func(t *testing.T) {
		svc, _ := newService(&recordingStore{}, suspended(map[string]string{core.AnnotBandwidthSuspended: month}, ""))
		asNonAdmin(svc)
		svc.Payment = erroringPaymentGate{}
		if got := resumeDecision(t, svc); got.Outcome != core.DecisionAllowed || got.Precondition != core.PrecondUnavailable {
			t.Fatalf("resume = %+v, want allowed/unavailable", got)
		}
		if _, err := svc.Resume(ctx, "web"); !errors.Is(err, core.ErrBillingUnavailable) {
			t.Fatalf("Resume on a failed billing read = %v, want ErrBillingUnavailable", err)
		}
	})
}

// TestActionCapabilities_DiskActionsAgreeWithTheVerbs (w35/m823): across
// Admin, Developer, Contributor, Viewer, and Billing roles in both protected
// and unprotected environments, serverActions' add_disk, update_disk,
// delete_disk, and restore_disk_snapshot rows match the exact rules enforced
// by AddDisk, UpdateDisk, DeleteDisk, and RestoreDiskSnapshot.
func TestActionCapabilities_DiskActionsAgreeWithTheVerbs(t *testing.T) {
	roles := []struct {
		name      string
		authz     core.Checker
		canCreate bool
		isAdmin   bool
	}{
		{"admin", allowAllRelations{}, true, true},
		{"developer", denyWorkspaceManage{}, true, false},
		{"contributor", &relationChecker{allow: map[string]bool{core.RelCanView: true, core.RelCanOperate: true}}, false, false},
		{"viewer", &relationChecker{allow: map[string]bool{core.RelCanView: true}}, false, false},
		{"billing", &relationChecker{allow: map[string]bool{core.RelCanView: true, core.RelCanViewBilling: true}}, false, false},
	}
	for _, role := range roles {
		for _, protected := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s/protected=%t", role.name, protected), func(t *testing.T) {
				status := core.ProtectedStatusUnprotected
				if protected {
					status = core.ProtectedStatusProtected
				}
				app := inProtectedEnvironment(diskEligibleApp("web"))
				svc, _, st := newDiskService(app)
				st.protectedStatus = map[string]string{"srv-web": status}
				svc.Workspace = fakeWorkspace{"user-a": "tea-disks"}
				svc.DiskSnapshots = &fakeSnapshotLister{objects: []DiskSnapshotObject{snapshotObject(1)}}
				svc.SnapshotSecret = snapshotSecret
				svc.Authz = role.authz
				ctx := ctxAs("user-a")

				acts, err := svc.ActionCapabilities(ctx, "web")
				if err != nil {
					t.Fatalf("ActionCapabilities: %v", err)
				}
				// Protection is read at most once (and zero times for non-creators/non-operators).
				if role.canCreate && st.protectedCalls != 1 {
					t.Errorf("protectedCalls = %d, want 1", st.protectedCalls)
				}

				for _, tc := range []struct {
					action     string
					restricted bool
				}{
					{core.ActionAddDisk, true},
					{core.ActionUpdateDisk, false},
					{core.ActionDeleteDisk, true},
					{core.ActionRestoreDiskSnapshot, true},
				} {
					got := actionByID(t, acts, tc.action)
					wantAllowed := role.canCreate && (!tc.restricted || !protected || role.isAdmin)
					if (got.Outcome == core.DecisionAllowed) != wantAllowed {
						t.Errorf("%s = %+v, want allowed=%t", tc.action, got, wantAllowed)
					}
					if !wantAllowed {
						wantReason := core.ReasonInsufficientPermission
						if role.canCreate && tc.restricted && protected && !role.isAdmin {
							wantReason = core.ReasonProtectedEnvironmentAdmin
						}
						if got.Outcome != core.DecisionDenied || got.Reason != wantReason || got.Precondition != "" {
							t.Errorf("%s = %+v, want denied/%s without precondition", tc.action, got, wantReason)
						}
					} else if got.Precondition != "" {
						t.Errorf("%s = %+v, want empty precondition", tc.action, got)
					}
				}
			})
		}
	}
}

// TestActionCapabilities_DiskActionsOnlyForDiskEligibleTypes: disk actions
// exist for web_service, private_service, and background_worker (plus untyped,
// which defaults to web_service), and are omitted for cron_job and static_site.
func TestActionCapabilities_DiskActionsOnlyForDiskEligibleTypes(t *testing.T) {
	diskActions := []string{
		core.ActionAddDisk, core.ActionUpdateDisk,
		core.ActionDeleteDisk, core.ActionRestoreDiskSnapshot,
	}
	for _, typ := range []string{
		"", appv1alpha1.TypeWebService, appv1alpha1.TypePrivateService, appv1alpha1.TypeBackgroundWorker,
		appv1alpha1.TypeCronJob, appv1alpha1.TypeStaticSite,
	} {
		a := managedApp("svc", "srv-1")
		a.Spec.Type = typ
		svc, _ := newService(&recordingStore{}, a)
		acts, err := svc.ActionCapabilities(context.Background(), "svc")
		if err != nil {
			t.Fatalf("ActionCapabilities(%s): %v", typ, err)
		}
		want := typ != appv1alpha1.TypeCronJob && typ != appv1alpha1.TypeStaticSite
		for _, id := range diskActions {
			if got := hasAction(acts, id); got != want {
				t.Errorf("%s projects %s = %t, want %t", typ, id, got, want)
			}
		}
	}
}
