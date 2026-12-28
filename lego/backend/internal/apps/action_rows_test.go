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
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// serviceCase is one service, its caller and its workspace.
type serviceCase struct {
	svc         *Service
	ctx         context.Context
	app         *appv1alpha1.App // as it stands before the verb
	diskID      string
	snapshotKey string
}

// serviceVerbs is the real verb behind each action, called as its control
// calls it.
var serviceVerbs = map[string]func(serviceCase) error{
	core.ActionRestart: func(serviceCase) error {
		return coretest.NotCompared("a restart is deploys.Service.Restart (RestartDeploy): internal/api compares it")
	},
	core.ActionSuspend: func(c serviceCase) error { _, err := c.svc.Suspend(c.ctx, "web"); return err },
	core.ActionResume:  func(c serviceCase) error { _, err := c.svc.Resume(c.ctx, "web"); return err },
	core.ActionDelete:  func(c serviceCase) error { return c.svc.Delete(c.ctx, "web") },
	core.ActionShell: func(c serviceCase) error {
		if c.app.Spec.Type == appv1alpha1.TypeCronJob {
			return coretest.NotCompared("a cron job's shell ends in jobs (Service.CronShellStarter): internal/api compares it")
		}
		_, err := c.svc.CreateShellSession(c.ctx, "web", "", nil)
		return err
	},
	core.ActionToggleMaintenanceMode: func(c serviceCase) error {
		current := maintenanceModeView(c.app.Spec.MaintenanceMode)
		_, err := c.svc.SetMaintenanceMode(c.ctx, "web", MaintenanceModeView{Enabled: !current.Enabled, URI: current.URI})
		return err
	},
	// The save the control exists to make: restrict an open list, and open
	// one that already restricts.
	core.ActionUpdateIPAllowList: func(c serviceCase) error {
		entries := []core.IPAllowListEntry{{CIDRBlock: "203.0.113.0/24", Description: "vpn"}}
		if core.RestrictsServiceInbound(serviceAllowList(c.app.Spec)) {
			entries = core.UnrestrictedAllowList()
		}
		_, err := c.svc.SetIPAllowList(c.ctx, "web", entries)
		return err
	},
	core.ActionAddDisk: func(c serviceCase) error {
		_, err := c.svc.AddDisk(c.ctx, "web", "data", "/var/data", 10)
		return err
	},
	core.ActionUpdateDisk: onDisk(func(c serviceCase) error {
		_, err := c.svc.UpdateDisk(c.ctx, c.diskID, strPtr("renamed"), nil, nil)
		return err
	}),
	core.ActionDeleteDisk: onDisk(func(c serviceCase) error {
		_, err := c.svc.DeleteDisk(c.ctx, c.diskID)
		return err
	}),
	core.ActionRestoreDiskSnapshot: onDisk(func(c serviceCase) error {
		_, err := c.svc.RestoreDiskSnapshot(c.ctx, c.diskID, c.snapshotKey, "")
		return err
	}),
	core.ActionCronRunNow:    func(c serviceCase) error { _, _, err := c.svc.TriggerCronRun(c.ctx, "web", true); return err },
	core.ActionCronCancelRun: func(c serviceCase) error { _, err := c.svc.CancelCurrentCronRun(c.ctx, "web"); return err },
}

// onDisk is a verb that names a disk by its id, which a service without one
// has not got: no client has a control to show there.
func onDisk(verb func(serviceCase) error) func(serviceCase) error {
	return func(c serviceCase) error {
		if c.diskID == "" {
			return coretest.NotCompared("the service has no disk to name")
		}
		return verb(c)
	}
}

// serviceState is a state worth telling apart, on each of types. A state
// starts from a running, paid, released service whose caller is an Admin.
type serviceState struct {
	name  string
	types []string
	app   func(*appv1alpha1.App)
	svc   func(*Service, *recordingStore)
	ctx   context.Context
	disk  bool // it has a disk, with a snapshot
	// restoring starts a restore of that snapshot first.
	restoring bool
}

