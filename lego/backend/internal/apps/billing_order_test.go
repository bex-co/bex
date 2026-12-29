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

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestAddDiskRefusalsMeetNoBillingGate pins the AddDisk half of the invariant
// UpdateDisk already carries: an invalid name, mount path or size, and the
// already-has-a-disk conflict, are pure functions of the fetched service and
// the request, so they refuse on their own merits (400/conflict) before —
// and without consulting — the billing gate a valid attach meets. The valid
// control cell proves the same verb still meets the gate exactly once.
func TestAddDiskRefusalsMeetNoBillingGate(t *testing.T) {
	ctx := core.WithWorkspace(context.Background(), "tea-disks")

	for _, tc := range []struct {
		name      string
		mutate    func(a *appv1alpha1.App)
		diskName  string
		mountPath string
		sizeGB    int32
		want      error
	}{
		{name: "reserved mount path", diskName: "data", mountPath: "/etc", sizeGB: 10, want: core.ErrBadRequest},
		{name: "size over the 1TB cap", diskName: "data", mountPath: "/var/data", sizeGB: diskMaxSizeGB + 1, want: core.ErrBadRequest},
		{name: "empty name", diskName: "", mountPath: "/var/data", sizeGB: 10, want: core.ErrBadRequest},
		{name: "already has a disk", mutate: func(a *appv1alpha1.App) {
			a.Spec.Disk = &appv1alpha1.DiskSpec{Name: "first", MountPath: "/var/first", SizeGB: 10}
		}, diskName: "data", mountPath: "/var/data", sizeGB: 10, want: core.ErrConflict},
	} {
		t.Run(tc.name+" meets no billing gate", func(t *testing.T) {
			app := diskEligibleApp("web")
			if tc.mutate != nil {
				tc.mutate(app)
			}
			svc, _, st := newDiskService(app)
			gate := &enforcingBillingGate{enforced: "tea-disks"}
			svc.Billing = gate

			_, err := svc.AddDisk(ctx, "web", tc.diskName, tc.mountPath, tc.sizeGB)
			if !errors.Is(err, tc.want) {
				t.Fatalf("AddDisk = %v, want %v", err, tc.want)
			}
			if len(gate.calls) != 0 {
				t.Fatalf("refused AddDisk consulted the billing gate: %v", gate.calls)
			}
			if len(st.disks) != 0 {
				t.Fatalf("refused AddDisk wrote disks: %v", st.disks)
			}
		})
	}

	t.Run("valid attach meets the billing gate once", func(t *testing.T) {
		svc, _, _ := newDiskService(diskEligibleApp("web"))
		gate := &enforcingBillingGate{enforced: "tea-disks"}
		svc.Billing = gate

		_, err := svc.AddDisk(ctx, "web", "data", "/var/data", 10)
		if !errors.Is(err, core.ErrBillingEnforced) {
			t.Fatalf("AddDisk = %v, want ErrBillingEnforced", err)
		}
		if len(gate.calls) != 1 || gate.calls[0] != "tea-disks" {
			t.Fatalf("billing gate calls = %v, want [tea-disks]", gate.calls)
		}
	})
}

// TestSetPlanPureRefusalsMeetNoBillingGate pins the checkPlanPolicy half of the
// same invariant, as keyvalue.SetPlan and postgres.SetPlan already order it:
// the Free-plan maintenance-mode refusal and the instance-cap downgrade
// refusal are pure functions of the fetched service and the requested tier,
// so they refuse (400) before — and without consulting — the billing gate a
// genuine, otherwise-valid tier change meets. The same-tier cells keep the
// #483 exemption; the valid-change control meets the gate exactly once.
func TestSetPlanPureRefusalsMeetNoBillingGate(t *testing.T) {
	seed := func(t *testing.T, mutate func(a *appv1alpha1.App)) (*Service, *enforcingBillingGate) {
		t.Helper()
		app := tenantApp("web", "tea-a")
		app.Spec.Tier = "starter"
		app.Spec.Replicas = 1
		app.Labels[store.LabelManagedBy], app.Labels[store.LabelAppID] = store.ManagedByValue, "srv-test"
		if mutate != nil {
			mutate(app)
		}
		svc, _ := newTenantService(fakeWorkspace{"identity-a": "tea-a"}, app)
		gate := &enforcingBillingGate{enforced: "tea-a"}
		svc.Billing = gate
		return svc, gate
	}
	ctx := paidGateContext()

	t.Run("maintenance mode on blocks the free plan before billing", func(t *testing.T) {
		svc, gate := seed(t, func(a *appv1alpha1.App) {
			a.Spec.MaintenanceMode = &appv1alpha1.MaintenanceModeSpec{Enabled: true}
		})
		if _, err := svc.SetPlan(ctx, "web", "free"); !errors.Is(err, core.ErrBadRequest) {
			t.Fatalf("SetPlan(free) with maintenance on under enforcement = %v, want ErrBadRequest", err)
		}
		if len(gate.calls) != 0 {
			t.Fatalf("maintenance refusal consulted the billing gate: %v", gate.calls)
		}
	})

	t.Run("replicas over the free cap block the downgrade before billing", func(t *testing.T) {
		svc, gate := seed(t, func(a *appv1alpha1.App) {
			a.Spec.Replicas = 3 // the free tier's instance cap is 1
		})
		if _, err := svc.SetPlan(ctx, "web", "free"); !errors.Is(err, core.ErrBadRequest) {
			t.Fatalf("SetPlan(free) over the instance cap under enforcement = %v, want ErrBadRequest", err)
		}
		if len(gate.calls) != 0 {
			t.Fatalf("downgrade refusal consulted the billing gate: %v", gate.calls)
		}
	})

	t.Run("valid tier change meets the billing gate once", func(t *testing.T) {
		svc, gate := seed(t, nil)
		if _, err := svc.SetPlan(ctx, "web", "standard"); !errors.Is(err, core.ErrBillingEnforced) {
			t.Fatalf("SetPlan(standard) under enforcement = %v, want ErrBillingEnforced", err)
		}
		if len(gate.calls) != 1 {
			t.Fatalf("tier change consulted the billing gate %d times, want 1", len(gate.calls))
		}
	})

	t.Run("same-tier naming meets no billing gate", func(t *testing.T) {
		svc, gate := seed(t, func(a *appv1alpha1.App) {
			a.Spec.MaintenanceMode = &appv1alpha1.MaintenanceModeSpec{Enabled: true}
		})
		// Same tier: checkPlanPolicy's pure refusals judge the *requested* tier
		// (starter), so maintenance mode — refused only on a move to free —
		// does not block re-naming the plan already in effect.
		v, err := svc.SetPlan(ctx, "web", "starter")
		if err != nil {
			t.Fatalf("SetPlan(starter) on a starter service = %v, want the current view", err)
		}
		if v.Plan != renderPlanName("starter") {
			t.Fatalf("plan = %q, want %q", v.Plan, renderPlanName("starter"))
		}
		if len(gate.calls) != 0 {
			t.Fatalf("same-tier SetPlan consulted the billing gate: %v", gate.calls)
		}
	})
}
