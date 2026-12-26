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

package keyvalue

import (
	"errors"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestActionCapabilities_PrivateAllowListNamesItsBillingGate: a private
// store's allow-list editor exists to enable external access, and that save
// is the one DunningHolds holds under enforcement (a nonempty list publishes
// the store), so the row names billing_blocked there — the cell #633's
// closing noted reads ready while its only meaningful save is refused. A
// public store's row stays ready, because emptying its list (withdrawing
// external access) deliberately stays open under enforcement (#655). Every
// cell runs the real SetIPAllowList verb the dashboard saves through.
func TestActionCapabilities_PrivateAllowListNamesItsBillingGate(t *testing.T) {
	office := []core.IPAllowListEntry{{CIDRBlock: "198.51.100.0/24", Description: "vpn"}}
	setup := func(workspace string, mutate func(*appv1alpha1.KeyValue)) (*Service, *appv1alpha1.KeyValue) {
		if mutate == nil {
			mutate = func(*appv1alpha1.KeyValue) {}
		}
		kv := billedKeyValue(workspace, mutate)
		svc, _, _ := protectedKeyValueService(kv)
		svc.Workspace = fakeWorkspace{"user-a": workspace}
		svc.Billing = enforcedBilling{delinquentWorkspace: true}
		svc.Authz = allowAllRelations{}
		return svc, kv
	}
	ctx := ctxAsCaller()

	// Enforced, private: the row names the gate and the verb refuses the
	// same way, writing nothing.
	svc, kv := setup(delinquentWorkspace, nil)
	acts, err := svc.ActionCapabilities(ctx, kv.Name)
	if err != nil {
		t.Fatalf("ActionCapabilities: %v", err)
	}
	if got := actionByID(t, acts, core.ActionUpdateIPAllowList); got.Outcome != core.DecisionAllowed || got.Precondition != core.PrecondBillingBlocked {
		t.Errorf("enforced, private: update_ip_allow_list = %+v, want allowed/billing_blocked", got)
	}
	if _, err := svc.SetIPAllowList(ctx, kv.Name, office); !errors.Is(err, core.ErrBillingEnforced) {
		t.Errorf("enforced, private: SetIPAllowList = %v, want ErrBillingEnforced", err)
	}

	// Enforced, public with rules: the row stays ready and emptying the
	// list (withdrawing access) still succeeds, as #655 pins.
	svc, kv = setup(delinquentWorkspace, publicWithRules)
	acts, err = svc.ActionCapabilities(ctx, kv.Name)
	if err != nil {
		t.Fatalf("ActionCapabilities: %v", err)
	}
	if got := actionByID(t, acts, core.ActionUpdateIPAllowList); got.Precondition != "" {
		t.Errorf("enforced, public: update_ip_allow_list = %+v, want ready (withdrawing access stays open)", got)
	}
	if _, err := svc.SetIPAllowList(ctx, kv.Name, []core.IPAllowListEntry{}); err != nil {
		t.Errorf("enforced, public: emptying the allow list = %v, want allowed", err)
	}

	// Healthy, private: ready, and the verb publishes the store.
	svc, kv = setup(healthyWorkspace, nil)
	acts, err = svc.ActionCapabilities(ctx, kv.Name)
	if err != nil {
		t.Fatalf("ActionCapabilities: %v", err)
	}
	if got := actionByID(t, acts, core.ActionUpdateIPAllowList); got.Outcome != core.DecisionAllowed || got.Precondition != "" {
		t.Errorf("healthy, private: update_ip_allow_list = %+v, want allowed and ready", got)
	}
	if _, err := svc.SetIPAllowList(ctx, kv.Name, office); err != nil {
		t.Errorf("healthy, private: SetIPAllowList = %v, want allowed", err)
	}
}
