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
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func boolPtr(v bool) *bool { return &v }

func newReplicaTestService(t *testing.T, objs ...*appv1alpha1.Database) (*Service, string, string) {
	t.Helper()
	svc, cl := newService()
	svc.Workspace = fakeWorkspace{"user-a": "tea-a", "user-b": "tea-b"}
	svc.Owners = fixedOwnerResolver{
		"tea-a": resourcemeta.Owner{ID: "tea-a", Name: "Acme", Email: "a@acme.test", Type: "team"},
		"tea-b": resourcemeta.Owner{ID: "tea-b", Name: "Beta", Email: "b@beta.test", Type: "team"},
	}
	svc.Metadata = resourcemeta.Config{DashboardBaseURL: "https://dashboard.bex.co"}
	now := metav1.NewTime(time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC))
	primaryID := id.New(id.Postgres)
	if len(objs) == 0 {
		db := &appv1alpha1.Database{
			ObjectMeta: metav1.ObjectMeta{
				Name:              primaryID,
				Namespace:         "default",
				CreationTimestamp: now,
				Labels: map[string]string{
					core.LabelTenant:      "tea-a",
					core.LabelEnvironment: "env-a0000000000000000001",
				},
			},
			Spec: appv1alpha1.DatabaseSpec{
				Name:             "orders",
				Plan:             "basic-1gb",
				Version:          "18",
				StorageGB:        10,
				HighAvailability: true,
				Pooler:           true,
				Public:           true,
				IPAllowList:      []appv1alpha1.IPAllowEntry{{CIDR: "0.0.0.0/0", Description: "everywhere"}},
				ReadReplicas: []appv1alpha1.DatabaseReadReplica{
					{Name: "east"},
					{Name: "west"},
				},
			},
			Status: appv1alpha1.DatabaseStatus{
				Phase:                   appv1alpha1.DBPhaseReady,
				Provisioned:             true,
				CurrentVersion:          "18",
				CurrentMinorVersion:     "7",
				AllocatedStorageGB:      10,
				Host:                    primaryID + "-a",
				ExternalHost:            primaryID + ".db.bex.co",
				ReservedExternalHost:    primaryID + ".db.bex.co",
				PoolerHost:              primaryID + "-pooler.default.svc",
				PoolerExternalHost:      primaryID + "-pool.db.bex.co",
				BackupsEnabled:          true,
				HighAvailabilityEnabled: true,
				Conditions: []metav1.Condition{
					{Type: appv1alpha1.ConditionReady, Status: metav1.ConditionTrue, Reason: "Provisioned"},
				},
				ReadReplicaStatuses: []appv1alpha1.DatabaseReadReplicaStatus{
					{
						Name:               "east",
						InternalHost:       primaryID + "-ro-east.default.svc",
						ExternalHost:       primaryID + "-ro-east.db.bex.co",
						PoolerHost:         primaryID + "-rp-east.default.svc",
						PoolerExternalHost: primaryID + "-rp-east.db.bex.co",
						Syncing:            boolPtr(true),
					},
					{
						Name:               "west",
						InternalHost:       primaryID + "-ro-west.default.svc",
						ExternalHost:       primaryID + "-ro-west.db.bex.co",
						PoolerHost:         primaryID + "-rp-west.default.svc",
						PoolerExternalHost: primaryID + "-rp-west.db.bex.co",
						Syncing:            boolPtr(false),
						SyncStoppedAt:      "2026-12-12T10:02:00Z",
					},
				},
			},
		}
		resourcemeta.Touch(db, time.Date(2026, 12, 12, 10, 5, 0, 0, time.UTC))
		objs = []*appv1alpha1.Database{db}
	} else {
		primaryID = objs[0].Name
	}
	for _, db := range objs {
		if err := cl.Create(context.Background(), db); err != nil {
			t.Fatal(err)
		}
	}
	return svc, primaryID, core.ReadReplicaID(primaryID, "east")
}

