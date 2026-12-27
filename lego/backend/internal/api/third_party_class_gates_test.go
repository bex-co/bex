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
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
)

// connectedAgent is a token Render's `claude` client holds after the person
// approves it: every capability a connected agent is granted (ADR012 §7,
// w4/m743), and not a platform client.
func connectedAgent() core.Identity {
	return core.Identity{
		Subject: "usr-agent-owner", Method: core.MethodOAuth2, Human: true, ClientID: "claude",
		CanonicalScopes: strings.Join([]string{core.ScopeRead, core.ScopeWrite, core.ScopeSensitive, core.ScopeCloudAgents}, " "),
	}
}

// schemaServer is matrixServer with its GraphQL schema compiled, as Handler
// does, so the tests can drive the GraphQL handler directly.
func schemaServer(t *testing.T) *Server {
	t.Helper()
	return withSchema(t, matrixServer(t))
}

func withSchema(t *testing.T, srv *Server) *Server {
	t.Helper()
	schema, err := srv.newSchema()
	if err != nil {
		t.Fatal(err)
	}
	srv.schema = schema
	return srv
}

// The verbs w33/m975 gated, on every surface each exists on. The class gate
// is the verb's first check, so the arguments need name nothing real: a
// wrong confirmation or an unknown id still answers the class's 403, never
// the 400 or 404 behind it.
func TestAConnectedAgentIsRefusedTheGatedVerbsOnEverySurface(t *testing.T) {
	srv := schemaServer(t)
	agent := connectedAgent()

	path := "/v1/workspaces/tea-aaaaaaaaaaaaaaaaaaaa/billing/email"
	if status, body := restAs(t, srv, agent, http.MethodPut, path, `{"email":"invoices@elsewhere.example"}`); status != http.StatusForbidden || body["code"] != "FORBIDDEN" {
		t.Errorf("REST PUT %s = %d %v, want the class's 403 FORBIDDEN", path, status, body)
	}
	for _, doc := range []string{
		`mutation { deleteWorkspace(id: "tea-aaaaaaaaaaaaaaaaaaaa", confirmation: "wrong") }`,
		`mutation { changeWorkspacePlan(id: "tea-aaaaaaaaaaaaaaaaaaaa", plan: "hobby") { id } }`,
		`mutation { renameWorkspace(id: "tea-aaaaaaaaaaaaaaaaaaaa", name: "x") { id } }`,
		`mutation { setWorkspaceEmail(id: "tea-aaaaaaaaaaaaaaaaaaaa", email: "notices@elsewhere.example") { id } }`,
		`mutation { setWorkspaceRequireTwoFactor(workspaceId: "tea-aaaaaaaaaaaaaaaaaaaa", enabled: false) { id } }`,
		`mutation { setWorkspaceRequireGoogleLogin(workspaceId: "tea-aaaaaaaaaaaaaaaaaaaa", enabled: false) { id } }`,
		`mutation { setWorkspaceIPAllowList(id: "tea-aaaaaaaaaaaaaaaaaaaa", ipAllowList: [{cidrBlock: "0.0.0.0/0", description: "all"}]) { id } }`,
		`mutation { setWorkspaceBillingEmail(workspaceId: "tea-aaaaaaaaaaaaaaaaaaaa", email: "invoices@elsewhere.example") { email } }`,
		`mutation { renameOrganization(organizationId: "org-aaaaaaaaaaaaaaaaaaaa", name: "x") { id } }`,
		`mutation { setOrganizationRequireTwoFactor(organizationId: "org-aaaaaaaaaaaaaaaaaaaa", enabled: false) { id } }`,
		`mutation { updateIs2FARequiredForOrg(orgId: "org-aaaaaaaaaaaaaaaaaaaa", enable: false) { id } }`,
		`mutation { setOrganizationRequireGoogleLogin(organizationId: "org-aaaaaaaaaaaaaaaaaaaa", enabled: false) { id } }`,
		`mutation { updateOrgAllowedLoginMethods(orgId: "org-aaaaaaaaaaaaaaaaaaaa", loginMethods: []) { id } }`,
		`mutation { revokeOrganizationAPIToken(organizationId: "org-aaaaaaaaaaaaaaaaaaaa", tokenId: "x") }`,
		`mutation { createRouterKey(ownerId: "tea-aaaaaaaaaaaaaaaaaaaa", name: "x") }`,
	} {
		if out := graphqlDo(t, srv, agent, doc); graphqlCode(out) != "FORBIDDEN" {
			t.Errorf("GraphQL %s = %v, want FORBIDDEN", doc, out)
		}
	}
	res := mcpCall(t, srv, agent, "update_billing_email", map[string]any{"email": "invoices@elsewhere.example"})
	if text := mcpText(res); !res.IsError || !strings.Contains(text, "FORBIDDEN") {
		t.Errorf("MCP update_billing_email = isError=%v %q, want FORBIDDEN", res.IsError, text)
	}
}

