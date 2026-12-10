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

package highegress

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"

	"github.com/bex-co/bex/lego/backend/internal/apps"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

const threshold = 1000

// meter answers a fixed reading, or fails.
type meter struct {
	sent   map[string]int64
	err    error
	window time.Duration
}

func (m *meter) DirectEgress(_ context.Context, window time.Duration, _ time.Time) (map[string]int64, error) {
	m.window = window
	return m.sent, m.err
}

type deploys map[string][]store.Deploy

// ListDeploys answers as PGStore.ListDeploys does for the filter's statuses
// and limit, over the rows newest first: a fake that ignored them hid
// PaidPlanDeployLive reading only the newest row (w5/m929).
func (d deploys) ListDeploys(_ context.Context, appID string, filter store.DeployFilter) ([]store.Deploy, error) {
	var out []store.Deploy
	for _, row := range d[appID] {
		if len(filter.Statuses) == 0 || slices.Contains(filter.Statuses, row.Status) {
			out = append(out, row)
		}
	}
	if filter.Limit > 0 && len(out) > filter.Limit {
		out = out[:filter.Limit]
	}
	return out, nil
}

// app is a service named and identified by name in workspace tea-a; served
// is the plan its instances run ("" runs spec's tier).
func app(name, typ, tier, served string, annotations map[string]string) *appv1alpha1.App {
	return &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "tea-a", Annotations: annotations,
			Labels: map[string]string{core.LabelTenant: "tea-a", core.LabelAppID: name}},
		Spec:   appv1alpha1.AppSpec{Type: typ, Tier: tier, Image: "nginx:1", Suspended: annotations != nil},
		Status: appv1alpha1.AppStatus{ServedTier: served},
	}
}

func newSweeper(t *testing.T, now *time.Time, m Meter, d deploys, objs ...client.Object) (*Sweeper, client.Client) {
	t.Helper()
	scheme := runtime.NewScheme()
	if err := clientgoscheme.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := appv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(objs...).Build()
	base := &core.Base{Client: cl, Namespace: "default", Clock: func() time.Time { return *now }}
	return &Sweeper{
		Apps:  apps.BillingSuspensionWorker{Svc: &apps.Service{Base: base}, Annotation: core.AnnotHighEgressSuspended},
		Meter: m, Deploys: d, ThresholdBytes: threshold,
	}, cl
}

func get(t *testing.T, cl client.Client, name string) *appv1alpha1.App {
	t.Helper()
	var a appv1alpha1.App
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "tea-a", Name: name}, &a); err != nil {
		t.Fatal(err)
	}
	return &a
}

func sweep(t *testing.T, sw *Sweeper) {
	t.Helper()
	if err := sw.SweepOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
}

// A Free web service at or over the threshold over the last day is suspended
// under its own billing hold; one under it, a paid one, another type, and one
// whose saved paid plan is deploying are not (w5/m777). The deploy applying
// that plan need not be the newest: one queued behind it and canceled leaves
// it open, and the sweep holds off (w5/m929).
func TestSweepSuspendsFreeWebServicesOverTheThreshold(t *testing.T) {
	now := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	m := &meter{sent: map[string]int64{
		"over": threshold, "under": threshold - 1, "paid": 50 * threshold, "private": 50 * threshold,
		"site": 50 * threshold, "deploying": 50 * threshold, "queued": 50 * threshold, "deployed": 50 * threshold,
		"user": 50 * threshold,
	}}
	finished := now.Add(-time.Hour)
	sw, cl := newSweeper(t, &now, m, deploys{
		"deploying": {{ID: "dep-1", Status: store.DeployBuildInProgress}},
		"queued": {
			{ID: "dep-4", Status: store.DeployCanceled, FinishedAt: &finished},
			{ID: "dep-3", Status: store.DeployUpdateInProgress},
		},
		"deployed": {
			{ID: "dep-6", Status: store.DeployCanceled, FinishedAt: &finished},
			{ID: "dep-5", Status: store.DeployLive, FinishedAt: &finished},
		},
	},
		app("over", appv1alpha1.TypeWebService, "free", "", nil),
		app("under", appv1alpha1.TypeWebService, "free", "", nil),
		app("paid", appv1alpha1.TypeWebService, "starter", "", nil),
		app("private", appv1alpha1.TypePrivateService, "starter", "", nil),
		app("site", appv1alpha1.TypeStaticSite, "free", "", nil),
		app("deploying", appv1alpha1.TypeWebService, "starter", "free", nil),
		app("queued", appv1alpha1.TypeWebService, "starter", "free", nil),
		app("deployed", appv1alpha1.TypeWebService, "starter", "free", nil),
		app("user", appv1alpha1.TypeWebService, "free", "", map[string]string{core.AnnotUserSuspended: "2026-12-04T00:00:00Z"}),
	)
	for range 2 { // a second sweep changes nothing
		sweep(t, sw)
	}
	if m.window != 24*time.Hour {
		t.Errorf("the meter was read over %s, want a rolling day", m.window)
	}
	for _, name := range []string{"over", "deployed"} {
		got := get(t, cl, name)
		if !got.Spec.Suspended || got.Annotations[core.AnnotHighEgressSuspended] != "2026-12-05T10:00:00Z" {
			t.Errorf("%s must be suspended for its high egress: suspended=%v %v", name, got.Spec.Suspended, got.Annotations)
		}
		if s := core.AppSuspenders(got); len(s) != 1 || s[0] != core.SuspenderBilling {
			t.Errorf("%s suspenders = %v, want [billing]", name, s)
		}
	}
	for _, name := range []string{"under", "paid", "private", "site", "deploying", "queued"} {
		if got := get(t, cl, name); got.Spec.Suspended {
			t.Errorf("%s must keep running: %v", name, got.Annotations)
		}
	}
	// An owner's suspension takes the hold beside its own (w5/m776).
	if got := get(t, cl, "user"); got.Annotations[core.AnnotHighEgressSuspended] == "" || !got.UserSuspended() {
		t.Errorf("an owner's suspension = %v, want the high-egress hold beside the owner's", got.Annotations)
	}
}

