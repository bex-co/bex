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

package deploys

import (
	"context"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w5/m930: every release a deploy verb opens records the plan it runs, the
// saved one, and Render's "Updated to a free compute plan" exactly when that
// plan is Free and the instances ran a paid one. Before, only a settings
// write marked the move, comparing two saved plans: a manual deploy that
// applied a Free plan saved through Update Service (w6/m609) never did, and a
// never-paid service moved back onto Free from a saved Starter did.
func TestADeployRecordsThePlanItRunsAndAMoveOntoFree(t *testing.T) {
	ctx := context.Background()
	for name, tc := range map[string]struct {
		saved, running string
		move           bool
	}{
		"Starter running, Free saved":                  {"free", "starter", true},
		"Free running, Free saved again after Starter": {"free", "free", false},
		"Free running, Starter saved":                  {"starter", "free", false},
		"Starter running, nothing waiting":             {"starter", "starter", false},
	} {
		t.Run(name, func(t *testing.T) {
			app := sampleApp("web", "srv-1")
			app.Spec.Type, app.Spec.Tier, app.Status.ServedTier = appv1alpha1.TypeWebService, tc.saved, tc.running
			svc, _ := newService(newFakeStore(), app)
			d, err := svc.Trigger(ctx, "web", TriggerParams{})
			if err != nil {
				t.Fatal(err)
			}
			if d.FreePlanTransition != tc.move {
				t.Errorf("manual deploy isTransitionToFreeTier = %v, want %v", d.FreePlanTransition, tc.move)
			}
			if row := mustDeploy(t, svc.Store.(*fakeStore), "srv-1", d.ID); row.Plan != tc.saved {
				t.Errorf("manual deploy plan = %q, want the saved %q", row.Plan, tc.saved)
			}
		})
	}
}

// A rollback runs the saved plan too, so the one that applies a Free plan
// saved on a Starter service moves it onto Free.
func TestARollbackOntoASavedFreePlanRecordsTheMove(t *testing.T) {
	ctx := context.Background()
	svc, ds, _, d2, _, _ := fourLiveDeploysOn(t, "free", "starter", appv1alpha1.TypeWebService)
	d, err := svc.Rollback(ctx, "web", d2.ID)
	if err != nil {
		t.Fatal(err)
	}
	if row := mustDeploy(t, ds, "srv-1", d.ID); row.Trigger != store.TriggerRollback || row.Plan != "free" || !row.FreePlanTransition {
		t.Fatalf("rollback row trigger %q, plan %q, move onto Free %v; want rollback, free, true", row.Trigger, row.Plan, row.FreePlanTransition)
	}
}