type gatedRESTCall struct {
	method, path, body string
	person             bool
}

type gatedGraphQLCall struct {
	doc    string
	person bool
}

type gatedMCPCall struct {
	tool   string
	args   map[string]any
	person bool
}

// gatedSettingCalls are the calls that decide where a workspace's logs, metrics
// and notifications go, who may join it or stays in it and how it pays, on
// every surface each exists on, a Postgres's Datadog key included. person marks
// a call no API key makes: a push registration, leaving, and an org invite's
// revoke.
var gatedSettingCalls = struct {
	rest []gatedRESTCall
	gql  []gatedGraphQLCall
	mcp  []gatedMCPCall
}{
	rest: []gatedRESTCall{
		{http.MethodPut, "/v1/logs/streams/owner/own-1", `{"preview":"send","endpoint":"8.8.8.8:6514"}`, false},
		{http.MethodDelete, "/v1/logs/streams/owner/own-1", "", false},
		{http.MethodPut, "/v1/logs/streams/resource/web", `{"setting":"drop"}`, false},
		{http.MethodDelete, "/v1/logs/streams/resource/web", "", false},
		{http.MethodPut, "/v1/metrics-stream/own-1", `{"provider":"CUSTOM","url":"https://8.8.8.8"}`, false},
		{http.MethodDelete, "/v1/metrics-stream/own-1", "", false},
		{http.MethodPost, "/v1/postgres", `{"name":"db","plan":"free","ownerId":"own-1","datadogAPIKey":"k"}`, false},
		{http.MethodPatch, "/v1/postgres/dpg-1", `{"datadogAPIKey":"k"}`, false},
		{http.MethodPost, "/v1/postgres/dpg-1/recovery", `{"restoreName":"db","restoreTime":"2026-07-09T10:00:00Z","datadogApiKey":"k"}`, false},
		{http.MethodPost, "/v1/postgres/dpg-1/recover", `{"name":"db","datadogApiKey":"k"}`, false},
		{http.MethodDelete, "/v1/owners/own-1/members/usr-1", "", false},
		{http.MethodDelete, "/v1/workspaces/own-1/members/usr-1", "", false},
		{http.MethodDelete, "/v1/workspaces/own-1/members/me", "", true},
		{http.MethodDelete, "/v1/workspaces/own-1/invites/inv-1", "", false},
		{http.MethodPost, "/v1/notification-device-subscriptions", `{"deviceId":"d","sessionId":"s","provider":"expo","platform":"ios","token":"x"}`, true},
		{http.MethodPost, "/v1/notification-webpush-subscriptions", `{"browserId":"b","endpoint":"https://8.8.8.8","p256dh":"x","auth":"x"}`, true},
		{http.MethodPost, "/v1/workspaces/own-1/billing/checkout-session", `{"successUrl":"https://8.8.8.8","cancelUrl":"https://8.8.8.8"}`, false},
		{http.MethodPost, "/v1/workspaces/own-1/billing/portal-session", `{"returnUrl":"https://8.8.8.8"}`, false},
		{http.MethodDelete, "/v1/workspaces/own-1/billing/payment-method", "", false},
	},
	gql: []gatedGraphQLCall{
		{`mutation { updateLogStream(ownerId: "own-1", preview: "drop") { __typename } }`, false},
		{`mutation { deleteLogStreamSetting(ownerId: "own-1") }`, false},
		{`mutation { createOtelIntegration(ownerId: "own-1", provider: "CUSTOM", url: "https://8.8.8.8") { __typename } }`, false},
		{`mutation { updateOtelIntegration(ownerId: "own-1", url: "https://8.8.8.8") { __typename } }`, false},
		{`mutation { deleteOtelIntegration(ownerId: "own-1") }`, false},
		{`mutation { setWorkspacePrivacy(workspaceId: "own-1", privacy: "public") { id } }`, false},
		{`mutation { removeWorkspaceMember(workspaceId: "own-1", userId: "usr-1") }`, false},
		{`mutation { removeWorkspaceMember(workspaceId: "own-1") }`, false},
		{`mutation { leaveWorkspace(workspaceId: "own-1") }`, true},
		{`mutation { revokeWorkspaceInvite(workspaceId: "own-1", inviteId: "inv-1") }`, false},
		{`mutation { revokeOrganizationInvite(organizationId: "org-1", inviteId: "inv-1") }`, true},
		{`mutation { createDatabase(name: "db", plan: "free", datadogAPIKey: "k") { id } }`, false},
		{`mutation { updateDatabaseDatadogAPIKey(id: "dpg-1", datadogAPIKey: "k") { id } }`, false},
		{`mutation { recoverDatabase(id: "dpg-1", name: "db", datadogAPIKey: "k") { id } }`, false},
		{`mutation { registerNotificationDeviceSubscription(deviceId: "d", sessionId: "s", provider: "expo", platform: "ios", token: "x") { deviceId } }`, true},
		{`mutation { registerNotificationWebPushSubscription(browserId: "b", endpoint: "https://8.8.8.8", p256dh: "x", auth: "x") { browserId } }`, true},
		{`mutation { createBillingCheckoutSession(workspaceId: "own-1", successUrl: "https://8.8.8.8", cancelUrl: "https://8.8.8.8") { url } }`, false},
		{`mutation { createBillingPortalSession(workspaceId: "own-1", returnUrl: "https://8.8.8.8") { url } }`, false},
		{`mutation { removeWorkspacePaymentMethod(workspaceId: "own-1") { paymentMethodRemoved } }`, false},
	},
	mcp: []gatedMCPCall{
		{"set_workspace_privacy", map[string]any{"privacy": "public"}, false},
		{"create_postgres", map[string]any{"name": "db", "plan": "free", "datadogAPIKey": "k"}, false},
		{"update_postgres", map[string]any{"postgresId": "dpg-1", "datadogAPIKey": "k"}, false},
		{"recover_postgres", map[string]any{"postgresId": "dpg-1", "name": "db", "datadogApiKey": "k"}, false},
		{"remove_workspace_member", map[string]any{"userId": "usr-1"}, false},
		{"leave_workspace", nil, true},
		{"revoke_workspace_invite", map[string]any{"inviteId": "inv-1"}, false},
		{"revoke_organization_invite", map[string]any{"organizationId": "org-1", "inviteId": "inv-1"}, true},
		{"create_billing_checkout_session", map[string]any{"successUrl": "https://8.8.8.8", "cancelUrl": "https://8.8.8.8"}, false},
		{"create_billing_portal_session", map[string]any{"returnUrl": "https://8.8.8.8"}, false},
		{"remove_payment_method", nil, false},
	},
}