func TestReadReplicasAddressableAcrossRESTGraphQLAndMCP(t *testing.T) {
	svc, primaryID, eastID := newReplicaTestService(t)
	westID := core.ReadReplicaID(primaryID, "west")

	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	restGet := func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, path, nil).WithContext(ctxAs("user-a"))
		mux.ServeHTTP(rec, req)
		return rec
	}

	// Default (omitted) and includeReplicas=true return primary + both replicas.
	for _, path := range []string{"/v1/postgres", "/v1/postgres?includeReplicas=true"} {
		rec := restGet(path)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s = %d %s", path, rec.Code, rec.Body)
		}
		var rows []struct {
			Postgres map[string]any `json:"postgres"`
			Cursor   string         `json:"cursor"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &rows); err != nil {
			t.Fatalf("GET %s unmarshal: %v", path, err)
		}
		if len(rows) != 3 {
			t.Fatalf("GET %s len = %d, want 3 (1 primary + 2 replicas): %s", path, len(rows), rec.Body)
		}
		byID := map[string]map[string]any{}
		for _, r := range rows {
			idVal, _ := r.Postgres["id"].(string)
			byID[idVal] = r.Postgres
			if r.Cursor != idVal {
				t.Errorf("GET %s cursor = %q, want %q", path, r.Cursor, idVal)
			}
		}
		if got := byID[primaryID]; got["role"] != "primary" || got["primaryPostgresID"] != nil || got["highAvailabilityEnabled"] != true ||
			got["minorVersion"] != "18.7" || got["dashboardUrl"] != "https://dashboard.bex.co/d/"+primaryID {
			t.Errorf("GET %s primary row = %v", path, got)
		}
		east := byID[eastID]
		if east["role"] != "replica" || east["name"] != "east" || east["primaryPostgresID"] != primaryID ||
			east["highAvailabilityEnabled"] != false || east["status"] != "available" ||
			east["plan"] != "basic_1gb" || east["connectionPool"] != "pgbouncer" || east["minorVersion"] != "18.7" ||
			east["dashboardUrl"] != "https://dashboard.bex.co/d/"+eastID {
			t.Errorf("GET %s east replica row = %v", path, east)
		}
		if rr, ok := east["readReplicas"].([]any); !ok || len(rr) != 0 {
			t.Errorf("GET %s east readReplicas = %#v, want []", path, east["readReplicas"])
		}
		west := byID[westID]
		if west["role"] != "replica" || west["status"] != "unavailable" || west["statusReasonCode"] != reasonCodeReadReplicaStale {
			t.Errorf("GET %s west stale replica row = %v", path, west)
		}
	}

	// includeReplicas=false returns primaries only.
	rec := restGet("/v1/postgres?includeReplicas=false")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET includeReplicas=false = %d %s", rec.Code, rec.Body)
	}
	var primaryOnly []struct {
		Postgres map[string]any `json:"postgres"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &primaryOnly); err != nil {
		t.Fatal(err)
	}
	if len(primaryOnly) != 1 || primaryOnly[0].Postgres["id"] != primaryID {
		t.Fatalf("GET includeReplicas=false = %+v, want only primary %s", primaryOnly, primaryID)
	}

	// includeReplicas reads as Render's list reads it (w6/401): the last
	// comma-separated piece, a blank one as none sent, strconv.ParseBool's
	// spellings. One that does not convert is Render's 400, input not echoed.
	for query, want := range map[string]int{
		"includeReplicas=":                           3,
		"includeReplicas=1":                          3,
		"includeReplicas=TRUE":                       3,
		"includeReplicas=false,":                     3,
		"includeReplicas=F":                          1,
		"includeReplicas=0":                          1,
		"includeReplicas=true,false":                 1,
		"includeReplicas=true&includeReplicas=false": 1,
		"includeReplicas=maybe,false":                1,
	} {
		rec := restGet("/v1/postgres?" + query)
		var rows []json.RawMessage
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &rows) != nil || len(rows) != want {
			t.Errorf("GET /v1/postgres?%s = %d %s, want %d rows", query, rec.Code, rec.Body, want)
		}
	}
	for _, bad := range []string{"includeReplicas=yes", "includeReplicas=%20true", "includeReplicas=false,maybe", "includeReplicas=false&includeReplicas=maybe"} {
		badRec := restGet("/v1/postgres?" + bad)
		if badRec.Code != http.StatusBadRequest || !strings.Contains(badRec.Body.String(), `"message":"could not parse filter parameters: schema: error converting value for \"includeReplicas\""`) {
			t.Errorf("GET /v1/postgres?%s = %d %s, want Render's 400", bad, badRec.Code, badRec.Body)
		}
	}

	// GET /v1/postgres/{replicaId} returns the replica detail.
	getRec := restGet("/v1/postgres/" + eastID)
	if getRec.Code != http.StatusOK {
		t.Fatalf("GET /v1/postgres/%s = %d %s", eastID, getRec.Code, getRec.Body)
	}
	var detail map[string]any
	if err := json.Unmarshal(getRec.Body.Bytes(), &detail); err != nil {
		t.Fatal(err)
	}
	// A replica's dashboardUrl is its own page, as Render opens a replica at
	// /d/<its id> (w6/m1158).
	if detail["id"] != eastID || detail["role"] != "replica" || detail["primaryPostgresID"] != primaryID || detail["highAvailabilityEnabled"] != false ||
		detail["dashboardUrl"] != "https://dashboard.bex.co/d/"+eastID {
		t.Errorf("GET replica detail = %v", detail)
	}

	// Nonexistent replica on valid primary returns 404; nonexistent primary returns 404.
	for _, missing := range []string{core.ReadReplicaID(primaryID, "ghost"), core.ReadReplicaID(id.New(id.Postgres), "east")} {
		if r := restGet("/v1/postgres/" + missing); r.Code != http.StatusNotFound {
			t.Errorf("GET /v1/postgres/%s = %d, want 404", missing, r.Code)
		}
	}

	// Cross-workspace caller cannot read the replica: explicit workspace
	// scope returns 404 (ErrNotInNamedWorkspace), and unscoped typed-id lookup
	// returns the same 403 as the primary for both existing and nonexistent
	// replica names (no replica-name existence oracle).
	for _, idToCheck := range []string{eastID, core.ReadReplicaID(primaryID, "ghost")} {
		crossRec := httptest.NewRecorder()
		mux.ServeHTTP(crossRec, httptest.NewRequest(http.MethodGet, "/v1/postgres/"+idToCheck, nil).WithContext(ctxAs("user-b")))
		if crossRec.Code != http.StatusForbidden {
			t.Errorf("unscoped cross-workspace GET %s = %d %s, want 403", idToCheck, crossRec.Code, crossRec.Body)
		}
		scopedRec := httptest.NewRecorder()
		mux.ServeHTTP(scopedRec, httptest.NewRequest(http.MethodGet, "/v1/postgres/"+idToCheck, nil).WithContext(core.WithWorkspace(ctxAs("user-b"), "tea-b")))
		if scopedRec.Code != http.StatusNotFound {
			t.Errorf("workspace-scoped cross-workspace GET %s = %d %s, want 404", idToCheck, scopedRec.Code, scopedRec.Body)
		}
	}

	// GraphQL databases defaults includeReplicas to false; includeReplicas: true adds replicas; database(id: replicaId) resolves.
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	doGQL := func(query string) map[string]any {
		t.Helper()
		res := graphql.Do(graphql.Params{Schema: schema, RequestString: query, Context: ctxAs("user-a")})
		if len(res.Errors) > 0 {
			t.Fatalf("GraphQL %s errors: %v", query, res.Errors)
		}
		return res.Data.(map[string]any)
	}
	defList := doGQL(`{ databases { id role primaryPostgresID } }`)["databases"].([]any)
	if len(defList) != 1 || defList[0].(map[string]any)["id"] != primaryID || defList[0].(map[string]any)["primaryPostgresID"] != nil {
		t.Fatalf("GraphQL default databases = %#v, want primary only", defList)
	}
	withReplicas := doGQL(`{ databases(includeReplicas: true) { id name role primaryPostgresID highAvailabilityEnabled } }`)["databases"].([]any)
	if len(withReplicas) != 3 {
		t.Fatalf("GraphQL databases(includeReplicas: true) len = %d, want 3: %#v", len(withReplicas), withReplicas)
	}
	oneReplica := doGQL(fmt.Sprintf(`{ database(id: %q) { id name role primaryPostgresID status highAvailabilityEnabled dashboardUrl } }`, eastID))["database"].(map[string]any)
	if oneReplica["id"] != eastID || oneReplica["role"] != "replica" || oneReplica["primaryPostgresID"] != primaryID || oneReplica["status"] != "available" ||
		oneReplica["dashboardUrl"] != "https://dashboard.bex.co/d/"+eastID {
		t.Errorf("GraphQL database(replicaId) = %#v", oneReplica)
	}

	// MCP list_postgres_instances includes replicas and get_postgres resolves replica ID, conforming to Render MCP result schema.
	mcpCall := pgMCPCall(t, svc)
	listRes := mcpCall("list_postgres_instances", nil)
	rendertest.AssertRenderMCPResult(t, "list_postgres_instances", listRes)
	var mcpList []map[string]any
	rendertest.DecodeMCPText(t, listRes, &mcpList)
	if len(mcpList) != 3 {
		t.Fatalf("MCP list_postgres_instances len = %d, want 3: %#v", len(mcpList), mcpList)
	}
	getRes := mcpCall("get_postgres", map[string]any{"postgresId": eastID})
	rendertest.AssertRenderMCPResult(t, "get_postgres", getRes)
	var mcpGet map[string]any
	rendertest.DecodeMCPText(t, getRes, &mcpGet)
	if mcpGet["id"] != eastID || mcpGet["role"] != "replica" || mcpGet["primaryPostgresID"] != primaryID || mcpGet["dashboardUrl"] != "https://dashboard.bex.co/d/"+eastID {
		t.Errorf("MCP get_postgres(replicaId) = %#v", mcpGet)
	}
}

