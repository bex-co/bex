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
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
)

// key_grant_gate_test.go is w9/m496 t005's dispatch-gate proof without
// external dependencies: a scoped API key is refused, on REST, GraphQL and
// MCP alike, every operation its grant does not cover, whatever its creator
// may do (here: authorization off, so the grant is the only thing that can
// refuse). The real-Postgres and real-OpenFGA proof, where the grant also
// composes with the creator ceiling, is TestScopedAPIKeyE2E.

// grantStore is a core.KeyGrantResolver over a map the test edits between
// requests, as the edit verb does the stored row.
type grantStore struct {
	mu     sync.Mutex
	grants map[string]core.KeyGrant
	err    error
	reads  int
}

func (g *grantStore) APIKeyGrant(_ context.Context, clientID string) (core.KeyGrant, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.reads++
	if g.err != nil {
		return core.KeyGrant{}, g.err
	}
	if grant, ok := g.grants[clientID]; ok {
		return grant, nil
	}
	return core.AllKeyGrant(), nil
}

func (g *grantStore) set(clientID string, grant core.KeyGrant) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.grants[clientID] = grant
}

func grantOf(entries ...string) core.KeyGrant {
	if entries == nil {
		entries = []string{}
	}
	return core.KeyGrantFromEntries(entries)
}

func scopedKeyServer(t testing.TB) (*Server, *grantStore) {
	t.Helper()
	grants := &grantStore{grants: map[string]core.KeyGrant{}}
	base := &core.Base{Client: fakeClient(sampleApp("web")), Namespace: "default", KeyGrants: grants}
	srv := NewServer(base, Deps{})
	schema, err := srv.newSchema()
	if err != nil {
		t.Fatal(err)
	}
	srv.schema = schema
	return srv, grants
}

