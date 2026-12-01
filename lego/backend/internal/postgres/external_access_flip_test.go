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
	"net/http"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w32/126: turning external access on writes spec.public at once, and the
// operator copies the reserved host into status.externalHost on its next pass.
// Render answers connection info for every database at any time, so a read in
// between answers the external strings over the reserved host, the host that
// pass records. The endpoint still presents CNPG's own certificate, so the
// strings pin verify-full and carry its CA, on REST, GraphQL and the
// database's own read. It answered 503 "configure BEX_DB_DOMAIN". A public
// database with no reserved host (no database domain) still answers 503.
func TestConnectionInfoServesTheReservedHostUntilTheOperatorRecordsIt(t *testing.T) {
	svc, cl := newService()
	seedDatabase(t, cl, "flip-db")
	ctx := context.Background()
	setHosts := func(reserved, external string, observed int64) {
		t.Helper()
		var db appv1alpha1.Database
		if err := cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: "flip-db"}, &db); err != nil {
			t.Fatal(err)
		}
		db.Generation = 2
		db.Status.ReservedExternalHost, db.Status.ExternalHost, db.Status.ObservedGeneration = reserved, external, observed
		if err := cl.Update(ctx, &db); err != nil {
			t.Fatal(err)
		}
	}
	const external = "postgresql://flip_db_user:s3cret@flip-db.db.bex.co:5432/flip_db?sslmode=verify-full"
	const psql = "PGPASSWORD=s3cret psql 'host=flip-db.db.bex.co port=5432 dbname=flip_db user=flip_db_user sslmode=verify-full'"
	read := func(stage string) PostgresConnectionInfo {
		t.Helper()
		rec := serveREST(svc, http.MethodGet, "/v1/postgres/flip-db/connection-info", "")
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: connection info => %d %s, want 200", stage, rec.Code, rec.Body.String())
		}
		var ci PostgresConnectionInfo
		if err := json.Unmarshal(rec.Body.Bytes(), &ci); err != nil {
			t.Fatal(err)
		}
		if ci.ExternalConnectionString != external || ci.PSQLCommand != psql || !strings.Contains(ci.ServerCACertificate, "BEGIN CERTIFICATE") {
			t.Errorf("%s: external = %q, psql = %q, CA served = %v; want %q, %q and the CA", stage,
				ci.ExternalConnectionString, ci.PSQLCommand, ci.ServerCACertificate != "", external, psql)
		}
		var view PostgresView
		if err := json.Unmarshal(serveREST(svc, http.MethodGet, "/v1/postgres/flip-db", "").Body.Bytes(), &view); err != nil {
			t.Fatal(err)
		}
		if view.ExternalHost != "flip-db.db.bex.co" {
			t.Errorf("%s: read externalHost = %q, want the reserved host", stage, view.ExternalHost)
		}
		schema, err := graphql.NewSchema(graphql.SchemaConfig{
			Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		})
		if err != nil {
			t.Fatal(err)
		}
		res := graphql.Do(graphql.Params{Schema: schema, Context: ctxAs("user-a"),
			RequestString: `{ databaseConnectionInfo(id: "flip-db") { externalConnectionString psqlCommand } }`})
		if len(res.Errors) > 0 {
			t.Fatalf("%s: GraphQL errors: %v", stage, res.Errors)
		}
		gql, _ := res.Data.(map[string]any)["databaseConnectionInfo"].(map[string]any)
		if gql["externalConnectionString"] != external || gql["psqlCommand"] != psql {
			t.Errorf("%s: GraphQL = %v, want %q and %q", stage, gql, external, psql)
		}
		return ci
	}

	// The operator's last pass saw the private database (generation 1).
	setHosts("flip-db.db.bex.co", "", 1)
	before := read("before the operator's pass")
	// Its next pass records the routed host: the answer stays the same.
	setHosts("flip-db.db.bex.co", "flip-db.db.bex.co", 2)
	if after := read("after the operator's pass"); after.ExternalConnectionString != before.ExternalConnectionString ||
		after.PSQLCommand != before.PSQLCommand || after.ExternalCertificate != before.ExternalCertificate {
		t.Errorf("connection info changed across the operator's pass:\n before %+v\n after  %+v", before, after)
	}

	setHosts("", "", 1)
	rec := serveREST(svc, http.MethodGet, "/v1/postgres/flip-db/connection-info", "")
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "this installation has no external endpoint for Postgres") ||
		strings.Contains(rec.Body.String(), "BEX_") || strings.Contains(rec.Body.String(), "s3cret") {
		t.Fatalf("no database domain: connection info = %d %s, want a 503 naming no setting and no password", rec.Code, rec.Body.String())
	}
}