func TestReplicaStatusDerivation(t *testing.T) {
	primaryID := id.New(id.Postgres)
	baseDB := func() *appv1alpha1.Database {
		return &appv1alpha1.Database{
			ObjectMeta: metav1.ObjectMeta{Name: primaryID, Namespace: "default"},
			Spec: appv1alpha1.DatabaseSpec{
				Name:         "orders",
				Plan:         "basic-1gb",
				Version:      "18",
				StorageGB:    10,
				ReadReplicas: []appv1alpha1.DatabaseReadReplica{{Name: "east"}},
			},
			Status: appv1alpha1.DatabaseStatus{
				Phase:          appv1alpha1.DBPhaseReady,
				Provisioned:    true,
				CurrentVersion: "18",
				Conditions:     []metav1.Condition{{Type: appv1alpha1.ConditionReady, Status: metav1.ConditionTrue}},
				ReadReplicaStatuses: []appv1alpha1.DatabaseReadReplicaStatus{
					{Name: "east", InternalHost: primaryID + "-ro-east.default.svc", Syncing: boolPtr(true)},
				},
			},
		}
	}

	for _, tc := range []struct {
		name       string
		mutate     func(*appv1alpha1.Database)
		wantStatus string
		wantCode   string
	}{
		{"available syncing", func(*appv1alpha1.Database) {}, "available", ""},
		{"creating before status host", func(d *appv1alpha1.Database) { d.Status.ReadReplicaStatuses = nil }, "creating", ""},
		{"stale replica unavailable", func(d *appv1alpha1.Database) { d.Status.ReadReplicaStatuses[0].Syncing = boolPtr(false) }, "unavailable", reasonCodeReadReplicaStale},
		{"suspended primary", func(d *appv1alpha1.Database) { d.Spec.Suspended = true }, "suspended", ""},
		{"upgrading primary", func(d *appv1alpha1.Database) { d.Status.Phase = appv1alpha1.DBPhaseUpgrading }, "updating_instance", ""},
		{"failed primary", func(d *appv1alpha1.Database) { d.Status.Phase = appv1alpha1.DBPhaseFailed }, "unavailable", ""},
		{"restarting primary", func(d *appv1alpha1.Database) { d.Generation = 2; d.Status.Conditions[0].ObservedGeneration = 1 }, "config_restart", ""},
		{"deleting primary", func(d *appv1alpha1.Database) { now := metav1.Now(); d.DeletionTimestamp = &now }, "deleting", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := baseDB()
			tc.mutate(d)
			got := replicaViewFrom(d, pgView(d), appv1alpha1.DatabaseReadReplica{Name: "east"})
			if got.Status != tc.wantStatus || got.StatusReasonCode != tc.wantCode {
				t.Errorf("status=%q code=%q, want %q / %q", got.Status, got.StatusReasonCode, tc.wantStatus, tc.wantCode)
			}
		})
	}
}

func TestGetPostgresReplicaAuthzDeniedBeforeReplicaLookup(t *testing.T) {
	svc, primaryID, eastID := newReplicaTestService(t)
	svc.Authz = &denyAllAuthz{}
	_, err := svc.GetPostgres(ctxAs("user-a"), eastID)
	if !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("denied member GetPostgres(replica) = %v, want ErrForbidden", err)
	}
	_, err = svc.GetPostgres(ctxAs("user-a"), core.ReadReplicaID(primaryID, "nonexistent"))
	if !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("denied member GetPostgres(nonexistent replica) = %v, want ErrForbidden before existence check", err)
	}
}

type denyAllAuthz struct{}

func (*denyAllAuthz) Check(context.Context, string, string, string) (bool, error) {
	return false, nil
}

func seedReplicaSecrets(t *testing.T, svc *Service, primaryID string) {
	t.Helper()
	ctx := context.Background()
	appSecret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: primaryID + "-app", Namespace: "default"},
		Data: map[string][]byte{
			"username": []byte("orders_user"),
			"password": []byte("s3cretpw"),
			"dbname":   []byte("orders_db"),
			"uri":      []byte("postgresql://orders_user:s3cretpw@" + primaryID + "-rw.default:5432/orders_db"),
		},
	}
	if err := svc.Client.Create(ctx, appSecret); err != nil {
		t.Fatal(err)
	}
}

func TestReplicaConnectionInfoPublicPrivateAndGates(t *testing.T) {
	svc, primaryID, eastID := newReplicaTestService(t)
	seedReplicaSecrets(t, svc, primaryID)
	// Mark external certificate publicly trusted for clean Render-shaped external URLs.
	var db appv1alpha1.Database
	if err := svc.Client.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: primaryID}, &db); err != nil {
		t.Fatal(err)
	}
	db.Status.ExternalCertificate = appv1alpha1.DBExternalCertificatePubliclyTrusted
	if err := svc.Client.Update(context.Background(), &db); err != nil {
		t.Fatal(err)
	}
	sink := &webhookAuditSink{}
	svc.Audit = sink

	// REST GET /v1/postgres/{replicaId}/connection-info
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/postgres/"+eastID+"/connection-info", nil).WithContext(ctxAs("user-a")))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET replica connection-info = %d %s", rec.Code, rec.Body)
	}
	var ci PostgresConnectionInfo
	if err := json.Unmarshal(rec.Body.Bytes(), &ci); err != nil {
		t.Fatal(err)
	}
	wantInternal := "postgresql://orders_user:s3cretpw@" + primaryID + "-ro-east.default.svc:5432/orders_db"
	wantExternal := "postgresql://orders_user:s3cretpw@" + primaryID + "-ro-east.db.bex.co:5432/orders_db"
	wantPoolInt := "postgresql://orders_user:s3cretpw@" + primaryID + "-rp-east.default.svc:6432/orders_db"
	wantPoolExt := "postgresql://orders_user:s3cretpw@" + primaryID + "-rp-east.db.bex.co:5432/orders_db"
	wantPsql := "PGPASSWORD=s3cretpw psql -h " + primaryID + "-ro-east.db.bex.co -p 5432 -U orders_user orders_db"
	if ci.Password != "s3cretpw" || ci.InternalConnectionString != wantInternal ||
		ci.ExternalConnectionString != wantExternal || ci.InternalConnectionPoolString != wantPoolInt ||
		ci.ExternalConnectionPoolString != wantPoolExt || ci.PSQLCommand != wantPsql ||
		ci.ServerCACertificate != "" || len(ci.ReadReplicaConnectionStrings) != 0 {
		t.Fatalf("replica connection-info = %+v", ci)
	}
	if len(sink.events) == 0 || sink.events[len(sink.events)-1].Verb != core.AuditVerbViewConnectionInfo {
		t.Errorf("audit events = %+v, want %s", sink.events, core.AuditVerbViewConnectionInfo)
	}

	// GraphQL databaseConnectionInfo(id: replicaId) matches REST.
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	gqlRes := graphql.Do(graphql.Params{
		Schema:        schema,
		RequestString: fmt.Sprintf(`{ databaseConnectionInfo(id: %q) { password internalConnectionString externalConnectionString internalConnectionPoolString externalConnectionPoolString psqlCommand } }`, eastID),
		Context:       ctxAs("user-a"),
	})
	if len(gqlRes.Errors) > 0 {
		t.Fatalf("GraphQL databaseConnectionInfo(replicaId) errors: %v", gqlRes.Errors)
	}
	gqlCI := gqlRes.Data.(map[string]any)["databaseConnectionInfo"].(map[string]any)
	if gqlCI["internalConnectionString"] != wantInternal || gqlCI["externalConnectionString"] != wantExternal ||
		gqlCI["internalConnectionPoolString"] != wantPoolInt || gqlCI["externalConnectionPoolString"] != wantPoolExt ||
		gqlCI["psqlCommand"] != wantPsql {
		t.Errorf("GraphQL replica connection-info = %#v", gqlCI)
	}

	// Private database: external strings stay empty and psqlCommand uses internal host.
	db.Spec.Public = false
	if err := svc.Client.Update(context.Background(), &db); err != nil {
		t.Fatal(err)
	}
	privCI, err := svc.PostgresConnectionInfo(ctxAs("user-a"), eastID)
	if err != nil {
		t.Fatalf("private replica connection-info: %v", err)
	}
	if privCI.InternalConnectionString != wantInternal || privCI.ExternalConnectionString != "" ||
		privCI.InternalConnectionPoolString != wantPoolInt || privCI.ExternalConnectionPoolString != "" ||
		privCI.PSQLCommand != "PGPASSWORD=s3cretpw psql -h "+primaryID+"-ro-east.default.svc -U orders_user orders_db" {
		t.Errorf("private replica connection-info = %+v", privCI)
	}

	// Unprovisioned replica (missing status) returns 503 unavailable.
	db.Status.ReadReplicaStatuses = nil
	if err := svc.Client.Update(context.Background(), &db); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.PostgresConnectionInfo(ctxAs("user-a"), eastID); !errors.Is(err, core.ErrUnavailable) {
		t.Errorf("unprovisioned replica connection-info err = %v, want ErrUnavailable", err)
	}

	// Protected-environment non-Admin is refused 403.
	svc.Protection = &fakeProtectionStore{statuses: map[string]string{"env-a0000000000000000001": core.ProtectedStatusProtected}}
	svc.Authz = &relationAuthz{allow: map[string]bool{core.RelCanViewSensitive: true}}
	if _, err := svc.PostgresConnectionInfo(ctxAs("user-a"), eastID); !errors.Is(err, core.ErrForbidden) {
		t.Errorf("protected non-admin replica connection-info err = %v, want ErrForbidden", err)
	}
}