func newServiceCase(t *testing.T, typ string, st serviceState) serviceCase {
	t.Helper()
	const workspace = "tea-disks"
	a := inProtectedEnvironment(diskEligibleApp("web"))
	a.Spec.Type = typ
	a.Status.ActiveRevision, a.Status.Image = "rev-2", "example/web:v2"
	a.Status.ServedTier = a.Spec.Tier
	if typ == appv1alpha1.TypeCronJob {
		a.Spec.Schedule = "0 * * * *"
	}
	if st.disk {
		a.Spec.Disk = &appv1alpha1.DiskSpec{Name: "data", MountPath: "/var/data", SizeGB: 10}
	}
	if st.app != nil {
		st.app(a)
	}
	svc, cl, rec := newDiskService(a)
	rec.protectedStatus = map[string]string{"srv-web": core.ProtectedStatusUnprotected}
	svc.Workspace = fakeWorkspace{"user-a": workspace}
	svc.ShellTicketSecret, svc.ShellWSURL = []byte("test-shell-ticket-secret-32bytes!"), "wss://ssh.bex.co/shell"
	svc.DiskSnapshots = &fakeSnapshotLister{objects: []DiskSnapshotObject{snapshotObject(1)}}
	svc.SnapshotSecret = snapshotSecret
	asAdmin(svc)
	c := serviceCase{svc: svc, ctx: ctxAs("user-a")}
	if st.disk {
		disk, err := rec.CreateDisk(c.ctx, workspace, "srv-web", "data", "/var/data", 10)
		if err != nil {
			t.Fatal(err)
		}
		snapshots, err := svc.ListDiskSnapshots(c.ctx, disk.ID)
		if err != nil || len(snapshots) != 1 {
			t.Fatalf("ListDiskSnapshots = %+v, %v; want the one snapshot", snapshots, err)
		}
		c.diskID, c.snapshotKey = disk.ID, snapshots[0].SnapshotKey
	}
	if st.restoring {
		if _, err := svc.RestoreDiskSnapshot(c.ctx, c.diskID, c.snapshotKey, ""); err != nil {
			t.Fatal(err)
		}
	}
	if st.svc != nil {
		st.svc(svc, rec)
	}
	if st.ctx != nil {
		c.ctx = st.ctx
	}
	c.app = getApp(t, cl, "web")
	return c
}

func annotate(a *appv1alpha1.App, key, value string) {
	if a.Annotations == nil {
		a.Annotations = map[string]string{}
	}
	a.Annotations[key] = value
}

// heldBy suspends a service under one holder's mark.
func heldBy(annotation string) func(*appv1alpha1.App) {
	value := "2026-12-01T00:00:00Z"
	if annotation == core.AnnotFreeHoursSuspended || annotation == core.AnnotBandwidthSuspended {
		value = FreeHoursMonth(time.Now())
	}
	return func(a *appv1alpha1.App) {
		a.Spec.Suspended = true
		annotate(a, annotation, value)
	}
}

func plans(saved, running string) func(*appv1alpha1.App) {
	return func(a *appv1alpha1.App) { a.Spec.Tier, a.Status.ServedTier = saved, running }
}

// clearTier takes the plan off a stored service: the fake cluster gives one
// created without a plan the default.
func clearTier(svc *Service, name string) {
	ctx := context.Background()
	var a appv1alpha1.App
	if err := svc.Client.Get(ctx, client.ObjectKey{Namespace: svc.Namespace, Name: name}, &a); err != nil {
		panic(err)
	}
	a.Spec.Tier, a.Status.ServedTier = "", ""
	if err := svc.Client.Update(ctx, &a); err != nil {
		panic(err)
	}
}

func neverReleased(a *appv1alpha1.App) { a.Status.ActiveRevision, a.Status.Image = "", "" }

