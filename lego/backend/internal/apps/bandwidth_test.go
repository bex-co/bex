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
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// w6/m319: a service suspended because its card-less workspace used its
// included bandwidth reports the billing suspender, cannot be resumed by hand
// that month without a payment method, and resumes once one is bound.
func TestBandwidthSuspensionRules(t *testing.T) {
	ctx := context.Background()
	month := FreeHoursMonth(time.Now())
	worker := func(svc *Service) BillingSuspensionWorker {
		return BillingSuspensionWorker{Svc: svc, Annotation: core.AnnotBandwidthSuspended}
	}

	svc, cl := newService(nil, sampleApp("web"))
	svc.Payment = &rejectingPaymentGate{}
	if err := worker(svc).Suspend(ctx, getApp(t, cl, "web"), month); err != nil {
		t.Fatalf("suspend: %v", err)
	}
	v, err := svc.Get(ctx, "web")
	if err != nil || !v.Suspended || strings.Join(v.Suspenders(), ",") != "billing" {
		t.Fatalf("view = %+v err=%v, want suspended by billing", v, err)
	}
	var coded *core.CodedError
	if _, err := svc.Resume(ctx, "web"); !errors.As(err, &coded) || coded.Code != BandwidthErrorCode {
		t.Fatalf("manual resume without a card: want %s, got %v", BandwidthErrorCode, err)
	}
	if stored := getApp(t, cl, "web"); !stored.Spec.Suspended || stored.Annotations[core.AnnotBandwidthSuspended] != month {
		t.Fatal("a refused resume changed the suspension")
	}

	// A card bound: the owner may resume at once.
	svc.Payment = &acceptingPaymentGate{}
	if _, err := svc.Resume(ctx, "web"); err != nil {
		t.Fatalf("resume with a card: %v", err)
	}
	if stored := getApp(t, cl, "web"); stored.Spec.Suspended || stored.Annotations[core.AnnotBandwidthSuspended] != "" {
		t.Fatalf("resume left %+v / %v", stored.Spec.Suspended, stored.Annotations)
	}

	// A billing read that fails is not a card: the refusal fails closed.
	stuck, stuckCl := newService(nil, sampleApp("api"))
	stuck.Payment = erroringPaymentGate{}
	if err := worker(stuck).Suspend(ctx, getApp(t, stuckCl, "api"), month); err != nil {
		t.Fatal(err)
	}
	if _, err := stuck.Resume(ctx, "api"); !errors.Is(err, core.ErrBillingUnavailable) {
		t.Fatalf("resume on a failed billing read = %v, want ErrBillingUnavailable", err)
	}

	// Last month's suspension never blocks a resume.
	stale := sampleApp("old")
	stale.Spec.Type, stale.Spec.Tier = appv1alpha1.TypeWebService, "free"
	stale.Spec.Suspended = true
	stale.Annotations = map[string]string{core.AnnotBandwidthSuspended: "2020-01"}
	old, _ := newService(nil, stale)
	old.Payment = &rejectingPaymentGate{}
	if _, err := old.Resume(ctx, "old"); err != nil {
		t.Fatalf("a previous month's suspension must not block resume: %v", err)
	}
}

// The worker's hold sits beside an owner's suspension and its lift leaves the
// owner's, so the owner's survives the month's turn (w5/m776).
func TestBandwidthWorkerLeavesAnOwnersSuspension(t *testing.T) {
	ctx := context.Background()
	owner := sampleApp("paused")
	owner.Spec.Suspended = true
	svc, cl := newService(nil, owner)
	w := BillingSuspensionWorker{Svc: svc, Annotation: core.AnnotBandwidthSuspended}
	if err := w.Suspend(ctx, getApp(t, cl, "paused"), "2026-11"); err != nil {
		t.Fatal(err)
	}
	if err := w.Resume(ctx, getApp(t, cl, "paused")); err != nil {
		t.Fatal(err)
	}
	if got := getApp(t, cl, "paused"); !got.Spec.Suspended || got.Annotations[core.AnnotBandwidthSuspended] != "" {
		t.Fatalf("owner's suspension = %v / %v, want untouched", got.Spec.Suspended, got.Annotations)
	}
}

// A billing hold restamps to a new month instead of stacking: re-suspending
// for the current month replaces last month's value and the service never
// resumes between the two writes.
func TestBillingWorkerRestampsAStaleMonthHold(t *testing.T) {
	ctx := context.Background()
	svc, cl := newService(nil, sampleApp("web"))
	worker := BillingSuspensionWorker{Svc: svc, Annotation: core.AnnotBandwidthSuspended}
	if err := worker.Suspend(ctx, getApp(t, cl, "web"), "2026-10"); err != nil {
		t.Fatalf("suspend: %v", err)
	}
	if err := worker.Suspend(ctx, getApp(t, cl, "web"), "2026-11"); err != nil {
		t.Fatalf("restamp: %v", err)
	}
	if stored := getApp(t, cl, "web"); !stored.Spec.Suspended || stored.Annotations[core.AnnotBandwidthSuspended] != "2026-11" {
		t.Fatalf("restamped hold = suspended %v %v, want suspended for 2026-11", stored.Spec.Suspended, stored.Annotations)
	}
}