func TestReplicaRestartTouchesOnlyTargetReplicaAcrossSurfaces(t *testing.T) {
	svc, primaryID, eastID := newReplicaTestService(t)
	westID := core.ReadReplicaID(primaryID, "west")
	t1 := time.Date(2026, 12, 12, 11, 0, 0, 0, time.UTC)
	t2 := t1.Add(time.Minute)
	t3 := t2.Add(time.Minute)
	now := t1
	svc.Clock = func() time.Time { return now }
	sink := &webhookAuditSink{}
	svc.Audit = sink

	// REST POST /v1/postgres/{replicaId}/restart -> 202 bodiless, stamps only east.
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/postgres/"+eastID+"/restart", nil).WithContext(ctxAs("user-a")))
	if rec.Code != http.StatusAccepted || rec.Body.Len() != 0 {
		t.Fatalf("POST replica restart = %d %q, want 202 empty", rec.Code, rec.Body.String())
	}
	var db appv1alpha1.Database
	if err := svc.Client.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: primaryID}, &db); err != nil {
		t.Fatal(err)
	}
	if db.Spec.RestartedAt != "" {
		t.Errorf("primary spec.restartedAt = %q, want empty", db.Spec.RestartedAt)
	}
	if db.Spec.ReadReplicas[0].RestartedAt != t1.Format(time.RFC3339) || db.Spec.ReadReplicas[1].RestartedAt != "" {
		t.Errorf("replicas after REST east restart = %+v", db.Spec.ReadReplicas)
	}
	if db.Annotations[annotationRestartFreeGeneration] == "" {
		t.Errorf("expected primary generation to be marked restart-free on replica-only restart")
	}

	// GraphQL restartDatabase(id: replicaId) returns replica view and stamps only west.
	now = t2
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	gqlRes := graphql.Do(graphql.Params{
		Schema:        schema,
		RequestString: fmt.Sprintf(`mutation { restartDatabase(id: %q) { id role primaryPostgresID } }`, westID),
		Context:       ctxAs("user-a"),
	})
	if len(gqlRes.Errors) > 0 {
		t.Fatalf("GraphQL restartDatabase(west) errors: %v", gqlRes.Errors)
	}
	gqlRow := gqlRes.Data.(map[string]any)["restartDatabase"].(map[string]any)
	if gqlRow["id"] != westID || gqlRow["role"] != "replica" || gqlRow["primaryPostgresID"] != primaryID {
		t.Errorf("GraphQL restartDatabase(west) = %#v", gqlRow)
	}
	if err := svc.Client.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: primaryID}, &db); err != nil {
		t.Fatal(err)
	}
	if db.Spec.RestartedAt != "" || db.Spec.ReadReplicas[0].RestartedAt != t1.Format(time.RFC3339) || db.Spec.ReadReplicas[1].RestartedAt != t2.Format(time.RFC3339) {
		t.Errorf("replicas after GraphQL west restart = %+v (primary=%q)", db.Spec.ReadReplicas, db.Spec.RestartedAt)
	}

	// MCP restart_postgres(postgresId: replicaId) stamps only east and returns replica view.
	now = t3
	mcpCall := pgMCPCall(t, svc)
	var mcpRestart map[string]any
	rendertest.DecodeMCPText(t, mcpCall("restart_postgres", map[string]any{"postgresId": eastID}), &mcpRestart)
	if mcpRestart["id"] != eastID || mcpRestart["role"] != "replica" || mcpRestart["primaryPostgresID"] != primaryID {
		t.Errorf("MCP restart_postgres(east) = %#v", mcpRestart)
	}
	if err := svc.Client.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: primaryID}, &db); err != nil {
		t.Fatal(err)
	}
	if db.Spec.ReadReplicas[0].RestartedAt != t3.Format(time.RFC3339) || db.Spec.ReadReplicas[1].RestartedAt != t2.Format(time.RFC3339) {
		t.Errorf("replicas after MCP east restart = %+v", db.Spec.ReadReplicas)
	}

	// Suspended primary refuses replica restart with 409 and records no allowed restart audit.
	db.Spec.Suspended = true
	if err := svc.Client.Update(context.Background(), &db); err != nil {
		t.Fatal(err)
	}
	beforeAudits := len(sink.events)
	if _, err := svc.Restart(ctxAs("user-a"), eastID); !errors.Is(err, core.ErrConflict) {
		t.Errorf("suspended replica restart err = %v, want ErrConflict", err)
	}
	if len(sink.events) != beforeAudits {
		t.Errorf("suspended replica restart emitted audit events: %+v", sink.events[beforeAudits:])
	}
}

// replicaCall is one Service verb called with the id of a Postgres or of one
// of its read replicas.
type replicaCall struct {
	name string
	call func(context.Context, string) error
}

