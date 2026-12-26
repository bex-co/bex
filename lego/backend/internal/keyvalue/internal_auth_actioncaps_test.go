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

// TestActionCapabilities_EnableInternalAuthNamesItsOwnGate: enabling internal
// authentication is its own decision, not the shared update_ip_allow_list
// row's (#633): the verb meets the dunning gate while auth is off, and is a
// no-op (open even under enforcement, and to a Developer on a protected
// member) once auth is on. The allow-list row stays ready under enforcement,
// because withdrawing external access stays open there. Every cell runs the
// real verbs.
func TestActionCapabilities_EnableInternalAuthNamesItsOwnGate(t *testing.T) {
	setup := func(authOn, protected bool, authz core.Checker) (*Service, *appv1alpha1.KeyValue) {
		kv := billedKeyValue(delinquentWorkspace, func(kv *appv1alpha1.KeyValue) {
			kv.Spec.InternalAuth = authOn
			publicWithRules(kv)
			if protected {
				kv.Labels[core.LabelEnvironment] = "env-production"
			}
		})
		svc, _, _ := protectedKeyValueService(kv)
		svc.Workspace = fakeWorkspace{"user-a": delinquentWorkspace}
		svc.Billing = enforcedBilling{delinquentWorkspace: true}
		svc.Authz = authz
		return svc, kv
	}
	ctx := ctxAsCaller()

	// Under enforcement, auth off: the enable row names billing_blocked and
	// the verb refuses the same way; the allow-list row stays ready and
	// emptying the list (withdrawing access) succeeds.
	svc, kv := setup(false, false, allowAllRelations{})
	acts, err := svc.ActionCapabilities(ctx, kv.Name)
	if err != nil {
		t.Fatalf("ActionCapabilities: %v", err)
	}
	if got := actionByID(t, acts, core.ActionEnableInternalAuth); got.Outcome != core.DecisionAllowed || got.Precondition != core.PrecondBillingBlocked {
		t.Errorf("enforced, auth off: enable_internal_auth = %+v, want allowed/billing_blocked", got)
	}
	if got := actionByID(t, acts, core.ActionUpdateIPAllowList); got.Precondition != "" {
		t.Errorf("enforced: update_ip_allow_list = %+v, want ready (withdrawing access stays open)", got)
	}
	if _, err := svc.EnableInternalAuth(ctx, kv.Name); !errors.Is(err, core.ErrBillingEnforced) {
		t.Errorf("enforced, auth off: EnableInternalAuth = %v, want ErrBillingEnforced", err)
	}
	if _, err := svc.SetIPAllowList(ctx, kv.Name, []core.IPAllowListEntry{}); err != nil {
		t.Errorf("enforced: emptying the allow list = %v, want allowed", err)
	}

	// Under enforcement, auth on: enabling again is a no-op the verb answers
	// before either gate, so the row reads ready and the verb succeeds.
	svc, kv = setup(true, false, allowAllRelations{})
	acts, err = svc.ActionCapabilities(ctx, kv.Name)
	if err != nil {
		t.Fatalf("ActionCapabilities: %v", err)
	}
	if got := actionByID(t, acts, core.ActionEnableInternalAuth); got.Outcome != core.DecisionAllowed || got.Precondition != "" {
		t.Errorf("enforced, auth on: enable_internal_auth = %+v, want allowed and ready", got)
	}
	if _, err := svc.EnableInternalAuth(ctx, kv.Name); err != nil {
		t.Errorf("enforced, auth on: EnableInternalAuth = %v, want the no-op view", err)
	}

	// Protected member, Developer: auth off the verb refuses for want of an
	// Admin and the row says so; auth on the verb no-ops before the
	// protection check, so the row reads allowed.
	svc, kv = setup(false, true, denyWorkspaceManage{})
	acts, err = svc.ActionCapabilities(ctx, kv.Name)
	if err != nil {
		t.Fatalf("ActionCapabilities: %v", err)
	}
	if got := actionByID(t, acts, core.ActionEnableInternalAuth); got.Outcome != core.DecisionDenied || got.Reason != core.ReasonProtectedEnvironmentAdmin {
		t.Errorf("protected developer, auth off: enable_internal_auth = %+v, want denied/protected_environment_admin", got)
	}
	if _, err := svc.EnableInternalAuth(ctx, kv.Name); !errors.Is(err, core.ErrForbidden) {
		t.Errorf("protected developer, auth off: EnableInternalAuth = %v, want ErrForbidden", err)
	}

	svc, kv = setup(true, true, denyWorkspaceManage{})
	acts, err = svc.ActionCapabilities(ctx, kv.Name)
	if err != nil {
		t.Fatalf("ActionCapabilities: %v", err)
	}
	if got := actionByID(t, acts, core.ActionEnableInternalAuth); got.Outcome != core.DecisionAllowed || got.Precondition != "" {
		t.Errorf("protected developer, auth on: enable_internal_auth = %+v, want allowed and ready (the verb no-ops first)", got)
	}
	if _, err := svc.EnableInternalAuth(ctx, kv.Name); err != nil {
		t.Errorf("protected developer, auth on: EnableInternalAuth = %v, want the no-op view", err)
	}

	// Healthy workspace, auth off: ready, and the verb enables.
	kv = billedKeyValue(healthyWorkspace)
	svc, _, _ = protectedKeyValueService(kv)
	svc.Workspace = fakeWorkspace{"user-a": healthyWorkspace}
	svc.Authz = allowAllRelations{}
	acts, err = svc.ActionCapabilities(ctx, kv.Name)
	if err != nil {
		t.Fatalf("ActionCapabilities: %v", err)
	}
	if got := actionByID(t, acts, core.ActionEnableInternalAuth); got.Outcome != core.DecisionAllowed || got.Precondition != "" {
		t.Errorf("healthy, auth off: enable_internal_auth = %+v, want allowed and ready", got)
	}
	if _, err := svc.EnableInternalAuth(ctx, kv.Name); err != nil {
		t.Errorf("healthy, auth off: EnableInternalAuth = %v, want enabled", err)
	}
}
