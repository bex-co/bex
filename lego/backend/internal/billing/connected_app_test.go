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

package billing

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
)

// connectedAppSays is the class gates' sentence to an app a person connected
// over OAuth.
const connectedAppSays = "apps connected with OAuth cannot do this; use the bex dashboard or CLI"

// asCaller is a person acting through clientID with every capability a
// connected agent is granted.
func asCaller(clientID string) context.Context {
	return core.WithIdentity(context.Background(), core.Identity{
		Subject: "user:admin", Method: core.MethodOAuth2, Human: true, ClientID: clientID,
		CanonicalScopes: strings.Join([]string{core.ScopeRead, core.ScopeWrite, core.ScopeSensitive}, " "),
	})
}

// billingCall is one billing call, on every surface it is called on.
type billingCall struct {
	method, path, body string // REST
	gql                string
	tool               string // MCP
	args               map[string]any
}

// billingChanges are Checkout, the Portal, the card's removal and billing info:
// how the workspace pays, and who its invoices bill.
var billingChanges = []billingCall{
	{http.MethodPost, "/v1/workspaces/tea-a/billing/checkout-session", `{"successUrl":"https://dashboard.bex.co/billing","cancelUrl":"https://dashboard.bex.co/billing"}`,
		`mutation { createBillingCheckoutSession(workspaceId: "tea-a", successUrl: "https://dashboard.bex.co/billing", cancelUrl: "https://dashboard.bex.co/billing") { url } }`,
		"create_billing_checkout_session", map[string]any{"successUrl": "https://dashboard.bex.co/billing", "cancelUrl": "https://dashboard.bex.co/billing"}},
	{http.MethodPost, "/v1/workspaces/tea-a/billing/portal-session", `{"returnUrl":"https://dashboard.bex.co/billing"}`,
		`mutation { createBillingPortalSession(workspaceId: "tea-a", returnUrl: "https://dashboard.bex.co/billing") { url } }`,
		"create_billing_portal_session", map[string]any{"returnUrl": "https://dashboard.bex.co/billing"}},
	{http.MethodDelete, "/v1/workspaces/tea-a/billing/payment-method", "",
		`mutation { removeWorkspacePaymentMethod(workspaceId: "tea-a") { paymentMethodRemoved } }`,
		"remove_payment_method", map[string]any{}},
	{http.MethodPut, "/v1/workspaces/tea-a/billing/info", `{"companyName":"Elsewhere Ltd"}`,
		`mutation { setWorkspaceBillingInfo(workspaceId: "tea-a", companyName: "Elsewhere Ltd") { billTo } }`,
		"update_billing_info", map[string]any{"companyName": "Elsewhere Ltd"}},
}

// billingReads are the workspace's billing readiness and its billing info.
var billingReads = []billingCall{
	{http.MethodGet, "/v1/workspaces/tea-a/billing", "",
		`{ workspaceBillingReadiness(workspaceId: "tea-a") { workspaceId } }`, "get_billing_readiness", map[string]any{}},
	{http.MethodGet, "/v1/workspaces/tea-a/billing/info", "",
		`{ workspaceBillingInfo(workspaceId: "tea-a") { workspaceId } }`, "get_billing_info", map[string]any{}},
}

// refusals makes c on REST, GraphQL and MCP, in that order, and returns each
// surface's refusal as "CODE: message", or "" where the call was done.
func (c billingCall) refusals(t *testing.T, on billingSurfaces) map[string]string {
	t.Helper()
	out := map[string]string{}
	rec := httptest.NewRecorder()
	on.mux.ServeHTTP(rec, httptest.NewRequest(c.method, c.path, strings.NewReader(c.body)).WithContext(on.ctx))
	if rec.Code >= 300 {
		var body struct{ Code, Message string }
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		out["REST"] = fmt.Sprintf("%d %s: %s", rec.Code, body.Code, body.Message)
	}
	if res := graphql.Do(graphql.Params{Schema: on.schema, Context: on.ctx, RequestString: c.gql}); len(res.Errors) != 0 {
		out["GraphQL"] = fmt.Sprintf("%v: %s", res.Errors[0].Extensions["code"], res.Errors[0].Message)
	}
	res, err := on.client.CallTool(on.mcpCtx, &mcp.CallToolParams{Name: c.tool, Arguments: c.args})
	switch {
	case err != nil:
		out["MCP"] = err.Error()
	case res.IsError && len(res.Content) == 1:
		out["MCP"] = res.Content[0].(*mcp.TextContent).Text
	case res.IsError:
		out["MCP"] = fmt.Sprintf("%+v", res.Content)
	}
	return out
}

