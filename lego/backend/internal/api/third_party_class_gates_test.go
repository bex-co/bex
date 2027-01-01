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
	"fmt"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/objectstorage"
	"github.com/bex-co/bex/lego/backend/internal/sandbox"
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

// connectedAppRefusal is what the class gates tell such an app.
const connectedAppRefusal = "apps connected with OAuth cannot do this; use the bex dashboard or CLI"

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
// and notifications go, who may join it or stays in it, how it pays, who its
// invoices bill and what its builds may spend, on every surface each exists
// on, a Postgres's Datadog key included, and the calls that open a shell. person marks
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
		{http.MethodPut, "/v1/workspaces/own-1/billing/info", `{"companyName":"Elsewhere Ltd"}`, false},
		{http.MethodPost, "/v1/services/web/shell-ticket", "", false},
		{http.MethodPost, "/v1/services/web/ephemeral-shell", "", false},
		{http.MethodPost, "/v1/agent-sessions/ags-1/shell-ticket", "", false},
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
		{`mutation { setWorkspaceBillingInfo(workspaceId: "own-1", companyName: "Elsewhere Ltd") { billTo } }`, false},
		{`mutation { setPipelineSpendLimit(workspaceId: "own-1", spendLimitUsd: "1000000") { workspaceId } }`, false},
		{`mutation { createShellSession(id: "web") { ticket } }`, false},
		{`mutation { createAgentSessionShellSession(id: "ags-1") { ticket } }`, false},
		{`mutation { createSandboxShellSession(sandboxId: "sbx-1") { ticket } }`, false},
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
		{"update_billing_info", map[string]any{"companyName": "Elsewhere Ltd"}, false},
	},
}

// gatedSettingDeps serves the sandbox mutations gatedSettingCalls name, on a
// runtime that is not there.
func gatedSettingDeps() Deps { return Deps{SandboxClient: sandbox.NewClient("http://127.0.0.1:1")} }

// billingReads are the billing reads on every surface each exists on: what the
// workspace used and is billed, its readiness, billing info and billing email,
// and its pipeline settings.
var billingReads = struct {
	rest []string
	gql  []string
	mcp  []string
}{
	rest: []string{"/v1/usage?ownerId=own-1", "/v1/workspaces/own-1/billing", "/v1/workspaces/own-1/billing/info", "/v1/workspaces/own-1/billing/email"},
	gql: []string{
		`{ usage(ownerId: "own-1") { workspaceId } }`,
		`{ workspaceBillingReadiness(workspaceId: "own-1") { workspaceId } }`,
		`{ workspaceBillingInfo(workspaceId: "own-1") { workspaceId } }`,
		`{ workspaceBillingEmail(workspaceId: "own-1") { email } }`,
		`{ pipelineSettings(workspaceId: "own-1") { workspaceId } }`,
	},
	mcp: []string{"get_usage", "get_billing_readiness", "get_billing_info", "get_billing_email"},
}

