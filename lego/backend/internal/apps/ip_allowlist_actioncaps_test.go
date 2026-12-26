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

// TestActionCapabilities_IPAllowListNamesTheScalePlanGate: the
// update_ip_allow_list row reads ready exactly when SetIPAllowList would
// accept the save the affordance exists to make. The verb refuses a
// restricting list below the Scale workspace plan
// (RequireServiceInboundIPRules), so on an open list the row names
// scale_plan_required there; a list that already restricts (a legacy rule)
// stays ready, because opening it with the allow-all rule is accepted on
// every plan and is the only save below Scale the panel still offers. No
// plan applying reads ready, as the verb degrades open; a plan that cannot
// be read names unavailable, as the verb refuses then too. Every cell runs
// the real verb on its canonical payload.
func TestActionCapabilities_IPAllowListNamesTheScalePlanGate(t *testing.T) {
	office := []core.IPAllowListEntry{{CIDRBlock: "203.0.113.0/24", Description: "vpn"}}
	cells := []struct {
		name        string
		plan        string
		planErr     bool
		noPlan      bool
		legacy      bool // the saved list already restricts
		payload     []core.IPAllowListEntry
		wantPrecond string
		wantVerbErr bool
	}{
		{"hobby, open list, restricting save", "hobby", false, false, false, office, core.PrecondScalePlanRequired, true},
		{"pro, open list, restricting save", "pro", false, false, false, office, core.PrecondScalePlanRequired, true},
		{"scale, open list, restricting save", "scale", false, false, false, office, "", false},
		{"enterprise, open list, restricting save", "enterprise", false, false, false, office, "", false},
		{"pro, legacy restricting list, opening save", "pro", false, false, true, core.UnrestrictedAllowList(), "", false},
		{"no plan applies, open list, restricting save", "", false, true, false, office, "", false},
		{"plan unreadable, open list", "", true, false, false, office, core.PrecondUnavailable, true},
	}
	for _, tc := range cells {
		t.Run(tc.name, func(t *testing.T) {
			a := managedApp("web", "srv-1")
			a.Labels[core.LabelTenant] = "tea-a"
			a.Spec.Type = appv1alpha1.TypeWebService
			if tc.legacy {
				a.Spec.SetIPAllowListEntries(core.AllowListToSpec(core.AllowListFromCIDRs([]string{"203.0.113.0/24"})))
			}
			svc, _ := newService(&recordingStore{}, a)
			svc.Workspace = fakeWorkspace{"user-a": "tea-a"}
			asAdmin(svc)
			if tc.planErr {
				svc.Plans = core.WorkspacePlanFunc(func(context.Context, string) (string, error) {
					return "", errors.New("plan store down")
				})
			} else if !tc.noPlan {
				withWorkspacePlan(svc, tc.plan)
			}
			ctx := ctxAs("user-a")
			acts, err := svc.ActionCapabilities(ctx, "web")
			if err != nil {
				t.Fatalf("ActionCapabilities: %v", err)
			}
			got := actionByID(t, acts, core.ActionUpdateIPAllowList)
			if got.Outcome != core.DecisionAllowed {
				t.Fatalf("update_ip_allow_list = %+v, want allowed", got)
			}
			if got.Precondition != tc.wantPrecond {
				t.Errorf("update_ip_allow_list precondition = %q, want %q", got.Precondition, tc.wantPrecond)
			}
			if _, verbErr := svc.SetIPAllowList(ctx, "web", tc.payload); (verbErr != nil) != tc.wantVerbErr {
				t.Errorf("SetIPAllowList err = %v, wantErr %t (precondition %q)", verbErr, tc.wantVerbErr, got.Precondition)
			}
		})
	}
}
