/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the Apache License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package apps

import (
	"context"
	"errors"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func TestScaleDownUnderBillingEnforcement(t *testing.T) {
	app := tenantApp("web", "tea-a")
	app.Spec.Tier, app.Spec.Replicas = "starter", 5
	app.Labels[store.LabelManagedBy], app.Labels[store.LabelAppID] = store.ManagedByValue, "srv-test"
	svc, cl := newTenantService(fakeWorkspace{"identity-a": "tea-a"}, app)
	recorder := &recordingStore{}
	svc.Store = recorder
	gate := &enforcingBillingGate{enforced: "tea-a"}
	svc.Billing = gate
	ctx := paidGateContext()
	if v, err := svc.Scale(ctx, "web", 2); err != nil || v.Replicas != 2 {
		t.Fatalf("Scale 5 → 2: replicas=%d, err=%v", v.Replicas, err)
	}
	key := client.ObjectKeyFromObject(app)
	var before, after appv1alpha1.App
	if err := cl.Get(ctx, key, &before); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Scale(ctx, "web", 2); err != nil {
		t.Fatalf("Scale 2 → 2: %v", err)
	}
	if _, err := svc.Scale(ctx, "web", 3); !errors.Is(err, core.ErrBillingEnforced) {
		t.Fatalf("Scale 2 → 3: %v, want billing refusal", err)
	}
	if err := cl.Get(ctx, key, &after); err != nil {
		t.Fatal(err)
	}
	if len(gate.calls) != 1 || len(recorder.replicasCalls) != 1 || !reflect.DeepEqual(before, after) {
		t.Fatalf("repeat or refused growth mutated state: billing calls=%v, replica writes=%v, CR changed=%v",
			gate.calls, recorder.replicasCalls, !reflect.DeepEqual(before, after))
	}
}

// An invalid increase is a 400 on its own merits, never masked by the
// dunning refusal: scale validates the requested count (1..MaxReplicas and
// the plan's instance cap) before the billing gate, as its type and disk
// checks already ran before it and as UpdateDisk's validation does (#486).
// A valid increase still meets the gate.
func TestScaleInvalidIncreaseMeetsNoBillingGate(t *testing.T) {
	seed := func(tier string, replicas int32) (*Service, *enforcingBillingGate) {
		app := tenantApp("web", "tea-a")
		app.Spec.Tier, app.Spec.Replicas = tier, replicas
		app.Labels[store.LabelManagedBy], app.Labels[store.LabelAppID] = store.ManagedByValue, "srv-test"
		svc, _ := newTenantService(fakeWorkspace{"identity-a": "tea-a"}, app)
		gate := &enforcingBillingGate{enforced: "tea-a"}
		svc.Billing = gate
		return svc, gate
	}
	ctx := paidGateContext()

	t.Run("count above the maximum", func(t *testing.T) {
		svc, gate := seed("starter", 1)
		if _, err := svc.Scale(ctx, "web", store.MaxReplicas+1); !errors.Is(err, core.ErrBadRequest) || errors.Is(err, core.ErrBillingEnforced) {
			t.Fatalf("Scale above max under enforcement = %v, want the 400 validation refusal", err)
		}
		if len(gate.calls) != 0 {
			t.Fatalf("invalid increase consulted the billing gate: %v", gate.calls)
		}
	})

	t.Run("count above the plan cap", func(t *testing.T) {
		svc, gate := seed("free", 1)
		if _, err := svc.Scale(ctx, "web", 2); !errors.Is(err, core.ErrBadRequest) || errors.Is(err, core.ErrBillingEnforced) {
			t.Fatalf("Scale above the free cap under enforcement = %v, want the 400 cap refusal", err)
		}
		if len(gate.calls) != 0 {
			t.Fatalf("over-cap increase consulted the billing gate: %v", gate.calls)
		}
	})

	t.Run("valid increase still meets the gate", func(t *testing.T) {
		svc, gate := seed("starter", 1)
		if _, err := svc.Scale(ctx, "web", 2); !errors.Is(err, core.ErrBillingEnforced) {
			t.Fatalf("valid increase under enforcement = %v, want ErrBillingEnforced", err)
		}
		if len(gate.calls) != 1 {
			t.Fatalf("valid increase consulted the billing gate %d times, want 1", len(gate.calls))
		}
	})
}

func TestScaleUsesSavedCountWhenTheAppProjectionLags(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	if err := store.Migrate(uri); err != nil {
		t.Fatal(err)
	}
	ctx := paidGateContext()
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	st := store.NewPGStore(pool)
	ws, err := st.CreateWorkspace(ctx, "dunning-scale-"+id.New(id.Owner), store.PlanPro, "identity-a")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), ws.ID) })
	row, err := st.CreateApp(ctx, store.App{TenantID: ws.ID, Name: "web", Image: "nginx:1", Tier: "starter", Port: 80, Replicas: 2})
	if err != nil {
		t.Fatal(err)
	}
	rowUpdatedAt := func() time.Time {
		t.Helper()
		var stamp time.Time
		if err := pool.QueryRow(ctx, `SELECT updated_at FROM apps WHERE id = $1`, row.ID).Scan(&stamp); err != nil {
			t.Fatal(err)
		}
		return stamp
	}
	before := rowUpdatedAt()
	app := tenantApp("web", ws.ID)
	app.Spec.Tier, app.Spec.Replicas = "starter", 5
	app.Labels[store.LabelManagedBy], app.Labels[store.LabelAppID] = store.ManagedByValue, row.ID
	svc, _ := newTenantService(fakeWorkspace{"identity-a": ws.ID}, app)
	svc.Store = st
	svc.Billing = &enforcingBillingGate{enforced: ws.ID}
	sink := &captureAuditSink{}
	svc.Audit = sink

	if _, err := svc.Scale(ctx, "web", 3); !errors.Is(err, core.ErrBillingEnforced) {
		t.Fatalf("saved 2 → 3 with a stale CR at 5: %v, want billing refusal", err)
	}
	if v, err := svc.Scale(ctx, "web", 2); err != nil || v.Replicas != 2 {
		t.Fatalf("retry of the saved count: %d, %v", v.Replicas, err)
	}
	got, err := st.GetApp(ctx, row.ID)
	stamp := rowUpdatedAt()
	if err != nil || got.Replicas != 2 || !stamp.Equal(before) || sink.countVerb(core.AuditVerbScale) != 0 {
		t.Fatalf("repair changed saved intent or emitted a resize: replicas=%d, updatedAt=%v, events=%d, err=%v",
			got.Replicas, stamp, sink.countVerb(core.AuditVerbScale), err)
	}
	if _, err := svc.Scale(ctx, "web", 1); err != nil {
		t.Fatal(err)
	}
	got, err = st.GetApp(ctx, row.ID)
	if err != nil || got.Replicas != 1 || sink.countVerb(core.AuditVerbScale) != 1 {
		t.Fatalf("reduction: replicas=%d, events=%d, err=%v", got.Replicas, sink.countVerb(core.AuditVerbScale), err)
	}
}

