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
	"slices"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/pricing"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// The invariant: a service created into a workspace the included-bandwidth
// sweeper has spun down for the month — at least its plan's included egress
// used and no way to pay for more — is born suspended with the sweeper's
// hold, exactly as the sweeper suspends every existing service of the
// workspace on its tick. Without the birth stamp the newborn's first deploy
// runs and serves traffic in a spun-down month until the next pass holds
// it, and delete-and-recreate repeats that without limit, as a service born
// into a stopped build-minutes month once built before the sweeper's mark
// (#684). The predicate is the sweeper's own (spentBandwidthMonth, the
// bandwidth resume gate's meter read), and the stamp applies only while
// that sweeper runs: with it unwired nothing lifts the hold. A meter that
// cannot be read never refuses the create. A build source carrier is never
// stamped: the sweeper's List drops carriers, so nothing would ever lift
// its hold (#700). And the hold is recorded like the sweeper's own: one
// suspender_added event for the billing holder.

func TestCreateBornSuspendedInSpentBandwidthMonth(t *testing.T) {
	now := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	month := FreeHoursMonth(now)
	included := pricing.Default.IncludedFor(store.PlanHobby)[store.UsageKindEgressBytes]
	if included <= 0 {
		t.Fatalf("hobby plan includes %d egress bytes, want some", included)
	}
	over := included + 1<<30 // 1 GiB over the included ones
	row := func(quantity int64, canPay bool) store.MonthUsage {
		return store.MonthUsage{WorkspaceID: "tea-a", Quantity: quantity, CanPay: canPay}
	}
	for _, tc := range []struct {
		name    string
		meter   store.MonthUsage
		readErr error
		wired   bool
		want    bool // born suspended with this month's bandwidth hold
	}{
		{name: "month spent without a card", meter: row(over, false), wired: true, want: true},
		{name: "overage is billed", meter: row(over, true), wired: true},
		{name: "bytes are left", meter: row(included-1, false), wired: true},
		{name: "no meter row yet", meter: store.MonthUsage{}, wired: true},
		{name: "sweeper not wired", meter: row(over, false), wired: false},
		{name: "an unreadable meter never refuses the create", meter: row(over, false), readErr: errors.New("usage store down"), wired: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := &recordingStore{}
			svc, cl := newTenantStoreService(fakeWorkspace{"id-a": "tea-a"}, rec)
			svc.Clock = func() time.Time { return now }
			svc.Base.Plans = core.WorkspacePlanFunc(func(_ context.Context, ws string) (string, error) {
				if ws == "tea-a" {
					return store.PlanHobby, nil
				}
				return "", nil
			})
			svc.BandwidthSweeperWired = tc.wired
			svc.EgressBytesForWorkspace = func(_ context.Context, ws string, _, _ time.Time) (store.MonthUsage, error) {
				if ws != "tea-a" {
					return store.MonthUsage{}, nil
				}
				return tc.meter, tc.readErr
			}
			facts := &branchFacts{}
			svc.EventFacts = facts
			createIn(t, svc, "web")
			a := getTenantApp(t, cl, "tea-a", "web")
			if a.Spec.Suspended != tc.want {
				t.Errorf("new App suspended = %v, want %v", a.Spec.Suspended, tc.want)
			}
			wantMark := ""
			if tc.want {
				wantMark = month
			}
			if got := a.Annotations[appv1alpha1.AnnotationBandwidthSuspended]; got != wantMark {
				t.Errorf("new App bandwidth mark = %q, want %q", got, wantMark)
			}
			if tc.want && (a.UserSuspended() || !a.PlatformSuspended()) {
				t.Errorf("new App hold = user %v platform %v, want platform only", a.UserSuspended(), a.PlatformSuspended())
			}
			if tc.want {
				rowWritten := slices.ContainsFunc(rec.calls, func(c struct {
					id        string
					suspended bool
				}) bool {
					return c.id == managedAppID(a) && c.suspended
				})
				if !rowWritten {
					t.Errorf("store writes %v, want the row suspended for the newborn: the projector carries suspended from the row, as suspendForBilling writes both", rec.calls)
				}
			}
			var recorded []string
			for _, f := range facts.facts {
				recorded = append(recorded, string(f.Type)+":"+f.ReasonCode)
			}
			if tc.want {
				if !slices.Equal(recorded, []string{"suspender_added:billing"}) {
					t.Errorf("facts = %v, want one billing suspender_added for the birth hold, as the sweeper's hold records", recorded)
				}
			} else if len(recorded) != 0 {
				t.Errorf("facts = %v, want none when no hold was stamped", recorded)
			}
		})
	}
}

