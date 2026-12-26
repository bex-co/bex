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
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestActionCapabilities_MaintenanceToggleNamesThePlanGate: the toggle row
// reads ready exactly when SetMaintenanceMode would not refuse the toggle on
// plan grounds. The verb refuses turning Maintenance Mode on (or keeping a
// page URL) without a paid saved plan (validateMaintenanceEligibility) and
// while a paid saved plan still awaits its deploy (maintenancePendingPlanError);
// the projection named neither, so a client binding an affordance straight to
// the capability response enabled a switch the click then refused with 400.
// Turning it off is never plan-refused, so an enabled service's row stays ready.
func TestActionCapabilities_MaintenanceToggleNamesThePlanGate(t *testing.T) {
	web := func(saved, running string, enabled bool) *appv1alpha1.App {
		a := managedApp("web", "srv-1")
		a.Spec.Type, a.Spec.Tier = appv1alpha1.TypeWebService, saved
		a.Status.ServedTier = running
		if enabled {
			a.Spec.MaintenanceMode = &appv1alpha1.MaintenanceModeSpec{Enabled: true}
		}
		return a
	}
	cells := []struct {
		name        string
		app         *appv1alpha1.App
		untiered    bool // the stored tier is "" (captured before seeding defaults it)
		turnOn      bool // the toggle direction the row is judged in
		wantPrecond string
		wantRefused bool
	}{
		{"free saved and running, off", web("free", "free", false), false, true, core.PrecondPaidPlanRequired, true},
		{"untiered saved and running, off", web("", "", false), true, true, core.PrecondPaidPlanRequired, true},
		{"paid saved over a free release, off", web("standard", "free", false), false, true, core.PrecondPaidPlanRequired, true},
		{"free saved under a paid release, off", web("free", "standard", false), false, true, core.PrecondPaidPlanRequired, true},
		{"paid saved and running, off", web("standard", "standard", false), false, true, "", false},
		{"paid saved and running, on", web("standard", "standard", true), false, false, "", false},
	}
	for _, tc := range cells {
		t.Run(tc.name, func(t *testing.T) {
			svc, cl := newService(&recordingStore{}, tc.app)
			asAdmin(svc)
			ctx := ctxAs("user-a")
			if tc.untiered {
				// The fake client defaults an empty tier on seeding, as the
				// API server does; an untiered CR is spelled by clearing the
				// tier after it lands (disks_test.go's untiered cell).
				live := getApp(t, cl, "web")
				live.Spec.Tier = ""
				if err := cl.Update(context.Background(), live); err != nil {
					t.Fatalf("clear tier: %v", err)
				}
			}

			acts, err := svc.ActionCapabilities(ctx, "web")
			if err != nil {
				t.Fatalf("ActionCapabilities: %v", err)
			}
			got := actionByID(t, acts, core.ActionToggleMaintenanceMode)
			if got.Outcome != core.DecisionAllowed {
				t.Fatalf("toggle = %+v, want allowed (the plan gate is a precondition, not a denial)", got)
			}
			if got.Precondition != tc.wantPrecond {
				t.Errorf("toggle precondition = %q, want %q", got.Precondition, tc.wantPrecond)
			}

			// The real verb, in the toggle's direction and with the payload a
			// toggling client sends (flipped enabled, current URI kept).
			current := maintenanceModeView(tc.app.Spec.MaintenanceMode)
			_, verbErr := svc.SetMaintenanceMode(ctx, "web", MaintenanceModeView{Enabled: tc.turnOn, URI: current.URI})
			if tc.wantRefused {
				if !errors.Is(verbErr, core.ErrBadRequest) {
					t.Fatalf("SetMaintenanceMode = %v, want ErrBadRequest as the precondition names", verbErr)
				}
				if got := getApp(t, cl, "web"); maintenanceModeView(got.Spec.MaintenanceMode) != current {
					t.Errorf("a refused toggle changed maintenance mode to %+v, want %+v",
						maintenanceModeView(got.Spec.MaintenanceMode), current)
				}
			} else if verbErr != nil {
				t.Errorf("SetMaintenanceMode = %v, want success as the ready row promises", verbErr)
			}
		})
	}
}