// primaryOnlyReplicaCalls is every write only a primary takes, by verb.
// TestEveryPostgresVerbClassifiesReplicaIDs fails for one that is missing.
func primaryOnlyReplicaCalls(svc *Service) []replicaCall {
	// A replica's name is the one field a PATCH changes on it (w6/m1160):
	// any other field, alone or beside a name, is the primary's.
	newName, plan := "renamed", "basic-4gb"

	return []replicaCall{
		{"UpdatePostgres", func(ctx context.Context, target string) error {
			_, err := svc.UpdatePostgres(ctx, target, PostgresPatch{Plan: &plan})
			return err
		}},
		{"UpdatePostgresDryRun", func(ctx context.Context, target string) error {
			_, err := svc.UpdatePostgresDryRun(ctx, target, PostgresPatch{Name: &newName, Plan: &plan})
			return err
		}},
		{"SetPlan", func(ctx context.Context, target string) error {
			_, err := svc.SetPlan(ctx, target, "basic-4gb")
			return err
		}},
		{"SetPlanDryRun", func(ctx context.Context, target string) error {
			_, err := svc.SetPlanDryRun(ctx, target, "basic-4gb")
			return err
		}},
		{"SetIPAllowList", func(ctx context.Context, target string) error {
			_, err := svc.SetIPAllowList(ctx, target, nil)
			return err
		}},
		{"SetVersion", func(ctx context.Context, target string) error {
			_, err := svc.SetVersion(ctx, target, "18")
			return err
		}},
		{"DeletePostgres", func(ctx context.Context, target string) error {
			return svc.DeletePostgres(ctx, target)
		}},
		{"Suspend", func(ctx context.Context, target string) error {
			_, err := svc.Suspend(ctx, target)
			return err
		}},
		{"Resume", func(ctx context.Context, target string) error {
			_, err := svc.Resume(ctx, target)
			return err
		}},
		{"Failover", func(ctx context.Context, target string) error {
			return svc.Failover(ctx, target)
		}},
		{"Recover", func(ctx context.Context, target string) error {
			_, err := svc.Recover(ctx, target, RecoverRequest{Name: "restored"})
			return err
		}},
		{"CreateExport", func(ctx context.Context, target string) error {
			_, err := svc.CreateExport(ctx, target)
			return err
		}},
		{"CreateCredential", func(ctx context.Context, target string) error {
			_, err := svc.CreateCredential(ctx, target, "rot_user")
			return err
		}},
		{"DeleteCredential", func(ctx context.Context, target string) error {
			_, err := svc.DeleteCredential(ctx, target, "orders_user")
			return err
		}},
		{"CreateUser", func(ctx context.Context, target string) error {
			_, err := svc.CreateUser(ctx, target, "extra_user")
			return err
		}},
		{"DeleteUser", func(ctx context.Context, target string) error {
			return svc.DeleteUser(ctx, target, "extra_user")
		}},
		{"AcknowledgeUpgrade", func(ctx context.Context, target string) error {
			_, err := svc.AcknowledgeUpgrade(ctx, target, "run-1")
			return err
		}},
		{"SetLogicalReplication", func(ctx context.Context, target string) error {
			_, err := svc.SetLogicalReplication(ctx, LogicalReplicationRequest{Database: target, Enable: true})
			return err
		}},
		// A read-only console query dials the replica instead
		// (replicaAnswerCalls).
		{"ExecuteQuery", func(ctx context.Context, target string) error {
			_, err := svc.ExecuteQuery(ctx, target, "DELETE FROM t", true)
			return err
		}},
	}
}

func TestPrimaryOnlyMutationsRefuseReplicaIDWithNamed400AfterAuthz(t *testing.T) {
	svc, primaryID, eastID := newReplicaTestService(t)
	sink := &webhookAuditSink{}
	svc.Audit = sink
	ctx := ctxAs("user-a")
	cases := primaryOnlyReplicaCalls(svc)

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			beforeAudits := len(sink.events)
			err := tc.call(ctx, eastID)
			if !errors.Is(err, core.ErrBadRequest) {
				t.Fatalf("%s(replicaId) err = %v, want ErrBadRequest", tc.name, err)
			}
			var coded *core.CodedError
			if !errors.As(err, &coded) || coded.Code != PostgresReplicaPrimaryOnlyCode || coded.Params["primaryPostgresID"] != primaryID {
				t.Errorf("%s(replicaId) coded = %#v, want code %s and primaryPostgresID=%s", tc.name, coded, PostgresReplicaPrimaryOnlyCode, primaryID)
			}
			for _, ev := range sink.events[beforeAudits:] {
				if ev.Outcome == core.AuditAllowed {
					t.Errorf("%s(replicaId) recorded allowed audit event on 400 refusal: %+v", tc.name, ev)
				}
			}

			// Nonexistent replica returns 404, not 400.
			if err := tc.call(ctx, core.ReadReplicaID(primaryID, "missing")); !errors.Is(err, core.ErrNotFound) {
				t.Errorf("%s(missing replica) = %v, want ErrNotFound", tc.name, err)
			}
		})
	}

	// Unauthorized member gets 403 before 400.
	svc.Authz = &denyAllAuthz{}
	for _, tc := range cases {
		if tc.name == "SetLogicalReplication" {
			continue // cluster-internal bearer verb, no user Authz
		}
		if err := tc.call(ctx, eastID); !errors.Is(err, core.ErrForbidden) {
			t.Errorf("unauthorized %s(replicaId) = %v, want ErrForbidden", tc.name, err)
		}
	}
}

type relationAuthz struct {
	allow map[string]bool
}

func (a *relationAuthz) Check(_ context.Context, _, relation, _ string) (bool, error) {
	return a.allow[relation], nil
}

