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
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bex-co/bex/lego/backend/internal/apikeys"
	"github.com/bex-co/bex/lego/backend/internal/authz"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/members"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/tenancy"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

// apikey_own_list_e2e_test.go proves against REAL Postgres and REAL OpenFGA,
// through the composed REST, GraphQL and MCP surfaces, that every role lists
// exactly the keys it minted, as each person does on Render's Account
// Settings (I10), and that no role, an Admin included, lists, edits or
// revokes another member's key or can tell it from an id that exists nowhere
// (I14, w9-routine/137). An Admin ends a member's keys by removing the member.
//
//	BEX_TEST_DB_URI=postgres://…/postgres?sslmode=disable \
//	BEX_TEST_OPENFGA_URL=http://127.0.0.1:58085 \
//	  go test ./internal/api -run TestEveryRoleListsItsOwnAPIKeysE2E -v
func TestEveryRoleListsItsOwnAPIKeysE2E(t *testing.T) {
	dbURI := os.Getenv("BEX_TEST_DB_URI")
	fgaURL := os.Getenv("BEX_TEST_OPENFGA_URL")
	if dbURI == "" || fgaURL == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI and BEX_TEST_OPENFGA_URL not both set")
	}
	ctx := context.Background()
	if err := store.Migrate(dbURI); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool, err := pgxpool.New(ctx, dbURI)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	st := store.NewPGStore(pool)

	run := uniqueRunSuffix()
	admin, dev, viewer, contrib, bill := "admin-"+run, "dev-"+run, "viewer-"+run, "contrib-"+run, "billing-"+run
	checker := authz.NewOpenFGAChecker(fgaURL, os.Getenv("BEX_TEST_OPENFGA_TOKEN"))
	roles := checker.(store.MembershipGranter)

	// Viewer, Contributor and Billing are Scale roles (store.LimitsFor).
	ws, err := st.CreateWorkspace(ctx, "ownkeys-"+run, store.PlanScale, admin)
	if err != nil {
		t.Fatal(err)
	}
	if err := roles.GrantWorkspaceRole(ctx, ws.ID, "user:"+admin, "admin"); err != nil {
		t.Fatal(err)
	}
	roleOf := map[string]string{admin: "admin", dev: "developer", viewer: "viewer", contrib: "contributor", bill: "billing"}
	for subject, role := range roleOf {
		if subject == admin {
			continue
		}
		if err := st.AddMember(ctx, subject, ws.ID, role); err != nil {
			t.Fatal(err)
		}
		if err := roles.GrantWorkspaceRole(ctx, ws.ID, "user:"+subject, role); err != nil {
			t.Fatalf("grant %s %s: %v", subject, role, err)
		}
	}

	keys := &creatorKeys{run: run, keys: map[string]apikeys.APIKey{}}
	resolver := tenancy.NewTenantService(st, roles)
	base := &core.Base{
		Client: fakeClient(), Namespace: "default",
		Authz: checker, Workspace: resolver, KeyCreators: keys, KeyGrants: resolver,
	}
	srv := NewServer(base, Deps{
		Store: st, WorkspaceStore: st, MembersStore: st,
		MembersGranter: roles, MembersRevoker: roles,
		APIKeys: keys, KeyBinder: resolver,
		WebhookStore: st, RegistryCredsStore: st, Secrets: newMemSecretStore(),
		NotificationsStore: st, ProjectsStore: st, EnvironmentsStore: st, EnvGroupsStore: st,
	})
	mux := srv.restHandler()
	gated := srv.withScopeClassREST(mux, mux)
	schema, err := srv.newSchema()
	if err != nil {
		t.Fatal(err)
	}
	srv.schema = schema

	session := func(subject string) core.Identity { return core.Identity{Subject: subject, Method: "session"} }
	keyOf := func(id string) core.Identity {
		return core.Identity{Subject: id, ClientID: id, Method: core.MethodOAuth2}
	}
	rest := func(id core.Identity, method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		gated.ServeHTTP(rec, req.WithContext(core.WithIdentity(ctx, id)))
		return rec
	}
	tupleHeld := func(subject, relation string) bool {
		t.Helper()
		ok, err := checker.(core.FreshChecker).CheckFresh(ctx, "user:"+subject, relation, core.WorkspaceObject(ws.ID))
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}
	idsOf := func(list []apikeys.APIKey) []string {
		ids := []string{}
		for _, k := range list {
			ids = append(ids, k.ID)
		}
		slices.Sort(ids)
		return ids
	}

	// Each role mints one key (All), the workspace's creation burst of five.
	keyOfSubject := map[string]string{}
	for _, subject := range []string{admin, dev, viewer, contrib, bill} {
		rec := rest(session(subject), http.MethodPost, "/v1/api-keys", `{"name":"own-`+roleOf[subject]+`","ownerId":"`+ws.ID+`"}`)
		var key apikeys.APIKey
		if rec.Code != http.StatusCreated || json.Unmarshal(rec.Body.Bytes(), &key) != nil || key.ID == "" {
			t.Fatalf("%s mints a key: %d %s", roleOf[subject], rec.Code, rec.Body)
		}
		keyOfSubject[subject] = key.ID
	}
	// A key with no recorded creator, bound as one minted before the stamp
	// was (I3 seats it as a Developer it never leaves).
	legacy := "legacy-" + run
	keys.mu.Lock()
	keys.keys[legacy] = apikeys.APIKey{ID: legacy, Name: "legacy"}
	keys.mu.Unlock()
	if err := resolver.BindKey(ctx, legacy, ws.ID, ""); err != nil {
		t.Fatalf("bind the creator-less key: %v", err)
	}
	// The three surfaces' lists, as id sets.
	type answer struct {
		ids  []string
		code string // the refusal: REST status, GraphQL and MCP error text
	}
	list := map[string]func(id core.Identity) answer{
		"REST": func(id core.Identity) answer {
			rec := rest(id, http.MethodGet, "/v1/api-keys?ownerId="+ws.ID, "")
			var out []apikeys.APIKey
			if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &out) != nil {
				return answer{code: fmt.Sprintf("%d %s", rec.Code, rec.Body)}
			}
			return answer{ids: idsOf(out)}
		},
		"GraphQL": func(id core.Identity) answer {
			out := graphqlDo(t, srv, id, fmt.Sprintf(`{ apiKeys(ownerId: %q) { id } }`, ws.ID))
			if out["errors"] != nil {
				return answer{code: graphqlCode(out)}
			}
			raw, _ := json.Marshal(out["data"].(map[string]any)["apiKeys"])
			var got []apikeys.APIKey
			_ = json.Unmarshal(raw, &got)
			return answer{ids: idsOf(got)}
		},
		"MCP": func(id core.Identity) answer {
			res := mcpCall(t, srv, id, "list_api_keys", map[string]any{"workspaceId": ws.ID})
			if res.IsError {
				return answer{code: mcpText(res)}
			}
			var got struct{ APIKeys []apikeys.APIKey }
			_ = json.Unmarshal([]byte(mcpText(res)), &got)
			return answer{ids: idsOf(got.APIKeys)}
		},
	}
	// I10: every role's list is exactly its own key, on all three surfaces,
	// and a key, which owns none, lists nothing, an Admin's included.
	for surface, listOf := range list {
		for subject, role := range roleOf {
			if got := listOf(session(subject)); got.code != "" || !slices.Equal(got.ids, []string{keyOfSubject[subject]}) {
				t.Errorf("%s: the %s lists %v (%s), want only their own %s", surface, role, got.ids, got.code, keyOfSubject[subject])
			}
			if got := listOf(keyOf(keyOfSubject[subject])); got.code != "" || len(got.ids) != 0 {
				t.Errorf("%s: the %s's key lists %v (%s), want nothing", surface, role, got.ids, got.code)
			}
		}
	}
	// The retired allMembers: gone from GraphQL and MCP, and ignored by REST
	// as any query parameter a bex route does not declare.
	if rec := rest(session(admin), http.MethodGet, "/v1/api-keys?allMembers=true&ownerId="+ws.ID, ""); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), keyOfSubject[admin]) || strings.Contains(rec.Body.String(), keyOfSubject[dev]) {
		t.Errorf("REST: the Admin's list with allMembers=true = %d %s, want their own key alone", rec.Code, rec.Body)
	}
	if out := graphqlDo(t, srv, session(admin), fmt.Sprintf(`{ apiKeys(ownerId: %q, allMembers: true) { id } }`, ws.ID)); !strings.Contains(fmt.Sprint(out["errors"]), `Unknown argument "allMembers"`) {
		t.Errorf("GraphQL: allMembers = %v, want an unknown argument", out)
	}
	if res := mcpCall(t, srv, session(admin), "list_api_keys", map[string]any{"workspaceId": ws.ID, "allMembers": true}); !res.IsError || !strings.Contains(mcpText(res), "unknown argument; list_api_keys takes workspaceId") {
		t.Errorf("MCP: allMembers = %s, want an unknown argument", mcpText(res))
	}

	// I14: an edit or a revoke of any other key answers exactly what an id
	// that exists nowhere answers the same caller, on each surface, whether or
	// not the workspace is named: not found for an Admin, 403 for anyone else.
	patch := `{"permissions":{"grants":[{"permission":"services","level":"read"}]}}`
	verbs := map[string]func(id core.Identity, owner, key string) string{
		"REST edit": func(id core.Identity, owner, key string) string {
			rec := rest(id, http.MethodPatch, "/v1/api-keys/"+key+"?ownerId="+owner, patch)
			return fmt.Sprintf("%d %s", rec.Code, rec.Body)
		},
		"REST revoke": func(id core.Identity, owner, key string) string {
			rec := rest(id, http.MethodDelete, "/v1/api-keys/"+key+"?ownerId="+owner, "")
			return fmt.Sprintf("%d %s", rec.Code, rec.Body)
		},
		"GraphQL edit": func(id core.Identity, owner, key string) string {
			return fmt.Sprint(graphqlDo(t, srv, id, fmt.Sprintf(`mutation { updateApiKeyPermissions(id: %q%s, permissions: {grants: []}) { id } }`, key, gqlOwnerArg(owner))))
		},
		"GraphQL revoke": func(id core.Identity, owner, key string) string {
			return fmt.Sprint(graphqlDo(t, srv, id, fmt.Sprintf(`mutation { revokeApiKey(id: %q%s) }`, key, gqlOwnerArg(owner))))
		},
		"MCP edit": func(id core.Identity, owner, key string) string {
			args := map[string]any{"keyId": key, "permissions": map[string]any{"grants": []any{}}}
			if owner != "" {
				args["workspaceId"] = owner
			}
			return mcpText(mcpCall(t, srv, id, "update_api_key_permissions", args))
		},
		"MCP revoke": func(id core.Identity, owner, key string) string {
			args := map[string]any{"keyId": key}
			if owner != "" {
				args["workspaceId"] = owner
			}
			return mcpText(mcpCall(t, srv, id, "revoke_api_key", args))
		},
	}
	others := []string{legacy}
	for _, id := range keyOfSubject {
		others = append(others, id)
	}
	for name, verb := range verbs {
		for subject, role := range roleOf {
			for _, owner := range []string{ws.ID, ""} {
				unknown := verb(session(subject), owner, "00000000-0000-4000-8000-000000000000")
				want := "forbidden"
				if subject == admin {
					want = "api key not found"
				}
				if !strings.Contains(strings.ToLower(unknown), want) {
					t.Errorf("%s: the %s's unknown key = %s, want %s", name, role, unknown, want)
				}
				for _, other := range others {
					if other == keyOfSubject[subject] {
						continue
					}
					if got := verb(session(subject), owner, other); got != unknown {
						t.Errorf("%s: the %s's call on another member's key = %s, want an unknown key's %s", name, role, got, unknown)
					}
				}
			}
		}
	}
	// Nothing they tried landed: every key is still held, bound and All.
	for _, id := range others {
		grant, err := resolver.APIKeyGrant(ctx, id)
		if _, ok := keys.keys[id]; !ok || err != nil || !grant.All {
			t.Fatalf("a refused call changed %s: kept %v, grant %+v, %v", id, ok, grant, err)
		}
		if bound, ok := resolver.TenantForKey(ctx, id); !ok || bound != ws.ID {
			t.Fatalf("a refused revoke unbound %s", id)
		}
	}
	// A key reaches no other key either, an Admin's included.
	for _, subject := range []string{admin, dev} {
		if rec := rest(keyOf(keyOfSubject[subject]), http.MethodDelete, "/v1/api-keys/"+keyOfSubject[viewer]+"?ownerId="+ws.ID, ""); rec.Code != http.StatusForbidden {
			t.Errorf("the %s's key revokes the Viewer's key: %d %s", roleOf[subject], rec.Code, rec.Body)
		}
	}

	// gone checks a key left the registry, lost its tuple and is refused on
	// its next request.
	gone := func(why, id string) {
		t.Helper()
		if _, ok := keys.keys[id]; ok {
			t.Errorf("%s: the key %s is still in the registry", why, id)
		}
		for _, role := range members.Roles {
			if tupleHeld(id, role) {
				t.Errorf("%s: the key %s still holds %s", why, id, role)
			}
		}
		// A list answers the workspace as one it cannot find (w6/421).
		if rec := rest(keyOf(id), http.MethodGet, "/v1/postgres?ownerId="+ws.ID, ""); rec.Code != http.StatusNotFound {
			t.Errorf("%s: the key %s lists databases: %d", why, id, rec.Code)
		}
	}
	// The creator still edits and revokes their own, on each surface.
	devKey := keyOfSubject[dev]
	if rec := rest(session(dev), http.MethodPatch, "/v1/api-keys/"+devKey+"?ownerId="+ws.ID, patch); rec.Code != http.StatusOK {
		t.Errorf("the Developer edits their own key: %d %s", rec.Code, rec.Body)
	}
	if rec := rest(session(dev), http.MethodDelete, "/v1/api-keys/"+devKey+"?ownerId="+ws.ID, ""); rec.Code != http.StatusNoContent {
		t.Errorf("REST: the Developer revokes their own key: %d %s", rec.Code, rec.Body)
	}
	gone("the Developer's own revoke", devKey)
	if out := graphqlDo(t, srv, session(contrib), fmt.Sprintf(`mutation { revokeApiKey(id: %q, ownerId: %q) }`, keyOfSubject[contrib], ws.ID)); out["errors"] != nil {
		t.Errorf("GraphQL: the Contributor revokes their own key: %v", out)
	}
	gone("the Contributor's own revoke", keyOfSubject[contrib])
	if res := mcpCall(t, srv, session(admin), "revoke_api_key", map[string]any{"workspaceId": ws.ID, "keyId": keyOfSubject[admin]}); res.IsError {
		t.Errorf("MCP: the Admin revokes their own key: %s", mcpText(res))
	}
	gone("the Admin's own revoke", keyOfSubject[admin])

	// What an Admin has instead of a revoke: removing the member ends their
	// keys (w2/m163), and only theirs.
	if rec := rest(session(admin), http.MethodDelete, "/v1/workspaces/"+ws.ID+"/members/"+bill, ""); rec.Code >= 300 {
		t.Fatalf("the Admin removes the Billing member: %d %s", rec.Code, rec.Body)
	}
	gone("the Billing member's removal", keyOfSubject[bill])
	if _, ok := keys.keys[keyOfSubject[viewer]]; !ok {
		t.Error("removing the Billing member took the Viewer's key")
	}
}

// gqlOwnerArg is a GraphQL call's ownerId argument naming owner, or none for
// "": a blank ownerId is refused (w7/114), not read as one left out.
func gqlOwnerArg(owner string) string {
	if owner == "" {
		return ""
	}
	return fmt.Sprintf(", ownerId: %q", owner)
}