func TestIdenticalAutoscalingLeavesAppUntouched(t *testing.T) {
	app := paidWebApp("web")
	app.Spec.Autoscaling = &appv1alpha1.AutoscalingSpec{
		Enabled: true, MinReplicas: 1, MaxReplicas: 3, TargetCPUPercent: new(int32(60)), DisabledMemoryPercent: new(int32(70)),
	}
	resourcemeta.Touch(app, time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC))
	svc, cl := newService(nil, app)
	sink := &captureAuditSink{}
	svc.Audit = sink
	before := getApp(t, cl, "web")
	req := SetAutoscalingRequest{MinInstances: 1, MaxInstances: 3, TargetCPUPercent: new(int32(60))}
	if _, err := svc.SetAutoscaling(t.Context(), "web", req); err != nil {
		t.Fatal(err)
	}
	if got := getApp(t, cl, "web"); !reflect.DeepEqual(got, before) {
		t.Fatalf("equal autoscaling patched the App: rv %s → %s, update time %s → %s", before.ResourceVersion,
			got.ResourceVersion, resourcemeta.UpdatedAt(before), resourcemeta.UpdatedAt(got))
	}
	req.DisabledMemoryPercent = new(int32(75))
	if _, err := svc.SetAutoscaling(t.Context(), "web", req); err != nil {
		t.Fatal(err)
	}
	got := getApp(t, cl, "web")
	if p := got.Spec.Autoscaling.DisabledMemoryPercent; p == nil || *p != 75 || resourcemeta.UpdatedAt(got) == resourcemeta.UpdatedAt(before) {
		t.Fatalf("a changed kept percentage was not saved: %+v", got.Spec.Autoscaling)
	}
	if len(sink.events) != 0 {
		t.Fatalf("exact repeat and kept-only edit emitted %d audit events", len(sink.events))
	}
}