func billingEnforced(svc *Service, _ *recordingStore) {
	svc.Billing = &enforcingBillingGate{enforced: "tea-disks"}
}

func noPaymentMethod(svc *Service, _ *recordingStore) { svc.Payment = &rejectingPaymentGate{} }

func protectedFor(authz core.Checker) func(*Service, *recordingStore) {
	return func(svc *Service, rec *recordingStore) {
		rec.protectedStatus["srv-web"] = core.ProtectedStatusProtected
		svc.Authz = authz
	}
}

func callerWith(relations ...string) core.Checker {
	allow := map[string]bool{}
	for _, relation := range relations {
		allow[relation] = true
	}
	return &relationChecker{allow: allow}
}

func onWorkspacePlan(plan string, err error) func(*Service, *recordingStore) {
	return func(svc *Service, _ *recordingStore) {
		svc.Plans = core.WorkspacePlanFunc(func(context.Context, string) (string, error) { return plan, err })
	}
}

var (
	allServiceTypes = []string{appv1alpha1.TypeWebService, appv1alpha1.TypePrivateService,
		appv1alpha1.TypeBackgroundWorker, appv1alpha1.TypeStaticSite, appv1alpha1.TypeCronJob}
	contributor = callerWith(core.RelCanView, core.RelCanViewLogs, core.RelCanOperate)
	viewer      = callerWith(core.RelCanView)
)

