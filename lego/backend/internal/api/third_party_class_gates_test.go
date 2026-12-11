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
	"net/http"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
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
	srv := matrixServer(t)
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
		`mutation { renameWorkspace(id: "tea-aaaaaaaaaaaaaaaaaaaa", name: "x") { id } }`,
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
