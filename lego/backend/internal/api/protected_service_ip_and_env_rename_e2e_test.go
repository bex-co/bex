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
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bex-co/bex/lego/backend/internal/apps"
	"github.com/bex-co/bex/lego/backend/internal/authz"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/tenancy"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

// TestProtectedServiceIPRulesAndEnvironmentRenameE2E (w6/m815) exercises both
// protected-environment Admin rules against REAL Postgres and REAL OpenFGA
// (model.fga) across REST, GraphQL, MCP and Blueprint sync:
//
//   - Service inbound IP rules (web_service and static_site): a Developer in a
//     protected environment is refused with PROTECTED_ENVIRONMENT_ADMIN_REQUIRED
//     (403 naming the action on Render's REST operation per w8/411) before any
//     write; an Admin, a Developer in an unprotected environment, an unchanged
//     re-send and a Blueprint sync all apply.
//
//   - Protected environment rename: a Developer renaming a protected
//     environment is refused the same way on REST PATCH /v1/environments/{id},
//     GraphQL renameEnvironment/updateEnvironment and MCP update_environment;
//     an Admin, a Developer renaming an unprotected environment and a same-name
//     re-send (w9/106) all succeed.
//
//     BEX_TEST_DB_URI=postgres://…/postgres?sslmode=disable \
//     BEX_TEST_OPENFGA_URL=http://127.0.0.1:58085 \
//     go test ./internal/api -run TestProtectedServiceIPRulesAndEnvironmentRenameE2E -v
func TestProtectedServiceIPRulesAndEnvironmentRenameE2E(t *testing.T) {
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
	checker := authz.NewOpenFGAChecker(fgaURL, os.Getenv("BEX_TEST_OPENFGA_TOKEN"))
	roles := checker.(store.MembershipGranter)
	adminSub := "admin-" + run
	devSub := "dev-" + run

	// Inbound IP rules require the Scale plan (w8/m137).
	ws, err := st.CreateWorkspace(ctx, "prot-ip-"+run, store.PlanScale, adminSub)
	if err != nil {
		t.Fatal(err)
	}
	if err := roles.GrantWorkspaceRole(ctx, ws.ID, "user:"+adminSub, "admin"); err != nil {
		t.Fatal(err)
	}
	if err := st.AddMember(ctx, devSub, ws.ID, "developer"); err != nil {
		t.Fatal(err)
	}
	if err := roles.GrantWorkspaceRole(ctx, ws.ID, "user:"+devSub, "developer"); err != nil {
		t.Fatal(err)
	}

	kube := fakeClient()
	resolver := tenancy.NewTenantService(st, roles)
	base := &core.Base{
		Client: kube, Namespace: "default",
		Authz: checker, Workspace: resolver,
	}
	srv := NewServer(base, Deps{
		Store: st, WorkspaceStore: st, MembersStore: st,
		MembersGranter: roles, MembersRevoker: roles,
		ProjectsStore: st, EnvironmentsStore: st, DeployStore: st, EventStore: st,
	})
	mux := srv.restHandler()
	gated := srv.withScopeClassREST(mux, mux)
	schema, err := srv.newSchema()
	if err != nil {
		t.Fatal(err)
	}
	srv.schema = schema

	admin := core.Identity{Subject: adminSub, Method: "session"}
	dev := core.Identity{Subject: devSub, Method: "session"}
	rest := func(id core.Identity, method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		gated.ServeHTTP(rec, req.WithContext(core.WithIdentity(ctx, id)))
		return rec
	}

	// Admin creates a project with one protected environment ("production")
	// and one unprotected environment ("staging").
	rec := rest(admin, http.MethodPost, "/v1/projects", fmt.Sprintf(
		`{"name":"p-%s","ownerId":%q,"environments":[{"name":"production","protectedStatus":"protected"},{"name":"staging","protectedStatus":"unprotected"}]}`,
		run, ws.ID))
	var createdProject struct {
		ID             string   `json:"id"`
		EnvironmentIDs []string `json:"environmentIds"`
	}
	if rec.Code != http.StatusCreated || json.Unmarshal(rec.Body.Bytes(), &createdProject) != nil || len(createdProject.EnvironmentIDs) != 2 {
		t.Fatalf("create project: %d %s", rec.Code, rec.Body)
	}
	var prodEnvID, stagingEnvID string
	for _, eid := range createdProject.EnvironmentIDs {
		env, err := st.GetEnvironment(ctx, eid)
		if err != nil {
			t.Fatalf("GetEnvironment(%s): %v", eid, err)
		}
		if env.Name == "production" {
			prodEnvID = eid
		} else if env.Name == "staging" {
			stagingEnvID = eid
		}
	}
	if prodEnvID == "" || stagingEnvID == "" {
		t.Fatalf("missing environments: prod=%q staging=%q", prodEnvID, stagingEnvID)
	}

	// Admin creates a web_service and a static_site in production, plus a
	// web_service in staging.
	createSvc := func(payload string) string {
		t.Helper()
		r := rest(admin, http.MethodPost, "/v1/services", payload)
		var out struct {
			Service struct{ ID string } `json:"service"`
		}
		if r.Code != http.StatusCreated || json.Unmarshal(r.Body.Bytes(), &out) != nil || out.Service.ID == "" {
			t.Fatalf("create service: %d %s", r.Code, r.Body)
		}
		return out.Service.ID
	}
	prodWebName := "prod-web-" + run
	prodWebID := createSvc(fmt.Sprintf(
		`{"type":"web_service","name":%q,"ownerId":%q,"environmentId":%q,"image":{"imagePath":"nginx:1"},"serviceDetails":{"plan":"starter"}}`,
		prodWebName, ws.ID, prodEnvID))
	prodStaticID := createSvc(fmt.Sprintf(
		`{"type":"static_site","name":"prod-static-%s","ownerId":%q,"environmentId":%q,"repo":"https://github.com/example/site","serviceDetails":{"publishPath":"dist"}}`,
		run, ws.ID, prodEnvID))
	stagingWebID := createSvc(fmt.Sprintf(
		`{"type":"web_service","name":"staging-web-%s","ownerId":%q,"environmentId":%q,"image":{"imagePath":"nginx:1"},"serviceDetails":{"plan":"starter"}}`,
		run, ws.ID, stagingEnvID))

	assertGQLProtectedRefusal := func(t *testing.T, out map[string]any, wantEnvID, wantAction string) {
		t.Helper()
		if code := graphqlCode(out); code != core.ProtectedPlacementCode {
			t.Fatalf("GraphQL code = %q (%v), want %s", code, out, core.ProtectedPlacementCode)
		}
		errs, _ := out["errors"].([]any)
		first, _ := errs[0].(map[string]any)
		ext, _ := first["extensions"].(map[string]any)
		if ext["environmentId"] != wantEnvID {
			t.Fatalf("GraphQL environmentId = %v, want %q", ext["environmentId"], wantEnvID)
		}
		msg, _ := first["message"].(string)
		if !strings.Contains(msg, wantAction) {
			t.Fatalf("GraphQL message = %q, want substring %q", msg, wantAction)
		}
	}

	assertActionOutcome := func(t *testing.T, id core.Identity, serviceID, wantOutcome, wantReason string) {
		t.Helper()
		out := graphqlDo(t, srv, id, fmt.Sprintf(`{serverActions(id:%q,ownerId:%q){action outcome reason}}`, serviceID, ws.ID))
		raw, _ := json.Marshal(out)
		var resp struct {
			Data   struct{ ServerActions []core.ActionDecision } `json:"data"`
			Errors []struct{ Message string }                    `json:"errors"`
		}
		if err := json.Unmarshal(raw, &resp); err != nil || len(resp.Errors) != 0 {
			t.Fatalf("serverActions: %v %s", err, raw)
		}
		for _, row := range resp.Data.ServerActions {
			if row.Action == core.ActionUpdateIPAllowList {
				if row.Outcome != wantOutcome || row.Reason != wantReason {
					t.Fatalf("serverActions(%s).update_ip_allow_list = %+v, want outcome=%q reason=%q",
						serviceID, row, wantOutcome, wantReason)
				}
				return
			}
		}
		t.Fatalf("serverActions(%s) missing %s row: %+v", serviceID, core.ActionUpdateIPAllowList, resp.Data.ServerActions)
	}

	t.Run("service IP rules in protected environment", func(t *testing.T) {
		wantAction := "only workspace Admins can change access control in a protected environment"

		// Developer is refused on REST, GraphQL and MCP for both web_service and static_site.
		for kind, svcID := range map[string]string{"web_service": prodWebID, "static_site": prodStaticID} {
			// REST mixed patch (name + ipAllowList) must refuse and write neither.
			r := rest(dev, http.MethodPatch, "/v1/services/"+svcID,
				`{"name":"should-not-write","serviceDetails":{"ipAllowList":[{"cidrBlock":"198.51.100.0/24","description":"vpn"}]}}`)
			if r.Code != http.StatusForbidden || !strings.Contains(r.Body.String(), wantAction) {
				t.Errorf("REST PATCH %s as developer = %d %s, want 403 %q", kind, r.Code, r.Body, wantAction)
			}
			// GraphQL setServiceIpAllowList.
			out := graphqlDo(t, srv, dev, fmt.Sprintf(
				`mutation{setServiceIpAllowList(id:%q,entries:[{cidrBlock:"198.51.100.0/24",description:"vpn"}]){id}}`, svcID))
			assertGQLProtectedRefusal(t, out, prodEnvID, wantAction)
			// MCP update_service.
			mres := mcpCall(t, srv, dev, "update_service", map[string]any{
				"serviceId":   svcID,
				"ipAllowList": []map[string]string{{"cidrBlock": "198.51.100.0/24", "description": "vpn"}},
			})
			if text := mcpText(mres); !mres.IsError || !strings.HasPrefix(text, core.ProtectedPlacementCode+": "+wantAction) {
				t.Errorf("MCP update_service %s as developer = %q (err=%t), want %s: %s", kind, text, mres.IsError, core.ProtectedPlacementCode, wantAction)
			}
			// Projection agrees for Developer (denied/protected_environment_admin_required) and Admin (allowed).
			assertActionOutcome(t, dev, svcID, core.DecisionDenied, core.ReasonProtectedEnvironmentAdmin)
			assertActionOutcome(t, admin, svcID, core.DecisionAllowed, "")
		}

		// Verify nothing was written on the web service (neither displayName nor ipAllowList).
		r := rest(admin, http.MethodGet, "/v1/services/"+prodWebID, "")
		if r.Code != http.StatusOK || strings.Contains(r.Body.String(), "should-not-write") || strings.Contains(r.Body.String(), "198.51.100.0/24") {
			t.Fatalf("refused patches mutated prod web service: %d %s", r.Code, r.Body)
		}

		// Unchanged re-send of the default allow-all rule succeeds for Developer.
		if r := rest(dev, http.MethodPatch, "/v1/services/"+prodWebID,
			`{"serviceDetails":{"ipAllowList":[{"cidrBlock":"0.0.0.0/0","description":"everywhere"}]}}`); r.Code != http.StatusOK {
			t.Errorf("REST unchanged default ipAllowList as developer = %d %s, want 200", r.Code, r.Body)
		}

		// Admin sets custom rules on production web service (REST) and static site (GraphQL).
		if r := rest(admin, http.MethodPatch, "/v1/services/"+prodWebID,
			`{"serviceDetails":{"ipAllowList":[{"cidrBlock":"203.0.113.0/24","description":"office"}]}}`); r.Code != http.StatusOK {
			t.Fatalf("REST PATCH prod web as admin = %d %s, want 200", r.Code, r.Body)
		}
		if out := graphqlDo(t, srv, admin, fmt.Sprintf(
			`mutation{setServiceIpAllowList(id:%q,entries:[{cidrBlock:"203.0.113.0/24",description:"office"}]){id}}`, prodStaticID)); out["errors"] != nil {
			t.Fatalf("GraphQL setServiceIpAllowList prod static as admin = %v", out)
		}

		// Developer re-sending the custom rules unchanged succeeds on REST, GraphQL and MCP.
		if r := rest(dev, http.MethodPatch, "/v1/services/"+prodWebID,
			`{"serviceDetails":{"ipAllowList":[{"cidrBlock":"203.0.113.0/24","description":"office"}]}}`); r.Code != http.StatusOK {
			t.Errorf("REST unchanged custom ipAllowList as developer = %d %s, want 200", r.Code, r.Body)
		}
		if out := graphqlDo(t, srv, dev, fmt.Sprintf(
			`mutation{setServiceIpAllowList(id:%q,entries:[{cidrBlock:"203.0.113.0/24",description:"office"}]){id}}`, prodWebID)); out["errors"] != nil {
			t.Errorf("GraphQL unchanged custom ipAllowList as developer = %v", out)
		}
		if mres := mcpCall(t, srv, dev, "update_service", map[string]any{
			"serviceId":   prodWebID,
			"ipAllowList": []map[string]string{{"cidrBlock": "203.0.113.0/24", "description": "office"}},
		}); mres.IsError {
			t.Errorf("MCP unchanged custom ipAllowList as developer = %q", mcpText(mres))
		}

		// Developer succeeds on unprotected staging service, and serverActions reads allowed.
		assertActionOutcome(t, dev, stagingWebID, core.DecisionAllowed, "")
		if r := rest(dev, http.MethodPatch, "/v1/services/"+stagingWebID,
			`{"serviceDetails":{"ipAllowList":[{"cidrBlock":"198.51.100.0/24","description":"vpn"}]}}`); r.Code != http.StatusOK {
			t.Errorf("REST PATCH staging web as developer = %d %s, want 200", r.Code, r.Body)
		}

		// Member-authenticated ad-hoc DeployStack by Developer is refused (w31/220);
		// workspace Admin (and automated push auto-sync with core.WithBlueprintSync)
		// updates the protected service's ipAllowList.
		manifest := fmt.Sprintf(`services:
  - name: %s
    type: web
    runtime: image
    image:
      url: nginx:1
    plan: starter
    ipAllowList:
      - source: 192.0.2.0/24
        description: bp
`, prodWebName)
		devCtx := core.WithWorkspace(core.WithIdentity(ctx, dev), ws.ID)
		if _, err := srv.Apps.DeployStack(devCtx, apps.DeployRequest{Manifest: manifest}); !errors.Is(err, core.ErrForbidden) {
			t.Fatalf("member-authenticated DeployStack updating protected service ipAllowList as developer = %v, want 403", err)
		}
		if r := rest(admin, http.MethodGet, "/v1/services/"+prodWebID, ""); r.Code != http.StatusOK || strings.Contains(r.Body.String(), "192.0.2.0/24") {
			t.Errorf("refused developer DeployStack mutated ipAllowList: %d %s", r.Code, r.Body)
		}
		adminCtx := core.WithWorkspace(core.WithIdentity(ctx, admin), ws.ID)
		if _, err := srv.Apps.DeployStack(adminCtx, apps.DeployRequest{Manifest: manifest}); err != nil {
			t.Fatalf("Blueprint sync updating protected service ipAllowList as admin: %v", err)
		}
		if r := rest(admin, http.MethodGet, "/v1/services/"+prodWebID, ""); r.Code != http.StatusOK || !strings.Contains(r.Body.String(), "192.0.2.0/24") {
			t.Errorf("Blueprint sync did not apply new ipAllowList: %d %s", r.Code, r.Body)
		}
	})

	t.Run("environment rename in protected environment", func(t *testing.T) {
		wantAction := "only workspace Admins can modify a protected environment"

		// Developer renaming protected production is refused on REST, GraphQL (both mutations) and MCP.
		if r := rest(dev, http.MethodPatch, "/v1/environments/"+prodEnvID, `{"name":"prod-hijacked"}`); r.Code != http.StatusForbidden || !strings.Contains(r.Body.String(), wantAction) {
			t.Errorf("REST PATCH protected env rename as developer = %d %s, want 403 %q", r.Code, r.Body, wantAction)
		}
		out := graphqlDo(t, srv, dev, fmt.Sprintf(`mutation{renameEnvironment(id:%q,name:"prod-hijacked"){id name}}`, prodEnvID))
		assertGQLProtectedRefusal(t, out, prodEnvID, wantAction)
		out = graphqlDo(t, srv, dev, fmt.Sprintf(`mutation{updateEnvironment(id:%q,name:"prod-hijacked"){id name}}`, prodEnvID))
		assertGQLProtectedRefusal(t, out, prodEnvID, wantAction)
		mres := mcpCall(t, srv, dev, "update_environment", map[string]any{"id": prodEnvID, "name": "prod-hijacked"})
		if text := mcpText(mres); !mres.IsError || !strings.HasPrefix(text, core.ProtectedPlacementCode+": "+wantAction) {
			t.Errorf("MCP update_environment rename as developer = %q (err=%t), want %s: %s", text, mres.IsError, core.ProtectedPlacementCode, wantAction)
		}

		// Name is still "production".
		if env, err := st.GetEnvironment(ctx, prodEnvID); err != nil || env.Name != "production" {
			t.Fatalf("refused rename changed environment to %+v (err=%v)", env, err)
		}

		// Same-name re-send by Developer succeeds on REST, GraphQL and MCP (w9/106).
		if r := rest(dev, http.MethodPatch, "/v1/environments/"+prodEnvID, `{"name":"production"}`); r.Code != http.StatusOK {
			t.Errorf("REST PATCH same name on protected env as developer = %d %s, want 200", r.Code, r.Body)
		}
		if out := graphqlDo(t, srv, dev, fmt.Sprintf(`mutation{renameEnvironment(id:%q,name:"production"){id name}}`, prodEnvID)); out["errors"] != nil {
			t.Errorf("GraphQL renameEnvironment same name as developer = %v", out)
		}
		if out := graphqlDo(t, srv, dev, fmt.Sprintf(`mutation{updateEnvironment(id:%q,name:"production"){id name}}`, prodEnvID)); out["errors"] != nil {
			t.Errorf("GraphQL updateEnvironment same name as developer = %v", out)
		}
		if mres := mcpCall(t, srv, dev, "update_environment", map[string]any{"id": prodEnvID, "name": "production"}); mres.IsError {
			t.Errorf("MCP update_environment same name as developer = %q", mcpText(mres))
		}

		// Developer renaming unprotected staging succeeds.
		if r := rest(dev, http.MethodPatch, "/v1/environments/"+stagingEnvID, `{"name":"staging-v2"}`); r.Code != http.StatusOK {
			t.Errorf("REST PATCH unprotected env rename as developer = %d %s, want 200", r.Code, r.Body)
		}
		if env, err := st.GetEnvironment(ctx, stagingEnvID); err != nil || env.Name != "staging-v2" {
			t.Fatalf("staging rename = %+v (err=%v), want staging-v2", env, err)
		}

		// Admin renaming protected production succeeds across REST, GraphQL and MCP.
		if r := rest(admin, http.MethodPatch, "/v1/environments/"+prodEnvID, `{"name":"production-v2"}`); r.Code != http.StatusOK {
			t.Fatalf("REST PATCH protected env rename as admin = %d %s, want 200", r.Code, r.Body)
		}
		if out := graphqlDo(t, srv, admin, fmt.Sprintf(`mutation{renameEnvironment(id:%q,name:"production-v3"){id name}}`, prodEnvID)); out["errors"] != nil {
			t.Fatalf("GraphQL renameEnvironment as admin = %v", out)
		}
		if mres := mcpCall(t, srv, admin, "update_environment", map[string]any{"id": prodEnvID, "name": "production-v4"}); mres.IsError {
			t.Fatalf("MCP update_environment as admin = %q", mcpText(mres))
		}
		if env, err := st.GetEnvironment(ctx, prodEnvID); err != nil || env.Name != "production-v4" {
			t.Fatalf("admin renames ended at %+v (err=%v), want production-v4", env, err)
		}
	})
}