// Enabling or changing autoscaling grows billable replicas, so it goes through
// the same dunning gate as Scale: a workspace under enforcement cannot grow
// spend via autoscaling while a manual scale-up is refused. Turning it off or
// re-sending identical settings stays allowed, so a dunning workspace can shed
// spend and an unchanged Blueprint sync keeps applying. (enforcingBillingGate
// stands in for a Stripe dunning lifecycle in blueprint_billing_enforcement_test.go.)
func TestAutoscalingEnableIsRefusedUnderBillingEnforcement(t *testing.T) {
	enforcedService := func(t *testing.T, gate *enforcingBillingGate) (*Service, context.Context) {
		t.Helper()
		app := tenantApp("web", "tea-a")
		app.Spec.Type = appv1alpha1.TypeWebService
		app.Spec.Tier = "starter"
		svc, _ := newTenantService(fakeWorkspace{"identity-a": "tea-a"}, app)
		svc.Billing = gate
		return svc, paidGateContext()
	}
	enable := SetAutoscalingRequest{MinInstances: 1, MaxInstances: 3, TargetCPUPercent: ptr.To(int32(60))}

	t.Run("Scale is refused, the sibling spend gate", func(t *testing.T) {
		svc, ctx := enforcedService(t, &enforcingBillingGate{enforced: "tea-a"})
		if _, err := svc.Scale(ctx, "web", 3); !errors.Is(err, core.ErrBillingEnforced) {
			t.Fatalf("enforced Scale err = %v, want ErrBillingEnforced", err)
		}
	})

	t.Run("enable refused, nothing stored", func(t *testing.T) {
		svc, ctx := enforcedService(t, &enforcingBillingGate{enforced: "tea-a"})
		if _, err := svc.SetAutoscaling(ctx, "web", enable); !errors.Is(err, core.ErrBillingEnforced) {
			t.Fatalf("enforced SetAutoscaling err = %v, want ErrBillingEnforced", err)
		}
		var got appv1alpha1.App
		if err := svc.Client.Get(context.Background(), client.ObjectKey{Namespace: "tea-a", Name: "web"}, &got); err != nil {
			t.Fatal(err)
		}
		if got.Spec.Autoscaling != nil {
			t.Fatalf("a refused enable stored %+v", got.Spec.Autoscaling)
		}
	})

	t.Run("good standing enables", func(t *testing.T) {
		svc, ctx := enforcedService(t, &enforcingBillingGate{enforced: "tea-other"})
		if _, err := svc.SetAutoscaling(ctx, "web", enable); err != nil {
			t.Fatalf("good-standing SetAutoscaling: %v", err)
		}
	})

	t.Run("disable still works under enforcement", func(t *testing.T) {
		gate := &enforcingBillingGate{enforced: "tea-other"}
		svc, ctx := enforcedService(t, gate)
		if _, err := svc.SetAutoscaling(ctx, "web", enable); err != nil {
			t.Fatalf("good-standing SetAutoscaling: %v", err)
		}
		gate.enforced = "tea-a"
		if err := svc.DeleteAutoscaling(ctx, "web"); err != nil {
			t.Fatalf("enforced DeleteAutoscaling err = %v, want nil", err)
		}
	})

	t.Run("identical re-send still works under enforcement", func(t *testing.T) {
		gate := &enforcingBillingGate{enforced: "tea-other"}
		svc, ctx := enforcedService(t, gate)
		if _, err := svc.SetAutoscaling(ctx, "web", enable); err != nil {
			t.Fatalf("good-standing SetAutoscaling: %v", err)
		}
		gate.enforced = "tea-a"
		if _, err := svc.SetAutoscaling(ctx, "web", enable); err != nil {
			t.Fatalf("enforced identical re-send err = %v, want nil", err)
		}
	})

	t.Run("changed settings refused under enforcement", func(t *testing.T) {
		gate := &enforcingBillingGate{enforced: "tea-other"}
		svc, ctx := enforcedService(t, gate)
		if _, err := svc.SetAutoscaling(ctx, "web", enable); err != nil {
			t.Fatalf("good-standing SetAutoscaling: %v", err)
		}
		gate.enforced = "tea-a"
		grown := enable
		grown.MaxInstances = 5
		if _, err := svc.SetAutoscaling(ctx, "web", grown); !errors.Is(err, core.ErrBillingEnforced) {
			t.Fatalf("enforced settings change err = %v, want ErrBillingEnforced", err)
		}
		var got appv1alpha1.App
		if err := svc.Client.Get(context.Background(), client.ObjectKey{Namespace: "tea-a", Name: "web"}, &got); err != nil {
			t.Fatal(err)
		}
		if got.Spec.Autoscaling == nil || got.Spec.Autoscaling.MaxReplicas != 3 {
			t.Fatalf("a refused change rewrote the policy: %+v", got.Spec.Autoscaling)
		}
	})
}
