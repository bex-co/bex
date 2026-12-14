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

package members

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// paymentGate stands in for billing.PaymentGate: it refuses with err and
// records the workspaces it was asked about.
type paymentGate struct {
	err   error
	asked []string
}

func (g *paymentGate) RequirePaymentMethod(_ context.Context, workspaceID string) error {
	g.asked = append(g.asked, workspaceID)
	return g.err
}

// dunningGate stands in for the store's billing lifecycle read.
type dunningGate struct{ err error }

func (g dunningGate) CheckBillingMutationAllowed(context.Context, string) error { return g.err }

// billingStates are the workspaces Render's "cannot invite to a team that
// needs payment info" covers, as bex names them (w10/071), and one in good
// standing.
var billingStates = []struct {
	name       string
	payment    error // the payment gate's answer
	dunning    error // the billing lifecycle's answer
	wantCode   string
	wantStatus int
}{
	{
		// Render's PAYMENT_METHOD_REQUIRED: a paid plan with no card.
		name: "a paid plan with no payment method", payment: core.NewPaymentRequiredError(),
		wantCode: core.PaymentRequiredCode, wantStatus: http.StatusPaymentRequired,
	},
	{
		// Render's SUSPENDED: an unpaid balance enforcement holds. The store
		// answers its plain sentinel; the gate codes it.
		name: "billing enforcement", dunning: fmt.Errorf("%w: workspace billing state is enforced", core.ErrBillingEnforced),
		wantCode: core.BillingErrorEnforced, wantStatus: http.StatusConflict,
	},
	{name: "good standing"},
}

func billingSvc(plan string, payment, dunning error) (*Service, *fakeStore, *recipientsMailer, *paymentGate) {
	st := newFakeStore(plan)
	st.seedMember("admin-1", "admin")
	m := &recipientsMailer{}
	s := svc(st, newFakeGranter(), m, nil)
	gate := &paymentGate{err: payment}
	s.Payment, s.Billing = gate, dunningGate{err: dunning}
	return s, st, m, gate
}

// w10/071: while the workspace needs payment info an invite of one email or
// several is refused whole with a stable code, and nothing is written or
// mailed; a workspace in good standing invites as before.
func TestInviteRefusedWhileTheWorkspaceNeedsPaymentInfo(t *testing.T) {
	for _, tc := range billingStates {
		for _, many := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/many=%v", tc.name, many), func(t *testing.T) {
				s, st, m, gate := billingSvc(store.PlanPro, tc.payment, tc.dunning)
				var err error
				if many {
					_, err = s.InviteMany(ctxWith("admin-1"), "tea-1", []string{"a@example.com", "b@example.com"}, "DEVELOPER")
				} else {
					_, err = s.Invite(ctxWith("admin-1"), "tea-1", "a@example.com", "DEVELOPER")
				}
				if !slices.Equal(gate.asked, []string{"tea-1"}) {
					t.Errorf("payment gate asked about %v, want the workspace invited to", gate.asked)
				}
				if tc.wantCode == "" {
					if err != nil || len(st.invites) == 0 || len(m.sent()) == 0 {
						t.Fatalf("good standing: err=%v, %d invite(s), mails %v; want invited", err, len(st.invites), m.sent())
					}
					return
				}
				var ce *core.CodedError
				if !errors.As(err, &ce) || ce.Code != tc.wantCode {
					t.Fatalf("err = %v, want %s", err, tc.wantCode)
				}
				if len(st.invites) != 0 || len(m.sent()) != 0 {
					t.Fatalf("a refused invite wrote %d row(s) and %d mail(s), want none", len(st.invites), len(m.sent()))
				}
			})
		}
	}
}