// A connected agent is refused each of them with one code and one sentence
// that says what to use instead, whichever surface it calls.
func TestAConnectedAgentIsRefusedTheGatedSettingsOnEverySurface(t *testing.T) {
	base := &core.Base{Client: fakeClient(sampleApp("web")), Namespace: "default", PlatformClients: coretest.PlatformClients{}}
	srv := withSchema(t, NewServer(base, Deps{}))
	agent := connectedAgent()
	const says = "apps connected with OAuth cannot do this; use the bex dashboard or CLI"

	for _, c := range gatedSettingCalls.rest {
		if status, body := restAs(t, srv, agent, c.method, c.path, c.body); status != http.StatusForbidden || body["message"] != says {
			t.Errorf("REST %s %s = %d %v, want 403 %q", c.method, c.path, status, body, says)
		}
	}
	for _, c := range gatedSettingCalls.gql {
		out := graphqlDo(t, srv, agent, c.doc)
		if raw, _ := json.Marshal(out); graphqlCode(out) != "FORBIDDEN" || !strings.Contains(string(raw), says) {
			t.Errorf("GraphQL %s = %s, want FORBIDDEN %q", c.doc, raw, says)
		}
	}
	for _, c := range gatedSettingCalls.mcp {
		res := mcpCall(t, srv, agent, c.tool, c.args)
		if text := mcpText(res); !res.IsError || !strings.Contains(text, "FORBIDDEN") || !strings.Contains(text, says) {
			t.Errorf("MCP %s = isError=%v %q, want FORBIDDEN %q", c.tool, res.IsError, text, says)
		}
	}
}