func restAs(t *testing.T, srv *Server, id core.Identity, method, path, body string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(core.WithIdentity(context.Background(), id))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	mux := srv.restHandler()
	srv.withScopeClassREST(mux, mux).ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func grantRefused(status int, body map[string]any) bool {
	return status == http.StatusForbidden && body["code"] == core.KeyPermissionDeniedCode
}

func TestScopedKeyIsRefusedOutsideItsGrantOnEverySurface(t *testing.T) {
	srv, grants := scopedKeyServer(t)
	key := keyOf("key-services-read")
	grants.set(key.Subject, grantOf("services:read"))

	t.Run("REST", func(t *testing.T) {
		for _, call := range []struct{ method, path, body string }{
			{http.MethodGet, "/v1/services", ""},
			{http.MethodGet, "/v1/services/web", ""},
		} {
			if status, body := restAs(t, srv, key, call.method, call.path, call.body); grantRefused(status, body) {
				t.Errorf("Services Read only key refused %s %s: %v", call.method, call.path, body)
			}
		}
		for _, call := range []struct{ method, path, body string }{
			{http.MethodPost, "/v1/services", `{"type":"web_service","name":"x"}`},
			{http.MethodDelete, "/v1/services/web", ""},
			{http.MethodPut, "/v1/services/web/env-vars/K", `{"value":"v"}`},
			{http.MethodGet, "/v1/services/web/env-vars", ""},
			{http.MethodPost, "/v1/services/web/deploys", `{}`},
			{http.MethodGet, "/v1/services/web/deploys", ""},
			{http.MethodGet, "/v1/postgres", ""},
		} {
			status, body := restAs(t, srv, key, call.method, call.path, call.body)
			if !grantRefused(status, body) {
				t.Errorf("Services Read only key %s %s = %d %v, want 403 %s", call.method, call.path, status, body, core.KeyPermissionDeniedCode)
			}
		}
		// The refusal names what is missing, in Render's error shape.
		_, body := restAs(t, srv, key, http.MethodPost, "/v1/services/web/deploys", `{}`)
		if msg, _ := body["message"].(string); !strings.Contains(msg, "Trigger and cancel deploys") || body["id"] != "forbidden" {
			t.Errorf("refusal = %v, want Render's shape naming the permission", body)
		}
	})

	t.Run("GraphQL", func(t *testing.T) {
		if out := graphqlDo(t, srv, key, `{ services { id } }`); graphqlCode(out) == core.KeyPermissionDeniedCode {
			t.Errorf("Services Read only key refused a services read: %v", out)
		}
		for _, doc := range []string{
			`mutation { deleteService(id: "web") }`,
			`mutation { setEnvVar(id: "web", key: "K", value: "v") { id } }`,
			// A batch cannot slip a refused field past a permitted one.
			`query A { services { id } } mutation B { deleteService(id: "web") }`,
			`{ services { id } deploys(serviceId: "web") { id } }`,
			// A secret through a nested field of a permitted root.
			`{ service(id: "web") { envVar(key: "K") { value } } }`,
			// The same, at the end of a fragment-spread chain longer than the
			// sensitive walk's depth cap.
			fragmentSpreadChain(maxGraphQLSensitiveWalkDepth+1, `envVar(key: "K") { value }`),
			fragmentSpreadChain(maxGraphQLSensitiveWalkDepth+1, `secretFile(name: "a.txt") { content }`),
		} {
			if out := graphqlDo(t, srv, key, doc); graphqlCode(out) != core.KeyPermissionDeniedCode {
				t.Errorf("Services Read only key ran %s: %v", doc, out)
			}
		}
		if doc := fragmentSpreadChain(maxGraphQLSensitiveWalkDepth+1, `name`); graphqlCode(graphqlDo(t, srv, key, doc)) == core.KeyPermissionDeniedCode {
			t.Errorf("Services Read only key refused a long fragment chain that reveals no value")
		}
		// A service's variable and secret-file names are Render's "View
		// environment variables and secret files" too (w36/m921), on every
		// root that reaches a service.
		for _, doc := range []string{
			`{ service(id: "web") { envVarKeys { key } } }`,
			`{ service(id: "web") { secretFileNames { name } } }`,
			`{ server(id: "web") { envVarKeys { key } } }`,
			`{ services { secretFileNames { name } } }`,
			fragmentSpreadChain(maxGraphQLSensitiveWalkDepth+1, `envVarKeys { key }`),
		} {
			out := graphqlDo(t, srv, key, doc)
			if graphqlCode(out) != core.KeyPermissionDeniedCode || !slices.Equal(graphqlRequiredGrants(out), []string{string(core.KeyServicesEnv)}) {
				t.Errorf("Services Read only key read names with %s: %v", doc, out)
			}
		}
	})

	t.Run("MCP", func(t *testing.T) {
		if res := mcpCall(t, srv, key, "list_services", map[string]any{}); strings.Contains(mcpText(res), core.KeyPermissionDeniedCode) ||
			strings.Contains(mcpText(res), "not granted") {
			t.Errorf("Services Read only key refused list_services: %s", mcpText(res))
		}
		for tool, args := range map[string]map[string]any{
			"delete_service":          {"serviceId": "web"},
			"trigger_deploy":          {"serviceId": "web"},
			"set_env_var":             {"serviceId": "web", "key": "K", "value": "v"},
			"list_postgres_instances": {},
		} {
			res := mcpCall(t, srv, key, tool, args)
			if !res.IsError || !strings.Contains(mcpText(res), "not granted") {
				t.Errorf("Services Read only key ran %s: %s", tool, mcpText(res))
			}
		}
	})
}

// A grant is several permissions, each at its own level: Deploys Run with
// Services Read triggers deploys and still cannot create a service; Render's
// Write-without-Read sets a value it cannot read back.
func TestScopedKeyGrantComposesPermissionsAndLevels(t *testing.T) {
	srv, grants := scopedKeyServer(t)
	deployer := keyOf("key-deployer")
	grants.set(deployer.Subject, grantOf("services:read", "deploys:read", "deploys_run:run"))
	for _, call := range []struct{ method, path, body string }{
		{http.MethodPost, "/v1/services/web/deploys", `{}`},
		{http.MethodPost, "/v1/services/web/deploys/dep-x/cancel", `{}`},
		{http.MethodPost, "/v1/services/web/rollback", `{"deployId":"dep-x"}`},
		{http.MethodGet, "/v1/services/web/deploys", ""},
	} {
		if status, body := restAs(t, srv, deployer, call.method, call.path, call.body); grantRefused(status, body) {
			t.Errorf("Deploys Run key refused %s %s: %v", call.method, call.path, body)
		}
	}
	if status, body := restAs(t, srv, deployer, http.MethodPost, "/v1/services", `{"type":"web_service","name":"x"}`); !grantRefused(status, body) {
		t.Errorf("Deploys Run key created a service: %d %v", status, body)
	}

	writer := keyOf("key-env-writer")
	grants.set(writer.Subject, grantOf("services_env:write"))
	if status, body := restAs(t, srv, writer, http.MethodPut, "/v1/services/web/env-vars/K", `{"value":"v"}`); grantRefused(status, body) {
		t.Errorf("Write-only key refused setting a value: %v", body)
	}
	if status, body := restAs(t, srv, writer, http.MethodGet, "/v1/services/web/env-vars/K", ""); !grantRefused(status, body) {
		t.Errorf("Write-only key read a value back: %d %v", status, body)
	}
}

// I7: an unreadable grant refuses the request (503), never falls back to the
// creator's role; an operation with no entry is refused to a scoped key.
func TestScopedKeyGrantFailsClosed(t *testing.T) {
	srv, grants := scopedKeyServer(t)
	key := keyOf("key-any")
	grants.set(key.Subject, grantOf("services:read"))

	grants.err = errors.New("postgres: connection refused")
	if status, body := restAs(t, srv, key, http.MethodGet, "/v1/services", ""); status != http.StatusServiceUnavailable {
		t.Errorf("unreadable grant = %d %v, want 503", status, body)
	}
	if out := graphqlDo(t, srv, key, `{ services { id } }`); out["data"] != nil || !strings.Contains(out["errors"].([]any)[0].(map[string]any)["message"].(string), "unavailable") {
		t.Errorf("unreadable grant answered GraphQL: %v", out)
	}
	grants.err = nil

	ctx := core.WithIdentity(context.Background(), key)
	err := srv.requireKeyGrant(ctx, "REST GET /v1/an-operation-nobody-mapped")
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Code != core.KeyPermissionDeniedCode {
		t.Errorf("unmapped operation = %v, want the grant refusal", err)
	}
	// Even an empty grant reaches what every key may: its own identity.
	grants.set(key.Subject, grantOf())
	if err := srv.requireKeyGrant(ctx, "REST GET /v1/users", "REST GET /v1/owners"); err != nil {
		t.Errorf("Clear all key refused its own identity: %v", err)
	}
	// And All reaches the unmapped too (its own gates decide), at no grant cost.
	grants.set(key.Subject, core.AllKeyGrant())
	if err := srv.requireKeyGrant(ctx, "REST GET /v1/an-operation-nobody-mapped"); err != nil {
		t.Errorf("All key refused by the grant gate: %v", err)
	}
}

// I8: a narrowed grant refuses on the key's very next request; the grant is
// read on every request, never cached.
func TestNarrowedGrantRefusesTheNextRequest(t *testing.T) {
	srv, grants := scopedKeyServer(t)
	key := keyOf("key-narrowed")
	grants.set(key.Subject, grantOf("services:read_write"))
	if status, body := restAs(t, srv, key, http.MethodDelete, "/v1/services/web", ""); grantRefused(status, body) {
		t.Fatalf("Services Read & write key refused a delete: %v", body)
	}
	grants.set(key.Subject, grantOf("services:read"))
	if status, body := restAs(t, srv, key, http.MethodDelete, "/v1/services/web", ""); !grantRefused(status, body) {
		t.Fatalf("narrowed key deleted on its next request: %d %v", status, body)
	}
	before := grants.reads
	restAs(t, srv, key, http.MethodGet, "/v1/services", "")
	restAs(t, srv, key, http.MethodGet, "/v1/services", "")
	if grants.reads-before != 2 {
		t.Errorf("two requests read the grant %d times, want once each", grants.reads-before)
	}
}

// Sessions and other callers never consult a grant.
func TestOnlyAPIKeysAreHeldToAGrant(t *testing.T) {
	srv, grants := scopedKeyServer(t)
	grants.err = errors.New("must not be read")
	session := core.Identity{Subject: "person", Method: "session"}
	if status, body := restAs(t, srv, session, http.MethodGet, "/v1/services", ""); status == http.StatusServiceUnavailable || grantRefused(status, body) {
		t.Errorf("a session was held to a grant: %d %v", status, body)
	}
}

// TestMintClassDeployHookAndInviteRefuseScopedKeysWithKeyNoGrant pins
// w34-routine/043 across MCP, REST, and GraphQL:
//   - All 12 deploy-hook and workspace-invite verbs call AuthorizeMintClass, so
//     scoped API keys (whether read-only or holding deploys_run:run and
//     workspaces:read_write) must receive the KeyNoGrant refusal naming "-"
//     and never claim deploys.run / workspace.members.manage.
//   - An All key passes the dispatch gate and is still refused by
//     AuthorizeMintClass with bare 403 FORBIDDEN (no security gate loosened).
//   - AuthorizeExportClass verbs (change_workspace_member_role,
//     create_postgres_user, create_webhook_endpoint, setEnvironmentACL) still
//     require their catalog permissions and admit attributed keys that hold
//     them past both the grant gate and AuthorizeExportClass.
func TestMintClassDeployHookAndInviteRefuseScopedKeysWithKeyNoGrant(t *testing.T) {
	grants := &grantStore{grants: map[string]core.KeyGrant{}}
	base := &core.Base{
		Client:      fakeClient(sampleApp("web")),
		Namespace:   "default",
		Workspace:   coretest.Workspaces{"tea-a"},
		KeyCreators: coretest.KeyCreators{"key-attributed": "admin-user"},
		KeyGrants:   grants,
	}
	srv := NewServer(base, Deps{})
	schema, err := srv.newSchema()
	if err != nil {
		t.Fatal(err)
	}
	srv.schema = schema

	roKey := keyOf("key-ro")
	grants.set(roKey.Subject, grantOf("services:read"))
	broadScopedKey := keyOf("key-broad-scoped")
	grants.set(broadScopedKey.Subject, grantOf("services:read_write", "deploys:read", "deploys_run:run", "workspaces:read_write"))
	allKey := keyOf("key-all")
	grants.set(allKey.Subject, core.AllKeyGrant())

	wantNoGrant := []string{string(core.KeyNoGrant)}
	wantNoGrantMsg := core.NewKeyPermissionDeniedError([]core.KeyAction{core.KeyNoGrant}).Error()
	forbiddenHints := []string{
		string(core.KeyDeploysRun), "Trigger and cancel deploys",
		string(core.KeyWorkspaceMembersManage), "Update member roles and remove members",
	}
	assertNoMisleadingHint := func(t *testing.T, label, msg string) {
		t.Helper()
		for _, bad := range forbiddenHints {
			if strings.Contains(msg, bad) {
				t.Errorf("%s message %q must not name %q", label, msg, bad)
			}
		}
	}

	scopedKeys := []struct {
		name string
		id   core.Identity
	}{
		{"read-only", roKey},
		{"deploys_run+workspaces_rw", broadScopedKey},
	}

	t.Run("REST deploy-hook and invite refuse scoped keys with KeyNoGrant", func(t *testing.T) {
		calls := []struct{ method, path, body string }{
			{http.MethodGet, "/v1/services/web/deploy-hook", ""},
			{http.MethodPost, "/v1/services/web/deploy-hook/regenerate", `{}`},
			{http.MethodPost, "/v1/workspaces/tea-a/members", `{"email":"qa@example.invalid","role":"viewer"}`},
			{http.MethodPost, "/v1/workspaces/tea-a/invites/inv-1/resend", `{}`},
		}
		for _, k := range scopedKeys {
			for _, c := range calls {
				status, body := restAs(t, srv, k.id, c.method, c.path, c.body)
				if !grantRefused(status, body) {
					t.Errorf("%s %s %s = %d %v, want 403 %s", k.name, c.method, c.path, status, body, core.KeyPermissionDeniedCode)
					continue
				}
				if got := restRequiredGrants(body); !slices.Equal(got, wantNoGrant) {
					t.Errorf("%s %s %s required = %v, want %v", k.name, c.method, c.path, got, wantNoGrant)
				}
				msg, _ := body["message"].(string)
				if msg != wantNoGrantMsg {
					t.Errorf("%s %s %s message = %q, want %q", k.name, c.method, c.path, msg, wantNoGrantMsg)
				}
				assertNoMisleadingHint(t, k.name+" "+c.method+" "+c.path, msg)
			}
		}
		// All key reaches AuthorizeMintClass and is still refused 403 FORBIDDEN.
		for _, c := range calls {
			status, body := restAs(t, srv, allKey, c.method, c.path, c.body)
			if status != http.StatusForbidden || body["code"] == core.KeyPermissionDeniedCode {
				t.Errorf("All key %s %s = %d %v, want bare 403 FORBIDDEN from AuthorizeMintClass", c.method, c.path, status, body)
			}
		}
	})

	t.Run("GraphQL deploy-hook and invite refuse scoped keys with KeyNoGrant", func(t *testing.T) {
		docs := []struct{ name, doc string }{
			{"deployHook", `{ deployHook(serviceId: "web") { url } }`},
			{"regenerateDeployHook", `mutation { regenerateDeployHook(serviceId: "web") { url } }`},
			{"inviteWorkspaceMember", `mutation { inviteWorkspaceMember(workspaceId: "tea-a", email: "qa@example.invalid", role: "viewer") { id } }`},
			{"resendWorkspaceInvite", `mutation { resendWorkspaceInvite(workspaceId: "tea-a", inviteId: "inv-1") { id } }`},
		}
		for _, k := range scopedKeys {
			for _, d := range docs {
				out := graphqlDo(t, srv, k.id, d.doc)
				if graphqlCode(out) != core.KeyPermissionDeniedCode {
					t.Errorf("%s GQL %s = %v, want %s", k.name, d.name, out, core.KeyPermissionDeniedCode)
					continue
				}
				if got := graphqlRequiredGrants(out); !slices.Equal(got, wantNoGrant) {
					t.Errorf("%s GQL %s required = %v, want %v", k.name, d.name, got, wantNoGrant)
				}
				msg := graphqlMessage(out)
				if msg != wantNoGrantMsg {
					t.Errorf("%s GQL %s message = %q, want %q", k.name, d.name, msg, wantNoGrantMsg)
				}
				assertNoMisleadingHint(t, k.name+" GQL "+d.name, msg)
			}
		}
		for _, d := range docs {
			out := graphqlDo(t, srv, allKey, d.doc)
			if code := graphqlCode(out); code != "FORBIDDEN" {
				t.Errorf("All key GQL %s code = %q (%v), want FORBIDDEN from AuthorizeMintClass", d.name, code, out)
			}
		}
	})

	t.Run("MCP deploy-hook and invite refuse scoped keys with KeyNoGrant", func(t *testing.T) {
		tools := []struct {
			name string
			args map[string]any
		}{
			{"get_deploy_hook", map[string]any{"serviceId": "web"}},
			{"regenerate_deploy_hook", map[string]any{"serviceId": "web"}},
			{"invite_workspace_member", map[string]any{"email": "qa@example.invalid", "role": "viewer"}},
			{"resend_workspace_invite", map[string]any{"inviteId": "inv-1"}},
		}
		for _, k := range scopedKeys {
			for _, tc := range tools {
				res := mcpCall(t, srv, k.id, tc.name, tc.args)
				txt := mcpText(res)
				if !res.IsError || !strings.Contains(txt, core.KeyPermissionDeniedCode) || !strings.Contains(txt, wantNoGrantMsg) {
					t.Errorf("%s MCP %s = isError=%v %q, want %s with %q", k.name, tc.name, res.IsError, txt, core.KeyPermissionDeniedCode, wantNoGrantMsg)
				}
				assertNoMisleadingHint(t, k.name+" MCP "+tc.name, txt)
			}
		}
		for _, tc := range tools {
			res := mcpCall(t, srv, allKey, tc.name, tc.args)
			txt := mcpText(res)
			if !res.IsError || strings.Contains(txt, core.KeyPermissionDeniedCode) || !strings.Contains(txt, "FORBIDDEN") {
				t.Errorf("All key MCP %s = isError=%v %q, want bare FORBIDDEN from AuthorizeMintClass", tc.name, res.IsError, txt)
			}
		}
	})

	t.Run("AuthorizeExportClass verbs still require their catalog grants and admit attributed keys", func(t *testing.T) {
		attrKey := keyOf("key-attributed")
		// Without the catalog grant, each export-class verb fails at the grant gate
		// naming its exact catalog action.
		grants.set(attrKey.Subject, grantOf("services:read"))
		exportCases := []struct {
			tool       string
			args       map[string]any
			grantEntry string
			wantAction core.KeyAction
		}{
			{"change_workspace_member_role", map[string]any{"userId": "user-2", "role": "viewer"}, "workspaces:read_write", core.KeyWorkspaceMembersManage},
			{"create_postgres_user", map[string]any{"postgresId": "dpg-1", "name": "alice"}, "postgres_credentials:read_write", core.KeyPostgresCredentialsManage},
			{"create_webhook_endpoint", map[string]any{"name": "h", "url": "https://example.com/hook", "eventTypes": []string{"deploy_ended"}}, "workspaces:read_write", core.KeyWorkspaceWebhooksManage},
		}
		for _, tc := range exportCases {
			grants.set(attrKey.Subject, grantOf("services:read"))
			res := mcpCall(t, srv, attrKey, tc.tool, tc.args)
			txt := mcpText(res)
			if !res.IsError || !strings.Contains(txt, core.KeyPermissionDeniedCode) || !strings.Contains(txt, core.KeyActionName(tc.wantAction)) {
				t.Errorf("ungranted MCP %s = isError=%v %q, want %s naming %q", tc.tool, res.IsError, txt, core.KeyPermissionDeniedCode, core.KeyActionName(tc.wantAction))
			}

			// With the catalog grant on an attributed key, it clears BOTH the
			// key-grant gate AND AuthorizeExportClass (any downstream error is
			// store/resource state, never api_key_permission_denied or bare FORBIDDEN).
			grants.set(attrKey.Subject, grantOf(tc.grantEntry))
			res = mcpCall(t, srv, attrKey, tc.tool, tc.args)
			txt = mcpText(res)
			if strings.Contains(txt, core.KeyPermissionDeniedCode) || strings.Contains(txt, "FORBIDDEN: forbidden") {
				t.Errorf("granted attributed key MCP %s = isError=%v %q, want to clear grant gate and AuthorizeExportClass", tc.tool, res.IsError, txt)
			}
		}

		// Same check for REST & GraphQL setEnvironmentACL (KeyProjectsProtect).
		grants.set(attrKey.Subject, grantOf("services:read"))
		status, body := restAs(t, srv, attrKey, http.MethodPatch, "/v1/environments/env-1/acl", `{"protectedStatus":"unprotected","networkIsolationEnabled":false}`)
		if !grantRefused(status, body) || !slices.Equal(restRequiredGrants(body), []string{string(core.KeyProjectsProtect)}) {
			t.Errorf("ungranted REST PATCH /v1/environments/{id}/acl = %d %v, want 403 %s [%s]", status, body, core.KeyPermissionDeniedCode, core.KeyProjectsProtect)
		}
		out := graphqlDo(t, srv, attrKey, `mutation { setEnvironmentACL(id: "env-1", protectedStatus: "unprotected", networkIsolationEnabled: false) { id } }`)
		if graphqlCode(out) != core.KeyPermissionDeniedCode || !slices.Equal(graphqlRequiredGrants(out), []string{string(core.KeyProjectsProtect)}) {
			t.Errorf("ungranted GQL setEnvironmentACL = %v, want %s [%s]", out, core.KeyPermissionDeniedCode, core.KeyProjectsProtect)
		}

		grants.set(attrKey.Subject, grantOf("projects:read_write"))
		status, body = restAs(t, srv, attrKey, http.MethodPatch, "/v1/environments/env-1/acl", `{"protectedStatus":"unprotected","networkIsolationEnabled":false}`)
		if status == http.StatusForbidden {
			t.Errorf("granted attributed key REST PATCH /v1/environments/{id}/acl = %d %v, want to clear grant gate and AuthorizeExportClass", status, body)
		}
		out = graphqlDo(t, srv, attrKey, `mutation { setEnvironmentACL(id: "env-1", protectedStatus: "unprotected", networkIsolationEnabled: false) { id } }`)
		if code := graphqlCode(out); code == core.KeyPermissionDeniedCode || code == "FORBIDDEN" {
			t.Errorf("granted attributed key GQL setEnvironmentACL = %v, want to clear grant gate and AuthorizeExportClass", out)
		}
	})
}

// TestInvitePreviewAndAcceptRefuseAPIKeysAcrossSurfaces pins w34-routine/044
// across REST, GraphQL, and MCP:
//   - Scoped API keys receive 403 api_key_permission_denied naming ["-"]
//     (KeyNoGrant) at dispatch.
//   - All-permissions API keys pass the dispatch grant gate and are refused
//     with bare 403 FORBIDDEN by AuthorizeMintClass before any token lookup or
//     redemption (never INVITE_INVALID).
//   - Third-party human OAuth tokens are likewise refused 403 FORBIDDEN by
//     AuthorizeMintClass across all 10 invite preview and accept operations.
func TestInvitePreviewAndAcceptRefuseAPIKeysAcrossSurfaces(t *testing.T) {
	grants := &grantStore{grants: map[string]core.KeyGrant{}}
	base := &core.Base{
		Client:          fakeClient(sampleApp("web")),
		Namespace:       "default",
		Workspace:       coretest.Workspaces{"tea-a"},
		KeyGrants:       grants,
		PlatformClients: coretest.PlatformClients{"bex-mobile": true},
	}
	srv := NewServer(base, Deps{})
	schema, err := srv.newSchema()
	if err != nil {
		t.Fatal(err)
	}
	srv.schema = schema

	scopedKey := keyOf("key-scoped-invite")
	grants.set(scopedKey.Subject, grantOf("workspaces:read_write", "services:read_write"))
	allKey := keyOf("key-all-invite")
	grants.set(allKey.Subject, core.AllKeyGrant())
	thirdPartyHuman := core.Identity{
		Subject: "human-1", ClientID: "dcr-agent-7", Method: core.MethodOAuth2,
		Human: true, CanonicalScopes: core.ScopeRead + " " + core.ScopeWrite,
	}

	const probeToken = "00000000000000000000000000000000"
	wantNoGrant := []string{string(core.KeyNoGrant)}

	t.Run("REST", func(t *testing.T) {
		paths := []string{"/v1/invites/accept", "/v1/invites/preview"}
		body := `{"token":"` + probeToken + `"}`
		for _, p := range paths {
			status, resp := restAs(t, srv, scopedKey, http.MethodPost, p, body)
			if !grantRefused(status, resp) || !slices.Equal(restRequiredGrants(resp), wantNoGrant) {
				t.Errorf("scoped key POST %s = %d %v, want 403 %s %v", p, status, resp, core.KeyPermissionDeniedCode, wantNoGrant)
			}
			for _, tc := range []struct {
				name string
				id   core.Identity
			}{
				{"All key", allKey},
				{"third-party OAuth", thirdPartyHuman},
			} {
				status, resp := restAs(t, srv, tc.id, http.MethodPost, p, body)
				if status != http.StatusForbidden || resp["code"] != "FORBIDDEN" {
					t.Errorf("%s POST %s = %d %v, want 403 FORBIDDEN", tc.name, p, status, resp)
				}
			}
		}
	})

	t.Run("GraphQL", func(t *testing.T) {
		docs := []struct{ name, doc string }{
			{"acceptWorkspaceInvite", `mutation { acceptWorkspaceInvite(token: "` + probeToken + `") { workspaceId role } }`},
			{"acceptOrganizationInvite", `mutation { acceptOrganizationInvite(token: "` + probeToken + `") { organizationId role } }`},
			{"workspaceInvitePreview", `{ workspaceInvitePreview(token: "` + probeToken + `") { workspaceId role } }`},
			{"organizationInvitePreview", `{ organizationInvitePreview(token: "` + probeToken + `") { organizationId role } }`},
		}
		for _, d := range docs {
			out := graphqlDo(t, srv, scopedKey, d.doc)
			if graphqlCode(out) != core.KeyPermissionDeniedCode || !slices.Equal(graphqlRequiredGrants(out), wantNoGrant) {
				t.Errorf("scoped key GQL %s = %v, want %s %v", d.name, out, core.KeyPermissionDeniedCode, wantNoGrant)
			}
			for _, tc := range []struct {
				name string
				id   core.Identity
			}{
				{"All key", allKey},
				{"third-party OAuth", thirdPartyHuman},
			} {
				out := graphqlDo(t, srv, tc.id, d.doc)
				if code := graphqlCode(out); code != "FORBIDDEN" {
					t.Errorf("%s GQL %s code = %q (%v), want FORBIDDEN", tc.name, d.name, code, out)
				}
			}
		}
	})

	t.Run("MCP", func(t *testing.T) {
		tools := []string{
			"accept_workspace_invite",
			"accept_organization_invite",
			"preview_workspace_invite",
			"preview_organization_invite",
		}
		args := map[string]any{"token": probeToken}
		for _, tool := range tools {
			res := mcpCall(t, srv, scopedKey, tool, args)
			if txt := mcpText(res); !res.IsError || !strings.Contains(txt, core.KeyPermissionDeniedCode) {
				t.Errorf("scoped key MCP %s = isError=%v %q, want %s", tool, res.IsError, txt, core.KeyPermissionDeniedCode)
			}
			for _, tc := range []struct {
				name string
				id   core.Identity
			}{
				{"All key", allKey},
				{"third-party OAuth", thirdPartyHuman},
			} {
				res := mcpCall(t, srv, tc.id, tool, args)
				txt := mcpText(res)
				if !res.IsError || strings.Contains(txt, core.KeyPermissionDeniedCode) || !strings.Contains(txt, "FORBIDDEN") {
					t.Errorf("%s MCP %s = isError=%v %q, want bare FORBIDDEN", tc.name, tool, res.IsError, txt)
				}
			}
		}
	})
}

// TestScopedKeyBlueprintPlanOnlyVsApplyPermissions pins w34-routine/052 and
// w34-routine/066 across MCP, REST, and GraphQL:
//   - Plan-only operations (MCP create_blueprint, MCP plan_blueprint, REST
//     POST /v1/blueprints/{id}/syncs, GQL Mutation.createPlannedBlueprint, and
//     GQL Mutation.planBlueprintSync) require blueprints:read_write + git:read
//     (blueprints.manage + git.view) at the static gate, never the
//     cross-resource apply actions.
//   - Apply operations (MCP approve_blueprint/sync_blueprint/deploy, REST POST
//     /v1/blueprints/{id}/approve, /v1/blueprints/{id}/sync, /v1/blueprints/deploy,
//     /v1/blueprints, and GQL Mutation.approveBlueprint/syncBlueprint/createBlueprint)
//     continue refusing a blueprints:read_write + git:read key with the full
//     8-action apply set.
//   - A blueprints:read_write-only key (missing git:read) and a
//     blueprints:read-only key are refused on all plan-only operations with
//     api_key_permission_denied requiring [blueprints.manage, git.view].
func TestScopedKeyBlueprintPlanOnlyVsApplyPermissions(t *testing.T) {
	srv, grants := scopedKeyServer(t)

	planKey := keyOf("key-blueprints-plan")
	grants.set(planKey.Subject, grantOf("blueprints:read_write", "git:read"))
	rwKey := keyOf("key-blueprints-rw")
	grants.set(rwKey.Subject, grantOf("blueprints:read_write"))
	readKey := keyOf("key-blueprints-read")
	grants.set(readKey.Subject, grantOf("blueprints:read"))

	const bpID = "exs-00000000000000000000"
	const repoURL = "https://github.com/bex-co/bex"
	wantPlanOnly := []string{string(core.KeyBlueprintsManage), string(core.KeyGitView)}
	wantApply := []string{
		string(core.KeyBlueprintsManage),
		string(core.KeyEnvGroupsManage),
		string(core.KeyEnvGroupsValuesSet),
		string(core.KeyKeyValueManage),
		string(core.KeyPostgresManage),
		string(core.KeyProjectsManage),
		string(core.KeyServicesEnvSet),
		string(core.KeyServicesManage),
	}
	slices.Sort(wantApply)

	t.Run("MCP plan-only passes blueprints:read_write+git:read and refuses missing grants", func(t *testing.T) {
		for _, tc := range []struct {
			tool string
			args map[string]any
		}{
			{"create_blueprint", map[string]any{"repoUrl": repoURL, "path": "render.yaml"}},
			{"plan_blueprint", map[string]any{"blueprintId": bpID}},
		} {
			res := mcpCall(t, srv, planKey, tc.tool, tc.args)
			if txt := mcpText(res); strings.Contains(txt, core.KeyPermissionDeniedCode) {
				t.Errorf("blueprints:read_write+git:read key refused on MCP %s: %s", tc.tool, txt)
			}
			for _, denied := range []struct {
				label string
				id    core.Identity
			}{
				{"blueprints:read_write without git:read", rwKey},
				{"blueprints:read", readKey},
			} {
				resDenied := mcpCall(t, srv, denied.id, tc.tool, tc.args)
				if txt := mcpText(resDenied); !resDenied.IsError || !strings.Contains(txt, core.KeyPermissionDeniedCode) ||
					!strings.Contains(txt, core.KeyActionName(core.KeyBlueprintsManage)) ||
					!strings.Contains(txt, core.KeyActionName(core.KeyGitView)) ||
					strings.Contains(txt, core.KeyActionName(core.KeyServicesManage)) {
					t.Errorf("%s key on MCP %s = isError=%v %q, want %s naming %q and %q",
						denied.label, tc.tool, resDenied.IsError, txt, core.KeyPermissionDeniedCode,
						core.KeyActionName(core.KeyBlueprintsManage), core.KeyActionName(core.KeyGitView))
				}
			}
		}
	})

	t.Run("MCP apply ops refuse blueprints:read_write+git:read", func(t *testing.T) {
		for _, tc := range []struct {
			tool string
			args map[string]any
		}{
			{"approve_blueprint", map[string]any{"blueprintId": bpID}},
			{"sync_blueprint", map[string]any{"id": bpID}},
			{"deploy", map[string]any{"repo": repoURL, "bexYaml": "services: []"}},
		} {
			res := mcpCall(t, srv, planKey, tc.tool, tc.args)
			if txt := mcpText(res); !res.IsError || !strings.Contains(txt, core.KeyPermissionDeniedCode) ||
				!strings.Contains(txt, core.KeyActionName(core.KeyServicesManage)) {
				t.Errorf("blueprints:read_write+git:read key on MCP %s = isError=%v %q, want %s naming %q",
					tc.tool, res.IsError, txt, core.KeyPermissionDeniedCode, core.KeyActionName(core.KeyServicesManage))
			}
		}
	})

	t.Run("REST plan-only passes blueprints:read_write+git:read and refuses missing grants", func(t *testing.T) {
		status, body := restAs(t, srv, planKey, http.MethodPost, "/v1/blueprints/"+bpID+"/syncs", `{}`)
		if grantRefused(status, body) {
			t.Errorf("blueprints:read_write+git:read key refused on REST POST /v1/blueprints/{id}/syncs: %d %v", status, body)
		}
		for _, denied := range []struct {
			label string
			id    core.Identity
		}{
			{"blueprints:read_write without git:read", rwKey},
			{"blueprints:read", readKey},
		} {
			statusDenied, bodyDenied := restAs(t, srv, denied.id, http.MethodPost, "/v1/blueprints/"+bpID+"/syncs", `{}`)
			if !grantRefused(statusDenied, bodyDenied) || !slices.Equal(restRequiredGrants(bodyDenied), wantPlanOnly) {
				t.Errorf("%s key on REST POST /v1/blueprints/{id}/syncs = %d %v (required=%v), want 403 %s %v",
					denied.label, statusDenied, bodyDenied, restRequiredGrants(bodyDenied), core.KeyPermissionDeniedCode, wantPlanOnly)
			}
		}
	})

	t.Run("REST apply ops refuse blueprints:read_write+git:read", func(t *testing.T) {
		for _, tc := range []struct{ path, body string }{
			{"/v1/blueprints/" + bpID + "/approve", `{}`},
			{"/v1/blueprints/" + bpID + "/sync", `{}`},
			{"/v1/blueprints/deploy", `{"repo":"` + repoURL + `","bexYaml":"services: []"}`},
			{"/v1/blueprints", `{"repo":"` + repoURL + `"}`},
		} {
			status, body := restAs(t, srv, planKey, http.MethodPost, tc.path, tc.body)
			if !grantRefused(status, body) || !slices.Equal(restRequiredGrants(body), wantApply) {
				t.Errorf("blueprints:read_write+git:read key on REST POST %s = %d %v (required=%v), want 403 %s %v",
					tc.path, status, body, restRequiredGrants(body), core.KeyPermissionDeniedCode, wantApply)
			}
		}
	})

	t.Run("GraphQL plan-only vs apply parity", func(t *testing.T) {
		for _, tc := range []struct{ name, doc string }{
			{"createPlannedBlueprint", `mutation { createPlannedBlueprint(name: "demo", repo: "` + repoURL + `") { planningOutcome } }`},
			{"planBlueprintSync", `mutation { planBlueprintSync(id: "` + bpID + `") { planningOutcome } }`},
		} {
			if out := graphqlDo(t, srv, planKey, tc.doc); graphqlCode(out) == core.KeyPermissionDeniedCode {
				t.Errorf("blueprints:read_write+git:read key refused on GQL %s: %v", tc.name, out)
			}
			for _, denied := range []struct {
				label string
				id    core.Identity
			}{
				{"blueprints:read_write without git:read", rwKey},
				{"blueprints:read", readKey},
			} {
				outDenied := graphqlDo(t, srv, denied.id, tc.doc)
				if graphqlCode(outDenied) != core.KeyPermissionDeniedCode || !slices.Equal(graphqlRequiredGrants(outDenied), wantPlanOnly) {
					t.Errorf("%s key on GQL %s = %v (required=%v), want %s %v",
						denied.label, tc.name, outDenied, graphqlRequiredGrants(outDenied), core.KeyPermissionDeniedCode, wantPlanOnly)
				}
			}
		}
		for _, tc := range []struct{ name, doc string }{
			{"approveBlueprint", `mutation { approveBlueprint(id: "` + bpID + `") { id } }`},
			{"syncBlueprint", `mutation { syncBlueprint(id: "` + bpID + `") { blueprint { id } } }`},
			{"createBlueprint", `mutation { createBlueprint(repo: "` + repoURL + `") { id } }`},
		} {
			out := graphqlDo(t, srv, planKey, tc.doc)
			if graphqlCode(out) != core.KeyPermissionDeniedCode || !slices.Equal(graphqlRequiredGrants(out), wantApply) {
				t.Errorf("blueprints:read_write+git:read key on GQL %s = %v (required=%v), want %s %v",
					tc.name, out, graphqlRequiredGrants(out), core.KeyPermissionDeniedCode, wantApply)
			}
		}
	})
}

// w36/m839 (t001 & t003): verify cross-surface Postgres scoped API-key gates
// and OpClassMint enforcement on databaseParameterSpec, ExecuteQuery
// (allowWrites: true), create_postgres_user / /users / createDatabaseUser, and
// CreateCredential / DeleteCredential / DeleteUser.
func TestPostgresScopedKeyAndMintParityAcrossSurfaces(t *testing.T) {
	grants := &grantStore{grants: map[string]core.KeyGrant{}}
	base := &core.Base{
		Client:      fakeClient(sampleApp("web")),
		Namespace:   "default",
		KeyGrants:   grants,
		KeyCreators: coretest.KeyCreators{"key-pg": "admin-user"},
	}
	srv := NewServer(base, Deps{})
	schema, err := srv.newSchema()
	if err != nil {
		t.Fatal(err)
	}
	srv.schema = schema
	key := core.Identity{Subject: "key-pg", ClientID: "key-pg", Method: core.MethodOAuth2}

	t.Run("GQL Query.databaseParameterSpec requires KeyPostgresView", func(t *testing.T) {
		grants.set(key.Subject, grantOf("services:read"))
		out := graphqlDo(t, srv, key, `query { databaseParameterSpec(id: "dpg-missing0000000000000") { name } }`)
		if graphqlCode(out) != core.KeyPermissionDeniedCode || !slices.Equal(graphqlRequiredGrants(out), []string{string(core.KeyPostgresView)}) {
			t.Fatalf("services:read on databaseParameterSpec = %v, want %s [%s]", out, core.KeyPermissionDeniedCode, core.KeyPostgresView)
		}
		grants.set(key.Subject, grantOf("postgres:read"))
		out = graphqlDo(t, srv, key, `query { databaseParameterSpec(id: "dpg-missing0000000000000") { name } }`)
		if graphqlCode(out) == core.KeyPermissionDeniedCode {
			t.Fatalf("postgres:read refused on databaseParameterSpec: %v", out)
		}
	})

	t.Run("create_postgres_user / /users / createDatabaseUser require KeyPostgresCredentials alongside KeyPostgresCredentialsManage", func(t *testing.T) {
		grants.set(key.Subject, grantOf("postgres_credentials:write"))

		wantUserGrants := []string{string(core.KeyPostgresCredentialsManage), string(core.KeyPostgresCredentials)}
		status, body := restAs(t, srv, key, http.MethodPost, "/v1/postgres/dpg-1/users", `{"name":"u1"}`)
		if !grantRefused(status, body) || !slices.Equal(restRequiredGrants(body), wantUserGrants) {
			t.Errorf("postgres_credentials:write on REST POST /users = %d %v, want 403 %v", status, body, wantUserGrants)
		}
		out := graphqlDo(t, srv, key, `mutation { createDatabaseUser(id: "dpg-1", name: "u1") { name password } }`)
		if graphqlCode(out) != core.KeyPermissionDeniedCode || !slices.Equal(graphqlRequiredGrants(out), wantUserGrants) {
			t.Errorf("postgres_credentials:write on GQL createDatabaseUser = %v, want %s %v", out, core.KeyPermissionDeniedCode, wantUserGrants)
		}
		res := mcpCall(t, srv, key, "create_postgres_user", map[string]any{"postgresId": "dpg-1", "name": "u1"})
		if txt := mcpText(res); !res.IsError || !strings.Contains(txt, core.KeyPermissionDeniedCode) || !strings.Contains(txt, core.KeyActionName(core.KeyPostgresCredentials)) {
			t.Errorf("postgres_credentials:write on MCP create_postgres_user = %v %q, want %s naming %q", res.IsError, txt, core.KeyPermissionDeniedCode, core.KeyActionName(core.KeyPostgresCredentials))
		}

		// Control: passwordless CreateCredential and delete verbs still clear the grant gate on postgres_credentials:write.
		status, body = restAs(t, srv, key, http.MethodPost, "/v1/postgres/dpg-1/credentials", `{"username":"u1"}`)
		if grantRefused(status, body) {
			t.Errorf("postgres_credentials:write refused on REST POST /credentials: %d %v", status, body)
		}
		res = mcpCall(t, srv, key, "delete_postgres_user", map[string]any{"postgresId": "dpg-1", "name": "u1"})
		if strings.Contains(mcpText(res), core.KeyPermissionDeniedCode) {
			t.Errorf("postgres_credentials:write refused on MCP delete_postgres_user: %s", mcpText(res))
		}

		// With postgres_credentials:read_write, all three plaintext-user surfaces clear the grant gate.
		grants.set(key.Subject, grantOf("postgres_credentials:read_write"))
		status, body = restAs(t, srv, key, http.MethodPost, "/v1/postgres/dpg-1/users", `{"name":"u1"}`)
		if grantRefused(status, body) {
			t.Errorf("postgres_credentials:read_write refused on REST POST /users: %d %v", status, body)
		}
		out = graphqlDo(t, srv, key, `mutation { createDatabaseUser(id: "dpg-1", name: "u1") { name } }`)
		if graphqlCode(out) == core.KeyPermissionDeniedCode {
			t.Errorf("postgres_credentials:read_write refused on GQL createDatabaseUser: %v", out)
		}
		res = mcpCall(t, srv, key, "create_postgres_user", map[string]any{"postgresId": "dpg-1", "name": "u1"})
		if strings.Contains(mcpText(res), core.KeyPermissionDeniedCode) {
			t.Errorf("postgres_credentials:read_write refused on MCP create_postgres_user: %s", mcpText(res))
		}
	})

	t.Run("REST /query and GQL executeDatabaseQuery with allowWrites:true refuse postgres_credentials:read", func(t *testing.T) {
		grants.set(key.Subject, grantOf("postgres_credentials:read"))
		status, body := restAs(t, srv, key, http.MethodPost, "/v1/postgres/dpg-1/query", `{"sql":"CREATE TABLE x(id int)","allowWrites":true}`)
		if !grantRefused(status, body) || !slices.Equal(restRequiredGrants(body), []string{string(core.KeyPostgresManage)}) {
			t.Errorf("postgres_credentials:read on REST /query allowWrites=true = %d %v, want 403 [%s]", status, body, core.KeyPostgresManage)
		}
		out := graphqlDo(t, srv, key, `mutation { executeDatabaseQuery(id: "dpg-1", sql: "CREATE TABLE x(id int)", allowWrites: true) { rowCount } }`)
		if graphqlCode(out) != core.KeyPermissionDeniedCode || !slices.Equal(graphqlRequiredGrants(out), []string{string(core.KeyPostgresManage)}) {
			t.Errorf("postgres_credentials:read on GQL executeDatabaseQuery allowWrites=true = %v, want %s [%s]", out, core.KeyPermissionDeniedCode, core.KeyPostgresManage)
		}
		// Read-only query clears the key grant gate (downstream 404 for unknown DB).
		status, body = restAs(t, srv, key, http.MethodPost, "/v1/postgres/dpg-1/query", `{"sql":"SELECT 1","allowWrites":false}`)
		if grantRefused(status, body) {
			t.Errorf("postgres_credentials:read refused on REST /query allowWrites=false: %d %v", status, body)
		}
	})

	t.Run("delegated OAuth 2.1 bex.write tokens are refused on CreateCredential, DeleteCredential, and DeleteUser across REST, GraphQL, and MCP", func(t *testing.T) {
		oauthWrite := core.Identity{
			Subject:         "user-1",
			ClientID:        "dcr-third-party",
			Method:          core.MethodOAuth2,
			Human:           true,
			CanonicalScopes: core.ScopeWrite,
		}
		for _, tc := range []struct{ method, path, body string }{
			{http.MethodPost, "/v1/postgres/dpg-1/credentials", `{"username":"hijack"}`},
			{http.MethodDelete, "/v1/postgres/dpg-1/credentials/u1", ""},
			{http.MethodDelete, "/v1/postgres/dpg-1/users/u1", ""},
		} {
			status, body := restAs(t, srv, oauthWrite, tc.method, tc.path, tc.body)
			if status != http.StatusForbidden {
				t.Errorf("OAuth bex.write on REST %s %s = %d %v, want 403", tc.method, tc.path, status, body)
			}
		}
		for _, tc := range []struct{ name, doc string }{
			{"createDatabaseCredential", `mutation { createDatabaseCredential(id: "dpg-1", username: "hijack") { username } }`},
			{"deleteDatabaseCredential", `mutation { deleteDatabaseCredential(id: "dpg-1", username: "u1") { username } }`},
			{"deleteDatabaseUser", `mutation { deleteDatabaseUser(id: "dpg-1", name: "u1") }`},
		} {
			out := graphqlDo(t, srv, oauthWrite, tc.doc)
			if out["errors"] == nil {
				t.Errorf("OAuth bex.write on GQL %s succeeded: %v", tc.name, out)
			}
		}
		for _, tc := range []struct {
			tool string
			args map[string]any
		}{
			{"create_postgres_credential", map[string]any{"postgresId": "dpg-1", "username": "hijack"}},
			{"delete_postgres_credential", map[string]any{"postgresId": "dpg-1", "username": "u1"}},
			{"delete_postgres_user", map[string]any{"postgresId": "dpg-1", "name": "u1"}},
		} {
			res := mcpCall(t, srv, oauthWrite, tc.tool, tc.args)
			if !res.IsError {
				t.Errorf("OAuth bex.write on MCP %s succeeded: %s", tc.tool, mcpText(res))
			}
		}
	})
}

// w31/253: GQL Query.projectMetrics is unconditionally project-scoped and must
// refuse a monitoring:read-only scoped API key at the dispatch gate with
// api_key_permission_denied (requiring projects.view).
func TestProjectMetricsRequiresProjectsViewGrant(t *testing.T) {
	srv, grants := scopedKeyServer(t)
	key := keyOf("key-mon-only")
	grants.set(key.Subject, grantOf("monitoring:read"))

	out := graphqlDo(t, srv, key, `{ projectMetrics(query: {project: "prj-1", name: "CPU"}) { resources { id } } }`)
	errs, _ := out["errors"].([]any)
	if len(errs) == 0 {
		t.Fatalf("monitoring:read-only key reached projectMetrics: %v", out)
	}
	first, _ := errs[0].(map[string]any)
	ext, _ := first["extensions"].(map[string]any)
	if ext["code"] != core.KeyPermissionDeniedCode {
		t.Fatalf("projectMetrics error = %v, want %s", first, core.KeyPermissionDeniedCode)
	}
}

// w34-routine/093: REST GET /v1/api-keys/permissions, GraphQL
// apiKeyPermissionCatalog, and MCP list_api_key_permissions expose only "read"
// (deploys.view) under deploys and only "run" (deploys.run, deploys.rollback)
// under deploys_run; minting with {"permission":"deploys","level":"run"} is
// refused with 400 on all three surfaces.
func TestDeploysPermissionCatalogAndMintAcrossSurfaces(t *testing.T) {
	base := &core.Base{
		Client:    fakeClient(sampleApp("web")),
		Namespace: "default",
		Workspace: coretest.Workspaces{"tea-a"},
	}
	srv := NewServer(base, Deps{APIKeys: newFakeKeyStore()})
	schema, err := srv.newSchema()
	if err != nil {
		t.Fatal(err)
	}
	srv.schema = schema
	person := core.Identity{Subject: "person-1", Method: core.MethodSession}

	type levelView struct {
		Level   string `json:"level"`
		Actions []struct {
			ID string `json:"id"`
		} `json:"actions"`
	}
	type permView struct {
		ID     string      `json:"id"`
		Levels []levelView `json:"levels"`
	}
	type areaView struct {
		ID          string     `json:"id"`
		Permissions []permView `json:"permissions"`
	}
	assertDeploysArea := func(t *testing.T, surface string, areas []areaView) {
		t.Helper()
		for _, a := range areas {
			if a.ID != "deploys" {
				continue
			}
			if len(a.Permissions) != 2 {
				t.Fatalf("%s deploys permissions = %+v, want 2", surface, a.Permissions)
			}
			dep, depRun := a.Permissions[0], a.Permissions[1]
			if dep.ID != "deploys" || len(dep.Levels) != 1 || dep.Levels[0].Level != "read" ||
				len(dep.Levels[0].Actions) != 1 || dep.Levels[0].Actions[0].ID != string(core.KeyDeploysView) {
				t.Errorf("%s deploys = %+v, want single level read [deploys.view]", surface, dep)
			}
			if depRun.ID != "deploys_run" || len(depRun.Levels) != 1 || depRun.Levels[0].Level != "run" ||
				len(depRun.Levels[0].Actions) != 2 ||
				depRun.Levels[0].Actions[0].ID != string(core.KeyDeploysRun) ||
				depRun.Levels[0].Actions[1].ID != string(core.KeyDeploysRollback) {
				t.Errorf("%s deploys_run = %+v, want single level run [deploys.run, deploys.rollback]", surface, depRun)
			}
			return
		}
		t.Fatalf("%s catalog missing deploys area", surface)
	}

	t.Run("REST", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/v1/api-keys/permissions", nil).WithContext(core.WithIdentity(context.Background(), person))
		rec := httptest.NewRecorder()
		mux := srv.restHandler()
		srv.withScopeClassREST(mux, mux).ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /v1/api-keys/permissions = %d %s", rec.Code, rec.Body.String())
		}
		var areas []areaView
		if err := json.Unmarshal(rec.Body.Bytes(), &areas); err != nil {
			t.Fatalf("decode REST catalog: %v", err)
		}
		assertDeploysArea(t, "REST", areas)

		status, body := restAs(t, srv, person, http.MethodPost, "/v1/api-keys",
			`{"name":"bad-deploys-run","permissions":{"all":false,"grants":[{"permission":"deploys","level":"run"}]}}`)
		if status != http.StatusBadRequest {
			t.Fatalf("POST /v1/api-keys with deploys:run = %d %v, want 400", status, body)
		}
		if msg, _ := body["message"].(string); !strings.Contains(msg, `"deploys" offers read`) || strings.Contains(msg, `"run"`) {
			t.Errorf("REST 400 message = %q, want '\"deploys\" offers read' without echoing \"run\"", msg)
		}
	})

	t.Run("GraphQL", func(t *testing.T) {
		out := graphqlDo(t, srv, person, `{ apiKeyPermissionCatalog { id permissions { id levels { level actions { id } } } } }`)
		if out["errors"] != nil {
			t.Fatalf("apiKeyPermissionCatalog errors: %v", out["errors"])
		}
		raw, err := json.Marshal(out["data"].(map[string]any)["apiKeyPermissionCatalog"])
		if err != nil {
			t.Fatal(err)
		}
		var areas []areaView
		if err := json.Unmarshal(raw, &areas); err != nil {
			t.Fatal(err)
		}
		assertDeploysArea(t, "GraphQL", areas)

		mintOut := graphqlDo(t, srv, person, `mutation { createApiKey(name: "bad-deploys-run", permissions: {all: false, grants: [{permission: "deploys", level: "run"}]}) { id } }`)
		errs, _ := mintOut["errors"].([]any)
		if len(errs) == 0 {
			t.Fatalf("GraphQL createApiKey with deploys:run succeeded: %v", mintOut)
		}
		msg, _ := errs[0].(map[string]any)["message"].(string)
		if !strings.Contains(msg, `"deploys" offers read`) || strings.Contains(msg, `"run"`) {
			t.Errorf("GraphQL createApiKey error = %q, want '\"deploys\" offers read' without echoing \"run\"", msg)
		}
	})

	t.Run("MCP", func(t *testing.T) {
		res := mcpCall(t, srv, person, "list_api_key_permissions", map[string]any{})
		if res.IsError {
			t.Fatalf("list_api_key_permissions error: %s", mcpText(res))
		}
		var payload struct {
			Areas []areaView `json:"areas"`
		}
		if err := json.Unmarshal([]byte(mcpText(res)), &payload); err != nil {
			t.Fatalf("decode MCP catalog: %v (raw: %s)", err, mcpText(res))
		}
		assertDeploysArea(t, "MCP", payload.Areas)

		mintRes := mcpCall(t, srv, person, "create_api_key", map[string]any{
			"name": "bad-deploys-run",
			"permissions": map[string]any{
				"all":    false,
				"grants": []map[string]any{{"permission": "deploys", "level": "run"}},
			},
		})
		if !mintRes.IsError || !strings.Contains(mcpText(mintRes), `"deploys" offers read`) || strings.Contains(mcpText(mintRes), `"run"`) {
			t.Fatalf("MCP create_api_key with deploys:run = isError=%v text=%q, want error containing '\"deploys\" offers read' without echoing \"run\"", mintRes.IsError, mcpText(mintRes))
		}
	})
}

