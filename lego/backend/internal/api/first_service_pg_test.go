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
	"strings"
	"sync"
	"testing"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestFirstServiceCreationCompletedOnEverySurfacePG (w1/m686): a workspace
// answers Render's firstServiceCreationCompleted false until its first
// service, Postgres or Key Value, and true from then on, whichever surface
// created it and after it is deleted. A create that is refused, or only
// previewed, leaves it false. The record is read from the store right after
// the create, before the query that could repair a missing one.
func TestFirstServiceCreationCompletedOnEverySurfacePG(t *testing.T) {
	ctx, pool, st := ownerGuardPG(t)
	base := serverBase(t, st)
	base.MarkFirstServiceCreated = st.MarkFirstServiceCreated
	handler, srv := serverWith(t, base, Deps{
		WorkspaceStore: st, Store: st, ProjectsStore: st, EnvironmentsStore: st, AppPlacements: st,
		BlueprintsStore: st, Secrets: newMemSecretStore(),
	})
	session := mcpSessionAs(t, srv, "client-1")

	rest := func(path, body string) func(*testing.T, string) {
		return func(t *testing.T, owner string) {
			t.Helper()
			if rec := do(t, handler, http.MethodPost, path, testToken, fmt.Sprintf(body, owner)); rec.Code != http.StatusCreated {
				t.Fatalf("POST %s = %d: %s", path, rec.Code, rec.Body.String())
			}
		}
	}
	graphql := func(mutation string) func(*testing.T, string) {
		return func(t *testing.T, owner string) {
			t.Helper()
			gql(t, handler, fmt.Sprintf(mutation, owner))
		}
	}
	tool := func(name string, args map[string]any) func(*testing.T, string) {
		return func(t *testing.T, owner string) {
			t.Helper()
			args["workspaceId"] = owner
			callTool[map[string]any](t, session, name, args)
		}
	}
	blueprint := func(manifest string) func(*testing.T, string) {
		return func(t *testing.T, owner string) {
			t.Helper()
			body, err := json.Marshal(map[string]string{"ownerId": owner, "bexYaml": manifest})
			if err != nil {
				t.Fatal(err)
			}
			if rec := do(t, handler, http.MethodPost, "/v1/blueprints/deploy", testToken, string(body)); rec.Code != http.StatusOK {
				t.Fatalf("Blueprint deploy = %d: %s", rec.Code, rec.Body.String())
			}
		}
	}

	for name, create := range map[string]func(*testing.T, string){
		"service over REST":        rest("/v1/services", `{"type":"web_service","name":"first","ownerId":%[1]q,"image":{"ownerId":%[1]q,"imagePath":"nginx"}}`),
		"service over GraphQL":     graphql(`mutation { createService(name: "first", image: "nginx", ownerId: %q) { id } }`),
		"service over MCP":         tool("create_web_service", map[string]any{"name": "first", "image": "nginx", "runtime": "image"}),
		"service in a Blueprint":   blueprint("services:\n  - type: web\n    name: first\n    runtime: image\n    image:\n      url: docker.io/library/nginx:alpine\n"),
		"cron job over GraphQL":    graphql(`mutation { createService(name: "first", type: "cron_job", plan: "starter", schedule: "0 0 * * *", image: "nginx", ownerId: %q) { id } }`),
		"Postgres over REST":       rest("/v1/postgres", `{"name":"first","plan":"free","version":"17","ownerId":%q}`),
		"Postgres over GraphQL":    graphql(`mutation { createDatabase(name: "first", plan: "free", ownerId: %q) { id } }`),
		"Postgres over MCP":        tool("create_postgres", map[string]any{"name": "first", "plan": "free", "version": 17}),
		"Postgres in a Blueprint":  blueprint("databases:\n  - name: first\n    plan: free\n"),
		"Key Value over REST":      rest("/v1/key-value", `{"name":"first","plan":"free","ownerId":%q}`),
		"Key Value over GraphQL":   graphql(`mutation { createKeyValue(name: "first", plan: "free", ownerId: %q) { id } }`),
		"Key Value over MCP":       tool("create_key_value", map[string]any{"name": "first", "plan": "free"}),
		"Key Value in a Blueprint": blueprint("services:\n  - type: keyvalue\n    name: first\n    plan: free\n    ipAllowList: []\n"),
	} {
		t.Run(name, func(t *testing.T) {
			owner, err := st.CreateWorkspace(ctx, "first-"+ids.New(ids.Workspace), store.PlanHobby, "client-1")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), owner.ID) })
			answer := func() any {
				t.Helper()
				return gql(t, handler, fmt.Sprintf(`{ firstServiceCreationCompleted(ownerId: %q) }`, owner.ID))["firstServiceCreationCompleted"]
			}
			if got := answer(); got != false {
				t.Fatalf("a new workspace answers %v, want false", got)
			}
			// Neither a refused create, a preview, nor a project and its
			// environment is a first service.
			if rec := do(t, handler, http.MethodPost, "/v1/postgres", testToken, fmt.Sprintf(`{"name":"first","plan":"no-such-plan","version":"17","ownerId":%q}`, owner.ID)); rec.Code < 400 {
				t.Fatalf("a create on a plan that does not exist = %d", rec.Code)
			}
			gql(t, handler, fmt.Sprintf(`mutation { createDatabase(name: "first", plan: "free", ownerId: %q, dryRun: true) { name } }`, owner.ID))
			gql(t, handler, fmt.Sprintf(`mutation { createKeyValue(name: "first", plan: "free", ownerId: %q, dryRun: true) { name } }`, owner.ID))
			gql(t, handler, fmt.Sprintf(`mutation { createProject(name: "My project", ownerId: %q, environments: [{name: "Production"}]) { id } }`, owner.ID))
			if got := answer(); got != false {
				t.Fatalf("after a refused create, two previews and a project, the workspace answers %v, want false", got)
			}

			create(t, owner.ID)
			if recorded, err := st.FirstServiceCreated(ctx, owner.ID); err != nil || !recorded {
				t.Fatalf("the create recorded %v, %v; want true", recorded, err)
			}

			if _, err := pool.Exec(ctx, `DELETE FROM apps WHERE tenant_id = $1`, owner.ID); err != nil {
				t.Fatal(err)
			}
			for _, kind := range []client.ObjectList{&appv1alpha1.AppList{}, &appv1alpha1.DatabaseList{}, &appv1alpha1.KeyValueList{}} {
				if err := base.PurgeByTenant(ctx, kind, owner.ID); err != nil {
					t.Fatal(err)
				}
			}
			if got := answer(); got != true {
				t.Fatalf("after its first resource was deleted, the workspace answers %v, want true", got)
			}
		})
	}
}

