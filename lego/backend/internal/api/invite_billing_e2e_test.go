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

package api

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/billing"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/workspaces"
)

// TestInviteRefusedWhileTheWorkspaceNeedsPaymentInfoE2E is w10/071 against a
// real Postgres and OpenFGA, with the payment gate and the billing lifecycle
// production wires: as Render refuses an invite to a team that needs payment
// info, a Pro workspace with no payment method answers PAYMENT_REQUIRED and
// one billing enforcement holds answers BILLING_ENFORCED, on REST, GraphQL
// and MCP, and nothing is written. Once it has a card and owes nothing past
// its grace, it invites, until its payment method is removed (Render's
// PAYMENT_METHOD_REMOVED, w10/080).
func TestInviteRefusedWhileTheWorkspaceNeedsPaymentInfoE2E(t *testing.T) {
	e := newOrgE2E(t, func(b *core.Base, d *Deps) {
		st := d.MembersStore.(*store.PGStore)
		b.Billing, b.Payment = st, &billing.PaymentGate{Store: st}
	})
	ctx := context.Background()
	alice := e.person("alice")
	ws, err := e.st.CreateWorkspace(ctx, "pay-"+e.stamp, store.PlanPro, alice.Subject)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.st.DeleteTenant(context.Background(), ws.ID) })
	if err := e.fga.(workspaces.WorkspaceGranter).GrantWorkspaceAdmin(ctx, ws.ID, "user:"+alice.Subject); err != nil {
		t.Fatal(err)
	}
	addr := func(name string) string { return name + "-" + e.stamp + "@example.com" }

	refusedEverywhere := func(code string, status int) {
		t.Helper()
		out := e.gql(alice, fmt.Sprintf(`mutation { inviteWorkspaceMembers(workspaceId: %q, emails: [%q, %q], role: "DEVELOPER") { success } }`,
			ws.ID, addr("g1"), addr("g2")))
		if got := graphqlCode(out); got != code {
			t.Errorf("GraphQL invite answered %q, want %s: %v", got, code, out)
		}
		for _, body := range []string{
			fmt.Sprintf(`{"email": %q, "role": "DEVELOPER"}`, addr("r1")),
			fmt.Sprintf(`{"emails": [%q, %q], "role": "DEVELOPER"}`, addr("r1"), addr("r2")),
		} {
			if got, resp := restAs(t, e.srv, alice, http.MethodPost, "/v1/workspaces/"+ws.ID+"/members", body); got != status || resp["code"] != code {
				t.Errorf("REST invite %s = %d %v, want %d %s", body, got, resp, status, code)
			}
		}
		e.mcpRefused(alice, "invite_workspace_member", map[string]any{"workspaceId": ws.ID, "email": addr("m1"), "role": "DEVELOPER"}, code)
		if invs, err := e.st.ListUnacceptedInvites(ctx, ws.ID); err != nil || len(invs) != 0 {
			t.Fatalf("a refused invite wrote %+v %v, want nothing", invs, err)
		}
	}

	// No payment method on a paid plan (Render's PAYMENT_METHOD_REQUIRED),
	// with Render's errorCode on GraphQL.
	refusedEverywhere(core.PaymentRequiredCode, http.StatusPaymentRequired)
	out := e.gql(alice, fmt.Sprintf(`mutation { inviteWorkspaceMember(workspaceId: %q, email: %q, role: "DEVELOPER") { id } }`, ws.ID, addr("g3")))
	if errs, _ := out["errors"].([]any); len(errs) != 1 || errs[0].(map[string]any)["extensions"].(map[string]any)["errorCode"] != "payment_info_required" {
		t.Errorf("GraphQL errorCode = %v, want Render's payment_info_required", out["errors"])
	}

	// The card is bound; enforcement of an unpaid balance holds the workspace
	// (Render's SUSPENDED).
	if err := e.st.UpsertBillingProviderMapping(ctx, store.BillingProviderMapping{WorkspaceID: ws.ID, CustomerID: "cus_pay_" + e.stamp}); err != nil {
		t.Fatal(err)
	}
	if err := e.st.SetPaymentMethodBound(ctx, ws.ID, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := e.st.Pool.Exec(ctx, `INSERT INTO billing_lifecycles (workspace_id, status, enforced_at) VALUES ($1, 'enforced', now())`, ws.ID); err != nil {
		t.Fatal(err)
	}
	refusedEverywhere(core.BillingErrorEnforced, http.StatusConflict)

	// Within its grace an overdue invoice does not hold the workspace, as it
	// holds no paid create: the invite goes out.
	if _, err := e.st.Pool.Exec(ctx, `UPDATE billing_lifecycles SET status = 'grace', grace_deadline = now() + interval '1 day', enforced_at = NULL WHERE workspace_id = $1`, ws.ID); err != nil {
		t.Fatal(err)
	}
	got := decodeInviteAnswer(t, e.ok(alice, fmt.Sprintf(`mutation { inviteWorkspaceMembers(workspaceId: %q, emails: [%q], role: "DEVELOPER") { success invites { id email } errors { email error code } } }`,
		ws.ID, addr("ok")))["inviteWorkspaceMembers"])
	assertInviteAnswer(t, "GraphQL", got, []string{addr("ok")}, nil)

	// The payment method is removed: refused as if none had been added, until
	// one is on file again.
	if err := e.st.SetPaymentMethodPresent(ctx, ws.ID, false, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := e.st.Pool.Exec(ctx, `DELETE FROM tenant_invites WHERE tenant_id = $1`, ws.ID); err != nil {
		t.Fatal(err)
	}
	refusedEverywhere(core.PaymentRequiredCode, http.StatusPaymentRequired)
	if err := e.st.SetPaymentMethodPresent(ctx, ws.ID, true, time.Now()); err != nil {
		t.Fatal(err)
	}
	got = decodeInviteAnswer(t, e.ok(alice, fmt.Sprintf(`mutation { inviteWorkspaceMembers(workspaceId: %q, emails: [%q], role: "DEVELOPER") { success invites { id email } errors { email error code } } }`,
		ws.ID, addr("again")))["inviteWorkspaceMembers"])
	assertInviteAnswer(t, "GraphQL", got, []string{addr("again")}, nil)
}