// w36/011: ValidateKeyGrant refuses unknown permission and unknown level across
// REST (POST /v1/api-keys, PATCH /v1/api-keys/{id}), GraphQL (createApiKey,
// updateApiKeyPermissions), and MCP (create_api_key, update_api_key_permissions)
// without echoing caller-supplied values.
func TestKeyGrantErrorsNeverEchoCallerValuesAcrossSurfaces(t *testing.T) {
	const sentinel = "SUPER_SECRET_CANARY_98765"
	base := &core.Base{
		Client:    fakeClient(sampleApp("web")),
		Namespace: "default",
		Workspace: coretest.Workspaces{"tea-a"},
	}
	srv := NewServer(base, Deps{APIKeys: newFakeKeyStore(), KeyBinder: newMemKeyBinder()})
	schema, err := srv.newSchema()
	if err != nil {
		t.Fatal(err)
	}
	srv.schema = schema
	person := core.Identity{Subject: "person-1", Method: core.MethodSession}

	created, err := srv.APIKeys.CreateAPIKey(core.WithIdentity(context.Background(), person), "tea-a", "existing", nil)
	if err != nil {
		t.Fatalf("seed CreateAPIKey: %v", err)
	}

	cases := []struct {
		name       string
		permission string
		level      string
		wantSub    string
	}{
		{"unknown permission", sentinel, "read", "unknown permission"},
		{"unknown level", "services", sentinel, `"services" offers read, read_write`},
	}

	for _, tc := range cases {
		t.Run("REST/"+tc.name, func(t *testing.T) {
			payload := fmt.Sprintf(`{"name":"k","permissions":{"all":false,"grants":[{"permission":%q,"level":%q}]}}`, tc.permission, tc.level)
			status, body := restAs(t, srv, person, http.MethodPost, "/v1/api-keys", payload)
			msg, _ := body["message"].(string)
			if status != http.StatusBadRequest || !strings.Contains(msg, tc.wantSub) || strings.Contains(msg, sentinel) {
				t.Errorf("POST /v1/api-keys = %d %q, want 400 containing %q and not %q", status, msg, tc.wantSub, sentinel)
			}

			patchPayload := fmt.Sprintf(`{"permissions":{"all":false,"grants":[{"permission":%q,"level":%q}]}}`, tc.permission, tc.level)
			status, body = restAs(t, srv, person, http.MethodPatch, "/v1/api-keys/"+created.ID, patchPayload)
			msg, _ = body["message"].(string)
			if status != http.StatusBadRequest || !strings.Contains(msg, tc.wantSub) || strings.Contains(msg, sentinel) {
				t.Errorf("PATCH /v1/api-keys/{id} = %d %q, want 400 containing %q and not %q", status, msg, tc.wantSub, sentinel)
			}
		})

		t.Run("GraphQL/"+tc.name, func(t *testing.T) {
			createQuery := fmt.Sprintf(`mutation { createApiKey(name: "k", permissions: {all: false, grants: [{permission: %q, level: %q}]}) { id } }`, tc.permission, tc.level)
			out := graphqlDo(t, srv, person, createQuery)
			errs, _ := out["errors"].([]any)
			if len(errs) == 0 {
				t.Fatalf("createApiKey succeeded: %v", out)
			}
			msg, _ := errs[0].(map[string]any)["message"].(string)
			if !strings.Contains(msg, tc.wantSub) || strings.Contains(msg, sentinel) {
				t.Errorf("createApiKey error = %q, want containing %q and not %q", msg, tc.wantSub, sentinel)
			}

			updateQuery := fmt.Sprintf(`mutation { updateApiKeyPermissions(id: %q, permissions: {all: false, grants: [{permission: %q, level: %q}]}) { id } }`, created.ID, tc.permission, tc.level)
			out = graphqlDo(t, srv, person, updateQuery)
			errs, _ = out["errors"].([]any)
			if len(errs) == 0 {
				t.Fatalf("updateApiKeyPermissions succeeded: %v", out)
			}
			msg, _ = errs[0].(map[string]any)["message"].(string)
			if !strings.Contains(msg, tc.wantSub) || strings.Contains(msg, sentinel) {
				t.Errorf("updateApiKeyPermissions error = %q, want containing %q and not %q", msg, tc.wantSub, sentinel)
			}
		})

		t.Run("MCP/"+tc.name, func(t *testing.T) {
			grants := []map[string]any{{"permission": tc.permission, "level": tc.level}}
			res := mcpCall(t, srv, person, "create_api_key", map[string]any{
				"name":        "k",
				"permissions": map[string]any{"all": false, "grants": grants},
			})
			text := mcpText(res)
			if !res.IsError || !strings.Contains(text, tc.wantSub) || strings.Contains(text, sentinel) {
				t.Errorf("create_api_key = isError=%v text=%q, want error containing %q and not %q", res.IsError, text, tc.wantSub, sentinel)
			}

			res = mcpCall(t, srv, person, "update_api_key_permissions", map[string]any{
				"keyId":       created.ID,
				"permissions": map[string]any{"all": false, "grants": grants},
			})
			text = mcpText(res)
			if !res.IsError || !strings.Contains(text, tc.wantSub) || strings.Contains(text, sentinel) {
				t.Errorf("update_api_key_permissions = isError=%v text=%q, want error containing %q and not %q", res.IsError, text, tc.wantSub, sentinel)
			}
		})
	}
}