func TestReplicaIDSurvivesPrimaryRenameAndHidesOnPrimaryDelete(t *testing.T) {
	svc, primaryID, eastID := newReplicaTestService(t)
	if err := svc.Client.Create(context.Background(), &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: primaryID + "-app", Namespace: "default"},
		Data: map[string][]byte{
			"username": []byte("orders_user"),
			"password": []byte("s3cretpw"),
			"dbname":   []byte("orders"),
			"uri":      []byte("postgresql://orders_user:s3cretpw@" + primaryID + "-rw.default.svc:5432/orders"),
		},
	}); err != nil {
		t.Fatal(err)
	}
	seedDatabaseCA(t, svc.Client, primaryID)
	ctx := ctxAs("user-a")
	baseNow := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	svc.Clock = func() time.Time { return baseNow }

	// Restart east so it carries a per-replica RestartedAt stamp.
	if _, err := svc.Restart(ctx, eastID); err != nil {
		t.Fatalf("initial replica restart: %v", err)
	}

	// Rename the primary and retain east alongside a newly added replica:
	// replica ID stays <primaryID>-ro-east and preserves east's RestartedAt.
	renamed := "orders-v2"
	retained := []ReadReplicaInput{{Name: "east"}, {Name: "central"}}
	if _, err := svc.UpdatePostgres(ctx, primaryID, PostgresPatch{Name: &renamed, ReadReplicas: &retained}); err != nil {
		t.Fatalf("rename primary + update replicas: %v", err)
	}
	var db appv1alpha1.Database
	if err := svc.Client.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: primaryID}, &db); err != nil {
		t.Fatal(err)
	}
	if db.Spec.ReadReplicas[0].Name != "east" || db.Spec.ReadReplicas[0].RestartedAt != baseNow.Format(time.RFC3339) {
		t.Errorf("east RestartedAt not preserved across PATCH: %+v", db.Spec.ReadReplicas)
	}
	if db.Spec.ReadReplicas[1].Name != "central" || db.Spec.ReadReplicas[1].RestartedAt != "" {
		t.Errorf("new replica central got unexpected RestartedAt: %+v", db.Spec.ReadReplicas[1])
	}

	// Replica ID remains addressable on GET, connection-info, and restart after primary rename.
	got, err := svc.GetPostgres(ctx, eastID)
	if err != nil {
		t.Fatalf("GetPostgres(east) after primary rename: %v", err)
	}
	if got.ID != eastID || got.PrimaryPostgresID != primaryID || got.Role != RoleReplica {
		t.Errorf("GetPostgres(east) after primary rename = %+v", got)
	}
	if _, err := svc.PostgresConnectionInfo(ctx, eastID); err != nil {
		t.Fatalf("PostgresConnectionInfo(east) after primary rename: %v", err)
	}
	later := baseNow.Add(5 * time.Minute)
	svc.Clock = func() time.Time { return later }
	if _, err := svc.Restart(ctx, eastID); err != nil {
		t.Fatalf("Restart(east) after primary rename: %v", err)
	}

	// Mark the primary deleting: list drops primary + replicas and all replica endpoints return 404.
	if err := svc.Client.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: primaryID}, &db); err != nil {
		t.Fatal(err)
	}
	db.Finalizers = []string{"app.bex.co/test-hold"}
	if err := svc.Client.Update(context.Background(), &db); err != nil {
		t.Fatal(err)
	}
	if err := svc.Client.Delete(context.Background(), &db); err != nil {
		t.Fatal(err)
	}
	listed, err := svc.listPostgres(ctx, "tea-a", true)
	if err != nil {
		t.Fatalf("listPostgres after delete: %v", err)
	}
	if len(listed) != 0 {
		t.Errorf("listPostgres after delete = %+v, want empty", listed)
	}
	if _, err := svc.GetPostgres(ctx, eastID); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("GetPostgres(deleting replica) = %v, want ErrNotFound", err)
	}
	if _, err := svc.PostgresConnectionInfo(ctx, eastID); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("PostgresConnectionInfo(deleting replica) = %v, want ErrNotFound", err)
	}
	if _, err := svc.Restart(ctx, eastID); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("Restart(deleting replica) = %v, want ErrNotFound", err)
	}
	if _, err := svc.UpdatePostgres(ctx, eastID, PostgresPatch{Name: &renamed}); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("UpdatePostgres(deleting replica) = %v, want ErrNotFound", err)
	}
}

func TestReplicaConnectionInfoPrivateCAAndRecoveryFailedRestartRefusal(t *testing.T) {
	svc, primaryID, eastID := newReplicaTestService(t)
	if err := svc.Client.Create(context.Background(), &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: primaryID + "-app", Namespace: "default"},
		Data: map[string][]byte{
			"username": []byte("orders_user"),
			"password": []byte("s3cretpw"),
			"dbname":   []byte("orders"),
			"uri":      []byte("postgresql://orders_user:s3cretpw@" + primaryID + "-rw.default.svc:5432/orders"),
		},
	}); err != nil {
		t.Fatal(err)
	}
	ctx := ctxAs("user-a")

	// Seed the cluster's private CA Secret and set ExternalCertificate=Pending so
	// external replica URLs carry ?sslmode=verify-full and serverCaCertificate.
	pem := seedDatabaseCA(t, svc.Client, primaryID)
	var db appv1alpha1.Database
	if err := svc.Client.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: primaryID}, &db); err != nil {
		t.Fatal(err)
	}
	db.Status.ExternalCertificate = appv1alpha1.DBExternalCertificatePending
	if err := svc.Client.Update(context.Background(), &db); err != nil {
		t.Fatal(err)
	}

	ci, err := svc.PostgresConnectionInfo(ctx, eastID)
	if err != nil {
		t.Fatalf("private CA replica connection-info: %v", err)
	}
	if !strings.HasSuffix(ci.ExternalConnectionString, "?sslmode=verify-full") {
		t.Errorf("private CA ExternalConnectionString = %q, want ?sslmode=verify-full", ci.ExternalConnectionString)
	}
	if !strings.HasSuffix(ci.ExternalConnectionPoolString, "?sslmode=verify-full") {
		t.Errorf("private CA ExternalConnectionPoolString = %q, want ?sslmode=verify-full", ci.ExternalConnectionPoolString)
	}
	if !strings.Contains(ci.PSQLCommand, "sslmode=verify-full") {
		t.Errorf("private CA PSQLCommand = %q, want sslmode=verify-full", ci.PSQLCommand)
	}
	if ci.ServerCACertificate != pem || ci.ExternalCertificate != "pending" {
		t.Errorf("private CA cert=%q state=%q", ci.ServerCACertificate, ci.ExternalCertificate)
	}

	// recovery_failed primary refuses replica restart with 409 POSTGRES_RECOVERY_FAILED and zero CR mutation.
	db.Spec.Recovery = &appv1alpha1.DatabaseRecovery{SourceDatabase: "dpg-source"}
	db.Status.Provisioned = false
	db.Status.Phase = appv1alpha1.DBPhaseFailed
	db.Status.Conditions = []metav1.Condition{{
		Type:    "Ready",
		Status:  metav1.ConditionFalse,
		Reason:  appv1alpha1.ReasonRecoveryFailed,
		Message: "restore job failed",
	}}
	if err := svc.Client.Update(context.Background(), &db); err != nil {
		t.Fatal(err)
	}
	_, err = svc.Restart(ctx, eastID)
	var coded *core.CodedError
	if !errors.Is(err, core.ErrConflict) || !errors.As(err, &coded) || coded.Code != "POSTGRES_RECOVERY_FAILED" {
		t.Errorf("recovery_failed replica restart err = %v, want 409 POSTGRES_RECOVERY_FAILED", err)
	}
	if err := svc.Client.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: primaryID}, &db); err != nil {
		t.Fatal(err)
	}
	if db.Spec.ReadReplicas[0].RestartedAt != "" {
		t.Errorf("recovery_failed replica restart mutated RestartedAt: %q", db.Spec.ReadReplicas[0].RestartedAt)
	}
}

