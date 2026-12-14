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

package postgres

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"sigs.k8s.io/controller-runtime/pkg/client"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w6/m1095: Render's pooled URLs "are almost identical to your database's
// direct connection URLs, with one difference: they use the PgBouncer port
// 6432". Once the operator records the private host as the pooled one (it
// serves PgBouncer there), every surface hands out the direct internal URL on
// 6432, for the primary and for each read replica on its own direct host:
// REST and GraphQL connection info, and the hosts on the GraphQL and MCP
// views.
func TestPooledInternalURLIsTheDirectOneOnPort6432(t *testing.T) {
	svc, cl := newService()
	seedDatabaseSpec(t, cl, "dpg-direct", appv1alpha1.DatabaseSpec{
		Plan: "basic-1gb", StorageGB: 10, Pooler: true,
		ReadReplicas: []appv1alpha1.DatabaseReadReplica{{Name: "analytics"}},
	}, false)
	var db appv1alpha1.Database
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "dpg-direct"}, &db); err != nil {
		t.Fatal(err)
	}
	// The operator's status once both direct Services serve PgBouncer.
	db.Status.Host = "dpg-direct-a"
	db.Status.PoolerHost = "dpg-direct-a"
	db.Status.ReadReplicaStatuses = []appv1alpha1.DatabaseReadReplicaStatus{{
		Name: "analytics", InternalHost: "dpg-direct-ro-analytics.default.svc", PoolerHost: "dpg-direct-ro-analytics.default.svc",
	}}
	if err := cl.Update(context.Background(), &db); err != nil {
		t.Fatal(err)
	}
	pooledOf := func(direct string) string {
		t.Helper()
		if !strings.Contains(direct, ":5432/") {
			t.Fatalf("direct internal URL %q names no port 5432", direct)
		}
		return strings.Replace(direct, ":5432/", ":6432/", 1)
	}

	// REST connection info.
	var ci PostgresConnectionInfo
	if w := serveREST(svc, "GET", "/v1/postgres/dpg-direct/connection-info", ""); w.Code != 200 {
		t.Fatalf("connection-info => %d: %s", w.Code, w.Body.String())
	} else if err := json.Unmarshal(w.Body.Bytes(), &ci); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(ci.InternalConnectionString, "@dpg-direct-a:5432/") {
		t.Fatalf("REST internalConnectionString = %q, want the bare private host", ci.InternalConnectionString)
	}
	if got, want := ci.InternalConnectionPoolString, pooledOf(ci.InternalConnectionString); got != want {
		t.Errorf("REST internalConnectionPoolString = %q, want the direct URL on 6432, %q", got, want)
	}
	if len(ci.ReadReplicaConnectionStrings) != 1 {
		t.Fatalf("REST replica strings = %+v, want one", ci.ReadReplicaConnectionStrings)
	}
	replica := ci.ReadReplicaConnectionStrings[0]
	if got, want := replica.InternalConnectionPoolString, pooledOf(replica.InternalConnectionString); got != want {
		t.Errorf("REST replica internalConnectionPoolString = %q, want its direct URL on 6432, %q", got, want)
	}

	// GraphQL connection info and view hand out the same.
	schema, err := pgGQLSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	res := graphql.Do(graphql.Params{Schema: schema, Context: ctxAs("user-a"), RequestString: `{
		databaseConnectionInfo(id:"dpg-direct") {
			internalConnectionString internalConnectionPoolString
			readReplicaConnectionStrings { internalConnectionString internalConnectionPoolString }
		}
		database(id:"dpg-direct") { internalHost internalPoolHost readReplicas { connectionInfo { internalHost internalPoolHost } } }
	}`})
	if len(res.Errors) > 0 {
		t.Fatal(res.Errors)
	}
	data := res.Data.(map[string]any)
	info := data["databaseConnectionInfo"].(map[string]any)
	if info["internalConnectionString"] != ci.InternalConnectionString || info["internalConnectionPoolString"] != ci.InternalConnectionPoolString {
		t.Errorf("GraphQL connection info = %v, want REST's %q and %q", info, ci.InternalConnectionString, ci.InternalConnectionPoolString)
	}
	gqlReplica := info["readReplicaConnectionStrings"].([]any)[0].(map[string]any)
	if gqlReplica["internalConnectionPoolString"] != replica.InternalConnectionPoolString {
		t.Errorf("GraphQL replica internalConnectionPoolString = %v, want REST's %q", gqlReplica["internalConnectionPoolString"], replica.InternalConnectionPoolString)
	}
	view := data["database"].(map[string]any)
	if view["internalHost"] != "dpg-direct-a" || view["internalPoolHost"] != "dpg-direct-a" {
		t.Errorf("GraphQL database hosts = %v %v, want the private host for both", view["internalHost"], view["internalPoolHost"])
	}
	replicaHosts := []map[string]any{{
		"internalHost": "dpg-direct-ro-analytics.default.svc", "internalPoolHost": "dpg-direct-ro-analytics.default.svc",
	}}
	assertReplicaHosts(t, "GraphQL database", view, replicaHosts)

	// MCP's view carries the replica's hosts.
	call, cleanup := pgMCPClient(t, svc)
	defer cleanup()
	assertReplicaHosts(t, "MCP get_postgres", call("get_postgres", map[string]any{"postgresId": "dpg-direct"}), replicaHosts)
}