// The Blueprint stack funnel shares the create write tail, so a
// stack-created service in a spun-down workspace is born suspended too.
func TestStackCreateBornSuspendedInSpentBandwidthMonth(t *testing.T) {
	now := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	month := FreeHoursMonth(now)
	included := pricing.Default.IncludedFor(store.PlanHobby)[store.UsageKindEgressBytes]
	svc, cl, ctx := tenantStackService()
	svc.Clock = func() time.Time { return now }
	svc.Base.Plans = core.WorkspacePlanFunc(func(_ context.Context, ws string) (string, error) {
		if ws == "tea-a" {
			return store.PlanHobby, nil
		}
		return "", nil
	})
	svc.BandwidthSweeperWired = true
	svc.EgressBytesForWorkspace = func(_ context.Context, ws string, _, _ time.Time) (store.MonthUsage, error) {
		return store.MonthUsage{WorkspaceID: ws, Quantity: included + 1}, nil
	}
	if _, err := svc.DeployStack(ctx, DeployRequest{OwnerID: "tea-a", Manifest: webStack}); err != nil {
		t.Fatalf("deploy: %v", err)
	}
	a := getTenantApp(t, cl, "tea-a", "web")
	if !a.Spec.Suspended || a.Annotations[appv1alpha1.AnnotationBandwidthSuspended] != month {
		t.Errorf("stack-created web suspended = %v mark = %q, want suspended with %q",
			a.Spec.Suspended, a.Annotations[appv1alpha1.AnnotationBandwidthSuspended], month)
	}
}

// A build source carrier shares the create write tail but is never a
// service: the bandwidth sweeper's List drops carriers, so a stamped
// carrier would be held forever and its builds refused (#700). Through
// the real CreateBuildSource verb, in a spun-down month, the carrier is
// created running while a service beside it is born suspended.
func TestCreateBuildSourceInSpentBandwidthMonthIsNotBornSuspended(t *testing.T) {
	now := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	included := pricing.Default.IncludedFor(store.PlanHobby)[store.UsageKindEgressBytes]
	svc, _, ctx := newBuildSourceService(t)
	svc.Clock = func() time.Time { return now }
	svc.Base.Plans = core.WorkspacePlanFunc(func(_ context.Context, ws string) (string, error) {
		return store.PlanHobby, nil
	})
	svc.BandwidthSweeperWired = true
	svc.EgressBytesForWorkspace = func(_ context.Context, ws string, _, _ time.Time) (store.MonthUsage, error) {
		return store.MonthUsage{WorkspaceID: ws, Quantity: included + 1}, nil
	}
	if _, err := svc.CreateBuildSource(ctx, monorepoSource); err != nil {
		t.Fatalf("create build source: %v", err)
	}
	var crs appv1alpha1.AppList
	if err := svc.Client.List(ctx, &crs); err != nil || len(crs.Items) != 1 {
		t.Fatalf("CRs = %d (err %v), want the one carrier", len(crs.Items), err)
	}
	carrier := &crs.Items[0]
	if !core.IsBuildSource(carrier) {
		t.Fatalf("created App is not a carrier")
	}
	if carrier.Spec.Suspended || carrier.Annotations[appv1alpha1.AnnotationBandwidthSuspended] != "" {
		t.Errorf("carrier suspended = %v mark = %q, want running: no sweeper lifts a carrier's hold",
			carrier.Spec.Suspended, carrier.Annotations[appv1alpha1.AnnotationBandwidthSuspended])
	}
}