// An app a person connected over OAuth reaches no billing call, on any
// surface, as on Render, whose OAuth reaches only an MCP server with no billing
// tool: it changes nothing about how the workspace pays or whom its invoices
// bill, and reads neither its readiness nor its billing info. Stripe is never
// asked, the card stays attached and the billing info is not written.
func TestAConnectedAppReachesNoBillingCall(t *testing.T) {
	world := cardOnFile()
	svc := removalService(t, world)
	provider := &billingProviderFake{checkout: HostedSession{URL: "https://checkout.stripe.com/c"}, portal: HostedSession{URL: "https://billing.stripe.com/p"}}
	svc.Provider = provider
	info := &billingInfoProviderSpy{}
	svc.Info = info
	on := surfacesOf(t, svc, asCaller("claude"))
	want := map[string]string{
		"REST":    "403 FORBIDDEN: " + connectedAppSays,
		"GraphQL": "FORBIDDEN: " + connectedAppSays,
		"MCP":     "FORBIDDEN: " + connectedAppSays,
	}

	for _, c := range slices.Concat(billingChanges, billingReads) {
		if got := c.refusals(t, on); !maps.Equal(got, want) {
			t.Errorf("%s = %v, want %v", c.tool, got, want)
		}
	}
	if provider.workspace != "" {
		t.Errorf("Stripe was asked about %s", provider.workspace)
	}
	if len(world.methods) != 2 || world.eligibility.Removed {
		t.Errorf("payment methods = %v, removed = %v; want both still attached", world.methods, world.eligibility.Removed)
	}
	if info.reads != 0 || len(info.writes) != 0 {
		t.Errorf("billing info was read %d times and written %v", info.reads, info.writes)
	}
}

// The dashboard's session, a client bex provisioned (the bex CLI, the mobile
// app) and an API key with a recorded creator keep every billing call: each
// surface reads readiness and billing info, opens both sessions, removes the
// card, which the first one finds, and sets billing info.
func TestFirstPartyCallersKeepTheBillingCalls(t *testing.T) {
	for name, ctx := range map[string]context.Context{
		"session":        billingIdentity(context.Background()),
		"bex client":     asCaller(bexCLI),
		"attributed key": core.WithIdentity(context.Background(), core.Identity{Subject: "key-a", ClientID: "key-a", Method: core.MethodOAuth2}),
	} {
		t.Run(name, func(t *testing.T) {
			world := cardOnFile()
			svc := removalService(t, world)
			svc.KeyCreators = coretest.KeyCreators{"key-a": "user:admin"}
			svc.Provider = &billingProviderFake{checkout: HostedSession{URL: "https://checkout.stripe.com/c"}, portal: HostedSession{URL: "https://billing.stripe.com/p"}}
			info := &billingInfoProviderSpy{}
			svc.Info = info
			on := surfacesOf(t, svc, ctx)
			for _, c := range slices.Concat(billingReads, billingChanges) {
				if got := c.refusals(t, on); len(got) != 0 {
					t.Errorf("%s refused: %v", c.tool, got)
				}
			}
			if len(world.methods) != 0 || !world.eligibility.Removed {
				t.Errorf("payment methods = %v, removed = %v; want the card removed", world.methods, world.eligibility.Removed)
			}
			if info.reads != 3 || len(info.writes) != 3 {
				t.Errorf("billing info was read %d times and written %d, want 3 of each", info.reads, len(info.writes))
			}
		})
	}
}

// The billing reads keep their read class: the bex CLI holding bex.read alone
// and a key with no recorded creator, which no billing change admits, read
// readiness and billing info.
func TestReadOnlyFirstPartyCallersKeepTheBillingReads(t *testing.T) {
	for name, ctx := range map[string]context.Context{
		"bex client with bex.read": core.WithIdentity(context.Background(), core.Identity{
			Subject: "user:admin", Method: core.MethodOAuth2, Human: true, ClientID: bexCLI, CanonicalScopes: core.ScopeRead}),
		"key with no creator": core.WithIdentity(context.Background(), core.Identity{Subject: "key-old", ClientID: "key-old", Method: core.MethodOAuth2}),
	} {
		t.Run(name, func(t *testing.T) {
			svc := billingTestService(&billingProviderFake{})
			svc.Info = &billingInfoProviderSpy{}
			on := surfacesOf(t, svc, ctx)
			for _, c := range billingReads {
				if got := c.refusals(t, on); len(got) != 0 {
					t.Errorf("%s refused: %v", c.tool, got)
				}
			}
		})
	}
}