// seedReplicaDatabase seeds a Ready Database with one read replica, fully
// reconciled hosts, and its CNPG-style "<name>-app" Secret.
func seedReplicaDatabase(t *testing.T, public bool, reserved, external, poolerExternal, replicaExternal, replicaPoolerExternal string) (*Service, client.Client) {
	t.Helper()
	const name = "replica-db"
	dbn := appv1alpha1.DefaultPostgresDatabaseName(name)
	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
		Spec: appv1alpha1.DatabaseSpec{Plan: "free", Public: public, Pooler: true,
			ReadReplicas: []appv1alpha1.DatabaseReadReplica{{Name: "reader"}}},
		Status: appv1alpha1.DatabaseStatus{
			Phase: appv1alpha1.DBPhaseReady, Host: name + "-rw.default.svc", Port: 5432, SecretName: name + "-app",
			ReservedExternalHost: reserved, ExternalHost: external, PoolerExternalHost: poolerExternal,
			ReadReplicaStatuses: []appv1alpha1.DatabaseReadReplicaStatus{{
				Name: "reader", InternalHost: name + "-ro-reader.default.svc",
				ExternalHost: replicaExternal, PoolerHost: name + "-ropool-reader.default.svc",
				PoolerExternalHost: replicaPoolerExternal,
			}},
		},
	}
	sec := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: name + "-app", Namespace: "default"},
		Data: map[string][]byte{
			"username": []byte(dbn + "_user"),
			"password": []byte("s3cret"),
			"dbname":   []byte(dbn),
			"uri":      []byte("postgresql://" + dbn + "_user:s3cret@" + name + "-rw.default:5432/" + dbn),
		},
	}
	svc, cl := newService(db, sec)
	seedDatabaseCA(t, cl, name)
	return svc, cl
}

// readReplicaHosts returns the read's replica hosts on REST and GraphQL: the
// dashboard's Database query selects readReplicas { connectionInfo {
// externalHost } } from the same view, so the two must agree.
func readReplicaHosts(t *testing.T, svc *Service, stage string) (view PostgresView, gqlExt, gqlPoolExt string) {
	t.Helper()
	if err := json.Unmarshal(serveREST(svc, http.MethodGet, "/v1/postgres/replica-db", "").Body.Bytes(), &view); err != nil {
		t.Fatalf("%s: read: %v", stage, err)
	}
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	res := graphql.Do(graphql.Params{Schema: schema, Context: ctxAs("user-a"),
		RequestString: `{ database(id: "replica-db") { externalHost readReplicas { name connectionInfo { internalHost externalHost externalPoolHost } } } }`})
	if len(res.Errors) > 0 {
		t.Fatalf("%s: GraphQL errors: %v", stage, res.Errors)
	}
	gqlDB, _ := res.Data.(map[string]any)["database"].(map[string]any)
	if gqlDB["externalHost"] != view.ExternalHost {
		t.Errorf("%s: GraphQL externalHost = %v, REST = %q", stage, gqlDB["externalHost"], view.ExternalHost)
	}
	reps, _ := gqlDB["readReplicas"].([]any)
	if len(reps) != 1 {
		t.Fatalf("%s: GraphQL readReplicas = %v, want one replica", stage, gqlDB["readReplicas"])
	}
	ci, _ := reps[0].(map[string]any)["connectionInfo"].(map[string]any)
	gqlExt, _ = ci["externalHost"].(string)
	gqlPoolExt, _ = ci["externalPoolHost"].(string)
	return view, gqlExt, gqlPoolExt
}