// Hobby is single-member, so its seat wall answers first: the payment gate is
// asked only about paid plans and never decides a Hobby invite.
func TestHobbyInviteKeepsItsSeatWallBeforeBilling(t *testing.T) {
	s, st, _, gate := billingSvc(store.PlanHobby, core.NewPaymentRequiredError(), core.ErrBillingEnforced)
	_, err := s.Invite(ctxWith("admin-1"), "tea-1", "a@example.com", "ADMIN")
	var ce *core.CodedError
	if !errors.As(err, &ce) || ce.Code != core.PlanLimitCode {
		t.Fatalf("Hobby invite = %v, want PLAN_LIMIT", err)
	}
	if len(gate.asked) != 0 || len(st.invites) != 0 {
		t.Fatalf("payment gate asked %v, %d invite(s); want neither", gate.asked, len(st.invites))
	}
}

// The refusal reaches REST, GraphQL and MCP with the same code, for the
// one-email and the several-email shapes, and GraphQL's errorCode for a
// missing card is Render's payment_info_required.
func TestInviteBillingRefusalOnEverySurface(t *testing.T) {
	for _, tc := range billingStates[:2] {
		t.Run(tc.name, func(t *testing.T) {
			wantErrorCode := tc.wantCode
			if tc.wantCode == core.PaymentRequiredCode {
				wantErrorCode = "payment_info_required"
			}
			for _, body := range []string{`{"email":"a@example.com","role":"DEVELOPER"}`, `{"emails":["a@example.com"],"role":"DEVELOPER"}`} {
				s, st, _, _ := billingSvc(store.PlanPro, tc.payment, tc.dunning)
				mux := http.NewServeMux()
				s.RegisterREST(mux)
				rec := httptest.NewRecorder()
				mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/workspaces/tea-1/members",
					strings.NewReader(body)).WithContext(ctxWith("admin-1")))
				if rec.Code != tc.wantStatus || !strings.Contains(rec.Body.String(), `"code":"`+tc.wantCode+`"`) || len(st.invites) != 0 {
					t.Errorf("REST %s = %d %s (%d invites), want %d %s and none", body, rec.Code, rec.Body, len(st.invites), tc.wantStatus, tc.wantCode)
				}
			}

			for _, field := range []string{
				`inviteWorkspaceMember(workspaceId: "tea-1", email: "a@example.com", role: "DEVELOPER") { id }`,
				`inviteWorkspaceMembers(workspaceId: "tea-1", emails: ["a@example.com"], role: "DEVELOPER") { success }`,
			} {
				s, st, _, _ := billingSvc(store.PlanPro, tc.payment, tc.dunning)
				mutation := graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: s.GraphQLMutation()})
				query := graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: s.GraphQLQuery()})
				schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: query, Mutation: mutation})
				if err != nil {
					t.Fatalf("schema: %v", err)
				}
				res := graphql.Do(graphql.Params{Schema: schema, RequestString: "mutation { " + field + " }", Context: ctxWith("admin-1")})
				if len(res.Errors) != 1 || res.Errors[0].Extensions["code"] != tc.wantCode ||
					res.Errors[0].Extensions["errorCode"] != wantErrorCode || len(st.invites) != 0 {
					t.Errorf("GraphQL %s = %v (%d invites), want one %s (errorCode %s) and none", field, res.Errors, len(st.invites), tc.wantCode, wantErrorCode)
				}
			}

			for _, call := range []struct {
				tool string
				args map[string]any
			}{
				{"invite_workspace_member", map[string]any{"email": "a@example.com", "role": "DEVELOPER"}},
				{"invite_workspace_members", map[string]any{"emails": []string{"a@example.com"}, "role": "DEVELOPER"}},
			} {
				s, st, _, _ := billingSvc(store.PlanPro, tc.payment, tc.dunning)
				text, isError := callMCPTool(t, s, ctxWith("admin-1"), call.tool, call.args)
				if !isError || !strings.HasPrefix(text, tc.wantCode+": ") || len(st.invites) != 0 {
					t.Errorf("MCP %s = %q (error %v, %d invites), want a %s refusal and none", call.tool, text, isError, len(st.invites), tc.wantCode)
				}
			}
		})
	}
}