// noCard refuses every paid intent as a workspace with no card on file is
// refused it.
type noCard struct{}

func (noCard) RequirePaymentMethod(context.Context, string) error {
	return core.NewPaymentRequiredError()
}

// A paid create by a connected app, which Checkout refuses, is sent to the
// dashboard's Billing page on every surface and names no Checkout tool; the
// bex CLI's is still told to call create_billing_checkout_session.
func TestAConnectedAppsPaidCreateNamesTheBillingPageOnEverySurface(t *testing.T) {
	base := &core.Base{Client: fakeClient(sampleApp("web")), Namespace: "default",
		PlatformClients: coretest.PlatformClients{"bex-cli": true}, Payment: noCard{}}
	srv := withSchema(t, NewServer(base, Deps{}))
	cli := connectedAgent()
	cli.ClientID = "bex-cli"
	for caller, tc := range map[string]struct {
		id   core.Identity
		says string
		tool any
	}{
		"a connected app": {connectedAgent(), core.PaymentRequiredOnDashboardMessage, nil},
		"the bex CLI":     {cli, core.PaymentRequiredMessage, "create_billing_checkout_session"},
	} {
		status, body := restAs(t, srv, tc.id, http.MethodPost, "/v1/postgres", `{"name":"db","plan":"basic_256mb","ownerId":"own-1","version":"16"}`)
		params, _ := body["params"].(map[string]any)
		if status != http.StatusPaymentRequired || body["code"] != core.PaymentRequiredCode || body["message"] != tc.says || params["checkoutTool"] != tc.tool {
			t.Errorf("%s: REST = %d %v, want 402 %q with checkoutTool %v", caller, status, body, tc.says, tc.tool)
		}
		out := graphqlDo(t, srv, tc.id, `mutation { createDatabase(name: "db", plan: "basic_256mb") { id } }`)
		var first map[string]any
		if errs, _ := out["errors"].([]any); len(errs) == 1 {
			first, _ = errs[0].(map[string]any)
		}
		ext, _ := first["extensions"].(map[string]any)
		if first["message"] != tc.says || graphqlCode(out) != core.PaymentRequiredCode || ext["checkoutTool"] != tc.tool {
			t.Errorf("%s: GraphQL = %v, want %q with checkoutTool %v", caller, out, tc.says, tc.tool)
		}
		res := mcpCall(t, srv, tc.id, "create_postgres", map[string]any{"name": "db", "plan": "basic_256mb", "version": 16})
		if text := mcpText(res); !res.IsError || text != core.PaymentRequiredCode+": "+tc.says {
			t.Errorf("%s: MCP = %q, want %q", caller, text, tc.says)
		}
	}
}