// The replica view embeds the primary's IP allowlist, and a replica shares
// the primary's login catalog: connection-info for the replica returns the
// primary's default user. The spec-backed reads addressed to a replica id
// must therefore answer the primary's state (their write siblings refuse
// with the named primary-only 400), while a nonexistent replica stays 404
// and authorization still precedes the replica lookup. Credential session
// counts are per-node and counting dials the primary, so the replica
// answer withholds openConnections rather than presenting the primary's
// counts as the replica's.
func TestReplicaSharedStateReadsResolveToPrimary(t *testing.T) {
	svc, primaryID, eastID := newReplicaTestService(t)
	seedReplicaSecrets(t, svc, primaryID)
	ctx := ctxAs("user-a")

	var db appv1alpha1.Database
	if err := svc.Client.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: primaryID}, &db); err != nil {
		t.Fatal(err)
	}
	db.Spec.Users = []appv1alpha1.DatabaseUser{{Name: "extra_user"}}
	if err := svc.Client.Update(context.Background(), &db); err != nil {
		t.Fatal(err)
	}
	owner := db.Spec.EffectiveDatabaseUser(db.Name)
	var dialed int
	svc.queryExecutor = func(_ context.Context, _, sql string, _ queryLimits, readOnly bool) (QueryResult, error) {
		dialed++
		if !readOnly || !strings.Contains(sql, "pg_stat_activity") {
			t.Errorf("count read = readOnly=%v sql=%q, want the read-only pg_stat_activity count", readOnly, sql)
		}
		return QueryResult{Rows: [][]any{{owner, int32(3)}}}, nil
	}

	// IP allowlist: replica answer equals the primary's (and the list the
	// replica view embeds).
	wantAllow, err := svc.GetIPAllowList(ctx, primaryID)
	if err != nil {
		t.Fatalf("GetIPAllowList(primary): %v", err)
	}
	gotAllow, err := svc.GetIPAllowList(ctx, eastID)
	if err != nil {
		t.Fatalf("GetIPAllowList(replica): %v", err)
	}
	if len(gotAllow) != len(wantAllow) {
		t.Fatalf("GetIPAllowList(replica) = %+v, want %+v", gotAllow, wantAllow)
	}
	for i := range wantAllow {
		if gotAllow[i] != wantAllow[i] {
			t.Errorf("GetIPAllowList(replica)[%d] = %+v, want %+v", i, gotAllow[i], wantAllow[i])
		}
	}

	// Users: replica answer equals the primary's.
	wantUsers, err := svc.ListUsers(ctx, primaryID)
	if err != nil {
		t.Fatalf("ListUsers(primary): %v", err)
	}
	gotUsers, err := svc.ListUsers(ctx, eastID)
	if err != nil {
		t.Fatalf("ListUsers(replica): %v", err)
	}
	if len(gotUsers) != 1 || gotUsers[0].Name != "extra_user" || len(wantUsers) != 1 || wantUsers[0].Name != "extra_user" {
		t.Fatalf("ListUsers replica=%+v primary=%+v, want extra_user on both", gotUsers, wantUsers)
	}

	// Credentials: same usernames as the primary, counts withheld, and no
	// count dial for the replica — while the primary answer does count.
	primaryCreds, err := svc.ListCredentials(ctx, primaryID)
	if err != nil {
		t.Fatalf("ListCredentials(primary): %v", err)
	}
	if dialed != 1 {
		t.Fatalf("ListCredentials(primary) dialed %d times, want 1 count read", dialed)
	}
	replicaCreds, err := svc.ListCredentials(ctx, eastID)
	if err != nil {
		t.Fatalf("ListCredentials(replica): %v", err)
	}
	if dialed != 1 {
		t.Errorf("ListCredentials(replica) dialed the primary %d extra times, want 0 (counts withheld)", dialed-1)
	}
	if len(replicaCreds) != len(primaryCreds) {
		t.Fatalf("ListCredentials(replica) = %+v, want same usernames as primary %+v", replicaCreds, primaryCreds)
	}
	for i := range primaryCreds {
		if replicaCreds[i].Username != primaryCreds[i].Username || replicaCreds[i].Default != primaryCreds[i].Default ||
			replicaCreds[i].CreatedAt != primaryCreds[i].CreatedAt {
			t.Errorf("ListCredentials(replica)[%d] = %+v, want %+v", i, replicaCreds[i], primaryCreds[i])
		}
		if replicaCreds[i].OpenConnections != nil {
			t.Errorf("ListCredentials(replica)[%d] openConnections = %d, want withheld (nil)", i, *replicaCreds[i].OpenConnections)
		}
	}
	foundCounted := false
	for _, c := range primaryCreds {
		if c.Username == owner && c.OpenConnections != nil && *c.OpenConnections == 3 {
			foundCounted = true
		}
	}
	if !foundCounted {
		t.Errorf("ListCredentials(primary) = %+v, want owner %q counted at 3 (stub not live)", primaryCreds, owner)
	}

	// Nonexistent replica stays 404 on every read; unauthorized stays 403
	// before the replica lookup.
	ghost := core.ReadReplicaID(primaryID, "missing")
	for name, call := range map[string]func(string) error{
		"GetIPAllowList":  func(id string) error { _, err := svc.GetIPAllowList(ctx, id); return err },
		"ListUsers":       func(id string) error { _, err := svc.ListUsers(ctx, id); return err },
		"ListCredentials": func(id string) error { _, err := svc.ListCredentials(ctx, id); return err },
	} {
		if err := call(ghost); !errors.Is(err, core.ErrNotFound) {
			t.Errorf("%s(missing replica) = %v, want ErrNotFound", name, err)
		}
	}
	svc.Authz = &denyAllAuthz{}
	for name, call := range map[string]func(string) error{
		"GetIPAllowList":  func(id string) error { _, err := svc.GetIPAllowList(ctx, id); return err },
		"ListUsers":       func(id string) error { _, err := svc.ListUsers(ctx, id); return err },
		"ListCredentials": func(id string) error { _, err := svc.ListCredentials(ctx, id); return err },
	} {
		if err := call(ghost); !errors.Is(err, core.ErrForbidden) {
			t.Errorf("unauthorized %s(missing replica) = %v, want ErrForbidden before existence", name, err)
		}
	}
}

