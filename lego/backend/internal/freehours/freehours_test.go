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

package freehours

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/bex-co/bex/lego/backend/internal/store"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"

	"github.com/bex-co/bex/lego/backend/internal/apps"
	"github.com/bex-co/bex/lego/backend/internal/core"
)

type fakeStore struct {
	mu      sync.Mutex
	seconds map[string]int64
	claimed map[string]bool
	deploys map[string][]store.Deploy
}

func (f *fakeStore) FreeInstanceSecondsByWorkspace(context.Context, time.Time, time.Time) (map[string]int64, error) {
	return f.seconds, nil
}

func (f *fakeStore) ClaimFreeHoursNotice(_ context.Context, ws string, _ time.Time, stage string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	key := ws + "/" + stage
	if f.claimed[key] {
		return false, nil
	}
	f.claimed[key] = true
	return true, nil
}

// ListDeploys answers as PGStore.ListDeploys does for the filter's statuses
// and limit, over the rows newest first: a fake that ignored them hid
// PaidPlanDeployLive reading only the newest row (w5/m929).
func (f *fakeStore) ListDeploys(_ context.Context, appID string, filter store.DeployFilter) ([]store.Deploy, error) {
	var out []store.Deploy
	for _, d := range f.deploys[appID] {
		if len(filter.Statuses) == 0 || slices.Contains(filter.Statuses, d.Status) {
			out = append(out, d)
		}
	}
	if filter.Limit > 0 && len(out) > filter.Limit {
		out = out[:filter.Limit]
	}
	return out, nil
}

type recordingNotifier struct{ stages []string }

func (n *recordingNotifier) NotifyFreeHours(_ context.Context, ws, stage string, _, _ float64) error {
	n.stages = append(n.stages, ws+"/"+stage)
	return nil
}

func app(name, ws, tier string, typ string, suspended bool, annotation string) *appv1alpha1.App {
	a := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: ws, Labels: map[string]string{core.LabelTenant: ws}},
		Spec:       appv1alpha1.AppSpec{Type: typ, Tier: tier, Image: "nginx:1", Suspended: suspended},
	}
	if annotation != "" {
		a.Annotations = map[string]string{core.AnnotFreeHoursSuspended: annotation}
	}
	return a
}

func newSweeper(t *testing.T, now time.Time, st *fakeStore, objs ...client.Object) (*Sweeper, client.Client, *recordingNotifier) {
	t.Helper()
	scheme := runtime.NewScheme()
	if err := clientgoscheme.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := appv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(objs...).Build()
	base := &core.Base{Client: cl, Namespace: "default", Clock: func() time.Time { return now }}
	n := &recordingNotifier{}
	return &Sweeper{Apps: apps.BillingSuspensionWorker{Svc: &apps.Service{Base: base}, Annotation: core.AnnotFreeHoursSuspended}, Store: st, Notifier: n, BudgetHours: 10}, cl, n
}

func get(t *testing.T, cl client.Client, ws, name string) *appv1alpha1.App {
	t.Helper()
	var a appv1alpha1.App
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: ws, Name: name}, &a); err != nil {
		t.Fatal(err)
	}
	return &a
}

