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
	"testing"

	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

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