// The bandwidth sweeper stamps (or restamps, #582) its hold only at its
// next pass, so a manual resume whose service carries no current-month hold
// reads the month's meter itself, as Resume reads the Free instance-hours
// meter (w5/m929): while the workspace has spent this month's included
// bandwidth without a payment method it refuses, and serverActions names
// the same precondition. A meter that cannot be read refuses too and reads
// unavailable. Bytes under the allowance, or a workspace that can pay for
// the overage, resume as before.
func TestAResumeReadsTheBandwidthMeter(t *testing.T) {
	ctx := ctxAs("developer-1")
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	boom := errors.New("usage store down")
	setup := func(t *testing.T, annotations map[string]string, row store.MonthUsage, readErr error) (*Service, client.Client) {
		t.Helper()
		a := managedApp("web", "srv-1")
		a.Labels[core.LabelTenant] = "tea-a"
		// Free: a paid one would need a card to resume whatever the meter reads.
		a.Spec.Type, a.Spec.Tier = appv1alpha1.TypeWebService, "free"
		a.Spec.Suspended = true
		a.Annotations = annotations
		svc, cl := newService(&recordingStore{}, a)
		svc.Workspace = fakeWorkspace{"developer-1": "tea-a"}
		asNonAdmin(svc)
		svc.Clock = func() time.Time { return now }
		svc.Base.Plans = core.WorkspacePlanFunc(func(_ context.Context, ws string) (string, error) {
			if ws == "tea-a" {
				return store.PlanHobby, nil
			}
			return "", nil
		})
		svc.Payment = &rejectingPaymentGate{}
		svc.EgressBytesForWorkspace = func(_ context.Context, ws string, _, _ time.Time) (store.MonthUsage, error) {
			if ws != "tea-a" {
				return store.MonthUsage{}, nil
			}
			return row, readErr
		}
		return svc, cl
	}
	spentRow := func(bytes int64, canPay bool) store.MonthUsage {
		return store.MonthUsage{WorkspaceID: "tea-a", Quantity: bytes, CanPay: canPay}
	}
	resumePre := func(t *testing.T, svc *Service) string {
		t.Helper()
		acts, err := svc.ActionCapabilities(ctx, "web")
		if err != nil {
			t.Fatalf("ActionCapabilities: %v", err)
		}
		return actionByID(t, acts, core.ActionResume).Precondition
	}
	wantRefused := func(t *testing.T, svc *Service, cl client.Client) {
		t.Helper()
		before := getApp(t, cl, "web")
		_, err := svc.Resume(ctx, "web")
		var coded *core.CodedError
		if !errors.As(err, &coded) || coded.Code != BandwidthErrorCode || coded.Params["month"] != "2026-11" {
			t.Fatalf("resume = %v, want %s for 2026-11", err, BandwidthErrorCode)
		}
		if after := getApp(t, cl, "web"); after.ResourceVersion != before.ResourceVersion || !after.Spec.Suspended {
			t.Fatalf("a refused resume changed the App: suspended %v annotations %v", after.Spec.Suspended, after.Annotations)
		}
		if pre := resumePre(t, svc); pre != core.PrecondBandwidthExhausted {
			t.Fatalf("serverActions resume = %q, want %s as the verb refuses", pre, core.PrecondBandwidthExhausted)
		}
	}

	t.Run("stale hold, meter spent", func(t *testing.T) {
		svc, cl := setup(t, map[string]string{core.AnnotBandwidthSuspended: "2026-10"}, spentRow(6<<30, false), nil)
		wantRefused(t, svc, cl)
	})
	t.Run("no hold yet, meter spent", func(t *testing.T) {
		svc, cl := setup(t, map[string]string{core.AnnotUserSuspended: "2026-11-29T00:00:00Z"}, spentRow(6<<30, false), nil)
		wantRefused(t, svc, cl)
	})
	t.Run("meter unreadable", func(t *testing.T) {
		svc, cl := setup(t, map[string]string{core.AnnotBandwidthSuspended: "2026-10"}, store.MonthUsage{}, boom)
		if _, err := svc.Resume(ctx, "web"); !errors.Is(err, boom) {
			t.Fatalf("resume on an unreadable meter = %v, want the read's failure", err)
		}
		if !getApp(t, cl, "web").Spec.Suspended {
			t.Fatal("a resume that could not read the meter brought the service back")
		}
		if pre := resumePre(t, svc); pre != core.PrecondUnavailable {
			t.Fatalf("serverActions resume = %q, want %s", pre, core.PrecondUnavailable)
		}
	})
	for _, tc := range []struct {
		name string
		row  store.MonthUsage
	}{
		{"bytes left", spentRow(4<<30, false)},
		{"spent but can pay", spentRow(6<<30, true)},
		{"no meter row", store.MonthUsage{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := setup(t, map[string]string{core.AnnotBandwidthSuspended: "2026-10"}, tc.row, nil)
			if pre := resumePre(t, svc); pre != "" {
				t.Fatalf("serverActions resume = %q, want ready", pre)
			}
			if _, err := svc.Resume(ctx, "web"); err != nil {
				t.Fatalf("resume = %v, want success as the projection says", err)
			}
		})
	}
}

type erroringPaymentGate struct{}

func (erroringPaymentGate) RequirePaymentMethod(context.Context, string) error {
	return core.ErrBillingUnavailable
}