func serviceStates() []serviceState {
	web, cron := []string{appv1alpha1.TypeWebService}, []string{appv1alpha1.TypeCronJob}
	webAndCron := []string{appv1alpha1.TypeWebService, appv1alpha1.TypeCronJob}
	return []serviceState{
		// Every type, in what every action answers for.
		{name: "running", types: allServiceTypes},
		{name: "suspended by a user", types: allServiceTypes, app: heldBy(core.AnnotUserSuspended)},
		{name: "never released", types: allServiceTypes, app: neverReleased},
		{name: "billing enforced", types: allServiceTypes, svc: billingEnforced},
		{name: "no payment method", types: allServiceTypes, svc: noPaymentMethod},
		{name: "protected", types: allServiceTypes, svc: protectedFor(allowAllRelations{})},
		{name: "protected, for a Developer", types: allServiceTypes, svc: protectedFor(denyWorkspaceManage{})},
		{name: "for a Contributor", types: allServiceTypes, svc: func(svc *Service, _ *recordingStore) { svc.Authz = contributor }},
		{name: "for a Viewer", types: allServiceTypes, svc: func(svc *Service, _ *recordingStore) { svc.Authz = viewer }},

		// Where the type changes little.
		{name: "for a Developer", types: web, svc: func(svc *Service, _ *recordingStore) { svc.Authz = denyWorkspaceManage{} }},
		{name: "protected and suspended", types: web, app: heldBy(core.AnnotUserSuspended), svc: protectedFor(allowAllRelations{})},
		{name: "protection unreadable", types: webAndCron, svc: func(_ *Service, rec *recordingStore) { rec.protectedErr = errors.New("store down") }},
		{name: "billing unreadable", types: webAndCron, svc: func(svc *Service, _ *recordingStore) {
			svc.Billing, svc.Payment = &cronBillingGate{err: core.ErrBillingUnavailable}, erroringPaymentGate{}
		}},
		{name: "for a connected app", types: web, svc: func(svc *Service, _ *recordingStore) { svc.PlatformClients = coretest.PlatformClients{} },
			ctx: coretest.ConnectedApp("connected-app")},
		{name: "not store-managed", types: webAndCron, app: func(a *appv1alpha1.App) {
			delete(a.Labels, core.LabelAppID)
			delete(a.Labels, store.LabelManagedBy)
		}},
		{name: "last deploy failed", types: webAndCron, app: func(a *appv1alpha1.App) { a.Status.Phase = appv1alpha1.PhaseFailed }},

		// Who holds the suspension, and what a Resume meets.
		{name: "suspended by a crash loop", types: web, app: heldBy(core.AnnotCrashLoopSuspended)},
		{name: "suspended for an overdue bill", types: web, app: heldBy(core.AnnotBillingEnforcement), svc: billingEnforced},
		{name: "suspended, the card removed", types: web, app: heldBy(core.AnnotUserSuspended), svc: noPaymentMethod},
		{name: "suspended, billing unreadable", types: web, app: heldBy(core.AnnotUserSuspended), svc: func(svc *Service, _ *recordingStore) {
			svc.Payment = erroringPaymentGate{}
		}},
		{name: "suspended for spent Free hours", types: web, app: coretest.Each(plans("free", "free"), heldBy(core.AnnotFreeHoursSuspended))},
		{name: "suspended for spent Free hours, a paid plan saved", types: web, app: coretest.Each(plans("starter", "free"), heldBy(core.AnnotFreeHoursSuspended))},
		{name: "suspended for high egress", types: web, app: coretest.Each(plans("free", "free"), heldBy(core.AnnotHighEgressSuspended))},
		{name: "suspended for spent Free hours, a paid release", types: web, app: coretest.Each(plans("free", "starter"), heldBy(core.AnnotFreeHoursSuspended))},
		{name: "suspended for last month's Free hours", types: web, app: coretest.Each(plans("free", "free"), heldBy(core.AnnotFreeHoursSuspended), func(a *appv1alpha1.App) {
			annotate(a, core.AnnotFreeHoursSuspended, "2020-01")
		})},
		{name: "suspended for high egress, a paid release", types: web, app: heldBy(core.AnnotHighEgressSuspended)},
		{name: "suspended for spent bandwidth", types: web, app: heldBy(core.AnnotBandwidthSuspended), svc: noPaymentMethod},
		{name: "suspended for spent bandwidth, a card added", types: web, app: heldBy(core.AnnotBandwidthSuspended), svc: func(svc *Service, _ *recordingStore) {
			svc.Payment = &acceptingPaymentGate{}
		}},
		{name: "suspended for spent bandwidth, billing unreadable", types: web, app: heldBy(core.AnnotBandwidthSuspended), svc: func(svc *Service, _ *recordingStore) {
			svc.Payment = erroringPaymentGate{}
		}},
		{name: "suspended for spent bandwidth and Free hours", types: web, svc: noPaymentMethod,
			app: coretest.Each(plans("free", "free"), heldBy(core.AnnotFreeHoursSuspended), heldBy(core.AnnotBandwidthSuspended))},
		{name: "a Resume's deploy is rolling", types: web, app: coretest.Each(heldBy(core.AnnotUserSuspended), func(a *appv1alpha1.App) {
			annotate(a, appv1alpha1.AnnotationReleaseGeneration, "3")
			annotate(a, appv1alpha1.AnnotationResumeReleaseGeneration, "3")
		})},

		// The plan saved, the plan running, and the workspace's.
		{name: "Free", types: web, app: plans("free", "free")},
		{name: "a paid plan saved over a Free release", types: web, app: plans("starter", "free")},
		{name: "Free saved over a paid release", types: web, app: plans("free", "starter")},
		{name: "Free, never released, suspended", types: web, app: coretest.Each(plans("free", "free"), neverReleased, heldBy(core.AnnotUserSuspended))},
		{name: "a plan the catalog lacks", types: web, app: plans("mystery", "mystery")},
		{name: "workspace on Hobby", types: web, svc: onWorkspacePlan("hobby", nil)},
		{name: "workspace on Pro", types: []string{appv1alpha1.TypeWebService, appv1alpha1.TypeStaticSite}, svc: onWorkspacePlan("pro", nil)},
		{name: "workspace on Pro, the list already restricts", types: web, svc: onWorkspacePlan("pro", nil), app: func(a *appv1alpha1.App) {
			a.Spec.SetIPAllowListEntries(core.AllowListToSpec(core.AllowListFromCIDRs([]string{"203.0.113.0/24"})))
		}},
		{name: "workspace on Scale", types: web, svc: onWorkspacePlan("scale", nil)},
		{name: "workspace on Enterprise", types: web, svc: onWorkspacePlan("enterprise", nil)},
		{name: "workspace plan unreadable", types: web, svc: onWorkspacePlan("", errors.New("plan store down"))},
		{name: "with no plan recorded", types: web, svc: func(svc *Service, _ *recordingStore) { clearTier(svc, "web") }},
		{name: "maintenance mode on", types: web, app: func(a *appv1alpha1.App) {
			a.Spec.MaintenanceMode = &appv1alpha1.MaintenanceModeSpec{Enabled: true}
		}},

		// Disks.
		{name: "has a disk", types: web, disk: true},
		{name: "has a disk, billing enforced", types: web, disk: true, svc: billingEnforced},
		{name: "has a disk, suspended, billing enforced", types: web, disk: true, app: heldBy(core.AnnotUserSuspended), svc: billingEnforced},
		{name: "has a disk, no payment method", types: web, disk: true, svc: noPaymentMethod},
		{name: "has a disk, protected, for a Developer", types: web, disk: true, svc: protectedFor(denyWorkspaceManage{})},
		{name: "has a disk, for a Contributor", types: web, disk: true, svc: func(svc *Service, _ *recordingStore) { svc.Authz = contributor }},
		{name: "restoring a snapshot", types: web, disk: true, restoring: true},
		{name: "restoring a snapshot, billing enforced", types: web, disk: true, restoring: true, svc: billingEnforced},
		{name: "two instances", types: web, app: func(a *appv1alpha1.App) { a.Spec.Replicas = 2 }},
		{name: "two instances, no payment method", types: web, app: func(a *appv1alpha1.App) { a.Spec.Replicas = 2 }, svc: noPaymentMethod},
		{name: "autoscaling", types: web, app: func(a *appv1alpha1.App) {
			a.Spec.Autoscaling = &appv1alpha1.AutoscalingSpec{Enabled: true, MinReplicas: 1, MaxReplicas: 2}
		}},

		// Cron jobs.
		{name: "a run in progress", types: cron, app: func(a *appv1alpha1.App) {
			a.Status.Runs = []appv1alpha1.CronRun{{Name: "web-1", Status: appv1alpha1.CronRunRunning, StartedAt: time.Now().Format(time.RFC3339)}}
		}},
		{name: "never released, billing enforced", types: cron, app: neverReleased, svc: billingEnforced},
	}
}