func TestSweepWarnsThenSuspendsFreeWebServicesOnly(t *testing.T) {
	now := time.Date(2026, 10, 20, 12, 0, 0, 0, time.UTC)
	st := &fakeStore{claimed: map[string]bool{}, seconds: map[string]int64{"tea-a": 8 * 3600, "tea-b": 11 * 3600}}
	sw, cl, notes := newSweeper(t, now, st,
		app("free-a", "tea-a", "free", appv1alpha1.TypeWebService, false, ""),
		app("free-b", "tea-b", "free", appv1alpha1.TypeWebService, false, ""),
		app("paid-b", "tea-b", "starter", appv1alpha1.TypeWebService, false, ""),
		app("site-b", "tea-b", "free", appv1alpha1.TypeStaticSite, false, ""),
		app("user-b", "tea-b", "free", appv1alpha1.TypeWebService, true, ""),
	)
	for range 2 { // a second sweep changes nothing and sends nothing
		if err := sw.SweepOnce(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if got := get(t, cl, "tea-a", "free-a"); got.Spec.Suspended {
		t.Error("80% warns but must not suspend")
	}
	if got := get(t, cl, "tea-b", "free-b"); !got.Spec.Suspended || got.Annotations[core.AnnotFreeHoursSuspended] != "2026-10" {
		t.Errorf("an exhausted workspace's Free web service must be suspended for 2026-10: %+v", got.Annotations)
	}
	for _, kept := range []string{"paid-b", "site-b"} {
		if get(t, cl, "tea-b", kept).Spec.Suspended {
			t.Errorf("%s must keep running", kept)
		}
	}
	// w5/m776: an owner's suspension takes the Free hours' hold beside its
	// own, as Render's suspenders hold together, and keeps the owner's.
	if user := get(t, cl, "tea-b", "user-b"); !user.Spec.Suspended || user.Annotations[core.AnnotFreeHoursSuspended] != "2026-10" || !user.UserSuspended() {
		t.Errorf("an owner's suspension = %v / %v, want the Free hours' hold beside the owner's", user.Spec.Suspended, user.Annotations)
	}
	if len(notes.stages) != 2 || notes.stages[0] == notes.stages[1] {
		t.Errorf("each workspace gets exactly one email: %v", notes.stages)
	}
}

func TestSweepResumesAtMonthEndAndOnUpgrade(t *testing.T) {
	now := time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)
	st := &fakeStore{claimed: map[string]bool{}, seconds: map[string]int64{}}
	sw, cl, _ := newSweeper(t, now, st,
		app("rolled", "tea-b", "free", appv1alpha1.TypeWebService, true, "2026-10"),
		app("upgraded", "tea-b", "starter", appv1alpha1.TypeWebService, true, "2026-11"),
		app("still", "tea-b", "free", appv1alpha1.TypeWebService, true, "2026-11"),
		app("owner", "tea-b", "free", appv1alpha1.TypeWebService, true, ""),
	)
	if err := sw.SweepOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	for name, wantSuspended := range map[string]bool{"rolled": false, "upgraded": false, "still": true, "owner": true} {
		if got := get(t, cl, "tea-b", name); got.Spec.Suspended != wantSuspended {
			t.Errorf("%s suspended = %v, want %v", name, got.Spec.Suspended, wantSuspended)
		}
	}
	if get(t, cl, "tea-b", "rolled").Annotations[core.AnnotFreeHoursSuspended] != "" {
		t.Error("resume must clear the marker")
	}
}

// A Free web service whose workspace spent this month's hours before the
// first sweep after the turn keeps its suspension: last month's hold
// restamps to this month instead of resuming the service for one interval.
func TestSweepRestampsAStaleHoldWhenAlreadySpentThisMonth(t *testing.T) {
	now := time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)
	st := &fakeStore{claimed: map[string]bool{}, seconds: map[string]int64{"tea-b": 11 * 3600}}
	sw, cl, _ := newSweeper(t, now, st,
		app("stale", "tea-b", "free", appv1alpha1.TypeWebService, true, "2026-10"),
	)
	if err := sw.SweepOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := get(t, cl, "tea-b", "stale"); !got.Spec.Suspended || got.Annotations[core.AnnotFreeHoursSuspended] != "2026-11" {
		t.Errorf("service = suspended %v in %q, want still suspended for 2026-11", got.Spec.Suspended, got.Annotations[core.AnnotFreeHoursSuspended])
	}
}