// A connected agent is refused each of them with one code and one sentence
// that says what to use instead, whichever surface it calls.
func TestAConnectedAgentIsRefusedTheGatedSettingsOnEverySurface(t *testing.T) {
	base := &core.Base{Client: fakeClient(sampleApp("web")), Namespace: "default", PlatformClients: coretest.PlatformClients{}}
	srv := withSchema(t, NewServer(base, gatedSettingDeps()))
	agent := connectedAgent()
	const says = connectedAppRefusal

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

// A paid create without a card sends every caller to the dashboard's Billing
// page. Only MCP also names the Checkout tool, which REST and GraphQL callers do
// not have, and not to a connected app, which Checkout refuses.
func TestAConnectedAppsPaidCreateNamesTheBillingPageOnEverySurface(t *testing.T) {
	base := &core.Base{Client: fakeClient(sampleApp("web")), Namespace: "default",
		PlatformClients: coretest.PlatformClients{"bex-cli": true}, Payment: noCard{}}
	srv := withSchema(t, NewServer(base, Deps{}))
	cli := bexCLIAgent(core.ScopeRead, core.ScopeWrite, core.ScopeSensitive, core.ScopeCloudAgents)
	for caller, tc := range map[string]struct {
		id      core.Identity
		tool    any
		mcpHint string
	}{
		"a connected app": {connectedAgent(), nil, ""},
		"the bex CLI": {cli, "create_billing_checkout_session",
			" You can also call create_billing_checkout_session for a link to add one."},
	} {
		status, body := restAs(t, srv, tc.id, http.MethodPost, "/v1/postgres", `{"name":"db","plan":"basic_256mb","ownerId":"own-1","version":"16"}`)
		params, _ := body["params"].(map[string]any)
		if status != http.StatusPaymentRequired || body["code"] != core.PaymentRequiredCode || params["checkoutTool"] != tc.tool {
			t.Errorf("%s: REST = %d %v, want 402 with checkoutTool %v", caller, status, body, tc.tool)
		}
		out := graphqlDo(t, srv, tc.id, `mutation { createDatabase(name: "db", plan: "basic_256mb") { id } }`)
		var first map[string]any
		if errs, _ := out["errors"].([]any); len(errs) == 1 {
			first, _ = errs[0].(map[string]any)
		}
		ext, _ := first["extensions"].(map[string]any)
		if graphqlCode(out) != core.PaymentRequiredCode || ext["checkoutTool"] != tc.tool {
			t.Errorf("%s: GraphQL = %v, want %s with checkoutTool %v", caller, out, core.PaymentRequiredCode, tc.tool)
		}
		for surface, text := range map[string]any{"REST message": body["message"], "REST error": body["error"], "GraphQL message": first["message"]} {
			if text != core.PaymentRequiredMessage || strings.Contains(fmt.Sprint(text), "create_billing_") {
				t.Errorf("%s: %s = %q, want %q, naming no MCP tool", caller, surface, text, core.PaymentRequiredMessage)
			}
		}
		res := mcpCall(t, srv, tc.id, "create_postgres", map[string]any{"name": "db", "plan": "basic_256mb", "version": 16})
		if text, want := mcpText(res), core.PaymentRequiredCode+": "+core.PaymentRequiredMessage+tc.mcpHint; !res.IsError || text != want {
			t.Errorf("%s: MCP = %q, want %q", caller, text, want)
		}
	}
}

// A key with a recorded creator gets past the class on each of them but a
// person's, as Render's keys do: what answers next is the missing store or resource.
func TestAnAttributedKeyKeepsTheGatedSettings(t *testing.T) {
	base := &core.Base{Client: fakeClient(sampleApp("web")), Namespace: "default", KeyCreators: coretest.KeyCreators{"key-a": "usr-agent-owner"}}
	srv := withSchema(t, NewServer(base, gatedSettingDeps()))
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

// billingCallers is a server whose platform registry lists the bex CLI and
// that knows key-a's creator.
func billingCallers(t *testing.T) *Server {
	t.Helper()
	base := &core.Base{Client: fakeClient(sampleApp("web")), Namespace: "default",
		PlatformClients: coretest.PlatformClients{"bex-cli": true}, KeyCreators: coretest.KeyCreators{"key-a": "usr-agent-owner"}}
	return withSchema(t, NewServer(base, Deps{}))
}

// bexCLIAgent is connectedAgent's person through the bex CLI, holding scopes.
func bexCLIAgent(scopes ...string) core.Identity {
	id := connectedAgent()
	id.ClientID, id.PlatformClient, id.CanonicalScopes = "bex-cli", true, strings.Join(scopes, " ")
	return id
}

// billingReadAnswers reads every billing read as id, on every surface, and
// returns each answer by call: REST's as "status code: message", GraphQL's as
// "code: message" and MCP's text.
func billingReadAnswers(t *testing.T, srv *Server, id core.Identity) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, path := range billingReads.rest {
		status, body := restAs(t, srv, id, http.MethodGet, path, "")
		out["REST GET "+path] = fmt.Sprintf("%d %v: %v", status, body["code"], body["message"])
	}
	for _, doc := range billingReads.gql {
		var message any
		answer := graphqlDo(t, srv, id, doc)
		if errs, _ := answer["errors"].([]any); len(errs) > 0 {
			message = errs[0].(map[string]any)["message"]
		}
		out[doc] = fmt.Sprintf("%s: %v", graphqlCode(answer), message)
	}
	for _, tool := range billingReads.mcp {
		out["MCP "+tool] = mcpText(mcpCall(t, srv, id, tool, nil))
	}
	return out
}

// No billing read is a connected app's, as on Render, whose OAuth reaches only
// an MCP server with no billing tool: each one, on every surface, answers it
// the class gates' 403 that names the dashboard. Everyone else gets past that
// to the store this server lacks: a session, the bex CLI with bex.read alone,
// an attributed key and a key with no recorded creator, which the export class
// would refuse.
func TestNoBillingReadIsAConnectedApps(t *testing.T) {
	srv := billingCallers(t)
	const says = connectedAppRefusal

	for call, answer := range billingReadAnswers(t, srv, connectedAgent()) {
		if want := "FORBIDDEN: " + says; answer != want && answer != "403 "+want {
			t.Errorf("a connected app's %s = %q, want FORBIDDEN %q", call, answer, says)
		}
	}
	missingStore := regexp.MustCompile(`^(503 <nil>: |: )?(usage unavailable|billing integration unavailable|workspaces store not configured)$`)
	for name, id := range map[string]core.Identity{
		"session":             sessionOf("usr-agent-owner"),
		"bex CLI, bex.read":   bexCLIAgent(core.ScopeRead),
		"attributed key":      keyOf("key-a"),
		"key with no creator": keyOf("key-old"),
	} {
		for call, answer := range billingReadAnswers(t, srv, id) {
			if !missingStore.MatchString(answer) {
				t.Errorf("%s's %s = %q, want past every gate to the missing store", name, call, answer)
			}
		}
	}
}

// listedToolNames lists /mcp's tools as id.
func listedToolNames(t *testing.T, srv *Server, id core.Identity) []string {
	t.Helper()
	listed, err := mcpSessionIdentity(t, srv, id).ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("tools/list as %s: %v", id.ClientID, err)
	}
	names := make([]string, 0, len(listed.Tools))
	for _, tool := range listed.Tools {
		names = append(names, tool.Name)
	}
	return names
}