// No day or month turn lifts the suspension: only running a paid plan does,
// and the lift leaves another hold (its owner's) in place.
func TestOnlyAPaidPlanLiftsTheSuspension(t *testing.T) {
	now := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	held := map[string]string{core.AnnotHighEgressSuspended: "2026-12-05T10:00:00Z"}
	m := &meter{sent: map[string]int64{}}
	sw, cl := newSweeper(t, &now, m, nil,
		app("free", appv1alpha1.TypeWebService, "free", "", held),
		app("saved", appv1alpha1.TypeWebService, "starter", "free", held),
		app("paid", appv1alpha1.TypeWebService, "starter", "starter", held),
		app("both", appv1alpha1.TypeWebService, "starter", "starter",
			map[string]string{core.AnnotHighEgressSuspended: "2026-12-05T10:00:00Z", core.AnnotUserSuspended: "2026-12-05T09:00:00Z"}),
	)
	now = time.Date(2027, 1, 2, 0, 0, 0, 0, time.UTC) // a month later, nothing sent since
	sweep(t, sw)
	for _, name := range []string{"free", "saved"} {
		if got := get(t, cl, name); !got.Spec.Suspended || got.Annotations[core.AnnotHighEgressSuspended] == "" {
			t.Errorf("%s still runs Free and must stay suspended: %v", name, got.Annotations)
		}
	}
	if got := get(t, cl, "paid"); got.Spec.Suspended || got.Annotations[core.AnnotHighEgressSuspended] != "" {
		t.Errorf("a service on a paid plan must be resumed: suspended=%v %v", got.Spec.Suspended, got.Annotations)
	}
	if got := get(t, cl, "both"); !got.Spec.Suspended || got.Annotations[core.AnnotHighEgressSuspended] != "" || !got.UserSuspended() {
		t.Errorf("the lift must leave the owner's hold: suspended=%v %v", got.Spec.Suspended, got.Annotations)
	}
}

// An unread meter suspends nothing, but a paid plan still lifts.
func TestAFailedReadSuspendsNothing(t *testing.T) {
	now := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	m := &meter{sent: map[string]int64{"over": 50 * threshold}, err: errors.New("prometheus: status 503")}
	sw, cl := newSweeper(t, &now, m, nil,
		app("over", appv1alpha1.TypeWebService, "free", "", nil),
		app("paid", appv1alpha1.TypeWebService, "starter", "", map[string]string{core.AnnotHighEgressSuspended: "2026-12-05T09:00:00Z"}),
	)
	if err := sw.SweepOnce(context.Background()); err == nil {
		t.Fatal("a failed read must be reported")
	}
	if get(t, cl, "over").Spec.Suspended {
		t.Error("an unread meter must suspend nothing")
	}
	if get(t, cl, "paid").Spec.Suspended {
		t.Error("a paid plan must lift the suspension without the meter")
	}
}

func TestThresholdDefaultsToTenGiB(t *testing.T) {
	if got := (&Sweeper{}).threshold(); got != 10*1024*1024*1024 {
		t.Errorf("default threshold = %d", got)
	}
	if got := (&Sweeper{ThresholdBytes: 5}).threshold(); got != 5 {
		t.Errorf("configured threshold = %d", got)
	}
}