// Only the workspace's members may read it: anyone else gets the not found
// that a workspace that does not exist answers.
func TestFirstServiceCreationCompletedIsForMembersPG(t *testing.T) {
	ctx, _, st := ownerGuardPG(t)
	theirs, err := st.CreateWorkspace(ctx, "first-theirs-"+ids.New(ids.Workspace), store.PlanHobby, "client-2")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), theirs.ID) })
	base := serverBase(t, st)
	base.Authz = &fakeMembershipChecker{memberOf: map[string]string{theirs.ID: "user:client-2"}}
	_, srv := serverWith(t, base, Deps{WorkspaceStore: st})
	read := func(workspaceID string) string {
		return fmt.Sprintf(`{ firstServiceCreationCompleted(ownerId: %q) }`, workspaceID)
	}

	member := graphqlDo(t, srv, core.Identity{Subject: "client-2", Method: "session"}, read(theirs.ID))
	if data, _ := member["data"].(map[string]any); data["firstServiceCreationCompleted"] != false {
		t.Fatalf("a member reads %v, want false", member)
	}
	for who, workspaceID := range map[string]string{"another workspace's id": theirs.ID, "an id that names none": ids.New(ids.Workspace)} {
		if code := graphqlCode(graphqlDo(t, srv, core.Identity{Subject: "client-1", Method: "session"}, read(workspaceID))); code != "NOT_FOUND" {
			t.Errorf("a non-member reading %s answers %q, want NOT_FOUND", who, code)
		}
	}
}

// TestSimultaneousFirstProjectsMakeOnePG (w1/m686): two forms making a new
// workspace's first resource at the same moment each ask for "My project" with
// "Production". One project is made, with its one environment, and the other
// form is told the name is taken, by when it can already read both and create
// its resource there.
func TestSimultaneousFirstProjectsMakeOnePG(t *testing.T) {
	ctx, pool, st := ownerGuardPG(t)
	owner, err := st.CreateWorkspace(ctx, "first-race-"+ids.New(ids.Workspace), store.PlanHobby, "client-1")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), owner.ID) })
	base := serverBase(t, st)
	_, srv := serverWith(t, base, Deps{WorkspaceStore: st, Store: st, ProjectsStore: st, EnvironmentsStore: st})
	const forms = 8
	start := make(chan struct{})
	codes := make(chan string, forms)
	var wg sync.WaitGroup
	for range forms {
		wg.Go(func() {
			<-start
			out := graphqlDo(t, srv, core.Identity{Subject: "client-1", Method: "session"}, fmt.Sprintf(
				`mutation { createProject(name: "My project", ownerId: %q, environments: [{name: "Production"}]) { id } }`, owner.ID))
			code := graphqlCode(out)
			if code != "" {
				// What the refused form does next.
				codes <- code + " " + firstEnvironmentName(t, srv, owner.ID)
				return
			}
			codes <- "created"
		})
	}
	close(start)
	wg.Wait()
	close(codes)
	got := map[string]int{}
	for code := range codes {
		got[code]++
	}
	if got["created"] != 1 || got["CONFLICT Production"] != forms-1 || len(got) != 2 {
		t.Fatalf("%d simultaneous creates answered %v, want one created and the rest CONFLICT with Production readable", forms, got)
	}
	var projects, environments int
	if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM projects WHERE tenant_id = $1), (SELECT count(*) FROM environments WHERE tenant_id = $1)`, owner.ID).
		Scan(&projects, &environments); err != nil {
		t.Fatal(err)
	}
	if projects != 1 || environments != 1 {
		t.Fatalf("%d projects and %d environments, want one of each", projects, environments)
	}
}

// firstEnvironmentName reads "My project" and its environment as the create
// forms do after a refused createProject.
func firstEnvironmentName(t *testing.T, srv *Server, ownerID string) string {
	t.Helper()
	list := func(query, field string) []any {
		data, _ := graphqlDo(t, srv, core.Identity{Subject: "client-1", Method: "session"}, query)["data"].(map[string]any)
		rows, _ := data[field].([]any)
		return rows
	}
	var names []string
	for _, project := range list(fmt.Sprintf(`{ projects(ownerId: %q) { id name } }`, ownerID), "projects") {
		if row := project.(map[string]any); row["name"] == "My project" {
			for _, environment := range list(fmt.Sprintf(`{ environments(projectId: %q) { name } }`, row["id"]), "environments") {
				names = append(names, environment.(map[string]any)["name"].(string))
			}
		}
	}
	return strings.Join(names, ",")
}