// w34-routine/258: on every surface a connected app and another API key are
// refused a key's revoke, whether or not the key exists, while a key revokes
// itself and a person revokes theirs.
func TestRevokeAPIKeyIsAPersonsAcrossSurfaces(t *testing.T) {
	keys, binder := newFakeKeyStore(), newMemKeyBinder()
	base := &core.Base{
		Client:          fakeClient(sampleApp("web")),
		Namespace:       "default",
		Workspace:       coretest.Workspaces{"tea-a"},
		PlatformClients: coretest.PlatformClients{"platform-cli": true},
	}
	srv := NewServer(base, Deps{APIKeys: keys, KeyBinder: binder})
	schema, err := srv.newSchema()
	if err != nil {
		t.Fatal(err)
	}
	srv.schema = schema
	person := core.Identity{Subject: "person-1", Method: core.MethodSession}
	oauthHuman := func(client string) core.Identity {
		return core.Identity{Subject: person.Subject, Method: core.MethodOAuth2, ClientID: client, Human: true,
			CanonicalScopes: core.ScopeRead + " " + core.ScopeWrite}
	}
	// Seeded past CreateAPIKey, whose rate limit is lower than this test's count.
	mint := func() string {
		t.Helper()
		key, err := keys.Create(context.Background(), "k", person.Subject, "")
		if err != nil {
			t.Fatal(err)
		}
		if err := binder.BindKey(context.Background(), key.ID, "tea-a", person.Subject); err != nil {
			t.Fatal(err)
		}
		return key.ID
	}
	// revoke answers "" when the surface revoked the key, else its refusal.
	surfaces := map[string]func(id core.Identity, key string) string{
		"REST": func(id core.Identity, key string) string {
			rec := newRESTRequest(t, srv, id, http.MethodDelete, "/v1/api-keys/"+key, "")
			if rec.Code == http.StatusNoContent {
				return ""
			}
			return fmt.Sprintf("%d %s", rec.Code, rec.Body)
		},
		"GraphQL": func(id core.Identity, key string) string {
			out := graphqlDo(t, srv, id, fmt.Sprintf(`mutation { revokeApiKey(id: %q) }`, key))
			if out["errors"] == nil {
				return ""
			}
			return graphqlCode(out)
		},
		"MCP": func(id core.Identity, key string) string {
			res := mcpCall(t, srv, id, "revoke_api_key", map[string]any{"keyId": key})
			if !res.IsError {
				return ""
			}
			return mcpText(res)
		},
	}
	for surface, revoke := range surfaces {
		t.Run(surface, func(t *testing.T) {
			target, other := mint(), mint()
			for who, id := range map[string]core.Identity{"another key": keyOf(other), "a connected app": oauthHuman("dcr-agent-7")} {
				for _, key := range []string{target, "key-nope"} {
					if got := revoke(id, key); !strings.Contains(got, "FORBIDDEN") && !strings.HasPrefix(got, "403 ") {
						t.Errorf("%s revokes %s = %q, want 403", who, key, got)
					}
				}
			}
			if _, ok := keys.keys[target]; !ok {
				t.Fatal("a refused revoke deleted the key")
			}
			for _, c := range []struct {
				who string
				id  core.Identity
				key string
			}{{"the key itself", keyOf(other), other}, {"its person", person, target}, {"the CLI", oauthHuman("platform-cli"), mint()}} {
				if got := revoke(c.id, c.key); got != "" {
					t.Errorf("%s revokes %s = %q, want success", c.who, c.key, got)
				}
				if _, ok := keys.keys[c.key]; ok {
					t.Errorf("%s: key %s survived its revoke", c.who, c.key)
				}
			}
		})
	}
}