// Each action's row says what its verb answers (w27/m1143): ready where the
// verb works, and the verb's own reason where it refuses. A new action has no
// row in serviceVerbs, and the test names it.
func TestServiceActionRowsSayWhatTheVerbsDo(t *testing.T) {
	table := coretest.ActionTable[serviceCase]{
		Rows:  func(c serviceCase) ([]core.ActionDecision, error) { return c.svc.ActionCapabilities(c.ctx, "web") },
		Verbs: serviceVerbs, Elsewhere: coretest.ActionsWithVerbsElsewhere,
		Intended: []coretest.IntendedDifference{
			{Action: core.ActionResume, Precondition: core.PrecondNotSuspended,
				Why: "a Resume of a running service succeeds and changes nothing, on every surface (w37/m977); a control has nothing to offer there"},
			{Action: core.ActionSuspend, Precondition: core.PrecondSuspended,
				Why: "a repeated Suspend succeeds and changes nothing, or stops the deploy a Resume opened (mcp_suspension_test.go)"},
		},
	}
	for _, st := range serviceStates() {
		for _, typ := range st.types {
			table.States = append(table.States, coretest.ActionState[serviceCase]{
				Name: typ + ", " + st.name, New: func(t *testing.T) serviceCase { return newServiceCase(t, typ, st) },
			})
		}
	}
	table.Run(t)
}
