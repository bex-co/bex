/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    https://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package apps

import (
	"context"
	"slices"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// A billing hold that lands while a service's first deploy is still rolling
// ends that rollout (the control plane cancels it, w4/m171), and the release
// is stamped canceled. Lifting the hold (the month turns, a payment method
// is bound) then plain-lifts the suspension, but nothing re-requests the
// release: the service reads not suspended yet answers no-deploy until
// someone deploys it by hand (#700). A service that already served comes
// back on the plain lift, as the operator rescales its kept template.
//
// The sweeper's lift therefore routes a never-served service (no
// ActiveRevision) through the same resume deploy a user's Resume opens
// (w5/m773): the App stays suspended, marked with the release rolling, and
// the suspension lifts once that deploy is live. SetPlan's own lift keeps
// the plain write, because the plan change opens the deploy that applies it.

func bandwidthHeldNeverServed(served bool, extra map[string]string) *appv1alpha1.App {
	marks := map[string]string{core.AnnotBandwidthSuspended: "2026-12"}
	for k, v := range extra {
		marks[k] = v
	}
	a := heldApp("web", marks)
	if served {
		a.Status.ActiveRevision = "rev-3"
	}
	return a
}

func TestBillingSweepLiftOpensADeployForANeverServedService(t *testing.T) {
	ctx := context.Background()
	a := bandwidthHeldNeverServed(false, nil)
	rec := &recordingStore{}
	svc, cl := newService(rec, a)
	hook := &resumeHook{cl: cl, deployID: "dep-first"}
	svc.ResumeDeploy = hook.run
	w := BillingSuspensionWorker{Svc: svc, Annotation: core.AnnotBandwidthSuspended}

	if err := w.Resume(ctx, getApp(t, cl, "web")); err != nil {
		t.Fatalf("billing resume: %v", err)
	}
	if hook.calls != 1 {
		t.Fatalf("resume deploy opened %d times, want 1: a plain lift leaves a never-served service with no deploy to serve", hook.calls)
	}
	got := getApp(t, cl, "web")
	if !got.Spec.Suspended || !got.ResumeRolling() {
		t.Errorf("App = suspended %v resume rolling %v, want suspended behind its resume deploy until it is live", got.Spec.Suspended, got.ResumeRolling())
	}
	if !slices.Equal(got.ResumeLifts(), []string{core.AnnotBandwidthSuspended}) {
		t.Errorf("ResumeLifts = %v, want the bandwidth hold recorded as the resume's to lift", got.ResumeLifts())
	}
	if len(rec.calls) != 0 {
		t.Errorf("store writes %v, want none until the deploy is live", rec.calls)
	}
}

func TestBillingSweepLiftPlainlyLiftsAServedService(t *testing.T) {
	ctx := context.Background()
	a := bandwidthHeldNeverServed(true, nil)
	rec := &recordingStore{}
	svc, cl := newService(rec, a)
	hook := &resumeHook{cl: cl, deployID: "dep-unneeded"}
	svc.ResumeDeploy = hook.run
	w := BillingSuspensionWorker{Svc: svc, Annotation: core.AnnotBandwidthSuspended}

	if err := w.Resume(ctx, getApp(t, cl, "web")); err != nil {
		t.Fatalf("billing resume: %v", err)
	}
	if hook.calls != 0 {
		t.Errorf("resume deploy opened %d times for a served service, want 0: the plain lift rescales it", hook.calls)
	}
	got := getApp(t, cl, "web")
	if got.Spec.Suspended || got.Annotations[core.AnnotBandwidthSuspended] != "" {
		t.Errorf("App = suspended %v bandwidth hold %q, want lifted", got.Spec.Suspended, got.Annotations[core.AnnotBandwidthSuspended])
	}
}

func TestBillingSweepLiftStillHeldByTheOwnerOpensNoDeploy(t *testing.T) {
	ctx := context.Background()
	a := bandwidthHeldNeverServed(false, map[string]string{core.AnnotUserSuspended: "2026-12-01T00:00:00Z"})
	svc, cl := newService(&recordingStore{}, a)
	hook := &resumeHook{cl: cl, deployID: "dep-first"}
	svc.ResumeDeploy = hook.run
	w := BillingSuspensionWorker{Svc: svc, Annotation: core.AnnotBandwidthSuspended}

	if err := w.Resume(ctx, getApp(t, cl, "web")); err != nil {
		t.Fatalf("billing resume: %v", err)
	}
	if hook.calls != 0 {
		t.Errorf("resume deploy opened %d times while the owner's hold remains, want 0", hook.calls)
	}
	got := getApp(t, cl, "web")
	if !got.Spec.Suspended || got.Annotations[core.AnnotBandwidthSuspended] != "" || got.Annotations[core.AnnotUserSuspended] == "" {
		t.Errorf("App = suspended %v annotations %v, want suspended by the owner alone", got.Spec.Suspended, got.Annotations)
	}
}

func TestBillingSweepLiftPlainlyLiftsWhenNoDeployOpens(t *testing.T) {
	ctx := context.Background()
	a := bandwidthHeldNeverServed(false, nil)
	svc, cl := newService(&recordingStore{}, a)
	hook := &resumeHook{cl: cl} // "" with opened false: nothing to deploy (no commits)
	svc.ResumeDeploy = hook.run
	w := BillingSuspensionWorker{Svc: svc, Annotation: core.AnnotBandwidthSuspended}

	if err := w.Resume(ctx, getApp(t, cl, "web")); err != nil {
		t.Fatalf("billing resume: %v", err)
	}
	if hook.calls != 1 {
		t.Fatalf("resume deploy attempted %d times, want 1", hook.calls)
	}
	got := getApp(t, cl, "web")
	if got.Spec.Suspended || got.Annotations[core.AnnotBandwidthSuspended] != "" {
		t.Errorf("App = suspended %v bandwidth hold %q, want the plain lift when no deploy opens", got.Spec.Suspended, got.Annotations[core.AnnotBandwidthSuspended])
	}
}

// SetPlan lifts a Free plan's holds on its way to the deploy that applies the
// paid plan (w8/m139): that lift must stay the plain write, never a second
// resume deploy beside the plan's own.
func TestThePlanUpgradesLiftOpensNoResumeDeploy(t *testing.T) {
	ctx := context.Background()
	a := heldApp("web", map[string]string{core.AnnotFreeHoursSuspended: "2026-12"})
	a.Spec.Tier = "free"
	svc, cl := newService(&recordingStore{}, a)
	hook := &resumeHook{cl: cl, deployID: "dep-plan"}
	svc.ResumeDeploy = hook.run

	if err := svc.resumeFromBilling(ctx, getApp(t, cl, "web"), core.FreePlanHolds()...); err != nil {
		t.Fatalf("plan upgrade lift: %v", err)
	}
	if hook.calls != 0 {
		t.Errorf("resume deploy opened %d times on the plan upgrade's lift, want 0", hook.calls)
	}
	if got := getApp(t, cl, "web"); got.Spec.Suspended {
		t.Error("the plan upgrade's lift left the service suspended")
	}
}

// A cron job serves no revision, so ActiveRevision is empty for one that ran
// fine: its billing lift stays the plain write, never a resume deploy.
func TestBillingSweepLiftPlainlyLiftsACronJob(t *testing.T) {
	ctx := context.Background()
	a := bandwidthHeldNeverServed(false, nil)
	a.Spec.Type = appv1alpha1.TypeCronJob
	svc, cl := newService(&recordingStore{}, a)
	hook := &resumeHook{cl: cl, deployID: "dep-cron"}
	svc.ResumeDeploy = hook.run
	w := BillingSuspensionWorker{Svc: svc, Annotation: core.AnnotBandwidthSuspended}

	if err := w.Resume(ctx, getApp(t, cl, "web")); err != nil {
		t.Fatalf("billing resume: %v", err)
	}
	if hook.calls != 0 {
		t.Errorf("resume deploy opened %d times for a cron job, want 0", hook.calls)
	}
	if got := getApp(t, cl, "web"); got.Spec.Suspended {
		t.Error("the cron job's lift left it suspended")
	}
}