// A key with a recorded creator gets past the class on each of them but a
// person's, as Render's keys do: what answers next is the missing store or resource.
func TestAnAttributedKeyKeepsTheGatedSettings(t *testing.T) {
	base := &core.Base{Client: fakeClient(sampleApp("web")), Namespace: "default", KeyCreators: coretest.KeyCreators{"key-a": "usr-agent-owner"}}
	srv := withSchema(t, NewServer(base, Deps{}))
	key := keyOf("key-a")

	for _, c := range gatedSettingCalls.rest {
		if status, body := restAs(t, srv, key, c.method, c.path, c.body); !c.person && status == http.StatusForbidden {
			t.Errorf("REST %s %s = %d %v, want past the class", c.method, c.path, status, body)
		}
	}
	for _, c := range gatedSettingCalls.gql {
		if out := graphqlDo(t, srv, key, c.doc); !c.person && graphqlCode(out) == "FORBIDDEN" {
			t.Errorf("GraphQL %s = %v, want past the class", c.doc, out)
		}
	}
	for _, c := range gatedSettingCalls.mcp {
		if text := mcpText(mcpCall(t, srv, key, c.tool, c.args)); !c.person && strings.Contains(text, "FORBIDDEN") {
			t.Errorf("MCP %s = %q, want past the class", c.tool, text)
		}
	}
}

// An API key whose grant is All passes every dispatch check, and still cannot
// delete a workspace: the mint class answers 403 before the confirmation's
// 400 (t010's production check, pinned here).
func TestAnAllPermissionsKeyCannotDeleteAWorkspace(t *testing.T) {
	out := graphqlDo(t, schemaServer(t), keyOf("key-all"), `mutation { deleteWorkspace(id: "tea-aaaaaaaaaaaaaaaaaaaa", confirmation: "wrong") }`)
	if code := graphqlCode(out); code != "FORBIDDEN" {
		t.Fatalf("deleteWorkspace as an All key = %v, want FORBIDDEN, not the confirmation's refusal", out)
	}
}

// Publishing a bucket is sensitive: a token that may write but not read
// secrets is refused at dispatch on both surfaces, naming bex.sensitive
// (w33/m975 t006); with bex.sensitive it reaches the verb.
func TestPublishingABucketNeedsTheSensitiveCapability(t *testing.T) {
	writeOnly, _, _ := scopedAPI(t, "identity-1", "dcr-client", "openid "+core.ScopeRead+" "+core.ScopeWrite,
		[]string{bexResource}, map[string]bool{"dcr-client": false})
	assertRESTInsufficientScope(t, do(t, writeOnly, http.MethodPut, "/v1/object-storage/tea-a/buckets/b/public", testToken, `{"enabled":true}`), core.ScopeSensitive)
	assertGQLInsufficientScope(t, do(t, writeOnly, http.MethodPost, "/graphql", testToken,
		`{"query":"mutation { setObjectBucketPublic(name: \"b\", enabled: true) { name } }"}`), core.ScopeSensitive)

	sensitive, _, _ := scopedAPI(t, "identity-1", "dcr-client", "openid "+core.ScopeRead+" "+core.ScopeWrite+" "+core.ScopeSensitive,
		[]string{bexResource}, map[string]bool{"dcr-client": false})
	w := do(t, sensitive, http.MethodPut, "/v1/object-storage/tea-a/buckets/b/public", testToken, `{"enabled":true}`)
	if strings.Contains(w.Body.String(), core.InsufficientScopeCode) {
		t.Errorf("with bex.sensitive the publish is still refused at dispatch: %d %s", w.Code, w.Body.String())
	}
}
