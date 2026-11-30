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

package store

import (
	"context"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// A downgrade below Pro disables the workspace's own login enforcement
// (Render lists "2FA and Google login enforcement disabled"): every plan write
// goes through updateTenantPlanTx, so a move to Hobby clears both flags while
// a move between plans that allow them keeps them. The enforcement gate reads
// the flags with no plan check, so leaving them set would strand a Pro-only
// requirement on the new plan.
func TestPGLoginEnforcementIsClearedByAMoveBelowPro(t *testing.T) {
	st := newReplayTestStore(t)
	ctx := context.Background()
	ws, err := st.CreateTenant(ctx, "ws-login-enforcement", PlanPro)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), ws.ID) })

	if _, _, err := st.SetTenantRequireTwoFactor(ctx, ws.ID, true); err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.SetTenantRequireGoogleLogin(ctx, ws.ID, true); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpdateTenantPlan(ctx, ws.ID, PlanScale); err != nil {
		t.Fatal(err)
	}
	if got, err := st.GetTenant(ctx, ws.ID); err != nil || !got.RequireTwoFactor || !got.RequireGoogleLogin {
		t.Fatalf("after pro->scale = (%+v, %v); want both requirements kept", got, err)
	}
	if _, err := st.UpdateTenantPlan(ctx, ws.ID, PlanHobby); err != nil {
		t.Fatal(err)
	}
	if got, err := st.GetTenant(ctx, ws.ID); err != nil || got.RequireTwoFactor || got.RequireGoogleLogin {
		t.Fatalf("after scale->hobby = (%+v, %v); want both requirements cleared", got, err)
	}
	if r, err := st.LoginRequirements(ctx, ws.ID); err != nil || r.Any() {
		t.Fatalf("LoginRequirements after scale->hobby = (%+v, %v); want none", r, err)
	}

	// A move back up keeps whatever the flags hold (here: cleared).
	if _, err := st.UpdateTenantPlan(ctx, ws.ID, PlanPro); err != nil {
		t.Fatal(err)
	}
	if got, err := st.GetTenant(ctx, ws.ID); err != nil || got.RequireTwoFactor || got.RequireGoogleLogin {
		t.Fatalf("after hobby->pro = (%+v, %v); want the cleared flags kept", got, err)
	}
	if _, _, err := st.SetTenantRequireTwoFactor(ctx, ws.ID, true); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpdateTenantPlan(ctx, ws.ID, PlanHobby); err != nil {
		t.Fatal(err)
	}
	if r, err := st.LoginRequirements(ctx, ws.ID); err != nil || r != (core.LoginRequirements{}) {
		t.Fatalf("LoginRequirements after re-enabling then hobby = (%+v, %v); want none", r, err)
	}
}
