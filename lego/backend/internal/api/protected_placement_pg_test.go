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
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bex-co/bex/lego/backend/internal/apps"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// placementRoleChecker is a workspace member whose role decides can_manage:
// a Developer (admin false) holds every other relation, an Admin all of them.
type placementRoleChecker struct {
	admin bool
	// manageChecks counts can_manage decisions, so a test can pin how many
	// fresh Admin checks a verb runs.
	manageChecks int
}

func (c *placementRoleChecker) Check(_ context.Context, _, relation, _ string) (bool, error) {
	if relation == core.RelCanManage {
		c.manageChecks++
	}
	return c.admin || relation != core.RelCanManage, nil
}

// TestProtectedEnvironmentPlacementNeedsAnAdminOnEverySurfacePG (w3/m281):
// Render lets only workspace Admins create resources in a protected
// environment, or move them into or out of it (render.com/docs/projects). A
// Developer gets the same 403 on REST, GraphQL and MCP for each kind, coded
// except on REST, which answers only Render's codes (w8/411); an Admin
// succeeds; unprotected placements are unchanged.
func TestProtectedEnvironmentPlacementNeedsAnAdminOnEverySurfacePG(t *testing.T) {
	ctx, pool, st := ownerGuardPG(t)
	owner, err := st.CreateWorkspace(ctx, "placement-"+ids.New(ids.Workspace), store.PlanHobby, "client-1")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), owner.ID) })
	project, err := st.CreateProject(ctx, owner.ID, "shop")
	if err != nil {
		t.Fatal(err)
	}
	// Created as the API creates them (allow-all inbound seed), so staging is
	// a bare environment and production carries only its protected status.
	environment := func(name, protectedStatus string) string {
		e, err := st.CreateEnvironment(ctx, project.ID, owner.ID, name)
		if err != nil {
			t.Fatal(err)
		}
		if err := st.SetEnvironmentACL(ctx, e.ID, protectedStatus, false, e.IPAllowList); err != nil {
			t.Fatal(err)
		}
		return ids.EnvironmentPublicID(e.ID)
	}
	prod, staging := environment("production", "protected"), environment("staging", "unprotected")

	role := &placementRoleChecker{}
	base := serverBase(t, st)
	base.Client = fakeClient()
	base.Authz = role
	base.KeyCreators = coretest.KeyCreators{"client-1": "identity-1"}
	handler, srv := serverWith(t, base, Deps{
		WorkspaceStore: st, Store: st, ProjectsStore: st, EnvironmentsStore: st, AppPlacements: st,
		EnvGroupsStore: st, Secrets: newMemSecretStore(),
	})
	session := mcpSessionAs(t, srv, "client-1")
	refused := codedRefusal{status: http.StatusForbidden, code: core.ProtectedPlacementCode, params: map[string]any{"environmentId": prod}}
	request := func(method, path, body string, status int) map[string]any {
		t.Helper()
		rec := do(t, handler, method, path, testToken, body)
		if rec.Code != status {
			t.Fatalf("%s %s = %d, want %d: %s", method, path, rec.Code, status, rec.Body.String())
		}
		if rec.Body.Len() == 0 {
			return nil
		}
		return decodeObject(t, rec.Body.Bytes())
	}
	serviceBody := func(name, environmentID string) string {
		return fmt.Sprintf(`{"type":"web_service","name":%q,"ownerId":%q,"environmentId":%q,"image":{"ownerId":%q,"imagePath":"nginx"}}`, name, owner.ID, environmentID, owner.ID)
	}

	// A Developer cannot create any kind in the protected environment.
	refused.onRenderREST(t, handler, http.MethodPost, "/v1/services", serviceBody("web-dev", prod))
	refused.onGraphQL(t, handler, fmt.Sprintf(`mutation { createService(name: "web-dev", image: "nginx", ownerId: %q, environmentId: %q) { id } }`, owner.ID, prod))
	refused.onMCP(t, session, "create_web_service", map[string]any{"name": "web-dev", "image": "nginx", "runtime": "image", "workspaceId": owner.ID, "environmentId": prod})
	refused.onRenderREST(t, handler, http.MethodPost, "/v1/postgres", fmt.Sprintf(`{"name":"orders-dev","plan":"free","version":"16","ownerId":%q,"environmentId":%q}`, owner.ID, prod))
	refused.onGraphQL(t, handler, fmt.Sprintf(`mutation { createDatabase(name: "orders-dev", plan: "free", ownerId: %q, environmentId: %q) { id } }`, owner.ID, prod))
	refused.onMCP(t, session, "create_postgres", map[string]any{"name": "orders-dev", "plan": "free", "version": 16, "workspaceId": owner.ID, "environmentId": prod})
	refused.onRenderREST(t, handler, http.MethodPost, "/v1/key-value", fmt.Sprintf(`{"name":"cache-dev","plan":"free","ownerId":%q,"environmentId":%q}`, owner.ID, prod))
	refused.onGraphQL(t, handler, fmt.Sprintf(`mutation { createKeyValue(name: "cache-dev", plan: "free", ownerId: %q, environmentId: %q) { id } }`, owner.ID, prod))
	refused.onMCP(t, session, "create_key_value", map[string]any{"name": "cache-dev", "plan": "free", "workspaceId": owner.ID, "environmentId": prod})
	refused.onRenderREST(t, handler, http.MethodPost, "/v1/env-groups", fmt.Sprintf(`{"name":"shared-dev","ownerId":%q,"environmentId":%q}`, owner.ID, prod))
	refused.onGraphQL(t, handler, fmt.Sprintf(`mutation { createEnvGroup(name: "shared-dev", ownerId: %q, environmentId: %q) { id } }`, owner.ID, prod))
	refused.onMCP(t, session, "create_env_group", map[string]any{"name": "shared-dev", "workspaceId": owner.ID, "environmentId": prod})
	if n := serviceRows(t, pool, owner.ID); n != 0 {
		t.Fatalf("a refused create wrote %d services", n)
	}

	// An unprotected environment, and none, are unchanged for a Developer.
	staged := request(http.MethodPost, "/v1/services", serviceBody("web-staging", staging), http.StatusCreated)
	group := request(http.MethodPost, "/v1/env-groups", fmt.Sprintf(`{"name":"shared","ownerId":%q}`, owner.ID), http.StatusCreated)
	stagedID, groupID := staged["service"].(map[string]any)["id"].(string), group["id"].(string)

	// A Developer cannot move a resource into the protected environment.
	refused.onRenderREST(t, handler, http.MethodPost, "/v1/environments/"+prod+"/resources", fmt.Sprintf(`{"resourceIds":[%q]}`, stagedID))
	refused.onGraphQL(t, handler, fmt.Sprintf(`mutation { moveEnvGroup(id: %q, environmentId: %q) { id } }`, groupID, prod))
	refused.onMCP(t, session, "move_env_group", map[string]any{"id": groupID, "environmentId": prod})

	// An Admin creates and moves in.
	role.admin = true
	admin := request(http.MethodPost, "/v1/services", serviceBody("web-admin", prod), http.StatusCreated)
	if got := admin["service"].(map[string]any)["environmentId"]; got != prod {
		t.Fatalf("admin create landed in %v, want %s", got, prod)
	}
	request(http.MethodPost, "/v1/environments/"+prod+"/resources", fmt.Sprintf(`{"resourceIds":[%q]}`, stagedID), http.StatusCreated)
	gql(t, handler, fmt.Sprintf(`mutation { moveEnvGroup(id: %q, environmentId: %q) { id } }`, groupID, prod))

	// A Developer cannot move them out again: to another environment or to
	// Unassigned.
	role.admin = false
	refused.onRenderREST(t, handler, http.MethodDelete, "/v1/environments/"+prod+"/resources?resourceIds="+stagedID, "")
	refused.onGraphQL(t, handler, fmt.Sprintf(`mutation { setEnvironmentServices(id: %q, serviceIds: [%q]) { id } }`, staging, stagedID))
	refused.onMCP(t, session, "move_env_group", map[string]any{"id": groupID, "environmentId": staging})
	refused.onMCP(t, session, "move_env_group", map[string]any{"id": groupID})
	placement, err := st.GetAppPlacements(ctx, []string{stagedID})
	if err != nil || ids.EnvironmentPublicID(placement[stagedID].EnvironmentID) != prod {
		t.Fatalf("a refused move-out changed placement: %+v %v", placement, err)
	}

	loose := request(http.MethodPost, "/v1/services", serviceBody("web-loose", ""), http.StatusCreated)
	looseID := loose["service"].(map[string]any)["id"].(string)
	batchMove := fmt.Sprintf(`mutation { moveEnvironmentResources(environmentId: %q, resourceIds: [%q, %q, %q]) { id serviceIds envGroupIds } }`,
		staging, looseID, stagedID, groupID)
	refused.onGraphQL(t, handler, batchMove)
	placement, err = st.GetAppPlacements(ctx, []string{stagedID, looseID})
	if err != nil || ids.EnvironmentPublicID(placement[stagedID].EnvironmentID) != prod || placement[looseID].EnvironmentID != "" {
		t.Fatalf("a refused batch changed placement: %+v %v", placement, err)
	}
	production := gql(t, handler, fmt.Sprintf(`{ environment(id: %q) { envGroupIds } }`, prod))["environment"].(map[string]any)
	if !slices.Contains(production["envGroupIds"].([]any), any(groupID)) {
		t.Fatalf("a refused batch moved the group out of production: %+v", production)
	}

	role.admin = true
	destination := gql(t, handler, batchMove)["moveEnvironmentResources"].(map[string]any)
	if !slices.Contains(destination["envGroupIds"].([]any), any(groupID)) {
		t.Fatalf("a successful batch did not move the group: %+v", destination)
	}
	placement, err = st.GetAppPlacements(ctx, []string{stagedID, looseID})
	if err != nil || ids.EnvironmentPublicID(placement[stagedID].EnvironmentID) != staging || ids.EnvironmentPublicID(placement[looseID].EnvironmentID) != staging {
		t.Fatalf("a successful batch did not move both services: %+v %v", placement, err)
	}
}

