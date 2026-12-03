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
	"testing"

	"github.com/graphql-go/graphql"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w1/m699: the Environment editor's Use Internal URL rewrites a pasted
// External URL from the hosts the database's own read carries, so a member
// who may read the database but not its credentials gets every host the
// connection strings name (primary, pool, each replica), and no password. The
// External URL's host is answered private or not, as connection info answers
// it (w9/140); the pool's external host only while public. REST and MCP keep
// their Render shape.
func TestDatabaseReadCarriesConnectionHostsWithoutASecretView(t *testing.T) {
	svc, cl := newService()
	seedDatabaseSpec(t, cl, "dpg-hosts", appv1alpha1.DatabaseSpec{
		Plan: "basic-1gb", Public: true, Pooler: true,
		ReadReplicas: []appv1alpha1.DatabaseReadReplica{{Name: "analytics"}},
	}, false)
	var db appv1alpha1.Database
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "dpg-hosts"}, &db); err != nil {
		t.Fatal(err)
	}
	db.Status.Host = "dpg-hosts-rw.default.svc"
	db.Status.ReservedExternalHost = "dpg-hosts.db.bex.co"
	db.Status.ExternalHost = "dpg-hosts.db.bex.co"
	db.Status.PoolerHost = "dpg-hosts-pooler.default.svc"
	db.Status.PoolerExternalHost = "dpg-hosts-pool.db.bex.co"
	db.Status.ReadReplicaStatuses = []appv1alpha1.DatabaseReadReplicaStatus{{
		Name:         "analytics",
		InternalHost: "dpg-hosts-ro-analytics.default.svc", ExternalHost: "dpg-hosts-ro-analytics.db.bex.co",
		PoolerHost: "dpg-hosts-rp-analytics.default.svc", PoolerExternalHost: "dpg-hosts-rp-analytics.db.bex.co",
	}}
	if err := cl.Update(context.Background(), &db); err != nil {
		t.Fatal(err)
	}
	// A member who reads the database but may not view its credentials.
	svc.Authz = denySensitiveChecker{}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "viewer", Method: "session"})
	schema, err := pgGQLSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	read := func(stage string) map[string]any {
		t.Helper()
		res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: `{
			database(id:"dpg-hosts") {
				internalHost internalPoolHost externalPoolHost externalUrlHost externalHost
				readReplicas { connectionInfo { internalHost externalHost internalPoolHost externalPoolHost } }
			}
		}`})
		if len(res.Errors) > 0 {
			t.Fatalf("%s: %v", stage, res.Errors)
		}
		return res.Data.(map[string]any)["database"].(map[string]any)
	}
	assertHosts := func(stage string, got map[string]any, want map[string]any) {
		t.Helper()
		for field, value := range want {
			if got[field] != value {
				t.Errorf("%s: %s = %v, want %v", stage, field, got[field], value)
			}
		}
	}

	public := read("public")
	assertHosts("public", public, map[string]any{
		"internalHost":     "dpg-hosts-rw.default.svc",
		"internalPoolHost": "dpg-hosts-pooler.default.svc",
		"externalPoolHost": "dpg-hosts-pool.db.bex.co",
		"externalUrlHost":  "dpg-hosts.db.bex.co",
		"externalHost":     "dpg-hosts.db.bex.co",
	})
	assertReplicaHosts(t, "public replica", public, []map[string]any{{
		"internalHost": "dpg-hosts-ro-analytics.default.svc", "externalHost": "dpg-hosts-ro-analytics.db.bex.co",
		"internalPoolHost": "dpg-hosts-rp-analytics.default.svc", "externalPoolHost": "dpg-hosts-rp-analytics.db.bex.co",
	}})

	// The same caller is refused the connection strings: the hosts above
	// needed no secret view.
	res := graphql.Do(graphql.Params{Schema: schema, Context: ctx,
		RequestString: `{ databaseConnectionInfo(id:"dpg-hosts") { internalConnectionString } }`})
	if len(res.Errors) == 0 {
		t.Fatalf("connection info for a member without can_view_sensitive = %v, want refused", res.Data)
	}

	// Private: the External URL still names the reserved host, while the
	// routed hosts (the primary's, the pool's, the replica's) are withdrawn.
	db.Spec.Public = false
	if err := cl.Update(context.Background(), &db); err != nil {
		t.Fatal(err)
	}
	private := read("private")
	assertHosts("private", private, map[string]any{
		"internalHost":     "dpg-hosts-rw.default.svc",
		"internalPoolHost": "dpg-hosts-pooler.default.svc",
		"externalPoolHost": nil,
		"externalUrlHost":  "dpg-hosts.db.bex.co",
		"externalHost":     "",
	})
	assertReplicaHosts(t, "private replica", private, []map[string]any{{
		"internalHost": "dpg-hosts-ro-analytics.default.svc", "externalHost": "",
	}})

	// Unpooled and unreconciled: no pool host, and no host the operator has
	// not recorded.
	db.Spec.Pooler = false
	db.Status.PoolerHost, db.Status.PoolerExternalHost, db.Status.Host = "", "", ""
	if err := cl.Update(context.Background(), &db); err != nil {
		t.Fatal(err)
	}
	assertHosts("unpooled", read("unpooled"), map[string]any{
		"internalHost": nil, "internalPoolHost": nil, "externalPoolHost": nil,
	})

	// REST keeps Render's postgres object.
	var view map[string]any
	decodeREST(t, serveREST(svc, "GET", "/v1/postgres/dpg-hosts", ""), &view)
	for _, field := range []string{"internalHost", "internalPoolHost", "externalPoolHost", "externalUrlHost", "InternalHost", "ExternalURLHost"} {
		if _, ok := view[field]; ok {
			t.Errorf("REST postgres carries %s: %v", field, view)
		}
	}
}