// The create preview agrees with the create: a dry-run in a spun-down
// month previews the service suspended, as the real create answers it.
func TestDryRunCreatePreviewsTheBirthHold(t *testing.T) {
	now := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	included := pricing.Default.IncludedFor(store.PlanHobby)[store.UsageKindEgressBytes]
	rec := &recordingStore{}
	svc, _ := newTenantStoreService(fakeWorkspace{"id-a": "tea-a"}, rec)
	svc.Clock = func() time.Time { return now }
	svc.Base.Plans = core.WorkspacePlanFunc(func(_ context.Context, ws string) (string, error) {
		if ws == "tea-a" {
			return store.PlanHobby, nil
		}
		return "", nil
	})
	svc.BandwidthSweeperWired = true
	svc.EgressBytesForWorkspace = func(_ context.Context, ws string, _, _ time.Time) (store.MonthUsage, error) {
		return store.MonthUsage{WorkspaceID: ws, Quantity: included + 1}, nil
	}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "id-a", Method: "session"})
	view, err := svc.create(ctx, CreateRequest{Name: "web", Image: "nginx:1", DryRun: true})
	if err != nil {
		t.Fatalf("dry-run create: %v", err)
	}
	if !view.Suspended {
		t.Errorf("dry-run preview suspended = false, want true: the real create is born suspended in a spun-down month")
	}
	if len(rec.calls) != 0 {
		t.Errorf("store writes %v, want none from a dry run", rec.calls)
	}
}

// The whole cycle (#700's redo recipe): born into a spent month, the
// service is born suspended; when the month turns and the sweeper lifts
// the hold, the lift opens its first deploy in place of the plain lift
// that would leave it resumed with nothing to serve.
func TestBornSuspendedServiceServesAgainWhenTheLiftOpensItsFirstDeploy(t *testing.T) {
	now := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	month := FreeHoursMonth(now)
	included := pricing.Default.IncludedFor(store.PlanHobby)[store.UsageKindEgressBytes]
	rec := &recordingStore{}
	svc, cl := newTenantStoreService(fakeWorkspace{"id-a": "tea-a"}, rec)
	svc.Clock = func() time.Time { return now }
	svc.Base.Plans = core.WorkspacePlanFunc(func(_ context.Context, ws string) (string, error) {
		if ws == "tea-a" {
			return store.PlanHobby, nil
		}
		return "", nil
	})
	svc.BandwidthSweeperWired = true
	svc.EgressBytesForWorkspace = func(_ context.Context, ws string, _, _ time.Time) (store.MonthUsage, error) {
		return store.MonthUsage{WorkspaceID: ws, Quantity: included + 1}, nil
	}
	createIn(t, svc, "web")
	born := getTenantApp(t, cl, "tea-a", "web")
	if !born.Spec.Suspended || born.Annotations[appv1alpha1.AnnotationBandwidthSuspended] != month {
		t.Fatalf("new App suspended = %v mark = %q, want born suspended with %q",
			born.Spec.Suspended, born.Annotations[appv1alpha1.AnnotationBandwidthSuspended], month)
	}

	hook := &resumeHook{cl: cl, deployID: "dep-first"}
	svc.ResumeDeploy = hook.run
	w := BillingSuspensionWorker{Svc: svc, Annotation: core.AnnotBandwidthSuspended}
	if err := w.Resume(context.Background(), born); err != nil {
		t.Fatalf("billing lift at the month's turn: %v", err)
	}
	if hook.calls != 1 {
		t.Fatalf("lift opened %d deploys, want its first deploy opened once", hook.calls)
	}
	got := getTenantApp(t, cl, "tea-a", "web")
	if !got.Spec.Suspended || !got.ResumeRolling() {
		t.Errorf("App = suspended %v resume rolling %v, want suspended behind its first deploy until it is live", got.Spec.Suspended, got.ResumeRolling())
	}
}