// A connected app's tools/list carries no billing tool, as Render's MCP server
// lists none, and every other tool; every other caller's list is the session's.
// A billing tool the app calls anyway answers the 403 REST and GraphQL give it,
// which names the dashboard, rather than an unknown tool's -32602.
func TestAConnectedAppIsListedNoBillingTool(t *testing.T) {
	srv := billingCallers(t)
	all := listedToolNames(t, srv, sessionOf("usr-agent-owner"))
	for tool := range mcpBillingTools {
		if !slices.Contains(all, tool) {
			t.Errorf("a session is not listed %s", tool)
		}
	}

	for name, id := range map[string]core.Identity{"bex CLI": bexCLIAgent(core.ScopeRead, core.ScopeWrite), "attributed key": keyOf("key-a"), "key with no creator": keyOf("key-old")} {
		if got := listedToolNames(t, srv, id); !slices.Equal(got, all) {
			t.Errorf("%s is listed %d tools, want the session's %d", name, len(got), len(all))
		}
	}

	want := slices.DeleteFunc(slices.Clone(all), func(tool string) bool {
		_, billing := mcpBillingTools[tool]
		return billing
	})
	if app := listedToolNames(t, srv, connectedAgent()); !slices.Equal(app, want) {
		t.Errorf("a connected app is listed %d tools, want the session's %d less the %d billing tools", len(app), len(all), len(mcpBillingTools))
	}

	const says = "FORBIDDEN: apps connected with OAuth cannot do this; use the bex dashboard or CLI"
	for _, tool := range []string{"get_usage", "update_billing_info"} {
		if res := mcpCall(t, srv, connectedAgent(), tool, nil); !res.IsError || mcpText(res) != says {
			t.Errorf("a connected app calling the unlisted %s = %q, want %q", tool, mcpText(res), says)
		}
	}
}