// w6/m609: a service is Free while its instances run Free, whatever plan is
// saved for its next deploy (render.com/docs/compute-plans: the plan "does not
// change until the first successful deploy after you update it"). A paid plan
// saved and not deployed neither exempts a running Free service from the
// spent hours nor resumes one they suspended; a deployed one does both.
func TestSweepFollowsThePlanTheServiceRuns(t *testing.T) {
	now := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	st := &fakeStore{claimed: map[string]bool{}, seconds: map[string]int64{"tea-b": 11 * 3600}}
	running := func(a *appv1alpha1.App, tier string) *appv1alpha1.App { a.Status.ServedTier = tier; return a }
	sw, cl, _ := newSweeper(t, now, st,
		running(app("saved-paid", "tea-b", "starter", appv1alpha1.TypeWebService, false, ""), "free"),
		running(app("saved-paid-suspended", "tea-b", "starter", appv1alpha1.TypeWebService, true, "2026-11"), "free"),
		running(app("saved-free", "tea-b", "free", appv1alpha1.TypeWebService, false, ""), "starter"),
		running(app("deployed-paid", "tea-b", "starter", appv1alpha1.TypeWebService, true, "2026-11"), "starter"),
	)
	if err := sw.SweepOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	for name, wantSuspended := range map[string]bool{
		"saved-paid": true, "saved-paid-suspended": true, "saved-free": false, "deployed-paid": false,
	} {
		if got := get(t, cl, "tea-b", name); got.Spec.Suspended != wantSuspended {
			t.Errorf("%s suspended = %v, want %v", name, got.Spec.Suspended, wantSuspended)
		}
	}
}