// The remaining spec-backed reads resolve a replica id to its primary, as
// TestReplicaSharedStateReadsResolveToPrimary establishes for the allowlist,
// users and credentials: the declared parameters (spec.parameters) every
// surface exposes, and the logical exports (spec/status.exports) whose
// create sibling already refuses a replica id with the named primary-only
// 400. Their answers carry no per-node field. The per-node dial reads
// (insights, query, extensions) dial the replica instance itself under a
// replica id — never the primary's rows under the replica's name. Logs read
// the replica's pods (#605), and recovery answers the primary's window (#614).
func TestReplicaExportAndParameterReadsResolveToPrimary(t *testing.T) {
	svc, primaryID, eastID := newReplicaTestService(t)
	seedReplicaSecrets(t, svc, primaryID)
	ctx := ctxAs("user-a")

	var db appv1alpha1.Database
	if err := svc.Client.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: primaryID}, &db); err != nil {
		t.Fatal(err)
	}
	db.Spec.Parameters = map[string]string{"timezone": "Europe/Paris"}
	db.Spec.Exports = []appv1alpha1.DatabaseExportRequest{
		{ID: "exp-replica-1", RequestedAt: "2026-12-12T09:00:00Z"},
	}
	db.Status.Exports = []appv1alpha1.DatabaseExportStatus{
		{ID: "exp-replica-1", Phase: appv1alpha1.DatabaseExportAvailable,
			CreatedAt: "2026-12-12T09:00:00Z", ExpiresAt: "2027-01-01T00:00:00Z",
			Filename: "exp-replica-1.dir.tar.gz"},
	}
	if err := svc.Client.Update(context.Background(), &db); err != nil {
		t.Fatal(err)
	}
	svc.ExportSigner = &fakeExportSigner{url: "https://objects.example.com/signed"}
	// The parameter read's observation dial sees no pg_settings rows.
	svc.queryExecutor = func(_ context.Context, _, _ string, _ queryLimits, _ bool) (QueryResult, error) {
		return QueryResult{}, nil
	}

	// Declared parameters: replica answer equals the primary's.
	wantParams, err := svc.ParameterSpec(ctx, primaryID)
	if err != nil {
		t.Fatalf("ParameterSpec(primary): %v", err)
	}
	gotParams, err := svc.ParameterSpec(ctx, eastID)
	if err != nil {
		t.Fatalf("ParameterSpec(replica): %v", err)
	}
	if len(wantParams) != 1 || wantParams[0].Name != "timezone" || wantParams[0].Value != "Europe/Paris" {
		t.Fatalf("ParameterSpec(primary) = %+v, want the declared timezone", wantParams)
	}
	if len(gotParams) != len(wantParams) {
		t.Fatalf("ParameterSpec(replica) = %+v, want %+v", gotParams, wantParams)
	}
	for i := range wantParams {
		if gotParams[i].Name != wantParams[i].Name || gotParams[i].Value != wantParams[i].Value ||
			gotParams[i].ObservationStatus != wantParams[i].ObservationStatus {
			t.Errorf("ParameterSpec(replica)[%d] = %+v, want %+v", i, gotParams[i], wantParams[i])
		}
	}

	// The same declared set as a map (GetParameterSpec).
	wantSpec, err := svc.GetParameterSpec(ctx, primaryID)
	if err != nil {
		t.Fatalf("GetParameterSpec(primary): %v", err)
	}
	gotSpec, err := svc.GetParameterSpec(ctx, eastID)
	if err != nil {
		t.Fatalf("GetParameterSpec(replica): %v", err)
	}
	if len(gotSpec) != len(wantSpec) || gotSpec["timezone"] != "Europe/Paris" {
		t.Fatalf("GetParameterSpec(replica) = %v, want %v", gotSpec, wantSpec)
	}

	// Exports: replica answer equals the primary's, minted URL included.
	wantExports, err := svc.ListExports(ctx, primaryID)
	if err != nil {
		t.Fatalf("ListExports(primary): %v", err)
	}
	gotExports, err := svc.ListExports(ctx, eastID)
	if err != nil {
		t.Fatalf("ListExports(replica): %v", err)
	}
	if len(wantExports) != 1 || wantExports[0].ID != "exp-replica-1" {
		t.Fatalf("ListExports(primary) = %+v, want the seeded export", wantExports)
	}
	if len(gotExports) != len(wantExports) {
		t.Fatalf("ListExports(replica) = %+v, want %+v", gotExports, wantExports)
	}
	for i := range wantExports {
		got, want := gotExports[i], wantExports[i]
		if got.ID != want.ID || got.Status != want.Status || got.URL != want.URL || got.Filename != want.Filename {
			t.Errorf("ListExports(replica)[%d] = %+v, want %+v", i, got, want)
		}
	}

	// Nonexistent replica stays 404 on every read; unauthorized stays 403
	// before the replica lookup.
	ghost := core.ReadReplicaID(primaryID, "missing")
	calls := map[string]func(string) error{
		"ParameterSpec":    func(id string) error { _, err := svc.ParameterSpec(ctx, id); return err },
		"GetParameterSpec": func(id string) error { _, err := svc.GetParameterSpec(ctx, id); return err },
		"ListExports":      func(id string) error { _, err := svc.ListExports(ctx, id); return err },
	}
	for name, call := range calls {
		if err := call(ghost); !errors.Is(err, core.ErrNotFound) {
			t.Errorf("%s(missing replica) = %v, want ErrNotFound", name, err)
		}
	}
	svc.Authz = &denyAllAuthz{}
	for name, call := range calls {
		if err := call(ghost); !errors.Is(err, core.ErrForbidden) {
			t.Errorf("unauthorized %s(missing replica) = %v, want ErrForbidden before existence", name, err)
		}
	}
}

// DatabaseExtensions is a per-node dial read like the insights: addressed to
// a replica id it must dial the replica instance itself, never the primary's
// extensions under the replica's name.
func TestDatabaseExtensionsOnReplicaIDDialsTheReplica(t *testing.T) {
	svc, primaryID, eastID := newReplicaTestService(t)
	seedReplicaSecrets(t, svc, primaryID)
	ctx := ctxAs("user-a")

	var dialed []string
	svc.queryExecutor = func(_ context.Context, uri, sql string, _ queryLimits, _ bool) (QueryResult, error) {
		dialed = append(dialed, uri)
		switch {
		case strings.Contains(sql, "pg_database"):
			return QueryResult{Rows: [][]any{{"orders_db"}}}, nil
		case strings.Contains(sql, "pg_extension"):
			return QueryResult{Rows: [][]any{{"plpgsql"}}}, nil
		}
		return QueryResult{}, nil
	}

	replicaHost := primaryID + "-ro-east.default.svc"
	exts, err := svc.DatabaseExtensions(ctx, eastID)
	if err != nil {
		t.Fatalf("DatabaseExtensions(replica) => %v, want the replica dialed", err)
	}
	if len(exts) != 1 || exts[0].Name != "plpgsql" {
		t.Fatalf("DatabaseExtensions(replica) = %+v, want plpgsql", exts)
	}
	if len(dialed) == 0 {
		t.Fatal("DatabaseExtensions(replica) dialed nothing")
	}
	for _, uri := range dialed {
		if !strings.Contains(uri, "@"+replicaHost+":5432/") {
			t.Errorf("DatabaseExtensions(replica) dialed %q, want host %s", uri, replicaHost)
		}
	}

	// The primary still dials itself.
	dialed = nil
	if _, err := svc.DatabaseExtensions(ctx, primaryID); err != nil {
		t.Fatalf("DatabaseExtensions(primary) => %v", err)
	}
	for _, uri := range dialed {
		if strings.Contains(uri, "-ro-") {
			t.Errorf("DatabaseExtensions(primary) dialed %q, a replica host", uri)
		}
	}

	// An unknown replica 404s before any dial.
	dialed = nil
	if _, err := svc.DatabaseExtensions(ctx, core.ReadReplicaID(primaryID, "nope")); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("DatabaseExtensions(unknown replica) => %v, want ErrNotFound", err)
	}
	if len(dialed) != 0 {
		t.Errorf("DatabaseExtensions(unknown replica) dialed %v, want nothing", dialed)
	}
}