// mcpBillingTools is exactly the tools whose verb asks a billing relation, and
// a connected app reaches none of them: the list it is not shown and the gates
// that refuse it cannot drift apart.
func TestTheUnlistedToolsAreTheBillingToolsNoAppReaches(t *testing.T) {
	billing := map[string]struct{}{}
	for op, reach := range readReachTable(t).ops {
		tool, ok := strings.CutPrefix(op, "MCP ")
		if role := reach.at(reachRole).String(); !ok || !strings.Contains(role, core.RelCanViewBilling) && !strings.Contains(role, core.RelCanManageBilling) {
			continue
		}
		billing[tool] = struct{}{}
		if reach.at(reachApp).String() != "none" || reach.at(reachAppEvery).String() != "none" {
			t.Errorf("%s asks a billing relation, but a connected app reaches it (%s)", op, reach)
		}
	}
	if !maps.Equal(billing, mcpBillingTools) {
		t.Errorf("the tools that ask a billing relation are %v; mcpBillingTools is %v", slices.Sorted(maps.Keys(billing)), slices.Sorted(maps.Keys(mcpBillingTools)))
	}
}

// The listing a connected app gets is the cached listing less the billing
// tools: each entry it keeps is the one every other caller is served, never
// built again for it.
func TestAConnectedAppsListingReusesTheCachedTools(t *testing.T) {
	registered := []*mcp.Tool{
		{Name: "list_services", InputSchema: map[string]any{"type": "object"}},
		{Name: "get_usage", InputSchema: map[string]any{"type": "object"}},
		nil,
		{Name: "create_web_service", InputSchema: map[string]any{"type": "object"}},
	}
	listMiddleware := mcpWorkspaceMiddleware(mcpWorkspaceGate{base: &core.Base{PlatformClients: coretest.PlatformClients{}}}, nil)
	list := listMiddleware(func(context.Context, string, mcp.Request) (mcp.Result, error) {
		return &mcp.ListToolsResult{Tools: registered}, nil
	})
	listAs := func(id core.Identity) []*mcp.Tool {
		res, err := list(core.WithIdentity(context.Background(), id), "tools/list", &mcp.ListToolsRequest{})
		if err != nil {
			t.Fatal(err)
		}
		return res.(*mcp.ListToolsResult).Tools
	}
	session := listAs(sessionOf("usr-agent-owner"))
	if len(session) != 4 || session[1].Name != "get_usage" {
		t.Fatalf("a session is listed %v, want the four registered", session)
	}
	if app := listAs(connectedAgent()); !slices.Equal(app, []*mcp.Tool{session[0], session[2], session[3]}) {
		t.Errorf("a connected app is listed %v, want the session's %v without get_usage", app, session)
	}
	if again := listAs(sessionOf("usr-agent-owner")); !slices.Equal(again, session) {
		t.Error("a second listing built its tools again")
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
// (w33/m975 t006); with bex.sensitive it reaches the verb, whose class gate
// then decides (TestPublishingABucketTakesTheExportClass).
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

// Publishing a bucket takes the export class on REST and GraphQL (ADR012 §7),
// since the bucket stays public after the caller's own access ends: a session,
// the bex CLI and a key with a recorded creator publish one. An app a person
// connected, whatever its scopes, and a key with no recorded creator read the
// class gates' 403, and the bucket stays private. Unpublishing takes no class
// gate, so the app may; that key has no creator whose role would let it.
func TestPublishingABucketTakesTheExportClass(t *testing.T) {
	svc, ws := newPhotosBucketForTest(t)
	sink := &fakeAuditSink{}
	srv := withSchema(t, NewServer(&core.Base{
		Client: fakeClient(sampleApp("web")), Namespace: "default", Audit: sink,
		Authz:           &relationChecker{workspace: ws, held: map[string]bool{core.RelCanManage: true}},
		PlatformClients: coretest.PlatformClients{"bex-cli": true},
		KeyCreators:     coretest.KeyCreators{"key-a": "usr-agent-owner", "key-old": ""},
	}, Deps{ObjectStorage: svc, BaseDomain: "onbex.co"}))
	isPublic := func() bool {
		t.Helper()
		b, err := svc.GetBucket(t.Context(), ws, "photos")
		if err != nil {
			t.Fatal(err)
		}
		return b.Public
	}
	start := func(public bool) {
		t.Helper()
		b, err := svc.GetBucket(t.Context(), ws, "photos")
		if err != nil {
			t.Fatal(err)
		}
		if err := svc.SetPublic(t.Context(), ws, b, public, "onbex.co"); err != nil {
			t.Fatal(err)
		}
		sink.events = nil
	}
	// Each surface's call, and its refusal as "code: message" or "".
	calls := map[string]func(id core.Identity, enabled bool) string{
		"REST": func(id core.Identity, enabled bool) string {
			status, body := restAs(t, srv, id, http.MethodPut, "/v1/object-storage/"+ws+"/buckets/photos/public", fmt.Sprintf(`{"enabled": %t}`, enabled))
			switch status {
			case http.StatusOK:
				return ""
			case http.StatusForbidden:
				return fmt.Sprintf("%v: %v", body["code"], body["message"])
			}
			return fmt.Sprintf("%d %v", status, body)
		},
		"GraphQL": func(id core.Identity, enabled bool) string {
			out := graphqlDo(t, srv, id, fmt.Sprintf(`mutation { setObjectBucketPublic(ownerId: %q, name: "photos", enabled: %t) { public } }`, ws, enabled))
			if out["errors"] == nil {
				return ""
			}
			return graphqlCode(out) + ": " + graphqlMessage(out)
		},
	}
	const noCreator = "this API key has no recorded creator, which this action needs; create a new API key"
	for name, caller := range map[string]struct {
		id                 core.Identity
		publish, unpublish string // the refusal of each; "" does it
	}{
		"session":                     {sessionOf("usr-agent-owner"), "", ""},
		"bex CLI":                     {bexCLIAgent(core.ScopeRead, core.ScopeWrite, core.ScopeSensitive), "", ""},
		"key with a recorded creator": {keyOf("key-a"), "", ""},
		"connected app":               {connectedAgent(), "FORBIDDEN: " + connectedAppRefusal, ""},
		"key with no creator":         {keyOf("key-old"), "FORBIDDEN: " + noCreator, "FORBIDDEN: forbidden"},
	} {
		for surface, call := range calls {
			start(false)
			if got := call(caller.id, true); got != caller.publish {
				t.Errorf("%s: %s's publish is refused %q, want %q", surface, name, got, caller.publish)
			}
			if got := isPublic(); got != (caller.publish == "") {
				t.Errorf("%s: after %s's publish the bucket is public: %t", surface, name, got)
			}
			if rows := auditOfVerb(sink.events, objectstorage.AuditVerbSetBucketPublic); caller.publish != "" && len(rows) != 0 {
				t.Errorf("%s: %s's refused publish left the audit rows %+v, want none: no workspace decided", surface, name, rows)
			}

			start(true)
			if got := call(caller.id, false); got != caller.unpublish {
				t.Errorf("%s: %s's unpublish is refused %q, want %q", surface, name, got, caller.unpublish)
			}
			if got := isPublic(); got != (caller.unpublish != "") {
				t.Errorf("%s: after %s's unpublish the bucket is public: %t", surface, name, got)
			}
		}
	}
}