// w6/m609: the trigger lifts the free-hours suspension when the deploy that
// applies a saved paid plan opens, minutes before the operator rolls the paid
// template (recordServedTier). Until that deploy settles the service still
// runs Free, and suspending it now would undo the lift and park the rollout,
// so the sweep holds the suspension off. A saved plan with no open deploy
// still suspends, as does a service whose lifting deploy already settled
// without moving it off Free; an open deploy moves nothing for a service with
// no paid plan saved, and a hand-applied service keeps no deploy rows.
//
// w5/m929: the open deploy need not be the newest. A deploy queued behind
// the lifting one and canceled is newer and closed while the lifting one
// still rolls, and the sweep holds off for the one still open.
func TestSweepHoldsOffWhileALiftingDeployIsLive(t *testing.T) {
	now := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	finished := now.Add(-time.Minute)
	live := func(id string) store.Deploy {
		return store.Deploy{ID: "dep-live-" + id, AppID: id, Status: store.DeployUpdateInProgress}
	}
	settled := func(id string) store.Deploy {
		return store.Deploy{ID: "dep-done-" + id, AppID: id, Status: store.DeployLive, FinishedAt: &finished}
	}
	canceled := func(id string) store.Deploy {
		return store.Deploy{ID: "dep-canceled-" + id, AppID: id, Status: store.DeployCanceled, FinishedAt: &finished}
	}
	st := &fakeStore{
		claimed: map[string]bool{},
		seconds: map[string]int64{"tea-b": 11 * 3600},
		deploys: map[string][]store.Deploy{
			"srv-lifting":  {live("srv-lifting")},
			"srv-queued":   {canceled("srv-queued"), live("srv-queued")},
			"srv-settled":  {settled("srv-settled")},
			"srv-canceled": {canceled("srv-canceled"), settled("srv-canceled")},
			"srv-free":     {live("srv-free")},
		},
	}
	managed := func(a *appv1alpha1.App, id, served string) *appv1alpha1.App {
		if id != "" {
			a.Labels[store.LabelAppID] = id
		}
		a.Status.ServedTier = served
		return a
	}
	sw, cl, _ := newSweeper(t, now, st,
		managed(app("lifting", "tea-b", "starter", appv1alpha1.TypeWebService, false, ""), "srv-lifting", "free"),
		managed(app("queued", "tea-b", "starter", appv1alpha1.TypeWebService, false, ""), "srv-queued", "free"),
		managed(app("settled", "tea-b", "starter", appv1alpha1.TypeWebService, false, ""), "srv-settled", "free"),
		managed(app("canceled", "tea-b", "starter", appv1alpha1.TypeWebService, false, ""), "srv-canceled", "free"),
		managed(app("unsaved", "tea-b", "starter", appv1alpha1.TypeWebService, false, ""), "srv-unsaved", "free"),
		managed(app("free", "tea-b", "free", appv1alpha1.TypeWebService, false, ""), "srv-free", "free"),
		managed(app("unlabeled", "tea-b", "starter", appv1alpha1.TypeWebService, false, ""), "", "free"),
	)
	for range 2 { // a second sweep while the deploy is still live changes nothing
		if err := sw.SweepOnce(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	wantSuspended := map[string]bool{
		"lifting": false, "queued": false, "settled": true, "canceled": true, "unsaved": true, "free": true, "unlabeled": true,
	}
	var held, suspended int
	for name, want := range wantSuspended {
		got := get(t, cl, "tea-b", name)
		if got.Spec.Suspended != want {
			t.Errorf("%s suspended = %v, want %v", name, got.Spec.Suspended, want)
		}
		if want {
			suspended++
			if got.Annotations[core.AnnotFreeHoursSuspended] != "2026-11" {
				t.Errorf("%s must be suspended for 2026-11: %+v", name, got.Annotations)
			}
		} else {
			held++
			if got.Annotations[core.AnnotFreeHoursSuspended] != "" {
				t.Errorf("%s must carry no suspension marker: %+v", name, got.Annotations)
			}
		}
	}
	if held != 2 || suspended != 5 {
		t.Errorf("held = %d, suspended = %d; want only the open lifting deploys held off", held, suspended)
	}
	// Once the lifting deploy fails, nothing open applies the paid plan, and
	// the next sweep suspends the service still on Free.
	failed := live("srv-queued")
	failed.Status, failed.FinishedAt = store.DeployUpdateFailed, &now
	st.deploys["srv-queued"] = []store.Deploy{canceled("srv-queued"), failed}
	if err := sw.SweepOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := get(t, cl, "tea-b", "queued"); !got.Spec.Suspended || got.Annotations[core.AnnotFreeHoursSuspended] != "2026-11" {
		t.Errorf("after the lifting deploy failed: suspended %v %v, want suspended for 2026-11", got.Spec.Suspended, got.Annotations)
	}
}

func TestSweepFractionalBudgetThresholds(t *testing.T) {
	now := time.Date(2026, 10, 20, 12, 0, 0, 0, time.UTC)
	st := &fakeStore{claimed: map[string]bool{}, seconds: map[string]int64{"tea-a": 143}}
	sw, cl, notes := newSweeper(t, now, st,
		app("free", "tea-a", "free", appv1alpha1.TypeWebService, false, ""))
	sw.BudgetHours = 0.05 // 180 seconds; the warning is due at 144 seconds.
	for _, step := range []struct {
		seconds   int64
		notices   int
		suspended bool
	}{
		{143, 0, false},
		{144, 1, false},
		{179, 1, false},
		{180, 2, true},
	} {
		st.seconds["tea-a"] = step.seconds
		for range 2 {
			if err := sw.SweepOnce(context.Background()); err != nil {
				t.Fatal(err)
			}
		}
		suspended := get(t, cl, "tea-a", "free").Spec.Suspended
		if len(notes.stages) != step.notices || suspended != step.suspended {
			t.Fatalf("at %ds: notices=%v suspended=%v, want %d notices and suspended=%v",
				step.seconds, notes.stages, suspended, step.notices, step.suspended)
		}
	}
	if notes.stages[0] != "tea-a/warned" || notes.stages[1] != "tea-a/exhausted" {
		t.Fatalf("notice stages = %v", notes.stages)
	}
}
