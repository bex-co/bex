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

	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestSetPlanSameTierMeetsNoBillingGate pins the App half of the invariant
// the datastore PATCH fixes landed (#481, #482): billing and payment gates
// fire on the transitions they hold, not on a verb naming the plan already
// in effect. App SetPlan suppresses its plan_changed audit row on a
// same-tier set and the tier row write is distinct-from guarded, so a
// same-tier SetPlan (any spelling), its PATCH row, and its dry-run change
// nothing — under dunning enforcement or with no card on file they answer
// the current view, exactly as Scale's same-count and the datastore
// same-plan PATCH already do. A genuine tier change still meets both gates.
func TestSetPlanSameTierMeetsNoBillingGate(t *testing.T) {
	seed := func(tier string) (*Service, *enforcingBillingGate) {
		app := tenantApp("web", "tea-a")
		app.Spec.Tier = tier
		if tier == "free" {
			app.Spec.Replicas = 1 // the free instance cap planDowngradeError enforces
		}
		app.Labels[store.LabelManagedBy], app.Labels[store.LabelAppID] = store.ManagedByValue, "srv-test"
		svc, _ := newTenantService(fakeWorkspace{"identity-a": "tea-a"}, app)
		gate := &enforcingBillingGate{enforced: "tea-a"}
		svc.Billing = gate
		return svc, gate
	}
	ctx := paidGateContext()

	for _, tc := range []struct {
		name string
		tier string
		plan string
	}{
		{"same tier id", "starter", "starter"},
		{"same tier by underscore alias", "pro-plus", "pro_plus"},
		{"same tier by space spelling", "pro-plus", "pro plus"},
		{"same tier by spec id", "pro-plus", "4c-8g"},
		{"same free tier", "free", "free"},
	} {
		t.Run("SetPlan "+tc.name+" under enforcement", func(t *testing.T) {
			svc, gate := seed(tc.tier)
			v, err := svc.SetPlan(ctx, "web", tc.plan)
			if err != nil {
				t.Fatalf("SetPlan(%q) on a %q service under enforcement = %v, want the current view", tc.plan, tc.tier, err)
			}
			if want := renderPlanName(tc.tier); v.Plan != want {
				t.Fatalf("SetPlan(%q) left plan = %q, want %q (%s)", tc.plan, v.Plan, want, tc.tier)
			}
			if len(gate.calls) != 0 {
				t.Fatalf("same-tier SetPlan consulted the billing gate %d times, want 0", len(gate.calls))
			}
		})
	}

	t.Run("genuine tier change under enforcement is refused", func(t *testing.T) {
		svc, gate := seed("starter")
		if _, err := svc.SetPlan(ctx, "web", "standard"); !errors.Is(err, core.ErrBillingEnforced) {
			t.Fatalf("SetPlan(standard) under enforcement = %v, want ErrBillingEnforced", err)
		}
		if len(gate.calls) != 1 {
			t.Fatalf("tier change consulted the billing gate %d times, want 1", len(gate.calls))
		}
	})

	t.Run("PATCH plan row agrees", func(t *testing.T) {
		svc, gate := seed("starter")
		if _, err := svc.ApplyServicePatch(ctx, "web", ServicePatch{Plan: ptr.To("starter")}); err != nil {
			t.Fatalf("same-plan PATCH under enforcement = %v, want the current view", err)
		}
		if _, err := svc.ApplyServicePatch(ctx, "web", ServicePatch{Plan: ptr.To("standard")}); !errors.Is(err, core.ErrBillingEnforced) {
			t.Fatalf("plan-change PATCH under enforcement = %v, want ErrBillingEnforced", err)
		}
		if len(gate.calls) != 1 {
			t.Fatalf("PATCH rows consulted the billing gate %d times, want 1 (the genuine change only)", len(gate.calls))
		}
	})

	t.Run("dry-run agrees with the verb", func(t *testing.T) {
		svc, gate := seed("starter")
		if _, err := svc.SetPlanDryRun(ctx, "web", "starter"); err != nil {
			t.Fatalf("same-plan dry-run under enforcement = %v, want nil", err)
		}
		if _, err := svc.SetPlanDryRun(ctx, "web", "standard"); !errors.Is(err, core.ErrBillingEnforced) {
			t.Fatalf("plan-change dry-run under enforcement = %v, want ErrBillingEnforced", err)
		}
		if len(gate.calls) != 1 {
			t.Fatalf("dry-runs consulted the billing gate %d times, want 1 (the genuine change only)", len(gate.calls))
		}
	})

	t.Run("same paid tier meets no payment gate", func(t *testing.T) {
		svc, gate := seed("starter")
		svc.Billing = nil
		payment := &rejectingPaymentGate{}
		svc.Payment = payment
		if _, err := svc.SetPlan(ctx, "web", "starter"); err != nil {
			t.Fatalf("same-plan SetPlan with no card on file = %v, want the current view", err)
		}
		if _, err := svc.SetPlan(ctx, "web", "standard"); !errors.Is(err, core.ErrPaymentRequired) {
			t.Fatalf("plan-change SetPlan with no card = %v, want ErrPaymentRequired", err)
		}
		if len(payment.calls) != 1 || len(gate.calls) != 0 {
			t.Fatalf("payment calls = %v, billing calls = %v, want one payment consult (the genuine change) and no billing consult", payment.calls, gate.calls)
		}
	})

	t.Run("same free tier meets no all-plans payment gate", func(t *testing.T) {
		svc, _ := seed("free")
		svc.Billing = nil
		payment := &rejectingPaymentGate{}
		svc.Payment, svc.PaymentAllPlans = payment, true
		if _, err := svc.SetPlan(ctx, "web", "free"); err != nil {
			t.Fatalf("same-free-plan SetPlan cardless under all-plans = %v, want the current view", err)
		}
		if len(payment.calls) != 0 {
			t.Fatalf("same-plan SetPlan consulted the payment gate %d times, want 0", len(payment.calls))
		}
	})
}

// TestSetPlanSameTierStillRefusesUnknownAndPaused pins the boundary of the
// same-tier exemption: it exempts only the billing/payment gates. An
// unknown spelling is still refused, and a paused tier still refuses as a
// new selection (but not as the tier already saved, which the cell above
// exercises through the billing gate).
func TestSetPlanSameTierStillRefusesUnknownAndPaused(t *testing.T) {
	requirePausedProUltra(t)
	app := tenantApp("web", "tea-a")
	app.Spec.Tier = "starter"
	app.Labels[store.LabelManagedBy], app.Labels[store.LabelAppID] = store.ManagedByValue, "srv-test"
	svc, _ := newTenantService(fakeWorkspace{"identity-a": "tea-a"}, app)
	ctx := paidGateContext()
	if _, err := svc.SetPlan(ctx, "web", "gold"); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("SetPlan(gold) = %v, want ErrBadRequest", err)
	}
	if _, err := svc.SetPlan(ctx, "web", "pro-ultra"); err == nil || refusalCode(err) != InstanceTypeUnavailableCode {
		t.Fatalf("SetPlan(pro-ultra paused) = %v, want INSTANCE_TYPE_UNAVAILABLE", err)
	}
	var after appv1alpha1.App
	if got := svc.Client.Get(context.Background(), client.ObjectKeyFromObject(app), &after); got != nil {
		t.Fatalf("get after refusals: %v", got)
	}
	if after.Spec.Tier != "starter" {
		t.Fatalf("refused SetPlans left tier = %q, want starter", after.Spec.Tier)
	}
}