type memKeyBinder struct {
	mu     sync.Mutex
	bound  map[string]string
	grants map[string]core.KeyGrant
}

func newMemKeyBinder() *memKeyBinder {
	return &memKeyBinder{bound: map[string]string{}, grants: map[string]core.KeyGrant{}}
}

func (b *memKeyBinder) BindKey(_ context.Context, clientID, tenantID, _ string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.bound[clientID] = tenantID
	return nil
}

func (b *memKeyBinder) UnbindKey(_ context.Context, clientID string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.bound, clientID)
	delete(b.grants, clientID)
	return nil
}

func (b *memKeyBinder) WorkspaceKeys(_ context.Context, tenantID string) ([]string, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	var ids []string
	for id, owner := range b.bound {
		if owner == tenantID {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

func (b *memKeyBinder) TenantForKey(_ context.Context, clientID string) (string, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	t, ok := b.bound[clientID]
	return t, ok
}

func (b *memKeyBinder) SetKeyGrant(_ context.Context, clientID string, g core.KeyGrant) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if _, ok := b.bound[clientID]; !ok {
		return core.ErrNotFound
	}
	b.grants[clientID] = g
	return nil
}

func (b *memKeyBinder) APIKeyGrantsOfTenant(_ context.Context, tenantID string) (map[string]core.KeyGrant, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := map[string]core.KeyGrant{}
	for id, g := range b.grants {
		if b.bound[id] == tenantID {
			out[id] = g
		}
	}
	return out, nil
}

// w36/m1044: REST GET /v1/api-keys/permissions, GraphQL apiKeyPermissionCatalog,
// MCP list_api_key_permissions, and CreateAPIKey / UpdateAPIKeyPermissions agree
// across all 5 member roles (viewer, contributor, billing, developer, admin):
// agents:read, git:read, and sandbox_credentials:write all report requiredRole
// "developer" (grantable for developer/admin; refused with 403
// api_key_permission_above_role for viewer/contributor/billing).
func TestCatalogRoleGrantabilityAcrossSurfaces(t *testing.T) {
	roles := subjectRoles{
		"viewer":      "viewer",
		"contributor": "contributor",
		"billing":     "billing",
		"developer":   "developer",
		"admin":       "admin",
	}
	base := &core.Base{
		Client:    fakeClient(sampleApp("web")),
		Namespace: "default",
		Workspace: coretest.Workspaces{"tea-a"},
		Authz:     roles,
	}
	newRoleServer := func(t *testing.T) *Server {
		t.Helper()
		srv := NewServer(base, Deps{APIKeys: newFakeKeyStore(), KeyBinder: newMemKeyBinder()})
		schema, err := srv.newSchema()
		if err != nil {
			t.Fatal(err)
		}
		srv.schema = schema
		return srv
	}
	catalogSrv := newRoleServer(t)

	type levelView struct {
		Level        string `json:"level"`
		Grantable    bool   `json:"grantable"`
		RequiredRole string `json:"requiredRole"`
	}
	type permView struct {
		ID     string      `json:"id"`
		Levels []levelView `json:"levels"`
	}
	type areaView struct {
		ID          string     `json:"id"`
		Permissions []permView `json:"permissions"`
	}
	indexLevels := func(areas []areaView) map[string]levelView {
		out := map[string]levelView{}
		for _, a := range areas {
			for _, p := range a.Permissions {
				for _, l := range p.Levels {
					out[p.ID+":"+l.Level] = l
				}
			}
		}
		return out
	}

	mux := catalogSrv.restHandler()
	restHandler := catalogSrv.withScopeClassREST(mux, mux)
	checked := []string{"agents:read", "git:read", "sandbox_credentials:write"}

	for _, role := range workspaceRoles {
		person := core.Identity{Subject: role, Method: core.MethodSession}
		wantGrantable := role == "developer" || role == "admin"

		t.Run(role+"/catalog", func(t *testing.T) {
			// REST
			req := httptest.NewRequest(http.MethodGet, "/v1/api-keys/permissions?ownerId=tea-a", nil).
				WithContext(core.WithIdentity(context.Background(), person))
			rec := httptest.NewRecorder()
			restHandler.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("REST catalog = %d %s", rec.Code, rec.Body.String())
			}
			var restAreas []areaView
			if err := json.Unmarshal(rec.Body.Bytes(), &restAreas); err != nil {
				t.Fatalf("decode REST catalog: %v", err)
			}
			// GraphQL
			gqlOut := graphqlDo(t, catalogSrv, person, `{ apiKeyPermissionCatalog(ownerId: "tea-a") { id permissions { id levels { level grantable requiredRole } } } }`)
			if gqlOut["errors"] != nil {
				t.Fatalf("GraphQL catalog errors: %v", gqlOut["errors"])
			}
			raw, _ := json.Marshal(gqlOut["data"].(map[string]any)["apiKeyPermissionCatalog"])
			var gqlAreas []areaView
			if err := json.Unmarshal(raw, &gqlAreas); err != nil {
				t.Fatalf("decode GraphQL catalog: %v", err)
			}
			// MCP
			mcpRes := mcpCall(t, catalogSrv, person, "list_api_key_permissions", map[string]any{"workspaceId": "tea-a"})
			if mcpRes.IsError {
				t.Fatalf("MCP catalog error: %s", mcpText(mcpRes))
			}
			var mcpPayload struct {
				Areas []areaView `json:"areas"`
			}
			if err := json.Unmarshal([]byte(mcpText(mcpRes)), &mcpPayload); err != nil {
				t.Fatalf("decode MCP catalog: %v", err)
			}

			for surface, areas := range map[string][]areaView{"REST": restAreas, "GraphQL": gqlAreas, "MCP": mcpPayload.Areas} {
				byKey := indexLevels(areas)
				for _, entry := range checked {
					lv, ok := byKey[entry]
					if !ok {
						t.Errorf("%s catalog missing %s", surface, entry)
						continue
					}
					if lv.RequiredRole != "developer" || lv.Grantable != wantGrantable {
						t.Errorf("%s %s for %s = {grantable:%v requiredRole:%q}, want {grantable:%v requiredRole:\"developer\"}",
							surface, entry, role, lv.Grantable, lv.RequiredRole, wantGrantable)
					}
				}
			}
		})

		t.Run(role+"/mint_and_edit", func(t *testing.T) {
			for _, perm := range []string{"agents", "git"} {
				// Fresh server per (role, perm) so the per-workspace mint rate
				// limiter never masks grantability assertions.
				srv := newRoleServer(t)
				baseStatus, baseBody := restAs(t, srv, person, http.MethodPost, "/v1/api-keys?ownerId=tea-a",
					`{"name":"base-`+role+`-`+perm+`","permissions":{"all":false,"grants":[]}}`)
				if baseStatus != http.StatusCreated {
					t.Fatalf("baseline Clear-All mint for %s = %d %v", role, baseStatus, baseBody)
				}
				keyID, _ := baseBody["id"].(string)

				// REST mint & edit
				mintBody := `{"name":"mint-` + role + `-` + perm + `","permissions":{"all":false,"grants":[{"permission":"` + perm + `","level":"read"}]}}`
				editBody := `{"permissions":{"all":false,"grants":[{"permission":"` + perm + `","level":"read"}]}}`
				st, body := restAs(t, srv, person, http.MethodPost, "/v1/api-keys?ownerId=tea-a", mintBody)
				editSt, editResp := restAs(t, srv, person, http.MethodPatch, "/v1/api-keys/"+keyID+"?ownerId=tea-a", editBody)
				if wantGrantable {
					if st != http.StatusCreated {
						t.Errorf("REST mint %s:read as %s = %d %v, want 201", perm, role, st, body)
					}
					if editSt != http.StatusOK {
						t.Errorf("REST edit %s:read as %s = %d %v, want 200", perm, role, editSt, editResp)
					}
				} else {
					if st != http.StatusForbidden || body["code"] != core.KeyPermissionAboveRoleCode {
						t.Errorf("REST mint %s:read as %s = %d %v, want 403 %s", perm, role, st, body, core.KeyPermissionAboveRoleCode)
					}
					if editSt != http.StatusForbidden || editResp["code"] != core.KeyPermissionAboveRoleCode {
						t.Errorf("REST edit %s:read as %s = %d %v, want 403 %s", perm, role, editSt, editResp, core.KeyPermissionAboveRoleCode)
					}
				}

				// GraphQL mint & edit
				gqlMint := graphqlDo(t, srv, person, `mutation { createApiKey(ownerId: "tea-a", name: "gql-`+role+`-`+perm+`", permissions: {all: false, grants: [{permission: "`+perm+`", level: "read"}]}) { id } }`)
				gqlEdit := graphqlDo(t, srv, person, `mutation { updateApiKeyPermissions(ownerId: "tea-a", id: "`+keyID+`", permissions: {all: false, grants: [{permission: "`+perm+`", level: "read"}]}) { id } }`)
				if wantGrantable {
					if gqlMint["errors"] != nil {
						t.Errorf("GraphQL createApiKey %s:read as %s errors: %v", perm, role, gqlMint["errors"])
					}
					if gqlEdit["errors"] != nil {
						t.Errorf("GraphQL updateApiKeyPermissions %s:read as %s errors: %v", perm, role, gqlEdit["errors"])
					}
				} else {
					if code := graphqlCode(gqlMint); code != core.KeyPermissionAboveRoleCode {
						t.Errorf("GraphQL createApiKey %s:read as %s code = %q, want %q (%v)", perm, role, code, core.KeyPermissionAboveRoleCode, gqlMint)
					}
					if code := graphqlCode(gqlEdit); code != core.KeyPermissionAboveRoleCode {
						t.Errorf("GraphQL updateApiKeyPermissions %s:read as %s code = %q, want %q (%v)", perm, role, code, core.KeyPermissionAboveRoleCode, gqlEdit)
					}
				}

				// MCP mint & edit
				mcpPerms := map[string]any{
					"all":    false,
					"grants": []map[string]any{{"permission": perm, "level": "read"}},
				}
				mcpMint := mcpCall(t, srv, person, "create_api_key", map[string]any{"workspaceId": "tea-a", "name": "mcp-" + role + "-" + perm, "permissions": mcpPerms})
				mcpEdit := mcpCall(t, srv, person, "update_api_key_permissions", map[string]any{"workspaceId": "tea-a", "keyId": keyID, "permissions": mcpPerms})
				if wantGrantable {
					if mcpMint.IsError {
						t.Errorf("MCP create_api_key %s:read as %s error: %s", perm, role, mcpText(mcpMint))
					}
					if mcpEdit.IsError {
						t.Errorf("MCP update_api_key_permissions %s:read as %s error: %s", perm, role, mcpText(mcpEdit))
					}
				} else {
					if !mcpMint.IsError || !strings.Contains(mcpText(mcpMint), core.KeyPermissionAboveRoleCode) {
						t.Errorf("MCP create_api_key %s:read as %s = isError=%v text=%q, want %s", perm, role, mcpMint.IsError, mcpText(mcpMint), core.KeyPermissionAboveRoleCode)
					}
					if !mcpEdit.IsError || !strings.Contains(mcpText(mcpEdit), core.KeyPermissionAboveRoleCode) {
						t.Errorf("MCP update_api_key_permissions %s:read as %s = isError=%v text=%q, want %s", perm, role, mcpEdit.IsError, mcpText(mcpEdit), core.KeyPermissionAboveRoleCode)
					}
				}
			}
		})
	}
}