// w32/126 follow-up: the public→private flip writes spec.public at once while
// the operator clears status hosts on its next pass. pgView gates the primary
// host on the spec and connection info gates replica strings on it, but the
// read copied replica external hosts raw from status — so a turned-private
// database named stale routed replica hosts (REST, GraphQL, MCP, dashboard)
// while its primary read "" and its connection info omitted them.
func TestTurnedPrivateReadOmitsStaleReplicaExternalHosts(t *testing.T) {
	const reserved, external, pooler = "replica-db.db.bex.co", "replica-db.db.bex.co", "replica-db-pool.db.bex.co"
	const repExt, repPoolExt = "replica-db-ro-reader.db.bex.co", "replica-db-ropool-reader.db.bex.co"
	svc, cl := seedReplicaDatabase(t, true, reserved, external, pooler, repExt, repPoolExt)
	ctx := context.Background()

	// Public and reconciled: the read names the replica's routed hosts, and
	// connection info serves its strings.
	view, gqlExt, gqlPoolExt := readReplicaHosts(t, svc, "public reconciled")
	if len(view.ReadReplicas) != 1 || view.ReadReplicas[0].ConnectionInfo == nil {
		t.Fatalf("public reconciled: read replicas = %+v, want one with hosts", view.ReadReplicas)
	}
	if got := view.ReadReplicas[0].ConnectionInfo; got.ExternalHost != repExt || got.ExternalPoolHost != repPoolExt {
		t.Errorf("public reconciled: REST replica hosts = %+v, want %q and %q", got, repExt, repPoolExt)
	}
	if gqlExt != repExt || gqlPoolExt != repPoolExt {
		t.Errorf("public reconciled: GraphQL replica hosts = %q %q, want %q and %q", gqlExt, gqlPoolExt, repExt, repPoolExt)
	}
	var ci PostgresConnectionInfo
	if rec := serveREST(svc, http.MethodGet, "/v1/postgres/replica-db/connection-info", ""); rec.Code != http.StatusOK {
		t.Fatalf("public reconciled: connection info => %d: %s", rec.Code, rec.Body.String())
	} else if err := json.Unmarshal(rec.Body.Bytes(), &ci); err != nil {
		t.Fatal(err)
	}
	if len(ci.ReadReplicaConnectionStrings) != 1 || ci.ReadReplicaConnectionStrings[0].ExternalConnectionString == "" {
		t.Errorf("public reconciled: replica connection strings = %+v, want an external string", ci.ReadReplicaConnectionStrings)
	}

	// The flip writes the spec; the operator's pass has not run, so status
	// still carries every routed host.
	var db appv1alpha1.Database
	if err := cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: "replica-db"}, &db); err != nil {
		t.Fatal(err)
	}
	db.Spec.Public = false
	if err := cl.Update(ctx, &db); err != nil {
		t.Fatal(err)
	}

	// The read must gate the replica's routed hosts on the spec, exactly like
	// the primary host and connection info do: internal hosts stay.
	view, gqlExt, gqlPoolExt = readReplicaHosts(t, svc, "turned private")
	if view.ExternalHost != "" {
		t.Errorf("turned private: primary externalHost = %q, want empty", view.ExternalHost)
	}
	if len(view.ReadReplicas) != 1 || view.ReadReplicas[0].ConnectionInfo == nil {
		t.Fatalf("turned private: read replicas = %+v, want one with internal hosts", view.ReadReplicas)
	}
	if got := view.ReadReplicas[0].ConnectionInfo; got.ExternalHost != "" || got.ExternalPoolHost != "" {
		t.Errorf("turned private: REST replica external hosts = %+v, want empty", got)
	}
	if got := view.ReadReplicas[0].ConnectionInfo; got.InternalHost == "" || got.InternalPoolHost == "" {
		t.Errorf("turned private: REST replica internal hosts = %+v, want them kept", got)
	}
	if gqlExt != "" || gqlPoolExt != "" {
		t.Errorf("turned private: GraphQL replica external hosts = %q %q, want empty", gqlExt, gqlPoolExt)
	}
	// Fresh struct: unmarshaling into the stage above's value would reuse its
	// slice backing array and keep external strings the fresh body omits.
	var turned PostgresConnectionInfo
	rawCI := serveREST(svc, http.MethodGet, "/v1/postgres/replica-db/connection-info", "")
	if rawCI.Code != http.StatusOK {
		t.Fatalf("turned private: connection info => %d: %s", rawCI.Code, rawCI.Body.String())
	}
	if err := json.Unmarshal(rawCI.Body.Bytes(), &turned); err != nil {
		t.Fatal(err)
	}
	for _, rc := range turned.ReadReplicaConnectionStrings {
		if rc.ExternalConnectionString != "" || rc.ExternalConnectionPoolString != "" {
			t.Errorf("turned private: replica %s external strings = %+v, want omitted", rc.Name, rc)
		}
	}

	// The operator's pass clears the stale status: the read must not move.
	db.Status.ExternalHost, db.Status.PoolerExternalHost = "", ""
	db.Status.ReadReplicaStatuses[0].ExternalHost, db.Status.ReadReplicaStatuses[0].PoolerExternalHost = "", ""
	if err := cl.Update(ctx, &db); err != nil {
		t.Fatal(err)
	}
	view, gqlExt, gqlPoolExt = readReplicaHosts(t, svc, "operator passed")
	if got := view.ReadReplicas[0].ConnectionInfo; got.ExternalHost != "" || got.ExternalPoolHost != "" || gqlExt != "" || gqlPoolExt != "" {
		t.Errorf("operator passed: replica external hosts moved: REST %+v GraphQL %q %q", got, gqlExt, gqlPoolExt)
	}
}
