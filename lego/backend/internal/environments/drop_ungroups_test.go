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

package environments

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/keyvalue"
	"github.com/bex-co/bex/lego/backend/internal/postgres"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w1/m764 t001: an environment's full-list writes take a member they drop out
// of the environment's project too, as Render's removal does (w4/714), on
// REST, GraphQL and MCP alike. Services are proven against the real store in
// drop_ungroups_pg_test.go; this file drives the datastore kinds.

// environmentListSurfaces replaces one kind's list of environment id on one
// surface, failing the test on any error.
var environmentListSurfaces = map[string]func(t *testing.T, svc *Service, id, field string, ids []string){
	"REST": func(t *testing.T, svc *Service, id, field string, ids []string) {
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		route := map[string]string{"serviceIds": "service-links", "databaseIds": "database-links", "keyValueIds": "keyvalue-links"}[field]
		body, _ := json.Marshal(map[string][]string{field: ids})
		if rec := doREST(t, mux, http.MethodPut, "/v1/environments/"+id+"/"+route, string(body)); rec.Code != http.StatusOK {
			t.Fatalf("PUT %s = %d %s", route, rec.Code, rec.Body.String())
		}
	},
	"GraphQL": func(t *testing.T, svc *Service, id, field string, ids []string) {
		schema, err := graphql.NewSchema(graphql.SchemaConfig{
			Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
			Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
		})
		if err != nil {
			t.Fatal(err)
		}
		mutation := map[string]string{"serviceIds": "setEnvironmentServices", "databaseIds": "setEnvironmentDatabases", "keyValueIds": "setEnvironmentKeyValues"}[field]
		res := graphql.Do(graphql.Params{
			Schema: schema, Context: ctxAs("user-a"),
			RequestString:  `mutation($id: String!, $ids: [String!]!) { ` + mutation + `(id: $id, ` + field + `: $ids) { id } }`,
			VariableValues: map[string]any{"id": id, "ids": ids},
		})
		if len(res.Errors) > 0 {
			t.Fatalf("%s: %v", mutation, res.Errors)
		}
	},
	"MCP": func(t *testing.T, svc *Service, id, field string, ids []string) {
		ctx := ctxAs("user-a")
		srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
		svc.RegisterMCP(srv)
		serverT, clientT := mcp.NewInMemoryTransports()
		if _, err := srv.Connect(ctx, serverT, nil); err != nil {
			t.Fatal(err)
		}
		cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, clientT, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = cs.Close() }()
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "update_environment", Arguments: map[string]any{"id": id, field: ids}})
		if err != nil || res.IsError {
			raw, _ := json.Marshal(res)
			t.Fatalf("update_environment: %v %s", err, raw)
		}
	},
}

func TestEnvironmentListDropUngroupsADatastoreOnEverySurface(t *testing.T) {
	for surface, write := range environmentListSurfaces {
		for _, kind := range []string{"databaseIds", "keyValueIds"} {
			t.Run(surface+"/"+kind, func(t *testing.T) {
				st := newFakeStore()
				st.addProject(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "stack"})
				svc := newService(st)
				dbs, kvs := newDatabaseIndex(), newKeyValueIndex()
				for _, name := range []string{"keep", "drop"} {
					dbs.add(postgres.PostgresView{ID: name, OwnerID: "tea-a"})
					kvs.add(keyvalue.KeyValueView{ID: name, OwnerID: "tea-a"})
				}
				svc.Databases, svc.KeyValues = dbs, kvs
				e, err := svc.Create(ctxAs("user-a"), "prj-1", "staging")
				if err != nil {
					t.Fatal(err)
				}
				write(t, svc, e.ID, kind, []string{"keep", "drop"})
				write(t, svc, e.ID, kind, []string{"keep"})

				placement := func(name string) (string, string) {
					if kind == "databaseIds" {
						return dbs.dbs[name].ProjectID, dbs.dbs[name].EnvironmentID
					}
					return kvs.kvs[name].ProjectID, kvs.kvs[name].EnvironmentID
				}
				if prj, env := placement("drop"); prj != "" || env != "" {
					t.Errorf("dropped member: project %q environment %q, want neither", prj, env)
				}
				if prj, env := placement("keep"); prj != "prj-1" || env == "" {
					t.Errorf("kept member: project %q environment %q, want prj-1 and the environment", prj, env)
				}
			})
		}
	}
}

// The environment's delete with no datastore deleter wired ungroups its
// datastores rather than leaving them in the project.
func TestEnvironmentDeleteWithoutDeletersLeavesNoDatastoreInTheProject(t *testing.T) {
	st := newFakeStore()
	st.addProject(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "stack"})
	st.addSibling("prj-1")
	svc := newService(st)
	dbs, kvs := newDatabaseIndex(), newKeyValueIndex()
	dbs.add(postgres.PostgresView{ID: "dpg-a", OwnerID: "tea-a"})
	kvs.add(keyvalue.KeyValueView{ID: "red-a", OwnerID: "tea-a"})
	svc.Databases, svc.KeyValues = dbs, kvs
	e, err := svc.Create(context.Background(), "prj-1", "staging")
	if err == nil {
		t.Fatal("an unauthenticated create passed")
	}
	if e, err = svc.Create(ctxAs("user-a"), "prj-1", "staging"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetDatabases(ctxAs("user-a"), e.ID, []string{"dpg-a"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetKeyValues(ctxAs("user-a"), e.ID, []string{"red-a"}); err != nil {
		t.Fatal(err)
	}
	if err := svc.Delete(ctxAs("user-a"), e.ID); err != nil {
		t.Fatal(err)
	}
	if db := dbs.dbs["dpg-a"]; db.ProjectID != "" || db.EnvironmentID != "" {
		t.Errorf("Postgres after the delete: project %q environment %q, want neither", db.ProjectID, db.EnvironmentID)
	}
	if kv := kvs.kvs["red-a"]; kv.ProjectID != "" || kv.EnvironmentID != "" {
		t.Errorf("Key Value after the delete: project %q environment %q, want neither", kv.ProjectID, kv.EnvironmentID)
	}
}
