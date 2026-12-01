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