// TestBlueprintPlacementIntoAProtectedEnvironmentNeedsAnAdminPG (w3/m281): a
// Developer's Blueprint that creates a resource in a protected environment
// shows the refusal in its validation plan and its apply writes nothing; an
// Admin's applies; a Developer's re-apply that leaves the resource in place is
// open, as Render's Blueprint exception allows.
func TestBlueprintPlacementIntoAProtectedEnvironmentNeedsAnAdminPG(t *testing.T) {
	ctx, pool, st := ownerGuardPG(t)
	owner, err := st.CreateWorkspace(ctx, "placement-bp-"+ids.New(ids.Workspace), store.PlanHobby, "client-1")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), owner.ID) })
	project, err := st.CreateProject(ctx, owner.ID, "shop")
	if err != nil {
		t.Fatal(err)
	}
	prod := ids.New(ids.Environment)
	if _, err := pool.Exec(ctx, `INSERT INTO environments(id,project_id,tenant_id,name,protected_status) VALUES($1,$2,$3,'production','protected')`,
		ids.EnvironmentStorageID(prod), project.ID, owner.ID); err != nil {
		t.Fatal(err)
	}
	role := &placementRoleChecker{}
	base := serverBase(t, st)
	base.Client = fakeClient()
	base.Authz = role
	base.KeyCreators = coretest.KeyCreators{"client-1": "identity-1"}
	handler, srv := serverWith(t, base, Deps{WorkspaceStore: st, Store: st, ProjectsStore: st, EnvironmentsStore: st, AppPlacements: st, BlueprintsStore: st})
	caller := core.WithIdentity(ctx, core.Identity{Subject: "client-1", Method: "session"})
	manifest := `projects:
  - name: shop
    environments:
      - name: production
        services:
          - type: web
            name: storefront
            runtime: image
            image:
              url: docker.io/library/nginx:alpine
`
	validation, err := srv.Apps.ValidateBlueprint(caller, owner.ID, manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	if validation.Valid || len(validation.Errors) != 1 || validation.Errors[0].Code != core.ProtectedPlacementCode ||
		validation.Errors[0].Path == nil || !strings.Contains(*validation.Errors[0].Path, "services") {
		t.Fatalf("developer validation = %+v, want one located %s entry", validation, core.ProtectedPlacementCode)
	}
	_, err = srv.Apps.DeployStack(caller, apps.DeployRequest{OwnerID: owner.ID, Manifest: manifest})
	if !isPlacementRefusal(err) {
		t.Fatalf("developer apply = %v, want %s", err, core.ProtectedPlacementCode)
	}
	if n := serviceRows(t, pool, owner.ID); n != 0 {
		t.Fatalf("a refused Blueprint apply wrote %d services", n)
	}
	// Creating a Blueprint from the file is refused the same way, and the list
	// has no Blueprint after it.
	srv.Apps.GitFetcher = movingBlueprintFile{contents: &manifest}
	listed := func() []any {
		t.Helper()
		rec := do(t, handler, http.MethodGet, "/v1/blueprints?ownerId="+owner.ID, testToken, "")
		var page []any
		if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil || rec.Code != http.StatusOK {
			t.Fatalf("list Blueprints = %d %s", rec.Code, rec.Body)
		}
		return page
	}
	createBlueprint := fmt.Sprintf(`mutation { createBlueprint(ownerId: %q, name: "shop", repo: "https://github.com/bex-co/shop", branch: "main", path: "render.yaml") { id } }`, owner.ID)
	codedRefusal{status: http.StatusForbidden, code: core.ProtectedPlacementCode, params: map[string]any{"environmentId": prod}}.onGraphQL(t, handler, createBlueprint)
	if page := listed(); len(page) != 0 {
		t.Fatalf("a refused create left %v", page)
	}

	role.admin = true
	if validation, err := srv.Apps.ValidateBlueprint(caller, owner.ID, manifest, ""); err != nil || !validation.Valid {
		t.Fatalf("admin validation = %+v, %v; want valid", validation, err)
	}
	role.manageChecks = 0
	if _, err := srv.Apps.DeployStack(caller, apps.DeployRequest{OwnerID: owner.ID, Manifest: manifest}); err != nil {
		t.Fatalf("admin apply: %v", err)
	}
	// w3/m292: the whole-manifest pre-check's fresh Admin decision covers the
	// apply's creates; they do not each repeat it.
	if role.manageChecks != 1 {
		t.Fatalf("admin apply ran %d can_manage checks, want 1", role.manageChecks)
	}

	// The service now lives in production; a Developer's re-apply leaves it
	// there, which places nothing.
	role.admin = false
	if validation, err := srv.Apps.ValidateBlueprint(caller, owner.ID, manifest, ""); err != nil || !validation.Valid {
		t.Fatalf("developer re-validation = %+v, %v; want valid", validation, err)
	}
	if _, err := srv.Apps.DeployStack(caller, apps.DeployRequest{OwnerID: owner.ID, Manifest: manifest}); err != nil {
		t.Fatalf("developer re-apply of an in-place service: %v", err)
	}

	// w3/m292: the Blueprint-sync mark admits only the identity-less
	// auto-sync (apps and environments tests); a member's call carrying it is
	// still gated.
	pushed := manifest + `          - type: web
            name: api
            runtime: image
            image:
              url: docker.io/library/nginx:alpine
`
	marked := core.WithBlueprintSync(caller)
	if _, err := srv.Apps.DeployStack(marked, apps.DeployRequest{OwnerID: owner.ID, Manifest: pushed}); !isPlacementRefusal(err) {
		t.Fatalf("a member's marked apply = %v, want %s", err, core.ProtectedPlacementCode)
	}

	// The auto-sync itself creates there once an Admin has put something of its
	// Blueprint there: here their create, whose file declares the storefront.
	push := core.WithBlueprintSync(core.WithActingTenant(core.WithWorkspace(ctx, owner.ID), owner.ID))
	if _, err := srv.Apps.DeployStack(push, apps.DeployRequest{OwnerID: owner.ID, Manifest: pushed}); !isPlacementRefusal(err) || !strings.Contains(err.Error(), `service "api" in the protected environment "shop / production"`) {
		t.Fatalf("a push's first create in production = %v, want %s naming it", err, core.ProtectedPlacementCode)
	}
	if rows := serviceRows(t, pool, owner.ID); rows != 1 {
		t.Fatalf("after the refused push %d services, want the storefront alone", rows)
	}
	role.admin = true
	created := gql(t, handler, createBlueprint)["createBlueprint"].(map[string]any)
	if page := listed(); len(page) != 1 {
		t.Fatalf("after an Admin's create the list holds %v, want one Blueprint", page)
	}
	role.admin = false
	blueprintID := ids.BlueprintStorageID(created["id"].(string))
	deploy := func(ctx context.Context, manifest string) error {
		_, err := srv.Apps.DeployStack(ctx, apps.DeployRequest{OwnerID: owner.ID, BlueprintID: blueprintID, Manifest: manifest})
		return err
	}
	if err := deploy(push, pushed); err != nil {
		t.Fatalf("a push's create in production = %v, want applied", err)
	}
	// It takes nothing out: a file that also adds a service is refused whole
	// until an Admin applies it.
	service := func(name string) string {
		return "    - {name: " + name + ", type: web, runtime: image, image: {url: \"docker.io/library/nginx:alpine\"}}\n"
	}
	moved := "ungrouped:\n  services:\n" + service("storefront") + "services:\n" + service("late")
	inProduction := func() (n int) {
		t.Helper()
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM apps WHERE tenant_id=$1 AND environment_id=$2`, owner.ID, ids.EnvironmentStorageID(prod)).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if err := deploy(push, moved); !isPlacementRefusal(err) || !strings.Contains(err.Error(), `service "storefront" out of the protected environment "shop / production"`) {
		t.Fatalf("a push's move out of production = %v, want %s naming it", err, core.ProtectedPlacementCode)
	}
	if rows, in := serviceRows(t, pool, owner.ID), inProduction(); rows != 2 || in != 2 {
		t.Fatalf("after the refused push %d services, %d in production; want both still there and no other", rows, in)
	}
	role.admin = true
	if err := deploy(caller, moved); err != nil {
		t.Fatalf("an Admin's move out of production = %v", err)
	}
	if in := inProduction(); in != 1 {
		t.Fatalf("%d services in production after the Admin's move, want api alone", in)
	}
	if err := deploy(push, moved); err != nil {
		t.Fatalf("the push after the Admin's = %v, want applied", err)
	}
}

// An app an Admin connected is not the Admin where a protected environment is
// concerned: placing a resource in it, taking one out, renaming it and changing
// its settings each answer the credential class's refusal, in one code and one
// sentence on REST, GraphQL and MCP, and change nothing. The same calls by the
// Admin's own API key apply, and what is outside the environment stays open to
// the app.
func TestAConnectedAppLeavesAProtectedEnvironmentAsItIsOnEverySurfacePG(t *testing.T) {
	ctx, pool, st := ownerGuardPG(t)
	owner, err := st.CreateWorkspace(ctx, "connected-"+ids.New(ids.Workspace), store.PlanPro, "client-1")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), owner.ID) })
	project, err := st.CreateProject(ctx, owner.ID, "shop")
	if err != nil {
		t.Fatal(err)
	}
	environment := func(name, protectedStatus string) store.Environment {
		e, err := st.CreateEnvironment(ctx, project.ID, owner.ID, name)
		if err != nil {
			t.Fatal(err)
		}
		if err := st.SetEnvironmentACL(ctx, e.ID, protectedStatus, false, e.IPAllowList); err != nil {
			t.Fatal(err)
		}
		return e
	}
	prodRow := environment("production", "protected")
	prod, staging := ids.EnvironmentPublicID(prodRow.ID), ids.EnvironmentPublicID(environment("staging", "unprotected").ID)

	base := serverBase(t, st)
	base.Client = fakeClient()
	base.Authz = &placementRoleChecker{admin: true}
	base.PlatformClients = coretest.PlatformClients{}
	base.KeyCreators = coretest.KeyCreators{"client-1": "identity-1"}
	handler, srv := serverWith(t, base, Deps{
		WorkspaceStore: st, Store: st, ProjectsStore: st, EnvironmentsStore: st, AppPlacements: st,
		EnvGroupsStore: st, Secrets: newMemSecretStore(),
	})
	withSchema(t, srv)
	app := connectedAgent()
	app.Subject = "client-1"
	member := func(environmentID, name string) string {
		t.Helper()
		body := fmt.Sprintf(`{"type":"web_service","name":%q,"ownerId":%q,"environmentId":%q,"image":{"ownerId":%q,"imagePath":"nginx"}}`, name, owner.ID, environmentID, owner.ID)
		rec := do(t, handler, http.MethodPost, "/v1/services", testToken, body)
		if rec.Code != http.StatusCreated {
			t.Fatalf("the Admin's create of %s = %d %s", name, rec.Code, rec.Body)
		}
		return decodeObject(t, rec.Body.Bytes())["service"].(map[string]any)["id"].(string)
	}
	web, loose := member(prod, "web"), member(staging, "loose")
	stack := func(setting, services string) string {
		return "projects:\n  - name: shop\n    environments:\n      - name: production\n" + setting + services
	}
	unprotect := stack("        permissions: {protection: disabled}\n", "") + "envVarGroups:\n  - {name: conf, envVars: [{key: A, value: b}]}\n"
	place := stack("", "        services:\n          - {name: api, type: web, runtime: image, image: {url: \"docker.io/library/nginx:alpine\"}, plan: starter}\n")
	quoted := func(v any) string {
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}

	const says = "apps connected with OAuth cannot do this; use the bex dashboard or CLI"
	for _, c := range []struct{ method, path, body string }{
		{http.MethodPost, "/v1/services", fmt.Sprintf(`{"type":"web_service","name":"api","ownerId":%q,"environmentId":%q,"image":{"ownerId":%q,"imagePath":"nginx"}}`, owner.ID, prod, owner.ID)},
		{http.MethodPost, "/v1/postgres", fmt.Sprintf(`{"name":"orders","plan":"free","version":"16","ownerId":%q,"environmentId":%q}`, owner.ID, prod)},
		{http.MethodPost, "/v1/key-value", fmt.Sprintf(`{"name":"cache","plan":"free","ownerId":%q,"environmentId":%q}`, owner.ID, prod)},
		{http.MethodPost, "/v1/env-groups", fmt.Sprintf(`{"name":"shared","ownerId":%q,"environmentId":%q}`, owner.ID, prod)},
		{http.MethodPost, "/v1/environments/" + staging + "/resources", fmt.Sprintf(`{"resourceIds":[%q]}`, web)},
		{http.MethodPost, "/v1/environments/" + prod + "/resources", fmt.Sprintf(`{"resourceIds":[%q]}`, loose)},
		{http.MethodDelete, "/v1/environments/" + prod + "/resources?resourceIds=" + web, ""},
		{http.MethodPut, "/v1/environments/" + staging + "/service-links", fmt.Sprintf(`{"serviceIds":[%q,%q]}`, loose, web)},
		{http.MethodPut, "/v1/projects/" + project.ID + "/service-links", fmt.Sprintf(`{"serviceIds":[%q]}`, loose)},
		{http.MethodPatch, "/v1/environments/" + prod, `{"name":"live"}`},
		{http.MethodPost, "/v1/blueprints/deploy", fmt.Sprintf(`{"ownerId":%q,"bexYaml":%s}`, owner.ID, quoted(unprotect))},
		{http.MethodPost, "/v1/blueprints/deploy", fmt.Sprintf(`{"ownerId":%q,"bexYaml":%s}`, owner.ID, quoted(place))},
	} {
		if status, body := restAs(t, srv, app, c.method, c.path, c.body); status != http.StatusForbidden || !strings.Contains(fmt.Sprint(body["message"]), says) {
			t.Errorf("REST %s %s = %d %v, want 403 %q", c.method, c.path, status, body, says)
		}
	}
	for _, doc := range []string{
		fmt.Sprintf(`mutation { createService(name: "api", image: "nginx", ownerId: %q, environmentId: %q) { id } }`, owner.ID, prod),
		fmt.Sprintf(`mutation { moveEnvironmentResources(environmentId: %q, resourceIds: [%q]) { id } }`, staging, web),
		fmt.Sprintf(`mutation { setEnvironmentServices(id: %q, serviceIds: [%q, %q]) { id } }`, staging, loose, web),
		fmt.Sprintf(`mutation { setProjectServices(id: %q, serviceIds: [%q]) { id } }`, project.ID, loose),
		fmt.Sprintf(`mutation { updateEnvironment(id: %q, name: "live") { id } }`, prod),
	} {
		out := graphqlDo(t, srv, app, doc)
		if graphqlCode(out) != "FORBIDDEN" || !strings.Contains(quoted(out), says) {
			t.Errorf("GraphQL %s = %v, want FORBIDDEN %q", doc, out, says)
		}
	}
	for _, c := range []struct {
		tool string
		args map[string]any
	}{
		{"create_web_service", map[string]any{"name": "api", "image": "nginx", "runtime": "image", "workspaceId": owner.ID, "environmentId": prod}},
		{"update_environment", map[string]any{"id": staging, "serviceIds": []string{loose, web}}},
		{"update_environment", map[string]any{"id": prod, "name": "live"}},
		{"update_project", map[string]any{"id": project.ID, "serviceIds": []string{loose}}},
		{"deploy", map[string]any{"bexYaml": unprotect}},
		{"deploy", map[string]any{"bexYaml": place}},
	} {
		if res := mcpCall(t, srv, app, c.tool, c.args); !res.IsError || !strings.Contains(mcpText(res), "FORBIDDEN: ") || !strings.Contains(mcpText(res), says) {
			t.Errorf("MCP %s %v = isError=%v %q, want FORBIDDEN %q", c.tool, c.args, res.IsError, mcpText(res), says)
		}
	}
	// Validation says so first, located, on each surface alike.
	for name, file := range map[string]string{"unprotect": unprotect, "place": place} {
		out := graphqlDoVars(t, srv, app, `query($y: String!, $o: String) { validateBlueprint(bexYaml: $y, ownerId: $o) { valid errors } }`, map[string]any{"y": file, "o": owner.ID})
		if text := quoted(out); !strings.Contains(text, `"valid":false`) || !strings.Contains(text, says) {
			t.Errorf("GraphQL validate %s = %s, want refused with %q", name, text, says)
		}
	}

	// Nothing changed.
	placed, err := st.GetAppPlacements(ctx, []string{web, loose})
	if err != nil || ids.EnvironmentPublicID(placed[web].EnvironmentID) != prod || ids.EnvironmentPublicID(placed[loose].EnvironmentID) != staging {
		t.Fatalf("after the refused calls the services are at %+v, %v", placed, err)
	}
	if e, err := st.GetEnvironment(ctx, prodRow.ID); err != nil || e.Name != "production" || e.ProtectedStatus != "protected" {
		t.Fatalf("after the refused calls the environment = %+v, %v", e, err)
	}
	if n := serviceRows(t, pool, owner.ID); n != 2 {
		t.Fatalf("after the refused calls the workspace has %d services, want the 2 there were", n)
	}

	// Outside the environment the app still works; the Admin's key works in it.
	if status, body := restAs(t, srv, app, http.MethodDelete, "/v1/environments/"+staging+"/resources?resourceIds="+loose, ""); status != http.StatusNoContent {
		t.Errorf("the app's move out of staging = %d %v, want 204", status, body)
	}
	for _, c := range []struct {
		method, path, body string
		want               int
	}{
		{http.MethodPost, "/v1/environments/" + staging + "/resources", fmt.Sprintf(`{"resourceIds":[%q]}`, web), http.StatusCreated},
		{http.MethodPatch, "/v1/environments/" + prod, `{"name":"live"}`, http.StatusOK},
	} {
		if rec := do(t, handler, c.method, c.path, testToken, c.body); rec.Code != c.want {
			t.Errorf("the Admin's key %s %s = %d %s, want %d", c.method, c.path, rec.Code, rec.Body, c.want)
		}
	}
}

func isPlacementRefusal(err error) bool {
	var coded *core.CodedError
	return errors.As(err, &coded) && coded.Code == core.ProtectedPlacementCode && errors.Is(err, core.ErrForbidden)
}

func serviceRows(t *testing.T, pool *pgxpool.Pool, workspaceID string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM apps WHERE tenant_id=$1`, workspaceID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}
